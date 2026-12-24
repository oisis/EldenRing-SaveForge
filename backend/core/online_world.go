package core

import (
	"encoding/binary"
	"fmt"
	"slices"
)

// The online world settings and the own character colour live in the regulation
// embedded in UserData11. PS4 saves get them as small compressed blocks, and only
// the requested setting changes.

const (
	coolTimeParamName = "CoolTimeParam.param"
	coolTimeParamType = "COOL_TIME_PARAM_ST"
	coolTimeRowSize   = 32

	// Rows 101-110 hold the invasion breaks. The rows from 201 on belong to
	// other player types.
	firstInvasionCoolTimeID = 101
	lastInvasionCoolTimeID  = 110

	playRegionParamName = "PlayRegionParam.param"
	playRegionParamType = "PLAY_REGION_PARAM_ST"
	playRegionRowSize   = 272

	// One byte of a region enables what other players leave in it, one bit each.
	playRegionOnlineByte = 0x44
	bloodstainBit        = 1 << 0
	messageBit           = 1 << 1
	ghostBit             = 1 << 2

	roleParamName = "RoleParam.param"
	roleParamType = "ROLE_PARAM_ST"
	roleRowSize   = 128
	// Row 0 is the player's own character. The field holds a PhantomParam row ID.
	ownRoleRowID      = 0
	ownColourRowOff   = 0x04
	noPhantomParamRow = -1

	ownRole = "own"
)

// These regions ship with all three bits clear. Once everything is hidden, the
// bits no longer tell them apart from the others, so they are listed here and
// never switched on.
var silentPlayRegionIDs = []int32{0, 4500000, 4501000, 4502000}

// ownColour is a palette entry and the PhantomParam row it stands for.
type ownColour struct {
	SummonColour
	rowID int32
}

// The own character only points at an existing PhantomParam row, so Edge is a
// swatch for display and Front stays zero. Neither is written to the save.
var ownColours = []ownColour{
	{SummonColour{ID: "none", Label: "No glow (default)", Edge: [3]int{214, 216, 222}}, noPhantomParamRow},
	{SummonColour{ID: "gold", Label: "Gold", Edge: [3]int{225, 200, 140}}, 29},
	{SummonColour{ID: "violet", Label: "Violet", Edge: [3]int{70, 45, 215}}, 32},
	{SummonColour{ID: "blue", Label: "Blue", Edge: [3]int{55, 115, 255}}, 47},
	{SummonColour{ID: "turquoise", Label: "Turquoise", Edge: [3]int{40, 180, 200}}, 50},
	{SummonColour{ID: "red", Label: "Red outline", Edge: [3]int{255, 110, 110}}, 202},
	{SummonColour{ID: "orange", Label: "Orange outline", Edge: [3]int{255, 120, 30}}, 805},
	{SummonColour{ID: "golden-ghost", Label: "Golden ghost", Edge: [3]int{235, 235, 120}}, 820},
}

// ReadOnlineWorld returns every online world switch as stored in UserData11. It
// never mutates its input.
func ReadOnlineWorld(ud11 []byte) ([]QualityOfLifeSwitch, error) {
	reg, settings, err := openOnlineWorld(ud11)
	if err != nil {
		return nil, err
	}

	result := make([]QualityOfLifeSwitch, len(settings))
	for i, s := range settings {
		result[i] = QualityOfLifeSwitch{s.id, s.label, s.description, reg.switchState(s)}
	}
	return result, nil
}

// PatchOnlineWorld returns a new UserData11 with the requested switches. It
// applies all of them or none and never mutates its input. Any change to the
// bytes of a DFLT-compressed regulation is refused.
func PatchOnlineWorld(ud11 []byte, switches map[string]bool) ([]byte, error) {
	// The IDs do not depend on the save, so they are checked before it is opened.
	if err := checkSwitchIDs(onlineWorldSettings(nil), switches, "online world"); err != nil {
		return nil, err
	}
	reg, settings, err := openOnlineWorld(ud11)
	if err != nil {
		return nil, err
	}

	changed := false
	for _, w := range switchWrites(settings, switches) {
		if reg.value(w.paramField) != w.value {
			reg.put(w.paramField, w.value)
			changed = true
		}
	}
	if !changed {
		return slices.Clone(ud11), nil
	}
	return sealSmallBlocks(ud11, reg.openedRegulation, "online world settings")
}

// --- internal ---

// onlineWorldSettings lists the switches. regions are the rows the hide switches
// cover.
func onlineWorldSettings(regions []paramRow) []switchSetting {
	return []switchSetting{
		{"breaks", "Shorter breaks between invasions",
			"The next invader can come after about 1 minute instead of up to 15 minutes. " +
				"With one or two co-op partners the break is 30 seconds.",
			invasionBreakFields()},
		{"messages", "Hide messages",
			"No messages from other players on the ground. You also cannot leave your own.",
			hideFields(regions, messageBit)},
		{"bloodstains", "Hide bloodstains",
			"No bloodstains of other players. Your own lost runes stay visible.",
			hideFields(regions, bloodstainBit)},
		{"ghosts", "Hide ghosts", "No white ghosts of other players running around.",
			hideFields(regions, ghostBit)},
	}
}

func invasionBreakRows() []paramRow {
	var rows []paramRow
	for id := int32(firstInvasionCoolTimeID); id <= lastInvasionCoolTimeID; id++ {
		rows = append(rows, paramRow{coolTimeParamName, coolTimeParamType, coolTimeRowSize, id})
	}
	return rows
}

// invasionBreakFields are the break lengths in seconds with 0 to 3 co-op
// partners.
func invasionBreakFields() []switchField {
	var fields []switchField
	for _, row := range invasionBreakRows() {
		fields = append(fields,
			switchField{f32Field(row, 0x00), 900, 60},
			switchField{f32Field(row, 0x08), 600, 30},
			switchField{f32Field(row, 0x10), 300, 30},
			switchField{f32Field(row, 0x18), 0, 0})
	}
	return fields
}

// hideFields clears one enable bit of every region.
func hideFields(regions []paramRow, bit byte) []switchField {
	fields := make([]switchField, len(regions))
	for i, row := range regions {
		fields[i] = switchField{paramField{row: row, offset: playRegionOnlineByte, bit: bit}, 1, 0}
	}
	return fields
}

// openOnlineWorld unpacks UserData11 and locates every edited row, so that one
// unexpected table refuses the whole feature.
func openOnlineWorld(ud11 []byte) (*paramRows, []switchSetting, error) {
	opened, err := openRegulation(ud11)
	if err != nil {
		return nil, nil, err
	}

	reg := newParamRows(opened)
	for _, row := range invasionBreakRows() {
		if err := reg.locate(row); err != nil {
			return nil, nil, err
		}
	}
	regions, err := locatePlayRegions(&reg)
	if err != nil {
		return nil, nil, err
	}
	return &reg, onlineWorldSettings(regions), nil
}

// locatePlayRegions locates every region the hide switches cover. The table has
// hundreds of rows, so it is parsed once instead of once per row.
func locatePlayRegions(reg *paramRows) ([]paramRow, error) {
	anchor := paramRow{playRegionParamName, playRegionParamType, playRegionRowSize, silentPlayRegionIDs[0]}
	if err := reg.locate(anchor); err != nil {
		return nil, err
	}
	table, err := parseParamTable(reg.bnd4, anchor.file, anchor.paramType, anchor.rowSize)
	if err != nil {
		return nil, fmt.Errorf("find play regions: %w", err)
	}

	// The rows are stored back to back, so the anchor gives every other offset.
	firstRowOff := reg.rowOff[anchor] - slices.Index(table.order, anchor.id)*anchor.rowSize
	var regions []paramRow
	for i, id := range table.order {
		if slices.Contains(silentPlayRegionIDs, id) {
			continue
		}
		row := paramRow{anchor.file, anchor.paramType, anchor.rowSize, id}
		reg.rowOff[row] = firstRowOff + i*anchor.rowSize
		regions = append(regions, row)
	}
	// Without a region, every hide switch would read as on.
	if len(regions) == 0 {
		return nil, fmt.Errorf("unsupported regulation: %s has no region to change", anchor.file)
	}
	return regions, nil
}

// sealSmallBlocks puts the edited BND4 copy of a regulation back into
// UserData11. feature names the setting in a refusal.
func sealSmallBlocks(ud11 []byte, reg *openedRegulation, feature string) ([]byte, error) {
	// A DFLT change needs a full recompression, and it is not proven that the
	// console accepts that.
	if reg.dcxFormat == dcxFormatDFLT {
		return nil, fmt.Errorf("this older regulation compression (%s) is not supported for the %s", dcxFormatDFLT, feature)
	}
	// The small blocks save room in PS4 saves. PC saves are recompressed whole.
	if ud11RegulationOffset(ud11) != ud11UnkSize {
		return repackRegulation(ud11, reg.blob, reg.bnd4, reg.iv, reg.dcxFormat, 0, 0)
	}
	return repackRegulationSmall(ud11, reg.blob, reg.bnd4, reg.iv, reg.dcxFormat)
}

func ownColourPalette() []SummonColour {
	palette := make([]SummonColour, len(ownColours))
	for i, c := range ownColours {
		palette[i] = c.SummonColour
	}
	return palette
}

func readOwnColour(ud11 []byte) (string, error) {
	reg, off, err := openOwnColour(ud11)
	if err != nil {
		return "", err
	}
	stored := int32(binary.LittleEndian.Uint32(reg.bnd4[off:]))
	for _, c := range ownColours {
		if c.rowID == stored {
			return c.ID, nil
		}
	}
	return summonColourCustom, nil
}

func patchOwnColour(ud11 []byte, id string) ([]byte, error) {
	i := slices.IndexFunc(ownColours, func(c ownColour) bool { return c.ID == id })
	if i < 0 {
		return nil, fmt.Errorf("unknown own colour %q", id)
	}
	rowID := ownColours[i].rowID

	reg, off, err := openOwnColour(ud11)
	if err != nil {
		return nil, err
	}
	// The game must find the row the character points at.
	if rowID != noPhantomParamRow {
		if _, err := findParamRowOffset(reg.bnd4, phantomParamName, phantomParamType, phantomRowSize, rowID); err != nil {
			return nil, err
		}
	}
	if int32(binary.LittleEndian.Uint32(reg.bnd4[off:])) == rowID {
		return slices.Clone(ud11), nil
	}
	binary.LittleEndian.PutUint32(reg.bnd4[off:], uint32(rowID))
	return sealSmallBlocks(ud11, reg, "own colour")
}

// openOwnColour unpacks UserData11 and returns the BND4 offset of the own colour
// field.
func openOwnColour(ud11 []byte) (*openedRegulation, int, error) {
	reg, err := openRegulation(ud11)
	if err != nil {
		return nil, 0, err
	}
	rowOff, err := findParamRowOffset(reg.bnd4, roleParamName, roleParamType, roleRowSize, ownRoleRowID)
	if err != nil {
		return nil, 0, err
	}
	return reg, rowOff + ownColourRowOff, nil
}
