package application

import (
	"fmt"
	"strconv"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
)

// GetQualityOfLife returns every quality of life setting stored in the save's
// regulation.
func (a *App) GetQualityOfLife() (*core.QualityOfLife, error) {
	a.saveMu.RLock()
	defer a.saveMu.RUnlock()
	if a.save == nil {
		return nil, fmt.Errorf("no save loaded")
	}
	if len(a.save.UserData11) == 0 {
		return nil, fmt.Errorf("save has no UserData11 (regulation)")
	}
	return core.ReadQualityOfLife(a.save.UserData11)
}

// SetQualityOfLife patches the changed settings in the save's regulation, all of
// them or none. The durable journal writes stay outside saveMu, and nothing the
// renderer supplied is part of these records.
func (a *App) SetQualityOfLife(change core.QualityOfLifeChange) error {
	action := actionAdvancedSetQualityOfLife
	a.journalLog(levelInfo, "quality_of_life_requested", "quality of life change requested", field("action", action))
	noActiveSave := false
	err := func() error {
		a.saveMu.Lock()
		defer a.saveMu.Unlock()
		if a.save == nil {
			noActiveSave = true
			return fmt.Errorf("no save loaded")
		}
		return a.setQualityOfLifeLocked(change)
	}()
	if err != nil {
		stage := stageAdvancedPatch
		if noActiveSave {
			stage = "no_active_save"
		}
		a.journalLog(levelError, "quality_of_life_finished", "quality of life change failed", field("action", action), field("outcome", "error"), field("stage", stage))
		return err
	}
	a.journalLog(levelInfo, "quality_of_life_finished", "quality of life change finished", field("action", action), field("outcome", "success"))
	return nil
}

// setQualityOfLifeLocked requires a.save != nil and a.saveMu held for writing.
//
// The Debug Mode lifecycle runs after a successful patch and reads both sides
// from regulation bytes. A failed diagnostic read only skips those records.
func (a *App) setQualityOfLifeLocked(change core.QualityOfLifeChange) error {
	if len(a.save.UserData11) == 0 {
		return fmt.Errorf("save has no UserData11 (regulation)")
	}

	var before *core.QualityOfLife
	if a.journal.debugEnabled() {
		before, _ = core.ReadQualityOfLife(a.save.UserData11)
	}

	patched, err := core.PatchQualityOfLife(a.save.UserData11, change)
	if err != nil {
		return fmt.Errorf("patch quality of life: %w", err)
	}

	var changes []characterFieldChange
	if before != nil {
		if after, err := core.ReadQualityOfLife(patched); err == nil {
			changes = qualityOfLifeChanges(before, after)
		}
	}
	if len(changes) == 0 {
		a.save.UserData11 = patched
		return nil
	}

	action := actionAdvancedSetQualityOfLife
	a.journalAdvancedChangeBefore(action, changes)
	a.journalAdvancedChangePlanned(action, changes)
	a.save.UserData11 = patched
	a.journalAdvancedChangeFinished(action, characterChangeSuccess, characterStageCompleted, changes)
	return nil
}

// qualityOfLifeChanges lists the settings that differ, in definition order. Both
// reads return the same settings in that order.
func qualityOfLifeChanges(before, after *core.QualityOfLife) []characterFieldChange {
	var changes []characterFieldChange
	add := func(id, from, to string) {
		if from != to {
			changes = append(changes, characterFieldChange{Field: "quality_of_life_" + id, Before: from, After: to})
		}
	}
	number := func(v float32) string { return strconv.FormatFloat(float64(v), 'f', -1, 32) }
	for i, s := range before.Switches {
		add(s.ID, s.State, after.Switches[i].State)
	}
	for i, s := range before.Sliders {
		add(s.ID, number(s.Value), number(after.Sliders[i].Value))
	}
	return changes
}
