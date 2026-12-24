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
	synthGoodsOff      = 0xA1000

	// The one row of a single-row param starts behind the header and one entry.
	singleRowOff  = 88
	synthMenuRow  = synthMenuOff + singleRowOff
	synthSpirit   = synthGameSystemOff + singleRowOff
	synthQoLBytes = 0xC0000

	// The camera rows are 0, 1000, 1001, 3010 and then synthOtherCams.
	synthFootCam     = synthLockCamOff + 0x40 + 11*24 + 0x40
	synthTorrent     = synthFootCam + 128
	synthTorrentLock = synthFootCam + 2*128
	synthUnusedCam   = synthFootCam + 3*128
	// PhantomParam holds rows 60 to 70, then 200 and 201.
	synthSpiritPale  = synthQoLPhantomOff + 0x40 + 13*24 + 0x40 + 11*56
	synthSpiritFaint = synthSpiritPale + 56
	// The goods table holds rows 102, 107, 113, 114 and 135. Byte 0x49 of the
	// three phantom fingers has bit 0 set and different other bits.
	synthGoodsFirst = synthGoodsOff + 0x40 + 5*24 + 0x40
	synthFinger107  = synthGoodsFirst + 176 + 0x49
	synthFinger113  = synthGoodsFirst + 2*176 + 0x49
	synthFinger114  = synthGoodsFirst + 3*176 + 0x49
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

// synthQoL describes the five edited tables of a synthetic regulation.
type synthQoL struct {
	menuFile, gameFile, camFile string
	menuType, gameType, camType string
	menuSize, gameSize, camSize int
	torrentRow, lockOnRow       int32
	unusedRow                   int32
	phantomFile, phantomType    string
	phantomSize                 int
	paleRow, faintRow           int32
	anchorRow                   int32
	goodsFile, goodsType        string
	goodsSize                   int
	fingerRows                  [3]int32
}

// synthCam is one camera row and its distance, height and field of view.
type synthCam struct {
	id     int32
	values [3]float32
}

var camOffsets = [3]int{0x00, 0x0C, 0x14}

// synthOtherCams follow the four player rows: the boundary IDs around the enemy
// range, the anchor, and rows outside the range.
var synthOtherCams = []synthCam{
	{1, [3]float32{3.8, 1.45, 48}},
	{1999, [3]float32{4.5, 1.87, 54.5}},
	{2000, [3]float32{5.5, 1.87, 45}},
	{3250, [3]float32{4, 1.65, 48}},
	{9999, [3]float32{12, 2.2, 56}},
	{10000, [3]float32{6, 1.5, 50}},
	{600000, [3]float32{7, 1.6, 43}},
}

// camRowOff returns the BND4 offset of one of synthOtherCams.
func camRowOff(id int32) int {
	i := slices.IndexFunc(synthOtherCams, func(c synthCam) bool { return c.id == id })
	return synthFootCam + (4+i)*128
}

// withCam sets one camera field, by index into camOffsets, of the given rows.
func withCam(bnd4 []byte, field int, rows map[int32]float32) []byte {
	values := map[int]float32{}
	for id, v := range rows {
		values[camRowOff(id)+camOffsets[field]] = v
	}
	return withF32(bnd4, values)
}

var goodQoL = synthQoL{
	"MenuCommonParam.param", "GameSystemCommonParam.param", "LockCamParam.param",
	"MENU_COMMON_PARAM_ST", "GAME_SYSTEM_COMMON_PARAM_ST", "LOCK_CAM_PARAM_ST",
	256, 1024, 128, 1000, 1001,
	3010,
	phantomParamName, phantomParamType,
	phantomRowSize,
	200, 201,
	3250,
	"EquipParamGoods.param", "EQUIP_PARAM_GOODS_ST",
	176,
	[3]int32{107, 113, 114},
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
// compressible filler between them and NetworkParam.
func (q synthQoL) bnd4() []byte {
	menu := singleRowParam(q.menuType, q.menuSize)
	game := singleRowParam(q.gameType, q.gameSize)
	cam := syntheticParam(q.camType, 0, 4+len(synthOtherCams), q.camSize, func(row []byte) {
		for i := range row {
			row[i] = byte(i%89 + 1)
		}
	})
	for i, id := range []int32{q.torrentRow, q.lockOnRow, q.unusedRow} {
		binary.LittleEndian.PutUint32(cam[0x40+(i+1)*24:], uint32(id))
	}
	for i, c := range synthOtherCams {
		id := c.id
		if id == enemyAnchorRow.id {
			id = q.anchorRow
		}
		binary.LittleEndian.PutUint32(cam[0x40+(4+i)*24:], uint32(id))
	}

	phantomRow := 0
	phantom := syntheticParam(q.phantomType, 60, 13, q.phantomSize, func(row []byte) {
		for i := range row {
			row[i] = byte(i%83 + 1)
		}
		colours := map[int]SummonColour{}
		for _, r := range documentedRoles {
			colours[r.index] = r.vanilla
		}
		if c, ok := colours[phantomRow]; ok {
			copy(row[0x14:], colourBytes(c))
		}
		phantomRow++
	})
	binary.LittleEndian.PutUint32(phantom[0x40+11*24:], uint32(q.paleRow))
	binary.LittleEndian.PutUint32(phantom[0x40+12*24:], uint32(q.faintRow))
	network := make([]byte, 0x400)
	network[0x2D] = 0x04
	network[0x48] = 0x60

	goods := syntheticParam(q.goodsType, 102, 5, q.goodsSize, func(row []byte) {
		for i := range row {
			row[i] = byte(i%79 + 1)
		}
	})
	// The neighbours 102 (bit off) and 135 (bit on) must keep their byte.
	for i, id := range []int32{102, q.fingerRows[0], q.fingerRows[1], q.fingerRows[2], 135} {
		binary.LittleEndian.PutUint32(goods[0x40+i*24:], uint32(id))
		goods[0x40+5*24+0x40+i*q.goodsSize+0x49] = []byte{0x80, 0x01, 0x81, 0x55, 0x41}[i]
	}

	files := map[string][]byte{
		q.menuFile: menu, q.gameFile: game, q.camFile: cam,
		q.phantomFile: phantom, networkParamName: network, q.goodsFile: goods,
	}
	offsets := map[string]int{
		q.menuFile: synthMenuOff, q.gameFile: synthGameSystemOff, q.camFile: synthLockCamOff,
		q.phantomFile: synthQoLPhantomOff, networkParamName: synthQoLNetworkOff, q.goodsFile: synthGoodsOff,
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
	putF32(bnd4, synthFootCam+0x0C, 1.45)
	putF32(bnd4, synthFootCam+0x14, 48)
	for _, row := range []int{synthTorrent, synthTorrentLock, synthUnusedCam} {
		putF32(bnd4, row, 4.5)
		putF32(bnd4, row+0x0C, 1.87)
		putF32(bnd4, row+0x14, 54.5)
	}
	if q.camSize == 128 {
		for _, c := range synthOtherCams {
			for i, v := range c.values {
				putF32(bnd4, camRowOff(c.id)+camOffsets[i], v)
			}
		}
	}
	if q.phantomSize == phantomRowSize {
		for off, v := range map[int]float32{
			synthSpiritPale: 0.1, synthSpiritPale + 0x04: 0.25, synthSpiritPale + 0x08: 0.9,
			synthSpiritFaint: 0.1, synthSpiritFaint + 0x04: 0.2, synthSpiritFaint + 0x08: 0.25,
		} {
			putF32(bnd4, off, v)
		}
	}
	return bnd4
}

func withBytes(bnd4 []byte, values map[int]byte) []byte {
	changed := bytes.Clone(bnd4)
	for off, v := range values {
		changed[off] = v
	}
	return changed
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
	allOff = map[string]string{
		"respawn": "off", "compass": "off", "map": "off", "spirits": "off", "spiritColour": "off",
		"phantomFingers": "off",
	}
	vanillaValues = map[string]float32{
		"footDistance": 3.8, "footHeight": 1.45, "footFov": 48,
		"torrentDistance": 4.5, "torrentHeight": 1.87, "torrentFov": 54.5,
	}

	// switchBytes lists the BND4 floats each switch writes when turned on.
	switchBytes = map[string]map[int]float32{
		"respawn": {synthMenuRow: 1.0},
		"compass": {synthMenuRow + 0x70: 150},
		"map":     {synthMenuRow + 0x38: 800, synthMenuRow + 0xC8: 0.2},
		"spirits": {synthSpirit + 0x220: 0.1},
		"spiritColour": {
			synthSpiritPale: 0, synthSpiritPale + 0x04: 0, synthSpiritPale + 0x08: 1,
			synthSpiritFaint: 0, synthSpiritFaint + 0x04: 0, synthSpiritFaint + 0x08: 1,
		},
	}
	// switchBits lists the BND4 bytes each one-bit switch leaves when turned on.
	switchBits = map[string]map[int]byte{
		"phantomFingers": {synthFinger107: 0x00, synthFinger113: 0x80, synthFinger114: 0x54},
	}
	sliderOffsets = map[string][]int{
		"footDistance":    {synthFootCam},
		"footHeight":      {synthFootCam + 0x0C},
		"footFov":         {synthFootCam + 0x14},
		"torrentDistance": {synthTorrent, synthTorrentLock},
		"torrentHeight":   {synthTorrent + 0x0C, synthTorrentLock + 0x0C},
		"torrentFov":      {synthTorrent + 0x14, synthTorrentLock + 0x14},
	}
	sliderLimits = map[string][]float32{
		"footDistance": {2.5, 8}, "footHeight": {1, 2.5}, "footFov": {43, 56},
		"torrentDistance": {2.5, 8}, "torrentHeight": {1, 2.5}, "torrentFov": {43, 56},
	}
)

func allOnChange() QualityOfLifeChange {
	return QualityOfLifeChange{
		Switches: map[string]bool{
			"respawn": true, "compass": true, "map": true, "spirits": true, "spiritColour": true,
			"phantomFingers": true,
		},
		Sliders: map[string]float32{
			"footDistance": 6, "footHeight": 1, "footFov": 56,
			"torrentDistance": 2.5, "torrentHeight": 2.5, "torrentFov": 43,
		},
	}
}

func allDefaultChange() QualityOfLifeChange {
	return QualityOfLifeChange{
		Switches: map[string]bool{
			"respawn": false, "compass": false, "map": false, "spirits": false, "spiritColour": false,
			"phantomFingers": false,
		},
		Sliders: maps.Clone(vanillaValues),
	}
}

func allOnBytes(bnd4 []byte) []byte {
	want := bytes.Clone(bnd4)
	for _, values := range switchBytes {
		want = withF32(want, values)
	}
	for _, values := range switchBits {
		want = withBytes(want, values)
	}
	for id, value := range allOnChange().Sliders {
		for _, off := range sliderOffsets[id] {
			want = withF32(want, map[int]float32{off: value})
		}
	}
	want = withCam(want, 0, map[int32]float32{2000: 7.7, 3250: 6.2, 9999: 14.2})
	want = withCam(want, 1, map[int32]float32{2000: 1.42, 3250: 1.2, 9999: 1.75})
	return withCam(want, 2, map[int32]float32{2000: 53, 3250: 56, 9999: 64})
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
		`{"id":"compass","label":"Longer compass range","description":"Your map markers show from 150 m. Default: 50 m.","state":"off"},` +
		`{"id":"map","label":"Faster world map","description":"The cursor moves about twice as fast and zoom takes 0.2 s. Default: 0.5 s.","state":"off"},` +
		`{"id":"spirits","label":"Walk through spirit ashes","description":"A spirit in your way lets you pass after 0.1 s. Default: 0.5 s.","state":"off"},` +
		`{"id":"spiritColour","label":"Natural spirit ash colours","description":"Spirit ashes lose their pale glow and show their own colours.","state":"off"},` +
		`{"id":"phantomFingers","label":"Keep phantom fingers out of quick slots","description":"The finger you get as an invader goes to your inventory only.","state":"off"}` +
		`],"sliders":[` +
		`{"id":"footDistance","group":"On foot","label":"Distance","unit":" m","min":2.5,"max":8,"step":0.1,"default":3.8,"value":3.8},` +
		`{"id":"footHeight","group":"On foot","label":"Height","unit":" m","min":1,"max":2.5,"step":0.01,"default":1.45,"value":1.45},` +
		`{"id":"footFov","group":"On foot","label":"Field of view","unit":"°","min":43,"max":56,"step":0.5,"default":48,"value":48},` +
		`{"id":"torrentDistance","group":"On Torrent","label":"Distance","unit":" m","min":2.5,"max":8,"step":0.1,"default":4.5,"value":4.5},` +
		`{"id":"torrentHeight","group":"On Torrent","label":"Height","unit":" m","min":1,"max":2.5,"step":0.01,"default":1.87,"value":1.87},` +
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

// enemyBytes holds the enemy cameras at both limits of every foot slider.
var enemyBytes = map[string]struct {
	field int
	rows  map[float32]map[int32]float32
}{
	"footDistance": {0, map[float32]map[int32]float32{
		2.5: {2000: 4.2, 3250: 2.7, 9999: 10.7},
		8:   {2000: 9.7, 3250: 8.2, 9999: 16.2},
	}},
	"footHeight": {1, map[float32]map[int32]float32{
		1:   {2000: 1.42, 3250: 1.2, 9999: 1.75},
		2.5: {2000: 2.92, 3250: 2.7, 9999: 3.25},
	}},
	"footFov": {2, map[float32]map[int32]float32{
		43: {2000: 40, 3250: 43, 9999: 51},
		56: {2000: 53, 3250: 56, 9999: 64},
	}},
}

func TestPatchQualityOfLifeEnemyCamerasDoNotDrift(t *testing.T) {
	bnd4 := goodQoL.bnd4()
	ud11 := summonUserData11(t, bnd4)
	for _, change := range []map[string]float32{
		{"footDistance": 8}, {"footDistance": 2.5}, {"footDistance": 3.857}, {"footDistance": 6.005},
		{"footHeight": 1}, {"footHeight": 1.455}, {"footHeight": 2.5}, {"footHeight": 1.01},
		{"footFov": 43}, {"footFov": 55.555}, {"footFov": 56},
		{"footDistance": 7.3, "footHeight": 1.99, "footFov": 45.5},
	} {
		ud11 = patchQoL(t, ud11, QualityOfLifeChange{Sliders: change})
	}

	// The last values: distance +3.5, height +0.54, field of view -2.5.
	want := withF32(bnd4, map[int]float32{synthFootCam: 7.3, synthFootCam + 0x0C: 1.99, synthFootCam + 0x14: 45.5})
	want = withCam(want, 0, map[int32]float32{2000: 9, 3250: 7.5, 9999: 15.5})
	want = withCam(want, 1, map[int32]float32{2000: 2.41, 3250: 2.19, 9999: 2.74})
	want = withCam(want, 2, map[int32]float32{2000: 42.5, 3250: 45.5, 9999: 53.5})
	assertRegulation(t, ud11, want)

	restored := patchQoL(t, ud11, QualityOfLifeChange{Sliders: map[string]float32{
		"footDistance": 3.8, "footHeight": 1.45, "footFov": 48,
	}})
	assertRegulation(t, restored, bnd4)
}

func TestPatchQualityOfLifeRepairsUnshiftedEnemyCameras(t *testing.T) {
	// An earlier build changed row 0 only.
	bnd4 := goodQoL.bnd4()
	legacy := withF32(bnd4, map[int]float32{synthFootCam: 8})
	ud11 := summonUserData11(t, legacy)

	for value, rows := range map[float32]map[int32]float32{
		8: {2000: 9.7, 3250: 8.2, 9999: 16.2}, // the value row 0 already holds
		6: {2000: 7.7, 3250: 6.2, 9999: 14.2},
	} {
		patched := patchQoL(t, ud11, QualityOfLifeChange{Sliders: map[string]float32{"footDistance": value}})
		assertRegulation(t, patched, withCam(withF32(legacy, map[int]float32{synthFootCam: value}), 0, rows))
	}
	reset := patchQoL(t, ud11, QualityOfLifeChange{Sliders: map[string]float32{"footDistance": 3.8}})
	assertRegulation(t, reset, bnd4)
}

func TestPatchQualityOfLifeSameValueMovesEnemyCamerasOnce(t *testing.T) {
	vanilla := summonUserData11(t, goodQoL.bnd4())
	for _, change := range []map[string]float32{
		{"footDistance": 2.675}, {"footDistance": 6.005}, {"footHeight": 1.455}, {"footFov": 55.555},
	} {
		once := patchQoL(t, vanilla, QualityOfLifeChange{Sliders: change})
		twice := patchQoL(t, once, QualityOfLifeChange{Sliders: change})
		if !bytes.Equal(once, twice) {
			t.Errorf("%v changed the save again", change)
		}
	}
}

func TestPatchQualityOfLifeRefusesForeignEnemyCameras(t *testing.T) {
	for name, tc := range map[string]struct {
		rows   map[int32]float32
		change float32
		ok     bool
	}{
		"anchor moved alone":         {map[int32]float32{3250: 10}, 2.5, false},
		"overflow":                   {map[int32]float32{3250: -math.MaxFloat32, 2000: math.MaxFloat32}, 8, false},
		"result of zero":             {map[int32]float32{2000: 1.3}, 2.5, false},
		"smallest result above zero": {map[int32]float32{2000: 1.31}, 2.5, true},
	} {
		t.Run(name, func(t *testing.T) {
			ud11 := summonUserData11(t, withCam(goodQoL.bnd4(), 0, tc.rows))
			original := bytes.Clone(ud11)
			patched, err := PatchQualityOfLife(ud11, QualityOfLifeChange{Sliders: map[string]float32{"footDistance": tc.change}})
			if tc.ok {
				if err != nil {
					t.Fatal(err)
				}
				readQoL(t, patched)
				return
			}
			if patched != nil || err == nil || !strings.Contains(err.Error(), "footDistance would set") {
				t.Errorf("patched %d bytes, err = %v", len(patched), err)
			}
			if !bytes.Equal(ud11, original) {
				t.Error("input was changed")
			}
			// Settings that leave the enemy cameras alone still work.
			patchQoL(t, ud11, QualityOfLifeChange{Switches: map[string]bool{"respawn": true}})
		})
	}
}

func TestPatchQualityOfLifeSliders(t *testing.T) {
	bnd4 := goodQoL.bnd4()
	vanilla := summonUserData11(t, bnd4)

	for id, offs := range sliderOffsets {
		for _, v := range sliderLimits[id] {
			patched := patchQoL(t, vanilla, QualityOfLifeChange{Sliders: map[string]float32{id: v}})
			want := bnd4
			for _, off := range offs {
				want = withF32(want, map[int]float32{off: v})
			}
			if enemies, ok := enemyBytes[id]; ok {
				want = withCam(want, enemies.field, enemies.rows[v])
			}
			assertRegulation(t, patched, want)
			if _, values := readQoL(t, patched); values[id] != v {
				t.Errorf("%s = %v, want %v", id, values[id], v)
			}
			restored := patchQoL(t, patched, QualityOfLifeChange{Sliders: map[string]float32{id: vanillaValues[id]}})
			assertRegulation(t, restored, bnd4)
		}
	}
}

func TestQualityOfLifeCustomValuesSurvivePartialChanges(t *testing.T) {
	// One field of a six-field switch at its "on" value, foreign values and
	// camera values outside the range. The compass no longer owns 0x74.
	custom := withF32(goodQoL.bnd4(), map[int]float32{
		synthSpiritPale + 0x08: 1, synthMenuRow + 0x70: 100, synthMenuRow + 0x74: 150,
		synthMenuRow: 2, synthFootCam: 12, synthFootCam + 0x0C: 3,
	})
	ud11 := summonUserData11(t, custom)

	states, values := readQoL(t, ud11)
	wantStates := map[string]string{
		"respawn": "custom", "compass": "custom", "map": "off", "spirits": "off", "spiritColour": "custom",
		"phantomFingers": "off",
	}
	if !maps.Equal(states, wantStates) || values["footDistance"] != 12 || values["footHeight"] != 3 {
		t.Fatalf("read = %v, %v", states, values)
	}

	patched := patchQoL(t, ud11, QualityOfLifeChange{
		Switches: map[string]bool{"map": true},
		Sliders:  map[string]float32{"torrentFov": 50},
	})
	want := withF32(custom, switchBytes["map"])
	assertRegulation(t, patched,
		withF32(want, map[int]float32{synthTorrent + 0x14: 50, synthTorrentLock + 0x14: 50}))

	fixed := patchQoL(t, ud11, QualityOfLifeChange{Switches: map[string]bool{"compass": false}})
	assertRegulation(t, fixed, withF32(custom, map[int]float32{synthMenuRow + 0x70: 50}))
}

func TestPatchQualityOfLifeTorrentRowsThatDiffer(t *testing.T) {
	// Row 1000 is shown; a change writes both rows, also when row 1000 already
	// holds the value.
	bnd4 := goodQoL.bnd4()
	ud11 := summonUserData11(t, withF32(bnd4, map[int]float32{synthTorrentLock + 0x0C: 2.2}))
	if _, values := readQoL(t, ud11); values["torrentHeight"] != 1.87 {
		t.Fatalf("values = %v", values)
	}
	patched := patchQoL(t, ud11, QualityOfLifeChange{Sliders: map[string]float32{"torrentHeight": 1.87}})
	assertRegulation(t, patched, bnd4)
}

func TestQualityOfLifeDoesNotNeedRow3010(t *testing.T) {
	q := goodQoL
	q.unusedRow = 3011
	readQoL(t, patchQoL(t, summonUserData11(t, q.bnd4()), allOnChange()))
}

func TestPatchQualityOfLifePhantomFingers(t *testing.T) {
	bnd4 := goodQoL.bnd4()
	on := withBytes(bnd4, switchBits["phantomFingers"])
	change := func(v bool) QualityOfLifeChange {
		return QualityOfLifeChange{Switches: map[string]bool{"phantomFingers": v}}
	}
	check := func(t *testing.T, ud11 []byte, state string, want []byte) {
		t.Helper()
		states := maps.Clone(allOff)
		states["phantomFingers"] = state
		if got, _ := readQoL(t, ud11); !maps.Equal(got, states) {
			t.Errorf("states = %v, want %v", got, states)
		}
		assertRegulation(t, ud11, want)
	}

	vanilla := summonUserData11(t, bnd4)
	check(t, vanilla, "off", bnd4)
	patched := patchQoL(t, vanilla, change(true))
	check(t, patched, "on", on)
	check(t, patchQoL(t, patched, change(false)), "off", bnd4)

	// One row, then two rows, already without the bit.
	for name, offs := range map[string][]int{
		"row 107": {synthFinger107}, "row 113": {synthFinger113}, "row 114": {synthFinger114},
		"rows 107 and 114": {synthFinger107, synthFinger114},
	} {
		t.Run(name+" differs", func(t *testing.T) {
			custom := bytes.Clone(bnd4)
			for _, off := range offs {
				custom[off] = on[off]
			}
			ud11 := summonUserData11(t, custom)
			check(t, ud11, "custom", custom)
			check(t, patchQoL(t, ud11, change(true)), "on", on)
			check(t, patchQoL(t, ud11, change(false)), "off", bnd4)
		})
	}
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

	// Block n holds BND4 offsets n*64 KiB onwards: menu 1, game system 3, camera 5,
	// phantom 7, goods 10.
	for _, tc := range []struct {
		name    string
		change  QualityOfLifeChange
		want    []byte
		rewrite []int
	}{
		{"all", allOnChange(), allOnBytes(bnd4), []int{1, 3, 5, 7, 10}},
		{"phantom fingers only", QualityOfLifeChange{Switches: map[string]bool{"phantomFingers": true}},
			withBytes(bnd4, switchBits["phantomFingers"]), []int{10}},
		{"spirit colour only", QualityOfLifeChange{Switches: map[string]bool{"spiritColour": true}},
			withF32(bnd4, switchBytes["spiritColour"]), []int{7}},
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

	// PhantomParam costs nothing more once player colours rewrote its block.
	coloured := patchRole(t, ud11, "invaders", "pink")
	patchQoL(t, coloured, QualityOfLifeChange{Switches: map[string]bool{"spiritColour": true}})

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

	untouched := bytes.Clone(full)
	patched, err = PatchQualityOfLife(full, QualityOfLifeChange{Switches: map[string]bool{"phantomFingers": true}})
	if patched != nil || err == nil || !strings.Contains(err.Error(), "no room left") {
		t.Errorf("phantom fingers on a full save = %d bytes, %v", len(patched), err)
	}
	if !bytes.Equal(full, untouched) {
		t.Error("input was modified")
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
			wantStates := map[string]string{
				"respawn": "on", "compass": "on", "map": "on", "spirits": "on", "spiritColour": "on",
				"phantomFingers": "on",
			}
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

func TestQualityOfLifeOnPC(t *testing.T) {
	vanilla := summonUserData11(t, goodQoL.bnd4())
	patched := assertPCPatchMatchesPS4(t, vanilla, func(ud11 []byte) ([]byte, error) {
		return PatchQualityOfLife(ud11, allOnChange())
	})
	q, err := ReadQualityOfLife(patched)
	if err != nil {
		t.Fatalf("ReadQualityOfLife: %v", err)
	}
	for _, s := range q.Switches {
		if s.State != "on" {
			t.Errorf("%s = %q, want on", s.ID, s.State)
		}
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
		{"missing row 1000", "no row 1000", func(q *synthQoL) { q.torrentRow = 999 }},
		{"missing row 1001", "no row 1001", func(q *synthQoL) { q.lockOnRow = 1002 }},
		{"no phantom table", "PhantomParam.param not found", func(q *synthQoL) { q.phantomFile = "D.param" }},
		{"wrong phantom type", layout, func(q *synthQoL) { q.phantomType = "OTHER_PARAM_ST" }},
		{"wrong phantom stride", layout, func(q *synthQoL) { q.phantomSize = 60 }},
		{"missing anchor row 3250", "no row 3250", func(q *synthQoL) { q.anchorRow = 3251 }},
		{"missing row 200", "no row 200", func(q *synthQoL) { q.paleRow = 199 }},
		{"missing row 201", "no row 201", func(q *synthQoL) { q.faintRow = 202 }},
		{"no goods table", "EquipParamGoods.param not found", func(q *synthQoL) { q.goodsFile = "E.param" }},
		{"wrong goods type", layout, func(q *synthQoL) { q.goodsType = "OTHER_PARAM_ST" }},
		{"shorter goods row", layout, func(q *synthQoL) { q.goodsSize = 160 }},
		{"longer goods row", layout, func(q *synthQoL) { q.goodsSize = 192 }},
		{"missing row 107", "no row 107", func(q *synthQoL) { q.fingerRows[0] = 108 }},
		{"missing row 113", "no row 113", func(q *synthQoL) { q.fingerRows[1] = 112 }},
		{"missing row 114", "no row 114", func(q *synthQoL) { q.fingerRows[2] = 115 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := goodQoL
			tc.change(&q)
			assertQoLRefused(t, summonUserData11(t, q.bnd4()), tc.wantErr)
		})
	}

	for name, off := range map[string]int{
		"menu": synthMenuRow + 0xC8, "game system": synthSpirit + 0x220, "camera": synthTorrent + 0x14,
		"lock-on camera": synthTorrentLock + 0x0C, "phantom": synthSpiritFaint + 0x08,
		"first enemy camera": camRowOff(2000), "anchor camera": camRowOff(3250) + 0x14,
		"last enemy camera": camRowOff(9999) + 0x0C,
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
		{"footHeight must be", QualityOfLifeChange{Sliders: map[string]float32{"footHeight": 0.99}}},
		{"torrentHeight must be", QualityOfLifeChange{Sliders: map[string]float32{"torrentHeight": 2.51}}},
		{"torrentHeight must be", QualityOfLifeChange{Sliders: map[string]float32{"torrentHeight": nan}}},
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
