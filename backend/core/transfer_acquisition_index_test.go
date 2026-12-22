package core

import "testing"

// A record the player takes out of the chest gets the next free bucket with the
// "new" bit clear (game 1.17.2: held counter 158 -> Index 316).
func TestAssignDestIndex_InventoryUsesNextFreeBucketMarkedAsSeen(t *testing.T) {
	for _, tc := range []struct{ mark, want uint32 }{
		{316, 316},
		{315, 316}, // highest index 314: bucket 157 is taken
		{InvEquipReservedMax, InvEquipReservedMax},
		{InvEquipReservedMax + 1, InvEquipReservedMax + 2}, // highest index 432: bucket 216 is taken
	} {
		slot := &SaveSlot{}
		slot.Inventory.NextAcquisitionSortId = tc.mark
		if got := assignDestIndex(slot, containerInventory); got != tc.want {
			t.Errorf("mark %d: assigned Index = %d, want %d", tc.mark, got, tc.want)
		}
	}
}
