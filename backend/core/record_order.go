package core

import (
	"encoding/binary"
	"fmt"
	"slices"
)

// OrderRecords puts the given CommonItems records in the given acquisition
// order. rows are physical rows, first record first. Only acquisition indices
// move, and only among these records, so equipment references to physical rows
// and the place of every other record stay as they are.
//
// A held record keeps its own "new" mark (the low bit of its index), so each
// record receives a sort bucket and not another record's whole index.
func OrderRecords(slot *SaveSlot, storage bool, rows []int) error {
	if slot == nil {
		return fmt.Errorf("OrderRecords: nil slot")
	}
	if len(rows) < 2 {
		return nil
	}
	start, capacity := slot.MagicOffset+InvStartFromMagic, CommonItemCount
	if storage {
		if slot.StorageBoxOffset <= 0 {
			return fmt.Errorf("OrderRecords: storage section not parsed")
		}
		start, capacity = slot.StorageBoxOffset+StorageHeaderSkip, StorageCommonCount
	}

	listRow := make(map[int]int, len(rows))
	if storage {
		for i, row := range StorageRecordRows(slot) {
			if row >= 0 {
				listRow[row] = i
			}
		}
	} else {
		for i := range slot.Inventory.CommonItems {
			listRow[i] = i
		}
	}
	list := slot.Inventory.CommonItems
	if storage {
		list = slot.Storage.CommonItems
	}

	seen := make(map[int]bool, len(rows))
	own := make([]uint32, len(rows))
	for i, row := range rows {
		off := start + row*InvRecordLen
		if row < 0 || row >= capacity || off+InvRecordLen > len(slot.Data) {
			return fmt.Errorf("OrderRecords: row %d out of range", row)
		}
		if seen[row] {
			return fmt.Errorf("OrderRecords: row %d listed twice", row)
		}
		seen[row] = true
		handle := binary.LittleEndian.Uint32(slot.Data[off:])
		if handle == GaHandleEmpty || handle == GaHandleInvalid {
			return fmt.Errorf("OrderRecords: row %d is empty", row)
		}
		if at, ok := listRow[row]; !ok || at >= len(list) || list[at].GaItemHandle != handle {
			return fmt.Errorf("OrderRecords: row %d differs from the parsed record list", row)
		}
		own[i] = binary.LittleEndian.Uint32(slot.Data[off+8:])
	}

	sorted := slices.Clone(own)
	slices.Sort(sorted)
	uniqueBuckets := true
	for i := 1; i < len(sorted); i++ {
		if sorted[i]>>1 == sorted[i-1]>>1 {
			uniqueBuckets = false
			break
		}
	}

	highest := uint32(0)
	for i, row := range rows {
		index := sorted[i]
		if uniqueBuckets && !storage {
			index = sorted[i]&^1 | own[i]&1
		}
		binary.LittleEndian.PutUint32(slot.Data[start+row*InvRecordLen+8:], index)
		list[listRow[row]].Index = index
		highest = max(highest, index)
	}
	// The highest bucket may have gained a "new" mark it did not have.
	if !storage && highest >= slot.Inventory.NextAcquisitionSortId {
		slot.Inventory.NextAcquisitionSortId = highest + 1
		if slot.Inventory.nextAcqSortIdOff > 0 {
			writeInventoryAcquisitionCounter(slot)
		}
	}
	return nil
}
