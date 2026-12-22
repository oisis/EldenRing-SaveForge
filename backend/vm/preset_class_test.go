package vm

import (
	"strings"
	"testing"
)

func TestValidatePresetClassID(t *testing.T) {
	unknown := func(class uint8) bool {
		preset := &CharacterPreset{FormatVersion: PresetFormatVersion}
		preset.Character.Class = class
		for _, warning := range ValidatePreset(preset) {
			if strings.HasPrefix(warning, "Unknown class ID") {
				return true
			}
		}
		return false
	}
	for _, class := range []uint8{10, 11} {
		if unknown(class) {
			t.Errorf("DLC class %d reported as unknown", class)
		}
	}
	if !unknown(12) {
		t.Error("class 12 not reported as unknown")
	}
}
