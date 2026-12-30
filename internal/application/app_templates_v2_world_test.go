package application

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
	"github.com/oisis/EldenRing-SaveForge/backend/db"
	"github.com/oisis/EldenRing-SaveForge/backend/db/data"
	"github.com/oisis/EldenRing-SaveForge/backend/templates"
)

// worldSourceApp is a character with something unlocked in every World section,
// written through the endpoints the World tab uses.
func worldSourceApp(t *testing.T) *App {
	t.Helper()
	app := directTemplateApp(t)
	attire := data.SpectralSteedAttires[1]
	directAdd(t, app, attire.ItemID, 0, 1, 0)
	npc := db.GetAllQuestNPCs()[0]
	step := slices.IndexFunc(data.QuestData[npc], func(s data.QuestStep) bool {
		return slices.ContainsFunc(s.Flags, func(f data.QuestFlag) bool { return f.Value == 1 })
	})
	_, whetbladeErr := app.SetWhetbladeUnlocked(0, data.WhetstoneKnifeFlag, true)
	for name, err := range map[string]error{
		"map":        app.RevealAllMap(0),
		"fog":        app.RemoveFogOfWar(0),
		"graces":     app.SetGraceVisited(0, db.GetAllGraces()[3].ID, true),
		"colosseums": app.SetColosseumUnlocked(0, db.GetAllColosseums()[0].ID, true),
		"pools":      app.SetSummoningPoolActivated(0, db.GetAllSummoningPools()[2].ID, true),
		"regions":    app.BulkSetUnlockedRegions(0, []uint32{db.GetAllRegions()[0].ID, db.GetAllRegions()[5].ID}),
		"bosses":     app.SetBossDefeated(0, db.GetAllBosses()[0].ID, true),
		"quests":     app.SetQuestStep(0, npc, step),
		"gestures":   app.SetGestureUnlocked(0, db.GetAllGestureSlots()[4].ID, true),
		"cookbooks":  app.SetCookbookUnlocked(0, db.GetAllCookbooks()[1].ID, true),
		"bells":      app.SetBellBearingUnlocked(0, db.GetAllBellBearings()[1].ID, true),
		"whetblades": whetbladeErr,
		"attire":     app.SetSpectralSteedAttire(0, attire.FlagID),
	} {
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	return app
}

func worldOf(t *testing.T, app *App) *templates.WorldSection {
	t.Helper()
	world, err := buildWorldFromSlot(&app.save.Slots[0], &templates.SectionSelection{All: true})
	if err != nil {
		t.Fatal(err)
	}
	return world
}

func TestWorldTemplate_CopiesEverySectionToAnotherCharacter(t *testing.T) {
	raw, tpl := directExport(t, worldSourceApp(t), `{"world":true}`, BuildTemplateV2ExportOptions{})
	want := tpl.Sections.World
	value := reflect.ValueOf(*want)
	for i := range value.NumField() {
		if value.Field(i).IsZero() {
			t.Errorf("the template carries no %s", value.Type().Field(i).Name)
		}
	}

	target := directTemplateApp(t)
	before := bytes.Clone(target.save.Slots[0].Data)
	res := directApply(t, target, raw, ApplyTemplateV2Options{})
	if !res.Applied || len(res.Preview.Warnings) != 0 || !slices.Equal(res.AppliedFields, []string{"world"}) {
		t.Fatalf("applied=%v fields=%v warnings=%+v errors=%+v", res.Applied, res.AppliedFields, res.Preview.Warnings, res.Preview.Errors)
	}
	if got := worldOf(t, target); !reflect.DeepEqual(got, want) {
		t.Fatalf("target world differs\n got %+v\nwant %+v", got, want)
	}
	for _, item := range slices.Concat(target.save.Slots[0].Inventory.CommonItems, target.save.Slots[0].Inventory.KeyItems) {
		if _, cookbook := data.CookbookItemToFlagID[db.HandleToItemID(item.GaItemHandle)]; cookbook && item.Quantity != 1 {
			t.Errorf("cookbook 0x%08X has quantity %d", item.GaItemHandle, item.Quantity)
		}
	}

	if again := directApply(t, target, raw, ApplyTemplateV2Options{}); again.Applied {
		t.Fatalf("a second apply changed %v", again.AppliedFields)
	}
	if err := target.RevertSlot(0); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(target.save.Slots[0].Data, before) {
		t.Fatal("one undo did not restore the character")
	}
}

func TestWorldTemplate_CarriesOnlyTheTickedParts(t *testing.T) {
	raw, tpl := directExport(t, worldSourceApp(t), `{"world":{"graces":true,"bosses":false}}`, BuildTemplateV2ExportOptions{})
	graces := tpl.Sections.World.Graces
	if len(graces) == 0 || !reflect.DeepEqual(*tpl.Sections.World, templates.WorldSection{Graces: graces}) {
		t.Fatalf("got %+v", tpl.Sections.World)
	}
	target := directTemplateApp(t)
	before := worldOf(t, target)
	directApply(t, target, raw, ApplyTemplateV2Options{})
	after := worldOf(t, target)
	if !reflect.DeepEqual(after.Graces, graces) {
		t.Fatalf("graces %+v, want %+v", after.Graces, graces)
	}
	before.Graces = graces
	if !reflect.DeepEqual(after, before) {
		t.Fatalf("another part changed: %+v", after)
	}
}

func TestWorldTemplate_OnlyAdds(t *testing.T) {
	raw, _ := directExport(t, directTemplateApp(t), `{"world":true}`, BuildTemplateV2ExportOptions{})
	target := worldSourceApp(t)
	before := worldOf(t, target)
	if res := directApply(t, target, raw, ApplyTemplateV2Options{}); res.Applied {
		t.Fatalf("a template of an untouched world changed %v", res.AppliedFields)
	}
	if after := worldOf(t, target); !reflect.DeepEqual(after, before) {
		t.Fatalf("the character lost progress: %+v", after)
	}
}

// opposingQuestSteps finds two steps of one NPC that need opposite values of the
// same flag.
func opposingQuestSteps(t *testing.T) (npc string, earlier, later int) {
	t.Helper()
	reaches := func(step data.QuestStep) bool {
		return slices.ContainsFunc(step.Flags, func(f data.QuestFlag) bool { return f.Value == 1 })
	}
	for _, npc := range db.GetAllQuestNPCs() {
		steps := data.QuestData[npc]
		for i, a := range steps {
			for j := i + 1; j < len(steps); j++ {
				if !reaches(a) || !reaches(steps[j]) {
					continue
				}
				for _, f := range a.Flags {
					if slices.Contains(steps[j].Flags, data.QuestFlag{ID: f.ID, Value: 1 - f.Value}) {
						return npc, i, j
					}
				}
			}
		}
	}
	t.Fatal("no opposing steps in the quest data")
	return "", 0, 0
}

func TestWorldTemplate_QuestAtAnotherPointIsLeftAlone(t *testing.T) {
	npc, earlier, later := opposingQuestSteps(t)
	source := directTemplateApp(t)
	if err := source.SetQuestStep(0, npc, earlier); err != nil {
		t.Fatal(err)
	}
	raw, _ := directExport(t, source, `{"world":{"quests":true}}`, BuildTemplateV2ExportOptions{})

	target := directTemplateApp(t)
	if err := target.SetQuestStep(0, npc, later); err != nil {
		t.Fatal(err)
	}
	res := directApply(t, target, raw, ApplyTemplateV2Options{})
	if !hasWarning(res, templates.IssueCodeWorldSkipped) {
		t.Fatalf("no warning about %s: %+v", npc, res.Preview.Warnings)
	}
	if !questStepDone(&target.save.Slots[0], data.QuestData[npc][later]) {
		t.Fatalf("%s: step %d was undone", npc, later+1)
	}
}

func TestWorldTemplate_WritesNothingItDoesNotKnow(t *testing.T) {
	_, tpl := directExport(t, directTemplateApp(t), `{"world":true}`, BuildTemplateV2ExportOptions{})
	npc := db.GetAllQuestNPCs()[0]
	foreign := []templates.WorldEntry{{ID: 99, Name: "not a World entry"}}
	*tpl.Sections.World = templates.WorldSection{
		Map: foreign, Graces: foreign, Colosseums: foreign, SummoningPools: foreign, InvasionRegions: foreign, Bosses: foreign,
		Gestures: foreign, Cookbooks: foreign, BellBearings: foreign, Whetblades: foreign, SteedAttires: foreign,
		SteedAttireActive: 99,
		Quests: []templates.WorldQuest{
			{NPC: "Nobody", Steps: []templates.WorldQuestStep{{Step: 1, Description: "x"}}},
			{NPC: npc, Steps: []templates.WorldQuestStep{{Step: 1, Description: "a step that was renumbered"}, {Step: 9999}}},
		},
	}
	raw, err := json.Marshal(tpl)
	if err != nil {
		t.Fatal(err)
	}
	target := directTemplateApp(t)
	before := bytes.Clone(target.save.Slots[0].Data)
	res := directApply(t, target, string(raw), ApplyTemplateV2Options{})
	if res.Applied || !bytes.Equal(target.save.Slots[0].Data, before) {
		t.Fatalf("applied=%v fields=%v", res.Applied, res.AppliedFields)
	}
	if got := len(res.Preview.Warnings); got != len(worldParts)+1 {
		t.Fatalf("%d warnings, want one per part: %+v", got, res.Preview.Warnings)
	}
}

func TestWorldTemplate_LeavesOutBanRiskGestures(t *testing.T) {
	source := directTemplateApp(t)
	var ordinary []uint32
	for _, g := range db.GetAllGestureSlots() {
		if !slices.Contains(g.Flags, "ban_risk") {
			continue
		}
		if other, ok := data.GestureVariant(g.ID); ok {
			if gestureUnlocked(&source.save.Slots[0], other) {
				continue
			}
			ordinary = append(ordinary, other)
		}
		if err := source.SetGestureUnlocked(0, g.ID, true); err != nil {
			t.Fatal(err)
		}
	}
	raw, tpl := directExport(t, source, `{"world":{"gestures":true}}`, BuildTemplateV2ExportOptions{})
	target := directTemplateApp(t)
	directApply(t, target, raw, ApplyTemplateV2Options{})
	for _, g := range db.GetAllGestureSlots() {
		if slices.Contains(g.Flags, "ban_risk") && gestureUnlocked(&target.save.Slots[0], g.ID) {
			t.Errorf("%s (%d) was added", g.Name, g.ID)
		}
	}
	for _, entry := range tpl.Sections.World.Gestures {
		if !slices.Contains(ordinary, entry.ID) {
			t.Errorf("the template carries %+v", entry)
		}
	}
	if len(tpl.Sections.World.Gestures) == 0 {
		t.Error("the pre-order copy of a gesture did not travel as the ordinary one")
	}
}

func TestWorldTemplate_FailedPartIsUndoneAndTheRestApplies(t *testing.T) {
	raw, tpl := directExport(t, worldSourceApp(t), `{"world":{"graces":true,"cookbooks":true}}`, BuildTemplateV2ExportOptions{})
	target := directTemplateApp(t)
	slot := &target.save.Slots[0]
	for i := range slot.Inventory.KeyItems {
		slot.Inventory.KeyItems[i] = core.InventoryItem{GaItemHandle: 0xB0000000 | uint32(i+1), Quantity: 1, Index: uint32(10000 + i)}
	}
	res := directApply(t, target, raw, ApplyTemplateV2Options{})
	if !hasWarning(res, templates.IssueCodeWorldSkipped) {
		t.Fatalf("no warning about the full inventory: %+v errors %+v", res.Preview.Warnings, res.Preview.Errors)
	}
	after := worldOf(t, target)
	if !res.Applied || !reflect.DeepEqual(after.Graces, tpl.Sections.World.Graces) || len(after.Cookbooks) != 0 {
		t.Fatalf("applied=%v graces=%v cookbooks=%v", res.Applied, after.Graces, after.Cookbooks)
	}
}
