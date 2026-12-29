package core

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"
)

const (
	replenishArrow      = uint32(0x02FAF080) // starts on
	replenishRuneArc    = uint32(0x400000BE) // starts on
	replenishGoldenRune = uint32(0x40000B54) // starts off
	replenishSmithing   = uint32(0x40002774) // starts off
	replenishFlask      = uint32(0x400003E9) // no switch
)

// replenishSlot returns a parsed slot whose saved list holds the given entries.
func replenishSlot(t *testing.T, entries ...AutoReplenishEntry) *SaveSlot {
	t.Helper()
	data := make([]byte, SlotSize)
	binary.LittleEndian.PutUint32(data, GaItemVersionBreak+1)
	magic := GaItemsStart + GaItemCountNew*GaRecordItem + DynPlayerData - 1
	copy(data[magic:], MagicPattern)
	slot := &SaveSlot{}
	if err := slot.Read(NewReader(data), ""); err != nil {
		t.Fatal(err)
	}
	enabled := map[uint32]bool{}
	for _, entry := range entries {
		enabled[entry.ItemID] = entry.Enabled
	}
	if err := SetAutoReplenish(slot, enabled); err != nil {
		t.Fatal(err)
	}
	return slot
}

func replenishList(t *testing.T, slot *SaveSlot) []AutoReplenishEntry {
	t.Helper()
	list, err := AutoReplenishList(slot)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestSetAutoReplenish_AddsMissingEntriesInOrder(t *testing.T) {
	slot := replenishSlot(t, AutoReplenishEntry{replenishRuneArc, true})
	storage, flags := slot.StorageBoxOffset, slot.EventFlagsOffset
	nextEquip, nextAcq := slot.Storage.nextEquipIndexOff, slot.Storage.nextAcqSortIdOff
	// Marks at the first section after the list and at the event flags.
	copy(slot.Data[storage:], "STORAGE")
	copy(slot.Data[flags:], "FLAGS")
	tail := bytes.Clone(slot.Data[DlcSectionOffset:])

	if err := SetAutoReplenish(slot, map[uint32]bool{replenishSmithing: true, replenishArrow: false, replenishRuneArc: false}); err != nil {
		t.Fatal(err)
	}
	want := []AutoReplenishEntry{{replenishArrow, false}, {replenishRuneArc, false}, {replenishSmithing, true}}
	if got := replenishList(t, slot); !slices.Equal(got, want) {
		t.Fatalf("list = %+v, want %+v", got, want)
	}
	const grown = 2 * autoReplenishEntrySize
	if slot.StorageBoxOffset != storage+grown || slot.EventFlagsOffset != flags+grown {
		t.Fatalf("offsets: storage 0x%X, flags 0x%X; want both moved by %d", slot.StorageBoxOffset, slot.EventFlagsOffset, grown)
	}
	if slot.Storage.nextEquipIndexOff != nextEquip+grown || slot.Storage.nextAcqSortIdOff != nextAcq+grown {
		t.Fatal("the storage counters did not move with the storage")
	}
	if !bytes.HasPrefix(slot.Data[slot.StorageBoxOffset:], []byte("STORAGE")) || !bytes.HasPrefix(slot.Data[slot.EventFlagsOffset:], []byte("FLAGS")) {
		t.Fatal("a later section lost its data")
	}
	if len(slot.Data) != SlotSize || !bytes.Equal(slot.Data[DlcSectionOffset:], tail) {
		t.Fatal("the DLC block or the hash moved")
	}
}

func TestSetAutoReplenish_ExistingEntryChangesOnlyItsValue(t *testing.T) {
	slot := replenishSlot(t, AutoReplenishEntry{replenishArrow, true}, AutoReplenishEntry{replenishRuneArc, true})
	before := bytes.Clone(slot.Data)
	if err := SetAutoReplenish(slot, map[uint32]bool{replenishRuneArc: false}); err != nil {
		t.Fatal(err)
	}
	changed := 0
	for i := range before {
		if before[i] != slot.Data[i] {
			changed++
		}
	}
	if changed != 1 {
		t.Fatalf("%d bytes changed, want 1", changed)
	}
}

func TestSetAutoReplenish_RefusesWithoutChanges(t *testing.T) {
	t.Run("item without a switch", func(t *testing.T) {
		slot := replenishSlot(t)
		before := bytes.Clone(slot.Data)
		if err := SetAutoReplenish(slot, map[uint32]bool{replenishRuneArc: true, replenishFlask: true}); err == nil {
			t.Fatal("accepted a flask")
		}
		if !bytes.Equal(before, slot.Data) {
			t.Fatal("the slot changed")
		}
	})
	t.Run("impossible entry count", func(t *testing.T) {
		slot := replenishSlot(t)
		start, _, err := autoReplenishBounds(slot)
		if err != nil {
			t.Fatal(err)
		}
		binary.LittleEndian.PutUint32(slot.Data[start-4:], 0xFFFFFFFF)
		before := bytes.Clone(slot.Data)
		if err := SetAutoReplenish(slot, map[uint32]bool{replenishRuneArc: true}); err == nil {
			t.Fatal("accepted a broken list")
		}
		if !bytes.Equal(before, slot.Data) {
			t.Fatal("the slot changed")
		}
	})
	t.Run("empty slot", func(t *testing.T) {
		if err := SetAutoReplenish(&SaveSlot{}, map[uint32]bool{replenishRuneArc: true}); err == nil {
			t.Fatal("accepted an empty slot")
		}
	})
}

func TestAutoReplenishState_SavedValueThenGameDefault(t *testing.T) {
	state, err := AutoReplenishState(replenishSlot(t, AutoReplenishEntry{replenishRuneArc, false}))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		itemID      uint32
		enabled, ok bool
	}{
		{replenishRuneArc, false, true},
		{replenishArrow, true, true},
		{replenishGoldenRune, false, true},
		{replenishFlask, false, false},
	} {
		if enabled, ok := state(tc.itemID); enabled != tc.enabled || ok != tc.ok {
			t.Errorf("0x%08X = %v, %v; want %v, %v", tc.itemID, enabled, ok, tc.enabled, tc.ok)
		}
	}
}
