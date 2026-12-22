package core

import (
	"maps"
	"testing"
)

// misplacedGaItemSlot returns the round-trip fixture saved by an editor that
// ignored the native record order, plus its records by handle.
func misplacedGaItemSlot(t *testing.T) (*SaveSlot, map[uint32]GaItemFull) {
	t.Helper()
	slot := fragmentedGaItemRoundTripFixture(t).Slot
	records := gaItemsByHandle(slot)
	first, last := -1, -1
	for i, record := range slot.GaItems {
		if !record.IsEmpty() && record.Handle&GaHandleTypeMask == ItemTypeWeapon {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first < 0 || first == last {
		t.Fatal("fixture needs two weapons")
	}
	slot.GaItems[first], slot.GaItems[last] = slot.GaItems[last], slot.GaItems[first]
	rebuilt, err := RebuildSlotFull(slot)
	if err != nil {
		t.Fatal(err)
	}
	copy(slot.Data, rebuilt)
	if err := slot.parseFromData(); err != nil {
		t.Fatal(err)
	}
	if _, err := analyzeNativeGaItemLayout(slot); err == nil {
		t.Fatal("precondition: the layout must be wrong")
	}
	return slot, records
}

func gaItemsByHandle(slot *SaveSlot) map[uint32]GaItemFull {
	records := map[uint32]GaItemFull{}
	for _, record := range slot.GaItems {
		if !record.IsEmpty() {
			records[record.Handle] = record
		}
	}
	return records
}

func TestAddWeaponToSlotWithMisplacedGaItems(t *testing.T) {
	slot, before := misplacedGaItemSlot(t)
	if err := AddItemsToSlotBatch(slot, []ItemToAdd{{ItemID: 0x000F4240, InvQty: 1}}); err != nil {
		t.Fatalf("AddItemsToSlotBatch: %v", err)
	}
	if _, err := analyzeNativeGaItemLayout(slot); err != nil {
		t.Errorf("layout after add: %v", err)
	}
	after := gaItemsByHandle(slot)
	if len(after) != len(before)+1 {
		t.Errorf("%d records after add, want %d", len(after), len(before)+1)
	}
	for handle, record := range before {
		if after[handle] != record {
			t.Errorf("record 0x%08X = %+v, want %+v", handle, after[handle], record)
		}
	}
}

func TestRemoveWeaponFromSlotWithMisplacedGaItems(t *testing.T) {
	slot, before := misplacedGaItemSlot(t)
	var victim uint32
	for _, item := range slot.Inventory.CommonItems {
		if item.GaItemHandle&GaHandleTypeMask == ItemTypeWeapon {
			victim = item.GaItemHandle
			break
		}
	}
	if victim == 0 {
		t.Fatal("fixture needs a weapon in the inventory")
	}
	if err := RemoveItemFromSlot(slot, victim, true, true); err != nil {
		t.Fatalf("RemoveItemFromSlot: %v", err)
	}
	delete(before, victim)
	if after := gaItemsByHandle(slot); !maps.Equal(after, before) {
		t.Errorf("records after removal = %v, want %v", after, before)
	}
}

func TestRestoreNativeGaItemOrderLeavesOtherSlotsAlone(t *testing.T) {
	native := fragmentedGaItemRoundTripFixture(t).Slot

	// Two records with one physical index: which one is right is unknown.
	broken, _ := misplacedGaItemSlot(t)
	for i := range broken.GaItems {
		if broken.GaItems[i].IsEmpty() {
			for _, record := range broken.GaItems {
				if !record.IsEmpty() {
					broken.GaItems[i] = record
					break
				}
			}
			break
		}
	}

	for name, slot := range map[string]*SaveSlot{"native": native, "duplicate index": broken} {
		data, records := string(slot.Data), append([]GaItemFull(nil), slot.GaItems...)
		restoreNativeGaItemOrder(slot)
		if string(slot.Data) != data {
			t.Errorf("%s: slot data changed", name)
		}
		for i := range records {
			if slot.GaItems[i] != records[i] {
				t.Errorf("%s: record %d changed", name, i)
			}
		}
	}
	if err := AddItemsToSlotBatch(broken, []ItemToAdd{{ItemID: 0x000F4240, InvQty: 1}}); err == nil {
		t.Error("a duplicate physical index must still be refused")
	}
}
