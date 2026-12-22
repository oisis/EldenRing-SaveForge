package core

import (
	"encoding/binary"
	"math"
	"strings"
	"testing"
)

// A damaged entry size close to the int64 limit must be refused, not overflow
// the bounds check. The largest size that fits is still accepted.
func TestFindParamEntryInBND4RefusesOverflowingSize(t *testing.T) {
	const paramOff = 0x4000
	bnd4 := syntheticBND4(0x8000, map[string][]byte{networkParamName: make([]byte, 0x100)}, map[string]int{networkParamName: paramOff})
	fits := uint64(len(bnd4) - paramOff)

	for _, tc := range []struct {
		size uint64
		ok   bool
	}{{fits, true}, {fits + 1, false}, {math.MaxInt64, false}, {math.MaxUint64, false}} {
		binary.LittleEndian.PutUint64(bnd4[0x40+8:], tc.size)
		off, size, err := findParamEntryInBND4(bnd4, networkParamName)
		if tc.ok && (err != nil || off != paramOff || uint64(size) != tc.size) {
			t.Errorf("size %#x = %#x, %#x, %v", tc.size, off, size, err)
		}
		if !tc.ok && (err == nil || !strings.Contains(err.Error(), "exceeds BND4 bounds")) {
			t.Errorf("size %#x: error = %v", tc.size, err)
		}
	}
}
