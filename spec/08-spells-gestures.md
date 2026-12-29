# 08 — Spells, Gestures, Projectiles

> **Scope**: Memorized spells (attunement), gestures, projectiles and related equipment data.

---

## Overview

After the inventory comes a series of structures describing:
1. Equipped Spells — memorized spells/incantations (attunement slots)
2. Equipped Items — quick slots and pouch
3. Equipped Gestures — active gestures (mapped to the gesture wheel)
4. Auto-replenish list — which items refill from the chest (variable length!)
5. Equipped Armaments & Items — additional equipment data
6. Equipped Physics — Wonderous Physick mixtures

---

## 1. Equipped Spells (14 slots × 8B = 112 bytes)

14 spell slots (attunement). The number of available slots depends on Mind (memory stones).

### Per-slot structure (8 bytes):

| Offset | Type | Field | Description |
|---|---|---|---|
| 0x00 | u32 | SpellID | Spell magic ID (from MagicParam) |
| 0x04 | u32 | Quantity | Quantity (usually 1; 0 or 0xFFFFFFFF = empty) |

### Additional field:
| Offset | Type | Field | Description |
|---|---|---|---|
| (end) | i32 | SelectedSlotIdx | Currently selected slot (-1 = none, 0–13 = slot) |

- Each slot contains the Item ID of the spell (not a handle — spells have no instances in the GaItem Map)
- Unused slots: SpellID = `0xFFFFFFFF`, Quantity = 0
- Stride between slots: 8 bytes
- Max 14 slots (with Memory Stones); availability depends on the Mind stat

### Example Spell IDs (from MagicParam):

| ID | Spell | Type |
|---|---|---|
| 4000 | Glintstone Pebble | Sorcery |
| 4010 | Glintstone Arc | Sorcery |
| 4100 | Carian Slicer | Sorcery |
| 6000 | Heal | Incantation |
| 6300 | Lightning Spear | Incantation |
| 6600 | Catch Flame | Incantation |

---

## 2. Equipped Items (Quick Slots + Pouch) (64 bytes)

| Section | Count | Size | Description |
|---|---|---|---|
| Quick Slots | 10 | 40B (10 × u32) | Quick access (D-pad cycling) |
| Pouch | 6 | 24B (6 × u32) | Pouch slots (hold Y/Triangle + D-pad) |

Each slot: u32 Item ID. Value `0xFFFFFFFF` = empty.

### Quick Slots (10):
- Slots 1–10: items accessible via cycling (D-pad down)
- The player sees the currently selected one and can cycle

### Pouch (6):
- Slots 1–4: accessible via shortcut (hold Y + direction)
- Slots 5–6: accessible from the menu only

---

## 3. Equipped Gestures (gesture ring)

Gestures assigned to the "gesture ring" (quick access to emotes):
- 6–7 slots × u32 gesture ID
- Stride: 4 bytes
- Value 254 (0xFE) = None (empty slot)

---

## 4. Auto-replenish list — WARNING: VARIABLE LENGTH

Reference editors call this section "acquired projectiles". It holds the auto-replenish switch of each item, the chest icon with an arrow in Sort Chest. Checked in game on 2026-12-29 (PC): switching one item off changed only its value here from 1 to 0, and entries written by hand showed the matching icon.

```
┌─────────────────────────────────┐
│ Count (u32)                      │  4 bytes
├─────────────────────────────────┤
│ Entries: count × 8               │  [VARIABLE]
│   ├── item_id (u32)              │
│   └── enabled (u32): 1 on, 0 off │
└─────────────────────────────────┘
```

**This is one of the variable-length sections** — its size depends on the number of listed items. All subsequent sections have shifted offsets.

Entries are sorted by item ID (goods with the `0x40000000` prefix, arrows and bolts with their weapon ID). The game writes an entry when the character gets the item: on for most tools, crafting materials and ammunition, off for golden runes, smithing stones and gloveworts. Items added by SaveForge have no entry. The game loads such a save, shows tools without an entry as on, and does not add the missing entries.

Which items have the switch is set in the regulation: `autoReplenishType` in EquipParamGoods (offset 0x6E) and EquipParamWeapon (offset 0x197). 0 means no switch, 1 starts off and 2 starts on. An item without an entry is shown with that default. SaveForge keeps the 424 items it knows in `backend/db/data/auto_replenish.go`, read from regulation 1.17.

Checked in game on 2026-12-29 (PC): a character with 410 entries, 405 of them written by SaveForge, loaded, showed the written values in the two tabs looked at (Tools and Crafting Materials), and the game saved all entries unchanged.

---

## 5. Equipped Armaments & Items

Additional equipment structure — data about weapon equipment in the context of ash of war / affinity. Details needs verification.

---

## 6. Equipped Physics (Wonderous Physick)

2 slots for crystal tears used in the Flask of Wondrous Physick:

| Offset | Type | Field | Description |
|---|---|---|---|
| 0x00 | u32 | CrystalTear1 | First tear ID |
| 0x04 | u32 | CrystalTear2 | Second tear ID |

Value `0xFFFFFFFF` = empty slot.

---

## 7. Gestures (full list — 256 bytes)

A separate section (not to be confused with Equipped Gestures!) — the full list of 64 gesture IDs (64 × u32 = 256 bytes). Contains ALL unlocked gestures, not only those in the gesture ring.

### Complete Gesture ID list

| ID | Gesture (EN) | ID | Gesture (EN) |
|---|---|---|---|
| 0 | Bow | 108 | Fire Spur Me |
| 2 | Polite Bow | 110 | The Carian Oath |
| 4 | My Thanks | 120 | Bravo! |
| 6 | Curtsy | 140 | Jump for Joy |
| 8 | Reverential Bow | 142 | Triumphant Delight |
| 10 | My Lord | 144 | Fancy Spin |
| 12 | Warm Welcome | 146 | Finger Snap |
| 14 | Wave | 160 | Dejection |
| 16 | Casual Greeting | 180 | Patches' Crouch |
| 18 | Strength! | 182 | Crossed Legs |
| 20 | As You Wish | 184 | Rest |
| 40 | Point Forwards | 186 | Sitting Sideways |
| 42 | Point Upwards | 188 | Dozing Cross-Legged |
| 44 | Point Downwards | 190 | Spread Out |
| 46 | Beckon | 192 | Fetal Position |
| 48 | Wait! | 194 | Balled Up |
| 50 | Calm Down! | 196 | What Do You Want? |
| 60 | Nod In Thought | 200 | Prayer |
| 80 | Extreme Repentance | 202 | Desperate Prayer |
| 82 | Grovel For Mercy | 204 | Rapture |
| 100 | Rallying Cry | 206 | Erudition |
| 102 | Heartening Cry | 208 | Outer Order |
| 104 | By My Sword | 210 | Inner Order |
| 106 | Hoslow's Oath | 212 | Golden Order Totality |
| — | — | 216 | The Ring (Pre-order DLC) |
| — | — | 218 | The Ring (Co-op variant) |
| — | — | 254 | None (empty slot) |

The IDs above are the locked form. In the list, an even ID is a locked gesture and the next odd ID is the same gesture unlocked (216 → 217). An empty entry is `0xFFFFFFFE`. Quick slots hold the even ID.

**Gesture unlock** is controlled by Event Flags (range 60800–60850).

The Ring exists twice: 217 comes with the pre-order (flag 60849), 219 is earned in the game (flag 60850). A character must not get 219 from SaveForge when it already has 217. The repair scan reports the pair as `duplicate_ring_gesture` when flag 60850 is not set, and the repair locks 219 again.

---

## Editing implications

- **Spells**: Changing SpellID in an equipped slot = immediate spell change. No need to add to inventory.
- **Quick Slots/Pouch**: Changing the Item ID = changes the slot's item. The item must exist in inventory.
- **Auto-replenish list**: Variable length — changing count shifts everything that follows in the file. `core.SetAutoReplenish` changes the values, inserts missing entries in ID order and takes the space from the unused bytes before the DLC block.
- **Gestures**: Gesture IDs must be valid (from the table above). Invalid IDs may crash the game.
- **Physics**: Crystal Tear IDs from GoodsParam. Invalid IDs = crash.
- **14 spell slots**: This is the cap regardless of Mind — the game simply will not let you equip if you have too few memory slots.

---

## Sources

- er-save-manager: `parser/equipment.py` — `EquippedSpells`, `EquippedItems`, `EquippedGestures`, `AcquiredProjectiles`, `EquippedArmamentsAndItems`, `EquippedPhysics`
- er-save-manager: `parser/user_data_x.py` lines 108-117
- er-save-manager: `parser/world.py` — `Gestures` class (lines 63-89, 64 × u32)
- Cheat Engine: `ER_all-in-one_Hexinton_v3.10` — EquipMagicData (14 slots stride 8), GestureGameData, Gesture IDs dropdown
- Cheat Engine: `ER_TGA_v1.9.0` — EquipMagicData structure, Quick Items, Pouch offsets
