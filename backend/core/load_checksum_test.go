package core

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// checksummedPCSave builds an empty PC save whose stored checksums all match.
func checksummedPCSave() []byte {
	const regulationLen = 0x1000
	data := make([]byte, 0x300+10*0x280010+0x60010+regulationLen)
	copy(data, buildPCBND4Header(regulationLen))
	copy(data[0x300+10*0x280010+0x60010+0x10:], []byte{0x20, 0x47, 0x45, 0x52})
	for block := 0; block <= UserData11Block; block++ {
		off, size := 0x300+block*0x280010, SlotSize
		switch block {
		case UserData10Block:
			size = 0x60000
		case UserData11Block:
			off, size = 0x300+10*0x280010+0x60010, regulationLen-0x10
		}
		sum := ComputeMD5(data[off+0x10 : off+0x10+size])
		copy(data[off:], sum[:])
	}
	return data
}

func TestLoadSaveReportsBadChecksums(t *testing.T) {
	const slot3, ud10, regulation = 0x300 + 3*0x280010, 0x300 + 10*0x280010, 0x300 + 10*0x280010 + 0x60010
	cases := []struct {
		name string
		flip []int
		want []int
	}{
		{"all match", nil, nil},
		{"character data changed", []int{slot3 + 0x10 + SlotSize - 1}, []int{3}},
		{"stored checksum changed", []int{slot3}, []int{3}},
		{"character list changed", []int{ud10 + 0x20}, []int{UserData10Block}},
		{"regulation changed", []int{regulation + 0x40}, []int{UserData11Block}},
		{"several", []int{slot3 + 0x20, regulation}, []int{3, UserData11Block}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := checksummedPCSave()
			for _, off := range tc.flip {
				data[off] ^= 0xFF
			}
			path := filepath.Join(t.TempDir(), "ER0000.sl2")
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			save, err := LoadSave(path)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(save.BadChecksums, tc.want) {
				t.Fatalf("BadChecksums = %v, want %v", save.BadChecksums, tc.want)
			}

			// Saving stores fresh checksums, so the warning ends there.
			if err := save.SaveFile(path); err != nil {
				t.Fatal(err)
			}
			if len(save.BadChecksums) != 0 {
				t.Errorf("BadChecksums after saving = %v", save.BadChecksums)
			}
			if again, err := LoadSave(path); err != nil || len(again.BadChecksums) != 0 {
				t.Errorf("reload: %v, %v", again.BadChecksums, err)
			}
		})
	}
}
