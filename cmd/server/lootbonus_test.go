// 验证怪物掉落小极品的生成、装备属性及存档。
package main

import (
	"path/filepath"
	"testing"

	"github.com/pyq0109/mirgo/internal/protocol"
	"github.com/pyq0109/mirgo/internal/storage"
)

// 验证必出、关闭、非装备以及地面和尸体两种生成方式。
func TestMonsterLootBonus(t *testing.T) {
	cfg := &ServerConfig{}
	if cfg.GetAddValueChance() != 10 {
		t.Fatal("默认小极品概率应为 1/10")
	}
	defs := []ItemDef{
		{Idx: 1, Name: "武器", StdMode: 5},
		{Idx: 2, Name: "衣服", StdMode: 10},
		{Idx: 3, Name: "戒指", StdMode: 22},
		{Idx: 4, Name: "负重鞋", StdMode: 62},
		{Idx: 5, Name: "宝石", StdMode: 63},
		{Idx: 6, Name: "盾牌", StdMode: 28},
		{Idx: 7, Name: "药水", StdMode: 0},
		{Idx: 8, Name: "符纸", StdMode: 25},
		{Idx: 9, Name: "肉", StdMode: 40},
	}
	db := newTestItemDB(defs...)
	id := int32(42)
	for _, chance := range []int{1, -1} {
		cfg.Drop.AddValueChance = chance
		for _, def := range defs {
			for _, ground := range []bool{true, false} {
				_, item := createDropItem(db, def.Name, &id, cfg, ground)
				dc, mc, sc := protocol.LootBonusStats(item.LootBonus)
				wantBonus := chance == 1 && def.Idx <= 6
				if wantBonus {
					stats := []int{dc, mc, sc}
					count := 0
					for _, value := range stats {
						if value > 0 {
							count++
						}
					}
					if count != 1 || dc+mc+sc > 10 {
						t.Fatalf("%s 的小极品应只增加一项 1–10 点，实际 %d/%d/%d", def.Name, dc, mc, sc)
					}
				} else if item.LootBonus != 0 {
					t.Fatalf("%s 在分母 %d 时获得了小极品 %#v", def.Name, chance, item)
				}
			}
		}
	}
}

// 验证加成改变属性上下限，装备损坏或取下后加成消失。
func TestLootBonusEquippedAbility(t *testing.T) {
	p := NewPlayObject(nil, "测试", 1)
	p.ItemDB = newTestItemDB(
		ItemDef{Idx: 1, StdMode: 5},
		ItemDef{Idx: 2, StdMode: 62},
		ItemDef{Idx: 3, StdMode: 63},
	)
	p.RecalcAbilitys()
	dc, mc, sc := p.WAbil.DC, p.WAbil.MC, p.WAbil.SC
	p.UseItems[protocol.UWeapon] = &protocol.UserItem{WIndex: 1, Dura: 1, LootBonus: 10}
	p.UseItems[protocol.UBoots] = &protocol.UserItem{WIndex: 2, Dura: 1, LootBonus: 11}
	p.UseItems[protocol.UCharm] = &protocol.UserItem{WIndex: 3, Dura: 1, LootBonus: 30}
	p.RecalcAbilitys()
	if p.WAbil.DC != dc+makeLong(10, 10) || p.WAbil.MC != mc+makeLong(1, 1) || p.WAbil.SC != sc+makeLong(10, 10) {
		t.Fatalf("穿戴后的攻击、魔法或道术区间不符，实际 %x/%x/%x", p.WAbil.DC, p.WAbil.MC, p.WAbil.SC)
	}
	p.UseItems[protocol.UWeapon].Dura = 0
	p.UseItems[protocol.UBoots] = nil
	p.UseItems[protocol.UCharm] = nil
	p.RecalcAbilitys()
	if p.WAbil.DC != dc || p.WAbil.MC != mc || p.WAbil.SC != sc {
		t.Fatal("损坏或取下的装备仍提供小极品加成")
	}
}

// 验证正常存取角色背包和装备时保留小极品属性。
func TestLootBonusPlayerSave(t *testing.T) {
	db, err := storage.Open(filepath.Join(t.TempDir(), "loot.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	accountID, err := db.CreateAccount("loot-test", simpleHash("pass"))
	if err != nil {
		t.Fatal(err)
	}
	id, err := db.CreateCharacter(accountID, "小极品测试", 0, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	p := NewPlayObject(nil, "小极品测试", int32(id))
	p.ItemList = []*protocol.UserItem{{WIndex: 1, MakeIndex: 10, LootBonus: 11}}
	p.UseItems[protocol.UWeapon] = &protocol.UserItem{WIndex: 2, MakeIndex: 11, LootBonus: 30}
	savePlayerItems(db, p)

	loaded := NewPlayObject(nil, p.Name, p.ID)
	loadPlayerItems(db, loaded)
	weapon := loaded.UseItems[protocol.UWeapon]
	if len(loaded.ItemList) != 1 || loaded.ItemList[0].LootBonus != 11 || weapon == nil || weapon.LootBonus != 30 {
		t.Fatal("重新读取角色时丢失背包或已穿戴装备的小极品属性")
	}
}
