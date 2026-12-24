package core

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

// documentedRole holds the values of one role as literals: the PhantomParam row,
// its place among rows 60-70 and the vanilla colour.
type documentedRole struct {
	role    string
	index   int
	vanilla SummonColour
}

var documentedRoles = []documentedRole{
	{"cooperators", 1, SummonColour{"orange", "Orange (default)", [3]int{200, 120, 80}, [3]int{0, 65, 95}}},
	{"invaders", 0, SummonColour{"red", "Red (default)", [3]int{255, 40, 40}, [3]int{40, 60, 60}}},
	{"hunters", 10, SummonColour{"blue", "Blue (default)", [3]int{112, 118, 255}, [3]int{62, 65, 0}}},
}

func (r documentedRole) palette() []SummonColour {
	return append([]SummonColour{r.vanilla}, documentedColours[1:]...)
}

func colourBytes(c SummonColour) []byte {
	return []byte{
		byte(c.Edge[0]), byte(c.Edge[1]), byte(c.Edge[2]),
		byte(c.Front[0]), byte(c.Front[1]), byte(c.Front[2]),
	}
}

// phantomColourAt is the offset of the colour bytes of the row at index.
func phantomColourAt(index int) int {
	return synthPhantomOff + phantomIndexEnd + 0x40 + index*56 + 0x14
}

// vanillaRoles is goodPhantom with the vanilla colour in all three role rows.
func vanillaRoles() []byte {
	bnd4, _ := goodPhantom.bnd4()
	for _, r := range documentedRoles {
		copy(bnd4[phantomColourAt(r.index):], colourBytes(r.vanilla))
	}
	return bnd4
}

func patchRole(t *testing.T, ud11 []byte, role, id string) []byte {
	t.Helper()
	original := bytes.Clone(ud11)
	patched, err := PatchPlayerColour(ud11, role, id)
	if err != nil {
		t.Fatalf("PatchPlayerColour(%q, %q): %v", role, id, err)
	}
	if !bytes.Equal(ud11, original) {
		t.Fatalf("%s %s: input was modified", role, id)
	}
	return patched
}

func assertRole(t *testing.T, ud11 []byte, role, want string) {
	t.Helper()
	if got, err := ReadPlayerColour(ud11, role); err != nil || got != want {
		t.Fatalf("ReadPlayerColour(%q) = %q, %v, want %q", role, got, err, want)
	}
}

func TestPlayerColourPalette(t *testing.T) {
	for _, r := range documentedRoles {
		got, err := PlayerColourPalette(r.role)
		if err != nil || !slices.Equal(got, r.palette()) {
			t.Fatalf("%s palette = %+v, %v", r.role, got, err)
		}
		got[0].ID, got[1].ID = "changed", "changed"
		if again, _ := PlayerColourPalette(r.role); !slices.Equal(again, r.palette()) {
			t.Fatalf("%s: changing the returned slice changed the palette", r.role)
		}
	}
}

func TestPatchPlayerColourChangesOnlyTheRoleRow(t *testing.T) {
	bnd4 := vanillaRoles()
	vanilla := summonUserData11(t, bnd4)

	for _, r := range documentedRoles {
		assertRole(t, vanilla, r.role, r.vanilla.ID)
		for _, c := range r.palette() {
			t.Run(r.role+" "+c.ID, func(t *testing.T) {
				want := bytes.Clone(bnd4)
				copy(want[phantomColourAt(r.index):], colourBytes(c))
				patched := patchRole(t, vanilla, r.role, c.ID)
				assertRole(t, patched, r.role, c.ID)
				assertRegulation(t, patched, want)
				assertRegulation(t, patchRole(t, patched, r.role, r.vanilla.ID), bnd4)
			})
		}

		custom := bytes.Clone(bnd4)
		custom[phantomColourAt(r.index)+5]++
		assertRole(t, summonUserData11(t, custom), r.role, "custom")
	}
}

func TestPatchPlayerColourOnPC(t *testing.T) {
	vanilla := summonUserData11(t, vanillaRoles())
	for _, r := range documentedRoles {
		t.Run(r.role, func(t *testing.T) {
			assertRole(t, asPCUserData11(vanilla), r.role, r.vanilla.ID)
			patched := assertPCPatchMatchesPS4(t, vanilla, func(ud11 []byte) ([]byte, error) {
				return PatchPlayerColour(ud11, r.role, "green")
			})
			assertRole(t, patched, r.role, "green")
		})
	}
}

func TestPlayerColourRefusals(t *testing.T) {
	ps4 := func(change func(*synthPhantom)) []byte {
		p := goodPhantom
		change(&p)
		bnd4, _ := p.bnd4()
		return summonUserData11(t, bnd4)
	}
	valid := summonUserData11(t, vanillaRoles())

	dcx, err := compressDCX(vanillaRoles(), dcxFormatDFLT)
	if err != nil {
		t.Fatalf("compressDCX: %v", err)
	}
	dflt := syntheticPS4UserData11(t, dcx)

	assertRefused := func(t *testing.T, ud11 []byte, role, id, wantErr string) {
		t.Helper()
		original := bytes.Clone(ud11)
		patched, err := PatchPlayerColour(ud11, role, id)
		if patched != nil || err == nil || !strings.Contains(err.Error(), wantErr) {
			t.Errorf("patch %q %q = %d bytes, %v, want error %q", role, id, len(patched), err, wantErr)
		}
		if !bytes.Equal(ud11, original) {
			t.Error("input was modified")
		}
	}

	for _, r := range documentedRoles {
		t.Run(r.role, func(t *testing.T) {
			assertRefused(t, dflt, r.role, "green", "(DFLT) is not supported")
			assertRefused(t, ps4(func(p *synthPhantom) { p.file = "Other.param" }), r.role, "green", "not found")
			assertRefused(t, ps4(func(p *synthPhantom) { p.paramType = "OTHER_PARAM_ST" }), r.role, "green", "unexpected type or layout")
			assertRefused(t, ps4(func(p *synthPhantom) { p.stride = 60 }), r.role, "green", "unexpected type or layout")
			assertRefused(t, valid, r.role, "black", `colour "black"`)
		})
	}

	// Rows 62-72 lack the rows of the invaders.
	shifted := ps4(func(p *synthPhantom) { p.firstRow = 62 })
	assertRefused(t, shifted, "invaders", "green", "no row 60")
	assertRefused(t, ps4(func(p *synthPhantom) { p.firstRow = 50 }), "hunters", "green", "no row 70")

	// A default colour belongs to its own role only.
	assertRefused(t, valid, "cooperators", "red", "unknown summon colour")
	assertRefused(t, valid, "invaders", "blue", "unknown invader colour")
	assertRefused(t, valid, "hunters", "orange", "unknown hunter colour")

	for _, role := range []string{"", "Invaders", "hosts"} {
		assertRefused(t, valid, role, "green", "unknown player colour role")
		if got, err := ReadPlayerColour(valid, role); got != "" || err == nil {
			t.Errorf("read %q = %q, %v", role, got, err)
		}
		if got, err := PlayerColourPalette(role); got != nil || err == nil {
			t.Errorf("palette %q = %+v, %v", role, got, err)
		}
	}
}
