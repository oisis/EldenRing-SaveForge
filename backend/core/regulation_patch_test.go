package core

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/klauspost/compress/huff0"
)

// syntheticBND4 builds a minimal archive holding the named PARAM files.
func syntheticBND4(size int, files map[string][]byte, offsets map[string]int) []byte {
	bnd4 := make([]byte, size)
	copy(bnd4, bnd4Magic)
	binary.LittleEndian.PutUint32(bnd4[0x0C:], uint32(len(files)))
	nameOff := 0x400
	i := 0
	for name, content := range files {
		entry := 0x40 + i*0x24
		binary.LittleEndian.PutUint64(bnd4[entry+8:], uint64(len(content)))
		binary.LittleEndian.PutUint32(bnd4[entry+24:], uint32(offsets[name]))
		binary.LittleEndian.PutUint32(bnd4[entry+32:], uint32(nameOff))
		encoded := encodeUTF16LE(name)
		copy(bnd4[nameOff:], encoded)
		nameOff += len(encoded) + 2
		copy(bnd4[offsets[name]:], content)
		i++
	}
	return bnd4
}

// zstdDCX wraps the blocks of a ZSTD frame that decodes to bnd4. It marks no
// last block: callers end with one from makeRawBlockHeader(n, true).
func zstdDCX(t *testing.T, bnd4, blocks []byte) []byte {
	t.Helper()
	stream := append([]byte{0x28, 0xB5, 0x2F, 0xFD, 0x00, 0x38}, blocks...)
	dcx, err := compressDCX(nil, dcxFormatZSTD)
	if err != nil {
		t.Fatalf("compressDCX: %v", err)
	}
	dcx = append(dcx[:76], stream...)
	binary.BigEndian.PutUint32(dcx[28:], uint32(len(bnd4)))
	binary.BigEndian.PutUint32(dcx[32:], uint32(len(stream)))
	return dcx
}

// rawBlockDCX wraps data in a ZSTD frame made of raw blocks of blockSize bytes.
func rawBlockDCX(t *testing.T, bnd4 []byte, blockSize int) []byte {
	t.Helper()
	var blocks []byte
	for start := 0; start < len(bnd4); start += blockSize {
		end := min(start+blockSize, len(bnd4))
		blocks = append(blocks, makeRawBlockHeader(end-start, end == len(bnd4))...)
		blocks = append(blocks, bnd4[start:end]...)
	}
	return zstdDCX(t, bnd4, blocks)
}

// repeatOffsetDCX builds the dependency found in regulation 1.17: a block after
// the patched one copies 3 bytes with "the last offset used", which only the
// patched block defines.
func repeatOffsetDCX(t *testing.T, bnd4 []byte, inside, after int, offset uint32) []byte {
	t.Helper()
	repeat := []byte{
		1 << 3, bnd4[after], // one raw literal
		1, 1<<6 | 1<<4 | 1<<2, // one sequence, RLE tables
		1, 0, 0, // literal length 1, offset value 1 (repeat), match length 3
		1, // end marker
	}
	tail := after + 1 + 3
	blocks := appendRawZSTDBlocks(nil, bnd4[:inside])
	blocks = append(blocks, zstdMatchBlock(offset)...)
	blocks = appendRawZSTDBlocks(blocks, bnd4[inside+3:after])
	blocks = append(blocks, byte(len(repeat)<<3|2<<1), 0, 0)
	blocks = append(blocks, repeat...)
	blocks = append(blocks, makeRawBlockHeader(len(bnd4)-tail, true)...)
	return zstdDCX(t, bnd4, append(blocks, bnd4[tail:]...))
}

// syntheticPS4UserData11 encrypts dcx behind the 16-byte header, with no MD5.
func syntheticPS4UserData11(t *testing.T, dcx []byte) []byte {
	t.Helper()
	capacity := (len(dcx) + 0x20000) &^ 0xF
	encrypted, err := encryptRegulation(dcx, make([]byte, 16), capacity)
	if err != nil {
		t.Fatalf("encryptRegulation: %v", err)
	}
	return append(make([]byte, ud11UnkSize), encrypted...)
}

func TestPatchNetworkParamsVerifiesPS4Result(t *testing.T) {
	param := make([]byte, 0x400)
	param[0x2D] = 0x04
	binary.LittleEndian.PutUint64(param[0x48:], 0x60)
	bnd4 := syntheticBND4(0x30000,
		map[string][]byte{networkParamName: param},
		map[string]int{networkParamName: 0x10100})

	assertPatched := func(t *testing.T, ud11 []byte, want NetworkParamValues) []byte {
		t.Helper()
		original := bytes.Clone(ud11)
		patched, err := PatchNetworkParams(ud11, want)
		if err != nil {
			t.Fatalf("PatchNetworkParams: %v", err)
		}
		if !bytes.Equal(ud11, original) {
			t.Error("input was modified")
		}
		got, err := ReadNetworkParams(patched)
		if err != nil || *got != want {
			t.Fatalf("read back = %+v, %v", got, err)
		}
		return patched
	}

	for _, blockSize := range []int{zstdDecompBlockSize, zstdDecompBlockSize / 2} {
		t.Run(fmt.Sprintf("raw blocks of %d bytes", blockSize), func(t *testing.T) {
			assertPatched(t, syntheticPS4UserData11(t, rawBlockDCX(t, bnd4, blockSize)), NetworkParamDefaults())
		})
	}

	// 0x10200 lies in the patched row; 0x21000 is a later block.
	const inside, after, offset = 0x10200, 0x21000, 0x800
	linked := bytes.Clone(bnd4)
	copy(linked[after+1-offset:], "abc")
	copy(linked[after:], "xabc")

	t.Run("later block repeats an offset of the patched one", func(t *testing.T) {
		ud11 := syntheticPS4UserData11(t, repeatOffsetDCX(t, linked, inside, after, offset))
		patched := assertPatched(t, ud11, NetworkParamAggressiveReds())
		assertPatched(t, patched, NetworkParamDefaults()) // a second edit of the same save

		blob, _, format, err := extractRegulation(patched)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := decompressDCX(blob, format)
		if err != nil || !bytes.Equal(decoded[after:after+4], []byte("xabc")) {
			t.Fatalf("later block = %q, %v", decoded[after:after+4], err)
		}
	})

	t.Run("offset the patched block no longer repeats", func(t *testing.T) {
		// The only match at this distance is overwritten by the patch, so the
		// dependent block has to be replaced as well.
		const field = 0x10160 + offsetMaxBreakInTargets
		unique := bytes.Clone(linked)
		for i := 0xF000; i < after-offset; i++ {
			if i < 0x10100 || i >= 0x10100+len(param) {
				unique[i] = byte(i) ^ byte(i>>8)*31 | 1
			}
		}
		copy(unique[field:], unique[field-offset:field-offset+3])
		ud11 := syntheticPS4UserData11(t, repeatOffsetDCX(t, unique, field, after, offset))
		assertPatched(t, ud11, NetworkParamDefaults())
	})
}

// TestWalkZSTDBlocks compares the block reader with a full decoder on a frame
// that uses compressed literals, all table modes and repeat offsets.
func TestWalkZSTDBlocks(t *testing.T) {
	data := make([]byte, 700_000)
	rng := rand.New(rand.NewPCG(1, 2))
	for i := range data {
		if i > 5000 && rng.IntN(40) != 0 {
			data[i] = data[i-320*(1+i/90_000)]
		} else {
			data[i] = byte(rng.ExpFloat64() * 12)
		}
	}
	dcx, err := compressDCX(data, dcxFormatZSTD)
	if err != nil {
		t.Fatal(err)
	}
	blocks, err := walkZSTDBlocks(dcx[76:], math.MaxInt)
	if err != nil {
		t.Fatal(err)
	}
	compressed := 0
	for i, b := range blocks {
		if b.btype == 2 {
			compressed++
		}
		if i > 0 && b.outStart != blocks[i-1].outEnd {
			t.Errorf("block %d starts at %d, previous ends at %d", i, b.outStart, blocks[i-1].outEnd)
		}
	}
	if end := blocks[len(blocks)-1]; compressed < 3 || !end.last || end.outEnd != len(data) {
		t.Fatalf("%d compressed blocks, end %+v, want %d bytes", compressed, end, len(data))
	}
	if _, err := walkZSTDBlocks(dcx[76:len(dcx)-40], math.MaxInt); err == nil {
		t.Error("a truncated frame must be rejected")
	}
}

// readStrictZlib decodes the DFLT stream of dcx with a reader that requires the
// Adler-32 trailer and leaves nothing of the declared compressed size unread.
func readStrictZlib(dcx []byte) ([]byte, error) {
	size := int(binary.BigEndian.Uint32(dcx[32:36]))
	if size > len(dcx)-76 {
		return nil, fmt.Errorf("compressed size %d exceeds the data", size)
	}
	stream := bytes.NewReader(dcx[76 : 76+size])
	reader, err := zlib.NewReader(stream)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(reader)
	if err == nil && stream.Len() != 0 {
		err = fmt.Errorf("%d bytes left after the zlib stream", stream.Len())
	}
	return data, err
}

func TestCompressDCXWritesTheGamesDFLT(t *testing.T) {
	// Bytes 40-67 of the DCX header in the game's own regulation.
	gameHeader := []byte{
		'D', 'F', 'L', 'T', 0, 0, 0, 0x20, 9, 0, 0, 0, 0, 0,
		0, 0, 0x0F, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 0,
	}
	for name, data := range map[string][]byte{
		"data":  bytes.Repeat([]byte("regulation"), 20_000),
		"empty": {},
	} {
		t.Run(name, func(t *testing.T) {
			dcx, err := compressDCX(data, dcxFormatDFLT)
			if err != nil {
				t.Fatalf("compressDCX: %v", err)
			}
			if got, err := readStrictZlib(dcx); err != nil || !bytes.Equal(got, data) {
				t.Errorf("strict zlib read = %d bytes, %v, want %d", len(got), err, len(data))
			}
			if !bytes.Equal(dcx[76:78], []byte{0x78, 0xDA}) {
				t.Errorf("stream starts with % x, want 78 da", dcx[76:78])
			}
			if !bytes.Equal(dcx[40:68], gameHeader) {
				t.Errorf("header 40-67 = % x", dcx[40:68])
			}
		})
	}
}

// Released versions wrote DFLT without the Adler-32 trailer and with the window
// bits at byte 52. Such saves must still open and be rewritten correctly.
func TestNetworkParamsRepairOldDFLT(t *testing.T) {
	param := make([]byte, 0x400)
	param[0x2D] = 0x04
	binary.LittleEndian.PutUint64(param[0x48:], 0x60)
	bnd4 := syntheticBND4(0x30000,
		map[string][]byte{networkParamName: param},
		map[string]int{networkParamName: 0x10100})

	stream := bytes.NewBuffer([]byte{0x78, 0x9C})
	writer, err := flate.NewWriter(stream, flate.DefaultCompression)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write(bnd4); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	dcx, err := compressDCX(nil, dcxFormatDFLT)
	if err != nil {
		t.Fatalf("compressDCX: %v", err)
	}
	dcx = append(dcx[:76], stream.Bytes()...)
	binary.BigEndian.PutUint32(dcx[28:], uint32(len(bnd4)))
	binary.BigEndian.PutUint32(dcx[32:], uint32(stream.Len()))
	dcx[52], dcx[56] = 0x0F, 0
	if _, err := readStrictZlib(dcx); err == nil {
		t.Fatal("fixture: the old stream must lack its trailer")
	}

	ud11 := syntheticPS4UserData11(t, dcx)
	if _, err := ReadNetworkParams(ud11); err != nil {
		t.Fatalf("ReadNetworkParams on the old form: %v", err)
	}
	want := NetworkParamAggressiveReds()
	patched, err := PatchNetworkParams(ud11, want)
	if err != nil {
		t.Fatalf("PatchNetworkParams: %v", err)
	}
	if got, err := ReadNetworkParams(patched); err != nil || *got != want {
		t.Fatalf("read back = %+v, %v", got, err)
	}
	blob, _, _, err := extractRegulation(patched)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := readStrictZlib(blob)
	if err != nil {
		t.Fatalf("strict zlib read: %v", err)
	}
	if len(decoded) != len(bnd4) {
		t.Fatalf("regulation length = %d, want %d", len(decoded), len(bnd4))
	}
}

// zstdSegment is one hand-built block and the bytes it decodes to.
type zstdSegment struct{ block, plain []byte }

func rawSegment(plain []byte) zstdSegment {
	return zstdSegment{appendRawZSTDBlocks(nil, plain), plain}
}

// compressedBlock wraps a literals section in a compressed block with no sequences.
func compressedBlock(literals []byte) []byte {
	body := append(literals, 0)
	block := append(makeRawBlockHeader(len(body), false), body...)
	block[0] |= 2 << 1
	return block
}

// rawLiteralsSegment is a compressed block that carries no Huffman tree at all.
func rawLiteralsSegment(plain []byte) zstdSegment {
	header := binary.LittleEndian.AppendUint16(nil, uint16(1<<2|len(plain)<<4))
	return zstdSegment{compressedBlock(append(header, plain...)), plain}
}

// huffmanLiterals encodes a Huffman literals section: block type 2 with the tree
// in front of the streams, or 3 (treeless) with the streams alone.
func huffmanLiterals(kind int, four bool, size int, payload []byte) []byte {
	format, width, headerSize := 0, 10, 3
	switch largest := max(size, len(payload)); {
	case !four:
	case largest < 1<<10:
		format = 1
	case largest < 1<<14:
		format, width, headerSize = 2, 14, 4
	default:
		format, width, headerSize = 3, 18, 5
	}
	h := uint64(kind) | uint64(format)<<2 | uint64(size)<<4 | uint64(len(payload))<<(4+width)
	return append(binary.LittleEndian.AppendUint64(nil, h)[:headerSize], payload...)
}

// huffmanTable is one Huffman tree and the streams coded with it.
type huffmanTable struct {
	scratch huff0.Scratch
	four    bool
	tree    []byte
}

func (h *huffmanTable) compress(t *testing.T, plain []byte) []byte {
	t.Helper()
	compress := huff0.Compress1X
	if h.four {
		compress = huff0.Compress4X
	}
	h.scratch.Out = nil
	out, _, err := compress(plain, &h.scratch)
	if err != nil {
		t.Fatalf("huff0: %v", err)
	}
	return bytes.Clone(out)
}

// newHuffmanTable returns the table built from plain and the block that carries it.
func newHuffmanTable(t *testing.T, four bool, plain []byte) (*huffmanTable, zstdSegment) {
	t.Helper()
	h := &huffmanTable{four: four}
	out := h.compress(t, plain)
	h.tree = bytes.Clone(h.scratch.OutTable)
	h.scratch.Reuse = huff0.ReusePolicyMust
	return h, zstdSegment{compressedBlock(huffmanLiterals(2, four, len(plain), out)), plain}
}

// treeless returns a block that reuses the table, and the same block as it must
// look after it received a copy of the tree.
func (h *huffmanTable) treeless(t *testing.T, plain []byte) (zstdSegment, []byte) {
	t.Helper()
	streams := h.compress(t, plain)
	return zstdSegment{compressedBlock(huffmanLiterals(3, h.four, len(plain), streams)), plain},
		compressedBlock(huffmanLiterals(2, h.four, len(plain), slices.Concat(h.tree, streams)))
}

// skewedBytes returns n compressible bytes using all of base..base+15.
func skewedBytes(seed uint64, base byte, n int) []byte {
	rng := rand.New(rand.NewPCG(seed, 7))
	data := make([]byte, n)
	for i := range data {
		data[i] = base + byte(min(rng.ExpFloat64()*3, 15))
		if i < 16 {
			data[i] = base + byte(i)
		}
	}
	return data
}

// crowdedTreeless builds a treeless block of 1023 bytes whose streams still fit
// a 10-bit size field, but no longer do together with the tree.
func crowdedTreeless(t *testing.T, four bool) (tree, reuser zstdSegment, restored []byte) {
	t.Helper()
	n := 8192
	if !four {
		n = 1023 // the most a single stream can hold
	}
	source := skewedBytes(10, 0, n)
	for i := range n / 4 {
		source[i*4] = byte(16 + i%112) // rare symbols: a long tree and long codes
	}
	table, tree := newHuffmanTable(t, four, source)
	plain := skewedBytes(11, 0, 1023)
	for i := 0; len(table.compress(t, plain)) <= 1023-len(table.tree); i++ {
		plain[i] = byte(16 + i%112)
	}
	if n := len(table.compress(t, plain)); n > 1023 {
		t.Fatalf("fixture: streams of %d bytes", n)
	}
	reuser, restored = table.treeless(t, plain)
	return tree, reuser, restored
}

// joinZSTDSegments concatenates the blocks and marks the final one as last.
func joinZSTDSegments(segments []zstdSegment) (blocks, plain []byte) {
	for i, s := range segments {
		block := bytes.Clone(s.block)
		if i == len(segments)-1 {
			block[0] |= 1
		}
		blocks = append(blocks, block...)
		plain = append(plain, s.plain...)
	}
	return blocks, plain
}

// Replacing a block with a Huffman tree must not spread to the blocks that reuse
// the tree: the first of them receives a copy instead.
func TestPatchZSTDStreamKeepsHuffmanTree(t *testing.T) {
	const size = 4096
	raw := func(seed uint64) zstdSegment { return rawSegment(skewedBytes(seed, 0, size)) }

	// table is carried by the block "tree", which most cases patch.
	table, tree := newHuffmanTable(t, true, skewedBytes(1, 0, size))
	next, nextRestored := table.treeless(t, skewedBytes(2, 0, size))
	second, _ := table.treeless(t, skewedBytes(3, 0, size))
	single, singleTree := newHuffmanTable(t, false, skewedBytes(4, 0, 600))
	singleNext, singleRestored := single.treeless(t, skewedBytes(5, 0, 600))
	other, otherTree := newHuffmanTable(t, true, skewedBytes(6, 100, size))
	otherNext, otherRestored := other.treeless(t, skewedBytes(7, 100, size))
	// Both encodings of a tree description: 4-bit weights and FSE-compressed ones.
	if table.tree[0] < 128 || other.tree[0] >= 128 {
		t.Fatalf("fixture: tree descriptions start with %d and %d", table.tree[0], other.tree[0])
	}

	fourTree, fourNext, fourRestored := crowdedTreeless(t, true)
	if got := fourRestored[3] >> 2 & 3; fourNext.block[3]>>2&3 != 1 || got != 2 {
		t.Fatalf("fixture: size format %d, want a widening from 1 to 2", got)
	}
	fullTree, fullNext, _ := crowdedTreeless(t, false)

	// One literal, a 3-byte repeat of it, then the other literals. The second
	// block also repeats two symbol tables of the first.
	withSequence := func(s zstdSegment, sequences ...byte) zstdSegment {
		body := append(bytes.Clone(s.block[3:len(s.block)-1]), sequences...)
		block := append(makeRawBlockHeader(len(body), false), body...)
		block[0] |= 2 << 1
		return zstdSegment{block, slices.Concat(bytes.Repeat(s.plain[:1], 4), s.plain[1:])}
	}
	tables := withSequence(tree, 1, 1<<6|1<<4|1<<2, 1, 0, 0, 1)
	reusedTables := withSequence(next, 1, 3<<6|3<<4|1<<2, 0, 1)

	for _, tc := range []struct {
		name     string
		segments []zstdSegment
		from, to int            // segments that end up stored as Raw blocks
		patch    []int          // segments with a changed byte
		changed  map[int][]byte // other segments that must differ
	}{
		{
			name:     "next block reuses the tree",
			segments: []zstdSegment{raw(20), tree, next, raw(21), raw(22)},
			from:     1, to: 1, patch: []int{1},
			changed: map[int][]byte{2: nextRestored},
		},
		{
			name:     "single stream",
			segments: []zstdSegment{raw(20), singleTree, singleNext, raw(22)},
			from:     1, to: 1, patch: []int{1},
			changed: map[int][]byte{2: singleRestored},
		},
		{
			name: "later block reuses the tree, only the first one changes",
			segments: []zstdSegment{raw(20), tree, raw(21), rawLiteralsSegment(skewedBytes(23, 0, 500)),
				next, second, raw(22)},
			from: 1, to: 1, patch: []int{1},
			changed: map[int][]byte{4: nextRestored},
		},
		{
			name:     "the reusing block is the last one",
			segments: []zstdSegment{raw(20), tree, next},
			from:     1, to: 1, patch: []int{1},
			changed: map[int][]byte{2: nextRestored},
		},
		{
			name:     "two patched blocks, the latest tree wins",
			segments: []zstdSegment{raw(20), tree, otherTree, otherNext, raw(22)},
			from:     1, to: 2, patch: []int{1, 2},
			changed: map[int][]byte{3: otherRestored},
		},
		{
			name:     "four-stream header widens",
			segments: []zstdSegment{raw(20), fourTree, fourNext, raw(22)},
			from:     1, to: 1, patch: []int{1},
			changed: map[int][]byte{2: fourRestored},
		},
		{
			name:     "not lost: next Huffman block has its own tree",
			segments: []zstdSegment{raw(20), tree, otherTree, otherNext, raw(22)},
			from:     1, to: 1, patch: []int{1},
		},
		{
			name:     "not lost: patched block is Raw",
			segments: []zstdSegment{raw(20), tree, raw(21), next, raw(22)},
			from:     2, to: 2, patch: []int{2},
		},
		{
			name:     "not lost: patched block has raw literals",
			segments: []zstdSegment{raw(20), tree, rawLiteralsSegment(skewedBytes(23, 0, 500)), next, raw(22)},
			from:     2, to: 2, patch: []int{2},
		},
		{
			name:     "not lost: patched block is treeless itself",
			segments: []zstdSegment{raw(20), tree, next, second, raw(22)},
			from:     2, to: 2, patch: []int{2},
		},
		{
			name:     "fallback: no room in a single-stream size field",
			segments: []zstdSegment{raw(20), fullTree, fullNext, raw(22)},
			from:     1, to: 2, patch: []int{1},
		},
		{
			name:     "fallback: symbol tables are reused as well",
			segments: []zstdSegment{raw(20), tables, reusedTables, raw(22)},
			from:     1, to: 2, patch: []int{1},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			blocks, plain := joinZSTDSegments(tc.segments)
			dcx := zstdDCX(t, plain, blocks)
			if got, err := decompressDCX(dcx, dcxFormatZSTD); err != nil || !bytes.Equal(got, plain) {
				t.Fatalf("fixture does not decode: %v", err)
			}

			// The expected stream: the same segments, with the changes applied.
			patched := bytes.Clone(plain)
			want := slices.Clone(tc.segments)
			first, offset := 0, 0
			for i, s := range tc.segments {
				if slices.Contains(tc.patch, i) {
					if first == 0 {
						first = offset
					}
					patched[offset] ^= 0xFF
				}
				offset += len(s.plain)
			}
			for i, block := range tc.changed {
				want[i].block = block
			}
			start := plainLen(tc.segments[:tc.from])
			end := plainLen(tc.segments[:tc.to+1])
			want = slices.Concat(want[:tc.from], []zstdSegment{rawSegment(patched[start:end])}, want[tc.to+1:])
			wantBlocks, _ := joinZSTDSegments(want)
			wantDCX := zstdDCX(t, patched, wantBlocks)

			lastPatched := plainLen(tc.segments[:tc.patch[len(tc.patch)-1]])
			// Spare room, as in the save.
			got, err := patchZSTDStreamRawBlock(append(dcx, make([]byte, 1<<17)...), patched, first, lastPatched)
			if err != nil {
				t.Fatalf("patchZSTDStreamRawBlock: %v", err)
			}
			if decoded, err := decompressDCX(got, dcxFormatZSTD); err != nil || !bytes.Equal(decoded, patched) {
				t.Fatalf("result does not decode to the patched data: %v", err)
			}
			if !bytes.Equal(got[76:], wantDCX[76:]) {
				same := 0
				for same < min(len(got), len(wantDCX))-76 && got[76+same] == wantDCX[76+same] {
					same++
				}
				t.Errorf("stream grew from %d to %d bytes, want %d; first difference at %d",
					len(dcx)-76, len(got)-76, len(wantDCX)-76, same)
			}
		})
	}
}

// Regulation 1.17 needs both repairs at once: the block after the patched one
// reuses its Huffman tree and repeats the offset it introduced.
func TestPatchZSTDStreamKeepsTreeAndRepeatOffset(t *testing.T) {
	const size, offset = 4096, 0x800
	table, tree := newHuffmanTable(t, true, skewedBytes(1, 0, size))
	next, nextRestored := table.treeless(t, skewedBytes(2, 0, size))
	lead := rawSegment(skewedBytes(20, 0, size))
	history := bytes.Clone(lead.plain) // everything decoded so far

	// withMatch appends one sequence with RLE tables to a block without any: one
	// literal, then a 3-byte match at distance offset. The sequence holds the
	// offset code and the bitstream.
	withMatch := func(block, literals []byte, sequence ...byte) zstdSegment {
		body := append(bytes.Clone(block[3:len(block)-1]), 1, 1<<6|1<<4|1<<2, 1, sequence[0], 0)
		body = append(body, sequence[1:]...)
		result := append(makeRawBlockHeader(len(body), false), body...)
		result[0] |= 2 << 1
		at := len(history) + 1 - offset
		plain := slices.Concat(literals[:1], history[at:at+3], literals[1:])
		return zstdSegment{result, plain}
	}
	// Offset code 11: a new offset, stored as offset+3.
	patchedBlock := withMatch(tree.block, tree.plain, 11, (offset+3)&0xFF, (offset+3)>>8)
	history = append(history, patchedBlock.plain...)
	// Offset code 0 after a literal: "repeat the last offset".
	reuser := withMatch(next.block, next.plain, 0, 1)
	restored := withMatch(nextRestored, next.plain, 0, 1)
	history = append(history, reuser.plain...)
	trail := rawSegment(skewedBytes(22, 0, size))

	blocks, plain := joinZSTDSegments([]zstdSegment{lead, patchedBlock, reuser, trail})
	dcx := zstdDCX(t, plain, blocks)
	if got, err := decompressDCX(dcx, dcxFormatZSTD); err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("fixture does not decode: %v", err)
	}

	start, end := size, size+len(patchedBlock.plain)
	patched := bytes.Clone(plain)
	patched[start] ^= 0xFF
	// The replaced block: its first byte, the match that restores the offset,
	// and the rest.
	wantBlocks, _ := joinZSTDSegments([]zstdSegment{
		lead,
		rawSegment(patched[start : start+1]),
		{zstdMatchBlock(offset), patched[start+1 : start+4]},
		rawSegment(patched[start+4 : end]),
		{restored.block, reuser.plain},
		trail,
	})
	wantDCX := zstdDCX(t, patched, wantBlocks)

	got, err := patchZSTDStreamRawBlock(append(dcx, make([]byte, 1<<17)...), patched, start, start)
	if err != nil {
		t.Fatalf("patchZSTDStreamRawBlock: %v", err)
	}
	if decoded, err := decompressDCX(got, dcxFormatZSTD); err != nil || !bytes.Equal(decoded, patched) {
		t.Fatalf("result does not decode to the patched data: %v", err)
	}
	if !bytes.Equal(got[76:], wantDCX[76:]) {
		t.Errorf("stream is %d bytes, want %d", len(got)-76, len(wantDCX)-76)
	}
}

func plainLen(segments []zstdSegment) (n int) {
	for _, s := range segments {
		n += len(s.plain)
	}
	return n
}
