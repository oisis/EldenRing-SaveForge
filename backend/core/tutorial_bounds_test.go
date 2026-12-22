package core

import (
	"encoding/binary"
	"testing"
)

func TestAppendTutorialIDRejectsBadCount(t *testing.T) {
	newSlot := func(count uint32) *SaveSlot {
		slot := &SaveSlot{Data: make([]byte, 0x1000), TutorialDataOffset: 0x10}
		binary.LittleEndian.PutUint32(slot.Data[0x10+4:], 0x400)
		binary.LittleEndian.PutUint32(slot.Data[0x10+TutorialDataCountOff:], count)
		return slot
	}

	if err := AppendTutorialID(newSlot(0x7FFFFFFF), 2010); err == nil {
		t.Error("expected an error for a count beyond the block")
	}

	slot := newSlot(0)
	if err := AppendTutorialID(slot, 2010); err != nil {
		t.Fatalf("append: %v", err)
	}
	if ids, err := ReadTutorialIDs(slot); err != nil || len(ids) != 1 || ids[0] != 2010 {
		t.Errorf("ids = %v, %v", ids, err)
	}
}
