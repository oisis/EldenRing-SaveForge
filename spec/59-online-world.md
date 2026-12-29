# 59 — Online World Settings

> **Type**: Design doc
> **Status**: ⚠️ Implemented, partly checked on PC, offline
> **Scope**: Shorter breaks between invasions and hiding what other players leave in the world, stored in `regulation.bin`. Works on PS4 / PS5 only.

## Overview

Four switches, shown under Advanced → Online World in two sections: Invasions, and
Traces of other players. The values live in the same embedded regulation as
[NetworkParam](44-network-param-tuning.md), the [player colours](57-summon-colour.md)
and the [quality of life settings](58-quality-of-life.md).

The own character colour was added at the same time. It is described in
[57](57-summon-colour.md#own-character-colour).

## Switches

| ID | Section | Table | Rows | Field | Default | On |
|---|---|---|---|---|---|---|
| `breaks` | Invasions | `CoolTimeParam` (`COOL_TIME_PARAM_ST`, row size 32) | 101-110 | four f32, in seconds | see below | see below |
| `messages` | Traces | `PlayRegionParam` (`PLAY_REGION_PARAM_ST`, row size 272) | all but four | 0x44 bit 1 | 1 | 0 |
| `bloodstains` | Traces | `PlayRegionParam` | all but four | 0x44 bit 0 | 1 | 0 |
| `ghosts` | Traces | `PlayRegionParam` | all but four | 0x44 bit 2 | 1 | 0 |

### Breaks between invasions

The four fields of a `CoolTimeParam` row are the break with 0, 1, 2 and 3 co-op
partners. They concern invasions into your world as the host.

| Offset | Co-op partners | Default | On |
|---|---|---|---|
| 0x00 | 0 | 900 s | 60 s |
| 0x08 | 1 | 600 s | 30 s |
| 0x10 | 2 | 300 s | 30 s |
| 0x18 | 3 | 0 s | 0 s |

The switch never makes a break longer than the default. Rows from 201 on belong to
other player types and are not changed.

### Traces of other players

Each switch clears one bit in every region. The other bits of the byte are kept. In
the regulation that was checked this covers 589 rows.

Rows 0, 4500000, 4501000 and 4502000 ship with all three bits clear. They are left
alone, so switching a setting off does not turn anything on there.

Hiding messages also stops you from leaving your own. Hiding bloodstains also stops
your own. Your lost runes stay visible and can be picked up.

## States

A switch is `on` or `off` when all its fields hold the values above, and `custom`
otherwise. A custom value stays in the save until the player changes that switch.
Only the fields of the requested switches are written.

## Refusals

- A changed value in a regulation with the older DFLT compression.
- An unexpected table type or row size, or a missing row. One such table refuses
  all four switches.
- An unknown switch ID.
- A change that does not fit in the save.

All switches in one request are written together, or none of them. A refused change
leaves the save as it was.

## Space in the save

The changes in a PS4 save are stored as [small compressed
blocks](49-ps4-zstd-rawblock-patch.md#small-compressed-blocks). On a PS4 1.16.1 save
the four switches cost about 5 KB, and 6.4 KB together with the own colour. Older
settings use raw blocks, about 60 KB each, until [the save is nearly
full](58-quality-of-life.md#space-in-the-save).

Setting a switch back to default restores the game values, but not the space.

## PC saves

PC saves can be changed, but the settings do not work on PC. The tab says so. The
whole regulation is compressed again and its MD5 is updated, as for the network
parameters.

## Activation

Use the same steps as for the network parameters: load any character, exit to the
main menu without closing the game, then load a character again.

## Limits and ban risk

No setting can rule a ban out. These switches edit the same data as the Network tab.

## Checked on PC

Offline, a file written by this code with all four switches on and the blue own
colour loads, and the glow shows. With bloodstains hidden, your own lost runes stay
visible and can be picked up. The same file set back to default loads and looks
normal.

## Not verified

- A console loading a save with small compressed blocks.
- Hidden messages, bloodstains and ghosts in a real online session.
- The shorter breaks with a real invader.

## Code

- `backend/core/online_world.go`: `ReadOnlineWorld`, `PatchOnlineWorld`, all rows and values
- `backend/core/regulation.go`: `repackRegulationSmall`
- `internal/application/app_online_world.go`: `GetOnlineWorld`, `SetOnlineWorld`
- `frontend/src/components/OnlineWorldTab.tsx`: Advanced → Online World
