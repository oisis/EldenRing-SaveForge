package editor

import (
	"testing"
)

func staffItem(uid string, level int, source ItemSource) EditableItem {
	return EditableItem{
		UID: uid, Source: source, ItemID: 0x01FB5AD0 + uint32(level), BaseItemID: 0x01FB5AD0,
		Name: "Meteorite Staff", Category: "ranged_and_catalysts", Quantity: 1,
		CurrentUpgrade: level, MaxUpgrade: 0, IsWeapon: true,
	}
}

func TestValidateNonUpgradeableWeaponLevel(t *testing.T) {
	cases := []struct {
		name             string
		item             EditableItem
		ok               bool
		errors, warnings int
	}{
		{"stored level warns", staffItem("a", 5, ItemSourceOriginal), true, 0, 1},
		{"added level is rejected", staffItem("a", 5, ItemSourceAdded), false, 1, 0},
		{"level 0 is clean", staffItem("a", 0, ItemSourceAdded), true, 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rep := Validate(InventoryWorkspaceSnapshot{InventoryItems: []EditableItem{tc.item}})
			count := func(issues []WorkspaceValidationIssue) (n int) {
				for _, issue := range issues {
					if issue.Code == CodeUpgradeOutOfRange {
						n++
					}
				}
				return n
			}
			if rep.OK != tc.ok || count(rep.Errors) != tc.errors || count(rep.Warnings) != tc.warnings {
				t.Errorf("OK=%v errors=%v warnings=%v", rep.OK, rep.Errors, rep.Warnings)
			}
		})
	}
}

func TestUpdateWeaponRejectsNewLevelOnNonUpgradeableWeapon(t *testing.T) {
	snap := &InventoryWorkspaceSnapshot{InventoryItems: []EditableItem{staffItem("a", 5, ItemSourceOriginal)}}

	if err := UpdateWeapon(snap, "a", WeaponPatch{SetUpgrade: true, Upgrade: 7}); err == nil {
		t.Fatal("expected a new level to be rejected")
	}
	if err := UpdateWeapon(snap, "a", WeaponPatch{SetUpgrade: true, Upgrade: 5}); err != nil {
		t.Fatalf("re-sending the stored level: %v", err)
	}
	if err := UpdateWeapon(snap, "a", WeaponPatch{SetUpgrade: true, Upgrade: 0}); err != nil {
		t.Fatalf("resetting to +0: %v", err)
	}
	if got := snap.InventoryItems[0].ItemID; got != 0x01FB5AD0 {
		t.Errorf("ItemID = 0x%08X, want the +0 row", got)
	}
}
