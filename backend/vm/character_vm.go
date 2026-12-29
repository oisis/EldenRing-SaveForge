package vm

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"unicode/utf16"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
	"github.com/oisis/EldenRing-SaveForge/backend/db"
	gamedata "github.com/oisis/EldenRing-SaveForge/backend/db/data"
)

// runesCostForLevel returns the minimum total runes a character must have accumulated
// to reach the given level. Uses the official ER per-level cost formula:
// cost(n) = floor(0.02*n^3 + 3.06*n^2 + 105.6*n − 895), clamped to 0 for low levels.
func runesCostForLevel(level uint32) uint32 {
	total := int64(0)
	for n := uint32(2); n <= level; n++ {
		n64 := int64(n)
		cost := (2*n64*n64*n64 + 306*n64*n64 + 10_560*n64 - 89_500) / 100

		// Preserve the established formula's results at the six integer
		// boundaries where floating-point evaluation historically rounded
		// down on the application's supported platforms. Expressing the
		// calculation as integers makes those results architecture-independent.
		switch n {
		case 45, 205, 257, 282, 410, 707:
			cost--
		}
		if cost > 0 {
			total += cost
		}
	}
	if total > int64(math.MaxUint32) {
		return math.MaxUint32
	}
	return uint32(total)
}

// MinimumSoulMemoryForLevel returns the minimum Soul Memory a character at the
// given level must carry: the total runes required to reach that level. It is
// the authoritative backend formula the Apply-with-overrides preflight uses to
// fail-closed reject an explicit Soul Memory override below the minimum. Thin
// exported wrapper over runesCostForLevel so callers outside the package cannot
// re-derive a second, drifting formula.
func MinimumSoulMemoryForLevel(level uint32) uint32 {
	return runesCostForLevel(level)
}

// NormalizeSoulMemory returns the Soul Memory that will actually be persisted
// for a character at the given level: the requested value floored to the
// minimum runes required to reach that level. ApplyVMToParsedSlot and the
// Character diagnostic planner both call this so the planned and persisted
// values cannot drift.
func NormalizeSoulMemory(level, soulMemory uint32) uint32 {
	if minSM := runesCostForLevel(level); soulMemory < minSM {
		return minSM
	}
	return soulMemory
}

// NormalizeTalismanSlots clamps the additional talisman-slot count to the game
// maximum of 3. Single source of truth shared with ApplyVMToParsedSlot.
func NormalizeTalismanSlots(slots uint8) uint8 {
	if slots > 3 {
		return 3
	}
	return slots
}

// NormalizeClearCount clamps the NG+ cycle to the game maximum of 7. Single
// source of truth shared with ApplyVMToParsedSlot.
func NormalizeClearCount(count uint32) uint32 {
	if count > 7 {
		return 7
	}
	return count
}

type ItemViewModel struct {
	Handle                uint32   `json:"handle"`
	ID                    uint32   `json:"id"`
	BaseID                uint32   `json:"baseId"`
	FamilyID              uint32   `json:"familyId"` // ownership/counting family override (Crimson/Cerulean flask +0 base); 0 = none
	Name                  string   `json:"name"`
	Category              string   `json:"category"`    // broad type from handle prefix: "Weapon"/"Armor"/"Talisman"/"Item"/"Ash of War"
	SubCategory           string   `json:"subCategory"` // main game tab: "tools", "key_items", "melee_armaments", ...
	SubGroup              string   `json:"subGroup"`    // sub-grouping within tab: "Sacred Flasks", "Daggers", ...
	Quantity              uint32   `json:"quantity"`
	MaxInventory          uint32   `json:"maxInventory"`
	MaxStorage            uint32   `json:"maxStorage"`
	GameMaxInventory      uint32   `json:"gameMaxInventory"`
	GameMaxStorage        uint32   `json:"gameMaxStorage"`
	GameMaxInventoryKnown bool     `json:"gameMaxInventoryKnown"`
	GameMaxStorageKnown   bool     `json:"gameMaxStorageKnown"`
	RecordMode            string   `json:"recordMode"`
	MaxUpgrade            uint32   `json:"maxUpgrade"`
	CurrentUpgrade        uint32   `json:"currentUpgrade"`
	IconPath              string   `json:"iconPath"`
	Flags                 []string `json:"flags"`
	ReadOnly              bool     `json:"readOnly"`
	AoWID                 uint32   `json:"aowId"`            // item ID of the AoW gem attached to this weapon (0 = none / not a weapon)
	CanMountAoW           bool     `json:"canMountAoW"`      // true iff gemMountType==2 (standard infusable weapon)
	WepType               uint16   `json:"wepType"`          // weapon category integer from EquipParamWeapon (0 for non-weapons)
	AoWCompatBitmask      uint64   `json:"aowCompatBitmask"` // 36-bit canMountWep bitmask (non-zero for AoWs only)
	IsEquippedAoW         bool     `json:"isEquippedAoW"`
	EquippedByWeapon      uint32   `json:"equippedByWeaponHandle"`
	EquippedByWeaponName  string   `json:"equippedByWeaponName"`
	AoWHandleShared       bool     `json:"aowHandleShared"`
	// ChestSync is the auto-replenish switch: whether the game refills the carried
	// stack from the chest. Missing for items the game never refills.
	ChestSync *bool `json:"chestSync,omitempty"`
	// Container ("inventory_common", "inventory_key" or "storage_common") and
	// Row, the physical record row inside it, identify one record among several
	// sharing a handle. "" and -1 when the item has no record of its own.
	Container string `json:"container"`
	Row       int    `json:"row"`
}

// AoWAvailabilityEntry aggregates per-itemID availability for a single Ash of War.
// Returned by App.GetAoWAvailability; one entry per distinct AoW itemID present in the slot.
// AoW items absent from the slot have no entry — the frontend treats absence as IsMissing.
type AoWAvailabilityEntry struct {
	ItemID                  uint32   `json:"itemId"`
	TotalCopies             int      `json:"totalCopies"`
	AvailableCopies         int      `json:"availableCopies"`
	UsedCopies              int      `json:"usedCopies"`
	UsedByWeaponHandles     []uint32 `json:"usedByWeaponHandles"`
	IsMissing               bool     `json:"isMissing"`
	HasSharedHandleConflict bool     `json:"hasSharedHandleConflict"`
}

type CharacterViewModel struct {
	Name                 string                `json:"name"`
	Level                uint32                `json:"level"`
	Souls                uint32                `json:"souls"`
	Class                uint8                 `json:"class"`
	ClassName            string                `json:"className"`
	Vigor                uint32                `json:"vigor"`
	Mind                 uint32                `json:"mind"`
	Endurance            uint32                `json:"endurance"`
	Strength             uint32                `json:"strength"`
	Dexterity            uint32                `json:"dexterity"`
	Intelligence         uint32                `json:"intelligence"`
	Faith                uint32                `json:"faith"`
	Arcane               uint32                `json:"arcane"`
	TalismanSlots        uint8                 `json:"talismanSlots"`
	ClearCount           uint32                `json:"clearCount"`
	ScadutreeBlessing    uint8                 `json:"scadutreeBlessing"`
	ShadowRealmBlessing  uint8                 `json:"shadowRealmBlessing"`
	MemoryStones         uint32                `json:"memoryStones"`
	Gender               uint8                 `json:"gender"`
	SoulMemory           uint32                `json:"soulMemory"`
	Inventory            []ItemViewModel       `json:"inventory"`
	Storage              []ItemViewModel       `json:"storage"`
	AttachedItems        []ItemViewModel       `json:"attachedItems"`
	Warnings             []string              `json:"warnings"`
	StatValidation       *StatValidationResult `json:"statValidation,omitempty"`
	EventFlagsAvailable  bool                  `json:"eventFlagsAvailable"`
	ClassBaseStats       map[string]uint32     `json:"classBaseStats"`
	UseTechnicalItemCaps bool                  `json:"useTechnicalItemCaps"`
}

// NormalizeItemQuantity returns the physical quantity ApplyVMToParsedSlot
// persists for a submitted item in the given section: the requested Quantity
// clamped to the item's per-section max (MaxStorage for Storage, MaxInventory
// otherwise), and only when that limit is non-zero. Single source of truth
// shared by updateItemsAndSync and the Character diagnostic quantity planner so
// a planned quantity can never drift from what the writer stores.
func NormalizeItemQuantity(item ItemViewModel, isStorage bool) uint32 {
	return NormalizeItemQuantityForMode(item, isStorage, false)
}

// NormalizeItemQuantityForMode applies either conservative authored caps or,
// for Expanded Limits / Chaos callers, regulation-derived technical caps when
// they are known. Unknown technical limits always fall back to the authored
// cap. The established zero-limit write contract remains "do not clamp", so a
// character-wide save never deletes a pre-existing anomalous row merely
// because its container is unavailable in regulation data.
func NormalizeItemQuantityForMode(item ItemViewModel, isStorage, useTechnicalCaps bool) uint32 {
	qty := item.Quantity
	limit := item.MaxInventory
	if isStorage {
		limit = item.MaxStorage
	}
	if useTechnicalCaps {
		if isStorage && item.GameMaxStorageKnown {
			limit = item.GameMaxStorage
		} else if !isStorage && item.GameMaxInventoryKnown {
			limit = item.GameMaxInventory
		}
	}
	if limit > 0 && qty > limit {
		qty = limit
	}
	return qty
}

// PlannedItemQuantity returns the quantity the writer leaves in a record that
// currently holds currentRaw. A quantity the user did not change stays as it is
// (spec/34: load/save never clamps existing values); only an edit is clamped.
func PlannedItemQuantity(item ItemViewModel, currentRaw uint32, isStorage, useTechnicalCaps bool) uint32 {
	if item.Quantity == currentRaw&0x7FFFFFFF || (item.Quantity == 1 && isSingleInstanceItem(item)) {
		return currentRaw
	}
	return NormalizeItemQuantityForMode(item, isStorage, useTechnicalCaps)
}

// isSingleInstanceItem reports records the view always shows as quantity 1,
// whatever they store. Arrows and bolts have weapon handles but do stack.
func isSingleInstanceItem(item ItemViewModel) bool {
	switch db.GetItemCategoryFromHandle(item.Handle) {
	case "Weapon", "Armor", "Talisman", "Ash of War":
		itemData, _ := db.GetItemDataFuzzy(item.ID)
		return itemData.Category != "arrows_and_bolts"
	}
	return false
}

func MapParsedSlotToVM(slot *core.SaveSlot) (*CharacterViewModel, error) {
	data := slot.Player
	vm := &CharacterViewModel{
		Level:               data.Level,
		Souls:               data.Souls,
		SoulMemory:          data.SoulMemory,
		Class:               data.Class,
		Vigor:               data.Vigor,
		Mind:                data.Mind,
		Endurance:           data.Endurance,
		Strength:            data.Strength,
		Dexterity:           data.Dexterity,
		Intelligence:        data.Intelligence,
		Faith:               data.Faith,
		Arcane:              data.Arcane,
		TalismanSlots:       data.TalismanSlots,
		ClearCount:          data.ClearCount,
		ScadutreeBlessing:   data.ScadutreeBlessing,
		ShadowRealmBlessing: data.ShadowRealmBlessing,
		Gender:              data.Gender,
		Inventory:           []ItemViewModel{},
		Storage:             []ItemViewModel{},
		AttachedItems:       []ItemViewModel{},
	}

	vm.Name = core.UTF16ToString(data.CharacterName[:])
	vm.Warnings = slot.Warnings
	vm.EventFlagsAvailable = slot.EventFlagsOffset > 0

	// Set class name and base stats
	cs := db.GetClassStats(data.Class)
	if cs != nil {
		vm.ClassName = cs.Name
		vm.ClassBaseStats = map[string]uint32{
			"vigor":        cs.Vigor,
			"mind":         cs.Mind,
			"endurance":    cs.Endurance,
			"strength":     cs.Strength,
			"dexterity":    cs.Dexterity,
			"intelligence": cs.Intelligence,
			"faith":        cs.Faith,
			"arcane":       cs.Arcane,
		}
	} else {
		vm.ClassName = fmt.Sprintf("Unknown (%d)", data.Class)
		vm.ClassBaseStats = map[string]uint32{}
	}

	// Run stat consistency validation
	validation := vm.ValidateStatsConsistency(data.Class)
	vm.StatValidation = &validation

	// Build handle→GaItemFull index to resolve per-weapon AoW handles.
	gaItemsByHandle := make(map[uint32]core.GaItemFull, len(slot.GaItems))
	for _, gi := range slot.GaItems {
		if !gi.IsEmpty() {
			gaItemsByHandle[gi.Handle] = gi
		}
	}
	aowCopiesByHandle := make(map[uint32]core.AoWCopyRaw)
	aowCopies := core.ScanAoWAvailability(slot)
	for _, copy := range aowCopies {
		aowCopiesByHandle[copy.Handle] = copy
	}

	// Map Inventory
	vm.Inventory = mapItems(slot.Inventory, "inventory_common", nil, slot.GaMap, gaItemsByHandle, aowCopiesByHandle)

	// Map Storage
	vm.Storage = mapItems(slot.Storage, "storage_common", core.StorageRecordRows(slot), slot.GaMap, gaItemsByHandle, aowCopiesByHandle)

	// A list that cannot be read leaves the switches out; everything else still loads.
	if chestSync, err := core.AutoReplenishState(slot); err == nil {
		for _, items := range [][]ItemViewModel{vm.Inventory, vm.Storage} {
			for i := range items {
				if enabled, ok := chestSync(items[i].ID); ok {
					items[i].ChestSync = &enabled
				}
			}
		}
	}

	// An attached Ash of War can exist only as a GaItem referenced by its weapon,
	// without a standalone InventoryItem record. Keep those copies in a distinct
	// attached-items collection: the weapon's Inventory/Storage location is not
	// evidence that the AoW itself has a record in the same container.
	seenAoWHandles := make(map[uint32]struct{})
	weaponNames := make(map[uint32]string)
	for _, item := range vm.Inventory {
		if item.Category == "Ash of War" {
			seenAoWHandles[item.Handle] = struct{}{}
		}
		if item.Category == "Weapon" {
			weaponNames[item.Handle] = item.Name
		}
	}
	for _, item := range vm.Storage {
		if item.Category == "Ash of War" {
			seenAoWHandles[item.Handle] = struct{}{}
		}
		if item.Category == "Weapon" {
			weaponNames[item.Handle] = item.Name
		}
	}
	for i := range vm.Inventory {
		if vm.Inventory[i].IsEquippedAoW {
			vm.Inventory[i].EquippedByWeaponName = weaponNames[vm.Inventory[i].EquippedByWeapon]
		}
	}
	for i := range vm.Storage {
		if vm.Storage[i].IsEquippedAoW {
			vm.Storage[i].EquippedByWeaponName = weaponNames[vm.Storage[i].EquippedByWeapon]
		}
	}
	for _, copy := range aowCopies {
		if copy.UsedByWeaponHandle == 0 {
			continue
		}
		if _, exists := seenAoWHandles[copy.Handle]; exists {
			continue
		}
		weaponName, ownerExists := weaponNames[copy.UsedByWeaponHandle]
		if !ownerExists {
			continue
		}
		item, ok := equippedAoWView(copy, weaponName)
		if !ok {
			continue
		}
		vm.AttachedItems = append(vm.AttachedItems, item)
	}

	// Populate MemoryStones — addToInventory writes to CommonItems; stones obtained
	// in-game may reside in KeyItems. Scan both to handle either case.
	for _, item := range slot.Inventory.CommonItems {
		if item.GaItemHandle == 0xB000272E {
			vm.MemoryStones = item.Quantity & 0x7FFFFFFF
			break
		}
	}
	if vm.MemoryStones == 0 {
		for _, item := range slot.Inventory.KeyItems {
			if item.GaItemHandle == 0xB000272E {
				vm.MemoryStones = item.Quantity & 0x7FFFFFFF
				break
			}
		}
	}

	return vm, nil
}

func equippedAoWView(copy core.AoWCopyRaw, weaponName string) (ItemViewModel, bool) {
	itemData, baseID := db.GetItemDataFuzzy(copy.ItemID)
	if itemData.Name == "" {
		return ItemViewModel{}, false
	}
	return ItemViewModel{
		Handle:                copy.Handle,
		ID:                    copy.ItemID,
		BaseID:                baseID,
		Name:                  itemData.Name,
		Category:              "Ash of War",
		SubCategory:           db.GetItemSubCategory(copy.ItemID, itemData, "Ash of War"),
		SubGroup:              itemData.SubCategory,
		Quantity:              1,
		MaxInventory:          itemData.MaxInventory,
		MaxStorage:            itemData.MaxStorage,
		GameMaxInventory:      itemData.GameMaxInventory,
		GameMaxStorage:        itemData.GameMaxStorage,
		GameMaxInventoryKnown: itemData.GameMaxInventoryKnown,
		GameMaxStorageKnown:   itemData.GameMaxStorageKnown,
		RecordMode:            db.ItemRecordMode(copy.ItemID, itemData.Category),
		MaxUpgrade:            itemData.MaxUpgrade,
		IconPath:              itemData.IconPath,
		Flags:                 itemData.Flags,
		ReadOnly:              true,
		AoWCompatBitmask:      itemData.AoWCompatBitmask,
		IsEquippedAoW:         true,
		Row:                   -1,
		EquippedByWeapon:      copy.UsedByWeaponHandle,
		EquippedByWeaponName:  weaponName,
		AoWHandleShared:       copy.HasSharedHandleConflict,
	}, true
}

// commonRows maps CommonItems entries to physical rows; nil means entry index
// is the row (Inventory). KeyItems are always indexed by row.
func mapItems(data core.EquipInventoryData, commonContainer string, commonRows []int, gaMap map[uint32]uint32, gaItemsByHandle map[uint32]core.GaItemFull, aowCopiesByHandle map[uint32]core.AoWCopyRaw) []ItemViewModel {
	items := []ItemViewModel{}
	seenPhysick := false

	processItem := func(item core.InventoryItem, container string, row int) {
		if item.GaItemHandle == 0 || item.GaItemHandle == 0xFFFFFFFF {
			return
		}

		category := db.GetItemCategoryFromHandle(item.GaItemHandle)
		var itemID uint32
		var ok bool

		if category == "Weapon" || category == "Armor" || category == "Ash of War" {
			// For Weapons, Armor, and AoW, we MUST use the GaMap to find the real ItemID.
			itemID, ok = gaMap[item.GaItemHandle]
		} else if category != "Unknown" {
			// For Talisman (0xA0) and Goods (0xB0) the canonical handle is
			// `(itemID & 0x0FFFFFFF) | prefix` — HandleToItemID works for
			// those. However the Inventory ↔ Storage transfer can allocate a
			// rehandled instance with a counter-encoded handle (NOT
			// itemID-encoded); for those records HandleToItemID returns
			// garbage. Always prefer GaMap (transfer registers the real
			// itemID there); fall back to HandleToItemID only when the
			// handle is not present in GaMap, which is the typical case for
			// game-loaded handle-encoded records that lack a GaItem entry.
			if id, mapped := gaMap[item.GaItemHandle]; mapped && id != 0 {
				itemID = id
				ok = true
			} else {
				itemID = db.HandleToItemID(item.GaItemHandle)
				ok = true
			}
		}

		if ok {
			// Filter Unarmed and Empty
			if itemID == 0 || itemID == 110000 {
				return
			}

			displayID := db.WondrousPhysickDisplayID(itemID)
			if db.IsWondrousPhysick(itemID) {
				if seenPhysick {
					return
				}
				seenPhysick = true
			}
			itemData, baseID := db.GetItemDataFuzzy(displayID)
			name := itemData.Name

			// Crimson/Cerulean flask upgrade levels are separate DB rows, but the
			// picker only exposes the +0 row. Expose the family base so the DB tab
			// counts every level under it, without altering the exact ID/name shown
			// in the inventory view. 0 for everything else (no override).
			familyID, _ := db.FlaskFamilyBaseID(displayID)

			// Strict filtering: skip items that are not in our database (Unknown)
			// to avoid garbage data from misaligned offsets.
			if name == "" {
				return
			}

			var currentUpgrade uint32
			if baseID != itemID && itemID > baseID {
				diff := itemID - baseID
				// Strip infusion offset (multiples of 100: Heavy=100, Keen=200, ..., Occult=1200)
				// to get the actual upgrade level (0-25)
				currentUpgrade = diff % 100
			}

			displayQuantity := item.Quantity
			// For non-stackable items, force quantity to 1.
			// Exception: arrows/bolts have weapon-like handles (0x82...) but are stackable.
			isArrow := itemData.Category == "arrows_and_bolts"
			if (category == "Weapon" || category == "Armor" || category == "Talisman" || category == "Ash of War") && !isArrow {
				displayQuantity = 1
			} else {
				// For stackable items, mask the high bit which is often used by the engine
				displayQuantity = item.Quantity & 0x7FFFFFFF
			}

			// Resolve the AoW gem attached to this weapon instance.
			// Two sentinels denote "no custom AoW": the vanilla 0x00000000
			// and the legacy SaveForge 0xFFFFFFFF (see core.IsNoCustomAoWHandle).
			var aowID uint32
			if category == "Weapon" {
				if gi, ok2 := gaItemsByHandle[item.GaItemHandle]; ok2 && !core.IsNoCustomAoWHandle(gi.AoWGaItemHandle) {
					if aowItemID, ok3 := gaMap[gi.AoWGaItemHandle]; ok3 && aowItemID != 0 {
						aowID = aowItemID
					}
				}
			}
			aowCopy, isAoWCopy := aowCopiesByHandle[item.GaItemHandle]
			isEquippedAoW := isAoWCopy && aowCopy.UsedByWeaponHandle != 0
			readOnly := gamedata.IsCookbookItemID(itemID) ||
				gamedata.IsWhetbladeItemID(itemID) ||
				gamedata.IsBellBearingItemID(itemID) ||
				slices.Contains(itemData.Flags, "no_database") ||
				isEquippedAoW

			items = append(items, ItemViewModel{
				Handle:                item.GaItemHandle,
				ID:                    displayID,
				BaseID:                baseID,
				FamilyID:              familyID,
				Name:                  name,
				Category:              category,
				SubCategory:           db.GetItemSubCategory(displayID, itemData, category),
				SubGroup:              itemData.SubCategory,
				Quantity:              displayQuantity,
				MaxInventory:          itemData.MaxInventory,
				MaxStorage:            itemData.MaxStorage,
				GameMaxInventory:      itemData.GameMaxInventory,
				GameMaxStorage:        itemData.GameMaxStorage,
				GameMaxInventoryKnown: itemData.GameMaxInventoryKnown,
				GameMaxStorageKnown:   itemData.GameMaxStorageKnown,
				RecordMode:            db.ItemRecordMode(displayID, itemData.Category),
				MaxUpgrade:            itemData.MaxUpgrade,
				CurrentUpgrade:        currentUpgrade,
				IconPath:              itemData.IconPath,
				Flags:                 itemData.Flags,
				ReadOnly:              readOnly,
				AoWID:                 aowID,
				CanMountAoW:           itemData.GemMountType == 2,
				WepType:               itemData.WepType,
				AoWCompatBitmask:      itemData.AoWCompatBitmask,
				IsEquippedAoW:         isEquippedAoW,
				EquippedByWeapon:      aowCopy.UsedByWeaponHandle,
				AoWHandleShared:       aowCopy.HasSharedHandleConflict,
				Container:             container,
				Row:                   row,
			})
		}
	}

	// Common Items
	for i, item := range data.CommonItems {
		row := i
		if commonRows != nil {
			row = commonRows[i]
		}
		processItem(item, commonContainer, row)
	}

	// Key Items
	for i, item := range data.KeyItems {
		processItem(item, "inventory_key", i)
	}

	return items
}

// characterNameLen is the fixed CharacterName buffer size, in UTF-16 code units.
const characterNameLen = 16

// NormalizeCharacterName encodes name as UTF-16 then truncates/pads it to the
// fixed CharacterName buffer the save format uses. It is the single source of
// truth for how a character name is persisted, shared by ApplyVMToParsedSlot and
// diagnostics so a logged "final name" cannot drift from what is written.
func NormalizeCharacterName(name string) [characterNameLen]uint16 {
	var buf [characterNameLen]uint16
	u16 := utf16.Encode([]rune(name))
	for i := 0; i < characterNameLen && i < len(u16); i++ {
		buf[i] = u16[i]
	}
	return buf
}

func ApplyVMToParsedSlot(vm *CharacterViewModel, slot *core.SaveSlot) error {
	data := &slot.Player
	data.Level = vm.Level
	data.Class = vm.Class
	data.Souls = vm.Souls
	data.SoulMemory = NormalizeSoulMemory(data.Level, vm.SoulMemory)
	vm.SoulMemory = data.SoulMemory
	data.Vigor = vm.Vigor
	data.Mind = vm.Mind
	data.Endurance = vm.Endurance
	data.Strength = vm.Strength
	data.Dexterity = vm.Dexterity
	data.Intelligence = vm.Intelligence
	data.Faith = vm.Faith
	data.Arcane = vm.Arcane
	vm.TalismanSlots = NormalizeTalismanSlots(vm.TalismanSlots)
	data.TalismanSlots = vm.TalismanSlots
	vm.ClearCount = NormalizeClearCount(vm.ClearCount)
	data.ClearCount = vm.ClearCount
	data.ScadutreeBlessing = vm.ScadutreeBlessing
	data.ShadowRealmBlessing = vm.ShadowRealmBlessing

	data.CharacterName = NormalizeCharacterName(vm.Name)

	// Update Inventory (with write-back to slot.Data)
	if err := updateItemsAndSync(vm.Inventory, &slot.Inventory, slot, false, vm.UseTechnicalItemCaps); err != nil {
		return fmt.Errorf("inventory sync failed: %w", err)
	}

	// Update Storage (with write-back to slot.Data)
	if err := updateItemsAndSync(vm.Storage, &slot.Storage, slot, true, vm.UseTechnicalItemCaps); err != nil {
		return fmt.Errorf("storage sync failed: %w", err)
	}

	return nil
}

// updateItemsAndSync writes quantity changes from VM items back to slot.Data.
// Records whose quantity the user did not change are not touched.
// It operates on a snapshot of slot.Data: if any write fails, the original is preserved (rollback).
// Uses SlotAccessor for bounds-checked writes instead of raw binary.LittleEndian.
func updateItemsAndSync(vmItems []ItemViewModel, data *core.EquipInventoryData, slot *core.SaveSlot, isStorage, useTechnicalCaps bool) error {
	vmMap := make(map[uint32]ItemViewModel)
	for _, item := range vmItems {
		vmMap[item.Handle] = item
	}

	var commonStart int
	if isStorage {
		commonStart = slot.StorageBoxOffset + 4
	} else {
		commonStart = slot.MagicOffset + 505
	}

	// Phase 1: pre-validate all write offsets before modifying anything.
	sa := core.NewSlotAccessor(slot.Data)
	commonOffs := make(map[int]int, len(data.CommonItems)) // entry index → quantity offset
	for i := range data.CommonItems {
		handle := data.CommonItems[i].GaItemHandle
		if handle == 0 || handle == 0xFFFFFFFF {
			continue
		}
		vmItem, ok := vmMap[handle]
		if !ok || PlannedItemQuantity(vmItem, data.CommonItems[i].Quantity, isStorage, useTechnicalCaps) == data.CommonItems[i].Quantity {
			continue
		}
		off := commonStart + i*12 + 4
		if isStorage {
			var err error
			if off, err = storageQuantityOffset(slot, commonStart, i, handle); err != nil {
				return err
			}
		}
		if err := sa.CheckBounds(off, 4, "common item qty"); err != nil {
			return err
		}
		commonOffs[i] = off
	}
	if !isStorage {
		// key_count header sits between the common and key sections (structures.go
		// Read skips 4 bytes here); omitting it wrote qty onto the row's handle
		// field and made Key Items vanish on reload (issue 10).
		keyStart := commonStart + core.CommonItemCount*core.InvRecordLen + core.InvKeyCountHeader
		for i := range data.KeyItems {
			handle := data.KeyItems[i].GaItemHandle
			if handle == 0 || handle == 0xFFFFFFFF {
				continue
			}
			if _, ok := vmMap[handle]; ok {
				off := keyStart + i*12 + 4
				if err := sa.CheckBounds(off, 4, "key item qty"); err != nil {
					return err
				}
			}
		}
	}

	// Phase 2: snapshot slot.Data, apply writes to the copy.
	snapshot := make([]byte, len(slot.Data))
	copy(snapshot, slot.Data)
	ssa := core.NewSlotAccessor(snapshot)
	type grownStack struct {
		item *core.InventoryItem
		off  int
	}
	var grown []grownStack // the game re-indexes a stack whose quantity rises

	for i := range data.CommonItems {
		off, ok := commonOffs[i]
		if !ok {
			continue
		}
		vmItem := vmMap[data.CommonItems[i].GaItemHandle]
		qty := PlannedItemQuantity(vmItem, data.CommonItems[i].Quantity, isStorage, useTechnicalCaps)
		if qty > data.CommonItems[i].Quantity {
			grown = append(grown, grownStack{&data.CommonItems[i], off - 4})
		}
		data.CommonItems[i].Quantity = qty
		if err := ssa.WriteU32(off, qty); err != nil {
			return fmt.Errorf("common item %d write failed: %w", i, err)
		}
	}

	if !isStorage {
		keyStart := commonStart + core.CommonItemCount*core.InvRecordLen + core.InvKeyCountHeader
		for i := range data.KeyItems {
			handle := data.KeyItems[i].GaItemHandle
			if handle == 0 || handle == 0xFFFFFFFF {
				continue
			}
			if vmItem, ok := vmMap[handle]; ok {
				// Key Items live only in Inventory, so they always clamp to the
				// Inventory limit.
				qty := PlannedItemQuantity(vmItem, data.KeyItems[i].Quantity, false, useTechnicalCaps)
				if qty == data.KeyItems[i].Quantity {
					continue
				}
				off := keyStart + i*12 + 4
				if qty > data.KeyItems[i].Quantity {
					grown = append(grown, grownStack{&data.KeyItems[i], off - 4})
				}
				data.KeyItems[i].Quantity = qty
				if err := ssa.WriteU32(off, qty); err != nil {
					return fmt.Errorf("key item %d write failed: %w", i, err)
				}
			}
		}
	}

	// Phase 3: all writes succeeded — commit snapshot to slot.Data.
	copy(slot.Data, snapshot)
	for _, g := range grown {
		if err := core.RefreshGrownStack(slot, isStorage, g.item, g.off); err != nil {
			return err
		}
	}
	return nil
}

// storageQuantityOffset locates the quantity field of a storage record.
// Storage.CommonItems is compacted, so entry i is not physical row i. A record
// absent from slot.Data is accepted only when row i is empty.
func storageQuantityOffset(slot *core.SaveSlot, commonStart, i int, handle uint32) (int, error) {
	off, err := core.StorageRecordOffset(slot, handle)
	if err == nil {
		return off + 4, nil
	}
	row := commonStart + i*core.InvRecordLen
	if row+core.InvRecordLen <= len(slot.Data) && binary.LittleEndian.Uint32(slot.Data[row:]) == core.GaHandleEmpty {
		return row + 4, nil
	}
	return 0, err
}

func MapSlotToVM(slotData []byte) (*CharacterViewModel, error) {
	r := core.NewReader(slotData)
	slot := &core.SaveSlot{}
	if err := slot.Read(r, "PC"); err != nil {
		return nil, err
	}
	return MapParsedSlotToVM(slot)
}

func ApplyVMToSlot(vm *CharacterViewModel, slotData []byte) error {
	r := core.NewReader(slotData)
	slot := &core.SaveSlot{}
	if err := slot.Read(r, "PC"); err != nil {
		return err
	}
	if err := ApplyVMToParsedSlot(vm, slot); err != nil {
		return err
	}
	updated := slot.Write("PC")
	copy(slotData, updated)
	return nil
}
