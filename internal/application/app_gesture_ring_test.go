package application

import (
	"encoding/binary"
	"slices"
	"testing"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
	"github.com/oisis/EldenRing-SaveForge/backend/db"
	"github.com/oisis/EldenRing-SaveForge/backend/db/data"
)

const (
	ringTestSpells  = 0x2000
	ringTestStorage = 0x3000
	ringTestFlags   = 0x20000
	ringTestQuick   = ringTestSpells + core.DynEquipedSpells + core.DynEquipedItems
)

// ringSlot is a slot with the given gesture list and quick slots.
func ringSlot(quick []uint32, list ...uint32) *core.SaveSlot {
	slot := buildTorrentApplyFixture(100, core.HorseStateDead)
	slot.EquippedSpellsOffset = ringTestSpells
	slot.StorageBoxOffset = ringTestStorage
	slot.EventFlagsOffset = ringTestFlags
	full := make([]uint32, 64)
	for i := range full {
		full[i] = data.GestureEmptySentinel
	}
	copy(full, list)
	writeGestureSlots(slot.Data, ringTestStorage+core.DynStorageBox, full)
	for i, v := range quick {
		binary.LittleEndian.PutUint32(slot.Data[ringTestQuick+i*4:], v)
	}
	return slot
}

func ringList(slot *core.SaveSlot) []uint32 {
	return readGestureSlots(slot.Data, ringTestStorage+core.DynStorageBox)
}

func ringTarget(slot *core.SaveSlot) (RepairApplyTarget, bool) {
	for _, iss := range core.ScanRepairIssues(0, slot) {
		if iss.Key.Code == core.RepairCodeDuplicateRingGesture {
			return RepairApplyTarget{IssueID: iss.IssueID, Key: iss.Key, Fingerprint: iss.Fingerprint, SelectedAction: iss.DefaultAction}, true
		}
	}
	return RepairApplyTarget{}, false
}

func TestUnlockGestures_NeverAddsTheSecondCopy(t *testing.T) {
	for _, tc := range []struct {
		name       string
		have, want uint32
	}{
		{"pre-order ring first", 217, 219},
		{"co-op ring first", 219, 217},
		{"ring of Miquella", 227, 233},
	} {
		t.Run(tc.name, func(t *testing.T) {
			slot := ringSlot(nil, tc.have)
			if err := applyBulkGesturesUnlocked(slot, []uint32{tc.want, 1}, true); err != nil {
				t.Fatal(err)
			}
			if got := ringList(slot); slices.Contains(got, tc.want) || !slices.Contains(got, tc.have) || !slices.Contains(got, 1) {
				t.Errorf("bulk unlock list = %v", got)
			}
			before := slices.Clone(slot.Data)
			if err := applyGestureUnlocked(slot, tc.want, true); err == nil {
				t.Error("single unlock of the second copy must fail")
			}
			if !slices.Equal(before, slot.Data) {
				t.Error("a rejected unlock changed the slot")
			}
		})
	}
}

func TestUnlockGestures_RingStillUnlocksAlone(t *testing.T) {
	slot := ringSlot(nil, 1, 216, 218)
	if err := applyGestureUnlocked(slot, 219, true); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(ringList(slot), 219) {
		t.Error("The Ring was not unlocked")
	}
}

func TestRepairDuplicateRing_KeepsPreOrderCopy(t *testing.T) {
	slot := ringSlot([]uint32{0, 218, 40}, 1, 217, 219, 220)
	target, found := ringTarget(slot)
	if !found {
		t.Fatal("the duplicate was not reported")
	}
	if res := applyRepairActionToSlot(slot, 0, target); res.Outcome != repairOutcomeApplied {
		t.Fatalf("outcome = %s: %s", res.Outcome, res.Message)
	}
	if got := ringList(slot)[:4]; !slices.Equal(got, []uint32{1, 217, 218, 220}) {
		t.Errorf("list = %v, want the co-op copy locked", got)
	}
	for i, want := range []uint32{0, 216, 40} {
		if got := binary.LittleEndian.Uint32(slot.Data[ringTestQuick+i*4:]); got != want {
			t.Errorf("quick slot %d = %d, want %d", i, got, want)
		}
	}
}

func TestRepairDuplicateRing_LockedEntryAlreadyInList(t *testing.T) {
	slot := ringSlot(nil, 217, 218, 219)
	if err := core.RepairDuplicateRingGesture(slot); err != nil {
		t.Fatal(err)
	}
	if got := ringList(slot)[:3]; !slices.Equal(got, []uint32{217, 218, data.GestureEmptySentinel}) {
		t.Errorf("list = %v, want one locked entry", got)
	}
}

func TestScanDuplicateRing_IgnoresHealthyState(t *testing.T) {
	earned := ringSlot(nil, 217, 219)
	if err := db.SetEventFlag(earned.Data[ringTestFlags:], data.GestureRingCoopFlag, true); err != nil {
		t.Fatal(err)
	}
	for name, slot := range map[string]*core.SaveSlot{
		"pre-order only":            ringSlot(nil, 1, 217, 218),
		"co-op only":                ringSlot(nil, 1, 216, 219),
		"ring and ring of Miquella": ringSlot(nil, 217, 227),
		"co-op copy earned in game": earned,
	} {
		if _, found := ringTarget(slot); found {
			t.Errorf("%s: reported as a duplicate", name)
		}
		if err := core.RepairDuplicateRingGesture(slot); err == nil {
			t.Errorf("%s: the repair must refuse", name)
		}
	}
}
