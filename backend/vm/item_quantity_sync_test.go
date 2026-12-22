package vm

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
)

const (
	syncA = uint32(0xB0000FA0)
	syncB = uint32(0xB0000FB4)
)

// gappedStorageSlot holds syncA x40 in storage row 2 and syncB x900 in row 5.
func gappedStorageSlot() (*core.SaveSlot, int) {
	const box = 16
	start := box + core.StorageHeaderSkip
	slot := &core.SaveSlot{Version: 1, StorageBoxOffset: box,
		Data: make([]byte, start+core.StorageCommonCount*core.InvRecordLen+64), GaMap: map[uint32]uint32{}}
	for _, r := range []struct {
		row  int
		item core.InventoryItem
	}{{2, core.InventoryItem{GaItemHandle: syncA, Quantity: 40, Index: 8}},
		{5, core.InventoryItem{GaItemHandle: syncB, Quantity: 900, Index: 10}}} {
		off := start + r.row*core.InvRecordLen
		binary.LittleEndian.PutUint32(slot.Data[off:], r.item.GaItemHandle)
		binary.LittleEndian.PutUint32(slot.Data[off+4:], r.item.Quantity)
		binary.LittleEndian.PutUint32(slot.Data[off+8:], r.item.Index)
		slot.Storage.CommonItems = append(slot.Storage.CommonItems, r.item)
	}
	return slot, start
}

func TestUpdateItemsAndSync_UnchangedQuantitiesKeepBytes(t *testing.T) {
	slot, _ := gappedStorageSlot()
	before := append([]byte(nil), slot.Data...)
	// syncB is above its cap but the user did not touch it.
	items := []ItemViewModel{
		{Handle: syncA, Quantity: 40, MaxStorage: 600},
		{Handle: syncB, Quantity: 900, MaxStorage: 600},
	}
	if err := updateItemsAndSync(items, &slot.Storage, slot, true, false); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, slot.Data) {
		t.Error("unchanged quantities modified slot.Data")
	}
}

func TestUpdateItemsAndSync_EditedStorageQuantityUsesPhysicalRow(t *testing.T) {
	slot, start := gappedStorageSlot()
	items := []ItemViewModel{
		{Handle: syncA, Quantity: 40, MaxStorage: 600},
		{Handle: syncB, Quantity: 700, MaxStorage: 600},
	}
	if err := updateItemsAndSync(items, &slot.Storage, slot, true, false); err != nil {
		t.Fatal(err)
	}
	qty := func(row int) uint32 { return binary.LittleEndian.Uint32(slot.Data[start+row*core.InvRecordLen+4:]) }
	if qty(2) != 40 || qty(5) != 600 || qty(1) != 0 {
		t.Errorf("rows 1,2,5 = %d,%d,%d, want 0,40,600", qty(1), qty(2), qty(5))
	}
}

func TestPlannedItemQuantity(t *testing.T) {
	flask := ItemViewModel{Handle: 0xB0000400, Quantity: 12, MaxInventory: 1}
	if got := PlannedItemQuantity(flask, 12, false, false); got != 12 {
		t.Errorf("unchanged = %d, want 12", got)
	}
	if got := PlannedItemQuantity(flask, 11, false, false); got != 1 {
		t.Errorf("edited = %d, want clamp to 1", got)
	}
	armor := ItemViewModel{Handle: 0x90800001, Quantity: 1}
	if got := PlannedItemQuantity(armor, 3, false, false); got != 3 {
		t.Errorf("single-instance record = %d, want untouched 3", got)
	}
}

func TestMapParsedSlotToVM_ReportsPhysicalStorageRows(t *testing.T) {
	slot, _ := gappedStorageSlot()
	vm, err := MapParsedSlotToVM(slot)
	if err != nil {
		t.Fatal(err)
	}
	if len(vm.Storage) != 2 {
		t.Fatalf("storage items = %d, want 2", len(vm.Storage))
	}
	for i, row := range []int{2, 5} {
		if vm.Storage[i].Row != row || vm.Storage[i].Container != "storage_common" {
			t.Errorf("item %d = %s row %d, want storage_common row %d", i, vm.Storage[i].Container, vm.Storage[i].Row, row)
		}
	}
}

// The game re-indexes a stack that grows and leaves one that shrinks.
func TestUpdateItemsAndSync_GrownStackTakesNextIndex(t *testing.T) {
	slot, start := gappedStorageSlot()
	items := []ItemViewModel{
		{Handle: syncA, Quantity: 41, MaxStorage: 600},
		{Handle: syncB, Quantity: 500, MaxStorage: 600},
	}
	if err := updateItemsAndSync(items, &slot.Storage, slot, true, false); err != nil {
		t.Fatal(err)
	}
	index := func(row int) uint32 { return binary.LittleEndian.Uint32(slot.Data[start+row*core.InvRecordLen+8:]) }
	if index(2) != 12 || slot.Storage.CommonItems[0].Index != 12 || index(5) != 10 {
		t.Errorf("rows 2,5 = %d,%d, want 12,10", index(2), index(5))
	}
}
