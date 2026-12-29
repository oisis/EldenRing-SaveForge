package core

import (
	"bytes"
	"encoding/binary"
	"errors"
	"maps"
	"math"
	"math/rand/v2"
	"testing"
)

// linkedQoLUserData11 is a PS4 save whose tables lie in table-like data and whose
// blocks depend on each other, as in the regulation of the game.
func linkedQoLUserData11(t *testing.T) []byte {
	t.Helper()
	bnd4 := goodQoL.bnd4()
	data := smallData(len(bnd4) / smallCell)
	for i := 0x2000; i < len(bnd4); i++ {
		if i&0xFFFF >= 0x4000 {
			bnd4[i] = data[i]
		}
	}
	return roomyUserData11(t, linkedDCX(t, bnd4))
}

// withSpare stores the same regulation in a save with only spare free bytes.
func withSpare(t *testing.T, ud11 []byte, spare int) []byte {
	t.Helper()
	blob, iv, _, err := extractRegulation(ud11)
	if err != nil {
		t.Fatal(err)
	}
	dcx := blob[:76+binary.BigEndian.Uint32(blob[32:])]
	encrypted, err := encryptRegulation(dcx, iv, (len(dcx)+spare+15)&^15)
	if err != nil {
		t.Fatal(err)
	}
	return append(bytes.Clone(ud11[:ud11UnkSize]), encrypted...)
}

func rawCells(t *testing.T, ud11 []byte) (count int) {
	t.Helper()
	_, _, blocks := smallFrame(t, ud11)
	for _, b := range blocks {
		if b.btype == 0 && b.outEnd-b.outStart == smallCell {
			count++
		}
	}
	return count
}

// filledUserData11 changes a setting in four tables. Each change leaves raw blocks
// behind, and spare bytes are left for the next one. The camera table is untouched.
func filledUserData11(t *testing.T, spare int) []byte {
	t.Helper()
	ud11, err := PatchNetworkParams(linkedQoLUserData11(t), NetworkParamFasterReds())
	if err != nil {
		t.Fatal(err)
	}
	ud11 = patchRole(t, ud11, invaderRole, "pink")
	ud11 = patchQoL(t, ud11, QualityOfLifeChange{Switches: map[string]bool{
		"respawn": true, "phantomFingers": true,
	}})
	if got := rawCells(t, ud11); got < 5 {
		t.Fatalf("fixture: %d raw blocks, want at least 5", got)
	}
	return withSpare(t, ud11, spare)
}

func cameraDistance(v float32) QualityOfLifeChange {
	return QualityOfLifeChange{Sliders: map[string]float32{"footDistance": v}}
}

// The reported failure: once other settings had filled the save with raw blocks,
// there was no room for one more, and the camera distance could not be saved.
func TestCameraDistanceOnAFullSave(t *testing.T) {
	for name, spare := range map[string]int{
		"room for a small block":             0x5000,
		"room only after shrinking old ones": 0x100,
	} {
		t.Run(name, func(t *testing.T) {
			full := filledUserData11(t, spare)
			before := unpackRegulation(t, full)

			reg, err := openRegulation(full)
			if err != nil {
				t.Fatal(err)
			}
			putF32(reg.bnd4, synthFootCam, 5)
			_, err = repackRegulation(full, reg.blob, reg.bnd4, reg.iv, reg.dcxFormat, synthFootCam, synthFootCam+3)
			if !errors.Is(err, errRegulationNoRoom) {
				t.Fatalf("fixture: a raw block must not fit, got %v", err)
			}

			// Every value in between, as when the player keeps moving the slider.
			ud11 := full
			for _, v := range []float32{2.5, 3.7, 5, 6.4, 8} {
				ud11 = patchQoL(t, ud11, cameraDistance(v))
				states, values := readQoL(t, ud11)
				want := maps.Clone(vanillaValues)
				want["footDistance"] = v
				if !maps.Equal(values, want) {
					t.Fatalf("distance %g: sliders = %v, want %v", v, values, want)
				}
				if states["respawn"] != "on" || states["phantomFingers"] != "on" || states["spirits"] != "off" {
					t.Fatalf("distance %g: switches = %v", v, states)
				}
			}
			assertRole(t, ud11, invaderRole, "pink")
			if got, err := ReadNetworkParams(ud11); err != nil || *got != NetworkParamFasterReds() {
				t.Errorf("ReadNetworkParams = %+v, %v", got, err)
			}
			assertRegulation(t, patchQoL(t, ud11, cameraDistance(vanillaValues["footDistance"])), before)
		})
	}
}

// Every other setting that used raw blocks only gets the same way out.
func TestOtherSettingsOnAFullSave(t *testing.T) {
	full := withSpare(t, patchQoL(t, linkedQoLUserData11(t), QualityOfLifeChange{
		Switches: map[string]bool{"respawn": true},
		Sliders:  map[string]float32{"torrentFov": 50},
	}), 0x100)

	ud11 := patchRole(t, full, hunterRole, "yellow")
	ud11, err := PatchNetworkParams(ud11, NetworkParamAggressiveReds())
	if err != nil {
		t.Fatalf("PatchNetworkParams: %v", err)
	}
	ud11 = patchQoL(t, ud11, allOnChange())

	assertRole(t, ud11, hunterRole, "yellow")
	if got, err := ReadNetworkParams(ud11); err != nil || *got != NetworkParamAggressiveReds() {
		t.Errorf("ReadNetworkParams = %+v, %v", got, err)
	}
	states, values := readQoL(t, ud11)
	for id, state := range states {
		if state != "on" {
			t.Errorf("%s = %q, want on", id, state)
		}
	}
	if !maps.Equal(values, allOnChange().Sliders) {
		t.Errorf("sliders = %v", values)
	}
}

// A change that fits as a raw block keeps the format consoles are known to load.
func TestRawBlocksStayTheFirstChoice(t *testing.T) {
	ud11 := linkedQoLUserData11(t)
	reg, err := openRegulation(ud11)
	if err != nil {
		t.Fatal(err)
	}
	putF32(reg.bnd4, synthMenuRow, 1)
	want, err := repackRegulation(ud11, reg.blob, reg.bnd4, reg.iv, reg.dcxFormat, synthMenuRow, synthMenuRow+3)
	if err != nil {
		t.Fatal(err)
	}
	got := patchQoL(t, ud11, QualityOfLifeChange{Switches: map[string]bool{"respawn": true}})
	if !bytes.Equal(got, want) {
		t.Error("a change with room for a raw block was stored in another format")
	}
}

// Without an old raw block there is nothing to shrink: the change is refused as a
// whole and says why.
func TestFullSaveWithoutRawBlocksIsRefused(t *testing.T) {
	// The first change to a converted save stores everything as small as it gets,
	// so neither shrinking nor compressing again finds room.
	smallest := patchQoL(t, recompressedUserData11(t), cameraDistance(3))
	if got := rawCells(t, smallest); got != 0 {
		t.Fatalf("fixture: %d raw blocks, want none", got)
	}
	ud11 := withSpare(t, smallest, 0)
	reg, err := openRegulation(ud11)
	if err != nil {
		t.Fatal(err)
	}
	changed := bytes.Clone(reg.bnd4)
	rng := rand.New(rand.NewPCG(9, 9))
	for i := range smallCell {
		changed[synthFootCam&^(smallCell-1)+i] ^= byte(rng.IntN(256))
	}
	original := bytes.Clone(ud11)
	first := synthFootCam &^ (smallCell - 1)
	patched, err := repackRegulationToFit(ud11, reg.blob, changed, reg.iv, reg.dcxFormat, first, first+smallCell-1)
	if patched != nil || !errors.Is(err, errRegulationNoRoom) {
		t.Errorf("patch = %d bytes, %v", len(patched), err)
	}
	if !bytes.Equal(ud11, original) {
		t.Error("input was modified")
	}
}

func TestShrinkRawZSTDCells(t *testing.T) {
	full := filledUserData11(t, 0)
	reg, err := openRegulation(full)
	if err != nil {
		t.Fatal(err)
	}
	blob, data := bytes.Clone(reg.blob), bytes.Clone(reg.bnd4)
	shrunk := shrinkRawZSTDCells(reg.blob, reg.bnd4)
	if !bytes.Equal(reg.blob, blob) || !bytes.Equal(reg.bnd4, data) {
		t.Error("an input was modified")
	}
	if len(shrunk) != len(blob) {
		t.Errorf("length = %d, want %d", len(shrunk), len(blob))
	}
	if got, err := decompressDCX(shrunk, dcxFormatZSTD); err != nil || !bytes.Equal(got, data) {
		t.Fatalf("the game data changed: %v", err)
	}
	size := func(dcx []byte) int { return int(binary.BigEndian.Uint32(dcx[32:])) }
	if freed := size(blob) - size(shrunk); freed < 5*smallCell/2 {
		t.Errorf("freed %d bytes of 5 raw blocks", freed)
	}
	if again := shrinkRawZSTDCells(shrunk, data); !bytes.Equal(again, shrunk) {
		t.Error("a second pass changed the regulation")
	}

	stream := shrunk[76 : 76+size(shrunk)]
	if blocks, err := walkZSTDBlocks(stream, math.MaxInt); err != nil || !blocks[len(blocks)-1].last {
		t.Errorf("the frame does not end in a last block: %v", err)
	}
}

// recompressedUserData11 is a PS4 save as it comes out of a PC save that was
// changed first and converted afterwards.
func recompressedUserData11(t *testing.T) []byte {
	t.Helper()
	pc := asPCUserData11(linkedQoLUserData11(t))
	changed, err := PatchQualityOfLife(pc, QualityOfLifeChange{Switches: map[string]bool{"respawn": true}})
	if err != nil {
		t.Fatal(err)
	}
	ps4 := userData11For(changed, PlatformPS)
	blob, _, _, err := extractRegulation(ps4)
	if err != nil {
		t.Fatal(err)
	}
	if ud11RegulationOffset(ps4) != ud11UnkSize || hasGameZSTDFrame(blob) {
		t.Fatal("fixture: want a PS4 save with a recompressed regulation")
	}
	return ps4
}

// assertGameZSTDFrame expects the frame header and the block borders of the game.
func assertGameZSTDFrame(t *testing.T, ud11 []byte) {
	t.Helper()
	header, stream, blocks := smallFrame(t, ud11)
	if want := []byte{0x28, 0xB5, 0x2F, 0xFD, 0x00, 0x80}; !bytes.Equal(stream[:6], want) {
		t.Errorf("frame header = % x, want % x", stream[:6], want)
	}
	if got := int(binary.BigEndian.Uint32(header[32:])); got != len(stream) {
		t.Errorf("compressed size = %d, want %d", got, len(stream))
	}
	for i, b := range blocks {
		if b.last != (i == len(blocks)-1) {
			t.Errorf("block %d of %d: last = %v", i, len(blocks), b.last)
		}
		if size := b.outEnd - b.outStart; size > smallCell || b.outStart/smallCell != max(b.outStart, b.outEnd-1)/smallCell {
			t.Errorf("block %d crosses a 64 KB border: %#x-%#x", i, b.outStart, b.outEnd)
		}
	}
}

// The second reported cause: a regulation recompressed on PC has blocks that
// depend on each other to the end, so on PS4 even the first change was refused.
func TestSettingsOnAConvertedPCSave(t *testing.T) {
	converted := recompressedUserData11(t)
	reg, err := openRegulation(converted)
	if err != nil {
		t.Fatal(err)
	}
	for name, patch := range map[string]func([]byte) ([]byte, error){
		"camera distance": func(ud11 []byte) ([]byte, error) { return PatchQualityOfLife(ud11, cameraDistance(5)) },
		"player colour":   func(ud11 []byte) ([]byte, error) { return PatchPlayerColour(ud11, invaderRole, "pink") },
		"network preset":  func(ud11 []byte) ([]byte, error) { return PatchNetworkParams(ud11, NetworkParamAggressiveReds()) },
		"small blocks": func(ud11 []byte) ([]byte, error) {
			blob, iv, format, err := extractRegulation(ud11)
			if err != nil {
				return nil, err
			}
			return repackRegulationSmall(ud11, blob, withF32(reg.bnd4, map[int]float32{synthSpirit + 0x220: 0.1}), iv, format)
		},
	} {
		t.Run(name, func(t *testing.T) {
			original := bytes.Clone(converted)
			patched, err := patch(converted)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(converted, original) {
				t.Error("input was modified")
			}
			if len(patched) != len(converted) || !bytes.Equal(patched[:ud11UnkSize+16], converted[:ud11UnkSize+16]) {
				t.Error("length, UserData11 header or IV changed")
			}
			assertGameZSTDFrame(t, patched)
			if states, _ := readQoL(t, patched); states["respawn"] != "on" {
				t.Errorf("the setting made on PC was lost: %v", states)
			}
		})
	}
}

// After the first change the save behaves like one from the game: the next change
// replaces blocks and leaves the others alone.
func TestConvertedPCSaveTakesFurtherChanges(t *testing.T) {
	ud11 := patchQoL(t, recompressedUserData11(t), cameraDistance(5))
	next := patchQoL(t, ud11, QualityOfLifeChange{Switches: map[string]bool{"phantomFingers": true}})
	assertGameZSTDFrame(t, next)
	if got := changedBlocks(t, ud11, next); len(got) == 0 || got[0] < 10*smallCell {
		t.Errorf("rewritten blocks start at %#x, want none before the goods table", got)
	}
	states, values := readQoL(t, next)
	if values["footDistance"] != 5 || states["phantomFingers"] != "on" || states["respawn"] != "on" {
		t.Errorf("settings = %v, %v", states, values)
	}
}

func TestConvertedPCSaveWithoutChange(t *testing.T) {
	ud11 := recompressedUserData11(t)
	if got := patchQoL(t, ud11, QualityOfLifeChange{Switches: map[string]bool{"respawn": true}}); !bytes.Equal(got, ud11) {
		t.Error("the save changed although every setting was already stored")
	}
}

func TestRebuildGameZSTDFrameNoRoom(t *testing.T) {
	ud11 := withSpare(t, recompressedUserData11(t), 0)
	reg, err := openRegulation(ud11)
	if err != nil {
		t.Fatal(err)
	}
	noise := bytes.Clone(reg.bnd4)
	rng := rand.New(rand.NewPCG(8, 8))
	for i := range noise {
		noise[i] = byte(rng.IntN(256))
	}
	if out, err := rebuildGameZSTDFrame(reg.blob, noise); out != nil || !errors.Is(err, errRegulationNoRoom) {
		t.Errorf("rebuild = %d bytes, %v", len(out), err)
	}
}

// Blocks of a rebuilt frame reuse the tables of earlier ones in long runs. When a
// change cannot replace a whole run, the frame is compressed again.
func TestLinkedBlocksOnAFullConvertedSave(t *testing.T) {
	ud11 := withSpare(t, patchQoL(t, recompressedUserData11(t), cameraDistance(3)), 0x400)
	reg, err := openRegulation(ud11)
	if err != nil {
		t.Fatal(err)
	}
	if !hasLinkedZSTDBlocks(reg.blob, reg.dcxFormat) {
		t.Fatal("fixture: want blocks that reuse earlier tables")
	}
	ud11 = patchRole(t, ud11, invaderRole, "pink")
	ud11 = patchQoL(t, ud11, QualityOfLifeChange{
		Switches: map[string]bool{"phantomFingers": true},
		Sliders:  map[string]float32{"footDistance": 5},
	})
	assertGameZSTDFrame(t, ud11)
	states, values := readQoL(t, ud11)
	if values["footDistance"] != 5 || states["phantomFingers"] != "on" || states["respawn"] != "on" {
		t.Errorf("settings = %v, %v", states, values)
	}
}
