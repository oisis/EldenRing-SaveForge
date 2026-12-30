package templates

import (
	"fmt"
	"strconv"
)

// WorldSection carries the state of the World tab. Every list names what the
// source character has unlocked, defeated or completed. Applying only adds what
// the target is missing; what a list leaves out stays as it is.
//
// IDs are entries of the app's own lists. They are not a way to write arbitrary
// event flags: an ID the app does not list is skipped.
type WorldSection struct {
	Map []WorldEntry `json:"map,omitempty" yaml:"map,omitempty"`
	// MapRevealed is true when the whole map is uncovered, including the fog.
	MapRevealed     bool         `json:"mapRevealed,omitempty" yaml:"mapRevealed,omitempty"`
	Graces          []WorldEntry `json:"graces,omitempty" yaml:"graces,omitempty"`
	Colosseums      []WorldEntry `json:"colosseums,omitempty" yaml:"colosseums,omitempty"`
	SummoningPools  []WorldEntry `json:"summoningPools,omitempty" yaml:"summoningPools,omitempty"`
	InvasionRegions []WorldEntry `json:"invasionRegions,omitempty" yaml:"invasionRegions,omitempty"`
	Bosses          []WorldEntry `json:"bosses,omitempty" yaml:"bosses,omitempty"`
	Quests          []WorldQuest `json:"quests,omitempty" yaml:"quests,omitempty"`
	Gestures        []WorldEntry `json:"gestures,omitempty" yaml:"gestures,omitempty"`
	Cookbooks       []WorldEntry `json:"cookbooks,omitempty" yaml:"cookbooks,omitempty"`
	BellBearings    []WorldEntry `json:"bellBearings,omitempty" yaml:"bellBearings,omitempty"`
	Whetblades      []WorldEntry `json:"whetblades,omitempty" yaml:"whetblades,omitempty"`
	SteedAttires    []WorldEntry `json:"steedAttires,omitempty" yaml:"steedAttires,omitempty"`
	// SteedAttireActive is the attire Torrent wears. 0 means the default look or
	// an unknown one, and leaves the target's look alone.
	SteedAttireActive uint32 `json:"steedAttireActive,omitempty" yaml:"steedAttireActive,omitempty"`
}

// WorldEntry names one entry of a World list. Name is informational.
type WorldEntry struct {
	ID   uint32 `json:"id" yaml:"id"`
	Name string `json:"name,omitempty" yaml:"name,omitempty"`
}

// WorldQuest lists the completed steps of one NPC's quest.
type WorldQuest struct {
	NPC   string           `json:"npc" yaml:"npc"`
	Steps []WorldQuestStep `json:"steps" yaml:"steps"`
}

// WorldQuestStep is a step by its number in the app's list, starting at 1. The
// description guards against a list that changed: a step whose description no
// longer matches is skipped.
type WorldQuestStep struct {
	Step        int    `json:"step" yaml:"step"`
	Description string `json:"description" yaml:"description"`
}

// Field names of selection.world, one per section of the World tab.
const (
	WorldFieldMap             = "map"
	WorldFieldGraces          = "graces"
	WorldFieldColosseums      = "colosseums"
	WorldFieldSummoningPools  = "summoningPools"
	WorldFieldInvasionRegions = "invasionRegions"
	WorldFieldBosses          = "bosses"
	WorldFieldQuests          = "quests"
	WorldFieldGestures        = "gestures"
	WorldFieldCookbooks       = "cookbooks"
	WorldFieldBellBearings    = "bellBearings"
	WorldFieldWhetblades      = "whetblades"
	WorldFieldSteedAttires    = "steedAttires"
)

// worldFieldOrder follows the World tab from top to bottom.
var worldFieldOrder = []string{
	WorldFieldMap, WorldFieldGraces, WorldFieldColosseums, WorldFieldSummoningPools, WorldFieldInvasionRegions,
	WorldFieldBosses, WorldFieldQuests,
	WorldFieldGestures, WorldFieldCookbooks, WorldFieldBellBearings, WorldFieldWhetblades, WorldFieldSteedAttires,
}

// List returns the list behind a selection field, or nil for quests, which have
// their own shape.
func (w *WorldSection) List(field string) *[]WorldEntry {
	switch field {
	case WorldFieldMap:
		return &w.Map
	case WorldFieldGraces:
		return &w.Graces
	case WorldFieldColosseums:
		return &w.Colosseums
	case WorldFieldSummoningPools:
		return &w.SummoningPools
	case WorldFieldInvasionRegions:
		return &w.InvasionRegions
	case WorldFieldBosses:
		return &w.Bosses
	case WorldFieldGestures:
		return &w.Gestures
	case WorldFieldCookbooks:
		return &w.Cookbooks
	case WorldFieldBellBearings:
		return &w.BellBearings
	case WorldFieldWhetblades:
		return &w.Whetblades
	case WorldFieldSteedAttires:
		return &w.SteedAttires
	}
	return nil
}

func validateWorldSelection(sel *SectionSelection) error {
	if sel == nil {
		return nil
	}
	for key := range sel.Fields {
		if key != WorldFieldQuests && (&WorldSection{}).List(key) == nil {
			return fmt.Errorf("ValidateBuildTemplate: selection.world has unknown field %q", key)
		}
	}
	return nil
}

func validateWorldSection(w *WorldSection) error {
	for _, field := range worldFieldOrder {
		list := w.List(field)
		if list == nil {
			continue
		}
		seen := make(map[uint32]bool, len(*list))
		for i, entry := range *list {
			if entry.ID == 0 {
				return fmt.Errorf("ValidateBuildTemplate: world.%s[%d].id is missing", field, i)
			}
			if seen[entry.ID] {
				return fmt.Errorf("ValidateBuildTemplate: world.%s[%d].id=%d is listed more than once", field, i, entry.ID)
			}
			seen[entry.ID] = true
		}
	}
	npcs := make(map[string]bool, len(w.Quests))
	for i, quest := range w.Quests {
		if quest.NPC == "" || npcs[quest.NPC] {
			return fmt.Errorf("ValidateBuildTemplate: world.quests[%d].npc %q is missing or listed more than once", i, quest.NPC)
		}
		npcs[quest.NPC] = true
		steps := make(map[int]bool, len(quest.Steps))
		for j, step := range quest.Steps {
			if step.Step < 1 || steps[step.Step] {
				return fmt.Errorf("ValidateBuildTemplate: world.quests[%d].steps[%d].step=%d is out of range or listed more than once", i, j, step.Step)
			}
			steps[step.Step] = true
		}
	}
	return nil
}

// worldFieldValues counts the entries of every selected World field, in the
// order of the World tab.
func worldFieldValues(sel *SectionSelection, w *WorldSection) []FieldValue {
	if w == nil {
		return nil
	}
	var out []FieldValue
	for _, field := range worldFieldOrder {
		if !sel.Selected(field) {
			continue
		}
		count := 0
		if list := w.List(field); list != nil {
			count = len(*list)
		} else {
			for _, quest := range w.Quests {
				count += len(quest.Steps)
			}
		}
		out = append(out, FieldValue{Key: field, Value: strconv.Itoa(count)})
	}
	return out
}
