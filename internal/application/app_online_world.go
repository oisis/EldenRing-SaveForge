package application

import (
	"fmt"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
)

// GetOnlineWorld returns every online world switch stored in the save's
// regulation.
func (a *App) GetOnlineWorld() ([]core.QualityOfLifeSwitch, error) {
	a.saveMu.RLock()
	defer a.saveMu.RUnlock()
	if a.save == nil {
		return nil, fmt.Errorf("no save loaded")
	}
	if len(a.save.UserData11) == 0 {
		return nil, fmt.Errorf("save has no UserData11 (regulation)")
	}
	return core.ReadOnlineWorld(a.save.UserData11)
}

// SetOnlineWorld patches the changed switches in the save's regulation, all of
// them or none. The durable journal writes stay outside saveMu, and nothing the
// renderer supplied is part of these records.
func (a *App) SetOnlineWorld(switches map[string]bool) error {
	action := actionAdvancedSetOnlineWorld
	a.journalLog(levelInfo, "online_world_requested", "online world change requested", field("action", action))
	noActiveSave := false
	err := func() error {
		a.saveMu.Lock()
		defer a.saveMu.Unlock()
		if a.save == nil {
			noActiveSave = true
			return fmt.Errorf("no save loaded")
		}
		return a.setOnlineWorldLocked(switches)
	}()
	if err != nil {
		stage := stageAdvancedPatch
		if noActiveSave {
			stage = "no_active_save"
		}
		a.journalLog(levelError, "online_world_finished", "online world change failed", field("action", action), field("outcome", "error"), field("stage", stage))
		return err
	}
	a.journalLog(levelInfo, "online_world_finished", "online world change finished", field("action", action), field("outcome", "success"))
	return nil
}

// setOnlineWorldLocked requires a.save != nil and a.saveMu held for writing.
//
// The Debug Mode lifecycle runs after a successful patch and reads both sides
// from regulation bytes. A failed diagnostic read only skips those records.
func (a *App) setOnlineWorldLocked(switches map[string]bool) error {
	if len(a.save.UserData11) == 0 {
		return fmt.Errorf("save has no UserData11 (regulation)")
	}

	var before []core.QualityOfLifeSwitch
	if a.journal.debugEnabled() {
		before, _ = core.ReadOnlineWorld(a.save.UserData11)
	}

	patched, err := core.PatchOnlineWorld(a.save.UserData11, switches)
	if err != nil {
		return fmt.Errorf("patch online world: %w", err)
	}

	var changes []characterFieldChange
	if before != nil {
		if after, err := core.ReadOnlineWorld(patched); err == nil {
			changes = switchChanges("online_world_", before, after)
		}
	}
	a.storeRegulationLocked(actionAdvancedSetOnlineWorld, patched, changes)
	return nil
}
