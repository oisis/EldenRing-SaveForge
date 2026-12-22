package core

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// ConvertTo prepares a loaded save for being written as the other platform.
// SaveFile then writes the target header, checksums and regulation block.
//
// Besides those, native PC and PS4 files differ only in the Steam ID: a PC save
// holds it in UserData10 and in every character, a PS4 save holds zeros. steamID
// is used only for a PC target.
func (s *SaveFile) ConvertTo(target Platform, steamID uint64) error {
	if target != PlatformPC && target != PlatformPS {
		return fmt.Errorf("unknown target platform: %s", target)
	}
	if s.Platform == target {
		return fmt.Errorf("the save is already a %s save", target)
	}
	if target == PlatformPC {
		if steamID == 0 {
			return errors.New("a PC save needs a Steam ID")
		}
	} else {
		// PS4 files have no checksums, so damage would become invisible.
		if len(s.BadChecksums) > 0 {
			return errors.New("the save has wrong checksums, so its data may be damaged; open it in the editor to see which parts")
		}
		if err := s.writeActiveSlotSteamIDs(0); err != nil {
			return fmt.Errorf("clear Steam ID: %w", err)
		}
		binary.LittleEndian.PutUint64(s.UserData10.Data[SteamIDOffset:], 0)
		steamID = 0
	}
	s.Platform = target
	s.SteamID = steamID
	s.Encrypted = false // the game stores both formats unencrypted
	s.IV = nil
	return nil
}
