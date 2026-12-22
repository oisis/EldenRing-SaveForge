package editor

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
)

// TestApplyWorkspaceSave_RecordsKeepPhysicalRows covers a gapped inventory:
// equipment refers to physical rows, so no operation may move a record that
// stays in its container.
func TestApplyWorkspaceSave_RecordsKeepPhysicalRows(t *testing.T) {
	const (
		twig    = uint32(0xA00017B6) // held in row 0
		crimson = uint32(0xA00003E8) // held in row 3
		amber   = uint32(0xA00003F2) // held in row 7
		stored  = uint32(0xA00003E9) // storage row 2
		added   = uint32(0xA00003EA) // not held yet
	)
	type held struct {
		row    int
		handle uint32
		index  uint32
	}
	invBase := []held{{0, twig, 1001}, {3, crimson, 1003}, {7, amber, 1005}}

	cases := []struct {
		name   string
		mutate func(t *testing.T, snap *InventoryWorkspaceSnapshot)
		want   map[int]uint32 // inventory row → handle
	}{
		{"noop", func(*testing.T, *InventoryWorkspaceSnapshot) {},
			map[int]uint32{0: twig, 3: crimson, 7: amber}},
		{"reorder", func(_ *testing.T, snap *InventoryWorkspaceSnapshot) {
			it := snap.InventoryItems
			it[0], it[2] = it[2], it[0]
		}, map[int]uint32{0: twig, 3: crimson, 7: amber}},
		{"remove", func(t *testing.T, snap *InventoryWorkspaceSnapshot) {
			if err := RemoveItem(snap, snap.InventoryItems[1].UID); err != nil {
				t.Fatal(err)
			}
		}, map[int]uint32{0: twig, 7: amber}},
		{"add", func(t *testing.T, snap *InventoryWorkspaceSnapshot) {
			if err := AddItem(snap, AddItemSpec{ItemID: 0x200003EA, Quantity: 1}, ContainerInventory, 99); err != nil {
				t.Fatal(err)
			}
		}, map[int]uint32{0: twig, 1: added, 3: crimson, 7: amber}},
		{"transfer out", func(t *testing.T, snap *InventoryWorkspaceSnapshot) {
			if err := MoveItem(snap, snap.InventoryItems[0].UID, ContainerStorage, 99); err != nil {
				t.Fatal(err)
			}
		}, map[int]uint32{3: crimson, 7: amber}},
		{"transfer in", func(t *testing.T, snap *InventoryWorkspaceSnapshot) {
			if err := MoveItem(snap, snap.StorageItems[0].UID, ContainerInventory, 99); err != nil {
				t.Fatal(err)
			}
		}, map[int]uint32{0: twig, 1: stored, 3: crimson, 7: amber}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			slot, invStart, stoStart := fixtureSlotForSave(t)
			slot.GaMap[added] = 0x200003EA // known handle: reused, core writes no record
			for _, h := range invBase {
				fakeRecord(slot.Data, invStart+h.row*core.InvRecordLen, h.handle, 1, h.index)
			}
			fakeRecord(slot.Data, stoStart+2*core.InvRecordLen, stored, 1, 20)
			slot.Inventory.NextAcquisitionSortId = 1006
			slot.Inventory.NextEquipIndex = core.KeyItemCount + 7
			before := append([]byte(nil), slot.Data...)

			sess, err := StartSession(slot, 0)
			if err != nil {
				t.Fatal(err)
			}
			tc.mutate(t, &sess.Workspace)
			if _, err := ApplyWorkspaceSave(slot, &sess.Workspace, sess.BaselineEditableHandles); err != nil {
				t.Fatal(err)
			}

			for row := 0; row < core.CommonItemCount; row++ {
				rec := slot.Data[invStart+row*core.InvRecordLen:][:core.InvRecordLen]
				if got := binary.LittleEndian.Uint32(rec); got != tc.want[row] {
					t.Fatalf("row %d handle = 0x%08X, want 0x%08X", row, got, tc.want[row])
				}
				if tc.want[row] == 0 && !bytes.Equal(rec, make([]byte, core.InvRecordLen)) {
					t.Fatalf("emptied row %d is not zeroed: % x", row, rec)
				}
			}
			if got := slot.Inventory.NextEquipIndex; got != core.KeyItemCount+7 {
				t.Errorf("NextEquipIndex = %d, want %d: no row above 7 was used", got, core.KeyItemCount+7)
			}
			if tc.name == "noop" {
				for _, start := range []int{invStart, stoStart} {
					end := start + core.StorageCommonCount*core.InvRecordLen
					if !bytes.Equal(before[start:end], slot.Data[start:end]) {
						t.Error("no-op save changed record bytes")
					}
				}
			}

			// Position order must be readable back from the acquisition indices.
			after, err := BuildSnapshot(slot, "after", 0)
			if err != nil {
				t.Fatal(err)
			}
			if len(after.InventoryItems) != len(sess.Workspace.InventoryItems) {
				t.Fatalf("inventory has %d items, want %d", len(after.InventoryItems), len(sess.Workspace.InventoryItems))
			}
			for i, it := range sess.Workspace.InventoryItems {
				if got := after.InventoryItems[i].OriginalHandle; got != it.OriginalHandle {
					t.Errorf("position %d = 0x%08X, want 0x%08X", i, got, it.OriginalHandle)
				}
			}
		})
	}
}

// A transfer into Storage must leave the native storage counters behind, not
// the raw maximum index.
func TestApplyWorkspaceSave_TransferToStorageUsesStorageCounters(t *testing.T) {
	slot, invStart, stoStart := fixtureSlotForSave(t)
	fakeRecord(slot.Data, invStart, 0xA00017B6, 1, 1001)
	fakeRecord(slot.Data, stoStart+4*core.InvRecordLen, 0xA00003E9, 1, 20)
	slot.Storage.NextAcquisitionSortId = 11

	sess, err := StartSession(slot, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := MoveItem(&sess.Workspace, sess.Workspace.InventoryItems[0].UID, ContainerStorage, 99); err != nil {
		t.Fatal(err)
	}
	if _, err := ApplyWorkspaceSave(slot, &sess.Workspace, sess.BaselineEditableHandles); err != nil {
		t.Fatal(err)
	}

	index := binary.LittleEndian.Uint32(slot.Data[stoStart+8:])
	if got := slot.Storage.NextAcquisitionSortId; got != index/2+1 {
		t.Errorf("storage NextAcquisitionSortId = %d, want %d", got, index/2+1)
	}
	if got := slot.Storage.NextEquipIndex; got != 128+4 {
		t.Errorf("storage NextEquipIndex = %d, want 132", got)
	}
}

// Taking an equipped talisman out of the inventory must unequip it before a new
// record reuses its row; otherwise the game shows the new item as equipped.
func TestApplyWorkspaceSave_UnequipsDepartedRecords(t *testing.T) {
	const (
		worn  = uint32(0xA00003E8) // equipped, inventory row 3
		added = uint32(0x200003EA)
	)
	add := func(t *testing.T, snap *InventoryWorkspaceSnapshot) {
		if err := AddItem(snap, AddItemSpec{ItemID: added, Quantity: 1}, ContainerInventory, 99); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		name     string
		mutate   func(t *testing.T, snap *InventoryWorkspaceSnapshot)
		wantLink uint32
	}{
		{"remove and add", func(t *testing.T, snap *InventoryWorkspaceSnapshot) {
			if err := RemoveItem(snap, snap.InventoryItems[3].UID); err != nil {
				t.Fatal(err)
			}
			add(t, snap)
		}, core.GaHandleInvalid},
		{"transfer to storage", func(t *testing.T, snap *InventoryWorkspaceSnapshot) {
			if err := MoveItem(snap, snap.InventoryItems[3].UID, ContainerStorage, 99); err != nil {
				t.Fatal(err)
			}
		}, core.GaHandleInvalid},
		{"add and reorder keep it equipped", func(t *testing.T, snap *InventoryWorkspaceSnapshot) {
			add(t, snap)
			it := snap.InventoryItems
			it[0], it[3] = it[3], it[0]
		}, 0x180 + 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			slot, invStart, _ := fixtureSlotForSave(t)
			// The equipment writer only accepts a realistic MagicOffset.
			const shift = core.MinMagicOffset
			slot.Data = append(make([]byte, shift), slot.Data...)
			slot.MagicOffset += shift
			slot.StorageBoxOffset += shift
			invStart += shift
			slot.EquippedSpellsOffset = len(slot.Data)
			slot.Data = append(slot.Data, make([]byte, 0x400)...)
			slot.EquipItemsIDOffset = slot.MagicOffset + core.DynSpEffect + core.DynEquipedItemIndex +
				core.DynActiveEquipedItems + core.DynEquipedItemsID
			slot.GaMap[0xA0000000|added&0x0FFFFFFF] = added
			for row, handle := range []uint32{0xA00017B6, 0xA00003F2, 0xA00003FC, worn} {
				fakeRecord(slot.Data, invStart+row*core.InvRecordLen, handle, 1, uint32(1001+2*row))
				slot.Inventory.CommonItems = append(slot.Inventory.CommonItems, core.InventoryItem{GaItemHandle: handle, Quantity: 1})
			}
			slot.Inventory.NextAcquisitionSortId = 1008
			if err := slot.WriteEquipment([]core.EquipmentWrite{{Slot: core.EquipSlotTalisman1, Handle: worn}}); err != nil {
				t.Fatal(err)
			}

			sess, err := StartSession(slot, 0)
			if err != nil {
				t.Fatal(err)
			}
			tc.mutate(t, &sess.Workspace)
			if _, err := ApplyWorkspaceSave(slot, &sess.Workspace, sess.BaselineEditableHandles); err != nil {
				t.Fatal(err)
			}
			link := binary.LittleEndian.Uint32(slot.Data[slot.MagicOffset+core.DynSpEffect+1+17*4:])
			if link != tc.wantLink {
				t.Errorf("talisman 1 link = 0x%08X, want 0x%08X", link, tc.wantLink)
			}
		})
	}
}
