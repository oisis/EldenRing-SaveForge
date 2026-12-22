package db

import (
	"strings"
	"testing"

	"github.com/oisis/EldenRing-SaveForge/backend/db/data"
)

func TestWeaponMaxUpgradeMatchesRegulationStats(t *testing.T) {
	for _, m := range []map[uint32]data.ItemData{data.Weapons, data.RangedAndCatalysts, data.Shields} {
		for id, item := range m {
			if stats, ok := data.WeaponStatsV1ByID[id]; ok && int64(item.MaxUpgrade) != int64(stats.MaxUpgrade) {
				t.Errorf("%s (0x%08X): MaxUpgrade %d, regulation %d", item.Name, id, item.MaxUpgrade, stats.MaxUpgrade)
			}
		}
	}
}

func TestSpiritAshFamiliesWithTenLevelsAreUpgradeable(t *testing.T) {
	for id, item := range data.StandardAshes {
		if strings.Contains(item.Name, " +") {
			continue
		}
		top, ok := data.StandardAshes[id+10]
		if !ok || top.Name != item.Name+" +10" {
			continue
		}
		for level := uint32(0); level <= 10; level++ {
			if got := data.StandardAshes[id+level].MaxUpgrade; got != 10 {
				t.Errorf("%s +%d: MaxUpgrade = %d, want 10", item.Name, level, got)
			}
		}
	}
}

// EquipParamGoods.maxNum of the cut consumables whose Safe cap was too high.
func TestSafeCapDoesNotExceedGameCap(t *testing.T) {
	for id, want := range map[uint32]uint32{0x40000CE4: 5, 0x40000622: 30, 0x400004C4: 10, 0x40000546: 10} {
		item, _ := GetItemDataFuzzy(id)
		if item.MaxInventory != want || item.GameMaxInventory != want {
			t.Errorf("%s: safe %d, game %d, want %d", item.Name, item.MaxInventory, item.GameMaxInventory, want)
		}
	}
}

func TestOnlySpellsCarrySpellStats(t *testing.T) {
	for _, id := range []uint32{0x40001F40, 0x4000D17E} {
		if entry := GetItemEntryByID(id); entry == nil || entry.Spell != nil {
			t.Errorf("0x%08X: want an entry without spell stats, got %+v", id, entry)
		}
	}
	spells := 0
	for _, entry := range GetItemsByCategory("sorceries", "PC") {
		if entry.Spell != nil {
			spells++
		}
	}
	if spells == 0 {
		t.Error("no sorcery carries spell stats")
	}
}

func TestCategoryListingsAreEnriched(t *testing.T) {
	for _, category := range []string{"tools", "ashes", "key_items", "info"} {
		t.Run(category, func(t *testing.T) {
			checked := 0
			for _, entry := range GetItemsByCategory(category, "PC") {
				text, ok := data.ItemTexts[entry.ID]
				if !ok || text.Description == "" {
					continue
				}
				checked++
				if entry.Description != text.Description {
					t.Fatalf("0x%08X: description not filled", entry.ID)
				}
			}
			if checked == 0 {
				t.Fatal("no item with a catalogued description")
			}
		})
	}
}
