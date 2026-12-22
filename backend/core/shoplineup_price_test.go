package core

import (
	"encoding/binary"
	"testing"
)

const (
	synthSellItem  = uint32(0x40000000 + 111)
	synthSellValue = 100
)

func syntheticParam(paramType string, firstRow int32, rows, rowSize int, fill func(row []byte)) []byte {
	typeOff := paramRowEntryOff + rows*paramRowEntrySize
	dataOff := typeOff + 0x40
	p := make([]byte, dataOff+rows*rowSize)
	binary.LittleEndian.PutUint16(p[paramOffDefDataVersion:], shopLineupDefDataVer)
	binary.LittleEndian.PutUint16(p[paramOffRowCount:], uint16(rows))
	binary.LittleEndian.PutUint64(p[paramOffParamTypeOff:], uint64(typeOff))
	p[paramOffFormatFlags] = shopLineupFormatFlags
	p[paramOffFormatVersion] = shopLineupFormatVer
	copy(p[typeOff:], paramType)
	for i := range rows {
		entry := paramRowEntryOff + i*paramRowEntrySize
		off := dataOff + i*rowSize
		binary.LittleEndian.PutUint32(p[entry:], uint32(firstRow+int32(i)))
		binary.LittleEndian.PutUint64(p[entry+8:], uint64(off))
		fill(p[off : off+rowSize])
	}
	return p
}

// syntheticShopUserData11 holds a full ShopLineupParam and two goods rows.
func syntheticShopUserData11(t *testing.T) []byte {
	t.Helper()
	goods := shopEquipParams[3]
	shop := syntheticParam(shopLineupParamType, 100000, shopLineupRowCount, shopLineupRowSize,
		func(row []byte) { binary.LittleEndian.PutUint32(row[shopOffMtrlID:], 0xFFFFFFFF) })
	equip := syntheticParam(goods.paramType, 111, 2, goods.rowSize,
		func(row []byte) { binary.LittleEndian.PutUint32(row[goods.sellValueOffset:], synthSellValue) })
	bnd4 := syntheticBND4(0x30000,
		map[string][]byte{shopLineupParamName: shop, goods.fileName: equip},
		map[string]int{shopLineupParamName: 0x1000, goods.fileName: 0x20000})

	dcx, err := compressDCX(bnd4, dcxFormatZSTD)
	if err != nil {
		t.Fatalf("compressDCX: %v", err)
	}
	encrypted, err := encryptRegulation(dcx, make([]byte, 16), (len(dcx)+0x1000)&^0xF)
	if err != nil {
		t.Fatalf("encryptRegulation: %v", err)
	}
	ud11 := make([]byte, ud11MD5Size+ud11UnkSize)
	ud11[ud11MD5Size], ud11[ud11MD5Size+1] = 0x20, 0x47
	return append(ud11, encrypted...)
}

func TestPatchShopLineupSameItemAtTwoPrices(t *testing.T) {
	cases := []struct {
		name   string
		prices [2]int32
		want   int32
	}{
		{"lower first", [2]int32{10, 20}, 10},
		{"lower last", [2]int32{20, 10}, 10},
		{"one above the sell value", [2]int32{500, 30}, 30},
		{"both above the sell value", [2]int32{500, 600}, synthSellValue},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			edits := []ShopRowEdit{
				{RowID: 100000, ItemID: synthSellItem, Value: tc.prices[0], SellQuantity: -1},
				{RowID: 100002, ItemID: synthSellItem, Value: tc.prices[1], SellQuantity: -1},
			}
			patched, err := PatchShopLineup(syntheticShopUserData11(t), edits)
			if err != nil {
				t.Fatalf("PatchShopLineup: %v", err)
			}
			bnd4, _, _, err := openShopRegulation(patched)
			if err != nil {
				t.Fatalf("open: %v", err)
			}
			goods, err := openEquipParamTable(bnd4, shopEquipParams[3])
			if err != nil {
				t.Fatalf("goods: %v", err)
			}
			got := int32(binary.LittleEndian.Uint32(goods.rowByID[111][shopEquipParams[3].sellValueOffset:]))
			if got != tc.want {
				t.Errorf("sellValue = %d, want %d", got, tc.want)
			}
		})
	}
}
