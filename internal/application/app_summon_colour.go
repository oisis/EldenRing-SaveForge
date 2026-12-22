package application

import (
	"fmt"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
)

// GetSummonColourPalette returns the selectable colours of summoned cooperators.
func (a *App) GetSummonColourPalette() []core.SummonColour {
	return core.SummonColourPalette()
}

// GetSummonColour returns the palette ID stored in the save's regulation, or
// "custom" when the save holds a colour outside the palette.
func (a *App) GetSummonColour() (string, error) {
	a.saveMu.RLock()
	defer a.saveMu.RUnlock()
	if a.save == nil {
		return "", fmt.Errorf("no save loaded")
	}
	if len(a.save.UserData11) == 0 {
		return "", fmt.Errorf("save has no UserData11 (regulation)")
	}
	return core.ReadSummonColour(a.save.UserData11)
}

// SetSummonColour patches the summon colour in the save's regulation. The
// durable journal writes stay outside saveMu, and the renderer-supplied id is
// not part of these records.
func (a *App) SetSummonColour(id string) error {
	action := actionAdvancedSetSummonColour
	a.journalLog(levelInfo, "summon_colour_requested", "summon colour change requested", field("action", action))
	noActiveSave := false
	err := func() error {
		a.saveMu.Lock()
		defer a.saveMu.Unlock()
		if a.save == nil {
			noActiveSave = true
			return fmt.Errorf("no save loaded")
		}
		return a.setSummonColourLocked(id)
	}()
	if err != nil {
		stage := stageAdvancedPatch
		if noActiveSave {
			stage = "no_active_save"
		}
		a.journalLog(levelError, "summon_colour_finished", "summon colour change failed", field("action", action), field("outcome", "error"), field("stage", stage))
		return err
	}
	a.journalLog(levelInfo, "summon_colour_finished", "summon colour change finished", field("action", action), field("outcome", "success"))
	return nil
}

// setSummonColourLocked requires a.save != nil and a.saveMu held for writing.
//
// The Debug Mode lifecycle runs after a successful patch, so the journaled id is
// always a palette ID. A failed diagnostic read only skips those records.
func (a *App) setSummonColourLocked(id string) error {
	if len(a.save.UserData11) == 0 {
		return fmt.Errorf("save has no UserData11 (regulation)")
	}

	var before string
	if a.journal.debugEnabled() {
		before, _ = core.ReadSummonColour(a.save.UserData11)
	}

	patched, err := core.PatchSummonColour(a.save.UserData11, id)
	if err != nil {
		return fmt.Errorf("patch summon colour: %w", err)
	}

	if before == "" || before == id {
		a.save.UserData11 = patched
		return nil
	}

	action := actionAdvancedSetSummonColour
	changes := []characterFieldChange{{Field: "summon_colour", Before: before, After: id}}
	a.journalAdvancedChangeBefore(action, changes)
	a.journalAdvancedChangePlanned(action, changes)
	a.save.UserData11 = patched
	a.journalAdvancedChangeFinished(action, characterChangeSuccess, characterStageCompleted, changes)
	return nil
}
