package core

import (
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
)

// The quality of life settings are a few f32 fields of the regulation embedded
// in UserData11, on PS4 saves only. Only the bytes of the requested settings
// change.

const (
	menuCommonParamName = "MenuCommonParam.param"
	gameSystemParamName = "GameSystemCommonParam.param"
	lockCamParamName    = "LockCamParam.param"

	switchOn     = "on"
	switchOff    = "off"
	switchCustom = "custom"
)

// QualityOfLifeSwitch is an on/off setting. State is "on", "off" or "custom".
type QualityOfLifeSwitch struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description"`
	State       string `json:"state"`
}

// QualityOfLifeSlider is a setting with a value range. Value is what the save
// holds, which may lie outside that range.
type QualityOfLifeSlider struct {
	ID      string  `json:"id"`
	Group   string  `json:"group"`
	Label   string  `json:"label"`
	Unit    string  `json:"unit"`
	Min     float32 `json:"min"`
	Max     float32 `json:"max"`
	Step    float32 `json:"step"`
	Default float32 `json:"default"`
	Value   float32 `json:"value"`
}

// QualityOfLife is every setting with its current state.
type QualityOfLife struct {
	Switches []QualityOfLifeSwitch `json:"switches"`
	Sliders  []QualityOfLifeSlider `json:"sliders"`
}

// QualityOfLifeChange holds only the settings the player changed, by ID.
type QualityOfLifeChange struct {
	Switches map[string]bool    `json:"switches"`
	Sliders  map[string]float32 `json:"sliders"`
}

// paramRow is one edited PARAM row.
type paramRow struct {
	file      string
	paramType string
	rowSize   int
	id        int32
}

var (
	menuRow       = paramRow{menuCommonParamName, "MENU_COMMON_PARAM_ST", 256, 0}
	gameSystemRow = paramRow{gameSystemParamName, "GAME_SYSTEM_COMMON_PARAM_ST", 1024, 0}
	footCamRow    = paramRow{lockCamParamName, "LOCK_CAM_PARAM_ST", 128, 0}
	torrentCamRow = paramRow{lockCamParamName, "LOCK_CAM_PARAM_ST", 128, 3010}
)

var (
	qualityOfLifeRows = []paramRow{menuRow, gameSystemRow, footCamRow, torrentCamRow}
	// Each table is repacked on its own: one byte range over several tables
	// would replace too many blocks to fit in the save.
	qualityOfLifeTables = []string{menuCommonParamName, gameSystemParamName, lockCamParamName}
)

// paramField is one f32 field of a row.
type paramField struct {
	row    paramRow
	offset int
}

type switchField struct {
	paramField
	off float32 // vanilla value
	on  float32
}

type switchSetting struct {
	id, label, description string
	fields                 []switchField
}

var switchSettings = []switchSetting{
	{"respawn", "Faster respawn", "The screen fades out 1 s after you die. Default: 3.8 s.",
		[]switchField{{paramField{menuRow, 0x00}, 3.8, 1.0}}},
	{"compass", "Longer compass range", "Sites of Grace and your map markers show from 150 m. Default: 50 m.",
		[]switchField{{paramField{menuRow, 0x70}, 50, 150}, {paramField{menuRow, 0x74}, 50, 150}}},
	{"map", "Faster world map", "The cursor moves about twice as fast and zoom takes 0.2 s. Default: 0.5 s.",
		[]switchField{{paramField{menuRow, 0x38}, 420, 800}, {paramField{menuRow, 0xC8}, 0.5, 0.2}}},
	{"spirits", "Walk through spirit ashes", "A spirit in your way lets you pass after 0.1 s. Default: 0.5 s.",
		[]switchField{{paramField{gameSystemRow, 0x220}, 0.5, 0.1}}},
}

type sliderSetting struct {
	id, group, label, unit    string
	field                     paramField
	min, max, step, byDefault float32
}

var sliderSettings = []sliderSetting{
	distanceSlider("footDistance", "On foot", footCamRow, 3.8),
	fovSlider("footFov", "On foot", footCamRow, 48),
	distanceSlider("torrentDistance", "On Torrent", torrentCamRow, 4.5),
	fovSlider("torrentFov", "On Torrent", torrentCamRow, 54.5),
}

// The camera limits stay inside the values the game uses in its own rows.
func distanceSlider(id, group string, row paramRow, byDefault float32) sliderSetting {
	return sliderSetting{id, group, "Distance", " m", paramField{row, 0x00}, 2.5, 8, 0.1, byDefault}
}

func fovSlider(id, group string, row paramRow, byDefault float32) sliderSetting {
	return sliderSetting{id, group, "Field of view", "°", paramField{row, 0x14}, 43, 56, 0.5, byDefault}
}

// ReadQualityOfLife returns every setting as stored in UserData11. It never
// mutates its input.
func ReadQualityOfLife(ud11 []byte) (*QualityOfLife, error) {
	reg, err := openQualityOfLife(ud11)
	if err != nil {
		return nil, err
	}

	result := &QualityOfLife{}
	for _, s := range switchSettings {
		result.Switches = append(result.Switches,
			QualityOfLifeSwitch{s.id, s.label, s.description, reg.switchState(s)})
	}
	for _, s := range sliderSettings {
		result.Sliders = append(result.Sliders, QualityOfLifeSlider{
			ID: s.id, Group: s.group, Label: s.label, Unit: s.unit,
			Min: s.min, Max: s.max, Step: s.step, Default: s.byDefault,
			Value: reg.value(s.field),
		})
	}
	return result, nil
}

// PatchQualityOfLife returns a new UserData11 with the requested settings. It
// applies all of them or none and never mutates its input. Any change to the
// bytes of a DFLT-compressed regulation is refused.
func PatchQualityOfLife(ud11 []byte, change QualityOfLifeChange) ([]byte, error) {
	writes, err := change.writes()
	if err != nil {
		return nil, err
	}
	reg, err := openQualityOfLife(ud11)
	if err != nil {
		return nil, err
	}

	result := slices.Clone(ud11)
	for _, table := range qualityOfLifeTables {
		first, last, changed := reg.apply(table, writes)
		if !changed {
			continue
		}
		// A DFLT change needs a full recompression, and it is not proven that the
		// console accepts that.
		if reg.dcxFormat == dcxFormatDFLT {
			return nil, fmt.Errorf("this older regulation compression (%s) is not supported for the quality of life settings", dcxFormatDFLT)
		}
		result, err = repackTable(result, reg.bnd4, first, last)
		if err != nil {
			return nil, err
		}
	}
	return result, nil
}

// --- internal ---

type fieldWrite struct {
	paramField
	value float32
}

// writes validates the whole change and lists its field values in definition
// order.
func (c QualityOfLifeChange) writes() ([]fieldWrite, error) {
	for _, id := range slices.Sorted(maps.Keys(c.Switches)) {
		if !slices.ContainsFunc(switchSettings, func(s switchSetting) bool { return s.id == id }) {
			return nil, fmt.Errorf("unknown quality of life switch %q", id)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(c.Sliders)) {
		if !slices.ContainsFunc(sliderSettings, func(s sliderSetting) bool { return s.id == id }) {
			return nil, fmt.Errorf("unknown quality of life slider %q", id)
		}
	}

	var writes []fieldWrite
	for _, s := range switchSettings {
		on, requested := c.Switches[s.id]
		if !requested {
			continue
		}
		for _, f := range s.fields {
			value := f.off
			if on {
				value = f.on
			}
			writes = append(writes, fieldWrite{f.paramField, value})
		}
	}
	for _, s := range sliderSettings {
		value, requested := c.Sliders[s.id]
		if !requested {
			continue
		}
		// Written as a negation so that NaN fails too.
		if !(value >= s.min && value <= s.max) {
			return nil, fmt.Errorf("%s must be %g-%g, got %g", s.id, s.min, s.max, value)
		}
		writes = append(writes, fieldWrite{s.field, value})
	}
	return writes, nil
}

// qualityOfLifeRegulation is an unpacked regulation and the BND4 offset of every
// edited row.
type qualityOfLifeRegulation struct {
	*ps4Regulation
	rowOff map[paramRow]int
}

// openQualityOfLife unpacks UserData11 and locates every edited row, so that one
// unexpected table refuses the whole feature.
func openQualityOfLife(ud11 []byte) (*qualityOfLifeRegulation, error) {
	ps4, err := openPS4Regulation(ud11, "quality of life")
	if err != nil {
		return nil, err
	}

	reg := &qualityOfLifeRegulation{ps4, make(map[paramRow]int, len(qualityOfLifeRows))}
	for _, row := range qualityOfLifeRows {
		off, err := findParamRowOffset(reg.bnd4, row.file, row.paramType, row.rowSize, row.id)
		if err != nil {
			return nil, err
		}
		reg.rowOff[row] = off
	}
	return reg, reg.checkFinite()
}

// checkFinite refuses NaN and Inf, which JSON cannot carry.
func (r *qualityOfLifeRegulation) checkFinite() error {
	var fields []paramField
	for _, s := range switchSettings {
		for _, f := range s.fields {
			fields = append(fields, f.paramField)
		}
	}
	for _, s := range sliderSettings {
		fields = append(fields, s.field)
	}

	for _, f := range fields {
		if v := float64(r.value(f)); math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("unsupported regulation: %s row %d holds a value that is not a number at offset 0x%X",
				f.row.file, f.row.id, f.offset)
		}
	}
	return nil
}

func (r *qualityOfLifeRegulation) value(f paramField) float32 {
	return math.Float32frombits(binary.LittleEndian.Uint32(r.bnd4[r.rowOff[f.row]+f.offset:]))
}

func (r *qualityOfLifeRegulation) switchState(s switchSetting) string {
	on, off := true, true
	for _, f := range s.fields {
		value := r.value(f.paramField)
		on = on && value == f.on
		off = off && value == f.off
	}
	switch {
	case on:
		return switchOn
	case off:
		return switchOff
	default:
		return switchCustom
	}
}

// apply stores the writes of one table in the BND4 copy and returns the first
// and last offset it changed.
func (r *qualityOfLifeRegulation) apply(table string, writes []fieldWrite) (first, last int, changed bool) {
	first = len(r.bnd4)
	for _, w := range writes {
		if w.row.file != table || r.value(w.paramField) == w.value {
			continue
		}
		off := r.rowOff[w.row] + w.offset
		binary.LittleEndian.PutUint32(r.bnd4[off:], math.Float32bits(w.value))
		first, last, changed = min(first, off), max(last, off+3), true
	}
	return first, last, changed
}

// repackTable puts the changed byte range of one table back into UserData11.
func repackTable(ud11, bnd4 []byte, first, last int) ([]byte, error) {
	blob, iv, dcxFormat, err := extractRegulation(ud11)
	if err != nil {
		return nil, fmt.Errorf("extract regulation: %w", err)
	}
	result, err := repackRegulation(ud11, blob, bnd4, iv, dcxFormat, first, last)
	if errors.Is(err, errRegulationNoRoom) {
		return nil, fmt.Errorf("the save has no room left for this many game data changes, "+
			"and setting other options back does not free space: %w", err)
	}
	return result, err
}
