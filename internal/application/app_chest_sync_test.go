package application

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/oisis/EldenRing-SaveForge/backend/templates"
)

const (
	chestSyncRuneArc    = uint32(0x400000BE) // starts on
	chestSyncGoldenRune = uint32(0x40000B54) // starts off
	chestSyncFlask      = uint32(0x400003E9) // no switch
)

// chestSyncOf reads the switch the UI shows for a held item; nil means none.
func chestSyncOf(t *testing.T, app *App, itemID uint32) *bool {
	t.Helper()
	char, err := app.GetCharacter(0)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range append(char.Inventory, char.Storage...) {
		if item.ID == itemID {
			return item.ChestSync
		}
	}
	t.Fatalf("0x%08X is not held", itemID)
	return nil
}

func wantChestSync(t *testing.T, app *App, itemID uint32, want bool) {
	t.Helper()
	if got := chestSyncOf(t, app, itemID); got == nil || *got != want {
		t.Fatalf("chest sync of 0x%08X = %v, want %v", itemID, got, want)
	}
}

func TestSetChestSync_ChangesHeldItemsAndCanBeUndone(t *testing.T) {
	app := directTemplateApp(t)
	directAdd(t, app, chestSyncRuneArc, 0, 3, 0)
	directAdd(t, app, chestSyncGoldenRune, 0, 0, 5)
	directAdd(t, app, directTestLongsword, 0, 1, 0)
	wantChestSync(t, app, chestSyncRuneArc, true)
	wantChestSync(t, app, chestSyncGoldenRune, false)
	if got := chestSyncOf(t, app, directTestLongsword); got != nil {
		t.Fatalf("a sword has a switch: %v", *got)
	}

	if err := app.SetChestSync(0, []uint32{chestSyncRuneArc, chestSyncGoldenRune}, true); err != nil {
		t.Fatal(err)
	}
	wantChestSync(t, app, chestSyncRuneArc, true)
	wantChestSync(t, app, chestSyncGoldenRune, true)
	if err := app.SetChestSync(0, []uint32{chestSyncRuneArc}, false); err != nil {
		t.Fatal(err)
	}
	wantChestSync(t, app, chestSyncRuneArc, false)

	if err := app.RevertSlot(0); err != nil {
		t.Fatal(err)
	}
	wantChestSync(t, app, chestSyncRuneArc, true)
	wantChestSync(t, app, chestSyncGoldenRune, true)
}

func TestSetChestSync_Refuses(t *testing.T) {
	app := directTemplateApp(t)
	depth := app.GetUndoDepth(0)
	if err := app.SetChestSync(0, []uint32{chestSyncRuneArc, chestSyncFlask}, true); err == nil {
		t.Error("accepted an item without a switch")
	}
	if err := app.SetChestSync(1, []uint32{chestSyncRuneArc}, true); err == nil {
		t.Error("accepted an empty character slot")
	}
	if err := app.SetChestSync(99, []uint32{chestSyncRuneArc}, true); err == nil {
		t.Error("accepted a wrong character index")
	}
	if got := app.GetUndoDepth(0); got != depth {
		t.Errorf("undo depth %d, want %d", got, depth)
	}
}

func TestChestSyncTemplate_CopiesSwitchesToAnotherCharacter(t *testing.T) {
	source := directTemplateApp(t)
	directAdd(t, source, chestSyncRuneArc, 0, 1, 0)
	directAdd(t, source, chestSyncGoldenRune, 0, 1, 0)
	if err := source.SetChestSync(0, []uint32{chestSyncRuneArc}, false); err != nil {
		t.Fatal(err)
	}
	if err := source.SetChestSync(0, []uint32{chestSyncGoldenRune}, true); err != nil {
		t.Fatal(err)
	}
	raw, tpl := directExport(t, source, `{"chestSync":true}`, BuildTemplateV2ExportOptions{})
	section := tpl.Sections.ChestSync
	if len(section.Enabled) != 1 || section.Enabled[0].ItemID != chestSyncGoldenRune || len(section.Disabled) != 1 || section.Disabled[0].ItemID != chestSyncRuneArc {
		t.Fatalf("section = %+v", section)
	}

	target := directTemplateApp(t)
	directAdd(t, target, chestSyncRuneArc, 0, 1, 0)
	res := directApply(t, target, raw, ApplyTemplateV2Options{})
	if !res.Applied || !hasWarning(res, templates.IssueCodeChestSyncSkipped) {
		t.Fatalf("applied = %v, warnings = %+v", res.Applied, res.Preview.Warnings)
	}
	wantChestSync(t, target, chestSyncRuneArc, false)
	// The rune was not held, so the game still decides its switch.
	directAdd(t, target, chestSyncGoldenRune, 0, 1, 0)
	wantChestSync(t, target, chestSyncGoldenRune, false)

	if again := directApply(t, target, strings.Replace(raw, `"direct"`, `"again"`, 1), ApplyTemplateV2Options{}); !again.Applied {
		t.Fatal("the rune is held now, so its switch must be applied")
	}
	wantChestSync(t, target, chestSyncGoldenRune, true)
}

func TestChestSyncTemplate_ItemsAndSwitchesTogether(t *testing.T) {
	source := directTemplateApp(t)
	directAdd(t, source, chestSyncGoldenRune, 0, 2, 0)
	if err := source.SetChestSync(0, []uint32{chestSyncGoldenRune}, true); err != nil {
		t.Fatal(err)
	}
	raw, _ := directExport(t, source, `{"items":true,"chestSync":true}`, BuildTemplateV2ExportOptions{})
	target := directTemplateApp(t)
	if res := directApply(t, target, raw, ApplyTemplateV2Options{}); !res.Applied || hasWarning(res, templates.IssueCodeChestSyncSkipped) {
		t.Fatalf("applied = %v, warnings = %+v", res.Applied, res.Preview.Warnings)
	}
	wantChestSync(t, target, chestSyncGoldenRune, true)
}

func TestChestSyncTemplate_TemplateWithoutItChangesNoSwitch(t *testing.T) {
	source := directTemplateApp(t)
	directAdd(t, source, chestSyncRuneArc, 0, 1, 0)
	raw, _ := directExport(t, source, `{"items":true}`, BuildTemplateV2ExportOptions{})
	var doc struct {
		Sections map[string]json.RawMessage `json:"sections"`
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil || doc.Sections["chestSync"] != nil {
		t.Fatalf("chestSync exported without being selected (%v)", err)
	}
	target := directTemplateApp(t)
	directAdd(t, target, chestSyncGoldenRune, 0, 1, 0)
	if err := target.SetChestSync(0, []uint32{chestSyncGoldenRune}, true); err != nil {
		t.Fatal(err)
	}
	directApply(t, target, raw, ApplyTemplateV2Options{})
	wantChestSync(t, target, chestSyncGoldenRune, true)
	wantChestSync(t, target, chestSyncRuneArc, true)
}
