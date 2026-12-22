package templates

import "fmt"

// Sizes of the three quickSlots lists. They match the save layout: 10 Quick
// Items, 6 Pouch slots and 2 Wondrous Physick tears.
const (
	QuickItemSlotCount = 10
	PouchSlotCount     = 6
	PhysickSlotCount   = 2
)

// QuickSlotsSection carries the Quick Items, the Pouch and the Wondrous
// Physick mixture. A list position is a slot number; an entry with
// BaseItemID == 0 clears its slot. A missing or shorter list leaves the
// remaining slots of the target alone.
type QuickSlotsSection struct {
	QuickItems []QuickSlotRef `json:"quickItems,omitempty" yaml:"quickItems,omitempty"`
	Pouch      []QuickSlotRef `json:"pouch,omitempty" yaml:"pouch,omitempty"`
	Physick    []QuickSlotRef `json:"physick,omitempty" yaml:"physick,omitempty"`
}

// QuickSlotRef names one goods item by its full item ID. Name is informational.
type QuickSlotRef struct {
	BaseItemID uint32 `json:"baseItemID" yaml:"baseItemID"`
	Name       string `json:"name,omitempty" yaml:"name,omitempty"`
}

func validateQuickSlotsSection(s *QuickSlotsSection) error {
	for _, list := range []struct {
		name string
		refs []QuickSlotRef
		max  int
	}{
		{"quickItems", s.QuickItems, QuickItemSlotCount},
		{"pouch", s.Pouch, PouchSlotCount},
		{"physick", s.Physick, PhysickSlotCount},
	} {
		if len(list.refs) > list.max {
			return fmt.Errorf("ValidateBuildTemplate: quickSlots.%s has %d entries, at most %d allowed", list.name, len(list.refs), list.max)
		}
		for i, ref := range list.refs {
			if ref.BaseItemID != 0 && ref.BaseItemID&SpellItemIDPrefixMask != SpellItemIDPrefix {
				return fmt.Errorf("ValidateBuildTemplate: quickSlots.%s[%d].baseItemID=0x%08X has wrong prefix (expected 0x4XXXXXXX)", list.name, i, ref.BaseItemID)
			}
		}
	}
	return nil
}

// quickSlotsPresent counts the occupied slots of the section.
func quickSlotsPresent(s *QuickSlotsSection) int {
	if s == nil {
		return 0
	}
	count := 0
	for _, refs := range [][]QuickSlotRef{s.QuickItems, s.Pouch, s.Physick} {
		for _, ref := range refs {
			if ref.BaseItemID != 0 {
				count++
			}
		}
	}
	return count
}
