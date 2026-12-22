package application

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
)

func TestPeekSavePlatform(t *testing.T) {
	cases := []struct {
		name, content, want string
		unsupported         bool
	}{
		{"PC", "BND4....", "PC", false},
		{"PS4", "\xcb\x01\x9c\x2c....", "PS4", false},
		{"encrypted or unknown", "\x00\x01\x02\x03....", "", true},
		{"too short", "BN", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "save")
			if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := peekSavePlatform(path)
			if got != tc.want || (err == nil) != (tc.want != "") {
				t.Errorf("peekSavePlatform = %q, %v", got, err)
			}
			if tc.unsupported && !errors.Is(err, core.ErrUnsupportedContainer) {
				t.Errorf("err = %v, want ErrUnsupportedContainer", err)
			}
		})
	}
}

// The player may choose their current save as the destination.
func TestWriteConvertedSaveBacksUpReplacedFile(t *testing.T) {
	save := &core.SaveFile{Platform: core.PlatformPS, UserData10: core.CSMenuSystemSaveLoad{Data: make([]byte, 0x60000)}}
	for i := range save.Slots {
		save.Slots[i].Data = make([]byte, core.SlotSize)
	}
	if err := save.ConvertTo(core.PlatformPC, 76561198000000042); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "ER0000.sl2")
	backups := func() []string {
		found, _ := filepath.Glob(filepath.Join(dir, "*.bak"))
		return found
	}

	if err := writeConvertedSave(save, path); err != nil {
		t.Fatal(err)
	}
	if got := backups(); len(got) != 0 {
		t.Errorf("a new file produced backups: %v", got)
	}
	if platform, err := peekSavePlatform(path); platform != "PC" {
		t.Errorf("written platform = %q, %v", platform, err)
	}

	if err := os.WriteFile(path, []byte("current progress"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeConvertedSave(save, path); err != nil {
		t.Fatal(err)
	}
	got := backups()
	if len(got) != 1 {
		t.Fatalf("backups = %v, want one", got)
	}
	if content, _ := os.ReadFile(got[0]); string(content) != "current progress" {
		t.Errorf("backup holds %q", content)
	}
}
