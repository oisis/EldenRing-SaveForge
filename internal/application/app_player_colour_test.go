package application

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
)

// The synthetic PhantomParam leaves rows 60 and 70 zeroed, so invaders and
// hunters start as "custom".

func assertPlayerColour(t *testing.T, app *App, role, want string) {
	t.Helper()
	if got, err := app.GetPlayerColour(role); err != nil || got != want {
		t.Fatalf("GetPlayerColour(%q) = %q, %v, want %q", role, got, err, want)
	}
}

func TestGetPlayerColourPalette(t *testing.T) {
	app := NewApp()
	for role, first := range map[string]string{"cooperators": "orange", "invaders": "red", "hunters": "blue"} {
		got, err := app.GetPlayerColourPalette(role)
		if err != nil || len(got) != 6 || got[0].ID != first {
			t.Errorf("palette %s = %+v, %v", role, got, err)
		}
	}
	if got, err := app.GetPlayerColourPalette("hosts"); got != nil || err == nil {
		t.Errorf("palette of an unknown role = %+v, %v", got, err)
	}
	if !slices.Equal(app.GetSummonColourPalette(), core.SummonColourPalette()) {
		t.Error("summon colour palette changed")
	}
}

func TestSetPlayerColourChangesOnlyItsRole(t *testing.T) {
	ud11 := goodSummonRegulation.userData11(t)
	app := summonApp(t, false, ud11)
	for _, step := range []struct{ role, id string }{{"invaders", "pink"}, {"hunters", "yellow"}} {
		assertPlayerColour(t, app, step.role, "custom")
		if err := app.SetPlayerColour(step.role, step.id); err != nil {
			t.Fatalf("SetPlayerColour(%q): %v", step.role, err)
		}
		assertPlayerColour(t, app, step.role, step.id)
	}
	assertPlayerColour(t, app, "invaders", "pink")
	assertPlayerColour(t, app, "cooperators", "orange")
	want := summonSave(ud11)
	want.UserData11 = app.save.UserData11
	if !slices.Equal(app.save.Slots[0].Data, want.Slots[0].Data) || !bytes.Equal(app.save.Header, want.Header) {
		t.Fatal("something outside UserData11 changed")
	}
}

func TestSetPlayerColourCooperatorsMatchesSummonColour(t *testing.T) {
	ud11 := goodSummonRegulation.userData11(t)
	old, byRole := summonApp(t, true, ud11), summonApp(t, true, ud11)
	if err := old.SetSummonColour("green"); err != nil {
		t.Fatalf("SetSummonColour: %v", err)
	}
	if err := byRole.SetPlayerColour("cooperators", "green"); err != nil {
		t.Fatalf("SetPlayerColour: %v", err)
	}
	if !bytes.Equal(old.save.UserData11, byRole.save.UserData11) {
		t.Fatal("different bytes")
	}
	a, b := old.journal.Tail(), byRole.journal.Tail()
	if !slices.Equal(recordEvents(a), recordEvents(b)) {
		t.Fatalf("events = %v / %v", recordEvents(a), recordEvents(b))
	}
	for i := range a {
		if a[i].Message != b[i].Message || !slices.Equal(a[i].Fields, b[i].Fields) {
			t.Errorf("record %d differs: %+v / %+v", i, a[i], b[i])
		}
	}
}

func TestSetPlayerColourJournal(t *testing.T) {
	ud11 := goodSummonRegulation.userData11(t)
	for _, tc := range []struct{ role, name string }{{"invaders", "invader_colour"}, {"hunters", "hunter_colour"}} {
		t.Run(tc.role, func(t *testing.T) {
			app := summonApp(t, true, ud11)
			if err := app.SetPlayerColour(tc.role, "grey"); err != nil {
				t.Fatalf("SetPlayerColour: %v", err)
			}
			records := app.journal.Tail()
			want := []string{tc.name + "_requested", eventAdvancedChangeBefore, eventAdvancedChangePlanned,
				eventAdvancedChangeFinished, tc.name + "_finished"}
			if got := recordEvents(records); !slices.Equal(got, want) {
				t.Fatalf("events = %v, want %v", got, want)
			}
			lc := collectAdvancedLifecycle(t, records, tc.name+"_apply")
			assertAdvancedField(t, lc, tc.name, "custom", "grey")
			for _, rec := range []diagnosticRecord{records[0], records[4]} {
				if got := operationField(rec, "action"); got != tc.name+"_apply" {
					t.Errorf("%s action = %q", rec.Event, got)
				}
			}
			assertNotJournaled(t, records, tc.role)
		})
	}
}

func TestSetPlayerColourFailures(t *testing.T) {
	valid := goodSummonRegulation.userData11(t)
	for _, role := range []string{"invaders", "hunters"} {
		for _, tc := range []struct {
			name, id, wantErr string
			ud11              []byte
		}{
			{"empty UserData11", "green", "no UserData11", []byte{}},
			{"unknown id", "renderer-secret-id", "colour \"renderer-secret-id\"", valid},
			{"garbage regulation", "green", "extract regulation", bytes.Repeat([]byte{0xAB}, 0x210)},
		} {
			t.Run(role+" "+tc.name, func(t *testing.T) {
				app := summonApp(t, true, tc.ud11)
				err := app.SetPlayerColour(role, tc.id)
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("SetPlayerColour = %v, want error %q", err, tc.wantErr)
				}
				if !bytes.Equal(app.save.UserData11, tc.ud11) {
					t.Fatal("UserData11 changed on a failed write")
				}
				records := app.journal.Tail()
				name := strings.TrimSuffix(role, "s") + "_colour"
				want := []string{name + "_requested", name + "_finished"}
				if got := recordEvents(records); !slices.Equal(got, want) {
					t.Fatalf("events = %v, want %v", got, want)
				}
				if operationField(records[1], "outcome") != "error" || operationField(records[1], "stage") != "patch" {
					t.Errorf("finished = %+v", records[1].Fields)
				}
				assertNotJournaled(t, records, "renderer-secret-id")
			})
		}
	}
}

func TestSetPlayerColourUnknownRoleIsNotJournaled(t *testing.T) {
	ud11 := goodSummonRegulation.userData11(t)
	app := summonApp(t, true, ud11)
	for _, role := range []string{"", "Invaders", "renderer-secret-role"} {
		err := app.SetPlayerColour(role, "green")
		if err == nil || strings.Contains(err.Error(), "renderer-secret") {
			t.Errorf("SetPlayerColour(%q) = %v", role, err)
		}
		if _, err := app.GetPlayerColour(role); err == nil {
			t.Errorf("GetPlayerColour(%q) succeeded", role)
		}
	}
	if records := app.journal.Tail(); len(records) != 0 {
		t.Errorf("events = %v, want none", recordEvents(records))
	}
	if !bytes.Equal(app.save.UserData11, ud11) {
		t.Error("UserData11 changed")
	}
}

func TestPlayerColourWithoutSave(t *testing.T) {
	app := advancedApp(true)
	if id, err := app.GetPlayerColour("invaders"); id != "" || err == nil {
		t.Fatalf("GetPlayerColour = %q, %v", id, err)
	}
	if err := app.SetPlayerColour("invaders", "green"); err == nil {
		t.Fatal("SetPlayerColour succeeded without a save")
	}
	records := app.journal.Tail()
	want := []string{"invader_colour_requested", "invader_colour_finished"}
	if got := recordEvents(records); !slices.Equal(got, want) || operationField(records[1], "stage") != "no_active_save" {
		t.Fatalf("records = %+v", records)
	}
}
