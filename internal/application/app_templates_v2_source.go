package application

import (
	"fmt"
	"maps"
	"slices"
	"sort"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
	"github.com/oisis/EldenRing-SaveForge/backend/db"
	"github.com/oisis/EldenRing-SaveForge/backend/db/data"
	"github.com/oisis/EldenRing-SaveForge/backend/editor"
	"github.com/oisis/EldenRing-SaveForge/backend/templates"
	"github.com/oisis/EldenRing-SaveForge/backend/vm"
)

// Item scopes of a template export.
const (
	templateItemScopeAll       = "all"
	templateItemScopeInventory = "inventory"
	templateItemScopeStorage   = "storage"
	templateItemScopeEquipped  = "equipped"
)

// talismanPouchItemID is the key item whose count is profile.talismanSlots.
const talismanPouchItemID uint32 = 0x40002738

// normalizeTemplateItemScope validates scope and drops the layouts it leaves
// without data: a layout of a container that was not exported would read as
// "this container is empty".
func normalizeTemplateItemScope(scope string, selection *templates.TemplateSelection) (string, error) {
	switch scope {
	case "", templateItemScopeAll:
		return templateItemScopeAll, nil
	case templateItemScopeInventory:
		selection.StorageLayout = nil
	case templateItemScopeStorage:
		selection.InventoryLayout = nil
	case templateItemScopeEquipped:
		selection.InventoryLayout = nil
		selection.StorageLayout = nil
	default:
		return "", fmt.Errorf("unknown item scope %q", scope)
	}
	return scope, nil
}

// buildItemsSourceFromSlot builds the item source of an export from an
// already-detached slot copy. It covers every known item of both containers and
// the Key Items block, in acquisition order. Records with no portable meaning
// (Unarmed, bare armor, unknown IDs, letters) stay out, and so do Memory Stones
// and Talisman Pouches, whose counts travel in the profile section.
func buildItemsSourceFromSlot(slot *core.SaveSlot, charIndex int) (*templates.ItemsLayoutSource, error) {
	snap, err := editor.BuildSnapshot(slot, "", charIndex)
	if err != nil {
		return nil, err
	}
	src := &templates.ItemsLayoutSource{
		InventoryItems: mergeTemplateItems(snap.InventoryItems, snap.UnsupportedInventoryRecords),
		StorageItems:   mergeTemplateItems(snap.StorageItems, snap.UnsupportedStorageRecords),
	}
	for row, item := range slot.Inventory.KeyItems {
		if item.GaItemHandle == core.GaHandleEmpty || item.GaItemHandle == core.GaHandleInvalid {
			continue
		}
		rec := core.ResolveRecord(slot, "inventory_key", row, item.GaItemHandle, item.Quantity, item.Index)
		if it, ok := templateItemFromRecord(rec.ItemID, rec.Category, rec.Name, item.Quantity, item.Index); ok {
			src.KeyItems = append(src.KeyItems, it)
		}
	}
	return src, nil
}

// narrowItemsSource keeps only the items the export options ask for.
func narrowItemsSource(slot *core.SaveSlot, src *templates.ItemsLayoutSource, scope string, skipKeyItems bool) error {
	switch scope {
	case templateItemScopeInventory:
		src.StorageItems = nil
	case templateItemScopeStorage:
		src.InventoryItems, src.KeyItems = nil, nil
	case templateItemScopeEquipped:
		equipped, err := equippedItemFilter(slot, src.InventoryItems)
		if err != nil {
			return err
		}
		drop := func(it editor.EditableItem) bool { return !equipped(it) }
		src.InventoryItems = slices.DeleteFunc(src.InventoryItems, drop)
		src.KeyItems = slices.DeleteFunc(src.KeyItems, drop)
		src.StorageItems = nil
	}
	if skipKeyItems {
		src.InventoryItems = slices.DeleteFunc(src.InventoryItems, isTemplateKeyItem)
		src.StorageItems = slices.DeleteFunc(src.StorageItems, isTemplateKeyItem)
		src.KeyItems = slices.DeleteFunc(src.KeyItems, isTemplateKeyItem)
	}
	return nil
}

// mergeTemplateItems joins the workspace items with the records the Sort Order
// workspace cannot edit and numbers them in acquisition order.
func mergeTemplateItems(editable []editor.EditableItem, raw []editor.RawInventoryRecord) []editor.EditableItem {
	out := make([]editor.EditableItem, 0, len(editable)+len(raw))
	out = append(out, editable...)
	for _, rec := range raw {
		if rec.Reason != editor.ReasonUnsupportedCategory {
			continue
		}
		it, ok := templateItemFromRecord(rec.ItemID, rec.Category, rec.Name, rec.Quantity, rec.AcquisitionIndex)
		if !ok {
			continue
		}
		it.OriginalHandle = rec.Handle
		it.OriginalSlotIndex = rec.SlotIndex
		out = append(out, it)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].AcquisitionIndex < out[j].AcquisitionIndex })
	for i := range out {
		out[i].Position = i
	}
	return out
}

// templateItemFromRecord turns one non-editable record into an exportable item.
// The item ID is kept whole, so a Spirit Ash keeps its upgrade level.
func templateItemFromRecord(itemID uint32, category, name string, quantity, acquisition uint32) (editor.EditableItem, bool) {
	quantity &= 0x7FFFFFFF
	if category == "" || category == "info" || quantity == 0 || isProfileCountedItem(itemID) {
		return editor.EditableItem{}, false
	}
	itemID = db.WondrousPhysickDisplayID(itemID)
	meta, _ := db.GetItemDataFuzzy(itemID)
	return editor.EditableItem{
		ItemID:            itemID,
		BaseItemID:        itemID,
		Name:              name,
		Category:          category,
		SubCategory:       meta.SubCategory,
		Quantity:          quantity,
		AcquisitionIndex:  acquisition,
		OriginalSlotIndex: -1,
	}, true
}

// isProfileCountedItem reports the items whose count is a profile field.
func isProfileCountedItem(itemID uint32) bool {
	return itemID == memoryStonesItemID || itemID == talismanPouchItemID
}

// isTemplateKeyItem reports the items the "leave out key items" option drops.
// Crystal tears stay: they are part of a build.
func isTemplateKeyItem(it editor.EditableItem) bool {
	return it.Category == templates.ItemCategoryKeyItems && it.SubCategory != data.SubcatKeyCrystalTears
}

// equippedItemFilter accepts only what the character has equipped, memorised or
// put in a quick slot, plus the Ashes of War on the equipped weapons.
func equippedItemFilter(slot *core.SaveSlot, inventory []editor.EditableItem) (func(editor.EditableItem) bool, error) {
	raw, err := slot.ReadEquippedState()
	if err != nil {
		return nil, fmt.Errorf("read equipped state: %w", err)
	}
	rows, err := core.EquippedInventoryRows(slot)
	if err != nil {
		return nil, fmt.Errorf("read equipped rows: %w", err)
	}
	ids := make(map[uint32]bool)
	for _, spell := range raw.Spells {
		if spell != core.EquippedSpellEmptySentinel {
			ids[templates.SpellItemIDPrefix|spell] = true
		}
	}
	for _, tear := range raw.Physick {
		if tear != 0 && tear != core.GaHandleInvalid {
			ids[tear] = true
			ids[db.ItemFlaskWondrousPhysickEmpty] = true
		}
	}
	for _, quick := range slices.Concat(raw.QuickItems[:], raw.Pouch[:]) {
		if quick.ItemID != 0 && quick.ItemID != core.GaHandleInvalid {
			ids[db.WondrousPhysickDisplayID(db.HandleToItemID(quick.ItemID))] = true
		}
	}
	handles := make(map[uint32]bool)
	for _, it := range inventory {
		if _, ok := rows[it.OriginalSlotIndex]; ok && it.CurrentAoWStatus == editor.AoWStatusCustom {
			handles[it.CurrentAoWHandle] = true
		}
	}
	return func(it editor.EditableItem) bool {
		if it.OriginalSlotIndex >= 0 {
			if _, ok := rows[it.OriginalSlotIndex]; ok {
				return true
			}
		}
		return ids[it.ItemID] || (it.OriginalHandle != 0 && handles[it.OriginalHandle])
	}, nil
}

// buildQuickSlotsFromSlot reads the Quick Items, the Pouch and the Physick
// mixture. Every slot is listed, so an empty one clears its slot on apply.
func buildQuickSlotsFromSlot(slot *core.SaveSlot) (*templates.QuickSlotsSection, error) {
	raw, err := slot.ReadEquippedState()
	if err != nil {
		return nil, fmt.Errorf("read quick slots: %w", err)
	}
	ref := func(itemID uint32) templates.QuickSlotRef {
		if itemID == 0 || itemID == core.GaHandleInvalid {
			return templates.QuickSlotRef{}
		}
		itemID = db.WondrousPhysickDisplayID(db.HandleToItemID(itemID))
		meta, _ := db.GetItemDataFuzzy(itemID)
		return templates.QuickSlotRef{BaseItemID: itemID, Name: meta.Name}
	}
	out := &templates.QuickSlotsSection{}
	for _, item := range raw.QuickItems {
		out.QuickItems = append(out.QuickItems, ref(item.ItemID))
	}
	for _, item := range raw.Pouch {
		out.Pouch = append(out.Pouch, ref(item.ItemID))
	}
	for _, tear := range raw.Physick {
		if tear == 0 || tear == core.GaHandleInvalid {
			out.Physick = append(out.Physick, templates.QuickSlotRef{})
			continue
		}
		meta, _ := db.GetItemDataFuzzy(tear)
		out.Physick = append(out.Physick, templates.QuickSlotRef{BaseItemID: tear, Name: meta.Name})
	}
	return out, nil
}

// buildChestSyncFromSlot lists the auto-replenish switch of every item the
// character has a saved switch for or holds.
func buildChestSyncFromSlot(slot *core.SaveSlot, charVM *vm.CharacterViewModel) (*templates.ChestSyncSection, error) {
	saved, err := core.AutoReplenishList(slot)
	if err != nil {
		return nil, err
	}
	state, err := core.AutoReplenishState(slot)
	if err != nil {
		return nil, err
	}
	ids := heldItemIDs(charVM)
	for _, entry := range saved {
		ids[entry.ItemID] = true
	}
	out := &templates.ChestSyncSection{}
	for _, itemID := range slices.Sorted(maps.Keys(ids)) {
		enabled, ok := state(itemID)
		if !ok {
			continue
		}
		item := templates.ChestSyncItem{ItemID: itemID, Name: db.GetItemData(itemID).Name}
		if enabled {
			out.Enabled = append(out.Enabled, item)
		} else {
			out.Disabled = append(out.Disabled, item)
		}
	}
	return out, nil
}

// heldItemIDs returns the IDs of everything in the inventory and the chest.
func heldItemIDs(charVM *vm.CharacterViewModel) map[uint32]bool {
	ids := make(map[uint32]bool)
	for _, item := range slices.Concat(charVM.Inventory, charVM.Storage) {
		ids[item.ID] = true
	}
	return ids
}
