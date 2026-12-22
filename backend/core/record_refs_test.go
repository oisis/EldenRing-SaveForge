package core

import (
	"bytes"
	"encoding/binary"
	"testing"
)

const (
	refsTalisman = uint32(0xA00017B6)
	refsOther    = uint32(0xA00003E8)
)

func putRefsRecord(slot *SaveSlot, off int, handle, qty, index uint32) {
	binary.LittleEndian.PutUint32(slot.Data[off:], handle)
	binary.LittleEndian.PutUint32(slot.Data[off+4:], qty)
	binary.LittleEndian.PutUint32(slot.Data[off+8:], index)
}

// refsSlot holds two copies of one talisman in Inventory rows 1 and 4 and one
// in Storage row 3, behind a gap.
func refsSlot() (slot *SaveSlot, invStart, stoStart int) {
	const magic = 16
	invStart = magic + InvStartFromMagic
	box := invStart + CommonItemCount*InvRecordLen + InvKeyCountHeader + KeyItemCount*InvRecordLen + 64
	stoStart = box + StorageHeaderSkip
	slot = &SaveSlot{
		Version: 1, MagicOffset: magic, StorageBoxOffset: box,
		Data:  make([]byte, stoStart+StorageCommonCount*InvRecordLen+64),
		GaMap: map[uint32]uint32{},
	}
	slot.Inventory.CommonItems = make([]InventoryItem, CommonItemCount)
	for _, row := range []int{1, 4} {
		putRefsRecord(slot, invStart+row*InvRecordLen, refsTalisman, 1, uint32(1000+row))
		slot.Inventory.CommonItems[row] = InventoryItem{refsTalisman, 1, uint32(1000 + row)}
	}
	putRefsRecord(slot, stoStart+1*InvRecordLen, refsOther, 1, 8)
	putRefsRecord(slot, stoStart+3*InvRecordLen, refsTalisman, 1, 10)
	slot.Storage.CommonItems = []InventoryItem{{refsOther, 1, 8}, {refsTalisman, 1, 10}}
	return slot, invStart, stoStart
}

func TestRemoveRecordsFromSlot_RemovesOnlyTheReferencedCopy(t *testing.T) {
	slot, invStart, stoStart := refsSlot()
	err := RemoveRecordsFromSlot(slot, []InventoryRecordRef{
		{repairScopeInventoryCommon, 4, refsTalisman},
		{repairScopeStorageCommon, 3, refsTalisman},
	})
	if err != nil {
		t.Fatal(err)
	}
	empty := make([]byte, InvRecordLen)
	for _, off := range []int{invStart + 4*InvRecordLen, stoStart + 3*InvRecordLen} {
		if !bytes.Equal(slot.Data[off:off+InvRecordLen], empty) {
			t.Errorf("record at 0x%X not zeroed: % x", off, slot.Data[off:off+InvRecordLen])
		}
	}
	if got := binary.LittleEndian.Uint32(slot.Data[invStart+InvRecordLen:]); got != refsTalisman {
		t.Errorf("sibling copy was removed: 0x%08X", got)
	}
	if len(slot.Storage.CommonItems) != 1 || slot.Storage.CommonItems[0].GaItemHandle != refsOther {
		t.Errorf("storage list = %+v", slot.Storage.CommonItems)
	}
}

func TestRemoveRecordsFromSlot_StaleRefChangesNothing(t *testing.T) {
	slot, _, _ := refsSlot()
	before := append([]byte(nil), slot.Data...)
	err := RemoveRecordsFromSlot(slot, []InventoryRecordRef{
		{repairScopeInventoryCommon, 1, refsTalisman},
		{repairScopeInventoryCommon, 2, refsTalisman}, // empty row
	})
	if err == nil {
		t.Fatal("expected an error for a stale ref")
	}
	if !bytes.Equal(before, slot.Data) {
		t.Error("slot changed despite the stale ref")
	}
}

func TestRemoveItemFromSlot_ZeroesEmptiedRows(t *testing.T) {
	slot, invStart, _ := refsSlot()
	if err := RemoveItemFromSlot(slot, refsTalisman, true, false); err != nil {
		t.Fatal(err)
	}
	off := invStart + 4*InvRecordLen
	if !bytes.Equal(slot.Data[off:off+InvRecordLen], make([]byte, InvRecordLen)) {
		t.Errorf("emptied row not zeroed: % x", slot.Data[off:off+InvRecordLen])
	}
}

func TestStorageRecordRows_SkipsGaps(t *testing.T) {
	slot, _, _ := refsSlot()
	rows := StorageRecordRows(slot)
	if len(rows) != 2 || rows[0] != 1 || rows[1] != 3 {
		t.Errorf("rows = %v, want [1 3]", rows)
	}
	slot.Storage.CommonItems = append(slot.Storage.CommonItems, InventoryItem{})
	if got := StorageRecordRows(slot)[2]; got != -1 {
		t.Errorf("empty entry row = %d, want -1", got)
	}
}

func TestEquippedInventoryHandles_ReadsChrAsm2BehindLeadByte(t *testing.T) {
	slot := &SaveSlot{EquipItemsIDOffset: 64, Data: make([]byte, 512)}
	binary.LittleEndian.PutUint32(slot.Data[64+equipmentStructLead+17*4:], refsTalisman)

	handles, err := EquippedInventoryHandles(slot)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := handles[refsTalisman]; !ok || len(handles) != 1 {
		t.Errorf("handles = %v", handles)
	}
	if !IsHandleEquipped(slot, refsTalisman) || IsHandleEquipped(slot, refsOther) {
		t.Error("IsHandleEquipped disagrees with ChrAsm2")
	}
	slot.EquipItemsIDOffset = 0
	if _, err := EquippedInventoryHandles(slot); err == nil {
		t.Error("unreadable layout must be an error")
	}
}

func TestEquippedInventoryRows_DistinguishesCopies(t *testing.T) {
	const magic = MinMagicOffset
	equipIndexBase := magic + DynSpEffect
	handleBase := equipIndexBase + DynEquipedItemIndex + DynActiveEquipedItems + DynEquipedItemsID
	slot := &SaveSlot{MagicOffset: magic, EquipItemsIDOffset: handleBase, Data: make([]byte, handleBase+512)}
	slot.Inventory.CommonItems = make([]InventoryItem, 8)
	slot.Inventory.CommonItems[2].GaItemHandle = refsTalisman
	slot.Inventory.CommonItems[5].GaItemHandle = refsTalisman
	field := equipmentStructLead + 17*4
	binary.LittleEndian.PutUint32(slot.Data[handleBase+field:], refsTalisman)
	binary.LittleEndian.PutUint32(slot.Data[equipIndexBase+field:], inventoryEquipIndexBase+5)

	rows, err := EquippedInventoryRows(slot)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := rows[5]; !ok || len(rows) != 1 {
		t.Errorf("rows = %v, want only row 5", rows)
	}
}
