package data

import "testing"

func TestGraceBonfireIDs_OnePerGrace(t *testing.T) {
	if len(GraceBonfireIDs) != len(Graces) {
		t.Errorf("got %d bonfire IDs for %d graces", len(GraceBonfireIDs), len(Graces))
	}
	seen := make(map[uint32]uint32)
	for grace := range Graces {
		id := GraceBonfireIDs[grace]
		if id == 0 {
			t.Errorf("grace %d has no bonfire ID", grace)
		}
		if other, dup := seen[id]; dup {
			t.Errorf("graces %d and %d share bonfire ID %d", grace, other, id)
		}
		seen[id] = grace
	}
	// Church of Elleh, confirmed by LastRestedGrace (ID + 1000) in real saves.
	if got := GraceBonfireIDs[76100]; got != 1042361950 {
		t.Errorf("Church of Elleh = %d, want 1042361950", got)
	}
}
