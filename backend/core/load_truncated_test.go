package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadSaveRejectsTruncatedPCSave(t *testing.T) {
	const regulationLen = 0x1000
	full := make([]byte, 0x300+10*0x280010+0x60010+regulationLen)
	copy(full, buildPCBND4Header(regulationLen))

	load := func(data []byte) error {
		path := filepath.Join(t.TempDir(), "ER0000.sl2")
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatalf("write fixture: %v", err)
		}
		_, err := LoadSave(path)
		return err
	}

	if err := load(full); err != nil {
		t.Fatalf("complete file: %v", err)
	}
	err := load(full[:len(full)-1])
	if err == nil || !strings.Contains(err.Error(), "truncated save file") {
		t.Fatalf("one byte short: err = %v, want a truncation error", err)
	}
}
