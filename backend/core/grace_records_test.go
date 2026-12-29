package core

import (
	"bytes"
	"encoding/binary"
	"testing"
)

type testChunk struct {
	kind, flags uint16
	data        []byte
}

func chunkChain(chunks ...testChunk) []byte {
	var b []byte
	for _, c := range chunks {
		b = binary.LittleEndian.AppendUint16(b, c.kind)
		b = binary.LittleEndian.AppendUint16(b, c.flags)
		b = binary.LittleEndian.AppendUint32(b, uint32(len(c.data)))
		b = append(b, c.data...)
	}
	return append(b, 0xFF, 0xFF, 0, 0, 0, 0, 0, 0)
}

func graceItem(id, state uint32, tail ...byte) testChunk {
	d := binary.LittleEndian.AppendUint32(nil, id)
	d = binary.LittleEndian.AppendUint32(d, state)
	return testChunk{data: append(d, tail...)}
}

// graceBlock lays the chunks out the way the game does: other lists before and
// after chunk 8, zeros up to size.
func graceBlock(size int, items ...testChunk) []byte {
	list := []byte{1, 0, 0, 0, 1, 0, 0, 0, 13, 0, 0, 0}
	list = append(list, chunkChain(items...)...)
	b := append([]byte{2, 0, 0, 0}, chunkChain(
		testChunk{kind: 2, data: chunkChain()},
		testChunk{kind: 6, flags: 2, data: []byte{9, 8, 7, 6, 5}},
		testChunk{kind: 8, data: list},
		testChunk{kind: 9, data: chunkChain()},
		testChunk{kind: 7, flags: 1, data: chunkChain()},
	)...)
	if size < len(b) {
		size = len(b)
	}
	return append(b, make([]byte, size-len(b))...)
}

func TestSetGraceRecord(t *testing.T) {
	near := graceItem(1042362950, 0, 0, 1, 0, 0xFF)
	nearDungeon := graceItem(11051950, 0, 0, 0, 0, 0xFF)
	lit := graceItem(1042362950, 10, 0, 1, 1, 0xFF)
	added := graceItem(2048451950, 10, 0, 1, 1, 0xFF)
	tests := []struct {
		name      string
		before    []testChunk
		id        uint32
		activated bool
		after     []testChunk
	}{
		{"never visited grace is added", []testChunk{lit, nearDungeon}, 2048451950, true, []testChunk{lit, nearDungeon, added}},
		{"first grace of an empty list", nil, 2048451950, true, []testChunk{added}},
		{"visited but untouched grace is activated", []testChunk{near, nearDungeon}, 11051950, true,
			[]testChunk{near, graceItem(11051950, 10, 0, 0, 1, 0xFF)}},
		{"activated grace stays as it is", []testChunk{lit, nearDungeon}, 1042362950, true, []testChunk{lit, nearDungeon}},
		{"locking resets the item", []testChunk{lit, nearDungeon}, 1042362950, false, []testChunk{near, nearDungeon}},
		{"locking an unknown grace adds nothing", []testChunk{lit}, 2048451950, false, []testChunk{lit}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			block := graceBlock(600, tt.before...)
			if err := setGraceRecord(block, tt.id, tt.activated); err != nil {
				t.Fatal(err)
			}
			if want := graceBlock(600, tt.after...); !bytes.Equal(block, want) {
				t.Errorf("block =\n%x\nwant\n%x", block, want)
			}
		})
	}
}

func TestSetGraceRecordRefusesWithoutChanges(t *testing.T) {
	item := graceItem(1042362950, 10, 0, 1, 1, 0xFF)
	badSize := graceItem(1042362950, 10, 0, 1, 1, 0xFF, 0, 0, 0, 0)
	badKind := item
	badKind.kind = 3
	noList := append([]byte{2, 0, 0, 0}, chunkChain(testChunk{kind: 2, data: chunkChain()})...)
	twoLists := append([]byte{2, 0, 0, 0}, chunkChain(
		testChunk{kind: 8, data: append(make([]byte, 12), chunkChain()...)},
		testChunk{kind: 8, data: append(make([]byte, 12), chunkChain()...)},
	)...)
	trailing := append([]byte{2, 0, 0, 0}, chunkChain(
		testChunk{kind: 8, data: append(append(make([]byte, 12), chunkChain(item)...), 1, 2, 3, 4)},
	)...)
	full := graceBlock(0, item)
	tests := map[string][]byte{
		"no room for one more item": append(full, make([]byte, 19)...),
		"unknown item size":         graceBlock(600, item, badSize),
		"unknown item type":         graceBlock(600, badKind),
		"no grace list":             append(noList, make([]byte, 64)...),
		"two grace lists":           append(twoLists, make([]byte, 64)...),
		"bytes after the list":      append(trailing, make([]byte, 64)...),
		"all zeros":                 make([]byte, 256),
		"empty":                     {},
	}
	for name, block := range tests {
		t.Run(name, func(t *testing.T) {
			before := bytes.Clone(block)
			if err := setGraceRecord(block, 2048451950, true); err == nil {
				t.Error("no error")
			}
			if !bytes.Equal(block, before) {
				t.Error("the block changed")
			}
		})
	}
	t.Run("exactly enough room", func(t *testing.T) {
		if err := setGraceRecord(append(graceBlock(0, item), make([]byte, 20)...), 2048451950, true); err != nil {
			t.Error(err)
		}
	})
}
