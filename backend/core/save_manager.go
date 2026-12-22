package core

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"runtime"
)

// ps4HeaderTemplate is the canonical 0x70-byte PS4 save header.
// Identical across all saves (verified against two different PS4 saves).
var ps4HeaderTemplate = [0x70]byte{
	0xCB, 0x01, 0x9C, 0x2C, 0x00, 0x00, 0x00, 0x00, 0x7F, 0x7F, 0x7F, 0x7F, 0x00, 0x00, 0x00, 0x00,
	0x07, 0x00, 0x00, 0x00, 0x7F, 0x7F, 0x7F, 0x7F, 0x08, 0x00, 0x00, 0x00, 0x7F, 0x7F, 0x7F, 0x7F,
	0x09, 0x00, 0x00, 0x00, 0x7F, 0x7F, 0x7F, 0x7F, 0x0A, 0x00, 0x00, 0x00, 0x7F, 0x7F, 0x7F, 0x7F,
	0x0B, 0x00, 0x00, 0x00, 0x7F, 0x7F, 0x7F, 0x7F, 0x0C, 0x00, 0x00, 0x00, 0x7F, 0x7F, 0x7F, 0x7F,
	0x0D, 0x00, 0x00, 0x00, 0x7F, 0x7F, 0x7F, 0x7F, 0x0E, 0x00, 0x00, 0x00, 0x7F, 0x7F, 0x7F, 0x7F,
	0x0F, 0x00, 0x00, 0x00, 0x7F, 0x7F, 0x7F, 0x7F, 0x10, 0x00, 0x00, 0x00, 0x7F, 0x7F, 0x7F, 0x7F,
	0x11, 0x00, 0x00, 0x00, 0x7F, 0x7F, 0x7F, 0x7F, 0x12, 0x00, 0x00, 0x00, 0x7F, 0x7F, 0x7F, 0x7F,
}

// buildPCBND4Header constructs the canonical 0x300-byte BND4 container header for PC saves.
// The only variable field is UserData11 (regulation) size; all slot and UserData10 offsets
// are fixed because each slot is always 0x280000 bytes and UserData10 is always 0x60000 bytes.
func buildPCBND4Header(userData11Len int) []byte {
	le := binary.LittleEndian
	h := make([]byte, 0x300)

	// BND4 outer header (0x00–0x3F)
	copy(h[0x00:], []byte("BND4"))
	le.PutUint32(h[0x08:], 0x00010000)
	le.PutUint32(h[0x0C:], 12) // 12 entries
	le.PutUint64(h[0x10:], 0x40)
	copy(h[0x18:], []byte("00000001"))
	le.PutUint64(h[0x20:], 0x20) // entry size
	le.PutUint64(h[0x28:], 0x300)
	le.PutUint64(h[0x30:], 0x2001)

	// Entry table (12 × 0x20 bytes starting at 0x40).
	// Slot entries: [0x10 MD5 + 0x280000 data] each.
	// UserData10:   [0x10 MD5 + 0x60000 data].
	// UserData11:   [0x10 MD5 + regulation], variable size.
	const slotBlock = uint32(0x280010) // 0x10 MD5 + 0x280000 data
	const ud10Block = uint32(0x60010)  // 0x10 MD5 + 0x60000 data
	const nameStride = uint32(0x1A)    // 12 chars UTF-16LE + 2-byte null = 26 bytes

	for i := 0; i < 12; i++ {
		off := 0x40 + i*0x20
		var size, dataOff, nameOff uint32

		switch {
		case i < 10:
			size = slotBlock
			dataOff = 0x300 + uint32(i)*slotBlock
			nameOff = 0x1C0 + uint32(i)*nameStride
		case i == 10:
			size = ud10Block
			dataOff = 0x300 + 10*slotBlock
			nameOff = 0x1C0 + 10*nameStride
		default: // i == 11: UserData11 (regulation)
			size = uint32(userData11Len)
			dataOff = 0x300 + 10*slotBlock + ud10Block
			nameOff = 0x1C0 + 11*nameStride
		}

		le.PutUint32(h[off+0x00:], 0x50)
		le.PutUint32(h[off+0x04:], 0xFFFFFFFF)
		le.PutUint32(h[off+0x08:], size)
		le.PutUint32(h[off+0x10:], dataOff)
		le.PutUint32(h[off+0x14:], nameOff)
	}

	// Name table: "USER_DATAxxx\0" in UTF-16LE starting at 0x1C0.
	for i := 0; i < 12; i++ {
		nameOff := 0x1C0 + i*int(nameStride)
		name := fmt.Sprintf("USER_DATA%03d", i)
		for j := 0; j < len(name); j++ {
			h[nameOff+j*2] = name[j] // high byte stays 0 (ASCII-safe)
		}
	}

	return h
}

type Platform string

const (
	PlatformPC Platform = "PC"
	PlatformPS Platform = "PS4"
)

type SaveFile struct {
	Platform         Platform
	Encrypted        bool
	IV               []byte
	Header           []byte
	Slots            [10]SaveSlot
	SteamID          uint64
	UserData10       CSMenuSystemSaveLoad
	ActiveSlots      [10]bool
	ProfileSummaries [10]ProfileSummary
	UserData11       []byte

	// BadChecksums lists the PC blocks whose stored MD5 did not match their data
	// when the file was loaded: 0-9 character slots, 10 UserData10, 11 UserData11.
	// The game rejects the whole save on any mismatch. SaveFile writes fresh
	// checksums, which would hide such damage.
	BadChecksums []int
}

// BadChecksums numbers of the blocks that belong to no single character.
const (
	UserData10Block = 10
	UserData11Block = 11
)

// MinSaveFileSize is the minimum valid save file size: 10 slots × 0x280000 + UserData10 (0x60000).
const MinSaveFileSize = 10*SlotSize + 0x60000

func LoadSave(path string) (*SaveFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}
	if len(data) < MinSaveFileSize {
		return nil, fmt.Errorf("file too small (%d bytes, minimum %d) — not a valid save", len(data), MinSaveFileSize)
	}

	save := &SaveFile{}

	// Strict, unambiguous container detection only. We accept a native PC
	// container (raw BND4) or a native PS4 container (raw PS4 magic) and
	// nothing else. Encrypted/unknown containers are NOT decrypted-and-guessed:
	// treating AES→BND4 as PC would let a PS-origin file be opened and later
	// written back in the wrong platform format. Reject instead — no platform
	// is ever guessed on load.
	switch ClassifyContainer(data) {
	case PlatformPC:
		save.Platform = PlatformPC
		save.Encrypted = false
		if err := checkPCNotTruncated(data); err != nil {
			return nil, err
		}
		save.BadChecksums = badPCChecksums(data)
		return loadPCSequential(NewReader(data), save)
	case PlatformPS:
		save.Platform = PlatformPS
		return loadPSSequential(NewReader(data), save)
	default:
		return nil, ErrUnsupportedContainer
	}
}

// checkPCNotTruncated rejects a PC container that ends before an entry listed
// in its own BND4 table, which would otherwise load with a cut-off regulation.
func checkPCNotTruncated(data []byte) error {
	const entriesOff, entrySize, maxEntries = 0x40, 0x20, 12
	count := min(int(binary.LittleEndian.Uint32(data[0x0C:])), maxEntries)
	for i := range count {
		entry := data[entriesOff+i*entrySize:]
		end := uint64(binary.LittleEndian.Uint32(entry[0x08:])) + uint64(binary.LittleEndian.Uint32(entry[0x10:]))
		if end > uint64(len(data)) {
			return fmt.Errorf("truncated save file: %d bytes, but its header describes %d — restore it from a backup", len(data), end)
		}
	}
	return nil
}

// badPCChecksums compares each block with the MD5 stored in front of it.
func badPCChecksums(data []byte) []int {
	var bad []int
	off := 0x300
	for block := 0; block <= UserData11Block; block++ {
		size := SlotSize
		switch block {
		case UserData10Block:
			size = 0x60000
		case UserData11Block:
			size = max(len(data)-off-0x10, 0) // the rest of the file
		}
		if off+0x10+size > len(data) {
			break // the loader reports the missing data
		}
		sum := ComputeMD5(data[off+0x10 : off+0x10+size])
		if !bytes.Equal(sum[:], data[off:off+0x10]) {
			bad = append(bad, block)
		}
		off += 0x10 + size
	}
	return bad
}

// UnsupportedContainerCode is a stable, machine-matchable discriminator prefixed
// to ErrUnsupportedContainer's message so the frontend can reliably detect this
// specific failure (and show a dedicated modal) without matching prose.
const UnsupportedContainerCode = "ERR_UNSUPPORTED_CONTAINER"

// ErrUnsupportedContainer is returned by LoadSave when the input container is
// not an unambiguous native save (raw BND4 for PC, raw PS4 magic for PS4).
// User-facing so the frontend can explain why the file was not opened.
var ErrUnsupportedContainer = fmt.Errorf("%s: this file's save format could not be identified safely (not a native PC or PS4 save). It will not be opened, to avoid writing it back in the wrong platform format. It cannot be converted either", UnsupportedContainerCode)

// ClassifyContainer returns the platform of an unambiguous native save
// container, or "" when the container is ambiguous/unsupported. Detection is
// purely by leading container magic — never by decryption, and never by
// filename. An AES-encrypted PC save (no raw BND4 prefix) is intentionally
// classified as unsupported.
func ClassifyContainer(data []byte) Platform {
	if bytes.HasPrefix(data, []byte("BND4")) {
		return PlatformPC
	}
	if bytes.HasPrefix(data, ps4HeaderTemplate[:4]) {
		return PlatformPS
	}
	return ""
}

func loadPCSequential(r *Reader, save *SaveFile) (*SaveFile, error) {
	var err error
	save.Header, err = r.ReadBytes(0x300)
	if err != nil {
		return nil, fmt.Errorf("failed to read PC header: %w", err)
	}

	for i := 0; i < 10; i++ {
		slotStart := r.Pos()
		if _, err := r.ReadBytes(0x10); err != nil {
			return nil, fmt.Errorf("failed to read MD5 for slot %d: %w", i, err)
		}
		if err := save.Slots[i].Read(r, "PC"); err != nil {
			fmt.Printf("Warning: failed to parse slot %d: %v\n", i, err)
		}
		r.Seek(int64(slotStart+0x10+0x280000), 0)
	}

	// UserData10
	udStart := r.Pos()
	if _, err := r.ReadBytes(0x10); err != nil {
		return nil, fmt.Errorf("failed to read UserData10 MD5: %w", err)
	}
	save.UserData10.Data, err = r.ReadBytes(0x60000)
	if err != nil {
		return nil, fmt.Errorf("failed to read UserData10: %w", err)
	}

	udReader := NewReader(save.UserData10.Data)

	// SteamID is at SteamIDOffset within UserData10 data on PC; bytes [0x00:0x04)
	// are metadata/version, not part of the ID.
	udReader.Seek(SteamIDOffset, 0)
	save.SteamID, err = udReader.ReadU64()
	if err != nil {
		return nil, fmt.Errorf("failed to read SteamID: %w", err)
	}

	// Active Slots @ 0x1954 (10 × u8); ProfileSummary[i] @ 0x195E + i*0x24C.
	// Verified Apr 2026 from real saves (tmp/re-character/ + tmp/save/oisisk_ps4.txt).
	// Layout is identical across PC and PS4. See spec/23-user-data-10.md.
	udReader.Seek(0x1954, 0)
	for i := 0; i < 10; i++ {
		b, err := udReader.ReadU8()
		if err != nil {
			return nil, fmt.Errorf("failed to read ActiveSlot %d: %w", i, err)
		}
		save.ActiveSlots[i] = b == 1
	}
	for i := 0; i < 10; i++ {
		save.ProfileSummaries[i].Read(udReader)
	}

	r.Seek(int64(udStart+0x10+0x60000), 0)
	remaining := r.Len() - r.Pos()
	if remaining > 0 {
		save.UserData11, err = r.ReadBytes(int(remaining))
		if err != nil {
			return nil, fmt.Errorf("failed to read UserData11: %w", err)
		}
	}

	return save, nil
}

func loadPSSequential(r *Reader, save *SaveFile) (*SaveFile, error) {
	var err error
	save.Header, err = r.ReadBytes(0x70)
	if err != nil {
		return nil, fmt.Errorf("failed to read PS4 header: %w", err)
	}

	for i := 0; i < 10; i++ {
		slotStart := r.Pos()
		if err := save.Slots[i].Read(r, "PS4"); err != nil {
			fmt.Printf("Warning: failed to parse slot %d: %v\n", i, err)
		}
		r.Seek(int64(slotStart+0x280000), 0)
	}

	save.UserData10.Data, err = r.ReadBytes(0x60000)
	if err != nil {
		return nil, fmt.Errorf("failed to read PS4 UserData10: %w", err)
	}
	udReader := NewReader(save.UserData10.Data)

	// PS4 UserData10 layout is identical to PC (verified Apr 2026, oisisk_ps4.txt):
	// Active Slots @ 0x1954, ProfileSummary[i] @ 0x195E + i*0x24C. See spec/23-user-data-10.md.
	udReader.Seek(0x1954, 0)
	for i := 0; i < 10; i++ {
		b, err := udReader.ReadU8()
		if err != nil {
			return nil, fmt.Errorf("failed to read PS4 ActiveSlot %d: %w", i, err)
		}
		save.ActiveSlots[i] = b == 1
	}
	for i := 0; i < 10; i++ {
		save.ProfileSummaries[i].Read(udReader)
	}

	remaining := r.Len() - r.Pos()
	if remaining > 0 {
		save.UserData11, err = r.ReadBytes(int(remaining))
		if err != nil {
			return nil, fmt.Errorf("failed to read PS4 UserData11: %w", err)
		}
	}

	return save, nil
}

// flushMetadata writes in-memory SteamID, ActiveSlots, and ProfileSummaries
// back to UserData10.Data before serialization.
//
// PC and PS4 share the same UserData10 layout — only the SteamID at SteamIDOffset
// and the PC-only MD5 checksum differ. ActiveSlots @ 0x1954, ProfileSummary[i] @
// 0x195E + i*0x24C. Verified Apr 2026 from real saves; see spec/23-user-data-10.md.
func (s *SaveFile) flushMetadata() {
	if s.Platform == PlatformPC {
		binary.LittleEndian.PutUint64(s.UserData10.Data[SteamIDOffset:SteamIDOffset+8], s.SteamID)
	}
	for i := 0; i < 10; i++ {
		if s.ActiveSlots[i] {
			s.UserData10.Data[ActiveSlotsOffset+i] = 1
		} else {
			s.UserData10.Data[ActiveSlotsOffset+i] = 0
		}
	}
	for i := 0; i < 10; i++ {
		s.ProfileSummaries[i].Serialize(s.UserData10.Data, ProfileSummaryOffset+i*ProfileSummaryStride)
	}
}

// slotSteamIDFieldOffset resolves the absolute byte offset of a slot's own
// SteamID by walking the dynamic post-regions parser chain. The SteamID is a
// u64 inside TrailingFixedBlock, positioned after Weather+Time+BaseVersion.
//
// The offset is genuinely per-slot: it differs between slots of the same save
// and between saves (verified on real fixtures: 0x219A1D, 0x21A392, 0x2166D2,
// … in one file). It is therefore never a fixed file offset, never SlotSize-8
// (that address lands inside PlayerGameDataHash), and never found by scanning
// for the raw id bytes — only through the parser chain that also drives
// RebuildSlot.
func slotSteamIDFieldOffset(slot *SaveSlot) (int, error) {
	if slot.Version == 0 || slot.UnlockedRegionsOffset == 0 {
		return 0, fmt.Errorf("slot is empty or unparseable")
	}
	p, err := readPostRegionSections(slot)
	if err != nil {
		return 0, fmt.Errorf("locate slot SteamID: %w", err)
	}
	off := p.TrailingStart + WorldAreaWeatherSize + WorldAreaTimeSize + BaseVersionSize
	// Fail closed: the field must sit fully before PlayerGameDataHash (last
	// HashSize bytes). HashOffset == SlotSize - HashSize.
	if off < 0 || off+8 > HashOffset {
		return 0, fmt.Errorf("slot SteamID offset 0x%X would overlap PlayerGameDataHash", off)
	}
	return off, nil
}

// syncActiveSlotSteamIDs propagates s.SteamID into every active slot's own
// SteamID field. PC target only: PS4 saves carry no Steam identity, so a PC-only
// value is never written into a PS4 slot. ConvertTo clears it for PC→PS4.
func (s *SaveFile) syncActiveSlotSteamIDs() error {
	if s.Platform != PlatformPC {
		return nil
	}
	return s.writeActiveSlotSteamIDs(s.SteamID)
}

// writeActiveSlotSteamIDs stores id in every active slot.
//
// Fail-closed and atomic in memory: it resolves and range-checks every active
// slot's offset first, and only writes once all offsets are known-good. A
// parser failure on any active slot aborts before a single byte changes, so the
// in-memory save is never left partially synced.
func (s *SaveFile) writeActiveSlotSteamIDs(id uint64) error {
	type target struct {
		slot int
		off  int
	}
	targets := make([]target, 0, 10)
	for i := 0; i < 10; i++ {
		if !s.ActiveSlots[i] {
			continue
		}
		off, err := slotSteamIDFieldOffset(&s.Slots[i])
		if err != nil {
			return fmt.Errorf("slot %d: %w", i, err)
		}
		targets = append(targets, target{i, off})
	}
	for _, t := range targets {
		binary.LittleEndian.PutUint64(s.Slots[t.slot].Data[t.off:t.off+8], id)
		s.Slots[t.slot].SteamID = id
	}
	return nil
}

// ValidateSteamIDConsistency reports whether the global UserData10 SteamID
// agrees with every active slot's own SteamID. It is read-only and does not
// mutate the save.
//
// PC saves only: on PS4 there is no Steam identity (global and slot ids are 0),
// so this returns nil immediately to avoid false positives. On PC it detects
// the issue-#10 failure mode — a save where only the global id was changed and
// the per-slot copies were left stale (a partially synced save the game rejects
// as corrupt) — as well as an unreadable slot SteamID offset.
func (s *SaveFile) ValidateSteamIDConsistency() error {
	if s.Platform != PlatformPC {
		return nil
	}
	for i := 0; i < 10; i++ {
		if !s.ActiveSlots[i] {
			continue
		}
		off, err := slotSteamIDFieldOffset(&s.Slots[i])
		if err != nil {
			return fmt.Errorf("slot %d: unreadable SteamID offset: %w", i, err)
		}
		slotID := binary.LittleEndian.Uint64(s.Slots[i].Data[off : off+8])
		if slotID != s.SteamID {
			return fmt.Errorf("slot %d SteamID (%d) does not match global SteamID (%d): save is partially synced",
				i, slotID, s.SteamID)
		}
	}
	return nil
}

// userData11For returns the regulation block as the target platform stores it:
// PC puts an MD5 of the block in front, PS4 starts with the block itself.
func userData11For(ud11 []byte, platform Platform) []byte {
	block := ud11
	if ud11RegulationOffset(ud11) == ud11MD5Size+ud11UnkSize {
		block = ud11[ud11MD5Size:]
	}
	if len(block) < 2 || block[0] != 0x20 || block[1] != 0x47 {
		return ud11 // not a regulation block: keep it as it is
	}
	if platform != PlatformPC {
		return block
	}
	sum := ComputeMD5(block)
	return append(sum[:], block...)
}

func (s *SaveFile) SaveFile(path string) error {
	// Write-ahead validation: check all active slots before writing anything.
	for i := 0; i < 10; i++ {
		if !s.ActiveSlots[i] {
			continue
		}
		if err := ValidateSlotIntegrity(&s.Slots[i]); err != nil {
			return fmt.Errorf("slot %d integrity check failed: %w", i, err)
		}
	}

	// Propagate the SteamID into every active slot (PC only). Fail-closed: a
	// parser failure aborts the whole write before any file bytes are produced,
	// and syncActiveSlotSteamIDs itself never leaves the in-memory save partially
	// synced. Global UserData10 and per-slot copies must agree or the game
	// rejects the save as corrupt (issue #10).
	//
	// This runs BEFORE flushMetadata: syncActiveSlotSteamIDs reads s.SteamID (not
	// UserData10 bytes), so it can preflight and mutate slots first. If it fails,
	// UserData10 must still be pristine — flushMetadata has not yet re-serialized
	// the new SteamID/metadata into it, so a failed SaveFile leaves no partial
	// in-memory mutation.
	if err := s.syncActiveSlotSteamIDs(); err != nil {
		return fmt.Errorf("slot SteamID sync failed: %w", err)
	}

	s.flushMetadata()

	ud11 := userData11For(s.UserData11, s.Platform)

	// Resolve the header for the target platform, handling cross-platform conversions.
	header := s.Header
	crossPlatform := false
	if s.Platform == PlatformPC {
		if len(header) < 4 || !bytes.HasPrefix(header, []byte("BND4")) {
			// PS4→PC conversion: original header is 0x70 PS4 bytes, rebuild BND4.
			header = buildPCBND4Header(len(ud11))
			crossPlatform = true
		}
	} else {
		if len(header) != 0x70 || bytes.HasPrefix(header, []byte("BND4")) {
			// PC→PS4 conversion: replace BND4 header with canonical PS4 header.
			header = ps4HeaderTemplate[:]
			crossPlatform = true
		}
	}

	// Sanitize DLC entry flag on cross-platform conversion.
	// DLC byte[1] (Shadow of the Erdtree entry flag): non-zero means the character has
	// entered the DLC area. If the target platform/account doesn't own the DLC, this
	// causes infinite loading. Zero it on conversion as a safety measure.
	if crossPlatform {
		for i := 0; i < 10; i++ {
			if !s.ActiveSlots[i] {
				continue
			}
			dlcOff := DlcSectionOffset + DlcEntryFlagByte
			if dlcOff < len(s.Slots[i].Data) {
				s.Slots[i].Data[dlcOff] = 0
			}
		}
	}

	var buf bytes.Buffer
	w := NewWriter(&buf)

	if s.Platform == PlatformPC {
		w.WriteBytes(header)
		for i := 0; i < 10; i++ {
			slotData := s.Slots[i].Write("PC")
			checksum := ComputeMD5(slotData)
			w.WriteBytes(checksum[:])
			w.WriteBytes(slotData)
		}

		udData := s.UserData10.Data
		checksum := ComputeMD5(udData)
		w.WriteBytes(checksum[:])
		w.WriteBytes(udData)

		w.WriteBytes(ud11)
	} else {
		w.WriteBytes(header)
		for i := 0; i < 10; i++ {
			w.WriteBytes(s.Slots[i].Write("PS4"))
		}
		w.WriteBytes(s.UserData10.Data)
		w.WriteBytes(ud11)
	}

	finalData := buf.Bytes()
	if s.Encrypted && s.Platform == PlatformPC {
		var err error
		finalData, err = EncryptSave(finalData, s.IV)
		if err != nil {
			return fmt.Errorf("failed to encrypt save: %w", err)
		}
	}

	// Atomic write: write to a temp file first, then rename into place.
	// On failure, preserve .tmp — it contains the user's data.
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, finalData, 0644); err != nil {
		return fmt.Errorf("failed to write save data: %w", err)
	}

	// Windows: os.Rename cannot overwrite an existing file — remove target first.
	if runtime.GOOS == "windows" {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("cannot remove old file for atomic write: %w (new data preserved in %s)", err, tmpPath)
		}
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("rename failed: %w (new data preserved in %s)", err, tmpPath)
	}
	s.BadChecksums = nil
	return nil
}
