# 57 — Player Colours

> **Type**: Design doc
> **Status**: ⚠️ Implemented, partly confirmed in game on PC 1.17.2
> **Scope**: Colours of cooperators, invaders, Hunters and your own character, stored in `regulation.bin`. Works on PS4 / PS5 only.

## Overview

`PhantomParam.param` holds the tint of every phantom role. For the other players,
SaveForge changes six bytes in the row of each role it supports. Your own
character works differently, see [below](#own-character-colour). The table sits in the same embedded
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

## Own character colour

The role `own` gives your own character the look of an existing phantom. No colour
is edited. `RoleParam` row 0 (`ROLE_PARAM_ST`, row size 128) is your own character,
and its s32 field at 0x04 holds the ID of a `PhantomParam` row.

| ID | Label | `PhantomParam` row |
|---|---|---|
| `none` (vanilla) | No glow (default) | -1 |
| `gold` | Gold | 29 |
| `violet` | Violet | 32 |
| `blue` | Blue | 47 |
| `turquoise` | Turquoise | 50 |
| `red` | Red outline | 202 |
| `orange` | Orange outline | 805 |
| `golden-ghost` | Golden ghost | 820 |

Each of these colours was seen in game on PC. Row 900 is almost invisible and is
not offered. Any other value in the field is reported as `custom`. A missing
`PhantomParam` row is refused.

The change is stored as a [small compressed
block](49-ps4-zstd-rawblock-patch.md#small-compressed-blocks). The tab shows it as
Your character. It is not verified whether other players see this colour.

## Limits

- PC saves can be changed, but the settings do not work on PC. The tab says so.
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
- `backend/core/online_world.go`: the own character palette, `readOwnColour`, `patchOwnColour`
- `internal/application/app_summon_colour.go`: `GetPlayerColourPalette`, `GetPlayerColour`, `SetPlayerColour`
- `frontend/src/components/PlayerColoursTab.tsx`: Advanced → Player Colours
