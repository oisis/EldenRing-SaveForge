package core

import (
	"encoding/binary"
	"reflect"
	"testing"
)

// Removing an equipped record must unequip it: the game keeps the row link and
// shows whatever it later stores in the freed row as equipped.
func TestRemoveRecordsFromSlot_UnequipsRemovedItems(t *testing.T) {
	const (
		weaponID   = uint32(0x000F4240)
		talismanID = uint32(0x200003E8)
		otherID    = uint32(0x200003F2)
		goodsID    = uint32(0x400006A4)
	)
	setup := func(t *testing.T) (*SaveSlot, func(id uint32) InventoryRecordRef) {
		slot := fragmentedGaItemRoundTripFixture(t).Slot
		if err := AddItemsToSlotBatch(slot, []ItemToAdd{
			{ItemID: weaponID, InvQty: 1}, {ItemID: talismanID, InvQty: 1},
			{ItemID: otherID, InvQty: 1}, {ItemID: goodsID, InvQty: 3},
		}); err != nil {
			t.Fatal(err)
		}
		slot.Player.TalismanSlots = 3 // the add reparses the slot
		ref := func(id uint32) InventoryRecordRef {
			for row, item := range slot.Inventory.CommonItems {
				if item.GaItemHandle != 0 && (slot.GaMap[item.GaItemHandle] == id || item.GaItemHandle&0x0FFFFFFF == id&0x0FFFFFFF && item.GaItemHandle>>28 >= 0xA) {
					return InventoryRecordRef{repairScopeInventoryCommon, row, item.GaItemHandle}
				}
			}
			t.Fatalf("item 0x%08X not in inventory", id)
			return InventoryRecordRef{}
		}
		if err := slot.WriteEquipment([]EquipmentWrite{
			{Slot: EquipSlotRightHandArmament1, Handle: ref(weaponID).Handle},
			{Slot: EquipSlotTalisman1, Handle: ref(talismanID).Handle},
			{Slot: EquipSlotTalisman2, Handle: ref(otherID).Handle},
		}); err != nil {
			t.Fatal(err)
		}
		if err := slot.WriteQuickPouch([]QuickPouchWrite{{Slot: QuickPouchSlotQuick3, Handle: ref(goodsID).Handle}}); err != nil {
			t.Fatal(err)
		}
		return slot, ref
	}
	const rightHand1, talisman1, talisman2 = 1, firstTalismanChrAsmIndex, firstTalismanChrAsmIndex + 1
	quick3 := func(slot *SaveSlot) (handle, link uint32) {
		off, _ := quickPouchOffsets(slot.EquippedSpellsOffset+DynEquipedSpells, 0, int(QuickPouchSlotQuick3))
		return binary.LittleEndian.Uint32(slot.Data[off:]), binary.LittleEndian.Uint32(slot.Data[off+4:])
	}

	remove := map[string]func(slot *SaveSlot, refs []InventoryRecordRef) error{
		"by record": RemoveRecordsFromSlot,
		"by handle": func(slot *SaveSlot, refs []InventoryRecordRef) error {
			handles := make([]uint32, len(refs))
			for i, ref := range refs {
				handles[i] = ref.Handle
			}
			return RemoveItemsFromSlot(slot, handles, true, false)
		},
	}
	for name, removeRefs := range remove {
		t.Run(name, func(t *testing.T) {
			slot, ref := setup(t)
			if err := removeRefs(slot, []InventoryRecordRef{ref(weaponID), ref(talismanID), ref(goodsID)}); err != nil {
				t.Fatal(err)
			}
			if _, id, handle, dynamic := nativeEquipmentValues(slot, rightHand1); id != unarmedEquipmentItemID || dynamic != unarmedEquipmentItemID || slot.GaMap[handle] != unarmedEquipmentItemID {
				t.Errorf("removed weapon still equipped: item 0x%08X handle 0x%08X dynamic 0x%08X", id, handle, dynamic)
			}
			if link, _, handle, _ := talismanNativeValues(slot, talisman1); link != GaHandleInvalid || handle != 0 {
				t.Errorf("removed talisman still equipped: link 0x%08X handle 0x%08X", link, handle)
			}
			if handle, link := quick3(slot); handle != 0 || link != GaHandleInvalid {
				t.Errorf("removed goods still in the quick slot: handle 0x%08X link 0x%08X", handle, link)
			}
			want := ref(otherID)
			if link, _, handle, _ := talismanNativeValues(slot, talisman2); handle != want.Handle || int(link) != inventoryEquipIndexBase+want.Row {
				t.Errorf("kept talisman lost its link: 0x%08X handle 0x%08X", link, handle)
			}
		})
	}

	t.Run("existing duplicates do not block the removal", func(t *testing.T) {
		slot, ref := setup(t)
		weapon, talisman, goods := ref(weaponID), ref(talismanID), ref(goodsID)
		slot.SyncPlayerToData() // keep the talisman slots when the removal reparses
		// Talisman 3 repeats talisman 2 and Quick Item 4 and 5 hold one item, as another editor may write.
		armaments, err := slot.equippedArmamentsOffset()
		if err != nil {
			t.Fatal(err)
		}
		copy(slot.Data[armaments+(talisman2+1)*4:][:4], slot.Data[armaments+talisman2*4:][:4])
		pairs := slot.EquippedSpellsOffset + DynEquipedSpells
		for _, kind := range []QuickPouchSlotKind{QuickPouchSlotQuick3 + 1, QuickPouchSlotQuick3 + 2} {
			off, _ := quickPouchOffsets(pairs, 0, int(kind))
			binary.LittleEndian.PutUint32(slot.Data[off:], 0xB00006AE)
		}
		if err := RemoveRecordsFromSlot(slot, []InventoryRecordRef{weapon, talisman, goods}); err != nil {
			t.Fatal(err)
		}
		if _, _, handle, _ := talismanNativeValues(slot, talisman1); handle != 0 {
			t.Errorf("removed talisman still equipped: 0x%08X", handle)
		}
		if handle, _ := quick3(slot); handle != 0 {
			t.Errorf("removed goods still in the quick slot: 0x%08X", handle)
		}
		err = slot.WriteEquipment([]EquipmentWrite{{Slot: EquipSlotTalisman1, Handle: ref(otherID).Handle}})
		if err == nil {
			t.Error("equipping a talisman twice must still be refused")
		}
	})

	t.Run("failed unequip restores the record", func(t *testing.T) {
		slot, ref := setup(t)
		weapon := ref(weaponID)
		// Without a readable projectile list the equipment block cannot be written.
		header := slot.EquippedSpellsOffset + DynEquipedSpells + DynEquipedItems + DynEquipedGestures
		binary.LittleEndian.PutUint32(slot.Data[header:], MaxProjCount+1)
		before := SnapshotSlot(slot)
		if err := RemoveInventoryRecordAt(slot, weapon.Container, weapon.Row, fingerprintInventoryItem(slot.Inventory.CommonItems[weapon.Row])); err == nil {
			t.Fatal("expected an error")
		}
		if !reflect.DeepEqual(before, SnapshotSlot(slot)) {
			t.Error("the slot changed although the removal failed")
		}
	})

	t.Run("unequipped record leaves equipment untouched", func(t *testing.T) {
		slot, ref := setup(t)
		weapon := ref(weaponID)
		if err := AddItemsToSlotBatch(slot, []ItemToAdd{{ItemID: 0x200003FC, InvQty: 1}}); err != nil {
			t.Fatal(err)
		}
		if err := RemoveRecordsFromSlot(slot, []InventoryRecordRef{ref(0x200003FC)}); err != nil {
			t.Fatal(err)
		}
		if link, _, handle, _ := nativeEquipmentValues(slot, rightHand1); handle != weapon.Handle || int(link) != inventoryEquipIndexBase+weapon.Row {
			t.Errorf("weapon link changed: 0x%08X handle 0x%08X", link, handle)
		}
		if handle, _ := quick3(slot); handle != ref(goodsID).Handle {
			t.Errorf("quick slot changed: 0x%08X", handle)
		}
	})
}
