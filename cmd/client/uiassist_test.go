// 本文件验证 F12 物品过滤和保护规则的操作路径。
package main

import (
	"testing"

	"github.com/pyq0109/mirgo/internal/engine"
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
	click(x+114, y+45) // 切到物品页。
	if len(s.assistItems.names) != 2 || s.assistItems.names[0] != "金创药" {
		t.Fatalf("物品列表=%v", s.assistItems.names)
	}
	click(x+18, y+116) // 隐藏列表首项。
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
		s.protection.rules[i].enabled = true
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
