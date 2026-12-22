package application

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
	"github.com/oisis/EldenRing-SaveForge/backend/templates"
)

const directTestLoneWolf uint32 = 0x40038A40

// directHandles lists the inventory handles of one item, in row order.
func directHandles(slot *core.SaveSlot, itemID uint32) []uint32 {
	var out []uint32
	for _, it := range slot.Inventory.CommonItems {
		if it.GaItemHandle != core.GaHandleEmpty && it.GaItemHandle != core.GaHandleInvalid && slotItemID(slot, it.GaItemHandle) == itemID {
			out = append(out, it.GaItemHandle)
		}
	}
	return out
}

func directEquip(t *testing.T, app *App, kind core.EquipmentSlotKind, handle uint32) {
	t.Helper()
	if err := app.save.Slots[0].WriteEquipment([]core.EquipmentWrite{{Slot: kind, Handle: handle}}); err != nil {
		t.Fatalf("equip slot %d: %v", kind, err)
	}
}

func directRef(t *testing.T, app *App, key string) *templates.EquipmentItemRef {
	t.Helper()
	_, tpl := directExport(t, app, `{"equipment":true}`, BuildTemplateV2ExportOptions{})
	return templates.EquipmentSlotRef(tpl.Sections.Equipment, key)
}

// Templates of older versions left out most categories without saying so.
func TestDirectApply_ReplaceFromAnOlderTemplateKeepsWhatItNeverCarried(t *testing.T) {
	source := directTemplateApp(t)
	directAdd(t, source, directTestDagger, 0, 1, 0)
	raw, tpl := directExport(t, source, directTestItemsOrders, BuildTemplateV2ExportOptions{})
	if !tpl.Sections.Items.AllCategories {
		t.Fatal("a whole-container export must say it covers every category")
	}
	older := strings.Replace(strings.Replace(raw, `"allCategories": true,`, "", 1), `"allCategories":true,`, "", 1)
	if older == raw {
		t.Fatal("the mark was not found in the export")
	}

	for _, tc := range []struct {
		name, raw string
		spells    int
	}{{"older", older, 1}, {"current", raw, 0}} {
		target := directTemplateApp(t)
		directAdd(t, target, directTestLongsword, 0, 1, 0)
		directAdd(t, target, directTestPebble, 0, 1, 0)
		if res := directApply(t, target, tc.raw, ApplyTemplateV2Options{ReplaceItems: true}); !res.Applied {
			t.Fatalf("%s: not applied: %+v", tc.name, res.Preview.Errors)
		}
		slot := &target.save.Slots[0]
		if heldQuantity(slot, directTestLongsword) != 0 {
			t.Errorf("%s: an unlisted weapon stayed", tc.name)
		}
		if got := heldQuantity(slot, directTestPebble); got != tc.spells {
			t.Errorf("%s: %d sorceries left, want %d", tc.name, got, tc.spells)
		}
	}

	_, equipped := directExport(t, directSourceCharacter(t), directTestWholeBuild, BuildTemplateV2ExportOptions{ItemScope: templateItemScopeEquipped})
	if equipped.Sections.Items.AllCategories {
		t.Error("an equipped build does not describe a whole container")
	}
}

func TestDirectApply_ReplaceKeepsTheEquippedCopy(t *testing.T) {
	source := directTemplateApp(t)
	directAdd(t, source, directTestDagger, 0, 1, 0)
	raw, _ := directExport(t, source, `{"items":true,"inventoryLayout":true}`, BuildTemplateV2ExportOptions{ItemScope: templateItemScopeInventory})

	target := directTemplateApp(t)
	directAdd(t, target, directTestDagger, 0, 1, 0)
	directAdd(t, target, directTestDagger, 0, 1, 0)
	directAdd(t, target, directTestIronKasa, 0, 1, 0)
	slot := &target.save.Slots[0]
	newer := directHandles(slot, directTestDagger)[1]
	directEquip(t, target, core.EquipSlotRightHandArmament1, newer)
	directEquip(t, target, core.EquipSlotHead, directHandles(slot, directTestIronKasa)[0])

	res := directApply(t, target, raw, ApplyTemplateV2Options{ReplaceItems: true})
	if !res.Applied || res.ItemsRemoved != 2 {
		t.Fatalf("applied=%v removed=%d, want 2: %+v", res.Applied, res.ItemsRemoved, res.Preview.Errors)
	}
	if got := directHandles(slot, directTestDagger); !slices.Equal(got, []uint32{newer}) {
		t.Errorf("kept copies %08X, want the equipped %08X", got, newer)
	}
	if ref := directRef(t, target, "weaponRightHand1"); ref == nil || ref.BaseItemID != directTestDagger {
		t.Errorf("the equipped weapon was taken off: %+v", ref)
	}
	// The hat is not in the template: gone, and the user is told.
	if !hasWarning(res, templates.IssueCodeEquippedItemRemoved) {
		t.Errorf("no warning about the emptied slot: %+v", res.Preview.Warnings)
	}
}

func TestDirectApply_ReplaceKeepsTheSpiritAshInItsQuickSlot(t *testing.T) {
	add := func(app *App, level int) {
		if _, err := app.AddItemsToCharacter(0, []uint32{directTestLoneWolf}, 0, 0, 0, level, 1, 0); err != nil {
			t.Fatal(err)
		}
	}
	source := directTemplateApp(t)
	add(source, 5)
	raw, _ := directExport(t, source, `{"items":true,"inventoryLayout":true}`, BuildTemplateV2ExportOptions{ItemScope: templateItemScopeInventory})

	target := directTemplateApp(t)
	add(target, 0)
	directAdd(t, target, directTestFanDaggers, 0, 5, 0)
	slot := &target.save.Slots[0]
	if err := slot.WriteQuickPouch([]core.QuickPouchWrite{
		{Slot: core.QuickPouchSlotPouch1, Handle: directHandles(slot, directTestLoneWolf)[0]},
		{Slot: core.QuickPouchSlotQuick1, Handle: directHandles(slot, directTestFanDaggers)[0]},
	}); err != nil {
		t.Fatal(err)
	}
	res := directApply(t, target, raw, ApplyTemplateV2Options{ReplaceItems: true})
	if !res.Applied {
		t.Fatalf("not applied: %+v", res.Preview.Errors)
	}
	_, got := directExport(t, target, `{"quickSlots":true}`, BuildTemplateV2ExportOptions{})
	if id := got.Sections.QuickSlots.Pouch[0].BaseItemID; id != directTestLoneWolf+5 {
		t.Errorf("pouch slot holds 0x%08X, want the ash at its new level", id)
	}
	if id := got.Sections.QuickSlots.QuickItems[0].BaseItemID; id != 0 || !hasWarning(res, templates.IssueCodeEquippedItemRemoved) {
		t.Errorf("removed quick item: slot 0x%08X, warnings %+v", id, res.Preview.Warnings)
	}
}

func TestDirectApply_ReplaceAndMemorisedSpells(t *testing.T) {
	source := directTemplateApp(t)
	directAdd(t, source, directTestDagger, 0, 1, 0)
	for _, tc := range []struct {
		selection string
		held      int
		memorised uint32
	}{
		{directTestItemsOrders, 1, directTestPebble & 0x0FFFFFFF},
		{directTestWholeBuild, 0, core.EquippedSpellEmptySentinel},
	} {
		raw, _ := directExport(t, source, tc.selection, BuildTemplateV2ExportOptions{})
		target := directTemplateApp(t)
		directAdd(t, target, directTestPebble, 0, 1, 0)
		slot := &target.save.Slots[0]
		if err := slot.WriteSpells([]core.SpellWrite{{SlotIndex: 0, SpellID: directTestPebble & 0x0FFFFFFF}}); err != nil {
			t.Fatal(err)
		}
		if res := directApply(t, target, raw, ApplyTemplateV2Options{ReplaceItems: true}); !res.Applied {
			t.Fatalf("not applied: %+v", res.Preview.Errors)
		}
		state, err := slot.ReadEquippedState()
		if err != nil {
			t.Fatal(err)
		}
		if held := heldQuantity(slot, directTestPebble); held != tc.held || state.Spells[0] != tc.memorised {
			t.Errorf("%s: held %d, memorised 0x%08X; want %d, 0x%08X", tc.selection, held, state.Spells[0], tc.held, tc.memorised)
		}
	}
}

func TestDirectApply_TalismanWornInASlotTheTemplateLeavesOut(t *testing.T) {
	source := directTemplateApp(t)
	directAdd(t, source, directTestMedallion, 0, 1, 0)
	directEquip(t, source, core.EquipSlotTalisman1, directHandles(&source.save.Slots[0], directTestMedallion)[0])
	raw, _ := directExport(t, source, `{"equipment":true}`, BuildTemplateV2ExportOptions{})

	target := directTemplateApp(t)
	slot := &target.save.Slots[0]
	slot.Player.TalismanSlots = 3
	slot.SyncPlayerToData()
	directAdd(t, target, directTestMedallion, 0, 1, 0)
	directEquip(t, target, core.EquipSlotTalisman3, directHandles(slot, directTestMedallion)[0])

	res := directApply(t, target, raw, ApplyTemplateV2Options{})
	if !res.Applied {
		t.Fatalf("not applied: %+v", res.Preview.Errors)
	}
	if ref := directRef(t, target, "talisman1"); ref == nil || ref.BaseItemID != directTestMedallion {
		t.Errorf("talisman 1: %+v", ref)
	}
	if ref := directRef(t, target, "talisman3"); ref == nil || ref.BaseItemID != 0 {
		t.Errorf("talisman 3 must have given the talisman up: %+v", ref)
	}
}

// A template without an affinity means "no affinity". A Heavy weapon the target
// already owns must not stand in for it, nor block the slot that wants it.
func TestDirectApply_EquipsTheExactWeaponVariant(t *testing.T) {
	const heavy = 100
	source := directTemplateApp(t)
	for _, infusion := range []int{0, heavy} {
		if _, err := source.AddItemsToCharacter(0, []uint32{directTestDagger}, 3, 0, infusion, 0, 1, 0); err != nil {
			t.Fatal(err)
		}
	}
	slot := &source.save.Slots[0]
	directEquip(t, source, core.EquipSlotLeftHandArmament1, directHandles(slot, directTestDagger+3)[0])
	directEquip(t, source, core.EquipSlotRightHandArmament1, directHandles(slot, directTestDagger+heavy+3)[0])
	whole, _ := directExport(t, source, directTestWholeBuild, BuildTemplateV2ExportOptions{})
	loadout, _ := directExport(t, source, `{"equipment":true}`, BuildTemplateV2ExportOptions{})

	build := func() *App {
		target := directTemplateApp(t)
		if _, err := target.AddItemsToCharacter(0, []uint32{directTestDagger}, 3, 0, heavy, 0, 1, 0); err != nil {
			t.Fatal(err)
		}
		return target
	}
	target := build()
	if res := directApply(t, target, whole, ApplyTemplateV2Options{}); !res.Applied {
		t.Fatalf("not applied: %+v", res.Preview.Errors)
	}
	if l, r := directRef(t, target, "weaponLeftHand1"), directRef(t, target, "weaponRightHand1"); l.InfusionName == "Heavy" || r.InfusionName != "Heavy" || l.BaseItemID != directTestDagger {
		t.Errorf("left %+v, right %+v; want Standard and Heavy", l, r)
	}

	// Only the Heavy one is owned: it belongs to the slot that names it.
	target = build()
	directApply(t, target, loadout, ApplyTemplateV2Options{})
	if r := directRef(t, target, "weaponRightHand1"); r == nil || r.InfusionName != "Heavy" {
		t.Errorf("right hand %+v, want the Heavy dagger", r)
	}
}

func TestDirectApply_RefusedApplyKeepsTheSortOrderSession(t *testing.T) {
	source := directTemplateApp(t)
	directAdd(t, source, directTestDagger, 0, 1, 0)
	raw, _ := directExport(t, source, directTestItemsOrders, BuildTemplateV2ExportOptions{})

	target := directTemplateApp(t)
	directAdd(t, target, directTestDagger, 0, 1, 0)
	snap, err := target.StartInventoryEditSession(0)
	if err != nil {
		t.Fatal(err)
	}
	before := bytes.Clone(target.save.Slots[0].Data)
	// The character already matches: nothing to do, and no reason to fail.
	res := directApply(t, target, raw, ApplyTemplateV2Options{})
	if res.Applied || len(res.Preview.Errors) != 0 || !bytes.Equal(before, target.save.Slots[0].Data) {
		t.Fatalf("applied=%v errors=%+v", res.Applied, res.Preview.Errors)
	}
	if _, err := target.GetInventoryEditSession(snap.SessionID); err != nil {
		t.Errorf("the session was closed although nothing changed: %v", err)
	}
	if _, err := target.SaveInventoryWorkspaceChanges(snap.SessionID); err != nil {
		t.Errorf("the session cannot be saved any more: %v", err)
	}
}
