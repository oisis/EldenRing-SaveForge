package application

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode/utf16"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
)

// The tables stay out of the last 64 KB block, which is never replaced.
const (
	onlineCoolOff   = 0x12000
	onlineRegionOff = 0x24000
	onlineRoleOff   = 0x28000
)

// onlineParam builds a PARAM with the given rows; fill sets the data of each.
func onlineParam(paramType string, rowSize int, ids []uint32, fill func(id uint32, row []byte)) []byte {
	typeOff := 0x40 + len(ids)*24
	dataOff := typeOff + 0x40
	p := make([]byte, dataOff+len(ids)*rowSize)
	binary.LittleEndian.PutUint16(p[0x0A:], uint16(len(ids)))
	binary.LittleEndian.PutUint64(p[0x10:], uint64(typeOff))
	p[0x2D], p[0x2E] = 0x85, 7
	copy(p[typeOff:], paramType)
	for i, id := range ids {
		binary.LittleEndian.PutUint32(p[0x40+i*24:], id)
		binary.LittleEndian.PutUint64(p[0x40+i*24+8:], uint64(dataOff+i*rowSize))
		fill(id, p[dataOff+i*rowSize:dataOff+(i+1)*rowSize])
	}
	return p
}

// onlineUserData11 is the summon colour regulation with the online world tables
// added. Row 101 starts with firstBreak seconds, 900 in the game. It overwrites
// the raw blocks of that fixture in place.
func onlineUserData11(t *testing.T, firstBreak float32) []byte {
	t.Helper()
	cool := onlineParam("COOL_TIME_PARAM_ST", 32,
		[]uint32{101, 102, 103, 104, 105, 106, 107, 108, 109, 110},
		func(id uint32, row []byte) {
			for i, v := range []float32{900, 600, 300, 0} {
				if id == 101 && i == 0 {
					v = firstBreak
				}
				binary.LittleEndian.PutUint32(row[i*8:], math.Float32bits(v))
			}
		})
	region := onlineParam("PLAY_REGION_PARAM_ST", 272,
		[]uint32{0, 1000000, 1000001, 4500000, 4501000, 4502000},
		func(id uint32, row []byte) {
			if id == 1000000 || id == 1000001 {
				row[0x44] = 7
			}
		})
	role := onlineParam("ROLE_PARAM_ST", 128, []uint32{0, 1}, func(_ uint32, row []byte) {
		binary.LittleEndian.PutUint32(row[4:], math.MaxUint32)
	})
	// The own colour points at a PhantomParam row, so row 29 (gold) must exist.
	phantom := onlineParam("PHANTOM_PARAM_ST", 56, []uint32{29, 60}, func(uint32, []byte) {})

	bnd4 := goodSummonRegulation.bnd4()
	binary.LittleEndian.PutUint32(bnd4[0x0C:], 5)
	nameOff := 0x600
	for i, f := range []struct {
		name    string
		off     int
		content []byte
	}{
		{"CoolTimeParam.param", onlineCoolOff, cool},
		{"PlayRegionParam.param", onlineRegionOff, region},
		{"RoleParam.param", onlineRoleOff, role},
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

func onlineState(t *testing.T, app *App) map[string]string {
	t.Helper()
	switches, err := app.GetOnlineWorld()
	if err != nil {
		t.Fatalf("GetOnlineWorld: %v", err)
	}
	states := map[string]string{}
	for _, s := range switches {
		states[s.ID] = s.State
	}
	return states
}

func assertOnlyUserData11Changed(t *testing.T, app *App, ud11 []byte) {
	t.Helper()
	want := summonSave(ud11)
	want.UserData11 = app.save.UserData11
	if !reflect.DeepEqual(app.save, want) {
		t.Fatal("something outside UserData11 changed")
	}
}

func TestSetOnlineWorld(t *testing.T) {
	ud11 := onlineUserData11(t, 900)
	app := summonApp(t, true, ud11)
	vanilla := map[string]string{"breaks": "off", "messages": "off", "bloodstains": "off", "ghosts": "off"}
	if got := onlineState(t, app); !maps.Equal(got, vanilla) {
		t.Fatalf("vanilla = %v", got)
	}
	if !bytes.Equal(app.save.UserData11, ud11) {
		t.Fatal("GetOnlineWorld mutated UserData11")
	}

	change := map[string]bool{"breaks": true, "ghosts": true, "messages": false}
	if err := app.SetOnlineWorld(change); err != nil {
		t.Fatalf("SetOnlineWorld: %v", err)
	}
	want := map[string]string{"breaks": "on", "messages": "off", "bloodstains": "off", "ghosts": "on"}
	if got := onlineState(t, app); !maps.Equal(got, want) {
		t.Fatalf("after = %v", got)
	}
	assertOnlyUserData11Changed(t, app, ud11)

	// Only real changes, in definition order: messages kept their value.
	records := app.journal.Tail()
	coarse := []string{"online_world_requested", "online_world_finished"}
	events := []string{coarse[0]}
	for _, event := range []string{eventAdvancedChangeBefore, eventAdvancedChangePlanned, eventAdvancedChangeFinished} {
		events = append(events, event, event)
	}
	events = append(events, coarse[1])
	if got := recordEvents(records); !slices.Equal(got, events) {
		t.Fatalf("events = %v, want %v", got, events)
	}
	for i, name := range []string{"online_world_breaks", "online_world_ghosts"} {
		rec := records[5+i]
		got := [3]string{operationField(rec, "field"), operationField(rec, "before"), operationField(rec, "after")}
		if got != [3]string{name, "off", "on"} || operationField(rec, "action") != "online_world_apply" ||
			operationField(rec, "outcome") != "success" {
			t.Errorf("finished %d = %+v", i, rec.Fields)
		}
	}

	changed := bytes.Clone(app.save.UserData11)
	if err := app.SetOnlineWorld(change); err != nil {
		t.Fatalf("SetOnlineWorld again: %v", err)
	}
	if got := recordEvents(app.journal.Tail()[len(records):]); !slices.Equal(got, coarse) {
		t.Fatalf("no-op events = %v, want %v", got, coarse)
	}
	if !bytes.Equal(app.save.UserData11, changed) {
		t.Fatal("setting the stored values changed UserData11")
	}
}

func TestSetOnlineWorldKeepsCustom(t *testing.T) {
	ud11 := onlineUserData11(t, 450)
	app := summonApp(t, false, ud11)
	if got := onlineState(t, app)["breaks"]; got != "custom" {
		t.Fatalf("breaks = %q, want custom", got)
	}
	if err := app.SetOnlineWorld(map[string]bool{"messages": true}); err != nil {
		t.Fatalf("SetOnlineWorld: %v", err)
	}
	if got := onlineState(t, app); got["breaks"] != "custom" || got["messages"] != "on" {
		t.Fatalf("after = %v", got)
	}
}

func TestSetOnlineWorldOnPC(t *testing.T) {
	app := summonApp(t, false, pcUserData11(onlineUserData11(t, 900)))
	app.save.Platform = core.PlatformPC
	if err := app.SetOnlineWorld(map[string]bool{"messages": true}); err != nil {
		t.Fatalf("SetOnlineWorld: %v", err)
	}
	if got := onlineState(t, app); got["messages"] != "on" || got["breaks"] != "off" {
		t.Errorf("after = %v", got)
	}
	assertPCUserData11(t, app)
}

func TestSetOnlineWorldFailuresLeaveUserData11Untouched(t *testing.T) {
	valid := onlineUserData11(t, 900)
	hide := map[string]bool{"messages": true}

	for _, tc := range []struct {
		name, wantErr string
		change        map[string]bool
		ud11          []byte
	}{
		{"empty UserData11", "no UserData11", hide, []byte{}},
		{"unknown id", "unknown online world switch",
			map[string]bool{"messages": true, "renderer-secret-id": true}, valid},
		{"garbage regulation", "extract regulation", hide, bytes.Repeat([]byte{0xAB}, 0x210)},
		{"no online world tables", "not found", hide, goodSummonRegulation.userData11(t)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := summonApp(t, true, tc.ud11)
			err := app.SetOnlineWorld(tc.change)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("SetOnlineWorld = %v, want error %q", err, tc.wantErr)
			}
			if !bytes.Equal(app.save.UserData11, tc.ud11) {
				t.Fatal("UserData11 changed on a failed write")
			}
			records := app.journal.Tail()
			want := []string{"online_world_requested", "online_world_finished"}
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

func TestOnlineWorldWithoutSave(t *testing.T) {
	app := advancedApp(true)
	if switches, err := app.GetOnlineWorld(); switches != nil || err == nil {
		t.Fatalf("GetOnlineWorld = %+v, %v", switches, err)
	}
	if err := app.SetOnlineWorld(map[string]bool{"ghosts": true}); err == nil {
		t.Fatal("SetOnlineWorld succeeded without a save")
	}
	records := app.journal.Tail()
	if len(records) != 2 || operationField(records[1], "stage") != "no_active_save" {
		t.Fatalf("records = %+v", records)
	}
}

// Meaningful under -race: readers and writers share the save.
func TestOnlineWorldConcurrentAccess(t *testing.T) {
	app := summonApp(t, true, onlineUserData11(t, 900))
	var wg sync.WaitGroup
	for _, on := range []bool{true, false, true, false} {
		wg.Add(2)
		go func() {
			defer wg.Done()
			if err := app.SetOnlineWorld(map[string]bool{"ghosts": on}); err != nil {
				t.Errorf("SetOnlineWorld(%v): %v", on, err)
			}
		}()
		go func() {
			defer wg.Done()
			if _, err := app.GetOnlineWorld(); err != nil {
				t.Errorf("GetOnlineWorld: %v", err)
			}
		}()
	}
	wg.Wait()
}

func TestSetPlayerColourOwn(t *testing.T) {
	ud11 := onlineUserData11(t, 900)
	app := summonApp(t, true, ud11)
	palette, err := app.GetPlayerColourPalette("own")
	if err != nil || !slices.ContainsFunc(palette, func(c core.SummonColour) bool { return c.ID == "gold" }) {
		t.Fatalf("GetPlayerColourPalette = %+v, %v", palette, err)
	}
	assertPlayerColour(t, app, "own", "none")

	if err := app.SetPlayerColour("own", "gold"); err != nil {
		t.Fatalf("SetPlayerColour: %v", err)
	}
	assertPlayerColour(t, app, "own", "gold")
	assertOnlyUserData11Changed(t, app, ud11)

	records := app.journal.Tail()
	want := []string{"own_colour_requested", eventAdvancedChangeBefore, eventAdvancedChangePlanned,
		eventAdvancedChangeFinished, "own_colour_finished"}
	if got := recordEvents(records); !slices.Equal(got, want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
	lc := collectAdvancedLifecycle(t, records, "own_colour_apply")
	assertAdvancedField(t, lc, "own_colour", "none", "gold")
}
