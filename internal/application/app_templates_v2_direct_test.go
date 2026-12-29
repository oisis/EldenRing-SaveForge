package application

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
	"github.com/oisis/EldenRing-SaveForge/backend/db/data"
	"github.com/oisis/EldenRing-SaveForge/backend/editor"
	"github.com/oisis/EldenRing-SaveForge/backend/templates"
)

const (
	directTestDagger      uint32 = 0x000F4240
	directTestLongsword   uint32 = 0x001E8480
	directTestIronKasa    uint32 = 0x100249F0
	directTestMedallion   uint32 = 0x200003E8
	directTestArrow       uint32 = 0x02FAF080
	directTestPebble      uint32 = 0x40000FA0
	directTestLionsClaw   uint32 = 0x80002710
	directTestFanDaggers  uint32 = 0x400006D6
	directTestCrackedPot         = data.CrackedPotKeyItemID
	directTestWholeBuild         = `{"items":true,"inventoryLayout":true,"storageLayout":true,"equipment":true,"spells":true,"quickSlots":true}`
	directTestItemsOrders        = `{"items":true,"inventoryLayout":true,"storageLayout":true}`
)

// directTemplateApp is an empty but complete character: every section parses,
// and items go through the real add path.
func directTemplateApp(t *testing.T) *App {
	t.Helper()
	app := gaItemAddApp(t, false)
	app.save.ActiveSlots[0] = true
	return app
}

func directAdd(t *testing.T, app *App, itemID uint32, level, inventory, storage int) {
	t.Helper()
	if _, err := app.AddItemsToCharacter(0, []uint32{itemID}, level, 0, 0, 0, inventory, storage); err != nil {
		t.Fatalf("add 0x%08X: %v", itemID, err)
	}
}

func directExport(t *testing.T, app *App, selection string, opts BuildTemplateV2ExportOptions) (string, *templates.BuildTemplate) {
	t.Helper()
	opts.Name = "direct"
	raw, err := app.ExportBuildTemplateV2JSONFromCharacter(0, selection, opts)
	if err != nil {
		t.Fatalf("export %s: %v", selection, err)
	}
	tpl, err := templates.ParseBuildTemplateJSON([]byte(raw))
	if err != nil {
		t.Fatalf("parse export: %v", err)
	}
	return raw, tpl
}

func directApply(t *testing.T, app *App, raw string, opts ApplyTemplateV2Options) ApplyTemplateV2Result {
	t.Helper()
	opts.Direct = true
	res, err := app.ApplyBuildTemplateV2ToCharacterJSON(0, raw, opts)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	return res
}

// orderedItems describes one container as the template sees it, in order.
func orderedItems(tpl *templates.BuildTemplate, storage bool) []string {
	entries := make(map[string]templates.TemplateItemEntryV2)
	if tpl.Sections.Items == nil {
		return nil
	}
	for _, e := range tpl.Sections.Items.Entries {
		entries[e.EntryID] = e
	}
	var layout []templates.LayoutEntry
	if storage && tpl.Sections.StorageLayout != nil {
		layout = tpl.Sections.StorageLayout.Entries
	}
	if !storage && tpl.Sections.InventoryLayout != nil {
		layout = tpl.Sections.InventoryLayout.Entries
	}
	out := make([]string, len(layout))
	for _, l := range layout {
		e := entries[l.EntryRef]
		level, aow := uint32(0), uint32(0)
		if e.UpgradeLevel != nil {
			level = uint32(*e.UpgradeLevel)
		}
		if e.AshOfWarItemID != nil {
			aow = *e.AshOfWarItemID
		}
		out[l.Position] = fmt.Sprintf("%08X x%d +%d %s %08X", e.ItemID, e.Quantity, level, e.InfusionName, aow)
	}
	return out
}

func hasWarning(res ApplyTemplateV2Result, code string) bool {
	return slices.ContainsFunc(res.Preview.Warnings, func(w templates.ImportPreviewIssue) bool { return w.Code == code })
}

func heldQuantity(slot *core.SaveSlot, itemID uint32) int {
	total := 0
	for _, list := range [][]core.InventoryItem{slot.Inventory.CommonItems, slot.Inventory.KeyItems} {
		for _, it := range list {
			if it.GaItemHandle != core.GaHandleEmpty && it.GaItemHandle != core.GaHandleInvalid && slotItemID(slot, it.GaItemHandle) == itemID {
				total += int(it.Quantity & 0x7FFFFFFF)
			}
		}
	}
	return total
}

// directSourceCharacter carries one item of every kind the old export dropped,
// two identical weapons, a full set of storage items and worn equipment.
func directSourceCharacter(t *testing.T) *App {
	t.Helper()
	app := directTemplateApp(t)
	directAdd(t, app, directTestDagger, 3, 1, 0)
	directAdd(t, app, directTestDagger, 3, 1, 0)
	directAdd(t, app, directTestLongsword, 7, 1, 1)
	directAdd(t, app, directTestIronKasa, 0, 1, 0)
	directAdd(t, app, directTestMedallion, 0, 1, 1)
	directAdd(t, app, directTestArrow, 0, 50, 200)
	directAdd(t, app, directTestPebble, 0, 1, 0)
	directAdd(t, app, directTestLionsClaw, 0, 1, 0)
	directAdd(t, app, directTestFanDaggers, 0, 12, 34)

	slot := &app.save.Slots[0]
	rows := make([]int, 0)
	for row, it := range slot.Inventory.CommonItems {
		if it.GaItemHandle != core.GaHandleEmpty && it.GaItemHandle != core.GaHandleInvalid {
			rows = append(rows, row)
		}
	}
	slices.Reverse(rows) // an order no add sequence produces by itself
	if err := core.OrderRecords(slot, false, rows); err != nil {
		t.Fatalf("order source: %v", err)
	}
	for _, it := range slot.Inventory.CommonItems {
		switch slotItemID(slot, it.GaItemHandle) {
		case directTestLongsword + 7:
			if err := app.SaveEquipment(0, []EquipmentChange{{Slot: core.EquipSlotRightHandArmament1, Handle: it.GaItemHandle}}); err != nil {
				t.Fatalf("equip weapon: %v", err)
			}
		case directTestIronKasa:
			if err := app.SaveEquipment(0, []EquipmentChange{{Slot: core.EquipSlotHead, Handle: it.GaItemHandle}}); err != nil {
				t.Fatalf("equip armor: %v", err)
			}
		case directTestFanDaggers:
			if err := slot.WriteQuickPouch([]core.QuickPouchWrite{{Slot: core.QuickPouchSlotQuick1, Handle: it.GaItemHandle}}); err != nil {
				t.Fatalf("quick slot: %v", err)
			}
		}
	}
	return app
}

func TestDirectApply_WholeBuildMovesItemsOrderAndEquipment(t *testing.T) {
	source := directSourceCharacter(t)
	raw, want := directExport(t, source, directTestWholeBuild, BuildTemplateV2ExportOptions{})
	if got := len(want.Sections.Items.Entries); got != 13 {
		t.Fatalf("template carries %d entries, want all 13 records", got)
	}

	target := directTemplateApp(t)
	directAdd(t, target, directTestIronKasa, 0, 1, 0) // already owned: must not double
	res := directApply(t, target, raw, ApplyTemplateV2Options{})
	if !res.Applied || len(res.Preview.Errors) > 0 {
		t.Fatalf("not applied: %+v", res.Preview.Errors)
	}

	_, got := directExport(t, target, directTestWholeBuild, BuildTemplateV2ExportOptions{})
	for _, storage := range []bool{false, true} {
		if a, b := orderedItems(want, storage), orderedItems(got, storage); !slices.Equal(a, b) {
			t.Errorf("storage=%v order differs\nwant %v\ngot  %v", storage, a, b)
		}
	}
	for name, pair := range map[string][2]any{
		"equipment":  {want.Sections.Equipment, got.Sections.Equipment},
		"quickSlots": {want.Sections.QuickSlots, got.Sections.QuickSlots},
	} {
		a, _ := json.Marshal(pair[0])
		b, _ := json.Marshal(pair[1])
		if !bytes.Equal(a, b) {
			t.Errorf("%s differs\nwant %s\ngot  %s", name, a, b)
		}
	}
	if want.Sections.Equipment.WeaponRightHand1.BaseItemID != directTestLongsword || want.Sections.QuickSlots.QuickItems[0].BaseItemID != directTestFanDaggers {
		t.Fatalf("source loadout was not exported: %+v", want.Sections.Equipment.WeaponRightHand1)
	}
	if violations := core.ValidatePostMutation(&target.save.Slots[0]); len(violations) > 0 {
		t.Errorf("target fails validation: %v", violations)
	}
	if issues := core.ScanRepairIssues(0, &target.save.Slots[0]); len(issues) > 0 {
		t.Errorf("target gains repair issues: %+v", issues)
	}

	// A second apply finds everything in place.
	again := directApply(t, target, raw, ApplyTemplateV2Options{})
	if again.InventoryItemsApplied != 0 || again.StorageItemsApplied != 0 {
		t.Errorf("second apply added %d/%d items, want none", again.InventoryItemsApplied, again.StorageItemsApplied)
	}
}

func TestDirectApply_AddMissingKeepsExtrasAndReplaceRemovesThem(t *testing.T) {
	source := directTemplateApp(t)
	directAdd(t, source, directTestDagger, 0, 1, 0)
	directAdd(t, source, directTestFanDaggers, 0, 5, 0)
	raw, _ := directExport(t, source, `{"items":true,"inventoryLayout":true}`, BuildTemplateV2ExportOptions{ItemScope: templateItemScopeInventory})

	build := func() *App {
		app := directTemplateApp(t)
		directAdd(t, app, directTestLongsword, 0, 1, 1)
		directAdd(t, app, directTestFanDaggers, 0, 20, 0)
		directAdd(t, app, directTestCrackedPot, 0, 3, 0)
		return app
	}

	kept := build()
	if res := directApply(t, kept, raw, ApplyTemplateV2Options{}); !res.Applied || res.ItemsRemoved != 0 {
		t.Fatalf("add missing: applied=%v removed=%d", res.Applied, res.ItemsRemoved)
	}
	slot := &kept.save.Slots[0]
	if heldQuantity(slot, directTestLongsword) != 1 || heldQuantity(slot, directTestFanDaggers) != 20 || heldQuantity(slot, directTestDagger) != 1 {
		t.Errorf("add missing changed owned items: longsword %d, fan daggers %d, dagger %d",
			heldQuantity(slot, directTestLongsword), heldQuantity(slot, directTestFanDaggers), heldQuantity(slot, directTestDagger))
	}

	replaced := build()
	if res := directApply(t, replaced, raw, ApplyTemplateV2Options{ReplaceItems: true}); !res.Applied || res.ItemsRemoved != 1 {
		t.Fatalf("replace: applied=%v removed=%d, want 1", res.Applied, res.ItemsRemoved)
	}
	slot = &replaced.save.Slots[0]
	if heldQuantity(slot, directTestLongsword) != 0 || heldQuantity(slot, directTestFanDaggers) != 5 || heldQuantity(slot, directTestDagger) != 1 {
		t.Errorf("replace left the wrong items: longsword %d, fan daggers %d, dagger %d",
			heldQuantity(slot, directTestLongsword), heldQuantity(slot, directTestFanDaggers), heldQuantity(slot, directTestDagger))
	}
	if heldQuantity(slot, directTestCrackedPot) != 3 {
		t.Error("replace touched a key item")
	}
	// The template describes the inventory only, so the chest is not its business.
	if n := len(core.StorageRecordRows(slot)); n != 1 {
		t.Errorf("storage has %d records after an inventory replace, want 1", n)
	}
}

func TestDirectApply_ReplaceWithoutOrderRemovesNothing(t *testing.T) {
	source := directTemplateApp(t)
	directAdd(t, source, directTestDagger, 0, 1, 0)
	raw, _ := directExport(t, source, `{"items":true}`, BuildTemplateV2ExportOptions{})

	target := directTemplateApp(t)
	directAdd(t, target, directTestLongsword, 0, 1, 0)
	res := directApply(t, target, raw, ApplyTemplateV2Options{ReplaceItems: true})
	if !res.Applied || res.ItemsRemoved != 0 || !hasWarning(res, templates.IssueCodeItemsModeUnsupported) {
		t.Fatalf("applied=%v removed=%d warnings=%+v", res.Applied, res.ItemsRemoved, res.Preview.Warnings)
	}
	if heldQuantity(&target.save.Slots[0], directTestLongsword) != 1 {
		t.Error("an item was removed although the template describes no whole container")
	}
}

func TestDirectApply_WeaponCarriesItsAshOfWarAndLevelOverride(t *testing.T) {
	level := uint8(5)
	aow := directTestLionsClaw
	tpl := templates.BuildTemplate{
		Schema: templates.SchemaKey, Version: 2, CreatedAt: "2026-01-01T00:00:00Z",
		Selection: &templates.TemplateSelection{
			Items: &templates.SectionSelection{All: true}, Equipment: &templates.SectionSelection{Fields: map[string]bool{"weaponRightHand1": true}},
		},
	}
	tpl.Sections.Items = &templates.ItemsSection{Entries: []templates.TemplateItemEntryV2{{
		EntryID: "a", ItemID: directTestLongsword, Category: templates.ItemCategoryMeleeArmaments, Quantity: 2,
		Location: "inventory", UpgradeKind: "standard", UpgradeLevel: &level, InfusionName: "Heavy", AshOfWarItemID: &aow,
	}}}
	upgrade := 5
	tpl.Sections.Equipment = &templates.EquipmentSection{WeaponRightHand1: &templates.EquipmentItemRef{
		BaseItemID: directTestLongsword, Upgrade: &upgrade, InfusionName: "Heavy", AoWItemID: &aow,
	}}
	raw, err := json.Marshal(tpl)
	if err != nil {
		t.Fatal(err)
	}

	app := directTemplateApp(t)
	standard := 12
	res := directApply(t, app, string(raw), ApplyTemplateV2Options{WeaponLevelOverride: &WeaponLevelOverride{Enabled: true, StandardLevel: &standard}})
	if !res.Applied || res.EquipmentSlotsApplied != 1 {
		t.Fatalf("applied=%v equipped=%d errors=%+v warnings=%+v", res.Applied, res.EquipmentSlotsApplied, res.Preview.Errors, res.Preview.Warnings)
	}
	snap, err := editor.BuildSnapshot(&app.save.Slots[0], "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.InventoryItems) != 2 {
		t.Fatalf("got %d weapons, want 2 copies", len(snap.InventoryItems))
	}
	seen := make(map[uint32]bool)
	for _, it := range snap.InventoryItems {
		if it.CurrentUpgrade != 12 || it.InfusionName != "Heavy" || it.CurrentAoWItemID != aow {
			t.Errorf("weapon is +%d %s with AoW 0x%08X", it.CurrentUpgrade, it.InfusionName, it.CurrentAoWItemID)
		}
		for _, g := range app.save.Slots[0].GaItems {
			if g.Handle == it.OriginalHandle {
				if seen[g.AoWGaItemHandle] {
					t.Error("two weapons share one Ash of War instance")
				}
				seen[g.AoWGaItemHandle] = true
			}
		}
	}
}

// directAshOfWarTemplate holds one longsword with Lion's Claw.
func directAshOfWarTemplate(t *testing.T) string {
	t.Helper()
	aow := directTestLionsClaw
	tpl := templates.BuildTemplate{Schema: templates.SchemaKey, Version: 2, CreatedAt: "2026-01-01T00:00:00Z",
		Selection: &templates.TemplateSelection{Items: &templates.SectionSelection{All: true}}}
	tpl.Sections.Items = &templates.ItemsSection{Entries: []templates.TemplateItemEntryV2{{
		EntryID: "a", ItemID: directTestLongsword, Category: templates.ItemCategoryMeleeArmaments, Quantity: 1,
		Location: "inventory", InfusionName: "Heavy", AshOfWarItemID: &aow,
	}}}
	raw, err := json.Marshal(tpl)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// The game keeps no inventory record for a mounted Ash of War. With one, it
// offers the same instance as free and takes it off the first weapon.
func TestDirectApply_MountedAshOfWarHasNoInventoryRecord(t *testing.T) {
	app := directTemplateApp(t)
	directAdd(t, app, directTestLionsClaw, 0, 1, 1)
	slot := &app.save.Slots[0]
	recorded := func() map[uint32]bool {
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
	owned := recorded()
	if len(owned) != 2 {
		t.Fatalf("got %d Ash of War records before the apply, want 2", len(owned))
	}

	if res := directApply(t, app, directAshOfWarTemplate(t), ApplyTemplateV2Options{}); !res.Applied {
		t.Fatalf("not applied: %+v", res.Preview.Errors)
	}
	after, mounted := recorded(), 0
	for _, g := range slot.GaItems {
		if g.IsEmpty() || g.Handle&core.GaHandleTypeMask != core.ItemTypeWeapon || g.AoWGaItemHandle == 0 {
			continue
		}
		mounted++
		if after[g.AoWGaItemHandle] {
			t.Errorf("mounted Ash of War 0x%08X still has an inventory record", g.AoWGaItemHandle)
		}
	}
	if mounted != 1 {
		t.Errorf("got %d weapons with an Ash of War, want 1", mounted)
	}
	for handle := range owned {
		if !after[handle] {
			t.Errorf("the free copy 0x%08X is gone", handle)
		}
	}
}

// The weapon and its Ash of War need one item instance each.
func TestDirectApply_AshOfWarInstanceCountsTowardsCapacity(t *testing.T) {
	for _, tt := range []struct {
		free    int
		applied bool
	}{{1, false}, {2, true}} {
		app := directTemplateApp(t)
		slot := &app.save.Slots[0]
		empty := 0
		for i := range slot.GaItems {
			if !slot.GaItems[i].IsEmpty() {
				continue
			}
			if empty++; empty > tt.free {
				slot.GaItems[i] = core.GaItemFull{Handle: core.ItemTypeAow | 0x800000 | uint32(i), ItemID: directTestLionsClaw}
			}
		}
		res := directApply(t, app, directAshOfWarTemplate(t), ApplyTemplateV2Options{})
		if res.Applied != tt.applied {
			t.Errorf("%d free instances: applied=%v, want %v (%+v)", tt.free, res.Applied, tt.applied, res.Preview.Errors)
		}
	}
}

func TestDirectApply_SortOrderSession(t *testing.T) {
	source := directTemplateApp(t)
	directAdd(t, source, directTestDagger, 0, 1, 0)
	raw, _ := directExport(t, source, directTestItemsOrders, BuildTemplateV2ExportOptions{})

	target := directTemplateApp(t)
	directAdd(t, target, directTestLongsword, 0, 1, 0)
	snap, err := target.StartInventoryEditSession(0)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := target.acquireSession(snap.SessionID)
	if err != nil {
		t.Fatal(err)
	}
	sess.Workspace.Dirty = true
	sess.Unlock()
	before := slices.Clone(target.save.Slots[0].Data)

	res := directApply(t, target, raw, ApplyTemplateV2Options{})
	if res.Applied || len(res.Preview.Errors) == 0 || !strings.Contains(res.Preview.Errors[0].Message, "unsaved changes") {
		t.Fatalf("unsaved Sort Order changes must block the apply: %+v", res)
	}
	if !bytes.Equal(before, target.save.Slots[0].Data) {
		t.Error("a refused apply changed the character")
	}

	if sess, err = target.acquireSession(snap.SessionID); err != nil {
		t.Fatalf("the refused apply closed the session: %v", err)
	}
	sess.Workspace.Dirty = false
	sess.Unlock()
	if res = directApply(t, target, raw, ApplyTemplateV2Options{}); !res.Applied {
		t.Fatalf("a session without changes must not block: %+v", res.Preview.Errors)
	}
	if _, err := target.acquireSession(snap.SessionID); err == nil {
		t.Error("the stale session is still open")
	}
}

func TestDirectApply_RejectedTemplateChangesNothing(t *testing.T) {
	tpl := templates.BuildTemplate{
		Schema: templates.SchemaKey, Version: 2, CreatedAt: "2026-01-01T00:00:00Z",
		Selection: &templates.TemplateSelection{Items: &templates.SectionSelection{All: true}, Stats: &templates.SectionSelection{All: true}},
	}
	vigor := uint32(40)
	tpl.Sections.Stats = &templates.StatsSection{Vigor: &vigor}
	tpl.Sections.Items = &templates.ItemsSection{Entries: []templates.TemplateItemEntryV2{{
		EntryID: "a", ItemID: directTestDagger, Category: templates.ItemCategoryMeleeArmaments, Quantity: core.CommonItemCount + 1, Location: "inventory",
	}}}
	raw, _ := json.Marshal(tpl)

	app := directTemplateApp(t)
	before, player := slices.Clone(app.save.Slots[0].Data), app.save.Slots[0].Player.Vigor
	res := directApply(t, app, string(raw), ApplyTemplateV2Options{})
	if res.Applied || len(res.Preview.Errors) == 0 {
		t.Fatalf("expected a rejection, got %+v", res)
	}
	if !bytes.Equal(before, app.save.Slots[0].Data) || app.save.Slots[0].Player.Vigor != player {
		t.Error("a rejected template left changes behind")
	}
	if depth := app.GetUndoDepth(0); depth != 0 {
		t.Errorf("a rejected template left %d undo entries", depth)
	}
}

func TestDirectApply_IsOneUndoStep(t *testing.T) {
	raw, _ := directExport(t, directSourceCharacter(t), directTestWholeBuild, BuildTemplateV2ExportOptions{})
	app := directTemplateApp(t)
	before := slices.Clone(app.save.Slots[0].Data)
	if res := directApply(t, app, raw, ApplyTemplateV2Options{}); !res.Applied {
		t.Fatalf("not applied: %+v", res.Preview.Errors)
	}
	if depth := app.GetUndoDepth(0); depth != 1 {
		t.Fatalf("undo depth %d, want 1", depth)
	}
	if err := app.RevertSlot(0); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, app.save.Slots[0].Data) {
		t.Error("undo did not restore the character")
	}
}

func TestDirectApply_SkipsUnsafeAndUnknownItems(t *testing.T) {
	banned := uint32(0)
	for id, item := range data.KeyItems {
		if slices.Contains(item.Flags, "ban_risk") || slices.Contains(item.Flags, "cut_content") {
			if banned == 0 || id < banned {
				banned = id
			}
		}
	}
	if banned == 0 {
		t.Skip("no flagged key item in the database")
	}
	tpl := templates.BuildTemplate{
		Schema: templates.SchemaKey, Version: 2, CreatedAt: "2026-01-01T00:00:00Z",
		Selection: &templates.TemplateSelection{Items: &templates.SectionSelection{All: true}},
	}
	tpl.Sections.Items = &templates.ItemsSection{Entries: []templates.TemplateItemEntryV2{
		{EntryID: "a", ItemID: banned, Category: templates.ItemCategoryKeyItems, Quantity: 1, Location: "inventory"},
		{EntryID: "b", ItemID: 0x4FFFFFF0, Category: templates.ItemCategoryTools, Quantity: 1, Location: "inventory"},
		{EntryID: "c", ItemID: directTestFanDaggers, Category: templates.ItemCategoryTools, Quantity: 1, Location: "inventory"},
	}}
	raw, _ := json.Marshal(tpl)
	app := directTemplateApp(t)
	res := directApply(t, app, string(raw), ApplyTemplateV2Options{})
	if !res.Applied || !hasWarning(res, templates.IssueCodeItemFlaggedSkipped) || !hasWarning(res, templates.IssueCodeItemNotApplied) {
		t.Fatalf("applied=%v errors=%+v warnings=%+v", res.Applied, res.Preview.Errors, res.Preview.Warnings)
	}
	slot := &app.save.Slots[0]
	if heldQuantity(slot, banned) != 0 || heldQuantity(slot, directTestFanDaggers) != 1 {
		t.Error("only the safe, known item may be added")
	}
}

func TestExportV2_ItemScopes(t *testing.T) {
	app := directSourceCharacter(t)
	directAdd(t, app, directTestCrackedPot, 0, 2, 0)
	for _, tc := range []struct {
		scope      string
		skipKeys   bool
		entries    int
		inventory  bool
		storage    bool
		crackedPot bool
	}{
		{templateItemScopeAll, false, 14, true, true, true},
		{templateItemScopeAll, true, 13, true, true, false},
		{templateItemScopeInventory, false, 10, true, false, true},
		{templateItemScopeStorage, false, 4, false, true, false},
		{templateItemScopeEquipped, false, 3, false, false, false},
	} {
		t.Run(fmt.Sprintf("%s/skipKeys=%v", tc.scope, tc.skipKeys), func(t *testing.T) {
			_, tpl := directExport(t, app, directTestItemsOrders, BuildTemplateV2ExportOptions{ItemScope: tc.scope, SkipKeyItems: tc.skipKeys})
			if got := len(tpl.Sections.Items.Entries); got != tc.entries {
				t.Errorf("%d entries, want %d", got, tc.entries)
			}
			if (tpl.Sections.InventoryLayout != nil) != tc.inventory || (tpl.Sections.StorageLayout != nil) != tc.storage {
				t.Errorf("layouts inventory=%v storage=%v", tpl.Sections.InventoryLayout != nil, tpl.Sections.StorageLayout != nil)
			}
			pot := slices.ContainsFunc(tpl.Sections.Items.Entries, func(e templates.TemplateItemEntryV2) bool { return e.ItemID == directTestCrackedPot })
			if pot != tc.crackedPot {
				t.Errorf("cracked pot exported=%v, want %v", pot, tc.crackedPot)
			}
		})
	}
	if _, err := app.ExportBuildTemplateV2JSONFromCharacter(0, `{"items":true}`, BuildTemplateV2ExportOptions{ItemScope: "chest"}); err == nil {
		t.Error("an unknown item scope must be refused")
	}
}

func TestDirectApply_StatsWithoutLevelKeepTheLevelConsistent(t *testing.T) {
	stat := func(v uint32) *uint32 { return &v }
	level := uint32(33)
	for name, tc := range map[string]struct {
		profile *templates.ProfileSection
		want    uint32
	}{
		"level left out":        {nil, 8*20 - 79},
		"level in the template": {&templates.ProfileSection{Level: &level}, 33},
	} {
		t.Run(name, func(t *testing.T) {
			tpl := templates.BuildTemplate{
				Schema: templates.SchemaKey, Version: 2, CreatedAt: "2026-01-01T00:00:00Z",
				Selection: &templates.TemplateSelection{Stats: &templates.SectionSelection{All: true}},
			}
			tpl.Sections.Stats = &templates.StatsSection{
				Vigor: stat(20), Mind: stat(20), Endurance: stat(20), Strength: stat(20),
				Dexterity: stat(20), Intelligence: stat(20), Faith: stat(20), Arcane: stat(20),
			}
			if tc.profile != nil {
				tpl.Selection.Profile = &templates.SectionSelection{Fields: map[string]bool{"level": true}}
				tpl.Sections.Profile = tc.profile
			}
			raw, _ := json.Marshal(tpl)
			app := directTemplateApp(t)
			if res := directApply(t, app, string(raw), ApplyTemplateV2Options{}); !res.Applied {
				t.Fatalf("not applied: %+v", res.Preview.Errors)
			}
			if got := app.save.Slots[0].Player.Level; got != tc.want {
				t.Errorf("level %d, want %d", got, tc.want)
			}
			if got := app.save.ProfileSummaries[0].Level; got != tc.want {
				t.Errorf("menu level %d, want %d", got, tc.want)
			}
		})
	}
}
