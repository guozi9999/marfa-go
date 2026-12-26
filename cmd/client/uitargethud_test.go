// 本文件验证游戏画面左上角锁定目标信息与血量面板的筛选、状态与数值计算。
package main

import (
	"testing"

	"github.com/guozi9999/marfago/internal/engine"
	"github.com/guozi9999/marfago/internal/protocol"
)

func TestTargetHUDMonsterAndMagicLock(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	self := NewActor(1, 10, 10, 0)
	self.IsSelf = true
	s.State.MySelf = self
	s.State.Actors.Add(self)

	if _, ok := s.buildTargetHUDInfo(); ok {
		t.Fatal("未锁定目标时不应展示左上角目标面板")
	}

	boss := NewActor(2, 12, 15, 0)
	boss.Type = ActorMonster
	boss.UserName = "祖玛教主"
	boss.HP, boss.MaxHP = 1250, 2000
	boss.State = -0x80000000 | 0x40000000 | protocol.StateStoneMode
	s.State.Actors.Add(boss)

	mage := NewActor(3, 14, 16, 0)
	mage.Type = ActorHuman
	mage.UserName = "红名法师"
	mage.NameColor = 249
	mage.HP, mage.MaxHP = 1, 5000
	mage.State = 0x00100000
	s.State.Actors.Add(mage)

	// 同时存在点击锁定与魔法锁定时优先展示点击锁定目标。
	s.targetCret = boss
	s.spellTarget = mage
	info, ok := s.buildTargetHUDInfo()
	if !ok {
		t.Fatal("锁定怪物后应生成目标面板信息")
	}
	if info.Actor != boss || info.Tag != "怪物" || info.Name != "祖玛教主" || info.Coord != "12:15" {
		t.Fatalf("怪物目标信息不符: %+v", info)
	}
	if info.HPText != "1250 / 2000 (62%)" || info.Ratio <= 0.62 || info.Ratio >= 0.63 {
		t.Fatalf("怪物血量显示不符: text=%q ratio=%v", info.HPText, info.Ratio)
	}
	if len(info.Statuses) != 3 || info.Statuses[0].Label != "绿毒" || info.Statuses[1].Label != "红毒" || info.Statuses[2].Label != "麻痹" {
		t.Fatalf("怪物异常状态标签不符: %+v", info.Statuses)
	}

	// 怪物死亡后自动回退到存活的魔法锁定目标，且 1/5000 血量显示 1% 而非 0%。
	boss.Death = true
	info, ok = s.buildTargetHUDInfo()
	if !ok || info.Actor != mage || info.Tag != "魔锁" || !info.MagicLock {
		t.Fatalf("回退到魔法锁定目标失败: ok=%v info=%+v", ok, info)
	}
	if info.HPText != "1 / 5000 (1%)" {
		t.Fatalf("低血量百分比错误: got %q, want 1 / 5000 (1%%)", info.HPText)
	}
	if info.NameColor != ([4]float32{1, 0.2, 0.2, 1}) {
		t.Fatalf("红名颜色未保留: %+v", info.NameColor)
	}
	if len(info.Statuses) != 1 || info.Statuses[0].Label != "盾" {
		t.Fatalf("魔法盾标签不符: %+v", info.Statuses)
	}

	// 直接锁定玩家且尚未同步血量上限时显示“血量未知”。
	mage.HP, mage.MaxHP = 0, 0
	s.targetCret = mage
	info, ok = s.buildTargetHUDInfo()
	if !ok || info.Tag != "玩家" || info.HPText != "血量未知" || info.Ratio != 0 {
		t.Fatalf("玩家未知血量展示不符: ok=%v info=%+v", ok, info)
	}

	// 按 Esc 解锁后立即隐藏面板。
	s.OnKey(keyEscape, 1)
	if _, ok := s.buildTargetHUDInfo(); ok {
		t.Fatal("按 Esc 取消锁定后应隐藏左上角目标面板")
	}

	// 自己与离屏/潜地目标均不展示。
	s.targetCret = self
	if _, ok := s.buildTargetHUDInfo(); ok {
		t.Fatal("不应将自身作为锁定目标展示")
	}
	mage.Burrowed = true
	s.spellTarget = mage
	if _, ok := s.buildTargetHUDInfo(); ok {
		t.Fatal("潜地目标不应展示")
	}
	s.Update(0.016)
	if s.spellTarget != nil {
		t.Fatal("Update 应清理已潜地的魔法锁定目标")
	}
}
