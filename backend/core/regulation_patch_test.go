package core

import (
	"bytes"
	"compress/flate"
	"compress/zlib"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"testing"
)

// syntheticBND4 builds a minimal archive holding the named PARAM files.
func syntheticBND4(size int, files map[string][]byte, offsets map[string]int) []byte {
	bnd4 := make([]byte, size)
	copy(bnd4, bnd4Magic)
	binary.LittleEndian.PutUint32(bnd4[0x0C:], uint32(len(files)))
	nameOff := 0x400
	i := 0
	for name, content := range files {
		entry := 0x40 + i*0x24
		binary.LittleEndian.PutUint64(bnd4[entry+8:], uint64(len(content)))
		binary.LittleEndian.PutUint32(bnd4[entry+24:], uint32(offsets[name]))
		binary.LittleEndian.PutUint32(bnd4[entry+32:], uint32(nameOff))
		encoded := encodeUTF16LE(name)
		copy(bnd4[nameOff:], encoded)
		nameOff += len(encoded) + 2
		copy(bnd4[offsets[name]:], content)
		i++
	}
	return bnd4
}

// zstdDCX wraps the blocks of a ZSTD frame that decodes to bnd4. It marks no
// last block: callers end with one from makeRawBlockHeader(n, true).
func zstdDCX(t *testing.T, bnd4, blocks []byte) []byte {
	t.Helper()
	stream := append([]byte{0x28, 0xB5, 0x2F, 0xFD, 0x00, 0x38}, blocks...)
	dcx, err := compressDCX(nil, dcxFormatZSTD)
	if err != nil {
		t.Fatalf("compressDCX: %v", err)
	}
	dcx = append(dcx[:76], stream...)
	binary.BigEndian.PutUint32(dcx[28:], uint32(len(bnd4)))
	binary.BigEndian.PutUint32(dcx[32:], uint32(len(stream)))
	return dcx
}

// rawBlockDCX wraps data in a ZSTD frame made of raw blocks of blockSize bytes.
func rawBlockDCX(t *testing.T, bnd4 []byte, blockSize int) []byte {
	t.Helper()
	var blocks []byte
	for start := 0; start < len(bnd4); start += blockSize {
		end := min(start+blockSize, len(bnd4))
		blocks = append(blocks, makeRawBlockHeader(end-start, end == len(bnd4))...)
		blocks = append(blocks, bnd4[start:end]...)
	}
	return zstdDCX(t, bnd4, blocks)
}

// repeatOffsetDCX builds the dependency found in regulation 1.17: a block after
// the patched one copies 3 bytes with "the last offset used", which only the
// patched block defines.
func repeatOffsetDCX(t *testing.T, bnd4 []byte, inside, after int, offset uint32) []byte {
	t.Helper()
	repeat := []byte{
		1 << 3, bnd4[after], // one raw literal
		1, 1<<6 | 1<<4 | 1<<2, // one sequence, RLE tables
		1, 0, 0, // literal length 1, offset value 1 (repeat), match length 3
		1, // end marker
	}
	tail := after + 1 + 3
	blocks := appendRawZSTDBlocks(nil, bnd4[:inside])
	blocks = append(blocks, zstdMatchBlock(offset)...)
	blocks = appendRawZSTDBlocks(blocks, bnd4[inside+3:after])
	blocks = append(blocks, byte(len(repeat)<<3|2<<1), 0, 0)
	blocks = append(blocks, repeat...)
	blocks = append(blocks, makeRawBlockHeader(len(bnd4)-tail, true)...)
	return zstdDCX(t, bnd4, append(blocks, bnd4[tail:]...))
}

// syntheticPS4UserData11 encrypts dcx behind the 16-byte header, with no MD5.
func syntheticPS4UserData11(t *testing.T, dcx []byte) []byte {
	t.Helper()
	capacity := (len(dcx) + 0x20000) &^ 0xF
	encrypted, err := encryptRegulation(dcx, make([]byte, 16), capacity)
	if err != nil {
		t.Fatalf("encryptRegulation: %v", err)
	}
	return append(make([]byte, ud11UnkSize), encrypted...)
}

func TestPatchNetworkParamsVerifiesPS4Result(t *testing.T) {
	param := make([]byte, 0x400)
	param[0x2D] = 0x04
	binary.LittleEndian.PutUint64(param[0x48:], 0x60)
	bnd4 := syntheticBND4(0x30000,
		map[string][]byte{networkParamName: param},
		map[string]int{networkParamName: 0x10100})

	assertPatched := func(t *testing.T, ud11 []byte, want NetworkParamValues) []byte {
		t.Helper()
		original := bytes.Clone(ud11)
		patched, err := PatchNetworkParams(ud11, want)
		if err != nil {
			t.Fatalf("PatchNetworkParams: %v", err)
		}
		if !bytes.Equal(ud11, original) {
			t.Error("input was modified")
		}
		got, err := ReadNetworkParams(patched)
		if err != nil || *got != want {
			t.Fatalf("read back = %+v, %v", got, err)
		}
		return patched
	}

	for _, blockSize := range []int{zstdDecompBlockSize, zstdDecompBlockSize / 2} {
		t.Run(fmt.Sprintf("raw blocks of %d bytes", blockSize), func(t *testing.T) {
			assertPatched(t, syntheticPS4UserData11(t, rawBlockDCX(t, bnd4, blockSize)), NetworkParamDefaults())
		})
	}

	// 0x10200 lies in the patched row; 0x21000 is a later block.
	const inside, after, offset = 0x10200, 0x21000, 0x800
	linked := bytes.Clone(bnd4)
	copy(linked[after+1-offset:], "abc")
	copy(linked[after:], "xabc")

	t.Run("later block repeats an offset of the patched one", func(t *testing.T) {
		ud11 := syntheticPS4UserData11(t, repeatOffsetDCX(t, linked, inside, after, offset))
		patched := assertPatched(t, ud11, NetworkParamAggressiveReds())
		assertPatched(t, patched, NetworkParamDefaults()) // a second edit of the same save

		blob, _, format, err := extractRegulation(patched)
		if err != nil {
			t.Fatal(err)
		}
		decoded, err := decompressDCX(blob, format)
		if err != nil || !bytes.Equal(decoded[after:after+4], []byte("xabc")) {
			t.Fatalf("later block = %q, %v", decoded[after:after+4], err)
		}
	})

	t.Run("offset the patched block no longer repeats", func(t *testing.T) {
		// The only match at this distance is overwritten by the patch, so the
		// dependent block has to be replaced as well.
		const field = 0x10160 + offsetMaxBreakInTargets
		unique := bytes.Clone(linked)
		for i := 0xF000; i < after-offset; i++ {
			if i < 0x10100 || i >= 0x10100+len(param) {
				unique[i] = byte(i) ^ byte(i>>8)*31 | 1
			}
		}
		copy(unique[field:], unique[field-offset:field-offset+3])
		ud11 := syntheticPS4UserData11(t, repeatOffsetDCX(t, unique, field, after, offset))
		assertPatched(t, ud11, NetworkParamDefaults())
	})
}

// TestWalkZSTDBlocks compares the block reader with a full decoder on a frame
// that uses compressed literals, all table modes and repeat offsets.
func TestWalkZSTDBlocks(t *testing.T) {
	data := make([]byte, 700_000)
	rng := rand.New(rand.NewPCG(1, 2))
	for i := range data {
		if i > 5000 && rng.IntN(40) != 0 {
			data[i] = data[i-320*(1+i/90_000)]
		} else {
			data[i] = byte(rng.ExpFloat64() * 12)
		}
	}
	dcx, err := compressDCX(data, dcxFormatZSTD)
	if err != nil {
		t.Fatal(err)
	}
	blocks, err := walkZSTDBlocks(dcx[76:], math.MaxInt)
	if err != nil {
		t.Fatal(err)
	}
	compressed := 0
	for i, b := range blocks {
		if b.btype == 2 {
			compressed++
		}
		if i > 0 && b.outStart != blocks[i-1].outEnd {
			t.Errorf("block %d starts at %d, previous ends at %d", i, b.outStart, blocks[i-1].outEnd)
		}
	}
	if end := blocks[len(blocks)-1]; compressed < 3 || !end.last || end.outEnd != len(data) {
		t.Fatalf("%d compressed blocks, end %+v, want %d bytes", compressed, end, len(data))
	}
	if _, err := walkZSTDBlocks(dcx[76:len(dcx)-40], math.MaxInt); err == nil {
		t.Error("a truncated frame must be rejected")
	}
}

// readStrictZlib decodes the DFLT stream of dcx with a reader that requires the
// Adler-32 trailer and leaves nothing of the declared compressed size unread.
func readStrictZlib(dcx []byte) ([]byte, error) {
	size := int(binary.BigEndian.Uint32(dcx[32:36]))
	if size > len(dcx)-76 {
		return nil, fmt.Errorf("compressed size %d exceeds the data", size)
	}
	stream := bytes.NewReader(dcx[76 : 76+size])
	reader, err := zlib.NewReader(stream)
	if err != nil {
		return nil, err
	}
	data, err := io.ReadAll(reader)
	if err == nil && stream.Len() != 0 {
		err = fmt.Errorf("%d bytes left after the zlib stream", stream.Len())
	}
	return data, err
}

func TestCompressDCXWritesTheGamesDFLT(t *testing.T) {
	// Bytes 40-67 of the DCX header in the game's own regulation.
	gameHeader := []byte{
		'D', 'F', 'L', 'T', 0, 0, 0, 0x20, 9, 0, 0, 0, 0, 0,
		0, 0, 0x0F, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 0,
	}
	for name, data := range map[string][]byte{
		"data":  bytes.Repeat([]byte("regulation"), 20_000),
		"empty": {},
	} {
		t.Run(name, func(t *testing.T) {
			dcx, err := compressDCX(data, dcxFormatDFLT)
			if err != nil {
				t.Fatalf("compressDCX: %v", err)
			}
			if got, err := readStrictZlib(dcx); err != nil || !bytes.Equal(got, data) {
				t.Errorf("strict zlib read = %d bytes, %v, want %d", len(got), err, len(data))
			}
			if !bytes.Equal(dcx[76:78], []byte{0x78, 0xDA}) {
				t.Errorf("stream starts with % x, want 78 da", dcx[76:78])
			}
			if !bytes.Equal(dcx[40:68], gameHeader) {
				t.Errorf("header 40-67 = % x", dcx[40:68])
			}
		})
	}
}

// Released versions wrote DFLT without the Adler-32 trailer and with the window
// bits at byte 52. Such saves must still open and be rewritten correctly.
func TestNetworkParamsRepairOldDFLT(t *testing.T) {
	param := make([]byte, 0x400)
	param[0x2D] = 0x04
	binary.LittleEndian.PutUint64(param[0x48:], 0x60)
	bnd4 := syntheticBND4(0x30000,
		map[string][]byte{networkParamName: param},
		map[string]int{networkParamName: 0x10100})

	stream := bytes.NewBuffer([]byte{0x78, 0x9C})
	writer, err := flate.NewWriter(stream, flate.DefaultCompression)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write(bnd4); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	dcx, err := compressDCX(nil, dcxFormatDFLT)
	if err != nil {
		t.Fatalf("compressDCX: %v", err)
	}
	dcx = append(dcx[:76], stream.Bytes()...)
	binary.BigEndian.PutUint32(dcx[28:], uint32(len(bnd4)))
	binary.BigEndian.PutUint32(dcx[32:], uint32(stream.Len()))
	dcx[52], dcx[56] = 0x0F, 0
	if _, err := readStrictZlib(dcx); err == nil {
		t.Fatal("fixture: the old stream must lack its trailer")
	}

	ud11 := syntheticPS4UserData11(t, dcx)
	if _, err := ReadNetworkParams(ud11); err != nil {
		t.Fatalf("ReadNetworkParams on the old form: %v", err)
	}
	want := NetworkParamAggressiveReds()
	patched, err := PatchNetworkParams(ud11, want)
	if err != nil {
		t.Fatalf("PatchNetworkParams: %v", err)
	}
	if got, err := ReadNetworkParams(patched); err != nil || *got != want {
		t.Fatalf("read back = %+v, %v", got, err)
	}
	blob, _, _, err := extractRegulation(patched)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := readStrictZlib(blob)
	if err != nil {
		t.Fatalf("strict zlib read: %v", err)
	}
	if len(decoded) != len(bnd4) {
		t.Fatalf("regulation length = %d, want %d", len(decoded), len(bnd4))
	}
}
