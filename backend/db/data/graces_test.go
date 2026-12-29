package data

import "testing"

// Castle Sol Main Gate is the castle's entrance grace, not a boss-arena grace.
// The boss (Commander Niall) sits at Castle Sol Rooftop, which stays boss-arena.
func TestCastleSolMainGateIsNormalGrace(t *testing.T) {
	mainGate, ok := Graces[0x00012AEA]
	if !ok {
		t.Fatal("Castle Sol Main Gate grace 0x00012AEA missing")
	}
	if mainGate.BossArena {
		t.Errorf("Castle Sol Main Gate should be a normal grace, got BossArena=true")
	}

	if rooftop := Graces[0x00012AEC]; !rooftop.BossArena {
		t.Errorf("Castle Sol Rooftop should remain a boss-arena grace")
	}
}

// Unlock All skips boss-arena graces by default, so an ordinary grace marked as
// one stays locked. These three are reached without the fight they were tied to,
// or have no boss at all; the graces inside the arenas next to them keep the mark.
func TestOrdinaryGracesAreNotBossArena(t *testing.T) {
	for _, tc := range []struct {
		id    uint32
		name  string
		arena bool
	}{
		{71224, "Ancestral Woods (Siofra River)", false},
		{73902, "Ruin-Strewn Precipice Overlook (Altus Plateau)", false},
		{76215, "Slumbering Wolf's Shack (Liurnia West)", false},
		{71221, "Mimic Tear (Siofra River)", true},
		{73900, "Magma Wyrm (Liurnia North)", true},
	} {
		g, ok := Graces[tc.id]
		if !ok || g.Name != tc.name {
			t.Errorf("grace %d = %q, want %q", tc.id, g.Name, tc.name)
			continue
		}
		if g.BossArena != tc.arena {
			t.Errorf("%s: BossArena = %v, want %v", tc.name, g.BossArena, tc.arena)
		}
	}
}
