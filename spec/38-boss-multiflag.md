# 38 — Boss kill and respawn

> **Type**: Behavior spec
> **Status**: ✅ Implemented
> **Code**: `backend/db/data/bosses.go`, `backend/db/bosses.go`, `internal/application/app_world.go`, `frontend/src/components/WorldTab.tsx`

---

## What a kill writes

A boss has one kill flag that decides whether it stands in its arena. The 9xxx
flag that SaveForge wrote alone up to 1.9.0 is a copy, so the boss stayed alive.
Each entry in `data.Bosses` now holds five groups of flags:

| Group | Contents | Kill | Respawn |
|-------|----------|------|---------|
| `State` | kill flag, 9xxx, 1xxx | set | cleared |
| `Extra` | 61xxx record, 93xx, reward taken, unlocks, story and character flags | set | kept |
| `Clear` | flags the game turns off on the kill | cleared | kept |
| `Quest` | character quest steps, `From` to `To` | conditional | kept |
| `Revive` | quest flags that say the boss is dead as a character | set by the groups above | cleared |

100 of the 211 encounters have no 9xxx flag. Their ID is the kill flag. The other
111 use their 9xxx flag as ID, because saved presets store it.

### Quest steps

The quest states of one character exclude each other. Kenneth Haight, for
example, is in one of 3905, 3907 or 3909. A kill moves the character only from the
state in which the game was seen to move them. A quest that is further along stays
as it is.

### Great Rune holders

Flags 171 to 177 mark the seven Great Rune holders as dead. Flags 181 to 187 say
how many are dead: 180+n is on when at least n are. The count is computed after
each kill.

### Rewards

The game marks the reward as taken (5xxxxx and 400xxx flags) when the boss dies,
and so does SaveForge. The item is not added to the inventory. The tab says so.

## Special cases

- Morgott's death also marks Margit as dead. A respawn of Morgott does not bring
  Margit back.
- Maliketh's death also sets 118 (the scene after the fight has been played).
  Without it the game started that scene about a minute after loading, and closed.
- Maliketh's death turns Leyndell into the Ashen Capital. The app asks first, and a
  respawn does not undo it.
- Radahn's death is followed by the falling star cutscene, which sets more flags
  (310, 910, 9410, 9413, 9415 to 9417, 1252380710, 1252380720, 1052389200). A kill
  writes them too. Without them the game moved the player to Radahn's arena on every
  load and played the cutscene.
- The Fire Giant has two kill flags, 1252520800 and 1052520800. The first one
  decides.
- Patches and the allies of Leda are bosses and quest characters at once. While
  their quest says they are dead, the game marks the boss as dead again on the
  next load. A respawn therefore clears 3683 for Patches and 4399, 4419,
  4439, 4459, 4479 and 4579 for Leda's group, plus 4902 (sets the kill flag
  again), 20019255 and 20019257 (without them Leda speaks before the fight).
- Rykard's death ends the Patches quest only for a character who has not met
  Patches yet (3680 with 3685). Later in the quest Patches survives.
- 61xxx is a permanent record. A new journey clears `State` and keeps 61xxx, so it
  does not take part in the check below.

## Incomplete state

`BossState` reports a boss as dead when its kill flag is set, and as partial when
another `State` flag disagrees. This is what a kill by SaveForge 1.9.0 or older
looks like. The tab marks such a boss as "Incomplete", and both Kill and Respawn
repair it.

A 1xxx flag of a living boss does not count as partial. After a respawn the game
sets it again on load, because the 61xxx record is still there.

## Writes

`SetBossesDefeated` checks every flag of every boss first. A bad ID or a flag
outside the save rejects the whole request. A bulk action is one undo step.
Presets use the same code, so an old preset with 9xxx IDs also kills the bosses
completely.

## How the flags were found

All 211 encounters were fought in Elden Ring 1.17.2, offline. The event flags were
compared before the kill, after it and after a reload of the area, and the boss
had to be gone after the reload. The results were compared with 52 characters
from existing saves (607 dead bosses, no half-set state).

- For 22 bosses the 1xxx flag comes from saves only.
- Count Ymir was killed as a hidden character. A normal fight may set more flags.
- 88 flags listed by er-save-manager were not set by any measured kill. SaveForge
  does not write them.

These flags change during a kill and are left out on purpose:

- tutorial popups (17xx, 69xxx, 7105xx to 7109xx)
- time of day and cutscenes (55x, 57x, 98xx, 2200)
- map flags in the 2000, 3000 and 5000 ranges, which the game rebuilds or clears
