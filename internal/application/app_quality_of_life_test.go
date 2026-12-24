package application

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"math"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode/utf16"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
)

const (
	qolMenuOff   = 0x12000
	qolGameOff   = 0x24000
	qolCameraOff = 0x28000
	qolGoodsOff  = 0x2C000
)

// qolSingleRow builds a one-row PARAM: the type name follows the row.
func qolSingleRow(paramType string, rowSize int) []byte {
	p := make([]byte, 88+rowSize+0x40)
	binary.LittleEndian.PutUint16(p[0x0A:], 1)
	binary.LittleEndian.PutUint64(p[0x10:], uint64(88+rowSize))
	p[0x2D], p[0x2E] = 0x85, 7
	binary.LittleEndian.PutUint64(p[0x48:], 88)
	copy(p[88+rowSize:], paramType)
	return p
}

func qolCamera() []byte {
	const typeOff = 0x40 + 5*24
	const dataOff = typeOff + 0x40
	p := make([]byte, dataOff+5*128)
	binary.LittleEndian.PutUint16(p[0x0A:], 5)
	binary.LittleEndian.PutUint64(p[0x10:], typeOff)
	p[0x2D], p[0x2E] = 0x85, 7
	copy(p[typeOff:], "LOCK_CAM_PARAM_ST")
	for i, id := range []uint32{0, 1000, 1001, 3010, 3250} {
		binary.LittleEndian.PutUint32(p[0x40+i*24:], id)
		binary.LittleEndian.PutUint64(p[0x40+i*24+8:], uint64(dataOff+i*128))
	}
	return p
}

// qolPhantom holds the summon colour row and the two spirit ash rows.
func qolPhantom() []byte {
	const typeOff = 0x40 + 3*24
	const dataOff = typeOff + 0x40
	p := make([]byte, dataOff+3*56)
	binary.LittleEndian.PutUint16(p[0x0A:], 3)
	binary.LittleEndian.PutUint64(p[0x10:], typeOff)
	p[0x2D], p[0x2E] = 0x85, 7
	copy(p[typeOff:], "PHANTOM_PARAM_ST")
	for i, id := range []uint32{61, 200, 201} {
		binary.LittleEndian.PutUint32(p[0x40+i*24:], id)
		binary.LittleEndian.PutUint64(p[0x40+i*24+8:], uint64(dataOff+i*56))
	}
	copy(p[dataOff+0x14:], []byte{200, 120, 80, 0, 65, 95})
	for i, v := range []float32{0.1, 0.25, 0.9} {
		binary.LittleEndian.PutUint32(p[dataOff+56+i*4:], math.Float32bits(v))
	}
	for i, v := range []float32{0.1, 0.2, 0.25} {
		binary.LittleEndian.PutUint32(p[dataOff+2*56+i*4:], math.Float32bits(v))
	}
	return p
}

// qolGoods holds the three phantom finger rows. Byte 0x49 of each has the auto
// equip bit set and different other bits.
func qolGoods() []byte {
	const typeOff = 0x40 + 3*24
	const dataOff = typeOff + 0x40
	p := make([]byte, dataOff+3*176)
	binary.LittleEndian.PutUint16(p[0x0A:], 3)
	binary.LittleEndian.PutUint64(p[0x10:], typeOff)
	p[0x2D], p[0x2E] = 0x85, 7
	copy(p[typeOff:], "EQUIP_PARAM_GOODS_ST")
	for i, id := range []uint32{107, 113, 114} {
		binary.LittleEndian.PutUint32(p[0x40+i*24:], id)
		binary.LittleEndian.PutUint64(p[0x40+i*24+8:], uint64(dataOff+i*176))
		p[dataOff+i*176+0x49] = []byte{0x01, 0x81, 0x55}[i]
	}
	return p
}

// qolUserData11 is the summon colour regulation with the other vanilla quality
// of life tables added. It overwrites the raw blocks of that fixture in place.
func qolUserData11(t *testing.T) []byte {
	t.Helper()
	menu := qolSingleRow("MENU_COMMON_PARAM_ST", 256)
	game := qolSingleRow("GAME_SYSTEM_COMMON_PARAM_ST", 1024)
	camera := qolCamera()
	for _, v := range []struct {
		param []byte
		off   int
		value float32
	}{
		{menu, 88, 3.8}, {menu, 88 + 0x38, 420}, {menu, 88 + 0x70, 50}, {menu, 88 + 0x74, 50},
		{menu, 88 + 0xC8, 0.5}, {game, 88 + 0x220, 0.5},
		{camera, 0xF8, 3.8}, {camera, 0xF8 + 0x0C, 1.45}, {camera, 0xF8 + 0x14, 48},
		{camera, 0xF8 + 128, 4.5}, {camera, 0xF8 + 128 + 0x0C, 1.87}, {camera, 0xF8 + 128 + 0x14, 54.5},
		{camera, 0xF8 + 256, 4.5}, {camera, 0xF8 + 256 + 0x0C, 1.87}, {camera, 0xF8 + 256 + 0x14, 54.5},
		{camera, 0xF8 + 512, 4}, {camera, 0xF8 + 512 + 0x0C, 1.65}, {camera, 0xF8 + 512 + 0x14, 48},
	} {
		binary.LittleEndian.PutUint32(v.param[v.off:], math.Float32bits(v.value))
	}

	bnd4 := goodSummonRegulation.bnd4()
	binary.LittleEndian.PutUint32(bnd4[0x0C:], 6)
	nameOff := 0x600
	for i, f := range []struct {
		name    string
		off     int
		content []byte
	}{
		{"MenuCommonParam.param", qolMenuOff, menu},
		{"GameSystemCommonParam.param", qolGameOff, game},
		{"LockCamParam.param", qolCameraOff, camera},
		{"EquipParamGoods.param", qolGoodsOff, qolGoods()},
	} {
		entry := 0x40 + (2+i)*0x24
		binary.LittleEndian.PutUint64(bnd4[entry+8:], uint64(len(f.content)))
		binary.LittleEndian.PutUint32(bnd4[entry+24:], uint32(f.off))
		binary.LittleEndian.PutUint32(bnd4[entry+32:], uint32(nameOff))
		for _, u := range utf16.Encode([]rune(f.name)) {
			binary.LittleEndian.PutUint16(bnd4[nameOff:], u)
			nameOff += 2
		}
		nameOff += 2
		copy(bnd4[f.off:], f.content)
	}

	// The second entry of the fixture is PhantomParam.
	phantom := qolPhantom()
	binary.LittleEndian.PutUint64(bnd4[0x40+0x24+8:], uint64(len(phantom)))
	copy(bnd4[binary.LittleEndian.Uint32(bnd4[0x40+0x24+24:]):], phantom)

	ud11 := goodSummonRegulation.userData11(t)
	block, err := aes.NewCipher([]byte{
		0x99, 0xBF, 0xFC, 0x36, 0x6A, 0x6B, 0xC8, 0xC6, 0xF5, 0x82, 0x7D, 0x09, 0x36, 0x02, 0xD6, 0x76,
		0xC4, 0x28, 0x92, 0xA0, 0x1C, 0x20, 0x7F, 0xB0, 0x24, 0xD3, 0xAF, 0x4E, 0x49, 0x3F, 0xEF, 0x99,
	})
	if err != nil {
		t.Fatalf("aes: %v", err)
	}
	// The IV follows the 16-byte PS4 header, then the ciphertext.
	iv, body := ud11[0x10:0x20], ud11[0x20:]
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(body, body)
	off := 76 + 6 // DCX header, ZSTD frame header
	for start := 0; start < len(bnd4); start += 0x10000 {
		off += 3 // block header
		off += copy(body[off:], bnd4[start:min(start+0x10000, len(bnd4))])
	}
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(body, body)
	return ud11
}

func qolState(t *testing.T, app *App) (switches map[string]string, sliders map[string]float32) {
	t.Helper()
	q, err := app.GetQualityOfLife()
	if err != nil {
		t.Fatalf("GetQualityOfLife: %v", err)
	}
	switches, sliders = map[string]string{}, map[string]float32{}
	for _, s := range q.Switches {
		switches[s.ID] = s.State
	}
	for _, s := range q.Sliders {
		sliders[s.ID] = s.Value
	}
	return switches, sliders
}

var qolChange = core.QualityOfLifeChange{
	Switches: map[string]bool{"spiritColour": true, "spirits": true, "respawn": true, "map": false},
	Sliders: map[string]float32{
		"torrentFov": 50.5, "torrentHeight": 2.1, "footDistance": 6, "footHeight": 1.45, "footFov": 48,
	},
}

func TestSetQualityOfLifeChangesOnlyUserData11(t *testing.T) {
	ud11 := qolUserData11(t)
	app := summonApp(t, false, ud11)
	switches, sliders := qolState(t, app)
	if switches["respawn"] != "off" || switches["spiritColour"] != "off" || sliders["footDistance"] != 3.8 ||
		sliders["footHeight"] != 1.45 || sliders["torrentHeight"] != 1.87 {
		t.Fatalf("vanilla = %v, %v", switches, sliders)
	}
	if !bytes.Equal(app.save.UserData11, ud11) {
		t.Fatal("GetQualityOfLife mutated UserData11")
	}

	if err := app.SetQualityOfLife(qolChange); err != nil {
		t.Fatalf("SetQualityOfLife: %v", err)
	}
	switches, sliders = qolState(t, app)
	if switches["respawn"] != "on" || switches["spirits"] != "on" || switches["map"] != "off" ||
		switches["spiritColour"] != "on" || sliders["footDistance"] != 6 || sliders["torrentFov"] != 50.5 ||
		sliders["footHeight"] != 1.45 || sliders["torrentHeight"] != 2.1 {
		t.Fatalf("after = %v, %v", switches, sliders)
	}
	want := summonSave(ud11)
	want.UserData11 = app.save.UserData11
	if !reflect.DeepEqual(app.save, want) {
		t.Fatal("something outside UserData11 changed")
	}
}

func TestSetQualityOfLifeJournal(t *testing.T) {
	ud11 := qolUserData11(t)
	coarse := []string{"quality_of_life_requested", "quality_of_life_finished"}

	t.Run("debug off", func(t *testing.T) {
		app := summonApp(t, false, ud11)
		if err := app.SetQualityOfLife(qolChange); err != nil {
			t.Fatalf("SetQualityOfLife: %v", err)
		}
		if got := recordEvents(app.journal.Tail()); !slices.Equal(got, coarse) {
			t.Fatalf("events = %v, want %v", got, coarse)
		}
	})

	t.Run("debug on, change then no change", func(t *testing.T) {
		app := summonApp(t, true, ud11)
		if err := app.SetQualityOfLife(qolChange); err != nil {
			t.Fatalf("SetQualityOfLife: %v", err)
		}
		records := app.journal.Tail()

		// Only real changes, in definition order: map, footHeight and footFov kept
		// their value.
		want := [][3]string{
			{"quality_of_life_respawn", "off", "on"},
			{"quality_of_life_spirits", "off", "on"},
			{"quality_of_life_spiritColour", "off", "on"},
			{"quality_of_life_footDistance", "3.8", "6"},
			{"quality_of_life_torrentHeight", "1.87", "2.1"},
			{"quality_of_life_torrentFov", "54.5", "50.5"},
		}
		events := []string{coarse[0]}
		for _, event := range []string{eventAdvancedChangeBefore, eventAdvancedChangePlanned, eventAdvancedChangeFinished} {
			events = append(events, slices.Repeat([]string{event}, len(want))...)
		}
		events = append(events, coarse[1])
		if got := recordEvents(records); !slices.Equal(got, events) {
			t.Fatalf("events = %v, want %v", got, events)
		}
		for i, w := range want {
			rec := records[1+2*len(want)+i]
			got := [3]string{operationField(rec, "field"), operationField(rec, "before"), operationField(rec, "after")}
			if got != w || operationField(rec, "action") != "quality_of_life_apply" ||
				operationField(rec, "outcome") != "success" {
				t.Errorf("finished %d = %v (%+v), want %v", i, got, rec.Fields, w)
			}
		}

		changed := bytes.Clone(app.save.UserData11)
		if err := app.SetQualityOfLife(qolChange); err != nil {
			t.Fatalf("SetQualityOfLife again: %v", err)
		}
		if got := recordEvents(app.journal.Tail()[len(records):]); !slices.Equal(got, coarse) {
			t.Fatalf("no-op events = %v, want %v", got, coarse)
		}
		if !bytes.Equal(app.save.UserData11, changed) {
			t.Fatal("setting the stored values changed UserData11")
		}
	})
}

func TestSetQualityOfLifePhantomFingers(t *testing.T) {
	ud11 := qolUserData11(t)
	app := summonApp(t, true, ud11)
	if switches, _ := qolState(t, app); switches["phantomFingers"] != "off" {
		t.Fatalf("vanilla = %v", switches)
	}

	seen := 0
	for _, step := range []struct {
		on            bool
		before, after string
	}{{true, "off", "on"}, {false, "on", "off"}} {
		change := core.QualityOfLifeChange{Switches: map[string]bool{"phantomFingers": step.on}}
		if err := app.SetQualityOfLife(change); err != nil {
			t.Fatalf("SetQualityOfLife(%v): %v", step.on, err)
		}
		if switches, _ := qolState(t, app); switches["phantomFingers"] != step.after {
			t.Fatalf("state = %v, want %v", switches["phantomFingers"], step.after)
		}

		records := app.journal.Tail()[seen:]
		seen += len(records)
		events := []string{
			"quality_of_life_requested", eventAdvancedChangeBefore, eventAdvancedChangePlanned,
			eventAdvancedChangeFinished, "quality_of_life_finished",
		}
		if got := recordEvents(records); !slices.Equal(got, events) {
			t.Fatalf("events = %v, want %v", got, events)
		}
		got := [3]string{
			operationField(records[3], "field"), operationField(records[3], "before"), operationField(records[3], "after"),
		}
		if want := [3]string{"quality_of_life_phantomFingers", step.before, step.after}; got != want {
			t.Errorf("finished = %v, want %v", got, want)
		}

		want := summonSave(ud11)
		want.UserData11 = app.save.UserData11
		if !reflect.DeepEqual(app.save, want) {
			t.Fatal("something outside UserData11 changed")
		}
	}
}

func TestSetQualityOfLifeOnPC(t *testing.T) {
	app := summonApp(t, false, pcUserData11(qolUserData11(t)))
	app.save.Platform = core.PlatformPC
	change := core.QualityOfLifeChange{Switches: map[string]bool{"respawn": true}}
	if err := app.SetQualityOfLife(change); err != nil {
		t.Fatalf("SetQualityOfLife: %v", err)
	}
	got, err := app.GetQualityOfLife()
	if err != nil {
		t.Fatalf("GetQualityOfLife: %v", err)
	}
	for _, s := range got.Switches {
		if want := s.ID == "respawn"; (s.State == "on") != want {
			t.Errorf("%s = %q", s.ID, s.State)
		}
	}
	assertPCUserData11(t, app)
}

func TestSetQualityOfLifeFailuresLeaveUserData11Untouched(t *testing.T) {
	valid := qolUserData11(t)
	respawn := core.QualityOfLifeChange{Switches: map[string]bool{"respawn": true}}

	for _, tc := range []struct {
		name, wantErr string
		change        core.QualityOfLifeChange
		ud11          []byte
	}{
		{"empty UserData11", "no UserData11", respawn, []byte{}},
		{"unknown id", "unknown quality of life switch",
			core.QualityOfLifeChange{Switches: map[string]bool{"renderer-secret-id": true}}, valid},
		{"out of range", "footFov must be", core.QualityOfLifeChange{
			Switches: map[string]bool{"respawn": true}, Sliders: map[string]float32{"footFov": 90}}, valid},
		{"garbage regulation", "extract regulation", respawn, bytes.Repeat([]byte{0xAB}, 0x210)},
		{"no quality of life tables", "not found", respawn, goodSummonRegulation.userData11(t)},
	} {
		for _, debug := range []bool{false, true} {
			name := tc.name
			if debug {
				name += " (debug)"
			}
			t.Run(name, func(t *testing.T) {
				app := summonApp(t, debug, tc.ud11)
				err := app.SetQualityOfLife(tc.change)
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("SetQualityOfLife = %v, want error %q", err, tc.wantErr)
				}
				if !bytes.Equal(app.save.UserData11, tc.ud11) {
					t.Fatal("UserData11 changed on a failed write")
				}
				records := app.journal.Tail()
				want := []string{"quality_of_life_requested", "quality_of_life_finished"}
				if got := recordEvents(records); !slices.Equal(got, want) {
					t.Fatalf("events = %v, want %v", got, want)
				}
				if operationField(records[1], "outcome") != "error" || operationField(records[1], "stage") != "patch" {
					t.Errorf("finished = %+v", records[1].Fields)
				}
				assertNotJournaled(t, records, "renderer-secret-id")
			})
		}
	}
}

func TestQualityOfLifeWithoutSaveOrRegulation(t *testing.T) {
	app := advancedApp(true)
	if q, err := app.GetQualityOfLife(); q != nil || err == nil {
		t.Fatalf("GetQualityOfLife = %+v, %v", q, err)
	}
	if err := app.SetQualityOfLife(qolChange); err == nil {
		t.Fatal("SetQualityOfLife succeeded without a save")
	}
	records := app.journal.Tail()
	if len(records) != 2 || operationField(records[1], "stage") != "no_active_save" {
		t.Fatalf("records = %+v", records)
	}

	for name, ud11 := range map[string][]byte{"empty": nil, "garbage": bytes.Repeat([]byte{0xAB}, 0x210)} {
		if q, err := summonApp(t, false, ud11).GetQualityOfLife(); q != nil || err == nil {
			t.Errorf("%s: GetQualityOfLife = %+v, %v", name, q, err)
		}
	}
}

// Meaningful under -race: readers and writers share the save.
func TestQualityOfLifeConcurrentAccess(t *testing.T) {
	app := summonApp(t, true, qolUserData11(t))
	var wg sync.WaitGroup
	for _, v := range []float32{3, 4, 5, 6} {
		wg.Add(2)
		go func() {
			defer wg.Done()
			change := core.QualityOfLifeChange{Sliders: map[string]float32{"footDistance": v}}
			if err := app.SetQualityOfLife(change); err != nil {
				t.Errorf("SetQualityOfLife(%v): %v", v, err)
			}
		}()
		go func() {
			defer wg.Done()
			if _, err := app.GetQualityOfLife(); err != nil {
				t.Errorf("GetQualityOfLife: %v", err)
			}
		}()
	}
	wg.Wait()
}
