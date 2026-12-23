# 57 — Player Colours

> **Type**: Design doc
> **Status**: ⚠️ Implemented, partly confirmed in game on PC 1.17.2
> **Scope**: Colours of cooperators, invaders and Hunters, stored in `PhantomParam.param` inside `regulation.bin`. PS4 / PS5 saves only.

## Overview

`PhantomParam.param` holds the tint of every phantom role. SaveForge changes six
bytes in the row of each role it supports. The table sits in the same embedded
regulation as [NetworkParam](44-network-param-tuning.md) and the
[quality of life settings](58-quality-of-life.md), and all of them can be set in
the same save in any order.

Rows are 56 bytes long. SaveForge finds them by ID.

## Roles

| Role | Row | Vanilla colour | Who changes |
|---|---|---|---|
| `cooperators` | 61 | `orange` | Summoned cooperators, and the rarer Hunter role 10001 |
| `invaders` | 60 | `red` | Invaders, recusants and duelists from red signs |
| `hunters` | 70 | `blue` | Hunters who come to help |

## Fields

| Field | Type | Row offset | Edited |
|---|---|---|---|
| Edge RGB | 3 × u8 | 0x14-0x16 | yes |
| Front RGB | 3 × u8 | 0x17-0x19 | yes |

The shader subtracts the front colour, so the two colours change together. Alpha,
glow and all other fields keep their values.

## Palette

Each role offers its own vanilla colour and the five shared ones.

| ID | Edge RGB | Front RGB | Roles |
|---|---|---|---|
| `orange` (vanilla) | 200, 120, 80 | 0, 65, 95 | cooperators |
| `red` (vanilla) | 255, 40, 40 | 40, 60, 60 | invaders |
| `blue` (vanilla) | 112, 118, 255 | 62, 65, 0 | hunters |
| `green` | 80, 210, 90 | 78, 0, 72 | all |
| `grey` | 170, 170, 170 | 0, 0, 0 | all |
| `turquoise` | 0, 190, 200 | 120, 6, 0 | all |
| `pink` | 255, 110, 210 | 0, 87, 27 | all |
| `yellow` | 235, 215, 60 | 0, 12, 105 | all |

`backend/core/phantom_colour.go` is the only place that defines the palette. The
tab reads it from there. Any other value in a row is reported as `custom`.

## Limits

- PC saves are refused.
- A regulation with the older DFLT compression is refused. Changing it needs a
  full recompression, and it is not known whether the console accepts the result.
- An unexpected table type, row size or a missing row is refused.
- A save without enough free space is refused, see [58](58-quality-of-life.md#space-in-the-save).
- A refused change leaves the save as it was.

## Activation

Use the same steps as for the network parameters: load any character, exit to the
main menu without closing the game, then load a character again.

## Confirmed in game

On PC 1.17.2, offline, with the row forced on the player's own character: the default
orange, red and blue, green for cooperators, turquoise for invaders and yellow for
Hunters.

## Not verified

- Grey and pink, and the other combinations of role and colour. The shared colours
  are starting values.
- How the colours look on other players in an online session.
- Nothing was checked on a console.
- Whether the red sign on the ground changes together with the duelist.
- Ban risk. The change is cosmetic, but it edits the same file as the network
  parameters and could be detected.

## Code

- `backend/core/phantom_colour.go`: `PlayerColourPalette`, `ReadPlayerColour`, `PatchPlayerColour`; the `*SummonColour*` functions do the same for cooperators
- `internal/application/app_summon_colour.go`: `GetPlayerColourPalette`, `GetPlayerColour`, `SetPlayerColour`
- `frontend/src/components/PlayerColoursTab.tsx`: Advanced → Player Colours
