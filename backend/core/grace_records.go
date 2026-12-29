package core

import (
	"encoding/binary"
	"fmt"
)

// The NetMan payload is a chain of chunks: type u16, flags u16, size u32, data.
// Every chain, nested ones included, ends with a chunk of type 0xFFFF and size 0.
// Chunk 8 is the character's Site of Grace list: a 12-byte header (its third
// word varies between characters and is left alone), then one 12-byte item per
// grace: bonfire ID u32, state u32, and the bytes unk, unk, activated, 0xFF.
//
// The game writes an item for every grace the character has been near. It
// matches existing items to the event flags on load. A flag without an item is
// taken as a grace that was not touched yet, so the player has to activate it.
// Verified on 81 PC and PS4 slots: an activated item always has its flag set.
const (
	netManChunksStart  = 4 // after NetMan.Unk0x0
	netManChunkHeader  = 8
	netManChunkEnd     = 0xFFFF
	netManGraceChunk   = 8
	graceListHeader    = 12
	graceItemSize      = 12
	graceStateActive   = 10
	graceActivatedByte = 10 // offset of the activated byte inside an item
)

type netManChunk struct {
	kind, flags uint16
	data, size  int // offset of the data and its length
}

// netManChain reads the chunks in b[start:end] and returns them with the offset
// of the closing chunk.
func netManChain(b []byte, start, end int) ([]netManChunk, int, error) {
	var chunks []netManChunk
	for at := start; at+netManChunkHeader <= end; {
		c := netManChunk{
			kind:  binary.LittleEndian.Uint16(b[at:]),
			flags: binary.LittleEndian.Uint16(b[at+2:]),
			data:  at + netManChunkHeader,
		}
		size := binary.LittleEndian.Uint32(b[at+4:])
		if c.kind == netManChunkEnd {
			if size != 0 {
				return nil, 0, fmt.Errorf("closing chunk at 0x%X has size %d", at, size)
			}
			return chunks, at, nil
		}
		if uint64(size) > uint64(end-c.data) {
			return nil, 0, fmt.Errorf("chunk %d at 0x%X does not fit", c.kind, at)
		}
		c.size = int(size)
		chunks = append(chunks, c)
		at = c.data + c.size
	}
	return nil, 0, fmt.Errorf("chunk chain at 0x%X has no end", start)
}

// SetGraceRecord makes the character's Site of Grace list agree with the grace's
// event flag. Activating a grace adds the item the game would have written on a
// visit; deactivating resets an existing item and never adds one. An unknown
// layout or a full block returns an error and changes nothing.
func SetGraceRecord(slot *SaveSlot, bonfireID uint32, activated bool) error {
	if slot == nil {
		return fmt.Errorf("SetGraceRecord: nil slot")
	}
	sections, err := readPostRegionSections(slot)
	if err != nil {
		return fmt.Errorf("SetGraceRecord: %w", err)
	}
	netMan := sections.TrailingStart - NetManSize
	return setGraceRecord(slot.Data[netMan:sections.TrailingStart], bonfireID, activated)
}

func setGraceRecord(block []byte, bonfireID uint32, activated bool) error {
	chunks, chainEnd, err := netManChain(block, netManChunksStart, len(block))
	if err != nil {
		return fmt.Errorf("grace list: %w", err)
	}
	list := -1
	for i, c := range chunks {
		if c.kind != netManGraceChunk {
			continue
		}
		if list >= 0 {
			return fmt.Errorf("grace list: found twice")
		}
		list = i
	}
	if list < 0 || chunks[list].flags != 0 || chunks[list].size < graceListHeader {
		return fmt.Errorf("grace list: not found")
	}
	c := chunks[list]
	items, itemsEnd, err := netManChain(block, c.data+graceListHeader, c.data+c.size)
	if err != nil {
		return fmt.Errorf("grace list: %w", err)
	}
	if itemsEnd+netManChunkHeader != c.data+c.size {
		return fmt.Errorf("grace list: %d bytes after the last item", c.data+c.size-itemsEnd-netManChunkHeader)
	}

	found := -1
	for _, item := range items {
		if item.kind != 0 || item.flags != 0 || item.size != graceItemSize {
			return fmt.Errorf("grace list: unknown item type %d, size %d", item.kind, item.size)
		}
		if binary.LittleEndian.Uint32(block[item.data:]) == bonfireID {
			found = item.data
		}
	}

	if found >= 0 {
		state, lit := uint32(0), byte(0)
		if activated {
			state, lit = graceStateActive, 1
		}
		binary.LittleEndian.PutUint32(block[found+4:], state)
		block[found+graceActivatedByte] = lit
		return nil
	}
	if !activated {
		return nil
	}

	const grow = netManChunkHeader + graceItemSize
	used := chainEnd + netManChunkHeader
	if used+grow > len(block) {
		return fmt.Errorf("grace list: no room for another grace")
	}
	copy(block[itemsEnd+grow:used+grow], block[itemsEnd:used])
	item := block[itemsEnd : itemsEnd+grow]
	clear(item)
	binary.LittleEndian.PutUint32(item[4:], graceItemSize)
	binary.LittleEndian.PutUint32(item[8:], bonfireID)
	binary.LittleEndian.PutUint32(item[12:], graceStateActive)
	item[17], item[18], item[19] = 1, 1, 0xFF
	binary.LittleEndian.PutUint32(block[c.data-4:], uint32(c.size+grow))
	return nil
}
