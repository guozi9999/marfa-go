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

// TestAssistItemTiers 验证等级边界、跨页批量操作和搜索范围。
func TestAssistItemTiers(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.State.MySelf = NewActor(1, 3, 3, 0)
	for i, level := range []byte{1, 2, 3, 4, 5, 20, 21, 35, 36, 0} {
		s.State.ItemDefs[i] = &ClientItemDef{Name: string(rune('A' + i)), NeedLevel: level}
	}
	s.State.ItemDefs[10] = &ClientItemDef{Name: "戒指", Need: 2, NeedLevel: 10}
	s.AddGroundItem(1, 3, 3, 0, "金币")
	s.assistItems.rules = map[string]assistItemRule{"A": {HuntPickup: true, Priority: true}}
	s.OnKey(combatAssistKey, 1)
	click := func(dx, dy int) {
		x, y := s.combatAssist.AbsX()+dx, s.combatAssist.AbsY()+dy
		s.ui.RouteMouseDown(x, y, 0)
		s.ui.RouteMouseUp(x, y, 0)
	}
	click(78, 45)
	click(95, 265)
	items := &s.assistItems
	if items.tier != itemBasic || len(items.names) != 6 {
		t.Fatalf("初级列表=%v", items.names)
	}
	click(390, 295)
	if len(items.rules) != 6 || !items.rules["F"].Hidden || !items.rules["A"].Hidden {
		t.Fatalf("跨页隐藏结果=%v", items.rules)
	}
	items.query = "a"
	s.refreshAssistItems()
	click(310, 295)
	if items.rules["A"] != (assistItemRule{HuntPickup: true, Priority: true}) || !items.rules["F"].Hidden {
		t.Fatalf("搜索后批量显示结果=%v", items.rules)
	}
	items.query = ""
	for tier, count := range map[assistItemTier]int{itemAll: 12, itemMiddle: 2, itemHigh: 1, itemAttribute: 1, itemOther: 2} {
		items.tier = tier
		s.refreshAssistItems()
		if len(items.names) != count {
			t.Errorf("分类%d的列表=%v", tier, items.names)
		}
	}
}

// TestAssistTierShopAvailability 验证基础装备按商店可购买性分级：
// 商店买得到的统一初级，买不到的非装备按等级/价值归中高级。
func TestAssistTierShopAvailability(t *testing.T) {
	cases := []struct {
		def  ClientItemDef
		want assistItemTier
	}{
		{ClientItemDef{Name: "木剑", StdMode: 5, NeedLevel: 1, Price: 50, ShopBuyable: true}, itemBasic},
		{ClientItemDef{Name: "重盔甲(男)", StdMode: 10, NeedLevel: 22, Price: 12000, ShopBuyable: true}, itemBasic},
		{ClientItemDef{Name: "凤天魔甲(男)", StdMode: 10, NeedLevel: 48, Price: 40000, ShopBuyable: true}, itemBasic},
		{ClientItemDef{Name: "白色虎齿项链", StdMode: 19, Need: 3, NeedLevel: 11, Price: 3000, ShopBuyable: true}, itemBasic},
		{ClientItemDef{Name: "麻痹戒指", StdMode: 22, NeedLevel: 16, Price: 20000}, itemHigh},
		{ClientItemDef{Name: "复活戒指", StdMode: 22, NeedLevel: 16, Price: 20000}, itemHigh},
		{ClientItemDef{Name: "传送戒指", StdMode: 22, NeedLevel: 12, Price: 50000}, itemHigh},
		{ClientItemDef{Name: "祈祷戒指", StdMode: 22, NeedLevel: 15, Price: 10000}, itemMiddle},
		{ClientItemDef{Name: "天龙神型夺命剑", StdMode: 5, NeedLevel: 20, Price: 100000}, itemHigh},
		{ClientItemDef{Name: "圣战戒指", StdMode: 22, Need: 1, NeedLevel: 40, Price: 35000}, itemHigh},
		{ClientItemDef{Name: "生命项链", StdMode: 20, Need: 2, NeedLevel: 25, Price: 10000}, itemMiddle},
		{ClientItemDef{Name: "非商店低级装备", StdMode: 5, NeedLevel: 1, Price: 100}, itemMiddle},
	}
	for _, tc := range cases {
		if got := tc.def.assistTier(); got != tc.want {
			t.Errorf("%s 分组 = %d，期望 %d", tc.def.Name, got, tc.want)
		}
	}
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
