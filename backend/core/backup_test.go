package core

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestPruneBackupsRemovesOnlyAutomaticBackups(t *testing.T) {
	dir := t.TempDir()
	save := filepath.Join(dir, "ER0000.sl2")
	write := func(name string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("x"), 0600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
		return path
	}

	// Older than every automatic backup, so plain rotation would take these first.
	kept := []string{
		write("ER0000.sl2.20200101_000000.bak"),
		write("ER0000.sl2.20200101_000000.bak.json"),
		write("ER0000.sl2.bak"),
		write("ER0000.sl2.manual.bak"),
	}
	var automatic []string
	for i := 1; i <= 4; i++ {
		automatic = append(automatic, write(fmt.Sprintf("ER0000.sl2.2026010%d_120000.bak", i)))
	}

	if err := PruneBackups(save, 2); err != nil {
		t.Fatalf("PruneBackups: %v", err)
	}

	for _, path := range append(kept, automatic[2:]...) {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("%s was removed", filepath.Base(path))
		}
	}
	for _, path := range automatic[:2] {
		if _, err := os.Stat(path); err == nil {
			t.Errorf("%s was kept", filepath.Base(path))
		}
	}

	// The newest automatic backup survives even a zero limit.
	if err := PruneBackups(save, 0); err != nil {
		t.Fatalf("PruneBackups: %v", err)
	}
	if _, err := os.Stat(automatic[3]); err != nil {
		t.Error("newest backup was removed")
	}
}
