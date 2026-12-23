package application

import (
	"bytes"
	"testing"

	"github.com/oisis/EldenRing-SaveForge/backend/db"
)

func bossByID(t *testing.T, app *App, id uint32) db.BossEntry {
	t.Helper()
	bosses, err := app.GetBosses(0)
	if err != nil {
		t.Fatalf("GetBosses: %v", err)
	}
	for _, b := range bosses {
		if b.ID == id {
			return b
		}
	}
	t.Fatalf("boss %d is not listed", id)
	return db.BossEntry{}
}

func TestSetBossesDefeatedIsOneUndoStep(t *testing.T) {
	app := worldFlagsApp(false)
	slot := &app.save.Slots[0]
	before := append([]byte(nil), slot.Data...)

	bosses, err := app.GetBosses(0)
	if err != nil {
		t.Fatalf("GetBosses: %v", err)
	}
	ids := make([]uint32, len(bosses))
	for i, b := range bosses {
		ids[i] = b.ID
	}
	if err := app.SetBossesDefeated(0, ids, true); err != nil {
		t.Fatalf("kill all: %v", err)
	}
	if depth := app.GetUndoDepth(0); depth != 1 {
		t.Errorf("undo depth = %d, want 1", depth)
	}
	for _, id := range ids {
		if b := bossByID(t, app, id); !b.Defeated || b.Partial {
			t.Errorf("%s: defeated=%v partial=%v", b.Name, b.Defeated, b.Partial)
		}
	}
	if err := app.RevertSlot(0); err != nil {
		t.Fatalf("RevertSlot: %v", err)
	}
	if !bytes.Equal(app.save.Slots[0].Data, before) {
		t.Error("undo did not restore the character")
	}
}

func TestSetBossesDefeatedRejectsWholeRequest(t *testing.T) {
	app := worldFlagsApp(false)
	before := append([]byte(nil), app.save.Slots[0].Data...)

	if err := app.SetBossesDefeated(0, []uint32{9101, 12345}, true); err == nil {
		t.Fatal("an unknown boss must be rejected")
	}
	if !bytes.Equal(app.save.Slots[0].Data, before) {
		t.Error("a rejected request changed the character")
	}
	if depth := app.GetUndoDepth(0); depth != 0 {
		t.Errorf("undo depth = %d, want 0", depth)
	}
	if err := app.SetBossesDefeated(0, nil, true); err != nil || app.GetUndoDepth(0) != 0 {
		t.Errorf("an empty request must do nothing: err=%v depth=%d", err, app.GetUndoDepth(0))
	}
}

func TestGetBossesShowsOldFlagAsPartial(t *testing.T) {
	app := worldFlagsApp(false)
	slot := &app.save.Slots[0]
	if err := db.SetEventFlag(slot.Data[slot.EventFlagsOffset:], 9101, true); err != nil {
		t.Fatal(err)
	}
	if b := bossByID(t, app, 9101); b.Defeated || !b.Partial {
		t.Errorf("defeated=%v partial=%v, want alive and partial", b.Defeated, b.Partial)
	}
	if err := app.SetBossDefeated(0, 9101, false); err != nil {
		t.Fatal(err)
	}
	if b := bossByID(t, app, 9101); b.Defeated || b.Partial {
		t.Errorf("after respawn: defeated=%v partial=%v, want a clean living boss", b.Defeated, b.Partial)
	}
}
