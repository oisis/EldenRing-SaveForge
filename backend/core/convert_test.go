package core

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

const convertSteamID = uint64(76561198000000042)

func writeAndReload(t *testing.T, save *SaveFile, name string) ([]byte, *SaveFile) {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := save.SaveFile(path); err != nil {
		t.Fatalf("SaveFile: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := LoadSave(path)
	if err != nil {
		t.Fatalf("the converted file does not load: %v", err)
	}
	return raw, reloaded
}

func loadBytes(t *testing.T, data []byte) *SaveFile {
	t.Helper()
	path := filepath.Join(t.TempDir(), "in")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	save, err := LoadSave(path)
	if err != nil {
		t.Fatalf("LoadSave: %v", err)
	}
	return save
}

// PC to PS4 and back has to give the PC file again, except for the Steam ID.
func TestConvertToRoundTripIsLossless(t *testing.T) {
	pc := checksummedPCSave()
	save := loadBytes(t, pc)
	if err := save.ConvertTo(PlatformPS, convertSteamID); err != nil {
		t.Fatal(err)
	}
	ps4, reloaded := writeAndReload(t, save, "memory.dat")
	if want := 0x70 + 10*SlotSize + 0x60000 + 0x1000 - 0x10; len(ps4) != want {
		t.Errorf("PS4 file has %d bytes, want %d", len(ps4), want)
	}
	if !bytes.Equal(ps4[:0x70], ps4HeaderTemplate[:]) {
		t.Error("PS4 header is not the native one")
	}
	if id := binary.LittleEndian.Uint64(reloaded.UserData10.Data[SteamIDOffset:]); id != 0 {
		t.Errorf("PS4 file holds Steam ID %d", id)
	}

	if err := reloaded.ConvertTo(PlatformPC, convertSteamID); err != nil {
		t.Fatal(err)
	}
	back, again := writeAndReload(t, reloaded, "ER0000.sl2")
	if again.SteamID != convertSteamID || len(again.BadChecksums) != 0 {
		t.Errorf("Steam ID = %d, bad checksums = %v", again.SteamID, again.BadChecksums)
	}
	const ud10 = 0x300 + 10*0x280010
	want := bytes.Clone(pc)
	binary.LittleEndian.PutUint64(want[ud10+0x10+SteamIDOffset:], convertSteamID)
	sum := ComputeMD5(want[ud10+0x10 : ud10+0x60010])
	copy(want[ud10:], sum[:])
	if !bytes.Equal(back, want) {
		t.Error("PC -> PS4 -> PC changed the file")
	}
}

func TestConvertToRefuses(t *testing.T) {
	cases := []struct {
		name    string
		prepare func(*SaveFile)
		target  Platform
		steamID uint64
	}{
		{"unknown platform", func(*SaveFile) {}, "PS5", convertSteamID},
		{"same platform", func(*SaveFile) {}, PlatformPC, convertSteamID},
		{"PC without a Steam ID", func(s *SaveFile) { s.Platform = PlatformPS }, PlatformPC, 0},
		{"damaged PC source", func(s *SaveFile) { s.BadChecksums = []int{3} }, PlatformPS, 0},
		{"unreadable character", func(s *SaveFile) { s.ActiveSlots[2] = true }, PlatformPS, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			save := loadBytes(t, checksummedPCSave())
			tc.prepare(save)
			platform := save.Platform
			ud10 := bytes.Clone(save.UserData10.Data)
			if err := save.ConvertTo(tc.target, tc.steamID); err == nil {
				t.Fatal("expected an error")
			}
			if save.Platform != platform || !bytes.Equal(save.UserData10.Data, ud10) {
				t.Error("a refused conversion changed the save")
			}
		})
	}
}

// With real characters, only the Steam ID and the DLC entry flag may change.
func TestConvertToKeepsCharacters(t *testing.T) {
	source, err := LoadSave(ps4FixturePath(t))
	if err != nil {
		t.Fatal(err)
	}
	active := activeSlotIndices(source)
	var before [10][]byte
	for i := range source.Slots {
		before[i] = bytes.Clone(source.Slots[i].Data)
	}
	check := func(got *SaveFile, id uint64) {
		t.Helper()
		if len(got.UserData11) == 0 || got.ActiveSlots != source.ActiveSlots {
			t.Fatal("regulation or character list is missing")
		}
		for i := range before {
			want := bytes.Clone(before[i])
			if got.ActiveSlots[i] {
				off, err := slotSteamIDFieldOffset(&got.Slots[i])
				if err != nil {
					t.Fatal(err)
				}
				binary.LittleEndian.PutUint64(want[off:], id)
				want[DlcSectionOffset+DlcEntryFlagByte] = 0
			}
			if !bytes.Equal(got.Slots[i].Data, want) {
				t.Errorf("%s slot %d: other bytes changed", got.Platform, i)
			}
		}
	}

	if err := source.ConvertTo(PlatformPC, convertSteamID); err != nil {
		t.Fatal(err)
	}
	_, pc := writeAndReload(t, source, "ER0000.sl2")
	check(pc, convertSteamID)
	if err := pc.ConvertTo(PlatformPS, 0); err != nil {
		t.Fatal(err)
	}
	_, ps4 := writeAndReload(t, pc, "memory.dat")
	check(ps4, 0)
	if len(active) == 0 {
		t.Fatal("no active characters in the fixture")
	}
}
