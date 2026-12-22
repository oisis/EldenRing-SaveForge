package core

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"maps"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

const (
	synthMenuOff       = 0x11000
	synthGameSystemOff = 0x31000
	synthLockCamOff    = 0x51000
	synthQoLPhantomOff = 0x71000
	synthQoLNetworkOff = 0x91000

	// The one row of a single-row param starts behind the header and one entry.
	singleRowOff  = 88
	synthMenuRow  = synthMenuOff + singleRowOff
	synthSpirit   = synthGameSystemOff + singleRowOff
	synthFootCam  = synthLockCamOff + 0x40 + 3*24 + 0x40
	synthTorrent  = synthFootCam + 2*128
	synthQoLBytes = 0xC0000
)

// singleRowParam lays one row out as the game does: the type name follows it.
func singleRowParam(paramType string, rowSize int) []byte {
	p := make([]byte, singleRowOff+rowSize+0x200)
	binary.LittleEndian.PutUint16(p[0x0A:], 1)
	binary.LittleEndian.PutUint64(p[0x10:], uint64(singleRowOff+rowSize))
	p[0x2D], p[0x2E] = 0x85, 7
	binary.LittleEndian.PutUint64(p[0x48:], singleRowOff)
	for i := range p[singleRowOff : singleRowOff+rowSize] {
		p[singleRowOff+i] = byte(i%97 + 1)
	}
	copy(p[singleRowOff+rowSize:], paramType)
	return p
}

// synthQoL describes the three edited tables of a synthetic regulation.
type synthQoL struct {
	menuFile, gameFile, camFile string
	menuType, gameType, camType string
	menuSize, gameSize, camSize int
	torrentRow                  int32
}

var goodQoL = synthQoL{
	"MenuCommonParam.param", "GameSystemCommonParam.param", "LockCamParam.param",
	"MENU_COMMON_PARAM_ST", "GAME_SYSTEM_COMMON_PARAM_ST", "LOCK_CAM_PARAM_ST",
	256, 1024, 128, 3010,
}

func putF32(b []byte, off int, v float32) {
	binary.LittleEndian.PutUint32(b[off:], math.Float32bits(v))
}

func withF32(bnd4 []byte, values map[int]float32) []byte {
	changed := bytes.Clone(bnd4)
	for off, v := range values {
		putF32(changed, off, v)
	}
	return changed
}

// bnd4 builds a vanilla regulation with every table in its own ZSTD block,
// compressible filler between them, PhantomParam and NetworkParam.
func (q synthQoL) bnd4() []byte {
	menu := singleRowParam(q.menuType, q.menuSize)
	game := singleRowParam(q.gameType, q.gameSize)
	cam := syntheticParam(q.camType, 0, 3, q.camSize, func(row []byte) {
		for i := range row {
			row[i] = byte(i%89 + 1)
		}
	})
	binary.LittleEndian.PutUint32(cam[0x40+2*24:], uint32(q.torrentRow))

	phantomRow := 0
	phantom := syntheticParam("PHANTOM_PARAM_ST", 60, 11, 56, func(row []byte) {
		colours := map[int]SummonColour{}
		for _, r := range documentedRoles {
			colours[r.index] = r.vanilla
		}
		if c, ok := colours[phantomRow]; ok {
			copy(row[0x14:], colourBytes(c))
		}
		phantomRow++
	})
	network := make([]byte, 0x400)
	network[0x2D] = 0x04
	network[0x48] = 0x60

	files := map[string][]byte{
		q.menuFile: menu, q.gameFile: game, q.camFile: cam,
		phantomParamName: phantom, networkParamName: network,
	}
	offsets := map[string]int{
		q.menuFile: synthMenuOff, q.gameFile: synthGameSystemOff, q.camFile: synthLockCamOff,
		phantomParamName: synthQoLPhantomOff, networkParamName: synthQoLNetworkOff,
	}
	bnd4 := syntheticBND4(synthQoLBytes, files, offsets)
	for i := 0x2000; i < len(bnd4); i++ {
		if i&0xFFFF >= 0x4000 {
			bnd4[i] = "filler text "[i%12]
		}
	}

	for off, v := range map[int]float32{
		0x00: 3.8, 0x38: 420, 0x70: 50, 0x74: 50, 0xC8: 0.5,
	} {
		if off < q.menuSize {
			putF32(bnd4, synthMenuRow+off, v)
		}
	}
	if q.gameSize > 0x220 {
		putF32(bnd4, synthSpirit+0x220, 0.5)
	}
	putF32(bnd4, synthFootCam, 3.8)
	putF32(bnd4, synthFootCam+0x14, 48)
	putF32(bnd4, synthTorrent, 4.5)
	putF32(bnd4, synthTorrent+0x14, 54.5)
	return bnd4
}

func patchQoL(t *testing.T, ud11 []byte, change QualityOfLifeChange) []byte {
	t.Helper()
	original := bytes.Clone(ud11)
	patched, err := PatchQualityOfLife(ud11, change)
	if err != nil {
		t.Fatalf("PatchQualityOfLife(%+v): %v", change, err)
	}
	if !bytes.Equal(ud11, original) {
		t.Fatal("input was modified")
	}
	if len(patched) != len(ud11) || !bytes.Equal(patched[:16], ud11[:16]) {
		t.Fatal("length or UserData11 header changed")
	}
	return patched
}

func readQoL(t *testing.T, ud11 []byte) (states map[string]string, values map[string]float32) {
	t.Helper()
	q, err := ReadQualityOfLife(ud11)
	if err != nil {
		t.Fatalf("ReadQualityOfLife: %v", err)
	}
	states, values = map[string]string{}, map[string]float32{}
	for _, s := range q.Switches {
		states[s.ID] = s.State
	}
	for _, s := range q.Sliders {
		values[s.ID] = s.Value
	}
	return states, values
}

var (
	allOff        = map[string]string{"respawn": "off", "compass": "off", "map": "off", "spirits": "off"}
	vanillaValues = map[string]float32{"footDistance": 3.8, "footFov": 48, "torrentDistance": 4.5, "torrentFov": 54.5}

	// switchBytes lists the BND4 floats each switch writes when turned on.
	switchBytes = map[string]map[int]float32{
		"respawn": {synthMenuRow: 1.0},
		"compass": {synthMenuRow + 0x70: 150, synthMenuRow + 0x74: 150},
		"map":     {synthMenuRow + 0x38: 800, synthMenuRow + 0xC8: 0.2},
		"spirits": {synthSpirit + 0x220: 0.1},
	}
	sliderOffsets = map[string]int{
		"footDistance": synthFootCam, "footFov": synthFootCam + 0x14,
		"torrentDistance": synthTorrent, "torrentFov": synthTorrent + 0x14,
	}
)

func allOnChange() QualityOfLifeChange {
	return QualityOfLifeChange{
		Switches: map[string]bool{"respawn": true, "compass": true, "map": true, "spirits": true},
		Sliders:  map[string]float32{"footDistance": 6, "footFov": 56, "torrentDistance": 2.5, "torrentFov": 43},
	}
}

func allDefaultChange() QualityOfLifeChange {
	return QualityOfLifeChange{
		Switches: map[string]bool{"respawn": false, "compass": false, "map": false, "spirits": false},
		Sliders:  maps.Clone(vanillaValues),
	}
}

func allOnBytes(bnd4 []byte) []byte {
	want := bytes.Clone(bnd4)
	for _, values := range switchBytes {
		want = withF32(want, values)
	}
	return withF32(want, map[int]float32{
		synthFootCam: 6, synthFootCam + 0x14: 56, synthTorrent: 2.5, synthTorrent + 0x14: 43,
	})
}

func TestReadQualityOfLife(t *testing.T) {
	q, err := ReadQualityOfLife(summonUserData11(t, goodQoL.bnd4()))
	if err != nil {
		t.Fatalf("ReadQualityOfLife: %v", err)
	}
	got, err := json.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"switches":[` +
		`{"id":"respawn","label":"Faster respawn","description":"The screen fades out 1 s after you die. Default: 3.8 s.","state":"off"},` +
		`{"id":"compass","label":"Longer compass range","description":"Sites of Grace and your map markers show from 150 m. Default: 50 m.","state":"off"},` +
		`{"id":"map","label":"Faster world map","description":"The cursor moves about twice as fast and zoom takes 0.2 s. Default: 0.5 s.","state":"off"},` +
		`{"id":"spirits","label":"Walk through spirit ashes","description":"A spirit in your way lets you pass after 0.1 s. Default: 0.5 s.","state":"off"}` +
		`],"sliders":[` +
		`{"id":"footDistance","group":"On foot","label":"Distance","unit":" m","min":2.5,"max":8,"step":0.1,"default":3.8,"value":3.8},` +
		`{"id":"footFov","group":"On foot","label":"Field of view","unit":"°","min":43,"max":56,"step":0.5,"default":48,"value":48},` +
		`{"id":"torrentDistance","group":"On Torrent","label":"Distance","unit":" m","min":2.5,"max":8,"step":0.1,"default":4.5,"value":4.5},` +
		`{"id":"torrentFov","group":"On Torrent","label":"Field of view","unit":"°","min":43,"max":56,"step":0.5,"default":54.5,"value":54.5}` +
		`]}`
	if string(got) != want {
		t.Fatalf("JSON = %s", got)
	}

	var change QualityOfLifeChange
	err = json.Unmarshal([]byte(`{"switches":{"map":true},"sliders":{"footFov":50}}`), &change)
	if err != nil || !change.Switches["map"] || change.Sliders["footFov"] != 50 {
		t.Fatalf("change = %+v, %v", change, err)
	}
}

func TestPatchQualityOfLifeSwitches(t *testing.T) {
	bnd4 := goodQoL.bnd4()
	vanilla := summonUserData11(t, bnd4)

	for id, values := range switchBytes {
		t.Run(id, func(t *testing.T) {
			on := patchQoL(t, vanilla, QualityOfLifeChange{Switches: map[string]bool{id: true}})
			assertRegulation(t, on, withF32(bnd4, values))
			want := maps.Clone(allOff)
			want[id] = "on"
			if states, _ := readQoL(t, on); !maps.Equal(states, want) {
				t.Errorf("states = %v", states)
			}
			off := patchQoL(t, on, QualityOfLifeChange{Switches: map[string]bool{id: false}})
			assertRegulation(t, off, bnd4)
		})
	}
}

func TestPatchQualityOfLifeSliders(t *testing.T) {
	bnd4 := goodQoL.bnd4()
	vanilla := summonUserData11(t, bnd4)

	for id, off := range sliderOffsets {
		limits := []float32{2.5, 8}
		if strings.HasSuffix(id, "Fov") {
			limits = []float32{43, 56}
		}
		for _, v := range limits {
			patched := patchQoL(t, vanilla, QualityOfLifeChange{Sliders: map[string]float32{id: v}})
			assertRegulation(t, patched, withF32(bnd4, map[int]float32{off: v}))
			if _, values := readQoL(t, patched); values[id] != v {
				t.Errorf("%s = %v, want %v", id, values[id], v)
			}
			restored := patchQoL(t, patched, QualityOfLifeChange{Sliders: map[string]float32{id: vanillaValues[id]}})
			assertRegulation(t, restored, bnd4)
		}
	}
}

func TestQualityOfLifeCustomValuesSurvivePartialChanges(t *testing.T) {
	// One field of a two-field switch at its "on" value, one foreign value and
	// one camera value outside the range.
	custom := withF32(goodQoL.bnd4(), map[int]float32{
		synthMenuRow + 0x70: 150, synthMenuRow: 2, synthFootCam: 12,
	})
	ud11 := summonUserData11(t, custom)

	states, values := readQoL(t, ud11)
	wantStates := map[string]string{"respawn": "custom", "compass": "custom", "map": "off", "spirits": "off"}
	if !maps.Equal(states, wantStates) || values["footDistance"] != 12 {
		t.Fatalf("read = %v, %v", states, values)
	}

	patched := patchQoL(t, ud11, QualityOfLifeChange{
		Switches: map[string]bool{"map": true},
		Sliders:  map[string]float32{"torrentFov": 50},
	})
	want := withF32(custom, switchBytes["map"])
	assertRegulation(t, patched, withF32(want, map[int]float32{synthTorrent + 0x14: 50}))

	fixed := patchQoL(t, ud11, QualityOfLifeChange{Switches: map[string]bool{"compass": false}})
	assertRegulation(t, fixed, withF32(custom, map[int]float32{synthMenuRow + 0x70: 50}))
}

// independentBlocksUserData11 compresses every 64 KiB on its own, so that no
// block borrows from another table. spare is the number of free encrypted bytes.
func independentBlocksUserData11(t *testing.T, bnd4 []byte, spare int) []byte {
	t.Helper()
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderCRC(false))
	if err != nil {
		t.Fatalf("zstd.NewWriter: %v", err)
	}
	defer enc.Close()

	var blocks []byte
	for chunk := range slices.Chunk(bnd4, 0x10000) {
		frame := enc.EncodeAll(chunk, nil)
		found, err := walkZSTDBlocks(frame, math.MaxInt)
		if err != nil || len(found) != 1 || found[0].btype != 2 {
			t.Fatalf("fixture: a chunk must be one compressed block, got %d, %v", len(found), err)
		}
		block := bytes.Clone(frame[found[0].streamStart:found[0].streamEnd])
		block[0] &^= 1 // not the last block
		blocks = append(blocks, block...)
	}
	dcx := zstdDCX(t, bnd4, append(blocks, makeRawBlockHeader(0, true)...))
	if got, err := decompressDCX(dcx, dcxFormatZSTD); err != nil || !bytes.Equal(got, bnd4) {
		t.Fatalf("fixture does not decode: %v", err)
	}

	encrypted, err := encryptRegulation(dcx, make([]byte, 16), (len(dcx)+spare+15)&^15)
	if err != nil {
		t.Fatalf("encryptRegulation: %v", err)
	}
	return append(make([]byte, 16), encrypted...)
}

// zstdBlocksOf returns the compressed bytes of every block of the regulation.
func zstdBlocksOf(t *testing.T, ud11 []byte) [][]byte {
	t.Helper()
	blob, _, _, err := extractRegulation(ud11)
	if err != nil {
		t.Fatalf("extractRegulation: %v", err)
	}
	stream := blob[76 : 76+binary.BigEndian.Uint32(blob[32:])]
	blocks, err := walkZSTDBlocks(stream, math.MaxInt)
	if err != nil {
		t.Fatalf("walkZSTDBlocks: %v", err)
	}
	var result [][]byte
	for _, b := range blocks {
		result = append(result, stream[b.streamStart:b.streamEnd])
	}
	return result
}

func TestPatchQualityOfLifeRewritesOnlyChangedTables(t *testing.T) {
	bnd4 := goodQoL.bnd4()
	ud11 := independentBlocksUserData11(t, bnd4, 0x50000)
	before := zstdBlocksOf(t, ud11)

	// Block n holds BND4 offsets n*64 KiB onwards: menu 1, game system 3, camera 5.
	for _, tc := range []struct {
		name    string
		change  QualityOfLifeChange
		want    []byte
		rewrite []int
	}{
		{"all", allOnChange(), allOnBytes(bnd4), []int{1, 3, 5}},
		{"menu only", QualityOfLifeChange{Switches: map[string]bool{"respawn": true, "spirits": false}},
			withF32(bnd4, switchBytes["respawn"]), []int{1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			patched := patchQoL(t, ud11, tc.change)
			assertRegulation(t, patched, tc.want)
			after := zstdBlocksOf(t, patched)
			if len(after) != len(before) {
				t.Fatalf("%d blocks, want %d", len(after), len(before))
			}
			var rewritten []int
			for i := range after {
				if !bytes.Equal(after[i], before[i]) {
					rewritten = append(rewritten, i)
				}
			}
			if !slices.Equal(rewritten, tc.rewrite) {
				t.Errorf("rewritten blocks = %v, want %v", rewritten, tc.rewrite)
			}
		})
	}
}

func TestPatchQualityOfLifeNoRoom(t *testing.T) {
	bnd4 := goodQoL.bnd4()
	// Room for one Raw block of 64 KiB, not for two.
	ud11 := independentBlocksUserData11(t, bnd4, 0x10800)
	patchQoL(t, ud11, QualityOfLifeChange{Switches: map[string]bool{"respawn": true}})

	original := bytes.Clone(ud11)
	patched, err := PatchQualityOfLife(ud11, allOnChange())
	if patched != nil || err == nil {
		t.Fatalf("patch = %d bytes, %v", len(patched), err)
	}
	for _, want := range []string{"no room left", "does not free space", "patched regulation does not fit in the save"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	if !bytes.Equal(ud11, original) {
		t.Error("input was modified")
	}

	// Colours and network presets explain a full save the same way.
	full := patchQoL(t, ud11, QualityOfLifeChange{Switches: map[string]bool{"respawn": true}})
	_, colourErr := PatchPlayerColour(full, "invaders", "pink")
	_, networkErr := PatchNetworkParams(full, NetworkParamAggressiveReds())
	for _, err := range []error{colourErr, networkErr} {
		if err == nil || !strings.Contains(err.Error(), "no room left") {
			t.Errorf("error on a full save = %v", err)
		}
	}
}

func TestQualityOfLifeColoursAndNetworkPresetSurviveEachOther(t *testing.T) {
	bnd4 := goodQoL.bnd4()
	vanilla := summonUserData11(t, bnd4)
	preset := NetworkParamAggressiveReds()

	steps := map[string]func(*testing.T, []byte) []byte{
		"settings": func(t *testing.T, ud11 []byte) []byte { return patchQoL(t, ud11, allOnChange()) },
		"colours": func(t *testing.T, ud11 []byte) []byte {
			ud11 = patchRole(t, ud11, "cooperators", "green")
			ud11 = patchRole(t, ud11, "invaders", "pink")
			return patchRole(t, ud11, "hunters", "yellow")
		},
		"preset": func(t *testing.T, ud11 []byte) []byte {
			t.Helper()
			patched, err := PatchNetworkParams(ud11, preset)
			if err != nil {
				t.Fatalf("PatchNetworkParams: %v", err)
			}
			return patched
		},
	}

	var first []byte
	for _, order := range [][]string{
		{"settings", "colours", "preset"}, {"preset", "colours", "settings"}, {"colours", "settings", "preset"},
	} {
		t.Run(strings.Join(order, ", "), func(t *testing.T) {
			ud11 := vanilla
			for _, step := range order {
				ud11 = steps[step](t, ud11)
			}
			states, values := readQoL(t, ud11)
			wantStates := map[string]string{"respawn": "on", "compass": "on", "map": "on", "spirits": "on"}
			if !maps.Equal(states, wantStates) || !maps.Equal(values, allOnChange().Sliders) {
				t.Errorf("settings = %v, %v", states, values)
			}
			assertRole(t, ud11, "cooperators", "green")
			assertRole(t, ud11, "invaders", "pink")
			assertRole(t, ud11, "hunters", "yellow")
			if got, err := ReadNetworkParams(ud11); err != nil || *got != preset {
				t.Errorf("ReadNetworkParams = %+v, %v", got, err)
			}
			if first == nil {
				first = unpackRegulation(t, ud11)
			}
			assertRegulation(t, ud11, first)

			restored := patchQoL(t, ud11, allDefaultChange())
			if states, values := readQoL(t, restored); !maps.Equal(states, allOff) || !maps.Equal(values, vanillaValues) {
				t.Errorf("restored = %v, %v", states, values)
			}
			assertRole(t, restored, "invaders", "pink")
		})
	}
}

// assertQoLRefused expects both read and patch to refuse ud11.
func assertQoLRefused(t *testing.T, ud11 []byte, wantErr string) {
	t.Helper()
	original := bytes.Clone(ud11)
	q, err := ReadQualityOfLife(ud11)
	if q != nil || err == nil || !strings.Contains(err.Error(), wantErr) {
		t.Errorf("read = %+v, %v, want error %q", q, err, wantErr)
	}
	patched, err := PatchQualityOfLife(ud11, allOnChange())
	if patched != nil || err == nil || !strings.Contains(err.Error(), wantErr) {
		t.Errorf("patch = %d bytes, %v, want error %q", len(patched), err, wantErr)
	}
	if !bytes.Equal(ud11, original) {
		t.Error("input was modified")
	}
}

func TestQualityOfLifeRefusals(t *testing.T) {
	const layout = "unexpected type or layout"
	for _, tc := range []struct {
		name, wantErr string
		change        func(*synthQoL)
	}{
		{"no menu table", "MenuCommonParam.param not found", func(q *synthQoL) { q.menuFile = "A.param" }},
		{"no game system table", "GameSystemCommonParam.param not found", func(q *synthQoL) { q.gameFile = "B.param" }},
		{"no camera table", "LockCamParam.param not found", func(q *synthQoL) { q.camFile = "C.param" }},
		{"wrong menu type", layout, func(q *synthQoL) { q.menuType = "OTHER_PARAM_ST" }},
		{"wrong game system type", layout, func(q *synthQoL) { q.gameType = "OTHER_PARAM_ST" }},
		{"wrong camera type", layout, func(q *synthQoL) { q.camType = "OTHER_PARAM_ST" }},
		{"shorter menu row", layout, func(q *synthQoL) { q.menuSize = 240 }},
		{"longer menu row", layout, func(q *synthQoL) { q.menuSize = 272 }},
		{"game system row of 1.16", layout, func(q *synthQoL) { q.gameSize = 880 }},
		{"longer game system row", layout, func(q *synthQoL) { q.gameSize = 1040 }},
		{"wrong camera stride", layout, func(q *synthQoL) { q.camSize = 132 }},
		{"missing row 3010", "no row 3010", func(q *synthQoL) { q.torrentRow = 3011 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := goodQoL
			tc.change(&q)
			assertQoLRefused(t, summonUserData11(t, q.bnd4()), tc.wantErr)
		})
	}

	t.Run("PC save", func(t *testing.T) {
		pc := append(make([]byte, 16), summonUserData11(t, goodQoL.bnd4())...)
		pc[16], pc[17] = 0x20, 0x47
		assertQoLRefused(t, pc, "supported on PS4 / PS5 saves only, this is a PC save")
	})

	for name, off := range map[string]int{
		"menu": synthMenuRow + 0xC8, "game system": synthSpirit + 0x220, "camera": synthTorrent + 0x14,
	} {
		for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
			t.Run(name+" holds a non-number", func(t *testing.T) {
				bnd4 := withF32(goodQoL.bnd4(), map[int]float32{off: float32(v)})
				assertQoLRefused(t, summonUserData11(t, bnd4), "not a number")
			})
		}
	}
}

func TestPatchQualityOfLifeRejectsBadChanges(t *testing.T) {
	ud11 := summonUserData11(t, goodQoL.bnd4())
	original := bytes.Clone(ud11)
	nan := float32(math.NaN())

	for _, tc := range []struct {
		wantErr string
		change  QualityOfLifeChange
	}{
		{`unknown quality of life switch "a"`, QualityOfLifeChange{Switches: map[string]bool{"z": true, "a": true}}},
		{`unknown quality of life slider "respawn"`, QualityOfLifeChange{Sliders: map[string]float32{"respawn": 3}}},
		{"footDistance must be", QualityOfLifeChange{Sliders: map[string]float32{"footDistance": 2.4}}},
		{"footDistance must be", QualityOfLifeChange{Sliders: map[string]float32{"footDistance": nan}}},
		{"footFov must be", QualityOfLifeChange{Sliders: map[string]float32{"footFov": 56.5}}},
		{"torrentDistance must be", QualityOfLifeChange{Sliders: map[string]float32{"torrentDistance": float32(math.Inf(1))}}},
		// A valid setting beside a bad one is not applied either.
		{"torrentFov must be", QualityOfLifeChange{
			Switches: map[string]bool{"respawn": true},
			Sliders:  map[string]float32{"torrentFov": 42.5},
		}},
	} {
		patched, err := PatchQualityOfLife(ud11, tc.change)
		if patched != nil || err == nil || !strings.Contains(err.Error(), tc.wantErr) {
			t.Errorf("patch = %d bytes, %v, want error %q", len(patched), err, tc.wantErr)
		}
	}
	if !bytes.Equal(ud11, original) {
		t.Error("input was modified")
	}
}

func TestPatchQualityOfLifeWithoutByteChange(t *testing.T) {
	zstd := independentBlocksUserData11(t, goodQoL.bnd4(), 0)
	dcx, err := compressDCX(goodQoL.bnd4(), dcxFormatDFLT)
	if err != nil {
		t.Fatalf("compressDCX: %v", err)
	}
	dflt := syntheticPS4UserData11(t, dcx)

	for name, ud11 := range map[string][]byte{"ZSTD": zstd, "DFLT": dflt} {
		t.Run(name, func(t *testing.T) {
			for _, change := range []QualityOfLifeChange{{}, allDefaultChange()} {
				original := bytes.Clone(ud11)
				patched := patchQoL(t, ud11, change)
				if !bytes.Equal(patched, original) {
					t.Fatal("bytes changed")
				}
				patched[0] ^= 0xFF
				if !bytes.Equal(ud11, original) {
					t.Fatal("the result shares memory with the input")
				}
			}
		})
	}

	original := bytes.Clone(dflt)
	patched, err := PatchQualityOfLife(dflt, allOnChange())
	if patched != nil || err == nil || !strings.Contains(err.Error(), "(DFLT) is not supported") {
		t.Errorf("patch = %d bytes, %v", len(patched), err)
	}
	if !bytes.Equal(dflt, original) {
		t.Error("input was modified")
	}
}
