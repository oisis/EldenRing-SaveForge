package application

import (
	"encoding/binary"
	"fmt"

	"github.com/oisis/EldenRing-SaveForge/backend/core"
)

// FavoriteSlotInfo describes a single Favorites slot in the Mirror.
type FavoriteSlotInfo struct {
	Index  int    `json:"index"`  // absolute slot index (0-14)
	Active bool   `json:"active"` // true if slot has FACE magic
	Safe   bool   `json:"safe"`   // true if not colliding with ProfileSummary
	Name   string `json:"name"`   // canonical preset name if matched, else session name, else empty
	Image  string `json:"image"`  // preset image filename if the entry exactly matches a known preset
}

// GetFavoritesStatus returns the state of all 15 Favorites slots.
func (a *App) GetFavoritesStatus() []FavoriteSlotInfo {
	result := make([]FavoriteSlotInfo, core.FavSlotCount)
	a.saveMu.RLock()
	defer a.saveMu.RUnlock()
	if a.save == nil {
		return result
	}
	// favMu.RLock pairs with the Lock taken by RemoveFavoritePreset /
	// WriteSelectedToFavorites so a reader cannot iterate favSlotNames or
	// UserData10.Data while a peer mutates them (the map iteration would
	// otherwise crash with concurrent-map-writes panic).
	a.favMu.RLock()
	defer a.favMu.RUnlock()

	ud := a.save.UserData10.Data

	for i := 0; i < core.FavSlotCount; i++ {
		off := core.FavBaseOffset + i*core.FavSlotSize
		active := off+core.FavOffAlignment <= len(ud) && string(ud[off+core.FavOffMagic:off+core.FavOffMagic+4]) == "FACE"
		info := FavoriteSlotInfo{
			Index:  i,
			Active: active,
			Safe:   true,
			Name:   a.favSlotNames[i],
		}
		// Exact match wins over the session name and survives a reload (empty
		// favSlotNames): read-only, so it cannot mutate UserData10. An active
		// but unmatched slot keeps its session name (empty after reload → the
		// frontend shows "In-game favorite").
		if active && off+core.FavSlotSize <= len(ud) {
			if p := matchMirrorAppearance(ud[off : off+core.FavSlotSize]); p != nil {
				info.Name = p.Name
				info.Image = p.Image
			}
		}
		result[i] = info
	}
	return result
}

// RemoveFavoritePreset clears a Favorites slot in UserData10.
func (a *App) RemoveFavoritePreset(slotIndex int) error {
	a.saveMu.RLock()
	defer a.saveMu.RUnlock()
	if a.save == nil {
		return fmt.Errorf("no save loaded")
	}
	if slotIndex < 0 || slotIndex >= core.FavSlotCount {
		return fmt.Errorf("invalid favorites slot index")
	}
	a.favMu.Lock()
	defer a.favMu.Unlock()

	ud := a.save.UserData10.Data
	off := core.FavBaseOffset + slotIndex*core.FavSlotSize
	if off+core.FavSlotSize > len(ud) {
		return fmt.Errorf("slot offset out of bounds")
	}

	// Empty slot removal is a no-op.
	if string(ud[off+core.FavOffMagic:off+core.FavOffMagic+4]) != "FACE" {
		return nil
	}

	// Diagnostics: plan the whole-slot zeroing from the pristine slot bytes against
	// an all-zero FavSlotSize buffer, then emit all before + all planned records
	// before the loop mutates UserData10. Reuses the Task 5D planWriteFavoriteSlot /
	// favorite*Records so the 14-field 304-byte partition is never duplicated; the
	// planner captures before/planned as strings immediately, so the shared before
	// slice is safe to keep aliasing ud through the zeroing below. RemoveFavoritePreset
	// has no target character, so character_index=-1 is the explicit "no character"
	// marker; the removed slot index lives in every field name.
	plans := planWriteFavoriteSlot(slotIndex, off, ud[off:off+core.FavSlotSize], make([]byte, core.FavSlotSize))
	a.journalCharacterChangeBefore(actionRemoveFavorite, -1, favoritePlannedRecords(plans))
	a.journalCharacterChangePlanned(actionRemoveFavorite, -1, favoritePlannedRecords(plans))

	// Zero out the entire slot
	for i := 0; i < core.FavSlotSize; i++ {
		ud[off+i] = 0
	}
	delete(a.favSlotNames, slotIndex)

	// Read the real UserData10 back and emit the finished phase for every planned
	// field — the whole slot is now zero, so every finished value is the planned zero.
	a.journalCharacterChangeFinished(actionRemoveFavorite, -1, characterChangeSuccess, characterStageCompleted, favoriteFinishedRecords(plans, a.save.UserData10.Data))
	return nil
}

// ApplyMirrorFavoriteToCharacter copies the appearance from a Mirror Favorites slot
// onto a character's FaceData blob, replicating the in-game "Apply" action.
//
// Algorithm (per spec/31):
//   - Model IDs (32 B), face shape (64 B), body proportions (7 B), and skin & cosmetics
//     (91 B) are copied verbatim from the preset slot to the character's FaceData blob.
//   - The unk0x6c block (64 B at FaceData offset 0x70) is preserved; the game does NOT
//     overwrite it on apply.
//   - slot.Player.Gender is set from preset body_type (Mirror stores body_type inverted
//     from the slot's Gender field: body_type=0 → Gender=1 male, body_type=1 → Gender=0 female).
//   - Trailing flags at FaceData offset 0x12D..0x12E are zeroed (game does this on apply).
//
// Equipment handles are NOT cleared. The game zeroes gender-specific equipment to avoid
// model mismatches; we leave gear intact and let the user decide.
func (a *App) ApplyMirrorFavoriteToCharacter(charIndex, mirrorSlotIndex int) error {
	a.saveMu.RLock()
	defer a.saveMu.RUnlock()
	if a.save == nil {
		return fmt.Errorf("no save loaded")
	}
	if charIndex < 0 || charIndex >= 10 {
		return fmt.Errorf("invalid character index")
	}
	if mirrorSlotIndex < 0 || mirrorSlotIndex >= core.FavSlotCount {
		return fmt.Errorf("invalid mirror slot index")
	}
	// Lock order saveMu → favMu → slotMu (per the App-level hierarchy).
	// favMu.RLock so a concurrent favorites mutator cannot tear the bytes
	// we are about to copy out of UserData10; slotMu.Lock because we
	// mutate slot.Data + slot.Player.Gender below.
	a.favMu.RLock()
	defer a.favMu.RUnlock()
	a.slotMu[charIndex].Lock()
	defer a.slotMu[charIndex].Unlock()

	ud := a.save.UserData10.Data
	mirrorOff := core.FavBaseOffset + mirrorSlotIndex*core.FavSlotSize
	if mirrorOff+core.FavSlotSize > len(ud) {
		return fmt.Errorf("mirror slot offset out of bounds")
	}
	if string(ud[mirrorOff+core.FavOffMagic:mirrorOff+core.FavOffMagic+4]) != "FACE" {
		return fmt.Errorf("mirror slot %d is empty", mirrorSlotIndex)
	}

	slot := &a.save.Slots[charIndex]
	fd := slot.FaceDataStart()
	if fd < 0 || fd+core.FaceDataBlobSize > len(slot.Data) {
		return fmt.Errorf("FaceData blob out of bounds: start=0x%X", fd)
	}

	// Diagnostics: plan the Appearance changes from the raw Mirror slot against the
	// pre-write character slot, emit all before then all planned records before the
	// undo snapshot, then read the real slot back for the finished phase below. Only
	// fields this writer actually changes are logged; voice_type is not (the writer
	// leaves it untouched, unlike direct preset Apply).
	mirror := ud[mirrorOff : mirrorOff+core.FavSlotSize]
	plans := planApplyMirrorFavorite(slot, fd, mirror)
	planned := appearancePlannedRecords(plans)
	a.journalCharacterChangeBefore(actionApplyMirrorFavorite, charIndex, planned)
	a.journalCharacterChangePlanned(actionApplyMirrorFavorite, charIndex, planned)

	a.pushUndoLocked(charIndex)

	// Model IDs (32 B): preset[0x24..0x44] → slot[fd+0x10..0x30]
	copy(slot.Data[fd+core.FDOffFaceModel:fd+core.FDOffFaceModel+32],
		ud[mirrorOff+core.FavOffModelIDs:mirrorOff+core.FavOffModelIDs+32])

	// FaceShape (64 B): preset[0x44..0x84] → slot[fd+0x30..0x70]
	copy(slot.Data[fd+core.FDOffFaceShape:fd+core.FDOffFaceShape+64],
		ud[mirrorOff+core.FavOffFaceShape:mirrorOff+core.FavOffFaceShape+64])

	// PRESERVE unk0x6c at slot[fd+0x70..0xB0] — game does NOT touch this.

	// Body proportions (7 B): preset[0xC4..0xCB] → slot[fd+0xB0..0xB7]
	copy(slot.Data[fd+core.FDOffHead:fd+core.FDOffHead+7],
		ud[mirrorOff+core.FavOffBody:mirrorOff+core.FavOffBody+7])

	// Skin & cosmetics (91 B): preset[0xCB..0x126] → slot[fd+0xB7..0x112]
	copy(slot.Data[fd+core.FDOffSkinR:fd+core.FDOffSkinR+91],
		ud[mirrorOff+core.FavOffSkin:mirrorOff+core.FavOffSkin+91])

	// Trailing flags: observed game behavior is to zero bytes 0x125 and 0x126 on apply
	// (byte 0x124 stays 0x01). Semantics unknown — see tmp/re-character/facedata_dump.txt.
	slot.Data[fd+0x125] = 0
	slot.Data[fd+0x126] = 0

	// Gender flip — Mirror body_type is INVERTED relative to slot.Gender.
	if ud[mirrorOff+core.FavOffBodyType] == 0 {
		slot.Player.Gender = 1 // male
	} else {
		slot.Player.Gender = 0 // female
	}
	// A later slot rebuild re-reads Player from slot.Data.
	slot.SyncPlayerToData()

	a.journalCharacterChangeFinished(actionApplyMirrorFavorite, charIndex, characterChangeSuccess, characterStageCompleted, appearanceFinishedRecords(plans, slot, fd))
	return nil
}

// WriteSelectedToFavorites writes selected presets to the next available safe Favorites slots.
// Returns the number of presets written.
func (a *App) WriteSelectedToFavorites(charIndex int, presetNames []string) (int, error) {
	a.saveMu.RLock()
	defer a.saveMu.RUnlock()
	if a.save == nil {
		return 0, fmt.Errorf("no save loaded")
	}
	if charIndex < 0 || charIndex >= 10 {
		return 0, fmt.Errorf("invalid character index")
	}
	if len(presetNames) == 0 {
		return 0, nil
	}
	// Lock order saveMu → favMu → slotMu. favMu.Lock because we mutate
	// UserData10 bytes AND favSlotNames; slotMu.Lock because we read
	// FaceData from the character slot.
	a.favMu.Lock()
	defer a.favMu.Unlock()
	a.slotMu[charIndex].Lock()
	defer a.slotMu[charIndex].Unlock()

	ud := a.save.UserData10.Data
	slot := &a.save.Slots[charIndex]

	// Pre-resolve every known preset through the shared appearance builder BEFORE
	// snapshotting or mutating. An unmapped Type B preset (or a mixed batch that
	// contains one) fails atomically here — nothing is written. Unknown names
	// resolve to nil and are skipped by the write loop, preserving prior behavior.
	resolved := make([]*resolvedAppearance, len(presetNames))
	for i, name := range presetNames {
		preset := findPresetByName(name)
		if preset == nil {
			continue
		}
		r, err := resolveAppearance(preset)
		if err != nil {
			return 0, err
		}
		resolved[i] = &r
	}

	// Find available slots
	var freeSlots []int
	for s := 0; s < core.FavSlotCount; s++ {
		off := core.FavBaseOffset + s*core.FavSlotSize
		if off+core.FavOffAlignment > len(ud) {
			continue
		}
		if string(ud[off+core.FavOffMagic:off+core.FavOffMagic+4]) != "FACE" {
			freeSlots = append(freeSlots, s)
		}
	}

	if len(presetNames) > len(freeSlots) {
		return 0, fmt.Errorf("not enough free slots: need %d, have %d", len(presetNames), len(freeSlots))
	}

	// Read unknown block from character slot
	var unkBlock [64]byte
	fd := slot.FaceDataStart()
	if fd >= 0 && fd+core.FaceDataBlobSize <= len(slot.Data) {
		copy(unkBlock[:], slot.Data[fd+core.FDOffUnknownBlock:fd+core.FDOffUnknownBlock+64])
	}

	// Build every target slot buffer up front through the shared writer/planner
	// helper. The exact bytes the loop copies are the same bytes the diagnostic
	// planner treats as the planned state, so a plan can never drift from the
	// write. Only actually-written presets (resolved[i] != nil) are planned, at
	// their real safeIdx, exactly as the write loop below.
	type favWrite struct {
		safeIdx int
		slotOff int
		buf     []byte
		name    string
	}
	var writes []favWrite
	var plans []favoriteFieldPlan
	for i, name := range presetNames {
		r := resolved[i]
		if r == nil {
			continue
		}
		safeIdx := freeSlots[i]
		slotOff := core.FavBaseOffset + safeIdx*core.FavSlotSize
		buf := buildFavoriteSlotBuffer(r, unkBlock)
		// The existing free-slot guard only checks FavOffAlignment, so a truncated
		// UserData10 can select a slot whose full 304 bytes are out of bounds. The
		// writer's copy(ud[slotOff:], buf) stays safely partial for that slot, but
		// the planner must not slice the full range — plan it only when the whole
		// FavSlotSize fits, so no field plans (and thus no finished closures) exist
		// for a truncated slot.
		if slotOff+core.FavSlotSize <= len(ud) {
			plans = append(plans, planWriteFavoriteSlot(safeIdx, slotOff, ud[slotOff:slotOff+core.FavSlotSize], buf)...)
		}
		writes = append(writes, favWrite{safeIdx: safeIdx, slotOff: slotOff, buf: buf, name: name})
	}

	// Emit all before then all planned records before the first mutation of
	// UserData10, so a diagnostics reader sees the pristine slot bytes.
	a.journalCharacterChangeBefore(actionWriteFavorites, charIndex, favoritePlannedRecords(plans))
	a.journalCharacterChangePlanned(actionWriteFavorites, charIndex, favoritePlannedRecords(plans))

	written := 0
	for _, w := range writes {
		copy(ud[w.slotOff:], w.buf)
		a.favSlotNames[w.safeIdx] = w.name
		written++
	}

	// Read the real UserData10 back and emit the finished phase for every planned
	// field. With no actually-written presets, plans is empty and nothing is
	// emitted (before/planned/finished all iterate an empty list).
	a.journalCharacterChangeFinished(actionWriteFavorites, charIndex, characterChangeSuccess, characterStageCompleted, favoriteFinishedRecords(plans, a.save.UserData10.Data))

	return written, nil
}

// buildFavoriteSlotBuffer builds the exact 304-byte (FavSlotSize) target buffer
// for one Favorites slot from a resolved appearance and the character's unknown
// block. It is the single source of truth for the slot bytes: WriteSelectedToFavorites
// copies this buffer verbatim and the diagnostic planner treats it as the planned
// state, so the two can never diverge. The byte layout is unchanged from the
// previous inline writer.
func buildFavoriteSlotBuffer(r *resolvedAppearance, unkBlock [64]byte) []byte {
	buf := make([]byte, core.FavSlotSize)

	// Slot header
	binary.LittleEndian.PutUint16(buf[0x00:], core.FavHeaderMagicU16)
	binary.LittleEndian.PutUint32(buf[0x04:], core.FavHeaderUnk)
	buf[core.FavOffBodyFlag] = 1
	if r.BodyType == 1 {
		buf[core.FavOffBodyType] = 0 // male in Favorites
	} else {
		buf[core.FavOffBodyType] = 1 // female in Favorites
	}

	// FACE block header
	copy(buf[core.FavOffMagic:], []byte("FACE"))
	binary.LittleEndian.PutUint32(buf[core.FavOffAlignment:], 4)
	binary.LittleEndian.PutUint32(buf[core.FavOffInnerSize:], 0x120)

	// Eight resolved model IDs — shared with direct Apply so Add and Apply
	// can never diverge. Type A = UI-1 + hair lookup, Type B = verified
	// female mapping (incl. DecalModel).
	for m, id := range r.Models {
		binary.LittleEndian.PutUint32(buf[core.FavOffModelIDs+m*4:], uint32(id))
	}

	copy(buf[core.FavOffFaceShape:], r.FaceShape[:])
	copy(buf[core.FavOffUnkBlock:], unkBlock[:])
	copy(buf[core.FavOffBody:], r.Body[:])
	copy(buf[core.FavOffSkin:], r.Skin[:])

	return buf
}
