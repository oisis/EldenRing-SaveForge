package core

import (
	"encoding/binary"
	"testing"
)

func rowCounterItems(n int) []InventoryItem {
	items := make([]InventoryItem, n)
	for i := range items {
		items[i] = InventoryItem{GaItemHandle: 0xB0000100 + uint32(i), Quantity: 1, Index: uint32(2 * (i + 1))}
	}
	return items
}

// Game 1.17.2 lowers NextEquipIndex by one when the row it points at is emptied
// and never searches for the new top row: after chest rows 2 and then 3 were
// emptied it stored 130, although row 1 was the last one left.
func TestNextEquipIndex_FollowsTheGameWhenRowsAreEmptied(t *testing.T) {
	for _, tc := range []struct {
		name string
		rows []int
		want uint32 // offset from the counter base
	}{
		{"top row", []int{3}, 2},
		{"row below the top", []int{1}, 3},
		{"gap below the top is not skipped", []int{2, 3}, 2},
		{"from the top down", []int{3, 2}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, storage := range []bool{false, true} {
				slot := buildStorageContractFixture(t, rowCounterItems(4), rowCounterItems(4), StorageKeyCount+3, 5)
				slot.Inventory.NextEquipIndex = KeyItemCount + 3
				writeNextEquipIndex(slot, &slot.Inventory)
				base := uint32(KeyItemCount)
				equip := &slot.Inventory
				if storage {
					base, equip = StorageKeyCount, &slot.Storage
				}
				for _, row := range tc.rows {
					if _, err := removeItemFromSlot(slot, 0xB0000100+uint32(row), !storage, storage); err != nil {
						t.Fatal(err)
					}
				}
				if equip.NextEquipIndex != base+tc.want {
					t.Errorf("storage=%v: NextEquipIndex = %d, want %d", storage, equip.NextEquipIndex, base+tc.want)
				}
				if raw := binary.LittleEndian.Uint32(slot.Data[equip.nextEquipIndexOff:]); raw != equip.NextEquipIndex {
					t.Errorf("storage=%v: binary NextEquipIndex = %d, want %d", storage, raw, equip.NextEquipIndex)
				}
			}
		})
	}
}

// Moving the top record releases its row; the record lands in the first gap of
// the other container, so that container's counter stays.
func TestTransfer_UpdatesNextEquipIndexOfBothContainers(t *testing.T) {
	stored := rowCounterItems(4)
	stored[1] = InventoryItem{}
	held := []InventoryItem{{}, {GaItemHandle: 0xB0000200, Quantity: 1, Index: 433}}
	slot := buildStorageContractFixture(t, stored, held, StorageKeyCount+3, 5)
	slot.Inventory.NextEquipIndex = KeyItemCount + 1

	opts := &TransferOptions{DestCaps: map[uint32]uint32{0xB0000200: 99, 0xB0000103: 99}}
	if _, err := MoveItemsBetweenContainers(slot, []uint32{0xB0000200}, TransferToStorage, opts); err != nil {
		t.Fatal(err)
	}
	if slot.Inventory.NextEquipIndex != KeyItemCount || slot.Storage.NextEquipIndex != StorageKeyCount+3 {
		t.Errorf("after deposit: held %d storage %d, want %d and %d",
			slot.Inventory.NextEquipIndex, slot.Storage.NextEquipIndex, KeyItemCount, StorageKeyCount+3)
	}
	if _, err := MoveItemsBetweenContainers(slot, []uint32{0xB0000103}, TransferToInventory, opts); err != nil {
		t.Fatal(err)
	}
	if slot.Inventory.NextEquipIndex != KeyItemCount || slot.Storage.NextEquipIndex != StorageKeyCount+2 {
		t.Errorf("after withdrawal: held %d storage %d, want %d and %d",
			slot.Inventory.NextEquipIndex, slot.Storage.NextEquipIndex, KeyItemCount, StorageKeyCount+2)
	}
}

// The game stores a bucket number and gives the next record 2*bucket+1, even
// when the highest existing index is lower.
func TestMapInventory_NextIndexFollowsStoredBucket(t *testing.T) {
	for _, tc := range []struct{ stored, want uint32 }{
		{139, 279}, // game 1.17.2, new character
		{300, 601}, // counter above the highest index
		{10, 279},  // stale counter: highest index 277 wins
	} {
		slot := buildNextEquipFixture(t, []InventoryItem{{GaItemHandle: 0xB0000A11, Quantity: 1, Index: 277}}, KeyItemCount, tc.stored)
		if err := slot.mapInventory(); err != nil {
			t.Fatal(err)
		}
		if got := NextRecordIndex(slot, false); got != tc.want {
			t.Errorf("stored %d: next Index = %d, want %d", tc.stored, got, tc.want)
		}
	}
}

// Key items share the held counter: a new one is marked new (game: 307, 309) and
// a growing stack takes the next bucket with its bit kept (game: 308 -> 328).
func TestAddToKeyItems_IndicesMatchTheGame(t *testing.T) {
	slot := buildNextEquipFixture(t, nil, KeyItemCount, 306)
	key := slot.MagicOffset + InvStartFromMagic + CommonItemCount*InvRecordLen + InvKeyCountHeader
	index := func() uint32 { return binary.LittleEndian.Uint32(slot.Data[key+8:]) }
	const pot = uint32(0xB000251C)

	if err := addToKeyItems(slot, pot, 1); err != nil {
		t.Fatal(err)
	}
	if index() != 307 {
		t.Fatalf("new key item Index = %d, want 307", index())
	}
	binary.LittleEndian.PutUint32(slot.Data[key+8:], 306) // the player looked at it
	slot.Inventory.NextAcquisitionSortId = 328
	if err := addToKeyItems(slot, pot, 2); err != nil {
		t.Fatal(err)
	}
	if index() != 328 || slot.Inventory.KeyItems[0].Index != 328 {
		t.Errorf("grown stack Index = %d (memory %d), want 328", index(), slot.Inventory.KeyItems[0].Index)
	}
	if err := addToKeyItems(slot, pot, 1); err != nil {
		t.Fatal(err)
	}
	if index() != 328 || slot.Inventory.NextEquipIndex != KeyItemCount {
		t.Errorf("shrunk stack Index = %d, NextEquipIndex = %d; want 328 and %d", index(), slot.Inventory.NextEquipIndex, KeyItemCount)
	}
}
