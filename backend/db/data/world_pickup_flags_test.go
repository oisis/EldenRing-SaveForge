package data

import "testing"

// The game records "About *" notes in TutorialData and never sets a pickup flag
// for them; an ordinary note does have one.
func TestWorldPickupFlagID_NoFlagsForTutorialNotes(t *testing.T) {
	for id := uint32(0x4000238C); id <= 0x400023C1; id++ {
		if flag, ok := WorldPickupFlagID[id]; ok {
			t.Errorf("0x%08X: flag %d is mapped, but the game never sets it", id, flag)
		}
	}
	if got := WorldPickupFlagID[0x400021FE]; got != 69620 { // Note: Flask of Wondrous Physick
		t.Errorf("note flag = %d, want 69620", got)
	}
}
