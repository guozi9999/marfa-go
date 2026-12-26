// 验证怪物掉落小极品的生成、装备属性及存档。
package main

import (
	"encoding/binary"
	"path/filepath"
	"testing"

	"github.com/guozi9999/marfago/internal/protocol"
	"github.com/guozi9999/marfago/internal/storage"
)

// 验证地面物品名称编码能携带小极品信息（含扩展 >+20 属性编码）且普通物品保持原名。
func TestEncodeGroundItemNameLootBonus(t *testing.T) {
	bonus := uint16(protocol.LootBonusSkillFirst + 1)
	gi := &GroundItem{Name: "裁决之杖", UserItem: &protocol.UserItem{LootBonus: bonus}}
	if got, want := protocol.DecodeString(encodeGroundItemName(gi)), "裁决之杖\x00"+string([]byte{byte(bonus)}); got != want {
		t.Fatalf("带小极品名称编码=%q，期望 %q", got, want)
	}
	extBonus := protocol.EncodeLootBonusStat(0, 88)
	giExt := &GroundItem{Name: "屠龙", UserItem: &protocol.UserItem{LootBonus: extBonus}}
	decoded := protocol.DecodeString(encodeGroundItemName(giExt))
	if got := protocol.DecodeLootBonusGround([]byte(decoded[len("屠龙\x00"):])); got != extBonus {
		t.Fatalf("扩展小极品地面编码还原失败：got=%d want=%d", got, extBonus)
	}
	if got := protocol.DecodeString(encodeGroundItemName(&GroundItem{Name: "金币"})); got != "金币" {
		t.Fatalf("普通地面物品名称=%q", got)
	}
}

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
					if count > 1 || dc+mc+sc > 20 || item.LootBonus < protocol.LootBonusStatFirst || item.LootBonus >= protocol.LootBonusSkillFirst {
						t.Fatalf("%s 的小极品应只增加一项 0–20 点，实际 %d/%d/%d", def.Name, dc, mc, sc)
					}
				} else if item.LootBonus != 0 {
					t.Fatalf("%s 在分母 %d 时获得了小极品 %#v", def.Name, chance, item)
				}
			}
		}
	}
}

// 验证实际掉落在属性和可用的跨职业技能之间选择，且能抽中两端点。
func TestMonsterLootSkillAndStatRange(t *testing.T) {
	def := ItemDef{Idx: 1, Name: "职业长剑", StdMode: 5, Need: 10, NeedLevel: 1}
	db := newTestItemDB(def)
	db.loadLootSkills(&MagicDB{byID: map[int]*MagicDef{5: {Job: 1}, 27: {Job: 0}}})
	cfg := &ServerConfig{}
	cfg.Drop.AddValueChance = 1
	var id int32
	var zero, twenty, skill bool
	for i := range 1024 {
		_, item := createDropItem(db, def.Name, &id, cfg, i%2 == 0)
		dc, mc, sc := protocol.LootBonusStats(item.LootBonus)
		points := dc + mc + sc
		if magID, _, _ := protocol.LootBonusSkill(item.LootBonus); magID != 0 {
			if magID != 27 || points != 0 {
				t.Fatalf("法师装备抽到错误的技能或同时附带属性：%d / %d", magID, points)
			}
			skill = true
		} else {
			zero = zero || points == 0
			twenty = twenty || points == 20
		}
	}
	if !zero || !twenty || !skill {
		t.Fatalf("抽取范围缺失：0 点=%v，20 点=%v，技能=%v", zero, twenty, skill)
	}
}

// 验证临时技能能绑定、跨职业施放，在最后一件装备失效后收回。
func TestLootBonusEquipmentSkillLifecycle(t *testing.T) {
	p, server := newTestPlayer()
	p.Job, p.CurrX, p.CurrY = 0, 4, 4
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.envir = newTestEnv(12, 12)
	p.ItemDB = newTestItemDB(ItemDef{Idx: 1, StdMode: 22})
	p.MagicDB = &MagicDB{byID: map[int]*MagicDef{5: {MagID: 5, Job: 1, MagName: "大火球", DefSpell: 30}}}
	p.learnMagic(27, 1, '1')
	item := &protocol.UserItem{WIndex: 1, Dura: 100, DuraMax: 100, MakeIndex: 100, LootBonus: protocol.LootBonusSkillFirst + 1}
	p.ItemList = append(p.ItemList, item)
	cast := SendMessage{Ident: protocol.CMSpell, Param1: 5, Param2: 5, Param3: 4}

	p.WAbil.MP = 10
	p.ProcessMessage(cast, server)
	if p.WAbil.MP != 10 || len(p.PendingMagics) != 0 {
		t.Fatal("背包里的装备授予了技能")
	}
	p.HandleTakeOnItem(SendMessage{Param1: int(item.MakeIndex), Param2: protocol.URingL}, server)
	if p.UseItems[protocol.URingL] != item || p.findEquipmentMagic(5) == nil || p.findMagic(5) != nil {
		t.Fatal("穿戴后没有正确授予临时技能")
	}
	p.HandleMagicKeyChange(SendMessage{Param1: 5, Param2: '1'}, server)
	raw := []byte(decodeTestBody(p.encodeMyMagicBody(p.availableMagics())))
	offset := 2 + 11 // 已学技能的测试定义无名称。
	if binary.LittleEndian.Uint16(raw[:2]) != 2 || binary.LittleEndian.Uint16(raw[offset:]) != 5 ||
		raw[offset+2] != 1 || raw[offset+3] != '1' || binary.LittleEndian.Uint16(raw[offset+8:]) != 0 || p.findMagic(27).Key != 0 {
		t.Fatalf("客户端技能列表、技能等级或快捷键错误：%v", raw)
	}
	p.ProcessMessage(cast, server)
	p.processCombatActions(p.SpellTick + 240)
	if p.WAbil.MP != 7 || len(p.PendingMagics) != 1 || p.findEquipmentMagic(5).TrainPoint != 0 {
		t.Fatal("跨职业施放未正常扣蓝，或临时技能积攒了熟练度")
	}

	duplicate := *item
	duplicate.MakeIndex++
	p.ItemList = append(p.ItemList, &duplicate)
	p.HandleTakeOnItem(SendMessage{Param1: int(duplicate.MakeIndex), Param2: protocol.URingR}, server)
	p.HandleTakeOffItem(SendMessage{Param1: protocol.URingL}, server)
	if pm := p.findEquipmentMagic(5); pm == nil || pm.Key != '1' || len(p.availableMagics()) != 2 {
		t.Fatal("相同技能未去重，或取下一件后丢失技能和快捷键")
	}
	duplicate.Dura = 0
	p.sendDuraChange(server, &duplicate)
	p.SpellTick = 0
	p.ProcessMessage(cast, server)
	if p.findEquipmentMagic(5) != nil || len(p.availableMagics()) != 1 || p.WAbil.MP != 7 || len(p.PendingMagics) != 1 {
		t.Fatal("最后一件装备耐久归零后，技能列表或施法权限仍保留")
	}
	duplicate.Dura = 100
	p.Job = 1
	p.RecalcAbilitys()
	if p.findEquipmentMagic(5) != nil {
		t.Fatal("装备给技能原职业授予了临时技能")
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
	p.UseItems[protocol.UWeapon] = &protocol.UserItem{WIndex: 1, Dura: 1, LootBonus: protocol.LootBonusStatFirst + 20}
	p.UseItems[protocol.UBoots] = &protocol.UserItem{WIndex: 2, Dura: 1, LootBonus: 11}
	p.UseItems[protocol.UCharm] = &protocol.UserItem{WIndex: 3, Dura: 1, LootBonus: 30}
	p.RecalcAbilitys()
	if p.WAbil.DC != dc+makeLong(20, 20) || p.WAbil.MC != mc+makeLong(1, 1) || p.WAbil.SC != sc+makeLong(10, 10) {
		t.Fatalf("穿戴后的攻击、魔法或道术区间不符，实际 %x/%x/%x", p.WAbil.DC, p.WAbil.MC, p.WAbil.SC)
	}
	// 验证扩展编码 (+21..+100) 同样计入人物攻/魔/道上下限。
	p.UseItems[protocol.UWeapon].LootBonus = protocol.EncodeLootBonusStat(0, 88)
	p.UseItems[protocol.UBoots].LootBonus = protocol.EncodeLootBonusStat(1, 65)
	p.UseItems[protocol.UCharm].LootBonus = protocol.EncodeLootBonusStat(2, 42)
	p.RecalcAbilitys()
	if p.WAbil.DC != dc+makeLong(88, 88) || p.WAbil.MC != mc+makeLong(65, 65) || p.WAbil.SC != sc+makeLong(42, 42) {
		t.Fatalf("扩展小极品穿戴后的攻/魔/道区间不符，实际 %x/%x/%x", p.WAbil.DC, p.WAbil.MC, p.WAbil.SC)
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
	p.UseItems[protocol.UWeapon] = &protocol.UserItem{WIndex: 2, MakeIndex: 11, Dura: 100, LootBonus: protocol.LootBonusSkillFirst + 1}
	savePlayerItems(db, p)

	loaded := NewPlayObject(nil, p.Name, p.ID)
	loadPlayerItems(db, loaded)
	weapon := loaded.UseItems[protocol.UWeapon]
	if len(loaded.ItemList) != 1 || loaded.ItemList[0].LootBonus != 11 || weapon == nil || weapon.LootBonus != protocol.LootBonusSkillFirst+1 {
		t.Fatal("重新读取角色时丢失背包或已穿戴装备的小极品属性")
	}
}

// TestMonsterEquipmentDropRate 验证装备五倍掉率以及地面和尸体的发放。
func TestMonsterEquipmentDropRate(t *testing.T) {
	items := newTestItemDB(
		ItemDef{Idx: 1, Name: "木剑", StdMode: 5},
		ItemDef{Idx: 2, Name: "金创药", StdMode: 0},
		ItemDef{Idx: 3, Name: "护身符", StdMode: 25},
	)
	for _, tc := range []struct {
		entry  DropEntry
		weight int
	}{
		{DropEntry{ItemName: "木剑", Chance: 37}, 5},
		{DropEntry{ItemName: "木剑", Chance: 3}, 3},
		{DropEntry{ItemName: "金创药", Chance: 37}, 1},
		{DropEntry{ItemName: "护身符", Chance: 37}, 1},
		{DropEntry{ItemName: "金币", Chance: 37, Gold: 10}, 1},
	} {
		if got := monsterDropWeight(tc.entry, items, defaultGameplayRates().DropMultiplier); got != tc.weight {
			t.Errorf("%s 掉率分子为 %d，期望 %d", tc.entry.ItemName, got, tc.weight)
		}
	}

	drops := &DropTable{tables: map[string][]DropEntry{
		"test": {{ItemName: "木剑", Chance: 5}},
	}}
	env := newTestEnv(5, 5)
	mon := placeMonster(env, 1, 2, 2)
	cfg := &ServerConfig{}
	nextID := int32(10)
	mon.DropLootWithTable(env, &nextID, nil, drops, items, cfg)
	if len(env.GroundItems) != 1 || env.GroundItems[0].UserItem.WIndex != 1 {
		t.Fatal("原掉率 1/5 的木剑应必定落地")
	}
	engine := &UserEngine{DropTables: drops, ItemDB: items, Config: cfg, nextItemID: nextID}
	engine.rollCorpseItems(mon)
	if len(mon.CorpseItems) != 1 || mon.CorpseItems[0].WIndex != 1 {
		t.Fatal("原掉率 1/5 的木剑应必定进入尸体")
	}
}

// 验证自定义小极品属性范围（突破 +20，最高 +100）与自定义扩展技能池（如冰咆哮、召唤神兽）。
func TestLootBonusCustomStatRangeAndSkillPool(t *testing.T) {
	def := ItemDef{Idx: 1, Name: "裁决之杖", StdMode: 5, Need: 10, NeedLevel: 0} // 战士装备
	db := newTestItemDB(def)
	db.loadLootSkills(&MagicDB{byID: map[int]*MagicDef{
		33: {MagID: 33, Job: 1, MagName: "冰咆哮"},
		30: {MagID: 30, Job: 2, MagName: "召唤神兽"},
		26: {MagID: 26, Job: 0, MagName: "烈火剑法"},
	}})
	tVal, fVal := true, false
	minS, maxS := 50, 100
	chance := 1
	bonusCfg := &LootBonusConfig{
		Enabled:     &tVal,
		Chance:      &chance,
		SkillWeight: 1,
		StatWeight:  2,
		MinStat:     &minS,
		MaxStat:     &maxS,
		AllowDC:     &tVal,
		AllowMC:     &fVal,
		AllowSC:     &fVal,
		Skills: []LootBonusSkillEntry{
			{ID: 33, Name: "冰咆哮", Weight: 5, Enabled: &tVal},
			{ID: 30, Name: "召唤神兽", Weight: 5, Enabled: &tVal},
			{ID: 26, Name: "烈火剑法", Weight: 5, Enabled: &tVal}, // 同职业战士武器应自动排除
		},
	}
	cfg := &ServerConfig{}
	var nextID int32 = 1
	seenStatHigh := false
	seenIce := false
	seenPet := false
	for range 400 {
		_, item := createDropItemWithBonus(db, def.Name, &nextID, cfg, bonusCfg, true)
		dc, mc, sc := protocol.LootBonusStats(item.LootBonus)
		magID, _, _ := protocol.LootBonusSkill(item.LootBonus)
		if magID != 0 {
			if magID == 26 {
				t.Fatal("战士武器不应抽到战士自身技能烈火剑法")
			}
			if magID == 33 {
				seenIce = true
			}
			if magID == 30 {
				seenPet = true
			}
		} else {
			if mc != 0 || sc != 0 || dc < 50 || dc > 100 {
				t.Fatalf("属性小极品超出限定范围(仅攻击 50..100)：dc=%d mc=%d sc=%d", dc, mc, sc)
			}
			if dc > 20 {
				seenStatHigh = true
			}
		}
	}
	if !seenStatHigh || !seenIce || !seenPet {
		t.Fatalf("未抽到预期扩展结果：highStat=%v ice=%v pet=%v", seenStatHigh, seenIce, seenPet)
	}
}
