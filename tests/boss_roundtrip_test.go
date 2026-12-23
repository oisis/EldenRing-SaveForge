package tests

import (
	"slices"
	"testing"

	"github.com/oisis/EldenRing-SaveForge/backend/db"
	"github.com/oisis/EldenRing-SaveForge/backend/db/data"
)

// Every boss is killed, saved, reloaded, respawned, saved and reloaded again,
// on both platforms. Rewards and other kept flags must survive the respawn.
func TestBossKillAndRespawnRoundtrip(t *testing.T) {
	// Morgott's kill also sets Margit's state, which a respawn of Margit clears.
	state := map[uint32]bool{}
	for _, boss := range data.Bosses {
		for _, f := range boss.State {
			state[f] = true
		}
	}
	for name, path := range map[string]string{
		"pc.sl2":  pcEditedSavePath,
		"ps4.dat": "../tmp/save/oisisk_ps4.dat",
	} {
		t.Run(name, func(t *testing.T) {
			save := loadTestSave(t, path)
			idx := findActiveSlot(t, save)
			for _, defeated := range []bool{true, false} {
				slot := &save.Slots[idx]
				flags := slot.Data[slot.EventFlagsOffset:]
				for id := range data.Bosses {
					if err := db.SetBossDefeated(flags, id, defeated); err != nil {
						t.Fatal(err)
					}
				}
				save = saveTmpAndReload(t, save, "boss_roundtrip_"+name)
				slot = &save.Slots[idx]
				flags = slot.Data[slot.EventFlagsOffset:]
				for id, boss := range data.Bosses {
					dead, partial, err := db.BossState(flags, id)
					if err != nil || dead != defeated || partial {
						t.Errorf("%s (%d): dead=%v partial=%v err=%v, want dead=%v", boss.Name, id, dead, partial, err, defeated)
					}
					for _, f := range boss.Extra {
						revived := !defeated && slices.Contains(boss.Revive, f)
						if on, _ := db.GetEventFlag(flags, f); on == revived && !state[f] {
							t.Errorf("%s (%d): flag %d is %v", boss.Name, id, f, on)
						}
					}
				}
			}
		})
	}
}
