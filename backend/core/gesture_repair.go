package core

import (
	"encoding/binary"
	"fmt"

	"github.com/oisis/EldenRing-SaveForge/backend/db"
	"github.com/oisis/EldenRing-SaveForge/backend/db/data"
)

const (
	gestureListSlots  = DynStorageToGestures / 4
	gestureQuickSlots = DynEquipedGestures / 4
)

// DuplicateRingGesture reports a character that has The Ring twice because the
// editor unlocked the co-op copy next to the pre-order one. The game sets
// data.GestureRingCoopFlag when a character earns the co-op copy, so a slot with
// that flag is native data and is not reported.
func DuplicateRingGesture(slot *SaveSlot) bool {
	list, ok := gestureListOffset(slot)
	if !ok || gestureIndex(slot, list, data.GestureRingPreOrder) < 0 || gestureIndex(slot, list, data.GestureRingCoop) < 0 {
		return false
	}
	if slot.EventFlagsOffset <= 0 || slot.EventFlagsOffset >= len(slot.Data) {
		return false
	}
	earned, err := db.GetEventFlag(slot.Data[slot.EventFlagsOffset:], data.GestureRingCoopFlag)
	return err == nil && !earned
}

// RepairDuplicateRingGesture locks the co-op copy of The Ring and keeps the
// pre-order one, which the game grants again on accounts that own it. A quick
// slot that held the co-op copy moves to the pre-order one.
func RepairDuplicateRingGesture(slot *SaveSlot) error {
	if !DuplicateRingGesture(slot) {
		return fmt.Errorf("RepairDuplicateRingGesture: the character does not have a duplicate of The Ring")
	}
	quick := slot.EquippedSpellsOffset + DynEquipedSpells + DynEquipedItems
	if slot.EquippedSpellsOffset <= 0 || quick+DynEquipedGestures > len(slot.Data) {
		return fmt.Errorf("RepairDuplicateRingGesture: gesture quick slots cannot be located")
	}
	list, _ := gestureListOffset(slot)

	// The list keeps a locked gesture as its unlocked ID minus one.
	const lockedCoop = data.GestureRingCoop - 1
	locked := lockedCoop
	if gestureIndex(slot, list, lockedCoop) >= 0 {
		locked = data.GestureEmptySentinel
	}
	for i := gestureIndex(slot, list, data.GestureRingCoop); i >= 0; i = gestureIndex(slot, list, data.GestureRingCoop) {
		binary.LittleEndian.PutUint32(slot.Data[list+i*4:], locked)
		locked = data.GestureEmptySentinel
	}

	// Quick slots hold that lower ID for unlocked gestures too.
	for i := 0; i < gestureQuickSlots; i++ {
		if binary.LittleEndian.Uint32(slot.Data[quick+i*4:]) == lockedCoop {
			binary.LittleEndian.PutUint32(slot.Data[quick+i*4:], data.GestureRingPreOrder-1)
		}
	}
	return nil
}

func gestureListOffset(slot *SaveSlot) (int, bool) {
	off := slot.StorageBoxOffset + DynStorageBox
	return off, slot.StorageBoxOffset > 0 && off+DynStorageToGestures <= len(slot.Data)
}

func gestureIndex(slot *SaveSlot, list int, id uint32) int {
	for i := 0; i < gestureListSlots; i++ {
		if binary.LittleEndian.Uint32(slot.Data[list+i*4:]) == id {
			return i
		}
	}
	return -1
}
