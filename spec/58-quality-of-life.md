# 58 — Quality of Life Settings

> **Type**: Design doc
> **Status**: ⚠️ Implemented, not yet confirmed in game
> **Scope**: Shorter waiting times, compass range and camera, stored in `regulation.bin`. PS4 / PS5 saves only.

## Overview

These settings change how long the player waits and how far the camera sits. They
do not touch damage, stats, drops or enemies. The values live in the same embedded
regulation as [NetworkParam](44-network-param-tuning.md) and the
[player colours](57-summon-colour.md).

## Switches

All fields are f32 in row 0 of their table.

| ID | Table | Offset | Vanilla | On |
|---|---|---|---|---|
| `respawn` | `MenuCommonParam` | 0x00 | 3.8 s | 1.0 s |
| `compass` (map markers) | `MenuCommonParam` | 0x70 | 50 m | 150 m |
| `compass` (Sites of Grace) | `MenuCommonParam` | 0x74 | 50 m | 150 m |
| `map` (cursor speed) | `MenuCommonParam` | 0x38 | 420 | 800 |
| `map` (zoom time) | `MenuCommonParam` | 0xC8 | 0.5 s | 0.2 s |
| `spirits` | `GameSystemCommonParam` | 0x220 | 0.5 s | 0.1 s |

`respawn` shortens the time until the screen fades out after death. Loading takes
as long as before. `spirits` is the delay before the player can walk through a
spirit ash that stands in the way.

A switch is `on` or `off` when all its fields hold the values above, and `custom`
otherwise. A custom value stays in the save until the player changes that switch.

## Camera

`LockCamParam` row 0 is the camera on foot, row 3010 the camera on Torrent
(`RideParam` points at it). Some bosses use rows of their own and keep their
camera.

| ID | Row | Offset | Vanilla | Range | Step |
|---|---|---|---|---|---|
| `footDistance` | 0 | 0x00 | 3.8 m | 2.5-8 m | 0.1 |
| `footFov` | 0 | 0x14 | 48° | 43-56° | 0.5 |
| `torrentDistance` | 3010 | 0x00 | 4.5 m | 2.5-8 m | 0.1 |
| `torrentFov` | 3010 | 0x14 | 54.5° | 43-56° | 0.5 |

The ranges stay inside the values the game uses in its own rows (2.2-12 m and
43-56°).

## Space in the save

The regulation has a fixed size in the save. Each edited table replaces its 64 KB
ZSTD block with an uncompressed one, which takes about 57 KB of the 323 KB free in
a regulation 1.17 save. The Aggressive Reds network preset, all three player
colours and every setting on this page fit together with about 34 KB left. This
was calculated on one 1.17 save.

Restoring a default writes the original value back, but the block stays
uncompressed, so it frees no space. When a change does not fit, it is refused with
a message that says so.

## Limits

- PC saves are refused.
- A changed value in a regulation with the older DFLT compression is refused.
- An unexpected table type, row size, a missing row or a value that is not a
  number is refused. This includes regulation 1.16, where
  `GameSystemCommonParam` has a shorter row.
- All settings in one change are written together, or none of them.

## Activation

Use the same steps as for the network parameters: load any character, exit to the
main menu without closing the game, then load a character again.

## Not verified

- How the values feel in game. None of them has been played yet.
- Ban risk. The settings edit the same file as the network parameters and could
  be detected.

## Code

- `backend/core/quality_of_life.go`: `ReadQualityOfLife`, `PatchQualityOfLife`, all values and ranges
- `internal/application/app_quality_of_life.go`: `GetQualityOfLife`, `SetQualityOfLife`
- `frontend/src/components/QualityOfLifeTab.tsx`: Advanced → Quality of Life
