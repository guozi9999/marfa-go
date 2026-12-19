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
		roll byte
		hint string
	}{
		{10, "小极品  攻击 +10"}, {11, "小极品  魔法 +1"}, {30, "小极品  道术 +10"},
		{protocol.LootBonusStatFirst + 20, "小极品  攻击 +20"},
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
