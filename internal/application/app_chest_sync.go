package application

import (
	"fmt"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
)

// SetChestSync turns the auto-replenish switch of the given items on or off for
// one character, all of them or none. The new state is part of the character's
// view model (ItemViewModel.ChestSync).
func (a *App) SetChestSync(charIdx int, itemIDs []uint32, enabled bool) error {
	a.saveMu.RLock()
	defer a.saveMu.RUnlock()
	if a.save == nil {
		return fmt.Errorf("no save loaded")
	}
	if charIdx < 0 || charIdx >= len(a.save.Slots) {
		return fmt.Errorf("invalid character index %d", charIdx)
	}
	a.slotMu[charIdx].Lock()
	defer a.slotMu[charIdx].Unlock()
	if !a.save.ActiveSlots[charIdx] {
		return fmt.Errorf("character slot %d is empty", charIdx+1)
	}
	if len(itemIDs) == 0 {
		return nil
	}

	changes := make(map[uint32]bool, len(itemIDs))
	for _, itemID := range itemIDs {
		changes[itemID] = enabled
	}
	before := a.buildSlotSnapshotLocked(charIdx)
	if err := core.SetAutoReplenish(&a.save.Slots[charIdx], changes); err != nil {
		return err
	}
	a.pushUndoSnapshotLocked(charIdx, before)
	return nil
}
