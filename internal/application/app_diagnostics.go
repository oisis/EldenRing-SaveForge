package application

import (
	"fmt"
	"slices"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
)

// DiagnosticsReport is returned by RunDiagnostics* endpoints.
type DiagnosticsReport struct {
	Source      string           `json:"source"` // "loaded" or absolute file path
	Slots       []SlotDiagResult `json:"slots"`
	CanRepair   bool             `json:"canRepair"`   // true if any repairable issue found
	BadChecksum bool             `json:"badChecksum"` // true if the file was damaged before loading
}

// SlotDiagResult wraps core.SlotDiagnostics with character name. SlotIndex -1
// stands for data shared by all characters; CharName then names that data.
type SlotDiagResult struct {
	SlotIndex int                    `json:"slotIndex"`
	CharName  string                 `json:"charName"`
	Issues    []core.DiagnosticIssue `json:"issues"`
}

// RepairReport is returned by Repair* endpoints.
type RepairReport struct {
	Fixed   []string `json:"fixed"`
	Skipped []string `json:"skipped"`
}

var repairableCategories = map[string]bool{
	"inventory":  true,
	"stats":      true,
	"dlc":        true,
	"gaitemdata": true,
	"storage":    true,
}

// checksumIssue has no automatic repair: which bytes are wrong is unknown.
var checksumIssue = core.DiagnosticIssue{
	Severity: core.SeverityWarning,
	Category: "checksum",
	Description: "The stored MD5 checksum does not match this data. The file was damaged or changed by a program " +
		"that did not update the checksum. Saving writes a new checksum, so the game will accept the data as it is now. " +
		"If you did not expect this, close the file without saving and restore a backup.",
}

func canRepairIssues(issues []core.DiagnosticIssue) bool {
	for _, iss := range issues {
		if iss.Severity == core.SeverityInfo {
			continue // info messages are advisory only, nothing to repair
		}
		if repairableCategories[iss.Category] {
			return true
		}
	}
	return false
}

// RunDiagnosticsAllLoaded scans every active slot of the currently loaded save.
// Only slots that have at least one issue are included in the result.
func (a *App) RunDiagnosticsAllLoaded() (DiagnosticsReport, error) {
	var empty DiagnosticsReport
	a.saveMu.RLock()
	defer a.saveMu.RUnlock()
	if a.save == nil {
		return empty, fmt.Errorf("no save loaded")
	}
	a.lockAllSlots()
	defer a.unlockAllSlots()

	var slots []SlotDiagResult
	var allIssues []core.DiagnosticIssue
	badChecksum := false
	for _, shared := range []struct {
		block int
		name  string
	}{{core.UserData10Block, "Character list and settings"}, {core.UserData11Block, "Game parameters (regulation)"}} {
		if slices.Contains(a.save.BadChecksums, shared.block) {
			badChecksum = true
			slots = append(slots, SlotDiagResult{SlotIndex: -1, CharName: shared.name, Issues: []core.DiagnosticIssue{checksumIssue}})
		}
	}
	for i := range a.save.Slots {
		slot := &a.save.Slots[i]
		damaged := slices.Contains(a.save.BadChecksums, i) && (slot.Version != 0 || a.save.ActiveSlots[i])
		if slot.Version == 0 && !damaged {
			continue
		}
		diag := core.DiagnoseSaveCorruption(slot, i)
		if damaged {
			badChecksum = true
			diag.Issues = append([]core.DiagnosticIssue{checksumIssue}, diag.Issues...)
		}
		if len(diag.Issues) == 0 {
			continue
		}
		slots = append(slots, SlotDiagResult{
			SlotIndex: i,
			CharName:  core.UTF16ToString(slot.Player.CharacterName[:]),
			Issues:    diag.Issues,
		})
		allIssues = append(allIssues, diag.Issues...)
	}

	return DiagnosticsReport{
		Source:      "loaded",
		Slots:       slots,
		CanRepair:   canRepairIssues(allIssues),
		BadChecksum: badChecksum,
	}, nil
}

// RepairAllLoadedSlots applies automated repairs to every active slot of the
// currently loaded save. Pushes undo for each slot before mutating.
func (a *App) RepairAllLoadedSlots() (RepairReport, error) {
	// Persist the user's intent before any save or slot lock is acquired. A
	// crash during the automatic repair must still leave a durable trace that
	// the operation started.
	a.journalLog(levelInfo, "post_load_diagnostics_repair_requested",
		"post-load diagnostics repair requested",
		field("action", "repair_all_detected_issues"))

	report, processedSlots, err := a.repairAllLoadedSlots()
	outcome := "resolved"
	level := levelInfo
	stage := ""
	switch {
	case err != nil:
		outcome = "error"
		level = levelError
		stage = "precondition"
	case len(report.Skipped) > 0:
		outcome = "partial"
	case len(report.Fixed) == 0:
		outcome = "no_changes"
	}

	// repairAllLoadedSlots has released saveMu and every slot lock before this
	// journal Sync. The fields are safe aggregate/action identifiers, never the
	// raw core messages or error values.
	a.journalLog(level, "post_load_diagnostics_repair_finished",
		"post-load diagnostics repair finished",
		diagnosticPostLoadRepairFields(report, processedSlots, outcome, stage)...)
	return report, err
}

// repairAllLoadedSlots applies the automatic repair while holding the existing
// save/slot locks, then returns only safe aggregate data for journalling after
// all locks are released. Its public wrapper preserves RepairAllLoadedSlots'
// existing contract.
func (a *App) repairAllLoadedSlots() (RepairReport, int, error) {
	var empty RepairReport
	a.saveMu.RLock()
	defer a.saveMu.RUnlock()
	if a.save == nil {
		return empty, 0, fmt.Errorf("no save loaded")
	}
	a.lockAllSlots()
	defer a.unlockAllSlots()

	allFixed := []string{}
	allSkipped := []string{}
	processedSlots := 0
	for i := range a.save.Slots {
		slot := &a.save.Slots[i]
		if slot.Version == 0 {
			continue
		}
		processedSlots++
		a.pushUndoLocked(i)
		fixed, skipped := core.RepairSlot(slot)
		allFixed = append(allFixed, fixed...)
		allSkipped = append(allSkipped, skipped...)
	}
	return RepairReport{Fixed: allFixed, Skipped: allSkipped}, processedSlots, nil
}
