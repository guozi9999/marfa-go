// 定义小极品属性及客户端物品实例的二进制格式。
package protocol

import "encoding/binary"

// ItemInstanceSize 是列表中单个物品实例的字节数。
const ItemInstanceSize = 11

// 写入物品索引、耐久、实例编号和小极品属性。空装备槽全为零。
func PutItemInstance(dst []byte, item *UserItem) {
	if item == nil {
		clear(dst[:ItemInstanceSize])
		return
	}
	binary.LittleEndian.PutUint16(dst[0:2], item.WIndex)
	binary.LittleEndian.PutUint16(dst[2:4], item.Dura)
	binary.LittleEndian.PutUint16(dst[4:6], item.DuraMax)
	binary.LittleEndian.PutUint32(dst[6:10], uint32(item.MakeIndex))
	dst[10] = item.LootBonus
}

// 解码客户端物品列表中的一条记录，记录长度由调用方检查。
func ReadItemInstance(src []byte) UserItem {
	return UserItem{
		WIndex:    binary.LittleEndian.Uint16(src[0:2]),
		Dura:      binary.LittleEndian.Uint16(src[2:4]),
		DuraMax:   binary.LittleEndian.Uint16(src[4:6]),
		MakeIndex: int32(binary.LittleEndian.Uint32(src[6:10])),
		LootBonus: src[10],
	}
}

// 解出攻击、魔法、道术的小极品加成。0 表示普通物品，1–10、11–20、21–30 分别对应三种属性。
func LootBonusStats(value byte) (dc, mc, sc int) {
	switch {
	case value >= 1 && value <= 10:
		dc = int(value)
	case value >= 11 && value <= 20:
		mc = int(value) - 10
	case value >= 21 && value <= 30:
		sc = int(value) - 20
	}
	return
}
