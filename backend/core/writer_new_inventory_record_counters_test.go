package core

import (
	"encoding/binary"
	"testing"
)

// TestAddItemsToSlotBatch_NewInventoryRecordAdvancesCounters is the T210
// regression test (backend/core/writer.go, addToInventory's !isStorage branch):
// a brand-new Inventory.CommonItems record (Throwing Dagger, 0x400006A4)
// created from native T210's exact reproduction state — NextAcquisitionSortId
// =968, NextEquipIndex=433 — must get Index=969 and advance
// NextAcquisitionSortId to 970 and NextEquipIndex to 434, matching confirmed
// native T050 evidence from the same base save (hub-elleh.sl2). The prior
// writer forced an even Index (968, colliding with the existing native
// record's own index) and never touched NextEquipIndex, which the game then
// silently refused to render. Runs entirely against an in-memory fixture — no
// dependency on any private save under tmp/.
func TestAddItemsToSlotBatch_NewInventoryRecordAdvancesCounters(t *testing.T) {
	fixture := fragmentedGaItemRoundTripFixtureForVersion(t, GaItemVersionBreak+1)
	slot := fixture.Slot

	const wantIndex = uint32(969)
	const wantNextAcq = uint32(970)
	const wantRawNextAcq = uint32(485) // next free bucket: 969/2 + 1

	// The game stores 384 + the highest row used and the next free bucket.
	lastRow := lastOccupiedCommonRow(slot)
	preNextEquip := uint32(KeyItemCount + lastRow)
	slot.Inventory.NextAcquisitionSortId = 968
	slot.Inventory.NextEquipIndex = preNextEquip
	binary.LittleEndian.PutUint32(slot.Data[slot.Inventory.nextAcqSortIdOff:], 484)
	binary.LittleEndian.PutUint32(slot.Data[slot.Inventory.nextEquipIndexOff:], preNextEquip)

	if err := AddItemsToSlotBatch(slot, []ItemToAdd{{ItemID: testThrowingDaggerID, InvQty: 1}}); err != nil {
		t.Fatalf("AddItemsToSlotBatch: %v", err)
	}

	handle, ok := findCommonItemHandle(slot, testThrowingDaggerID)
	if !ok {
		t.Fatal("no CommonItems record created for Throwing Dagger")
	}
	var rec *InventoryItem
	for i := range slot.Inventory.CommonItems {
		if slot.Inventory.CommonItems[i].GaItemHandle == handle {
			rec = &slot.Inventory.CommonItems[i]
			break
		}
	}
	if rec == nil {
		t.Fatal("CommonItems record disappeared after lookup")
	}
	if rec.Index != wantIndex {
		t.Errorf("record Index = %d, want %d", rec.Index, wantIndex)
	}

	wantNextEquip := preNextEquip
	if row := lastOccupiedCommonRow(slot); row > lastRow {
		wantNextEquip = uint32(KeyItemCount + row)
	}
	if slot.Inventory.NextAcquisitionSortId != wantNextAcq {
		t.Errorf("struct NextAcquisitionSortId = %d, want %d", slot.Inventory.NextAcquisitionSortId, wantNextAcq)
	}
	if slot.Inventory.NextEquipIndex != wantNextEquip {
		t.Errorf("struct NextEquipIndex = %d, want %d", slot.Inventory.NextEquipIndex, wantNextEquip)
	}

	// The save holds the next free bucket and the same NextEquipIndex as memory.
	rawNextAcq := binary.LittleEndian.Uint32(slot.Data[slot.Inventory.nextAcqSortIdOff:])
	if rawNextAcq != wantRawNextAcq {
		t.Errorf("binary NextAcquisitionSortId = %d, want %d", rawNextAcq, wantRawNextAcq)
	}
	rawNextEquip := binary.LittleEndian.Uint32(slot.Data[slot.Inventory.nextEquipIndexOff:])
	if rawNextEquip != wantNextEquip {
		t.Errorf("binary NextEquipIndex = %d, want %d", rawNextEquip, wantNextEquip)
	}

	// T050 contract: exactly one active GaItemData entry, no serialized GaItem.
	found := false
	for _, r := range activeGaItemDataRecords(t, slot) {
		if r.id == testThrowingDaggerID {
			found = true
			if r.flag != 1 {
				t.Errorf("GaItemData flag = %d, want 1", r.flag)
			}
		}
	}
	if !found {
		t.Fatal("no active GaItemData record for Throwing Dagger")
	}
	for _, ga := range slot.GaItems {
		if !ga.IsEmpty() && ga.ItemID == testThrowingDaggerID {
			t.Errorf("Throwing Dagger 0x%08X must not have a separate GaItem record", testThrowingDaggerID)
		}
	}
}

// TestAddToInventory_ExistingStackTopupTakesNextBucket: the game gives a stack
// that grows the next free bucket and keeps the "new" bit (1.17.2: buying one
// more took an unseen stack 283 -> 299 and a seen one 294 -> 318). No row is
// taken, so NextEquipIndex stays. A stack that does not grow keeps its Index.
func TestAddToInventory_ExistingStackTopupTakesNextBucket(t *testing.T) {
	const handle = uint32(0xB0000A11)
	for _, tc := range []struct {
		name                       string
		index, qty                 uint32
		wantIndex, wantMark, wantR uint32
	}{
		{"unseen stack grows", 969, 5, 971, 972, 486},
		{"seen stack grows", 968, 5, 970, 971, 486},
		{"same quantity", 969, 3, 969, 970, 485},
		{"lower quantity", 969, 1, 969, 970, 485},
	} {
		t.Run(tc.name, func(t *testing.T) {
			items := []InventoryItem{{GaItemHandle: handle, Quantity: 3, Index: tc.index}}
			slot := buildNextEquipFixture(t, items, 434, 970)
			binary.LittleEndian.PutUint32(slot.Data[slot.Inventory.nextAcqSortIdOff:], 485)

			if err := addToInventory(slot, handle, tc.qty, false, false, false); err != nil {
				t.Fatalf("addToInventory: %v", err)
			}

			want := InventoryItem{GaItemHandle: handle, Quantity: tc.qty, Index: tc.wantIndex}
			if got := slot.Inventory.CommonItems[0]; got != want {
				t.Errorf("record = %+v, want %+v", got, want)
			}
			if got := binary.LittleEndian.Uint32(slot.Data[slot.MagicOffset+InvStartFromMagic+8:]); got != tc.wantIndex {
				t.Errorf("binary Index = %d, want %d", got, tc.wantIndex)
			}
			if slot.Inventory.NextAcquisitionSortId != tc.wantMark {
				t.Errorf("NextAcquisitionSortId = %d, want %d", slot.Inventory.NextAcquisitionSortId, tc.wantMark)
			}
			if got := binary.LittleEndian.Uint32(slot.Data[slot.Inventory.nextAcqSortIdOff:]); got != tc.wantR {
				t.Errorf("binary NextAcquisitionSortId = %d, want %d", got, tc.wantR)
			}
			if slot.Inventory.NextEquipIndex != 434 {
				t.Errorf("NextEquipIndex changed by topup: got %d, want unchanged 434", slot.Inventory.NextEquipIndex)
			}
		})
	}
}
