package templates

import (
	"fmt"

	"github.com/oisis/EldenRing-SaveForge/backend/db"
)

// NormalizeToItems returns tpl with an inventory.workspace section (schema v1,
// or v2 carrying the old section) rewritten as items plus layouts, so one apply
// path serves every template ever exported. Other templates are returned as
// they are. tpl is not modified.
func NormalizeToItems(tpl *BuildTemplate) *BuildTemplate {
	if tpl == nil || tpl.Sections.InventoryWorkspace == nil {
		return tpl
	}
	out := *tpl
	selection := TemplateSelection{}
	if tpl.Selection != nil {
		selection = *tpl.Selection
		if !selection.InventoryWorkspace.HasAny() {
			return tpl
		}
	}
	workspace := tpl.Sections.InventoryWorkspace
	items := &ItemsSection{Entries: []TemplateItemEntryV2{}}
	convert := func(list []TemplateItem, prefix, location string) []LayoutEntry {
		layout := make([]LayoutEntry, 0, len(list))
		for i, it := range list {
			entry := TemplateItemEntryV2{
				EntryID:      fmt.Sprintf("%s_%04d", prefix, i),
				ItemID:       it.BaseItemID,
				Name:         it.Name,
				Category:     it.Category,
				Quantity:     it.Quantity,
				Location:     location,
				InfusionName: it.InfusionName,
			}
			level := uint8(min(max(it.Upgrade, 0), MaxItemUpgradeStandard))
			meta, _ := db.GetItemDataFuzzy(it.BaseItemID)
			switch meta.MaxUpgrade {
			case MaxItemUpgradeStandard:
				entry.UpgradeKind, entry.UpgradeLevel = UpgradeKindStandard, &level
			case MaxItemUpgradeSomber:
				level = min(level, MaxItemUpgradeSomber)
				entry.UpgradeKind, entry.UpgradeLevel = UpgradeKindSomber, &level
			}
			if it.AoWItemID != nil && *it.AoWItemID != 0 {
				aow := *it.AoWItemID
				entry.AshOfWarItemID = &aow
			}
			items.Entries = append(items.Entries, entry)
			layout = append(layout, LayoutEntry{EntryRef: entry.EntryID, Position: i})
		}
		return layout
	}

	out.Version = 2
	out.Sections.InventoryWorkspace = nil
	out.Sections.Items = items
	selection.InventoryWorkspace = nil
	selection.Items = &SectionSelection{All: true}
	if layout := convert(workspace.InventoryItems, inventoryEntryIDPrefix, ItemLocationInventory); len(layout) > 0 {
		out.Sections.InventoryLayout = &InventoryLayoutSection{Entries: layout}
		selection.InventoryLayout = &SectionSelection{All: true}
	}
	if layout := convert(workspace.StorageItems, storageEntryIDPrefix, ItemLocationStorage); len(layout) > 0 {
		out.Sections.StorageLayout = &StorageLayoutSection{Entries: layout}
		selection.StorageLayout = &SectionSelection{All: true}
	}
	out.Selection = &selection
	return &out
}
