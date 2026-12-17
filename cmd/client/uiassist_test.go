// 本文件验证 F12 物品过滤和保护规则的操作路径。
package main

import (
	"path/filepath"
	"testing"

	"github.com/pyq0109/mirgo/internal/engine"
	"github.com/pyq0109/mirgo/internal/mapformat"
	"github.com/pyq0109/mirgo/internal/protocol"
)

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
	s.protection.rules[protectHealth].Item = "强效金创药"
	s.assistItems.rules = map[string]assistItemRule{"金币": {HuntPickup: true}}
	s.saveAssistSettings()
	s.loadAssistSettings("test:7000", "account", "角色甲")
	if s.assistOptions.Zoom != 90 || s.protection.rules[protectHealth].Item != "强效金创药" || !s.assistItems.rules["金币"].HuntPickup {
		t.Fatal("重读配置后未恢复最后一次设置")
	}
	s.loadAssistSettings("test:7000", "account", "角色乙")
	if s.assistOptions.Zoom != 100 || s.assistItems.rules["金币"].HuntPickup {
		t.Fatal("另一个角色继承了旧角色设置")
	}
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
