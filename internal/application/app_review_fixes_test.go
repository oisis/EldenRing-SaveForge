package application

import (
	"encoding/binary"
	"sync"
	"testing"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
	"github.com/oisis/EldenRing-SaveForge/backend/db"
	"github.com/oisis/EldenRing-SaveForge/backend/db/data"
	"github.com/oisis/EldenRing-SaveForge/backend/editor"
	"github.com/oisis/EldenRing-SaveForge/backend/templates"
	"github.com/oisis/EldenRing-SaveForge/backend/vm"
)

const (
	testArrowID      = uint32(0x02FAF080)
	testDaggerID     = uint32(0x000F4240)
	testStoneswordID = uint32(0x40001F40)
	testTalismanID   = uint32(0x200003E8)
)

func liveRecords(slot *core.SaveSlot, items []core.InventoryItem, itemID uint32) (handles []uint32, quantity uint32) {
	for _, item := range items {
		if item.GaItemHandle != core.GaHandleEmpty && item.GaItemHandle != core.GaHandleInvalid &&
			slotItemID(slot, item.GaItemHandle) == itemID {
			handles = append(handles, item.GaItemHandle)
			quantity += item.Quantity & 0x7FFFFFFF
		}
	}
	return handles, quantity
}

func mustAdd(t *testing.T, app *App, itemID uint32, inventory, storage int) {
	t.Helper()
	res, err := app.AddItemsToCharacter(0, []uint32{itemID}, 0, 0, 0, 0, inventory, storage)
	if err != nil || res.CapHit != "" {
		t.Fatalf("add 0x%08X: err=%v result=%+v", itemID, err, res)
	}
}

func fillInventory(slot *core.SaveSlot) {
	for i := range slot.Inventory.CommonItems {
		if slot.Inventory.CommonItems[i].GaItemHandle == core.GaHandleEmpty {
			item := core.InventoryItem{GaItemHandle: 0xB0001000 + uint32(i), Quantity: 1, Index: uint32(1000 + 2*i)}
			slot.Inventory.CommonItems[i] = item
			off := slot.MagicOffset + core.InvStartFromMagic + i*core.InvRecordLen
			binary.LittleEndian.PutUint32(slot.Data[off:], item.GaItemHandle)
			binary.LittleEndian.PutUint32(slot.Data[off+4:], item.Quantity)
			binary.LittleEndian.PutUint32(slot.Data[off+8:], item.Index)
		}
	}
}

func TestAddItems_StorageAmmoStackIsToppedUp(t *testing.T) {
	app := gaItemAddApp(t, false)
	slot := &app.save.Slots[0]
	mustAdd(t, app, testArrowID, 0, 300)
	mustAdd(t, app, testArrowID, 0, 5)
	if _, qty := liveRecords(slot, slot.Storage.CommonItems, testArrowID); qty != 305 {
		t.Fatalf("storage arrows = %d, want 305", qty)
	}
}

func TestAddItems_AmmoAboveCapIsNotLowered(t *testing.T) {
	app := gaItemAddApp(t, false)
	slot := &app.save.Slots[0]
	mustAdd(t, app, testArrowID, 0, 300)
	for i := range slot.Storage.CommonItems {
		if slotItemID(slot, slot.Storage.CommonItems[i].GaItemHandle) == testArrowID {
			slot.Storage.CommonItems[i].Quantity = 700
		}
	}
	mustAdd(t, app, testArrowID, 0, 5)
	if _, qty := liveRecords(slot, slot.Storage.CommonItems, testArrowID); qty != 700 {
		t.Fatalf("storage arrows = %d, want the existing 700", qty)
	}
}

func TestAddItemCapsForCycle(t *testing.T) {
	key := db.GetItemData(testStoneswordID)
	for clearCount, want := range map[uint32]uint32{0: 55, 1: 110, 3: 220} {
		if got, _ := addItemCapsForCycle(key, false, clearCount); got != want {
			t.Errorf("NG+%d cap = %d, want %d", clearCount, got, want)
		}
	}
	if key.GameMaxInventoryKnown {
		if got, _ := addItemCapsForCycle(key, true, 3); got != key.GameMaxInventory {
			t.Errorf("game limit must not scale, got %d want %d", got, key.GameMaxInventory)
		}
	}
	if got, _ := addItemCapsForCycle(db.GetItemData(testArrowID), false, 3); got != 99 {
		t.Errorf("non-scaling cap = %d, want 99", got)
	}
}

func TestRemoveItemRecords_RemovesOneTalismanCopy(t *testing.T) {
	app := gaItemAddApp(t, false)
	slot := &app.save.Slots[0]
	mustAdd(t, app, testTalismanID, 1, 0)
	mustAdd(t, app, testTalismanID, 1, 0)
	var row = -1
	var handle uint32
	for i, item := range slot.Inventory.CommonItems {
		if item.GaItemHandle != core.GaHandleEmpty && slotItemID(slot, item.GaItemHandle) == testTalismanID {
			row, handle = i, item.GaItemHandle
			break
		}
	}
	if row < 0 {
		t.Fatal("talisman not added")
	}

	stale := []core.InventoryRecordRef{{Container: "inventory_common", Row: row, Handle: handle + 1}}
	if err := app.RemoveItemRecordsFromCharacter(0, stale); err == nil {
		t.Fatal("stale record reference was accepted")
	}
	if got, _ := liveRecords(slot, slot.Inventory.CommonItems, testTalismanID); len(got) != 2 {
		t.Fatalf("copies after rejected removal = %d, want 2", len(got))
	}

	ref := []core.InventoryRecordRef{{Container: "inventory_common", Row: row, Handle: handle}}
	if err := app.RemoveItemRecordsFromCharacter(0, ref); err != nil {
		t.Fatalf("remove one record: %v", err)
	}
	if got, _ := liveRecords(slot, slot.Inventory.CommonItems, testTalismanID); len(got) != 1 {
		t.Fatalf("copies = %d, want 1", len(got))
	}
}

func TestRemoveItems_CompanionFlagsFollowLastCopy(t *testing.T) {
	app := gameItemAddApp(false)
	withItemEventFlags(app)
	slot := &app.save.Slots[0]
	flags := data.CompanionEventFlagsForItem(data.ItemSpectralSteedWhistle)
	mustAdd(t, app, data.ItemSpectralSteedWhistle, 1, 0)
	handles, _ := liveRecords(slot, slot.Inventory.CommonItems, data.ItemSpectralSteedWhistle)
	slot.Storage.CommonItems = []core.InventoryItem{{GaItemHandle: handles[0], Quantity: 1, Index: 2}}
	storageOff := slot.StorageBoxOffset + core.StorageHeaderSkip
	binary.LittleEndian.PutUint32(slot.Data[storageOff:], handles[0])
	binary.LittleEndian.PutUint32(slot.Data[storageOff+4:], 1)
	// A reopened save has no GaMap entry for goods.
	delete(slot.GaMap, handles[0])

	if err := app.RemoveItemsFromCharacter(0, handles, false, true); err != nil {
		t.Fatalf("remove from storage: %v", err)
	}
	if got := readContainerFlag(slot, flags[0]); got != "true" {
		t.Fatalf("flag cleared while Inventory still holds the item: %q", got)
	}
	if err := app.RemoveItemsFromCharacter(0, handles, true, false); err != nil {
		t.Fatalf("remove last copy: %v", err)
	}
	for _, flagID := range flags {
		if got := readContainerFlag(slot, flagID); got != "false" {
			t.Fatalf("flag %d after removing the last copy = %q", flagID, got)
		}
	}
}

func TestSetCharacterGender_SurvivesSlotReparse(t *testing.T) {
	app := gaItemAddApp(t, false)
	slot := &app.save.Slots[0]
	applyResolvedAppearance(slot, 0x100, resolvedAppearance{BodyType: 1, VoiceType: 2})
	off := slot.MagicOffset
	if gender, voice := slot.Data[off+core.OffGender], slot.Data[off+core.OffVoiceType]; gender != 1 || voice != 2 {
		t.Fatalf("slot.Data gender/voice = %d/%d, want 1/2", gender, voice)
	}
}

func TestResolveEquipmentWrites_OneCopyPerHandSlot(t *testing.T) {
	sec := &templates.EquipmentSection{
		WeaponLeftHand1:  &templates.EquipmentItemRef{BaseItemID: 0x100000},
		WeaponRightHand1: &templates.EquipmentItemRef{BaseItemID: 0x100000},
	}
	items := []editor.EditableItem{
		{BaseItemID: 0x100000, OriginalHandle: 0x80000010, IsWeapon: true},
		{BaseItemID: 0x100000, OriginalHandle: 0x80000011, IsWeapon: true},
	}
	for copies := 1; copies <= 2; copies++ {
		writes, warnings, err := resolveEquipmentWritesFromItems(items[:copies], nil, allTalismansUnlocked, &templates.SectionSelection{All: true}, sec)
		if err != nil {
			t.Fatalf("resolver: %v", err)
		}
		if len(writes) != copies {
			t.Fatalf("%d copies: writes = %+v warnings = %+v", copies, writes, warnings)
		}
		if copies == 2 && writes[0].Handle == writes[1].Handle {
			t.Fatalf("one handle used twice: %+v", writes)
		}
	}
}

func TestSetMapRegionFlags_FullInventory(t *testing.T) {
	const visibleFlag = uint32(62010)
	app := worldFlagsApp(false)
	slot := &app.save.Slots[0]
	fillInventory(slot)

	if err := app.SetMapRegionFlags(0, visibleFlag, true); err == nil {
		t.Fatal("expected an error when the fragment cannot be added")
	}
	if got := readContainerFlag(slot, visibleFlag); got != "false" {
		t.Fatalf("flag after failed unlock = %q, want false", got)
	}
}

func TestSetMapRegionFlags_OwnedFragmentNeedsNoFreeRow(t *testing.T) {
	const visibleFlag = uint32(62010)
	app := worldFlagsApp(false)
	if err := app.SetMapRegionFlags(0, visibleFlag, true); err != nil {
		t.Fatalf("first unlock: %v", err)
	}
	fillInventory(&app.save.Slots[0])
	if err := app.SetMapRegionFlags(0, visibleFlag, true); err != nil {
		t.Fatalf("unlock with the fragment already owned: %v", err)
	}
}

func TestSetWhetbladeUnlocked_StormStompIsNotDuplicated(t *testing.T) {
	app := gaItemAddApp(t, false)
	slot := &app.save.Slots[0]
	count := func() int {
		handles, _ := liveRecords(slot, slot.Inventory.CommonItems, data.StormStompItemID)
		return len(handles)
	}
	for i := 0; i < 2; i++ {
		if _, err := app.SetWhetbladeUnlocked(0, data.WhetstoneKnifeFlag, true); err != nil {
			t.Fatalf("unlock: %v", err)
		}
	}
	if got := count(); got != 1 {
		t.Fatalf("Storm Stomp copies after two unlocks = %d, want 1", got)
	}
	if _, err := app.SetWhetbladeUnlocked(0, data.WhetstoneKnifeFlag, false); err != nil {
		t.Fatalf("lock: %v", err)
	}
	if got := count(); got != 0 {
		t.Fatalf("Storm Stomp copies after lock = %d, want 0", got)
	}
}

func TestSaveCharacter_MemoryStoneFailureRollsBack(t *testing.T) {
	app := gaItemAddApp(t, false)
	slot := &app.save.Slots[0]
	fillInventory(slot)
	charVM, err := vm.MapParsedSlotToVM(slot)
	if err != nil {
		t.Fatalf("MapParsedSlotToVM: %v", err)
	}
	charVM.Vigor = 60
	charVM.MemoryStones = 8
	if err := app.SaveCharacter(0, *charVM); err == nil {
		t.Fatal("expected the memory stone add to fail")
	}
	if slot.Player.Vigor != 0 {
		t.Fatalf("vigor after failed save = %d, want 0", slot.Player.Vigor)
	}
}

func TestGaItemDedupTokens_ConcurrentCharacters(t *testing.T) {
	app := NewApp()
	var wg sync.WaitGroup
	for char := 0; char < 4; char++ {
		wg.Add(1)
		go func(char int) {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				token := app.issueGaItemDedupTokenLocked(char, &core.SaveSlot{}, 1, [2]core.GaItemDuplicateCandidate{})
				app.takeGaItemDedupToken(token)
				app.invalidateGaItemDedupTokensLocked(char)
			}
		}(char)
	}
	wg.Wait()
}

func TestTemplateWeaponQuantity_PatchesEveryCopy(t *testing.T) {
	level := 25
	upgrade := uint8(level)
	var snap editor.InventoryWorkspaceSnapshot
	_, err := executeV2ItemsPlans(&snap, []v2ItemsPlannedAdd{{
		Entry:     templates.TemplateItemEntryV2{ItemID: testDaggerID, Quantity: 3, UpgradeLevel: &upgrade},
		Container: editor.ContainerInventory,
	}}, nil)
	if err != nil {
		t.Fatalf("v2 items: %v", err)
	}
	if _, err := applyTemplateItemsToWorkspace(&snap, []templates.TemplateItem{
		{BaseItemID: testDaggerID, Quantity: 3, Upgrade: level},
	}, editor.ContainerStorage, nil); err != nil {
		t.Fatalf("workspace items: %v", err)
	}
	for _, items := range [][]editor.EditableItem{snap.InventoryItems, snap.StorageItems} {
		if len(items) != 3 {
			t.Fatalf("copies = %d, want 3", len(items))
		}
		for _, item := range items {
			if item.CurrentUpgrade != level {
				t.Fatalf("copy upgrade = +%d, want +%d", item.CurrentUpgrade, level)
			}
		}
	}
}

// Older templates can hold Meteorite Staff +25, a weapon the game never upgrades.
func TestTemplateUnupgradeableWeapon_IsAddedWithWarning(t *testing.T) {
	const meteoriteStaff = uint32(0x01FB5AD0)
	items := []templates.TemplateItem{
		{BaseItemID: meteoriteStaff, Quantity: 1, Upgrade: 25, Container: templates.ContainerStorage},
		{BaseItemID: testDaggerID, Quantity: 1, Upgrade: 25, Container: templates.ContainerStorage, Position: 1},
	}
	var snap editor.InventoryWorkspaceSnapshot
	level := uint8(25)
	res, err := executeV2ItemsPlans(&snap, []v2ItemsPlannedAdd{{
		Entry:     templates.TemplateItemEntryV2{ItemID: meteoriteStaff, Quantity: 1, UpgradeLevel: &level},
		Container: editor.ContainerInventory,
	}}, nil)
	if err != nil {
		t.Fatalf("v2 items: %v", err)
	}
	warnings, err := applyTemplateItemsToWorkspace(&snap, items, editor.ContainerStorage, nil)
	if err != nil {
		t.Fatalf("workspace items: %v", err)
	}
	for name, got := range map[string][]templates.ImportPreviewIssue{"v2": res.warnings, "v1": warnings} {
		if len(got) != 1 || got[0].Code != templates.IssueCodeWeaponUnupgradeable {
			t.Errorf("%s warnings = %+v, want one %s", name, got, templates.IssueCodeWeaponUnupgradeable)
		}
	}
	if len(snap.InventoryItems) != 1 || snap.InventoryItems[0].CurrentUpgrade != 0 {
		t.Errorf("v2 staff = %+v, want one at +0", snap.InventoryItems)
	}
	if len(snap.StorageItems) != 2 || snap.StorageItems[0].CurrentUpgrade != 0 || snap.StorageItems[1].CurrentUpgrade != 25 {
		t.Errorf("v1 items = %+v, want the staff at +0 and the dagger at +25", snap.StorageItems)
	}
}

func TestApplyV2_Spells_DuplicateAndOverCapacityAreSkipped(t *testing.T) {
	const catchFlame, pebble, swiftShard = uint32(0x40001770), uint32(0x40000FA0), uint32(0x40000FA1)
	app := spellsApplyFixture(t) // two Memory Slots
	jsonText := spellsTemplateJSON(t, &templates.SectionSelection{All: true}, &templates.SpellsSection{
		Spell1: &templates.SpellSlotRef{BaseItemID: catchFlame},
		Spell2: &templates.SpellSlotRef{BaseItemID: catchFlame},
		Spell3: &templates.SpellSlotRef{BaseItemID: pebble},
		Spell4: &templates.SpellSlotRef{BaseItemID: swiftShard},
	})
	res, err := app.ApplyBuildTemplateV2ToCharacterJSON(0, jsonText, ApplyTemplateV2Options{})
	if err != nil || !res.Applied {
		t.Fatalf("apply: err=%v errors=%+v", err, res.Preview.Errors)
	}
	if res.SpellSlotsApplied != 2 || len(res.Preview.Warnings) != 2 {
		t.Fatalf("applied = %d warnings = %+v", res.SpellSlotsApplied, res.Preview.Warnings)
	}
	for slotIdx, want := range map[int]uint32{0: 0x1770, 1: core.EquippedSpellEmptySentinel, 2: 0x0FA0, 3: core.EquippedSpellEmptySentinel} {
		if got, _ := readSpellSlotBytes(t, app, slotIdx); got != want {
			t.Errorf("spell slot %d = 0x%X, want 0x%X", slotIdx, got, want)
		}
	}
}

func TestSaveInventoryWorkspaceChanges_RefusesSlotChangedElsewhere(t *testing.T) {
	app := gaItemAddApp(t, false)
	slot := &app.save.Slots[0]
	mustAdd(t, app, testDaggerID, 1, 0)
	snap, err := app.StartInventoryEditSession(0)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	// A stats edit does not touch what a workspace save rewrites.
	slot.Player.Vigor = 40
	slot.SyncPlayerToData()
	for i := 0; i < 2; i++ { // the session's own save keeps it current
		if _, err := app.SaveInventoryWorkspaceChanges(snap.SessionID); err != nil {
			t.Fatalf("save %d: %v", i+1, err)
		}
	}

	mustAdd(t, app, testDaggerID, 1, 0)
	if _, err := app.SaveInventoryWorkspaceChanges(snap.SessionID); err == nil {
		t.Fatal("stale session save was accepted")
	}
	if handles, _ := liveRecords(slot, slot.Inventory.CommonItems, testDaggerID); len(handles) != 2 {
		t.Fatalf("daggers = %d, want both kept", len(handles))
	}
}
