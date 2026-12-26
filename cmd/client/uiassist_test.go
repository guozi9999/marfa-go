// 本文件验证 F12 物品过滤和保护规则的操作路径。
package main

import (
	"path/filepath"
	"testing"

	"github.com/guozi9999/marfago/internal/engine"
	"github.com/guozi9999/marfago/internal/mapformat"
	"github.com/guozi9999/marfago/internal/protocol"
)

// TestHideMonsterCorpses 验证战斗页开关、死亡动画和角色配置恢复。
func TestHideMonsterCorpses(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AppData", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.loadAssistSettings("local", "test", "甲")
	s.State.MySelf = NewActor(1, 3, 3, 0)
	corpse := &Actor{Type: ActorMonster, Death: true}
	if s.hideMonsterCorpse(corpse) {
		t.Fatal("默认应显示尸体")
	}
	s.OnKey(combatAssistKey, 1)
	x, y := s.combatAssist.AbsX()+100, s.combatAssist.AbsY()+295
	s.ui.RouteMouseDown(x, y, 0)
	s.ui.RouteMouseUp(x, y, 0)
	s.loadAssistSettings("local", "test", "甲")
	if !s.hideMonsterCorpse(corpse) || !s.hideMonsterCorpse(&Actor{Type: ActorMonster, Death: true, Skeleton: true, CurrentAction: protocol.SMSkeleton}) {
		t.Fatal("开启后应隐藏怪物尸体及骨架")
	}
	if s.hideMonsterCorpse(&Actor{Type: ActorHuman, Death: true}) || s.hideMonsterCorpse(&Actor{Type: ActorMonster}) {
		t.Fatal("玩家尸体和活怪应保持可见")
	}
	corpse.CurrentAction = protocol.SMNowDeath
	if s.hideMonsterCorpse(corpse) {
		t.Fatal("应保留倒地动画")
	}
}

// TestAssistItemVisibility 验证逐项隐藏、全部隐藏和重新显示后的过滤结果。
func TestAssistItemVisibility(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.State.MySelf = NewActor(1, 3, 3, 0)
	s.State.ItemDefs[1] = &ClientItemDef{Name: "金创药"}
	s.AddGroundItem(2, 3, 3, 0, "金币")
	s.OnKey(combatAssistKey, 1)
	click := func(x, y int) {
		s.ui.RouteMouseDown(x, y, 0)
		s.ui.RouteMouseUp(x, y, 0)
	}
	x, y := s.combatAssist.AbsX(), s.combatAssist.AbsY()
	click(x+78, y+45) // 切到物品页。
	if len(s.assistItems.names) != 2 || s.assistItems.names[0] != "金创药" {
		t.Fatalf("物品列表=%v", s.assistItems.names)
	}
	click(x+211, y+116) // 隐藏列表首项。
	coin := s.groundItems[2]
	potion := &GroundItemInfo{Name: "金创药"}
	if s.groundItemVisible(potion) || !s.groundItemVisible(coin) {
		t.Fatal("逐项隐藏应仅影响选中名称")
	}
	click(x+18, y+84)
	if s.groundItemVisible(coin) {
		t.Fatal("关闭地面物品显示后仍能看到金币")
	}
	click(x+18, y+84)
	if !s.groundItemVisible(coin) || s.groundItemVisible(potion) {
		t.Fatal("重开总开关后应继续应用逐项隐藏")
	}
	s.assistItems.query = "创药"
	s.refreshAssistItems()
	if len(s.assistItems.names) != 1 || s.assistItems.names[0] != "金创药" {
		t.Fatalf("搜索结果=%v", s.assistItems.names)
	}
}

// TestAssistItemTiers 验证 7 分组切换、跨页批量操作和搜索范围。
func TestAssistItemTiers(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.State.MySelf = NewActor(1, 3, 3, 0)
	// 6 种药品（触发跨页：每页 5 项）
	for i := range 6 {
		s.State.ItemDefs[i] = &ClientItemDef{Name: string(rune('A' + i)), StdMode: 0, AC: uint16((i + 1) * 10)}
	}
	// 消耗 2 件、技能 1 件、材料 1 件（外加地面金币共 2 件）、商店装 2 件、极品装 1 件
	s.State.ItemDefs[10] = &ClientItemDef{Name: "随机传送卷", StdMode: 3, Price: 500}
	s.State.ItemDefs[11] = &ClientItemDef{Name: "护身符", StdMode: 25, Price: 200}
	s.State.ItemDefs[12] = &ClientItemDef{Name: "火球术", StdMode: 4, NeedLevel: 7}
	s.State.ItemDefs[13] = &ClientItemDef{Name: "黑铁矿石", StdMode: 43, Price: 1000}
	s.State.ItemDefs[14] = &ClientItemDef{Name: "木剑", StdMode: 5, NeedLevel: 1, Price: 50, ShopBuyable: true}
	s.State.ItemDefs[15] = &ClientItemDef{Name: "重盔甲(男)", StdMode: 10, NeedLevel: 22, Price: 12000, ShopBuyable: true}
	s.State.ItemDefs[16] = &ClientItemDef{Name: "麻痹戒指", StdMode: 22, NeedLevel: 16, Price: 20000}
	s.AddGroundItem(1, 3, 3, 0, "金币")
	s.assistItems.rules = map[string]assistItemRule{"A": {HuntPickup: true, Priority: true}}
	s.OnKey(combatAssistKey, 1)
	click := func(dx, dy int) {
		x, y := s.combatAssist.AbsX()+dx, s.combatAssist.AbsY()+dy
		s.ui.RouteMouseDown(x, y, 0)
		s.ui.RouteMouseUp(x, y, 0)
	}
	click(78, 45)  // 切到物品页
	click(90, 265) // 点击「药品」分组标签
	items := &s.assistItems
	if items.tier != itemMedicine || len(items.names) != 6 {
		t.Fatalf("药品列表=%v", items.names)
	}
	click(390, 295) // 点击「隐藏本组」
	if len(items.rules) != 6 || !items.rules["F"].Hidden || !items.rules["A"].Hidden {
		t.Fatalf("跨页隐藏结果=%v", items.rules)
	}
	items.query = "a"
	s.refreshAssistItems()
	click(310, 295) // 点击「显示结果」
	if items.rules["A"] != (assistItemRule{HuntPickup: true, Priority: true}) || !items.rules["F"].Hidden {
		t.Fatalf("搜索后批量显示结果=%v", items.rules)
	}
	items.query = ""
	// 点击「商店装」与「极品装」验证标签热区坐标
	click(315, 265)
	if items.tier != itemShopEquip || len(items.names) != 2 {
		t.Fatalf("商店装列表=%v", items.names)
	}
	click(385, 265)
	if items.tier != itemRareEquip || len(items.names) != 1 || items.names[0] != "麻痹戒指" {
		t.Fatalf("极品装列表=%v", items.names)
	}
	for tier, count := range map[assistItemTier]int{
		itemAll:        14,
		itemMedicine:   6,
		itemConsumable: 2,
		itemSkillBook:  1,
		itemMaterial:   2,
		itemShopEquip:  2,
		itemRareEquip:  1,
	} {
		items.tier = tier
		s.refreshAssistItems()
		if len(items.names) != count {
			t.Errorf("分类%d的列表=%v，期望 %d 项", tier, items.names, count)
		}
	}
}

// TestAssistTierShopAvailability 验证「用途 + 装备商店可购买性」7 分组归类规则。
func TestAssistTierShopAvailability(t *testing.T) {
	cases := []struct {
		def  ClientItemDef
		want assistItemTier
	}{
		// 商店装：所有可穿戴部位且商店可购买
		{ClientItemDef{Name: "木剑", StdMode: 5, NeedLevel: 1, Price: 50, ShopBuyable: true}, itemShopEquip},
		{ClientItemDef{Name: "重盔甲(男)", StdMode: 10, NeedLevel: 22, Price: 12000, ShopBuyable: true}, itemShopEquip},
		{ClientItemDef{Name: "白色虎齿项链", StdMode: 19, Need: 3, NeedLevel: 11, Price: 3000, ShopBuyable: true}, itemShopEquip},
		{ClientItemDef{Name: "蜡烛", StdMode: 30, Price: 50, ShopBuyable: true}, itemShopEquip},
		{ClientItemDef{Name: "布鞋", StdMode: 62, Price: 500, ShopBuyable: true}, itemShopEquip},
		{ClientItemDef{Name: "皮制腰带", StdMode: 64, Price: 500, ShopBuyable: true}, itemShopEquip},
		// 极品装：所有可穿戴部位且商店不可购买
		{ClientItemDef{Name: "麻痹戒指", StdMode: 22, NeedLevel: 16, Price: 20000}, itemRareEquip},
		{ClientItemDef{Name: "天龙神型夺命剑", StdMode: 5, NeedLevel: 20, Price: 100000}, itemRareEquip},
		{ClientItemDef{Name: "圣战戒指", StdMode: 22, Need: 1, NeedLevel: 40, Price: 35000}, itemRareEquip},
		{ClientItemDef{Name: "生命项链", StdMode: 20, Need: 2, NeedLevel: 25, Price: 10000}, itemRareEquip},
		{ClientItemDef{Name: "荣誉勋章43号", StdMode: 30, Price: 50000}, itemRareEquip},
		{ClientItemDef{Name: "避魂靴", StdMode: 52, Price: 8000}, itemRareEquip},
		{ClientItemDef{Name: "钢铁腰带", StdMode: 54, Price: 8000}, itemRareEquip},
		{ClientItemDef{Name: "魔血石(大)", StdMode: 53, Price: 30000}, itemRareEquip},
		{ClientItemDef{Name: "护身宝石", StdMode: 51, Price: 30000}, itemRareEquip},
		// 药品：红蓝药、瞬回药、解包药包及三种脚本药包
		{ClientItemDef{Name: "金创药(小量)", StdMode: 0, AC: 20}, itemMedicine},
		{ClientItemDef{Name: "强效太阳水", StdMode: 0, Shape: 1, AC: 50, MAC: 50}, itemMedicine},
		{ClientItemDef{Name: "超级金创药", StdMode: 31, Shape: 1}, itemMedicine},
		{ClientItemDef{Name: "强效太阳水包", StdMode: 31, Shape: 111, AniCount: 3}, itemMedicine},
		{ClientItemDef{Name: "万年雪霜包", StdMode: 31, Shape: 112, AniCount: 3}, itemMedicine},
		// 消耗：解锁药、食物、捆药绳、卷轴、毒符、卷轴包、经验卷、药粉包
		{ClientItemDef{Name: "解锁药", StdMode: 0, Shape: 2}, itemConsumable},
		{ClientItemDef{Name: "鸡肉", StdMode: 1}, itemConsumable},
		{ClientItemDef{Name: "太阳水捆药绳", StdMode: 2, AniCount: 14}, itemConsumable},
		{ClientItemDef{Name: "随机传送卷", StdMode: 3}, itemConsumable},
		{ClientItemDef{Name: "护身符", StdMode: 25}, itemConsumable},
		{ClientItemDef{Name: "随机传送卷包", StdMode: 31, Shape: 5}, itemConsumable},
		{ClientItemDef{Name: "经验卷轴", StdMode: 31, AniCount: 101}, itemConsumable},
		{ClientItemDef{Name: "灰色药粉包", StdMode: 31, Shape: 9}, itemConsumable},
		// 技能：技能书
		{ClientItemDef{Name: "烈火剑法", StdMode: 4, NeedLevel: 35}, itemSkillBook},
		// 材料：金币、肉、药材、矿石及未归类杂物
		{ClientItemDef{Name: "金币", StdMode: 0}, itemMaterial},
		{ClientItemDef{Name: "鹿肉", StdMode: 40}, itemMaterial},
		{ClientItemDef{Name: "食人树叶", StdMode: 42}, itemMaterial},
		{ClientItemDef{Name: "黑铁矿石", StdMode: 43}, itemMaterial},
		{ClientItemDef{Name: "任务信件", StdMode: 49}, itemMaterial},
	}
	for _, tc := range cases {
		if got := tc.def.assistTier(); got != tc.want {
			t.Errorf("%s 分组 = %d，期望 %d", tc.def.Name, got, tc.want)
		}
	}
}

// TestAssistItemSorting 验证分组内按部位/子类、等级与价值智能排序。
func TestAssistItemSorting(t *testing.T) {
	checkOrder := func(t *testing.T, label string, tier assistItemTier, defs []*ClientItemDef, want []string) {
		t.Helper()
		s := NewPlayScene(nil, &engine.ResourceManager{}, "")
		for i, def := range defs {
			s.State.ItemDefs[i+1] = def
		}
		s.assistItems.tier = tier
		s.refreshAssistItems()
		if len(s.assistItems.names) != len(want) {
			t.Fatalf("%s 数量 = %v，期望 %v", label, s.assistItems.names, want)
		}
		for i := range want {
			if s.assistItems.names[i] != want[i] {
				t.Fatalf("%s 顺序 = %v，期望 %v", label, s.assistItems.names, want)
			}
		}
	}

	// 「全部」按 极品装 -> 商店装 -> 药品 -> 消耗 -> 技能 -> 材料
	checkOrder(t, "全部分组", itemAll, []*ClientItemDef{
		{Name: "金币"},
		{Name: "烈火剑法", StdMode: 4, NeedLevel: 35},
		{Name: "随机传送卷", StdMode: 3},
		{Name: "金创药(小量)", StdMode: 0, AC: 20},
		{Name: "木剑", StdMode: 5, ShopBuyable: true},
		{Name: "裁决之杖", StdMode: 5, Price: 50000},
	}, []string{"裁决之杖", "木剑", "金创药(小量)", "随机传送卷", "烈火剑法", "金币"})

	// 「极品装」按部位聚拢，同部位按价格降序、属性降序
	checkOrder(t, "极品装排序", itemRareEquip, []*ClientItemDef{
		{Name: "避魂靴", StdMode: 52, Price: 10000},
		{Name: "炼狱", StdMode: 5, Price: 30000, DCMax: 25},
		{Name: "屠龙", StdMode: 5, Price: 100000, DCMax: 35},
		{Name: "圣战宝甲", StdMode: 11, Price: 80000},
		{Name: "麻痹戒指", StdMode: 22, Price: 50000},
		{Name: "钢铁腰带", StdMode: 54, Price: 12000},
	}, []string{"屠龙", "炼狱", "圣战宝甲", "麻痹戒指", "钢铁腰带", "避魂靴"})

	// 「商店装」按部位聚拢，同部位按佩戴等级升序（属性需求排等级需求后）、价格升序
	checkOrder(t, "商店装排序", itemShopEquip, []*ClientItemDef{
		{Name: "重盔甲(男)", StdMode: 10, NeedLevel: 22, Price: 12000, ShopBuyable: true},
		{Name: "降魔", StdMode: 5, NeedLevel: 20, Price: 8000, ShopBuyable: true},
		{Name: "木剑", StdMode: 5, NeedLevel: 1, Price: 50, ShopBuyable: true},
		{Name: "命运之刃", StdMode: 5, Need: 1, NeedLevel: 15, Price: 20000, ShopBuyable: true},
	}, []string{"木剑", "降魔", "命运之刃", "重盔甲(男)"})

	// 「药品」按 瞬回 -> 药包 -> 红药(回复量降序) -> 蓝药(回复量降序)
	checkOrder(t, "药品排序", itemMedicine, []*ClientItemDef{
		{Name: "魔法药(小量)", StdMode: 0, MAC: 20},
		{Name: "金创药(小量)", StdMode: 0, AC: 20},
		{Name: "强效金创药", StdMode: 0, AC: 90},
		{Name: "超级金创药", StdMode: 31, Shape: 1, Price: 3000},
		{Name: "万年雪霜", StdMode: 0, Shape: 1, AC: 100, MAC: 100},
	}, []string{"万年雪霜", "超级金创药", "强效金创药", "金创药(小量)", "魔法药(小量)"})

	// 「技能」按学习等级升序
	checkOrder(t, "技能排序", itemSkillBook, []*ClientItemDef{
		{Name: "烈火剑法", StdMode: 4, NeedLevel: 35},
		{Name: "基本剑术", StdMode: 4, NeedLevel: 7},
		{Name: "半月弯刀", StdMode: 4, NeedLevel: 28},
	}, []string{"基本剑术", "半月弯刀", "烈火剑法"})

	// 「材料」按 金币 -> 矿石 -> 药材 -> 肉 -> 杂物
	checkOrder(t, "材料排序", itemMaterial, []*ClientItemDef{
		{Name: "任务信件", StdMode: 49},
		{Name: "鹿肉", StdMode: 40},
		{Name: "食人树叶", StdMode: 42},
		{Name: "黑铁矿石", StdMode: 43},
		{Name: "金币"},
	}, []string{"金币", "黑铁矿石", "食人树叶", "鹿肉", "任务信件"})
}

// TestParseShopBuyable 验证服务端下发的商店商品索引会标记到物品定义。
func TestParseShopBuyable(t *testing.T) {
	gs := NewGameState()
	gs.ItemDefs[6] = &ClientItemDef{Name: "木剑", StdMode: 5}
	gs.ItemDefs[9] = &ClientItemDef{Name: "圣战戒指", StdMode: 22}
	gs.ParseShopBuyable(string([]byte{6, 0, 99, 0}))
	if !gs.ItemDefs[6].ShopBuyable || gs.ItemDefs[9].ShopBuyable {
		t.Fatalf("商店标记异常：木剑=%v 圣战戒指=%v", gs.ItemDefs[6].ShopBuyable, gs.ItemDefs[9].ShopBuyable)
	}
}

// TestAssistPickupRules 验证同格物品按编号拾取且显示规则独立。
func TestAssistPickupRules(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.State.MySelf = NewActor(1, 3, 3, 0)
	s.autoPickup = true
	s.AddGroundItem(10, 3, 3, 0, "跳过")
	s.AddGroundItem(11, 3, 3, 0, "普通")
	s.AddGroundItem(12, 3, 3, 0, "优先")
	s.assistItems.rules = map[string]assistItemRule{
		"跳过": {SkipPickup: true, HuntPickup: true},
		"优先": {Hidden: true, Priority: true},
	}
	var picked int32
	s.sendPickupItem = func(id int32) { picked = id }
	s.State.MySelf.CurrentAction = protocol.SMRun
	s.updateAssistPickup(900)
	if picked != 0 {
		t.Fatal("跑动途中提前自动拾取")
	}
	s.State.MySelf.CurrentAction = 0
	s.updateAssistPickup(1000)
	if picked != 12 {
		t.Fatalf("普通拾取应选隐藏但优先的物品，实际编号 %d", picked)
	}
	s.assistHunt.active = true
	s.updateAssistPickup(1300)
	if picked != 10 {
		t.Fatalf("挂机拾取应使用独立过滤，实际编号 %d", picked)
	}
}

// TestAssistSettingsRoundTrip 验证同角色的修改可重读，其他角色保留默认设置。
func TestAssistSettingsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"AppData", "XDG_CONFIG_HOME"} {
		t.Setenv(key, dir)
	}
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.loadAssistSettings("test:7000", "account", "角色甲")
	if filepath.Dir(s.assistFile) != filepath.Join(dir, "mirgo", "assist") {
		t.Fatalf("设置目录=%q", s.assistFile)
	}
	s.assistOptions.Zoom = 85
	s.saveAssistSettings()
	s.assistOptions.Zoom = 90
	s.assistOptions.MagicLock = true
	s.protection.rules[protectHealth].Item = "强效金创药"
	s.assistItems.rules = map[string]assistItemRule{"金币": {HuntPickup: true}}
	s.saveAssistSettings()
	s.loadAssistSettings("test:7000", "account", "角色甲")
	if s.assistOptions.Zoom != 90 || !s.assistOptions.MagicLock || s.protection.rules[protectHealth].Item != "强效金创药" || !s.assistItems.rules["金币"].HuntPickup {
		t.Fatal("重读配置后未恢复最后一次设置")
	}
	s.loadAssistSettings("test:7000", "account", "角色乙")
	if s.assistOptions.Zoom != 100 || s.assistOptions.MagicLock || s.assistItems.rules["金币"].HuntPickup {
		t.Fatal("另一个角色继承了旧角色设置")
	}
}

// TestMagicLockHotkey 验证内挂开关、快捷键保持目标和 Esc 解除锁定。
func TestMagicLockHotkey(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.State.MySelf = NewActor(1, 4, 4, 0)
	s.State.Magics = []LearnedMagic{{MagID: 11, Key: '1'}, {MagID: 22, Key: '2'}}
	s.cam = engine.NewCamera(ScreenWidth, ScreenHeight)
	monster := NewActor(2, 6, 5, 0)
	monster.Type = ActorMonster
	s.State.Actors.Add(monster)
	var skill int
	var target int32
	s.SetSendSpell(func(id, x, y int, actorID int32) {
		skill, target = id, actorID
		if id == 22 && (x != 6 || y != 4) {
			t.Fatalf("火墙落点错误 (%d,%d)", x, y)
		}
	})

	s.OnKey(combatAssistKey, 1)
	s.OnMouse(float64(s.combatAssist.AbsX()+300), float64(s.combatAssist.AbsY()+280), 0, 1, 0)
	s.OnMouse(float64(s.combatAssist.AbsX()+300), float64(s.combatAssist.AbsY()+280), 0, 0, 0)
	s.OnKey(combatAssistKey, 1)
	s.mouseX, s.mouseY = 6*engine.TileWidth, 5*engine.TileHeight-10

	cast := func(wantTarget int32) {
		t.Helper()
		s.lastSpellTick = 0
		s.OnKey(290, 1)
		if skill != 11|spellLockFlag || target != wantTarget {
			t.Fatalf("施法技能=%d，目标=%d，预期锁定目标=%d", skill, target, wantTarget)
		}
	}
	cast(monster.RecogID)
	s.lastSpellTick = 0
	s.OnKey(291, 1)
	if skill != 22 || target != 0 || s.spellTarget != monster {
		t.Fatal("火墙应忽略并保留原有锁定目标")
	}
	s.mouseX, s.mouseY = 0, 0
	cast(monster.RecogID)
	s.OnKey(keyEscape, 1)
	cast(0)
}

// TestAssistHunt 验证客户端走可通行的下一步，死亡后结束挂机。
func TestAssistHunt(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.mapData = &mapformat.MapData{Width: 10, Height: 10, CellInfos: make([]mapformat.CellInfo, 100)}
	s.mapData.InfoAt(4, 3).Collision = true
	s.State.MySelf = NewActor(1, 3, 3, 0)
	monster := NewActor(2, 6, 3, 0)
	monster.Type, monster.Race, monster.UserName = ActorMonster, 51, "蛤蟆"
	s.State.Actors.Add(monster)
	s.assistOptions.MonsterFilter = "蛤蟆"
	moved := false
	s.sendMove = func(ident, dir int) {
		moved = true
		if ident != protocol.CMWalk || dir == 2 {
			t.Fatalf("预计走一步绕开正前方障碍，动作=%d 方向=%d", ident, dir)
		}
	}
	s.toggleAssistHunt()
	s.updateAssistHunt(1000)
	if !moved || !s.assistHunt.active {
		t.Fatal("没有朝怪物进行挂机寻路")
	}
	s.State.MySelf.Death = true
	s.updateAssistHunt(1200)
	if s.assistHunt.active {
		t.Fatal("死亡后仍处于挂机状态")
	}
}

// TestAssistProtection 验证保护默认关闭，并按优先级、阈值和间隔使用匹配物品。
func TestAssistProtection(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.State.MySelf = NewActor(1, 3, 3, 0)
	s.State.HP, s.State.MaxHP = 15, 100
	s.State.MP, s.State.MaxMP = 0, 100
	s.State.BagItems[0] = &BagItem{MakeIndex: 1, Def: &ClientItemDef{AC: 10}}
	s.State.BagItems[1] = &BagItem{MakeIndex: 2, Def: &ClientItemDef{MAC: 10}}
	s.State.BagItems[2] = &BagItem{MakeIndex: 3, Def: &ClientItemDef{StdMode: 3, Shape: 2}}
	s.State.BagItems[3] = &BagItem{MakeIndex: 4, Def: &ClientItemDef{StdMode: 3, Shape: 3}}
	s.State.BagItems[4] = &BagItem{MakeIndex: 5, Def: &ClientItemDef{Shape: 1, AC: 10}}
	var used int32
	s.sendUseItem = func(index int32) { used = index }
	s.updateProtection(1000)
	if used != 0 {
		t.Fatal("默认不应自动消耗物品")
	}
	for i := range s.protection.rules {
		s.protection.rules[i].Enabled = true
	}
	for _, step := range []struct {
		now  int64
		want int32
	}{
		{1000, 5}, // 生命值低时优先用瞬回药。
		{1500, 0}, // 等待物品和生命值同步。
		{1700, 4}, // 瞬回药仍在间隔内，使用回城卷。
		{2400, 5}, // 瞬回间隔结束。
		{3100, 1}, // 回城和随机共用间隔，此时可喝红药。
		{3800, 2}, // 生命和魔法分别选用匹配药水。
	} {
		used = 0
		s.updateProtection(step.now)
		if used != step.want {
			t.Fatalf("%d 毫秒使用物品 %d，期望 %d", step.now, used, step.want)
		}
		if step.now == 2400 {
			// 模拟最后一瓶瞬回药用完后的背包同步。
			s.State.BagItems[4] = nil
		}
	}
	s.State.MySelf.Death = true
	used = 0
	s.updateProtection(20000)
	if used != 0 {
		t.Fatal("角色死亡后不应自动使用物品")
	}
}

// TestPickupAfterWalk 验证移动中的手动拾取仅在落脚后发送一次。
func TestPickupAfterWalk(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	my := NewActor(1, 3, 3, 0)
	s.State.MySelf = my
	calls := 0
	s.sendPickup = func() { calls++ }
	my.CurrentAction = protocol.SMWalk
	s.pickupRequested = true
	s.updateAssistPickup(1000)
	if calls != 0 {
		t.Fatal("移动中提前拾取")
	}
	my.CurrentAction = 0
	s.updateAssistPickup(1100)
	s.updateAssistPickup(1200)
	if calls != 1 {
		t.Fatalf("拾取请求次数 %d", calls)
	}
}

// TestAssistLootBonusDisplay 验证内挂小极品单独展示、仅看小极品、小极品必捡与角色配置存档。
func TestAssistLootBonusDisplay(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"AppData", "XDG_CONFIG_HOME"} {
		t.Setenv(key, dir)
	}
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.loadAssistSettings("local", "acct", "甲")
	s.State.MySelf = NewActor(1, 3, 3, 0)
	s.mapData = &mapformat.MapData{Width: 10, Height: 10, CellInfos: make([]mapformat.CellInfo, 100)}

	normal := &GroundItemInfo{ID: 1, X: 3, Y: 3, Name: "木剑", LootBonus: 0}
	zeroRoll := &GroundItemInfo{ID: 2, X: 3, Y: 3, Name: "木剑", LootBonus: protocol.EncodeLootBonusStat(0, 0)}
	statBonus := &GroundItemInfo{ID: 3, X: 3, Y: 3, Name: "木剑", LootBonus: protocol.EncodeLootBonusStat(0, 5)}
	skillBonus := &GroundItemInfo{ID: 4, X: 3, Y: 3, Name: "木剑", LootBonus: protocol.LootBonusSkillFirst}
	coin := &GroundItemInfo{ID: 5, X: 3, Y: 3, Name: "金币", LootBonus: 0}

	// 隐藏木剑且关闭全局物品名称时，未开启小极品单独展示前，小极品与普通木剑一起被隐藏。
	s.assistItems.rules = map[string]assistItemRule{"木剑": {Hidden: true, SkipPickup: true}}
	s.showAllItemNames = false
	if s.groundItemVisible(statBonus) || s.groundItemVisible(skillBonus) {
		t.Fatal("未开启小极品单独展示时，被隐藏的同名小极品不应绕过隐藏规则")
	}
	if s.groundItemNameVisible(statBonus) {
		t.Fatal("未开启小极品单独展示且关闭物品名称时不应常驻显名")
	}

	// 打开 F12 -> 物品页，点击「小极品单独展示」按钮（y=75+248=323）。
	s.OnKey(combatAssistKey, 1)
	click := func(dx, dy int) {
		x, y := s.combatAssist.AbsX()+dx, s.combatAssist.AbsY()+dy
		s.ui.RouteMouseDown(x, y, 0)
		s.ui.RouteMouseUp(x, y, 0)
	}
	click(78, 45)  // 切到物品页
	click(80, 335) // 点击「小极品单独展示」
	if !s.assistItems.showLootBonus {
		t.Fatal("点击小极品单独展示按钮未生效")
	}
	if s.groundItemVisible(normal) || s.groundItemVisible(zeroRoll) {
		t.Fatal("普通木剑和 0 点加成木剑应继续被隐藏")
	}
	if !s.groundItemVisible(statBonus) || !s.groundItemVisible(skillBonus) || !s.groundItemVisible(coin) {
		t.Fatal("开启小极品单独展示后，有效小极品应绕过逐项隐藏，且普通未隐藏物品不受影响")
	}
	if !s.groundItemNameVisible(statBonus) || !s.groundItemNameVisible(skillBonus) || s.groundItemNameVisible(coin) {
		t.Fatal("关闭全局物品名称时，仅小极品应常驻显名")
	}

	// 即使关闭「地面物品」总开关，小极品依然可见。
	s.assistItems.hideAll = true
	if s.groundItemVisible(coin) || !s.groundItemVisible(statBonus) || !s.groundItemVisible(skillBonus) {
		t.Fatal("隐藏全部地面物品时，小极品单独展示仍应保留小极品")
	}
	s.assistItems.hideAll = false

	// 点击「仅看小极品」：隐藏包括金币在内的一切普通掉落，只保留有效小极品。
	click(230, 335)
	if !s.assistItems.onlyLootBonus {
		t.Fatal("点击仅看小极品按钮未生效")
	}
	if s.groundItemVisible(coin) || s.groundItemVisible(normal) || s.groundItemVisible(zeroRoll) {
		t.Fatal("仅看小极品开启后不应显示任何普通掉落物")
	}
	if !s.groundItemVisible(statBonus) || !s.groundItemVisible(skillBonus) {
		t.Fatal("仅看小极品开启后应保留属性/技能小极品")
	}

	// 点击「小极品必捡」：即使木剑被禁捡且未开挂捡，普通/挂机自动拾取均优先拾取小极品。
	click(360, 335)
	if !s.assistItems.lootBonusPickup {
		t.Fatal("点击小极品必捡按钮未生效")
	}
	s.OnKey(combatAssistKey, 1) // 关闭内挂弹窗以便执行自动拾取
	s.groundItems[normal.ID] = normal
	s.groundItems[coin.ID] = coin
	s.groundItems[statBonus.ID] = statBonus
	s.autoPickup = true
	var picked int32
	s.sendPickupItem = func(id int32) { picked = id }
	s.updateAssistPickup(1000)
	if picked != statBonus.ID {
		t.Fatalf("开启小极品必捡后普通自动拾取应优先捡小极品，实际=%d", picked)
	}
	// 挂机寻路也应优先走向东侧一格的小极品（即使木剑未勾选挂捡，而西侧金币已勾选挂捡）。
	s.assistItems.rules["金币"] = assistItemRule{HuntPickup: true}
	coin.X, coin.Y, coin.nextPickup = 2, 3, 0
	statBonus.X, statBonus.Y, statBonus.nextPickup = 4, 3, 0
	var moveDir = -1
	s.sendMove = func(ident, dir int) { moveDir = dir }
	s.toggleAssistHunt()
	s.updateAssistHunt(2000)
	if moveDir != 2 {
		t.Fatalf("挂机模式下小极品必捡未优先走向东侧小极品，移动方向=%d", moveDir)
	}

	// 重读同角色存档恢复三项开关，切换其他角色回到默认关闭。
	s.loadAssistSettings("local", "acct", "甲")
	if !s.assistItems.showLootBonus || !s.assistItems.onlyLootBonus || !s.assistItems.lootBonusPickup {
		t.Fatal("重读角色配置后未恢复小极品内挂开关")
	}
	s.loadAssistSettings("local", "acct", "乙")
	if s.assistItems.showLootBonus || s.assistItems.onlyLootBonus || s.assistItems.lootBonusPickup {
		t.Fatal("其他角色不应继承旧角色的小极品内挂开关")
	}
}
