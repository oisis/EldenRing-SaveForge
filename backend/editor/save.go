package editor

import (
	"encoding/binary"
	"fmt"
	"sort"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
	"github.com/oisis/EldenRing-SaveForge/backend/db"
)

// HandlesByUID maps editor UIDs to allocated GaItem handles after a
// successful ApplyWorkspaceSave. UID format for existing items is
// "hnd:0x%08X" (handle never changes — kept stable across transfers and
// reorders), or "hnd:0x%08X:<container>:<slot>" for a handle that repeats
// across records in the same snapshot (e.g. several copies of the same
// talisman — see classifyRecord), and "new:N" for added items (handle
// freshly minted by AddItemsToSlotBatch). Removed items are absent from
// this map. Callers use this to follow the same item through subsequent
// edits.
type HandlesByUID map[string]uint32

// ApplyWorkspaceSave is the Phase 4B commit path. It validates the
// workspace, rejects out-of-scope or unsafe edits, then writes a
// reorder + add + transfer + remove + weapon-upgrade + pending-AoW plan
// into slot.Data in place (existing records never move) plus targeted GaItem
// patches.
//
// In scope for Phase 4B (extends Phase 3B):
//   - reorder existing editable items within their original container
//   - transfer existing editable items between Inventory and Storage —
//     OriginalHandle is preserved, the GaItem stays in place, and only
//     the inventory record is moved; the old row is cleared and the record
//     takes an empty row of the destination
//   - remove existing editable items from the workspace — their record
//     is absent from both containers post-save; GaItem stays in
//     slot.GaItems / slot.GaMap (conservative no-GC policy — see notes
//     under "GaItem GC policy" below)
//   - add new editable items (Source=Added) — allocates real handles
//     and GaItem entries via core.AddItemsToSlotBatch
//   - patch weapon ItemID for existing items with upgrade/infusion
//     changes via core.PatchWeaponItemID (works correctly for
//     transferred weapons too — patch keys on handle, not container)
//   - apply pending AoW edits (Phase 4B):
//   - PendingAoWItemID != 0 — allocate a fresh AoW GaItem via
//     core.PatchWeaponAoW (never reuses a handle, so two weapons
//     setting the same AoW item get distinct handles)
//   - PendingAoWClear == true — patch weapon's AoWGaItemHandle
//     field to the canonical no-custom sentinel via
//     core.PatchWeaponAoWHandle (in-place, no rebuild)
//   - preserve unsupported/pass-through records at their original
//     physical SlotIndex
//
// Still rejected with clear errors (slot.Data left untouched):
//   - workspace validation errors (including the new
//     CodePendingAoWConflict)
//   - any pending AoW set whose AoW item is not category "ashes_of_war"
//   - any pending AoW set whose (aow, weapon) compatibility is known
//     and false, or unknown (fail-closed)
//   - missing baseline data (session created without baseline tracking)
//   - inventory or storage capacity exceeded by the final layout
//   - pass-through SlotIndex collisions
//
// GaItem GC policy (Phase 3B):
//   - Removed items leave their GaItem record orphaned in slot.GaItems
//     and slot.GaMap. No record in slot.Data references them after the
//     save, so they do not show up in any container.
//   - We do NOT call RepairOrphanedGaItems automatically. The trade-off
//     is a small amount of wasted GaItem array space versus the safety
//     risk of an under-tested GC sweep mutating shared state.
//   - Future Phase 4+ may add explicit GC when AoW work lands and the
//     ownership model is fully understood.
//
// Atomicity contract:
//   - Callers MUST snapshot slot via core.SnapshotSlot BEFORE calling
//     this function and call core.RestoreSlot on a non-nil error to
//     roll back partial state.
//   - This function does NOT manage its own undo. It only guarantees
//     all rejection checks run BEFORE any mutation; if a check fails,
//     slot.Data is byte-identical to the input.
//   - Once writes begin (after the rejection block), an error means
//     slot.Data has been partially mutated. Caller MUST roll back.
func ApplyWorkspaceSave(slot *core.SaveSlot, snap *InventoryWorkspaceSnapshot, baseline map[string]ContainerKind) (HandlesByUID, error) {
	if slot == nil || snap == nil {
		return nil, fmt.Errorf("ApplyWorkspaceSave: nil slot or snapshot")
	}

	// ── Pre-flight rejection checks (no mutation) ─────────────────
	rep := Validate(*snap)
	// ponytail: these codes represent pre-existing or in-progress repair
	// states — they cannot be hard blockers because Fix-single repairs one
	// item at a time while others remain unfixed. Only errors that would
	// corrupt the physical write are blocking.
	nonBlocking := map[string]bool{
		CodeDuplicateUID:       true,
		CodeDuplicateHandle:    true,
		CodeUpgradeOutOfRange:  true,
		CodePendingAoWUnknown:  true,
		CodePendingAoWConflict: true,
	}
	var blockingErr *WorkspaceValidationIssue
	for i := range rep.Errors {
		if !nonBlocking[rep.Errors[i].Code] {
			blockingErr = &rep.Errors[i]
			break
		}
	}
	if blockingErr != nil {
		return nil, fmt.Errorf("ApplyWorkspaceSave: workspace fails validation: %d error(s) (first: %s)",
			len(rep.Errors), blockingErr.Message)
	}

	if baseline == nil {
		return nil, fmt.Errorf("ApplyWorkspaceSave: session missing baseline record map (requires a session created with baseline tracking)")
	}
	// Pending AoW pre-flight (Phase 4B). Collect intents first so
	// execution and validation share one source of truth; validation
	// runs before any mutation so slot.Data stays byte-identical on
	// rejection.
	aowChanges := collectPendingAoWChanges(snap)
	if err := validatePendingAoWChanges(aowChanges); err != nil {
		return nil, err
	}
	// Note: transfer and remove are now in-scope. We still compute the
	// plans up-front so any future per-action validation has a single
	// well-tested entry point. The layout below realises these plans:
	// rows of removed and transferred-out items are cleared; transferred
	// items appear in their new container's editable list, so they're
	// written there with their original handle preserved.
	_ = detectRemovedEditableHandles(snap, baseline)
	_ = detectTransferredEditableItems(snap, baseline)

	// Capacity pre-check (also runs in writeContainerLayout, but doing
	// it up-front keeps slot.Data untouched on rejection).
	if invTotal := len(snap.InventoryItems) + len(snap.UnsupportedInventoryRecords); invTotal > core.CommonItemCount {
		return nil, fmt.Errorf("ApplyWorkspaceSave: inventory capacity exceeded: %d > %d",
			invTotal, core.CommonItemCount)
	}
	if stoTotal := len(snap.StorageItems) + len(snap.UnsupportedStorageRecords); stoTotal > core.StorageCommonCount {
		return nil, fmt.Errorf("ApplyWorkspaceSave: storage capacity exceeded: %d > %d",
			stoTotal, core.StorageCommonCount)
	}

	// Pass-through SlotIndex uniqueness check (before any writes).
	if err := validatePassThroughIndices(snap.UnsupportedInventoryRecords, core.CommonItemCount, "inventory"); err != nil {
		return nil, err
	}
	if err := validatePassThroughIndices(snap.UnsupportedStorageRecords, core.StorageCommonCount, "storage"); err != nil {
		return nil, err
	}

	// ── Step 0: free the rows of removed and transferred-out records and
	// unequip them before a new record can reuse a freed row
	links := core.LiveEquipmentLinks(slot)
	for _, kind := range []ContainerKind{ContainerInventory, ContainerStorage} {
		if err := clearDepartedRecords(slot, snap, kind, baseline); err != nil {
			return nil, fmt.Errorf("ApplyWorkspaceSave: %w", err)
		}
	}
	core.ReconcileInventoryHeader(slot)
	core.ReconcileStorageHeader(slot)
	if err := links.ClearBroken(slot); err != nil {
		return nil, fmt.Errorf("ApplyWorkspaceSave: %w", err)
	}

	// ── Step 1: add new editable items ────────────────────────────
	handles := HandlesByUID{}
	if err := executeAdds(slot, snap, handles); err != nil {
		return nil, fmt.Errorf("ApplyWorkspaceSave: %w", err)
	}

	// Populate handles map for existing items (so callers always have
	// a UID → handle entry per editable record).
	for _, it := range snap.InventoryItems {
		if it.Source == ItemSourceOriginal && it.OriginalHandle != 0 {
			handles[it.UID] = it.OriginalHandle
		}
	}
	for _, it := range snap.StorageItems {
		if it.Source == ItemSourceOriginal && it.OriginalHandle != 0 {
			handles[it.UID] = it.OriginalHandle
		}
	}

	// ── Step 2: patch weapon ItemID for upgrade/infusion changes ──
	if err := executeWeaponPatches(slot, snap.InventoryItems); err != nil {
		return nil, fmt.Errorf("ApplyWorkspaceSave: %w", err)
	}
	if err := executeWeaponPatches(slot, snap.StorageItems); err != nil {
		return nil, fmt.Errorf("ApplyWorkspaceSave: %w", err)
	}

	// ── Step 2.5: apply pending AoW patches (Phase 4B) ────────────
	// Runs AFTER executeAdds so added weapons have real handles, and
	// AFTER executeWeaponPatches so any upgrade/infusion-driven ItemID
	// change has already settled (compatibility was validated against
	// the workspace's effective ItemID up-front).
	if err := executePendingAoWPatches(slot, snap, aowChanges); err != nil {
		return nil, fmt.Errorf("ApplyWorkspaceSave: %w", err)
	}

	// ── Step 3: write both containers, keeping existing rows ──────
	if err := writeContainerLayout(slot, snap, ContainerInventory, baseline); err != nil {
		return nil, fmt.Errorf("ApplyWorkspaceSave: write inventory: %w", err)
	}
	if err := writeContainerLayout(slot, snap, ContainerStorage, baseline); err != nil {
		return nil, fmt.Errorf("ApplyWorkspaceSave: write storage: %w", err)
	}

	// Header reconciliation — mirrors what legacy ReorderStorage does.
	core.ReconcileInventoryHeader(slot)
	core.ReconcileStorageHeader(slot)

	return handles, nil
}

// pendingAoWChange is a single pending AoW intent extracted from the
// workspace at save time. Exactly one of (AoWItemID != 0) or Clear is
// true — collect rejects ambiguous state up-front.
//
// WeaponItemID is the workspace's effective ItemID at collect time
// (may include pending upgrade/infusion offset); IsAshOfWarCompatibleWithWeapon
// uses fuzzy DB resolution so the upgrade offset doesn't matter for
// compatibility — the underlying weapon type drives the gate.
type pendingAoWChange struct {
	UID          string
	Container    ContainerKind
	WeaponItemID uint32
	WeaponName   string
	AoWItemID    uint32 // 0 ⇒ clear
	Clear        bool
}

// collectPendingAoWChanges walks both editable lists and returns one
// pendingAoWChange per weapon with a pending AoW intent
// (PendingAoWItemID != 0 OR PendingAoWClear == true). Non-weapon
// editables and items with no pending AoW edit are skipped.
//
// Items with conflicting state (clear + set) are skipped here — the
// validator catches them via CodePendingAoWConflict before execution.
func collectPendingAoWChanges(snap *InventoryWorkspaceSnapshot) []pendingAoWChange {
	var out []pendingAoWChange
	gather := func(items []EditableItem, container ContainerKind) {
		for i := range items {
			it := &items[i]
			if !it.IsWeapon {
				continue
			}
			switch {
			case it.PendingAoWClear && it.PendingAoWItemID != 0:
				// Conflicting state — let validator surface it.
				continue
			case it.PendingAoWClear:
				out = append(out, pendingAoWChange{
					UID: it.UID, Container: container,
					WeaponItemID: it.ItemID, WeaponName: it.Name,
					Clear: true,
				})
			case it.PendingAoWItemID != 0:
				out = append(out, pendingAoWChange{
					UID: it.UID, Container: container,
					WeaponItemID: it.ItemID, WeaponName: it.Name,
					AoWItemID: it.PendingAoWItemID,
				})
			}
		}
	}
	gather(snap.InventoryItems, ContainerInventory)
	gather(snap.StorageItems, ContainerStorage)
	return out
}

// validatePendingAoWChanges performs read-only checks against the DB.
// Runs BEFORE any mutation so slot.Data stays untouched on rejection.
//
// Rules:
//   - Clear intents pass unconditionally — the no-custom sentinel is
//     always a legal AoW state.
//   - Set intents must resolve to a known DB item with category
//     "ashes_of_war".
//   - (aow, weapon) compatibility must be true. Fail-closed on unknown
//     compatibility (e.g., DLC weapons not yet wired into the compat
//     bitmask) so save never silently produces a state the game can't
//     load.
func validatePendingAoWChanges(changes []pendingAoWChange) error {
	for _, c := range changes {
		if c.Clear {
			continue
		}
		aow, _ := db.GetItemDataFuzzy(c.AoWItemID)
		if aow.Name == "" {
			return fmt.Errorf("ApplyWorkspaceSave: pending AoW 0x%08X unknown in DB (weapon %s)",
				c.AoWItemID, c.WeaponName)
		}
		if aow.Category != "ashes_of_war" {
			return fmt.Errorf("ApplyWorkspaceSave: pending AoW 0x%08X (%s) is category %q, not ashes_of_war (weapon %s)",
				c.AoWItemID, aow.Name, aow.Category, c.WeaponName)
		}
		wep, _ := db.GetItemDataFuzzy(c.WeaponItemID)
		compat, known := db.IsAshOfWarCompatibleWithWeapon(c.AoWItemID, c.WeaponItemID)
		if !known {
			return fmt.Errorf("ApplyWorkspaceSave: AoW/weapon compatibility unknown for AoW %s (0x%08X) on weapon %s (0x%08X, category %q, WepType=%d) — refusing fail-closed",
				aow.Name, c.AoWItemID, c.WeaponName, c.WeaponItemID, wep.Category, wep.WepType)
		}
		if !compat {
			return fmt.Errorf("ApplyWorkspaceSave: AoW %s (0x%08X) is not compatible with weapon %s (0x%08X, WepType=%d)",
				aow.Name, c.AoWItemID, c.WeaponName, c.WeaponItemID, wep.WepType)
		}
	}
	return nil
}

// executePendingAoWPatches applies each pendingAoWChange to slot via
// core helpers. Set intents allocate a fresh AoW GaItem and rebuild the
// slot; clear intents patch in-place. Each call re-resolves the weapon
// handle from snap so added weapons (assigned a real handle by
// executeAdds) are found correctly.
//
// Shared-handle prevention: core.PatchWeaponAoW always mints a new
// handle via generateUniqueHandle, so even N pending sets targeting
// the same AoW itemID across N weapons produce N distinct handles.
//
// Old AoW GaItems left behind by a clear or by a replaced custom AoW
// are intentionally NOT garbage-collected (Phase 4B policy — see the
// notes under ApplyWorkspaceSave's docstring).
func executePendingAoWPatches(slot *core.SaveSlot, snap *InventoryWorkspaceSnapshot, changes []pendingAoWChange) error {
	for _, c := range changes {
		handle := lookupHandleByUID(snap, c.UID)
		if handle == 0 {
			return fmt.Errorf("pending AoW on %s: weapon handle not resolved (UID=%q)",
				c.WeaponName, c.UID)
		}
		if c.Clear {
			if err := core.PatchWeaponAoWHandle(slot, handle, core.NoCustomAoWHandle); err != nil {
				return fmt.Errorf("clear AoW on %s (handle 0x%08X): %w",
					c.WeaponName, handle, err)
			}
			continue
		}
		if err := core.PatchWeaponAoW(slot, handle, c.AoWItemID); err != nil {
			return fmt.Errorf("set AoW 0x%08X on %s (handle 0x%08X): %w",
				c.AoWItemID, c.WeaponName, handle, err)
		}
	}
	return nil
}

// lookupHandleByUID finds the editable item with the given UID across
// both containers and returns its OriginalHandle (0 if not found).
// Used by executePendingAoWPatches after executeAdds has populated
// handles for Source=Added items.
func lookupHandleByUID(snap *InventoryWorkspaceSnapshot, uid string) uint32 {
	for _, it := range snap.InventoryItems {
		if it.UID == uid {
			return it.OriginalHandle
		}
	}
	for _, it := range snap.StorageItems {
		if it.UID == uid {
			return it.OriginalHandle
		}
	}
	return 0
}

// currentEditableContainerMap collapses both editable container slices
// into a (record UID → container) map for Source=Original items with a
// real handle. Added items and zero handles are skipped — they're not
// represented in the baseline. Keyed by UID rather than OriginalHandle
// because a handle alone does not identify a physical record — talisman
// (and other item-derived) handles are legitimately shared by several
// records. Shared by both detection helpers.
func currentEditableContainerMap(snap *InventoryWorkspaceSnapshot) map[string]ContainerKind {
	out := make(map[string]ContainerKind, len(snap.InventoryItems)+len(snap.StorageItems))
	for _, it := range snap.InventoryItems {
		if it.Source == ItemSourceOriginal && it.OriginalHandle != 0 {
			out[it.UID] = ContainerInventory
		}
	}
	for _, it := range snap.StorageItems {
		if it.Source == ItemSourceOriginal && it.OriginalHandle != 0 {
			out[it.UID] = ContainerStorage
		}
	}
	return out
}

// detectRemovedEditableHandles returns the baseline record UIDs that no
// longer appear in the workspace's editable lists. Added items are not
// considered — they're not in the baseline to begin with. Used by
// callers that want to know which removals are about to be committed
// (e.g., for future GC bookkeeping or telemetry); the actual record
// removal happens in clearDepartedRecords, which keeps only the rows of
// items present in the workspace.
func detectRemovedEditableHandles(snap *InventoryWorkspaceSnapshot, baseline map[string]ContainerKind) []string {
	if baseline == nil {
		return nil
	}
	current := currentEditableContainerMap(snap)
	var removed []string
	for uid := range baseline {
		if _, present := current[uid]; !present {
			removed = append(removed, uid)
		}
	}
	return removed
}

// detectTransferredEditableItems returns the baseline records whose
// container differs in the current workspace, mapped (by UID) to their
// new container. Added items are ignored (no baseline entry). Reorder
// within the same container is not flagged. Used the same way as
// detectRemovedEditableHandles — informational; the save realises the move
// by writing the item into its new container.
func detectTransferredEditableItems(snap *InventoryWorkspaceSnapshot, baseline map[string]ContainerKind) map[string]ContainerKind {
	if baseline == nil {
		return nil
	}
	current := currentEditableContainerMap(snap)
	out := map[string]ContainerKind{}
	for uid, orig := range baseline {
		cur, present := current[uid]
		if !present {
			continue
		}
		if cur != orig {
			out[uid] = cur
		}
	}
	return out
}

// validatePassThroughIndices ensures the pass-through SlotIndices fit
// the container and don't collide. Runs before any binary writes.
func validatePassThroughIndices(records []RawInventoryRecord, capacity int, kindName string) error {
	seen := make(map[int]uint32, len(records))
	for _, p := range records {
		if p.SlotIndex < 0 || p.SlotIndex >= capacity {
			return fmt.Errorf("ApplyWorkspaceSave: %s pass-through SlotIndex %d out of range [0,%d)",
				kindName, p.SlotIndex, capacity)
		}
		if other, dup := seen[p.SlotIndex]; dup {
			return fmt.Errorf("ApplyWorkspaceSave: %s pass-through SlotIndex %d duplicated (handles 0x%08X and 0x%08X)",
				kindName, p.SlotIndex, other, p.Handle)
		}
		seen[p.SlotIndex] = p.Handle
	}
	return nil
}

// executeAdds materialises each Source=Added EditableItem in slot by
// calling core.AddItemsToSlotBatch one item at a time. The diff against
// pre-call GaMap yields the freshly minted handle for that item.
//
// Single-item batching makes handle attribution unambiguous: two
// concurrently-added weapons of the same itemID would otherwise produce
// two new GaMap entries we couldn't tell apart by content alone.
//
// For stackable items (talisman / goods) that already have a synthetic
// handle in GaMap, we reuse it directly and skip AddItemsToSlotBatch.
// writeContainerLayout then writes a record with that handle into an empty
// row with the workspace's quantity.
func executeAdds(slot *core.SaveSlot, snap *InventoryWorkspaceSnapshot, handles HandlesByUID) error {
	// Gather pointers so we can mutate OriginalHandle in place.
	added := []*EditableItem{}
	for i := range snap.InventoryItems {
		if snap.InventoryItems[i].Source == ItemSourceAdded {
			added = append(added, &snap.InventoryItems[i])
		}
	}
	for i := range snap.StorageItems {
		if snap.StorageItems[i].Source == ItemSourceAdded {
			added = append(added, &snap.StorageItems[i])
		}
	}

	for _, it := range added {
		handlePrefix := db.ItemIDToHandlePrefix(it.ItemID)
		isStackable := handlePrefix == core.ItemTypeItem || handlePrefix == core.ItemTypeAccessory

		// Stackable + already in GaMap: reuse existing handle, no allocation.
		if isStackable {
			if reused, ok := findHandleForItemID(slot.GaMap, it.ItemID); ok {
				it.OriginalHandle = reused
				handles[it.UID] = reused
				continue
			}
		}

		gaMapBefore := snapshotGaMap(slot.GaMap)
		req := core.ItemToAdd{ItemID: it.ItemID}
		if it.Container == ContainerInventory {
			req.InvQty = int(it.Quantity)
		} else {
			req.StorageQty = int(it.Quantity)
		}
		if err := core.AddItemsToSlotBatch(slot, []core.ItemToAdd{req}); err != nil {
			return fmt.Errorf("add %s (0x%08X): %w", it.Name, it.ItemID, err)
		}
		newH, err := pickNewHandle(slot.GaMap, gaMapBefore, it.ItemID)
		if err != nil {
			return fmt.Errorf("identify new handle for %s: %w", it.Name, err)
		}
		it.OriginalHandle = newH
		handles[it.UID] = newH
	}
	return nil
}

// executeWeaponPatches applies upgrade / infusion changes for existing
// (Source=Original) weapon items whose workspace ItemID has diverged
// from the current slot.GaMap binding. Non-weapons are skipped silently
// (Phase 1.7 only supports weapon edits anyway).
func executeWeaponPatches(slot *core.SaveSlot, items []EditableItem) error {
	for _, it := range items {
		if it.Source != ItemSourceOriginal || it.OriginalHandle == 0 {
			continue
		}
		if !it.IsWeapon {
			continue
		}
		currentID, ok := slot.GaMap[it.OriginalHandle]
		if !ok {
			continue
		}
		if currentID == it.ItemID {
			continue
		}
		if err := core.PatchWeaponItemID(slot, it.OriginalHandle, currentID, it.ItemID); err != nil {
			return fmt.Errorf("patch weapon 0x%08X (%s) %X→%X: %w",
				it.OriginalHandle, it.Name, currentID, it.ItemID, err)
		}
	}
	return nil
}

// containerRegion describes the CommonItems block of one container together
// with the workspace records that belong to it.
type containerRegion struct {
	editables   []EditableItem
	passthrough []RawInventoryRecord
	startOff    int
	capacity    int
	equip       *core.EquipInventoryData
}

// resolveContainerRegion returns ok=false for a container that does not exist
// in the slot and has nothing to write.
func resolveContainerRegion(slot *core.SaveSlot, snap *InventoryWorkspaceSnapshot, kind ContainerKind) (containerRegion, bool, error) {
	r := containerRegion{}
	var missing bool
	if kind == ContainerInventory {
		r = containerRegion{snap.InventoryItems, snap.UnsupportedInventoryRecords,
			slot.MagicOffset + core.InvStartFromMagic, core.CommonItemCount, &slot.Inventory}
		missing = slot.MagicOffset <= 0
	} else {
		r = containerRegion{snap.StorageItems, snap.UnsupportedStorageRecords,
			slot.StorageBoxOffset + core.StorageHeaderSkip, core.StorageCommonCount, &slot.Storage}
		missing = slot.StorageBoxOffset == 0
	}
	if missing {
		if len(r.editables) == 0 && len(r.passthrough) == 0 {
			return r, false, nil
		}
		return r, false, fmt.Errorf("%s offset=0 but workspace has %d editable + %d pass-through",
			kind, len(r.editables), len(r.passthrough))
	}
	if endOff := r.startOff + r.capacity*core.InvRecordLen; endOff > len(slot.Data) {
		return r, false, fmt.Errorf("slot.Data too short for %s container (%d < %d)", kind, len(slot.Data), endOff)
	}
	return r, true, nil
}

// staysInPlace reports whether the item's record is already in this container,
// so it keeps its physical row.
func staysInPlace(it EditableItem, kind ContainerKind, baseline map[string]ContainerKind) bool {
	return it.Source == ItemSourceOriginal && it.OriginalSlotIndex >= 0 && baseline[it.UID] == kind
}

func (r containerRegion) record(slot *core.SaveSlot, row int) []byte {
	off := r.startOff + row*core.InvRecordLen
	return slot.Data[off : off+core.InvRecordLen]
}

func (r containerRegion) handleAt(slot *core.SaveSlot, row int) uint32 {
	return binary.LittleEndian.Uint32(r.record(slot, row))
}

func (r containerRegion) isEmptyRow(slot *core.SaveSlot, row int) bool {
	h := r.handleAt(slot, row)
	return h == core.GaHandleEmpty || h == core.GaHandleInvalid
}

func writeInventoryRecord(dst []byte, handle, qty, acq uint32) {
	binary.LittleEndian.PutUint32(dst, handle)
	binary.LittleEndian.PutUint32(dst[4:], qty)
	binary.LittleEndian.PutUint32(dst[8:], acq)
}

// clearDepartedRecords zeroes the rows of removed and transferred-out records.
// Every other row keeps its bytes: equipment refers to physical rows.
func clearDepartedRecords(slot *core.SaveSlot, snap *InventoryWorkspaceSnapshot, kind ContainerKind, baseline map[string]ContainerKind) error {
	r, ok, err := resolveContainerRegion(slot, snap, kind)
	if !ok {
		return err
	}
	keep := make(map[int]bool, len(r.editables)+len(r.passthrough))
	for _, p := range r.passthrough {
		keep[p.SlotIndex] = true
	}
	for _, it := range r.editables {
		if staysInPlace(it, kind, baseline) {
			keep[it.OriginalSlotIndex] = true
		}
	}
	for row := 0; row < r.capacity; row++ {
		if !keep[row] && !r.isEmptyRow(slot, row) {
			clear(r.record(slot, row))
			core.ReleaseRecordRow(slot, kind == ContainerStorage, row)
		}
	}
	rebuildInMemoryCommonItems(slot, r.startOff, r.capacity, r.equip, kind == ContainerInventory)
	return nil
}

// placeRecords assigns a physical row to every editable record. Records that
// stay keep theirs; incoming ones take the row core already wrote for them or
// else the first empty row. isNew marks the latter.
func placeRecords(slot *core.SaveSlot, r containerRegion, kind ContainerKind, baseline map[string]ContainerKind) (rows []int, isNew []bool, err error) {
	rows = make([]int, len(r.editables))
	isNew = make([]bool, len(r.editables))
	claimed := make(map[int]bool, len(r.editables)+len(r.passthrough))
	for _, p := range r.passthrough {
		claimed[p.SlotIndex] = true
	}
	for i, it := range r.editables {
		rows[i] = -1
		if staysInPlace(it, kind, baseline) {
			rows[i] = it.OriginalSlotIndex
			claimed[rows[i]] = true
		}
	}
	for i, it := range r.editables {
		for row := 0; rows[i] < 0 && row < r.capacity; row++ {
			if !claimed[row] && r.handleAt(slot, row) == it.OriginalHandle {
				rows[i] = row
				claimed[row] = true
			}
		}
	}
	free := 0
	for i := range r.editables {
		if rows[i] >= 0 {
			continue
		}
		for free < r.capacity && (claimed[free] || !r.isEmptyRow(slot, free)) {
			free++
		}
		if free >= r.capacity {
			return nil, nil, fmt.Errorf("%s container ran out of free slots", kind)
		}
		rows[i], isNew[i] = free, true
		claimed[free] = true
	}
	return rows, isNew, nil
}

// acquisitionPool returns the sorted indices to hand out in Position order: the
// ones the records already own plus a fresh one, in an unused sort bucket, for
// each new record. An unchanged order therefore keeps every index, and records
// added at the end get the fresh ones.
func acquisitionPool(slot *core.SaveSlot, r containerRegion, storage bool, rows []int, isNew []bool) []uint32 {
	usedBuckets := make(map[uint32]bool)
	for row := 0; row < r.capacity; row++ {
		if !r.isEmptyRow(slot, row) {
			usedBuckets[binary.LittleEndian.Uint32(r.record(slot, row)[8:])>>1] = true
		}
	}
	pool := make([]uint32, len(rows))
	next := core.NextRecordIndex(slot, storage)
	for i, it := range r.editables {
		switch {
		case isNew[i]:
			for usedBuckets[next>>1] {
				next += 2
			}
			pool[i] = next
			next += 2
		case it.Source == ItemSourceOriginal && rows[i] == it.OriginalSlotIndex:
			pool[i] = it.AcquisitionIndex
		default: // written by core during executeAdds
			pool[i] = binary.LittleEndian.Uint32(r.record(slot, rows[i])[8:])
		}
	}
	sort.Slice(pool, func(i, j int) bool { return pool[i] < pool[j] })
	return pool
}

// writeContainerLayout writes the workspace records of one container into
// slot.Data without moving existing ones. The game sorts by acquisition index,
// so a reorder only rewrites indices, and a no-op save is byte-identical.
// Rows of departed records must already be cleared (clearDepartedRecords).
func writeContainerLayout(slot *core.SaveSlot, snap *InventoryWorkspaceSnapshot, kind ContainerKind, baseline map[string]ContainerKind) error {
	r, ok, err := resolveContainerRegion(slot, snap, kind)
	if !ok {
		return err
	}
	rows, isNew, err := placeRecords(slot, r, kind, baseline)
	if err != nil {
		return err
	}
	pool := acquisitionPool(slot, r, kind == ContainerStorage, rows, isNew)

	for _, p := range r.passthrough {
		writeInventoryRecord(r.record(slot, p.SlotIndex), p.Handle, p.Quantity, p.AcquisitionIndex)
	}
	incoming := 0
	for i, it := range r.editables {
		writeInventoryRecord(r.record(slot, rows[i]), it.OriginalHandle, it.Quantity, pool[i])
		if !staysInPlace(it, kind, baseline) {
			incoming++
		}
	}

	rebuildInMemoryCommonItems(slot, r.startOff, r.capacity, r.equip, kind == ContainerInventory)
	if incoming > 0 {
		core.AdvanceRecordCounters(slot, kind == ContainerStorage, pool[len(pool)-1])
	}
	return nil
}

// rebuildInMemoryCommonItems syncs equip.CommonItems with the freshly
// written slot.Data records. Inventory keeps a fixed-size array (one
// entry per physical slot, empties as zero handles); storage uses the
// compacted ReadStorage convention.
func rebuildInMemoryCommonItems(slot *core.SaveSlot, startOff, capacity int, equip *core.EquipInventoryData, fullSize bool) {
	if fullSize {
		out := make([]core.InventoryItem, capacity)
		for i := 0; i < capacity; i++ {
			off := startOff + i*core.InvRecordLen
			out[i] = core.InventoryItem{
				GaItemHandle: binary.LittleEndian.Uint32(slot.Data[off:]),
				Quantity:     binary.LittleEndian.Uint32(slot.Data[off+4:]),
				Index:        binary.LittleEndian.Uint32(slot.Data[off+8:]),
			}
		}
		equip.CommonItems = out
		return
	}
	out := []core.InventoryItem{}
	for i := 0; i < capacity; i++ {
		off := startOff + i*core.InvRecordLen
		h := binary.LittleEndian.Uint32(slot.Data[off:])
		if h == core.GaHandleEmpty || h == core.GaHandleInvalid {
			continue
		}
		out = append(out, core.InventoryItem{
			GaItemHandle: h,
			Quantity:     binary.LittleEndian.Uint32(slot.Data[off+4:]),
			Index:        binary.LittleEndian.Uint32(slot.Data[off+8:]),
		})
	}
	equip.CommonItems = out
}

// snapshotGaMap captures a shallow copy of slot.GaMap before
// AddItemsToSlotBatch. The diff after lets executeAdds identify the
// fresh handle minted for the added EditableItem.
func snapshotGaMap(m map[uint32]uint32) map[uint32]uint32 {
	out := make(map[uint32]uint32, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// pickNewHandle returns the handle present in `after` but not `before`,
// where after[h] == wantID. Errors on zero or multiple candidates so
// the caller never silently grabs the wrong handle.
func pickNewHandle(after, before map[uint32]uint32, wantID uint32) (uint32, error) {
	var candidates []uint32
	for h, id := range after {
		if _, hadBefore := before[h]; hadBefore {
			continue
		}
		if id != wantID {
			continue
		}
		candidates = append(candidates, h)
	}
	if len(candidates) == 0 {
		return 0, fmt.Errorf("no new handle minted for itemID 0x%08X", wantID)
	}
	if len(candidates) > 1 {
		return 0, fmt.Errorf("ambiguous new handles for itemID 0x%08X: %d candidates", wantID, len(candidates))
	}
	return candidates[0], nil
}

// findHandleForItemID looks up a stackable handle already present in
// GaMap for the requested itemID. Used for stackable adds (talisman /
// goods) so we reuse the existing synthetic handle instead of letting
// AddItemsToSlotBatch attempt a fresh allocation.
func findHandleForItemID(m map[uint32]uint32, itemID uint32) (uint32, bool) {
	for h, id := range m {
		if id == itemID {
			return h, true
		}
	}
	return 0, false
}
