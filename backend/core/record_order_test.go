package core

import (
	"encoding/binary"
	"testing"
)

func invIndexAt(slot *SaveSlot, row int) uint32 {
	return binary.LittleEndian.Uint32(slot.Data[slot.MagicOffset+InvStartFromMagic+row*InvRecordLen+8:])
}

func TestOrderRecords_InventoryReassignsOnlyListedRows(t *testing.T) {
	slot := buildInvFixtureNZ(t, []InventoryItem{
		{GaItemHandle: 0xB0000001, Quantity: 1, Index: 1000},
		{GaItemHandle: 0xB0000002, Quantity: 2, Index: 1003}, // carries the "new" mark
		{GaItemHandle: 0xB0000003, Quantity: 3, Index: 1004},
		{GaItemHandle: 0xB0000004, Quantity: 4, Index: 1006},
	})
	slot.Inventory.NextAcquisitionSortId = 1007

	if err := OrderRecords(slot, false, []int{3, 1, 0}); err != nil {
		t.Fatal(err)
	}
	want := []uint32{1006, 1003, 1004, 1000}
	for row, index := range want {
		if got := invIndexAt(slot, row); got != index {
			t.Errorf("row %d index %d in the save, want %d", row, got, index)
		}
		if got := slot.Inventory.CommonItems[row].Index; got != index {
			t.Errorf("row %d index %d in the parsed list, want %d", row, got, index)
		}
		if got := slot.Inventory.CommonItems[row].GaItemHandle; got != 0xB0000001+uint32(row) {
			t.Errorf("row %d moved to another record: 0x%08X", row, got)
		}
	}
}

func TestOrderRecords_NewMarkOnTheLastRecordRaisesTheCounter(t *testing.T) {
	slot := buildInvFixtureNZ(t, []InventoryItem{
		{GaItemHandle: 0xB0000001, Quantity: 1, Index: 1001}, // "new"
		{GaItemHandle: 0xB0000002, Quantity: 1, Index: 1004},
	})
	slot.Inventory.NextAcquisitionSortId = 1005
	if err := OrderRecords(slot, false, []int{1, 0}); err != nil {
		t.Fatal(err)
	}
	if a, b := invIndexAt(slot, 1), invIndexAt(slot, 0); a != 1000 || b != 1005 {
		t.Errorf("indices %d, %d, want 1000, 1005", a, b)
	}
	if got := slot.Inventory.NextAcquisitionSortId; got != 1006 {
		t.Errorf("counter %d, want 1006 (above every index)", got)
	}
}

func TestOrderRecords_StorageWithGaps(t *testing.T) {
	slot := buildStorageFixtureRecords(t, map[int]InventoryItem{
		0: {GaItemHandle: 0xB0000001, Quantity: 1, Index: 10},
		2: {GaItemHandle: 0xB0000002, Quantity: 1, Index: 12},
		5: {GaItemHandle: 0xB0000003, Quantity: 1, Index: 14},
	})
	if err := OrderRecords(slot, true, []int{5, 0, 2}); err != nil {
		t.Fatal(err)
	}
	for i, want := range []uint32{12, 14, 10} {
		if got := slot.Storage.CommonItems[i].Index; got != want {
			t.Errorf("storage record %d index %d, want %d", i, got, want)
		}
	}
}

func TestOrderRecords_RejectsBadRowsWithoutChanges(t *testing.T) {
	items := []InventoryItem{
		{GaItemHandle: 0xB0000001, Quantity: 1, Index: 1000},
		{GaItemHandle: 0xB0000002, Quantity: 1, Index: 1002},
	}
	for name, rows := range map[string][]int{
		"twice":        {0, 0},
		"empty":        {0, 7},
		"negative":     {0, -1},
		"out of range": {0, CommonItemCount},
	} {
		t.Run(name, func(t *testing.T) {
			slot := buildInvFixtureNZ(t, items)
			before := append([]byte(nil), slot.Data...)
			if err := OrderRecords(slot, false, rows); err == nil {
				t.Fatal("expected an error")
			}
			if string(before) != string(slot.Data) {
				t.Error("a rejected call changed the slot")
			}
		})
	}
}
