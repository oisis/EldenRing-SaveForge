package data

import "testing"

// Every measured flag must be usable: a boss without a kill flag stays alive in
// the game, and a State flag shared by two bosses would respawn both.
func TestBossesDataIsConsistent(t *testing.T) {
	const measuredEncounters = 211
	if len(Bosses) != measuredEncounters {
		t.Fatalf("bosses = %d, want %d", len(Bosses), measuredEncounters)
	}

	owner := map[uint32]uint32{}
	names := map[string]uint32{}
	for id, b := range Bosses {
		if b.KillFlag == 0 {
			t.Errorf("boss %d (%s) has no kill flag", id, b.Name)
		}
		seen := map[uint32]string{}
		for group, flags := range map[string][]uint32{"State": b.State, "Extra": b.Extra, "Clear": b.Clear} {
			for _, f := range flags {
				if other, dup := seen[f]; dup {
					t.Errorf("boss %d: flag %d is in %s and %s", id, f, other, group)
				}
				seen[f] = group
			}
		}
		if seen[b.KillFlag] != "State" {
			t.Errorf("boss %d: kill flag %d is not in State", id, b.KillFlag)
		}
		if seen[id] != "State" {
			t.Errorf("boss %d: ID is not in State", id)
		}
		for _, f := range b.State {
			if other, taken := owner[f]; taken {
				t.Errorf("flag %d belongs to bosses %d and %d", f, other, id)
			}
			owner[f] = id
		}
		for _, q := range b.Quest {
			if len(q.From) == 0 || q.To == 0 {
				t.Errorf("boss %d has an incomplete quest step %+v", id, q)
			}
			if seen[q.To] != "" {
				t.Errorf("boss %d: quest state %d is also written unconditionally", id, q.To)
			}
		}
		key := b.Region + "/" + b.Name
		if other, dup := names[key]; dup {
			t.Errorf("bosses %d and %d are both shown as %q", other, id, key)
		}
		names[key] = id
	}
}

func TestLookupBossAcceptsIDAndKillFlag(t *testing.T) {
	for _, flag := range []uint32{9101, 10000800} {
		id, b, ok := LookupBoss(flag)
		if !ok || id != 9101 || b.KillFlag != 10000800 {
			t.Errorf("LookupBoss(%d) = %d, %d, %v", flag, id, b.KillFlag, ok)
		}
	}
	if _, _, ok := LookupBoss(171); ok {
		t.Error("an Extra flag must not identify a boss")
	}
}
