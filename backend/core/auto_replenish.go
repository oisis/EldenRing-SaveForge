package core

import (
	"encoding/binary"
	"fmt"
	"slices"

	"github.com/oisis/EldenRing-SaveForge/backend/db"
)

const autoReplenishEntrySize = 8

// AutoReplenishEntry is one saved auto-replenish switch: whether the game refills
// the carried stack of an item from the chest.
type AutoReplenishEntry struct {
	ItemID  uint32
	Enabled bool
}

// AutoReplenishList returns the saved switches in file order. The game adds an
// entry when the character first gets an item, so an owned item can be missing;
// AutoReplenishState fills in the default for those.
func AutoReplenishList(slot *SaveSlot) ([]AutoReplenishEntry, error) {
	start, count, err := autoReplenishBounds(slot)
	if err != nil {
		return nil, err
	}
	entries := make([]AutoReplenishEntry, count)
	for i := range entries {
		at := start + i*autoReplenishEntrySize
		entries[i] = AutoReplenishEntry{
			ItemID:  binary.LittleEndian.Uint32(slot.Data[at:]),
			Enabled: binary.LittleEndian.Uint32(slot.Data[at+4:]) != 0,
		}
	}
	return entries, nil
}

// AutoReplenishState returns a lookup of the switch of any item. ok is false for
// an item the game never refills.
func AutoReplenishState(slot *SaveSlot) (func(itemID uint32) (enabled, ok bool), error) {
	entries, err := AutoReplenishList(slot)
	if err != nil {
		return nil, err
	}
	saved := make(map[uint32]bool, len(entries))
	for _, entry := range entries {
		saved[entry.ItemID] = entry.Enabled
	}
	return func(itemID uint32) (bool, bool) {
		byDefault, ok := db.AutoReplenishDefault(itemID)
		if enabled, listed := saved[itemID]; ok && listed {
			return enabled, true
		}
		return byDefault, ok
	}, nil
}

// SetAutoReplenish saves the switch of every given item and adds the missing
// entries at their place in the ID order. The list sits in the middle of the
// slot, so a longer list moves every later section into the free space at the
// end. On error the slot is unchanged.
func SetAutoReplenish(slot *SaveSlot, enabled map[uint32]bool) error {
	for itemID := range enabled {
		if _, ok := db.AutoReplenishDefault(itemID); !ok {
			return fmt.Errorf("SetAutoReplenish: item 0x%08X cannot be refilled from the chest", itemID)
		}
	}
	entries, err := AutoReplenishList(slot)
	if err != nil {
		return err
	}
	start, _, _ := autoReplenishBounds(slot)

	missing := make(map[uint32]bool, len(enabled))
	for itemID := range enabled {
		missing[itemID] = true
	}
	for _, entry := range entries {
		delete(missing, entry.ItemID)
	}
	var before *SaveSlot
	if len(missing) > 0 {
		before = CloneSlot(slot)
		if err := growAutoReplenishList(slot, start+len(entries)*autoReplenishEntrySize, len(missing)*autoReplenishEntrySize); err != nil {
			return err
		}
	}

	for i, entry := range entries {
		if value, ok := enabled[entry.ItemID]; ok {
			entries[i].Enabled = value
		}
	}
	for itemID := range missing {
		at := slices.IndexFunc(entries, func(e AutoReplenishEntry) bool { return e.ItemID > itemID })
		if at < 0 {
			at = len(entries)
		}
		entries = slices.Insert(entries, at, AutoReplenishEntry{ItemID: itemID, Enabled: enabled[itemID]})
	}
	binary.LittleEndian.PutUint32(slot.Data[start-4:], uint32(len(entries)))
	for i, entry := range entries {
		value := uint32(0)
		if entry.Enabled {
			value = 1
		}
		at := start + i*autoReplenishEntrySize
		binary.LittleEndian.PutUint32(slot.Data[at:], entry.ItemID)
		binary.LittleEndian.PutUint32(slot.Data[at+4:], value)
	}

	if len(missing) == 0 {
		return nil
	}
	err = slot.calculateDynamicOffsets()
	if err == nil {
		err = slot.buildSectionMap()
	}
	if err != nil {
		*slot = *before
		return fmt.Errorf("SetAutoReplenish: refresh offsets: %w", err)
	}
	return nil
}

// growAutoReplenishList opens a gap of size bytes at listEnd. The space comes
// from the unused bytes between the last section and the DLC block, which stays
// where it is together with the player data hash.
func growAutoReplenishList(slot *SaveSlot, listEnd, size int) error {
	// Other writers can leave the cached offsets and the section map stale.
	fresh := CloneSlot(slot)
	if err := fresh.calculateDynamicOffsets(); err != nil {
		return fmt.Errorf("SetAutoReplenish: refresh offsets: %w", err)
	}
	if err := fresh.buildSectionMap(); err != nil {
		return fmt.Errorf("SetAutoReplenish: refresh section map: %w", err)
	}
	sections, err := readPostRegionSections(fresh)
	if err != nil {
		return fmt.Errorf("SetAutoReplenish: %w", err)
	}
	if sections.TailStart+size > DlcSectionOffset {
		return fmt.Errorf("SetAutoReplenish: the character has no free space for %d more entries", size/autoReplenishEntrySize)
	}
	copy(slot.Data[listEnd+size:DlcSectionOffset], slot.Data[listEnd:DlcSectionOffset-size])
	if slot.Storage.nextEquipIndexOff > 0 {
		slot.Storage.nextEquipIndexOff += size
	}
	if slot.Storage.nextAcqSortIdOff > 0 {
		slot.Storage.nextAcqSortIdOff += size
	}
	return nil
}

// autoReplenishBounds returns the offset of the first entry and the entry count.
func autoReplenishBounds(slot *SaveSlot) (start, count int, err error) {
	if slot == nil || slot.Version == 0 || slot.EquippedSpellsOffset <= 0 {
		return 0, 0, fmt.Errorf("auto-replenish list: the character slot is empty or could not be read")
	}
	header := slot.EquippedSpellsOffset + DynEquipedSpells + DynEquipedItems + DynEquipedGestures
	if header+4 > len(slot.Data) {
		return 0, 0, fmt.Errorf("auto-replenish list: offset 0x%X is outside the slot", header)
	}
	saved := binary.LittleEndian.Uint32(slot.Data[header:])
	if saved > MaxProjCount || header+4+int(saved)*autoReplenishEntrySize > DlcSectionOffset {
		return 0, 0, fmt.Errorf("auto-replenish list: invalid entry count %d", saved)
	}
	return header + 4, int(saved), nil
}
