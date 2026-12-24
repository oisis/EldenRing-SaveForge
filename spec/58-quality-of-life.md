# 58 — Quality of Life Settings

> **Type**: Design doc
> **Status**: ⚠️ Implemented, partly confirmed in game on PC 1.17.2
> **Scope**: Shorter waiting times, compass range, spirit ash colours, phantom fingers and camera, stored in `regulation.bin`. Works on PS4 / PS5 only.

## Overview

These settings change how long the player waits, what the compass and spirit
ashes look like, whether phantom fingers take a quick slot, and where the camera
sits. They do not touch damage, stats or drops. The only enemy data they change is the camera used against an enemy. The
values live in the same embedded regulation as
[NetworkParam](44-network-param-tuning.md) and the [player
colours](57-summon-colour.md).

## Switches

All fields are f32 in row 0 of their table, except those of `spiritColour` and
`phantomFingers`, which have their own sections below.

| ID | Table | Offset | Vanilla | On |
|---|---|---|---|---|
| `respawn` | `MenuCommonParam` | 0x00 | 3.8 s | 1.0 s |
| `compass` (map markers) | `MenuCommonParam` | 0x70 | 50 m | 150 m |
| `map` (cursor speed) | `MenuCommonParam` | 0x38 | 420 | 800 |
| `map` (zoom time) | `MenuCommonParam` | 0xC8 | 0.5 s | 0.2 s |
| `spirits` | `GameSystemCommonParam` | 0x220 | 0.5 s | 0.1 s |

`respawn` shortens the time until the screen fades out after death. Loading takes
as long as before. `spirits` is the delay before the player can walk through a
spirit ash that stands in the way.

`compass` changes the player's map markers only. In the game test a Site of Grace
did not show on the compass even from a few metres, so the field at 0x74 is not
used.

### Spirit ash colours

`spiritColour` removes the pale glow of spirit ashes, so they show their own
colours. It edits `PhantomParam` rows 200 and 201. The
[player colours](57-summon-colour.md) use other rows of the same table.

| Field | Offset | Vanilla row 200 | Vanilla row 201 | On |
|---|---|---|---|---|
| `edgeColorA` | 0x00 | 0.1 | 0.1 | 0 |
| `frontColorA` | 0x04 | 0.25 | 0.2 | 0 |
| `diffMulColorA` | 0x08 | 0.9 | 0.25 | 1 |

### Phantom fingers

An invader gets a phantom finger, and the game puts it into the first free quick
slot. `phantomFingers` clears the bit that tells the game to do so. The finger then
goes to the inventory only. Using it from there has not been checked yet.

| Table | Rows | Field | Vanilla | On |
|---|---|---|---|---|
| `EquipParamGoods` (`EQUIP_PARAM_GOODS_ST`, row size 176) | 107, 113, 114 | `isAutoEquip`, 0x49 bit 0 | 1 | 0 |

The rows are Phantom Bloody Finger, Phantom Festering Bloody Finger and Phantom
Recusant Finger. The other seven bits of the byte are other item properties and are
kept. Flasks and the Phantom Great Rune (row 135) have the same bit and are not
changed.

The game takes the finger away after the invasion and clears its slot. A slot set by
hand therefore lasts for one invasion.

### Switch states

A switch is `on` or `off` when all its fields hold the values above, and `custom`
otherwise. A custom value stays in the save until the player changes that switch.

## Camera

`LockCamParam` row 0 is the camera on foot. Row 1000 is the camera on Torrent,
and the game uses row 1001 instead while locked on. The Torrent sliders write both
rows and show the value of row 1000. `RideParam` points at row 3010, but changing
that row has no visible effect in game, so it is not used.

| ID | Row | Offset | Vanilla | Range | Step |
|---|---|---|---|---|---|
| `footDistance` | 0 | 0x00 | 3.8 m | 2.5-8 m | 0.1 |
| `footHeight` | 0 | 0x0C | 1.45 m | 1-2.5 m | 0.01 |
| `footFov` | 0 | 0x14 | 48° | 43-56° | 0.5 |
| `torrentDistance` | 1000, 1001 | 0x00 | 4.5 m | 2.5-8 m | 0.1 |
| `torrentHeight` | 1000, 1001 | 0x0C | 1.87 m | 1-2.5 m | 0.01 |
| `torrentFov` | 1000, 1001 | 0x14 | 54.5° | 43-56° | 0.5 |

The distance and field of view ranges stay inside the values the game uses in its
own rows (2.2-12 m and 43-56°).

### Enemy and boss cameras

Many enemies and bosses have a camera row of their own. While riding, the game
uses:

```text
current row + (row 1000 or 1001) - row 0
```

An enemy with its own row makes that row the current one. So a foot camera that
is moved alone breaks the camera on Torrent: with foot distance 8 it collapsed
into the character near the Tree Sentinel. The foot sliders therefore move the
enemy rows too. The Torrent sliders do not.

- Enemy rows are all rows with ID 2000-9999, except 3010. They are found in the
  table. Rows 1, 1000-1099 and 600000 and above are not changed.
- Each enemy value is its vanilla value plus (foot value - foot default), for
  distance, height and field of view. There is no clamp, so it may leave the
  slider range.
- Row 3250 (Tree Sentinel, vanilla 4.0 m, 1.65 m, 48°) is the anchor: its value
  minus its vanilla value is how far the enemy rows have moved. Row 0 is not used
  for this, because an earlier build moved row 0 only.
- Values are rounded to 0.01, the grid of the vanilla values. Going back to the
  default therefore restores the original bytes.
- A save without row 3250, or with a value that is not a number in any enemy
  camera, is refused. So is a foot slider that would bring an enemy value to zero
  or below, which happens only when another tool edited these rows.

## Space in the save

The regulation has a fixed size in the save. Each edited table replaces its 64
KB ZSTD block with an uncompressed one, which takes about 57 KB of the 323 KB
free in a regulation 1.17 save. `spiritColour` costs one more such block for
`PhantomParam`, unless the player colours already changed it. `phantomFingers`
costs about 60 KB for `EquipParamGoods`.

Not everything fits at once. The Aggressive Reds network preset, all three player
colours and every setting on this page except `phantomFingers` leave about 34 KB,
which is too little for it. It fits, in any order, when one of these is left at its
default from the start:

- the network preset
- `respawn`, `compass` and `map` together
- `spirits`
- the camera
- `spiritColour` and the player colours together

This was calculated on one 1.17 save.

Restoring a default writes the original value back, but the block stays
uncompressed, so it frees no space. To make room for `phantomFingers`, start from a
save in which one of the groups above was never changed. When a change does not fit,
it is refused with a message that says so.

## Limits

- PC saves can be changed, but the settings do not work on PC. The tab says so.
- A changed value in a regulation with the older DFLT compression is refused.
- An unexpected table type, row size, a missing row or a value that is not a
  number is refused. This includes regulation 1.16, where
  `GameSystemCommonParam` has a shorter row.
- All settings in one change are written together, or none of them.

## Activation

Use the same steps as for the network parameters: load any character, exit to the
main menu without closing the game, then load a character again.

## Confirmed in game

On PC 1.17.2: the faster world map, camera distance on foot, camera height on foot
and on Torrent, camera distance on Torrent, the field of view on foot (56) and on
Torrent (43), the compass range for map markers, the spirit ash colours, the faster
respawn (the screen went dark 2.8 s sooner) and walking through spirit ashes. With
the default value the character stood against a wolf for 0.4 to 0.5 s; with 0.1 s it
went through almost at once.

`phantomFingers` was checked offline by calling the game's own function that gives an
invader the finger, once for each of the three. With the default value each finger
went to the first free quick slot. With the switch on it was in the inventory only,
and the quick slots did not change.

Enemy cameras were checked near the Tree Sentinel only. With foot distance 8 the
camera on Torrent was normal again, and the camera on foot was farther in the boss
fight. A file made with `PatchQualityOfLife` that changed distance, height and
field of view together also looked right there, on foot and on Torrent while locked
on.

## Not verified

- Cameras of other enemies and bosses.
- `phantomFingers` in a real invasion, and using the finger from the inventory.
- Nothing was checked on a console.
- Ban risk. The settings edit the same file as the network parameters and could
  be detected.

## Code

- `backend/core/quality_of_life.go`: `ReadQualityOfLife`, `PatchQualityOfLife`, all values and ranges
- `internal/application/app_quality_of_life.go`: `GetQualityOfLife`, `SetQualityOfLife`
- `frontend/src/components/QualityOfLifeTab.tsx`: Advanced → Quality of Life
