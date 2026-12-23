package db

import (
	"fmt"

	"github.com/oisis/EldenRing-SaveForge/backend/db/data"
)

// BossState reports whether a boss is dead in the game's sense and whether its
// flags are inconsistent. Only the kill flag decides if the boss is gone; saves
// edited by SaveForge up to 1.9.0 have the 9xxx flag without it. A 1xxx flag of
// a living boss is normal: the game sets it again on load from the 61xxx record.
func BossState(flags []byte, id uint32) (defeated, partial bool, err error) {
	_, boss, ok := data.LookupBoss(id)
	if !ok {
		return false, false, fmt.Errorf("unknown boss %d", id)
	}
	if defeated, err = GetEventFlag(flags, boss.KillFlag); err != nil {
		return false, false, err
	}
	for _, f := range boss.State {
		v, err := GetEventFlag(flags, f)
		if err != nil {
			return false, false, err
		}
		if v != defeated && (defeated || f/1000 != 1) {
			partial = true
		}
	}
	return defeated, partial, nil
}

// BossFlagIDs lists every event flag SetBossDefeated can change for a boss.
func BossFlagIDs(id uint32) []uint32 {
	_, boss, ok := data.LookupBoss(id)
	if !ok {
		return nil
	}
	ids := append([]uint32(nil), boss.State...)
	ids = append(ids, boss.Extra...)
	ids = append(ids, boss.Clear...)
	ids = append(ids, boss.Revive...)
	for _, q := range boss.Quest {
		ids = append(ids, q.From...)
		ids = append(ids, q.To)
	}
	for f := data.ShardbearerFirstFlag; f <= data.ShardbearerLastFlag; f++ {
		ids = append(ids, data.ShardbearerCountBaseFlag+f-data.ShardbearerFirstFlag+1)
	}
	return ids
}

// SetBossDefeated writes what the game writes when the boss dies, or clears
// the boss's own state so that it returns. A respawn keeps rewards, unlocks and
// quest progress, except the quest flags that say the boss itself is dead. Every flag is resolved first, so an error changes nothing.
func SetBossDefeated(flags []byte, id uint32, defeated bool) error {
	_, boss, ok := data.LookupBoss(id)
	if !ok {
		return fmt.Errorf("unknown boss %d", id)
	}
	for _, f := range BossFlagIDs(id) {
		if _, err := GetEventFlag(flags, f); err != nil {
			return fmt.Errorf("boss %d, flag %d: %w", id, f, err)
		}
	}
	for _, q := range boss.Quest {
		if _, err := GetEventFlag(flags, q.With); err != nil {
			return fmt.Errorf("boss %d, flag %d: %w", id, q.With, err)
		}
	}

	set := func(ids []uint32, value bool) error {
		for _, f := range ids {
			if err := SetEventFlag(flags, f, value); err != nil {
				return fmt.Errorf("boss %d, flag %d: %w", id, f, err)
			}
		}
		return nil
	}

	if !defeated {
		if err := set(boss.State, false); err != nil {
			return err
		}
		return set(boss.Revive, false)
	}
	if err := set(boss.State, true); err != nil {
		return err
	}
	if err := set(boss.Extra, true); err != nil {
		return err
	}
	if err := set(boss.Clear, false); err != nil {
		return err
	}
	for _, q := range boss.Quest {
		if q.With != 0 {
			if on, err := GetEventFlag(flags, q.With); err != nil {
				return err
			} else if !on {
				continue
			}
		}
		move := false
		for _, from := range q.From {
			on, err := GetEventFlag(flags, from)
			if err != nil {
				return err
			}
			move = move || on
		}
		if !move {
			continue
		}
		if err := set(q.From, false); err != nil {
			return err
		}
		if err := set([]uint32{q.To}, true); err != nil {
			return err
		}
	}
	return setShardbearerCount(flags)
}

// setShardbearerCount raises the game's "at least n shardbearers are dead"
// flags to match the Great Rune holders already marked as dead.
func setShardbearerCount(flags []byte) error {
	next := data.ShardbearerCountBaseFlag + 1
	for f := data.ShardbearerFirstFlag; f <= data.ShardbearerLastFlag; f++ {
		on, err := GetEventFlag(flags, f)
		if err != nil {
			return err
		}
		if !on {
			continue
		}
		if err := SetEventFlag(flags, next, true); err != nil {
			return err
		}
		next++
	}
	return nil
}
