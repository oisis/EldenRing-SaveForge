package templates

import (
	"slices"
	"strings"
	"testing"
)

func quickSlotsTemplate(section *QuickSlotsSection) *BuildTemplate {
	return &BuildTemplate{
		Schema: SchemaKey, Version: 2, CreatedAt: "2026-01-01T00:00:00Z",
		Selection: &TemplateSelection{QuickSlots: &SectionSelection{All: true}},
		Sections:  TemplateSections{QuickSlots: section},
	}
}

func TestQuickSlots_YAMLRoundTripKeepsPositions(t *testing.T) {
	want := []uint32{0x400003E9, 0, 0x400006D6}
	section := &QuickSlotsSection{}
	for _, id := range want {
		section.QuickItems = append(section.QuickItems, QuickSlotRef{BaseItemID: id})
	}
	raw, err := MarshalBuildTemplateYAML(quickSlotsTemplate(section))
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseBuildTemplateYAML(raw)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]uint32, 0, len(want))
	for _, ref := range got.Sections.QuickSlots.QuickItems {
		ids = append(ids, ref.BaseItemID)
	}
	if !slices.Equal(ids, want) {
		t.Errorf("quick items %X, want %X (an empty slot must keep its place)", ids, want)
	}
}

func TestQuickSlots_Validation(t *testing.T) {
	goods := QuickSlotRef{BaseItemID: 0x400003E9}
	for name, tc := range map[string]struct {
		section *QuickSlotsSection
		wantErr string
	}{
		"full":           {&QuickSlotsSection{Pouch: slices.Repeat([]QuickSlotRef{goods}, PouchSlotCount)}, ""},
		"too many pouch": {&QuickSlotsSection{Pouch: slices.Repeat([]QuickSlotRef{goods}, PouchSlotCount+1)}, "quickSlots.pouch"},
		"a weapon":       {&QuickSlotsSection{QuickItems: []QuickSlotRef{{BaseItemID: 0x000F4240}}}, "wrong prefix"},
	} {
		t.Run(name, func(t *testing.T) {
			err := ValidateBuildTemplate(quickSlotsTemplate(tc.section))
			if tc.wantErr == "" && err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			if tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Errorf("error %v, want one naming %q", err, tc.wantErr)
			}
		})
	}
}

func TestNormalizeToItems_WorkspaceBecomesItemsInOrder(t *testing.T) {
	aow := uint32(0x80002710)
	tpl := &BuildTemplate{Schema: SchemaKey, Version: 1, CreatedAt: "2026-01-01T00:00:00Z"}
	tpl.Sections.InventoryWorkspace = &InventoryWorkspaceSection{
		InventoryItems: []TemplateItem{
			{BaseItemID: 0x001E8480, Category: ItemCategoryMeleeArmaments, Quantity: 1, Upgrade: 7, InfusionName: "Heavy", AoWItemID: &aow},
			{BaseItemID: 0x001E8480, Category: ItemCategoryMeleeArmaments, Quantity: 1, Upgrade: 7, InfusionName: "Heavy"},
			{BaseItemID: 0x200003E8, Category: ItemCategoryTalismans, Quantity: 1},
		},
	}
	got := NormalizeToItems(tpl)
	if err := ValidateBuildTemplate(got); err != nil {
		t.Fatalf("normalized template is invalid: %v", err)
	}
	if tpl.Sections.InventoryWorkspace == nil || tpl.Sections.Items != nil {
		t.Error("the input template was modified")
	}
	entries := got.Sections.Items.Entries
	if len(entries) != 3 || got.Sections.InventoryLayout == nil || got.Sections.StorageLayout != nil {
		t.Fatalf("entries=%d layouts=%v/%v", len(entries), got.Sections.InventoryLayout, got.Sections.StorageLayout)
	}
	if e := entries[0]; e.UpgradeLevel == nil || *e.UpgradeLevel != 7 || e.AshOfWarItemID == nil || *e.AshOfWarItemID != aow {
		t.Errorf("weapon lost its level or Ash of War: %+v", e)
	}
	if entries[1].AshOfWarItemID != nil || entries[2].UpgradeLevel != nil {
		t.Error("fields appeared that the source did not carry")
	}
	for i, l := range got.Sections.InventoryLayout.Entries {
		if l.Position != i || l.EntryRef != entries[i].EntryID {
			t.Errorf("layout %d is %+v", i, l)
		}
	}
}

func TestNormalizeToItems_LeavesOtherTemplatesAlone(t *testing.T) {
	tpl := quickSlotsTemplate(&QuickSlotsSection{QuickItems: []QuickSlotRef{{BaseItemID: 0x400003E9}}})
	if NormalizeToItems(tpl) != tpl {
		t.Error("a template without the old section must be returned as it is")
	}
	tpl.Sections.InventoryWorkspace = &InventoryWorkspaceSection{}
	if NormalizeToItems(tpl) != tpl {
		t.Error("an old section the author did not select must not be activated")
	}
}
