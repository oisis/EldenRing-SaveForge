package core

import (
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
)

// The summon colour is the tint of summoned cooperators. It edits row 61 (Furled
// Finger) of PhantomParam inside the regulation embedded in UserData11, on PS4
// saves only. Only the six RGB bytes of that row change.

const (
	phantomParamName = "PhantomParam.param"
	phantomParamType = "PHANTOM_PARAM_ST"
	phantomRowSize   = 56

	summonColourRowID = 61
	// The edge RGB at 0x14-0x16 is followed by the front RGB at 0x17-0x19.
	summonColourRowOff = 0x14
	summonColourSize   = 6

	summonColourCustom = "custom"
)

// SummonColour is one selectable palette entry.
type SummonColour struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Edge  [3]int `json:"edge"`
	Front [3]int `json:"front"`
}

// summonColours is the palette in display order. Orange is the vanilla row.
var summonColours = []SummonColour{
	{ID: "orange", Label: "Orange (default)", Edge: [3]int{200, 120, 80}, Front: [3]int{0, 65, 95}},
	{ID: "green", Label: "Green", Edge: [3]int{80, 210, 90}, Front: [3]int{78, 0, 72}},
	{ID: "grey", Label: "Grey", Edge: [3]int{170, 170, 170}, Front: [3]int{0, 0, 0}},
	{ID: "turquoise", Label: "Turquoise", Edge: [3]int{0, 190, 200}, Front: [3]int{120, 6, 0}},
	{ID: "pink", Label: "Pink", Edge: [3]int{255, 110, 210}, Front: [3]int{0, 87, 27}},
	{ID: "yellow", Label: "Yellow", Edge: [3]int{235, 215, 60}, Front: [3]int{0, 12, 105}},
}

// SummonColourPalette returns a copy of the selectable colours.
func SummonColourPalette() []SummonColour {
	return slices.Clone(summonColours)
}

// ReadSummonColour returns the palette ID stored in UserData11, or "custom" when
// the row holds any other value. It never mutates its input.
func ReadSummonColour(ud11 []byte) (string, error) {
	reg, err := openSummonColourRegulation(ud11)
	if err != nil {
		return "", err
	}
	stored := [summonColourSize]byte(reg.bnd4[reg.colourOff:])
	for _, c := range summonColours {
		if c.rowBytes() == stored {
			return c.ID, nil
		}
	}
	return summonColourCustom, nil
}

// PatchSummonColour returns a new UserData11 with the palette colour id. It never
// mutates its input. A save that already holds the colour is returned unchanged.
// Any other change to a DFLT-compressed regulation is refused.
func PatchSummonColour(ud11 []byte, id string) ([]byte, error) {
	i := slices.IndexFunc(summonColours, func(c SummonColour) bool { return c.ID == id })
	if i < 0 {
		return nil, fmt.Errorf("unknown summon colour %q", id)
	}

	reg, err := openSummonColourRegulation(ud11)
	if err != nil {
		return nil, err
	}

	rgb := summonColours[i].rowBytes()
	if [summonColourSize]byte(reg.bnd4[reg.colourOff:]) == rgb {
		return slices.Clone(ud11), nil
	}
	// compressDCX writes DFLT without the zlib Adler-32 trailer, and it is not
	// proven that the console accepts such a stream.
	if reg.dcxFormat == dcxFormatDFLT {
		return nil, fmt.Errorf("this older regulation compression (%s) is not supported for the summon colour", dcxFormatDFLT)
	}
	copy(reg.bnd4[reg.colourOff:], rgb[:])

	return repackRegulation(ud11, reg.blob, reg.bnd4, reg.iv, reg.dcxFormat,
		reg.colourOff, reg.colourOff+summonColourSize-1)
}

// --- internal ---

// rowBytes returns the colour as stored in the row: edge RGB, then front RGB.
func (c SummonColour) rowBytes() [summonColourSize]byte {
	return [summonColourSize]byte{
		byte(c.Edge[0]), byte(c.Edge[1]), byte(c.Edge[2]),
		byte(c.Front[0]), byte(c.Front[1]), byte(c.Front[2]),
	}
}

// summonColourRegulation is an unpacked regulation and the BND4 offset of the
// six colour bytes.
type summonColourRegulation struct {
	blob      []byte
	bnd4      []byte
	iv        []byte
	dcxFormat string
	colourOff int
}

// openSummonColourRegulation unpacks UserData11 and locates the colour bytes. It
// rejects PC saves and every unexpected PhantomParam layout.
func openSummonColourRegulation(ud11 []byte) (*summonColourRegulation, error) {
	if ud11RegulationOffset(ud11) != ud11UnkSize {
		return nil, fmt.Errorf("summon colour is supported on PS4 / PS5 saves only, this is a PC save")
	}

	blob, iv, dcxFormat, err := extractRegulation(ud11)
	if err != nil {
		return nil, fmt.Errorf("extract regulation: %w", err)
	}
	bnd4, err := decompressDCX(blob, dcxFormat)
	if err != nil {
		return nil, fmt.Errorf("decompress DCX: %w", err)
	}

	colourOff, err := findSummonColour(bnd4)
	if err != nil {
		return nil, err
	}
	return &summonColourRegulation{blob, bnd4, iv, dcxFormat, colourOff}, nil
}

// findSummonColour returns the BND4 offset of the colour bytes in row 61.
func findSummonColour(bnd4 []byte) (int, error) {
	tbl, err := parseParamTable(bnd4, phantomParamName, phantomParamType, phantomRowSize)
	if errors.Is(err, errUnsupportedShopRegulation) {
		return 0, fmt.Errorf("unsupported regulation: %s has an unexpected type or layout", phantomParamName)
	}
	if err != nil {
		return 0, fmt.Errorf("find PhantomParam: %w", err)
	}

	index := slices.Index(tbl.order, summonColourRowID)
	if index < 0 {
		return 0, fmt.Errorf("unsupported regulation: %s has no row %d", phantomParamName, summonColourRowID)
	}

	paramOff, _, err := findParamEntryInBND4(bnd4, phantomParamName)
	if err != nil {
		return 0, fmt.Errorf("find PhantomParam: %w", err)
	}
	// parseParamTable guarantees that the rows are stored back to back.
	firstRowOff := int(binary.LittleEndian.Uint64(bnd4[paramOff+paramRowEntryOff+8:]))
	return paramOff + firstRowOff + index*phantomRowSize + summonColourRowOff, nil
}
