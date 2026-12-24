package core

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"hash/adler32"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

// documentedColours mirrors the palette table in docs/tickets.md.
var documentedColours = []SummonColour{
	{"orange", "Orange (default)", [3]int{200, 120, 80}, [3]int{0, 65, 95}},
	{"green", "Green", [3]int{80, 210, 90}, [3]int{78, 0, 72}},
	{"grey", "Grey", [3]int{170, 170, 170}, [3]int{0, 0, 0}},
	{"turquoise", "Turquoise", [3]int{0, 190, 200}, [3]int{120, 6, 0}},
	{"pink", "Pink", [3]int{255, 110, 210}, [3]int{0, 87, 27}},
	{"yellow", "Yellow", [3]int{235, 215, 60}, [3]int{0, 12, 105}},
}

var vanillaSummonRGB = []byte{200, 120, 80, 0, 65, 95}

const (
	synthNetworkOff = 0x10100
	synthPhantomOff = 0x21000 // a later ZSTD block than NetworkParam
)

// synthPhantom describes the PhantomParam of a synthetic regulation.
type synthPhantom struct {
	file, paramType string
	firstRow        int32
	stride          int
}

var goodPhantom = synthPhantom{phantomParamName, "PHANTOM_PARAM_ST", 60, 56}

// bnd4 builds 11 rows (60-70 by default) with vanilla orange in the second one
// and returns the archive and the offset of that row's colour bytes, computed
// from literal layout numbers rather than the production constants.
func (p synthPhantom) bnd4() ([]byte, int) {
	const rows = 11
	row := 0
	phantom := syntheticParam(p.paramType, p.firstRow, rows, p.stride, func(data []byte) {
		for i := range data {
			data[i] = byte(row*7 + i + 1)
		}
		if row == 1 {
			copy(data[0x14:], vanillaSummonRGB)
		}
		row++
	})
	network := make([]byte, 0x400)
	network[0x2D] = 0x04
	network[0x48] = 0x60

	// One more block follows PhantomParam: the frame's last block is never replaced.
	bnd4 := syntheticBND4(0x40000,
		map[string][]byte{networkParamName: network, p.file: phantom},
		map[string]int{networkParamName: synthNetworkOff, p.file: synthPhantomOff})
	firstRowOff := 0x40 + rows*24 + 0x40
	return bnd4, synthPhantomOff + firstRowOff + p.stride + 0x14
}

func summonUserData11(t *testing.T, bnd4 []byte) []byte {
	t.Helper()
	return syntheticPS4UserData11(t, rawBlockDCX(t, bnd4, zstdDecompBlockSize))
}

// asPCUserData11 stores a PS4 UserData11 the way a PC save does: with the " GER"
// header and an MD5 in front.
func asPCUserData11(ps4 []byte) []byte {
	block := bytes.Clone(ps4)
	copy(block, " GER")
	return userData11For(block, PlatformPC)
}

// assertPCPatchMatchesPS4 applies one change to a save stored as PC and as PS4.
// Both must hold the same game data, and the PC file must stay valid.
func assertPCPatchMatchesPS4(t *testing.T, ps4 []byte, patch func(ud11 []byte) ([]byte, error)) []byte {
	t.Helper()
	fromPS4, err := patch(ps4)
	if err != nil {
		t.Fatalf("patch PS4: %v", err)
	}
	pc := asPCUserData11(ps4)
	original := bytes.Clone(pc)
	patched, err := patch(pc)
	if err != nil {
		t.Fatalf("patch PC: %v", err)
	}
	if !bytes.Equal(pc, original) {
		t.Error("input was modified")
	}
	if bytes.Equal(patched, original) {
		t.Error("nothing was changed")
	}
	const header = ud11MD5Size + ud11UnkSize
	if len(patched) != len(original) || !bytes.Equal(patched[ud11MD5Size:header], original[ud11MD5Size:header]) {
		t.Errorf("length = %d, want %d, or the header changed", len(patched), len(original))
	}
	if sum := ComputeMD5(patched[ud11MD5Size:]); !bytes.Equal(patched[:ud11MD5Size], sum[:]) {
		t.Error("the MD5 does not match the patched regulation")
	}
	assertRegulation(t, patched, unpackRegulation(t, fromPS4))
	return patched
}

func unpackRegulation(t *testing.T, ud11 []byte) []byte {
	t.Helper()
	blob, _, format, err := extractRegulation(ud11)
	if err != nil {
		t.Fatalf("extractRegulation: %v", err)
	}
	bnd4, err := decompressDCX(blob, format)
	if err != nil {
		t.Fatalf("decompressDCX: %v", err)
	}
	return bnd4
}

func patchColour(t *testing.T, ud11 []byte, id string) []byte {
	t.Helper()
	original := bytes.Clone(ud11)
	patched, err := PatchSummonColour(ud11, id)
	if err != nil {
		t.Fatalf("PatchSummonColour(%q): %v", id, err)
	}
	if !bytes.Equal(ud11, original) {
		t.Fatalf("%q: input was modified", id)
	}
	if len(patched) != len(ud11) || !bytes.Equal(patched[:ud11UnkSize], ud11[:ud11UnkSize]) {
		t.Fatalf("%q: length or UserData11 header changed", id)
	}
	return patched
}

func assertColour(t *testing.T, ud11 []byte, want string) {
	t.Helper()
	if got, err := ReadSummonColour(ud11); err != nil || got != want {
		t.Fatalf("ReadSummonColour = %q, %v, want %q", got, err, want)
	}
}

// assertRegulation reports the first BND4 offsets that differ from want.
func assertRegulation(t *testing.T, ud11, want []byte) {
	t.Helper()
	got := unpackRegulation(t, ud11)
	if len(got) != len(want) {
		t.Fatalf("regulation length = %d, want %d", len(got), len(want))
	}
	var diff []int
	for i := range got {
		if got[i] != want[i] && len(diff) < 12 {
			diff = append(diff, i)
		}
	}
	if len(diff) != 0 {
		t.Fatalf("regulation differs from the expected one at %#x", diff)
	}
}

func TestPatchSummonColourChangesOnlyRow61(t *testing.T) {
	bnd4, colourAt := goodPhantom.bnd4()
	vanilla := summonUserData11(t, bnd4)
	assertColour(t, vanilla, "orange")

	for _, c := range documentedColours {
		t.Run(c.ID, func(t *testing.T) {
			want := bytes.Clone(bnd4)
			for i := range 3 {
				want[colourAt+i] = byte(c.Edge[i])
				want[colourAt+3+i] = byte(c.Front[i])
			}
			patched := patchColour(t, vanilla, c.ID)
			assertColour(t, patched, c.ID)
			assertRegulation(t, patched, want)

			restored := patchColour(t, patched, "orange")
			assertColour(t, restored, "orange")
			assertRegulation(t, restored, bnd4)
		})
	}
}

func TestReadSummonColourCustom(t *testing.T) {
	bnd4, colourAt := goodPhantom.bnd4()
	for i := range vanillaSummonRGB {
		changed := bytes.Clone(bnd4)
		changed[colourAt+i]++
		assertColour(t, summonUserData11(t, changed), "custom")
	}
}

func TestSummonColourAndNetworkPresetSurviveEachOther(t *testing.T) {
	bnd4, _ := goodPhantom.bnd4()
	vanilla := summonUserData11(t, bnd4)
	preset := NetworkParamAggressiveReds()

	patchPreset := func(t *testing.T, ud11 []byte) []byte {
		t.Helper()
		patched, err := PatchNetworkParams(ud11, preset)
		if err != nil {
			t.Fatalf("PatchNetworkParams: %v", err)
		}
		return patched
	}

	colourFirst := patchPreset(t, patchColour(t, vanilla, "green"))
	presetFirst := patchColour(t, patchPreset(t, vanilla), "green")

	for name, ud11 := range map[string][]byte{"colour first": colourFirst, "preset first": presetFirst} {
		t.Run(name, func(t *testing.T) {
			assertColour(t, ud11, "green")
			if got, err := ReadNetworkParams(ud11); err != nil || *got != preset {
				t.Fatalf("ReadNetworkParams = %+v, %v", got, err)
			}
		})
	}
	assertRegulation(t, colourFirst, unpackRegulation(t, presetFirst))
}

func TestSummonColourOnPC(t *testing.T) {
	bnd4, _ := goodPhantom.bnd4()
	patched := assertPCPatchMatchesPS4(t, summonUserData11(t, bnd4), func(ud11 []byte) ([]byte, error) {
		return PatchSummonColour(ud11, "green")
	})
	if id, err := ReadSummonColour(patched); id != "green" || err != nil {
		t.Errorf("read = %q, %v", id, err)
	}
}

func TestSummonColourRefusals(t *testing.T) {
	ps4 := func(p synthPhantom) []byte {
		bnd4, _ := p.bnd4()
		return summonUserData11(t, bnd4)
	}
	with := func(change func(*synthPhantom)) []byte {
		p := goodPhantom
		change(&p)
		return ps4(p)
	}

	for _, tc := range []struct {
		name, wantErr string
		ud11          []byte
	}{
		{"empty UserData11", "too short", nil},
		{"no PhantomParam", "not found", with(func(p *synthPhantom) { p.file = "Other.param" })},
		{"missing row 61", "no row 61", with(func(p *synthPhantom) { p.firstRow = 62 })},
		{"wrong param type", "unexpected type or layout", with(func(p *synthPhantom) { p.paramType = "OTHER_PARAM_ST" })},
		{"wrong stride", "unexpected type or layout", with(func(p *synthPhantom) { p.stride = 60 })},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := bytes.Clone(tc.ud11)
			id, err := ReadSummonColour(tc.ud11)
			if id != "" || err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("read = %q, %v, want error %q", id, err, tc.wantErr)
			}
			patched, err := PatchSummonColour(tc.ud11, "green")
			if patched != nil || err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("patch = %d bytes, %v, want error %q", len(patched), err, tc.wantErr)
			}
			if !bytes.Equal(tc.ud11, original) {
				t.Error("input was modified")
			}
		})
	}

	valid := ps4(goodPhantom)
	original := bytes.Clone(valid)
	for _, id := range []string{"", "red", "Green", summonColourCustom} {
		patched, err := PatchSummonColour(valid, id)
		if patched != nil || err == nil || !strings.Contains(err.Error(), "unknown summon colour") {
			t.Errorf("patch %q = %d bytes, %v", id, len(patched), err)
		}
	}
	if !bytes.Equal(valid, original) {
		t.Error("input was modified by an unknown ID")
	}
}

func TestSummonColourPalette(t *testing.T) {
	palette := SummonColourPalette()
	if !slices.Equal(palette, documentedColours) {
		t.Fatalf("palette = %+v", palette)
	}
	palette[0].ID, palette[0].Edge[0] = "changed", 1
	if again := SummonColourPalette(); !slices.Equal(again, documentedColours) {
		t.Fatalf("changing the returned slice changed the palette: %+v", again[0])
	}

	got, err := json.Marshal(SummonColourPalette()[0])
	const want = `{"id":"orange","label":"Orange (default)","edge":[200,120,80],"front":[0,65,95]}`
	if err != nil || string(got) != want {
		t.Fatalf("JSON = %s, %v", got, err)
	}
}

// phantomIndexEnd is where the header and row index of the 11-row param end.
const phantomIndexEnd = 0x40 + 11*24

func setPhantomRowOffsets(bnd4 []byte, first uint64) {
	for i := range 11 {
		binary.LittleEndian.PutUint64(bnd4[synthPhantomOff+0x40+i*24+8:], first+uint64(i*56))
	}
}

// phantomRowsFrom moves the rows to start at first, which must not lie past
// their original place, and keeps the type name behind them.
func phantomRowsFrom(first int) []byte {
	bnd4, _ := goodPhantom.bnd4()
	param := bnd4[synthPhantomOff:]
	const rowsLen, oldFirst = 11 * 56, phantomIndexEnd + 0x40
	copy(param[first:], param[oldFirst:oldFirst+rowsLen])
	typeOff := first + rowsLen
	clear(param[typeOff : oldFirst+rowsLen])
	copy(param[typeOff:], "PHANTOM_PARAM_ST")
	binary.LittleEndian.PutUint64(param[paramOffParamTypeOff:], uint64(typeOff))
	setPhantomRowOffsets(bnd4, uint64(first))
	return bnd4
}

func TestSummonColourRejectsRowsOutsideTheDataArea(t *testing.T) {
	withOffsets := func(first uint64) []byte {
		bnd4, _ := goodPhantom.bnd4()
		setPhantomRowOffsets(bnd4, first)
		return bnd4
	}
	for _, tc := range []struct {
		name string
		bnd4 []byte
	}{
		{"offset near MaxInt64", withOffsets(math.MaxInt64 - 10)},
		{"rows over the header", withOffsets(0)},
		{"one byte inside the row index", phantomRowsFrom(phantomIndexEnd - 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ud11 := summonUserData11(t, tc.bnd4)
			original := bytes.Clone(ud11)
			const want = "unexpected type or layout"
			if id, err := ReadSummonColour(ud11); id != "" || err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("read = %q, %v", id, err)
			}
			if patched, err := PatchSummonColour(ud11, "green"); patched != nil || err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("patch = %d bytes, %v", len(patched), err)
			}
			if !bytes.Equal(ud11, original) {
				t.Error("input was modified")
			}
		})
	}
}

func TestSummonColourAcceptsRowsRightAfterTheRowIndex(t *testing.T) {
	bnd4 := phantomRowsFrom(phantomIndexEnd)
	ud11 := summonUserData11(t, bnd4)
	assertColour(t, ud11, "orange")

	want := bytes.Clone(bnd4)
	copy(want[synthPhantomOff+phantomIndexEnd+56+0x14:], []byte{80, 210, 90, 78, 0, 72})
	assertRegulation(t, patchColour(t, ud11, "green"), want)
}

// flushedDCX compresses bnd4 with one block per 64 KiB, as the game's files are
// built. The frame has no checksum, so single blocks can be replaced.
func flushedDCX(t *testing.T, bnd4 []byte) []byte {
	t.Helper()
	var stream bytes.Buffer
	enc, err := zstd.NewWriter(&stream, zstd.WithEncoderCRC(false), zstd.WithEncoderConcurrency(1))
	if err != nil {
		t.Fatalf("zstd.NewWriter: %v", err)
	}
	for chunk := range slices.Chunk(bnd4, zstdDecompBlockSize) {
		if _, err := enc.Write(chunk); err != nil {
			t.Fatalf("zstd write: %v", err)
		}
		if err := enc.Flush(); err != nil {
			t.Fatalf("zstd flush: %v", err)
		}
	}
	if err := enc.Close(); err != nil {
		t.Fatalf("zstd close: %v", err)
	}
	dcx, err := compressDCX(nil, dcxFormatZSTD)
	if err != nil {
		t.Fatalf("compressDCX: %v", err)
	}
	dcx = append(dcx[:76], stream.Bytes()...)
	binary.BigEndian.PutUint32(dcx[28:], uint32(len(bnd4)))
	binary.BigEndian.PutUint32(dcx[32:], uint32(stream.Len()))
	return dcx
}

// assertCompressedAt fails unless compressed blocks hold both ends of the colour.
func assertCompressedAt(t *testing.T, dcx []byte, colourAt int) {
	t.Helper()
	blocks, err := walkZSTDBlocks(dcx[76:], math.MaxInt)
	if err != nil {
		t.Fatalf("walkZSTDBlocks: %v", err)
	}
	for _, off := range []int{colourAt, colourAt + 5} {
		i := slices.IndexFunc(blocks, func(b zstdBlock) bool { return off >= b.outStart && off < b.outEnd })
		if i < 0 || blocks[i].btype != 2 {
			t.Fatalf("fixture: offset %#x is not in a compressed block", off)
		}
	}
}

func TestPatchSummonColourStoredColourKeepsTheBytes(t *testing.T) {
	bnd4, colourAt := goodPhantom.bnd4()
	dcx := flushedDCX(t, bnd4)
	assertCompressedAt(t, dcx, colourAt)
	ud11 := syntheticPS4UserData11(t, dcx)

	// The fixture is only useful if repacking the same data changes the bytes.
	blob, iv, format, err := extractRegulation(ud11)
	if err != nil {
		t.Fatalf("extractRegulation: %v", err)
	}
	repacked, err := repackRegulation(ud11, blob, bnd4, iv, format, colourAt, colourAt+5)
	if err != nil || bytes.Equal(repacked, ud11) {
		t.Fatalf("fixture: repack must change the bytes, err = %v", err)
	}

	assertStoredColourKept(t, ud11, "orange")
}

// assertStoredColourKept patches the colour ud11 already holds and expects equal
// bytes in a separate buffer.
func assertStoredColourKept(t *testing.T, ud11 []byte, id string) {
	t.Helper()
	original := bytes.Clone(ud11)
	patched := patchColour(t, ud11, id)
	if !bytes.Equal(patched, original) {
		t.Fatal("patching the stored colour changed the bytes")
	}
	for i := range patched {
		patched[i] ^= 0xFF
	}
	if !bytes.Equal(ud11, original) {
		t.Fatal("the result shares memory with the input")
	}
}

func TestSummonColourDFLT(t *testing.T) {
	bnd4, _ := goodPhantom.bnd4()
	dcx, err := compressDCX(bnd4, dcxFormatDFLT)
	if err != nil {
		t.Fatalf("compressDCX: %v", err)
	}
	// The extra trailing bytes are there so that a needless recompression would
	// show in the bytes.
	dcx = binary.BigEndian.AppendUint32(dcx, adler32.Checksum(bnd4))
	binary.BigEndian.PutUint32(dcx[32:], uint32(len(dcx)-76))
	ud11 := syntheticPS4UserData11(t, dcx)

	assertColour(t, ud11, "orange")

	original := bytes.Clone(ud11)
	for _, c := range documentedColours[1:] {
		patched, err := PatchSummonColour(ud11, c.ID)
		if patched != nil || err == nil || !strings.Contains(err.Error(), "(DFLT) is not supported") {
			t.Errorf("patch %q = %d bytes, %v", c.ID, len(patched), err)
		}
	}
	if !bytes.Equal(ud11, original) {
		t.Error("input was modified")
	}
	assertStoredColourKept(t, ud11, "orange")
}

func TestPatchSummonColourCompressedZSTD(t *testing.T) {
	bnd4, colourAt := goodPhantom.bnd4()
	dcx := flushedDCX(t, bnd4)
	assertCompressedAt(t, dcx, colourAt)

	ud11 := syntheticPS4UserData11(t, dcx)
	for _, c := range append(documentedColours[1:], documentedColours[0]) {
		want := bytes.Clone(bnd4)
		row := c.rowBytes()
		copy(want[colourAt:], row[:])
		ud11 = patchColour(t, ud11, c.ID) // each edit starts from the previous one
		assertColour(t, ud11, c.ID)
		assertRegulation(t, ud11, want)
	}
}

func TestPatchSummonColourAcrossABlockBoundary(t *testing.T) {
	const boundary = 2 * zstdDecompBlockSize
	// Distance of the colour bytes from the start of the param.
	const colourRel = phantomIndexEnd + 0x40 + 56 + 0x14

	for before := 1; before < 6; before++ {
		colourAt := boundary - before
		bnd4, _ := goodPhantom.bnd4()
		const paramLen = phantomIndexEnd + 0x40 + 11*56
		param := bytes.Clone(bnd4[synthPhantomOff : synthPhantomOff+paramLen])
		clear(bnd4[synthPhantomOff : synthPhantomOff+paramLen])
		copy(bnd4[colourAt-colourRel:], param)
		moved := 0
		for i := range 2 { // the two BND4 file entries, in either order
			field := bnd4[0x40+i*0x24+24:]
			if binary.LittleEndian.Uint32(field) == synthPhantomOff {
				binary.LittleEndian.PutUint32(field, uint32(colourAt-colourRel))
				moved++
			}
		}
		if moved != 1 {
			t.Fatalf("fixture: moved %d entries", moved)
		}

		compressed := flushedDCX(t, bnd4)
		assertCompressedAt(t, compressed, colourAt)
		for name, dcx := range map[string][]byte{
			"raw":        rawBlockDCX(t, bnd4, zstdDecompBlockSize),
			"compressed": compressed,
		} {
			t.Run(fmt.Sprintf("%s, %d bytes before", name, before), func(t *testing.T) {
				ud11 := syntheticPS4UserData11(t, dcx)
				assertColour(t, ud11, "orange")
				want := bytes.Clone(bnd4)
				copy(want[colourAt:], []byte{80, 210, 90, 78, 0, 72})
				patched := patchColour(t, ud11, "green")
				assertColour(t, patched, "green")
				assertRegulation(t, patched, want)
				assertRegulation(t, patchColour(t, patched, "orange"), bnd4)
			})
		}
	}
}
