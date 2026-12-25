// 定义小极品属性及客户端物品实例的二进制格式。
package protocol

import "encoding/binary"

// ItemInstanceSize 是列表中单个物品实例的字节数（含 2 字节 uint16 小极品编码）。
const ItemInstanceSize = 12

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
	binary.LittleEndian.PutUint16(dst[10:12], item.LootBonus)
}

// 解码客户端物品列表中的一条记录，记录长度由调用方检查。
func ReadItemInstance(src []byte) UserItem {
	return UserItem{
		WIndex:    binary.LittleEndian.Uint16(src[0:2]),
		Dura:      binary.LittleEndian.Uint16(src[2:4]),
		DuraMax:   binary.LittleEndian.Uint16(src[4:6]),
		MakeIndex: int32(binary.LittleEndian.Uint32(src[6:10])),
		LootBonus: binary.LittleEndian.Uint16(src[10:12]),
	}
}

// EncodeLootBonusGround 编码地面物品名称尾部的 LootBonus 字节（<=255 用 1 字节保持兼容，>255 用 2 字节小端）。
func EncodeLootBonusGround(bonus uint16) []byte {
	if bonus <= 0xFF {
		return []byte{byte(bonus)}
	}
	var b [2]byte
	binary.LittleEndian.PutUint16(b[:], bonus)
	return b[:]
}

// DecodeLootBonusGround 解码地面物品名称尾部的 LootBonus 字节（兼容 1 字节和 2 字节编码）。
func DecodeLootBonusGround(raw []byte) uint16 {
	if len(raw) >= 2 {
		return binary.LittleEndian.Uint16(raw[:2])
	}
	if len(raw) == 1 {
		return uint16(raw[0])
	}
	return 0
}

const (
	LootBonusStatFirst      = 31
	LootBonusStatRolls      = 3 * 21
	LootBonusSkillFirst     = LootBonusStatFirst + LootBonusStatRolls
	LootBonusMaxStat        = 100
	LootBonusExtStatFirst   = 256
	LootBonusExtStatSpan    = LootBonusMaxStat + 1
	LootBonusExtStatEnd     = LootBonusExtStatFirst + 3*LootBonusExtStatSpan
	LootBonusDefaultSkillsN = 5 // 前 5 个为默认经典跨职业小极品技能
)

// EncodeLootBonusStat 将属性类型（0=攻击，1=魔法，2=道术）和点数（0..100）编码为 uint16。
// 0..20 沿用经典编码（31..93），21..100 使用扩展区（256..558），老存档与默认配置保持 100% 兼容。
func EncodeLootBonusStat(kind, points int) uint16 {
	if kind < 0 {
		kind = 0
	} else if kind > 2 {
		kind = 2
	}
	if points < 0 {
		points = 0
	} else if points > LootBonusMaxStat {
		points = LootBonusMaxStat
	}
	if points <= 20 {
		return uint16(LootBonusStatFirst + kind*21 + points)
	}
	return uint16(LootBonusExtStatFirst + kind*LootBonusExtStatSpan + points)
}

// 解出攻击、魔法、道术的小极品加成，兼容已有存档中的 1–30、经典 31–93 及扩展 256–558（最高 +100）。
func LootBonusStats(value uint16) (dc, mc, sc int) {
	if value >= LootBonusExtStatFirst && value < LootBonusExtStatEnd {
		roll := int(value) - LootBonusExtStatFirst
		points := roll % LootBonusExtStatSpan
		switch roll / LootBonusExtStatSpan {
		case 0:
			return points, 0, 0
		case 1:
			return 0, points, 0
		case 2:
			return 0, 0, points
		}
	}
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

// LootBonusSkillInfo 描述一个可附着在小极品装备上的技能。
type LootBonusSkillInfo struct {
	Code uint16 `json:"code"`
	ID   int    `json:"id"`
	Job  byte   `json:"job"`
	Name string `json:"name"`
}

// 技能顺序决定物品存档和网络编码，新增技能必须追加到末尾以兼容旧存档。
// 前 5 项为原版默认经典技能。
var lootBonusSkills = [...]struct {
	id   int
	job  byte
	name string
}{
	// 默认 5 项（索引 0..4，勿改顺序）
	{27, 0, "野蛮冲撞"},
	{5, 1, "大火球"},
	{31, 1, "魔法盾"},
	{19, 2, "集体隐身术"},
	{29, 2, "群体治愈术"},
	// 扩展可用主动技能（追加于末尾）
	{26, 0, "烈火剑法"},
	{35, 0, "狮子吼"},
	{39, 0, "彻地钉"},
	{41, 0, "逐日剑法"},
	{1, 1, "火球术"},
	{8, 1, "抗拒火环"},
	{9, 1, "地狱火"},
	{10, 1, "疾光电影"},
	{11, 1, "雷电术"},
	{20, 1, "诱惑之光"},
	{21, 1, "瞬息移动"},
	{22, 1, "火墙"},
	{23, 1, "爆裂火焰"},
	{24, 1, "地狱雷光"},
	{32, 1, "圣言术"},
	{33, 1, "冰咆哮"},
	{45, 1, "灭天火"},
	{47, 1, "火龙气焰"},
	{58, 1, "流星火雨"},
	{2, 2, "治愈术"},
	{6, 2, "施毒术"},
	{13, 2, "灵魂火符"},
	{14, 2, "幽灵盾"},
	{15, 2, "神圣战甲术"},
	{16, 2, "困魔咒"},
	{17, 2, "召唤骷髅"},
	{18, 2, "隐身术"},
	{28, 2, "心灵启示"},
	{30, 2, "召唤神兽"},
	{48, 2, "气功波"},
	{50, 2, "无极真气"},
	{55, 2, "噬血术"},
}

const LootBonusSkillCount = len(lootBonusSkills)

// LootBonusAllSkills 返回协议支持的全部小极品附带技能清单。
func LootBonusAllSkills() []LootBonusSkillInfo {
	out := make([]LootBonusSkillInfo, len(lootBonusSkills))
	for i, s := range lootBonusSkills {
		out[i] = LootBonusSkillInfo{
			Code: uint16(LootBonusSkillFirst + i),
			ID:   s.id,
			Job:  s.job,
			Name: s.name,
		}
	}
	return out
}

// LootBonusSkillByID 按技能编号查找对应的小极品编码。
func LootBonusSkillByID(magID int) (uint16, bool) {
	for i, s := range lootBonusSkills {
		if s.id == magID {
			return uint16(LootBonusSkillFirst + i), true
		}
	}
	return 0, false
}

// LootBonusSkillByName 按技能名称查找对应的小极品编码。
func LootBonusSkillByName(name string) (uint16, bool) {
	for i, s := range lootBonusSkills {
		if s.name == name {
			return uint16(LootBonusSkillFirst + i), true
		}
	}
	return 0, false
}

// LootBonusSkill 解释物品附带的技能，普通物品和属性加成返回零编号。
func LootBonusSkill(value uint16) (id int, job byte, name string) {
	if value < LootBonusSkillFirst {
		return 0, 0, ""
	}
	index := int(value) - LootBonusSkillFirst
	if index < 0 || index >= LootBonusSkillCount {
		return 0, 0, ""
	}
	skill := lootBonusSkills[index]
	return skill.id, skill.job, skill.name
}
