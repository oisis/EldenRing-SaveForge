package application

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
	"github.com/oisis/EldenRing-SaveForge/backend/db"
	"github.com/oisis/EldenRing-SaveForge/backend/db/data"
)

const (
	testGraceHighroadCross = uint32(76900) // Scadu Altus, no door and no companion flags
	testGraceChurchOfElleh = uint32(76100)
)

// graceListApp returns an app whose slot holds a Site of Grace list with one
// activated grace, and the offset of the first item's bonfire ID.
func graceListApp(t *testing.T) (*App, int) {
	t.Helper()
	app := gaItemAddApp(t, false)
	slot := &app.save.Slots[0]
	// The all-zero fixture has empty menu and tutorial blocks. Give them their
	// real sizes, so that the sections end up where the event flag offset is.
	const menuSize, tutorialSize = 0x1000, 0x400
	for _, sec := range slot.SectionMap {
		if sec.Name == core.SectionUnlockedRegs {
			binary.LittleEndian.PutUint32(slot.Data[sec.End+core.WorldHeadSize+4:], menuSize)
		}
	}
	binary.LittleEndian.PutUint32(slot.Data[slot.EventFlagsOffset-core.PreEventFlagsScalarsSize-tutorialSize-4:], tutorialSize)
	at := slot.EventFlagsOffset + core.EventFlagsBlockSize + (&core.WorldGeomBlock{}).ByteSize() + core.PlayerCoordinatesSize
	var spawn core.SpawnPointBlock
	if err := spawn.Read(core.NewReader(slot.Data[at:]), slot.Version); err != nil {
		t.Fatal(err)
	}
	at += spawn.ByteSize()
	var b []byte
	for _, v := range []uint32{2, 8, 40, 1, 1, 13, 0, 12, data.GraceBonfireIDs[testGraceChurchOfElleh], 10, 0xFF010100, 0xFFFF, 0, 0xFFFF, 0} {
		b = binary.LittleEndian.AppendUint32(b, v)
	}
	copy(slot.Data[at:], b)
	if err := db.SetEventFlag(slot.Data[slot.EventFlagsOffset:], testGraceChurchOfElleh, true); err != nil {
		t.Fatal(err)
	}
	return app, at + 32
}

// graceItem reads the state and the activated byte of the n-th list item, and
// reports false when the item belongs to another grace.
func graceItem(app *App, first, n int, graceID uint32) (state uint32, activated byte, ok bool) {
	item := app.save.Slots[0].Data[first+n*20:]
	return binary.LittleEndian.Uint32(item[4:]), item[10], binary.LittleEndian.Uint32(item) == data.GraceBonfireIDs[graceID]
}

func TestSetGraceVisited_KeepsTheGraceListInStep(t *testing.T) {
	app, first := graceListApp(t)
	if err := app.SetGraceVisited(0, testGraceHighroadCross, true); err != nil {
		t.Fatal(err)
	}
	if state, lit, ok := graceItem(app, first, 1, testGraceHighroadCross); !ok || state != 10 || lit != 1 {
		t.Errorf("unlocked grace: listed=%v state=%d activated=%d, want an activated item", ok, state, lit)
	}
	if state, lit, ok := graceItem(app, first, 0, testGraceChurchOfElleh); !ok || state != 10 || lit != 1 {
		t.Errorf("the other grace changed: listed=%v state=%d activated=%d", ok, state, lit)
	}

	if err := app.SetGraceVisited(0, testGraceHighroadCross, false); err != nil {
		t.Fatal(err)
	}
	if state, lit, ok := graceItem(app, first, 1, testGraceHighroadCross); !ok || state != 0 || lit != 0 {
		t.Errorf("locked grace: listed=%v state=%d activated=%d, want an item that is not activated", ok, state, lit)
	}
}

// A grace unlocked by an older version has its flag but no list item.
func TestSetGraceVisited_RepairsGraceUnlockedWithoutListItem(t *testing.T) {
	app, first := graceListApp(t)
	slot := &app.save.Slots[0]
	flags := slot.Data[slot.EventFlagsOffset : slot.EventFlagsOffset+core.EventFlagsByteCount]
	const gatefront = data.GatefrontGraceEventFlagID // has companion flags that must not be set here
	if err := db.SetEventFlag(flags, gatefront, true); err != nil {
		t.Fatal(err)
	}
	before := bytes.Clone(flags)

	if err := app.SetGraceVisited(0, gatefront, true); err != nil {
		t.Fatal(err)
	}
	if state, lit, ok := graceItem(app, first, 1, gatefront); !ok || state != 10 || lit != 1 {
		t.Errorf("listed=%v state=%d activated=%d, want an activated item", ok, state, lit)
	}
	if !bytes.Equal(flags, before) {
		t.Error("event flags changed for a grace that was already unlocked")
	}
}

// The flag alone gives the map marker and fast travel, so an unreadable list
// does not block the unlock and is left alone.
func TestSetGraceVisited_UnreadableListStillUnlocks(t *testing.T) {
	app, first := graceListApp(t)
	slot := &app.save.Slots[0]
	binary.LittleEndian.PutUint32(slot.Data[first-4:], 16) // unknown item size
	list := bytes.Clone(slot.Data[first-32 : first+100])

	if err := app.SetGraceVisited(0, testGraceHighroadCross, true); err != nil {
		t.Fatal(err)
	}
	if set, err := db.GetEventFlag(slot.Data[slot.EventFlagsOffset:], testGraceHighroadCross); err != nil || !set {
		t.Errorf("flag = %v, %v, want set", set, err)
	}
	if !bytes.Equal(slot.Data[first-32:first+100], list) {
		t.Error("the unreadable list changed")
	}
}
