# 49 — PS4 NetworkParam Patch: ZSTD Raw-Block Strategy

> **Type**: Design doc
> **Status**: ✅ Implemented
> **Scope**: How `PatchNetworkParams` modifies regulation.bin on PS4 without triggering the title-screen crash.

---

## Problem

After applying a network preset (invasions, summons, host) and uploading the modified save to PS4, the game crashed at the title screen ("Press any button").

**Root cause**: `PatchNetworkParams` was calling `compressDCX` to recompress the regulation.bin ZSTD frame after patching. The klauspost ZSTD encoder produces a frame with different header flags than FromSoftware's encoder:

| Parameter | FromSoftware | klauspost `SpeedDefault` |
|---|---|---|
| FHD byte | `0x00` | `0x84` |
| Content size field | absent | present (8 bytes) |
| Checksum flag | off | on |
| Window descriptor | present, 64 MB | different size |

The PS4 game rejects the re-encoded frame. An earlier version of this document said that the console needs ciphertext identical to the original. That cannot be right, because the fix below changes the ciphertext too. The differences in the frame header are the suspected cause.

**PC is not affected** because the PC game validates only the 16-byte MD5 prefix (covering `ud11[0x10:]`), which is recalculated after patching.

---

## Detection

| Platform | `ud11RegulationOffset()` returns | Reason |
|---|---|---|
| PS4 | `ud11UnkSize = 0x10` | no MD5 prefix |
| PC | `ud11MD5Size + ud11UnkSize = 0x20` | 16-byte MD5 prefix at `ud11[0:0x10]` |

`PatchNetworkParams` dispatches on `regStart == ud11UnkSize` (PS4 path) vs `regStart == ud11MD5Size+ud11UnkSize` (PC path).

---

## Solution: ZSTD Raw-Block Replacement

Instead of decompressing and recompressing the full stream, replace only the specific ZSTD block(s) that contain the patched fields with **Raw blocks** (Block_Type=0). All other blocks remain byte-for-byte identical to the original. The resulting stream is then AES-CBC encrypted with the original IV.

### Why this works

- The ZSTD frame header (magic, FHD, window descriptor) is preserved unchanged.
- Blocks outside the patch range are byte-for-byte identical in the ZSTD stream.
- A Raw block carries uncompressed payload — the decompressor treats it as verbatim bytes, no Huffman tree required.
- The only bytes that change within the stream are the replaced block(s). The AES-CBC cipher propagates changes through subsequent 16-byte cipher blocks, but PS4 does not validate individual block checksums — only the decryption itself and the DCX decompression need to succeed.

### Block layout

The game stores 64 KB of plaintext per block, and the last block is shorter. A
save that Save Forge recompressed on PC has 128 KB blocks. The code therefore
reads the block sizes from the stream: `walkZSTDBlocks` decodes the sequence
headers of each block to learn how many bytes it produces.

### NetworkParam field range

The patched fields span from `offsetReloadSignIntervalTime2` (`0x1C`) through `offsetVisitorDownloadSpan+3` (`0x24B`) within the NetworkParam row data. Both endpoints are expressed as absolute BND4 offsets:

```
firstBND4 = paramOffset + rowDataOffset + 0x1C
lastBND4  = paramOffset + rowDataOffset + 0x24B
```

If the row data straddles a block boundary, all blocks from the first to the last one touched are replaced.

### State the next block depends on

A compressed block can use what the previous one left behind: the repeat-offset
history, the Huffman tree, or the symbol tables. A Raw block leaves none of them.

- In regulation 1.17 the next block relies on the repeat offsets. Up to three
  tiny compressed blocks, each a single 3-byte match, are placed among the Raw
  blocks to restore them.
- When a later block reuses the Huffman tree of a replaced one, it gets a copy of
  that tree. Its literals type changes from 3 to 2 and its size fields grow, and all
  other blocks stay as they are. For the `EquipParamGoods` change in
  [Quality of Life](58-quality-of-life.md) this takes 60 KB instead of 187 KB.
- When the tree cannot be copied, or a later block reuses symbol tables, the
  replaced range grows by one block at a time.

After every attempt the whole stream is decoded and compared with the patched
data. If no layout matches, the change is refused and the save stays as it was.

---

## Implementation

`patchZSTDStreamRawBlock(regBlob, bnd4 []byte, firstBND4, lastBND4 int) ([]byte, error)`  
in `backend/core/regulation.go`

Steps:
1. Extract ZSTD stream from `regBlob[76 : 76+compSize]`.
2. Locate the first and last block from the plaintext ranges.
3. Walk all blocks with `walkZSTDBlocks`; check that they cover the data exactly.
4. Try plain Raw blocks (enough for 1.16), then Raw blocks with restored repeat offsets.
   A lost Huffman tree is copied into the first later block that reuses it (`restoreZSTDHuffmanTree`).
5. Decode the result and compare it with the patched data.
6. On a mismatch, add the next block to the range and try again. The frame's last block is never replaced.
7. Write new DCX: copy `regBlob[:76]`, update `compressedSize` at offset `[32:36]` (big-endian), append new stream.

`walkZSTDBlocks(stream []byte, maxBlocks int) ([]zstdBlock, error)`  
In `backend/core/zstd_blocks.go`. Returns each block with its position in the stream, the range of plaintext it produces and the repeat offsets it leaves. Literals are not decoded.

`restoreZSTDHuffmanTree(stream []byte, blocks []zstdBlock, first, last int) []byte`

In `backend/core/zstd_blocks.go`. Returns the stream after the replaced blocks, with the lost tree copied where it is needed. The result decodes correctly with zstd 1.6.0. No console has read such a file yet.

`makeRawBlockHeader(dataSize int, last bool) []byte`  
Returns the 3-byte ZSTD block header: `Block_Size << 3 | Last_Block_Bit`.

---

## Small compressed blocks

A Raw block costs about 60 KB of the free space. The [online world
settings](59-online-world.md) and the [own character
colour](57-summon-colour.md#own-character-colour) are stored as compressed blocks
instead. The network presets, player colours and quality of life settings use Raw
blocks first, because consoles are known to load them. `repackRegulationToFit` stores
such a change as compressed blocks when the Raw ones do not fit.

`repackRegulationSmall` compares the new data with the current one and rewrites
every changed 64 KB cell as a whole. Adjacent changed cells are replaced together.
When an earlier edit left a block across a cell border, the range grows until it
starts and ends on one. No new block decodes to more than 64 KB.

The frame header and all blocks outside the range are kept byte for byte in the
ZSTD stream. The one exception is a later block that receives a copy of a lost
Huffman tree. The compressed size in the DCX header is updated, and the stream is
encrypted again with the original IV.

Literals are stored without entropy coding. A new Huffman tree would replace the
one that blocks far behind the range may still reuse.

Each cell is compressed on its own, so it assumes the repeat offsets a frame starts
with. Small blocks with a single 3-byte match, placed among uncompressed bytes, set
those offsets before a cell. After the last cell, a short uncompressed tail restores
the offsets the next block expects.

The result is decoded and compared with the intended data before it is used. If no
layout matches and fits, with up to four more cells added to the range, that range
is written as Raw blocks. If those do not fit either, `shrinkRawZSTDCells` compresses
the Raw blocks of earlier changes and the change is tried once more. After that it is
refused and the save stays as it was.

It is not verified that a console loads these blocks.

---

## Frames compressed by Save Forge

A change to a PC save compresses the whole regulation again. The frame then has a
content size, a checksum and 128 KB blocks, and it keeps them when the save is
converted to PS4. Its blocks cannot be replaced one by one.

`hasGameZSTDFrame` recognises such a frame by its header. The first change on PS4 runs
`rebuildGameZSTDFrame`, which compresses all the data into a frame with the game's
header and one block for every 64 KB. In the save used for the check, 344 KB stayed
free.

Unlike the game, the encoder lets blocks reuse the symbol tables of earlier ones, in
runs of up to 41 blocks. Replacing one of them can mean replacing the rest of its run.
When a later change fails and `hasLinkedZSTDBlocks` finds such blocks, the frame is
built again. None of the three game saves checked contains them, so this does not
affect frames written by the game.

The rebuilt frame decodes correctly with zstd. It is not verified that a console loads
it.

---

## Capacity check

Raw blocks expand the stream (no compression). The patched stream must fit within the original AES-CBC ciphertext allocation (`len(ud11) - regStart - 16`). This is checked before encrypting:

```go
if len(newRegBlob) > originalCiphertextLen {
    return nil, fmt.Errorf("patched regulation blob (%d bytes) exceeds ciphertext capacity (%d bytes)", ...)
}
```

In practice, the expanded Raw blocks for NetworkParam.param are well within capacity because regulation.bin is padded to a fixed AES block boundary.

---

## Idempotency

A second call to `patchZSTDStreamRawBlock` on an already-patched stream works correctly: `walkZSTDBlocks` accepts target blocks of type 0 (Raw) in addition to type 2 (Compressed).

---

## PC path (unchanged)

PC saves use `compressDCX` + MD5 recalculation. The MD5 covers `ud11[0x10:]` and is stored in `ud11[0:0x10]`. Since the game validates only the MD5 (not block-level ciphertext fidelity), any valid ZSTD encoding is accepted.

---

## Sources

- `backend/core/regulation.go` — `PatchNetworkParams`, `patchZSTDStreamRawBlock`, `repackRegulationToFit`, `repackRegulationSmall`, `patchZSTDStreamSmallBlocks`, `shrinkRawZSTDCells`, `rebuildGameZSTDFrame`, `makeRawBlockHeader`
- `backend/core/zstd_blocks.go` — `walkZSTDBlocks`, `compressZSTDCells`, `restoreZSTDHuffmanTree`
- `backend/core/regulation_small_test.go` — tests of the small blocks
- `backend/core/regulation_full_save_test.go` — tests of full and converted saves
- `tests/regulation_test.go` — `TestPatchNetworkParams_PC_RoundTrip`, `TestPatchNetworkParams_PS4_RoundTrip`
- `tmp/scripts/gen_rawblock_ps4.go` — reference script used to generate and verify the rawblock approach
- ZSTD frame format: RFC 8878 / zstd spec §3.1 (Block_Header encoding)
