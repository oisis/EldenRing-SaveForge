package core

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/bits"
	"slices"

	"github.com/klauspost/compress/zstd"
)

// Block-level reader for the ZSTD frame of regulation.bin (RFC 8878). It decodes
// only what replacing a block needs: how many bytes each block produces and the
// repeat-offset history it leaves to the next one, and moves a Huffman tree from
// a replaced block to a later one. Literals are never decoded.

// zstdStartHistory holds the repeat offsets every frame starts with.
var zstdStartHistory = [3]uint32{1, 4, 8}

type zstdBlock struct {
	streamStart, streamEnd int
	btype                  int // 0=Raw, 1=RLE, 2=Compressed
	last                   bool
	outStart, outEnd       int       // range of the decompressed data
	history                [3]uint32 // repeat offsets after this block
	repeatsTables          bool      // decodes with the symbol tables of an earlier block
}

type fseEntry struct {
	symbol   uint8
	nbBits   uint8
	baseline uint16
}

type fseTable struct {
	log     int
	entries []fseEntry
}

var (
	zstdLLBase = [36]uint32{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 18, 20, 22, 24, 28, 32, 40, 48, 64, 128, 256, 512, 1024, 2048, 4096, 8192, 16384, 32768, 65536}
	zstdLLBits = [36]uint8{16: 1, 1, 1, 1, 2, 2, 3, 3, 4, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	zstdMLBase = [53]uint32{3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 33, 34, 35, 37, 39, 41, 43, 47, 51, 59, 67, 83, 99, 131, 259, 515, 1027, 2051, 4099, 8195, 16387, 32771, 65539}
	zstdMLBits = [53]uint8{32: 1, 1, 1, 1, 2, 2, 3, 3, 4, 4, 5, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}

	zstdLLDefault = mustFSETable(6, []int16{4, 3, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 2, 1, 1, 1, 2, 2, 2, 2, 2, 2, 2, 2, 2, 3, 2, 1, 1, 1, 1, 1, -1, -1, -1, -1})
	zstdMLDefault = mustFSETable(6, []int16{1, 4, 3, 2, 2, 2, 2, 2, 2, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, -1, -1, -1, -1, -1, -1, -1})
	zstdOFDefault = mustFSETable(5, []int16{1, 1, 1, 1, 1, 1, 2, 2, 2, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, -1, -1, -1, -1, -1})
)

func mustFSETable(log int, norm []int16) *fseTable {
	t, err := buildFSETable(log, norm)
	if err != nil {
		panic(err)
	}
	return t
}

// buildFSETable expands normalized counts into a decoding table (RFC 8878 4.1.1).
func buildFSETable(log int, norm []int16) (*fseTable, error) {
	size := 1 << log
	entries := make([]fseEntry, size)
	next := make([]uint16, len(norm))
	high := size - 1
	for s, n := range norm {
		if n == -1 {
			entries[high].symbol = uint8(s)
			high--
			next[s] = 1
		} else {
			next[s] = uint16(n)
		}
	}
	pos, step := 0, size>>1+size>>3+3
	for s, n := range norm {
		for range max(n, 0) {
			entries[pos].symbol = uint8(s)
			for pos = (pos + step) & (size - 1); pos > high; {
				pos = (pos + step) & (size - 1)
			}
		}
	}
	if pos != 0 {
		return nil, fmt.Errorf("corrupt FSE distribution")
	}
	for i := range entries {
		x := next[entries[i].symbol]
		next[entries[i].symbol]++
		nb := log - (bits.Len16(x) - 1)
		entries[i].nbBits = uint8(nb)
		entries[i].baseline = x<<nb - uint16(size)
	}
	return &fseTable{log, entries}, nil
}

// readFSETable parses an FSE table description and returns the bytes it took.
func readFSETable(data []byte, maxLog, maxSymbols int) (*fseTable, int, error) {
	bitPos := 0
	peek := func(n int) int {
		v := 0
		for i := range n {
			if p := bitPos + i; p>>3 < len(data) {
				v |= int(data[p>>3]>>(p&7)&1) << i
			}
		}
		return v
	}
	log := peek(4) + 5
	bitPos = 4
	if log > maxLog {
		return nil, 0, fmt.Errorf("FSE accuracy log %d exceeds %d", log, maxLog)
	}
	var norm []int16
	remaining := 1 << log
	for remaining > 0 && len(norm) < maxSymbols {
		nb := bits.Len(uint(remaining + 1))
		value := peek(nb)
		lower := 1<<(nb-1) - 1
		threshold := 1<<nb - 1 - (remaining + 1)
		if value&lower < threshold {
			bitPos += nb - 1
			value &= lower
		} else {
			bitPos += nb
			if value > lower {
				value -= threshold
			}
		}
		count := value - 1
		norm = append(norm, int16(count))
		remaining -= max(count, -count)
		if count == 0 {
			for {
				repeat := peek(2)
				bitPos += 2
				for range repeat {
					norm = append(norm, 0)
				}
				if repeat != 3 {
					break
				}
			}
		}
	}
	used := (bitPos + 7) >> 3
	if remaining != 0 || len(norm) > maxSymbols || used > len(data) {
		return nil, 0, fmt.Errorf("corrupt FSE table description")
	}
	t, err := buildFSETable(log, norm)
	return t, used, err
}

// reverseBits reads a ZSTD bitstream from its end towards its start.
type reverseBits struct {
	data []byte
	pos  int // bits left
}

func (r *reverseBits) read(n uint8) uint32 {
	var v uint32
	for range n {
		r.pos--
		v <<= 1
		if r.pos >= 0 {
			v |= uint32(r.data[r.pos>>3]>>(r.pos&7)) & 1
		}
	}
	return v
}

// zstdState is what one compressed block hands over to the next.
type zstdState struct {
	history    [3]uint32
	ll, of, ml *fseTable
}

// walkZSTDBlocks parses the frame header and up to maxBlocks blocks, with the
// output range and the repeat-offset history of each.
func walkZSTDBlocks(stream []byte, maxBlocks int) ([]zstdBlock, error) {
	if len(stream) < 6 {
		return nil, fmt.Errorf("ZSTD stream too short (%d bytes)", len(stream))
	}
	if stream[0] != 0x28 || stream[1] != 0xB5 || stream[2] != 0x2F || stream[3] != 0xFD {
		return nil, fmt.Errorf("invalid ZSTD magic: %X", stream[:4])
	}

	fhd := stream[4]
	singleSeg := (fhd>>5)&1 != 0
	fcsFlag := int((fhd >> 6) & 3)
	pos := 5 + [4]int{0, 1, 2, 4}[fhd&3]
	if !singleSeg {
		pos++ // window descriptor byte
	}
	if singleSeg && fcsFlag == 0 {
		pos++ // 1-byte content size
	} else {
		pos += [4]int{0, 2, 4, 8}[fcsFlag]
	}

	state := zstdState{history: zstdStartHistory}
	var blocks []zstdBlock
	out := 0
	for pos+3 <= len(stream) && len(blocks) < maxBlocks {
		hdr := int(stream[pos]) | int(stream[pos+1])<<8 | int(stream[pos+2])<<16
		b := zstdBlock{streamStart: pos, btype: hdr >> 1 & 3, last: hdr&1 != 0, outStart: out}
		size := hdr >> 3
		b.streamEnd = pos + 3 + size
		if b.btype == 1 { // RLE: one byte, repeated size times
			b.streamEnd = pos + 4
		}
		if b.btype == 3 || b.streamEnd > len(stream) {
			return nil, fmt.Errorf("invalid ZSTD block at stream offset %d", pos)
		}
		produced := size
		if b.btype == 2 {
			var err error
			if produced, b.repeatsTables, err = state.readBlock(stream[pos+3 : b.streamEnd]); err != nil {
				return nil, fmt.Errorf("ZSTD block %d: %w", len(blocks), err)
			}
		}
		out += produced
		pos = b.streamEnd
		b.outEnd, b.history = out, state.history
		blocks = append(blocks, b)
		if b.last {
			break
		}
	}
	return blocks, nil
}

// readBlock advances the state over one compressed block. It returns the number of
// bytes the block produces and whether it reuses symbol tables of an earlier one.
func (st *zstdState) readBlock(data []byte) (int, bool, error) {
	errCorrupt := fmt.Errorf("corrupt compressed block")
	if len(data) < 2 {
		return 0, false, errCorrupt
	}
	literals := readZSTDLiterals(data)
	skip := literals.headerSize + literals.compressedSize
	if skip >= len(data) {
		return 0, false, errCorrupt
	}
	data = data[skip:]

	sequences, used := int(data[0]), 1
	if sequences == 0 {
		return literals.size, false, nil
	}
	if len(data) < 4 {
		return 0, false, errCorrupt
	}
	if sequences == 255 {
		sequences, used = int(binary.LittleEndian.Uint16(data[1:]))+0x7F00, 3
	} else if sequences > 127 {
		sequences, used = (sequences-128)<<8+int(data[1]), 2
	}
	modes, repeatsTables := data[used], false
	data = data[used+1:]
	for _, t := range []struct {
		table              **fseTable
		mode               byte
		defaults           *fseTable
		maxLog, maxSymbols int
	}{
		{&st.ll, modes >> 6, zstdLLDefault, 9, 36},
		{&st.of, modes >> 4 & 3, zstdOFDefault, 8, 32},
		{&st.ml, modes >> 2 & 3, zstdMLDefault, 9, 53},
	} {
		switch t.mode {
		case 0:
			*t.table = t.defaults
		case 1:
			if len(data) == 0 || int(data[0]) >= t.maxSymbols {
				return 0, false, errCorrupt
			}
			*t.table = &fseTable{0, []fseEntry{{symbol: data[0]}}}
			data = data[1:]
		case 2:
			table, n, err := readFSETable(data, t.maxLog, t.maxSymbols)
			if err != nil {
				return 0, false, err
			}
			*t.table, data = table, data[n:]
		default:
			if *t.table == nil {
				return 0, false, errCorrupt
			}
			repeatsTables = true
		}
	}

	if len(data) == 0 || data[len(data)-1] == 0 {
		return 0, false, errCorrupt
	}
	r := reverseBits{data, (len(data)-1)*8 + bits.Len8(data[len(data)-1]) - 1}
	ll, of, ml := r.read(uint8(st.ll.log)), r.read(uint8(st.of.log)), r.read(uint8(st.ml.log))
	produced := literals.size
	for i := range sequences {
		le, oe, me := st.ll.entries[ll], st.of.entries[of], st.ml.entries[ml]
		offsetValue := uint32(1)<<oe.symbol + r.read(oe.symbol)
		produced += int(zstdMLBase[me.symbol] + r.read(zstdMLBits[me.symbol]))
		literalLength := zstdLLBase[le.symbol] + r.read(zstdLLBits[le.symbol])
		st.history = nextZSTDHistory(st.history, offsetValue, literalLength)
		if i < sequences-1 {
			ll = uint32(le.baseline) + r.read(le.nbBits)
			ml = uint32(me.baseline) + r.read(me.nbBits)
			of = uint32(oe.baseline) + r.read(oe.nbBits)
		}
	}
	if r.pos != 0 {
		return 0, false, errCorrupt
	}
	return produced, repeatsTables, nil
}

// Literals_Block_Type values (RFC 8878 3.1.1.3.1.1).
const (
	zstdLiteralsRaw      = 0
	zstdLiteralsRLE      = 1
	zstdLiteralsHuffman  = 2 // carries its own Huffman tree
	zstdLiteralsTreeless = 3 // reuses the tree of an earlier block
)

// Field width and header length of Huffman-coded literals, by Size_Format.
var (
	zstdHuffmanSizeBits   = [4]int{10, 10, 14, 18}
	zstdHuffmanHeaderSize = [4]int{3, 3, 4, 5}
)

const zstdMaxBlockSize = 128 * 1024

// zstdLiterals is the header of the literals section of a compressed block.
type zstdLiterals struct {
	kind, sizeFormat int
	headerSize       int
	size             int // decompressed
	compressedSize   int // bytes following the header
}

func readZSTDLiterals(body []byte) zstdLiterals {
	var header [8]byte
	copy(header[:], body)
	h := binary.LittleEndian.Uint64(header[:])
	l := zstdLiterals{kind: int(h & 3), sizeFormat: int(h >> 2 & 3)}
	switch l.kind {
	case zstdLiteralsRaw, zstdLiteralsRLE:
		switch l.sizeFormat {
		case 1:
			l.size, l.headerSize = int(h>>4&0xFFF), 2
		case 3:
			l.size, l.headerSize = int(h>>4&0xFFFFF), 3
		default:
			l.size, l.headerSize = int(h>>3&0x1F), 1
		}
		l.compressedSize = l.size
		if l.kind == zstdLiteralsRLE {
			l.compressedSize = 1
		}
	default:
		width := zstdHuffmanSizeBits[l.sizeFormat]
		mask := uint64(1)<<width - 1
		l.headerSize = zstdHuffmanHeaderSize[l.sizeFormat]
		l.size, l.compressedSize = int(h>>4&mask), int(h>>(4+width)&mask)
	}
	return l
}

// encodeHuffman returns the header bytes of Huffman-coded literals.
func (l zstdLiterals) encodeHuffman() []byte {
	width := zstdHuffmanSizeBits[l.sizeFormat]
	h := uint64(l.kind) | uint64(l.sizeFormat)<<2 | uint64(l.size)<<4 | uint64(l.compressedSize)<<(4+width)
	return binary.LittleEndian.AppendUint64(nil, h)[:l.headerSize]
}

// zstdHuffmanTree returns the Huffman tree description of a compressed block, or
// nil when the block carries none.
func zstdHuffmanTree(body []byte) []byte {
	l := readZSTDLiterals(body)
	end := l.headerSize + l.compressedSize
	if l.kind != zstdLiteralsHuffman || l.compressedSize == 0 || end > len(body) {
		return nil
	}
	// The first byte is the length of FSE-compressed weights, or from 128 up the
	// number of 4-bit weights plus 127.
	n := int(body[l.headerSize])
	if n >= 128 {
		n = (n - 127 + 1) / 2
	}
	if 1+n > l.compressedSize {
		return nil
	}
	return body[l.headerSize : l.headerSize+1+n]
}

// addZSTDHuffmanTree turns the body of a treeless block into one that carries
// tree. It reports false when the result cannot be encoded.
func addZSTDHuffmanTree(body, tree []byte) ([]byte, bool) {
	l := readZSTDLiterals(body)
	if l.headerSize > len(body) {
		return nil, false
	}
	streams := body[l.headerSize:]
	l.kind, l.compressedSize = zstdLiteralsHuffman, l.compressedSize+len(tree)
	for l.compressedSize >= 1<<zstdHuffmanSizeBits[l.sizeFormat] {
		// Format 0 means a single stream and all wider ones mean four.
		if l.sizeFormat == 0 || l.sizeFormat == 3 {
			return nil, false
		}
		l.sizeFormat++
		l.headerSize = zstdHuffmanHeaderSize[l.sizeFormat]
	}
	result := slices.Concat(l.encodeHuffman(), tree, streams)
	return result, len(result) < zstdMaxBlockSize
}

// restoreZSTDHuffmanTree returns the stream that follows blocks[last], for use
// after blocks[first:last+1] were replaced with blocks without literals trees.
// If a later block reuses a tree lost that way, it gets a copy of it. When that
// is not possible the stream is returned unchanged.
func restoreZSTDHuffmanTree(stream []byte, blocks []zstdBlock, first, last int) []byte {
	rest := stream[blocks[last].streamEnd:]
	var tree []byte
	for _, b := range blocks[first : last+1] {
		if b.btype != 2 {
			continue
		}
		if t := zstdHuffmanTree(stream[b.streamStart+3 : b.streamEnd]); t != nil {
			tree = t
		}
	}
	if tree == nil {
		return rest
	}
	for _, b := range blocks[last+1:] {
		if b.btype != 2 {
			continue
		}
		body := stream[b.streamStart+3 : b.streamEnd]
		switch readZSTDLiterals(body).kind {
		case zstdLiteralsHuffman:
			return rest
		case zstdLiteralsTreeless:
			newBody, ok := addZSTDHuffmanTree(body, tree)
			if !ok {
				return rest
			}
			header := makeRawBlockHeader(len(newBody), b.last)
			header[0] |= 2 << 1 // Block_Type: compressed
			return slices.Concat(stream[blocks[last].streamEnd:b.streamStart], header, newBody, stream[b.streamEnd:])
		}
	}
	return rest
}

// compressZSTDCells returns the stream with blocks[first:last+1] replaced by
// compressed blocks holding their part of plain. Both ends of that range must be
// cell borders and blocks[last] must not end the frame. It reports false when the
// repeat offsets cannot be made to fit.
func compressZSTDCells(stream []byte, blocks []zstdBlock, plain []byte, first, last int) ([]byte, bool) {
	// The window also limits the block size: no block may exceed one cell.
	// Literals stay uncoded because a new Huffman tree would replace the one
	// that blocks far behind the range may still reuse.
	encoder, err := zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedBestCompression),
		zstd.WithEncoderCRC(false), zstd.WithEncoderConcurrency(1), zstd.WithWindowSize(zstdDecompBlockSize),
		zstd.WithNoEntropyCompression(true))
	if err != nil {
		return nil, false
	}
	defer func() { _ = encoder.Close() }()

	history := zstdStartHistory
	if first > 0 {
		history = blocks[first-1].history
	}
	out := slices.Clone(stream[:blocks[first].streamStart])
	end := blocks[last].outEnd
	for at := blocks[first].outStart; at < end; at += zstdDecompBlockSize {
		var after *[3]uint32 // only the block that follows the range expects a history
		if at+zstdDecompBlockSize == end {
			after = &blocks[last].history
		}
		var ok bool
		out, history, ok = appendZSTDCell(out, encoder, plain[:at+zstdDecompBlockSize], at, history, after)
		if !ok {
			return nil, false
		}
	}
	return append(out, restoreZSTDHuffmanTree(stream, blocks, first, last)...), true
}

// appendZSTDCell stores out[at:] as a frame compressed on its own. Such a frame
// assumes the starting history, so uncompressed bytes before it turn have into
// that. With after set, uncompressed bytes behind it leave that history.
// It returns the history the appended blocks leave.
func appendZSTDCell(dst []byte, encoder *zstd.Encoder, out []byte, at int, have [3]uint32, after *[3]uint32) ([]byte, [3]uint32, bool) {
	prefixed, from, ok := appendZSTDHistoryMatches(dst, out, at, len(out), have, zstdStartHistory)
	if !ok {
		return nil, have, false
	}
	// The shortest uncompressed tail holding the needed matches wins.
	for _, tail := range []int{0, 256, 1024, 4096, 16384} {
		to := len(out) - tail
		if from >= to {
			break
		}
		frame := encoder.EncodeAll(out[from:to], nil)
		blocks, err := walkZSTDBlocks(frame, math.MaxInt)
		if err != nil || len(blocks) == 0 {
			break
		}
		result := prefixed
		for _, b := range blocks {
			start := len(result)
			result = append(result, frame[b.streamStart:b.streamEnd]...)
			result[start] &^= 1 // not the last block of the outer frame
		}
		history := blocks[len(blocks)-1].history
		if after == nil {
			return result, history, true
		}
		if result, ok = appendRawZSTDBlocksWithHistory(result, out, to, len(out), history, *after); ok {
			return result, *after, true
		}
	}
	return nil, have, false
}

// nextZSTDHistory applies one sequence to the repeat offsets (RFC 8878 3.1.1.5).
func nextZSTDHistory(h [3]uint32, offsetValue, literalLength uint32) [3]uint32 {
	if offsetValue > 3 {
		return [3]uint32{offsetValue - 3, h[0], h[1]}
	}
	if literalLength == 0 {
		offsetValue++
	}
	switch offsetValue {
	case 1:
		return h
	case 2:
		return [3]uint32{h[1], h[0], h[2]}
	case 3:
		return [3]uint32{h[2], h[0], h[1]}
	default: // literal length 0 and offset value 3: the most recent offset minus one
		return [3]uint32{h[0] - 1, h[0], h[1]}
	}
}

// appendRawZSTDBlocks stores data uncompressed.
func appendRawZSTDBlocks(dst, data []byte) []byte {
	for len(data) > 0 {
		n := min(len(data), zstdDecompBlockSize)
		dst = append(dst, makeRawBlockHeader(n, false)...)
		dst = append(dst, data[:n]...)
		data = data[n:]
	}
	return dst
}

// appendRawZSTDBlocksWithHistory stores out[start:end] uncompressed, except for
// up to three 3-byte matches whose only purpose is to leave the repeat-offset
// history at want. Raw blocks do not touch the history, while the blocks that
// follow were compressed against the one the replaced block had left.
// It reports false when the data holds no suitable matches.
func appendRawZSTDBlocksWithHistory(dst, out []byte, start, end int, have, want [3]uint32) ([]byte, bool) {
	dst, start, ok := appendZSTDHistoryMatches(dst, out, start, end, have, want)
	if !ok {
		return nil, false
	}
	return appendRawZSTDBlocks(dst, out[start:end]), true
}

// appendZSTDHistoryMatches stores out[start:end] only up to the last of those
// matches and returns where it stopped.
func appendZSTDHistoryMatches(dst, out []byte, start, end int, have, want [3]uint32) ([]byte, int, bool) {
	const matchLength = 3
	missing := 0
	for ; missing < 3; missing++ {
		h := have
		for i := missing - 1; i >= 0; i-- {
			h = [3]uint32{want[i], h[0], h[1]}
		}
		if h == want {
			break
		}
	}
	for i := missing - 1; i >= 0; i-- {
		offset, at := int(want[i]), start
		for at+matchLength <= end && (at < offset || string(out[at:at+matchLength]) != string(out[at-offset:at-offset+matchLength])) {
			at++
		}
		if offset == 0 || at+matchLength > end {
			return nil, 0, false
		}
		dst = appendRawZSTDBlocks(dst, out[start:at])
		dst = append(dst, zstdMatchBlock(want[i])...)
		start = at + matchLength
	}
	return dst, start, true
}

// zstdMatchBlock encodes a compressed block without literals and with a single
// 3-byte match at the given offset. All three symbol tables use RLE mode, so
// the bitstream holds only the extra bits of the offset and the end marker.
func zstdMatchBlock(offset uint32) []byte {
	value := offset + 3
	code := bits.Len32(value) - 1
	body := []byte{
		0x00,               // raw literals, size 0
		0x01,               // one sequence
		1<<6 | 1<<4 | 1<<2, // RLE mode for all tables
		0x00,               // literal length code 0: no literals
		byte(code),
		0x00, // match length code 0: 3 bytes
	}
	// The end marker sits right above the extra bits, exactly where the leading
	// bit of value is.
	for v := value; v > 0; v >>= 8 {
		body = append(body, byte(v))
	}
	hdr := uint32(len(body))<<3 | 2<<1
	return append([]byte{byte(hdr), byte(hdr >> 8), byte(hdr >> 16)}, body...)
}
