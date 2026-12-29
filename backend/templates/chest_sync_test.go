package templates

import (
	"reflect"
	"testing"
)

func chestSyncTemplate(section *ChestSyncSection) *BuildTemplate {
	tpl := quickSlotsTemplate(nil)
	tpl.Selection = &TemplateSelection{ChestSync: &SectionSelection{All: true}}
	tpl.Sections = TemplateSections{ChestSync: section}
	return tpl
}

func TestChestSync_YAMLRoundTrip(t *testing.T) {
	section := &ChestSyncSection{
		Enabled:  []ChestSyncItem{{ItemID: 0x400000BE, Name: "Rune Arc"}},
		Disabled: []ChestSyncItem{{ItemID: 0x02FAF080, Name: "Arrow"}},
	}
	raw, err := MarshalBuildTemplateYAML(chestSyncTemplate(section))
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseBuildTemplateYAML(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Sections.ChestSync, section) {
		t.Fatalf("got %+v", got.Sections.ChestSync)
	}
}

func TestChestSync_ValidationRejects(t *testing.T) {
	item := ChestSyncItem{ItemID: 0x400000BE}
	for name, section := range map[string]*ChestSyncSection{
		"selected but missing": nil,
		"item ID missing":      {Enabled: []ChestSyncItem{{Name: "Rune Arc"}}},
		"item in both lists":   {Enabled: []ChestSyncItem{item}, Disabled: []ChestSyncItem{item}},
	} {
		if err := ValidateBuildTemplate(chestSyncTemplate(section)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
