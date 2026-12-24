package core

import (
	"bytes"
	"encoding/binary"
	"maps"
	"math"
	"slices"
	"strings"
	"testing"
)

// The expected layout is written out as literals, not taken from production.
const (
	synthCoolTimeOff  = 0xC1000
	synthRegionOff    = 0xD1000
	synthRoleOff      = 0x111000
	synthOwnParamOff  = 0x121000
	synthOnlineSize   = 0x140000
	synthRegionCount  = 589
	synthRegionStride = 272
	synthBreakStride  = 32
	synthRoleStride   = 128
)

var (
	// Rows 101-110 sit between neighbours that already hold the same breaks.
	synthBreakIDs = []int32{1, 100, 101, 102, 103, 104, 105, 106, 107, 108, 109, 110, 111, 201, 202}
	synthBreaks   = [4]float32{900, 600, 300, 0}
	synthShort    = [4]float32{60, 30, 30, 0}
	synthSilent   = []int32{0, 4500000, 4501000, 4502000}
	// The rows of the QoL fixture come first, so the player colour rows keep
	// their index.
	synthPhantomIDs = []int32{60, 61, 62, 63, 64, 65, 66, 67, 68, 69, 70, 200, 201, 29, 32, 47, 50, 202, 805, 820}
	ownColourRows   = []struct {
		id  string
		row int32
	}{
		{"none", -1}, {"gold", 29}, {"violet", 32}, {"blue", 47}, {"turquoise", 50},
		{"red", 202}, {"orange", 805}, {"golden-ghost", 820},
	}
	onlineBits   = map[string]byte{"bloodstains": 1, "messages": 2, "ghosts": 4}
	onlineAllOff = map[string]string{"breaks": "off", "messages": "off", "bloodstains": "off", "ghosts": "off"}
)

// synthRegionIDs puts the anchor row 0 second and spreads the other silent rows
// over the table.
func synthRegionIDs() []int32 {
	ids := make([]int32, synthRegionCount)
	for i := range ids {
		ids[i] = int32(1000000 + i)
	}
	ids[1], ids[200], ids[400], ids[synthRegionCount-1] = 0, 4500000, 4501000, 4502000
	return ids
}

// synthOnline describes the tables of a synthetic regulation.
type synthOnline struct {
	coolFile, coolType     string
	regionFile, regionType string
	roleFile, roleType     string
	coolSize, regionSize   int
	roleSize               int
	coolIDs, regionIDs     []int32
	roleIDs, phantomIDs    []int32
}

func goodOnline() synthOnline {
	return synthOnline{
		"CoolTimeParam.param", "COOL_TIME_PARAM_ST",
		"PlayRegionParam.param", "PLAY_REGION_PARAM_ST",
		"RoleParam.param", "ROLE_PARAM_ST",
		synthBreakStride, synthRegionStride, synthRoleStride,
		synthBreakIDs, synthRegionIDs(), []int32{0, 1, 2}, synthPhantomIDs,
	}
}

func paramWithIDs(paramType string, ids []int32, rowSize int, fill func(i int, row []byte)) []byte {
	i := 0
	p := syntheticParam(paramType, 0, len(ids), rowSize, func(row []byte) {
		fill(i, row)
		i++
	})
	for i, id := range ids {
		binary.LittleEndian.PutUint32(p[0x40+i*24:], uint32(id))
	}
	return p
}

func rowDataAt(param, rows, rowSize, index int) int {
	return param + 0x40 + rows*24 + 0x40 + index*rowSize
}

func (s synthOnline) breakAt(id int32, partners int) int {
	return rowDataAt(synthCoolTimeOff, len(s.coolIDs), s.coolSize, slices.Index(s.coolIDs, id)) + partners*8
}

func (s synthOnline) regionByteAt(id int32) int {
	return rowDataAt(synthRegionOff, len(s.regionIDs), s.regionSize, slices.Index(s.regionIDs, id)) + 0x44
}

func (s synthOnline) ownColourAt() int {
	return rowDataAt(synthRoleOff, len(s.roleIDs), s.roleSize, slices.Index(s.roleIDs, 0)) + 4
}

// bnd4 adds the online world tables to the Quality of Life fixture, so that all
// settings can be applied to one regulation.
func (s synthOnline) bnd4() []byte {
	base := goodQoL.bnd4()
	bnd4 := make([]byte, synthOnlineSize)
	copy(bnd4, base)

	filler := func(i int, row []byte) {
		// Like the game's params, mostly zeros: the small blocks need matches.
		for j := range row {
			if j%32 < 8 {
				row[j] = byte((i*7+j)%91 + 1)
			}
		}
	}
	cool := paramWithIDs(s.coolType, s.coolIDs, s.coolSize, func(i int, row []byte) {
		filler(i, row)
		for p, v := range synthBreaks {
			if p*8+4 <= len(row) {
				putF32(row, p*8, v)
			}
		}
	})
	region := paramWithIDs(s.regionType, s.regionIDs, s.regionSize, func(i int, row []byte) {
		filler(i, row)
		// The five upper bits differ per row; silent rows have the three bits clear.
		row[0x44] = byte(i<<3) | 7
		if slices.Contains(synthSilent, s.regionIDs[i]) {
			row[0x44] = byte(i << 3)
		}
	})
	role := paramWithIDs(s.roleType, s.roleIDs, s.roleSize, func(i int, row []byte) {
		filler(i, row)
		binary.LittleEndian.PutUint32(row[4:], math.MaxUint32)
	})
	// PhantomParam moves to a larger copy that also holds the own colour rows.
	const oldRows = 13
	phantom := paramWithIDs(phantomParamType, s.phantomIDs, 56, func(i int, row []byte) {
		if i < oldRows {
			copy(row, base[rowDataAt(synthQoLPhantomOff, oldRows, 56, i):])
		} else {
			filler(i, row)
		}
	})

	count := int(binary.LittleEndian.Uint32(bnd4[0x0C:]))
	nameOff := 0x400
	for i := range count {
		entry := 0x40 + i*0x24
		at := int(binary.LittleEndian.Uint32(bnd4[entry+32:]))
		end := at
		for bnd4[end] != 0 || bnd4[end+1] != 0 {
			end += 2
		}
		nameOff = max(nameOff, end+4)
		if int(binary.LittleEndian.Uint32(bnd4[entry+24:])) == synthQoLPhantomOff {
			binary.LittleEndian.PutUint64(bnd4[entry+8:], uint64(len(phantom)))
			binary.LittleEndian.PutUint32(bnd4[entry+24:], synthOwnParamOff)
		}
	}
	copy(bnd4[synthOwnParamOff:], phantom)
	for _, f := range []struct {
		name    string
		off     int
		content []byte
	}{
		{s.coolFile, synthCoolTimeOff, cool},
		{s.regionFile, synthRegionOff, region},
		{s.roleFile, synthRoleOff, role},
	} {
		entry := 0x40 + count*0x24
		binary.LittleEndian.PutUint64(bnd4[entry+8:], uint64(len(f.content)))
		binary.LittleEndian.PutUint32(bnd4[entry+24:], uint32(f.off))
		binary.LittleEndian.PutUint32(bnd4[entry+32:], uint32(nameOff))
		encoded := encodeUTF16LE(f.name)
		copy(bnd4[nameOff:], encoded)
		nameOff += len(encoded) + 2
		copy(bnd4[f.off:], f.content)
		count++
	}
	binary.LittleEndian.PutUint32(bnd4[0x0C:], uint32(count))
	return bnd4
}

// onlineUD11 leaves room for raw blocks: which blocks can be stored small depends
// on the data, and the small block tests cover that.
func onlineUD11(t *testing.T, bnd4 []byte) []byte {
	t.Helper()
	dcx := flushedDCX(t, bnd4)
	encrypted, err := encryptRegulation(dcx, make([]byte, 16), (len(dcx)+2*len(bnd4))&^0xF)
	if err != nil {
		t.Fatalf("encryptRegulation: %v", err)
	}
	return append(make([]byte, ud11UnkSize), encrypted...)
}

// switched returns the regulation expected after one switch was requested.
func (s synthOnline) switched(bnd4 []byte, id string, on bool) []byte {
	want := bytes.Clone(bnd4)
	if id == "breaks" {
		values := synthBreaks
		if on {
			values = synthShort
		}
		for row := int32(101); row <= 110; row++ {
			for p, v := range values {
				putF32(want, s.breakAt(row, p), v)
			}
		}
		return want
	}
	for _, row := range s.regionIDs {
		if slices.Contains(synthSilent, row) {
			continue
		}
		at := s.regionByteAt(row)
		want[at] |= onlineBits[id]
		if on {
			want[at] &^= onlineBits[id]
		}
	}
	return want
}

func patchOnline(t *testing.T, ud11 []byte, switches map[string]bool) []byte {
	t.Helper()
	original := bytes.Clone(ud11)
	patched, err := PatchOnlineWorld(ud11, switches)
	if err != nil {
		t.Fatalf("PatchOnlineWorld(%v): %v", switches, err)
	}
	if !bytes.Equal(ud11, original) {
		t.Fatal("input was modified")
	}
	if len(patched) != len(ud11) || !bytes.Equal(patched[:ud11UnkSize], ud11[:ud11UnkSize]) {
		t.Fatal("length or UserData11 header changed")
	}
	return patched
}

func onlineStates(t *testing.T, ud11 []byte) map[string]string {
	t.Helper()
	switches, err := ReadOnlineWorld(ud11)
	if err != nil {
		t.Fatalf("ReadOnlineWorld: %v", err)
	}
	states := map[string]string{}
	for _, s := range switches {
		states[s.ID] = s.State
	}
	return states
}

func allOnline(on bool) map[string]bool {
	return map[string]bool{"breaks": on, "messages": on, "bloodstains": on, "ghosts": on}
}

func TestOnlineWorldSwitches(t *testing.T) {
	s := goodOnline()
	bnd4 := s.bnd4()
	vanilla := onlineUD11(t, bnd4)
	if states := onlineStates(t, vanilla); !maps.Equal(states, onlineAllOff) {
		t.Fatalf("vanilla states = %v", states)
	}
	assertRole(t, vanilla, "own", "none")

	allWant := bnd4
	for id := range onlineAllOff {
		allWant = s.switched(allWant, id, true)
		t.Run(id, func(t *testing.T) {
			on := patchOnline(t, vanilla, map[string]bool{id: true})
			assertRegulation(t, on, s.switched(bnd4, id, true))
			want := maps.Clone(onlineAllOff)
			want[id] = "on"
			if states := onlineStates(t, on); !maps.Equal(states, want) {
				t.Errorf("states = %v", states)
			}
			assertRegulation(t, patchOnline(t, on, map[string]bool{id: false}), bnd4)
		})
	}

	all := patchOnline(t, vanilla, allOnline(true))
	assertRegulation(t, all, allWant)
	// The silent regions stay clear on the way back as well.
	assertRegulation(t, patchOnline(t, all, allOnline(false)), bnd4)
}

func TestOnlineWorldNoChangeReturnsACopy(t *testing.T) {
	vanilla := onlineUD11(t, goodOnline().bnd4())
	for name, switches := range map[string]map[string]bool{
		"nil": nil, "empty": {}, "already off": allOnline(false),
	} {
		t.Run(name, func(t *testing.T) {
			patched := patchOnline(t, vanilla, switches)
			if !bytes.Equal(patched, vanilla) || &patched[0] == &vanilla[0] {
				t.Error("want an equal copy")
			}
		})
	}
}

func TestOnlineWorldCustomValues(t *testing.T) {
	s := goodOnline()
	bnd4 := s.bnd4()
	custom := bytes.Clone(bnd4)
	putF32(custom, s.breakAt(105, 1), 450)
	custom[s.regionByteAt(1000300)] &^= 2 // messages
	binary.LittleEndian.PutUint32(custom[s.ownColourAt():], 900)
	ud11 := onlineUD11(t, custom)

	want := map[string]string{"breaks": "custom", "messages": "custom", "bloodstains": "off", "ghosts": "off"}
	if states := onlineStates(t, ud11); !maps.Equal(states, want) {
		t.Fatalf("states = %v", states)
	}
	assertRole(t, ud11, "own", "custom")

	other := patchOnline(t, ud11, map[string]bool{"ghosts": true})
	assertRegulation(t, other, s.switched(custom, "ghosts", true))
	assertRole(t, other, "own", "custom")

	for _, id := range []string{"breaks", "messages"} {
		for _, on := range []bool{true, false} {
			assertRegulation(t, patchOnline(t, ud11, map[string]bool{id: on}), s.switched(custom, id, on))
		}
	}
}

func TestOnlineWorldBreaksNeverExceedDefault(t *testing.T) {
	s := goodOnline()
	custom := s.bnd4()
	for row := int32(101); row <= 110; row++ {
		for p := range synthBreaks {
			putF32(custom, s.breakAt(row, p), 0)
		}
	}
	ud11 := onlineUD11(t, custom)
	for _, on := range []bool{true, false} {
		got := unpackRegulation(t, patchOnline(t, ud11, map[string]bool{"breaks": on}))
		for row := int32(101); row <= 110; row++ {
			for p, limit := range synthBreaks {
				v := math.Float32frombits(binary.LittleEndian.Uint32(got[s.breakAt(row, p):]))
				if v < 0 || v > limit {
					t.Errorf("on=%v row %d partners %d = %v, limit %v", on, row, p, v, limit)
				}
			}
		}
	}
}

func TestOwnColour(t *testing.T) {
	s := goodOnline()
	bnd4 := s.bnd4()
	vanilla := onlineUD11(t, bnd4)

	palette, err := PlayerColourPalette("own")
	if err != nil || len(palette) != len(ownColourRows) {
		t.Fatalf("palette = %v, %v", palette, err)
	}
	for i, c := range ownColourRows {
		if palette[i].ID != c.id {
			t.Errorf("palette[%d] = %q, want %q", i, palette[i].ID, c.id)
		}
		t.Run(c.id, func(t *testing.T) {
			want := bytes.Clone(bnd4)
			binary.LittleEndian.PutUint32(want[s.ownColourAt():], uint32(c.row))
			patched := patchRole(t, vanilla, "own", c.id)
			assertRegulation(t, patched, want)
			assertRole(t, patched, "own", c.id)
			assertRegulation(t, patchRole(t, patched, "own", "none"), bnd4)
		})
	}

	original := bytes.Clone(vanilla)
	for _, id := range []string{"", "Gold", "custom", "green"} {
		patched, err := PatchPlayerColour(vanilla, "own", id)
		if patched != nil || err == nil || !strings.Contains(err.Error(), "unknown own colour") {
			t.Errorf("patch %q = %d bytes, %v", id, len(patched), err)
		}
	}
	if !bytes.Equal(vanilla, original) {
		t.Error("input was modified")
	}

	// The three older roles keep working next to the own colour.
	ud11 := patchRole(t, vanilla, "own", "gold")
	for role, id := range map[string]string{"cooperators": "green", "invaders": "pink", "hunters": "yellow"} {
		ud11 = patchRole(t, ud11, role, id)
		assertRole(t, ud11, role, id)
	}
	assertRole(t, ud11, "own", "gold")

	noRow := goodOnline()
	noRow.phantomIDs = slices.Clone(synthPhantomIDs)
	noRow.phantomIDs[slices.Index(noRow.phantomIDs, 805)] = 806
	missing := onlineUD11(t, noRow.bnd4())
	original = bytes.Clone(missing)
	patched, err := PatchPlayerColour(missing, "own", "orange")
	if patched != nil || err == nil || !strings.Contains(err.Error(), "no row 805") {
		t.Errorf("missing PhantomParam row = %d bytes, %v", len(patched), err)
	}
	if !bytes.Equal(missing, original) {
		t.Error("input was modified")
	}
	patchRole(t, missing, "own", "none")
}

func TestOnlineWorldRefusals(t *testing.T) {
	const layout = "unexpected type or layout"
	without := func(ids []int32, id int32) []int32 {
		result := slices.Clone(ids)
		result[slices.Index(result, id)] = 999
		return result
	}
	// feature is the read and patch pair a broken table belongs to.
	for _, tc := range []struct {
		name, feature, wantErr string
		change                 func(*synthOnline)
	}{
		{"no break table", "world", "CoolTimeParam.param not found", func(s *synthOnline) { s.coolFile = "A.param" }},
		{"no region table", "world", "PlayRegionParam.param not found", func(s *synthOnline) { s.regionFile = "B.param" }},
		{"no role table", "own", "RoleParam.param not found", func(s *synthOnline) { s.roleFile = "C.param" }},
		{"wrong break type", "world", layout, func(s *synthOnline) { s.coolType = "OTHER_PARAM_ST" }},
		{"wrong region type", "world", layout, func(s *synthOnline) { s.regionType = "OTHER_PARAM_ST" }},
		{"wrong role type", "own", layout, func(s *synthOnline) { s.roleType = "OTHER_PARAM_ST" }},
		{"wrong break stride", "world", layout, func(s *synthOnline) { s.coolSize = 36 }},
		{"wrong region stride", "world", layout, func(s *synthOnline) { s.regionSize = 280 }},
		{"wrong role stride", "own", layout, func(s *synthOnline) { s.roleSize = 132 }},
		{"missing row 101", "world", "no row 101", func(s *synthOnline) { s.coolIDs = without(s.coolIDs, 101) }},
		{"missing row 110", "world", "no row 110", func(s *synthOnline) { s.coolIDs = without(s.coolIDs, 110) }},
		{"missing region 0", "world", "no row 0", func(s *synthOnline) { s.regionIDs = without(s.regionIDs, 0) }},
		{"only silent regions", "world", "no region to change", func(s *synthOnline) { s.regionIDs = slices.Clone(synthSilent) }},
		{"missing role 0", "own", "no row 0", func(s *synthOnline) { s.roleIDs = without(s.roleIDs, 0) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := goodOnline()
			tc.change(&s)
			ud11 := onlineUD11(t, s.bnd4())
			original := bytes.Clone(ud11)
			var readErr, patchErr error
			var patched []byte
			if tc.feature == "own" {
				_, readErr = ReadPlayerColour(ud11, "own")
				patched, patchErr = PatchPlayerColour(ud11, "own", "gold")
			} else {
				_, readErr = ReadOnlineWorld(ud11)
				patched, patchErr = PatchOnlineWorld(ud11, allOnline(true))
			}
			for _, err := range []error{readErr, patchErr} {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("err = %v, want %q", err, tc.wantErr)
				}
			}
			if patched != nil || !bytes.Equal(ud11, original) {
				t.Error("a refusal returned data or changed the input")
			}
		})
	}
}

func TestOnlineWorldOnPC(t *testing.T) {
	vanilla := onlineUD11(t, goodOnline().bnd4())
	patched := assertPCPatchMatchesPS4(t, vanilla, func(ud11 []byte) ([]byte, error) {
		return PatchOnlineWorld(ud11, allOnline(true))
	})
	for id, state := range onlineStates(t, patched) {
		if state != "on" {
			t.Errorf("%s = %q, want on", id, state)
		}
	}

	glow := assertPCPatchMatchesPS4(t, vanilla, func(ud11 []byte) ([]byte, error) {
		return PatchPlayerColour(ud11, "own", "gold")
	})
	assertRole(t, glow, "own", "gold")
}

func TestOnlineWorldRefusesUnknownSwitch(t *testing.T) {
	vanilla := onlineUD11(t, goodOnline().bnd4())

	for _, tc := range []struct {
		name, wantErr string
		ud11          []byte
		switches      map[string]bool
	}{
		{"empty UserData11", "too short", nil, allOnline(true)},
		{"unknown switch", `unknown online world switch "respawn"`, vanilla,
			map[string]bool{"breaks": true, "respawn": true}},
		{"unknown switch before the save", "unknown online world switch", nil, map[string]bool{"x": false}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := bytes.Clone(tc.ud11)
			patched, err := PatchOnlineWorld(tc.ud11, tc.switches)
			if patched != nil || err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("patch = %d bytes, %v", len(patched), err)
			}
			if !bytes.Equal(tc.ud11, original) {
				t.Error("input was modified")
			}
		})
	}
}

func TestOnlineWorldDFLT(t *testing.T) {
	dcx, err := compressDCX(goodOnline().bnd4(), dcxFormatDFLT)
	if err != nil {
		t.Fatal(err)
	}
	ud11 := syntheticPS4UserData11(t, dcx)
	original := bytes.Clone(ud11)
	if states := onlineStates(t, ud11); !maps.Equal(states, onlineAllOff) {
		t.Fatalf("states = %v", states)
	}
	assertRole(t, ud11, "own", "none")

	world, worldErr := PatchOnlineWorld(ud11, map[string]bool{"ghosts": true})
	own, ownErr := PatchPlayerColour(ud11, "own", "gold")
	for _, err := range []error{worldErr, ownErr} {
		if err == nil || !strings.Contains(err.Error(), "(DFLT) is not supported") {
			t.Errorf("err = %v", err)
		}
	}
	if world != nil || own != nil || !bytes.Equal(ud11, original) {
		t.Error("a refusal returned data or changed the input")
	}
	for _, same := range [][]byte{patchOnline(t, ud11, allOnline(false)), patchRole(t, ud11, "own", "none")} {
		if !bytes.Equal(same, original) {
			t.Error("no change must keep the bytes")
		}
	}
}

func TestOnlineWorldAndOtherSettingsSurviveEachOther(t *testing.T) {
	s := goodOnline()
	bnd4 := s.bnd4()
	vanilla := onlineUD11(t, bnd4)
	preset := NetworkParamAggressiveReds()

	steps := []func(*testing.T, []byte) []byte{
		func(t *testing.T, ud11 []byte) []byte {
			return patchRole(t, patchOnline(t, ud11, allOnline(true)), "own", "gold")
		},
		func(t *testing.T, ud11 []byte) []byte { return patchQoL(t, ud11, allOnChange()) },
		func(t *testing.T, ud11 []byte) []byte { return patchRole(t, ud11, "cooperators", "green") },
		func(t *testing.T, ud11 []byte) []byte {
			t.Helper()
			patched, err := PatchNetworkParams(ud11, preset)
			if err != nil {
				t.Fatalf("PatchNetworkParams: %v", err)
			}
			return patched
		},
	}
	reversed := slices.Clone(steps)
	slices.Reverse(reversed)

	var first []byte
	for name, order := range map[string][]func(*testing.T, []byte) []byte{"online first": steps, "online last": reversed} {
		t.Run(name, func(t *testing.T) {
			check := func(ud11 []byte, state string) {
				t.Helper()
				want := map[string]string{"breaks": state, "messages": state, "bloodstains": state, "ghosts": state}
				if states := onlineStates(t, ud11); !maps.Equal(states, want) {
					t.Errorf("online = %v", states)
				}
				states, values := readQoL(t, ud11)
				for id := range allOnChange().Switches {
					if states[id] != "on" {
						t.Errorf("quality of life %s = %s", id, states[id])
					}
				}
				if !maps.Equal(values, allOnChange().Sliders) {
					t.Errorf("sliders = %v", values)
				}
				assertRole(t, ud11, "cooperators", "green")
				if got, err := ReadNetworkParams(ud11); err != nil || *got != preset {
					t.Errorf("ReadNetworkParams = %+v, %v", got, err)
				}
			}
			ud11 := vanilla
			for _, step := range order {
				ud11 = step(t, ud11)
			}
			check(ud11, "on")
			assertRole(t, ud11, "own", "gold")
			if first == nil {
				first = unpackRegulation(t, ud11)
			}
			assertRegulation(t, ud11, first)

			restored := patchRole(t, patchOnline(t, ud11, allOnline(false)), "own", "none")
			check(restored, "off")
			assertRole(t, restored, "own", "none")
		})
	}
}
