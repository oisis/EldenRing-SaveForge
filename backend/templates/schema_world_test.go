package templates

import (
	"reflect"
	"testing"
)

func worldTemplate(sel *SectionSelection, section *WorldSection) *BuildTemplate {
	tpl := quickSlotsTemplate(nil)
	tpl.Selection = &TemplateSelection{World: sel}
	tpl.Sections = TemplateSections{World: section}
	return tpl
}

func TestWorld_YAMLRoundTripAndPreviewCounts(t *testing.T) {
	section := &WorldSection{
		MapRevealed: true,
		Graces:      []WorldEntry{{ID: 71190, Name: "Roundtable Hold"}},
		Quests:      []WorldQuest{{NPC: "Thops", Steps: []WorldQuestStep{{Step: 1, Description: "a"}, {Step: 3, Description: "b"}}}},
	}
	sel := &SectionSelection{Fields: map[string]bool{"map": true, "graces": true, "quests": true, "bosses": false}}
	raw, err := MarshalBuildTemplateYAML(worldTemplate(sel, section))
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseBuildTemplateYAML(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Sections.World, section) || !reflect.DeepEqual(got.Selection.World, sel) {
		t.Fatalf("got %+v, selection %+v", got.Sections.World, got.Selection.World)
	}
	rep := PreviewBuildTemplateImport(got, ImportPreviewOptions{Mode: "append", DirectApply: true})
	want := []FieldValue{{Key: "map", Value: "0"}, {Key: "graces", Value: "1"}, {Key: "quests", Value: "2"}}
	if !rep.OK || !reflect.DeepEqual(rep.Summary.WorldFieldValues, want) || !reflect.DeepEqual(rep.Summary.SelectedSections, []string{"world"}) {
		t.Fatalf("ok=%v values=%+v sections=%v", rep.OK, rep.Summary.WorldFieldValues, rep.Summary.SelectedSections)
	}
}

func TestWorld_ValidationRejects(t *testing.T) {
	all := &SectionSelection{All: true}
	entry := WorldEntry{ID: 71190}
	for name, tpl := range map[string]*BuildTemplate{
		"selected but missing": worldTemplate(all, nil),
		"unknown part":         worldTemplate(&SectionSelection{Fields: map[string]bool{"rawFlags": true}}, &WorldSection{}),
		"ID missing":           worldTemplate(all, &WorldSection{Bosses: []WorldEntry{{Name: "x"}}}),
		"ID listed twice":      worldTemplate(all, &WorldSection{Graces: []WorldEntry{entry, entry}}),
		"NPC missing":          worldTemplate(all, &WorldSection{Quests: []WorldQuest{{}}}),
		"NPC listed twice":     worldTemplate(all, &WorldSection{Quests: []WorldQuest{{NPC: "Thops"}, {NPC: "Thops"}}}),
		"step 0":               worldTemplate(all, &WorldSection{Quests: []WorldQuest{{NPC: "Thops", Steps: []WorldQuestStep{{}}}}}),
	} {
		if err := ValidateBuildTemplate(tpl); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
