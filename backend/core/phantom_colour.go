package core

import (
	"fmt"
	"slices"
)

// A player colour is the tint of another player's phantom. Each role edits its
// own row of PhantomParam inside the regulation embedded in UserData11, on PS4
// saves only. Only the six RGB bytes of that row change. The summon colour is
// the colour of the cooperators. The role "own" is the player's own character,
// which edits a different field; see online_world.go.

const (
	phantomParamName = "PhantomParam.param"
	phantomParamType = "PHANTOM_PARAM_ST"
	phantomRowSize   = 56

	cooperatorRole = "cooperators"
	invaderRole    = "invaders"
	hunterRole     = "hunters"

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

// sharedColours are offered to every role after its own default.
var sharedColours = []SummonColour{
	{ID: "green", Label: "Green", Edge: [3]int{80, 210, 90}, Front: [3]int{78, 0, 72}},
	{ID: "grey", Label: "Grey", Edge: [3]int{170, 170, 170}, Front: [3]int{0, 0, 0}},
	{ID: "turquoise", Label: "Turquoise", Edge: [3]int{0, 190, 200}, Front: [3]int{120, 6, 0}},
	{ID: "pink", Label: "Pink", Edge: [3]int{255, 110, 210}, Front: [3]int{0, 87, 27}},
	{ID: "yellow", Label: "Yellow", Edge: [3]int{235, 215, 60}, Front: [3]int{0, 12, 105}},
}

// playerColourRole is the PhantomParam row of a role and its palette in display
// order, starting with the vanilla colour of that row. setting names the colour
// in error messages.
type playerColourRole struct {
	setting string
	rowID   int32
	colours []SummonColour
}

var playerColourRoles = map[string]playerColourRole{
	cooperatorRole: {"summon colour", 61, withSharedColours(SummonColour{
		ID: "orange", Label: "Orange (default)", Edge: [3]int{200, 120, 80}, Front: [3]int{0, 65, 95}})},
	invaderRole: {"invader colour", 60, withSharedColours(SummonColour{
		ID: "red", Label: "Red (default)", Edge: [3]int{255, 40, 40}, Front: [3]int{40, 60, 60}})},
	hunterRole: {"hunter colour", 70, withSharedColours(SummonColour{
		ID: "blue", Label: "Blue (default)", Edge: [3]int{112, 118, 255}, Front: [3]int{62, 65, 0}})},
}

// SummonColourPalette returns a copy of the selectable cooperator colours.
func SummonColourPalette() []SummonColour {
	return slices.Clone(playerColourRoles[cooperatorRole].colours)
}

// ReadSummonColour is ReadPlayerColour for the cooperators.
func ReadSummonColour(ud11 []byte) (string, error) {
	return ReadPlayerColour(ud11, cooperatorRole)
}

// PatchSummonColour is PatchPlayerColour for the cooperators.
func PatchSummonColour(ud11 []byte, id string) ([]byte, error) {
	return PatchPlayerColour(ud11, cooperatorRole, id)
}

// PlayerColourPalette returns a copy of the selectable colours of a role.
func PlayerColourPalette(role string) ([]SummonColour, error) {
	if role == ownRole {
		return ownColourPalette(), nil
	}
	r, err := findPlayerColourRole(role)
	if err != nil {
		return nil, err
	}
	return slices.Clone(r.colours), nil
}

// ReadPlayerColour returns the palette ID stored in UserData11 for a role, or
// "custom" when its row holds any other value. It never mutates its input.
func ReadPlayerColour(ud11 []byte, role string) (string, error) {
	if role == ownRole {
		return readOwnColour(ud11)
	}
	r, err := findPlayerColourRole(role)
	if err != nil {
		return "", err
	}
	reg, colourOff, err := openPlayerColour(ud11, r)
	if err != nil {
		return "", err
	}
	stored := [summonColourSize]byte(reg.bnd4[colourOff:])
	for _, c := range r.colours {
		if c.rowBytes() == stored {
			return c.ID, nil
		}
	}
	return summonColourCustom, nil
}

// PatchPlayerColour returns a new UserData11 with the palette colour id for a
// role. It never mutates its input. A save that already holds the colour is
// returned unchanged. Any other change to a DFLT-compressed regulation is
// refused.
func PatchPlayerColour(ud11 []byte, role, id string) ([]byte, error) {
	if role == ownRole {
		return patchOwnColour(ud11, id)
	}
	r, err := findPlayerColourRole(role)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(r.colours, func(c SummonColour) bool { return c.ID == id })
	if i < 0 {
		return nil, fmt.Errorf("unknown %s %q", r.setting, id)
	}

	reg, colourOff, err := openPlayerColour(ud11, r)
	if err != nil {
		return nil, err
	}

	rgb := r.colours[i].rowBytes()
	if [summonColourSize]byte(reg.bnd4[colourOff:]) == rgb {
		return slices.Clone(ud11), nil
	}
	// A DFLT change needs a full recompression, and it is not proven that the
	// console accepts that.
	if reg.dcxFormat == dcxFormatDFLT {
		return nil, fmt.Errorf("this older regulation compression (%s) is not supported for the %s", dcxFormatDFLT, r.setting)
	}
	copy(reg.bnd4[colourOff:], rgb[:])

	return repackRegulation(ud11, reg.blob, reg.bnd4, reg.iv, reg.dcxFormat,
		colourOff, colourOff+summonColourSize-1)
}

// --- internal ---

// rowBytes returns the colour as stored in the row: edge RGB, then front RGB.
func (c SummonColour) rowBytes() [summonColourSize]byte {
	return [summonColourSize]byte{
		byte(c.Edge[0]), byte(c.Edge[1]), byte(c.Edge[2]),
		byte(c.Front[0]), byte(c.Front[1]), byte(c.Front[2]),
	}
}

func withSharedColours(vanilla SummonColour) []SummonColour {
	return append([]SummonColour{vanilla}, sharedColours...)
}

func findPlayerColourRole(role string) (playerColourRole, error) {
	r, ok := playerColourRoles[role]
	if !ok {
		return playerColourRole{}, fmt.Errorf("unknown player colour role %q", role)
	}
	return r, nil
}

// openPlayerColour unpacks UserData11 and returns the BND4 offset of the six
// colour bytes of a role.
func openPlayerColour(ud11 []byte, role playerColourRole) (*ps4Regulation, int, error) {
	reg, err := openPS4Regulation(ud11, role.setting)
	if err != nil {
		return nil, 0, err
	}
	rowOff, err := findParamRowOffset(reg.bnd4, phantomParamName, phantomParamType, phantomRowSize, role.rowID)
	if err != nil {
		return nil, 0, err
	}
	return reg, rowOff + summonColourRowOff, nil
}
