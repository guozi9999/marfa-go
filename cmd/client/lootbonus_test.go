// 验证客户端同步小极品装备并在悬浮提示中展示随机属性。
package main

import (
	"encoding/binary"
	"strings"
	"testing"

	"github.com/guozi9999/marfago/internal/protocol"
)

// 验证多件同步记录的边界以及背包和装备提示中行内叠加的小极品属性。
func TestLootBonusItemSyncAndTooltip(t *testing.T) {
	gs := newTooltipState()
	gs.ItemDefs = map[int]*ClientItemDef{1: {Name: "长剑", StdMode: 5, DC: 2, DCMax: 5}}
	equip := make([]byte, len(gs.UseItems)*protocol.ItemInstanceSize)
	cases := []struct {
		roll   uint16
		hint   string
		forbid string
	}{
		{10, "攻击:12-15(+10)", "小极品  攻击"},
		{11, "魔法:1-1(+1)", "小极品  魔法"},
		{30, "道术:10-10(+10)", "小极品  道术"},
		{protocol.LootBonusStatFirst + 20, "攻击:22-25(+20)", "小极品  攻击"},
		{protocol.EncodeLootBonusStat(0, 88), "攻击:90-93(+88)", "小极品  攻击"},
		{protocol.EncodeLootBonusStat(1, 100), "魔法:100-100(+100)", "小极品  魔法"},
		{protocol.LootBonusSkillFirst + 1, "小极品  技能：大火球（法师以外职业可用）", ""},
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
			if tc.forbid != "" && strings.Contains(text, tc.forbid) {
				t.Errorf("提示 %q 不应再单独输出 %q", text, tc.forbid)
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

// 验证物品提示首行名称和行内 (+N) 加点标注按小极品类型独立着色。
func TestLootBonusTooltipColorsNameLine(t *testing.T) {
	s := &PlayScene{}
	white := [4]float32{1, 1, 1, 1}
	stat := &BagItem{LootBonus: protocol.EncodeLootBonusStat(0, 12)}
	s.showItemTooltip(1, 2, stat, "裁决之杖\\攻击:12-42(+12)", white, false)
	if !s.tooltip.visible || !s.tooltip.hasNameColor || s.tooltip.nameColor != lootBonusStatColor || !s.tooltip.hasBonusStat {
		t.Fatal("属性小极品提示未启用橙色名称与行内加点着色")
	}
	spans := splitTooltipLineSpans("攻击:12-42(+12) 魔法:0-0", white, true, false)
	if len(spans) != 3 ||
		spans[0] != (tooltipSpan{text: "攻击:12-42", color: white}) ||
		spans[1] != (tooltipSpan{text: "(+12)", color: lootBonusStatColor}) ||
		spans[2] != (tooltipSpan{text: " 魔法:0-0", color: white}) {
		t.Fatalf("行内加点分段着色异常: %+v", spans)
	}

	skill := &BagItem{LootBonus: protocol.LootBonusSkillFirst + 1}
	s.showItemTooltip(1, 2, skill, "长剑\\攻击:1-2\\小极品  技能：大火球（法师以外职业可用）", white, false)
	if !s.tooltip.visible || !s.tooltip.hasNameColor || s.tooltip.nameColor != lootBonusSkillColor || !s.tooltip.hasBonusSkill {
		t.Fatal("技能小极品提示名称未使用紫色")
	}
	skillSpans := splitTooltipLineSpans("小极品  技能：大火球（法师以外职业可用）", white, false, true)
	if len(skillSpans) != 1 || skillSpans[0].color != lootBonusSkillColor {
		t.Fatalf("技能行着色异常: %+v", skillSpans)
	}

	s.showItemTooltip(1, 2, &BagItem{}, "铁剑", white, false)
	if s.tooltip.hasNameColor || s.tooltip.hasBonusStat || s.tooltip.hasBonusSkill {
		t.Fatal("普通物品提示不应单独着色名称或加点")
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
