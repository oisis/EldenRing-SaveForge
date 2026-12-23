package application

import (
	"errors"
	"fmt"
	"strings"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
)

// cooperatorRole is the role of the summon colour methods.
const cooperatorRole = "cooperators"

// playerColourJournal holds the closed journal names of one colour role. name is
// the journaled field and the prefix of the coarse events.
type playerColourJournal struct {
	name   string
	action string
}

// playerColourJournals lists every role that can be written, so that no
// renderer-supplied role ever reaches the journal.
var playerColourJournals = map[string]playerColourJournal{
	cooperatorRole: {"summon_colour", actionAdvancedSetSummonColour},
	"invaders":     {"invader_colour", actionAdvancedSetInvaderColour},
	"hunters":      {"hunter_colour", actionAdvancedSetHunterColour},
	"own":          {"own_colour", actionAdvancedSetOwnColour},
}

// label is the name as used in messages.
func (j playerColourJournal) label() string {
	return strings.ReplaceAll(j.name, "_", " ")
}

// GetSummonColourPalette returns the selectable colours of summoned cooperators.
func (a *App) GetSummonColourPalette() []core.SummonColour {
	return core.SummonColourPalette()
}

// GetSummonColour is GetPlayerColour for the cooperators.
func (a *App) GetSummonColour() (string, error) {
	return a.GetPlayerColour(cooperatorRole)
}

// SetSummonColour is SetPlayerColour for the cooperators.
func (a *App) SetSummonColour(id string) error {
	return a.SetPlayerColour(cooperatorRole, id)
}

// GetPlayerColourPalette returns the selectable colours of a role.
func (a *App) GetPlayerColourPalette(role string) ([]core.SummonColour, error) {
	return core.PlayerColourPalette(role)
}

// GetPlayerColour returns the palette ID stored in the save's regulation for a
// role, or "custom" when the save holds a colour outside the palette.
func (a *App) GetPlayerColour(role string) (string, error) {
	a.saveMu.RLock()
	defer a.saveMu.RUnlock()
	if a.save == nil {
		return "", fmt.Errorf("no save loaded")
	}
	if len(a.save.UserData11) == 0 {
		return "", fmt.Errorf("save has no UserData11 (regulation)")
	}
	return core.ReadPlayerColour(a.save.UserData11, role)
}

// SetPlayerColour patches the colour of a role in the save's regulation. The
// durable journal writes stay outside saveMu, and the renderer-supplied role and
// id are not part of these records.
func (a *App) SetPlayerColour(role, id string) error {
	journal, ok := playerColourJournals[role]
	if !ok {
		return errors.New("unknown player colour role")
	}
	action := journal.action
	a.journalLog(levelInfo, journal.name+"_requested", journal.label()+" change requested", field("action", action))
	noActiveSave := false
	err := func() error {
		a.saveMu.Lock()
		defer a.saveMu.Unlock()
		if a.save == nil {
			noActiveSave = true
			return fmt.Errorf("no save loaded")
		}
		return a.setPlayerColourLocked(journal, role, id)
	}()
	if err != nil {
		stage := stageAdvancedPatch
		if noActiveSave {
			stage = "no_active_save"
		}
		a.journalLog(levelError, journal.name+"_finished", journal.label()+" change failed", field("action", action), field("outcome", "error"), field("stage", stage))
		return err
	}
	a.journalLog(levelInfo, journal.name+"_finished", journal.label()+" change finished", field("action", action), field("outcome", "success"))
	return nil
}

// setPlayerColourLocked requires a.save != nil and a.saveMu held for writing.
//
// The Debug Mode lifecycle runs after a successful patch, so the journaled id is
// always a palette ID. A failed diagnostic read only skips those records.
func (a *App) setPlayerColourLocked(journal playerColourJournal, role, id string) error {
	if len(a.save.UserData11) == 0 {
		return fmt.Errorf("save has no UserData11 (regulation)")
	}

	var before string
	if a.journal.debugEnabled() {
		before, _ = core.ReadPlayerColour(a.save.UserData11, role)
	}

	patched, err := core.PatchPlayerColour(a.save.UserData11, role, id)
	if err != nil {
		return fmt.Errorf("patch %s: %w", journal.label(), err)
	}

	if before == "" || before == id {
		a.save.UserData11 = patched
		return nil
	}

	changes := []characterFieldChange{{Field: journal.name, Before: before, After: id}}
	a.journalAdvancedChangeBefore(journal.action, changes)
	a.journalAdvancedChangePlanned(journal.action, changes)
	a.save.UserData11 = patched
	a.journalAdvancedChangeFinished(journal.action, characterChangeSuccess, characterStageCompleted, changes)
	return nil
}
