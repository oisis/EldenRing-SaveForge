package editor

import (
	"fmt"

	"github.com/oisis/EldenRing-SaveForge/backend/db"
)

// WeaponPatch is the RAM-only request DTO for UpdateWeapon. Each Set*
// flag explicitly opts a sub-field into the patch — this avoids pointer
// fields (which Wails generates as nullable types that surface awkwardly
// in TypeScript bindings) while still distinguishing "field absent" from
// "field set to zero".
//
// Semantics:
//   - SetUpgrade:      Upgrade replaces CurrentUpgrade; ItemID is re-encoded.
//   - SetInfusionName: InfusionName replaces the current infusion; ItemID
//     is re-encoded. "" / "Standard" map to the un-infused offset 0.
//   - SetAoWItemID:    AoWItemID != 0 stores it as PendingAoWItemID (with
//     resolved PendingAoWName) and resets PendingAoWClear. AoWItemID == 0
//     is treated as a clear (same as ClearAoW): sets PendingAoWClear=true,
//     clears PendingAoWItemID / PendingAoWName.
//   - ClearAoW:        sets PendingAoWClear=true and clears
//     PendingAoWItemID / PendingAoWName. Distinct from "no pending edit"
//     — Save will patch the weapon's AoWGaItemHandle to the no-custom
//     sentinel.
//
// Phase 4B contract:
//   - Save consumes PendingAoWItemID (custom AoW set) and PendingAoWClear
//     (custom AoW removal) and patches slot via core.PatchWeaponAoW /
//     core.PatchWeaponAoWHandle.
//   - PendingAoWItemID != 0 and PendingAoWClear == true at the same time
//     is rejected by Validate.
type WeaponPatch struct {
	SetUpgrade      bool   `json:"setUpgrade"`
	Upgrade         int    `json:"upgrade"`
	SetInfusionName bool   `json:"setInfusionName"`
	InfusionName    string `json:"infusionName"`
	SetAoWItemID    bool   `json:"setAoWItemID"`
	AoWItemID       uint32 `json:"aowItemID"`
	ClearAoW        bool   `json:"clearAoW"`
}

// UpdateWeapon applies a WeaponPatch to the editable item identified by
// uid. It mutates the EditableItem in place, marks the snapshot Dirty,
// and re-runs Validate.
//
// Errors:
//   - nil snapshot
//   - unknown UID
//   - item is not weapon-editable (must satisfy IsWeapon)
//   - SetUpgrade with value outside [0, MaxUpgrade]
//   - SetInfusionName with an infusion name not in db.InfuseTypes
//   - SetInfusionName with a non-standard affinity on a weapon whose
//     EquipParamWeapon metadata forbids affinity changes
//   - SetAoWItemID with a non-zero ID that is not a known
//     ashes_of_war DB entry
//
// On error nothing in the snapshot is mutated; the caller's prior state
// is preserved. (We validate up front before touching the item.)
func UpdateWeapon(snap *InventoryWorkspaceSnapshot, uid string, patch WeaponPatch) error {
	if snap == nil {
		return fmt.Errorf("UpdateWeapon: nil snapshot")
	}
	kind, idx, found := findEditable(snap, uid)
	if !found {
		return fmt.Errorf("UpdateWeapon: item %q not found in workspace", uid)
	}
	slice := sliceFor(snap, kind)
	it := &(*slice)[idx]
	if !it.IsWeapon {
		return fmt.Errorf("UpdateWeapon: item %q is not weapon-editable (category %q)",
			uid, it.Category)
	}

	// Phase 1: pre-flight validation. We compute every change against the
	// patch first so any error leaves the item untouched.
	newLevel := it.CurrentUpgrade
	newInf := it.InfusionName

	if patch.SetUpgrade {
		if patch.Upgrade < 0 {
			return fmt.Errorf("UpdateWeapon: upgrade %d is negative", patch.Upgrade)
		}
		// A non-upgradeable weapon may keep the level it was loaded with, so
		// re-sending it does not block other changes.
		keepsLevel := it.MaxUpgrade == 0 && patch.Upgrade == it.CurrentUpgrade
		if patch.Upgrade > it.MaxUpgrade && !keepsLevel {
			return fmt.Errorf("UpdateWeapon: upgrade %d exceeds MaxUpgrade %d for %s",
				patch.Upgrade, it.MaxUpgrade, it.Name)
		}
		newLevel = patch.Upgrade
	}

	if patch.SetInfusionName {
		if !isKnownInfusion(patch.InfusionName) {
			return fmt.Errorf("UpdateWeapon: unknown infusion %q", patch.InfusionName)
		}
		newInf = normalizeInfusionName(patch.InfusionName)
		if newInf != "" && !db.CanWeaponChangeAffinity(it.BaseItemID) {
			return fmt.Errorf("UpdateWeapon: weapon %s (0x%08X) does not support affinity changes",
				it.Name, it.BaseItemID)
		}
	}

	var pendingAoWID uint32
	var pendingAoWName string
	applyAoW := false
	aoWClearIntent := false
	if patch.SetAoWItemID {
		applyAoW = true
		if patch.AoWItemID != 0 {
			aow, _ := db.GetItemDataFuzzy(patch.AoWItemID)
			if aow.Name == "" {
				return fmt.Errorf("UpdateWeapon: Ash of War 0x%08X unknown in DB", patch.AoWItemID)
			}
			if aow.Category != "ashes_of_war" {
				return fmt.Errorf("UpdateWeapon: item 0x%08X (%s) is category %q, not ashes_of_war",
					patch.AoWItemID, aow.Name, aow.Category)
			}
			pendingAoWID = patch.AoWItemID
			pendingAoWName = aow.Name
		} else {
			// SetAoWItemID with explicit 0 is the wire-level "clear AoW"
			// request — same intent as ClearAoW. Save will patch the
			// weapon to the no-custom sentinel.
			aoWClearIntent = true
		}
	}
	if patch.ClearAoW {
		aoWClearIntent = true
	}

	// All checks passed — commit.
	if patch.SetUpgrade || patch.SetInfusionName {
		newID, err := encodeWeaponItemID(it.BaseItemID, newLevel, newInf)
		if err != nil {
			return fmt.Errorf("UpdateWeapon: %w", err)
		}
		it.ItemID = newID
		it.CurrentUpgrade = newLevel
		it.InfusionName = newInf
	}
	if applyAoW {
		it.PendingAoWItemID = pendingAoWID
		it.PendingAoWName = pendingAoWName
	}
	if aoWClearIntent {
		// Clear (intent) wins over a stale Pending* set: keep workspace
		// state unambiguous. Save reads PendingAoWClear to decide whether
		// to patch the AoWGaItemHandle to the no-custom sentinel.
		it.PendingAoWClear = true
		it.PendingAoWItemID = 0
		it.PendingAoWName = ""
	} else if applyAoW && pendingAoWID != 0 {
		// Setting a real custom AoW supersedes any prior clear request.
		it.PendingAoWClear = false
	}

	if patch.SetUpgrade || patch.SetInfusionName || patch.SetAoWItemID || patch.ClearAoW {
		it.HasPendingWeaponPatch = true
	}

	snap.Dirty = true
	snap.Validation = Validate(*snap)
	return nil
}

// SetOwnedWeaponLevels is the batch "set every owned weapon to these
// levels" primitive. It walks Inventory and Storage, selects weapon-editable
// items (IsWeapon — includes shields) whose MaxUpgrade is EXACTLY 25
// (standard) or 10 (special/somber, incl. somber shields), clamps the
// requested level to the item's MaxUpgrade, and applies an absolute SET
// via UpdateWeapon. Because SetUpgrade only re-encodes the upgrade offset
// of ItemID, the current infusion, Ash of War, handle, quantity and every
// other field are preserved. Items with MaxUpgrade 0 / unknown / non-weapon
// (Spirit Ashes, armor, talismans) are skipped; pass-through records never
// reach the item lists and so are skipped by construction.
//
// The SET may raise OR lower a weapon's level. A weapon already sitting at
// its target level is left untouched (no UpdateWeapon call, so no pending
// patch and no snapshot Dirty flip) — the count reflects only weapons whose
// level actually changed, so the caller can skip the Save/Undo entirely
// when nothing moved. On the first per-item error the snapshot is left in
// whatever partial state UpdateWeapon reached and the error is returned so
// the caller rolls back the whole batch (Save is never reached).
//
// ponytail: UpdateWeapon re-runs Validate per changed item, so a full
// inventory is O(n²); n is a few thousand at most, so this is fine. Batch a
// single Validate at the end only if it ever shows up in a profile.
func SetOwnedWeaponLevels(snap *InventoryWorkspaceSnapshot, upgrade25, upgrade10 int) (int, error) {
	if snap == nil {
		return 0, fmt.Errorf("SetOwnedWeaponLevels: nil snapshot")
	}
	changed := 0
	for _, items := range [][]EditableItem{snap.InventoryItems, snap.StorageItems} {
		for i := range items {
			it := &items[i]
			if !it.IsWeapon {
				continue
			}
			var target int
			switch it.MaxUpgrade {
			case 25:
				target = ClampUpgrade(upgrade25, it.MaxUpgrade)
			case 10:
				target = ClampUpgrade(upgrade10, it.MaxUpgrade)
			default:
				continue
			}
			// Already at target — skip so no no-op patch or spurious Undo is
			// produced. This is what keeps `changed` an honest count.
			if it.CurrentUpgrade == target {
				continue
			}
			if err := UpdateWeapon(snap, it.UID, WeaponPatch{SetUpgrade: true, Upgrade: target}); err != nil {
				return changed, fmt.Errorf("SetOwnedWeaponLevels: %s: %w", it.Name, err)
			}
			changed++
		}
	}
	return changed, nil
}

// encodeWeaponItemID is the inverse of decodeWeaponUpgradeInfusion:
// given a base ID, upgrade level, and infusion name, return the
// effective item ID stored in the inventory record.
//
// "" / "Standard" map to offset 0 (un-infused). Any other name must be
// present in db.InfuseTypes; otherwise the helper returns an error so
// the caller never writes a bogus ItemID.
func encodeWeaponItemID(baseID uint32, level int, infusionName string) (uint32, error) {
	if level < 0 {
		return 0, fmt.Errorf("encodeWeaponItemID: negative level %d", level)
	}
	infOffset := 0
	if infusionName != "" && infusionName != "Standard" {
		found := false
		for _, t := range db.InfuseTypes {
			if t.Name == infusionName {
				infOffset = t.Offset
				found = true
				break
			}
		}
		if !found {
			return 0, fmt.Errorf("encodeWeaponItemID: unknown infusion %q", infusionName)
		}
	}
	return baseID + uint32(infOffset) + uint32(level), nil
}

// EncodeWeaponItemID is encodeWeaponItemID for packages that add weapons
// without an edit session.
func EncodeWeaponItemID(baseID uint32, level int, infusionName string) (uint32, error) {
	return encodeWeaponItemID(baseID, level, infusionName)
}

func normalizeInfusionName(name string) string {
	if name == "Standard" {
		return ""
	}
	return name
}

// isKnownInfusion accepts "", "Standard", or any name listed in
// db.InfuseTypes.
func isKnownInfusion(name string) bool {
	if name == "" || name == "Standard" {
		return true
	}
	for _, t := range db.InfuseTypes {
		if t.Name == name {
			return true
		}
	}
	return false
}

// ClampUpgrade bounds a requested upgrade level to [0, max]. Used by the
// add path so the encoded item ID can never carry a level above the
// item's real MaxUpgrade (which would produce a permanently
// out-of-range item). Relocated from app.go so backend packages (e.g.
// the templates plan layer planned in spec/56 §14.4) can reuse it
// without pulling in the main package.
func ClampUpgrade(requested, max int) int {
	if max < 0 {
		max = 0
	}
	if requested < 0 {
		return 0
	}
	if requested > max {
		return max
	}
	return requested
}
