# 56 — Templates v2 (Partially Implemented Extension)

> **Type**: Design doc
> **Status**: 🔄 Partially implemented — Phase 0..6 + Phase 6b + Phase 7a + Phase 7a.2 + Phase 7b.0 + Phase 7b.1 + Phase 7c + Phase 9 shipped (additive `version: 2` schema, global Templates library shell, public YAML import/export, create-from-character flow for profile/stats with per-field selection, Save to Library, v2 metadata badge in library and preview, **Phase 5 = library Apply + direct imported-YAML Apply for profile/stats via `ApplyBuildTemplateV2FromLibraryToCharacter` and `ApplyBuildTemplateV2ToCharacterJSON` on the canonical JSON produced by the import preview, Phase 6 = apply-time overrides for the same profile/stats subset on both surfaces via frontend-only canonical-JSON mutation forwarded to the same JSON endpoint, Phase 6b = apply-time weapon level override for the existing v1 `inventory.workspace` Apply path through an additive `WeaponLevelOverride` field on `app_templates.go::ApplyTemplateOptions`, applied after each template-side weapon patch via `editor.UpdateWeapon` + `editor.ClampUpgrade(req, MaxUpgrade)`; entirely workspace-only, no v2 schema change, no equipment writer; UI controls live inside the existing `SortOrderTab.tsx` Templates dropdown, Phase 7a = first real v2 apply path for `inventory.workspace` routed through the active `InventoryEditSession`/`InventoryWorkspaceSnapshot`, gated by the new `GetActiveInventoryEditSessionForCharacter(charIdx)` lookup and the new additive `ApplyTemplateV2Options.SessionID`; missing session for an inventory-bearing template → `IssueCodeInventorySessionRequired`, unknown/wrong-character session → `IssueCodeInventorySessionInvalid`; mixed profile+stats+inventory.workspace apply is atomic via dual slot+workspace snapshot rollback; Phase 6b weapon level override stayed a v1 dropdown feature in Phase 7a and was wired into the v2 path in Phase 7a.2 below, Phase 7a.2 = apply-time weapon level override threaded into the Phase 7a v2 `inventory.workspace` apply path through an additive `WeaponLevelOverride` field on `ApplyTemplateV2Options` (reusing the v1 type and `validateWeaponLevelOverride` validator verbatim); runtime-only option (never inside the canonical JSON); new `WeaponLevelOverridePanel` embedded inside the existing `ApplyOverridesModal` and rendered only when `selection.inventory.workspace` is present; fast library Apply still sends no override; structurally-valid override + profile/stats-only template silently ignored; `weapon_level_clamped` / `weapon_unupgradeable` warnings flow into `ApplyTemplateV2Result.Preview.Warnings`; v1 `SortOrderTab.tsx` Phase 6b dropdown untouched, Phase 9 = `https://` URL import through `PreviewBuildTemplateImportYAMLFromURL` under the full §12.3 SSRF guard list; the URL preview reuses the same `ImportTemplatePreviewModal`, so Save to Library / Apply to character / Apply with overrides all ship unchanged on the URL surface**). Phase 7b.0 added the backend-only `SaveSlot.WriteEquipment` foundation for weapon / ammo / armor slots. Phase 7b.1 wired that foundation into the v2 apply path through a new `sections.equipment` schema section: equipment templates export, preview, and apply end-to-end without an Inventory Edit Session; the `equipment + inventory.workspace` combo is hard-rejected (GaMap freshness). Phase 7c extends `sections.equipment` with the five talisman slots `talisman1..5` (ChrAsmEquipment indices 17–21, hash 8) — intentionally **not** as a separate `sections.equippedTalismans` section: talismans live in the same `ChrAsmEquipment` struct as weapons/ammo/armor and reuse the Phase 7b.1 resolver, combo guard, preview row, frontend gate, and rollback. Pouch gating: active slots = `1 + profile.talismanSlots`; refs beyond the active count warn + skip with `talisman_slot_pouch_insufficient`; `talisman5` has no native write contract — it is never exported and Apply skips it (both equip **and** clear) with `equipment_slot_invalid`; mixed `profile.talismanSlots + equipment.talismanN` uses the template's value before equipment apply runs. Phase 7d.0 → 7d.4 shipped 2026-06-02: end-to-end spells import / preview / apply through a new `sections.spells` schema backed by 14 physical save records, `(s *core.SaveSlot).WriteSpells` batch writer with targeted hash[10] recompute, `db.ItemIDToMagicParamID` 28-bit-mask helper, full frontend gating + preview row + library badge. Spells coexist freely with all other shipped sections (no combo restrictions). Phase 7d.4b shipped 2026-07-29: create-from-character export for **equipment** and **spells** (`CreateTemplateV2Modal` checkboxes + `BuildTemplateV2ExportOptions` wiring) — the whole loadout is captured from one deep slot snapshot, empty supported slots export as explicit clears, equipment covers up to 18 supported slots (6 weapon / 4 ammo / 4 armor / active talisman1..4; locked talisman slots and talisman5 are never exported), new character templates expose 10 playable spell slots normally or 12 while Moon of Nokstella is equipped and never export physical records 13–14, equipment is disjoint from items/layout in a single export, and Preview → Save to Library preserves the exact canonical JSON. Apply for appearance remains blocked — Phase 8 (appearance via preset, multi-character pack) remains design-only. Additive extension of the implemented Build Template subsystem documented in [55-build-template](55-build-template.md).
> **Scope**: Addytywne rozszerzenie istniejącego `saveforge.build-template` JSON v1 do `version: 2` — z publicznym formatem YAML do udostępniania na zewnątrz, nowym sidebar entry point `Templates`, granular selection model, sekcjami całej postaci (profile, stats, equipment, talismans, spells, appearance via preset), single-character first, weapon level override przy apply, plików `.yaml` import/export, importu z URL z pełnymi guardami bezpieczeństwa oraz późniejszą fazą multi-character pack. Document **does not** redefine the v1 baseline — it inherits it from [55-build-template](55-build-template.md).

---

## 1. Title, status and scope

| Aspect | Value |
|---|---|
| Document number | 56 |
| Document type | Design doc — partially implemented extension |
| Status | 🔄 Partially implemented. Phase 0..6 + Phase 6b + Phase 7a + Phase 7a.2 + Phase 7b.0 + Phase 7b.1 + Phase 7c + Phase 9 shipped (Phase 5 = library Apply + direct imported-YAML Apply for the profile/stats subset only; Phase 6 = apply-time overrides for the same profile/stats subset, frontend-only mutation of the canonical JSON forwarded to the existing Phase 5 endpoint; Phase 6b = apply-time weapon level override for the existing v1 `inventory.workspace` Apply path through an additive `WeaponLevelOverride` runtime option on `app_templates.go::ApplyTemplateOptions`, applied after each template-side weapon patch via `editor.UpdateWeapon` + `editor.ClampUpgrade(req, MaxUpgrade)`; workspace-only, no v2 schema change, no equipment writer, UI controls inside the existing `SortOrderTab.tsx` Templates dropdown; Phase 7a = first real v2 apply path for `inventory.workspace` routed through the active `InventoryEditSession`/`InventoryWorkspaceSnapshot` via the new `GetActiveInventoryEditSessionForCharacter` lookup and the new additive `ApplyTemplateV2Options.SessionID`; mixed profile+stats+inventory.workspace apply is atomic via dual slot+workspace snapshot rollback; Phase 7a.2 = apply-time weapon level override threaded into the Phase 7a v2 inventory apply path through an additive `WeaponLevelOverride` field on `ApplyTemplateV2Options` (reusing the v1 type and validator verbatim); runtime-only option carried through `ApplyTemplateV2Options`, never inside the canonical JSON; new `WeaponLevelOverridePanel` embedded inside the existing `ApplyOverridesModal` and rendered only for templates that select `inventory.workspace`; fast library Apply sends no override; warnings flow into `ApplyTemplateV2Result.Preview.Warnings`; Phase 9 = `https://` URL import through `PreviewBuildTemplateImportYAMLFromURL` under the full §12.3 SSRF guard list, reusing the same `ImportTemplatePreviewModal` as the file-import path so all three downstream actions ship unchanged on the URL surface); Phase 7b.0 = backend-only `(s *core.SaveSlot).WriteEquipment([]EquipmentWrite) error` foundation for ChrAsmEquipment slots 0–9 + 12–15 (weapons + ammo + armor); strict GaMap-present-only handle resolution, validate-then-mutate atomicity, targeted hash 7 / 8 recompute, no App method / Wails binding / frontend / schema change; Phase 7b.1 = end-to-end v2 `sections.equipment` apply through the Phase 7b.0 writer — schema, export builder, app-layer scanner, resolver against `slot.Inventory.CommonItems` (storage not searched), `WriteEquipment` dispatch inside the existing rollback scope, four new issue codes (`equipment_inventory_combo_unsupported`, `equipment_item_not_in_inventory`, `equipment_item_ambiguous`, `equipment_slot_invalid`), preview row + frontend gating in `ImportTemplatePreviewModal` + `TemplateLibraryModal`, no equipment override panel; equipment-only templates do NOT require an Inventory Edit Session and the `sections.equipment + sections.inventory.workspace` combo is hard-rejected; Phase 7c = v2 talisman apply by extending the Phase 7b.1 `sections.equipment` schema with `talisman1..5` (ChrAsmEquipment indices 17–21, hash 8) instead of introducing a separate `sections.equippedTalismans`; `backend/core/equipment_writer.go` gains a fourth class `slotClassTalisman` (accepts only the `ItemTypeAccessory` 0xA0 handle prefix), the 5 talisman enum values, and the hash 8 widening to include indices 17–21; encoded slot value = `GaMap[handle]` directly (talisman handles already carry the 0x20 prefix in GaMap, mirroring how ammo encodes goods); the resolver gates non-empty talisman refs against an active-pouch capacity = `1 + effective profile.talismanSlots` (clamped to `MaxProfileTalismanSlots = 3`, hence cap = 4), refs beyond the active count emit a new `talisman_slot_pouch_insufficient` warning + skip; `talisman5` has no native write contract — it is never exported and Apply skips it (both equip and clear) with `equipment_slot_invalid` (this superseded the original Phase 7c behaviour where `talisman5 baseItemID = 0` cleared the slot — see Phase 7d.4b); mixed templates that also set `profile.talismanSlots` use the template value so a +3 pouch bump in the same template unblocks `talisman4`; resolver still searches only `slot.Inventory.CommonItems` (no storage), missing talisman = `equipment_item_not_in_inventory` warn + skip, ambiguous = first-wins warning, no auto-add; the `equipment + inventory.workspace` hard reject is unchanged; no frontend source-code change (`V2_APPLY_SUPPORTED_SECTIONS` already includes `equipment`, the existing `import-preview-equipment-slots` row enumerates whichever slot keys the summary lists); Phase 7d.0–7d.4b shipped (end-to-end spells import/preview/apply plus create-from-character export for equipment and spells — see the top Status line and §17a.2); Phase 8 / 10 remain design-only. Each later phase requires a separate user approval per the workflow in `~/.claude/CLAUDE.md`. |
| Baseline reference | [55-build-template](55-build-template.md) — implemented `version: 1`, JSON only, inventory + storage only, local library at `$UserConfigDir/EldenRing-SaveEditor/templates/`. |
| Schema key | Remains `saveforge.build-template` (no rename). Implemented. |
| Schema version | Reader range `1 ≤ version ≤ MaxSchemaVersion (=2)`. v1 builder still emits `SchemaVersion = 1`; the explicit v2 builder (`backend/templates/export_v2.go`) emits `version: 2`. Implemented. |
| External public format | YAML (`.yaml`). JSON remains for the existing local library and for backward-compatible import. Implemented for v1 payloads and for v2 documents produced by the v2 builder. |
| First user-visible entry | Sidebar blue `Templates` button immediately above `Save as...` in `frontend/src/App.tsx` (existing `<aside>` footer block); opens `TemplatesShellModal.tsx`. Implemented. |
| Character scope (first iteration) | Single character. Multi-character pack is deferred to a later phase (§15). |
| URL import | **Shipped (Phase 9, 2026-05-31)**. Backend-only fetch through `PreviewBuildTemplateImportYAMLFromURL` → `backend/templates/url_import.go::FetchYAMLFromURL` under the full §12.3 SSRF guard list (HTTPS-only, pre-connect IP filter on literal and DNS-resolved addresses, redirect re-check ×3, 1 MiB body cap, 10 s total / 5 s idle timeouts, strict TLS with system root CAs, identifying User-Agent, Content-Type allowlist, no auth / cookies / custom headers, strict struct-typed YAML decode reused unchanged, no auto-refresh; the fetch alone never mutates anything). The URL preview reuses the existing `ImportTemplatePreviewModal`, so Save to Library / Apply to character / Apply with overrides all ship unchanged on the URL surface. **No library schema change** — `sourceURL` metadata is not added to the library in this phase. |
| Production code change | Phase 0..6 + Phase 6b + Phase 7a + Phase 7a.2 + Phase 7b.0 + Phase 7b.1 + Phase 7c + Phase 9 shipped; later phases remain design-only. Detail in §17 and §17a. |

---

## 2. Implemented baseline inherited from spec/55

The following is the implemented state of Build Template as documented in [55-build-template §2-§20](55-build-template.md). Templates v2 **builds on top of these facts**; it does not contradict or rewrite them.

| Area | Implemented (v1) | Source of truth in code |
|---|---|---|
| Schema key | `saveforge.build-template` | `backend/templates/schema.go::SchemaKey` |
| Schema version | `1` | `backend/templates/schema.go::SchemaVersion` |
| Format | JSON (indented) | `backend/templates/`, `encoding/json` |
| Section coverage | `inventory.workspace.{inventoryItems,storageItems}` only | `backend/templates/schema.go::TemplateSections` |
| Per-item fields | `baseItemID`, `name`, `category`, `quantity`, `upgrade`, `infusionName`, `aowItemID (*uint32, omitempty)`, `container`, `position` | `backend/templates/schema.go::TemplateItem` |
| Export | `BuildTemplateFromSnapshot`, `ExportBuildTemplateJSON/ToFile` | `backend/templates/export.go`, `app_templates.go` |
| Preview | `ParseBuildTemplateJSON`, `PreviewBuildTemplateImport`, `PreviewBuildTemplateImportJSON/FromFile` | `backend/templates/import.go`, `app_templates.go` |
| Apply (RAM-only, append-only) | `ApplyBuildTemplateToWorkspaceJSON/FromFile`, capacity preflight, `deepCopySnapshot` rollback | `app_templates.go` |
| Local library | `$UserConfigDir/EldenRing-SaveEditor/templates/` with `_index.json` (`LibraryIndexVersion=1`), atomic writes, sanitized filenames | `backend/templates/library.go` |
| UI entry today | `Export Template ▾` dropdown in `frontend/src/components/SortOrderTab.tsx` (Inventory → Weapons & Sort Order) + three modals in `frontend/src/components/templates/` | as cited |
| Concurrency model | Per-session lock (`backend/editor/session.go`) + slot lock (`slotMu[i]`) + ascending lock order documented in [55 §10](55-build-template.md) | as cited |
| Integrity gate | Pre-flight in `AddItemsToCharacter` refuses on duplicate acquisition indices; repair via `RepairDuplicateInventoryIndices` | `app_save_integrity.go`, `backend/core/inventory_index_repair.go` |
| AoW handling | Stable `aowItemID` only; never raw handles; fail-closed on unknown compat | [55 §6.4, §9.5, §13](55-build-template.md), [54-ash-of-war](54-ash-of-war.md) |

Templates v2 **must not** alter any of the above for templates that declare `version: 1`. Readers of v1 payloads must continue to behave exactly as today.

---

## 3. Product goals

1. **Single, central UI entry point.** Introduce a sidebar blue `Templates` button immediately above `Save as...`. Surface Library / Create / Import / Apply Preview from one place, decoupled from `Weapons & Sort Order`.
2. **Public, human-readable YAML format for sharing.** Add YAML as the exchange format for export-to-file, import-from-file, and import-from-URL. The format must be hand-editable by advanced users.
3. **Planned coverage of more character data.** Expand from inventory + storage to additional safe-semantic sections of a single character: profile (name/level/runes), stats, equipment selection (slot → item id), talisman item ids and slot count, spell item ids, optional appearance via stable preset name only.
4. **Granular selection.** Per template and per apply, the user picks exactly which sections (and within sections, which sub-groups, e.g. per stat) participate. Selection is encoded in the YAML itself so that a recipient sees only what the sender intended to share.
5. **Local library stays JSON-compatible.** The existing on-disk library and `_index.json` keep working unchanged for v1 payloads. v2 payloads stored locally remain JSON inside the library; YAML is only the external/sharing format.
6. **File and URL import.** Import a `.yaml` template from a local file or directly from an `https://` URL. Both flows preview before apply; URL fetching never modifies the save or the library without an explicit confirm step.
7. **Weapon level override at import time.** When applying a template, the user may override the upgrade level of imported weapons separately for standard (+0..+25) and somber/special (+0..+10) items. Default is `Keep`.
8. **Safety-first apply.** A planned `TemplateApplyPlan` abstraction is responsible for combining v2 sections into a single, atomically-applied or fully-rolled-back operation that respects the existing integrity gate, edit session locking, and post-write validation.
9. **No regression to v1.** Existing local templates, the existing dropdown in `SortOrderTab`, and all existing tests must continue to pass without modification. The dropdown is retained as a shortcut in the first implementation phase; its removal or repositioning is a separate, later decision.
10. **Multi-character packs as a later iteration.** The schema must leave room for `all_characters` packs (§15), but the first iteration ships single-character only.

---

## 4. Non-goals and explicitly excluded unsafe fields

### 4.1. Non-goals for the first Templates v2 iteration

- Importing or exporting **raw event flag IDs** of any kind. `sections.world` carries IDs of entries on the World tab; it cannot write any other flag (see "World section").
- Editing **progression / unlocks** (graces, bell bearings, cookbooks, bosses, NG+) via raw flag manipulation. `sections.world` uses the World tab's own writers instead. Such effects, where allowed at all, must remain mediated by existing named modules (e.g. `app_pvp.go:ApplyPvPPreparation`) and by the implicit POST-FLAGS hooks of `AddItemsToCharacter` documented in [50-item-companion-flags](50-item-companion-flags.md) (companion-flag SET at `app.go:569-578`, pickup-flag SET at `app.go:743+`).
- Exporting or importing **raw FaceData blobs** (`backend/core` FaceData section). Appearance is allowed only by stable preset name from `data.Presets`, and only in a later phase.
- Replacing the implemented v1 subsystem. Templates v2 is purely additive.
- Auto-migrating existing on-disk v1 library entries to v2.
- Removing the existing `Export Template ▾` dropdown in `SortOrderTab` in the first phase.
- Any new HTTP fetch surface beyond the strictly-guarded URL template import (see §12).
- Settings export, app-config sync, or any persistence shared with the templates directory.

### 4.2. Fields that are forbidden in the public YAML and in any planned v2 schema

The portable-payload rule of v1 ([55 §7](55-build-template.md)) is retained and extended. The following must **never** appear as fields in a public YAML template, regardless of section:

- `GaItemHandle` (any prefix: `0x80…` weapon, `0xC0…` AoW, etc.).
- `AoWGaItemHandle` raw value (sentinels `0x00000000`, `0xFFFFFFFF`, or any allocated `0xC0…`).
- Absolute `AcquisitionIndex` values.
- `NextAcquisitionSortId`, `NextEquipIndex`.
- `GaMap` entries.
- Raw event flag IDs, except the catalog IDs in `sections.world`.
- Binary offsets within slot data.
- Encryption IV, MD5 / hash bytes, AES key material.
- `SessionID`, `BaseRevision` (SHA256 prefix), `BaselineEditableHandles`.
- Steam ID, PSN identifiers.
- Raw save blobs (FaceData binary, regulation slices, world geometry, etc.).
- Per-item `originalHandle`, `currentAoWHandle`, `uid`, or any `Pending*` workspace-internal fields.

What the public YAML **may** carry (only semantic values):

- Item / weapon / AoW / armor / talisman / spell item IDs (`uint32`).
- Weapon `upgrade` integer + `infusionName` string + `aowItemID` `uint32`.
- Relative `position` integer (array index).
- Profile fields: `name`, `level`, `runes`, `gender`, `voiceType`.
- Stats: `vigor`, `mind`, `endurance`, `strength`, `dexterity`, `intelligence`, `faith`, `arcane`.
- Talisman slot count (a small integer, clamped at apply by the existing Pouch-upgrade machinery).
- Equipment slot assignment (slot name → item ID).
- Spell list (item IDs).
- Appearance preset name (string from `data.Presets`).
- Metadata: `name`, `description`, `author`, `tags`, `createdAt`, `appVersion`, `sourceCharacterName`, `sourceURL`.

---

## 5. Compatibility strategy

### 5.1. Schema key and version

- Schema key remains `saveforge.build-template`. **No rename.**
- A new accepted version `2` is added. The accepted reader range becomes `1 ≤ version ≤ 2`. Writers of expanded templates produce `version: 2`.
- v1 documents continue to parse and apply exactly as today.
- The reader must perform an additive forward-fill when reading v1: missing sections default to "not selected" / "not present" (semantically equivalent to current behavior).
- v2 introduces optional new top-level keys; missing keys mean "not present in this template". A v2 document that contains only `sections.inventory.workspace` is semantically equivalent to a v1 document.

### 5.2. JSON vs YAML

- The existing on-disk **local library remains JSON-internal**. Atomic writes, `_index.json`, sanitized filenames, recovery semantics — all preserved exactly per [55 §19](55-build-template.md).
- A new public **YAML representation** is added for export-to-file, import-from-file, and import-from-URL. The YAML must be a 1:1 mapping of the same Go structs that back the JSON form. Switching format must not lose or transform any field.
- Importing a YAML file is allowed to **save it to the library as JSON** (transparent transcoding) so the library on disk stays homogeneous.
- A v1 JSON file imported into the library is **never** rewritten to v2 on disk. Auto-migration is explicitly out of scope (§4.1).

### 5.3. No destructive rewrites

- Reading a v1 template never overwrites or upgrades the file on disk.
- Writing a v2 template never touches v1 entries in `_index.json` other than by adding new entries.
- `RebuildIndex` continues to skip unparseable / non-validating files (per [55 §19.2](55-build-template.md)).

### 5.4. v1 readers vs v2 documents

- A v1-only reader (e.g. an older app build) encountering a v2 document must reject it via the existing `ValidateBuildTemplate` "unsupported version" path. There is no silent downgrade.
- A v2 reader must always accept v1 documents.

---

## 6. Planned UI

### 6.1. Sidebar entry point

- **Location**: `frontend/src/App.tsx`, inside the existing footer block `<div className="p-4 border-t border-border bg-muted/5 space-y-3">` (current line range ~503–515), inserted **immediately above** the existing `Save As` button.
- **Style**: blue button, matching the existing blue patterns in the app (e.g. `border-blue-500/40 bg-blue-500/10 text-blue-600 hover:bg-blue-500/20` from the header `Review Changes` button, or a darker variant equivalent to `DatabaseTab.tsx`).
- **Visibility**: always visible whenever the app shows the sidebar. Library / Preview / Import / Export remain usable without an active `InventoryEditSession`. Actions that require an active character or workspace (Create from current save, Apply to workspace) are disabled until that context exists.

### 6.2. Templates shell

The button opens a single Templates UI surface (modal or panel — the exact shape is a UI decision for the implementation phase). Conceptually it offers four tabs / sections:

| Section | Requires open character? | Requires open session? |
|---|---|---|
| Library | no | no |
| Create | yes | no |
| Import (file + URL) | no | no |
| Apply Preview | yes (target character) | no |

### 6.3. Retention of the existing dropdown

- The `Export Template ▾` dropdown in `frontend/src/components/SortOrderTab.tsx` is **retained as a shortcut** in the first implementation phase.
- It continues to call the existing Wails bindings exactly as it does today.
- A later, separately approved decision determines whether to remove it, redirect it to the new sidebar surface, or keep it permanently as a power-user shortcut.

### 6.4. State management

- The Templates surface follows the existing React `useState`-per-component pattern (no global store). See [§5 of the audit report context], and existing modals like `cloneModal`, `deleteModal`, `diffModal` in `App.tsx`.
- If the surface needs `sessionID`, the implementation phase decides whether to (a) lift `sessionID` to `App.tsx` state, (b) build a lighter-weight library-only modal independent of session, or (c) keep `sessionID` in `SortOrderTab` and pass it down through props/context. This is an open product decision (§18).

---

## 7. Planned single-character data sections

The following sections may appear in a v2 template, marked individually as supported in the selection mask (§8). All sections are optional; a v2 template containing only the workspace section is valid and is functionally identical to a v1 document.

The `Apply path` column below distinguishes between (a) **existing** writers that Templates v2 may reuse and (b) **new write paths** that must be designed and added before the corresponding section can be applied. The classification is grounded in verified code paths — see §13.6 and the Source-of-truth column below.

| Section key | Phase status | Content | Apply path (planned) | Risk class | Existing writer? |
|---|---|---|---|---|---|
| `inventoryWorkspace` (v1 key `inventory.workspace` retained by the reader) | inherited from v1 | as today | as today (`editor.AddItem` / `editor.UpdateWeapon` → `ApplyWorkspaceSave`) | requires-dependent-writers (v1) | yes (v1) |
| `profile` | planned | `name`, `level`, `runes` (Souls/SoulMemory), `class`, `clearCount` (cap 7), `scadutreeBlessing`, `shadowRealmBlessing` | reuses existing `vm.ApplyVMToParsedSlot` → `slot.SyncPlayerToData` (same path as `app.go::SaveCharacter`, lines 297–345 and 823–860) | safe-semantic | yes |
| `stats` | planned | per-stat scalars: Vigor / Mind / Endurance / Strength / Dexterity / Intelligence / Faith / Arcane | same as `profile` (mapped by `vm.ApplyVMToParsedSlot`, written by `slot.SyncPlayerToData`) | safe-semantic | yes |
| `profile.talismanSlots` (additional Pouch slot count `0..3`) | planned | `uint8`, clamped to `0..3` (game cap; total slots = `1 + value`) | reuses existing `vm.ApplyVMToParsedSlot` → `slot.SyncPlayerToData` (field `Player.TalismanSlots` at `OffTalismanSlots`, written at `structures.go:841`) | safe-semantic | yes |
| `appearance.gender` and `appearance.voiceType` | later phase (Phase 8) | stable preset name (preferred), or explicit `gender` / `voiceType` byte values | **Not** mapped by `vm.ApplyVMToParsedSlot` from VM. Must go through the existing `app_appearance.go::ApplyPresetToCharacter` / `SetCharacterGender` helpers, which take `slotMu[charIdx]`, push undo, and call `SyncPlayerToData` themselves | safe-semantic (preset only) | yes (helpers) |
| `equipment` (equipped slots: `weaponRight1/2`, `weaponLeft1/2`, `armorHead/Chest/Arms/Legs`, plus optional `equippedGreatRune`) | later phase (Phase 7b) | slot name → item ID | **No public write API today** for `ChrAsmEquipment` slots 0..9, 12–15, 17–21 — [06-equipment §App-level write API](06-equipment.md) is explicit ("None — equipment is read-only from the UI perspective"). The only existing exception is `EquippedGreatRune` (slot 10), already written by `SyncPlayerToData` at `structures.go:850–852`. **A new controlled writer is required** for the remaining slots (encoded item-ID form, hash 7/8 dependency — see [06-equipment §hash](06-equipment.md)). | requires-new-writer | **no** (except GreatRune) |
| `equippedTalismans` (which talismans occupy `ChrAsmEquipment` slots 17–21) | later phase (Phase 7c) | array of up to 5 talisman item IDs in slot order | **No public write API today** — equipped talismans live in the same `ChrAsmEquipment` block as armor; they are read-only with the rest of equipment. **A new controlled writer is required** (companion to Phase 7b) and must respect the Pouch limit from `profile.talismanSlots`. Distinct from `profile.talismanSlots` (the additional slot count, which already has a writer). | requires-new-writer | no |
| `spells` (equipped sorcery / incantation / gesture loadout — 14 spell slots) | later phase (Phase 7d) | spell / sorcery / incantation / gesture item IDs | **No public write API today.** `EquippedSpells` (14 slots) is currently only referenced by hash-recompute (`backend/core/hash.go:150–195`, `section_hash.go:24`). **A new controlled writer is required.** Distinct from the unlocked-spell inventory entries (which are part of `inventoryWorkspace` and already supported by v1). | requires-new-writer | no |
| `weapons` (overlay on `inventoryWorkspace`) | planned | optional explicit `upgrade`, `infusionName`, `aowItemID` per inventory / storage weapon already enumerated in the workspace section | reuses existing `editor.UpdateWeapon` workspace mutation; see §14 | safe-semantic (level / infusion), requires-dependent-writers (AoW) | yes (v1) |
| `appearance.preset` | later phase (Phase 8) | stable `preset` name only (must exist in `data.Presets` — `backend/db/data/presets.go::Presets`) | reuses existing `app_appearance.go::ApplyPresetToCharacter` (writes FaceData blob + gender + voiceType via the preset, under `slotMu[charIdx]`). Raw FaceData blob is **never** in the YAML. | safe-semantic (preset only) | yes |

What is intentionally **not** in v2 first iteration:

- No raw FaceData blob field. Appearance, if applied, goes only through the preset path.
- No raw event flag manipulation. Where progression-like effects are needed, they remain mediated by the implicit POST-FLAGS hooks of `AddItemsToCharacter` ([50-item-companion-flags](50-item-companion-flags.md); see `app.go:569-578` for companion-flag SET and `app.go:743+` for pickup-flag SET) and by named modules like `ApplyPvPPreparation`.
- No PvP preparation state inside the template directly. If/when needed, a later phase may add `modules` carrying a list of named module presets (e.g. `pvp.colosseums`) without ever encoding raw flag IDs.
- No raw `Player.Gender` or `Player.VoiceType` bytes outside the appearance preset path. Even though both fields are byte-writeable by `SyncPlayerToData`, `vm.ApplyVMToParsedSlot` does **not** map them from the VM — they are exclusively driven by `app_appearance.go` helpers today, and Templates v2 must keep it that way.
- No raw write of the additional Pouch event flags. The additional Talisman Pouch slot count (`profile.talismanSlots`, `0..3`) is a plain `u8` field in `PlayerGameData` and is written through the existing profile/stats path; it does not require touching any Pouch event flag.

---

## 8. Granular selection model

### 8.1. The `selection` object

A v2 template carries a `selection` object whose shape mirrors `sections`. Each leaf is either a boolean (`true` = include in apply, `false` = ignore even if data is present) or, for per-element groups, a list of explicit keys.

Properties:

- **Authoritative for apply.** The applier acts only on sections (and sub-keys) where `selection` is `true`. Sections present in the YAML but not selected are treated as metadata for review only.
- **Authoritative for export.** When the sender exports a template, only selected fields are written. Unselected fields are omitted (not zeroed).
- **Forward-compatible.** Unknown keys in `selection` are ignored by the reader; missing keys are treated as `false`.
- **Per-stat granularity.** `selection.stats` may be `true` (apply all 8), `false` (apply none), or an object of per-stat booleans (`{ vigor: true, mind: false, ... }`). The same per-element pattern is allowed for talismans (per-item-id), equipment (per-slot), and spells (per-item-id).

### 8.2. UI implication

- Create / Export modal: the user picks which sections and (where applicable) which fields to include. The choices are written into `selection` so the recipient sees the same shape on import.
- Apply Preview modal: the user can further narrow the selection at apply time (e.g. "import everything except Endurance"). The narrowed selection is local — the YAML on disk is not rewritten.
- Defaults: `selection.inventory.workspace = true` when the section is present (to mirror current v1 behavior). All other sections default to `true` when present and `false` when absent.

### 8.3. Validation rules (planned)

- `selection` keys must match a known section / subkey. Unknowns produce a warning, not an error.
- A section selected as `true` but absent from `sections` produces an error (`selection_missing_section`).
- A section present in `sections` but unselected is allowed and silently skipped by the applier.

---

## 9. Public YAML direction (illustrative high-level example only)

The following is a non-normative illustration to anchor the discussion. It is **not** a finalized schema. The implementation phase produces the canonical schema, generated from Go struct tags so that JSON and YAML share a single source of truth.

```yaml
schema: saveforge.build-template
version: 2
appVersion: 1.1.0-alpha
createdAt: 2026-06-01T12:00:00Z

metadata:
  name: RL150 INT Cold-infused
  description: PvP build for invasions
  author: someone
  tags: [pvp, int, cold]
  sourceCharacterName: Tarnished      # informational quote, read-only
  sourceURL: https://example.org/builds/rl150-int.yaml  # only if imported from URL

selection:
  profile: true
  stats:
    vigor: true
    mind: true
    endurance: true
    strength: false
    dexterity: false
    intelligence: true
    faith: false
    arcane: false
  equipment: true
  equippedTalismans: true
  spells: true
  inventoryWorkspace: true

sections:
  profile:
    name: Tarnished
    level: 150
    runes: 0
    talismanSlots: 2   # additional Pouch slot count (0..3); total = 1 + value

  stats:
    vigor: 60
    mind: 25
    endurance: 25
    strength: 12
    dexterity: 18
    intelligence: 80
    faith: 9
    arcane: 7

  # equipment, equippedTalismans, spells, and appearance.preset
  # are LATER PHASES — they require new write paths (see §7 and §13.6).
  # They are shown here for shape, not for the first apply phase.
  equipment:
    weaponRight1: 4030000   # base item ID, no encoded upgrade/infusion
    weaponRight2: null
    weaponLeft1:  2000000
    weaponLeft2:  null
    armorHead:    10000000
    armorChest:   10010000
    armorArms:    10020000
    armorLegs:    10030000

  equippedTalismans:
    items: [80000000, 80010000, 80020000, 80030000]  # up to 5; respects profile.talismanSlots

  spells:
    sorceries: [40000000]
    incantations: []
    gestures: [50000000]

  appearance:
    preset: geralt   # must resolve in data.Presets

  inventoryWorkspace:
    inventoryItems:
      - baseItemID: 4030000
        quantity: 1
        upgrade: 10
        infusionName: Cold
        aowItemID: 2168029136
        container: inventory
        position: 0
    storageItems: []
```

Notes on the example:

- No `GaItemHandle`, no `AoWGaItemHandle`, no `acquisitionIndex`, no offsets — see §4.2.
- The `inventoryWorkspace` key is the preferred v2 spelling. The reader must continue to accept the v1 key `inventory.workspace` for full backward compatibility (a v1 document re-read as v2 stays semantically unchanged). The exact alias policy is open decision §18.
- `equipment` references items by base ID only; the apply path enforces that the item is present (or, by a later opt-in, can be added) in inventory before the slot assignment is committed (see §13.7).
- `equippedTalismans` is the **equipped** loadout (which talismans occupy slots 17–21 of `ChrAsmEquipment`). It is separate from `profile.talismanSlots`, which is the **count** of additional Pouch slots (0..3). The two fields must never be conflated; see §7.
- `selection.stats` shows mixed-mode (object form) granular selection. A boolean shortcut is also legal.
- A canonical, exhaustive schema with field types and constraints is a deliverable of the implementation phase that ships YAML support; it is not produced by this document.

---

## 10. Local library and external export strategy

### 10.1. Local library (existing — unchanged)

- Path: `$UserConfigDir/EldenRing-SaveEditor/templates/`.
- Per-template file: `<sanitized-name>-<id-tail>.json`, mode 0644.
- Index: `_index.json` (`LibraryIndexVersion = 1`).
- Atomic writes (`atomicWriteFile`), recovery semantics, lazy init — unchanged from [55 §19](55-build-template.md).
- A v2 template stored in the library is stored as JSON. The same Go struct backs both forms; the serialiser is the only difference.

### 10.2. Planned additions to library metadata

`LibraryTemplateEntry` may be extended (additive only) with:

- `scope`: `"single"` (default) / `"pack"` (multi-character; reserved for §15).
- `selection` summary: a compact representation of which sections are present in the file (e.g. counters or a small mask), so the library list can show "Profile + Stats + Inventory" without re-parsing the file.
- `sourceURL`: only when the entry originated from a URL import.
- `importedFrom`: free-text origin (e.g. file path, URL host).

All additions are optional. Older library entries without these fields remain valid.

### 10.3. External export

- A new Wails-bound App method (planned name: `ExportLibraryTemplateAsYAMLToFile(id)`) opens a `SaveFileDialog` with `.yaml` as the primary filter and `.json` as a secondary filter. The user picks the desired format.
- The existing `ExportLibraryBuildTemplateToFile(id)` (JSON) remains available for backward compatibility.
- Export from the active workspace gains a parallel `ExportBuildTemplateAsYAMLToFile(sessionID, opts)` method.
- Cancelling the dialog returns the existing sentinel (empty `Path`, no error) — same convention as v1.

### 10.4. Loss-of-data prevention

- Existing operations that touch the library on disk (`SaveTemplate`, `DeleteTemplate`, `RenameTemplate`, `RebuildIndex`) remain atomic.
- A future-only consideration (not in scope for the first phase): periodic snapshot of `_index.json` to an `_index.bak.json` before `RebuildIndex`, to allow user-driven recovery in edge cases.

---

## 11. File import flow

### 11.1. Trigger

- From the sidebar Templates surface, `Import → From file…`.
- Optional: also accessible from the current `SortOrderTab` dropdown (`Import Template Preview…`) in the first phase, for shortcut continuity.

### 11.2. Flow

1. User selects a `.yaml` or `.json` file via `OpenFileDialog`. Cancellation returns the existing sentinel (no error, no toast).
2. The backend reads the file with a hard size cap (planned: 1 MB; subject to confirmation in the implementation phase).
3. Format detection: extension first, content-type heuristic (magic bytes) second.
4. Parse into the same Go structs that back JSON. YAML must be parsed in strict, struct-typed mode (no `interface{}` decode, no `!!include` / aliases / anchors that expand cross-document — see §12.6).
5. `ValidateBuildTemplate` (extended to accept `version: 2` and the new sections).
6. `PreviewBuildTemplateImport` (extended to validate per-section content).
7. Preview report is shown to the user in a non-destructive modal. The modal offers two next steps:
   - **Save to library** — transcodes to JSON and writes through the existing library `SaveTemplate` path. Does not touch the open save or workspace.
   - **Apply to workspace** — requires an active session; otherwise the button is disabled. Goes through the apply architecture in §13.
   - **Cancel** — discards the parsed payload.

### 11.3. Errors and warnings

- Parse failure surfaces as an `ImportPreviewReport` with a single `structure_invalid` error, exactly as today for malformed JSON ([55 §9.2](55-build-template.md)).
- Schema/version mismatch surfaces as `schema_invalid`.
- Per-section validation produces dedicated issue codes (planned, additive). Their exact naming is a deliverable of the implementation phase; they follow the existing `IssueCode*` convention.

### 11.4. Atomicity

- Reading the file never modifies the save.
- Saving to the library uses the existing atomic write path.
- Apply to workspace follows the architecture in §13.

---

## 12. URL import flow and security constraints

URL import is **shipped (Phase 9, 2026-05-31)**, end-to-end manually validated against an `https://` endpoint serving a v2 YAML template. The flow and guards below describe the implemented behaviour; future widening (auth, domain allowlist, auto-refresh, direct apply without preview, optional `sourceURL` library metadata) is **not** part of Phase 9 and requires separate approval before any work begins.

### 12.1. High-level flow

1. User picks `Import → From URL…` from the sidebar Templates surface.
2. User pastes an `https://` URL.
3. Backend Go performs the fetch under strict guards (§12.3).
4. Response body is parsed as YAML (or JSON, by content-type / heuristic).
5. Schema validation runs identically to file import (§11.5).
6. A preview is shown together with the **source URL** clearly displayed.
7. The user may either save to the library or proceed to Apply Preview. Cancelling discards the payload. **The fetch itself never modifies the save or the library.**

### 12.2. Where the fetch lives

- Fetching must be implemented in the **backend (Go)**. The frontend never performs the HTTP request.
- Rationale: backend has full control over TLS, redirect policy, IP filtering, body size, content-type validation. Frontend `fetch` in WKWebView would inherit CSP/CORS surprises and complicate auditability.

### 12.3. Required guards for the first URL-import implementation

- **Scheme**: only `https://`. Reject any other scheme (`http`, `file`, `ftp`, `data`, `javascript`, `about`, `blob`, `chrome`, `chrome-extension`, etc.) at parse time.
- **DNS + IP destination filter (defense in depth)**: resolve the host, reject all of the following ranges before connecting, and re-verify after every redirect:
  - Loopback: `127.0.0.0/8`, `::1`.
  - Link-local: `169.254.0.0/16`, `fe80::/10`.
  - RFC1918 private: `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`.
  - ULA: `fc00::/7`.
  - Multicast / broadcast / wildcard / quad-zero.
  - Cloud metadata endpoints (e.g. `169.254.169.254`, `fd00:ec2::254`).
- **Custom redirect policy**: at most 3 redirects; each must pass the IP filter again (TOCTOU defense).
- **Body size cap**: hard `io.LimitReader` — **1 MiB (`1 << 20`)**, decided at Phase 9 implementation and exported as `templates.URLImportMaxBodyBytes`.
- **Timeouts**: total request timeout **10 s** (`URLImportTotalTimeout`); idle / TLS-handshake / response-header / dial timeouts **5 s** each (`URLImportIdleTimeout`). Decided at Phase 9 implementation.
- **TLS**: system root CAs only, `MinVersion: tls.VersionTLS12`, **no** `InsecureSkipVerify`, no custom CA injection from URL.
- **User-Agent**: stable identifying string — `"EldenRing-SaveForge Templates-v2-URL-import"` (`URLImportUserAgent`). Decided at Phase 9 implementation.
- **Content-Type acceptance list**: `application/json`, `application/yaml`, `application/x-yaml`, `text/yaml`, `text/plain`. Reject `text/html`, `application/octet-stream`, etc.
- **No body interpretation as code or commands.** YAML is parsed strictly into typed Go structs.
- **No YAML includes / aliases beyond local anchors that resolve to scalar values.** No cross-document references, no `!!include`, no custom tags, no executable types. The implementation phase picks the YAML library (likely `gopkg.in/yaml.v3` decode into typed structs) with these constraints enforced.
- **No authorization (basic / bearer / cookies) in the first phase.** Authenticated downloads are out of scope.
- **No follow-up auto-refresh from the URL.** A URL is only ever fetched on explicit user action.

### 12.4. State invariants

- **The fetch alone never mutates anything.** No file is written, no library entry is created, no workspace is touched until the user clicks an explicit confirm in Apply Preview or in the library save step.
- All apply-side rules (§13) apply to URL-imported templates without exception.

### 12.5. Errors and warnings

- DNS failure / connection refused / TLS error / timeout / body size exceeded / forbidden IP destination / disallowed scheme / bad content-type / parse failure / schema mismatch — each produces a precise user-visible error tagged by category. None of these conditions writes to the library or to the save.

### 12.6. What URL import is **not**

- Not a templating engine. The downloaded document is data, not instructions.
- Not a substitute for the library. URL import always lands in preview first.
- Not a way to bypass any v1 / v2 validation rule.

---

## 13. Preview / apply architecture

### 13.1. The planned `TemplateApplyPlan`

Implementing v2 sections without a coordinating layer would either duplicate apply logic or risk partial state. A planned `TemplateApplyPlan` abstraction is introduced as the single coordinator:

1. **Plan phase** (no mutation): takes a parsed v2 template + the current open save + apply options. Produces an explicit plan: list of per-section operations, their required preconditions, and a per-section issue/warning list. Calls existing validators (`ValidateBuildTemplate`, `PreviewBuildTemplateImport`) and adds new per-section validators.
2. **Confirm phase** (no mutation): the plan is rendered to the user as the apply preview. The user can re-narrow the selection (§8.2). The plan is regenerated.
3. **Apply phase** (mutation, atomic per slot): the plan is executed under the existing per-slot lock model. Each section uses its existing writer; the plan only orchestrates ordering and rollback.
4. **Post-apply validation**: re-runs the integrity gate scan (`GetSaveInventoryIntegrityReport` / `core.ScanDuplicateInventoryIndices`) and any planned per-section sanity check. A regression triggers rollback.

### 13.2. Rollback / atomicity

- **One snapshot per affected slot** taken before any section mutation. On any error (preview, capacity, mutation, post-apply validation), the slot is restored from snapshot.
- For workspace mutations, the existing `deepCopySnapshot` rollback path is reused; for direct slot edits (profile, stats, equipment, talismans, spells), a per-slot byte-level snapshot is used, modelled on `core.SnapshotSlot` / `core.RestoreSlot` already used by the integrity gate.
- The plan never starts mutation until all per-section validators have passed.
- The plan is allowed to abort mid-way only inside the per-slot critical section; the rollback restores the slot to pre-plan state.

### 13.3. Interaction with the integrity gate

- The pre-flight guard in `AddItemsToCharacter` (refuse on duplicate acquisition indices) remains in force. The plan must not bypass it.
- The plan re-checks integrity before mutation and again after mutation. A post-apply integrity regression is treated as a hard failure and triggers rollback.

### 13.4. Interaction with edit session locking

- The plan acquires the same locks as the underlying writers, in the same ascending order (`saveMu.RLock` → `lifecycleMu[charIdx]` → `editSessionsMu` → `sess.mu` → `slotMu[charIdx]`) — see [55 §10](55-build-template.md) and the existing audit notes.
- The plan does not invent a new lock. It composes existing ones inside one critical section.
- Save / SaveAs is forbidden while the plan is mid-mutation; this is naturally enforced by `slotMu[charIdx]`.

### 13.5. Inventory / workspace section

- Apply of `sections.inventory.workspace` continues to be RAM-only inside the active edit session, exactly as today. The user still must click `Save changes` to persist.
- The plan never calls `SaveInventoryWorkspaceChanges` automatically.

### 13.6. Per-section write paths (verified against code)

The apply layer routes each section to a different writer. The plan must compose these explicitly; there is **no** single per-section `slot.Sync…ToData` family beyond `SyncPlayerToData`. The classification below is grounded in code:

- **`profile` (name / level / runes / class / clearCount / Scadutree / Shadow Realm) and `stats` and `profile.talismanSlots` (additional Pouch slot count 0..3) and `weapons` overlay on `inventoryWorkspace`** → reuse the existing path used by `app.go::SaveCharacter`: `vm.ApplyVMToParsedSlot(&charVM, &slot)` (see `backend/vm/character_vm.go:297-345`) followed by `slot.SyncPlayerToData()` (see `backend/core/structures.go:823-860`). All writes happen under `slotMu[charIdx]`, with a per-slot snapshot taken before the call and rollback on any error.
- **`inventoryWorkspace`** → reuse the existing v1 apply path (RAM-only `editor.AddItem` / `editor.UpdateWeapon`, persisted by the user clicking `Save changes` which calls `ApplyWorkspaceSave`). The plan never calls `SaveInventoryWorkspaceChanges` automatically.
- **`appearance.preset`, `appearance.gender`, `appearance.voiceType`** → reuse the existing `app_appearance.go::ApplyPresetToCharacter` and `SetCharacterGender` helpers. **`vm.ApplyVMToParsedSlot` does not map Gender / VoiceType from the VM**, even though `SyncPlayerToData` writes them — so the apply plan must route these through the appearance helpers, not through the profile/stats path. This means the appearance section depends on a separate writer that already exists and is independently undo-managed.
- **`equipment`, `equippedTalismans`, `spells`** → **no existing public write API.** The editor today is read-only for `ChrAsmEquipment` slots 0..9, 12–15, 17–21 ([06-equipment](06-equipment.md): "App-level write API for equipment slots | ❌ None") and for `EquippedSpells` (14 slots in `backend/core/hash.go:150` and `section_hash.go:24`, referenced only by hash recompute). The single existing exception is `EquippedGreatRune` (slot 10), already written by `SyncPlayerToData` at `structures.go:850-852`. Templates v2 **requires new controlled writers** in `backend/core/` for the remaining equipment slots, for equipped talismans, and for the spell loadout. Each new writer must (a) honour the encoded item-ID form per slot type ([06-equipment §encoded item-ID form](06-equipment.md)), (b) respect the hash 7/8 dependency, (c) take `slotMu[charIdx]`, (d) be covered by per-platform round-trip tests (PC + PS4). These new writers are introduced in the corresponding Phases 7a / 7b / 7c (see §17).
- Per-section snapshot for rollback: the plan takes one snapshot of `slot.Data` per affected slot before any mutation in the slot's critical section, using the `core.SnapshotSlot` / `core.RestoreSlot` pattern already used by the integrity gate.

### 13.7. Equipment slot referential integrity

- If `sections.equipment` references an item that is not present in the target character's inventory, the plan's default behavior is **warning + leave the slot unchanged** (no silent auto-add). An optional opt-in `addMissingEquippedItems: true` may be considered in a later phase, but must not be the default.

### 13.8. Appearance via preset (later phase)

- When introduced, appearance apply goes through `app_appearance.go::ApplyPresetToCharacter` only. Raw FaceData is never written from a template.

### 13.9. Post-apply user step

- For inventory.workspace, the user still clicks `Save changes` to persist to `slot.Data`.
- For direct slot edits (profile, stats, equipment, talismans, spells), the changes are already in `slot.Data` after apply, but only persisted to disk on the next `WriteSave`/`SaveAs` — matching the existing behavior of `SaveCharacter`.

---

## 14. Weapon level override semantics

### 14.1. Goal

Allow the user to, at apply time, override the upgrade level of weapons that **come from the template**, separately for standard and somber/special weapons, without touching:

- Weapons already on the target character that are not in the template.
- The `infusionName` carried by the template's weapons.
- The `aowItemID` carried by the template's weapons.

### 14.2. UI controls (planned)

Three independent controls on the Apply Preview screen, each defaulting to `Keep`:

| Control | Default | Range |
|---|---|---|
| `Standard weapons (+0..+25)` | `Keep` | `Keep` or `Set to +N` with `0 ≤ N ≤ 25` |
| `Somber/special weapons (+0..+10)` | `Keep` | `Keep` or `Set to +N` with `0 ≤ N ≤ 10` |
| Non-upgradeable (MaxUpgrade=0) | locked at +0 | informational only |

### 14.3. Classification source

- Standard vs somber is read from `backend/db/data/types.go::WeaponStatsV1.IsSomber` and `MaxUpgrade`, which are populated from `regulation.bin` (`EquipParamWeapon`).
- Non-upgradeable weapons have `MaxUpgrade == 0` and are never affected by an override.

### 14.4. Apply path

- The override is applied **in the plan layer** before each weapon is handed to `editor.AddItem` / `editor.UpdateWeapon`. The encoded item ID is recomputed via the existing `editor.encodeWeaponItemID(baseID, level, infusionName)`.
- Per-weapon `MaxUpgrade` from DB is the hard clamp. A request to `Set to +N` with `N > MaxUpgrade` results in `N := MaxUpgrade` and a per-item warning in the report (`upgrade_clamped_by_override`, planned code).
- `infusionName` and `aowItemID` from the template are passed through unchanged.
- Override applies to both `inventoryItems` and `storageItems` if both sections are part of the template.
- Helper location: ✅ Done — the pure clamp helper lives in `backend/editor/weapon.go` as the exported `editor.ClampUpgrade` (relocated from the old `app.go::clampUpgrade`, behaviour byte-for-byte unchanged).
- ✅ Shipped 2026-05-31 (Phase 6b, v1 `inventory.workspace` Apply path only) — the v1 apply path in `app_templates.go::applyTemplateItemsToWorkspace` now calls `applyWeaponLevelOverride` **after** each template-side `editor.UpdateWeapon` patch. The override switches on `editor.EditableItem.MaxUpgrade` (populated from `db.GetItemDataFuzzy` by `editor.AddItem`): `25` consumes `StandardLevel`, `10` consumes `SomberLevel`, `0` is skipped with `templates.IssueCodeWeaponUnupgradeable` ("weapon_unupgradeable") on `report.Warnings`, any other value is a silent skip. Over-cap requests are clamped via `editor.ClampUpgrade(req, MaxUpgrade)` and re-applied through `editor.UpdateWeapon{Upgrade: &clamped}` with `templates.IssueCodeWeaponLevelClamped` ("weapon_level_clamped") on `report.Warnings`. The override never adds, removes, or relocates items and never touches `Infusion` or `AoW`. Mutation stays entirely inside the active `InventoryWorkspaceSnapshot`; no bytes are written to `slot.Data` from the override path, and `SaveInventoryWorkspaceChanges` remains the only commit point. The v2 inventory apply remains gated by the `inventory.workspace` scope guard in `app_templates_v2_apply.go` — Phase 6b is a v1 apply-path option, not a new v2 schema section.

### 14.5. Why a single shared level for all weapons is wrong

- Standard upgradeable weapons cap at `+25`; somber/special cap at `+10`; some weapons cap at `+0`.
- A naive single global `+N` with implicit clamp produces silently inconsistent results (e.g. user picks `+25`, expects uniform reinforcement, gets silently mixed levels).
- Splitting the control into Standard / Somber expresses the user intent precisely and aligns with the data model.

### 14.6. Out of scope for this override

- The override does not change infusion or AoW.
- The override does not add or remove weapons.
- The override does not affect weapons on the target character that are not part of the template.

---

## 15. Multi-character pack as a later phase

### 15.1. Position in the roadmap

Multi-character packs (`scope: pack`) are **deferred** to a later phase. The first Templates v2 iteration ships single-character (`scope: single`) only.

### 15.2. Planned shape (sketch only — final schema deferred)

- The YAML carries `scope: pack` and a list of per-character entries, each with its own `sections` and `selection`.
- The applier requires a mapping `sourceCharacter → destinationSlot` chosen by the user. Default mappings (e.g. identity) require an explicit user confirmation step.
- The applier handles slot occupancy: occupied destination slots require an explicit replace confirmation; an empty destination slot is filled if and only if the user opts in.
- The plan executes each character as its own per-slot critical section, with per-slot rollback on failure. A failure in one slot does not silently leave another slot mutated.

### 15.3. Constraints regardless of when this phase ships

- All forbidden-fields rules (§4.2) and apply rules (§13) apply per-slot identically.
- The mapping UI must be explicit. Implicit / silent slot assignment is forbidden.
- The integrity gate runs per-slot, pre- and post-apply.

---

## 16. Risk matrix

Each risk is classified as one of:

- `safe / straightforward` — reuses existing patterns, minimal new design surface.
- `requires design decision` — needs an open product decision before implementation can begin.
- `high-risk / must not implement without separate approval` — needs an explicit user sign-off at the implementation phase, possibly with extra guardrails.

| Risk | Class | Notes |
|---|---|---|
| Sidebar entry point + new modal shell | safe / straightforward | Reuses existing modal patterns; only new UI surface. |
| Additive schema (`version: 2`, new sections, `selection`) | safe / straightforward | Reader range becomes `1 ≤ v ≤ 2`; v1 reader rejects v2 via existing path. |
| Keeping the library JSON-internal | safe / straightforward | No on-disk migration; recovery semantics unchanged. |
| Adding YAML serializer / deserializer | requires design decision | Library choice + struct-tag policy (single source of truth across JSON + YAML). |
| `selection` semantics (boolean vs object per group) | requires design decision | Per-stat vs per-item-id granularity to be finalized. |
| Profile / stats apply path (Level / Class / Souls / SoulMemory / 8 stats / CharacterName / ScadutreeBlessing / ShadowRealmBlessing / ClearCount / additional `profile.talismanSlots` 0..3) | safe / straightforward | Reuses verified existing path `vm.ApplyVMToParsedSlot` → `slot.SyncPlayerToData` (`app.go::SaveCharacter`). |
| Gender / VoiceType apply path | requires design decision | `vm.ApplyVMToParsedSlot` does **not** map these from the VM; must reuse `app_appearance.go::ApplyPresetToCharacter` / `SetCharacterGender`, not the profile/stats path. |
| Equipment slot write path (`ChrAsmEquipment` slots 0..9, 12–15, 17–21) | requires design decision + new writer | No existing public write API ([06-equipment](06-equipment.md) "App-level write API for equipment slots | ❌ None"). New controlled writer required for Phase 7b; respects hash 7/8 dependency. |
| Equipped talismans write path (`ChrAsmEquipment` slots 17–21) | requires design decision + new writer | Same as equipment; companion to Phase 7b, scheduled as Phase 7c. Must respect `profile.talismanSlots` Pouch limit. |
| Equipped spell loadout write path (`EquippedSpells` 14 slots) | requires design decision + new writer | No existing public write API; only hash recompute references the field today. Phase 7d. |
| Equipment referential integrity (template references item not in target inventory) | requires design decision | Default = warn + skip; opt-in `addMissingEquippedItems` deferred (§13.7). Applies to Phase 7b/7c. |
| Additional Talisman Pouch slot count (`profile.talismanSlots`, 0..3) | safe / straightforward | Already written by `SyncPlayerToData` (`structures.go:841`); pure byte field, no raw event-flag write required. Distinct from equipped-talismans writer. |
| Appearance via preset name | requires design decision | Reuses existing `app_appearance.go::ApplyPresetToCharacter`. Limited to entries in `data.Presets`; raw FaceData blob is a high-risk separate decision. |
| Raw FaceData | high-risk / must not implement without separate approval | Out of scope for first v2 iteration. |
| Raw event flag manipulation | high-risk / must not implement without separate approval | Excluded by §4. Any future opt-in must come with named-module mediation. |
| PvP preparation state in templates | requires design decision | Only via named modules (e.g. `pvp.colosseums`), never raw flags. |
| Weapon level override (Standard + Somber, separate) | safe / straightforward | Reuses existing `editor.ClampUpgrade` (✅ relocated to `backend/editor/weapon.go`, see §14.4) + `encodeWeaponItemID` (`backend/editor/weapon.go`). |
| Inventory / storage rebuild semantics for added weapons | inherited from v1 — safe | Same fail-closed rules. |
| Acquisition indices / `NextAcquisitionSortId` interaction | inherited from v1 — safe | Templates never expose these; the integrity gate continues to guard. |
| AoW handles | inherited from v1 — safe (with care) | Only `aowItemID` in YAML; fail-closed compat check unchanged. |
| Equipment dependent on items not in inventory | requires design decision | See §13.7. |
| File import (YAML) | safe / straightforward | Existing file dialog + new parser. |
| URL import — SSRF, redirect TOCTOU, body size, scheme | high-risk / must not implement without separate approval | Strict guards required (§12). |
| URL import — YAML includes / aliases / executable types | high-risk / must not implement without separate approval | Struct-typed decode only. |
| Schema migration for v2 → v3 in the future | requires design decision | Out of scope; document the policy at the time. |
| Migration / coexistence of `Export Template ▾` dropdown and new sidebar entry | requires design decision | Dropdown retained in the first phase; later decision separate. |
| Multi-character pack | requires design decision | Whole pack feature deferred to a later phase (§15). |
| Per-platform parity (PC vs PS4) for template apply | safe — but to be validated per phase | Both round-trip tests must remain green for every feature phase that touches `backend/core/`. |
| Concurrency with `WriteSave`, edit session lifecycle, clone/delete | inherited from v1 — safe | Plan acquires existing locks in the existing ascending order. |
| Backwards compatibility for users sharing v1 files | safe / straightforward | v2 readers always accept v1 documents. |

---

## 17. Recommended phased implementation plan

Each phase is small, independently shippable, and requires a separate user approval before it starts. No phase commits code without going through the standard workflow in `~/.claude/CLAUDE.md` (Plan → OK → Implementation → Tests → Verification → Git).

### Ordering rationale

The first user-visible value is the public sharing format (YAML) for the **already-implemented** v1 inventory/storage scope, behind a stable sidebar entry. Schema expansion for full-character sections comes after that, because:

- YAML is the headline interoperability feature for the user community and can be delivered against the v1 scope without any save-mutation risk.
- The v1 inventory/storage scope is already stable, tested, and bounded — it is the safest surface on which to stabilise the YAML transport layer.
- New full-character sections require new write paths in `backend/core/` (see §7, §13.6) and must not block delivering YAML for the existing scope.
- Each new write path can then be added independently, behind its own per-phase approval.

### Phase 0 — this document and product decisions (current)

- **Status**: ✅ Shipped.
- **Goal**: produce this design document; resolve open decisions in §18.
- **Files**: this spec + the PL mirror; README / BOOK_PLAN registrations.
- **Backend / Frontend impact**: none.
- **Tests**: none.
- **Manual validation**: review.
- **Risks**: none.
- **Out of scope**: any code change.
- **Requires separate user decision before continuing**: completed.

### Phase 1 — sidebar entry + Templates shell wired to existing v1 backend

- **Status**: ✅ Shipped.
- **Goal**: add the blue `Templates` button in `frontend/src/App.tsx`; open a shell that exposes Library / Import-from-file / Export-from-current-session, all bound to the **existing v1 Wails methods**. No schema change, no apply change.
- **Files (planned scope)**: `frontend/src/App.tsx` (sidebar JSX + modal state), new `frontend/src/components/templates/TemplatesShellModal.tsx` (wrapper), tests for the new shell.
- **Backend impact**: none (reuses existing bindings).
- **Frontend impact**: new wrapper, new sidebar button, possible `sessionID` lift (one of the options in §6.4).
- **Tests**: render tests for the shell; visibility tests for the button; no regression in `SortOrderTab` dropdown.
- **Manual validation**: open the app, confirm the button appears, confirm Library / Import / Export still work exactly as v1.
- **Risks**: minor refactor of `sessionID` passing.
- **Out of scope**: any schema change, any YAML, URL import, granular selection, full-character sections.
- **Requires separate user decision before continuing**: completed.

### Phase 2 — public YAML import / export for v1 inventory + storage

- **Status**: ✅ Shipped (split into 2A backend YAML I/O + 2B frontend dialog wiring).
- **Goal**: introduce a YAML representation of the **existing v1 schema** as the public sharing format. The local library remains JSON-internal per §10.1. Import of `.yaml` files transcodes to JSON for library storage. No new schema fields, no full-character sections.
- **Files (planned scope)**: `backend/templates/yaml.go` (new), `go.mod` (new YAML dependency, strict struct-typed decode), `app_templates.go` (new Wails bindings `ExportBuildTemplateAsYAMLToFile`, `ExportLibraryTemplateAsYAMLToFile`, file import accepts `.yaml`), frontend dialog wiring.
- **Backend impact**: new serializer/deserializer; library on disk stays JSON; existing JSON paths unchanged.
- **Frontend impact**: dialog filters include `.yaml`; preview modal accepts YAML payload identically to JSON.
- **Tests**: YAML ↔ JSON round-trip for v1 payloads; reject unsupported YAML tags / anchors expanding cross-document; reject body that does not validate against `ValidateBuildTemplate`.
- **Manual validation**: export v1 template as YAML, hand-edit the file, re-import, confirm preview matches, confirm apply to workspace works exactly as before.
- **Risks**: YAML library choice — must enforce strict, struct-typed decode (open decision §18 #1, resolved by adopting `gopkg.in/yaml.v3` with struct-typed decode).
- **Out of scope**: schema v2 fields, full-character sections, URL import.
- **Requires separate user decision before continuing**: completed.

### Phase 3 — additive schema v2 + `selection` (export-only, no apply)

- **Status**: ✅ Shipped (split into 3A structural schema draft, 3B.0 apply guard, 3B pure builder for profile/stats, 3C metadata for preview/library, 3C.1/3C.2 App-layer JSON + YAML export and Save to Library from `charIndex`, 3D.0 bindings regen, 3D.1 UI v2 metadata badge, 3D.2a/2b CreateTemplateV2Modal wiring).
- **Goal**: extend `backend/templates/schema.go` to declare `version: 2`, the new optional sections (placeholder shape only), and `selection`. Update `ValidateBuildTemplate` to accept the extended shape. Reader range becomes `1 ≤ v ≤ 2`. Writers can emit v2 documents that contain only the v1 workspace section (semantically equivalent to v1).
- **Files (planned scope)**: `backend/templates/schema.go`, `backend/templates/schema_test.go`, `backend/templates/export.go` (builder extended), `backend/templates/import.go` (validator extended), YAML mapping kept aligned (assuming Phase 2 has shipped first).
- **Backend impact**: pure type extension; no apply-side change yet.
- **Frontend impact**: none.
- **Tests**: extensive schema_test scenarios in both directions, including v1 → v2 reader compat and v2-only-with-workspace round-trip; v1 reader (older app build) must reject v2 cleanly via `ValidateBuildTemplate`.
- **Manual validation**: open an existing v1 library entry; confirm it still loads and applies; export it as v2; confirm round-trip.
- **Risks**: silent JSON / YAML field collisions if tag names overlap — guarded by tests.
- **Out of scope**: apply of new sections, weapon override, equipment / talismans / spells writers.
- **Requires separate user decision before continuing**: completed.

### Phase 4 — export + preview of new safe sections (no apply yet)

- **Status**: ✅ Shipped (CreateTemplateV2Modal drives per-section + per-field selection; preview shows v2 metadata + selected sections / fields; apply button absent for v2; v1 workspace apply unchanged).
- **Goal**: implement the `selection` object on the export side (per-section / per-stat checkboxes) and per-section preview validators. The apply button stays hidden for the new sections in this phase; the v1 workspace apply path is unchanged.
- **Files (planned scope)**: `backend/templates/export.go`, `backend/templates/import.go` (additive per-section validators with new issue codes), `frontend/src/components/templates/ExportTemplateModal.tsx`, `frontend/src/components/templates/ImportTemplatePreviewModal.tsx`.
- **Backend impact**: builder respects `selection`; per-section validators added.
- **Frontend impact**: new UI controls on export; preview renders new sections with warnings/errors.
- **Tests**: builder emits only selected sections / sub-fields; round-trip; per-section preview cases.
- **Manual validation**: export a "stats only" v2 template; preview it; confirm structure and that the apply button is not offered for new sections yet.
- **Risks**: low.
- **Out of scope**: applying new sections.
- **Requires separate user decision before continuing**: completed.

### Phase 5 — apply: profile + stats (minimal `TemplateApplyPlan`) — ✅ Shipped 2026-05-31

- **Goal**: implement the safest subset of the planned `TemplateApplyPlan` (§13). Apply only the fields that the existing `vm.ApplyVMToParsedSlot` actually maps from the VM and that `slot.SyncPlayerToData` writes to `slot.Data`:
  - `profile.name`, `profile.level`, `profile.souls`, `profile.soulMemory` (with the existing `runesCostForLevel` clamp), `profile.clearCount` (cap 7), `profile.scadutreeBlessing`, `profile.shadowRealmBlessing`, `profile.talismanSlots` (additional Pouch slot count 0..3, clamped), `stats.*` (all 8).
  - `profile.class` is intentionally **skipped** by the Phase 5 writer and surfaced through `ApplyTemplateV2Result.Skipped`; `className` is **not** an alias of `class`.
  - All of the above goes under `slotMu[charIdx]` with a per-slot `core.SnapshotSlot` taken first and `core.RestoreSlot` on any error. `clearCount` flags and `ProfileSummary` side effects are recomputed on success.
- **Files (shipped scope)**: `app_templates_v2_apply.go` (`ApplyBuildTemplateV2ToCharacterJSON`, `ApplyBuildTemplateV2FromLibraryToCharacter`, `ApplyBuildTemplateV2FromFileToCharacter`, `ApplyTemplateV2Options`, `ApplyTemplateV2Result` with `Character` typed as `vm.CharacterViewModel`), bindings regenerated for the same symbols, UI in `frontend/src/components/templates/TemplatesShellModal.tsx` + `TemplateLibraryModal.tsx` (library Apply, inline confirm, `mode: "append"`) and `frontend/src/components/templates/ImportTemplatePreviewModal.tsx` (Phase 5D.2 — direct imported-YAML Apply button + gating), `frontend/src/App.tsx` (post-apply refresh of `inventoryVersion`, `saveLoadKey`, slots, undo — reused unchanged by Phase 5D.2).
- **Backend impact**: new apply layer; reuses existing writers exactly. Phase 5D.2 added no backend or bindings changes.
- **Frontend impact**: Apply enabled on library entries and on imported-YAML previews whose `selectedSections ⊆ { profile, stats }`; v2 entries carrying any other section remain disabled; v1 imported templates never show the new v2 Apply button. The direct imported-YAML Apply path reuses `ApplyBuildTemplateV2ToCharacterJSON` against the canonical JSON already produced by the import preview — no second file dialog, no TOCTOU re-read between preview and apply. `ApplyBuildTemplateV2FromFileToCharacter` exists backend/bindings-side but is intentionally left unwired in UI; supported flows are now both `Import YAML → Save to Library → Apply from Library` and `Import YAML → Preview → Apply to character`.
- **Tests**: backend apply happy path; rollback on error; `profile.class` reported in `Skipped`; library + file delegation paths covered; frontend (Phase 5D.2) covers v1 imports never offering the new button, all gating failure paths for v2 imports, click forwarding to `ApplyBuildTemplateV2ToCharacterJSON` with `mode: "append"`, `applied=true` success path (close + toasts + `onCharacterTemplateApplied`), `applied=false` and thrown-error paths (error toast + preview stays open), and Save-to-Library independence.
- **Manual validation**: 2026-05-31 — Phase 5D.1: applied a v2 library entry with profile + stats selection to an active character on `feature/templates-v2-apply-profile-stats`; inline confirm fires; Apply succeeds; selected fields change; post-apply refresh reflects the new state; v1 entries remain disabled in the global shell (no `sessionID`); unsupported v2 entries remain disabled. Phase 5D.2: on `feature/templates-v2-direct-yaml-apply`, importing a v2 YAML with `selectedSections ⊆ { profile, stats }` through `Import YAML from File…` and clicking "Apply to character" applied the same fields the library path applies; `profile.class` skip surfaced via info toast when `class` was selected; the preview closed on success and `App.tsx`'s refresh dance updated the visible state; v1 imported YAMLs continued to show only `Save to Library` with no v2 Apply button; v2 imports carrying unsupported sections kept Apply disabled with the supported-scope tooltip; the Phase 5D.1 library Apply path remained unchanged.
- **Risks**: respected — existing locking and integrity gate were preserved. Phase 5D.2 introduced no new lock surface; it reused Phase 5D.1's endpoint as-is.
- **Out of scope**: Gender / VoiceType (Phase 8 via appearance helpers), equipment / equipped talismans / spells / appearance / weapon-level override; apply-time value editing / overrides for the profile/stats subset shipped in Phase 6 below.
- **Requires separate user decision before continuing**: completed.

### Phase 6 — apply-time overrides for profile + stats — ✅ Shipped 2026-05-31

- **Goal**: let the user edit profile + stats values **before** the apply reaches the backend, on the same surfaces Phase 5 already covers (direct YAML import preview + library list). Reuse the Phase 5 backend writer with no new backend code, no new bindings, and no `App.tsx` change.
- **Approach**: frontend-only mutation of the canonical JSON the user already previewed (direct YAML) or stored in the library (library path). The mutated JSON is posted through the existing `ApplyBuildTemplateV2ToCharacterJSON(charIdx, mutatedCanonicalJSON, { mode: "append" })`; the library "Apply with overrides…" path obtains the canonical JSON for an existing entry through the already-shipped `PreviewBuildTemplateFromLibrary` binding instead of adding a new endpoint.
- **Files (shipped scope)**: `frontend/src/components/templates/ApplyOverridesPanel.tsx` (new, exports `ApplyOverridesPanel`, `ApplyOverridesModal`, and the pure `applyOverridesToCanonical` helper), `frontend/src/components/templates/ImportTemplatePreviewModal.tsx` (second v2 button `Apply with overrides…` next to the existing `Apply to character`), `frontend/src/components/templates/TemplateLibraryModal.tsx` (per-entry `Apply with overrides…` button next to the existing Apply), `frontend/src/components/templates/TemplatesShellModal.tsx` (shared `OverridesSource` discriminator + handlers for both surfaces). Frontend tests across all four components (+1 new test file). Backend, bindings, and `App.tsx` are untouched.
- **Editable scope**: identical to the Phase 5 writer — `profile.{name,level,runes,soulMemory,clearCount,scadutreeBlessing,shadowRealmBlessing,talismanSlots}` and all eight `stats.*`. `profile.class` is rendered read-only with a "Skipped on apply (Phase 5)" hint instead of an editable input.
- **UI ranges (mirror schema validator)**: `level [1, 713]`, `clearCount [0, 7]`, `scadutreeBlessing [0, 20]`, `shadowRealmBlessing [0, 10]`, `talismanSlots [0, 3]`, stats `[1, 99]`. `runes` carries a soft warning above `999_000_000` but is not hard-capped. The backend remains the source of truth for all validation; the UI pre-checks ranges to keep the Apply button honest and surfaces inline error copy per field.
- **Selection semantics**: toggling a field off removes both `sections.{profile,stats}[field]` and `selection.{profile,stats}[field]` in the mutated JSON. Toggling a field on adds both. The Phase 5 contract — "applied = selected ∧ present" — is preserved unchanged.
- **Backend impact**: none. `ApplyTemplateV2Options` keeps its single `Mode` field; the JSON endpoint re-validates everything end-to-end.
- **Frontend impact**: two new buttons (one on imported preview, one per v2 library row); one new modal; one new pure helper; existing `Save to Library` button on the import preview remains independent and persists the original canonical JSON, not the in-modal edits. v1 templates never see the new buttons. v2 templates with unsupported sections (equipment / spells / equippedTalismans / appearance / inventory.workspace) keep both v2 buttons disabled with the existing "profile / stats only in this phase" tooltip. The fast library Apply path through `ApplyBuildTemplateV2FromLibraryToCharacter` is unchanged.
- **Tests**: +43 frontend cases — 19 in `ApplyOverridesPanel.test.tsx` (new), +7 in `ImportTemplatePreviewModal.test.tsx`, +5 in `TemplateLibraryModal.test.tsx`, +12 in `TemplatesShellModal.test.tsx`. Covers rendering / mutation / range validation / soft cap / toggle-off removal / `profile.class` read-only / preservation of non-profile/stats sections / invalid-JSON banner / both surfaces forwarding the mutated JSON / success-close / `applied=false` and thrown-error keeping the modal open / cancel discarding edits / invalid value disabling Apply / fast library Apply path untouched / `PreviewBuildTemplateFromLibrary` returning no canonical JSON surfacing an error toast / `profile.class` skip info toast.
- **Manual validation**: 2026-05-31 — on `feature/templates-v2-apply-overrides`, edited profile + stats values through both the direct YAML import path and the library `Apply with overrides…` path; the edits landed on the selected character without touching unrelated fields; the fast library Apply path remained unchanged; v1 imports continued to show only the legacy `Save to Library` action with no overrides button; v2 imports carrying unsupported sections kept the buttons disabled with the supported-scope tooltip; cancelling the overrides modal discarded edits with no save mutation; `Save to Library` continued to persist the original canonical JSON, ignoring the in-modal edits.
- **Risks**: respected — Phase 6 introduces no new lock surface, no new write path, no new endpoint. The backend Phase 5 contract is the only mutation site.
- **Out of scope**: weapon level override at apply time (Phase 6b below), inventory / storage / equipment / spells / appearance / sort order / world progress edits at apply time, item quantities, URL import, multi-character pack, "Save edited copy" of an in-modal edit back to the library.
- **Requires separate user decision before continuing**: completed.

### Current Apply-with-overrides contract — ✅ Updated 2026-07-28

- `Apply with overrides…` no longer accepts a manual `profile.level`. The frontend removes `profile.level` from the mutated canonical JSON and sends the runtime-only `ApplyTemplateV2Options.DeriveLevelFromStats = true`. The backend derives the final level as `max(1, sum(eight effective stats) - 79)` after applying the selected stat values.
- All eight attributes use the same shared slider + number-input component as Character → Attributes. Unselected attributes use the target character's current values. The displayed calculated level therefore matches the effective final stat block, not only the fields present in the template.
- Starting class is an explicit checkbox + dropdown populated by `GetStartingClasses`. The runtime-only `ClassOverride *ClassOverride{ClassID}` distinguishes “not selected” from valid class ID `0`. Changing the dropdown raises and enables any attributes below the new class minimum; the backend independently rejects unknown classes or below-minimum final stats before any mutation.
- An explicit Soul Memory override must be at least `vm.MinimumSoulMemoryForLevel(calculatedLevel)`. A lower value is rejected before the undo snapshot or any slot/workspace write. If Soul Memory is not selected, the existing `ApplyVMToParsedSlot` normalization may raise the persisted value to the same minimum; the modal displays that effective value.
- Direct Apply is unchanged: it still honours template `profile.level`, skips template `profile.class`, and does not enable the new derived-level preflight.
- The existing weapon controls remain titled **Weapon Levels**. Spirit Ashes are intentionally not part of this phase because they are not yet an editor-supported add/update category in the template workspace pipeline.
- Every Templates dialog consumes `Escape` at its dialog root and closes only the topmost modal. Escape is ignored while the modal owns an in-flight apply/preview/save operation.
- Apply-with-overrides stays atomic: class/stat/level/Soul Memory validation runs against the projected VM before `pushUndoLocked` and before any slot or workspace mutation. Rejection leaves slot bytes, workspace and undo depth unchanged.

### Phase 6b — weapon level override for the v1 inventory.workspace Apply path — ✅ Shipped 2026-05-31

- **Goal**: let the user, at apply time on the existing v1 `inventory.workspace` Apply path (the `Apply Template ▾` action inside `SortOrderTab.tsx`), force every standard-upgradeable weapon the template adds to `+N` and every somber/special weapon to `+M`, clamped to each weapon's `MaxUpgrade` from the DB. Default = no override (`Enabled = false`), behaviour byte-for-byte identical to the pre-Phase-6b path. No v2 schema change, no v2 inventory writer, no equipment writer.
- **Files (shipped scope)**: `backend/templates/import.go` (two new `IssueCode*` warning codes: `IssueCodeWeaponLevelClamped = "weapon_level_clamped"`, `IssueCodeWeaponUnupgradeable = "weapon_unupgradeable"`); `app_templates.go` (additive `WeaponLevelOverride` struct, additive `WeaponLevelOverride *WeaponLevelOverride` field on the existing `ApplyTemplateOptions`, `validateWeaponLevelOverride` helper, new `applyWeaponLevelOverride` helper, extended `applyTemplateItemsToWorkspace` signature); `app_templates_weapon_override_test.go` (**new**, ~390 lines, 14 test functions / 16 cases with subtests); `frontend/src/components/SortOrderTab.tsx` (new state, parsers, `buildWeaponLevelOverride` payload builder, override panel inside the existing Templates dropdown — `weapon-override-panel` testid with `weapon-override-enabled` master checkbox and two number inputs `weapon-override-standard` range `0..25` / `weapon-override-somber` range `0..10`, inline `weapon-override-error` validation, override-warning toast filter); `frontend/src/components/SortOrderTab.test.tsx` (+233 lines, new `Phase 6b weapon level override` block, +8 cases); `frontend/wailsjs/go/models.ts` regenerated by `make build`'s internal `wails generate module` step (adds the `WeaponLevelOverride` class and the optional `weaponLevelOverride?: WeaponLevelOverride` field on `ApplyTemplateOptions`). `TemplatesShellModal`, `ApplyOverridesPanel`, `ImportTemplatePreviewModal`, `TemplateLibraryModal`, `App.tsx`, and the v2 apply layer (`app_templates_v2_apply.go`) are intentionally untouched.
- **Runtime option shape (final)**:
  ```go
  type WeaponLevelOverride struct {
      Enabled       bool `json:"enabled,omitempty"`
      StandardLevel *int `json:"standardLevel,omitempty"`
      SomberLevel   *int `json:"somberLevel,omitempty"`
  }
  ```
  Both level pointers are independent: the UI can target standard only, somber only, or both at once. `Enabled = false` makes the entire override a no-op regardless of pointer values; `validateWeaponLevelOverride` rejects `Enabled = true` with both pointers nil and rejects negative levels (`StandardLevel < 0` or `SomberLevel < 0`) with the standard `ApplyBuildTemplate: …` error prefix, **before** any workspace mutation runs.
- **Apply layer**: `applyTemplateItemsToWorkspace` now threads the override through and calls `applyWeaponLevelOverride` **after** each template-side `editor.UpdateWeapon` patch (Upgrade / Infusion / AoW from the template). The helper switches on `added.MaxUpgrade` (already populated by `editor.AddItem` via `db.GetItemDataFuzzy` — see §14.3): `25` → standard (uses `StandardLevel` if non-nil); `10` → somber/special (uses `SomberLevel` if non-nil); `0` → unupgradeable; any other value → silent skip. For standard / somber, the helper computes `clamped := editor.ClampUpgrade(req, added.MaxUpgrade)` and calls `editor.UpdateWeapon(snap, added.Handle, container, editor.WeaponPatch{Upgrade: &clamped})`. If `clamped != req`, a `templates.IssueCodeWeaponLevelClamped` warning is appended to `report.Warnings`. For unupgradeable, a `templates.IssueCodeWeaponUnupgradeable` warning is appended and the override is skipped. The override never adds, removes, or relocates items, and never touches `Infusion` or `AoW`. Mutation stays entirely inside the active `InventoryWorkspaceSnapshot`; no bytes go to `slot.Data` from the override path itself; `SaveInventoryWorkspaceChanges` remains the only commit point and is never called automatically by the override.
- **UI placement decision**: controls live inside the existing `SortOrderTab.tsx` Templates dropdown so this phase ships without touching any of the four global Templates modals. The global Templates shell does not expose the override because its v2 Apply paths did not reach the v1 `inventory.workspace` writer when Phase 6b shipped; Phase 7a shipped the v2 `inventory.workspace` apply path and Phase 7a.2 added a sibling `WeaponLevelOverridePanel` inside the existing `ApplyOverridesModal` for the v2 surface — the v1 dropdown stays in place byte-for-byte. Whether to relocate / consolidate the v1 dropdown is now a separate decision (Phase 12). Empty number fields mean "leave that class alone" (the corresponding pointer stays nil in the payload); the inline `weapon-override-error` element blocks Apply when the panel is enabled with both fields empty or either field out of range.
- **Backend impact**: additive option on the existing apply DTO; new pure helpers `validateWeaponLevelOverride` + `applyWeaponLevelOverride`; existing template-side writer unchanged. v2 `inventory.workspace` scope guard preserved.
- **Frontend impact**: one new panel (testid `weapon-override-panel`) inside the Templates dropdown; one new payload-builder helper; one new toast filter for override warnings. No other UI surface changed.
- **Tests**: targeted `go test . -run 'TestApplyTemplate_Override|TestValidateWeaponLevelOverride'` — all PASS (14 functions / 16 cases with subtests). Cases: validator accepts nil + disabled; validator rejects `Enabled = true` with both pointers nil; validator rejects negative `StandardLevel` and `SomberLevel`; override `nil` and `Enabled = false` leave upgrade untouched; `Enabled = true` with both fields nil is rejected before any workspace mutation; `StandardLevel` only touches standard weapons; `SomberLevel` only touches somber weapons; both together touch each class independently; `+26` standard / `+11` somber requests are clamped down with `IssueCodeWeaponLevelClamped` and land at `+25` / `+10`; values exactly at `MaxUpgrade` produce no warning; `MaxUpgrade == 0` (unarmed) emits `IssueCodeWeaponUnupgradeable` and skips; on preview error the workspace stays unchanged; clamp to zero from a zero request emits no warning. Full backend `go test . ./backend/... ./tests/...` 8/8 packages PASS; `go vet` clean; `tsc --noEmit` clean; targeted vitest for `SortOrderTab.test.tsx` 31 PASS (8 new for Phase 6b); full vitest 16 suites / 328 PASS; `make build` PASS.
- **Manual validation**: 2026-05-31 on `feature/templates-v1-weapon-level-override`. Applied a v1 template with mixed standard + somber + unupgradeable weapons under each control combination (override off / standard only / somber only / both / standard above `+25` / somber above `+10`); the per-class behaviour matched the warning lines surfaced by the report; the workspace mutated only through `editor.UpdateWeapon`; the user still committed by `Save changes`; the Phase 5 / 5D.2 / 6 v2 Apply paths and the Phase 9 URL import path were unaffected.
- **Risks**: respected — Phase 6b introduces no new lock surface, no new write path, no new endpoint. Mutation stays inside the existing workspace edit session, gated by the existing `slotMu[charIdx]` of `applyTemplateItemsToWorkspace`'s caller.
- **Out of scope**: equipped-weapon writers (Phase 7b); changing `Infusion` or `AoW` (the template's own values pass through unchanged); per-weapon (rather than per-class) override; direct save mutation through `core.PatchWeaponItemID` from the template apply. (Phase 7a.2 below lifted the override into the v2 `inventory.workspace` apply path; the v1 dropdown semantics remain unchanged.)
- **Requires separate user decision before continuing**: completed.

### Phase 7a — v2 `inventory.workspace` apply to active Inventory Edit Session — ✅ Shipped 2026-05-31

- **Goal**: ship the first real v2 apply path for `inventory.workspace`. Until this phase the v2 apply layer (`app_templates_v2_apply.go`) rejected `inventory.workspace` outright through the scope guard inherited from Phase 5. Phase 7a lifts that guard for `inventory.workspace` only and routes the v2 payload through the **active `InventoryEditSession` / `InventoryWorkspaceSnapshot`** so the writes land in the workspace that `SortOrderTab.tsx` already operates on — never directly into `slot.Data`. The user opens the Sort Order workspace first, applies the v2 template (from the library, the direct YAML import preview, the URL import preview, or `Apply with overrides…`), and commits the change exactly as today through `Save changes` (`SaveInventoryWorkspaceChanges`). No equipment / equipped-talismans / spells / appearance writer — those remain Phase 7b / 7c / 7d / 8. The Phase 6b weapon level override is intentionally **not** wired into the v2 path in this phase — it stays a v1 `SortOrderTab.tsx` Templates dropdown feature; the v2 inventory apply passes a hard-coded `nil` override into `applyTemplateItemsToWorkspace`. Wiring Phase 6b into v2 was tracked as Phase 7a.2 below and has since shipped — the `nil` pin has been replaced by `opts.WeaponLevelOverride`.
- **Approach**: the apply layer classifies the parsed v2 payload into three flags — `hasProfile`, `hasStats`, `hasInventory` — and gates the work on them. For `hasInventory == true` the apply acquires the caller-supplied session (full `lifecycleMu → sess.mu` order preserved), verifies `sess.CharacterIndex == charIdx`, runs capacity preflight on the **existing** workspace before any mutation, takes a `core.SnapshotSlot` of `slot.Data` and a value-type deep copy of `sess.Workspace`, then applies inventory + storage items through `applyTemplateItemsToWorkspace(&sess.Workspace, …, editor.ContainerInventory, nil)` and the storage equivalent. Profile/stats writes run **after** the inventory branch under the same `slotMu[charIdx]` window, reusing the Phase 5 path unchanged. A `rollbackBoth()` closure restores both the slot byte snapshot and the workspace value snapshot on every error exit, so a mixed profile+stats+inventory.workspace apply is atomic. For `hasInventory == false`, the existing Phase 5 edit-session conflict guard is preserved exactly.
- **Files (shipped scope)**: `app_inventory_session.go` (new `ActiveInventoryEditSession` struct + new `App.GetActiveInventoryEditSessionForCharacter(charIdx int)` endpoint that consults `editSessionsMu` + `editSessionByChar` and returns `{ active: bool, sessionID: string }`; never errors); `app_templates_v2_apply.go` (extended `ApplyTemplateV2Options` with `SessionID string json:"sessionID,omitempty"`, extended `ApplyTemplateV2Result` with `InventoryItemsApplied int`, `StorageItemsApplied int`, optional `Workspace *editor.InventoryWorkspaceSnapshot`, new session/scope branching in `ApplyBuildTemplateV2ToCharacterJSON`, dual snapshot rollback, capacity preflight before mutation, sentinel `"inventory.workspace"` appended to `Applied` when items land); `backend/templates/import.go` (new issue codes `IssueCodeInventorySessionRequired = "inventory_session_required"` and `IssueCodeInventorySessionInvalid = "inventory_session_invalid"`); `app_templates_v2_apply_inventory_test.go` (**new**, ~280 lines, 8 tests); `app_templates_v2_apply_test.go` (three existing "without session" tests updated to expect the new issue code); `frontend/src/components/templates/ImportTemplatePreviewModal.tsx` (module-level `V2_APPLY_SUPPORTED_SECTIONS = ['profile', 'stats', 'inventory.workspace']`); `frontend/src/components/templates/TemplateLibraryModal.tsx` (per-row `v2HasApplyableSections` now accepts `inventory.workspace`); `frontend/src/components/templates/TemplatesShellModal.tsx` (imports `GetActiveInventoryEditSessionForCharacter`, adds `INVENTORY_WORKSPACE_SECTION` + `NO_SESSION_MESSAGE` constants, `fetchActiveSessionID(charIndex)` helper, `canonicalJSONNeedsSession(canonical)` helper, and new session checks in `handleApplyV2FromLibrary` / `handleApplyV2FromImportedPreview` / `handleConfirmOverrides`); `frontend/src/components/templates/__tests__/TemplatesShellModal.test.tsx` (new `Phase 7a v2 inventory.workspace apply` block, +8 cases); `frontend/src/components/templates/__tests__/TemplateLibraryModal.test.tsx` (two cases rewritten — v2 `inventory.workspace`-only entries now enable Apply and render the overrides button); `frontend/wailsjs/go/main/App.{d.ts,js}` + `frontend/wailsjs/go/models.ts` regenerated by `make build`'s internal `wails generate module` step (no hand edits — new `ActiveInventoryEditSession` class + `GetActiveInventoryEditSessionForCharacter` method, `sessionID?: string` on `ApplyTemplateV2Options`, `inventoryItemsApplied`, `storageItemsApplied`, optional `workspace?: editor.InventoryWorkspaceSnapshot` on `ApplyTemplateV2Result`).
- **Backend impact**: no new schema section — Phase 7a reuses the existing `inventory.workspace` section from the v1 reader. No new lock surface — session acquire reuses the existing `acquireSession` path. No new writer — `applyTemplateItemsToWorkspace` is the exact same workspace mutation the v1 `inventory.workspace` Apply already uses. The mutation never touches `slot.Data` directly; `SaveInventoryWorkspaceChanges` remains the only commit point.
- **Frontend impact**: profile/stats-only v2 applies still proceed with `sessionID = ''` — the backend ignores it on the non-inventory branch. Library / direct YAML / URL Apply / `Apply with overrides…` all reuse the same canonical JSON path; for templates carrying `inventory.workspace` the shell looks up the active session through `GetActiveInventoryEditSessionForCharacter` and refuses with the "Open the Sort Order workspace before applying inventory templates." toast when none is active. v2 templates carrying unsupported sections outside `{profile, stats, inventory.workspace}` continue to keep both v2 buttons disabled with the supported-scope tooltip.
- **Tests**: targeted Phase 7a backend tests (`TestApplyBuildTemplateV2_Inventory_UnknownSessionRejected`, `..._WrongCharacterSessionRejected`, `..._HappyPath`, `..._EmptyItems_NoOp`, `TestApplyBuildTemplateV2_Mixed_ProfileStatsInventory_HappyPath`, `TestApplyTemplateV2Options_FieldSurface`, `TestApplyBuildTemplateV2_UnknownSectionStillRejected`, plus the three updated `..._InventoryWorkspaceWithoutSessionRejected` tests) all PASS. Phase 6b regression (`TestApplyTemplate_Override*`, `TestValidateWeaponLevelOverride*`) all PASS. Full backend `go test . ./backend/... ./tests/...` 8/8 packages PASS; `go vet` clean; `tsc --noEmit` clean; targeted vitest for `TemplatesShellModal.test.tsx` 66 PASS / `ImportTemplatePreviewModal.test.tsx` 43 PASS / `TemplateLibraryModal.test.tsx` 45 PASS; full vitest 16 suites / **336 PASS** (was 328 before Phase 7a, +8 cases); `make build` PASS.
- **Manual validation**: 2026-05-31 on `feature/templates-v2-inventory-workspace-apply` (HEAD `3e448f0`). Confirmed on a real save: applying a v2 template with `inventory.workspace` selected **without** an open Sort Order workspace surfaced the "Open the Sort Order workspace before applying inventory templates." toast and did **not** call the binding; opening the workspace and reapplying landed the items in the workspace grid; `Save changes` committed them to `slot.Data`; reloading the save showed the items with correct acquisition indices and no integrity warnings. A mixed profile + stats + inventory.workspace v2 template applied atomically — profile/stats fields updated and inventory items landed in a single user action. Both URL import and library apply reused the same canonical JSON path. Phase 5 / 5D.2 / 6 v2 profile/stats-only paths, Phase 6b weapon level override on the v1 SortOrderTab path, and the Phase 9 URL import path were all unaffected.
- **Risks**: respected — Phase 7a introduces no new lock surface beyond the existing session acquire. Mutation stays inside `sess.Workspace`. The dual snapshot rollback closes the window where a partial inventory write could leak after a later profile/stats validation error.
- **Out of scope (still future work)**: Phase 7b — equipment slot writer (see below). Phase 7c — equipped talismans writer. Phase 7d — spell loadout writer. Phase 8 — appearance via preset. Phase 10 — multi-character pack. (Phase 7a.2 — wiring Phase 6b weapon level override into the v2 `inventory.workspace` Apply path — has since shipped, see below.)
- **Requires separate user decision before continuing**: completed.

### Phase 7a.2 — weapon level override on the v2 `inventory.workspace` apply path — ✅ Shipped 2026-05-31

- **Goal**: thread the Phase 6b weapon level override into the Phase 7a v2 `inventory.workspace` apply path so users can override standard / somber weapon upgrade levels at apply time on every v2 surface (library `Apply with overrides…`, direct YAML import preview, URL import preview). Phase 7a deliberately hard-coded a `nil` override at the two `applyTemplateItemsToWorkspace` call sites and tracked the wiring as Phase 7a.2; this phase replaces both pins with `opts.WeaponLevelOverride`. The override remains a **runtime apply option**, never a template schema field — the canonical JSON the user previews never carries it, and the option travels exclusively through the `ApplyTemplateV2Options` struct. The v1 `SortOrderTab.tsx` Phase 6b dropdown is untouched; the v1 apply path (`ApplyBuildTemplateToWorkspaceJSON` with `ApplyTemplateOptions.WeaponLevelOverride`) continues to work byte-for-byte unchanged.
- **Approach**: reuse, do not duplicate. `ApplyTemplateV2Options` gains an additive `WeaponLevelOverride *WeaponLevelOverride json:"weaponLevelOverride,omitempty"`; the **same type** declared in `app_templates.go` for v1 is referenced — the bindings therefore expose a single `WeaponLevelOverride` class shared between v1 and v2 surfaces. `validateWeaponLevelOverride` from the v1 path runs **before** `acquireSession`, so a structurally broken override (`Enabled = true` with both pointers nil, or a negative level) bounces with `templates.IssueCodeStructureInvalid` and zero side effects. On the inventory branch, the two `applyTemplateItemsToWorkspace(&sess.Workspace, …, nil)` calls become `…, opts.WeaponLevelOverride)`; the helper itself, `applyWeaponLevelOverride`, and the Phase 7a dual snapshot rollback are unchanged. Warnings (`weapon_level_clamped`, `weapon_unupgradeable`) flow into `ApplyTemplateV2Result.Preview.Warnings` through the existing `invWarn` / `stoWarn` aggregation; they are warnings, never errors. A structurally valid override on a profile/stats-only template (`selection.inventory.workspace` absent) is silently ignored — the override loop simply has no items to operate on, mirroring how `SessionID` is silently ignored on the non-inventory branch.
- **Files (shipped scope)**: `app_templates_v2_apply.go` (extended `ApplyTemplateV2Options` with `WeaponLevelOverride *WeaponLevelOverride`, validation call before `acquireSession`, two `nil` → `opts.WeaponLevelOverride` substitutions in the inventory + storage `applyTemplateItemsToWorkspace` calls); `app_templates_v2_apply_inventory_test.go` (`TestApplyTemplateV2Options_FieldSurface` compile-time pin updated to the new three-field shape `{Mode, SessionID, WeaponLevelOverride}`); `app_templates_v2_apply_weapon_override_test.go` (**new**, ~340 lines, 14 cases); `frontend/src/components/templates/WeaponLevelOverridePanel.tsx` (**new**, ~145 lines, owns its own state, emits `{ enabled: true, standardLevel?, somberLevel? } | undefined` plus a `hasInvalid` flag, testids `apply-overrides-weapon-{panel,enabled,standard,somber,error}` distinct from the v1 `weapon-override-*` testids on `SortOrderTab.tsx`); `frontend/src/components/templates/ApplyOverridesPanel.tsx` (`ApplyOverridesModal` detects `selection['inventory.workspace']` and conditionally renders `WeaponLevelOverridePanel` under the profile/stats grid; `onConfirm` widened to `(mutatedJSON, weaponOverride?) ⇒ …`; `canApply` blocks while either panel is invalid; status pill switches to "Fix weapon level override to apply." when the weapon panel is the blocker; `ApplyOverridesPanel` itself — the JSON mutator — unchanged); `frontend/src/components/templates/TemplatesShellModal.tsx` (`handleConfirmOverrides` accepts the new second argument and forwards it as `weaponLevelOverride` inside `main.ApplyTemplateV2Options.createFrom({ mode, sessionID, weaponLevelOverride })`); `frontend/wailsjs/go/models.ts` regenerated by `make build`'s internal `wails generate module` step (only delta: `ApplyTemplateV2Options` carries `weaponLevelOverride?: WeaponLevelOverride` plus the matching constructor line; `WeaponLevelOverride` class already existed from the v1 path — no duplicate class generated). New tests: `frontend/src/components/templates/__tests__/WeaponLevelOverridePanel.test.tsx` (**new**, 9 cases) and additions to `__tests__/ApplyOverridesPanel.test.tsx` (+5 Phase 7a.2 cases) and `__tests__/TemplatesShellModal.test.tsx` (+6 Phase 7a.2 cases).
- **Backend impact**: **no new schema section** — Phase 7a.2 is a runtime option only, not a template field. **No new issue codes** — the warnings (`weapon_level_clamped`, `weapon_unupgradeable`) and the rejection code (`structure_invalid`) all predate this phase. **No new lock surface** — validation runs before `acquireSession`, the mutation reuses Phase 7a's session lock and dual snapshot rollback. The override mutation runs entirely inside `sess.Workspace` via `editor.UpdateWeapon`; no bytes are written to `slot.Data` from the override path itself; `SaveInventoryWorkspaceChanges` remains the only commit point.
- **Frontend impact**: `ApplyOverridesPanel` (the JSON mutator) is untouched on profile/stats-only templates — the weapon panel does not render at all in that case. For templates that select `inventory.workspace`, the modal grows a weapon sub-panel below the profile/stats grid; inventory-only templates may use the modal exclusively for weapon level override (the profile/stats grid renders empty headings, no fields). The weapon override **never** travels inside the canonical JSON — it travels exclusively through the new `weaponLevelOverride` field of `ApplyTemplateV2Options`. Phase 7a session gating still wins: an `inventory.workspace`-bearing template without an active Inventory Edit Session is rejected upstream regardless of the override state, and the binding is never called. The fast library Apply (`ApplyBuildTemplateV2FromLibraryToCharacter`) continues to send no override; only `Apply with overrides…` exposes the panel. The v1 `SortOrderTab.tsx` Phase 6b dropdown is untouched.
- **Tests**: targeted Phase 7a.2 backend tests cover nil override no-op; disabled override no-op; standard-only override touches only standard weapons; somber-only override touches only somber weapons; both levels touch each class independently; standard +99 clamps to +25 with `weapon_level_clamped`; somber +99 clamps to +10 with the same code; `MaxUpgrade == 0` (unupgradeable arm) emits `weapon_unupgradeable` and skips; `Enabled = true` with both pointers nil rejected with `IssueCodeStructureInvalid` before any mutation; negative `StandardLevel` rejected; mixed profile+stats+inventory.workspace + override happy path lands all three sections and the override; mixed apply with invalid override shape rolls back all state (no slot bytes mutated, no workspace mutation, `Dirty` flag preserved); profile/stats-only template with a valid override silently ignored. Phase 6b regression (`TestApplyTemplate_Override*`, `TestValidateWeaponLevelOverride*`) all still PASS. Full backend `go test . ./backend/... ./tests/...` PASS; `go vet` clean; `tsc --noEmit` clean; frontend Phase 7a.2 tests (`WeaponLevelOverridePanel.test.tsx` 9 PASS, `ApplyOverridesPanel.test.tsx` +5 PASS, `TemplatesShellModal.test.tsx` +6 PASS); full vitest 17 suites / **357 PASS** (was 336 before Phase 7a.2, +21 cases); `make build` PASS.
- **Manual validation**: 2026-05-31 on `feature/templates-v2-weapon-override` (HEAD `8fccd72`). Confirmed end-to-end on a real save: fast Apply without overrides keeps weapon upgrade levels as declared in the template; `Apply with overrides…` with Standard = 25 sets every standard weapon to +25 (or clamps with `weapon_level_clamped`) and leaves somber weapons at their template-side levels; Somber = 10 mirrors the symmetric case; both levels applied per-class independently; enabling the override with both fields empty disabled Apply; Standard = 26 / Somber = 11 / negative values disabled Apply with the inline error; closing the Sort Order workspace before applying surfaced the Phase 7a no-session toast and the override never reached the backend; a mixed profile + stats + inventory.workspace template with override applied atomically in a single user action; a profile/stats-only template with a valid override applied without rendering the weapon panel and without override warnings; URL import and library `Apply with overrides…` reused the same canonical JSON path and the same override field; the v1 `SortOrderTab.tsx` Phase 6b dropdown continued to work byte-for-byte unchanged.
- **Risks**: respected — reuse of the v1 validator and override helper keeps the contract identical between v1 and v2 surfaces. Validation runs before any mutation, so a broken override cannot leave a partially-applied template. The dual snapshot rollback from Phase 7a continues to cover error exits from `applyTemplateItemsToWorkspace`.
- **Out of scope (still future work)**: equipment writer for `ChrAsmEquipment` slots 0..9 / 12–15 (Phase 7b); equipped-talismans writer (Phase 7c); spell loadout writer (Phase 7d); appearance via preset (Phase 8); multi-character pack (Phase 10); optional future UX consolidation of the v1 `SortOrderTab.tsx` Phase 6b dropdown with the Templates shell now that the v2 path also carries the override (Phase 12, separately approved); per-weapon (rather than per-class) override; changing `Infusion` or `AoW` from the override panel.
- **Requires separate user decision before continuing**: completed.

### Phase 7b.0 — equipment writer foundation — ✅ Shipped 2026-05-31

- **Goal**: ship the **backend-only** writer foundation for `ChrAsmEquipment` slots 0..9 + 12–15 (weapons + ammo + armor) that the future Phase 7b.1 template apply will sit on top of. Phase 7b.0 introduces `(s *core.SaveSlot).WriteEquipment([]EquipmentWrite) error` as a method on `SaveSlot` directly — there is no `App` method, no Wails binding, no UI surface, and no Templates v2 schema change. The writer is callable from any future caller (Phase 7b.1, debug tools, future runtime overrides) without crossing the App boundary.
- **Approach**: the writer is a single Go-level public API in `backend/core/equipment_writer.go`. The `EquipmentSlotKind` enum exposes only the 14 supported slots (weapons LH/RH 1/2/3 → indices 0–5, ammo arrows1/2 + bolts1/2 → indices 6–9, armor head/chest/arms/legs → indices 12–15). Talismans 17–21, EquippedGreatRune (slot 10), unknown slots 11/16, EquippedSpells, quick / pouch items — all intentionally unexposed. Each `EquipmentWrite` carries the `Slot` enum value and a `Handle uint32` resolved from inventory. The writer maintains a strict validate-then-mutate ordering: every write in the batch is validated against the slot's class (weapon / ammo / armor), the handle's type prefix (`0x80` / `0xB0` / `0x90`), the explicit-clear sentinel (`Handle == 0` → write `0xFFFFFFFF`), the invalid-sentinel guard (`Handle == 0xFFFFFFFF` rejected), the duplicate-slot guard, and the GaMap-presence requirement, before any byte of `slot.Data` is touched. Ash of War handles (`0xC0`) are rejected in weapon slots even though the read-side encoding rule (`itemID | 0x80000000`) would technically accept them — equipping AoW as a weapon is deferred. Encoding rules mirror the read-side `IsHandleEquipped` convention: weapon and armor slots store `itemID | 0x80000000`; ammo slots store the goods `itemID` directly because goods item IDs already carry the `0x40` prefix. Hash recompute is targeted to the affected entries only: writes touching slots 0–9 recompute hash 7 (`weaponSlotIndices`), writes touching slots 12–15 recompute hash 8 (the armor subset of `armorSlotIndices`); unrelated hash entries (level, stats, souls, quick items, spells, talisman portion of hash 8) stay byte-identical.
- **Files (shipped scope)**: `backend/core/equipment_writer.go` (**new**, ~245 lines — `EquipmentSlotKind`, `EquipmentWrite`, `WriteEquipment`, `equipmentSlotTable`, internal class-gate); `backend/core/equipment_writer_test.go` (**new**, ~480 lines, 24 cases). No changes to `backend/templates/`, `app_templates*.go`, `frontend/`, `frontend/wailsjs/`, `App.tsx`, or `SortOrderTab.tsx`.
- **Backend impact**: first prod call path through `RecalculateSlotHash`-equivalent helpers in `backend/core/hash.go` (`readEquipSection`, `extractSlots`, `equipmentHash`). The single existing equipment writer — `EquippedGreatRune` via `SyncPlayerToData` at `structures.go:850–852` — is preserved unchanged. Concurrency contract documented in the writer's docstring: callers sharing a `SaveSlot` across goroutines must hold the slot-level lock for the entire `WriteEquipment` call (the writer itself does not lock).
- **Frontend impact**: none.
- **Tests**: 24 unit tests against a synthetic `SaveSlot` (no real save fixture required — `tests/data/{pc,ps4}` are scratch dirs and the real fixtures live in `tmp/save/` which is excluded from the Phase 7b.0 scope per the user's tmp-exclusion rule). Cases cover weapon / armor / ammo encoding correctness, rejection of AoW / talisman / goods handles in the wrong slot, rejection of weapon handles in armor slots, rejection of handles missing from `GaMap`, clear-slot semantics (`Handle == 0`), rejection of the `0xFFFFFFFF` sentinel, rejection of unknown enum values, rejection of duplicate slot keys within a batch, atomicity rollback when the second write of a batch is invalid, hash 7 changes after weapon and ammo writes, hash 8 changes after armor writes, hash 7 stable on armor-only writes, hash 8 stable on weapon-only writes, mixed weapon + armor batches touch both hashes, idempotent writes leave hashes stable, nil-receiver guard, empty batch no-op, unparseable `EquipItemsIDOffset` rejected, and an end-to-end weapon swap + clear round-trip. Full backend `go test . ./backend/... ./tests/...` PASS (9 packages including the new tests); `go vet` clean; `make build` PASS with the Wails bundle rebuilt and `frontend/wailsjs/**` byte-identical.
- **Manual validation**: deliberately deferred to Phase 7b.1 where the template apply path exercises the writer end-to-end on real save fixtures. The synthetic `SaveSlot` test surface exhaustively covers the writer's contract.
- **Risks**: respected — Phase 7b.0 introduces the writer in isolation from the template apply path, the App layer, and the bindings, so any defect can be diagnosed against the writer's unit tests alone. The targeted hash recompute discipline avoids touching unrelated hash entries.
- **Out of scope**: equipped talismans (Phase 7c), spell loadout (Phase 7d), EquippedGreatRune through the template path (slot 10), unknown slots 11/16, quick / pouch items, App method or Wails binding wrappers, template schema or apply integration (all Phase 7b.1).
- **Requires separate user decision before continuing**: completed.

### Phase 7b.1 — v2 `sections.equipment` apply through the Phase 7b.0 writer — ✅ Shipped 2026-06-01

- **Goal**: wire the Phase 7b.0 `SaveSlot.WriteEquipment` foundation into the Templates v2 apply path end-to-end. Ship `sections.equipment` schema, the export builder that captures the currently-equipped 14-slot loadout, the preview row + slot list, the apply pipeline with rollback-protected `WriteEquipment` dispatch, and the frontend surface in the existing Templates shell. Phase 7b.1 covers the exact same 14 slots as the Phase 7b.0 writer (weapons LH/RH 1/2/3, arrows1/2, bolts1/2, armor head/chest/arms/legs); talismans 17–21, EquippedGreatRune (slot 10), unknown slots 11/16, the 14-slot EquippedSpells loadout, and quick / pouch items remain future work. Equipment-only templates apply through the canonical `ApplyBuildTemplateV2ToCharacterJSON` exit shared by library Apply, direct YAML Apply, file Apply, URL preview Apply, and `Apply with overrides…`.
- **Approach**: extend the existing v2 pipeline with a fourth `hasEquipment` flag rather than introduce a parallel apply path. The schema adds `EquipmentSection` (14 optional slot pointers) and `EquipmentItemRef { BaseItemID; Name; Upgrade *int; InfusionName; AoWItemID *uint32 }`; `BaseItemID == 0` is the explicit-clear sentinel; omitted slot pointers mean "no-op"; omitted `Upgrade` means "match any upgrade". The export builder extends `ExportV2Options` with `Equipment *EquipmentSection` and follows the Phase 5 normalisation pattern: boolean shortcut copies the section verbatim, per-field selection drops slot keys with no source value. An app-layer scanner `buildEquipmentSectionFromSlot(slot, inventoryItems)` reads `ChrAsmEquipment` at the 14 supported indices, decodes the encoded form (weapon / armor: strip `0x80000000`; ammo: raw goods itemID), and matches against `editor.EditableItem.ItemID` with a `db.GetItemDataFuzzy` / raw-decoded-ID fallback so the export always records what each slot held. The apply path adds `resolveEquipmentWrites(slot, sel, sec)` which calls `editor.BuildSnapshot` once for a consistent view, then delegates to a pure-logic `resolveEquipmentWritesFromItems(items, sel, sec)`. For each selected slot the resolver matches by `BaseItemID` plus any supplied disambiguators (Upgrade / InfusionName / AoWItemID), searching `InventoryItems` only (storage is intentionally **not** searched — items only in storage are reported as missing per the Phase 7b.1 strict policy). Missing items emit `equipment_item_not_in_inventory` warnings and the slot is skipped (no auto-add); ambiguous matches (>1 after disambiguators) resolve to the first match with an `equipment_item_ambiguous` warning. The resolver builds a `[]core.EquipmentWrite` batch which the apply path dispatches to `SaveSlot.WriteEquipment` AFTER the profile/stats `SyncPlayerToData`, so the Phase 7a `rollbackBoth()` closure (slot bytes + workspace snapshot) naturally covers any partial equipment write. The combo `sections.equipment + sections.inventory.workspace` is **hard-rejected** in both the preview layer and the apply layer (defence in depth) with the dedicated `equipment_inventory_combo_unsupported` code: the writer needs a fresh `slot.GaMap`, and inventory.workspace items only land in the workspace until the user clicks Save changes. Equipment-only templates do NOT require an Inventory Edit Session; the existing `TemplatesShellModal` `needsSession = selectedSections.includes('inventory.workspace')` gate already excludes them, so the shell file is unchanged.
- **Files (shipped scope)**: `backend/templates/schema.go` (new `EquipmentSection`, `EquipmentItemRef`, `TemplateSelection.Equipment`, `TemplateSections.Equipment`, `EquipmentSlotOrder` exported canonical list, `EquipmentSlotRef` / `SetEquipmentSlotRef` helpers, `equipmentSelectionFields` allowlist, `validateEquipmentSection`, `validateEquipmentItemRef`, `validateEquipmentSelection`, `MaxEquipmentItemUpgrade = 25`); `backend/templates/import.go` (new issue codes `IssueCodeEquipmentInventoryComboUnsupported`, `IssueCodeEquipmentItemNotInInventory`, `IssueCodeEquipmentItemAmbiguous`, `IssueCodeEquipmentSlotInvalid`; new `ImportPreviewSummary.EquipmentSlotsPresent`; `selectedSectionsForTemplate` appends `"equipment"`; preview-time combo guard injecting the dedicated code); `backend/templates/schema_equipment_test.go` (**new**, ~270 lines, 17 cases); `backend/templates/export_v2.go` (new `ExportV2Options.Equipment`, `buildEquipmentSection` helper with deep-clone, equipment branch in `BuildV2Template`); `backend/templates/export_v2_equipment_test.go` (**new**, ~165 lines, 7 cases); `app_templates_v2_equipment.go` (**new**, ~260 lines — `equipmentSlotChrAsmIndex`, `equipmentSlotIsAmmo`, `equipmentSlotKindForKey`, `buildEquipmentSectionFromSlot`, `decodeEquipmentSlotToRef`, `itemToEquipmentRef`, `resolveEquipmentWrites`, `resolveEquipmentWritesFromItems`, `lookupEquipmentHandle`); `app_templates_v2_equipment_test.go` (**new**, ~165 lines, 8 cases); `app_templates_v2_apply.go` (extended `ApplyTemplateV2Result.EquipmentSlotsApplied`, new `hasEquipment` branch, combo defence rejection, resolver call before the inventory.workspace branch, `WriteEquipment` dispatch after the profile/stats SyncPlayerToData with inlined `equipment_slot_invalid` error injection on writer failure, `profileOrStatsApplied` skip for the `"equipment"` sentinel); `app_templates_v2_apply_equipment_test.go` (**new**, ~265 lines, 11 cases); `frontend/src/components/templates/ImportTemplatePreviewModal.tsx` (`V2_APPLY_SUPPORTED_SECTIONS` += `'equipment'`, new `equipmentSlotsPresent` from summary, new `import-preview-equipment-slots` testid + render, tightened unsupported-section copy); `frontend/src/components/templates/TemplateLibraryModal.tsx` (`v2HasApplyableSections` accepts `'equipment'`); `frontend/src/components/templates/__tests__/ImportTemplatePreviewModal.test.tsx` (+4 Phase 7b.1 cases; two pre-existing tests using `'equipment'` as the "unsupported" example switched to `'spells'`); `frontend/src/components/templates/__tests__/TemplateLibraryModal.test.tsx` (+2 Phase 7b.1 cases); `frontend/src/components/templates/__tests__/TemplatesShellModal.test.tsx` (+3 Phase 7b.1 cases); `frontend/wailsjs/go/models.ts` regenerated by `make build` (only delta: `ApplyTemplateV2Result.equipmentSlotsApplied: number` and `ImportPreviewSummary.equipmentSlotsPresent?: string[]` plus matching constructor lines).
- **Backend impact**: `ApplyTemplateV2Options` is unchanged — equipment is schema-driven, not a runtime option. `ApplyTemplateV2Result` grows the `EquipmentSlotsApplied int` counter. The dual-snapshot rollback contract from Phase 7a is unchanged and naturally covers `WriteEquipment` failures because the writer mutates `slot.Data` after the snapshot was taken. No new App method; no Wails binding signature change.
- **Frontend impact**: equipment-only templates can be applied through library fast Apply, direct YAML Apply, URL preview Apply, and `Apply with overrides…`. The Phase 6 `ApplyOverridesPanel` and Phase 7a.2 `WeaponLevelOverridePanel` are **not** extended — Phase 7b.1 ships without equipment-specific override controls. The `TemplatesShellModal` source is unchanged: existing session gating naturally excludes equipment-only templates, and the canonical JSON path serves all entry points identically. The Phase 6 / Phase 6b combo with overrides keeps the override editing scope at profile / stats and the embedded weapon level panel — equipment refs themselves are never edited at apply time in this phase.
- **Tests**: targeted Phase 7b.1 backend tests cover schema round-trip (JSON / YAML), per-field allowlist accepts the 14 canonical keys and rejects unknown / `equippedGreatRune`, explicit-clear acceptance, upgrade nil / negative / above-cap, `aowItemID=0` rejection, combo guard in the preview, EquipmentSlot helpers, the export builder's boolean-shortcut + per-field normalisation + deep clone + explicit clear + missing-source + JSON shape paths, the scanner's empty / weapon / armor / ammo encoding match + talisman / GreatRune / unknown slots NOT exported + unreadable offset + unknown-item fallback + multi-slot, and the apply path's match-by-base-id + missing-item warning + ambiguous first-wins + upgrade / infusion disambiguators + explicit clear + per-field selection + full apply combo rejection with zero side effects + sessionID silently ignored on equipment-only + missing-item zero writes + unsupported selection key rejected. Frontend Phase 7b.1 tests cover preview equipment-row render + slot list + combo error display + Apply enablement, library Apply for equipment-only entries (no session required), shell library Apply transparently forwarding the active session ID when present and tolerating the absence, and the backend rejection toast surfacing through the standard shell error path. Full backend `go test . ./backend/... ./tests/...` PASS (9 packages); `go vet` clean; `tsc --noEmit` clean; full vitest 17 suites / **366 PASS** (was 357 before Phase 7b.1, +9 cases on top of the two repurposed tests); `make build` PASS.
- **Manual validation**: 2026-06-01 on `feature/templates-v2-equipment-apply` (HEAD `42ff906`). Confirmed end-to-end on a real save: an equipment-only template exported from a character that has weapons equipped on RH1 / LH1 and armor on all four armor slots round-tripped through the preview modal showing `weaponRightHand1`, `weaponLeftHand1`, `armorHead/Chest/Arms/Legs` in the new equipment-slots row; fast library Apply for the same template re-equipped the listed items without an Inventory Edit Session; saving and reloading the save through both the editor and the in-game flow showed the equipment intact; a template referencing an item missing from inventory (still in the DB, just removed from the character) emitted `equipment_item_not_in_inventory` warnings and skipped the slot without touching other applied sections; a template with `BaseItemID: 0` for `weaponLeftHand1` cleared the slot to empty (`0xFFFFFFFF`) while leaving the other slots untouched; a template carrying both `sections.equipment` and `sections.inventory.workspace` surfaced the `equipment_inventory_combo_unsupported` error at preview time, the Apply button stayed disabled, and the shell did not call the binding; a template carrying two identical weapons in inventory (same baseItemID, same upgrade level) resolved to the first match and emitted the `equipment_item_ambiguous` warning. Regression sweep verified: v2 profile/stats Apply (Phase 5 / 5D.2) unchanged; v2 inventory.workspace Apply still requires an active session and continues to use `Save changes` as the commit point (Phase 7a); v2 weapon level override on the inventory.workspace path still renders inside the Apply with overrides modal and applies correctly (Phase 7a.2); URL import still flows through the same preview / Apply path including for equipment-only templates (Phase 9); v1 `SortOrderTab.tsx` Phase 6b dropdown unchanged byte-for-byte.
- **Risks**: respected — equipment writes happen after profile/stats slot bytes have flushed, but inside the same `slotMu[charIdx]` window and inside the existing snapshot scope; the dual-snapshot rollback covers a `WriteEquipment` failure even though equipment mutates `slot.Data` directly (the snapshot includes hash 7 / 8 bytes the writer recomputes). The combo rejection avoids the GaMap-freshness problem entirely by refusing the only configuration where it could surface. The resolver's strict-existing-only policy avoids any auto-add risk.
- **Out of scope (still future work)**: equipped-talismans writer + apply (Phase 7c); spell loadout writer + apply (Phase 7d); lifting the `equipment + inventory.workspace` combo restriction (would need a workspace-backed equipment model or an explicit auto-commit gesture from the user); appearance via preset (Phase 8); multi-character pack (Phase 10); EquippedGreatRune through the template path (slot 10, still only written by `SyncPlayerToData`); slots 11/16 (unknown semantics); quick / pouch items; equipment-specific override panel in the Apply with overrides modal.
- **Requires separate user decision before continuing**: completed.

### Phase 7c — v2 talisman apply through `sections.equipment.talisman1..5` (shipped 2026-06-01)

- **Status**: ✅ Shipped 2026-06-01 on `feature/templates-v2-talisman-apply`, ff-merged to `main`.
- **Schema decision (amendment to the original Phase 7c design above)**: the original §17 / §13.6 wording reserved a separate `sections.equippedTalismans` schema section because — at the time it was written — `sections.equipment` did not exist. Phase 7b.1 shipped `sections.equipment` first; Phase 7c re-evaluated the cut and intentionally **extends `sections.equipment` with five talisman slots `talisman1..5`** instead of introducing a parallel `sections.equippedTalismans`. Talismans live in the same `ChrAsmEquipment` struct as weapons/ammo/armor (indices 17–21 vs 0–9 / 12–15) and share hash 8 with armor, so the natural cut is "one schema section = one binary section." This deviation from §17's original wording is now load-bearing — references to `sections.equippedTalismans` elsewhere in the spec should be read as historical context, not as the shipped schema.
- **Goal**: ship end-to-end v2 talisman apply through the existing Phase 7b.1 `sections.equipment` pipeline, with explicit clear semantics, strict "must be in inventory" matching, pouch-count gating, and Talisman5 protection (vanilla cap = 4 active slots).
- **Files (shipped scope)**:
  - `backend/core/equipment_writer.go` (+`EquipSlotTalisman1..5` enum values, new `slotClassTalisman` class accepting only the `ItemTypeAccessory` 0xA0 handle prefix, five `equipmentSlotTable` entries mapping to indices 17–21, hash 8 recompute path widened to also cover indices 17–21, encoding path: `GaMap[handle]` directly with no `| 0x80000000` mask, class-gate reject for 0xA0 handles in the previously-supported weapon/armor/ammo classes is preserved unchanged) and `backend/core/equipment_writer_test.go` (+10 cases: talisman encoding, four cross-class rejects, hash 8 recompute, hash 7 stable on talisman-only, idempotent write, mixed armor+talisman batch, atomic rollback).
  - `backend/templates/schema.go` (+`EquipmentSection.Talisman1..5 *EquipmentItemRef`, +five talisman keys in `equipmentSelectionFields` and `EquipmentSlotOrder`, +five case arms in `equipmentSlotRef`/`SetEquipmentSlotRef`, updated `EquipmentSection` doc comment recording the deviation from the original §17 design and the Talisman5 / pouch gating contract) and `backend/templates/import.go` (+`IssueCodeTalismanSlotPouchInsufficient = "talisman_slot_pouch_insufficient"`).
  - `backend/templates/schema_equipment_test.go` (+8 talisman cases: JSON / YAML round-trip, slot-order tail, selection allowlist for 5 keys, explicit clear, slot-ref helpers, preview equipment-slots row listing, `equipment + inventory.workspace` combo guard with a talisman ref, stable issue-code string; one existing test updated from `"talisman1"` (now valid) to `"equippedSpell1"`, `EquipmentSlotOrder` expected length updated from 14 to 19).
  - `backend/templates/export_v2_equipment_test.go` (+3 talisman export cases: verbatim copy of populated slots + explicit clear, per-field selection drops unsupplied slots, JSON shape includes `"talisman1"`). `export_v2.go::buildEquipmentSection` already iterates `EquipmentSlotOrder` and dispatches through `EquipmentSlotRef` / `SetEquipmentSlotRef`, so no builder change is needed.
  - `app_templates_v2_equipment.go` (+five talisman keys in `equipmentSlotChrAsmIndex` mapping to indices 17–21, +five case arms in `equipmentSlotKindForKey` mapping to `core.EquipSlotTalisman1..5`, new helper `equipmentSlotIsTalisman`, `decodeEquipmentSlotToRef` candidate-selection branch: ammo **or** talisman → raw stored value, weapons/armor → strip `0x80000000`; new constant `MaxActiveTalismanSlots = 4`; new helper `talismanSlotOrdinal`; extended `resolveEquipmentWrites` / `resolveEquipmentWritesFromItems` signatures take `activeTalismanSlots uint8` and gate non-empty talisman refs against `MaxActiveTalismanSlots` and `activeTalismanSlots`) and `app_templates_v2_equipment_test.go` (+4 scanner cases: talisman1 match with `IsTalisman` editable item; five talismans populated; unknown talisman emits raw decoded ID; `equipmentSlotIsTalisman` truth table; the negative `TalismansAndGreatRuneNotExported` test renamed to `GreatRuneAndUnknownSlotsNotExported` because talismans now DO export).
  - `app_templates_v2_apply.go` (+`computeActiveTalismanSlots(slot, tpl) uint8` helper returning `1 + effective profile.talismanSlots`, where "effective" is the template's `profile.talismanSlots` when present and selected, else the slot's current persisted `Player.TalismanSlots`, both clamped to `MaxProfileTalismanSlots = 3`; the call site to `resolveEquipmentWrites` now passes the computed active capacity through) and `app_templates_v2_apply_equipment_test.go` (+13 cases: 6 resolver unit tests for talisman matching / pouch / Talisman5 / explicit-clear / clear beyond pouch / missing-item-in-pouch; 4 `computeActiveTalismanSlots` tests; 3 resolver + writer integration tests that exercise the full `resolveEquipmentWritesFromItems` → `WriteEquipment` path without standing up `BuildSnapshot`. The 7 existing resolver call sites in the same file gain the new `activeTalismanSlots = 4` (max, no gating) parameter; one test that used `"talisman1"` as an example of an unknown selection key now uses `"equippedSpell1"`).
  - `frontend/src/components/templates/__tests__/ImportTemplatePreviewModal.test.tsx` (+2 cases: talisman keys render in the existing `import-preview-equipment-slots` row, Apply remains enabled for a talisman-only equipment template).
  - **No source-code change** in `ImportTemplatePreviewModal.tsx`, `TemplateLibraryModal.tsx`, `TemplatesShellModal.tsx`, `ApplyOverridesPanel.tsx`, `WeaponLevelOverridePanel.tsx`, `SortOrderTab.tsx`, or `App.tsx`. `V2_APPLY_SUPPORTED_SECTIONS` already lists `equipment`, the existing `import-preview-equipment-slots` row enumerates whatever slot keys the summary lists (talismans included), and the Library / direct YAML / URL apply paths reuse the canonical JSON pipeline.
  - **Bindings**: `make build` triggered the standard `wails generate module` step; `frontend/wailsjs/go/models.ts` shows no diff because the talisman extensions are JSON-payload fields on `EquipmentSection`, exchanged with the frontend as opaque template JSON rather than a typed Wails model. `App.d.ts` / `App.js` are untouched (no method signature change).
- **Backend impact**: extends the Phase 7b.0 equipment writer with a fourth slot class (`slotClassTalisman`) and the five talisman slot kinds; the writer remains the only public byte-writing entry point for ChrAsmEquipment. Hash 7 is untouched for talisman-only writes; hash 8 recompute already iterates `armorSlotIndices = [12..15, 17..21]` in `backend/core/hash.go`, so the only required change is widening the touched-slot range in `WriteEquipment`. `core.SaveSlot` field surface (data, `EquipItemsIDOffset`, `GaMap`, `Player.TalismanSlots`) is unchanged.
- **Apply contract** *(historical — this subsection records the Phase 7c-era contract; the **Talisman5** rules below were superseded by Phase 7d.4b / commit `c3c1780e`: Talisman5 now has **no native write contract** — it is never exported and Apply skips it (both equip **and** clear) with `equipment_slot_invalid`. `equipmentSlotKindForKey` is the single source of truth for the writable slot set (talisman1..4 only). Read the Talisman5 sentences here as former behaviour, not current code)*:
  - **Selection**: `selection.equipment` allowlist now accepts `talisman1..5` in addition to the 14 weapon/ammo/armor keys; everything else still rejects.
  - **Schema**: each `EquipmentSection.TalismanN` is an optional pointer to the existing `EquipmentItemRef`. Talismans reuse the `EquipmentItemRef` shape, but the apply layer ignores `Upgrade`, `InfusionName`, and `AoWItemID` for talisman slots (talisman items have no upgrade level, no infusion, and no Ash of War); producers normally omit those fields.
  - **Explicit clear**: `baseItemID: 0` writes `0xFFFFFFFF` (empty slot marker) into the writable slot. *(Phase 7c-era wording said "regardless of slot index — including Talisman5"; superseded — Talisman5 no longer has a write contract and its clear is skipped with `equipment_slot_invalid`.)*
  - **Resolution**: same matching algorithm as Phase 7b.1 — search `slot.Inventory.CommonItems` only (storage NOT searched), match by `BaseItemID`, first-match wins on ambiguity with a warning. Missing-from-inventory talisman emits `equipment_item_not_in_inventory` warning + skip. **No auto-add.**
  - **Pouch gating (new in Phase 7c)**: active talisman slot capacity = `1 + effective profile.talismanSlots`, where "effective" is the template's `profile.talismanSlots` when present and selected (template wins because profile apply runs before equipment apply), otherwise the slot's current persisted `Player.TalismanSlots`; both values are clamped to `MaxProfileTalismanSlots = 3`, hence the resolver caps the active capacity at 4. A non-empty talisman ref targeting an ordinal beyond the active capacity emits `talisman_slot_pouch_insufficient` warning + skip. Explicit-clear refs (`baseItemID = 0`) bypass the gate entirely.
  - **Talisman5 (slot index 21) policy** *(superseded by Phase 7d.4b / `c3c1780e`)*: Phase 7c warned + skipped a populated Talisman5 (`baseItemID > 0`) but still allowed a `baseItemID = 0` clear to write `0xFFFFFFFF`. **Current code**: Talisman5 has no native write contract, so it is never exported and Apply skips it — both equip and clear — with `equipment_slot_invalid`. Vanilla Elden Ring caps the Pouch at 4 active slots; slot 5 exists in the binary but is unreachable through in-game gameplay.
  - **Combo guard**: `sections.equipment + sections.inventory.workspace` hard reject is unchanged. The same rule applies to talisman-only equipment templates because talismans are inside `sections.equipment`. The reason is `slot.GaMap` freshness — the workspace only commits to the slot when the user clicks Save changes.
  - **Atomicity**: the Phase 7a `rollbackBoth()` closure already covers the slot snapshot taken at the top of the slot lock. A mid-batch validation failure during a mixed armor + talisman write rolls back both slot bytes and hash bytes with zero side effects (covered by the new `TestWriteEquipment_AtomicRollbackOnInvalidTalisman` and `TestWriteEquipment_MixedArmorTalismanBatchHash8`).
  - **Fast-apply path**: equipment-only templates (including talisman-only) continue to skip the Inventory Edit Session requirement; the existing `TemplatesShellModal` `needsSession` gate already excludes them automatically.
- **Frontend impact**: zero source-code change. Talismans appear in the existing equipment preview row when present in the template summary; Library / direct YAML / URL apply paths reuse the canonical JSON pipeline.
- **Tests** (full Phase 7c additions on top of the previously-shipped backend / templates / app / frontend suites):
  - `backend/core/equipment_writer_test.go` +10 talisman cases.
  - `backend/templates/schema_equipment_test.go` +8 talisman cases, 1 existing test rewired (`"talisman1"` → `"equippedSpell1"`), expected `EquipmentSlotOrder` length updated 14 → 19.
  - `backend/templates/export_v2_equipment_test.go` +3 talisman cases.
  - `app_templates_v2_equipment_test.go` +4 cases (one rename from `TalismansAndGreatRuneNotExported`).
  - `app_templates_v2_apply_equipment_test.go` +13 cases (6 resolver, 4 `computeActiveTalismanSlots`, 3 resolver + writer integration), 7 existing resolver call sites extended with the `activeTalismanSlots = 4` parameter, 1 unknown-key test rewired (`"talisman1"` → `"equippedSpell1"`).
  - `frontend/src/components/templates/__tests__/ImportTemplatePreviewModal.test.tsx` +2 cases.
- **Manual validation**: 2026-06-01 *(records the Phase 7c-era contract; the Talisman5 clear result was later superseded by Phase 7d.4b / `c3c1780e` — Talisman5 now has no write contract and Apply skips both equip and clear with `equipment_slot_invalid`)* — equipment export with active talismans + Talisman5 clear; talisman keys appearing in the v2 preview row + Apply enabled; equipment-only Apply happy path with game-load reload + Save & Quit retaining state; pouch gating with `TalismanSlots = 0` (slot 1 OK, slots 2/3/4 `talisman_slot_pouch_insufficient` warn + skip); mixed `profile.talismanSlots = 3 + equipment.talisman4` lifting the cap inside a single apply; `talisman5 baseItemID > 0` warn + skip; `talisman5 baseItemID = 0` clear OK (Phase 7c-era); missing talisman item warn + skip with other slots committing; `equipment + inventory.workspace` hard reject unchanged; regression sweep across Phase 5 / 5D.2 / 6 / 6b / 7a / 7a.2 / 7b.1 / 9 / v1 SortOrderTab paths — user-confirmed `manual OK`.
- **Risks**: low — the new write path reuses the Phase 7b.0 atomic-batch infrastructure with a single additional class; hash 8's slot list already covered indices 17–21 before Phase 7c. The Talisman5 / pouch policies fail closed (warn + skip), so a misconfigured template can never write an unreachable slot.
- **Out of scope of this phase (still future work)**: spell loadout (Phase 7d); lifting the `equipment + inventory.workspace` combo restriction (optional Phase 7b.2); EquippedGreatRune through the template path; unknown slots 11 / 16; quick items / pouch slots; auto-add of missing talisman items; storage resolution path; talisman-specific override panel; appearance preset (Phase 8); multi-character pack (Phase 10).

### Phase 7d — spell loadout import + apply (shipped 2026-06-02, sub-phases 7d.0 → 7d.4)

The original single Phase 7d shipped as five disciplined sub-phases on
`feature/templates-v2-spell-writer-foundation`. Each sub-phase carries
its own review gate per the workflow in `~/.claude/CLAUDE.md`. The full
chain (7d.0 core writer foundation → 7d.1 schema/DTO/validation → 7d.2
export builder + import preview/summary → 7d.3 backend apply + bindings
regen → 7d.4 frontend UI) was user-confirmed `manual OK` for the
import / preview / apply flow on 2026-06-02 (Test A — full 14-slot
loadout — and Test B — partial leave-unchanged — both passed; see
§17a.2j). The follow-up Phase 7d.4b (create-from-character export for
equipment + spells + `CreateTemplateV2Modal` checkboxes) shipped
2026-07-29 (see below).

#### Phase 7d.0 — core spell writer foundation (shipped 2026-06-02)

- **Status**: ✅ Shipped 2026-06-02 (commit `6cb2e60`, branch `feature/templates-v2-spell-writer-foundation`).
- **Goal**: introduce a single-slot writer for the 14-slot `EquippedSpells` region with strict pre-validation and no hash side effects, mirroring the discipline of `PatchWeaponItemID` and the eventual Phase 7d.3 batch writer.
- **Files (shipped scope)**: `backend/core/spell_writer.go` (new — `PatchEquippedSpell(slot, slotIndex, spellID) error`, constants `EquippedSpellSlotCount = 14`, `EquippedSpellSlotSize = 8`, `EquippedSpellEmptySentinel = 0xFFFFFFFF`, `EquippedSpellOccupiedFollower = 0xFFFFFFFF`), `backend/core/spell_writer_test.go` (new — 9 PatchEquippedSpell cases covering nil slot, slot-index range, uninitialised offset, out-of-bounds, idempotent no-op, clear via sentinel, occupied write with follower 0xFFFFFFFF, no mutation on validation failure, hash bytes left untouched).
- **Backend impact**: single-slot writer that decodes `spellID == 0xFFFFFFFF → (spell_id=0xFFFFFFFF, follower=0x00000000)` and `spellID != 0xFFFFFFFF → (spell_id=spellID, follower=0xFFFFFFFF)`. No hash mutation here — hash[10] recompute lives in the Phase 7d.3 batch writer.
- **Out of scope**: batch writes, hash recompute, App method, bindings, template wiring.
- **Manual validation**: deferred to Phase 7d.4.

#### Phase 7d.1 — schema, DTO, validation (shipped 2026-06-02)

- **Status**: ✅ Shipped 2026-06-02 (commit `7ac60d0`).
- **Goal**: add a strict typed schema section `sections.spells` carrying 14 named `Spell1..Spell14 *SpellSlotRef` pointers, with the selection model mirroring equipment.
- **Files (shipped scope)**: `backend/templates/schema.go` (+`TemplateSections.Spells *SpellsSection`, +`TemplateSelection.Spells *SectionSelection`, +`SpellsSection` with 14 named fields `Spell1..Spell14`, +`SpellSlotRef { BaseItemID uint32; Name string }`, +constants `SpellSlotCount = 14`, `SpellItemIDPrefix = 0x40000000`, `SpellItemIDPrefixMask = 0xF0000000`, +`SpellSlotOrder []string` canonical iteration order `"spell1"..."spell14"`, +`spellsSelectionFields` allowlist, +validators `validateSpellsSelection` / `validateSpellsSection` / `validateSpellSlotRef`, +private `spellSlotRef(sec, slotKey)` getter; `TemplateSelection.HasAnySelected` extended). `backend/templates/schema_spells_test.go` (new — 17 cases covering JSON/YAML round-trip, `HasAny` semantics, validation happy/rejection paths, prefix check, named-field structure).
- **Apply contract**:
  - **Slot count**: exactly 14 named fields. Out-of-range indexing is structurally impossible.
  - **Prefix**: `SpellSlotRef.BaseItemID` must carry the `0x40000000` mask. Both sorceries AND incantations share this prefix in the SaveForge DB (`backend/db/data/sorceries.go`, `incantations.go`); the earlier briefing that suggested `0x60XXXXXX` for incantations was wrong and is intentionally **not** documented here. The validator rejects any non-`0x4XXXXXXX` value at ingest.
  - **Empty slot**: `BaseItemID == 0` is the explicit-clear sentinel. The save-level sentinel `0xFFFFFFFF` is internal to the writer and intentionally never appears in the public schema.
  - **Omitted slot**: a nil `*SpellSlotRef` pointer means "leave unchanged" — the apply layer never writes that slot. Distinguished from explicit clear (BaseItemID = 0) by pointer nullity.
  - **`Name`**: informational only; the apply layer never reads it. Producers may set it for human readability.
- **Backend impact**: schema-only — no apply path is changed until Phase 7d.3.
- **Out of scope**: builder, preview, apply.

#### Phase 7d.2 — export builder + import preview/summary (shipped 2026-06-02)

- **Status**: ✅ Shipped 2026-06-02 (commit `fad1315`).
- **Goal**: ship the export builder side of the spells section and surface presence in the import preview summary so the frontend can render it without an apply path.
- **Files (shipped scope)**: `backend/templates/export_v2.go` (+`ExportV2Options.EquippedSpellsRaw []uint32` — 14 raw IDs read from `slot.Data` at the EquippedSpells region; strict reject when the length is not `SpellSlotCount` AND `selection.spells` is selected; +`buildSpellsSection(rawIDs, sel)` mapping raw `0xFFFFFFFF` → `&SpellSlotRef{BaseItemID: 0}` (explicit clear) and other raw → `&SpellSlotRef{BaseItemID: SpellItemIDPrefix | rawID}`; `Name` left empty — no DB lookup inside `backend/templates`), `backend/templates/export_v2_spells_test.go` (new — 9 builder cases including strict-length reject, raw-sentinel mapping, per-field vs all selection, prefix re-application). `backend/templates/import.go` (+`ImportPreviewSummary.SpellSlotsPresent []string` with `json:"spellSlotsPresent,omitempty"`; `PreviewBuildTemplateImport` calls helper `spellSlotsPresent(tpl.Sections.Spells)` mirroring `equipmentSlotsPresent`; `selectedSectionsForTemplate` adds `"spells"` when `tpl.Selection.Spells.HasAny()`). `backend/templates/import_spells_test.go` (new — 6 cases). `backend/templates/schema.go` adds private `setSpellSlotRef` helper.
- **Backend impact**: export path can now serialise `sections.spells`; preview can report `selectedSections` + `spellSlotsPresent`. **Apply remains blocked** until Phase 7d.3.
- **Out of scope**: backend apply, bindings regen (deferred to 7d.3), `CreateTemplateV2Modal` integration.

#### Phase 7d.3 — backend apply + bindings + `db.ItemIDToMagicParamID` (shipped 2026-06-02)

- **Status**: ✅ Shipped 2026-06-02 (commit `5c3e538`).
- **Goal**: wire the spells section into the v2 apply path through a batch `WriteSpells` writer with targeted hash[10] recompute, add the DB helper that converts full template IDs back to raw MagicParam IDs, and regen the bindings exactly once.
- **Files (shipped scope)**:
  - `backend/core/spell_writer.go` (+`SpellWrite { SlotIndex int; SpellID uint32 }`, +`(s *SaveSlot) WriteSpells(writes []SpellWrite) error` — pre-validates EVERY write before any byte mutation, rejects duplicate slot indices and out-of-range slot indices, dispatches per write through `PatchEquippedSpell`, recomputes **only** hash[10] inline via `binary.LittleEndian.PutUint32(s.Data[HashOffset+10*4:], equipmentHash(readSpellIDs(s.Data, s.EquippedSpellsOffset)))`, +exported test seam `CalculateDynamicOffsets()` wrapping the unexported `calculateDynamicOffsets` so apply tests in `package main` can materialise calibrated `SaveSlot` fixtures without standing up the full Read pipeline). `backend/core/spell_writer_test.go` extends with 9 WriteSpells cases (calibrated hash assertion using MagicPattern + `calculateDynamicOffsets`, divergent-offset assertion against direct `equipmentHash(readSpellIDs(…))` rather than `ComputeSlotHash`, atomic-rollback on validation failure, duplicate-slot rejection, empty-batch no-op).
  - `backend/db/db.go` (+`ItemIDToMagicParamID(itemID uint32) uint32 { return itemID & 0x0FFFFFFF }` — **28-bit mask**, mirroring the existing `ItemIDToHandlePrefix` convention of 4-bit prefix + 28-bit payload; a 16-bit `0x0000FFFF` mask would truncate high-payload spell IDs and is intentionally rejected). `backend/db/item_id_test.go` (new — 4 cases including the `HighPayloadBitsSurvive28BitMask` regression guard with 4 subtests for payloads `0xFFFF`, `0x10000`, `0x12ABCD`, `0x0FFFFFFF`).
  - `backend/templates/schema.go` (+`SpellSlotRefBySlotKey(sec, slotKey) *SpellSlotRef` public getter wrapping the existing private `spellSlotRef` — needed by the resolver outside `package templates`).
  - `app_templates_v2_spells.go` (new — `resolveSpellWrites(slot, sel, sec) ([]core.SpellWrite, []ImportPreviewIssue, error)`. Semantics: `!sel.Selected(key) || ref == nil` → no write (live slot unchanged); `BaseItemID == 0` → `core.EquippedSpellEmptySentinel` (explicit clear); `BaseItemID != 0` → defensive prefix re-check + DB membership check via `db.GetItemData(id).Category == "sorceries" || "incantations"` + `db.ItemIDToMagicParamID` → raw spell ID. Unknown valid-prefix spell ID → `IssueCodeUnknownItem` warning + skip (mirrors the equipment resolver's not-in-inventory pattern). Go error reserved for infrastructure (nil slot, nil section)).
  - `app_templates_v2_apply.go` (+`SpellSlotsApplied int` on `ApplyTemplateV2Result`; +`hasSpells := tpl.Selection != nil && tpl.Selection.Spells.HasAny()`; empty-selection guard extended to `!hasProfile && !hasStats && !hasInventory && !hasEquipment && !hasSpells`; resolver block placed **after** the equipment resolver and **before** the inventory resolver; `WriteSpells` call placed **after** `vm.MapViewModelToSlot` AND **after** `slot.WriteEquipment` — critical order because the VM flush would otherwise overwrite the EquippedSpells region; `applied` list gains `"spells"` when `len(spellWrites) > 0`).
  - `app_templates_v2_apply_spells_test.go` (new — `spellsApplyFixture(t)` builds calibrated `SaveSlot` using `CalculateDynamicOffsets`; 8 cases covering occupied slot, explicit clear, omitted slot leave-unchanged, per-field selection, all selection, unknown BaseItemID warn+skip, coexists with profile, selected-but-section-missing).
  - `frontend/wailsjs/go/models.ts` (+`spellSlotsApplied: number` on `ApplyTemplateV2Result`, +`spellSlotsPresent?: string[]` on `ImportPreviewSummary` — 4 lines content diff). `frontend/wailsjs/runtime/{package.json, runtime.d.ts, runtime.js}` — mode-bit flip 644 → 755 only from the official `wails generate module`, zero content diff.
- **Backend impact**:
  - **Apply contract**: a v2 template carrying `selection.spells` with at least one selected slot now applies spells through `WriteSpells`. The writer touches **only** hash[10] (the EquippedSpells hash); hash[7] (weapons), hash[8] (armor+talismans), and every other hash entry are left untouched. The global `RecalculateSlotHash` is **NOT wired into production**; per-section writers stay responsible for their own hash entries.
  - **Dispatch order**: profile/stats VM flush → equipment write → spells write → inventory.workspace. The spells write deliberately follows the VM flush because `vm.MapViewModelToSlot` rewrites the EquippedSpells region from the cached VM and would clobber any earlier spell writes.
  - **Atomicity**: the existing `rollbackBoth()` closure covers spells writes — any writer failure rolls back both `slot.Data` (including hash[10]) and the workspace.
  - **Combo guards**: spells coexist freely with profile / stats / equipment / inventory.workspace. **No** combo restriction is introduced for spells (unlike the existing `equipment + inventory.workspace` hard reject — spells do not need a fresh `GaMap`).
- **Frontend impact**: bindings-only in this sub-phase (`spellSlotsApplied` / `spellSlotsPresent` added to the typed Wails models). UI source code remains unchanged here — frontend gating + preview rendering land in Phase 7d.4.
- **Out of scope**: frontend gating, preview rendering, `CreateTemplateV2Modal` checkbox.

#### Phase 7d.4 — frontend UI for spells apply (shipped 2026-06-02)

- **Status**: ✅ Shipped 2026-06-02 (commit `9e8aabe`).
- **Goal**: light up the backend apply / preview / library path in the existing frontend modals so users can preview and apply spell templates.
- **Files (shipped scope)**:
  - `frontend/src/components/templates/ImportTemplatePreviewModal.tsx` — `V2_APPLY_SUPPORTED_SECTIONS` extended from `['profile','stats','inventory.workspace','equipment']` to `['profile','stats','inventory.workspace','equipment','spells']`; `spellSlotsPresent = summary?.spellSlotsPresent ?? []` extracted; included in `showV2Meta`; new row `<div data-testid="import-preview-spell-slots">Spell slots: <span>{joined}</span></div>` rendered right after `import-preview-equipment-slots`; unsupported-section disabled-reason tooltip widened to "…profile, stats, inventory.workspace, equipment, and spells in this phase."
  - `frontend/src/components/templates/TemplateLibraryModal.tsx` — `v2HasApplyableSections` OR-list extended with `selectedSections.includes('spells')`. Library sections row continues to render `selectedSections.join(', ')` so `"spells"` appears verbatim without any label mapping change.
  - `frontend/src/components/templates/__tests__/ImportTemplatePreviewModal.test.tsx` — +5 new cases in a `Phase 7d.4 spells section` describe (Apply enabled for spells-only template, spell-slots row renders, row absent when empty, Apply enabled for combined equipment + spells, Apply disabled with the new tooltip text when an unsupported section accompanies spells). Two pre-existing tests that used the literal `'spells'` as an example of "still unsupported" were rewired to `'inventory.unknown'` with a comment.
  - `frontend/src/components/templates/__tests__/TemplateLibraryModal.test.tsx` — +3 new cases in a `Phase 7d.4 spells entries` describe (Apply enabled for spells-only entry, still disabled when save not loaded, sections row contains "spells").
- **Backend impact**: zero — backend was complete after 7d.3.
- **Frontend impact**: apply gating + preview row + library badge all light up for `selection.spells`. `TemplatesShellModal.tsx` is unchanged because its `needsSession` gate only cares about `inventory.workspace`; spells do not require an active Inventory Edit Session. `CreateTemplateV2Modal.tsx` is unchanged — see Phase 7d.4b below.
- **Tests**: `npx vitest run src/components/templates` → 247 / 247 pass (+5 in `ImportTemplatePreviewModal`, +3 in `TemplateLibraryModal`).
- **Manual validation**: 2026-06-02 — user-confirmed `manual OK` for the main import / preview / apply flow. Test A (full 14-slot loadout: 6 occupied + 8 explicit clear, `selection.spells: true`) and Test B (partial leave-unchanged: per-field selection of spell1/spell2/spell3 only, slots 4–14 retain pre-apply state) both passed. Verified spell IDs: Catch Flame `0x40001770` (incantation), Glintstone Pebble `0x40000FA0` (sorcery), Rock Sling `0x40001266` (sorcery), Heal `0x40001915` (incantation), Rancorcall `0x40001388` (sorcery). The earlier briefing that named `0x40001388` as Glintstone Pebble was wrong — that ID is Rancorcall; Glintstone Pebble is `0x40000FA0`. See §17a.2j for the flow walkthrough.
- **Out of scope**: backend create-from-character export of spells; `CreateTemplateV2Modal` Spells checkbox. Both gated by Phase 7d.4b.

#### Phase 7d.4b — create-from-character export bridge for equipment + spells (✅ Shipped 2026-07-29)

- **Status**: ✅ Shipped. The create-from-character flow now captures **equipment** and the 14 equipped **spells** directly from a loaded save — no hand-authored YAML required.
- **Current contract**:
  - `BuildTemplateV2ExportOptions` selection accepts `equipment` and `spells`; `buildAndValidateTemplateV2FromCharacter` builds both sections from **one deep snapshot** of the source slot (`cloneCharacterSlot` → `ReadEquippedState` + `editor.BuildSnapshot`), so every exported section reflects a single, consistent slot state.
  - **Equipment** exports up to **18 supported slots**: 6 weapon, 4 ammo, 4 armor, and the active `talisman1..4`. Talisman slots the source has **not** unlocked are omitted entirely (never emitted as clears). `talisman5` has no native write contract and is never exported.
  - **Spells** exports all **14** slots.
  - Every empty *supported* slot is emitted as an **explicit clear** (`baseItemID: 0`), so applying the template strips stale gear / spells from the target rather than leaving them behind.
  - *(Lifted for export and direct apply, see "Direct apply and whole-character templates".)* Equipment is **mutually exclusive** with every Inventory-mutating section — `inventory.workspace`, `items`, `inventoryLayout`, `storageLayout` — on **all three paths**: create-from-character (rejected in `BuildV2Template` and at the UI), import preview (`PreviewBuildTemplateImport` → `equipment_inventory_combo_unsupported` hard error), and direct apply (`ApplyBuildTemplateV2ToCharacterJSON` re-rejects before session gating and any mutation). The reason is the split between the **native Inventory / GaMap** equipment resolves handles from and the **Sort Order workspace** those sections mutate: items they stage or reorder are not committed to `slot.GaMap` until the user clicks Save changes. Equipment **may** be combined with `profile` / `stats` / `spells`.
  - Preview → Save to Library preserves the **exact** canonical JSON (`SaveImportedBuildTemplateJSONToLibrary` stores the previewed payload; `PreviewBuildTemplateFromLibrary` reloads it verbatim), so a create → preview → library → apply round-trip carries the full loadout intact.
  - Equipment / spells **Apply** does not require an open Sort Order workspace (`ApplyTemplateV2Options.SessionID` unused for these sections). An open Inventory Edit Session for the target is still a conflict for a profile / stats / equipment / spells template — the existing session policy blocks the direct character-section mutation with the "close the Sort Order workspace" gate.
- **Files**: `internal/application/app_templates_v2.go` (equipment/spells source builders off the cloned slot), `app_templates_v2_equipment.go` (equipped-armaments scanner + resolver), `backend/templates/export_v2.go` (section-combination gate), `frontend/src/components/templates/CreateTemplateV2Modal.tsx` (equipment + spells checkboxes with the exclusivity gate).
- **Ammo (arrows / bolts)**: ammo stays a pass-through category (`editor.SupportedCategories`) for the Sort Order workspace — it is never added to the editable inventory. The Equipment resolver nonetheless equips **occupied** ammo: for arrows/bolts slots it resolves the ref directly against the target's `Inventory.CommonItems` + `GaMap` (`collectAmmoCandidates`, positive quantity + existing GaMap entry, Storage never scanned) rather than the editable-inventory snapshot, so an owned arrow/bolt equips the same as a weapon or armor. Ammo not present in the target's Inventory is skipped with `equipment_item_not_in_inventory`; ammo **clears** apply as before.

### Phase 8 — appearance via preset (reuses existing helpers)

- **Goal**: apply `sections.appearance.preset` (and, by extension, gender + voiceType bound to the preset) through the existing `app_appearance.go::ApplyPresetToCharacter` helper. No raw FaceData blob is ever written from a template.
- **Files (planned scope)**: apply layer extension to route the appearance section through `app_appearance.go`; tests.
- **Backend impact**: reuses existing helpers; no new write path.
- **Tests**: apply preset; gender / voice consistency; rollback on failure; preview shows preset name.
- **Manual validation**: apply preset; confirm in-game appearance (Steam Deck verification path).
- **Risks**: appearance is visually disruptive — preview must clearly show the destination preset name and warn the user before apply.
- **Out of scope**: raw FaceData, multi-character pack, URL import.
- **Requires separate user decision before continuing**: yes.

### Phase 9 — URL import (shipped 2026-05-31, full guards)

- **Status**: ✅ Shipped 2026-05-31 on `feature/templates-v2-url-import`, ff-merged to `main`.
- **Goal**: implement URL import per §12 with all guards (https-only, IP filter, redirect re-check, body size, timeouts, strict TLS, struct-typed YAML, no includes, no executable types, preview before library, separate confirm before apply). All guards landed.
- **Approach**: extend the existing file-import preview path with an `https://` source. The shell asks the backend to fetch the URL under §12.3 guards, the backend hands the bytes to the same `previewYAMLPayload` the file path uses, and the resulting `LoadedTemplatePreview { Report, JSON, Path }` flows through the same `ImportTemplatePreviewModal`. All three downstream actions (Save to Library, Apply to character via Phase 5D.2, Apply with overrides via Phase 6) ship unchanged on the URL surface.
- **Files (shipped scope)**: `backend/templates/url_import.go` (**new**, exports `FetchYAMLFromURL`, the `URLImport*` constants, `FetchError`, and all `IssueCodeURL*` codes); `backend/templates/url_import_test.go` (**new**, 28 fetcher cases + 21 `TestIsAllowedAddr` subtests); `app_templates_url.go` (**new**, Wails handler `PreviewBuildTemplateImportYAMLFromURL`); `app_templates_url_test.go` (**new**, 6 integration cases); `frontend/src/components/templates/ImportTemplateFromURLModal.tsx` (**new**); `frontend/src/components/templates/TemplatesShellModal.tsx` (`Import from URL…` button + `onURLImportPreview` callback wiring); `frontend/wailsjs/go/main/App.{d.ts,js}` regenerated by `make build`'s internal `wails generate module` step. `models.ts` unchanged.
- **Backend impact**: new backend fetch through the standard library `net/http` client with custom `Transport.DialContext` (pre-connect IP filter for literal IPs **and** every DNS-resolved address) and custom `Client.CheckRedirect` (re-checks scheme + re-resolves + re-filters on every hop, capped at 3 redirects). Strict `tls.Config { MinVersion: tls.VersionTLS12 }`, system root CAs only, no `InsecureSkipVerify`, no custom CA. Response body capped through `io.LimitReader` at `URLImportMaxBodyBytes = 1 << 20` (1 MiB). Content-Type parsed by `mime.ParseMediaType` and checked against the allowlist. No auth, no cookies, no custom headers. `http.Transport.DisableKeepAlives: true`.
- **Frontend impact**: new small modal with a single `https://` URL input, light client-side validation (regex `^https?://`), Enter-to-submit, in-flight "Fetching…" state, inline error rendering that preserves the input on rejection, and a Cancel that does not call the binding. The shell shows a `Import from URL…` header button next to the existing file-import button (testid `templates-shell-import-url`). The URL preview reuses `ImportTemplatePreviewModal` unchanged — there is no parallel "URL preview" surface.
- **Tests**: each guard is covered by an explicit test. Backend (`backend/templates/url_import_test.go`): `https`-only enforcement, loopback / RFC1918 / link-local / ULA / multicast / broadcast / unspecified rejection, cloud-metadata literal rejection (`169.254.169.254`, `fd00:ec2::254`), DNS-resolved IP filter, redirect re-check on each hop, redirect cap, body size cap, total timeout, TLS error mapping, Content-Type allowlist, bad-status mapping, no auth / no cookies / no custom headers. Handler (`app_templates_url_test.go`): empty URL, whitespace-only URL, `http://` scheme, `data:` scheme, literal loopback, literal cloud-metadata IP. Frontend (`__tests__/ImportTemplateFromURLModal.test.tsx`, 10 cases; `__tests__/TemplatesShellModal.test.tsx` `Phase 9 URL import` block, 9 cases + 1 updated invariant): render, disabled-empty, disabled-non-http(s), trimmed-URL forwarding, in-flight state, inline error preserving input, retry clears error, thrown error surfaced, Cancel does not call the binding, Enter triggers Preview, button visible in shell, successful preview opens `ImportTemplatePreviewModal` with the URL path, Save to Library forwards canonical JSON, Apply to character forwards canonical JSON, Apply with overrides routes through Phase 6, v1 URL imports never see v2 buttons, `report.ok = false` keeps the URL modal open with inline error, thrown binding error keeps the modal open, Cancel closes without calling the binding.
- **Manual validation**: 2026-05-31 — pasting a public `https://` URL serving a v2 YAML opened the preview through the same modal as a file import; Save to Library persisted the URL payload as a library entry whose canonical JSON matches the preview; Apply to character wrote the selected fields through Phase 5D.2's endpoint; Apply with overrides routed the edited canonical JSON through the same endpoint. SSRF guards rejected, in turn, an `http://` URL, a literal `127.0.0.1`, a literal `169.254.169.254`, an empty URL, and a whitespace-only URL — each with the correct `IssueCode*` tag visible inline in the URL modal.
- **Risks**: SSRF — gated by §12.3 and exercised by the fetcher and handler test suites.
- **Out of scope (still future work)**: authenticated downloads (basic / bearer / cookies); URL auto-refresh; domain allowlist; direct apply without preview; optional `sourceURL` metadata persisted in the library schema (deferred until a separate decision approves widening the library shape); multi-character pack.

### Phase 10 — multi-character pack (separately approved)

- **Goal**: see §15. Source→destination mapping UI; per-slot rollback; explicit replace confirmation.
- **Out of scope until separately approved**.

### Phase 11 — named PvP / progression modules in templates (advanced, separately approved)

- **Goal**: optionally add `sections.modules` carrying a list of named module presets (e.g. `pvp.colosseums`) that delegate to existing controlled flows like `ApplyPvPPreparation`. **Never** carries raw flag IDs.
- **Out of scope until separately approved**.

### Phase 12 — optional removal / repositioning of `SortOrderTab` dropdown (separately approved)

- **Goal**: decide whether the existing dropdown becomes a redirect to the sidebar surface, is removed, or remains as a shortcut.
- **Out of scope until separately approved**.

### Phase 8A — drop public JSON template exchange (shipped 2026-06-08)

- **Goal**: collapse the public exchange surface to YAML-only. JSON
  remains exclusively as internal storage (local library on-disk
  format) and as an internal hand-off contract between preview, library
  save, and v2 apply paths. No publicly visible workflow can produce or
  consume a JSON template file.
- **Removed Wails App methods** (no longer in bindings):
  - `ExportBuildTemplateJSON`
  - `ExportBuildTemplateToFile`
  - `PreviewBuildTemplateImportJSON`
  - `PreviewBuildTemplateImportFromFile`
  - `ApplyBuildTemplateToWorkspaceJSON` — converted to internal
    `applyBuildTemplateToWorkspaceFromJSON`, called only by
    `ApplyBuildTemplateFromLibrary` (legacy v1 library entries).
  - `ApplyBuildTemplateToWorkspaceFromFile`
  - `ExportLibraryBuildTemplateToFile` — per-entry JSON file export.
- **Removed library helper**: `backend/templates.(*TemplateLibrary).ExportTemplateToFile` (was the JSON-file twin of `ExportTemplateToYAMLFile`).
- **Removed frontend surface**:
  - `frontend/src/components/templates/ExportTemplateModal.tsx` (deleted
    together with its tests) — the v1 JSON-only "Export Build Template"
    modal had no YAML successor in this tab.
  - SortOrderTab "Export Template ▾" dropdown, "Import Template
    Preview", "Template Library" button, and the weapon-level override
    panel that lived inside the dropdown. The global Templates shell
    modal (sidebar entry) remains the only place users interact with
    templates. SortOrderTab now exposes only inventory editing /
    save / discard.
  - `TemplateLibraryModal` per-entry "Export" (JSON) button + its
    `onExportedToFile` prop — replaced by "Export YAML" already shipped.
- **Retained as internal contract** (active callers exist):
  - `App.SaveImportedBuildTemplateJSONToLibrary` — receives the
    canonical JSON re-serialised by the YAML preview endpoints and
    persists it to the library.
  - `App.ApplyBuildTemplateV2ToCharacterJSON` — used by the global
    Templates shell after the overrides modal mutates the canonical
    JSON.
  - `App.ExportBuildTemplateV2JSONFromCharacter` — carry-over between
    `CreateTemplateV2Modal` preview and library save; revisited in
    Phase 8B.
  - `App.ApplyBuildTemplateFromLibrary` — only public path that still
    consumes v1 JSON (delegates to the internal helper) so already-
    stored v1 library entries remain applyable.
  - `templates.ParseBuildTemplateJSON`, library on-disk JSON format,
    `LoadedTemplatePreview.JSON` canonical hand-off field.
- **Validation**:
  - `go test ./backend/templates/... -count=1` — green.
  - `go test . -run 'Test.*Template|Test.*BuildTemplate|Test.*Library|Test.*Import|Test.*Export|Test.*Apply' -count=1` — green.
  - `go vet ./backend/templates/...` — clean.
  - `cd frontend && npx tsc --noEmit` — clean.
  - `cd frontend && npx vitest run src/components/templates` + the
    SortOrderTab and wails-bindings contract suites — all green.
- **Wails bindings**: `frontend/wailsjs/go/main/App.{d.ts,js}` updated
  in lock-step with backend removals (manual surgical edit; `wails`
  CLI is not installed in the dev environment). No `frontend/wailsjs/runtime/*` content change.
- **Open follow-ups for Phase 8B**:
  - Decide whether `ExportBuildTemplateV2JSONFromCharacter` and the
    canonical JSON state carried inside the global shell can be
    replaced by a backend-side preview ticket instead of a JSON blob.

### Phase 8B — v2 items / layout schema foundation (shipped 2026-06-08)

- **Goal**: lock the on-the-wire schema for the upcoming v2 items /
  inventory layout / storage layout / apply-options surface BEFORE any
  exporter, importer, apply path, UI, or Wails binding is written.
  This phase ships type definitions and structural validators only;
  every observable behaviour outside `backend/templates` is unchanged.
- **No exporter, no importer, no apply, no UI, no bindings** —
  Phase 8C+ scope.
- **New top-level field on `BuildTemplate`**:
  - `applyOptions` (optional `*ApplyOptions`) — sub-DTOs
    `items` / `inventoryLayout` / `storageLayout` /
    `weaponLevelOverride`. v1 documents ignore it (consistent with
    how the v1 branch already ignores `selection`).
- **New `sections.*` keys (v2 only)** — camelCase without the legacy
  dotted spelling:
  - `items.entries[]` — flat list of `TemplateItemEntryV2` records.
    Each entry has:
    - `entryID` (string, required, unique within the template) —
      template-local identity. The only stable handle the layout
      sections can reference.
    - `itemID` (uint32, required, ≠ 0) — DB-style full item ID.
    - `name` (string, optional, informational only).
    - `category` (string, required) — fail-closed allowlist of
      18 categories mirroring `backend/db/data` (`melee_armaments`,
      `ranged_and_catalysts`, `shields`, `ashes_of_war`, `head`,
      `chest`, `arms`, `legs`, `talismans`, `sorceries`,
      `incantations`, `tools`, `crafting_materials`,
      `bolstering_materials`, `arrows_and_bolts`, `key_items`,
      `gestures`, `dlc`).
    - `quantity` (uint32, required, ≥ 1) — zero is fail-closed
      (clear/remove semantics belong to apply mode, not the entry
      payload).
    - `location` (string, required) — allowlist `inventory` /
      `storage` / `both`.
    - `upgradeKind` (string, optional) — discriminator `standard` /
      `somber` / `none`. Empty string ≡ `none`. Any other value is
      fail-closed.
    - `upgradeLevel` (`*uint8`, conditional) — required when
      `upgradeKind` is `standard` (range 0–25) or `somber`
      (range 0–10); MUST be nil when `upgradeKind` is `none` /
      empty.
    - `infusionName` (string, optional).
    - `ashOfWarItemID` (`*uint32`, optional) — when set, must be
      ≠ 0 (omit the field to mean any-AoW, mirroring
      `EquipmentItemRef`).
  - `inventoryLayout.entries[]` and `storageLayout.entries[]` —
    ordered lists of `LayoutEntry{entryRef, position}` pairs.
    `entryRef` must resolve to an existing
    `items.entries[*].entryID`. `entryRef` is unique within a layout;
    `position` is unique within a layout. Positions are NOT required
    to be contiguous, dense, or zero-based (the future writer will
    normalise).
- **New `selection.*` keys** — boolean-only (no per-field maps):
  `items`, `inventoryLayout`, `storageLayout`.
  `TemplateSelection.HasAnySelected()` honours all three.
- **Duplicate-item identity**: two entries may share `itemID`
  provided their `entryID` differs. The "two Longswords, one Heavy
  +25 in inventory, one Cold +20 in storage" case is the motivating
  example and is covered by a dedicated test.
- **`applyOptions.items.mode`** allowlist:
  - `addMissing` — only insert items the character does not own
    (safest default).
  - `updateExisting` — refresh attributes of items already owned.
  - `merge` — addMissing ∪ updateExisting.
  - `replace` — delete any inventory/storage entry NOT in the
    template before applying. **Destructive — Phase 8C+ UI must
    require explicit confirmation before emitting this mode.**
  - `preserveExtraItems` (bool) — downgrades `replace` to the
    non-destructive interpretation.
- **`applyOptions.{inventory,storage}Layout.mode`** allowlist:
  `ignore` / `append` / `reorderOnly` / `replace`. `replace` is the
  destructive option for ordering metadata only — it does NOT delete
  items (that lives under `applyOptions.items.mode`).
- **`applyOptions.weaponLevelOverride`** semantics:
  - `useTemplateLevels=true` (no overrides) — honour the level
    encoded in each entry. Default reading when `weaponLevelOverride`
    is absent.
  - `useTemplateLevels=false` with `standardOverride` /
    `somberOverride` set — flatten every weapon-shaped item to the
    named override (Phase 8C+ resolver decides per item which
    override applies).
  - `useTemplateLevels=false` with both overrides nil — leave live
    upgrade levels untouched at apply time.
  - `useTemplateLevels=true` alongside any override field is
    rejected (no coherent reading).
  - Per-override ranges: `standardOverride` 0–25, `somberOverride`
    0–10.
- **YAML strict mode**: `KnownFields(true)` still refuses unknown
  top-level keys; `applyOptions` is now part of the known-fields set
  via the `BuildTemplate` struct tag.
- **v1 unaffected**: v1 documents must NOT carry the new fields (the
  v1 validator branch does not look at them, and producers ship the
  fields only on v2). Reading a v1 document with stray
  `applyOptions` / `sections.items` keys is benign — the validator
  ignores them as it already does for `selection`.
- **Code added (this phase only)**:
  - `backend/templates/schema_items_layout.go` — types, allowlists,
    `validateItemsSection`, `validateLayoutSection`,
    `validateApplyOptions`, `validateWeaponLevelOverride`,
    `validateBooleanOnlySelection`.
  - `backend/templates/schema_items_layout_test.go` — 30 structural
    tests covering every allowlist branch, fail-closed branch,
    duplicate-item identity, layout reference validation, and a
    YAML marshal/parse round-trip.
- **Modified**: `backend/templates/schema.go` only — three field
  additions to `BuildTemplate`, `TemplateSections`,
  `TemplateSelection`; `HasAnySelected()` updated; new section /
  selection / apply-options branches grafted into
  `validateBuildTemplateV2`.
- **Validation**:
  - `go vet ./backend/templates/...` — clean.
  - `go test ./backend/templates/... -count=1` — all green
    (existing + new).
  - `go test ./backend/templates/... -run
    'Test.*Item|Test.*Items|Test.*Layout|Test.*Override|Test.*Selection|Test.*Validate|Test.*YAML'
    -count=1` — green.
  - `go build ./backend/... ./` — green.
### Phase 8C — v2 items / layout export-only builder (shipped 2026-06-08)

- **Goal**: stand up the export half of the Phase 8B contract so a
  consumer can YAML-share / library-save the new sections, without
  touching the apply / writer / UI paths.
- **Scope is export-only**: the App layer (`app_templates_v2.go`)
  is NOT modified, Wails bindings are NOT extended, the UI is NOT
  changed, no inventory/storage writer runs. Apply and importer
  preview wiring lands in Phase 8D+.
- **`templates.ExportV2Options` gains** `ItemsSource *ItemsLayoutSource`
  with `editor.EditableItem` slices for inventory + storage. The
  builder is responsible for sorting / skipping / entryID generation
  / layout position normalisation.
- **`buildItemsAndLayouts(src, emitInvLayout, emitStoLayout)`**:
  - Stable-sorts each container by `EditableItem.Position` (matches
    the v1 `convertItems` rule).
  - Generates `entryID = "<container>_<4-digit zero-padded post-sort
    index>"`. Format examples: `inv_0000`, `sto_0042`. The four-digit
    width makes lexicographic sort equal numerical sort up to 10 000
    items per container; ER caps inventory and storage below this.
  - Per-row skips with notice, no fatal: `baseItemID==0` (sentinel),
    `quantity==0` (Phase 8B fail-closed), `category` outside the
    allowlist. The notice list is returned for the App layer to
    surface, but currently has no caller (Phase 8C.1 wires it).
  - Layouts, when emitted, reference only entryIDs from the matching
    container. Positions are **compact 0..N-1 after skips**.
- **`convertEditableToV2Entry(it, entryID, location)`**:
  - Copies `BaseItemID → ItemID`, `Name`, `Category`, `Quantity`,
    `Location`.
  - Upgrade kind/level decision table:
    - `IsWeapon=true,  MaxUpgrade=25` → `upgradeKind=standard`,
      `upgradeLevel=CurrentUpgrade`.
    - `IsWeapon=true,  MaxUpgrade=10` → `upgradeKind=somber`,
      `upgradeLevel=CurrentUpgrade`.
    - `IsWeapon=true,  MaxUpgrade=0`  → `upgradeKind=none` (rare;
      unupgradable special weapons).
    - `IsWeapon=false`                → `upgradeKind=""` (empty;
      validator reads it as none), no `upgradeLevel`.
  - Infusion: copied verbatim when `InfusionName != ""`.
  - AoW: only `CurrentAoWStatus=custom` with `CurrentAoWItemID != 0`
    reaches the schema. `missing` / `shared` / `none` / `""` drop
    the AoW silently — the workspace UI already surfaces these
    states; the schema would have no truthful way to encode them.
- **`BuildV2Template` selection guards** (fail-closed):
  - `selection.items` set without `ItemsSource` → error.
  - `selection.{inventory,storage}Layout` set without `ItemsSource`
    → error.
  - `selection.{inventory,storage}Layout` set without
    `selection.items` → error (Phase 8B layout refs require an
    items section to point at).
- **Layout reachability**: layout sections are always emitted in
  the same builder call as the items section, so `entryRef`s
  resolve by construction. The validator's
  "missing items.entries.entryID" branch is the regression guard.
- **v1 apply gate untouched**: a Phase 8C-emitted template fills
  `sections.items` / `sections.inventoryLayout` /
  `sections.storageLayout` only. `sections.inventory.workspace`
  remains `nil`, so the v1 apply path
  (`app_templates.go::applyTemplateItemsToWorkspace`) continues to
  see "no inventory content to apply" — apply for the v2 sections
  is intentionally NOT enabled until Phase 8D+.
- **YAML / library**: both formats round-trip the new sections
  unchanged (Phase 8B already added `applyOptions` and the section
  keys to the `KnownFields(true)` allowlist via the `BuildTemplate`
  struct tags; the exporter just fills them in).
- **Files added (this phase)**:
  - `backend/templates/export_v2_items.go` — `ItemsLayoutSource`,
    `ItemsExportReport`, `ItemsSkipNotice`, `buildItemsAndLayouts`,
    `convertEditableToV2Entry`, EntryID-prefix constants.
  - `backend/templates/export_v2_items_test.go` — 17 structural
    tests (baseline negative paths, items-across-containers,
    duplicate same itemID, upgrade kind mapping, AoW emission /
    suppression, per-row skips, layout reference correctness,
    layout position compactness after skips, EntryID prefix
    invariants, YAML round-trip, v1 apply gate non-regression,
    library save/load round-trip).
- **Files modified (this phase)**:
  - `backend/templates/export_v2.go` — added `ItemsSource` field to
    `ExportV2Options`; added 3 selection guards; added items/layout
    branch in `BuildV2Template`.
- **Validation**:
  - `go vet ./backend/templates/...` — clean.
  - `go test ./backend/templates/... -count=1` — green
    (existing + 17 new).
  - `go test . -run 'Test.*Template|Test.*BuildTemplate|Test.*Library|Test.*Import|Test.*Export|Test.*Apply|Test.*Item|Test.*Layout' -count=1`
    — green.
  - `go build ./backend/... ./` — green.
- **Not implemented in this phase** (Phase 8C.1 / 8D+ scope):
  - App layer (`app_templates_v2.go`) wiring of `ItemsSource` from
    the live workspace session. Without this, the new sections can
    only be produced by direct backend callers / tests.
  - UI selection checkboxes for items / inventoryLayout /
    storageLayout in `CreateTemplateV2Modal` (Phase 8C.1).
  - Importer preview that reports counts of items / layout
    entries (Phase 8C.1 — preview already runs validator, so
    template structure is checked; the human-readable summary is
    the missing piece).
  - Apply path for items + layout (Phase 8D+).
  - Inventory / storage writer that materialises the new sections
    into the save (Phase 8D+).
  - Manual validation flow — deferred to the end of the v2 items /
    layout milestone.

- **Open follow-ups for Phase 8D+** (apply / writer):
  - When does `location: both` enter the picture? The Phase 8C
    exporter NEVER emits `both`; each save snapshot stack belongs
    to exactly one container. `both` is reserved for hand-authored
    YAML and for the Phase 8D apply-mode reconciler. Does the
    reconciler split `quantity` proportionally between containers,
    or is the policy per apply mode?
  - How does the apply layer correlate a re-imported `entryID`
    (`inv_0007`) with the live workspace? The string is
    template-local — Phase 8D will need a per-(itemID, upgrade,
    AoW, infusion) match key.
  - Should Phase 8C.1 surface `ItemsSkipNotice` in the App-layer
    return value, or pipe it through `ImportPreviewReport`'s
    warnings? Today the notice is built but discarded.
  - Layout-position canonical-form on the writer side: the schema
    accepts non-dense positions, the Phase 8C exporter emits a
    compact form. Should the writer canonicalise non-dense
    user-authored layouts to compact form before writing?
  - Does `applyOptions.items.mode=replace` interact with the
    talisman pouch cap (vanilla 1 + `profile.talismanSlots`) or
    with DLC item gating (currency / faction lock items)?

- **Resolved in Phase 8C**:
  - **`category` source**: the exporter trusts
    `editor.EditableItem.Category` verbatim and skips rows whose
    category is outside the Phase 8B allowlist (rather than
    re-resolving via `backend/db/db.go::GetItemSubCategory`). This
    keeps the exporter cheap and the per-row notice surfaces the
    decision to the user.

### Phase 8C.1 — v2 items / layout App layer + UI export wiring (shipped 2026-06-08)

- **Goal**: connect the Phase 8C export-only builder to the live
  character so the four user-facing endpoints (JSON export, YAML
  export, preview, library save) can ship the new sections, and
  surface the choice in the Create modal. Apply remains unsupported.
- **Scope**: App layer wiring, `CreateTemplateV2Modal` checkboxes,
  preview/library counts, import-preview tooltip extension. **No
  apply, no inventory/storage writer, no manual layout validation,
  no public JSON re-introduction.**
- **App layer (`app_templates_v2.go`)**:
  - `buildAndValidateTemplateV2FromCharacter` now constructs an
    `ItemsLayoutSource` whenever the parsed `TemplateSelection` has
    `Items.HasAny()`, `InventoryLayout.HasAny()`, or
    `StorageLayout.HasAny()`. The source is passed verbatim to
    `templates.BuildV2Template`; the existing Phase 8C guards then
    reject layout-without-items and missing-source combinations at
    the builder boundary.
  - All four endpoints (`ExportBuildTemplateV2JSONFromCharacter`,
    `ExportBuildTemplateV2YAMLFromCharacter`,
    `PreviewBuildTemplateV2FromCharacter`,
    `SaveBuildTemplateV2FromCharacterToLibrary`) share this helper
    and therefore reach the new path with no per-endpoint copy.
  - New private helper `(*App).buildItemsSourceForCharacter(charIndex int)`
    reuses `editor.BuildSnapshot(slot, "", charIndex)` under the
    `saveMu.RLock + slotMu[charIndex].Lock` pattern already used by
    `app_save_audit.go::AuditAllSlots`. Empty sessionID is correct —
    `BuildSnapshot`'s sessionID is metadata only; the export does
    not start an edit session. No save bytes change, no GA handle
    reaches JS, no raw record surfaces as a public contract.
- **`ImportPreviewSummary` (`backend/templates/import.go`)**:
  - Three new fields: `ItemsEntries`, `InventoryLayoutCount`,
    `StorageLayoutCount`. Populated directly from
    `tpl.Sections.{Items,InventoryLayout,StorageLayout}` length; zero
    for v1 documents and for v2 documents that did not opt in.
  - `selectedSectionsForTemplate` now appends `items`,
    `inventoryLayout`, `storageLayout` when their selection has any
    field. This means `LibraryTemplateEntry.SelectedSections` also
    carries them (the same helper builds both), so the library
    surface shows what's inside without a separate counts column.
- **`CreateTemplateV2Modal.tsx`** — UI:
  - New "Containers" section under Stats with three checkboxes:
    Items, Inventory layout, Storage layout. The section header is
    paired with an "Export-only" pill and a one-line description
    that calls out the export-only scope explicitly.
  - **Decision: layout disabled until Items is checked.** Both
    layout checkboxes have `disabled={!includeItems}`; the labels
    read "Inventory layout (requires items)" / "Storage layout
    (requires items)" with a tooltip explaining why ("Select Items
    first — layout entries reference item IDs."). Unchecking Items
    clears `includeInventoryLayout`/`includeStorageLayout` and
    re-disables both checkboxes.
  - **Why disabled over auto-check**: the
    `BuildV2Template` guard already rejects layout-without-items, so
    only one of "auto-check Items" or "disable layout" matches the
    backend. Auto-check would silently flip a checkbox the user
    didn't click — a hidden state change the user sees only when
    they review the YAML, with no in-modal explanation. Disabling
    the layout checkboxes makes the dependency visible, the tooltip
    explains the contract, and the user cannot reach an
    invalid-from-the-backend state at any intermediate render.
  - `buildSelectionJSON` gains an optional `containers` argument
    that emits top-level `items: true` / `inventoryLayout: true` /
    `storageLayout: true` flags. The selection-JSON parser already
    accepts the boolean shape (Phase 8B); no parser change needed.
  - The Preview button enables for Items-only selections too — a
    template that only carries items + (optionally) layout is a
    valid v2 document. Items still satisfies `HasAnySelected()`.
- **`ImportTemplatePreviewModal.tsx`** — preview / library badge:
  - When any of the three counts is non-zero, the v2 metadata block
    renders three new rows ("Items entries", "Inventory layout
    entries", "Storage layout entries") plus a single yellow
    one-liner: "Items, inventory layout, and storage layout are
    export-only — apply is not supported yet."
  - The existing `V2_APPLY_SUPPORTED_SECTIONS` allowlist already
    catches `items` / `inventoryLayout` / `storageLayout` as
    unsupported (they are not in the list); the disabled-Apply
    tooltip is extended to "Items / inventoryLayout / storageLayout
    are export-only" so the user knows _which_ section is blocking.
- **Wails bindings**: regenerated for the three new
  `ImportPreviewSummary` fields. No new App methods, no struct
  rename. `frontend/wailsjs/runtime/*` content stayed unchanged
  (only the model fields shifted). No `frontend/package.json.md5`
  change.
- **Apply gating preserved**:
  - The backend `ApplyBuildTemplateV2ToCharacterJSON` early-rejects
    a selection that is not in `{profile, stats, inventory.workspace,
    equipment, spells}`. An items-only selection therefore returns
    `Applied=false` with the existing "selects neither profile,
    stats, inventory.workspace, nor equipment" error.
  - The frontend `V2_APPLY_SUPPORTED_SECTIONS` mirrors the same
    allowlist, so the Apply button stays disabled for any template
    whose `selectedSections` includes `items` / `inventoryLayout` /
    `storageLayout`.
  - Neither path can ever "accidentally" apply a Phase 8C section,
    even via Apply from Library, direct YAML Apply, or URL Apply
    (they all funnel through the same JSON endpoint).
- **Files added (this phase)**:
  - `app_templates_v2_items_test.go` — six structural tests covering
    items-only export, items + layout export, layout-without-items
    rejection, preview counts in summary, library save preserves
    items/layout/SelectedSections, items-only apply blocked.
- **Files modified (this phase)**:
  - `app_templates_v2.go` — `editor` import, items source helper
    invocation, new private helper at the bottom of the file.
  - `backend/templates/import.go` — three new `ImportPreviewSummary`
    fields, populator block in `PreviewBuildTemplateImport`, three
    new entries in `selectedSectionsForTemplate`.
  - `frontend/src/components/templates/CreateTemplateV2Modal.tsx` —
    `ContainerSelection` interface, three new `useState` hooks, new
    "Containers" section in the form, intro-copy update, dep array
    update for `onPreview`.
  - `frontend/src/components/templates/ImportTemplatePreviewModal.tsx`
    — three new summary fields read, three new metadata rows + one
    export-only note, unsupported-sections tooltip extension.
  - `frontend/src/components/templates/__tests__/CreateTemplateV2Modal.test.tsx`
    — Phase 8C.1 describe block (five cases).
  - `frontend/src/components/templates/__tests__/ImportTemplatePreviewModal.test.tsx`
    — Phase 8C.1 describe block (three cases) + tooltip-text update.
  - `frontend/wailsjs/go/models.ts` — three new fields on
    `ImportPreviewSummary` (regenerated).
- **Validation**:
  - `go vet ./backend/templates/... ./` — clean.
  - `go test ./backend/templates/... -count=1` — green.
  - `go test . -run 'Test.*Template|Test.*BuildTemplate|Test.*Library|Test.*Import|Test.*Export|Test.*Apply|Test.*Item|Test.*Layout|Test.*Preview' -count=1`
    — green.
  - `go build ./backend/... ./` — green.
  - `cd frontend && npx tsc --noEmit` — clean.
  - `cd frontend && npx vitest run src/components/templates src/wails-bindings.contract`
    — 265 / 265 green.
  - Manual validation deferred to the end of the v2 items / layout
    milestone (consistent with Phase 8A / 8B / 8C).
- **Not implemented in this phase** (Phase 8D+ scope):
  - Apply path for `sections.items`, `sections.inventoryLayout`,
    `sections.storageLayout` (still gated by
    `V2_APPLY_SUPPORTED_SECTIONS` + backend selection check).
  - Inventory / storage writers that materialise the new sections
    into the save.
  - Manual layout validation (e.g. detecting human-authored
    non-dense layouts and warning).
  - Weapon-level override apply for items imported from a template.
  - Public JSON file exchange (removed in Phase 8A — still gone).
  - `CreateTemplateV2Modal` Spells / Equipment checkboxes (the
    sibling Phase 7d.4b for Spells and the equipment create-bridge
    remain separate work).

- **Open follow-ups for Phase 8D**:
  - `buildItemsSourceForCharacter` currently discards
    `ItemsExportReport.Skipped`. Surfacing skip notices via
    `ImportPreviewReport.Warnings` is the natural Phase 8D entry
    point (the same notices already exist on the builder side).
  - The App layer reads the snapshot under `slotMu` and the VM
    under a separate `GetCharacter` call — short window where the
    two could disagree. For a manual export this is acceptable
    (consistent with Phase 7d's spells export), but Phase 8D's
    apply path will likely need a single lock window.
  - Library index does not currently surface items/layout counts
    separately from `SelectedSections`. If users want to filter
    "large templates only" we can add the three counts to
    `LibraryTemplateEntry` once the apply story stabilises.

### Phase 8D.1 — v2 items apply backend, `addMissing` only (shipped 2026-06-08)

- **Goal**: first real v2 apply path for `sections.items`. Promote
  the section from export-only (Phase 8C.1) to apply-eligible with a
  single mode allowlist — `addMissing` — that never mutates existing
  live items. UI surface lands in Phase 8D.2.
- **Scope**: backend writer + result/summary plumbing. **No UI, no
  schema change, no new sections, no public JSON re-introduction.**
- **Writer wiring (`app_templates_v2_apply.go`)**:
  - New `applyTemplateItemsAddMissingToWorkspace(sess.Workspace,
    sec, weaponOverride)`. Walks `sections.items.entries`, builds
    the match tuple
    `(itemID, category, upgrade, infusion, AoW, container)` per
    entry, and dispatches missing items through the existing
    `editor.AddItem` / workspace add helper so storage and
    inventory both route through the same allocator. Duplicate
    same-itemID entries are supported via the template-local
    `entryID` — the schema (Phase 8B) already guarantees `entryID`
    uniqueness, and the resolver de-duplicates on the live side by
    the match tuple.
  - Template entries whose tuple already resolves to a live item
    are **skipped** with `items_already_present` (warning, not
    fatal — the user opted into addMissing).
- **Categories outside `editor.SupportedCategories`** are skipped
  with `unsupported_category` (warning, not fatal — the schema
  allowlist covers all 18 categories but the apply MVP only writes
  the ones the editor's add pipeline already supports). The notice
  carries the entryID and the category string so the user can see
  exactly which row was dropped.
- **`quantity == 0`** is rejected at the schema validator (Phase
  8B); the apply path never sees them. `clear` / `remove` semantics
  belong to a future mode, not the entry payload.
- **Weapon level override** (Phase 7a.2) is honoured for newly
  added weapon-like items: after each successful add, the helper
  runs `applyWeaponLevelOverride` so the override applies to
  template additions just like it does to existing weapon patches.
  Templates carry no override field on the wire — the runtime
  option travels through
  `ApplyTemplateV2Options.WeaponLevelOverride` exactly as in
  Phase 6b / 7a.2. Items templates baked with their own
  `applyOptions.weaponLevelOverride` will see that field surfaced
  as `items_template_override_ignored` (info) — runtime override
  always wins.
- **Layout sections** appearing alongside `items` are dropped
  with `items_layout_ignored` (info, not fatal) until Phase 8E.1
  ships the dedicated layout writer. This warning's severity is
  intentionally informational — the apply still succeeds.
- **Session gate**: items section requires an active Inventory
  Edit Session. Same reason as `inventory.workspace`: both mutate
  `sess.Workspace`. No session ⇒ `inventory_session_required`
  (error) and zero side effects. `equipment + items` is allowed;
  `equipment + inventory.workspace` remains hard-rejected
  (Phase 7b.1) — combo guard is preserved.
- **New issue codes** (`backend/templates/import.go`):
  - `IssueCodeItemsAlreadyPresent = "items_already_present"` (warn).
  - `IssueCodeItemsUnsupportedCategory = "unsupported_category"` (warn).
  - `IssueCodeItemsLayoutIgnored = "items_layout_ignored"` (info).
  - `IssueCodeItemsTemplateOverrideIgnored
    = "items_template_override_ignored"` (info).
- **Result fields**: `ApplyTemplateV2Result.InventoryItemsApplied`
  and `…StorageItemsApplied` count rows actually added by this
  apply (not the entry count from the template). Wails bindings
  regenerated.
- **Tests** (`app_templates_v2_apply_items_v2_test.go`,
  ~25 cases): add to empty inventory + storage; duplicate same
  itemID via entryID; categories outside `SupportedCategories`
  skipped + warned; weapon override applied on add; explicit
  `addMissing` mode on the wire; no-session reject; items + layout
  coexistence with the ignored-layout warning; rollback on writer
  failure; preserved existing items; match tuple includes upgrade
  / infusion / AoW.
- **Validation**:
  - `go vet ./backend/templates/... ./` — clean.
  - `go test . -run 'Test.*ApplyBuildTemplateV2.*Items' -count=1` —
    green.
  - `go test -race -run 'Test.*ApplyBuildTemplateV2' .` — green.
  - `go build ./backend/... ./` — green.
- **Not implemented in this phase**:
  - Frontend UI surface for items apply (Phase 8D.2).
  - Items modes beyond `addMissing` (`updateExisting`, `merge`,
    `replace`) — out of scope for the v2 items MVP.
  - Layout writers (Phase 8E.1).
  - Manual validation — deferred to Phase 8G.

### Phase 8D.2 — v2 items apply UI controls (shipped 2026-06-08)

- **Goal**: lift the Phase 8D.1 backend behavior into the UI
  without changing any apply semantics. Items-bearing v2 templates
  must be addressable from every existing v2 surface (imported
  preview, library, URL preview, Apply with overrides) on terms the
  user understands.
- **Scope**: frontend-only. **No backend change, no schema
  change, no new bindings, no public JSON re-introduction.**
- **Apply gating**
  (`frontend/src/components/templates/ImportTemplatePreviewModal.tsx`,
  `TemplateLibraryModal.tsx`):
  - `V2_APPLY_SUPPORTED_SECTIONS` adds `'items'`. Items-bearing
    templates now reach the Apply button on the imported preview,
    library list, and URL preview (URL preview reuses the import
    preview modal, so the change is inherited for free).
  - Disabled-Apply tooltip splits — items templates show "Items:
    apply supported (add missing only)"; layout-only templates
    keep the "export-only" reason (until Phase 8E.2 lifts that
    too); items + layout combo shows "Inventory layout / storage
    layout are export-only and will be ignored on apply." to match
    the backend `items_layout_ignored` warning.
- **Session gate** (`TemplatesShellModal.tsx`):
  - The Inventory Edit Session requirement now also covers items
    applies (items mutate `sess.Workspace`, same gate as
    `inventory.workspace`).
- **Result modal** (`TemplatesShellModal.tsx`):
  - New `ApplyItemsResultModal` (`items-apply-result-modal` testid)
    opens after every items apply with `inventoryItemsApplied` /
    `storageItemsApplied` counters from the new
    `ApplyTemplateV2Result` fields. Profile/stats-only applies
    keep the existing toast UX with no extra modal.
  - Modal opens for both imported-preview and library routes so
    the user sees the same per-apply detail regardless of surface.
- **Weapon level override exposure**
  (`ApplyOverridesPanel.tsx`, `WeaponLevelOverridePanel.tsx`):
  - The Phase 7a.2 `WeaponLevelOverridePanel` is now rendered for
    items-bearing v2 templates too — the helper already runs after
    each weapon write, so newly added items pick up the override
    inside the same apply.
  - Direct Apply (without overrides) keeps using template /
    default upgrade levels; the new `import-preview-items-weapon-hint`
    line (added in Phase 8D.3) makes that contract explicit.
- **Tests**: extensive additions across the four templates test
  files cover the new gating, items confirm row, result modal, and
  weapon override surface.
- **Validation**:
  - `cd frontend && npx tsc --noEmit` — clean.
  - `cd frontend && npx vitest run src/components/templates
     src/wails-bindings.contract` — green.
- **Not implemented in this phase**:
  - Items modes beyond `addMissing`.
  - Layout apply UI (Phase 8E.2).
  - Manual validation — deferred to Phase 8G.

### Phase 8D.3 — items apply polish (shipped 2026-06-08)

- **Goal**: tighten the Phase 8D.2 surface in three places — make
  the explicit `addMissing` mode visible on the wire, group result
  warnings by code, and surface the weapon-level override hint
  uniformly. No schema, no writer, no new sections.
- **Scope**: frontend-only. **No backend change.**
- **Explicit `addMissing` on the wire**
  (`frontend/src/components/templates/TemplatesShellModal.tsx`):
  - New `injectExplicitAddMissing(canonicalJSON)` helper rewrites
    `applyOptions.items.mode` to `"addMissing"` whenever
    `selection.items` is present (pass-through otherwise). Backend
    Phase 8D.1 already defaults to `addMissing` when the option is
    nil, but the UI now makes the intent testable from the JSON
    payload itself.
  - Applied on both the imported preview JSON apply path and the
    overrides apply path.
  - **Library items entries** now route through
    `PreviewBuildTemplateFromLibrary` →
    `injectExplicitAddMissing` →
    `ApplyBuildTemplateV2ToCharacterJSON` instead of the fast
    `ApplyBuildTemplateV2FromLibraryToCharacter` path, so explicit
    `addMissing` rides the wire for the library surface too.
    Non-items entries (profile / stats / equipment / spells) stay
    on the fast FromLibrary path — no extra round-trip noise.
- **Warning grouping in the result modal**
  (`ApplyItemsResultModal`):
  - Warnings are now grouped by code rather than rendered as a
    flat list. Named groups:
    `items-apply-result-already-present`,
    `items-apply-result-unsupported-category`,
    `items-apply-result-layout-ignored`,
    `items-apply-result-weapon-warnings` (covers
    `weapon_level_clamped` and `weapon_unupgradeable`),
    `items-apply-result-template-override-ignored`. Unknown codes
    fall into `items-apply-result-other-warnings` with the code
    prefix shown.
  - Each group caps the visible items at
    `WARNING_PREVIEW_LIMIT = 5` with a `+ N more (total: X)` line
    so a noisy apply doesn't blow up the modal.
  - All groups expose `data-warning-severity="info"` — every code
    surfaced here is informational, not a blocking failure.
- **UI copy**:
  - `ImportTemplatePreviewModal.tsx` renders an
    `import-preview-items-weapon-hint` line ("Direct Apply uses
    template / default upgrade levels. Use 'Apply with overrides…'
    to override standard (+0–25) or somber (+0–10) weapon levels
    for newly added items.") whenever the items section is
    selected.
  - `TemplateLibraryModal.tsx` adds the same hint to the v2
    confirm row (`library-apply-v2-weapon-hint`).
- **Tests**: cover wire-format injection on the imported preview /
  overrides / library routes, warning-group expansion,
  layout-ignored severity stays `info`, weapon hint visibility on
  both the preview modal and the library confirm row.
- **Validation**:
  - `cd frontend && npx tsc --noEmit` — clean.
  - `cd frontend && npx vitest run src/components/templates
     src/wails-bindings.contract` — green.

### Phase 8E.1 — v2 inventory/storage layout apply backend, `reorderOnly` only (shipped 2026-06-08)

- **Goal**: first real v2 apply path for `sections.inventoryLayout`
  and `sections.storageLayout`. Promote both layout sections from
  export-only (Phase 8C.1) to apply-eligible with a single mode
  allowlist — `reorderOnly` — that never adds, removes, or
  replaces items. UI surface lands in Phase 8E.2.
- **Scope**: backend writer + result/summary plumbing. **No UI, no
  schema change, no new sections, no public JSON re-introduction,
  no new writers outside the workspace reorder helper.**
- **Writer wiring (`app_templates_v2_apply.go`)**:
  - New `applyTemplateLayoutToWorkspace(sess.Workspace,
    container, section, mode)` reorders the workspace list in
    place. The implementation maps each layout entry to a live
    workspace item by entryID → match tuple
    `(itemID, category, upgrade, infusion, AoW, container)` — the
    same tuple the items resolver builds, deliberately keyed by
    the template-local entryID for parity.
  - **Mode allowlist** is `reorderOnly` only:
    - nil / empty / `reorderOnly` → reorder path.
    - `ignore` → documented no-op (the section is silently
      skipped; this is the legal "I have layout in the template
      but don't apply it" escape hatch).
    - `append` / `replace` / any other value → emit
      `layout_mode_unsupported` (warn) and skip the section. The
      UI never sends these; the warning's only purpose is to
      flag hand-authored YAML with an unsupported mode.
- **Match path**:
  - Layout entries whose `entryRef` cannot resolve to a live
    workspace item emit `layout_entry_missing` (warn) and the
    entry is skipped. The apply does **not** add the missing
    item — that is the job of `sections.items` addMissing
    (Phase 8D.1).
  - When two live items match the same template entry, the first
    live match wins so the apply remains deterministic. The
    writer emits `layout_entry_ambiguous` (warn) so the user
    sees the ambiguity.
- **Position normalisation**:
  - Sparse / non-zero-based template positions are accepted and
    normalised to compact `0..N-1`. When the writer actually has
    to normalise (i.e. the template's positions are not already
    dense and zero-based), it emits `layout_sparse_normalized`
    (info) so producers see what changed.
- **Extras preservation**:
  - Live items not referenced by the template layout are NOT
    deleted. They are appended after the template-ordered prefix
    in their original relative order, and the writer emits
    `layout_extra_items_preserved` (info, with the count). This
    is the load-bearing invariant the UI copy in Phase 8E.2
    refers to ("Extras are preserved and appended").
- **Apply ordering**:
  - Items addMissing runs **before** the layout writer. Newly
    added items become eligible for ordering inside the same
    apply — the user does not need a second apply to put fresh
    items in the right place. The "items first, then layout" copy
    in Phase 8E.2 reflects this invariant.
- **Atomicity**:
  - The layout writer dispatches inside the existing Phase 7a
    dual snapshot scope, so any writer failure rolls both
    `slot.Data` (`core.RestoreSlot`) and the workspace value
    snapshot.
- **Session gate**:
  - Layout sections require an active Inventory Edit Session — the
    writer mutates `sess.Workspace`. Without a session the apply
    returns `inventory_session_required` and zero side effects,
    same as items and `inventory.workspace`. A layout-only
    template (no items, no `inventory.workspace`) still requires
    a session because the writer still has to touch
    `sess.Workspace`.
- **New issue codes** (`backend/templates/import.go`):
  - `IssueCodeLayoutModeUnsupported     = "layout_mode_unsupported"` (warn).
  - `IssueCodeLayoutEntryMissing        = "layout_entry_missing"` (warn).
  - `IssueCodeLayoutEntryAmbiguous      = "layout_entry_ambiguous"` (warn).
  - `IssueCodeLayoutSparseNormalized    = "layout_sparse_normalized"` (info).
  - `IssueCodeLayoutExtraItemsPreserved = "layout_extra_items_preserved"` (info).
- **Result fields** (`ApplyTemplateV2Result`):
  - `LayoutInventoryEntriesApplied`,
    `LayoutStorageEntriesApplied`,
    `LayoutInventoryEntriesMissing`,
    `LayoutStorageEntriesMissing`,
    `LayoutInventoryExtrasPreserved`,
    `LayoutStorageExtrasPreserved`.
  - Wails models regenerated (`frontend/wailsjs/go/models.ts`).
- **Tests** (`app_templates_v2_apply_layout_test.go`, 24 cases):
  mode allowlist (`reorderOnly`, `ignore`, `append`/`replace`/
  other), missing / ambiguous / sparse / extras paths, items +
  layout interop ordering (items added first then ordered),
  no-session reject, both containers, atomicity (writer failure
  leaves slot and workspace untouched), warning counts,
  deterministic first-match-wins, weapon match key reuse.
- **Validation**:
  - `go vet ./backend/templates/... ./` — clean.
  - `go test . -run 'Test.*ApplyBuildTemplateV2.*Layout|Test.*Layout|Test.*ApplyBuildTemplateV2.*Items' -count=1` — green.
  - `go test -race -run 'Test.*ApplyBuildTemplateV2' .` — green.
  - `go build ./backend/... ./` — green.
- **Not implemented in this phase**:
  - Frontend exposure of the layout apply (Phase 8E.2).
  - `append` / `replace` layout modes — schema-allowed,
    writer-rejected, UI never sends them.
  - Items modes beyond `addMissing`.
  - Manual validation — deferred to Phase 8G.

### Phase 8E.2 — v2 layout apply UI controls (shipped 2026-06-08)

- **Goal**: lift the Phase 8E.1 backend behavior into the UI,
  completing the items + layout milestone. Layout-only templates
  must be addressable; items + layout templates must clearly
  communicate the items-first-then-reorder ordering.
- **Scope**: frontend-only. **No backend change, no schema
  change, no new bindings, no public JSON re-introduction.**
- **Apply gating**
  (`frontend/src/components/templates/ImportTemplatePreviewModal.tsx`,
  `TemplateLibraryModal.tsx`):
  - `V2_APPLY_SUPPORTED_SECTIONS` now includes `inventoryLayout`
    and `storageLayout`. The Phase 8C.1
    `LAYOUT_ONLY_SECTIONS` short-circuit and the "no apply path
    in Phase 8D.2" tooltip are gone.
  - Library `v2HasApplyableSections` widens to enable Apply on
    layout-bearing entries (items-less layout-only templates
    included).
  - The old `library-apply-v2-layout-ignored` confirm-row testid
    is removed; layout-bearing v2 library entries now show
    `library-apply-v2-layout-reorder-only`:
    - Layout-only: "Layout mode: Reorder only — no items are
      added or removed. Layout reorders matching workspace
      items. Extras are preserved and appended; missing entries
      are skipped with warnings."
    - Items + layout: same "Reorder only" header + "Missing
      items are added first, then layout is applied."
  - The preview modal renders
    `import-preview-layout-reorder-only` for layout-only
    templates (four lines of plain-English semantics covering
    reorder-only, "does not add/remove/replace", extras
    preserved, missing skipped).
- **Session gate** (`TemplatesShellModal.tsx`):
  - The Inventory Edit Session requirement now also covers
    layout applies (the writer reorders `sess.Workspace`).
    Layout-only templates require an active session; missing
    session surfaces the same `NO_SESSION_MESSAGE` toast as items
    and `inventory.workspace`. UI cannot reach the apply binding
    without a session.
- **Explicit defaults on the wire** (`TemplatesShellModal.tsx`):
  - `injectExplicitAddMissing` is renamed to
    `injectExplicitApplyDefaults` and extended. The helper writes
    `applyOptions.items.mode = "addMissing"`,
    `applyOptions.inventoryLayout.mode = "reorderOnly"`, and
    `applyOptions.storageLayout.mode = "reorderOnly"` whenever
    the matching section is selected. Backend defaults nil
    layout mode to `reorderOnly` (Phase 8E.1) — the UI just
    makes the intent testable from the JSON payload.
  - Library routing: layout-bearing entries now go through
    `PreviewBuildTemplateFromLibrary` → JSON apply (so explicit
    modes ride the wire), mirroring the items routing from
    Phase 8D.3. Profile/stats/equipment/spells-only entries stay
    on the fast `ApplyBuildTemplateV2FromLibraryToCharacter`
    path.
- **Result modal** (`ApplyItemsResultModal`):
  - Modal aria-label and headline change to "Template apply
    result" (it now covers items, layout, and the items+layout
    combo).
  - New `items-apply-result-layout-counters` section with six
    counters:
    `items-apply-result-layout-{inv,sto}-{applied,missing,extras}`,
    plus a plain-English footnote explaining the reorder-only
    semantics. The section renders only when at least one
    counter is non-zero or a layout warning is present.
  - Five new warning groups for layout codes:
    `items-apply-result-layout-missing` (amber),
    `items-apply-result-layout-ambiguous` (amber),
    `items-apply-result-layout-sparse` (muted/info),
    `items-apply-result-layout-extras` (muted/info),
    `items-apply-result-layout-mode-unsupported` (amber).
    All five carry `data-warning-severity="info"` because layout
    warnings are reporting, not blocking.
  - Modal now opens for layout-only applies, not just items.
- **Contract test**: `src/wails-bindings.contract.test.ts` gains
  a contract test pinning the six `ApplyTemplateV2Result.layout*`
  field names so a binding rename would zero the counters loudly
  instead of silently.
- **Tests**:
  - `ImportTemplatePreviewModal.test.tsx`: two updated cases
    (items + layout copy, layout-only enabled with reorder-only
    copy) + tooltip text update.
  - `TemplateLibraryModal.test.tsx`: two updated cases (items +
    layout confirm row uses new copy; layout-only entry Apply
    enabled with reorder-only confirm row).
  - `TemplatesShellModal.test.tsx`: five new Phase 8E.2 cases
    (layout-only without session, layout-only with session +
    reorderOnly on the wire + result modal counters, items +
    layout both modes on the wire, library layout entry routes
    via JSON, result modal warning grouping severity).
- **Validation**:
  - `cd frontend && npx tsc --noEmit` — clean.
  - `cd frontend && npx vitest run src/components/templates
     src/wails-bindings.contract` — 295 / 295 green.
- **Not implemented in this phase**:
  - `append` / `replace` layout modes — schema-allowed,
    writer-rejected, UI never sends them.
  - Items modes beyond `addMissing` (`updateExisting`, `merge`,
    `replace`).
  - Manual validation — deferred to Phase 8G.
  - Public JSON re-introduction — removed in Phase 8A, still
    gone.

### Phase 8F — cumulative docs/spec sweep (shipped 2026-06-08)

- **Goal**: lock the public contract of v2 items + layout
  in spec/56 (EN + PL twins), update CHANGELOG + ROADMAP, and run
  the full automated validation matrix so Phase 8G can be a pure
  manual sweep.
- **Scope**: documentation + automated validation only. **No
  runtime code changes.**
- See §17a.2k below for the cumulative summary of what the items +
  layout apply contract guarantees as of this phase.
- **Validation**:
  - `go test ./backend/... . -count=1` — green.
  - `go test -race -run 'Test.*ApplyBuildTemplateV2' .` — green.
  - `go vet ./backend/... ./` — clean.
  - `go build ./backend/... ./` — green.
  - `cd frontend && npx tsc --noEmit` — clean.
  - `cd frontend && npx vitest run src/components/templates
     src/wails-bindings.contract` — green.

### Direct apply and whole-character templates (1.9.0, 2026-12-22)

This section is the current contract for the UI. It supersedes the Sort Order
session requirements of Phases 7a to 8E.2 and the equipment and items exclusion
of Phases 7b.1 and 7d.4b. Those paths remain in the backend for callers that do
not set `ApplyTemplateV2Options.Direct`.

What a template can carry:

- `sections.items` exports every item category, not only the eight the Sort
  Order workspace edits. Records without a portable meaning, such as unknown
  IDs, are left out. `items.allCategories` marks an export that covers whole
  containers.
- `BuildTemplateV2ExportOptions.ItemScope` picks the items: `all`, `inventory`,
  `storage` or `equipped`. `SkipKeyItems` leaves key items out. A scope exports
  only the layouts of the containers it covers, and `equipped` exports none.
- `sections.quickSlots` holds 10 Quick Items, 6 Pouch slots and 2 Wondrous
  Physick tears. A list position is a slot number, `baseItemID: 0` clears a slot
  and a missing list leaves the target's slots alone.
- `sections.chestSync` holds the auto-replenish switches as two lists, `enabled`
  and `disabled`, of full item IDs (see spec/08 §4). It is applied after the
  items, only to items the character holds or already has a switch for. The rest
  is reported once with `chest_sync_skipped`.
- `sections.world` holds the World tab (see "World section" below).
- All of these sections can share one template.

World section:

- `selection.world` takes one field per section of the tab: `map`, `graces`,
  `colosseums`, `summoningPools`, `invasionRegions`, `bosses`, `quests`,
  `gestures`, `cookbooks`, `bellBearings`, `whetblades`, `steedAttires`. `true`
  selects all of them.
- Each list holds `id` and an informational `name`. The IDs are entries of the
  lists SaveForge shows. The apply goes through its own lists and the writers of
  the World tab, so an ID it does not know is skipped and never written.
- Apply only adds. An entry the template leaves out keeps its state on the
  target. An empty list therefore does nothing.
- `mapRevealed` marks a character whose whole map is uncovered. The apply then
  does what Reveal All does. The fog of a partly explored map is not copied.
- `quests` lists completed steps by NPC, with the step number and description. A
  description that no longer matches skips the step. A step that only clears
  flags is not exported, because it also matches a character who never met the
  NPC.
- A quest step can clear flags. An NPC is skipped when one of its steps would
  undo a completed step missing from the template, or a boss kill.
- Gestures with a ban risk are left out. A pre-order copy of The Ring travels as
  the ordinary one.
- `steedAttireActive` changes Torrent's look only when the source wears an attire.
- A section that cannot be written, for example with a full inventory, is undone
  on its own. The rest of the template still applies. Every skip is reported with
  `world_skipped`.

What a direct apply does:

- It writes the whole template to the character under the slot lock as one undo
  step. An error restores the slot, and nothing is written when the preview has
  errors.
- An open Sort Order session without changes is closed, because the apply makes
  it stale. A session with unsaved changes blocks the apply.
- The older `inventory.workspace` section is read as items plus layouts
  (`templates.NormalizeToItems`). The backend accepts schema v1 as well, but the
  window still offers Apply only for schema v2.
- Unknown items, cut content and ban-risk items are skipped with a warning
  (`item_not_applied`, `item_flagged_skipped`).
- By default missing items are added and owned ones are kept. Identical weapons
  count separately, and stacks are topped up to the template's quantity. A
  quantity above the game's limit is trimmed with `item_quantity_trimmed`.
- `ReplaceItems` also removes what the template does not list. It covers only a
  container whose layout is in the template. Key items, flasks, reusable, quest
  and multiplayer tools always stay, and so do records SaveForge does not know.
  Without `items.allCategories` only the categories present in the template are
  cleared, because older exports left the others out.
- Of several identical copies a replace keeps the equipped one. A slot whose item
  is removed is emptied and reported with `equipped_item_removed`. A Spirit Ash
  that changes its level returns to its Quick Item or Pouch slot, and a memorised
  spell stays unless the template carries spells.
- Equipment is matched to the exact variant first. A talisman already worn in a
  slot the template leaves out moves to the slot the template names.
- A layout sets the acquisition order (`core.OrderRecords`). Physical rows do
  not move, because the game's equipment links point at them.
- Memory Stones and Talisman Pouches follow the profile fields and are not added
  as items. Equipped talismans and spells beyond the target's slots are skipped
  with a warning.
- Attributes without a level in the template also set the level that matches
  them.

Tested offline in Elden Ring 1.17.2 on PC: a whole character (1478 records), an
equipped build and a storage-only template were applied to two low-level
characters and loaded. The order, equipment, spells, quick slots and storage
matched the template, and the save the game wrote for the whole-character
target held the same records in the same order. Applying to PS4 saves is covered
by local tests with real save copies, not on a console.

---

## 17a. Validation status

### 17a.1. Manual validation log

| Field | Value |
|---|---|
| Validation date | 2026-05-31 |
| Branch under test | `feature/templating-system` |
| Outcome | ✅ Pass — user confirmed the full create / preview / save / export / re-import flow works end-to-end on a real save. |

| Field | Value |
|---|---|
| Validation date | 2026-05-31 |
| Branch under test | `feature/templates-v2-apply-profile-stats` |
| Outcome | ✅ Pass — Phase 5 v2 Apply for profile/stats from the library manually validated end-to-end (`ApplyBuildTemplateV2FromLibraryToCharacter`, `mode: "append"`). |

| Field | Value |
|---|---|
| Validation date | 2026-05-31 |
| Branch under test | `feature/templates-v2-direct-yaml-apply` |
| Outcome | ✅ Pass — Phase 5D.2 direct imported-YAML Apply for profile/stats manually validated end-to-end (`ApplyBuildTemplateV2ToCharacterJSON` on the canonical JSON produced by `PreviewBuildTemplateImportYAMLFromFile`, `mode: "append"`); no second file dialog, no TOCTOU re-read between preview and apply; v1 imports kept the legacy Save-to-Library-only behaviour; v2 imports with unsupported sections kept Apply disabled. |

| Field | Value |
|---|---|
| Validation date | 2026-05-31 |
| Branch under test | `feature/templates-v2-apply-overrides` |
| Outcome | ✅ Pass — Phase 6 apply-time overrides for profile/stats manually validated end-to-end on both surfaces (direct YAML import preview + library "Apply with overrides…"). Edited values landed on the selected character; unrelated fields untouched; the fast library Apply path (`ApplyBuildTemplateV2FromLibraryToCharacter`) remained unchanged; v1 imports never exposed the overrides button; v2 imports with unsupported sections kept both v2 buttons disabled with the supported-scope tooltip; cancelling the overrides modal discarded edits with no save mutation; `Save to Library` continued to persist the original canonical JSON, ignoring the in-modal edits. |

| Field | Value |
|---|---|
| Validation date | 2026-05-31 |
| Branch under test | `feature/templates-v2-url-import` |
| Outcome | ✅ Pass — Phase 9 URL import manually validated end-to-end against a public `https://` endpoint serving a v2 YAML. The URL preview surfaced in the same `ImportTemplatePreviewModal` as a file import; Save to Library persisted the URL payload as a library entry whose canonical JSON matches what the preview displayed (no `sourceURL` metadata added); Apply to character wrote the selected fields through Phase 5D.2's `ApplyBuildTemplateV2ToCharacterJSON`; Apply with overrides routed the edited canonical JSON through the same endpoint. SSRF guards rejected, in turn, an `http://` URL (`url_disallowed_scheme`), a literal `127.0.0.1` (`url_forbidden_ip`), a literal `169.254.169.254` (`url_forbidden_ip`), an empty URL (`url_empty`), and a whitespace-only URL (`url_empty` after trim) — each with the correct `IssueCode*` tag visible inline in the URL modal without losing the user's input. |

| Field | Value |
|---|---|
| Validation date | 2026-05-31 |
| Branch under test | `feature/templates-v1-weapon-level-override` |
| Outcome | ✅ Pass — Phase 6b weapon level override for the v1 `inventory.workspace` Apply path manually validated end-to-end on a real save. Applied a v1 template with mixed standard + somber + unupgradeable weapons under each control combination (override disabled / `StandardLevel` only / `SomberLevel` only / both / `StandardLevel = 26` clamped to `+25` with `weapon_level_clamped` / `SomberLevel = 11` clamped to `+10` with `weapon_level_clamped` / unupgradeable arm with `weapon_unupgradeable`). The override mutated the workspace only through `editor.UpdateWeapon`; the user still committed by `Save changes`; the Phase 5 / 5D.2 / 6 v2 Apply paths and the Phase 9 URL import path were unaffected; the v2 `inventory.workspace` scope guard in `app_templates_v2_apply.go` continued to refuse v2 inventory.workspace Apply; `TemplatesShellModal`, `ApplyOverridesPanel`, `ImportTemplatePreviewModal`, and `TemplateLibraryModal` were unchanged on every surface. |

| Field | Value |
|---|---|
| Validation date | 2026-05-31 |
| Branch under test | `feature/templates-v2-inventory-workspace-apply` (HEAD `3e448f0`) |
| Outcome | ✅ Pass — Phase 7a v2 `inventory.workspace` apply through the active Inventory Edit Session manually validated end-to-end on a real save. Applying a v2 template with `inventory.workspace` selected without an open Sort Order workspace surfaced the "Open the Sort Order workspace before applying inventory templates." toast and did **not** call the binding; opening the workspace and reapplying landed the items in the workspace grid; `Save changes` committed them to `slot.Data`; reloading the save showed the items with correct acquisition indices and no integrity warnings. A mixed profile + stats + inventory.workspace v2 template applied atomically — profile/stats fields and inventory items landed in a single user action; the dual slot+workspace snapshot rollback was exercised by deliberately introducing a stats validation failure after inventory items had been written — both the slot and the workspace reverted, and no items leaked. Both URL import and library Apply reused the same canonical JSON path. v2 templates carrying unsupported sections outside `{profile, stats, inventory.workspace}` kept both v2 buttons disabled with the supported-scope tooltip. Phase 5 / 5D.2 / 6 v2 profile/stats-only paths, Phase 6b weapon level override on the v1 SortOrderTab path, and the Phase 9 URL import path were all unaffected. `App.tsx`, `SortOrderTab.tsx`, and `ApplyOverridesPanel.tsx` were untouched. |

| Field | Value |
|---|---|
| Validation date | 2026-05-31 |
| Branch under test | `feature/templates-v2-weapon-override` (HEAD `8fccd72`) |
| Outcome | ✅ Pass — Phase 7a.2 apply-time weapon level override on the v2 `inventory.workspace` apply path manually validated end-to-end on a real save. Fast Apply without overrides kept weapon upgrade levels as declared in the template (the v2 path carried `weaponLevelOverride = undefined`). `Apply with overrides…` with `Standard = 25` set every standard weapon to +25 (and clamped over-cap requests with `weapon_level_clamped`) while leaving somber weapons at their template-side levels; `Somber = 10` mirrored the symmetric case for somber/special weapons; both levels set simultaneously applied per-class independently; enabling the panel with both inputs empty disabled Apply with the inline `apply-overrides-weapon-error` element; `Standard = 26` / `Somber = 11` / negative values disabled Apply with the range-specific error message. Closing the Sort Order workspace before applying surfaced the Phase 7a no-session toast ("Open the Sort Order workspace before applying inventory templates.") — the override never reached the backend regardless of the panel state. A mixed profile + stats + inventory.workspace v2 template with override applied atomically — profile/stats fields, inventory items, and the weapon levels all landed in a single user action; deliberately introducing a stats validation failure after inventory items had been written exercised the Phase 7a dual snapshot rollback again, and no override-mutated items leaked. A profile/stats-only template with a structurally valid override applied without rendering the weapon panel and without override warnings (silent ignore). URL import and library `Apply with overrides…` reused the same canonical JSON path and the same `weaponLevelOverride` field of `ApplyTemplateV2Options`. The v1 `SortOrderTab.tsx` Phase 6b dropdown continued to work byte-for-byte unchanged — its `weapon-override-*` testids did not collide with the new `apply-overrides-weapon-*` testids on the v2 surface. `App.tsx` and `SortOrderTab.tsx` were untouched; `WeaponLevelOverridePanel.tsx` is new; `ApplyOverridesPanel.tsx` and `TemplatesShellModal.tsx` carry the conditional-render + extended `onConfirm` plumbing. |

| Field | Value |
|---|---|
| Validation date | 2026-05-31 |
| Branch under test | `feature/templates-v2-equipment-writer-foundation` (HEAD `8fccd72` impl + `aefe848` docs) |
| Outcome | ✅ Pass — Phase 7b.0 equipment writer foundation manually validated through the 24-case `backend/core/equipment_writer_test.go` synthetic-`SaveSlot` suite (PC + PS4 round-trip on real fixtures deliberately deferred to Phase 7b.1 where the apply path exercises the writer end-to-end). All 14 supported slots covered for encoding correctness, class-gate enforcement, GaMap presence requirement, explicit clear, sentinel guard, atomicity, targeted hash 7 / 8 recompute, and an end-to-end weapon swap + clear sequence. No App method, no Wails binding, no frontend — nothing to manually click in the GUI in this phase. Full backend `go test . ./backend/... ./tests/...` PASS; `go vet` clean; `make build` PASS with `frontend/wailsjs/**` byte-identical. |

| Field | Value |
|---|---|
| Validation date | 2026-06-01 |
| Branch under test | `feature/templates-v2-talisman-apply` (HEAD `b9088a7`) |
| Outcome | ✅ Pass — Phase 7c v2 talisman apply through `sections.equipment.talisman1..5` end-to-end manually validated on a real save. *(Historical Phase 7c record: the Talisman5 `baseItemID = 0` clear noted below was later superseded by Phase 7d.4b / `c3c1780e` — Talisman5 has no native write contract and Apply now skips both equip and clear with `equipment_slot_invalid`.)* Exporting an equipment-only template from a character with active talismans produced YAML containing `sections.equipment.talisman1..N` (depending on equipped count) with `baseItemID` + optional `name` only — no `upgrade` / `infusionName` / `aowItemID` for talisman refs, no separate `sections.equippedTalismans` section. Importing the same template into the preview modal listed the talisman keys in the existing `import-preview-equipment-slots` row; Apply stayed enabled for the equipment-only talisman template without an active Inventory Edit Session. Fast library Apply re-equipped the listed talismans; saving and reloading the save through the editor showed the talismans intact; an in-game load on a real PC save confirmed the character spawned with the correct talisman loadout, talisman effects (stat boosts, damage modifiers) were active, and a Save & Quit + reload round-trip preserved the talismans. Pouch gating with `TalismanSlots = 0` (only 1 active slot) applied to a 4-talisman template equipped slot 1 successfully and emitted `talisman_slot_pouch_insufficient` warnings for slots 2 / 3 / 4 with slots 18 / 19 / 20 left untouched — no hard error, the apply still committed. A mixed template setting `profile.talismanSlots = 3` and `equipment.talisman4` on a character with `TalismanSlots = 0` lifted the pouch to 4 active slots during profile apply and successfully equipped talisman4 in the same apply (covered by `computeActiveTalismanSlots`). A template with `talisman5` and `baseItemID > 0` surfaced `talisman_slot_pouch_insufficient` warn + skip every time, regardless of pouch state; the same template with `talisman5: {baseItemID: 0}` cleared the slot without a warning. A template referencing a talisman missing from inventory emitted `equipment_item_not_in_inventory` warning + skip — no auto-add and no storage resolution. A template carrying both `sections.equipment.talisman1` and `sections.inventory.workspace` surfaced the `equipment_inventory_combo_unsupported` error at preview time — Apply stayed disabled, zero side effects landed on the slot or any open workspace. Regression sweep verified: weapons / ammo / armor apply (Phase 7b.1) unchanged on the same `sections.equipment` surface; v2 profile/stats Apply (Phase 5 / 5D.2) unchanged; v2 inventory.workspace Apply still requires an active session (Phase 7a); v2 weapon level override on the inventory.workspace path still renders `WeaponLevelOverridePanel` inside `ApplyOverridesModal` (Phase 7a.2); URL import still flows through the same preview / Apply path including for templates carrying talismans (Phase 9); v1 `SortOrderTab.tsx` Phase 6b dropdown unchanged byte-for-byte; v2 profile / stats overrides still work (Phase 6). `App.tsx` and `SortOrderTab.tsx` were untouched; `ImportTemplatePreviewModal.tsx`, `TemplateLibraryModal.tsx`, `TemplatesShellModal.tsx`, `ApplyOverridesPanel.tsx`, and `WeaponLevelOverridePanel.tsx` carry no talisman-specific source-code change. |

| Field | Value |
|---|---|
| Validation date | 2026-06-09 |
| Branch under test | `feature/templates-v2-spell-writer-foundation` (HEAD `4d1df246`) |
| Outcome | ✅ Pass — Phase 8G items + layout manual validation gate reported as passed by the user (`manual OK`). User-reported coverage: items addMissing direct apply, Apply with overrides… weapon level override on items, `inventoryLayout` reorderOnly, `storageLayout` reorderOnly, items + layout combined (items first, then layout), no active session guard on layout-bearing applies, persistence sanity — without `Save changes` the workspace mutations do not reach the save file; after `Save changes` the workspace state persists through an app restart + save reload. No fail case reported. No runtime adjustment requested. No backend / frontend / test / Wails-binding change in this validation pass — the milestone code shipped in Phases 8B → 8E.2; Phase 8G is purely the validation gate that closes the items + layout milestone. The branch is ready for the final merge to `main` once the usual merge safeguards (PR review / clean rebase / final automated sweep) are agreed. |

| Field | Value |
|---|---|
| Validation date | 2026-06-01 |
| Branch under test | `feature/templates-v2-equipment-apply` (HEAD `42ff906`) |
| Outcome | ✅ Pass — Phase 7b.1 v2 `sections.equipment` end-to-end manually validated on a real save. Exported an equipment-only template from a character with weapons equipped on RH1 / LH1 and armor on all four armor slots — the resulting YAML carried `sections.equipment` with the canonical 14-slot field names and no talisman / GreatRune / slot 11 / slot 16 / spells / pouch leak. Importing the same template into the preview modal rendered the new `import-preview-equipment-slots` row listing `weaponRightHand1, weaponLeftHand1, armorHead, armorChest, armorArms, armorLegs`; Apply stayed enabled for the equipment-only template without an active Inventory Edit Session. Fast library Apply re-equipped the listed items; `Save changes` was not needed; saving and reloading the save through the editor showed the equipment intact; an in-game load on a real PC save subsequently confirmed the character spawned with the correct equipment loadout, stats / attack rating / poise matched the equipped items, and a Save & Quit + reload round-trip preserved the equipment. A template referencing an item missing from inventory (still in the DB, just removed from the character) emitted `equipment_item_not_in_inventory` warnings in the preview report and skipped the slot at apply time — no auto-add and no mutation of the affected slot. A template with `BaseItemID: 0` for `weaponLeftHand1` cleared the slot to empty (writing `0xFFFFFFFF` underneath) while leaving the other slots untouched. A template carrying two identical weapons in inventory (same baseItemID, same upgrade level) resolved to the first match and emitted the `equipment_item_ambiguous` warning. A template carrying both `sections.equipment` and `sections.inventory.workspace` surfaced the `equipment_inventory_combo_unsupported` error at preview time — Apply stayed disabled, the shell did not call the binding, and zero side effects landed on the slot or any open workspace. Regression sweep verified: v2 profile/stats Apply (Phase 5 / 5D.2) unchanged; v2 inventory.workspace Apply still requires an active session and continues to use `Save changes` as the only commit point for inventory (Phase 7a); v2 weapon level override on the inventory.workspace path still renders the `WeaponLevelOverridePanel` inside `ApplyOverridesModal` and applies correctly (Phase 7a.2); URL import still flows through the same preview / Apply path including for equipment-only templates (Phase 9); v1 `SortOrderTab.tsx` Phase 6b dropdown unchanged byte-for-byte. `App.tsx` and `SortOrderTab.tsx` were untouched; `ApplyOverridesPanel.tsx` and `WeaponLevelOverridePanel.tsx` carry no equipment-specific controls. |

### 17a.2. Flow exercised

The following user-facing flow was driven manually and confirmed working:

1. Open the global `Templates` sidebar entry → `Create from Character…`.
2. Pick the source character; the modal opens with profile / stats sections collapsed by default.
3. Per-section enable + per-field toggle: enable `profile`, pick a subset of profile fields (e.g. `name`, `level`, `class`); enable `stats`, pick a subset of the 8 stat fields. Canonical selection key for the class field is `class` — `className` is not a valid selection key.
4. `Preview schema v2` renders the v2 metadata (schema key, version, selection summary) and the resolved per-field values from the source character.
5. `Save to Library` writes the v2 document into the local library (JSON on disk per §10.1) with a `v2` badge and a selected-sections summary in the library list.
6. `Export YAML from library` produces a `.yaml` file containing the same v2 payload.
7. `Import` the exported `.yaml` back through the Templates shell; preview shows the same v2 metadata and selected sections.
8. `Apply` for a v2 library entry is enabled **only** when its `selectedSections ⊆ { profile, stats }`. Clicking Apply runs an inline confirm in the library row, then `TemplatesShellModal` calls `ApplyBuildTemplateV2FromLibraryToCharacter(charIdx, libraryEntryID, { mode: "append" })`. On success, `App.tsx` bumps `inventoryVersion` + `saveLoadKey` and triggers `refreshSlots` + `refreshUndoDepth`. v2 entries carrying any other section keep the Apply button disabled; the existing Phase 3B.0 guard in `app_templates.go` still refuses v1 Apply for any v2 document.

### 17a.2a. Phase 5 flow exercised

1. Open the global `Templates` sidebar entry → library.
2. Select a v2 library entry whose `selectedSections ⊆ { profile, stats }`. The Apply button is enabled; v2 entries carrying any other section keep it disabled, and v1 entries still use the unchanged v1 Apply path.
3. Click Apply → inline confirm appears inside the library row.
4. Confirm → `TemplatesShellModal` invokes `ApplyBuildTemplateV2FromLibraryToCharacter` with the active `charIdx` and `mode: "append"`.
5. Backend runs the Phase 5 apply layer under `slotMu[charIdx]` (snapshot + rollback on error), skipping `profile.class` and surfacing it in `ApplyTemplateV2Result.Skipped`.
6. `App.tsx` refreshes `inventoryVersion`, `saveLoadKey`, slots, and undo depth so the visible character / save state updates without a reload.

### 17a.2b. Phase 5D.2 direct imported-YAML flow exercised

1. Open the global `Templates` sidebar entry → `Import YAML from File…`.
2. Pick a v2 `.yaml` template whose `selectedSections ⊆ { profile, stats }`. The shell calls `PreviewBuildTemplateImportYAMLFromFile`, which returns the parsed report **and** a canonical JSON serialisation of the same payload.
3. The `ImportTemplatePreviewModal` opens with the v2 metadata, the report panel, the existing `Save to Library` button, and — only for v2 imports — a new `Apply to character` button (testid `import-preview-apply-v2`).
4. The new button is enabled only when the report is OK, a save is loaded, a character is selected, the selection is non-empty, and every selected section is in the module-level `V2_APPLY_SUPPORTED_SECTIONS = ['profile', 'stats']`. v1 imports omit the `onApplyV2` prop, so the button is not rendered at all.
5. Click Apply → `TemplatesShellModal.handleApplyV2FromImportedPreview` calls `ApplyBuildTemplateV2ToCharacterJSON(charIndex, importedPreview.canonicalJSON, { mode: "append" })`. The bytes that get applied are byte-for-byte the canonical JSON the user previewed — there is no second file dialog and no re-read of the YAML on disk.
6. On `result.applied === true`, the preview closes, a success toast names the YAML path and the slot label, `onCharacterTemplateApplied(charIndex)` fires (so `App.tsx` runs its existing post-Phase-5D.1 refresh dance — `inventoryVersion`, `saveLoadKey`, slots, undo), and an info toast announces the `profile.class` skip if `class` appeared in `result.skippedFields`.
7. On `result.applied === false` or a thrown binding error, an error toast is raised and the preview stays open so the user can retry or close it manually.
8. The existing `Save to Library` action is untouched; clicking it on the same preview saves the imported template into the library as before, and the Phase 5D.1 library Apply path remains the source of truth for entries already stored locally.

### 17a.2c. Phase 6 apply-time overrides flow exercised

1. Open the global `Templates` sidebar entry.
2. **Direct YAML path** — click `Import YAML from File…`, pick a v2 `.yaml` whose `selectedSections ⊆ { profile, stats }`. The preview shell calls `PreviewBuildTemplateImportYAMLFromFile`, which returns the same canonical JSON Phase 5D.2 already consumes. The preview modal renders the v2 metadata, the existing `Save to Library` button, the existing `Apply to character` button (Phase 5D.2), and the new `Apply with overrides…` button (Phase 6, testid `import-preview-apply-v2-overrides`).
3. Click `Apply with overrides…` → `TemplatesShellModal` records an `OverridesSource` of kind `'import'` (carrying the YAML path label) and opens `ApplyOverridesModal` with the preview's canonical JSON.
4. `ApplyOverridesPanel` parses the JSON, renders editable rows for the eight overridable profile fields and the eight stats, renders `profile.class` as read-only with the "Skipped on apply (Phase 5)" hint when present, and ignores any other section. Range-validates every keystroke; emits a mutated canonical JSON whenever the draft changes.
5. Edit values (e.g. raise `profile.level` from 50 to 55, raise `stats.vigor` from 25 to 30, raise `profile.scadutreeBlessing` from 0 to 5). Toggle a previously-unselected field on by clicking its checkbox before typing.
6. Click `Apply to character` in the overrides modal → `TemplatesShellModal.handleConfirmOverrides` posts the mutated JSON through `ApplyBuildTemplateV2ToCharacterJSON(charIdx, mutatedCanonicalJSON, { mode: "append" })`. The library `…FromLibraryToCharacter` endpoint is not called from this surface.
7. On `result.applied === true`, both modals close, a success toast names the source label and the slot, `onCharacterTemplateApplied(charIndex)` fires (so `App.tsx` runs its existing post-Phase-5D.1 refresh dance), and an info toast announces the `profile.class` skip when the template carried `class`.
8. On `result.applied === false` or a thrown binding error, the overrides modal stays open and an error toast is raised so the user can fix the values and retry.
9. **Library path** — click `Apply with overrides…` (testid `library-apply-overrides`) on a v2 library row whose `selectedSections ⊆ { profile, stats }`. `TemplatesShellModal.handleOpenOverridesFromLibrary` calls `PreviewBuildTemplateFromLibrary(entry.id)` to obtain the canonical JSON and the report, then opens the same `ApplyOverridesModal` with an `OverridesSource` of kind `'library'` (carrying the entry label). Steps 4–8 above apply identically.
10. The existing fast library Apply through `ApplyBuildTemplateV2FromLibraryToCharacter` remains the click target of the original `Apply` button on the same row, with its inline confirm row untouched.
11. v1 imports and v1 library entries never render the overrides button. v2 imports / entries carrying any unsupported section keep both v2 buttons disabled with the existing "profile / stats only in this phase" tooltip.

### 17a.2d. Phase 9 URL import flow exercised

1. Open the global `Templates` sidebar entry → `Import from URL…` (testid `templates-shell-import-url`).
2. Paste a public `https://` URL serving a v2 YAML and click `Preview` (or press Enter). `TemplatesShellModal.onURLImportPreview(rawURL)` calls `PreviewBuildTemplateImportYAMLFromURL(rawURL)`, which trims whitespace, delegates to `templates.FetchYAMLFromURL`, and on success hands the bytes to the same `previewYAMLPayload` the file-import path uses.
3. On `report.ok = true` the URL modal closes, the shell sets `importedPreview = { report, canonicalJSON: bundle.json, path: bundle.path ?? rawURL }`, and the existing `ImportTemplatePreviewModal` opens with the URL as the source label. The modal renders identically to a file-imported v2 preview — same v2 metadata, same `Save to Library`, same `Apply to character` (Phase 5D.2), same `Apply with overrides…` (Phase 6).
4. On `report.ok = false` the URL modal stays open with the inline `import-url-error` element rendering the backend's `IssueCode*` message (e.g. `url_forbidden_ip: 127.0.0.1 is not allowed.`), the input value is preserved so the user can edit and retry, and no preview modal is opened.
5. `Save to Library` on a URL-imported preview reuses the existing file-import path: the persisted library entry is byte-for-byte the same canonical JSON the preview displayed; no `sourceURL` metadata is recorded in the library in this phase.
6. `Apply to character` on a URL-imported preview reuses Phase 5D.2's `ApplyBuildTemplateV2ToCharacterJSON(charIdx, canonicalJSON, { mode: "append" })`; no second fetch, no second URL hit, no TOCTOU re-read.
7. `Apply with overrides…` on a URL-imported preview reuses Phase 6's `ApplyOverridesModal` end-to-end; the mutated canonical JSON is posted through the same Phase 5D.2 endpoint.
8. v1 URL imports omit the `onApplyV2` / `onApplyV2WithOverrides` props at the modal level, so neither v2 button is rendered. v2 URL imports carrying any unsupported section keep both v2 buttons disabled with the existing "profile / stats only in this phase" tooltip.
9. SSRF guards run before any preview opens: `http://` schemes, `data:` schemes, literal loopback IPs, literal cloud-metadata IPs, DNS-resolved private IPs, oversized bodies, disallowed Content-Types, timeouts, TLS errors, and redirects to forbidden destinations are all rejected with a precise `IssueCodeURL*` tag and surfaced inline. The fetch alone never modifies the library or the save.

### 17a.2e. Phase 6b weapon level override flow exercised

1. Open the Sort Order tab; load a save and select a slot; open the Templates dropdown (the existing `Apply Template ▾` action — `TemplatesShellModal`, `ApplyOverridesPanel`, `ImportTemplatePreviewModal`, and `TemplateLibraryModal` are untouched on this surface in Phase 6b).
2. The new `weapon-override-panel` (testid) sits inline inside the Templates dropdown. The master `weapon-override-enabled` checkbox is unchecked by default; both `weapon-override-standard` (range `0..25`) and `weapon-override-somber` (range `0..10`) inputs are hidden. With the master off, an Apply behaves byte-for-byte like the pre-Phase-6b path — `WeaponLevelOverride = undefined` reaches the backend.
3. Toggling the master on reveals both number inputs. Both empty + master on surfaces the inline `weapon-override-error` element and disables Apply (matches `validateWeaponLevelOverride` rejecting `Enabled = true` with both pointers nil).
4. Filling only `weapon-override-standard` with `+25` and clicking `Apply` builds `{ enabled: true, standardLevel: 25 }`. The shell calls the v1 inventory.workspace Apply backend, which runs `applyTemplateItemsToWorkspace`; per added weapon, `editor.AddItem` populates `editor.EditableItem.MaxUpgrade` from `db.GetItemDataFuzzy`. After each template-side `editor.UpdateWeapon` patch (Upgrade / Infusion / AoW from the template), `applyWeaponLevelOverride` runs: standard weapons (`MaxUpgrade == 25`) re-receive `editor.UpdateWeapon{Upgrade: &25}`; somber weapons (`MaxUpgrade == 10`) keep their template-side level; unupgradeable entries (`MaxUpgrade == 0`) are silently skipped because `SomberLevel` is nil. No warnings on this case.
5. Filling only `weapon-override-somber` with `+10` and clicking `Apply` builds `{ enabled: true, somberLevel: 10 }`. Somber weapons land at `+10`; standard weapons keep their template-side level; unupgradeable entries are silently skipped.
6. Filling both at the max for their class — `25` standard + `10` somber — applies each class independently in the same apply.
7. Requesting `+26` standard or `+11` somber: the helper computes `clamped := editor.ClampUpgrade(req, MaxUpgrade)` (`+25` and `+10`), re-applies via `editor.UpdateWeapon{Upgrade: &clamped}`, and appends `templates.IssueCodeWeaponLevelClamped` ("weapon_level_clamped") to `report.Warnings`. The frontend toast filter surfaces the override-warning hint without blocking the apply.
8. Adding an unupgradeable weapon (`MaxUpgrade == 0`, e.g. Unarmed) emits `templates.IssueCodeWeaponUnupgradeable` ("weapon_unupgradeable") to `report.Warnings` and skips the override for that entry. The template-side state is preserved.
9. The override path never adds, removes, or relocates items; it never touches `Infusion` or `AoW`; the mutation stays entirely inside the active `InventoryWorkspaceSnapshot`. `SaveInventoryWorkspaceChanges` remains the only commit point. The user still clicks `Save changes` to persist to `slot.Data`.
10. The Phase 5 / 5D.2 / 6 v2 Apply paths and the Phase 9 URL import path do not expose the override panel (their UI surface is `TemplatesShellModal`, not `SortOrderTab.tsx`); their behaviour is byte-for-byte unchanged. The v2 `inventory.workspace` scope guard in `app_templates_v2_apply.go` continues to refuse v2 inventory.workspace Apply.

### 17a.2f. Phase 7a v2 inventory.workspace apply flow exercised

1. Open the Sort Order tab on the target character so an `InventoryEditSession` is acquired and its `sessionID` is registered in `editSessionByChar[charIdx]`. Without this step, every v2 Apply for a template carrying `inventory.workspace` will be refused upstream with the new "Open the Sort Order workspace before applying inventory templates." toast.
2. Open the global `Templates` sidebar entry. Pick one of three surfaces — Library, `Import YAML from File…`, or `Import from URL…`.
3. For any v2 template whose `selectedSections` includes `'inventory.workspace'`, `TemplatesShellModal` calls `GetActiveInventoryEditSessionForCharacter(charIndex)` before the apply binding. The endpoint reads `editSessionsMu` and returns `{ active: true, sessionID }` for the active session, `{ active: false }` for invalid `charIdx` or no active session — it never errors.
4. No active session → red toast surfaces `NO_SESSION_MESSAGE` ("Open the Sort Order workspace before applying inventory templates.") and the binding is **not** called. No backend mutation. The library row / preview button stays clickable so the user can retry after opening the workspace.
5. Active session → the shell forwards `{ mode: "append", sessionID }` to `ApplyBuildTemplateV2ToCharacterJSON(charIdx, canonicalJSON, opts)` for the direct YAML / URL / overrides surfaces, or to `ApplyBuildTemplateV2FromLibraryToCharacter(charIdx, entry.id, opts)` for the library Apply surface (the library path uses the same `ApplyTemplateV2Options` struct).
6. Backend classifies the parsed payload into `hasProfile`, `hasStats`, `hasInventory`. With `hasInventory == true` it calls `acquireSession(opts.SessionID)`; an empty `SessionID` → `IssueCodeInventorySessionRequired`; an unknown session id or a session bound to a different character → `IssueCodeInventorySessionInvalid` (and the session is unlocked on the wrong-character branch before returning). On success, `defer sess.Unlock()` keeps the session held for the duration of the apply.
7. The apply runs capacity preflight on the **existing** `sess.Workspace` before any mutation. On preflight error the apply returns with `Applied = false` and the workspace stays unchanged.
8. Slot + workspace snapshots are taken: `slotBackup := core.SnapshotSlot(slot)` and `workspaceBackup := deepCopySnapshot(sess.Workspace)`. From this point every error exit calls `rollbackBoth()` so a partial mixed apply cannot leak.
9. Inventory items are applied via `applyTemplateItemsToWorkspace(&sess.Workspace, sec.InventoryItems, editor.ContainerInventory, nil)`; storage items via the storage equivalent with the same `nil` override pin. The `nil` is intentional and documents that Phase 6b weapon level override is **not** wired into the v2 path in this phase — Phase 6b stays a v1 `SortOrderTab.tsx` dropdown feature.
10. When inventory items land, `sess.Workspace.Dirty = true` and the snapshot is revalidated. The sentinel `"inventory.workspace"` is appended to `result.Applied` so downstream consumers can detect the section participated in the apply. `result.InventoryItemsApplied` and `result.StorageItemsApplied` carry the per-container counts; `result.Workspace` carries the post-apply snapshot for UI refresh.
11. Profile / stats writes run **after** the inventory branch under the same `slotMu[charIdx]` window, reusing the Phase 5 path (`vm.ApplyVMToParsedSlot` + `slot.SyncPlayerToData`) byte-for-byte. If they fail after inventory items have already landed in `sess.Workspace`, `rollbackBoth()` restores both — atomicity preserved.
12. v2 templates whose `selectedSections` is `{profile, stats}` only continue to apply with `sessionID = ''` exactly as before Phase 7a; `acquireSession` is **not** called on that path, and the existing Phase 5 edit-session conflict guard (refusing apply when a session is held for another open edit) is preserved unchanged.
13. The user still commits the workspace to `slot.Data` through the existing `Save changes` button on `SortOrderTab.tsx` — `SaveInventoryWorkspaceChanges` remains the only commit point. The v2 inventory apply itself never writes to `slot.Data`.

### 17a.2g. Phase 7a.2 v2 weapon level override flow exercised

1. Open the Sort Order tab on the target character so an `InventoryEditSession` is acquired and the Phase 7a session-gating contract is satisfied. Without an active session every v2 Apply for a template carrying `inventory.workspace` is still refused upstream — the Phase 7a.2 override never reaches the backend in that case.
2. Open the global `Templates` sidebar entry. Pick one of three surfaces — Library, `Import YAML from File…`, or `Import from URL…` — and select a v2 template whose `selectedSections` includes `'inventory.workspace'` (with or without `profile` / `stats`).
3. Click `Apply with overrides…` (testid `library-apply-overrides`, `import-preview-apply-v2-overrides`, or the URL-equivalent). `TemplatesShellModal` opens `ApplyOverridesModal` with the preview's canonical JSON exactly as Phase 6 / Phase 7a already did.
4. The modal now parses `selection['inventory.workspace']` from the canonical JSON. When present (boolean `true` or an object with `all: true` / non-empty fields), the modal renders the new `WeaponLevelOverridePanel` (testid `apply-overrides-weapon-panel`) under the existing profile/stats grid. Profile/stats-only templates leave the panel unrendered; inventory-only templates may use the modal exclusively for weapon level override (the profile/stats grid renders empty headings, no fields).
5. The weapon panel is disabled by default with both inputs hidden. Toggling `apply-overrides-weapon-enabled` reveals `apply-overrides-weapon-standard` (range `0..25`) and `apply-overrides-weapon-somber` (range `0..10`) plus the inline `apply-overrides-weapon-error` element (rendered only while the panel is in an invalid state). Both inputs are empty on first reveal — the user must explicitly type at least one level to make the override actionable.
6. The panel emits its state through `onChange(override, hasInvalid)`. `override` is `{ enabled: true, standardLevel?: number, somberLevel?: number } | undefined` — a disabled master toggle, or an enabled master with no inputs typed, emits `undefined`; an enabled master with one or both inputs filled with in-range values emits the structurally valid payload. `hasInvalid` is `true` when the master is enabled and (a) both inputs are empty, (b) `standardLevel` is `< 0` / `> 25`, or (c) `somberLevel` is `< 0` / `> 10`.
7. `ApplyOverridesModal` blocks Apply (`canApply = false`) whenever either the profile/stats panel or the weapon panel reports invalid input. The status pill flips between three messages: `"Ready to apply."`, `"N field(s) need attention."` (profile/stats invalid), and `"Fix weapon level override to apply."` (weapon panel invalid).
8. Clicking Apply calls `onConfirm(mutatedJSON, weaponOverride)` with the panel's current emission. `TemplatesShellModal.handleConfirmOverrides` parses the mutated JSON, runs the Phase 7a session check (`canonicalJSONNeedsSession` + `fetchActiveSessionID`), and posts through `ApplyBuildTemplateV2ToCharacterJSON(charIdx, mutatedJSON, main.ApplyTemplateV2Options.createFrom({ mode: "append", sessionID, weaponLevelOverride }))`. The fast library Apply path (`ApplyBuildTemplateV2FromLibraryToCharacter`) is **not** invoked from this surface and never carries the override.
9. Backend validates the override **before** `acquireSession` via `validateWeaponLevelOverride(opts.WeaponLevelOverride)`. A structurally broken override → `Applied = false`, `Preview.Errors = [{ code: structure_invalid, … }]`, zero side effects. A structurally valid override on a profile/stats-only template (`hasInventory == false`) is silently ignored — the override loop has no items to operate on. For `hasInventory == true`, the two `applyTemplateItemsToWorkspace(&sess.Workspace, …, opts.WeaponLevelOverride)` calls thread the override into the existing helper; `applyWeaponLevelOverride` runs after each template-side weapon patch and emits `weapon_level_clamped` / `weapon_unupgradeable` warnings into `report.Warnings` via the existing `invWarn` / `stoWarn` aggregation. Warnings never roll back.
10. On `Applied = true`, both modals close, a success toast names the source label and the slot, `onCharacterTemplateApplied(charIndex)` fires (so `App.tsx` runs its existing post-Phase-5D.1 refresh dance), and an info toast announces the `profile.class` skip when the template carried `class`. The user still commits the workspace to `slot.Data` through the existing `Save changes` button on `SortOrderTab.tsx` — `SaveInventoryWorkspaceChanges` remains the only commit point. The v2 inventory apply itself never writes to `slot.Data` from the override path.
11. The v1 `SortOrderTab.tsx` Phase 6b dropdown is byte-for-byte unchanged. Its `weapon-override-*` testids do not collide with the v2-surface `apply-overrides-weapon-*` testids on `ApplyOverridesModal`, so v1 dropdown tests and v2 modal tests can coexist in the same Vitest run without interference. The v1 apply path (`ApplyBuildTemplateToWorkspaceJSON` with `ApplyTemplateOptions.WeaponLevelOverride`) is untouched.

### 17a.2h. Phase 7b.1 v2 equipment apply flow exercised

1. Open the global `Templates` sidebar entry → `Create from Character…`. Pick the source character and enable the new `equipment` section (boolean shortcut or per-field for the 14 allowed slot keys: weapons LH/RH 1/2/3, arrows1/2, bolts1/2, armor head/chest/arms/legs). Other sections may be enabled too **except** `inventory.workspace` — selecting both `equipment` and `inventory.workspace` is hard-rejected at preview time with `equipment_inventory_combo_unsupported`.
2. `Preview schema v2` runs `PreviewBuildTemplateImport` which now appends `"equipment"` to `Summary.SelectedSections` and lists the populated 14-slot keys in `Summary.EquipmentSlotsPresent` (canonical order). The new `import-preview-equipment-slots` row renders both lists; `import-preview-selected-sections` shows `equipment` alongside `profile` / `stats` when mixed. v1 templates never expose this row.
3. `Save to Library` persists the canonical v2 JSON. The library list renders the entry with the existing v2 badge and the standard selected-sections summary; equipment-only entries are now Apply-eligible without an Inventory Edit Session.
4. Export the entry as YAML through the existing library `Export as YAML…` action. The resulting file carries `sections.equipment` at the top level with the slot-name-keyed fields (`weaponRightHand1`, `armorHead`, etc.); each slot is either an `EquipmentItemRef` carrying `baseItemID` + optional `name` / `upgrade` / `infusionName` / `aowItemID`, or an explicit-clear sentinel (`{baseItemID: 0}`). Talismans, EquippedGreatRune, slots 11/16, spells, quick / pouch items are absent — the canonical export format documents the Phase 7b.1 scope exactly.
5. From any of three surfaces — Library, `Import YAML from File…`, or `Import from URL…` — pick a v2 equipment-only template. The shell's `needsSession = selectedSections.includes('inventory.workspace')` gate naturally excludes equipment-only templates, so no `GetActiveInventoryEditSessionForCharacter` toast is surfaced. Fast Apply (`library-apply` / `import-preview-apply-v2` / URL-equivalent) calls `ApplyBuildTemplateV2FromLibraryToCharacter` / `ApplyBuildTemplateV2ToCharacterJSON` with `sessionID = ''` for equipment-only templates; an open session ID is forwarded transparently if one happens to be active (backend silently ignores it on the non-inventory branch).
6. Backend classifies the parsed payload into `hasProfile`, `hasStats`, `hasInventory`, `hasEquipment`. `hasEquipment + hasInventory` is hard-rejected before snapshot / session acquire with `equipment_inventory_combo_unsupported` and zero side effects (defence in depth — the same combo is already rejected at preview).
7. The slot snapshot is taken (`core.SnapshotSlot`) inside `slotMu[charIdx]`; the workspace snapshot is taken only when `hasInventory == true` (it is `nil` for equipment-only / equipment+profile / equipment+stats applies). `rollbackBoth()` continues to cover both on every error exit.
8. Equipment resolution runs after profile/stats apply to VM but before any byte mutation. `resolveEquipmentWrites(slot, sel, sec)` calls `editor.BuildSnapshot(slot, "", -1)` once for a consistent view, then delegates to `resolveEquipmentWritesFromItems(items, sel, sec)`: for each selected slot it resolves `baseItemID == 0` to a clear write, walks `InventoryItems` matching `BaseItemID` plus any supplied `Upgrade` / `InfusionName` / `AoWItemID` disambiguators, emits `equipment_item_not_in_inventory` warnings + skips on miss, and `equipment_item_ambiguous` warnings + first-match-wins on duplicates. Storage is intentionally not searched.
9. If the resolver produced any writes, `"equipment"` is appended to `result.Applied`; the `profileOrStatsApplied` check skips `"equipment"` so equipment-only applies do not trigger the unrelated `vm.ApplyVMToParsedSlot` path. Profile/stats writes (when present) run through their existing path with `SyncPlayerToData` / NG+ flag sync / ProfileSummary update.
10. `SaveSlot.WriteEquipment(equipmentWrites)` dispatches the resolved batch. On success, hash 7 / hash 8 are recomputed per Phase 7b.0's targeted-recompute discipline (slots 0–9 → hash 7; slots 12–15 → hash 8) and `result.EquipmentSlotsApplied = len(equipmentWrites)`. On writer failure (handle-prefix mismatch, missing GaMap entry — both unreachable through the resolver but defended), `rollbackBoth()` reverts both `slot.Data` and the workspace, and an `equipment_slot_invalid` error is injected into `report.Errors` with `result.Applied = false`.
11. The user does NOT click `Save changes` for equipment — equipment apply commits directly to `slot.Data` (the writer's hash recompute makes the slot self-consistent), mirroring the `EquippedGreatRune` write path that has always lived inside `SyncPlayerToData`. The `Save changes` button continues to be the only commit point for the `inventory.workspace` section, which is a mutually exclusive selection in this phase.
12. v2 templates whose `selectedSections` contains anything outside `{profile, stats, inventory.workspace, equipment}` keep the v2 Apply buttons disabled with the standard "Unsupported v2 sections — apply is available only for profile, stats, inventory.workspace, and equipment in this phase." tooltip — the supported-section list is the modal-level allowlist in `V2_APPLY_SUPPORTED_SECTIONS`.

### 17a.2i. Phase 7c v2 talisman apply flow exercised

> **Historical (Phase 7c-era flow).** The Talisman5 handling in step 7 below was superseded by Phase 7d.4b / commit `c3c1780e`: Talisman5 has no native write contract, is never exported, and Apply skips it — both equip and clear — with `equipment_slot_invalid`. The steps are kept as a record of the Phase 7c flow, not current code.

1. Open the global `Templates` sidebar entry → `Create from Character…`. Pick the source character and enable the `equipment` section. The new talisman keys `talisman1..5` join the existing 14-slot allowlist (weapons LH/RH 1/2/3, arrows1/2, bolts1/2, armor head/chest/arms/legs), bringing `equipmentSelectionFields` and `EquipmentSlotOrder` to 19 entries with talismans appended after `armorLegs`.
2. `Preview schema v2` runs `PreviewBuildTemplateImport` which lists every populated slot (weapons/ammo/armor/talismans) in `Summary.EquipmentSlotsPresent` in canonical order. The existing `import-preview-equipment-slots` row renders the list; no new preview row is introduced for talismans — they appear alongside other equipment slots.
3. The canonical YAML produced by `BuildV2Template` carries `sections.equipment.talisman1..N` (where N is the highest populated slot) with `baseItemID` + optional `name`. The exporter intentionally drops `upgrade`, `infusionName`, and `aowItemID` for talismans because `itemToEquipmentRef` sets `Upgrade` only when `IsWeapon || IsArmor` and only emits `AoWItemID` for current weapon AoW state. There is **no separate `sections.equippedTalismans` section** in the canonical YAML.
4. From any of the three surfaces — Library, `Import YAML from File…`, or `Import from URL…` — pick a v2 template carrying talismans. The shell's `needsSession` gate still excludes templates whose `selectedSections` is `{equipment}` only, so equipment-only talisman templates apply without an active Inventory Edit Session.
5. Backend classifies the parsed payload into `hasProfile`, `hasStats`, `hasInventory`, `hasEquipment`. The `hasEquipment + hasInventory` combo remains hard-rejected with `equipment_inventory_combo_unsupported` whenever talismans appear under `sections.equipment` — talismans are not a special case here.
6. Active talisman pouch capacity is computed by `computeActiveTalismanSlots(slot, tpl)` as `1 + effective profile.talismanSlots`, where the effective value is the template's `profile.talismanSlots` when it is present AND `selection.profile.talismanSlots` is true (template wins because profile apply runs before equipment apply), otherwise the slot's current persisted `Player.TalismanSlots`. Both branches clamp to `MaxProfileTalismanSlots = 3`, so the resolver caps the active capacity at 4.
7. `resolveEquipmentWrites(slot, sel, sec, activeTalismanSlots)` walks `EquipmentSlotOrder`. For each populated talisman slot, the new branch determines the slot ordinal (1..5 via `talismanSlotOrdinal`); a non-empty ref where `ord > MaxActiveTalismanSlots || ord > activeTalismanSlots` emits `talisman_slot_pouch_insufficient` warning + skip. Explicit-clear refs (`baseItemID = 0`) bypass the pouch gate entirely. *(Phase 7c-era: Talisman5 tripped the warning only when populated and a `baseItemID = 0` clear still wrote `0xFFFFFFFF`. Superseded — Talisman5 now has no write contract and both equip and clear are skipped with `equipment_slot_invalid`; the current writable set is talisman1..4.)*
8. Otherwise the resolver matches the talisman ref against `slot.Inventory.CommonItems` by `BaseItemID` (storage is intentionally NOT searched, mirroring Phase 7b.1). Missing talisman → `equipment_item_not_in_inventory` warning + skip; ambiguous talisman → first-match-wins + `equipment_item_ambiguous` warning. No auto-add and no storage resolution. `Upgrade` / `InfusionName` / `AoWItemID` are still passed through to `lookupEquipmentHandle` for uniformity but talisman editable items always have `CurrentUpgrade = 0` / `InfusionName = ""` / `!HasCurrentAoW`, so they are no-ops.
9. `SaveSlot.WriteEquipment(equipmentWrites)` dispatches the resolved batch. For talisman slots the encoded slot value is `GaMap[handle]` directly (no `| 0x80000000` mask); the writer's `slotClassTalisman` class accepts only the `ItemTypeAccessory` (0xA0) handle prefix. Hash 8 recompute already iterates `armorSlotIndices = [12..15, 17..21]`, so the touched-slot range simply widens to include 17–21; hash 7 stays untouched for talisman-only writes.
10. `result.EquipmentSlotsApplied` counts talisman writes alongside weapon/ammo/armor writes — there is no separate `talismansApplied` counter. The combined count surfaces in the existing UI summary unchanged.
11. The user does NOT click `Save changes` for talismans — equipment apply commits directly to `slot.Data` (the writer's hash 8 recompute makes the slot self-consistent), mirroring the Phase 7b.1 weapon/ammo/armor write path. `SaveInventoryWorkspaceChanges` continues to be the only commit point for the `inventory.workspace` section, which remains mutually exclusive with `sections.equipment` in this phase.
12. v2 templates whose `selectedSections` contains anything outside `{profile, stats, inventory.workspace, equipment}` keep the v2 Apply buttons disabled with the standard "Unsupported v2 sections — apply is available only for profile, stats, inventory.workspace, and equipment in this phase." tooltip. `sections.equippedTalismans` is **not** a valid section name — a template that ships it would fail strict YAML decode (`KnownFields(true)`) before reaching the apply layer, by design.

### 17a.2j. Phase 7d v2 spells apply flow exercised

1. Hand-author (or export from a future Phase 7d.4b create-from-character path) a v2 YAML carrying `selection.spells` and `sections.spells`. Two manually-validated shapes: **Wariant A** = `selection.spells: true` + 14 explicit `sections.spells.spell1..spell14` entries (mix of `baseItemID: 0x40XXXXXX` and `baseItemID: 0`); **Wariant B** = `selection.spells: {spell1: true, spell2: true, spell3: true}` + only the three nominated slots in `sections.spells` (slots 4–14 omitted → leave-unchanged).
2. From any apply surface — Library entry, `Import YAML from File…`, `Import from URL…`, or `Apply with overrides…` — the preview now reaches the apply layer. `V2_APPLY_SUPPORTED_SECTIONS` in `ImportTemplatePreviewModal.tsx` includes `'spells'`, and `v2HasApplyableSections` in `TemplateLibraryModal.tsx` ORs in `selectedSections.includes('spells')`, so spells-only entries enable Apply without an active Inventory Edit Session (the shell's `needsSession` gate is unchanged — spells do not need a session).
3. `PreviewBuildTemplateImport` populates `Summary.SpellSlotsPresent` via `spellSlotsPresent(tpl.Sections.Spells)` for every non-nil `Spell{N}` pointer (including explicit-clear `BaseItemID == 0`, which is a present slot in the template even though it clears the save slot). `selectedSectionsForTemplate` adds `"spells"` when `tpl.Selection.Spells.HasAny()`. The preview modal renders the result as a new `<div data-testid="import-preview-spell-slots">Spell slots: …</div>` row directly under the `import-preview-equipment-slots` row.
4. The user clicks Apply (or `Apply with overrides…` for profile/stats overrides; the override modal does not surface spells edits). `ApplyBuildTemplateV2ToCharacterJSON` parses the JSON and detects `hasSpells := tpl.Selection != nil && tpl.Selection.Spells.HasAny()`. The empty-selection guard is widened to `!hasProfile && !hasStats && !hasInventory && !hasEquipment && !hasSpells`, so a spells-only apply proceeds.
5. `resolveSpellWrites(slot, tpl.Selection.Spells, tpl.Sections.Spells)` walks `templates.SpellSlotOrder` (`"spell1"..."spell14"`). For each slot:
   - `!sel.Selected(slotKey)` → no write (live save slot unchanged, even when `sections.spells.spell{N}` is populated).
   - `ref == nil` → no write (the section omitted this slot entirely).
   - `ref.BaseItemID == 0` → `core.SpellWrite{SlotIndex: i, SpellID: core.EquippedSpellEmptySentinel}` (explicit clear).
   - `ref.BaseItemID != 0` → defensive prefix re-check against `templates.SpellItemIDPrefix` (`0x40000000`) + `templates.SpellItemIDPrefixMask` (`0xF0000000`) → DB membership check via `db.GetItemData(id).Category` (must be `"sorceries"` or `"incantations"`) → `db.ItemIDToMagicParamID(id) = id & 0x0FFFFFFF` (28-bit mask, NOT 16-bit) → `core.SpellWrite{SlotIndex: i, SpellID: rawID}`. Either of the two safety nets failing emits an `IssueCodeUnknownItem` warning + skip (the equipment-style not-in-inventory pattern); the apply proceeds with the surviving slots.
6. `SaveSlot.WriteSpells(spellWrites)` runs **after** `vm.MapViewModelToSlot` AND **after** `slot.WriteEquipment`. The post-VM placement is critical: the VM flush rewrites the EquippedSpells region from the cached `slot.Player.Spells`, so any spells write that happened before `vm.MapViewModelToSlot` would be silently clobbered. The post-equipment placement keeps hash[7] / hash[8] recomputes (equipment) and hash[10] recompute (spells) cleanly separated.
7. `WriteSpells` pre-validates EVERY write before any byte mutation — duplicate slot indices, out-of-range slot indices, uninitialised `EquippedSpellsOffset`, and out-of-bounds region all abort with zero bytes touched, mirroring `WriteEquipment`'s no-partial-write invariant. Per-write semantic validation (offset bounds, nil slot) is delegated to `PatchEquippedSpell`, which itself never mutates on failure.
8. Each accepted write goes through `PatchEquippedSpell(slot, slotIndex, spellID)`: `spellID == 0xFFFFFFFF → (spell_id=0xFFFFFFFF, follower=0x00000000)`, `spellID != 0xFFFFFFFF → (spell_id=spellID, follower=0xFFFFFFFF)`. Idempotent writes (target bytes already match) are skipped without touching anything.
9. After all per-slot writes commit, `WriteSpells` recomputes **only** hash[10] by re-reading the now-mutated EquippedSpells region: `binary.LittleEndian.PutUint32(s.Data[HashOffset+10*4:], equipmentHash(readSpellIDs(s.Data, s.EquippedSpellsOffset)))`. The recompute uses the same `readSpellIDs` helper that `ComputeSlotHash` uses, so the in-save hash stays bit-equivalent to a full `ComputeSlotHash` for entry [10] without touching any other entry. Hash[7] (weapons), hash[8] (armor + talismans), and every other entry are explicitly **not** rewritten — the global `RecalculateSlotHash` is intentionally **not** wired into production; per-section writers stay responsible for their own hash entries.
10. `result.SpellSlotsApplied` counts the number of writes actually dispatched. `result.applied` gains `"spells"` whenever `len(spellWrites) > 0`. Per-slot warnings flow into `result.preview.warnings` through the standard `ImportPreviewIssue` shape.
11. The user does NOT click `Save changes` for spells — `WriteSpells` commits directly to `slot.Data` (the hash[10] recompute makes the slot self-consistent), mirroring the Phase 7b.1 / 7c equipment write path. `SaveInventoryWorkspaceChanges` continues to be the only commit point for the `inventory.workspace` section. Spells coexist freely with profile / stats / equipment / inventory.workspace; no combo restrictions apply here (unlike the `equipment + inventory.workspace` hard reject — spells do not need a fresh `GaMap`).
12. The atomic-rollback path is the existing `rollbackBoth()` closure — any writer failure (including `WriteSpells`) restores both `slot.Data` (including hash[10]) and the workspace snapshot, so a spells-resolution warning that escalates into an infrastructure error rolls back every prior section in the same apply.
13. Manual validation 2026-06-02 (user-confirmed `manual OK`): Wariant A and Wariant B both ran through the full Import preview → Apply → Save cycle. Verified spell IDs: Catch Flame `0x40001770` (incantations), Glintstone Pebble `0x40000FA0` (sorceries), Rock Sling `0x40001266` (sorceries), Heal `0x40001915` (incantations), Rancorcall `0x40001388` (sorceries). The earlier briefing that named `0x40001388` as Glintstone Pebble was wrong — `0x40001388` is Rancorcall; Glintstone Pebble is `0x40000FA0`. Sorceries AND incantations both use the `0x40000000` prefix in the SaveForge DB (`backend/db/data/{sorceries,incantations}.go`); the earlier assumption of a separate `0x60XXXXXX` incantation prefix is incorrect and is intentionally **not** documented anywhere in this spec.

### 17a.2k. Cumulative summary after Phase 8E.2 — items + layout apply contract

This subsection consolidates the public contract of `sections.items`,
`sections.inventoryLayout`, and `sections.storageLayout` as it stands
at the end of the Phase 8 family (8A → 8E.2). It is meant to be the
load-bearing reference for Phase 8G manual validation and for anyone
extending the items / layout surface later.

**A. Public exchange surface** (since Phase 8A, unchanged)

- YAML is the only publicly exchangeable template format. JSON
  template files cannot be exported, imported, or applied through
  any public Wails App method or UI surface.
- JSON survives strictly as an implementation detail:
  - on-disk library format,
  - internal hand-off carrier between YAML preview, library save,
    overrides apply, and v2 apply paths.
- `App.SaveImportedBuildTemplateJSONToLibrary`,
  `App.ApplyBuildTemplateV2ToCharacterJSON`, and
  `App.ApplyBuildTemplateFromLibrary` remain as internal contracts
  with no user-visible JSON file dialogs.

**B. Items section** (`sections.items`)

- Schema (Phase 8B): flat list of `TemplateItemEntryV2` records
  keyed by template-local `entryID` (stable string slug, unique
  within the template). Each entry carries `itemID`, `category`,
  `quantity ≥ 1`, `location` (`inventory`/`storage`/`both`),
  optional `upgradeKind` (`standard`/`somber`/`none` with the
  matching `upgradeLevel` range), optional `infusionName`,
  optional `ashOfWarItemID` (non-zero when present; omit to mean
  any-AoW).
- Allowlist (Phase 8B): 18 categories mirroring
  `backend/db/data`. The schema accepts every category. The
  **apply MVP** (Phase 8D.1) writes only the categories supported
  by `editor.SupportedCategories`; out-of-allowlist categories
  surface as `unsupported_category` warnings and are skipped —
  never panicked, never fatal.
- Identity model:
  - `entryID` is the **portable reference** (layout entries
    point at it).
  - The **match key for live apply** is the tuple
    `(itemID, category, upgrade, infusion, AoW, container)` —
    the same tuple the items resolver and the layout resolver
    both build.
  - Duplicate same-itemID entries are first-class: two `inv_0007`
    Longswords (one Heavy +25, one Cold +20 in storage) share
    `itemID` but differ on `entryID` and on the upgrade /
    infusion components of the match key. The Phase 8B duplicate
    test is the regression guard.

**C. Inventory / storage layout sections**
(`sections.inventoryLayout`, `sections.storageLayout`)

- Schema (Phase 8B): ordered list of `LayoutEntry{entryRef,
  position}` rows. `entryRef` must resolve to an existing
  `items.entries[*].entryID`. `entryRef` and `position` are each
  unique within a layout. Positions are NOT required to be
  contiguous, dense, or zero-based — the writer normalises.
- Builder (Phase 8C): exports compact 0..N-1 positions after
  per-row skips so freshly built layouts are already canonical.
- Apply (Phase 8E.1): mode allowlist is `reorderOnly` only.
  - nil / empty / `reorderOnly` → reorder.
  - `ignore` → documented no-op.
  - `append` / `replace` / anything else → emit
    `layout_mode_unsupported`, skip the section. UI never sends
    these — the warning exists for hand-authored YAML.
- Invariants (Phase 8E.1):
  - **No add / no remove / no replace.** The layout writer never
    creates or destroys items.
  - **Extras preserved** — live items not referenced by the
    template layout are appended after the template-ordered
    prefix in their original relative order; the writer emits
    `layout_extra_items_preserved` (info, with count).
  - **Missing entries skipped** — layout entries whose
    `entryRef` resolves to no live item emit
    `layout_entry_missing` (warn) and are skipped. The apply
    does not add the missing item — that is the job of
    `sections.items` addMissing.
  - **Ambiguous duplicates** — when two live items match the
    same template entry, the writer emits
    `layout_entry_ambiguous` (warn) and the first live match
    wins (deterministic).
  - **Sparse user-authored positions** — accepted and normalised
    to compact `0..N-1`; the writer emits
    `layout_sparse_normalized` (info) when normalisation
    actually happens.

**D. Apply behavior**

- Modes shipped:
  - `applyOptions.items.mode = "addMissing"` — only supported
    mode for items. UI sends it explicitly via
    `injectExplicitApplyDefaults`; backend defaults nil to
    `addMissing`.
  - `applyOptions.{inventory,storage}Layout.mode = "reorderOnly"` —
    only supported mode for layout. UI sends it explicitly;
    backend defaults nil to `reorderOnly`.
  - `ignore` — legal no-op for either layout section.
- Modes intentionally NOT shipped:
  `append`, `replace`, `updateExisting`, `merge`, and any other
  value beyond the above. Schema accepts them (Phase 8B); the
  apply writer rejects with `layout_mode_unsupported` or the
  items equivalent.
- **Active Inventory Edit Session is mandatory** for items and
  layout (both reorder `sess.Workspace`). No session ⇒
  `inventory_session_required` and zero side effects. Layout-only
  templates still require a session.
- **Items first, then layout** — when both sections are present in
  the same apply, the writer runs items addMissing **before**
  layout reorder so newly added items become eligible for
  ordering inside the same apply.
- **Persistence model is unchanged** — the apply lands in the
  workspace; the user still has to use Save changes /
  `SaveInventoryWorkspaceChanges` to persist the changes to disk.
  The apply path itself never writes `slot.Data` directly.
- **Weapon level override** (`Apply with overrides…`):
  - Available for items-bearing templates through the existing
    `WeaponLevelOverridePanel` (Phase 7a.2).
  - Applies to **newly added weapon-like items only** — after
    each successful add, the helper runs
    `applyWeaponLevelOverride` and clamps via
    `editor.ClampUpgrade`.
  - Direct Apply (no overrides) uses template-baked or default
    upgrade levels; templates baked with their own
    `applyOptions.weaponLevelOverride` see that field surfaced as
    `items_template_override_ignored` — runtime override always
    wins.
- Both **inventory** and **storage** containers are supported for
  layout reorderOnly. The writer routes by container; the apply
  path does not require both layouts to be present.

**E. Warnings / reporting catalogue**

All codes below are warnings (or info), not errors — none of them
block the apply. The result modal groups them and caps each group
at five visible rows with a `+ N more (total: X)` overflow line.

- Items:
  - `items_already_present` (warn) — entry already resolves on
    the live side, addMissing skipped it.
  - `unsupported_category` (warn) — category outside
    `editor.SupportedCategories`; entry skipped.
  - `items_layout_ignored` (info) — phase boundary marker;
    superseded by the layout writer (Phase 8E.1+). Still emitted
    when hand-authored YAML carries the legacy combo.
  - `items_template_override_ignored` (info) — template-baked
    weapon override overruled by the runtime override.
- Layout:
  - `layout_entry_missing` (warn) — entryRef did not resolve;
    entry skipped.
  - `layout_entry_ambiguous` (warn) — multiple live items
    matched; first match wins.
  - `layout_sparse_normalized` (info) — sparse / non-zero-based
    template positions normalised to compact `0..N-1`.
  - `layout_extra_items_preserved` (info) — count of live items
    not referenced by the template, appended after the prefix.
  - `layout_mode_unsupported` (warn) — mode outside the
    `reorderOnly` / `ignore` allowlist; section skipped.
- Weapon level override:
  - `weapon_level_clamped` (warn) — over-cap request clamped
    down via `editor.ClampUpgrade`.
  - `weapon_unupgradeable` (warn) — weapon with
    `MaxUpgrade == 0` requested an override.
- Session / mode / capacity errors:
  - `inventory_session_required` (error) — apply needs an
    active session it does not have.
  - `inventory_session_invalid` (error) — supplied session ID
    does not match any active session.
  - `inventory_capacity_exceeded` (error) — addMissing would
    cross the per-container cap.
- Result modal grouping (`ApplyItemsResultModal`) — same testid
  per group on every apply surface; all groups expose
  `data-warning-severity="info"` because the codes above are
  informational, not blocking. Layout counters appear in the
  `items-apply-result-layout-counters` section when any layout
  metric is non-zero.

**F. Non-goals deferred beyond Phase 8E.2**

- `applyOptions.{inventory,storage}Layout.mode = "append"` /
  `"replace"` — schema-allowed, writer-rejected, UI never sends.
- `applyOptions.items.mode = "updateExisting"` /
  `"merge"` / `"replace"` — schema-allowed, writer-rejected, UI
  never sends.
- Destructive delete / remove of live items via the template
  apply.
- Per-entry result audit with item names and item IDs (today the
  result modal surfaces counters + grouped warnings only).
- Manual validation — **completed in Phase 8G on 2026-06-09**
  (`manual OK`, see §17a.1 row for `feature/templates-v2-spell-writer-foundation`
  HEAD `4d1df246` and §17a.2l for the validated flow).
- Final merge to `main` — Phase 8G has passed; only the usual
  merge safeguards (PR review / clean rebase / final automated
  sweep) remain.
- Public JSON re-introduction — removed in Phase 8A, still gone.

### 17a.2l. Phase 8G items + layout manual validation flow exercised

This subsection records the manual validation gate that the user
reported as `manual OK` on 2026-06-09 against
`feature/templates-v2-spell-writer-foundation` HEAD `4d1df246`.
The wording stays deliberately narrow: only the paths and properties
the user actually reported as validated are listed below. No save
slots, platform identifiers, item IDs, screenshots, or numeric
results are attributed to the user beyond what was reported. The
load-bearing technical contract for items + layout apply is in
§17a.2k; this subsection is purely a validation log.

1. **Items addMissing direct apply** — an imported v2 YAML with
   `sections.items` (no layout, no other sections) reaches the
   Apply button on the import preview surface, runs through
   `ApplyBuildTemplateV2ToCharacterJSON`, and lands missing items
   into the active Inventory Edit Session workspace. The
   `(itemID, category, upgrade, infusion, AoW, container)` match
   tuple is used; items whose tuple already resolves in the live
   workspace are skipped with `items_already_present`. The Phase
   8E.2 "Template apply result" modal opens and surfaces the items
   counters as expected.
2. **Apply with overrides — weapon level override on items** — the
   imported preview's `Apply with overrides…` button opens
   `ApplyOverridesModal` with the Phase 7a.2
   `WeaponLevelOverridePanel`; enabling the override and clicking
   Apply lands the override on newly added weapon-like items
   inside the same apply (the helper runs after every weapon write
   in `applyTemplateItemsAddMissingToWorkspace`). Direct Apply
   without overrides keeps using the template's declared levels
   (or the addMissing-default level when the template omits it).
3. **`inventoryLayout` reorderOnly** — a layout-only v2 YAML
   (`sections.items` entries serving as portable refs +
   `sections.inventoryLayout` rows + `applyOptions.inventoryLayout.mode
   = "reorderOnly"`) routes through the Phase 8E.2 needs-session
   gate, reorders the live workspace's inventory list, and
   surfaces the six Phase 8E.2 layout counters
   (`layout{Inventory,Storage}{EntriesApplied,EntriesMissing,ExtrasPreserved}`)
   in the result modal.
4. **`storageLayout` reorderOnly** — same as (3) for the storage
   container.
5. **Items + layout combined** — a v2 YAML with both
   `sections.items` and `sections.inventoryLayout` (or
   `sections.storageLayout`) applies items first, then the layout
   pass; newly added items reach the layout writer in the same
   apply and land at their target positions. The Phase 8D.3
   "items first, then layout" ordering invariant in
   `applyTemplateItemsAddMissingToWorkspace` →
   `applyTemplateLayoutToWorkspace` is preserved on the actual
   wire.
6. **No active session guard** — clicking Apply on a layout-bearing
   v2 template without an active Inventory Edit Session surfaces
   the existing "Open the Sort Order workspace before applying
   inventory templates." toast (Phase 7a copy) and the binding is
   not called; the workspace and `slot.Data` are not touched.
7. **Persistence sanity** — the user confirmed both halves of the
   inventory commit contract: clicking Apply without subsequently
   clicking `Save changes` does **not** persist the workspace
   mutations to the save file on disk; clicking `Save changes`
   after Apply persists the workspace state, and after an app
   restart + save reload the workspace shows the post-apply
   state. The Phase 7a invariant that `SaveInventoryWorkspaceChanges`
   is the only commit point for workspace-mediated sections holds
   in production.

The user did not report any fail case across (1)–(7). No further
runtime adjustment was requested. The items + layout milestone is
therefore considered apply-complete *and* manually validated. The
only remaining work before the final merge to `main` is the
standard merge safeguards (PR review / clean rebase against
`main` / final automated sweep).

### 17a.3. Scope of what is **not** yet validated

- ✅ **Shipped 2026-05-31 (Phase 5D.1)** — Apply of `sections.profile` and `sections.stats` to a real save via `ApplyBuildTemplateV2FromLibraryToCharacter` (library path, `mode: "append"`, `profile.class` intentionally skipped, snapshot + rollback under `slotMu[charIdx]`).
- ✅ **Shipped 2026-05-31 (Phase 5D.2)** — Direct apply of an imported YAML without first saving it to the library, through `ApplyBuildTemplateV2ToCharacterJSON` on the canonical JSON produced by `PreviewBuildTemplateImportYAMLFromFile` (`Import YAML → Preview → Apply to character`, `mode: "append"`, no second file dialog, no TOCTOU re-read). `ApplyBuildTemplateV2FromFileToCharacter` still exists backend/bindings-side but remains intentionally unwired in UI — the JSON path is preferred because it is WYSIWYG with the preview the user just confirmed.
- ✅ **Shipped 2026-05-31 (Phase 6)** — Apply-time overrides for the same profile/stats subset on both surfaces, via frontend-only mutation of the canonical JSON forwarded to `ApplyBuildTemplateV2ToCharacterJSON`. No backend, no bindings, no `App.tsx` change. `profile.class` stays read-only. v1 templates and unsupported v2 sections remain blocked. Weapon level override at apply time stayed deferred to Phase 6b at the time Phase 6 shipped — and is now shipped, see below.
- ✅ **Shipped 2026-05-31 (Phase 6b)** — Apply-time weapon level override for the existing v1 `inventory.workspace` Apply path. Runtime option `WeaponLevelOverride { Enabled bool, StandardLevel *int, SomberLevel *int }` added to `app_templates.go::ApplyTemplateOptions`. Override runs **after** each template-side `editor.UpdateWeapon` patch via a new `applyWeaponLevelOverride` helper that switches on `editor.EditableItem.MaxUpgrade` (25 = standard / 10 = somber / 0 = unupgradeable / silent skip otherwise), clamps over-cap requests via `editor.ClampUpgrade(req, MaxUpgrade)`, and surfaces `templates.IssueCodeWeaponLevelClamped` ("weapon_level_clamped") or `templates.IssueCodeWeaponUnupgradeable` ("weapon_unupgradeable") on `report.Warnings`. Mutation stays inside the active `InventoryWorkspaceSnapshot`; no bytes written to `slot.Data` from the override path itself; `SaveInventoryWorkspaceChanges` remains the only commit point. UI controls live inside the existing `SortOrderTab.tsx` Templates dropdown; `TemplatesShellModal`, `ApplyOverridesPanel`, `ImportTemplatePreviewModal`, `TemplateLibraryModal`, `App.tsx`, and the v2 apply layer are untouched. No v2 schema change, no equipment writer, no direct save mutation through `PatchWeaponItemID` from the template apply.
- ✅ **Shipped 2026-05-31 (Phase 9)** — `https://` URL import through `PreviewBuildTemplateImportYAMLFromURL`, backed by `backend/templates/url_import.go::FetchYAMLFromURL` under the full §12.3 SSRF guard list. The URL preview reuses the existing `ImportTemplatePreviewModal`, so Save to Library / Apply to character / Apply with overrides all ship unchanged on the URL surface. No library schema change (`sourceURL` metadata is not added); no `App.tsx` change. Authenticated downloads, domain allowlist, URL auto-refresh, and direct apply without preview remain out of scope.
- ✅ **Shipped 2026-05-31 (Phase 7a)** — first real v2 apply path for `inventory.workspace` routed through the **active `InventoryEditSession` / `InventoryWorkspaceSnapshot`**. New backend endpoint `App.GetActiveInventoryEditSessionForCharacter(charIdx) → { active, sessionID }`; additive `ApplyTemplateV2Options.SessionID string`; new issue codes `IssueCodeInventorySessionRequired = "inventory_session_required"` and `IssueCodeInventorySessionInvalid = "inventory_session_invalid"`; extended `ApplyTemplateV2Result` with `InventoryItemsApplied`, `StorageItemsApplied`, optional `Workspace *editor.InventoryWorkspaceSnapshot`. Mixed profile+stats+inventory.workspace apply is atomic via a dual snapshot rollback (`core.SnapshotSlot` + value-type workspace deep copy, restored by a single `rollbackBoth()` closure on every error exit). The v2 inventory apply never touches `slot.Data` directly — `SaveInventoryWorkspaceChanges` remains the only commit point. `TemplatesShellModal` looks up the active session for library / direct YAML / URL / overrides surfaces; profile/stats-only v2 applies still proceed with `sessionID = ''`. Phase 6b weapon level override was intentionally **not** wired into the v2 path in Phase 7a — the v2 inventory apply passed a hard-coded `nil` override into `applyTemplateItemsToWorkspace` — and was wired in Phase 7a.2 below.
- ✅ **Shipped 2026-05-31 (Phase 7a.2)** — apply-time weapon level override threaded into the Phase 7a v2 `inventory.workspace` apply path. `ApplyTemplateV2Options` gains an additive `WeaponLevelOverride *WeaponLevelOverride` field that reuses the v1 `WeaponLevelOverride { Enabled bool, StandardLevel *int, SomberLevel *int }` type and the v1 `validateWeaponLevelOverride` validator verbatim (so the bindings expose a single `WeaponLevelOverride` class shared between v1 and v2 surfaces). The two hard-coded `nil` override pins at the v2 inventory + storage `applyTemplateItemsToWorkspace` call sites in `app_templates_v2_apply.go` are replaced with `opts.WeaponLevelOverride`; the helper itself, `applyWeaponLevelOverride`, and the Phase 7a dual snapshot rollback are unchanged. Validation runs **before** `acquireSession` so a structurally broken override bounces with `templates.IssueCodeStructureInvalid` and zero side effects; a structurally valid override on a profile/stats-only template is silently ignored (no items → no-op). `weapon_level_clamped` and `weapon_unupgradeable` warnings flow into `ApplyTemplateV2Result.Preview.Warnings` through the existing `invWarn` / `stoWarn` aggregation. UI: a new `WeaponLevelOverridePanel` (testids `apply-overrides-weapon-{panel,enabled,standard,somber,error}`) is embedded inside the existing `ApplyOverridesModal` and rendered only when `selection.inventory.workspace` is present; profile/stats-only templates leave the weapon panel unrendered; inventory-only templates may use the modal exclusively for weapon level override. `ApplyOverridesModal.onConfirm` is extended to `(mutatedJSON, weaponOverride?) ⇒ …` and the runtime option travels exclusively through that argument — never inside the canonical JSON. `TemplatesShellModal.handleConfirmOverrides` forwards `weaponLevelOverride` to `main.ApplyTemplateV2Options.createFrom({ mode, sessionID, weaponLevelOverride })`. The fast library Apply (`ApplyBuildTemplateV2FromLibraryToCharacter`) continues to send no override; the v1 `SortOrderTab.tsx` Phase 6b dropdown is untouched. No new v2 schema section, no equipment writer, no direct save mutation, no `App.tsx` change.
- ✅ **Shipped 2026-05-31 (Phase 7b.0)** — backend-only `(s *core.SaveSlot).WriteEquipment([]EquipmentWrite) error` foundation for ChrAsmEquipment slots 0–9 + 12–15 (weapons + ammo + armor). Strict GaMap-present-only handle resolution, validate-then-mutate atomicity, targeted hash 7 / 8 recompute, encoded-form output (`itemID | 0x80000000` for weapons / armor; raw goods `itemID` for ammo), explicit-clear via `Handle == 0` → `0xFFFFFFFF`, invalid-sentinel rejection of `Handle == 0xFFFFFFFF`, class-gate rejection of AoW (`0xC0`) handles in weapon slots, talismans / GreatRune (slot 10) / unknown slots 11/16 / spells / quick / pouch items intentionally unexposed by the enum. No App method, no Wails binding, no template schema change, no frontend, no template apply integration — Phase 7b.1 wires the foundation into the template apply path.
- ✅ **Shipped 2026-06-01 (Phase 7c)** — v2 talisman apply by extending the Phase 7b.1 `sections.equipment` schema with `talisman1..5` (ChrAsmEquipment indices 17–21, hash 8). Intentionally **not** a separate `sections.equippedTalismans` section: talismans live in the same `ChrAsmEquipment` struct as weapons/ammo/armor and reuse the Phase 7b.1 resolver, combo guard, preview row, frontend gate, and rollback. `backend/core/equipment_writer.go` extends with `EquipSlotTalisman1..5`, a fourth class `slotClassTalisman` (accepts only the `ItemTypeAccessory` 0xA0 handle prefix and rejects 0x80 / 0x90 / 0xB0 / 0xC0 with class-specific errors), the five slot-table entries, and a hash 8 recompute path widened to cover indices 17–21; the encoded slot value is `GaMap[handle]` directly with no `| 0x80000000` mask (talisman handles carry the 0x20 prefix in GaMap, mirroring how ammo encodes goods). Apply layer adds `MaxActiveTalismanSlots = 4`, `talismanSlotOrdinal(slotKey)`, and `computeActiveTalismanSlots(slot, tpl)` = `1 + effective profile.talismanSlots` (clamped to `MaxProfileTalismanSlots = 3`); the resolver gates non-empty talisman refs against this active capacity and emits the new `templates.IssueCodeTalismanSlotPouchInsufficient = "talisman_slot_pouch_insufficient"` warning + skip when the ordinal exceeds the cap. *(As-shipped in Phase 7c, Talisman5 tripped the pouch warning when populated with `baseItemID > 0` and a `talisman5: {baseItemID: 0}` clear wrote `0xFFFFFFFF`. **Superseded by Phase 7d.4b / `c3c1780e`**: Talisman5 has no native write contract — never exported, and Apply skips both equip and clear with `equipment_slot_invalid`.)* Mixed templates that also select `profile.talismanSlots` use the template value so a +3 pouch bump unblocks `talisman4` in the same apply. Resolver still searches only `slot.Inventory.CommonItems` (no storage), missing talisman = `equipment_item_not_in_inventory` warn + skip, ambiguous = first-wins warning, no auto-add. The `equipment + inventory.workspace` hard reject is unchanged (talismans are inside `sections.equipment`). Frontend has **no source-code change** — `V2_APPLY_SUPPORTED_SECTIONS` already includes `equipment`, the existing `import-preview-equipment-slots` row enumerates whichever slot keys the summary lists (talismans included), and the Library / direct-YAML / URL apply paths reuse the canonical JSON pipeline. `frontend/wailsjs/go/models.ts` shows no diff (talisman extensions are JSON-payload fields on `EquipmentSection`, exchanged as opaque template JSON rather than a typed Wails model); `App.d.ts` / `App.js` untouched. No `App.tsx` / `SortOrderTab.tsx` / `ApplyOverridesPanel.tsx` / `WeaponLevelOverridePanel.tsx` change.
- ✅ **Shipped 2026-06-01 (Phase 7b.1)** — v2 `sections.equipment` end-to-end through the Phase 7b.0 writer. Schema: 14 optional slot pointers (weapons LH/RH 1/2/3, arrows1/2, bolts1/2, armor head/chest/arms/legs) carrying `EquipmentItemRef { BaseItemID; Name; Upgrade *int; InfusionName; AoWItemID *uint32 }`; `BaseItemID == 0` is the explicit-clear sentinel; omitted slots are no-ops; omitted `Upgrade` matches any level. Export builder + app-layer scanner reads the 14 supported `ChrAsmEquipment` slots, decodes the encoded form, and matches against `editor.EditableItem.ItemID` with DB / raw-decoded-ID fallback. Apply pipeline routes through `ApplyBuildTemplateV2ToCharacterJSON`: scope detection grows a `hasEquipment` flag; the combo `sections.equipment + sections.inventory.workspace` is hard-rejected (defence in depth — preview and apply both) with `equipment_inventory_combo_unsupported`; equipment-only templates do NOT require an Inventory Edit Session. The resolver walks `slot.Inventory.CommonItems` only (storage not searched), matching by `BaseItemID` plus optional `Upgrade` / `InfusionName` / `AoWItemID` disambiguators; missing items emit `equipment_item_not_in_inventory` warnings + skip; ambiguous matches emit `equipment_item_ambiguous` + first-match-wins; `SaveSlot.WriteEquipment` is dispatched after profile/stats `SyncPlayerToData` inside the existing slot snapshot scope, so any writer failure triggers a clean `rollbackBoth()`. New `ApplyTemplateV2Result.EquipmentSlotsApplied int`; new `ImportPreviewSummary.EquipmentSlotsPresent []string`; four new issue codes. UI: `ImportTemplatePreviewModal.tsx` adds `equipment` to `V2_APPLY_SUPPORTED_SECTIONS`, renders an `import-preview-equipment-slots` row, and tightens the unsupported-section copy; `TemplateLibraryModal.tsx` enables Apply for equipment-only entries; `TemplatesShellModal.tsx` is unchanged (existing `needsSession` gate already excludes equipment-only templates); no equipment override panel in `ApplyOverridesPanel.tsx` / `WeaponLevelOverridePanel.tsx`. `App.tsx`, `SortOrderTab.tsx` untouched. `frontend/wailsjs/go/models.ts` regenerated.
- ✅ **Shipped 2026-06-02 (Phase 7d.0)** — Core single-slot writer `PatchEquippedSpell(slot, slotIndex, spellID) error` for the 14-slot `EquippedSpells` region. Strict pre-validation (nil slot, slot-index range, uninitialised offset, out-of-bounds), idempotent no-op when target bytes already match, no hash mutation (the Phase 7d.3 batch writer owns hash[10]). Constants `EquippedSpellSlotCount = 14`, `EquippedSpellSlotSize = 8`, `EquippedSpellEmptySentinel = 0xFFFFFFFF`, `EquippedSpellOccupiedFollower = 0xFFFFFFFF`.
- ✅ **Shipped 2026-06-02 (Phase 7d.1)** — Schema additions in `backend/templates/schema.go`: `TemplateSections.Spells *SpellsSection` with 14 named pointer fields `Spell1..Spell14`, `TemplateSelection.Spells *SectionSelection`, `SpellSlotRef { BaseItemID uint32; Name string }`, constants `SpellSlotCount = 14` / `SpellItemIDPrefix = 0x40000000` / `SpellItemIDPrefixMask = 0xF0000000`, canonical iteration order `SpellSlotOrder []string` (`"spell1"..."spell14"`), `spellsSelectionFields` allowlist, validators `validateSpellsSelection` / `validateSpellsSection` / `validateSpellSlotRef` (reject any non-`0x4XXXXXXX` prefix at ingest), private getter `spellSlotRef`. Sorceries AND incantations share the `0x40000000` prefix in the SaveForge DB (`backend/db/data/sorceries.go`, `incantations.go`); the earlier briefing that suggested `0x60XXXXXX` for incantations was wrong and is intentionally **not** documented anywhere. `BaseItemID == 0` is the explicit-clear sentinel; the save-level `0xFFFFFFFF` never appears in the public schema. Nil pointer = leave the live slot unchanged.
- ✅ **Shipped 2026-06-02 (Phase 7d.2)** — Export builder + import preview/summary for spells. `ExportV2Options.EquippedSpellsRaw []uint32` (14 raw IDs from `slot.Data`; strict-reject when length ≠ `SpellSlotCount` AND `selection.spells` is selected); `buildSpellsSection(rawIDs, sel)` maps raw `0xFFFFFFFF` → `&SpellSlotRef{BaseItemID: 0}` and other raw → `&SpellSlotRef{BaseItemID: SpellItemIDPrefix | rawID}` with `Name` left empty (no DB lookup inside `backend/templates`). `ImportPreviewSummary.SpellSlotsPresent []string` populated via `spellSlotsPresent(tpl.Sections.Spells)`; `selectedSectionsForTemplate` adds `"spells"` when `tpl.Selection.Spells.HasAny()`. Apply still blocked until Phase 7d.3.
- ✅ **Shipped 2026-06-02 (Phase 7d.3)** — Backend apply path. `WriteSpells(writes []SpellWrite) error` (batch — pre-validates every write before any byte mutation, rejects duplicate slot indices, dispatches per write through `PatchEquippedSpell`, recomputes **only** hash[10] inline via `equipmentHash(readSpellIDs(slot.Data, slot.EquippedSpellsOffset))`; the global `RecalculateSlotHash` is NOT wired into production; `WriteEquipment` continues to own hash[7] / hash[8]). DB helper `db.ItemIDToMagicParamID(itemID uint32) uint32 { return itemID & 0x0FFFFFFF }` — **28-bit mask** mirroring `ItemIDToHandlePrefix`; a 16-bit mask would truncate high-payload spell IDs and is regression-guarded. `app_templates_v2_spells.go::resolveSpellWrites(slot, sel, sec)` — `!sel.Selected(key) || ref == nil` → no write; `BaseItemID == 0` → `EquippedSpellEmptySentinel`; `BaseItemID != 0` → defensive prefix re-check + DB membership check via `db.GetItemData(id).Category` (must be `"sorceries"` or `"incantations"`) + `db.ItemIDToMagicParamID` → raw spell ID; unknown valid-prefix → `IssueCodeUnknownItem` warning + skip. `ApplyTemplateV2Result.SpellSlotsApplied int`. Resolver dispatch placed **after** the equipment resolver and **before** the inventory resolver; `WriteSpells` call placed **after** `vm.MapViewModelToSlot` AND **after** `slot.WriteEquipment` — critical order because the VM flush rewrites the EquippedSpells region. Spells coexist freely with all other sections; no combo restrictions. Bindings regen (`frontend/wailsjs/go/models.ts` gains `spellSlotsApplied` + `spellSlotsPresent`; runtime files mode-bit flip only).
- ✅ **Shipped 2026-06-02 (Phase 7d.4)** — Frontend UI for spells. `V2_APPLY_SUPPORTED_SECTIONS` in `ImportTemplatePreviewModal.tsx` extended with `'spells'`; new `<div data-testid="import-preview-spell-slots">` row mirroring the equipment row; disabled-reason tooltip widened. `v2HasApplyableSections` in `TemplateLibraryModal.tsx` ORs in `selectedSections.includes('spells')`; library sections row renders `"spells"` verbatim through the existing `selectedSections.join(', ')` path. `TemplatesShellModal.tsx` unchanged — spells do not need a session. **`CreateTemplateV2Modal.tsx` intentionally untouched** — see Phase 7d.4b. Manual validation 2026-06-02 user-confirmed `manual OK`: Test A (full 14-slot loadout, 6 occupied + 8 explicit clear, `selection.spells: true`) and Test B (partial leave-unchanged, per-field selection of spell1/spell2/spell3 only, slots 4–14 retain pre-apply state) both passed end-to-end through Import preview → Apply → Save.
- ✅ **Shipped 2026-07-28 (Phase 8H — items summary fix)** — the import preview `Summary` counters (`inventoryItems`, `storageItems`, `weapons`, `armor`, `talismans`, `stackables`, `aowAssignments`) now derive from `sections.items` when a template ships v2 items instead of legacy `inventory.workspace`. Single shared `summarizeItemsSection` helper in `import.go`: container membership comes from `TemplateItemEntryV2.Location` — the SSOT — never from `inventoryLayout` / `storageLayout` (those describe ordering only); `location=both` counts the entry in both containers; category (`melee_armaments`/`ranged_and_catalysts`/`shields` → weapons, `head`/`chest`/`arms`/`legs` → armor, `talismans` → talismans, else stackables) and `ashOfWarItemID` are counted once per entry. Legacy `inventory.workspace` keeps priority and its historical counts; the two formats are never summed. `library.go::countInventoryItems` / `countStorageItems` reuse the same helper as a fallback, so `SaveTemplate` / `RebuildIndex` produce correct `LibraryTemplateEntry` counts for items-only templates (no `LibraryIndexVersion` bump — the DTO shape is unchanged). Frontend: `ImportTemplatePreviewModal.tsx` drops the stale "Apply / import flow lands in a later phase" copy for the clean-report note (now just "Template validated cleanly."), refreshes the read-only header comment, and gates the Apply-with-overrides weapon hint on `summary.weapons > 0` (armor/talisman/stackable-only item templates no longer show it) with copy scoped to "newly added weapons". No schema, apply-behaviour, or Wails-binding change. `sections.equipment` / `sections.spells` remain loadout references and are intentionally excluded from these item counters (their `EquipmentSlotsPresent` / `SpellSlotsPresent` surfaces are unchanged).
- ✅ **Shipped 2026-07-29 (Phase 7d.4b)** — Create-from-character export of `sections.equipment` and `sections.spells` from a loaded save (`CreateTemplateV2Modal` checkboxes + `BuildTemplateV2ExportOptions` wiring). Both sections come from one deep slot snapshot; empty supported slots export as explicit clears; equipment covers up to 18 supported slots (6 weapon / 4 ammo / 4 armor / active talisman1..4, locked talisman slots and talisman5 excluded), while spells exports the 10 player-visible slots normally or 12 while Moon of Nokstella is equipped (the two remaining physical save records are not exposed); equipment is disjoint from items/layout in a single export but combines freely with profile/stats/spells; Preview → Save to Library preserves the exact canonical JSON; equipment/spells apply needs no Sort Order session. See §17a.2 "Phase 7d.4b" for the full contract.
- Lifting the `equipment + inventory.workspace` combo restriction — optional future Phase 7b.2 (requires either auto-commit of the workspace or a workspace-backed equipment model).
- EquippedGreatRune (slot 10) through the template path — out of scope across the Phase 7 family; the existing `SyncPlayerToData` path remains the only writer.
- Appearance preset apply through the template surface — gated by Phase 8 (the underlying `app_appearance.go::ApplyPresetToCharacter` writer already exists, but no apply layer routes the template through it yet).
- Multi-character pack flow — gated by Phase 10.

Phase 8+ work remains design-only in this document. Each phase requires a separate user approval before implementation per the workflow in `~/.claude/CLAUDE.md`.

---

## 18. Open decisions intentionally deferred

The following decisions are intentionally not resolved by this document. Each requires a separate, explicit user approval before the corresponding phase begins.

1. **YAML library choice** (likely `gopkg.in/yaml.v3` decoded strictly into typed structs).
2. **Source-of-truth strategy across JSON + YAML** (single Go struct with both `json:` and `yaml:` tags vs separate DTOs).
3. **`sessionID` plumbing for the sidebar surface** (lift to App.tsx, lighter-weight session-less library modal, or context).
4. **Final list of v2 section keys and their canonical names** (e.g. `sections.profile` vs `sections.character.profile`).
5. ~~**Exact body-size cap for URL import**~~ — **decided 2026-05-31 at Phase 9 implementation: 1 MiB (`1 << 20`)**, exported as `templates.URLImportMaxBodyBytes`.
6. ~~**Exact request/idle timeouts for URL import**~~ — **decided 2026-05-31 at Phase 9 implementation: total 10 s, idle / TLS / header / dial 5 s each**, exported as `templates.URLImportTotalTimeout` and `templates.URLImportIdleTimeout`.
7. **`selection` granularity for per-spell / per-talisman lists** (boolean shortcut vs explicit list).
8. **Equipment referential integrity default policy** (warn-and-skip vs opt-in auto-add).
9. **Talisman slot count clamping policy** (refuse if Pouch upgrade insufficient vs clamp + warning).
10. **Disposition of the existing `Export Template ▾` dropdown** after the sidebar surface ships (retain / remove / redirect).
11. **`replace-*` modes for v2** — out of scope for first iteration; whether to ship in a later phase is a separate decision.
12. **Auto-rebuild of `_index.bak.json` snapshot** before `RebuildIndex` — optional later hardening.
13. **PvP / progression named modules in templates** — whether to ever ship and which modules to include.
14. **Multi-character pack mapping UI conventions** — full design deferred to its own phase.
15. **Whether v2-only fields require an `appVersion` minimum gate** (e.g. tag a section with the minimum app version that supports it).
16. **PS4 ↔ PC parity test policy** for new apply phases (proposed: every code-touching phase must keep both round-trip tests green).

---

## 19. Cross-references

- [55-build-template](55-build-template.md) — implemented baseline (v1 schema, exporter, preview, apply, library).
- [54-ash-of-war](54-ash-of-war.md) — AoW sentinels, fail-closed compat, write paths.
- [37-character-presets](37-character-presets.md) — a separate, character-stat-focused mechanism; not the same as Templates.
- [03-gaitem-map](03-gaitem-map.md) — GaItem model; handle semantics excluded from public YAML.
- [06-equipment](06-equipment.md) — equipment slot model; read-only Equipment write API today.
- [07-inventory](07-inventory.md), [10-storage](10-storage.md) — inventory / storage section model.
- [35-gaitem-allocator-invariants](35-gaitem-allocator-invariants.md) — allocator invariants relevant to apply.
- [43-transactional-item-adding](43-transactional-item-adding.md) — Add Items pipeline, pre-flight + snapshot + post-mutation validation pattern reused by `TemplateApplyPlan`.
- [50-item-companion-flags](50-item-companion-flags.md) — implicit POST-FLAGS contract preserved by apply.
- [52-acquisition-sort-stride2](52-acquisition-sort-stride2.md) — why absolute acquisition indices stay out of templates.
- [48-pvp-ready-modular-presets](48-pvp-ready-modular-presets.md) — named-module pattern for any future progression effects in templates.

---

## 20. Sources

- Existing baseline doc: `spec/55-build-template.md`.
- Existing code (informational, no change in this turn): `backend/templates/{schema,export,import,library}.go`, `app_templates.go`, `frontend/src/components/templates/`, `frontend/src/components/SortOrderTab.tsx`, `frontend/src/App.tsx`.
- Apply-side dependencies (informational): `backend/editor/{session,workspace,add,weapon,save}.go`, `backend/core/{inventory_index_repair,save_manager,writer,backup}.go`, `app_save_integrity.go`, `app.go::SaveCharacter`, `app_appearance.go::ApplyPresetToCharacter`, `app_pvp.go::ApplyPvPPreparation`.
- DB references (informational): `backend/db/db.go::{GetItemDataFuzzy,InfuseTypes,IsAshOfWarCompatibleWithWeapon}`, `backend/db/data/{types,weapon_gem_mount,aow_compat}.go`.
- Workflow constraints: `~/.claude/CLAUDE.md` (global), `.claude/CLAUDE.md` (project).
