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

const (
	LootBonusStatFirst  = 31
	LootBonusStatRolls  = 3 * 21
	LootBonusSkillFirst = LootBonusStatFirst + LootBonusStatRolls
)

// 解出攻击、魔法、道术的小极品加成，兼容已有存档中的 1–30。
func LootBonusStats(value byte) (dc, mc, sc int) {
	if value >= LootBonusStatFirst && value < LootBonusSkillFirst {
		roll := int(value) - LootBonusStatFirst
		points := roll % 21
		switch roll / 21 {
		case 0:
			return points, 0, 0
		case 1:
			return 0, points, 0
		case 2:
			return 0, 0, points
		}
	}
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

// 技能顺序决定物品存档和网络编码，新增技能须追加到末尾。
var lootBonusSkills = [...]struct {
	id   int
	job  byte
	name string
}{
	{27, 0, "野蛮冲撞"},
	{5, 1, "大火球"},
	{31, 1, "魔法盾"},
	{19, 2, "集体隐身术"},
	{29, 2, "群体治愈术"},
}

const LootBonusSkillCount = len(lootBonusSkills)

// LootBonusSkill 解释物品附带的技能，普通物品和属性加成返回零编号。
func LootBonusSkill(value byte) (id int, job byte, name string) {
	index := int(value) - LootBonusSkillFirst
	if index < 0 || index >= LootBonusSkillCount {
		return 0, 0, ""
	}
	skill := lootBonusSkills[index]
	return skill.id, skill.job, skill.name
}
