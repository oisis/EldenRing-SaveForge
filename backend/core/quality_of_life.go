package core

import (
	"encoding/binary"
	"fmt"
	"maps"
	"math"
	"slices"
)

// The quality of life settings are a few f32 and one-bit fields of the regulation
// embedded in UserData11, on PS4 saves only. Only the requested settings change.

const (
	menuCommonParamName = "MenuCommonParam.param"
	gameSystemParamName = "GameSystemCommonParam.param"
	lockCamParamName    = "LockCamParam.param"
	goodsParamName      = "EquipParamGoods.param"

	switchOn     = "on"
	switchOff    = "off"
	switchCustom = "custom"

	// Enemies and bosses have their camera rows in this ID range, next to the row
	// RideParam points at.
	firstEnemyCamID = 2000
	lastEnemyCamID  = 9999
	rideCamID       = 3010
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
	// The camera on Torrent is row 1000, and row 1001 while locked on.
	torrentCamRow       = paramRow{lockCamParamName, "LOCK_CAM_PARAM_ST", 128, 1000}
	torrentLockOnCamRow = paramRow{lockCamParamName, "LOCK_CAM_PARAM_ST", 128, 1001}
	spiritPaleRow       = paramRow{phantomParamName, phantomParamType, phantomRowSize, 200}
	spiritFaintRow      = paramRow{phantomParamName, phantomParamType, phantomRowSize, 201}
	// The Tree Sentinel row tells how far the enemy rows have moved.
	enemyAnchorRow = paramRow{lockCamParamName, "LOCK_CAM_PARAM_ST", 128, 3250}
	// The goods an invader gets as phantom fingers.
	phantomFingerRows = []paramRow{
		{goodsParamName, "EQUIP_PARAM_GOODS_ST", 176, 107},
		{goodsParamName, "EQUIP_PARAM_GOODS_ST", 176, 113},
		{goodsParamName, "EQUIP_PARAM_GOODS_ST", 176, 114},
	}
)

// enemyAnchorVanilla holds the vanilla camera fields of enemyAnchorRow by offset.
var enemyAnchorVanilla = map[int]float32{0x00: 4, 0x0C: 1.65, 0x14: 48}

var (
	qualityOfLifeRows = append([]paramRow{
		menuRow, gameSystemRow, footCamRow, torrentCamRow, torrentLockOnCamRow, spiritPaleRow, spiritFaintRow,
		enemyAnchorRow,
	}, phantomFingerRows...)
	// Each table is repacked on its own: one byte range over several tables
	// would replace too many blocks to fit in the save.
	qualityOfLifeTables = []string{
		menuCommonParamName, gameSystemParamName, lockCamParamName, phantomParamName, goodsParamName,
	}
)

// paramField is one field of a row: an f32, or a single bit that reads as 0 or 1.
type paramField struct {
	row    paramRow
	offset int
	bit    byte // mask of a one-bit field, zero for an f32
}

func f32Field(row paramRow, offset int) paramField {
	return paramField{row: row, offset: offset}
}

// autoEquipField is isAutoEquip of a goods row. The other bits of its byte are
// other item properties.
func autoEquipField(row paramRow) paramField {
	return paramField{row: row, offset: 0x49, bit: 1 << 0}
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
		[]switchField{{f32Field(menuRow, 0x00), 3.8, 1.0}}},
	{"compass", "Longer compass range", "Your map markers show from 150 m. Default: 50 m.",
		[]switchField{{f32Field(menuRow, 0x70), 50, 150}}},
	{"map", "Faster world map", "The cursor moves about twice as fast and zoom takes 0.2 s. Default: 0.5 s.",
		[]switchField{{f32Field(menuRow, 0x38), 420, 800}, {f32Field(menuRow, 0xC8), 0.5, 0.2}}},
	{"spirits", "Walk through spirit ashes", "A spirit in your way lets you pass after 0.1 s. Default: 0.5 s.",
		[]switchField{{f32Field(gameSystemRow, 0x220), 0.5, 0.1}}},
	// The fields are the alphas of the edge, front and multiply colours.
	{"spiritColour", "Natural spirit ash colours", "Spirit ashes lose their pale glow and show their own colours.",
		[]switchField{
			{f32Field(spiritPaleRow, 0x00), 0.1, 0}, {f32Field(spiritPaleRow, 0x04), 0.25, 0},
			{f32Field(spiritPaleRow, 0x08), 0.9, 1},
			{f32Field(spiritFaintRow, 0x00), 0.1, 0}, {f32Field(spiritFaintRow, 0x04), 0.2, 0},
			{f32Field(spiritFaintRow, 0x08), 0.25, 1},
		}},
	{"phantomFingers", "Keep phantom fingers out of quick slots", "The finger you get as an invader goes to your inventory only.",
		phantomFingerSwitchFields()},
}

func phantomFingerSwitchFields() []switchField {
	fields := make([]switchField, len(phantomFingerRows))
	for i, row := range phantomFingerRows {
		fields[i] = switchField{autoEquipField(row), 1, 0}
	}
	return fields
}

// sliderSetting writes its value to the same offset of every row and shows the
// value of the first one.
type sliderSetting struct {
	id, group, label, unit    string
	rows                      []paramRow
	offset                    int
	min, max, step, byDefault float32
}

func (s sliderSetting) fields() []paramField {
	fields := make([]paramField, len(s.rows))
	for i, row := range s.rows {
		fields[i] = f32Field(row, s.offset)
	}
	return fields
}

var (
	footCamRows    = []paramRow{footCamRow}
	torrentCamRows = []paramRow{torrentCamRow, torrentLockOnCamRow}
)

var sliderSettings = []sliderSetting{
	distanceSlider("footDistance", "On foot", footCamRows, 3.8),
	heightSlider("footHeight", "On foot", footCamRows, 1.45),
	fovSlider("footFov", "On foot", footCamRows, 48),
	distanceSlider("torrentDistance", "On Torrent", torrentCamRows, 4.5),
	heightSlider("torrentHeight", "On Torrent", torrentCamRows, 1.87),
	fovSlider("torrentFov", "On Torrent", torrentCamRows, 54.5),
}

// The distance and field of view limits stay inside the values the game uses in
// its own rows.
func distanceSlider(id, group string, rows []paramRow, byDefault float32) sliderSetting {
	return sliderSetting{id, group, "Distance", " m", rows, 0x00, 2.5, 8, 0.1, byDefault}
}

func heightSlider(id, group string, rows []paramRow, byDefault float32) sliderSetting {
	return sliderSetting{id, group, "Height", " m", rows, 0x0C, 1, 2.5, 0.01, byDefault}
}

func fovSlider(id, group string, rows []paramRow, byDefault float32) sliderSetting {
	return sliderSetting{id, group, "Field of view", "°", rows, 0x14, 43, 56, 0.5, byDefault}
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
			Value: reg.value(s.fields()[0]),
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

	enemies, err := reg.enemyWrites(change.Sliders)
	if err != nil {
		return nil, err
	}
	writes = append(writes, enemies...)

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
	if err := checkSwitchIDs(switchSettings, c.Switches, "quality of life"); err != nil {
		return nil, err
	}
	for _, id := range slices.Sorted(maps.Keys(c.Sliders)) {
		if !slices.ContainsFunc(sliderSettings, func(s sliderSetting) bool { return s.id == id }) {
			return nil, fmt.Errorf("unknown quality of life slider %q", id)
		}
	}

	writes := switchWrites(switchSettings, c.Switches)
	for _, s := range sliderSettings {
		value, requested := c.Sliders[s.id]
		if !requested {
			continue
		}
		// Written as a negation so that NaN fails too.
		if !(value >= s.min && value <= s.max) {
			return nil, fmt.Errorf("%s must be %g-%g, got %g", s.id, s.min, s.max, value)
		}
		for _, f := range s.fields() {
			writes = append(writes, fieldWrite{f, value})
		}
	}
	return writes, nil
}

// checkSwitchIDs refuses a requested ID that no setting has. feature names the
// settings in that refusal.
func checkSwitchIDs(settings []switchSetting, requested map[string]bool, feature string) error {
	for _, id := range slices.Sorted(maps.Keys(requested)) {
		if !slices.ContainsFunc(settings, func(s switchSetting) bool { return s.id == id }) {
			return fmt.Errorf("unknown %s switch %q", feature, id)
		}
	}
	return nil
}

// switchWrites lists the field values of the requested switches in definition
// order.
func switchWrites(settings []switchSetting, requested map[string]bool) []fieldWrite {
	var writes []fieldWrite
	for _, s := range settings {
		on, ok := requested[s.id]
		if !ok {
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
	return writes
}

// paramRows is an unpacked regulation and the BND4 offset of every located row.
type paramRows struct {
	*ps4Regulation
	rowOff map[paramRow]int
}

func newParamRows(ps4 *ps4Regulation) paramRows {
	return paramRows{ps4, map[paramRow]int{}}
}

type qualityOfLifeRegulation struct {
	paramRows
	enemyRows []paramRow
}

// openQualityOfLife unpacks UserData11 and locates every edited row, so that one
// unexpected table refuses the whole feature.
func openQualityOfLife(ud11 []byte) (*qualityOfLifeRegulation, error) {
	ps4, err := openPS4Regulation(ud11, "quality of life")
	if err != nil {
		return nil, err
	}

	reg := &qualityOfLifeRegulation{paramRows: newParamRows(ps4)}
	for _, row := range qualityOfLifeRows {
		if err := reg.locate(row); err != nil {
			return nil, err
		}
	}
	if err := reg.locateEnemyRows(); err != nil {
		return nil, err
	}
	return reg, reg.checkFinite()
}

func (r *paramRows) locate(row paramRow) error {
	off, err := findParamRowOffset(r.bnd4, row.file, row.paramType, row.rowSize, row.id)
	if err != nil {
		return err
	}
	r.rowOff[row] = off
	return nil
}

// locateEnemyRows needs the anchor row located first.
func (r *qualityOfLifeRegulation) locateEnemyRows() error {
	cam := enemyAnchorRow
	table, err := parseParamTable(r.bnd4, cam.file, cam.paramType, cam.rowSize)
	if err != nil {
		return fmt.Errorf("find enemy cameras: %w", err)
	}
	// The rows are stored back to back, so the anchor gives every other offset.
	firstRowOff := r.rowOff[cam] - slices.Index(table.order, cam.id)*cam.rowSize
	for i, id := range table.order {
		if id < firstEnemyCamID || id > lastEnemyCamID || id == rideCamID {
			continue
		}
		row := paramRow{cam.file, cam.paramType, cam.rowSize, id}
		r.rowOff[row] = firstRowOff + i*cam.rowSize
		r.enemyRows = append(r.enemyRows, row)
	}
	return nil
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
		fields = append(fields, s.fields()...)
	}
	for _, row := range r.enemyRows {
		for _, offset := range slices.Sorted(maps.Keys(enemyAnchorVanilla)) {
			fields = append(fields, f32Field(row, offset))
		}
	}

	for _, f := range fields {
		if v := float64(r.value(f)); math.IsNaN(v) || math.IsInf(v, 0) {
			return fmt.Errorf("unsupported regulation: %s row %d holds a value that is not a number at offset 0x%X",
				f.row.file, f.row.id, f.offset)
		}
	}
	return nil
}

func (r *paramRows) value(f paramField) float32 {
	off := r.rowOff[f.row] + f.offset
	if f.bit == 0 {
		return math.Float32frombits(binary.LittleEndian.Uint32(r.bnd4[off:]))
	}
	if r.bnd4[off]&f.bit != 0 {
		return 1
	}
	return 0
}

// put stores a field value and returns the first and last offset of the field.
func (r *paramRows) put(f paramField, value float32) (first, last int) {
	off := r.rowOff[f.row] + f.offset
	if f.bit == 0 {
		binary.LittleEndian.PutUint32(r.bnd4[off:], math.Float32bits(value))
		return off, off + 3
	}
	r.bnd4[off] &^= f.bit
	if value != 0 {
		r.bnd4[off] |= f.bit
	}
	return off, off
}

func (r *paramRows) switchState(s switchSetting) string {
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

// enemyWrites moves the enemy cameras along with the foot sliders of a change.
// While riding, the game adds the Torrent row minus row 0 to the camera of the
// current enemy, so a farther foot camera alone would pull that camera into the
// player.
//
// It refuses a result that is not above zero: vanilla rows never get there, so
// the rows were edited separately and the anchor does not speak for them.
func (r *qualityOfLifeRegulation) enemyWrites(sliders map[string]float32) ([]fieldWrite, error) {
	var writes []fieldWrite
	for _, s := range sliderSettings {
		value, requested := sliders[s.id]
		if !requested || s.rows[0] != footCamRow {
			continue
		}
		anchor := r.value(f32Field(enemyAnchorRow, s.offset))
		moved := roundCamera(float64(anchor) - float64(enemyAnchorVanilla[s.offset]))
		// One rounded step for all rows, so that the default restores them exactly
		// and the same value moves nothing the second time.
		move := roundCamera(roundCamera(float64(value)-float64(s.byDefault)) - moved)
		if move == 0 {
			continue
		}
		for _, row := range r.enemyRows {
			f := f32Field(row, s.offset)
			next := float32(roundCamera(float64(r.value(f)) + move))
			if !(next > 0 && next <= math.MaxFloat32) {
				return nil, fmt.Errorf("unsupported regulation: %s would set %s row %d to %g", s.id, row.file, row.id, next)
			}
			writes = append(writes, fieldWrite{f, next})
		}
	}
	return writes, nil
}

// roundCamera rounds to the 0.01 grid of the vanilla camera values.
func roundCamera(v float64) float64 {
	return math.Round(v*100) / 100
}

// apply stores the writes of one table in the BND4 copy and returns the first
// and last offset it changed.
func (r *qualityOfLifeRegulation) apply(table string, writes []fieldWrite) (first, last int, changed bool) {
	first = len(r.bnd4)
	for _, w := range writes {
		if w.row.file != table || r.value(w.paramField) == w.value {
			continue
		}
		from, to := r.put(w.paramField, w.value)
		first, last, changed = min(first, from), max(last, to), true
	}
	return first, last, changed
}

// repackTable puts the changed byte range of one table back into UserData11.
func repackTable(ud11, bnd4 []byte, first, last int) ([]byte, error) {
	blob, iv, dcxFormat, err := extractRegulation(ud11)
	if err != nil {
		return nil, fmt.Errorf("extract regulation: %w", err)
	}
	return repackRegulation(ud11, blob, bnd4, iv, dcxFormat, first, last)
}
