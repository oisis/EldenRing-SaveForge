package vm

import (
	"testing"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
	"github.com/oisis/EldenRing-SaveForge/backend/db"
)

func TestWorldPresetKillsBossesWithTheirFullFlagSet(t *testing.T) {
	slot := &core.SaveSlot{Data: make([]byte, 0x200000), EventFlagsOffset: 0x10}
	flags := slot.Data[slot.EventFlagsOffset:]

	// 9101 comes from templates saved before 1.10, 1043300800 has no 9xxx flag,
	// 12345 is unknown and keeps the old single-flag handling.
	if w := ApplyWorldState(slot, &WorldPresetData{Bosses: []uint32{9101, 1042360800, 12345}}); len(w) != 0 {
		t.Fatalf("warnings: %v", w)
	}
	for _, id := range []uint32{9101, 1042360800} {
		if defeated, partial, err := db.BossState(flags, id); err != nil || !defeated || partial {
			t.Errorf("boss %d: defeated=%v partial=%v err=%v", id, defeated, partial, err)
		}
	}
	if v, err := db.GetEventFlag(flags, 12345); err != nil || !v {
		t.Errorf("unknown boss flag = %v, %v", v, err)
	}

	// A lone 9xxx flag from an older SaveForge is not a dead boss.
	if err := db.SetEventFlag(flags, 9117, true); err != nil {
		t.Fatal(err)
	}
	world, err := ExportWorldState(slot)
	if err != nil {
		t.Fatal(err)
	}
	got := map[uint32]bool{}
	for _, id := range world.Bosses {
		got[id] = true
	}
	if len(got) != 2 || !got[9101] || !got[1042360800] {
		t.Errorf("exported bosses = %v, want 9101 and 1042360800", world.Bosses)
	}
}

func TestValidatePresetAcceptsOpenWorldBossIDs(t *testing.T) {
	var warnings []string
	validatePresetModules(&WorldPresetData{Bosses: []uint32{1042360800, 9101}}, &warnings)
	if len(warnings) != 0 {
		t.Errorf("known bosses must not be reported: %v", warnings)
	}
	// An unknown ID in that range is still reported, and so is a boss ID in another list.
	validatePresetModules(&WorldPresetData{Bosses: []uint32{1999999999}, Cookbooks: []uint32{1042360800}}, &warnings)
	if len(warnings) != 2 {
		t.Errorf("warnings = %v, want 2", warnings)
	}
}
