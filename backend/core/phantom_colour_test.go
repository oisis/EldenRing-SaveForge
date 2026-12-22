package core

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"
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

func TestSummonColourRefusals(t *testing.T) {
	ps4 := func(p synthPhantom) []byte {
		bnd4, _ := p.bnd4()
		return summonUserData11(t, bnd4)
	}
	// A PC UserData11 puts an MD5 before the " GER" header.
	pc := append(make([]byte, ud11MD5Size), ps4(goodPhantom)...)
	pc[ud11MD5Size], pc[ud11MD5Size+1] = 0x20, 0x47

	with := func(change func(*synthPhantom)) []byte {
		p := goodPhantom
		change(&p)
		return ps4(p)
	}

	for _, tc := range []struct {
		name, wantErr string
		ud11          []byte
	}{
		{"PC save", "this is a PC save", pc},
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
