package application

import (
	"fmt"
	"slices"
	"strings"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
	"github.com/oisis/EldenRing-SaveForge/backend/db"
	"github.com/oisis/EldenRing-SaveForge/backend/db/data"
	"github.com/oisis/EldenRing-SaveForge/backend/templates"
)

// worldPart is one section of the World tab in a template. The export and the
// apply share it, and the apply goes through the writers of the World tab, so an
// ID that all does not list can never be written.
type worldPart struct {
	field string
	label string
	all   func() []templates.WorldEntry
	// unlocked reports what the World tab shows as unlocked.
	unlocked func(slot *core.SaveSlot, id uint32) bool
	// complete reports what needs no write. nil means the same as unlocked.
	complete func(slot *core.SaveSlot, id uint32) bool
	apply    func(slot *core.SaveSlot, ids []uint32) error
}

// worldParts holds every World section except quests. Quests come last and are
// handled on their own.
var worldParts = []worldPart{
	{
		field: templates.WorldFieldMap, label: "Map",
		all: func() []templates.WorldEntry {
			return worldEntries(db.GetAllMapEntries(), func(m db.MapEntry) (uint32, string) {
				if m.Category != "visible" && m.Category != "system" {
					return 0, ""
				}
				return m.ID, m.Name
			})
		},
		unlocked: worldFlagSet,
		apply: eachWorldID(func(slot *core.SaveSlot, id uint32) error {
			if _, region := data.MapVisible[id]; region {
				return applyMapRegionUnlock(slot, id, true)
			}
			return applyMapFlag(slot, id, true)
		}),
	},
	{
		field: templates.WorldFieldGraces, label: "Sites of Grace",
		all: func() []templates.WorldEntry {
			return worldEntries(db.GetAllGraces(), func(g db.GraceEntry) (uint32, string) { return g.ID, g.Name })
		},
		unlocked: worldFlagSet,
		apply: eachWorldID(func(slot *core.SaveSlot, id uint32) error {
			return applyGraceVisited(slot, id, true)
		}),
	},
	{
		field: templates.WorldFieldColosseums, label: "Colosseums",
		all: func() []templates.WorldEntry {
			return worldEntries(db.GetAllColosseums(), func(c db.ColosseumEntry) (uint32, string) { return c.ID, c.Name })
		},
		unlocked: worldFlagSet,
		apply: eachWorldID(func(slot *core.SaveSlot, id uint32) error {
			return applyColosseumUnlocked(slot, id, true)
		}),
	},
	{
		field: templates.WorldFieldSummoningPools, label: "Summoning Pools",
		all: func() []templates.WorldEntry {
			return worldEntries(db.GetAllSummoningPools(), func(p db.SummoningPoolEntry) (uint32, string) { return p.ID, p.Name })
		},
		unlocked: worldFlagSet,
		apply: eachWorldID(func(slot *core.SaveSlot, id uint32) error {
			return applySummoningPoolActivated(slot, id, true)
		}),
	},
	{
		field: templates.WorldFieldInvasionRegions, label: "Invasion Regions",
		all: func() []templates.WorldEntry {
			return worldEntries(db.GetAllRegions(), func(r db.RegionEntry) (uint32, string) { return r.ID, r.Name })
		},
		unlocked: func(slot *core.SaveSlot, id uint32) bool { return slices.Contains(slot.UnlockedRegions, id) },
		apply: func(slot *core.SaveSlot, ids []uint32) error {
			return core.SetUnlockedRegions(slot, append(slices.Clone(slot.UnlockedRegions), ids...))
		},
	},
	{
		field: templates.WorldFieldBosses, label: "Bosses",
		all: func() []templates.WorldEntry {
			return worldEntries(db.GetAllBosses(), func(b db.BossEntry) (uint32, string) { return b.ID, b.Name })
		},
		unlocked: func(slot *core.SaveSlot, id uint32) bool {
			defeated, _, err := db.BossState(slot.Data[slot.EventFlagsOffset:], id)
			return err == nil && defeated
		},
		apply: func(slot *core.SaveSlot, ids []uint32) error { return applyBossesDefeated(slot, ids, true) },
	},
	{
		field: templates.WorldFieldGestures, label: "Gestures",
		all: func() []templates.WorldEntry {
			return worldEntries(db.GetAllGestureSlots(), func(g db.GestureEntry) (uint32, string) {
				if slices.Contains(g.Flags, "ban_risk") {
					return 0, "" // templates skip such items too
				}
				return g.ID, g.Name
			})
		},
		// A pre-order copy travels as the ordinary gesture.
		unlocked: func(slot *core.SaveSlot, id uint32) bool {
			other, ok := data.GestureVariant(id)
			return gestureUnlocked(slot, id) || ok && gestureUnlocked(slot, other)
		},
		apply: func(slot *core.SaveSlot, ids []uint32) error { return applyBulkGesturesUnlocked(slot, ids, true) },
	},
	{
		field: templates.WorldFieldCookbooks, label: "Cookbooks",
		all: func() []templates.WorldEntry {
			return worldEntries(db.GetAllCookbooks(), func(c db.CookbookEntry) (uint32, string) { return c.ID, c.Name })
		},
		unlocked: func(slot *core.SaveSlot, id uint32) bool {
			return worldFlagSet(slot, id) || spectralSteedItemOwned(slot, data.CookbookFlagToItemID[id])
		},
		complete: worldFlagSet,
		apply:    func(slot *core.SaveSlot, ids []uint32) error { return applyCookbookUnlock(slot, ids, true) },
	},
	{
		field: templates.WorldFieldBellBearings, label: "Bell Bearings",
		all: func() []templates.WorldEntry {
			return worldEntries(db.GetAllBellBearings(), func(b db.BellBearingEntry) (uint32, string) { return b.ID, b.Name })
		},
		unlocked: worldFlagSet,
		apply: eachWorldID(func(slot *core.SaveSlot, id uint32) error {
			return applyBellBearingUnlock(slot, id, true)
		}),
	},
	{
		field: templates.WorldFieldWhetblades, label: "Whetblades",
		all: func() []templates.WorldEntry {
			return worldEntries(db.GetAllWhetblades(), func(w db.WhetbladeEntry) (uint32, string) { return w.ID, w.Name })
		},
		unlocked: func(slot *core.SaveSlot, id uint32) bool {
			return whetbladeAlreadyOwned(slot, id, slot.Data[slot.EventFlagsOffset:])
		},
		complete: worldFlagSet,
		apply: eachWorldID(func(slot *core.SaveSlot, id uint32) error {
			return applyWhetbladeUnlock(slot, id, true)
		}),
	},
	{
		field: templates.WorldFieldSteedAttires, label: "Spectral Steed Attire",
		all: func() []templates.WorldEntry {
			return worldEntries(data.SpectralSteedAttires, func(a data.SpectralSteedAttire) (uint32, string) {
				if a.ItemID == 0 {
					return 0, "" // the default look is always available
				}
				return a.FlagID, a.Name
			})
		},
		unlocked: func(slot *core.SaveSlot, id uint32) bool {
			attire, ok := data.FindSpectralSteedAttire(id)
			return ok && spectralSteedItemOwned(slot, attire.ItemID)
		},
		apply: func(slot *core.SaveSlot, ids []uint32) error {
			var items []core.ItemToAdd
			for _, id := range ids {
				attire, _ := data.FindSpectralSteedAttire(id)
				items = append(items, core.ItemToAdd{ItemID: attire.ItemID, InvQty: 1})
			}
			if report := core.CheckAddCapacity(slot, items); !report.CanFitAll {
				return fmt.Errorf("%s", report.CapHit)
			}
			return core.AddItemsToSlotBatch(slot, items)
		},
	},
}

// worldEntries maps a catalog list to template entries. ID 0 leaves one out.
func worldEntries[T any](list []T, entry func(T) (uint32, string)) []templates.WorldEntry {
	out := make([]templates.WorldEntry, 0, len(list))
	for _, item := range list {
		if id, name := entry(item); id != 0 {
			out = append(out, templates.WorldEntry{ID: id, Name: name})
		}
	}
	return out
}

func eachWorldID(apply func(*core.SaveSlot, uint32) error) func(*core.SaveSlot, []uint32) error {
	return func(slot *core.SaveSlot, ids []uint32) error {
		for _, id := range ids {
			if err := apply(slot, id); err != nil {
				return err
			}
		}
		return nil
	}
}

func worldFlagSet(slot *core.SaveSlot, id uint32) bool {
	on, err := db.GetEventFlag(slot.Data[slot.EventFlagsOffset:], id)
	return err == nil && on
}

func gestureUnlocked(slot *core.SaveSlot, id uint32) bool {
	return slices.Contains(readGestureSlots(slot.Data, slot.StorageBoxOffset+core.DynStorageBox), id)
}

// checkWorldReadable refuses a slot whose event flags or gesture list the World
// readers could not index.
func checkWorldReadable(slot *core.SaveSlot) error {
	if slot.EventFlagsOffset <= 0 || slot.EventFlagsOffset >= len(slot.Data) {
		return fmt.Errorf("the event flags of this character cannot be read")
	}
	if slot.StorageBoxOffset <= 0 || slot.StorageBoxOffset+core.DynStorageBox+core.DynStorageToGestures > len(slot.Data) {
		return fmt.Errorf("the gesture list of this character cannot be read")
	}
	return nil
}

// worldMapRevealed reports the state Reveal All leaves: every map region shown
// and no fog of war.
func worldMapRevealed(slot *core.SaveSlot) bool {
	for id := range data.MapVisible {
		if !worldFlagSet(slot, id) {
			return false
		}
	}
	return strings.Trim(readWorldFogOfWar(slot), "f") == ""
}

// activeSteedAttire returns the attire Torrent wears, or 0 for the default look
// and for a save where the choice is missing or ambiguous.
func activeSteedAttire(slot *core.SaveSlot) uint32 {
	active := uint32(0)
	for _, attire := range data.SpectralSteedAttires {
		if !worldFlagSet(slot, attire.FlagID) {
			continue
		}
		if active != 0 {
			return 0
		}
		active = attire.FlagID
	}
	if active == data.SpectralSteedAttireDefaultFlag {
		return 0
	}
	return active
}

// questStepDone reports a step whose flags all have their target value. A step
// that only clears flags also matches a character who never met the NPC, so it
// does not count as done.
func questStepDone(slot *core.SaveSlot, step data.QuestStep) bool {
	reached := false
	for _, flag := range step.Flags {
		if worldFlagSet(slot, flag.ID) != (flag.Value == 1) {
			return false
		}
		reached = reached || flag.Value == 1
	}
	return reached
}

// buildWorldFromSlot collects the selected parts of the World tab.
func buildWorldFromSlot(slot *core.SaveSlot, sel *templates.SectionSelection) (*templates.WorldSection, error) {
	if err := checkWorldReadable(slot); err != nil {
		return nil, fmt.Errorf("build v2 world source: %w", err)
	}
	out := &templates.WorldSection{}
	for _, part := range worldParts {
		if !sel.Selected(part.field) {
			continue
		}
		list := out.List(part.field)
		for _, entry := range part.all() {
			if part.unlocked(slot, entry.ID) {
				*list = append(*list, entry)
			}
		}
	}
	if sel.Selected(templates.WorldFieldMap) {
		out.MapRevealed = worldMapRevealed(slot)
	}
	if sel.Selected(templates.WorldFieldSteedAttires) {
		out.SteedAttireActive = activeSteedAttire(slot)
	}
	if sel.Selected(templates.WorldFieldQuests) {
		for _, npc := range db.GetAllQuestNPCs() {
			quest := templates.WorldQuest{NPC: npc}
			for i, step := range data.QuestData[npc] {
				if questStepDone(slot, step) {
					quest.Steps = append(quest.Steps, templates.WorldQuestStep{Step: i + 1, Description: step.Description})
				}
			}
			if len(quest.Steps) > 0 {
				out.Quests = append(out.Quests, quest)
			}
		}
	}
	return out, nil
}

// applyWorld adds what the template has and the character lacks. A part that
// cannot be written, for example because the inventory is full, is undone and
// reported, and the rest of the template still applies.
func (d *directTemplateApply) applyWorld() error {
	sel, section := d.tpl.Selection.World, d.tpl.Sections.World
	if !sel.HasAny() || section == nil {
		return nil
	}
	if err := checkWorldReadable(d.slot); err != nil {
		d.warnWorld("World was skipped: %s", err)
		return nil
	}
	changed := false
	for _, part := range worldParts {
		if sel.Selected(part.field) && d.applyWorldPart(part, section) {
			changed = true
		}
	}
	if sel.Selected(templates.WorldFieldQuests) && d.applyWorldQuests(section.Quests) {
		changed = true
	}
	if changed {
		d.applied = append(d.applied, "world")
	}
	return nil
}

func (d *directTemplateApply) warnWorld(format string, args ...any) {
	d.warn(templates.IssueCodeWorldSkipped, "", 0, format, args...)
}

// tryWorld runs write and restores the slot when it fails.
func (d *directTemplateApply) tryWorld(label string, write func() error) bool {
	snapshot := core.SnapshotSlot(d.slot)
	if err := write(); err != nil {
		core.RestoreSlot(d.slot, snapshot)
		d.warnWorld("%s was skipped: %s", label, err)
		return false
	}
	return true
}

func (d *directTemplateApply) applyWorldPart(part worldPart, section *templates.WorldSection) bool {
	known := make(map[uint32]bool)
	for _, entry := range part.all() {
		known[entry.ID] = true
	}
	complete := part.complete
	if complete == nil {
		complete = part.unlocked
	}
	var missing []uint32
	unknown := 0
	for _, entry := range *section.List(part.field) {
		switch {
		case !known[entry.ID]:
			unknown++
		case !complete(d.slot, entry.ID):
			missing = append(missing, entry.ID)
		}
	}
	if unknown > 0 {
		d.warnWorld("%s: %d entries were skipped: this version of SaveForge does not know them, or they carry a ban risk", part.label, unknown)
	}

	reveal := part.field == templates.WorldFieldMap && section.MapRevealed && !worldMapRevealed(d.slot)
	wear := uint32(0)
	if part.field == templates.WorldFieldSteedAttires && known[section.SteedAttireActive] && activeSteedAttire(d.slot) != section.SteedAttireActive {
		wear = section.SteedAttireActive
	}
	if len(missing) == 0 && !reveal && wear == 0 {
		return false
	}
	return d.tryWorld(part.label, func() error {
		if len(missing) > 0 {
			if err := part.apply(d.slot, missing); err != nil {
				return err
			}
		}
		if reveal {
			if err := applyRevealAllMap(d.slot); err != nil {
				return err
			}
			return applyRemoveFogOfWar(d.slot)
		}
		if wear != 0 {
			if !part.unlocked(d.slot, wear) {
				return fmt.Errorf("the worn attire is not in the inventory")
			}
			return applySpectralSteedAttire(d.slot, wear)
		}
		return nil
	})
}

// applyWorldQuests completes the template's quest steps. A step also clears
// flags, so an NPC is skipped when one of its steps would undo a step or a boss
// kill that the character has and the template's steps do not agree with.
func (d *directTemplateApply) applyWorldQuests(quests []templates.WorldQuest) bool {
	inTemplate := make(map[string]map[int]bool, len(quests))
	unknown := 0
	for _, quest := range quests {
		steps := data.QuestData[quest.NPC]
		inTemplate[quest.NPC] = make(map[int]bool, len(quest.Steps))
		for _, step := range quest.Steps {
			if step.Step > len(steps) || steps[step.Step-1].Description != step.Description {
				unknown++
				continue
			}
			inTemplate[quest.NPC][step.Step-1] = true
		}
	}
	if unknown > 0 {
		d.warnWorld("NPC Quests: %d steps are unknown to this version of SaveForge and were skipped", unknown)
	}

	kept := make(map[uint32]bool)
	for npc, steps := range data.QuestData {
		for i, step := range steps {
			if inTemplate[npc][i] || !questStepDone(d.slot, step) {
				continue
			}
			for _, flag := range step.Flags {
				kept[flag.ID] = flag.Value == 1
			}
		}
	}
	for id, boss := range data.Bosses {
		if defeated, _, err := db.BossState(d.slot.Data[d.slot.EventFlagsOffset:], id); err != nil || !defeated {
			continue
		}
		for _, flag := range boss.State {
			if worldFlagSet(d.slot, flag) {
				kept[flag] = true
			}
		}
	}

	changed := false
	var skipped []string
	for _, npc := range db.GetAllQuestNPCs() {
		var steps []data.QuestStep
		conflict := false
		for i, step := range data.QuestData[npc] {
			if !inTemplate[npc][i] {
				continue
			}
			for _, flag := range step.Flags {
				if value, ok := kept[flag.ID]; ok && value != (flag.Value == 1) {
					conflict = true
				}
			}
			if !questStepDone(d.slot, step) {
				steps = append(steps, step)
			}
		}
		if len(steps) == 0 {
			continue
		}
		if conflict {
			skipped = append(skipped, npc)
			continue
		}
		if d.tryWorld("The quest of "+npc, func() error {
			for _, step := range steps {
				if err := applyQuestStep(d.slot, step); err != nil {
					return err
				}
			}
			return nil
		}) {
			changed = true
		}
	}
	if len(skipped) > 0 {
		d.warnWorld("NPC Quests: %s skipped, because this character is at a different point of the quest", strings.Join(skipped, ", "))
	}
	return changed
}
