package core

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/klauspost/compress/zstd"
)

const (
	smallCell  = zstdDecompBlockSize
	smallCells = 12
)

// smallData returns table-like data: repeating records with a few random bytes
// and zero padding, where the 3-byte matches that restore repeat offsets live.
func smallData(cells int) []byte {
	rng := rand.New(rand.NewPCG(17, 1))
	data := make([]byte, cells*smallCell)
	for i := range data {
		switch field := i % 48; {
		case field < 3:
			data[i] = byte(rng.IntN(256))
		case field < 8:
			data[i] = 'a' + byte(rng.IntN(6))
		case field >= 32:
		default:
			data[i] = byte(field*5 + i/smallCell)
		}
	}
	return data
}

// linkedDCX is flushedDCX with an encoder that does not chain its symbol tables
// across blocks: later blocks still take matches and offsets from earlier ones.
func linkedDCX(t *testing.T, data []byte) []byte {
	t.Helper()
	var stream bytes.Buffer
	w, err := zstd.NewWriter(&stream, zstd.WithEncoderCRC(false), zstd.WithEncoderConcurrency(1),
		zstd.WithEncoderLevel(zstd.SpeedFastest), zstd.WithWindowSize(2*smallCell))
	if err != nil {
		t.Fatal(err)
	}
	for chunk := range slices.Chunk(data, smallCell) {
		if _, err := w.Write(chunk); err != nil {
			t.Fatal(err)
		}
		if err := w.Flush(); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	dcx, err := compressDCX(nil, dcxFormatZSTD)
	if err != nil {
		t.Fatal(err)
	}
	dcx = append(dcx[:76], stream.Bytes()...)
	binary.BigEndian.PutUint32(dcx[28:], uint32(len(data)))
	binary.BigEndian.PutUint32(dcx[32:], uint32(stream.Len()))
	return dcx
}

// roomyUserData11 leaves room for raw edits spanning several cells.
func roomyUserData11(t *testing.T, dcx []byte) []byte {
	t.Helper()
	return syntheticPS4UserData11(t, append(dcx, make([]byte, smallCells*smallCell)...))
}

// smallFrame splits the regulation of ud11 into DCX header, stream and blocks.
func smallFrame(t *testing.T, ud11 []byte) (header, stream []byte, blocks []zstdBlock) {
	t.Helper()
	blob, _, _, err := extractRegulation(ud11)
	if err != nil {
		t.Fatal(err)
	}
	stream = blob[76 : 76+binary.BigEndian.Uint32(blob[32:])]
	blocks, err = walkZSTDBlocks(stream, math.MaxInt)
	if err != nil {
		t.Fatal(err)
	}
	return blob[:76], stream, blocks
}

// repack runs the small path, or the raw path used by the older settings.
func repack(t *testing.T, ud11, data []byte, raw bool) ([]byte, error) {
	t.Helper()
	input := bytes.Clone(ud11)
	blob, iv, format, err := extractRegulation(ud11)
	if err != nil {
		t.Fatal(err)
	}
	blobBefore, dataBefore := bytes.Clone(blob), bytes.Clone(data)
	var out []byte
	if raw {
		current := unpackRegulation(t, ud11)
		first, last := -1, -1
		for i := range data {
			if data[i] != current[i] {
				if first < 0 {
					first = i
				}
				last = i
			}
		}
		out, err = repackRegulation(ud11, blob, data, iv, format, first, last)
	} else {
		out, err = repackRegulationSmall(ud11, blob, data, iv, format)
	}
	if !bytes.Equal(ud11, input) || !bytes.Equal(blob, blobBefore) || !bytes.Equal(data, dataBefore) {
		t.Fatal("an input was modified")
	}
	return out, err
}

// mustRepack also checks everything that holds after any successful edit.
func mustRepack(t *testing.T, ud11, data []byte, raw bool) []byte {
	t.Helper()
	out, err := repack(t, ud11, data, raw)
	if err != nil {
		t.Fatalf("repack (raw %v): %v", raw, err)
	}
	assertRegulation(t, out, data)

	oldHeader, oldStream, oldBlocks := smallFrame(t, ud11)
	header, stream, blocks := smallFrame(t, out)
	if len(out) != len(ud11) || !bytes.Equal(out[:ud11UnkSize+16], ud11[:ud11UnkSize+16]) {
		t.Fatal("length, UserData11 header or IV changed")
	}
	if !bytes.Equal(header[:32], oldHeader[:32]) || !bytes.Equal(header[36:], oldHeader[36:]) {
		t.Fatal("DCX header changed outside the compressed size")
	}
	if !bytes.Equal(stream[:blocks[0].streamStart], oldStream[:oldBlocks[0].streamStart]) {
		t.Fatal("frame header changed")
	}
	for i, b := range blocks {
		if b.outEnd-b.outStart > smallCell || b.streamEnd-b.streamStart > 3+smallCell {
			t.Fatalf("block %d is larger than a cell: %+v", i, b)
		}
		if b.last != (i == len(blocks)-1) {
			t.Fatalf("block %d of %d: last = %v", i, len(blocks), b.last)
		}
	}
	if end := blocks[len(blocks)-1]; end.streamEnd != len(stream) || end.outEnd != len(data) {
		t.Fatalf("frame ends at %+v", end)
	}
	return out
}

// changedBlocks lists the start of every old block that out no longer holds
// byte for byte at the same place of the decoded data.
func changedBlocks(t *testing.T, ud11, out []byte) (starts []int) {
	t.Helper()
	_, oldStream, oldBlocks := smallFrame(t, ud11)
	_, stream, blocks := smallFrame(t, out)
	kept := map[[2]int]string{}
	for _, b := range blocks {
		kept[[2]int{b.outStart, b.outEnd}] = string(stream[b.streamStart:b.streamEnd])
	}
	for _, b := range oldBlocks {
		if kept[[2]int{b.outStart, b.outEnd}] != string(oldStream[b.streamStart:b.streamEnd]) {
			starts = append(starts, b.outStart)
		}
	}
	return starts
}

func flipped(data []byte, offsets ...int) []byte {
	out := bytes.Clone(data)
	for _, off := range offsets {
		out[off] ^= 0x5A
	}
	return out
}

func TestRepackRegulationSmallChanges(t *testing.T) {
	data := smallData(smallCells)
	for _, fixture := range []struct {
		name string
		dcx  []byte
		// Extra cells a compressed frame may drag along behind a changed one.
		slack int
	}{
		{"independent blocks", rawBlockDCX(t, data, smallCell), 0},
		{"linked blocks", linkedDCX(t, data), maxExtraZSTDCells},
		{"blocks across cell borders", rawBlockDCX(t, data, 3*smallCell/4), 3},
	} {
		ud11 := syntheticPS4UserData11(t, fixture.dcx)
		for _, tc := range []struct {
			name    string
			offsets []int
		}{
			{"one cell", []int{2*smallCell + 100, 2*smallCell + 4000}},
			{"across a border", []int{4*smallCell - 1, 4 * smallCell}},
			{"distant cells", []int{smallCell + 7, 5*smallCell + 9, 9*smallCell + 11}},
			{"first cell", []int{0x40}},
		} {
			t.Run(fixture.name+"/"+tc.name, func(t *testing.T) {
				out := mustRepack(t, ud11, flipped(data, tc.offsets...), false)
				cells := map[int]bool{}
				for _, off := range tc.offsets {
					for i := range fixture.slack + 1 {
						cells[off/smallCell+i] = true
						if fixture.name == "blocks across cell borders" {
							cells[off/smallCell-i] = true
						}
					}
				}
				_, before, _ := smallFrame(t, ud11)
				_, after, _ := smallFrame(t, out)
				// Raw blocks would mean that the small path was not taken:
				// compressed ones shrink a raw frame and barely grow a linked one.
				limit := 0
				if fixture.name == "linked blocks" {
					limit = smallCell / 4
				}
				if len(after)-len(before) >= limit {
					t.Errorf("frame grew by %d bytes", len(after)-len(before))
				}
				for _, start := range changedBlocks(t, ud11, out) {
					if !cells[start/smallCell] {
						t.Errorf("block at %#x (cell %d) was rewritten", start, start/smallCell)
					}
				}
			})
		}
	}
}

// The only other block that may change is the first later one that reuses the
// Huffman tree of a replaced block: it receives a copy of that tree.
func TestRepackRegulationSmallCopiesHuffmanTree(t *testing.T) {
	table, tree := newHuffmanTable(t, true, skewedBytes(1, 0, smallCell))
	next, restored := table.treeless(t, skewedBytes(2, 0, smallCell))
	raw := func(seed uint64) zstdSegment { return rawSegment(skewedBytes(seed, 0, smallCell)) }
	blocks, plain := joinZSTDSegments([]zstdSegment{raw(3), tree, raw(4), next, raw(5), raw(6)})
	ud11 := syntheticPS4UserData11(t, zstdDCX(t, plain, blocks))
	assertRegulation(t, ud11, plain)

	// A tree defined before the replaced cell must survive it.
	between := mustRepack(t, ud11, flipped(plain, 2*smallCell+10), false)
	if got := changedBlocks(t, ud11, between); !slices.Equal(got, []int{2 * smallCell}) {
		t.Errorf("behind the tree: rewritten blocks start at %#x", got)
	}

	out := mustRepack(t, ud11, flipped(plain, smallCell+10), false)
	got := changedBlocks(t, ud11, out)
	if !slices.Equal(got, []int{smallCell, 3 * smallCell}) {
		t.Fatalf("rewritten blocks start at %#x", got)
	}
	_, stream, newBlocks := smallFrame(t, out)
	i := slices.IndexFunc(newBlocks, func(b zstdBlock) bool { return b.outStart == 3*smallCell })
	if !bytes.Equal(stream[newBlocks[i].streamStart:newBlocks[i].streamEnd], restored) {
		t.Error("the reusing block is not its old self with the tree added")
	}
}

// A later block that repeats an offset of the replaced cell must keep working
// without being rewritten itself.
func TestRepackRegulationSmallRestoresRepeatOffset(t *testing.T) {
	const offset, matchAt = 0x800, smallCell + 0x200
	plain := skewedBytes(40, 0, 5*smallCell)
	for cell := range 2 {
		clear(plain[(cell+1)*smallCell-0x2000 : (cell+1)*smallCell])
	}
	copy(plain[matchAt:], plain[matchAt-offset:matchAt-offset+3])
	// One literal, then 3 bytes at "the last offset used".
	const after = 2 * smallCell
	copy(plain[after+1:], plain[after+1-offset:after+4-offset])
	repeat := []byte{1 << 3, plain[after], 1, 1<<6 | 1<<4 | 1<<2, 1, 0, 0, 1}
	block := append(makeRawBlockHeader(len(repeat), false), repeat...)
	block[0] |= 2 << 1
	blocks, joined := joinZSTDSegments([]zstdSegment{
		rawSegment(plain[:smallCell]),
		rawSegment(plain[smallCell:matchAt]),
		{zstdMatchBlock(offset), plain[matchAt : matchAt+3]},
		rawSegment(plain[matchAt+3 : after]),
		{block, plain[after : after+4]},
		rawSegment(plain[after+4 : 3*smallCell]),
		rawSegment(plain[3*smallCell : 4*smallCell]),
		rawSegment(plain[4*smallCell:]),
	})
	ud11 := syntheticPS4UserData11(t, zstdDCX(t, joined, blocks))
	assertRegulation(t, ud11, plain)

	out := mustRepack(t, ud11, flipped(plain, smallCell+100), false)
	for _, start := range changedBlocks(t, ud11, out) {
		if start/smallCell != 1 {
			t.Errorf("block at %#x was rewritten", start)
		}
	}
}

func TestRepackRegulationSmallRepeatedEdits(t *testing.T) {
	data := smallData(smallCells)
	for name, dcx := range map[string][]byte{
		"independent": rawBlockDCX(t, data, smallCell),
		"linked":      linkedDCX(t, data),
	} {
		t.Run(name, func(t *testing.T) {
			ud11 := syntheticPS4UserData11(t, dcx)
			var sizes []int
			current := data
			for i := range 4 {
				current = flipped(current, 3*smallCell+i*13)
				ud11 = mustRepack(t, ud11, current, false)
				_, stream, _ := smallFrame(t, ud11)
				sizes = append(sizes, len(stream))
			}
			if slices.Max(sizes)-sizes[0] > smallCell/4 {
				t.Errorf("editing one cell again keeps growing: %v", sizes)
			}
			mustRepack(t, ud11, data, false) // back to default
		})
	}
}

// Older settings store raw blocks; both kinds of edit must work on each other.
func TestRepackRegulationSmallAndRawPaths(t *testing.T) {
	data := smallData(smallCells)
	for name, dcx := range map[string][]byte{
		"independent": rawBlockDCX(t, data, smallCell),
		"linked":      linkedDCX(t, data),
	} {
		for _, rawFirst := range []bool{true, false} {
			order := map[bool]string{true: "raw then small", false: "small then raw"}[rawFirst]
			t.Run(name+"/"+order, func(t *testing.T) {
				ud11 := roomyUserData11(t, dcx)
				one := flipped(data, 2*smallCell+50, 3*smallCell+50)
				two := flipped(one, 2*smallCell+900, 7*smallCell+1)
				ud11 = mustRepack(t, ud11, one, rawFirst)
				ud11 = mustRepack(t, ud11, two, !rawFirst)
				ud11 = mustRepack(t, ud11, data, rawFirst)
				mustRepack(t, ud11, one, !rawFirst)
			})
		}
	}
}

func TestRepackRegulationSmallIsSmall(t *testing.T) {
	data := smallData(smallCells)
	want := flipped(data, 2*smallCell+1, 6*smallCell+1)
	ud11 := roomyUserData11(t, linkedDCX(t, data))
	size := func(ud11 []byte) int {
		_, stream, _ := smallFrame(t, ud11)
		return len(stream)
	}
	small := size(mustRepack(t, ud11, want, false)) - size(ud11)
	raw := size(mustRepack(t, ud11, want, true)) - size(ud11)
	t.Logf("growth: small %d bytes, raw %d bytes", small, raw)
	if small > smallCell/4 || small > raw/4 {
		t.Errorf("small path grew the frame by %d bytes, raw path by %d", small, raw)
	}
}

// A nearly full save still takes a change when the next cell is an old raw block:
// storing that one compressed as well frees the room the change needs.
func TestRepackRegulationSmallReclaimsRawNeighbour(t *testing.T) {
	data := smallData(smallCells)
	// Every cell is raw, except cell 2 after this edit.
	edited := flipped(data, 2*smallCell+50)
	header, stream, _ := smallFrame(t, mustRepack(t, syntheticPS4UserData11(t, rawBlockDCX(t, data, smallCell)), edited, false))
	const room = smallCell / 3
	dcx := slices.Concat(header, stream)
	encrypted, err := encryptRegulation(dcx, make([]byte, 16), (len(dcx)+room)&^15)
	if err != nil {
		t.Fatal(err)
	}
	ud11 := append(make([]byte, ud11UnkSize), encrypted...)

	want := bytes.Clone(edited)
	rng := rand.New(rand.NewPCG(6, 6))
	// The edges keep the matches that restore the repeat offsets.
	for i := 2*smallCell + 2048; i < 3*smallCell-2048; i++ {
		want[i] = byte(rng.IntN(256))
	}
	if _, err := repack(t, ud11, want, true); !errors.Is(err, errRegulationNoRoom) {
		t.Fatalf("fixture: the changed cell alone must not fit, got %v", err)
	}
	out := mustRepack(t, ud11, want, false)
	if got := changedBlocks(t, ud11, out); !slices.Contains(got, 3*smallCell) {
		t.Errorf("the raw neighbour was kept, rewritten blocks start at %#x", got)
	}
}

func TestRepackRegulationSmallNoChange(t *testing.T) {
	data := smallData(smallCells)
	ud11 := syntheticPS4UserData11(t, linkedDCX(t, data))
	if out := mustRepack(t, ud11, bytes.Clone(data), false); !bytes.Equal(out, ud11) {
		t.Error("the save changed although the data did not")
	}
}

// tableChain stores a block with its own symbol tables followed by blocks that
// reuse them, too long a dependency for the compressed replacement.
func tableChain(reusers int) (blocks, plain []byte) {
	const literals, offset = smallCell - 3, 0x800
	history := skewedBytes(30, 0, smallCell)
	segments := []zstdSegment{rawSegment(bytes.Clone(history))}
	for i := range reusers + 1 {
		lit := skewedBytes(uint64(31+i), 0, literals)
		header := binary.LittleEndian.AppendUint32(nil, 3<<2|literals<<4)[:3]
		body := append(header, lit...)
		if i == 0 {
			body = append(body, 1, 1<<6|1<<4|1<<2, 1, 11, 0) // one sequence, RLE tables
		} else {
			body = append(body, 1, 3<<6|3<<4|3<<2) // the same tables again
		}
		body = append(body, (offset+3)&0xFF, (offset+3)>>8)
		block := append(makeRawBlockHeader(len(body), false), body...)
		block[0] |= 2 << 1
		at := len(history) + 1 - offset
		out := slices.Concat(lit[:1], history[at:at+3], lit[1:])
		history = append(history, out...)
		segments = append(segments, zstdSegment{block, out})
	}
	for i := range 2 {
		segments = append(segments, rawSegment(skewedBytes(uint64(50+i), 0, smallCell)))
	}
	return joinZSTDSegments(segments)
}

func TestRepackRegulationSmallFallsBackToRaw(t *testing.T) {
	const reusers = maxExtraZSTDCells + 2
	blocks, plain := tableChain(reusers)
	dcx := zstdDCX(t, plain, blocks)
	ud11 := syntheticPS4UserData11(t, append(dcx, make([]byte, 8*smallCell)...))
	assertRegulation(t, ud11, plain)
	want := flipped(plain, smallCell+100)

	blob, _, _, err := extractRegulation(ud11)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok := patchZSTDStreamSmallBlocks(blob, plain, want, smallCell, 2*smallCell); ok {
		t.Fatal("fixture: the compressed replacement must fail")
	}
	out := mustRepack(t, ud11, want, false)
	_, _, newBlocks := smallFrame(t, out)
	for _, b := range newBlocks {
		if cell := b.outStart / smallCell; cell >= 1 && cell <= reusers+1 && b.btype != 0 {
			t.Errorf("cell %d is not stored raw: %+v", cell, b)
		}
	}
}

func TestRepackRegulationSmallRefuses(t *testing.T) {
	data := smallData(smallCells)
	dcx := linkedDCX(t, data)

	// tight leaves no spare room behind the frame.
	encrypted, err := encryptRegulation(dcx, make([]byte, 16), (len(dcx)+15)&^15)
	if err != nil {
		t.Fatal(err)
	}
	tight := append(make([]byte, ud11UnkSize), encrypted...)
	noise := bytes.Clone(data)
	rng := rand.New(rand.NewPCG(5, 5))
	for i := 2 * smallCell; i < 3*smallCell; i++ {
		noise[i] = byte(rng.IntN(256))
	}
	if out, err := repack(t, tight, noise, false); out != nil || !errors.Is(err, errRegulationNoRoom) {
		t.Errorf("no room: %d bytes, %v", len(out), err)
	}

	roomy := syntheticPS4UserData11(t, dcx)
	dflt, err := compressDCX(data, dcxFormatDFLT)
	if err != nil {
		t.Fatal(err)
	}
	pc := append(make([]byte, ud11MD5Size), roomy...)
	copy(pc[ud11MD5Size:], " GER")
	for name, tc := range map[string]struct {
		ud11, data []byte
	}{
		"DFLT":            {syntheticPS4UserData11(t, dflt), flipped(data, smallCell)},
		"PC layout":       {pc, flipped(data, smallCell)},
		"shorter data":    {roomy, data[:len(data)-1]},
		"longer data":     {roomy, append(bytes.Clone(data), 0)},
		"last block data": {syntheticPS4UserData11(t, rawBlockDCX(t, data, smallCell)), flipped(data, len(data)-1)},
	} {
		if out, err := repack(t, tc.ud11, tc.data, false); out != nil || err == nil {
			t.Errorf("%s: %d bytes, %v", name, len(out), err)
		}
	}
}

func TestRepackRegulationSmallRandomEdits(t *testing.T) {
	data := smallData(smallCells)
	ud11 := roomyUserData11(t, linkedDCX(t, data))
	rng := rand.New(rand.NewPCG(2026, 12))
	current := bytes.Clone(data)
	for round := range 24 {
		want := bytes.Clone(current)
		for range 1 + rng.IntN(3) {
			n := 1 + rng.IntN(200)
			// The frame's last cell is never replaced.
			off := rng.IntN((smallCells-1)*smallCell - n)
			if rng.IntN(3) == 0 {
				copy(want[off:off+n], data[off:])
				continue
			}
			for i := range n {
				want[off+i] = byte(rng.IntN(256))
			}
		}
		raw := round%8 == 7 && !bytes.Equal(want, current)
		// The raw path cannot replace the first block.
		if raw {
			copy(want[:smallCell], current)
		}
		ud11 = mustRepack(t, ud11, want, raw && !bytes.Equal(want, current))
		current = want
	}
	mustRepack(t, ud11, data, false)
}
