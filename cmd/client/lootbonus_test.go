// 验证客户端同步小极品装备并在悬浮提示中展示随机属性。
package main

import (
	"encoding/binary"
	"strings"
	"testing"

	"github.com/guozi9999/marfago/internal/protocol"
)

// 验证多件同步记录的边界以及背包和装备提示中的三类加成。
func TestLootBonusItemSyncAndTooltip(t *testing.T) {
	gs := newTooltipState()
	gs.ItemDefs = map[int]*ClientItemDef{1: {Name: "长剑", StdMode: 5}}
	equip := make([]byte, len(gs.UseItems)*protocol.ItemInstanceSize)
	cases := []struct {
		roll uint16
		hint string
	}{
		{10, "小极品  攻击 +10"}, {11, "小极品  魔法 +1"}, {30, "小极品  道术 +10"},
		{protocol.LootBonusStatFirst + 20, "小极品  攻击 +20"},
		{protocol.EncodeLootBonusStat(0, 88), "小极品  攻击 +88"},
		{protocol.EncodeLootBonusStat(1, 100), "小极品  魔法 +100"},
		{protocol.LootBonusSkillFirst + 1, "小极品  技能：大火球（法师以外职业可用）"},
	}
	bag := make([]byte, 2+len(cases)*protocol.ItemInstanceSize)
	binary.LittleEndian.PutUint16(bag, uint16(len(cases)))
	for i, tc := range cases {
		instance := &protocol.UserItem{WIndex: 1, MakeIndex: int32(100 + i), Dura: 500, DuraMax: 1000, LootBonus: tc.roll}
		protocol.PutItemInstance(bag[2+i*protocol.ItemInstanceSize:], instance)
		protocol.PutItemInstance(equip[i*protocol.ItemInstanceSize:], instance)
	}
	gs.ParseBagItems(string(bag))
	gs.ParseUseItems(string(equip))
	for i, tc := range cases {
		if gs.BagItems[i] == nil || gs.UseItems[i] == nil || gs.BagItems[i].MakeIndex != int32(100+i) || gs.UseItems[i].LootBonus != tc.roll {
			t.Fatalf("物品记录 %d 同步错误", i)
		}
		worn := gs.bagItemFromInstance(gs.UseItems[i])
		for _, item := range []*BagItem{gs.BagItems[i], &worn} {
			text, _ := GetMouseItemInfo(gs, item)
			if !strings.Contains(text, tc.hint) {
				t.Errorf("提示 %q 缺少 %q", text, tc.hint)
			}
		}
	}
}

// 验证小极品属性与附带技能分别使用橙色和紫色名称，普通物品不着色。
func TestLootBonusNameColor(t *testing.T) {
	if _, ok := lootBonusNameColor(0); ok {
		t.Fatal("普通物品不应着色")
	}
	if _, ok := lootBonusNameColor(protocol.LootBonusStatFirst); ok {
		t.Fatal("0 点属性不应视为小极品")
	}
	if c, ok := lootBonusNameColor(protocol.LootBonusStatFirst + 5); !ok || c != lootBonusStatColor {
		t.Fatal("小极品属性名称应为橙色")
	}
	if c, ok := lootBonusNameColor(protocol.EncodeLootBonusStat(2, 95)); !ok || c != lootBonusStatColor {
		t.Fatal("扩展小极品属性(+95)名称应为橙色")
	}
	if c, ok := lootBonusNameColor(protocol.LootBonusSkillFirst + 1); !ok || c != lootBonusSkillColor {
		t.Fatal("附带技能装备名称应为紫色")
	}
	if c, ok := lootBonusNameColor(12); !ok || c != lootBonusStatColor {
		t.Fatal("旧存档小极品属性应使用橙色")
	}
}

// 验证物品提示首行名称独立着色，其余行保持原颜色。
func TestLootBonusTooltipColorsNameLine(t *testing.T) {
	s := &PlayScene{}
	skill := &BagItem{LootBonus: protocol.LootBonusSkillFirst + 1}
	s.showItemTooltip(1, 2, skill, "长剑\\攻击:1-2", [4]float32{1, 1, 1, 1}, false)
	if !s.tooltip.visible || !s.tooltip.hasNameColor || s.tooltip.nameColor != lootBonusSkillColor {
		t.Fatal("技能小极品提示名称未使用紫色")
	}
	s.showItemTooltip(1, 2, &BagItem{}, "铁剑", [4]float32{1, 1, 1, 1}, false)
	if s.tooltip.hasNameColor {
		t.Fatal("普通物品提示不应单独着色名称")
	}
}

// 验证地面掉落名称携带的小极品编码被解析并用于名称颜色。
func TestGroundItemLootBonusColor(t *testing.T) {
	s := &PlayScene{groundItems: make(map[int32]*GroundItemInfo)}
	bonus := uint16(protocol.LootBonusSkillFirst + 1)
	s.AddGroundItem(9, 1, 2, 3, "裁决之杖\x00"+string(protocol.EncodeLootBonusGround(bonus)))
	gi := s.groundItems[9]
	if gi == nil || gi.Name != "裁决之杖" || gi.LootBonus != bonus {
		t.Fatalf("地面物品解析=%+v", gi)
	}
	if got := s.groundItemNameColor(gi.Name, gi.LootBonus); got != lootBonusSkillColor {
		t.Fatal("地面技能小极品名称应为紫色")
	}
	ext := protocol.EncodeLootBonusStat(0, 77)
	s.AddGroundItem(10, 2, 2, 3, "屠龙\x00"+string(protocol.EncodeLootBonusGround(ext)))
	gi2 := s.groundItems[10]
	if gi2 == nil || gi2.LootBonus != ext || s.groundItemNameColor(gi2.Name, gi2.LootBonus) != lootBonusStatColor {
		t.Fatalf("地面扩展小极品解析异常：%+v", gi2)
	}
}
