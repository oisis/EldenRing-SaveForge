package core

import (
	"encoding/binary"
	"fmt"
	"sort"
)

// EquippedInventoryHandles returns the inventory handles referenced by ChrAsm2
// (the exact-handle equipment copy, one leading byte before its u32 fields).
// An error means the layout cannot be read: callers must fail closed.
func EquippedInventoryHandles(slot *SaveSlot) (map[uint32]struct{}, error) {
	if slot == nil || slot.EquipItemsIDOffset <= 0 ||
		slot.EquipItemsIDOffset+equipmentStructLead+ChrAsmEquipmentSize > len(slot.Data) {
		return nil, fmt.Errorf("equipment handles are not readable")
	}
	handles := make(map[uint32]struct{}, len(equipmentSlotTable))
	for _, info := range equipmentSlotTable {
		off := slot.EquipItemsIDOffset + equipmentStructLead + info.index*4
		h := binary.LittleEndian.Uint32(slot.Data[off:])
		if h != GaHandleEmpty && h != GaHandleInvalid {
			handles[h] = struct{}{}
		}
	}
	return handles, nil
}

// EquippedInventoryRows returns the physical Inventory CommonItems rows that are
// equipped, so two records sharing a handle stay distinguishable. A link that
// does not point at its handle marks every row holding that handle.
func EquippedInventoryRows(slot *SaveSlot) (map[int]struct{}, error) {
	if _, err := EquippedInventoryHandles(slot); err != nil {
		return nil, err
	}
	rows := make(map[int]struct{}, len(equipmentSlotTable))
	for _, info := range equipmentSlotTable {
		equipIndexOff, _, handleOff, err := slot.equipmentRepresentationOffsets(info.index)
		if err != nil {
			return nil, err
		}
		handle := binary.LittleEndian.Uint32(slot.Data[handleOff:])
		if handle == GaHandleEmpty || handle == GaHandleInvalid {
			continue
		}
		row := int(binary.LittleEndian.Uint32(slot.Data[equipIndexOff:])) - int(inventoryEquipIndexBase)
		if row >= 0 && row < len(slot.Inventory.CommonItems) && slot.Inventory.CommonItems[row].GaItemHandle == handle {
			rows[row] = struct{}{}
			continue
		}
		for i, item := range slot.Inventory.CommonItems {
			if item.GaItemHandle == handle {
				rows[i] = struct{}{}
			}
		}
	}
	return rows, nil
}

// EquipmentLinks lists the equipment, Quick Item and Pouch slots whose Inventory
// CommonItems row holds the item they reference.
type EquipmentLinks struct {
	equipment  []EquipmentSlotKind
	quickPouch []QuickPouchSlotKind
}

// LiveEquipmentLinks captures the working links before records are removed.
// Slots that are empty or already inconsistent are left out, and an unreadable
// layout yields none, so ClearBroken never touches them.
func LiveEquipmentLinks(slot *SaveSlot) EquipmentLinks {
	var links EquipmentLinks
	if _, err := EquippedInventoryHandles(slot); err != nil {
		return links
	}
	for kind := range equipmentSlotTable {
		if slot.equipmentLinkIsLive(kind) {
			links.equipment = append(links.equipment, kind)
		}
	}
	for kind := QuickPouchSlotQuick1; int(kind) < quickPouchSlotCount; kind++ {
		if slot.quickPouchLinkIsLive(kind) {
			links.quickPouch = append(links.quickPouch, kind)
		}
	}
	return links
}

// ClearBroken unequips every captured slot whose record is gone. The game does
// not drop such a link: it shows an empty slot only until it stores the next
// picked-up item in the freed row, which then appears equipped (seen in 1.17.2:
// a Rowa Fruit in a talisman slot). The caller owns the rollback.
func (links EquipmentLinks) ClearBroken(slot *SaveSlot) error {
	var equipment []EquipmentWrite
	for _, kind := range links.equipment {
		if !slot.equipmentLinkIsLive(kind) {
			equipment = append(equipment, EquipmentWrite{Slot: kind})
		}
	}
	var quickPouch []QuickPouchWrite
	for _, kind := range links.quickPouch {
		if !slot.quickPouchLinkIsLive(kind) {
			quickPouch = append(quickPouch, QuickPouchWrite{Slot: kind})
		}
	}
	if len(quickPouch) > 0 {
		if err := slot.WriteQuickPouch(quickPouch); err != nil {
			return fmt.Errorf("unequip removed items: %w", err)
		}
	}
	if len(equipment) == 0 {
		return nil
	}
	sort.Slice(equipment, func(i, j int) bool { return equipment[i].Slot < equipment[j].Slot })
	if err := slot.WriteEquipment(equipment); err != nil {
		return fmt.Errorf("unequip removed items: %w", err)
	}
	return nil
}

func (s *SaveSlot) equipmentLinkIsLive(kind EquipmentSlotKind) bool {
	equipIndexOff, _, handleOff, err := s.equipmentRepresentationOffsets(equipmentSlotTable[kind].index)
	return err == nil && s.rowHoldsHandle(equipIndexOff, handleOff)
}

func (s *SaveSlot) quickPouchLinkIsLive(kind QuickPouchSlotKind) bool {
	if s.EquippedSpellsOffset <= 0 {
		return false
	}
	pairOff, _ := quickPouchOffsets(s.EquippedSpellsOffset+DynEquipedSpells, 0, int(kind))
	return pairOff+8 <= len(s.Data) && s.rowHoldsHandle(pairOff+4, pairOff)
}

func (s *SaveSlot) rowHoldsHandle(equipIndexOff, handleOff int) bool {
	handle := binary.LittleEndian.Uint32(s.Data[handleOff:])
	if handle == GaHandleEmpty || handle == GaHandleInvalid {
		return false
	}
	row := int(binary.LittleEndian.Uint32(s.Data[equipIndexOff:])) - inventoryEquipIndexBase
	return row >= 0 && row < len(s.Inventory.CommonItems) && s.Inventory.CommonItems[row].GaItemHandle == handle
}
