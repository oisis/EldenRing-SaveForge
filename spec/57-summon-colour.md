# 57 — Summon Colour

> **Type**: Design doc
> **Status**: ⚠️ Implemented, not yet confirmed on a console
> **Scope**: Colour of summoned cooperators, stored in `PhantomParam.param` inside `regulation.bin`. PS4 / PS5 saves only.

## Overview

`PhantomParam.param` holds the tint of every phantom role. SaveForge changes six
bytes of row 61 (Furled Finger), the row used by summoned cooperators. The table
sits in the same embedded regulation as [NetworkParam](44-network-param-tuning.md),
so a colour and a network preset can be set in the same save in any order.

Rows are 56 bytes long. SaveForge finds row 61 by its ID.

## Fields

| Field | Type | Row offset | Vanilla | Edited |
|---|---|---|---|---|
| Edge RGB | 3 × u8 | 0x14-0x16 | 200, 120, 80 | yes |
| Front RGB | 3 × u8 | 0x17-0x19 | 0, 65, 95 | yes |

The shader subtracts the front colour, so the two colours change together. Alpha,
glow and all other fields keep their values.

## Palette

| ID | Edge RGB | Front RGB |
|---|---|---|
| `orange` (vanilla) | 200, 120, 80 | 0, 65, 95 |
| `green` | 80, 210, 90 | 78, 0, 72 |
| `grey` | 170, 170, 170 | 0, 0, 0 |
| `turquoise` | 0, 190, 200 | 120, 6, 0 |
| `pink` | 255, 110, 210 | 0, 87, 27 |
| `yellow` | 235, 215, 60 | 0, 12, 105 |

`backend/core/phantom_colour.go` is the only place that defines the palette. The
tab reads it from there. Any other value in row 61 is reported as `custom`.

## Affected roles

- Summoned cooperators use row 61 and change colour.
- Invaders use row 60 and stay red.
- Hunters use row 70 and stay blue. A rarer Hunter role (10001) uses row 61 and
  changes together with cooperators.

## Limits

- PC saves are refused.
- A regulation with the older DFLT compression is refused. Changing it needs a
  full recompression, and it is not known whether the console accepts the result.
- An unexpected table type, row size or a missing row 61 is refused.
- A refused change leaves the save as it was.

## Activation

Use the same steps as for the network parameters: load any character, exit to the
main menu without closing the game, then load a character again.

## Not verified

- Whether the game shows the colours, and how each one looks in its lighting.
  Every colour except orange is a starting value.
- Ban risk. The change is cosmetic, but it edits the same file as the network
  parameters and could be detected.

## Code

- `backend/core/phantom_colour.go`: `SummonColourPalette`, `ReadSummonColour`, `PatchSummonColour`
- `internal/application/app_summon_colour.go`: `GetSummonColourPalette`, `GetSummonColour`, `SetSummonColour`
- `frontend/src/components/SummonColourTab.tsx`: Advanced → Summon Colour
