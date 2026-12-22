# 49 — PS4 NetworkParam Patch: strategia Raw-Block ZSTD

> **Type**: Design doc
> **Status**: ✅ Implemented
> **Scope**: Jak `PatchNetworkParams` modyfikuje regulation.bin na PS4 bez wywoływania crashu na ekranie tytułowym.

---

## Problem

Po zastosowaniu presetu sieciowego (najazdy, przywoływanie, host) i wgraniu zmodyfikowanego save'a na PS4, gra crashowała na ekranie tytułowym ("Press any button").

**Przyczyna**: `PatchNetworkParams` wywoływał `compressDCX` do rekompresji ramki ZSTD regulation.bin po patchowaniu. Enkoder ZSTD klauspost produkuje ramkę z innymi flagami nagłówka niż enkoder FromSoftware:

| Parametr | FromSoftware | klauspost `SpeedDefault` |
|---|---|---|
| Bajt FHD | `0x00` | `0x84` |
| Pole Content size | nieobecne | obecne (8 bajtów) |
| Flaga checksum | wyłączona | włączona |
| Window descriptor | obecny, 64 MB | inna wartość |

Inny plaintext → inny ciphertext. Gra na PS4 weryfikuje integralność ciphertextu (zaszyfrowany blok AES-256-CBC musi być identyczny bajt po bajcie z tym, czego oczekuje) i odrzuca plik, co powoduje crash.

**PC nie jest dotknięty**, bo gra na PC weryfikuje tylko 16-bajtowy prefiks MD5 (obejmujący `ud11[0x10:]`), który jest przeliczany po patchowaniu.

---

## Detekcja

| Platforma | `ud11RegulationOffset()` zwraca | Powód |
|---|---|---|
| PS4 | `ud11UnkSize = 0x10` | brak prefiksu MD5 |
| PC | `ud11MD5Size + ud11UnkSize = 0x20` | 16-bajtowy prefiks MD5 w `ud11[0:0x10]` |

`PatchNetworkParams` rozgałęzia się na podstawie `regStart == ud11UnkSize` (ścieżka PS4) vs `regStart == ud11MD5Size+ud11UnkSize` (ścieżka PC).

---

## Rozwiązanie: zastępowanie bloków Raw ZSTD

Zamiast dekompresji i rekompresji całego strumienia, zastępujemy tylko konkretny blok (lub bloki) ZSTD zawierający patchowane pola **blokami Raw** (Block_Type=0). Wszystkie pozostałe bloki pozostają identyczne bajt po bajcie z oryginałem. Wynikowy strumień jest następnie szyfrowany AES-CBC z oryginalnym IV.

### Dlaczego to działa

- Nagłówek ramki ZSTD (magic, FHD, window descriptor) pozostaje niezmieniony.
- Bloki poza zakresem patcha są identyczne bajt po bajcie z oryginalnym ciphertextem.
- Blok Raw niesie nieskompresowany payload — dekompressor traktuje go jako bajty dosłowne, bez potrzeby drzewa Huffmana.
- Jedyne zmieniające się bajty w strumieniu to zastąpione bloki. Szyfr AES-CBC propaguje zmiany przez kolejne 16-bajtowe bloki szyfrogramu, ale PS4 nie weryfikuje sum kontrolnych poszczególnych bloków — wystarczy, że deszyfrowanie i dekompresja DCX się powiodą.

### Układ bloków

Gra zapisuje 64 KB plaintextu na blok, a ostatni blok jest krótszy. Save
przepakowany przez Save Forge na PC ma bloki po 128 KB. Dlatego kod odczytuje
rozmiary bloków ze strumienia: `walkZSTDBlocks` dekoduje nagłówki sekwencji
każdego bloku, żeby ustalić, ile bajtów on daje.

### Zakres pól NetworkParam

Patchowane pola rozciągają się od `offsetReloadSignIntervalTime2` (`0x1C`) przez `offsetVisitorDownloadSpan+3` (`0x24B`) w danych wiersza NetworkParam. Oba punkty krańcowe wyrażone są jako absolutne offsety BND4:

```
firstBND4 = paramOffset + rowDataOffset + 0x1C
lastBND4  = paramOffset + rowDataOffset + 0x24B
```

Jeśli dane wiersza przekraczają granicę bloku, zastępowane są wszystkie bloki od pierwszego do ostatniego, których dotyczą.

### Stan, od którego zależy następny blok

Blok Compressed może korzystać z tego, co zostawił poprzedni: historii
powtarzanych offsetów, drzewa Huffmana albo tablic symboli. Blok Raw nie zostawia
żadnej z tych rzeczy.

- W regulation 1.17 następny blok polega na powtarzanych offsetach. Odtwarzają je
  najwyżej trzy małe bloki Compressed wstawione między bloki Raw, każdy
  z pojedynczym dopasowaniem długości 3 bajtów.
- Gdy brakuje drzewa Huffmana albo tablicy symboli, zastępowany zakres rośnie po
  jednym bloku.

Po każdej próbie cały strumień jest dekodowany i porównywany ze zmienionymi
danymi. Jeśli żaden układ się nie zgadza, zmiana jest odrzucana, a save zostaje
bez zmian.

---

## Implementacja

`patchZSTDStreamRawBlock(regBlob, bnd4 []byte, firstBND4, lastBND4 int) ([]byte, error)`  
w `backend/core/regulation.go`

Kroki:
1. Wyodrębnij strumień ZSTD z `regBlob[76 : 76+compSize]`.
2. Znajdź pierwszy i ostatni blok według zakresów plaintextu.
3. Przejdź wszystkie bloki przez `walkZSTDBlocks` i sprawdź, że dokładnie pokrywają dane.
4. Spróbuj samych bloków Raw (wystarcza dla 1.16), potem bloków Raw z odtworzonymi offsetami.
5. Zdekoduj wynik i porównaj ze zmienionymi danymi.
6. Przy niezgodności dołącz następny blok do zakresu i spróbuj ponownie. Ostatni blok ramki nigdy nie jest zastępowany.
7. Zapisz nowy DCX: skopiuj `regBlob[:76]`, zaktualizuj `compressedSize` na offsecie `[32:36]` (big-endian), dołącz nowy strumień.

`walkZSTDBlocks(stream []byte, maxBlocks int) ([]zstdBlock, error)`  
W `backend/core/zstd_blocks.go`. Zwraca każdy blok z położeniem w strumieniu, zakresem danych, które daje, i powtarzanymi offsetami, które zostawia. Literały nie są dekodowane.

`makeRawBlockHeader(dataSize int, last bool) []byte`  
Zwraca 3-bajtowy nagłówek bloku ZSTD: `Block_Size << 3 | Last_Block_Bit`.

---

## Sprawdzenie pojemności

Bloki Raw zwiększają strumień (brak kompresji). Spatchowany strumień musi zmieścić się w oryginalnej alokacji ciphertextu AES-CBC (`len(ud11) - regStart - 16`). Jest to sprawdzane przed szyfrowaniem:

```go
if len(newRegBlob) > originalCiphertextLen {
    return nil, fmt.Errorf("patched regulation blob (%d bytes) exceeds ciphertext capacity (%d bytes)", ...)
}
```

W praktyce rozszerzone bloki Raw dla NetworkParam.param mieszczą się z dużym zapasem, ponieważ regulation.bin jest wypełniony do stałej granicy bloku AES.

---

## Idempotentność

Drugie wywołanie `patchZSTDStreamRawBlock` na już spatchowanym strumieniu działa poprawnie: `walkZSTDBlocks` akceptuje bloki docelowe typu 0 (Raw) oprócz typu 2 (Compressed).

---

## Ścieżka PC (bez zmian)

Save'y PC używają `compressDCX` + przeliczenie MD5. MD5 obejmuje `ud11[0x10:]` i jest przechowywany w `ud11[0:0x10]`. Ponieważ gra weryfikuje tylko MD5 (nie integralność ciphertextu na poziomie bloków), każde poprawne kodowanie ZSTD jest akceptowane.

---

## Źródła

- `backend/core/regulation.go` — `PatchNetworkParams`, `patchZSTDStreamRawBlock`, `walkZSTDBlocks`, `makeRawBlockHeader`
- `tests/regulation_test.go` — `TestPatchNetworkParams_PC_RoundTrip`, `TestPatchNetworkParams_PS4_RoundTrip`
- `tmp/scripts/gen_rawblock_ps4.go` — skrypt referencyjny użyty do wygenerowania i weryfikacji podejścia rawblock
- Format ramki ZSTD: RFC 8878 / zstd spec §3.1 (kodowanie Block_Header)
