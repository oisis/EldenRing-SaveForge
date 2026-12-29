package templates

import "fmt"

// ChestSyncSection carries the auto-replenish switches: which items the game
// refills from the chest. An item in neither list keeps the switch it has on the
// target.
type ChestSyncSection struct {
	Enabled  []ChestSyncItem `json:"enabled,omitempty" yaml:"enabled,omitempty"`
	Disabled []ChestSyncItem `json:"disabled,omitempty" yaml:"disabled,omitempty"`
}

// ChestSyncItem names one item by its full item ID. Name is informational.
type ChestSyncItem struct {
	ItemID uint32 `json:"itemID" yaml:"itemID"`
	Name   string `json:"name,omitempty" yaml:"name,omitempty"`
}

func validateChestSyncSection(s *ChestSyncSection) error {
	seen := make(map[uint32]bool, len(s.Enabled)+len(s.Disabled))
	for _, list := range []struct {
		name  string
		items []ChestSyncItem
	}{{"enabled", s.Enabled}, {"disabled", s.Disabled}} {
		for i, item := range list.items {
			if item.ItemID == 0 {
				return fmt.Errorf("ValidateBuildTemplate: chestSync.%s[%d].itemID is missing", list.name, i)
			}
			if seen[item.ItemID] {
				return fmt.Errorf("ValidateBuildTemplate: chestSync.%s[%d].itemID=0x%08X is listed more than once", list.name, i, item.ItemID)
			}
			seen[item.ItemID] = true
		}
	}
	return nil
}
