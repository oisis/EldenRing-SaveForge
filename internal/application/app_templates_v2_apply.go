package application

import (
	"fmt"
	"sort"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
	"github.com/oisis/EldenRing-SaveForge/backend/db"
	"github.com/oisis/EldenRing-SaveForge/backend/editor"
	"github.com/oisis/EldenRing-SaveForge/backend/templates"
	"github.com/oisis/EldenRing-SaveForge/backend/vm"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// ApplyTemplateV2Options controls how a v2 template applies to a character.
// Mode is a forward-compat string; Phase 5A only accepts "append" (the
// default and only mode). Replace / merge modes are intentionally rejected
// until later phases ship the corresponding semantics.
//
// Phase 7a — SessionID. When the v2 template's selection nominates
// inventory.workspace, the caller MUST provide the ID of an active
// Inventory Edit Session that targets the same charIdx. The apply path
// resolves the session via App.acquireSession (long-lived per-session
// mutex held across the workspace mutation) and rolls the workspace
// snapshot back on any error. Profile/stats-only applies ignore the
// field — passing it for a non-inventory template is accepted silently
// so the frontend may unconditionally send the active session ID.
//
// Phase 7a.2 — WeaponLevelOverride. Optional apply-time runtime override
// of upgrade levels for weapons added by the inventory.workspace section.
// Reuses the v1 WeaponLevelOverride type and validateWeaponLevelOverride
// pre-check verbatim. Threaded into applyTemplateItemsToWorkspace for
// both inventory and storage containers. Profile/stats-only templates
// silently ignore a structurally valid override (no items → no-op).
type ApplyTemplateV2Options struct {
	Mode                string               `json:"mode,omitempty"`
	SessionID           string               `json:"sessionID,omitempty"`
	WeaponLevelOverride *WeaponLevelOverride `json:"weaponLevelOverride,omitempty"`

	// DeriveLevelFromStats marks the Apply-with-overrides path. When true
	// the backend ignores any profile.level in the template, derives the
	// level from the eight effective final stats (current character value
	// for an unselected stat, override value for a selected one) via
	// vm.RecalculateLevel, and runs class-aware stat / level / Soul Memory
	// consistency validation before mutating. Direct Apply (false) keeps
	// the legacy contract: manual profile.level is honoured, no new
	// validation runs. Runtime-only; never persisted in a schema template.
	DeriveLevelFromStats bool `json:"deriveLevelFromStats,omitempty"`

	// ClassOverride is the Apply-with-overrides runtime selection of the
	// character's starting class. Runtime-only and distinct from the
	// skipped-by-design sections.profile.class. ClassID 0 (Vagabond) is a
	// valid value, so the pointer — not a zero sentinel — signals "no class
	// override". A non-nil override with an unknown ClassID is rejected
	// fail-closed before any mutation.
	ClassOverride *ClassOverride `json:"classOverride,omitempty"`

	// Direct writes every selected section straight into the character as one
	// undoable change, without a Sort Order session. See
	// applyBuildTemplateDirect.
	Direct bool `json:"direct,omitempty"`

	// ReplaceItems is the user's explicit choice to make a container match the
	// template: build items the template does not list are removed from every
	// container whose layout the template carries. Direct only. A template can
	// never request this by itself.
	ReplaceItems bool `json:"replaceItems,omitempty"`
}

// ClassOverride carries the runtime class selection for the
// Apply-with-overrides path. ClassID is matched exactly against
// db.StartingClasses — no fuzzy / case-insensitive string resolution.
type ClassOverride struct {
	ClassID uint8 `json:"classID"`
}

// ApplyTemplateV2Result is the dual-purpose return of
// ApplyBuildTemplateV2ToCharacterJSON. It mirrors the
// (Preview, Applied) shape used by the v1 workspace apply path so the
// frontend can render either an error report or a success summary from a
// single struct.
//
// CharIndex echoes the target slot so the UI can correlate the result
// even when the apply was rejected before mutation. AppliedFields /
// SkippedFields list canonical paths ("profile.level", "stats.vigor")
// in a stable order — see profileApplyOrder / statsApplyOrder. Character
// is the freshly-mapped post-apply ViewModel; it is nil on failure.
type ApplyTemplateV2Result struct {
	Preview       templates.ImportPreviewReport `json:"preview"`
	Applied       bool                          `json:"applied"`
	CharIndex     int                           `json:"charIndex"`
	AppliedFields []string                      `json:"appliedFields"`
	SkippedFields []string                      `json:"skippedFields"`
	Character     *vm.CharacterViewModel        `json:"character,omitempty"`

	// Phase 7a — inventory.workspace apply counters. Populated only
	// when sections.inventory.workspace was actually applied (selection
	// present + active session). Profile/stats-only applies leave both
	// counters at zero. Workspace is the post-apply snapshot of the
	// active session; nil when no workspace mutation happened.
	InventoryItemsApplied int `json:"inventoryItemsApplied"`
	StorageItemsApplied   int `json:"storageItemsApplied"`
	// ItemsRemoved counts the records a direct replace removed.
	ItemsRemoved int                                `json:"itemsRemoved"`
	Workspace    *editor.InventoryWorkspaceSnapshot `json:"workspace,omitempty"`

	// Phase 7b.1 — equipment apply counter. Number of ChrAsmEquipment
	// slots actually written to slot.Data by SaveSlot.WriteEquipment.
	// Slots reported as not-in-inventory warnings are NOT counted; the
	// counter reflects successful writer dispatch only.
	EquipmentSlotsApplied int `json:"equipmentSlotsApplied"`

	// Phase 7d.3 — spells apply counter. Number of EquippedSpells slots
	// actually written to slot.Data by SaveSlot.WriteSpells. Slots
	// downgraded to warnings (unknown spell ID, wrong prefix) are NOT
	// counted; the counter reflects successful writer dispatch only.
	SpellSlotsApplied int `json:"spellSlotsApplied"`

	// Phase 8E.1 — v2 layout apply counters (reorderOnly mode). Each
	// counter reflects the number of LayoutEntry rows that produced a
	// live match in the corresponding container. Sparse, missing and
	// ambiguous entries surface as warnings on Preview and do NOT inflate
	// these counters. Extras (live items not referenced by the layout)
	// are preserved + appended; their count lands in the
	// *ExtrasPreserved fields. Zero in every field when no layout
	// section was applied.
	LayoutInventoryEntriesApplied  int `json:"layoutInventoryEntriesApplied"`
	LayoutStorageEntriesApplied    int `json:"layoutStorageEntriesApplied"`
	LayoutInventoryEntriesMissing  int `json:"layoutInventoryEntriesMissing"`
	LayoutStorageEntriesMissing    int `json:"layoutStorageEntriesMissing"`
	LayoutInventoryExtrasPreserved int `json:"layoutInventoryExtrasPreserved"`
	LayoutStorageExtrasPreserved   int `json:"layoutStorageExtrasPreserved"`
}

// Canonical apply ordering. Defined once so the AppliedFields /
// SkippedFields lists on the wire are deterministic regardless of source
// map iteration. New v2 sections (equipment, spells, ...) slot in after
// stats when their phases ship.
var (
	profileApplyOrder = []string{
		"name",
		"level",
		"runes",
		"soulMemory",
		"clearCount",
		"scadutreeBlessing",
		"shadowRealmBlessing",
		"talismanSlots",
		"memoryStones",
	}
	statsApplyOrder = []string{
		"vigor",
		"mind",
		"endurance",
		"strength",
		"dexterity",
		"intelligence",
		"faith",
		"arcane",
	}
)

// ApplyBuildTemplateV2ToCharacterJSON parses a schema v2 build template
// and applies its profile / stats sections to slot charIdx of the loaded
// save. Mutation is RAM-only — the user still has to call WriteSave to
// persist to disk, matching SaveCharacter semantics.
//
// Phase 5A scope (see spec/56 §17a and the Phase 5 preflight):
//   - only sections.profile and sections.stats are applied;
//   - sections.inventory.workspace is rejected (Phase 5 carves it out);
//   - profile.class is intentionally selected-but-skipped — no confirmed
//     reverse mapping from display name to class ID yet; the field lands
//     in SkippedFields and slot.Player.Class is not modified;
//   - equipment / equipped talismans / spell loadout / appearance / URL
//     import / multi-character pack remain unsupported.
//
// Locking and side effects mirror SaveCharacter as closely as possible:
//   - saveMu.RLock for the lifetime of the call;
//   - editSessionsMu (short) to detect an inventory edit session on the
//     same character — if present, the apply is rejected (the caller is
//     asked to close the session) rather than racing the session's
//     workspace snapshot;
//   - slotMu[charIdx].Lock for the mutation;
//   - core.SnapshotSlot before mutation; core.RestoreSlot on failure;
//   - pushUndoLocked(charIdx) so the standard Undo button reverts the
//     apply;
//   - NG+ event flags 50..57 are synchronised to slot.Player.ClearCount
//     ONLY when profile.clearCount actually landed;
//   - ProfileSummaries[charIdx].Level / CharacterName is updated ONLY
//     when profile.level / profile.name actually landed.
//
// Failure model mirrors applyBuildTemplateToWorkspaceFromJSON: parse /
// schema / scope / validation errors return
// (ApplyTemplateV2Result{Applied:false, Preview:{Errors}}, nil error).
// Infrastructure failures (no save loaded, invalid character index,
// internal VM mapping crash) return non-nil error.
func (a *App) ApplyBuildTemplateV2ToCharacterJSON(charIdx int, jsonText string, opts ApplyTemplateV2Options) (ApplyTemplateV2Result, error) {
	if opts.Direct {
		return a.applyBuildTemplateDirect(charIdx, jsonText, opts)
	}
	mode := opts.Mode
	if mode == "" {
		mode = "append"
	}
	if mode != "append" {
		return ApplyTemplateV2Result{
			CharIndex: charIdx,
			Preview:   singleErrorPreview(templates.IssueCodeUnknownMode, fmt.Sprintf("ApplyBuildTemplateV2: unsupported import mode %q (Phase 5A only ships %q)", mode, "append")),
			Applied:   false,
		}, nil
	}

	// Phase 7a.2 — weaponLevelOverride structural validation. Mirrors v1
	// applyBuildTemplateToWorkspaceFromJSON: runs BEFORE acquireSession /
	// snapshot / mutation so a broken request bounces with zero side
	// effects. Out-of-range positive values pass here and are clamped by
	// editor.ClampUpgrade later, surfacing as warnings.
	if err := validateWeaponLevelOverride(opts.WeaponLevelOverride); err != nil {
		return ApplyTemplateV2Result{
			CharIndex: charIdx,
			Preview:   singleErrorPreview(templates.IssueCodeStructureInvalid, err.Error()),
			Applied:   false,
		}, nil
	}

	a.saveMu.RLock()
	defer a.saveMu.RUnlock()
	if a.save == nil {
		return ApplyTemplateV2Result{CharIndex: charIdx}, fmt.Errorf("no save loaded")
	}
	if charIdx < 0 || charIdx >= len(a.save.Slots) {
		return ApplyTemplateV2Result{CharIndex: charIdx}, fmt.Errorf("invalid character index %d", charIdx)
	}

	tpl, err := templates.ParseBuildTemplateJSON([]byte(jsonText))
	if err != nil {
		return ApplyTemplateV2Result{
			CharIndex: charIdx,
			Preview:   singleErrorPreview(templates.IssueCodeStructureInvalid, err.Error()),
			Applied:   false,
		}, nil
	}

	if tpl.Version == 1 {
		return ApplyTemplateV2Result{
			CharIndex: charIdx,
			Preview:   singleErrorPreview(templates.IssueCodeStructureInvalid, "this endpoint accepts schema v2 templates only; schema v1 payloads are supported only via ApplyBuildTemplateFromLibrary for already-stored library entries"),
			Applied:   false,
		}, nil
	}
	if tpl.Version != 2 {
		return ApplyTemplateV2Result{
			CharIndex: charIdx,
			Preview:   singleErrorPreview(templates.IssueCodeSchemaInvalid, fmt.Sprintf("ApplyBuildTemplateV2: unsupported schema version %d (Phase 5A only accepts version 2)", tpl.Version)),
			Applied:   false,
		}, nil
	}

	// PreviewBuildTemplateImport runs ValidateBuildTemplate + per-item
	// preview. It is v2-aware (Summary.SelectedSections,
	// ProfileFieldsPresent, StatFieldsPresent populated; v1 InventoryWorkspace
	// preview skipped when the section is nil).
	report := templates.PreviewBuildTemplateImport(tpl, templates.ImportPreviewOptions{Mode: mode})
	if !report.OK {
		return ApplyTemplateV2Result{
			CharIndex: charIdx,
			Preview:   report,
			Applied:   false,
		}, nil
	}

	hasProfile := tpl.Selection != nil && tpl.Selection.Profile.HasAny()
	hasStats := tpl.Selection != nil && tpl.Selection.Stats.HasAny()
	hasInventory := tpl.Selection != nil && tpl.Selection.InventoryWorkspace.HasAny()
	hasEquipment := tpl.Selection != nil && tpl.Selection.Equipment.HasAny()
	hasSpells := tpl.Selection != nil && tpl.Selection.Spells.HasAny()
	// Phase 8D.1 — v2 items / layout selection.
	hasItems := tpl.Selection != nil && tpl.Selection.Items.HasAny()
	hasInvLayout := tpl.Selection != nil && tpl.Selection.InventoryLayout.HasAny()
	hasStoLayout := tpl.Selection != nil && tpl.Selection.StorageLayout.HasAny()
	if !hasProfile && !hasStats && !hasInventory && !hasEquipment && !hasSpells && !hasItems && !hasInvLayout && !hasStoLayout {
		// ValidateBuildTemplate already rejects an empty selection
		// (HasAnySelected == false) — this branch defends against future
		// validator drift. Phase 8E.1 layout-only selection (inventoryLayout
		// or storageLayout without items) is an accepted apply target —
		// the layout reorders the existing workspace against entries
		// declared in sections.items.
		report.OK = false
		report.Errors = append(report.Errors, templates.ImportPreviewIssue{
			Severity: "error",
			Code:     templates.IssueCodeStructureInvalid,
			Message:  "schema v2 template selects no applyable section (profile / stats / inventory.workspace / equipment / spells / items / inventoryLayout / storageLayout)",
		})
		return ApplyTemplateV2Result{
			CharIndex: charIdx,
			Preview:   report,
			Applied:   false,
		}, nil
	}
	if opts.ClassOverride != nil && !opts.DeriveLevelFromStats {
		report.OK = false
		report.Errors = append(report.Errors, templates.ImportPreviewIssue{
			Severity: "error",
			Code:     templates.IssueCodeStructureInvalid,
			Message:  "class override requires deriveLevelFromStats=true",
		})
		return ApplyTemplateV2Result{
			CharIndex: charIdx,
			Preview:   report,
			Applied:   false,
		}, nil
	}

	// Phase 7b.1 — hard reject equipment + any Inventory-mutating section
	// (inventory.workspace / items / inventoryLayout / storageLayout) at the
	// apply boundary too. The preview already injects this error in
	// PreviewBuildTemplateImport, but the apply double-checks here so direct
	// callers of the JSON endpoint that bypass the preview cannot smuggle a
	// combo through. This guard runs before the session-required check and
	// before any slot / workspace mutation. See
	// IssueCodeEquipmentInventoryComboUnsupported for the GaMap-freshness
	// rationale.
	if conflicts := templates.EquipmentInventoryConflicts(tpl.Selection); len(conflicts) > 0 {
		report.OK = false
		report.Errors = append(report.Errors, templates.ImportPreviewIssue{
			Severity: "error",
			Code:     templates.IssueCodeEquipmentInventoryComboUnsupported,
			Message:  templates.EquipmentInventoryComboMessage(conflicts),
		})
		return ApplyTemplateV2Result{
			CharIndex: charIdx,
			Preview:   report,
			Applied:   false,
		}, nil
	}

	// Phase 8D.1 — v1 inventory.workspace + v2 items in the same
	// template is fail-closed. The two address overlapping state
	// (sess.Workspace) through different schemas; merging them in one
	// pass would silently double-add or skip depending on order. The
	// MVP applies only one of the two systems per call.
	if hasItems && hasInventory {
		report.OK = false
		report.Errors = append(report.Errors, templates.ImportPreviewIssue{
			Severity: "error",
			Code:     templates.IssueCodeItemsV1V2Mix,
			Message:  "schema v2 sections.items cannot be applied together with v1 sections.inventory.workspace in the same template (Phase 8D.1 limitation).",
		})
		return ApplyTemplateV2Result{
			CharIndex: charIdx,
			Preview:   report,
			Applied:   false,
		}, nil
	}

	// Phase 8D.1 — items apply mode gate. Phase 8D.1 only ships
	// addMissing; tpl.ApplyOptions.Items==nil defaults to addMissing
	// when items selection is present. Any other mode (merge,
	// updateExisting, replace) is rejected before mutation.
	if hasItems {
		mode := templates.ItemApplyModeAddMissing
		if tpl.ApplyOptions != nil && tpl.ApplyOptions.Items != nil && tpl.ApplyOptions.Items.Mode != "" {
			mode = tpl.ApplyOptions.Items.Mode
		}
		if mode != templates.ItemApplyModeAddMissing {
			report.OK = false
			report.Errors = append(report.Errors, templates.ImportPreviewIssue{
				Severity: "error",
				Code:     templates.IssueCodeItemsModeUnsupported,
				Message:  fmt.Sprintf("schema v2 sections.items mode %q is not supported in Phase 8D.1 (only addMissing).", mode),
			})
			return ApplyTemplateV2Result{
				CharIndex: charIdx,
				Preview:   report,
				Applied:   false,
			}, nil
		}
	}

	// Phase 7a — v2 inventory.workspace session gating.
	//
	// Mode A: hasInventory=false → preserve the Phase 5 behaviour. An
	// active session for this character is a CONFLICT (we would race
	// it), so we refuse fast with the existing "close the session"
	// hint. opts.SessionID is silently ignored — the frontend may pass
	// it speculatively whenever a session happens to exist.
	//
	// Mode B: hasInventory=true → the apply REQUIRES a matching active
	// session. Empty SessionID → hard reject (IssueCodeInventorySessionRequired).
	// Unknown ID, closed session, or session targeting a different
	// character → hard reject (IssueCodeInventorySessionInvalid). On
	// success, sess.Acquire() returns with the per-session mutex held;
	// we defer Unlock so every error path releases it.
	//
	// Lock order matches SaveInventoryWorkspaceChanges:
	//   saveMu.RLock (already held) → editSessionsMu (short) →
	//   sess.mu (long, via acquireSession) → slotMu[charIdx].
	// Phase 8D.1 — hasItems shares the session-required path with
	// hasInventory. Both write into sess.Workspace; both need the same
	// "open the Sort Order workspace first" guard.
	//
	// Phase 8E.1 — hasInvLayout / hasStoLayout also write into
	// sess.Workspace (EditableItem.Position only). They join the same
	// session-required path so layout-only apply is gated by the Sort
	// Order workspace just like items addMissing.
	needsSession := hasInventory || hasItems || hasInvLayout || hasStoLayout
	var sess *editor.InventoryEditSession
	if needsSession {
		if opts.SessionID == "" {
			report.OK = false
			report.Errors = append(report.Errors, templates.ImportPreviewIssue{
				Severity: "error",
				Code:     templates.IssueCodeInventorySessionRequired,
				Message:  "Open the Sort Order workspace before applying inventory / items templates.",
			})
			return ApplyTemplateV2Result{CharIndex: charIdx, Preview: report, Applied: false}, nil
		}
		s, err := a.acquireSession(opts.SessionID)
		if err != nil {
			report.OK = false
			report.Errors = append(report.Errors, templates.ImportPreviewIssue{
				Severity: "error",
				Code:     templates.IssueCodeInventorySessionInvalid,
				Message:  fmt.Sprintf("inventory edit session %q is not active; reopen the Sort Order workspace.", opts.SessionID),
			})
			return ApplyTemplateV2Result{CharIndex: charIdx, Preview: report, Applied: false}, nil
		}
		if s.CharacterIndex != charIdx {
			s.Unlock()
			report.OK = false
			report.Errors = append(report.Errors, templates.ImportPreviewIssue{
				Severity: "error",
				Code:     templates.IssueCodeInventorySessionInvalid,
				Message:  fmt.Sprintf("inventory edit session %q targets character slot %d, not slot %d.", opts.SessionID, s.CharacterIndex+1, charIdx+1),
			})
			return ApplyTemplateV2Result{CharIndex: charIdx, Preview: report, Applied: false}, nil
		}
		sess = s
		defer sess.Unlock()
	} else {
		// Edit session conflict — short read on the registry lock so the
		// rejection happens before we take slotMu and the caller sees a
		// fast, clear error.
		a.editSessionsMu.Lock()
		_, sessionConflict := a.editSessionByChar[charIdx]
		a.editSessionsMu.Unlock()
		if sessionConflict {
			report.OK = false
			report.Errors = append(report.Errors, templates.ImportPreviewIssue{
				Severity: "error",
				Code:     templates.IssueCodeStructureInvalid,
				Message:  fmt.Sprintf("close the inventory edit session for slot %d before applying a schema v2 character template", charIdx),
			})
			return ApplyTemplateV2Result{
				CharIndex: charIdx,
				Preview:   report,
				Applied:   false,
			}, nil
		}
	}

	a.slotMu[charIdx].Lock()
	defer a.slotMu[charIdx].Unlock()

	if !a.save.ActiveSlots[charIdx] {
		report.OK = false
		report.Errors = append(report.Errors, templates.ImportPreviewIssue{
			Severity: "error",
			Code:     templates.IssueCodeStructureInvalid,
			Message:  fmt.Sprintf("character slot %d is inactive", charIdx),
		})
		return ApplyTemplateV2Result{
			CharIndex: charIdx,
			Preview:   report,
			Applied:   false,
		}, nil
	}

	slot := &a.save.Slots[charIdx]
	snapshot := core.SnapshotSlot(slot)
	// A session that is current now stays current after this apply's own slot
	// writes; an already stale one must keep being refused on save.
	sessionCurrent := needsSession && sess.BaseRevision == editor.ComputeBaseRevision(slot)
	profileSummarySnapshot := a.save.ProfileSummaries[charIdx]

	// Phase 7a — workspace snapshot for atomic rollback in the
	// mixed-apply case. Only taken when the apply will touch the
	// workspace; otherwise we keep the profile/stats-only fast path
	// allocation-free. The session lock is already held above.
	//
	// Phase 8D.1 — hasItems also touches sess.Workspace, so the same
	// backup gate covers both v1 inventory.workspace and v2 items
	// apply paths.
	var workspaceBackup editor.InventoryWorkspaceSnapshot
	if needsSession {
		workspaceBackup = deepCopySnapshot(sess.Workspace)
	}

	// rollbackBoth restores both slot bytes and (when held) the
	// workspace snapshot. Used by every error exit below so a partial
	// profile/stats write never leaves the workspace dirty, and a
	// partial inventory / items write never leaves slot.Data modified.
	rollbackBoth := func() {
		core.RestoreSlot(slot, snapshot)
		a.save.ProfileSummaries[charIdx] = profileSummarySnapshot
		if needsSession {
			sess.Workspace = workspaceBackup
		}
	}

	// Phase 7a — capacity preflight for inventory.workspace BEFORE any
	// mutation. Mirrors the v1 applyBuildTemplateToWorkspaceFromJSON guard so
	// a "would not fit" diagnosis surfaces as a preview error without
	// touching either snapshot.
	if hasInventory {
		sec := tpl.Sections.InventoryWorkspace
		if sec != nil {
			if capacityIssues := capacityPreflight(sess.Workspace, sec); len(capacityIssues) > 0 {
				report.Errors = append(report.Errors, capacityIssues...)
				report.OK = false
				return ApplyTemplateV2Result{
					CharIndex: charIdx,
					Preview:   report,
					Applied:   false,
				}, nil
			}
		}
	}

	// Phase 8E.1 — resolve layout apply mode per container BEFORE any
	// mutation. The resolver maps tpl.ApplyOptions.{InventoryLayout,
	// StorageLayout} into one of three outcomes:
	//   - run (reorderOnly or nil/empty default): the layout will reorder
	//     workspace items after the items addMissing step (if any).
	//   - silent skip (ignore): no warning, layout dropped.
	//   - reject (append / replace / unknown): surface
	//     layout_mode_unsupported warning, layout dropped.
	// The resolver runs even when items are being applied so the user
	// always sees the unsupported-mode warning, regardless of whether
	// items succeeded.
	runInventoryLayout, runStorageLayout := false, false
	if hasInvLayout {
		var invOpts *templates.LayoutApplyOptions
		if tpl.ApplyOptions != nil {
			invOpts = tpl.ApplyOptions.InventoryLayout
		}
		outcome, resolvedMode := resolveV2LayoutMode(invOpts)
		switch outcome {
		case v2LayoutModeRun:
			runInventoryLayout = true
		case v2LayoutModeSkipReject:
			report.Warnings = append(report.Warnings, templates.ImportPreviewIssue{
				Severity:  "warning",
				Code:      templates.IssueCodeLayoutModeUnsupported,
				Container: templates.ContainerInventory,
				Message: fmt.Sprintf("applyOptions.inventoryLayout.mode=%q is not supported in Phase 8E.1 (only reorderOnly); inventoryLayout skipped.",
					resolvedMode),
			})
		}
	}
	if hasStoLayout {
		var stoOpts *templates.LayoutApplyOptions
		if tpl.ApplyOptions != nil {
			stoOpts = tpl.ApplyOptions.StorageLayout
		}
		outcome, resolvedMode := resolveV2LayoutMode(stoOpts)
		switch outcome {
		case v2LayoutModeRun:
			runStorageLayout = true
		case v2LayoutModeSkipReject:
			report.Warnings = append(report.Warnings, templates.ImportPreviewIssue{
				Severity:  "warning",
				Code:      templates.IssueCodeLayoutModeUnsupported,
				Container: templates.ContainerStorage,
				Message: fmt.Sprintf("applyOptions.storageLayout.mode=%q is not supported in Phase 8E.1 (only reorderOnly); storageLayout skipped.",
					resolvedMode),
			})
		}
	}

	// Phase 8D.1 — informational warning for the runtime override clash.
	// The template's applyOptions.weaponLevelOverride is dropped silently
	// (Phase 8D.1 only honours opts.WeaponLevelOverride); single warning.
	if hasItems {
		if tpl.ApplyOptions != nil && tpl.ApplyOptions.WeaponLevelOverride != nil {
			report.Warnings = append(report.Warnings, templates.ImportPreviewIssue{
				Severity: "warning",
				Code:     templates.IssueCodeItemsTemplateOverrideIgnored,
				Message:  "applyOptions.weaponLevelOverride is present but Phase 8D.1 only honours the runtime weapon level override; template option ignored.",
			})
		}
	}

	// Phase 8D.1 — plan v2 items additions and preflight capacity
	// BEFORE any mutation. Planning is the same data the apply step
	// consumes; preflight runs against snap.{Inventory,Storage}Items
	// plus planned counts plus pre-existing pass-through records so a
	// "would not fit" diagnosis surfaces without touching the
	// workspace.
	var itemsPlans []v2ItemsPlannedAdd
	var itemsPlanWarnings []templates.ImportPreviewIssue
	if hasItems && tpl.Sections.Items != nil {
		itemsPlans, itemsPlanWarnings = planV2ItemsAddMissing(sess.Workspace, tpl.Sections.Items.Entries)
		invPlanned, stoPlanned := 0, 0
		for _, p := range itemsPlans {
			if p.Container == editor.ContainerStorage {
				stoPlanned++
			} else {
				invPlanned++
			}
		}
		if issues := capacityPreflightV2Items(sess.Workspace, invPlanned, stoPlanned); len(issues) > 0 {
			report.Errors = append(report.Errors, issues...)
			report.OK = false
			return ApplyTemplateV2Result{
				CharIndex: charIdx,
				Preview:   report,
				Applied:   false,
			}, nil
		}
	}

	charVM, err := vm.MapParsedSlotToVM(slot)
	if err != nil {
		rollbackBoth()
		return ApplyTemplateV2Result{CharIndex: charIdx, Preview: report, Applied: false}, fmt.Errorf("ApplyBuildTemplateV2: map slot to VM: %w", err)
	}

	var applied, skipped []string
	if hasProfile {
		ap, sk := applyTemplateV2ProfileToVM(charVM, tpl.Selection.Profile, tpl.Sections.Profile)
		applied = append(applied, ap...)
		skipped = append(skipped, sk...)
	}
	if hasStats {
		ap, sk := applyTemplateV2StatsToVM(charVM, tpl.Selection.Stats, tpl.Sections.Stats)
		applied = append(applied, ap...)
		skipped = append(skipped, sk...)
	}

	// Apply-with-overrides runtime preflight: class override + level derived
	// from the eight effective final stats + class-aware validation. Runs on
	// charVM only (no slot / workspace mutation yet) so any rejection returns
	// a clean preview error with zero side effects — before pushUndoLocked
	// and before the first slot/workspace write, preserving atomicity.
	//
	// Ordering (see spec/56 §17b): resolve class → fail-closed class-minimum
	// stat check → RecalculateLevel → consistency validation → Soul Memory
	// minimum. Direct Apply (DeriveLevelFromStats=false, ClassOverride=nil)
	// skips this block entirely and keeps the legacy contract.
	applied, skipped, ok := applyClassAndLevelOverrides(charVM, opts, &report, applied, skipped)
	if !ok {
		return ApplyTemplateV2Result{CharIndex: charIdx, Preview: report, Applied: false}, nil
	}

	// Phase 7b.1 — equipment resolver runs before the inventory.workspace
	// branch. It reads slot.Inventory.CommonItems + slot.GaMap (fresh
	// from LoadSave; combo with inventory.workspace is hard-rejected
	// above so we never see a half-committed workspace here), matches
	// each EquipmentItemRef against the inventory and produces a
	// []core.EquipmentWrite batch. Missing items become warnings; the
	// resolver returns Go errors only for infrastructure failures.
	//
	// The actual SaveSlot.WriteEquipment call happens after the
	// profile/stats slot.Data mutation so the rollback snapshot taken
	// above covers any partial equipment write the same way it covers
	// partial profile/stats writes.
	var equipmentWrites []core.EquipmentWrite
	var equipmentSlotsApplied int
	if hasEquipment {
		// Talisman pouch capacity uses the EFFECTIVE final value: charVM
		// already carries profile.talismanSlots from applyTemplateV2ProfileToVM
		// above (when the same template sets it), so a template that unlocks a
		// pouch slot and equips into it in one apply resolves against the
		// post-profile capacity, not the target's pre-apply value.
		effectiveTalismanSlots := activeTalismanSlotCount(charVM.TalismanSlots)
		writes, equipWarn, equipErr := resolveEquipmentWrites(slot, effectiveTalismanSlots, tpl.Selection.Equipment, tpl.Sections.Equipment)
		if equipErr != nil {
			rollbackBoth()
			return ApplyTemplateV2Result{
				CharIndex: charIdx,
				Preview:   buildApplyErrorReport(report, fmt.Errorf("ApplyBuildTemplateV2: equipment resolver: %w", equipErr)),
				Applied:   false,
			}, nil
		}
		report.Warnings = append(report.Warnings, equipWarn...)
		if len(writes) > 0 {
			equipmentWrites = writes
			applied = append(applied, "equipment")
		}
	}

	// Phase 7d.3 — resolve spell writes ahead of the VM flush, so the
	// resolver's structural / DB-membership warnings land in the report
	// in the same pre-mutation phase as equipment. The actual
	// slot.WriteSpells call happens later, after vm.MapViewModelToSlot
	// and after slot.WriteEquipment, so spell bytes sit on top of the
	// freshest VM-flushed state.
	var spellWrites []core.SpellWrite
	var spellSlotsApplied int
	if hasSpells {
		writes, spellWarn, spellErr := resolveSpellWrites(slot, tpl.Selection.Spells, tpl.Sections.Spells)
		if spellErr != nil {
			rollbackBoth()
			return ApplyTemplateV2Result{
				CharIndex: charIdx,
				Preview:   buildApplyErrorReport(report, fmt.Errorf("ApplyBuildTemplateV2: spells resolver: %w", spellErr)),
				Applied:   false,
			}, nil
		}
		report.Warnings = append(report.Warnings, spellWarn...)
		if len(writes) > 0 {
			spellWrites = writes
			applied = append(applied, "spells")
		}
	}

	// Phase 7a — inventory.workspace apply runs against the workspace
	// snapshot through the same applyTemplateItemsToWorkspace helper
	// the v1 path uses. Phase 7a.2 threads opts.WeaponLevelOverride into
	// both container calls; a nil / disabled override is a no-op inside
	// applyTemplateItemsToWorkspace (WeaponLevelOverride.HasAny gate).
	var inventoryItemsApplied, storageItemsApplied int
	if hasInventory {
		sec := tpl.Sections.InventoryWorkspace
		if sec != nil {
			invWarn, applyErr := applyTemplateItemsToWorkspace(&sess.Workspace, sec.InventoryItems, editor.ContainerInventory, opts.WeaponLevelOverride)
			if applyErr != nil {
				rollbackBoth()
				return ApplyTemplateV2Result{
					CharIndex: charIdx,
					Preview:   buildApplyErrorReport(report, applyErr),
					Applied:   false,
				}, nil
			}
			stoWarn, applyErr := applyTemplateItemsToWorkspace(&sess.Workspace, sec.StorageItems, editor.ContainerStorage, opts.WeaponLevelOverride)
			if applyErr != nil {
				rollbackBoth()
				return ApplyTemplateV2Result{
					CharIndex: charIdx,
					Preview:   buildApplyErrorReport(report, applyErr),
					Applied:   false,
				}, nil
			}
			report.Warnings = append(report.Warnings, invWarn...)
			report.Warnings = append(report.Warnings, stoWarn...)
			inventoryItemsApplied = len(sec.InventoryItems)
			storageItemsApplied = len(sec.StorageItems)
			if inventoryItemsApplied > 0 || storageItemsApplied > 0 {
				applied = append(applied, "inventory.workspace")
			}
		}
	}

	// Phase 8D.1 — v2 items addMissing apply. Plans were built and
	// preflighted above; here we just execute them through the same
	// editor.AddItem + editor.UpdateWeapon helpers the v1 path uses,
	// then run the runtime weapon level override on every newly added
	// weapon. Skip warnings produced during planning (already-present,
	// unsupported category, "both" location, unknown location) are
	// appended to the report.
	if hasItems && tpl.Sections.Items != nil {
		report.Warnings = append(report.Warnings, itemsPlanWarnings...)
		applyRes, applyErr := executeV2ItemsPlans(&sess.Workspace, itemsPlans, opts.WeaponLevelOverride)
		if applyErr != nil {
			rollbackBoth()
			return ApplyTemplateV2Result{
				CharIndex: charIdx,
				Preview:   buildApplyErrorReport(report, applyErr),
				Applied:   false,
			}, nil
		}
		report.Warnings = append(report.Warnings, applyRes.warnings...)
		inventoryItemsApplied += applyRes.addedInventory
		storageItemsApplied += applyRes.addedStorage
		if applyRes.addedInventory+applyRes.addedStorage > 0 {
			applied = append(applied, "items")
		}
	}

	// Phase 8E.1 — v2 inventory/storage layout reorder. Runs AFTER items
	// addMissing so newly added items can participate in the layout
	// (matching uses the same identity tuple v2ItemsKeyForLive). Mutates
	// only EditableItem.Position in sess.Workspace; never adds, removes,
	// transfers, or re-attributes items. The reorder is best-effort:
	// missing / ambiguous / sparse entries surface as warnings on the
	// report but never block the apply.
	var layoutRes v2LayoutApplyResult
	if runInventoryLayout || runStorageLayout {
		layoutRes = executeV2LayoutReorder(&sess.Workspace, tpl, runInventoryLayout, runStorageLayout)
		report.Warnings = append(report.Warnings, layoutRes.warnings...)
		if layoutRes.inventoryRun {
			applied = append(applied, "inventoryLayout")
		}
		if layoutRes.storageRun {
			applied = append(applied, "storageLayout")
		}
	}

	if len(applied) == 0 {
		// Selection nominated sections but none had anything to write.
		// Workspace untouched (capacity preflight passed for empty
		// items; applyTemplateItemsToWorkspace was a no-op). Profile/
		// stats sections were nil for every selected field. No undo
		// push, no mutation — audit-clean no-op.
		return ApplyTemplateV2Result{
			CharIndex:     charIdx,
			Preview:       report,
			Applied:       false,
			AppliedFields: applied,
			SkippedFields: skipped,
		}, nil
	}

	profileOrStatsApplied := false
	for _, f := range applied {
		if f == "inventory.workspace" || f == "equipment" || f == "spells" || f == "items" ||
			f == "inventoryLayout" || f == "storageLayout" {
			continue
		}
		profileOrStatsApplied = true
		break
	}

	a.pushUndoLocked(charIdx)

	if profileOrStatsApplied {
		if err := a.writeTemplateProfile(charIdx, charVM, applied); err != nil {
			rollbackBoth()
			return ApplyTemplateV2Result{CharIndex: charIdx, Preview: report, Applied: false}, fmt.Errorf("ApplyBuildTemplateV2: %w", err)
		}
	}

	// Phase 7b.1 — equipment apply. Runs AFTER profile/stats have
	// flushed to slot.Data so any failure here is rolled back by the
	// existing core.SnapshotSlot taken at the top of the slot lock.
	// WriteEquipment writes the supported ChrAsmEquipment slots (weapons, ammo,
	// armor, and talisman1..4) directly to slot.Data; the rollback snapshot
	// covers the whole batch.
	if len(equipmentWrites) > 0 {
		if err := slot.WriteEquipment(equipmentWrites); err != nil {
			rollbackBoth()
			report.OK = false
			report.Errors = append(report.Errors, templates.ImportPreviewIssue{
				Severity: "error",
				Code:     templates.IssueCodeEquipmentSlotInvalid,
				Message:  fmt.Sprintf("equipment write rolled back: %s", err.Error()),
			})
			return ApplyTemplateV2Result{
				CharIndex: charIdx,
				Preview:   report,
				Applied:   false,
			}, nil
		}
		equipmentSlotsApplied = len(equipmentWrites)
	}

	// Phase 7d.3 — apply spell writes AFTER vm.MapViewModelToSlot
	// (which already ran above) and AFTER slot.WriteEquipment, so the
	// spell bytes land on top of fully VM-flushed + equipment-written
	// state. Any earlier placement
	// would be overwritten by MapViewModelToSlot. WriteSpells batches
	// PatchEquippedSpell with pre-validation; a non-nil error means no
	// byte was mutated.
	if len(spellWrites) > 0 {
		// Validated here so memory stones and talismans written above count.
		spellWrites, spellWarn, spellErr := filterSpellWrites(slot, spellWrites)
		report.Warnings = append(report.Warnings, spellWarn...)
		if spellErr == nil {
			spellErr = slot.WriteSpells(spellWrites)
		}
		if err := spellErr; err != nil {
			rollbackBoth()
			report.OK = false
			report.Errors = append(report.Errors, templates.ImportPreviewIssue{
				Severity: "error",
				Code:     templates.IssueCodeStructureInvalid,
				Message:  fmt.Sprintf("spell write rolled back: %s", err.Error()),
			})
			return ApplyTemplateV2Result{
				CharIndex: charIdx,
				Preview:   report,
				Applied:   false,
			}, nil
		}
		spellSlotsApplied = len(spellWrites)
	}

	// Phase 7a — mark the workspace dirty + revalidate when items
	// actually landed. Mirrors the v1 applyBuildTemplateToWorkspaceFromJSON
	// success tail so the user still commits by clicking Save changes.
	//
	// Phase 8D.1 — v2 items addMissing also counts; both v1 and v2 paths
	// share the same dirty mark.
	//
	// Phase 8E.1 — layout reorder mutates EditableItem.Position values
	// without adding items, so it also flips dirty whenever at least one
	// LayoutEntry produced a live match. The same revalidate fires so
	// the snapshot reflects the new ordering when the user saves.
	itemsLanded := inventoryItemsApplied > 0 || storageItemsApplied > 0
	layoutLanded := layoutRes.inventoryMatched > 0 || layoutRes.storageMatched > 0 ||
		layoutRes.inventoryExtras > 0 || layoutRes.storageExtras > 0
	if needsSession && (itemsLanded || layoutLanded) {
		sess.Workspace.Dirty = true
		sess.Workspace.Validation = editor.Validate(sess.Workspace)
	}

	freshVM, err := vm.MapParsedSlotToVM(slot)
	if err != nil {
		rollbackBoth()
		return ApplyTemplateV2Result{CharIndex: charIdx, Preview: report, Applied: false}, fmt.Errorf("ApplyBuildTemplateV2: re-read VM: %w", err)
	}

	result := ApplyTemplateV2Result{
		CharIndex:                      charIdx,
		Preview:                        report,
		Applied:                        true,
		AppliedFields:                  applied,
		SkippedFields:                  skipped,
		Character:                      freshVM,
		InventoryItemsApplied:          inventoryItemsApplied,
		SpellSlotsApplied:              spellSlotsApplied,
		StorageItemsApplied:            storageItemsApplied,
		EquipmentSlotsApplied:          equipmentSlotsApplied,
		LayoutInventoryEntriesApplied:  layoutRes.inventoryMatched,
		LayoutStorageEntriesApplied:    layoutRes.storageMatched,
		LayoutInventoryEntriesMissing:  layoutRes.inventoryMissing,
		LayoutStorageEntriesMissing:    layoutRes.storageMissing,
		LayoutInventoryExtrasPreserved: layoutRes.inventoryExtras,
		LayoutStorageExtrasPreserved:   layoutRes.storageExtras,
	}
	if needsSession {
		if sessionCurrent {
			sess.BaseRevision = editor.ComputeBaseRevision(slot)
		}
		ws := sess.Workspace
		result.Workspace = &ws
	}
	return result, nil
}

// applyClassAndLevelOverrides runs the Apply-with-overrides preflight on charVM.
// ok=false means report carries the reason and nothing may be written.
func applyClassAndLevelOverrides(charVM *vm.CharacterViewModel, opts ApplyTemplateV2Options, report *templates.ImportPreviewReport, applied, skipped []string) (_, _ []string, ok bool) {
	if opts.ClassOverride != nil || opts.DeriveLevelFromStats {
		classForValidation := charVM.Class
		if opts.ClassOverride != nil {
			cs := db.GetClassStats(opts.ClassOverride.ClassID)
			if cs == nil {
				report.OK = false
				report.Errors = append(report.Errors, templates.ImportPreviewIssue{
					Severity: "error",
					Code:     templates.IssueCodeStructureInvalid,
					Message:  fmt.Sprintf("class override: unknown class ID %d", opts.ClassOverride.ClassID),
				})
				return applied, skipped, false
			}
			charVM.Class = cs.ID
			charVM.ClassName = cs.Name
			classForValidation = cs.ID
			applied = appendUniqueString(applied, "profile.class")
			skipped = removeString(skipped, "profile.class")
		}
		if opts.DeriveLevelFromStats {
			// Step 4 — fail-closed: every effective final stat must be >= the
			// class minimum. No ClampToClassMinimums here: a below-minimum stat
			// is a rejected payload, not something to silently raise (the UI
			// raises + re-enables sub-minimum stats on class change; a payload
			// that still violates the minimum is a bug we surface, not hide).
			if cs := db.GetClassStats(classForValidation); cs != nil {
				if errs := statsBelowClassMinimum(charVM, cs); len(errs) > 0 {
					report.OK = false
					for _, e := range errs {
						report.Errors = append(report.Errors, templates.ImportPreviewIssue{
							Severity: "error", Code: templates.IssueCodeStructureInvalid, Message: e,
						})
					}
					return applied, skipped, false
				}
			}
			// Step 6 — derive level from the eight effective final stats.
			charVM.RecalculateLevel()
			applied = appendUniqueString(applied, "profile.level")

			// Step 7 — class-aware consistency validation (stat minima, level
			// formula, bounds). Overrides path only; Direct Apply keeps its
			// partial-apply contract untouched.
			if consistency := charVM.ValidateStatsConsistency(classForValidation); !consistency.Valid {
				report.OK = false
				for _, e := range consistency.Errors {
					report.Errors = append(report.Errors, templates.ImportPreviewIssue{
						Severity: "error", Code: templates.IssueCodeStructureInvalid, Message: e,
					})
				}
				return applied, skipped, false
			}

			// Steps 8-9 — Soul Memory minimum for the derived level. Reject an
			// EXPLICIT override below the minimum (no silent clamp). When Soul
			// Memory was not explicitly overridden, ApplyVMToParsedSlot's
			// NormalizeSoulMemory floors it to the minimum — the effective
			// value the UI previews to the user.
			if containsString(applied, "profile.soulMemory") {
				minSM := vm.MinimumSoulMemoryForLevel(charVM.Level)
				if charVM.SoulMemory < minSM {
					report.OK = false
					report.Errors = append(report.Errors, templates.ImportPreviewIssue{
						Severity: "error",
						Code:     templates.IssueCodeStructureInvalid,
						Message:  fmt.Sprintf("soul memory %d is below the minimum %d required for the calculated level %d", charVM.SoulMemory, minSM, charVM.Level),
					})
					return applied, skipped, false
				}
			}
		}
	}
	return applied, skipped, true
}

// writeTemplateProfile flushes the profile and stats changes held by charVM to
// the slot, together with the NG+ flags, Memory Stones and menu summary that
// belong to the applied fields. The caller holds the slot lock and rolls back
// on error.
func (a *App) writeTemplateProfile(charIdx int, charVM *vm.CharacterViewModel, applied []string) error {
	slot := &a.save.Slots[charIdx]
	if err := vm.ApplyVMToParsedSlot(charVM, slot); err != nil {
		return fmt.Errorf("apply VM: %w", err)
	}
	slot.SyncPlayerToData()

	// NG+ event flags 50..57 follow the game cycle, as in SaveCharacter.
	if containsString(applied, "profile.clearCount") && hasEventFlagsRegion(slot) {
		flags := slot.Data[slot.EventFlagsOffset:]
		for i := uint32(0); i <= 7; i++ {
			_ = db.SetEventFlag(flags, 50+i, i == slot.Player.ClearCount)
		}
	}
	if containsString(applied, "profile.memoryStones") {
		if err := a.applyMemoryStonesToSlot(slot, charVM.MemoryStones); err != nil {
			return err
		}
	}
	// Only the menu fields the template changed.
	if containsString(applied, "profile.level") {
		a.save.ProfileSummaries[charIdx].Level = slot.Player.Level
	}
	if containsString(applied, "profile.name") {
		copy(a.save.ProfileSummaries[charIdx].CharacterName[:], slot.Player.CharacterName[:])
	}
	return nil
}

// applyTemplateV2ProfileToVM mutates charVM with selected+present profile
// fields and returns (applied, skipped) lists of canonical paths
// ("profile.level"). profile.class is intentionally added to skipped
// when both selected and present — see Phase 5A scope notes on
// ApplyBuildTemplateV2ToCharacterJSON.
func applyTemplateV2ProfileToVM(charVM *vm.CharacterViewModel, sel *templates.SectionSelection, sec *templates.ProfileSection) ([]string, []string) {
	var applied, skipped []string
	if sec == nil {
		return applied, skipped
	}
	// profile.class is skipped by design in Phase 5A.
	if sel.Selected("class") && sec.Class != nil {
		skipped = append(skipped, "profile.class")
	}
	for _, field := range profileApplyOrder {
		if !sel.Selected(field) {
			continue
		}
		if applyProfileFieldToVM(charVM, field, sec) {
			applied = append(applied, "profile."+field)
		} else {
			skipped = append(skipped, "profile."+field)
		}
	}
	return applied, skipped
}

func applyProfileFieldToVM(charVM *vm.CharacterViewModel, field string, sec *templates.ProfileSection) bool {
	switch field {
	case "name":
		if sec.Name == nil {
			return false
		}
		charVM.Name = *sec.Name
	case "level":
		if sec.Level == nil {
			return false
		}
		charVM.Level = *sec.Level
	case "runes":
		if sec.Runes == nil {
			return false
		}
		charVM.Souls = *sec.Runes
	case "soulMemory":
		if sec.SoulMemory == nil {
			return false
		}
		charVM.SoulMemory = *sec.SoulMemory
	case "clearCount":
		if sec.ClearCount == nil {
			return false
		}
		charVM.ClearCount = *sec.ClearCount
	case "scadutreeBlessing":
		if sec.ScadutreeBlessing == nil {
			return false
		}
		charVM.ScadutreeBlessing = *sec.ScadutreeBlessing
	case "shadowRealmBlessing":
		if sec.ShadowRealmBlessing == nil {
			return false
		}
		charVM.ShadowRealmBlessing = *sec.ShadowRealmBlessing
	case "talismanSlots":
		if sec.TalismanSlots == nil {
			return false
		}
		charVM.TalismanSlots = *sec.TalismanSlots
	case "memoryStones":
		if sec.MemoryStones == nil {
			return false
		}
		charVM.MemoryStones = *sec.MemoryStones
	default:
		return false
	}
	return true
}

// applyTemplateV2StatsToVM mirrors the profile helper for the eight
// stat fields. Stats have no "skipped-by-design" branch — every selected
// stat with a non-nil pointer is applied.
func applyTemplateV2StatsToVM(charVM *vm.CharacterViewModel, sel *templates.SectionSelection, sec *templates.StatsSection) ([]string, []string) {
	var applied, skipped []string
	if sec == nil {
		return applied, skipped
	}
	for _, field := range statsApplyOrder {
		if !sel.Selected(field) {
			continue
		}
		if applyStatFieldToVM(charVM, field, sec) {
			applied = append(applied, "stats."+field)
		} else {
			skipped = append(skipped, "stats."+field)
		}
	}
	return applied, skipped
}

func applyStatFieldToVM(charVM *vm.CharacterViewModel, field string, sec *templates.StatsSection) bool {
	switch field {
	case "vigor":
		if sec.Vigor == nil {
			return false
		}
		charVM.Vigor = *sec.Vigor
	case "mind":
		if sec.Mind == nil {
			return false
		}
		charVM.Mind = *sec.Mind
	case "endurance":
		if sec.Endurance == nil {
			return false
		}
		charVM.Endurance = *sec.Endurance
	case "strength":
		if sec.Strength == nil {
			return false
		}
		charVM.Strength = *sec.Strength
	case "dexterity":
		if sec.Dexterity == nil {
			return false
		}
		charVM.Dexterity = *sec.Dexterity
	case "intelligence":
		if sec.Intelligence == nil {
			return false
		}
		charVM.Intelligence = *sec.Intelligence
	case "faith":
		if sec.Faith == nil {
			return false
		}
		charVM.Faith = *sec.Faith
	case "arcane":
		if sec.Arcane == nil {
			return false
		}
		charVM.Arcane = *sec.Arcane
	default:
		return false
	}
	return true
}

// singleErrorPreview builds an ImportPreviewReport carrying exactly one
// error issue. Used by every early-exit branch of
// ApplyBuildTemplateV2ToCharacterJSON so the wire shape matches what the
// frontend already renders for v1 apply errors.
func singleErrorPreview(code, message string) templates.ImportPreviewReport {
	return templates.ImportPreviewReport{
		OK: false,
		Errors: []templates.ImportPreviewIssue{{
			Severity: "error",
			Code:     code,
			Message:  message,
		}},
		Warnings: []templates.ImportPreviewIssue{},
		Summary:  templates.ImportPreviewSummary{},
	}
}

// statsBelowClassMinimum returns one error string per effective final stat
// that sits below the starting-class minimum. Used by the Apply-with-overrides
// preflight for a fail-closed check BEFORE the level is derived, so a rejected
// payload never advances to mutation. Distinct from ValidateStatsConsistency
// (which also checks the level formula) precisely because it must run before
// RecalculateLevel.
func statsBelowClassMinimum(v *vm.CharacterViewModel, cs *db.ClassStats) []string {
	var errs []string
	type check struct {
		name string
		cur  uint32
		base uint32
	}
	for _, a := range []check{
		{"Vigor", v.Vigor, cs.Vigor},
		{"Mind", v.Mind, cs.Mind},
		{"Endurance", v.Endurance, cs.Endurance},
		{"Strength", v.Strength, cs.Strength},
		{"Dexterity", v.Dexterity, cs.Dexterity},
		{"Intelligence", v.Intelligence, cs.Intelligence},
		{"Faith", v.Faith, cs.Faith},
		{"Arcane", v.Arcane, cs.Arcane},
	} {
		if a.cur < a.base {
			errs = append(errs, fmt.Sprintf("%s (%d) is below the %s class minimum (%d)", a.name, a.cur, cs.Name, a.base))
		}
	}
	return errs
}

func containsString(haystack []string, needle string) bool {
	for _, s := range haystack {
		if s == needle {
			return true
		}
	}
	return false
}

func appendUniqueString(values []string, value string) []string {
	if containsString(values, value) {
		return values
	}
	return append(values, value)
}

func removeString(values []string, value string) []string {
	out := values[:0]
	for _, candidate := range values {
		if candidate != value {
			out = append(out, candidate)
		}
	}
	return out
}

// ─── Phase 5B — sibling endpoints: from library / from file ───────────

// ApplyBuildTemplateV2FromLibraryToCharacter loads a stored template by
// id from the local library and applies it to slot charIdx via the
// canonical Phase 5A JSON endpoint. Mirrors the v1 ApplyBuildTemplateFromLibrary
// delegation shape (load → marshalBuildTemplate → applyBuildTemplateToWorkspaceFromJSON)
// so all v2 validation, scope guards, locking and rollback live in exactly
// one place.
//
// Behaviour:
//   - Empty / unknown id → non-nil error wrapped by the endpoint name;
//     the library's findEntryLocked is the source of truth.
//   - v1 library entry → delegation rejects with the Phase 5A v1-routing
//     preview error (the v2 endpoint detects tpl.Version == 1).
//   - v2 entry with inventory.workspace in selection → delegation rejects
//     with the Phase 5A scope preview error.
//   - Library load failures are reported as Go errors (consistent with v1).
func (a *App) ApplyBuildTemplateV2FromLibraryToCharacter(charIdx int, id string, opts ApplyTemplateV2Options) (ApplyTemplateV2Result, error) {
	lib, err := a.ensureTemplateLibrary()
	if err != nil {
		return ApplyTemplateV2Result{CharIndex: charIdx}, fmt.Errorf("ApplyBuildTemplateV2FromLibraryToCharacter: %w", err)
	}
	tpl, err := lib.LoadTemplate(id)
	if err != nil {
		return ApplyTemplateV2Result{CharIndex: charIdx}, fmt.Errorf("ApplyBuildTemplateV2FromLibraryToCharacter: %w", err)
	}
	data, err := marshalBuildTemplate(tpl)
	if err != nil {
		return ApplyTemplateV2Result{CharIndex: charIdx}, fmt.Errorf("ApplyBuildTemplateV2FromLibraryToCharacter: marshal: %w", err)
	}
	return a.ApplyBuildTemplateV2ToCharacterJSON(charIdx, string(data), opts)
}

// ApplyBuildTemplateV2FromFileToCharacter opens a native open-file dialog
// filtered to .yaml/.yml, parses the chosen file as a public YAML
// template, transcodes to canonical JSON, and applies it through the
// Phase 5A JSON endpoint. The dialog and file I/O happen here; all
// validation / scope / locking / rollback is delegated.
//
// Cancellation (empty path) returns a sentinel result (Applied=false,
// cancelledPreviewReport) mirroring ApplyBuildTemplateToWorkspaceFromFile.
// Parse / validation failures land as preview errors rather than Go
// errors so the UI can render "bad YAML" through the same panel as
// "scope-rejected v2 template".
func (a *App) ApplyBuildTemplateV2FromFileToCharacter(charIdx int, opts ApplyTemplateV2Options) (ApplyTemplateV2Result, error) {
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Apply Build Template (YAML)",
		Filters: []runtime.FileFilter{
			{DisplayName: "Build Template YAML (*.yaml, *.yml)", Pattern: "*.yaml;*.yml"},
		},
	})
	if err != nil {
		return ApplyTemplateV2Result{CharIndex: charIdx}, err
	}
	if path == "" {
		return cancelledApplyV2Result(charIdx), nil
	}
	return a.applyV2TemplateFromYAMLPath(charIdx, path, opts)
}

// applyV2TemplateFromYAMLPath is the dialog-less core of the file
// endpoint. Split out so tests can drive it with a real path from
// t.TempDir() without going through runtime.OpenFileDialog (which is
// unmockable in a unit test). Behaviour rules:
//
//   - File read errors (missing, too large per maxYAMLImportBytes,
//     unreadable) surface as preview errors with IssueCodeStructureInvalid,
//     not Go errors.
//   - YAML parse / strict-decode / multi-document failures surface as
//     preview errors via the shared ParseBuildTemplateYAML path
//     (anti-TOCTOU: we re-encode the parsed template, never re-read
//     the file).
//   - The canonical JSON is fed verbatim to ApplyBuildTemplateV2ToCharacterJSON
//     so every v2 invariant (version gate, scope, edit-session conflict,
//     inactive slot, snapshot/rollback) is enforced by exactly the same
//     code path as ApplyBuildTemplateV2ToCharacterJSON callers.
func (a *App) applyV2TemplateFromYAMLPath(charIdx int, path string, opts ApplyTemplateV2Options) (ApplyTemplateV2Result, error) {
	data, err := readYAMLFileCapped(path)
	if err != nil {
		return ApplyTemplateV2Result{
			CharIndex: charIdx,
			Preview:   singleErrorPreview(templates.IssueCodeStructureInvalid, err.Error()),
			Applied:   false,
		}, nil
	}
	tpl, err := templates.ParseBuildTemplateYAML(data)
	if err != nil {
		return ApplyTemplateV2Result{
			CharIndex: charIdx,
			Preview:   singleErrorPreview(templates.IssueCodeStructureInvalid, err.Error()),
			Applied:   false,
		}, nil
	}
	canonical, err := marshalBuildTemplate(tpl)
	if err != nil {
		return ApplyTemplateV2Result{
			CharIndex: charIdx,
			Preview:   singleErrorPreview(templates.IssueCodeStructureInvalid, fmt.Sprintf("re-encode parsed YAML as canonical JSON: %s", err.Error())),
			Applied:   false,
		}, nil
	}
	return a.ApplyBuildTemplateV2ToCharacterJSON(charIdx, string(canonical), opts)
}

// cancelledApplyV2Result is the sentinel for "user backed out of the
// Apply file dialog". Mirrors cancelledApplyResult from the v1 path:
// Applied=false, cancelledPreviewReport, CharIndex echoed so the UI
// can correlate the cancel back to the originating request.
func cancelledApplyV2Result(charIdx int) ApplyTemplateV2Result {
	return ApplyTemplateV2Result{
		CharIndex: charIdx,
		Preview:   cancelledPreviewReport(),
		Applied:   false,
	}
}

// ─── Phase 8D.1 — v2 items addMissing apply helpers ─────────────────────

// v2ItemsMatchKey is the live-identity tuple used by addMissing.
// EntryID is intentionally NOT part of the tuple — it is a portable
// layout reference, not a stable live identity. Two templates with
// different EntryIDs that describe the same baseItemID+upgrade+infusion
// +AoW must collide on the live side.
type v2ItemsMatchKey struct {
	baseItemID     uint32
	currentUpgrade int
	infusionName   string
	aowItemID      uint32
}

// v2ItemsPlannedAdd is one (entry, target container) request produced
// by planV2ItemsAddMissing. A single template entry can yield up to two
// plans when Location="both".
type v2ItemsPlannedAdd struct {
	Entry     templates.TemplateItemEntryV2
	Container editor.ContainerKind
}

// v2ItemsApplyResult collects the runtime counters and post-apply
// warnings (weapon level override clamped / unupgradeable). Planning-
// time skip warnings (already-present, unsupported category, unknown
// location) are returned separately by planV2ItemsAddMissing so the
// caller can emit them even when execution rolls back.
type v2ItemsApplyResult struct {
	addedInventory int
	addedStorage   int
	warnings       []templates.ImportPreviewIssue
}

// v2ItemsContainerTag maps an editor container into the templates
// package's container string (used in ImportPreviewIssue.Container).
func v2ItemsContainerTag(c editor.ContainerKind) string {
	if c == editor.ContainerStorage {
		return templates.ContainerStorage
	}
	return templates.ContainerInventory
}

// v2ItemsKeyForEntry derives the addMissing identity tuple from a
// template entry. UpgradeLevel==nil means "kind=none / unupgradable" →
// level 0. AshOfWarItemID==nil or *0 means "no custom AoW" → 0.
func v2ItemsKeyForEntry(e templates.TemplateItemEntryV2) v2ItemsMatchKey {
	k := v2ItemsMatchKey{
		baseItemID:   e.ItemID,
		infusionName: e.InfusionName,
	}
	if e.UpgradeLevel != nil {
		k.currentUpgrade = int(*e.UpgradeLevel)
	}
	if e.AshOfWarItemID != nil {
		k.aowItemID = *e.AshOfWarItemID
	}
	return k
}

// v2ItemsKeyForLive derives the addMissing identity tuple from a live
// EditableItem. CurrentAoWItemID is only included when the live AoW
// state is "custom" — "missing" and "shared" are abnormal states and
// must not pretend to match a template entry's clean AoW selection.
func v2ItemsKeyForLive(it editor.EditableItem) v2ItemsMatchKey {
	k := v2ItemsMatchKey{
		baseItemID:     it.BaseItemID,
		currentUpgrade: it.CurrentUpgrade,
		infusionName:   it.InfusionName,
	}
	if it.CurrentAoWStatus == editor.AoWStatusCustom {
		k.aowItemID = it.CurrentAoWItemID
	}
	return k
}

// v2ItemsContainersForLocation maps the v2 location string into the
// editor.ContainerKind list the entry will target. Returns nil for
// any value not in the v2 schema allowlist; the validator should have
// caught those earlier, so a nil here is a defense-in-depth path.
func v2ItemsContainersForLocation(loc string) []editor.ContainerKind {
	switch loc {
	case templates.ItemLocationInventory:
		return []editor.ContainerKind{editor.ContainerInventory}
	case templates.ItemLocationStorage:
		return []editor.ContainerKind{editor.ContainerStorage}
	case templates.ItemLocationBoth:
		return []editor.ContainerKind{editor.ContainerInventory, editor.ContainerStorage}
	default:
		return nil
	}
}

// planV2ItemsAddMissing walks the template entries against a static
// snapshot of the live workspace and produces:
//
//   - a list of (entry, container) plans for editor.AddItem;
//   - a list of skip warnings (already-present, unsupported category,
//     unknown location) ready to append to the preview report.
//
// Match set evolves as plans accumulate so two template entries that
// resolve to the same identity tuple collide on the second one (the
// first plan blocks the second from being added). Live snap is read-
// only.
func planV2ItemsAddMissing(snap editor.InventoryWorkspaceSnapshot, entries []templates.TemplateItemEntryV2) ([]v2ItemsPlannedAdd, []templates.ImportPreviewIssue) {
	plans := make([]v2ItemsPlannedAdd, 0, len(entries))
	warnings := make([]templates.ImportPreviewIssue, 0)

	type containerKey struct {
		c editor.ContainerKind
		k v2ItemsMatchKey
	}
	live := map[containerKey]bool{}
	for _, it := range snap.InventoryItems {
		live[containerKey{editor.ContainerInventory, v2ItemsKeyForLive(it)}] = true
	}
	for _, it := range snap.StorageItems {
		live[containerKey{editor.ContainerStorage, v2ItemsKeyForLive(it)}] = true
	}

	for _, e := range entries {
		containers := v2ItemsContainersForLocation(e.Location)
		if len(containers) == 0 {
			warnings = append(warnings, templates.ImportPreviewIssue{
				Severity: "warning",
				Code:     templates.IssueCodeStructureInvalid,
				Message:  fmt.Sprintf("v2 items entry %q: unknown location %q; skipped", e.EntryID, e.Location),
			})
			continue
		}
		key := v2ItemsKeyForEntry(e)
		for _, c := range containers {
			tag := v2ItemsContainerTag(c)
			ck := containerKey{c, key}
			if live[ck] {
				warnings = append(warnings, templates.ImportPreviewIssue{
					Severity:  "warning",
					Code:      templates.IssueCodeItemsAlreadyPresent,
					Container: tag,
					Message: fmt.Sprintf("entry %q (baseItemID=0x%08X, upgrade=%d, infusion=%q, aow=0x%08X) already present; skipped (addMissing)",
						e.EntryID, e.ItemID, key.currentUpgrade, key.infusionName, key.aowItemID),
				})
				continue
			}
			if !editor.SupportedCategories[e.Category] {
				warnings = append(warnings, templates.ImportPreviewIssue{
					Severity:  "warning",
					Code:      templates.IssueCodeUnsupportedCategory,
					Container: tag,
					Message:   fmt.Sprintf("entry %q (category=%q) is not in the Phase 8D.1 editable category allow-list; skipped", e.EntryID, e.Category),
				})
				continue
			}
			plans = append(plans, v2ItemsPlannedAdd{Entry: e, Container: c})
			live[ck] = true
		}
	}
	return plans, warnings
}

// executeV2ItemsPlans runs each planned addition through editor.AddItem,
// applies the per-entry weapon patch (upgrade / infusion / AoW), and
// then runs the runtime weapon level override. Returns a hard error on
// the first editor.* failure so the caller can roll back; soft-skip
// conditions (unsupported category, already present) were already
// resolved during planning.
func executeV2ItemsPlans(snap *editor.InventoryWorkspaceSnapshot, plans []v2ItemsPlannedAdd, override *WeaponLevelOverride) (v2ItemsApplyResult, error) {
	res := v2ItemsApplyResult{warnings: []templates.ImportPreviewIssue{}}
	for _, p := range plans {
		items := &snap.InventoryItems
		if p.Container == editor.ContainerStorage {
			items = &snap.StorageItems
		}
		targetPos := len(*items)
		spec := editor.AddItemSpec{
			BaseItemID: p.Entry.ItemID,
			Quantity:   p.Entry.Quantity,
		}
		if err := editor.AddItem(snap, spec, p.Container, targetPos); err != nil {
			return res, fmt.Errorf("AddItem v2 entry %q (baseItemID=0x%08X): %w", p.Entry.EntryID, p.Entry.ItemID, err)
		}
		if p.Container == editor.ContainerStorage {
			res.addedStorage++
		} else {
			res.addedInventory++
		}
		// quantity > 1 adds one record per weapon copy; patch each of them.
		for pos := targetPos; pos < len(*items); pos++ {
			added := &(*items)[pos]
			if !added.IsWeapon {
				break
			}
			patch := editor.WeaponPatch{}
			if p.Entry.UpgradeLevel != nil && *p.Entry.UpgradeLevel > 0 {
				if added.MaxUpgrade == 0 {
					res.warnings = append(res.warnings, unupgradeableWeaponWarning(added, int(*p.Entry.UpgradeLevel), p.Container))
				} else {
					patch.SetUpgrade = true
					patch.Upgrade = int(*p.Entry.UpgradeLevel)
				}
			}
			if p.Entry.InfusionName != "" {
				patch.SetInfusionName = true
				patch.InfusionName = p.Entry.InfusionName
			}
			if p.Entry.AshOfWarItemID != nil && *p.Entry.AshOfWarItemID != 0 {
				patch.SetAoWItemID = true
				patch.AoWItemID = *p.Entry.AshOfWarItemID
			}
			if patch.SetUpgrade || patch.SetInfusionName || patch.SetAoWItemID {
				if err := editor.UpdateWeapon(snap, added.UID, patch); err != nil {
					return res, fmt.Errorf("UpdateWeapon v2 entry %q (uid=%s): %w", p.Entry.EntryID, added.UID, err)
				}
			}
			if override.HasAny() {
				w, err := applyWeaponLevelOverride(snap, added, override, p.Container)
				if err != nil {
					return res, fmt.Errorf("WeaponLevelOverride v2 entry %q (uid=%s): %w", p.Entry.EntryID, added.UID, err)
				}
				res.warnings = append(res.warnings, w...)
			}
		}
	}
	return res, nil
}

// ─── Phase 8E.1 — v2 layout apply helpers (reorderOnly only) ────────────

// v2LayoutModeOutcome encodes the resolved mode for a single layout
// section after consulting tpl.ApplyOptions and applying the Phase 8E.1
// default policy ("explicit reorderOnly OR nil → reorderOnly; ignore →
// silent skip; anything else → fail-closed warning + skip").
type v2LayoutModeOutcome int

const (
	v2LayoutModeRun        v2LayoutModeOutcome = iota // honour the section, reorder workspace
	v2LayoutModeSkipSilent                            // mode=ignore — drop the section without surfacing a warning
	v2LayoutModeSkipReject                            // mode=append/replace/unknown — surface layout_mode_unsupported, drop
)

// v2LayoutContainer pairs a workspace container kind with its templates-
// package container tag (used in ImportPreviewIssue.Container).
type v2LayoutContainer struct {
	kind editor.ContainerKind
	tag  string
}

// resolveV2LayoutMode applies the Phase 8E.1 default policy. nil opts is
// treated as "reorderOnly" (the safe default for the only MVP behaviour;
// matches items addMissing's default-when-nil contract). The empty
// string defaults the same way. Explicit "ignore" is honoured as a
// silent no-op so a template author can ship the layout section but
// disable apply without flipping the selection bit.
func resolveV2LayoutMode(opts *templates.LayoutApplyOptions) (v2LayoutModeOutcome, string) {
	mode := templates.LayoutApplyModeReorderOnly
	if opts != nil && opts.Mode != "" {
		mode = opts.Mode
	}
	switch mode {
	case templates.LayoutApplyModeReorderOnly:
		return v2LayoutModeRun, mode
	case templates.LayoutApplyModeIgnore:
		return v2LayoutModeSkipSilent, mode
	default:
		return v2LayoutModeSkipReject, mode
	}
}

// v2LayoutApplyResult aggregates per-container outcomes returned by
// executeV2LayoutReorder. Counters are zero when the section was not
// run (mode=ignore / mode=unsupported / no entries matched).
type v2LayoutApplyResult struct {
	inventoryMatched int
	storageMatched   int
	inventoryMissing int
	storageMissing   int
	inventoryExtras  int
	storageExtras    int
	inventoryRun     bool
	storageRun       bool
	warnings         []templates.ImportPreviewIssue
}

// reorderContainerInPlace mutates EditableItem.Position values for one
// container so template-matched items take Position 0..M-1 (in template
// order) and the remaining live items (extras) are appended at M..M+K-1
// in their existing relative order. The slice itself is also re-sorted
// stably by the new Position so subsequent reads / SaveInventoryWorkspaceChanges
// observe the canonical order. Returns matched count, missing count,
// extras count, plus warnings (entry missing / entry ambiguous / sparse
// normalised / extras preserved).
//
// container       — workspace container being rewritten
// containerTag    — templates-package container string (for warnings)
// items           — pointer to the workspace slice (will be re-Position'd)
// layoutEntries   — the LayoutEntry rows from the layout section
// entryByID       — index over tpl.Sections.Items.Entries (entryID → entry)
func reorderContainerInPlace(
	container editor.ContainerKind,
	containerTag string,
	items *[]editor.EditableItem,
	layoutEntries []templates.LayoutEntry,
	entryByID map[string]templates.TemplateItemEntryV2,
) (matched, missing, extras int, warnings []templates.ImportPreviewIssue) {
	warnings = []templates.ImportPreviewIssue{}
	if items == nil {
		return 0, 0, 0, warnings
	}

	// Sort layout entries by Position ASC + EntryRef ASC tie-break.
	// Tie-break should never trigger (schema rejects duplicate
	// positions), but stays defensive against hand-authored YAML that
	// bypassed validation somehow.
	sortedLE := make([]templates.LayoutEntry, len(layoutEntries))
	copy(sortedLE, layoutEntries)
	sort.SliceStable(sortedLE, func(i, j int) bool {
		if sortedLE[i].Position != sortedLE[j].Position {
			return sortedLE[i].Position < sortedLE[j].Position
		}
		return sortedLE[i].EntryRef < sortedLE[j].EntryRef
	})

	// Detect sparse positions (post-sort). The validator only enforces
	// uniqueness, not density; exporter emits dense 0..N-1.
	sparse := false
	if n := len(sortedLE); n > 0 {
		if sortedLE[0].Position != 0 || sortedLE[n-1].Position != n-1 {
			sparse = true
		} else {
			for i := 1; i < n; i++ {
				if sortedLE[i].Position != sortedLE[i-1].Position+1 {
					sparse = true
					break
				}
			}
		}
	}
	if sparse {
		warnings = append(warnings, templates.ImportPreviewIssue{
			Severity:  "info",
			Code:      templates.IssueCodeLayoutSparseNormalized,
			Container: containerTag,
			Message: fmt.Sprintf("%s layout positions were non-contiguous (e.g. sparse or non-zero-based) and were normalised to 0..N-1 on apply.",
				containerTag),
		})
	}

	// Build a per-tuple bucket of live workspace items. Each bucket is a
	// FIFO of indices sorted by current Position so the ambiguous-tuple
	// path is deterministic (pick lowest current Position first).
	type liveBucket struct{ indices []int }
	live := map[v2ItemsMatchKey]*liveBucket{}
	// Indices must respect current Position order so the bucket pops the
	// "lowest current Position" first. EditableItem.Position is
	// guaranteed dense 0..N-1 by BuildSnapshot (re-assigned at the end of
	// each scan); we stable-sort defensively in case a mutator left a
	// gap.
	indices := make([]int, len(*items))
	for i := range *items {
		indices[i] = i
	}
	sort.SliceStable(indices, func(a, b int) bool {
		return (*items)[indices[a]].Position < (*items)[indices[b]].Position
	})
	for _, idx := range indices {
		key := v2ItemsKeyForLive((*items)[idx])
		bucket, ok := live[key]
		if !ok {
			bucket = &liveBucket{}
			live[key] = bucket
		}
		bucket.indices = append(bucket.indices, idx)
	}

	// Per-template-entry match → resolved (or skipped with warning).
	matchedIndices := make([]int, 0, len(sortedLE))
	consumedAt := make(map[int]bool, len(sortedLE))
	for _, le := range sortedLE {
		entry, ok := entryByID[le.EntryRef]
		if !ok {
			// validator should have caught this — defense-in-depth.
			warnings = append(warnings, templates.ImportPreviewIssue{
				Severity:  "warning",
				Code:      templates.IssueCodeLayoutEntryMissing,
				Container: containerTag,
				Message: fmt.Sprintf("%s layout entryRef %q does not match any items.entries.entryID; skipped",
					containerTag, le.EntryRef),
			})
			continue
		}
		key := v2ItemsKeyForEntry(entry)
		bucket := live[key]
		if bucket == nil || len(bucket.indices) == 0 {
			warnings = append(warnings, templates.ImportPreviewIssue{
				Severity:  "warning",
				Code:      templates.IssueCodeLayoutEntryMissing,
				Container: containerTag,
				Message: fmt.Sprintf("%s layout entryRef %q (baseItemID=0x%08X, upgrade=%d, infusion=%q, aow=0x%08X) has no live match in %s; skipped",
					containerTag, le.EntryRef, entry.ItemID, key.currentUpgrade, key.infusionName, key.aowItemID, containerTag),
			})
			missing++
			continue
		}
		if len(bucket.indices) > 1 {
			// More than one live candidate for the same identity tuple.
			// Emit one warning per ambiguous template entry (not per
			// candidate) so warning volume stays bounded.
			warnings = append(warnings, templates.ImportPreviewIssue{
				Severity:  "warning",
				Code:      templates.IssueCodeLayoutEntryAmbiguous,
				Container: containerTag,
				Message: fmt.Sprintf("%s layout entryRef %q (baseItemID=0x%08X) has %d live candidates; picked the one with the lowest current Position",
					containerTag, le.EntryRef, entry.ItemID, len(bucket.indices)),
			})
		}
		// Pop the head — deterministic because the bucket is built in
		// current Position order.
		idx := bucket.indices[0]
		bucket.indices = bucket.indices[1:]
		matchedIndices = append(matchedIndices, idx)
		consumedAt[idx] = true
		matched++
	}

	// Re-position matched items at 0..M-1 in the resolved layout order.
	for newPos, idx := range matchedIndices {
		(*items)[idx].Position = newPos
	}

	// Extras = live items not consumed by any template entry. Preserve
	// their existing relative order (use `indices`, which is sorted by
	// the original Position) and append at M..M+K-1.
	nextPos := matched
	for _, idx := range indices {
		if consumedAt[idx] {
			continue
		}
		(*items)[idx].Position = nextPos
		nextPos++
		extras++
	}

	if extras > 0 {
		warnings = append(warnings, templates.ImportPreviewIssue{
			Severity:  "info",
			Code:      templates.IssueCodeLayoutExtraItemsPreserved,
			Container: containerTag,
			Message: fmt.Sprintf("%d %s item(s) were not referenced by the template layout and were preserved after the template-ordered block in their existing relative order.",
				extras, containerTag),
		})
	}

	// Sort the slice in-place by the new Position so any later reader
	// (snapshot serialisation, SaveInventoryWorkspaceChanges) sees the
	// canonical order without relying on Position alone.
	sort.SliceStable(*items, func(i, j int) bool {
		return (*items)[i].Position < (*items)[j].Position
	})

	return matched, missing, extras, warnings
}

// executeV2LayoutReorder mutates the workspace snapshot in place,
// applying inventoryLayout / storageLayout (each gated by the
// pre-resolved mode outcome from resolveV2LayoutMode). Mutates only
// EditableItem.Position values — never adds, removes, transfers, or
// re-attributes items. Returns a structured result the caller folds
// into the apply report; never errors (layout is best-effort).
func executeV2LayoutReorder(
	snap *editor.InventoryWorkspaceSnapshot,
	tpl *templates.BuildTemplate,
	runInventory bool,
	runStorage bool,
) v2LayoutApplyResult {
	res := v2LayoutApplyResult{warnings: []templates.ImportPreviewIssue{}}
	if snap == nil || tpl == nil || tpl.Sections.Items == nil {
		return res
	}
	entryByID := make(map[string]templates.TemplateItemEntryV2, len(tpl.Sections.Items.Entries))
	for _, e := range tpl.Sections.Items.Entries {
		entryByID[e.EntryID] = e
	}

	if runInventory && tpl.Sections.InventoryLayout != nil {
		m, miss, ex, w := reorderContainerInPlace(
			editor.ContainerInventory,
			templates.ContainerInventory,
			&snap.InventoryItems,
			tpl.Sections.InventoryLayout.Entries,
			entryByID,
		)
		res.inventoryMatched = m
		res.inventoryMissing = miss
		res.inventoryExtras = ex
		res.warnings = append(res.warnings, w...)
		res.inventoryRun = true
	}
	if runStorage && tpl.Sections.StorageLayout != nil {
		m, miss, ex, w := reorderContainerInPlace(
			editor.ContainerStorage,
			templates.ContainerStorage,
			&snap.StorageItems,
			tpl.Sections.StorageLayout.Entries,
			entryByID,
		)
		res.storageMatched = m
		res.storageMissing = miss
		res.storageExtras = ex
		res.warnings = append(res.warnings, w...)
		res.storageRun = true
	}
	return res
}

// capacityPreflightV2Items mirrors capacityPreflight but takes
// already-counted planned additions per container. v2 items planning
// happens BEFORE mutation so we can run the preflight without any
// half-built section struct; the counts come straight from
// planV2ItemsAddMissing.
func capacityPreflightV2Items(snap editor.InventoryWorkspaceSnapshot, invPlanned, stoPlanned int) []templates.ImportPreviewIssue {
	var issues []templates.ImportPreviewIssue
	invTotal := len(snap.InventoryItems) + invPlanned + len(snap.UnsupportedInventoryRecords)
	if invTotal > core.CommonItemCount {
		issues = append(issues, templates.ImportPreviewIssue{
			Severity:  "error",
			Code:      templates.IssueCodeCapacityExceeded,
			Container: templates.ContainerInventory,
			Message: fmt.Sprintf("inventory capacity exceeded: %d existing + %d unsupported + %d v2 items = %d, max %d",
				len(snap.InventoryItems), len(snap.UnsupportedInventoryRecords), invPlanned, invTotal, core.CommonItemCount),
		})
	}
	stoTotal := len(snap.StorageItems) + stoPlanned + len(snap.UnsupportedStorageRecords)
	if stoTotal > core.StorageCommonCount {
		issues = append(issues, templates.ImportPreviewIssue{
			Severity:  "error",
			Code:      templates.IssueCodeCapacityExceeded,
			Container: templates.ContainerStorage,
			Message: fmt.Sprintf("storage capacity exceeded: %d existing + %d unsupported + %d v2 items = %d, max %d",
				len(snap.StorageItems), len(snap.UnsupportedStorageRecords), stoPlanned, stoTotal, core.StorageCommonCount),
		})
	}
	return issues
}
