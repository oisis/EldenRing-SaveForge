package application

import (
	"testing"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
)

func TestRunDiagnosticsReportsBadChecksums(t *testing.T) {
	cases := []struct {
		name   string
		bad    []int
		active bool
		want   []int // slot indexes with a checksum issue
	}{
		{"no mismatch", nil, true, nil},
		{"active slot and character list", []int{2, core.UserData10Block}, true, []int{-1, 2}},
		{"regulation", []int{core.UserData11Block}, true, []int{-1}},
		{"unused slot", []int{2}, false, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := NewApp()
			a.save = &core.SaveFile{Platform: core.PlatformPC, BadChecksums: tc.bad}
			a.save.ActiveSlots[2] = tc.active
			report, err := a.RunDiagnosticsAllLoaded()
			if err != nil {
				t.Fatal(err)
			}
			var got []int
			for _, slot := range report.Slots {
				for _, issue := range slot.Issues {
					if issue.Category == "checksum" {
						got = append(got, slot.SlotIndex)
					}
				}
			}
			if len(got) != len(tc.want) || (len(got) > 0 && (got[0] != tc.want[0] || got[len(got)-1] != tc.want[len(tc.want)-1])) {
				t.Errorf("checksum issues on slots %v, want %v", got, tc.want)
			}
			if report.BadChecksum != (len(tc.want) > 0) || report.CanRepair {
				t.Errorf("badChecksum = %v, canRepair = %v", report.BadChecksum, report.CanRepair)
			}
		})
	}
}
