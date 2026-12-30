package application

import (
	"fmt"
	"slices"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
	"github.com/oisis/EldenRing-SaveForge/backend/db"
	"github.com/oisis/EldenRing-SaveForge/backend/db/data"
	"github.com/oisis/EldenRing-SaveForge/backend/editor"
	"github.com/oisis/EldenRing-SaveForge/backend/templates"
	"github.com/oisis/EldenRing-SaveForge/backend/vm"
)

// applyBuildTemplateDirect writes every selected section of a template into the
// character as one change: profile and stats, items, order, equipment, spells,
// quick slots. It needs no Sort Order session; an open session without unsaved
// changes is closed, one with changes blocks the apply.
//
// The order of the steps matters. Items go in before the equipment, because an
// equipment slot refers to a record the character holds. Records are reordered
// before equipping only for readability: reordering moves acquisition indices
// and never rows.
//
// A nil error with Applied=false carries the reason in Preview.Errors, or no
// error at all when the character already matches the template. In both cases the
// slot is exactly as it was.
func (a *App) applyBuildTemplateDirect(charIdx int, jsonText string, opts ApplyTemplateV2Options) (ApplyTemplateV2Result, error) {
	reject := func(code, format string, args ...any) (ApplyTemplateV2Result, error) {
		return ApplyTemplateV2Result{CharIndex: charIdx, Preview: singleErrorPreview(code, fmt.Sprintf(format, args...))}, nil
	}
	if err := validateWeaponLevelOverride(opts.WeaponLevelOverride); err != nil {
		return reject(templates.IssueCodeStructureInvalid, "%s", err)
	}
	if opts.ClassOverride != nil && !opts.DeriveLevelFromStats {
		return reject(templates.IssueCodeStructureInvalid, "class override requires deriveLevelFromStats=true")
	}
	tpl, err := templates.ParseBuildTemplateJSON([]byte(jsonText))
	if err != nil {
		return reject(templates.IssueCodeStructureInvalid, "%s", err)
	}
	report := templates.PreviewBuildTemplateImport(tpl, templates.ImportPreviewOptions{Mode: "append", DirectApply: true})
	if !report.OK {
		return ApplyTemplateV2Result{CharIndex: charIdx, Preview: report}, nil
	}
	if tpl.Selection != nil && tpl.Selection.Items.HasAny() && tpl.Selection.InventoryWorkspace.HasAny() {
		return reject(templates.IssueCodeItemsV1V2Mix, "a template cannot carry both items and the older inventory.workspace section")
	}
	tpl = templates.NormalizeToItems(tpl)
	report.Warnings = append(report.Warnings, ignoredApplyOptionWarnings(tpl, opts)...)

	// Runs after every lock below is released. Only a finished apply makes the
	// open session stale; a refused one leaves it usable.
	staleSession := ""
	defer func() {
		if staleSession != "" {
			_ = a.DiscardInventoryEditSession(staleSession)
		}
	}()

	a.saveMu.RLock()
	defer a.saveMu.RUnlock()
	if a.save == nil {
		return ApplyTemplateV2Result{CharIndex: charIdx}, fmt.Errorf("no save loaded")
	}
	if charIdx < 0 || charIdx >= len(a.save.Slots) {
		return ApplyTemplateV2Result{CharIndex: charIdx}, fmt.Errorf("invalid character index %d", charIdx)
	}
	// Holding the session keeps the user from editing it while its character
	// changes. Lock order as in SaveInventoryWorkspaceChanges: save, session, slot.
	sess := a.holdEditSession(charIdx)
	if sess != nil {
		defer sess.Unlock()
		if sess.Workspace.Dirty {
			return reject(templates.IssueCodeInventorySessionInvalid, "The Sort Order editor has unsaved changes for this character. Save or discard them, then apply the template.")
		}
	}

	a.slotMu[charIdx].Lock()
	defer a.slotMu[charIdx].Unlock()
	if !a.save.ActiveSlots[charIdx] {
		return reject(templates.IssueCodeStructureInvalid, "character slot %d is empty", charIdx+1)
	}

	slot := &a.save.Slots[charIdx]
	apply := &directTemplateApply{app: a, charIdx: charIdx, slot: slot, tpl: tpl, opts: opts, report: report}
	apply.result.CharIndex = charIdx
	apply.storageSeries = a.storageAddSessions[charIdx]

	before := a.buildSlotSnapshotLocked(charIdx)
	snapshot := core.SnapshotSlot(slot)
	summary := a.save.ProfileSummaries[charIdx]
	rollback := func() {
		core.RestoreSlot(slot, snapshot)
		a.save.ProfileSummaries[charIdx] = summary
	}

	ok, err := apply.run()
	if err != nil {
		rollback()
		return ApplyTemplateV2Result{CharIndex: charIdx, Preview: buildApplyErrorReport(apply.report, err)}, nil
	}
	if !ok {
		rollback()
		return ApplyTemplateV2Result{CharIndex: charIdx, Preview: apply.report, SkippedFields: apply.skipped}, nil
	}
	character, err := vm.MapParsedSlotToVM(slot)
	if err != nil {
		rollback()
		return ApplyTemplateV2Result{CharIndex: charIdx, Preview: apply.report}, fmt.Errorf("re-read character: %w", err)
	}

	a.pushUndoSnapshotLocked(charIdx, before)
	a.storageAddSessions[charIdx] = apply.storageSeries
	result := apply.result
	result.Preview = apply.report
	result.Applied = true
	result.AppliedFields = apply.applied
	result.SkippedFields = apply.skipped
	result.Character = character
	if sess != nil {
		staleSession = sess.ID
	}
	return result, nil
}

// holdEditSession returns the character's open Sort Order session, locked, or
// nil when there is none.
func (a *App) holdEditSession(charIdx int) *editor.InventoryEditSession {
	a.editSessionsMu.Lock()
	sessionID, open := a.editSessionByChar[charIdx]
	a.editSessionsMu.Unlock()
	if !open {
		return nil
	}
	sess, err := a.acquireSession(sessionID)
	if err != nil {
		return nil // closed in the meantime
	}
	return sess
}

// ignoredApplyOptionWarnings names the apply options a template carries that a
// direct apply leaves to the user.
func ignoredApplyOptionWarnings(tpl *templates.BuildTemplate, opts ApplyTemplateV2Options) []templates.ImportPreviewIssue {
	var out []templates.ImportPreviewIssue
	if tpl.ApplyOptions == nil {
		return nil
	}
	if o := tpl.ApplyOptions.Items; o != nil && o.Mode != "" && o.Mode != templates.ItemApplyModeAddMissing && !opts.ReplaceItems {
		out = append(out, templates.ImportPreviewIssue{
			Severity: "warning",
			Code:     templates.IssueCodeItemsModeUnsupported,
			Message:  fmt.Sprintf("the template asks for item mode %q; missing items were added and nothing was removed", o.Mode),
		})
	}
	if tpl.ApplyOptions.WeaponLevelOverride != nil {
		out = append(out, templates.ImportPreviewIssue{
			Severity: "warning",
			Code:     templates.IssueCodeItemsTemplateOverrideIgnored,
			Message:  "the weapon level override stored in the template is ignored; set one when applying",
		})
	}
	return out
}

// directTemplateApply is the state of one direct apply. Its methods mutate only
// slot and the menu summary; locking, undo and rollback belong to the caller.
type directTemplateApply struct {
	app           *App
	charIdx       int
	slot          *core.SaveSlot
	tpl           *templates.BuildTemplate
	opts          ApplyTemplateV2Options
	report        templates.ImportPreviewReport
	result        ApplyTemplateV2Result
	applied       []string
	skipped       []string
	storageSeries bool
	removedSpells []uint32 // memorised spells a replace took away
}

func (d *directTemplateApply) warn(code, container string, itemID uint32, format string, args ...any) {
	d.report.Warnings = append(d.report.Warnings, templates.ImportPreviewIssue{
		Severity: "warning", Code: code, Message: fmt.Sprintf(format, args...), Container: container, BaseItemID: itemID,
	})
}

// run applies every selected section. ok=false without an error means nothing
// was applied: the report has the reason, or the template had nothing to add.
func (d *directTemplateApply) run() (bool, error) {
	if ok, err := d.applyProfile(); !ok || err != nil {
		return false, err
	}
	equipped, err := d.slot.ReadEquippedState()
	if err != nil {
		return false, fmt.Errorf("read equipped state: %w", err)
	}
	if ok, err := d.applyItems(); !ok || err != nil {
		return false, err
	}
	if d.opts.ReplaceItems {
		if err := d.relinkQuickSlots(equipped); err != nil {
			return false, err
		}
	}
	if err := d.applyEquipment(); err != nil {
		return false, err
	}
	if err := d.applySpells(); err != nil {
		return false, err
	}
	if err := d.forgetRemovedSpells(); err != nil {
		return false, err
	}
	if err := d.applyQuickSlots(); err != nil {
		return false, err
	}
	if err := d.applyChestSync(); err != nil {
		return false, err
	}
	if err := d.applyWorld(); err != nil {
		return false, err
	}
	if len(d.applied) == 0 {
		return false, nil
	}
	if err := core.SyncMatchmakingWeaponLevel(d.slot); err != nil {
		return false, err
	}
	if violations := core.ValidatePostMutation(d.slot); len(violations) > 0 {
		return false, fmt.Errorf("the result did not pass validation: %s", violations[0].Error())
	}
	return true, nil
}

func (d *directTemplateApply) applyProfile() (bool, error) {
	sel := d.tpl.Selection
	charVM, err := vm.MapParsedSlotToVM(d.slot)
	if err != nil {
		return false, fmt.Errorf("map character: %w", err)
	}
	if sel.Profile.HasAny() {
		applied, skipped := applyTemplateV2ProfileToVM(charVM, sel.Profile, d.tpl.Sections.Profile)
		d.applied, d.skipped = append(d.applied, applied...), append(d.skipped, skipped...)
	}
	if sel.Stats.HasAny() {
		applied, skipped := applyTemplateV2StatsToVM(charVM, sel.Stats, d.tpl.Sections.Stats)
		d.applied, d.skipped = append(d.applied, applied...), append(d.skipped, skipped...)
		// Attributes without a level would leave the character at a level that
		// does not match them.
		if len(applied) > 0 && !containsString(d.applied, "profile.level") {
			charVM.RecalculateLevel()
			d.applied = append(d.applied, "profile.level")
		}
	}
	ok := false
	d.applied, d.skipped, ok = applyClassAndLevelOverrides(charVM, d.opts, &d.report, d.applied, d.skipped)
	if !ok {
		return false, nil
	}
	if len(d.applied) == 0 {
		return true, nil
	}
	return true, d.app.writeTemplateProfile(d.charIdx, charVM, d.applied)
}

func (d *directTemplateApply) applyEquipment() error {
	sel, section := d.tpl.Selection.Equipment, d.tpl.Sections.Equipment
	if !sel.HasAny() || section == nil {
		return nil
	}
	if d.tpl.Selection.Items.HasAny() {
		section = equipmentWithLevelOverride(section, d.opts.WeaponLevelOverride)
	}
	writes, warnings, err := resolveEquipmentWrites(d.slot, activeTalismanSlotCount(d.slot.Player.TalismanSlots), sel, section)
	if err != nil {
		return fmt.Errorf("equipment: %w", err)
	}
	d.report.Warnings = append(d.report.Warnings, warnings...)
	if len(writes) == 0 {
		return nil
	}
	if writes, err = d.withoutTalismanDuplicates(writes); err != nil {
		return fmt.Errorf("equipment: %w", err)
	}
	if err := d.slot.WriteEquipment(writes); err != nil {
		return fmt.Errorf("equipment: %w", err)
	}
	d.result.EquipmentSlotsApplied = len(writes)
	d.applied = append(d.applied, "equipment")
	return nil
}

// withoutTalismanDuplicates keeps one talisman from ending up in two slots. The
// slot the template names wins: a slot it does not mention gives the talisman up,
// and a second mention in the template itself is dropped.
func (d *directTemplateApply) withoutTalismanDuplicates(writes []core.EquipmentWrite) ([]core.EquipmentWrite, error) {
	state, err := d.slot.ReadEquippedState()
	if err != nil {
		return nil, err
	}
	var out []core.EquipmentWrite
	written := make(map[core.EquipmentSlotKind]bool)
	wanted := make(map[uint32]bool)
	for _, w := range writes {
		if w.Slot >= core.EquipSlotTalisman1 && w.Slot <= core.EquipSlotTalisman4 && w.Handle != 0 {
			id := w.Handle & 0x0FFFFFFF
			if wanted[id] {
				itemID := db.HandleToItemID(w.Handle)
				d.warn(templates.IssueCodeEquipmentItemAmbiguous, "", itemID, "%s is in two talisman slots of the template; the second one was skipped", itemLabel(itemID, ""))
				continue
			}
			wanted[id] = true
		}
		written[w.Slot] = true
		out = append(out, w)
	}
	for i := range activeTalismanSlotCount(d.slot.Player.TalismanSlots) {
		kind := core.EquipSlotTalisman1 + core.EquipmentSlotKind(i)
		raw := state.Equipped[equipmentSlotChrAsmIndex["talisman1"]+i]
		if !written[kind] && raw != 0 && raw != core.GaHandleInvalid && wanted[raw&0x0FFFFFFF] {
			out = append(out, core.EquipmentWrite{Slot: kind})
		}
	}
	return out, nil
}

// equipmentWithLevelOverride makes the equipment refs name the weapons the item
// step just added, which carry the overridden level.
func equipmentWithLevelOverride(section *templates.EquipmentSection, override *WeaponLevelOverride) *templates.EquipmentSection {
	if !override.HasAny() {
		return section
	}
	out := *section
	for _, key := range templates.EquipmentSlotOrder {
		ref := templates.EquipmentSlotRef(section, key)
		if ref == nil || ref.Upgrade == nil || ref.BaseItemID == 0 || equipmentSlotEquipClass(key) != classHandArmament {
			continue
		}
		meta, _ := db.GetItemDataFuzzy(ref.BaseItemID)
		level := overriddenWeaponLevel(*ref.Upgrade, int(meta.MaxUpgrade), override)
		changed := *ref
		changed.Upgrade = &level
		templates.SetEquipmentSlotRef(&out, key, &changed)
	}
	return &out
}

// overriddenWeaponLevel returns the level a weapon gets: the runtime override
// for its upgrade path if there is one, the template's otherwise, within the
// weapon's own maximum.
func overriddenWeaponLevel(level, maxUpgrade int, override *WeaponLevelOverride) int {
	if override.HasAny() {
		if maxUpgrade == templates.MaxItemUpgradeStandard && override.StandardLevel != nil {
			level = *override.StandardLevel
		}
		if maxUpgrade == templates.MaxItemUpgradeSomber && override.SomberLevel != nil {
			level = *override.SomberLevel
		}
	}
	return editor.ClampUpgrade(level, maxUpgrade)
}

func (d *directTemplateApply) applySpells() error {
	sel, section := d.tpl.Selection.Spells, d.tpl.Sections.Spells
	if !sel.HasAny() || section == nil {
		return nil
	}
	writes, warnings, err := resolveSpellWrites(d.slot, sel, section)
	if err != nil {
		return fmt.Errorf("spells: %w", err)
	}
	d.report.Warnings = append(d.report.Warnings, warnings...)
	if len(writes) == 0 {
		return nil
	}
	writes, warnings, err = filterSpellWrites(d.slot, writes)
	if err != nil {
		return fmt.Errorf("spells: %w", err)
	}
	d.report.Warnings = append(d.report.Warnings, warnings...)
	if err := d.slot.WriteSpells(writes); err != nil {
		return fmt.Errorf("spells: %w", err)
	}
	d.result.SpellSlotsApplied = len(writes)
	d.applied = append(d.applied, "spells")
	return nil
}

// forgetRemovedSpells empties the Memory Slots that still name a spell the
// replace removed: the template's spells did not overwrite them.
func (d *directTemplateApply) forgetRemovedSpells() error {
	if len(d.removedSpells) == 0 {
		return nil
	}
	raw, err := d.slot.ReadEquippedState()
	if err != nil {
		return fmt.Errorf("spells: %w", err)
	}
	var writes []core.SpellWrite
	for i, id := range raw.Spells {
		itemID := templates.SpellItemIDPrefix | id
		if id != core.EquippedSpellEmptySentinel && slices.Contains(d.removedSpells, itemID) && heldGoodsHandle(d.slot, itemID) == 0 {
			writes = append(writes, core.SpellWrite{SlotIndex: i, SpellID: core.EquippedSpellEmptySentinel})
		}
	}
	if len(writes) == 0 {
		return nil
	}
	if err := d.slot.WriteSpells(writes); err != nil {
		return fmt.Errorf("spells: %w", err)
	}
	return nil
}

// applyQuickSlots writes the Quick Items, the Pouch and the Physick mixture. A
// slot whose item the character does not hold keeps its content.
func (d *directTemplateApply) applyQuickSlots() error {
	section := d.tpl.Sections.QuickSlots
	if !d.tpl.Selection.QuickSlots.HasAny() || section == nil {
		return nil
	}
	live, err := d.slot.ReadEquippedState()
	if err != nil {
		return fmt.Errorf("quick slots: %w", err)
	}
	held := slices.Concat(live.QuickItems[:], live.Pouch[:])
	var quick []core.QuickPouchWrite
	add := func(label string, first core.QuickPouchSlotKind, refs []templates.QuickSlotRef) {
		for i, ref := range refs {
			write := core.QuickPouchWrite{Slot: first + core.QuickPouchSlotKind(i)}
			if ref.BaseItemID != 0 {
				if db.HandleToItemID(held[write.Slot].ItemID) == ref.BaseItemID {
					continue
				}
				if !isQuickPouchEligible(ref.BaseItemID) && !isFlaskItem(ref.BaseItemID) && ref.BaseItemID != memoryOfGraceItemID {
					d.warn(templates.IssueCodeQuickSlotItemMissing, label, ref.BaseItemID, "%s %d: %s cannot be placed there", label, i+1, itemLabel(ref.BaseItemID, ref.Name))
					continue
				}
				write.Handle = heldGoodsHandle(d.slot, ref.BaseItemID)
				if write.Handle == 0 {
					d.warn(templates.IssueCodeQuickSlotItemMissing, label, ref.BaseItemID, "%s %d: %s is not in the inventory; slot left as it was", label, i+1, itemLabel(ref.BaseItemID, ref.Name))
					continue
				}
			}
			quick = append(quick, write)
		}
	}
	add("Quick Item", core.QuickPouchSlotQuick1, section.QuickItems)
	add("Pouch", core.QuickPouchSlotPouch1, section.Pouch)
	if len(quick) > 0 {
		if err := d.slot.WriteQuickPouch(quick); err != nil {
			return fmt.Errorf("quick slots: %w", err)
		}
	}

	var tears []core.PhysickWrite
	for i, ref := range section.Physick {
		write := core.PhysickWrite{Slot: core.PhysickSlotKind(i), Value: core.GaHandleInvalid}
		if ref.BaseItemID != 0 {
			handle := db.ItemIDToHandlePrefix(ref.BaseItemID) | ref.BaseItemID&0x0FFFFFFF
			_, owned := ownedTearQuantity(d.slot, handle)
			if !owned || !hasWondrousPhysickFlask(d.slot) || db.GetItemData(ref.BaseItemID).SubCategory != data.SubcatKeyCrystalTears {
				d.warn(templates.IssueCodeQuickSlotItemMissing, "Physick", ref.BaseItemID, "Physick %d: %s cannot be mixed because the tear or the flask is missing; slot left as it was", i+1, itemLabel(ref.BaseItemID, ref.Name))
				continue
			}
			write.Value = ref.BaseItemID
		}
		tears = append(tears, write)
	}
	if len(tears) > 0 {
		if err := d.slot.WritePhysick(tears); err != nil {
			return fmt.Errorf("physick: %w", err)
		}
	}
	if len(quick)+len(tears) > 0 {
		d.applied = append(d.applied, "quickSlots")
	}
	return nil
}

// applyChestSync sets the auto-replenish switches. An item the character neither
// holds nor has a saved switch for is skipped: the game sets its switch when the
// character gets the item.
func (d *directTemplateApply) applyChestSync() error {
	section := d.tpl.Sections.ChestSync
	if !d.tpl.Selection.ChestSync.HasAny() || section == nil {
		return nil
	}
	charVM, err := vm.MapParsedSlotToVM(d.slot)
	if err != nil {
		return fmt.Errorf("chest sync: %w", err)
	}
	saved, err := core.AutoReplenishList(d.slot)
	if err != nil {
		return fmt.Errorf("chest sync: %w", err)
	}
	state, err := core.AutoReplenishState(d.slot)
	if err != nil {
		return fmt.Errorf("chest sync: %w", err)
	}
	known := heldItemIDs(charVM)
	for _, entry := range saved {
		known[entry.ItemID] = true
	}

	changes := make(map[uint32]bool)
	skipped := 0
	collect := func(items []templates.ChestSyncItem, enabled bool) {
		for _, item := range items {
			current, ok := state(item.ItemID)
			switch {
			case !ok || !known[item.ItemID]:
				skipped++
			case current != enabled:
				changes[item.ItemID] = enabled
			}
		}
	}
	collect(section.Enabled, true)
	collect(section.Disabled, false)
	if skipped > 0 {
		d.warn(templates.IssueCodeChestSyncSkipped, "", 0, "chest sync was not set for %d item(s) this character does not have", skipped)
	}
	if len(changes) == 0 {
		return nil
	}
	if err := core.SetAutoReplenish(d.slot, changes); err != nil {
		return fmt.Errorf("chest sync: %w", err)
	}
	d.applied = append(d.applied, "chestSync")
	return nil
}

// relinkQuickSlots puts an item back into the Quick Items and Pouch slots a
// replace emptied, when the character still holds it at another upgrade level.
// The slots a template describes itself are not touched.
func (d *directTemplateApply) relinkQuickSlots(before core.RawEquippedState) error {
	if d.tpl.Selection.QuickSlots.HasAny() {
		return nil
	}
	after, err := d.slot.ReadEquippedState()
	if err != nil {
		return fmt.Errorf("quick slots: %w", err)
	}
	old, now := slices.Concat(before.QuickItems[:], before.Pouch[:]), slices.Concat(after.QuickItems[:], after.Pouch[:])
	empty := func(handle uint32) bool { return handle == core.GaHandleEmpty || handle == core.GaHandleInvalid }
	var writes []core.QuickPouchWrite
	for i := range old {
		if empty(old[i].ItemID) || !empty(now[i].ItemID) {
			continue
		}
		itemID := db.HandleToItemID(old[i].ItemID)
		if handle := heldGoodsHandle(d.slot, itemID); handle != 0 {
			writes = append(writes, core.QuickPouchWrite{Slot: core.QuickPouchSlotKind(i), Handle: handle})
			continue
		}
		d.warn(templates.IssueCodeEquippedItemRemoved, "", itemID, "%s was in a quick slot and is not in the template: it was removed and its slot is now empty", itemLabel(itemID, ""))
	}
	if len(writes) == 0 {
		return nil
	}
	if err := d.slot.WriteQuickPouch(writes); err != nil {
		return fmt.Errorf("quick slots: %w", err)
	}
	return nil
}

// memoryOfGraceItemID is catalogued as a key item, yet every new character
// starts with it in the first Pouch slot.
const memoryOfGraceItemID uint32 = 0x40000073

func isFlaskItem(itemID uint32) bool {
	_, ok := db.FlaskFamilyBaseID(itemID)
	return ok || db.IsWondrousPhysick(itemID)
}

// heldGoodsHandle finds the held goods record standing for itemID. Flasks and
// Spirit Ashes match at any upgrade level, because the character keeps its own.
func heldGoodsHandle(slot *core.SaveSlot, itemID uint32) uint32 {
	want := templateItemFamily(itemID)
	fallback := uint32(0)
	for _, item := range slot.Inventory.CommonItems {
		if item.GaItemHandle&core.GaHandleTypeMask != core.ItemTypeItem || item.Quantity&0x7FFFFFFF == 0 {
			continue
		}
		id := db.HandleToItemID(item.GaItemHandle)
		if id == itemID {
			return item.GaItemHandle
		}
		if fallback == 0 && templateItemFamily(id) == want {
			fallback = item.GaItemHandle
		}
	}
	return fallback
}

// templateItemFamily maps the level variants of one flask or Spirit Ash to one
// ID. Every other item is its own family.
func templateItemFamily(itemID uint32) uint32 {
	if db.IsWondrousPhysick(itemID) {
		return db.ItemFlaskWondrousPhysickEmpty
	}
	if family, ok := db.FlaskFamilyBaseID(itemID); ok {
		return family
	}
	if meta, baseID := db.GetItemDataFuzzy(itemID); meta.Category == templates.ItemCategoryAshes {
		return baseID
	}
	return itemID
}

func itemLabel(itemID uint32, fallback string) string {
	if meta, _ := db.GetItemDataFuzzy(itemID); meta.Name != "" {
		return meta.Name
	}
	if fallback != "" {
		return fallback
	}
	return fmt.Sprintf("item 0x%08X", itemID)
}
