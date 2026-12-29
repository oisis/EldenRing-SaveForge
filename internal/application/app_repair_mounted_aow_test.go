package application

import (
	"testing"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
)

// mountedAoWApp returns an app whose character owns six copies of one Ash of
// War, three in Inventory and three in Storage. Two of each are put on weapons
// while their records stay, as an older template apply left them.
func mountedAoWApp(t *testing.T) (app *App, mounted map[uint32]uint32) {
	t.Helper()
	app = directTemplateApp(t)
	directAdd(t, app, directTestLongsword, 0, 1, 1)
	directAdd(t, app, directTestLongsword, 0, 1, 1)
	for range 3 {
		directAdd(t, app, directTestLionsClaw, 0, 1, 1)
	}
	slot := &app.save.Slots[0]
	mounted = make(map[uint32]uint32) // weapon → Ash of War
	for _, items := range [][]core.InventoryItem{slot.Inventory.CommonItems, slot.Storage.CommonItems} {
		var weapons, gems []uint32
		for _, it := range items {
			switch it.GaItemHandle & core.GaHandleTypeMask {
			case core.ItemTypeWeapon:
				weapons = append(weapons, it.GaItemHandle)
			case core.ItemTypeAow:
				gems = append(gems, it.GaItemHandle)
			}
		}
		if len(weapons) != 2 || len(gems) != 3 {
			t.Fatalf("got %d weapons and %d Ashes of War in one container, want 2 and 3", len(weapons), len(gems))
		}
		for i, weapon := range weapons {
			if err := core.PatchWeaponAoWHandle(slot, weapon, gems[i]); err != nil {
				t.Fatal(err)
			}
			mounted[weapon] = gems[i]
		}
	}
	return app, mounted
}

func aowRecords(slot *core.SaveSlot) map[uint32]bool {
	m := make(map[uint32]bool)
	for _, items := range [][]core.InventoryItem{slot.Inventory.CommonItems, slot.Storage.CommonItems} {
		for _, it := range items {
			if it.GaItemHandle&core.GaHandleTypeMask == core.ItemTypeAow {
				m[it.GaItemHandle] = true
			}
		}
	}
	return m
}

func mountedAoWIssues(t *testing.T, app *App) []RepairIssueDTO {
	t.Helper()
	report, err := app.ScanRepairIssuesLoaded(0)
	if err != nil {
		t.Fatal(err)
	}
	var out []RepairIssueDTO
	for _, iss := range report.Issues {
		if iss.Key.Code == core.RepairCodeMountedAoWRecord {
			out = append(out, iss)
		}
	}
	return out
}

func TestRepairMountedAoWRecord_KeepsItOnTheWeapon(t *testing.T) {
	app, mounted := mountedAoWApp(t)
	slot := &app.save.Slots[0]

	issues := mountedAoWIssues(t, app)
	if len(issues) != 4 {
		t.Fatalf("got %d issues, want 4", len(issues))
	}
	var targets []RepairApplyTarget
	for _, iss := range issues {
		if iss.DefaultAction != core.RepairActionRemoveRecord {
			t.Errorf("default action = %q, want %q", iss.DefaultAction, core.RepairActionRemoveRecord)
		}
		targets = append(targets, RepairApplyTarget{IssueID: iss.IssueID, Key: iss.Key, Fingerprint: iss.Fingerprint, SelectedAction: iss.DefaultAction})
	}
	rep, err := app.ApplyRepairsLoaded(0, targets, false)
	if err != nil || rep.Applied != 4 || rep.Failed != 0 {
		t.Fatalf("report = %+v, err = %v, want 4 applied", rep, err)
	}

	left := aowRecords(slot)
	if len(left) != 2 {
		t.Errorf("got %d Ash of War records, want the 2 free ones", len(left))
	}
	for weapon, aow := range mounted {
		if left[aow] {
			t.Errorf("mounted Ash of War 0x%08X still has a record", aow)
		}
		if id, ok := core.CurrentWeaponAoWItemID(slot, weapon); !ok || id != directTestLionsClaw {
			t.Errorf("weapon 0x%08X has Ash of War 0x%08X (%v), want Lion's Claw", weapon, id, ok)
		}
		exists := false
		for _, g := range slot.GaItems {
			exists = exists || g.Handle == aow && g.ItemID == directTestLionsClaw
		}
		if !exists {
			t.Errorf("item instance 0x%08X is gone", aow)
		}
	}
	if again := mountedAoWIssues(t, app); len(again) != 0 {
		t.Errorf("got %d issues after the repair, want none", len(again))
	}
}

func TestScanMountedAoWRecord_IgnoresHealthyState(t *testing.T) {
	app := directTemplateApp(t)
	directAdd(t, app, directTestLongsword, 0, 1, 0)
	directAdd(t, app, directTestLionsClaw, 0, 1, 1)
	slot := &app.save.Slots[0]
	var weapon uint32
	for _, it := range slot.Inventory.CommonItems {
		if it.GaItemHandle&core.GaHandleTypeMask == core.ItemTypeWeapon {
			weapon = it.GaItemHandle
		}
	}
	// A mounted copy without a record, next to two free copies of the same item.
	if err := core.PatchWeaponAoW(slot, weapon, directTestLionsClaw); err != nil {
		t.Fatal(err)
	}
	if issues := mountedAoWIssues(t, app); len(issues) != 0 {
		t.Errorf("got %d issues for a healthy character: %+v", len(issues), issues)
	}
}

// The record is the only way back to the Ash of War when its weapon has none.
func TestScanMountedAoWRecord_IgnoresWeaponWithoutRecord(t *testing.T) {
	app, mounted := mountedAoWApp(t)
	slot := &app.save.Slots[0]
	for i := range slot.Inventory.CommonItems {
		if _, ok := mounted[slot.Inventory.CommonItems[i].GaItemHandle]; ok {
			slot.Inventory.CommonItems[i] = core.InventoryItem{}
		}
	}
	for _, iss := range mountedAoWIssues(t, app) {
		if iss.Key.Scope == "inventory_common" {
			t.Errorf("reported 0x%08X although its weapon is not owned", iss.Key.Handle)
		}
	}
}
