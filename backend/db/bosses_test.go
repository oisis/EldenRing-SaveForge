package db

import (
	"bytes"
	"slices"
	"testing"

	"github.com/oisis/EldenRing-SaveForge/backend/db/data"
)

const bossTestFlagBytes = 14667 * 125

func mustFlag(t *testing.T, flags []byte, id uint32, want bool) {
	t.Helper()
	got, err := GetEventFlag(flags, id)
	if err != nil {
		t.Fatalf("GetEventFlag(%d): %v", id, err)
	}
	if got != want {
		t.Errorf("flag %d = %v, want %v", id, got, want)
	}
}

func mustSet(t *testing.T, flags []byte, ids ...uint32) {
	t.Helper()
	for _, id := range ids {
		if err := SetEventFlag(flags, id, true); err != nil {
			t.Fatalf("SetEventFlag(%d): %v", id, err)
		}
	}
}

func TestSetBossDefeatedWritesAndRespawnsEveryBoss(t *testing.T) {
	for id, b := range data.Bosses {
		flags := make([]byte, bossTestFlagBytes)
		mustSet(t, flags, b.Clear...)
		if err := SetBossDefeated(flags, id, true); err != nil {
			t.Fatalf("%s: %v", b.Name, err)
		}
		for _, f := range append(append([]uint32(nil), b.State...), b.Extra...) {
			mustFlag(t, flags, f, true)
		}
		for _, f := range b.Clear {
			mustFlag(t, flags, f, false)
		}
		if defeated, partial, err := BossState(flags, id); err != nil || !defeated || partial {
			t.Errorf("%s after kill: defeated=%v partial=%v err=%v", b.Name, defeated, partial, err)
		}

		if err := SetBossDefeated(flags, id, false); err != nil {
			t.Fatalf("%s respawn: %v", b.Name, err)
		}
		for _, f := range b.State {
			mustFlag(t, flags, f, false)
		}
		for _, f := range b.Revive {
			mustFlag(t, flags, f, false)
		}
		for _, f := range b.Extra {
			mustFlag(t, flags, f, !slices.Contains(b.Revive, f))
		}
		if defeated, partial, _ := BossState(flags, id); defeated || partial {
			t.Errorf("%s after respawn: defeated=%v partial=%v", b.Name, defeated, partial)
		}
	}
}

// SaveForge up to 1.9.0 wrote the 9xxx flag alone. The boss is alive then.
func TestBossStateReportsOldPartialKill(t *testing.T) {
	flags := make([]byte, bossTestFlagBytes)
	mustSet(t, flags, 9101)
	if defeated, partial, err := BossState(flags, 9101); err != nil || defeated || !partial {
		t.Fatalf("defeated=%v partial=%v err=%v, want alive and partial", defeated, partial, err)
	}
	if err := SetBossDefeated(flags, 9101, true); err != nil {
		t.Fatal(err)
	}
	if defeated, partial, _ := BossState(flags, 9101); !defeated || partial {
		t.Errorf("a new kill must complete the state: defeated=%v partial=%v", defeated, partial)
	}
}

func TestSetBossDefeatedMovesQuestOnlyFromMeasuredState(t *testing.T) {
	early := make([]byte, bossTestFlagBytes)
	mustSet(t, early, 3905)
	if err := SetBossDefeated(early, 9101, true); err != nil {
		t.Fatal(err)
	}
	mustFlag(t, early, 3905, false)
	mustFlag(t, early, 3907, true)

	// A quest that is further along keeps its state.
	late := make([]byte, bossTestFlagBytes)
	mustSet(t, late, 3909)
	if err := SetBossDefeated(late, 9101, true); err != nil {
		t.Fatal(err)
	}
	mustFlag(t, late, 3909, true)
	mustFlag(t, late, 3907, false)
}

// Without these flags the game plays the falling star cutscene on the next load
// and moves the player to Radahn's arena.
func TestRadahnKillMarksFallingStarAsSeen(t *testing.T) {
	flags := make([]byte, bossTestFlagBytes)
	if err := SetBossDefeated(flags, 9130, true); err != nil {
		t.Fatal(err)
	}
	for _, f := range []uint32{310, 910, 9410, 9412, 9413, 9414, 9415, 9416, 9417, 1252380710, 1252380720} {
		mustFlag(t, flags, f, true)
	}
}

// While a character is dead in its own quest, the game marks the boss as dead
// again on the next load, so a respawn must clear that too.
func TestRespawnRevivesQuestCharacters(t *testing.T) {
	for id, dead := range map[uint32][]uint32{
		9232:     {3683},
		20010761: {4399, 4419, 4439, 4459, 4479, 4579, 4902, 20019255, 20019257},
	} {
		flags := make([]byte, bossTestFlagBytes)
		mustSet(t, flags, 3682)
		if err := SetBossDefeated(flags, id, true); err != nil {
			t.Fatal(err)
		}
		for _, f := range dead {
			mustFlag(t, flags, f, true)
		}
		if err := SetBossDefeated(flags, id, false); err != nil {
			t.Fatal(err)
		}
		for _, f := range dead {
			mustFlag(t, flags, f, false)
		}
	}
}

// A respawn of Rykard says nothing about Patches, whose quest he only ended.
func TestRespawnLeavesOtherCharactersQuestAlone(t *testing.T) {
	flags := make([]byte, bossTestFlagBytes)
	mustSet(t, flags, 3680, 3685)
	for _, defeated := range []bool{true, false} {
		if err := SetBossDefeated(flags, 9122, defeated); err != nil {
			t.Fatal(err)
		}
	}
	mustFlag(t, flags, 3683, true)
}

// After a respawn the game sets the 1xxx flag again on load, and the boss stands.
func TestBossStateOfRespawnedBossAfterGameLoad(t *testing.T) {
	flags := make([]byte, bossTestFlagBytes)
	for _, defeated := range []bool{true, false} {
		if err := SetBossDefeated(flags, 9101, defeated); err != nil {
			t.Fatal(err)
		}
	}
	mustSet(t, flags, 1101)
	if dead, partial, err := BossState(flags, 9101); err != nil || dead || partial {
		t.Errorf("dead=%v partial=%v err=%v, want a living boss", dead, partial, err)
	}
	mustSet(t, flags, 9101)
	if dead, partial, err := BossState(flags, 9101); err != nil || dead || !partial {
		t.Errorf("dead=%v partial=%v err=%v, want an incomplete kill", dead, partial, err)
	}
}

// Without 118 the game starts the scene after Maliketh's death again.
func TestMalikethKillMarksHisSceneAsSeen(t *testing.T) {
	flags := make([]byte, bossTestFlagBytes)
	if err := SetBossDefeated(flags, 9116, true); err != nil {
		t.Fatal(err)
	}
	mustFlag(t, flags, 118, true)
	mustFlag(t, flags, 300, true)
}

// Patches, once met in Volcano Manor, survives Rykard and moves on to the
// Shaded Castle (state 3680 with 3692 in a real save).
func TestRykardKillEndsPatchesQuestOnlyBeforeItStarts(t *testing.T) {
	unmet := make([]byte, bossTestFlagBytes)
	mustSet(t, unmet, 3680, 3685)
	if err := SetBossDefeated(unmet, 9122, true); err != nil {
		t.Fatal(err)
	}
	mustFlag(t, unmet, 3680, false)
	mustFlag(t, unmet, 3683, true)
	mustFlag(t, unmet, 3685, true)

	for _, progress := range []uint32{3687, 3688, 3689, 3692} {
		met := make([]byte, bossTestFlagBytes)
		mustSet(t, met, 3680, progress)
		if err := SetBossDefeated(met, 9122, true); err != nil {
			t.Fatal(err)
		}
		mustFlag(t, met, 3680, true)
		mustFlag(t, met, 3683, false)
		mustFlag(t, met, progress, true)
	}
}

func TestSetBossDefeatedCountsShardbearers(t *testing.T) {
	flags := make([]byte, bossTestFlagBytes)
	for n, id := range []uint32{9101, 9130, 9118} { // Godrick, Radahn, Rennala
		if err := SetBossDefeated(flags, id, true); err != nil {
			t.Fatal(err)
		}
		for i := 1; i <= 7; i++ {
			mustFlag(t, flags, data.ShardbearerCountBaseFlag+uint32(i), i <= n+1)
		}
	}
	// A boss without a Great Rune does not count.
	if err := SetBossDefeated(flags, 9117, true); err != nil {
		t.Fatal(err)
	}
	mustFlag(t, flags, 184, false)
}

func TestMorgottKillIncludesMargitButRespawnDoesNot(t *testing.T) {
	flags := make([]byte, bossTestFlagBytes)
	if err := SetBossDefeated(flags, 9104, true); err != nil {
		t.Fatal(err)
	}
	if defeated, partial, _ := BossState(flags, 9100); !defeated || partial {
		t.Errorf("Margit after Morgott's death: defeated=%v partial=%v", defeated, partial)
	}
	if err := SetBossDefeated(flags, 9104, false); err != nil {
		t.Fatal(err)
	}
	if defeated, _, _ := BossState(flags, 9100); !defeated {
		t.Error("respawning Morgott must not respawn Margit")
	}
}

func TestSetBossDefeatedErrorsChangeNothing(t *testing.T) {
	flags := make([]byte, bossTestFlagBytes)
	if err := SetBossDefeated(flags, 171, true); err == nil {
		t.Error("an unknown boss must be rejected")
	}
	short := make([]byte, 4000)
	before := append([]byte(nil), short...)
	if err := SetBossDefeated(short, 9101, true); err == nil {
		t.Error("a flag outside the save must be rejected")
	}
	if !bytes.Equal(short, before) {
		t.Error("a rejected kill changed the save")
	}
}

// A new journey clears the kill flags but keeps the 61xxx record. Such a boss
// is simply alive.
func TestBossStateIgnoresRecordFromEarlierJourney(t *testing.T) {
	flags := make([]byte, bossTestFlagBytes)
	mustSet(t, flags, 61101)
	if defeated, partial, err := BossState(flags, 9101); err != nil || defeated || partial {
		t.Errorf("defeated=%v partial=%v err=%v, want a clean living boss", defeated, partial, err)
	}
	mustSet(t, flags, 10000800, 1101, 9101)
	if err := SetBossDefeated(flags, 9101, false); err != nil {
		t.Fatal(err)
	}
	mustFlag(t, flags, 61101, true)
}
