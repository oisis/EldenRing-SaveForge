package application

import (
	"fmt"
	"slices"
	"sort"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
	"github.com/oisis/EldenRing-SaveForge/backend/db"
	"github.com/oisis/EldenRing-SaveForge/backend/db/data"
	"github.com/oisis/EldenRing-SaveForge/backend/editor"
	"github.com/oisis/EldenRing-SaveForge/backend/templates"
)

// templateWant is one item the template asks for in one container.
type templateWant struct {
	entryID   string
	storage   bool
	itemID    uint32 // full ID: base + affinity + level
	baseID    uint32
	family    uint32 // see templateItemFamily
	aow       uint32
	quantity  int // stack size, or number of copies
	stackable bool
	meta      data.ItemData
}

// templateRecord is one inventory or storage record of the target. fixed marks
// records an apply never moves or removes: placeholders and unknown items.
type templateRecord struct {
	storage     bool
	row         int
	handle      uint32
	family      uint32
	baseID      uint32
	itemID      uint32
	aow         uint32
	quantity    int
	acquisition uint32
	category    string
	subCategory string
	fixed       bool
}

type templateItemKey struct {
	storage bool
	family  uint32
	aow     uint32
}

func (w templateWant) key() templateItemKey   { return templateItemKey{w.storage, w.family, w.aow} }
func (r templateRecord) key() templateItemKey { return templateItemKey{r.storage, r.family, r.aow} }

func templateContainerTag(storage bool) string {
	if storage {
		return templates.ContainerStorage
	}
	return templates.ContainerInventory
}

// isTemplateStackable matches the split of core's batch add: goods and ammo
// stack, everything else is one record per copy.
func isTemplateStackable(itemID uint32) bool {
	return db.ItemIDToHandlePrefix(itemID) == core.ItemTypeItem || db.IsArrowID(itemID)
}

// applyItems adds the template's items, optionally clears what the template does
// not list, and then puts the records in the template's order.
func (d *directTemplateApply) applyItems() (bool, error) {
	sel, section := d.tpl.Selection, d.tpl.Sections.Items
	inventoryLayout := d.layoutToApply(false)
	storageLayout := d.layoutToApply(true)
	if section == nil || (!sel.Items.HasAny() && inventoryLayout == nil && storageLayout == nil) {
		return true, nil
	}
	// The same fail-closed guards as adding from the Database tab.
	if dups := core.ScanDuplicateInventoryIndices(d.slot); len(dups) > 0 {
		return d.rejectItems("this character's inventory has %d colliding order entries; repair them in Diagnostics first", len(dups))
	}
	if dups := core.ScanDuplicateWondrousPhysick(d.slot); len(dups) > 0 {
		return d.rejectItems("this character holds %d Flasks of Wondrous Physick; repair the save first", len(dups))
	}

	wants, keep := d.resolveWants(section.Entries, sel.Items.HasAny())
	if sel.Items.HasAny() {
		changed := false
		if d.opts.ReplaceItems {
			removed, err := d.removeUnlisted(wants, keep, inventoryLayout != nil, storageLayout != nil)
			if err != nil {
				return false, err
			}
			changed = removed > 0
		}
		added, ok, err := d.addMissing(wants)
		if !ok || err != nil {
			return false, err
		}
		if changed || added {
			d.applied = append(d.applied, "items")
		}
	}
	if err := d.applyLayout(wants, inventoryLayout, false); err != nil {
		return false, err
	}
	if err := d.applyLayout(wants, storageLayout, true); err != nil {
		return false, err
	}
	return true, nil
}

func (d *directTemplateApply) rejectItems(format string, args ...any) (bool, error) {
	d.report.OK = false
	d.report.Errors = append(d.report.Errors, templates.ImportPreviewIssue{
		Severity: "error", Code: templates.IssueCodeStructureInvalid, Message: fmt.Sprintf(format, args...),
	})
	return false, nil
}

// layoutToApply returns the container's layout entries in order, or nil when the
// template carries none or asks to ignore them.
func (d *directTemplateApply) layoutToApply(storage bool) []templates.LayoutEntry {
	var entries []templates.LayoutEntry
	var options *templates.LayoutApplyOptions
	sel, sections := d.tpl.Selection, d.tpl.Sections
	switch {
	case !storage && sel.InventoryLayout.HasAny() && sections.InventoryLayout != nil:
		entries = append([]templates.LayoutEntry{}, sections.InventoryLayout.Entries...)
		if d.tpl.ApplyOptions != nil {
			options = d.tpl.ApplyOptions.InventoryLayout
		}
	case storage && sel.StorageLayout.HasAny() && sections.StorageLayout != nil:
		entries = append([]templates.LayoutEntry{}, sections.StorageLayout.Entries...)
		if d.tpl.ApplyOptions != nil {
			options = d.tpl.ApplyOptions.StorageLayout
		}
	default:
		return nil
	}
	if options != nil && options.Mode == templates.LayoutApplyModeIgnore {
		return nil
	}
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Position < entries[j].Position })
	return entries
}

// resolveWants turns template entries into exact item IDs. Entries that cannot
// be written are reported and dropped; keep holds the base IDs that must
// survive a replace although nothing is written for them.
func (d *directTemplateApply) resolveWants(entries []templates.TemplateItemEntryV2, report bool) (wants []templateWant, keep map[uint32]bool) {
	keep = make(map[uint32]bool)
	drop := func(e templates.TemplateItemEntryV2, code, format string, args ...any) {
		_, baseID := db.GetItemDataFuzzy(e.ItemID)
		keep[baseID] = true
		if report {
			d.warn(code, e.Location, e.ItemID, format, args...)
		}
	}
	for _, e := range entries {
		if isProfileCountedItem(e.ItemID) {
			continue
		}
		label := itemLabel(e.ItemID, e.Name)
		meta, baseID := db.GetItemDataFuzzy(e.ItemID)
		if meta.Name == "" {
			drop(e, templates.IssueCodeItemNotApplied, "%s is unknown to this version of SaveForge and was skipped", label)
			continue
		}
		if slices.Contains(meta.Flags, "cut_content") || slices.Contains(meta.Flags, "ban_risk") {
			drop(e, templates.IssueCodeItemFlaggedSkipped, "%s was skipped: it is cut content or carries a ban risk", label)
			continue
		}
		want := templateWant{entryID: e.EntryID, itemID: e.ItemID, baseID: baseID, meta: meta, quantity: int(min(e.Quantity, 1<<30))}
		if isWeaponAddCategory(meta.Category) && !db.IsArrowID(e.ItemID) {
			reason := ""
			if want.itemID, reason = d.resolveWeaponID(e, meta, baseID); reason != "" {
				drop(e, templates.IssueCodeItemNotApplied, "%s was skipped: %s", label, reason)
				continue
			}
			if e.AshOfWarItemID != nil {
				compatible, known := db.IsAshOfWarCompatibleWithWeapon(*e.AshOfWarItemID, baseID)
				if known && compatible {
					want.aow = *e.AshOfWarItemID
				} else if report {
					d.warn(templates.IssueCodeAoWIncompatible, e.Location, e.ItemID, "%s was added without %s, which it cannot carry", label, itemLabel(*e.AshOfWarItemID, "its Ash of War"))
				}
			}
		}
		if db.IsWondrousPhysick(want.itemID) {
			want.itemID = db.ItemFlaskWondrousPhysickEmpty
		}
		want.family = templateItemFamily(want.itemID)
		want.stackable = isTemplateStackable(want.itemID)
		for _, container := range v2ItemsContainersForLocation(e.Location) {
			want.storage = container == editor.ContainerStorage
			wants = append(wants, want)
		}
	}
	return wants, keep
}

// resolveWeaponID encodes level and affinity into the weapon's item ID. A result
// that is not a real variant of the same weapon is refused with a reason.
func (d *directTemplateApply) resolveWeaponID(e templates.TemplateItemEntryV2, meta data.ItemData, baseID uint32) (uint32, string) {
	level := 0
	if e.UpgradeLevel != nil {
		level = int(*e.UpgradeLevel)
	}
	itemID, err := editor.EncodeWeaponItemID(baseID, overriddenWeaponLevel(level, int(meta.MaxUpgrade), d.opts.WeaponLevelOverride), e.InfusionName)
	if err != nil {
		return 0, fmt.Sprintf("unknown affinity %q", e.InfusionName)
	}
	if identity, ok := db.ResolveWeaponIdentity(itemID); !ok || identity.BaseID != baseID {
		return 0, fmt.Sprintf("it cannot have the %q affinity", e.InfusionName)
	}
	return itemID, ""
}

// records lists the target's inventory and storage in acquisition order.
func (d *directTemplateApply) records() ([]templateRecord, error) {
	snap, err := editor.BuildSnapshot(d.slot, "", d.charIdx)
	if err != nil {
		return nil, fmt.Errorf("read items: %w", err)
	}
	var out []templateRecord
	for _, it := range slices.Concat(snap.InventoryItems, snap.StorageItems) {
		rec := templateRecord{
			storage: it.Container == editor.ContainerStorage, row: it.OriginalSlotIndex, handle: it.OriginalHandle,
			family: templateItemFamily(it.ItemID), baseID: it.BaseItemID, itemID: it.ItemID, quantity: 1, acquisition: it.AcquisitionIndex,
			category: it.Category, subCategory: it.SubCategory,
		}
		if it.CurrentAoWStatus == editor.AoWStatusCustom {
			rec.aow = it.CurrentAoWItemID
		}
		out = append(out, rec)
	}
	for _, raw := range slices.Concat(snap.UnsupportedInventoryRecords, snap.UnsupportedStorageRecords) {
		meta, baseID := db.GetItemDataFuzzy(raw.ItemID)
		out = append(out, templateRecord{
			storage: raw.Container == editor.ContainerStorage, row: raw.SlotIndex, handle: raw.Handle,
			family: templateItemFamily(raw.ItemID), baseID: baseID, itemID: raw.ItemID, quantity: int(raw.Quantity & 0x7FFFFFFF), acquisition: raw.AcquisitionIndex,
			category: raw.Category, subCategory: meta.SubCategory,
			fixed: raw.Reason != editor.ReasonUnsupportedCategory,
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].acquisition < out[j].acquisition })
	return out, nil
}

// templateReplaceableCategories are the item categories a replace may remove.
// Key items, letters and unknown records always stay.
var templateReplaceableCategories = map[string]bool{
	templates.ItemCategoryMeleeArmaments:      true,
	templates.ItemCategoryRangedAndCatalysts:  true,
	templates.ItemCategoryShields:             true,
	templates.ItemCategoryArrowsAndBolts:      true,
	templates.ItemCategoryArmorHead:           true,
	templates.ItemCategoryArmorChest:          true,
	templates.ItemCategoryArmorArms:           true,
	templates.ItemCategoryArmorLegs:           true,
	templates.ItemCategoryTalismans:           true,
	templates.ItemCategoryAshes:               true,
	templates.ItemCategoryAshesOfWar:          true,
	templates.ItemCategorySorceries:           true,
	templates.ItemCategoryIncantations:        true,
	templates.ItemCategoryCraftingMaterials:   true,
	templates.ItemCategoryBolsteringMaterials: true,
}

// templateReplaceableTools are the tools that can be bought, crafted or found
// again. Flasks, reusable, quest and multiplayer tools always stay.
var templateReplaceableTools = map[string]bool{
	data.SubcatToolsConsumables:   true,
	data.SubcatToolsThrowingPots:  true,
	data.SubcatToolsPerfumeArts:   true,
	data.SubcatToolsThrowables:    true,
	data.SubcatToolsCatalystTools: true,
	data.SubcatToolsGrease:        true,
	data.SubcatToolsGoldenRunes:   true,
}

func (r templateRecord) replaceable() bool {
	if r.fixed {
		return false
	}
	return templateReplaceableCategories[r.category] || (r.category == templates.ItemCategoryTools && templateReplaceableTools[r.subCategory])
}

// removeUnlisted removes the replaceable records the template does not account
// for. It covers only containers whose layout the template carries: the layout
// is what says the template describes the whole container. A template without
// the AllCategories mark clears only the categories it has entries of.
func (d *directTemplateApply) removeUnlisted(wants []templateWant, keep map[uint32]bool, inventory, storage bool) (int, error) {
	if !inventory && !storage {
		d.warn(templates.IssueCodeItemsModeUnsupported, "", 0, "nothing was removed: the template does not describe a whole inventory or storage")
		return 0, nil
	}
	records, err := d.records()
	if err != nil {
		return 0, err
	}
	equipped, err := core.EquippedInventoryRows(d.slot)
	if err != nil {
		return 0, err
	}
	memorised, err := d.memorisedSpells()
	if err != nil {
		return 0, err
	}
	listed := make(map[templateItemKey]int)
	levels := make(map[uint32]bool)
	for _, w := range wants {
		listed[w.key()] += w.quantity
		levels[w.itemID] = true
	}
	type containerCategory struct {
		storage  bool
		category string
	}
	known := make(map[containerCategory]bool)
	for _, e := range d.tpl.Sections.Items.Entries {
		meta, _ := db.GetItemDataFuzzy(e.ItemID)
		for _, container := range v2ItemsContainersForLocation(e.Location) {
			known[containerCategory{container == editor.ContainerStorage, meta.Category}] = true
		}
	}
	isEquipped := func(r templateRecord) bool {
		_, ok := equipped[r.row]
		return ok && !r.storage
	}
	// Of several identical copies the equipped ones are the ones to keep.
	sort.SliceStable(records, func(i, j int) bool { return isEquipped(records[i]) && !isEquipped(records[j]) })
	var removed []templateRecord
	for _, r := range records {
		if (r.storage && !storage) || (!r.storage && !inventory) || !r.replaceable() || keep[r.baseID] {
			continue
		}
		if !d.tpl.Sections.Items.AllCategories && !known[containerCategory{r.storage, r.category}] {
			continue
		}
		// A Spirit Ash of another level gives way to the template's.
		otherLevel := r.category == templates.ItemCategoryAshes && !levels[r.itemID]
		if listed[r.key()] > 0 && !otherLevel {
			if !isRecordStackable(r) {
				listed[r.key()]--
			}
			continue
		}
		// A memorised spell stays when the template says nothing about spells.
		if !r.storage && memorised[r.itemID] && !d.tpl.Selection.Spells.HasAny() {
			continue
		}
		if !r.storage && memorised[r.itemID] {
			d.removedSpells = append(d.removedSpells, r.itemID)
		}
		removed = append(removed, r)
	}
	// A weapon goes before the Ash of War it carries, which stays referenced
	// until then.
	sort.SliceStable(removed, func(i, j int) bool {
		return removed[i].category != templates.ItemCategoryAshesOfWar && removed[j].category == templates.ItemCategoryAshesOfWar
	})
	refs := make([]core.InventoryRecordRef, len(removed))
	for i, r := range removed {
		refs[i] = core.InventoryRecordRef{Container: "inventory_common", Row: r.row, Handle: r.handle}
		if r.storage {
			refs[i].Container = "storage_common"
		}
	}
	if err := core.RemoveRecordsFromSlot(d.slot, refs); err != nil {
		return 0, fmt.Errorf("remove items: %w", err)
	}
	if !d.tpl.Selection.Equipment.HasAny() {
		for _, r := range removed {
			if isEquipped(r) {
				d.warn(templates.IssueCodeEquippedItemRemoved, "", r.itemID, "%s was equipped and is not in the template: it was removed and its slot is now empty", itemLabel(r.itemID, ""))
			}
		}
	}
	d.result.ItemsRemoved = len(refs)
	return len(refs), nil
}

// memorisedSpells returns the item IDs of the spells in the Memory Slots.
func (d *directTemplateApply) memorisedSpells() (map[uint32]bool, error) {
	raw, err := d.slot.ReadEquippedState()
	if err != nil {
		return nil, fmt.Errorf("read equipped state: %w", err)
	}
	out := make(map[uint32]bool)
	for _, id := range raw.Spells {
		if id != core.EquippedSpellEmptySentinel {
			out[templates.SpellItemIDPrefix|id] = true
		}
	}
	return out, nil
}

func isRecordStackable(r templateRecord) bool {
	return r.handle&core.GaHandleTypeMask == core.ItemTypeItem || r.category == templates.ItemCategoryArrowsAndBolts
}

// addMissing brings the target up to the template: copies it lacks are added and
// stacks are raised to the template's size. A replace also lowers stacks. The
// limits and side effects are those of adding from the Database tab, because
// the same plan executor runs.
func (d *directTemplateApply) addMissing(wants []templateWant) (added, ok bool, err error) {
	records, err := d.records()
	if err != nil {
		return false, false, err
	}
	plan := itemAddMutationPlan{
		usedContainers:      make(map[uint32]bool),
		storageContainers:   make(map[uint32]bool),
		existingByContainer: make(map[uint32]int),
	}
	copies := make(map[templateItemKey]int)
	stacks := make(map[templateItemKey]int)
	inventoryQty := make(map[uint32]int)
	owned := make(map[uint32]bool)
	for _, r := range records {
		owned[r.family] = true
		if isRecordStackable(r) {
			stacks[r.key()] += r.quantity
		} else {
			copies[r.key()]++
		}
		if !r.storage {
			inventoryQty[r.family] += r.quantity
			if container, gated := data.GetRequiredContainer(r.family); gated {
				plan.existingByContainer[container] += r.quantity
			}
		}
	}
	keyRows := make(map[uint32]int)
	for row, item := range d.slot.Inventory.KeyItems {
		if item.GaItemHandle != core.GaHandleEmpty && item.GaItemHandle != core.GaHandleInvalid {
			keyRows[templateItemFamily(db.HandleToItemID(item.GaItemHandle))] = row
		}
	}
	containerCap := func(id uint32) int {
		meta, _ := db.GetItemDataFuzzy(id)
		limit, _ := addItemCaps(meta, true)
		return int(limit)
	}

	type ashLink struct{ weaponID, aow uint32 }
	var links []ashLink
	var unlocks []uint32
	pots := make(map[uint32]int)
	batchRow := make(map[uint32]int) // stackable ID to its row in plan.batch
	addPlanItem := func(w templateWant, delta int) {
		item := itemAddPlanItem{baseID: w.baseID, keyRow: -1}
		if w.storage {
			item.actualStorage = delta
			d.result.StorageItemsApplied++
		} else {
			item.actualInv = delta
			d.result.InventoryItemsApplied++
		}
		plan.items = append(plan.items, item)
	}

	if d.opts.ReplaceItems {
		// Stacks that shrink go first: they free the pots and bottles that the
		// stacks that grow need.
		shrinks := func(w templateWant) bool { return w.stackable && w.quantity < stacks[w.key()] }
		wants = slices.Clone(wants)
		sort.SliceStable(wants, func(i, j int) bool { return shrinks(wants[i]) && !shrinks(wants[j]) })
	}
	for _, w := range wants {
		label, tag := itemLabel(w.baseID, ""), templateContainerTag(w.storage)
		capInventory, capStorage := addItemCapsForCycle(w.meta, true, d.slot.Player.ClearCount)
		limit := int(capInventory)
		if w.storage {
			limit = int(capStorage)
		}
		if limit == 0 {
			d.warn(templates.IssueCodeItemNotApplied, tag, w.itemID, "%s cannot be kept in the %s and was skipped", label, tag)
			continue
		}

		if !w.stackable {
			missing := w.quantity - copies[w.key()]
			copies[w.key()] = max(copies[w.key()]-w.quantity, 0)
			if missing <= 0 {
				continue
			}
			if missing > core.CommonItemCount {
				ok, err := d.rejectItems("the template asks for %d copies of %s, more than a character can hold", missing, label)
				return false, ok, err
			}
			for range missing {
				item := core.ItemToAdd{ItemID: w.itemID}
				if w.storage {
					item.StorageQty = 1
				} else {
					item.InvQty = 1
				}
				plan.batch = append(plan.batch, item)
				addPlanItem(w, 1)
				if w.aow != 0 {
					links = append(links, ashLink{w.itemID, w.aow})
				}
			}
			continue
		}

		// One flask of each kind, one Spirit Ash of each kind: the target keeps
		// its own, with its own upgrade level.
		if isFlaskItem(w.itemID) || w.meta.Category == templates.ItemCategoryAshes {
			_, inKeyItems := keyRows[w.family]
			if owned[w.family] || inKeyItems {
				continue
			}
			owned[w.family] = true
		}
		if w.meta.Category == templates.ItemCategoryKeyItems {
			// Pots and bottles limit crafted items. The add plan raises them
			// together with their pickup flags.
			if data.IsContainerItem(w.itemID) {
				pots[w.itemID] = max(pots[w.itemID], min(w.quantity, limit))
				continue
			}
			if d.worldFlagSet(data.BellBearingItemToFlagID, w.itemID) {
				continue // already handed to the Twin Maiden Husks
			}
			if isWorldUnlockItem(w.itemID) {
				if _, inKeyItems := keyRows[w.family]; !inKeyItems && !owned[w.family] {
					unlocks = append(unlocks, w.itemID)
				}
				continue
			}
		}

		target := min(w.quantity, limit)
		if target < w.quantity {
			d.warn(templates.IssueCodeItemQuantityTrimmed, tag, w.itemID, "%s: %d instead of %d, the most the %s allows", label, target, w.quantity, tag)
		}
		if row, inKeyItems := keyRows[w.family]; inKeyItems {
			held := int(d.slot.Inventory.KeyItems[row].Quantity & 0x7FFFFFFF)
			if !w.storage && target > held {
				plan.items = append(plan.items, itemAddPlanItem{baseID: w.baseID, keyRow: row, keyTargetQty: target})
				d.result.InventoryItemsApplied++
			}
			continue
		}
		held := stacks[w.key()]
		lower := d.opts.ReplaceItems && held > target && d.layoutToApply(w.storage) != nil &&
			(templateRecord{category: w.meta.Category, subCategory: w.meta.SubCategory}).replaceable()
		if target == held || (target < held && !lower) {
			continue
		}
		if container, gated := data.GetRequiredContainer(w.itemID); gated {
			plan.usedContainers[container] = true
			if w.storage {
				plan.storageContainers[container] = true
			} else {
				decision := data.ApplyContainerCap(w.itemID, target, inventoryQty, plan.existingByContainer, containerCap)
				if decision.CutQty > 0 {
					d.warn(templates.IssueCodeItemQuantityTrimmed, tag, w.itemID, "%s: %d instead of %d, no free %s", label, decision.EffectiveQty, target, itemLabel(container, "container"))
				}
				if target = decision.EffectiveQty; target == held {
					continue
				}
			}
		}
		stacks[w.key()] = target
		at, listed := batchRow[w.itemID]
		if !listed {
			at = len(plan.batch)
			batchRow[w.itemID] = at
			plan.batch = append(plan.batch, core.ItemToAdd{ItemID: w.itemID, ForceStackable: db.IsArrowID(w.itemID)})
		}
		if w.storage {
			plan.batch[at].StorageQty = target
		} else {
			plan.batch[at].InvQty = target
		}
		addPlanItem(w, max(target-held, 0))
	}

	for container, quantity := range pots {
		if quantity > inventoryContainerQuantity(d.slot, container) {
			plan.usedContainers[container] = true
			plan.existingByContainer[container] = max(plan.existingByContainer[container], quantity)
			d.result.InventoryItemsApplied++
		}
	}
	if len(plan.batch)+len(plan.items)+len(plan.usedContainers)+len(unlocks) == 0 {
		return false, true, nil
	}
	if capacity := core.CheckAddCapacity(d.slot, plan.batch); !capacity.CanFitAll {
		ok, err := d.rejectItems("the items do not fit (%s): inventory needs %d of %d free, storage %d of %d, item instances %d of %d",
			capacity.CapHit, capacity.NeededInv, capacity.FreeInv, capacity.NeededStorage, capacity.FreeStorage, capacity.NeededGaItems, capacity.FreeGaItems)
		d.result = ApplyTemplateV2Result{CharIndex: d.charIdx}
		return false, ok, err
	}

	if slices.ContainsFunc(plan.batch, func(i core.ItemToAdd) bool { return i.StorageQty > 0 }) {
		d.storageSeries = d.storageSeries || (len(d.slot.Storage.CommonItems) == 0 &&
			d.slot.Storage.NextAcquisitionSortId <= 1 && d.slot.Storage.NextEquipIndex == 0)
		plan.sessionStorageEmptyAtStart = d.storageSeries
	}
	before := make(map[uint32]bool, len(d.slot.GaMap))
	for handle := range d.slot.GaMap {
		before[handle] = true
	}
	if err := applyItemAddMutationPlan(d.slot, plan, d.app.logWarning); err != nil {
		return false, false, err
	}

	newWeapons := make(map[uint32][]uint32)
	for handle, id := range d.slot.GaMap {
		if !before[handle] && handle&core.GaHandleTypeMask == core.ItemTypeWeapon {
			newWeapons[id] = append(newWeapons[id], handle)
		}
	}
	for _, handles := range newWeapons {
		slices.Sort(handles)
	}
	for _, link := range links {
		handles := newWeapons[link.weaponID]
		if len(handles) == 0 {
			return false, false, fmt.Errorf("weapon 0x%08X was not created", link.weaponID)
		}
		newWeapons[link.weaponID] = handles[1:]
		if err := mountAshOfWar(d.slot, handles[0], link.aow, before); err != nil {
			return false, false, err
		}
	}
	for _, itemID := range unlocks {
		if err := d.unlockWorldItem(itemID); err != nil {
			return false, false, err
		}
		d.result.InventoryItemsApplied++
	}
	return true, true, nil
}

// mountAshOfWar puts an Ash of War on a weapon the way the game does: the weapon
// refers to an Ash of War the character owns. A copy added by this apply is
// preferred over one the player already had. When every copy is in use a new
// instance is created, as the weapon editor does.
func mountAshOfWar(slot *core.SaveSlot, weapon, aow uint32, before map[uint32]bool) error {
	used := make(map[uint32]bool)
	for _, g := range slot.GaItems {
		if !g.IsEmpty() && g.Handle&core.GaHandleTypeMask == core.ItemTypeWeapon {
			used[g.AoWGaItemHandle] = true
		}
	}
	free := uint32(0)
	for _, g := range slot.GaItems {
		if g.IsEmpty() || g.Handle&core.GaHandleTypeMask != core.ItemTypeAow || g.ItemID != aow || used[g.Handle] {
			continue
		}
		if !before[g.Handle] {
			return core.PatchWeaponAoWHandle(slot, weapon, g.Handle)
		}
		if free == 0 {
			free = g.Handle
		}
	}
	if free != 0 {
		return core.PatchWeaponAoWHandle(slot, weapon, free)
	}
	return core.PatchWeaponAoW(slot, weapon, aow)
}

// isWorldUnlockItem reports key items that belong to a world flag and are
// granted by the World tab's helpers.
func isWorldUnlockItem(itemID uint32) bool {
	for _, flags := range []map[uint32]uint32{data.CookbookItemToFlagID, data.WhetbladeItemToFlagID, data.MapFragmentItemToFlagID} {
		if _, ok := flags[itemID]; ok {
			return true
		}
	}
	return false
}

func (d *directTemplateApply) worldFlagSet(flags map[uint32]uint32, itemID uint32) bool {
	flag, ok := flags[itemID]
	if !ok || !hasEventFlagsRegion(d.slot) {
		return false
	}
	set, err := db.GetEventFlag(d.slot.Data[d.slot.EventFlagsOffset:], flag)
	return err == nil && set
}

func (d *directTemplateApply) unlockWorldItem(itemID uint32) error {
	if !hasEventFlagsRegion(d.slot) {
		return fmt.Errorf("unlock %s: this save has no readable event flags", itemLabel(itemID, ""))
	}
	if flag, ok := data.CookbookItemToFlagID[itemID]; ok {
		return applyCookbookUnlock(d.slot, []uint32{flag}, true)
	}
	if flag, ok := data.WhetbladeItemToFlagID[itemID]; ok {
		return applyWhetbladeUnlock(d.slot, flag, true)
	}
	return applyMapRegionUnlock(d.slot, data.MapFragmentItemToFlagID[itemID], true)
}

// applyLayout puts one container in the template's order. Items the template
// does not list follow in their present order.
func (d *directTemplateApply) applyLayout(wants []templateWant, layout []templates.LayoutEntry, storage bool) error {
	if len(layout) == 0 {
		return nil
	}
	records, err := d.records()
	if err != nil {
		return err
	}
	byEntry := make(map[string]templateWant, len(wants))
	for _, w := range wants {
		if w.storage == storage {
			byEntry[w.entryID] = w
		}
	}
	exact := make(map[templateItemKey][]int)
	var present []int
	for i, r := range records {
		if r.storage == storage && !r.fixed {
			exact[r.key()] = append(exact[r.key()], i)
			present = append(present, i)
		}
	}
	used := make(map[int]bool, len(present))
	take := func(key templateItemKey) bool {
		list := exact[key]
		if len(list) == 0 {
			return false
		}
		exact[key] = list[1:]
		used[list[0]] = true
		present = append(present, list[0])
		return true
	}
	current := present
	present = make([]int, 0, len(current))
	matched, missing := 0, 0
	for _, entry := range layout {
		want, ok := byEntry[entry.EntryRef]
		if !ok {
			missing++
			continue
		}
		found := false
		for range max(1, copiesOf(want)) {
			found = take(want.key()) || found
		}
		if found {
			matched++
		} else {
			missing++
		}
	}
	extras := 0
	for _, i := range current {
		if !used[i] {
			present = append(present, i)
			extras++
		}
	}

	name := "inventoryLayout"
	if storage {
		name = "storageLayout"
		d.result.LayoutStorageEntriesApplied, d.result.LayoutStorageEntriesMissing, d.result.LayoutStorageExtrasPreserved = matched, missing, extras
	} else {
		d.result.LayoutInventoryEntriesApplied, d.result.LayoutInventoryEntriesMissing, d.result.LayoutInventoryExtrasPreserved = matched, missing, extras
	}
	if slices.Equal(present, current) {
		return nil
	}
	rows := make([]int, len(present))
	for i, at := range present {
		rows[i] = records[at].row
	}
	if err := core.OrderRecords(d.slot, storage, rows); err != nil {
		return fmt.Errorf("order items: %w", err)
	}
	d.applied = append(d.applied, name)
	return nil
}

func copiesOf(w templateWant) int {
	if w.stackable {
		return 1
	}
	return min(w.quantity, core.CommonItemCount)
}
