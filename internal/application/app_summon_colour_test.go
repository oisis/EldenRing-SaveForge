package application

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/binary"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode/utf16"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
)

// The regulation builders of backend/core are test-only there, so this file
// rebuilds a minimal synthetic PS4 UserData11 from literal layout numbers.

// summonRegulation describes the PhantomParam of the synthetic regulation.
type summonRegulation struct {
	paramType string
	firstRow  int32
}

var goodSummonRegulation = summonRegulation{"PHANTOM_PARAM_ST", 60}

func (r summonRegulation) bnd4() []byte {
	const rows, stride = 11, 56
	const typeOff = 0x40 + rows*24
	const dataOff = typeOff + 0x40
	phantom := make([]byte, dataOff+rows*stride)
	binary.LittleEndian.PutUint16(phantom[0x0A:], rows)
	binary.LittleEndian.PutUint64(phantom[0x10:], typeOff)
	phantom[0x2D], phantom[0x2E] = 0x85, 7
	copy(phantom[typeOff:], r.paramType)
	for i := range rows {
		entry := 0x40 + i*24
		binary.LittleEndian.PutUint32(phantom[entry:], uint32(r.firstRow+int32(i)))
		binary.LittleEndian.PutUint64(phantom[entry+8:], uint64(dataOff+i*stride))
	}
	copy(phantom[dataOff+stride+0x14:], []byte{200, 120, 80, 0, 65, 95}) // row 61, vanilla

	network := make([]byte, 0x400)
	network[0x2D] = 0x04
	network[0x48] = 0x60

	bnd4 := make([]byte, 0x40000)
	copy(bnd4, "BND4")
	binary.LittleEndian.PutUint32(bnd4[0x0C:], 2)
	nameOff := 0x400
	for i, f := range []struct {
		name    string
		off     int
		content []byte
	}{{"NetworkParam.param", 0x10100, network}, {"PhantomParam.param", 0x21000, phantom}} {
		entry := 0x40 + i*0x24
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
	return bnd4
}

// userData11 packs the BND4 as a ZSTD frame of raw 64 KiB blocks inside a DCX,
// encrypted behind the 16-byte PS4 header (no MD5).
func (r summonRegulation) userData11(t *testing.T) []byte {
	t.Helper()
	bnd4 := r.bnd4()
	stream := []byte{0x28, 0xB5, 0x2F, 0xFD, 0x00, 0x38}
	for start := 0; start < len(bnd4); start += 0x10000 {
		end := min(start+0x10000, len(bnd4))
		header := (end - start) << 3
		if end == len(bnd4) {
			header |= 1
		}
		stream = append(stream, byte(header), byte(header>>8), byte(header>>16))
		stream = append(stream, bnd4[start:end]...)
	}

	dcx := make([]byte, 76)
	copy(dcx, "DCX\x00")
	for off, v := range map[int]uint32{4: 0x11000, 8: 0x18, 12: 0x24, 16: 0x44, 20: 0x4C,
		28: uint32(len(bnd4)), 32: uint32(len(stream)), 44: 0x20, 64: 0x00010100, 72: 8} {
		binary.BigEndian.PutUint32(dcx[off:], v)
	}
	copy(dcx[24:], "DCS\x00")
	copy(dcx[36:], "DCP\x00ZSTD")
	dcx[48] = 0x15
	copy(dcx[68:], "DCA\x00")
	dcx = append(dcx, stream...)

	plain := make([]byte, (len(dcx)+0x20000)&^0xF)
	copy(plain, dcx)
	block, err := aes.NewCipher([]byte{
		0x99, 0xBF, 0xFC, 0x36, 0x6A, 0x6B, 0xC8, 0xC6, 0xF5, 0x82, 0x7D, 0x09, 0x36, 0x02, 0xD6, 0x76,
		0xC4, 0x28, 0x92, 0xA0, 0x1C, 0x20, 0x7F, 0xB0, 0x24, 0xD3, 0xAF, 0x4E, 0x49, 0x3F, 0xEF, 0x99,
	})
	if err != nil {
		t.Fatalf("aes: %v", err)
	}
	iv := make([]byte, aes.BlockSize)
	encrypted := make([]byte, len(plain))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(encrypted, plain)
	ud11 := make([]byte, 0x10) // PS4 header
	ud11 = append(ud11, iv...)
	return append(ud11, encrypted...)
}

// summonSave builds a synthetic PS4 save with sentinel data outside UserData11.
// Two calls return independent but equal saves.
func summonSave(ud11 []byte) *core.SaveFile {
	save := &core.SaveFile{
		Platform:   core.PlatformPS,
		Header:     []byte{1, 2, 3},
		UserData11: bytes.Clone(ud11),
	}
	save.Slots[0].Data = []byte{4, 5, 6}
	save.UserData10.Data = []byte{7, 8, 9}
	return save
}

func summonApp(t *testing.T, debug bool, ud11 []byte) *App {
	t.Helper()
	app := advancedApp(debug)
	app.save = summonSave(ud11)
	return app
}

// pcUserData11 stores a PS4 UserData11 the way a PC save does: an MD5 before the
// " GER" header.
func pcUserData11(ps4 []byte) []byte {
	block := bytes.Clone(ps4)
	copy(block, " GER")
	sum := core.ComputeMD5(block)
	return append(sum[:], block...)
}

// assertPCUserData11 checks the MD5 that the PC game compares on load.
func assertPCUserData11(t *testing.T, app *App) {
	t.Helper()
	ud11 := app.save.UserData11
	if sum := core.ComputeMD5(ud11[0x10:]); !bytes.Equal(ud11[:0x10], sum[:]) {
		t.Error("the MD5 does not match the regulation")
	}
}

func assertSavedColour(t *testing.T, app *App, want string) {
	t.Helper()
	if got, err := app.GetSummonColour(); err != nil || got != want {
		t.Fatalf("GetSummonColour = %q, %v, want %q", got, err, want)
	}
}

func recordEvents(records []diagnosticRecord) []string {
	events := make([]string, len(records))
	for i, rec := range records {
		events[i] = rec.Event
	}
	return events
}

// assertSummonFinished checks the durable requested -> finished pair.
func assertSummonFinished(t *testing.T, records []diagnosticRecord, outcome, stage string) {
	t.Helper()
	requested := operationEvent(t, records, "summon_colour_requested")
	finished := operationEvent(t, records, "summon_colour_finished")
	if requested.Seq >= finished.Seq {
		t.Errorf("requested seq %d must precede finished seq %d", requested.Seq, finished.Seq)
	}
	for _, rec := range []diagnosticRecord{requested, finished} {
		if got := operationField(rec, "action"); got != "summon_colour_apply" {
			t.Errorf("%s action = %q, want summon_colour_apply", rec.Event, got)
		}
	}
	wantLevel := levelInfo
	if outcome == "error" {
		wantLevel = levelError
	}
	if finished.Level != wantLevel {
		t.Errorf("finished level = %q, want %q", finished.Level, wantLevel)
	}
	if got := operationField(finished, "outcome"); got != outcome {
		t.Errorf("outcome = %q, want %q", got, outcome)
	}
	if got := operationField(finished, "stage"); got != stage {
		t.Errorf("stage = %q, want %q", got, stage)
	}
}

func assertNotJournaled(t *testing.T, records []diagnosticRecord, secret string) {
	t.Helper()
	for _, rec := range records {
		if strings.Contains(rec.Message, secret) || strings.Contains(rec.Event, secret) {
			t.Errorf("%s message carries the renderer id", rec.Event)
		}
		for _, f := range rec.Fields {
			if strings.Contains(operationField(rec, f.Key), secret) {
				t.Errorf("%s field %s carries the renderer id", rec.Event, f.Key)
			}
		}
	}
}

func TestGetSummonColourPaletteReturnsAnIndependentCopy(t *testing.T) {
	app := NewApp()
	want := core.SummonColourPalette()
	got := app.GetSummonColourPalette()
	if len(got) != 6 || !slices.Equal(got, want) {
		t.Fatalf("palette = %+v", got)
	}
	got[0].ID, got[0].Label, got[0].Edge[0], got[0].Front[2] = "changed", "changed", 1, 1
	if again := app.GetSummonColourPalette(); !slices.Equal(again, want) {
		t.Fatalf("changing the result changed the palette: %+v", again[0])
	}
}

func TestSetSummonColourChangesOnlyUserData11(t *testing.T) {
	ud11 := goodSummonRegulation.userData11(t)
	app := summonApp(t, false, ud11)
	assertSavedColour(t, app, "orange")
	if !bytes.Equal(app.save.UserData11, ud11) {
		t.Fatal("GetSummonColour mutated UserData11")
	}

	if err := app.SetSummonColour("green"); err != nil {
		t.Fatalf("SetSummonColour: %v", err)
	}
	assertSavedColour(t, app, "green")
	if bytes.Equal(app.save.UserData11, ud11) {
		t.Fatal("UserData11 did not change")
	}
	want := summonSave(ud11)
	want.UserData11 = app.save.UserData11
	if !reflect.DeepEqual(app.save, want) {
		t.Fatal("something outside UserData11 changed")
	}
}

func TestSetSummonColourOnPC(t *testing.T) {
	app := summonApp(t, false, pcUserData11(goodSummonRegulation.userData11(t)))
	app.save.Platform = core.PlatformPC
	if err := app.SetSummonColour("green"); err != nil {
		t.Fatalf("SetSummonColour: %v", err)
	}
	assertSavedColour(t, app, "green")
	assertPCUserData11(t, app)
}

func TestSetSummonColourFailuresLeaveUserData11Untouched(t *testing.T) {
	valid := goodSummonRegulation.userData11(t)
	// Shortened by one byte, so the ciphertext is no longer block aligned.
	truncated := valid[:len(valid)-1]

	for _, tc := range []struct {
		name, id, wantErr string
		ud11              []byte
		platform          core.Platform
	}{
		{"empty UserData11", "green", "no UserData11", []byte{}, core.PlatformPS},
		{"unknown id", "renderer-secret-id", "unknown summon colour", valid, core.PlatformPS},
		{"custom is not selectable", "custom", "unknown summon colour", valid, core.PlatformPS},
		{"garbage regulation", "green", "extract regulation", bytes.Repeat([]byte{0xAB}, 0x210), core.PlatformPS},
		{"truncated regulation", "green", "extract regulation", truncated, core.PlatformPS},
		{"no row 61", "green", "no row 61", summonRegulation{"PHANTOM_PARAM_ST", 62}.userData11(t), core.PlatformPS},
		{"wrong param type", "green", "unexpected type or layout", summonRegulation{"OTHER_PARAM_ST", 60}.userData11(t), core.PlatformPS},
	} {
		for _, debug := range []bool{false, true} {
			name := tc.name
			if debug {
				name += " (debug)"
			}
			t.Run(name, func(t *testing.T) {
				app := summonApp(t, debug, tc.ud11)
				app.save.Platform = tc.platform

				err := app.SetSummonColour(tc.id)
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("SetSummonColour = %v, want error %q", err, tc.wantErr)
				}
				if !bytes.Equal(app.save.UserData11, tc.ud11) {
					t.Fatal("UserData11 changed on a failed write")
				}
				records := app.journal.Tail()
				want := []string{"summon_colour_requested", "summon_colour_finished"}
				if got := recordEvents(records); !slices.Equal(got, want) {
					t.Fatalf("events = %v, want %v", got, want)
				}
				assertSummonFinished(t, records, "error", "patch")
				assertNotJournaled(t, records, "renderer-secret-id")
			})
		}
	}
}

func TestSummonColourWithoutSave(t *testing.T) {
	app := advancedApp(true)
	if id, err := app.GetSummonColour(); id != "" || err == nil {
		t.Fatalf("GetSummonColour = %q, %v", id, err)
	}
	if err := app.SetSummonColour("renderer-secret-id"); err == nil {
		t.Fatal("SetSummonColour succeeded without a save")
	}
	if app.save != nil {
		t.Fatal("a save appeared")
	}
	records := app.journal.Tail()
	if len(records) != 2 {
		t.Fatalf("events = %v, want requested and finished only", recordEvents(records))
	}
	assertSummonFinished(t, records, "error", "no_active_save")
	assertNotJournaled(t, records, "renderer-secret-id")
}

func TestGetSummonColourReadErrors(t *testing.T) {
	for name, ud11 := range map[string][]byte{
		"empty":   nil,
		"garbage": bytes.Repeat([]byte{0xAB}, 0x210),
	} {
		t.Run(name, func(t *testing.T) {
			app := summonApp(t, false, ud11)
			if id, err := app.GetSummonColour(); id != "" || err == nil {
				t.Fatalf("GetSummonColour = %q, %v", id, err)
			}
		})
	}
}

func TestSetSummonColourJournal(t *testing.T) {
	ud11 := goodSummonRegulation.userData11(t)
	lifecycle := []string{
		"summon_colour_requested",
		eventAdvancedChangeBefore, eventAdvancedChangePlanned, eventAdvancedChangeFinished,
		"summon_colour_finished",
	}
	coarse := []string{"summon_colour_requested", "summon_colour_finished"}

	t.Run("debug off", func(t *testing.T) {
		app := summonApp(t, false, ud11)
		if err := app.SetSummonColour("green"); err != nil {
			t.Fatalf("SetSummonColour: %v", err)
		}
		records := app.journal.Tail()
		if got := recordEvents(records); !slices.Equal(got, coarse) {
			t.Fatalf("events = %v, want %v", got, coarse)
		}
		assertSummonFinished(t, records, "success", "")
	})

	t.Run("debug on, change then no change", func(t *testing.T) {
		app := summonApp(t, true, ud11)
		if err := app.SetSummonColour("pink"); err != nil {
			t.Fatalf("SetSummonColour: %v", err)
		}
		records := app.journal.Tail()
		if got := recordEvents(records); !slices.Equal(got, lifecycle) {
			t.Fatalf("events = %v, want %v", got, lifecycle)
		}
		assertSummonFinished(t, records, "success", "")
		lc := collectAdvancedLifecycle(t, records, "summon_colour_apply")
		if len(lc.before) != 1 || len(lc.planned) != 1 || len(lc.finished) != 1 {
			t.Fatalf("fields = %v / %v / %v, want exactly one", lc.before, lc.planned, lc.finished)
		}
		assertAdvancedField(t, lc, "summon_colour", "orange", "pink")
		if lc.outcome != "success" || lc.stage != characterStageCompleted {
			t.Errorf("terminal = %s/%s", lc.outcome, lc.stage)
		}

		changed := bytes.Clone(app.save.UserData11)
		if err := app.SetSummonColour("pink"); err != nil {
			t.Fatalf("SetSummonColour again: %v", err)
		}
		again := app.journal.Tail()[len(records):]
		if got := recordEvents(again); !slices.Equal(got, coarse) {
			t.Fatalf("no-op events = %v, want %v", got, coarse)
		}
		if !bytes.Equal(app.save.UserData11, changed) {
			t.Fatal("setting the stored colour changed UserData11")
		}
	})
}

func TestSummonColourAndNetworkParamsKeepEachOther(t *testing.T) {
	preset := core.NetworkParamAggressiveReds()
	setNetwork := func(t *testing.T, app *App) {
		t.Helper()
		if err := app.SetNetworkParams(preset); err != nil {
			t.Fatalf("SetNetworkParams: %v", err)
		}
	}
	setColour := func(t *testing.T, app *App) {
		t.Helper()
		if err := app.SetSummonColour("turquoise"); err != nil {
			t.Fatalf("SetSummonColour: %v", err)
		}
	}
	for name, steps := range map[string][]func(*testing.T, *App){
		"network then colour": {setNetwork, setColour},
		"colour then network": {setColour, setNetwork},
	} {
		t.Run(name, func(t *testing.T) {
			app := summonApp(t, false, goodSummonRegulation.userData11(t))
			for _, step := range steps {
				step(t, app)
			}
			assertSavedColour(t, app, "turquoise")
			if got, err := app.GetNetworkParams(); err != nil || *got != preset {
				t.Fatalf("GetNetworkParams = %+v, %v", got, err)
			}
		})
	}
}

// Meaningful under -race: readers and writers share the save.
func TestSummonColourConcurrentAccess(t *testing.T) {
	app := summonApp(t, true, goodSummonRegulation.userData11(t))
	var wg sync.WaitGroup
	for _, id := range []string{"green", "grey", "yellow", "orange"} {
		wg.Add(2)
		go func() {
			defer wg.Done()
			if err := app.SetSummonColour(id); err != nil {
				t.Errorf("SetSummonColour(%q): %v", id, err)
			}
		}()
		go func() {
			defer wg.Done()
			if _, err := app.GetSummonColour(); err != nil {
				t.Errorf("GetSummonColour: %v", err)
			}
		}()
	}
	wg.Wait()
}
