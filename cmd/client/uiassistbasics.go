// 本文件提供 F12 基础、视距和帮助页，以及职业自动技能的触发。
package main

import (
	"fmt"

	"github.com/guozi9999/marfago/internal/protocol"
)

// assistToggleLabel 返回带当前开关状态的按钮文字。
func assistToggleLabel(label string, enabled bool) string {
	if enabled {
		return label + " · 开启"
	}
	return label + " · 关闭"
}

// buildAssistBasics 创建通用选项、缩放控制和操作说明。
func (s *PlayScene) buildAssistBasics(basic, view, help *UIControl) {
	for i, option := range []struct {
		name  string
		state *bool
	}{
		{"显示物品名称", &s.showAllItemNames},
		{"普通自动拾取", &s.autoPickup},
		{"隐藏角色和怪物名称", &s.assistOptions.HideNames},
	} {
		s.assistButton(basic, option.name, 12, 7+i*36, 240, 29, func() string {
			return assistToggleLabel(option.name, *option.state)
		}, func() {
			*option.state = !*option.state
			s.saveAssistSettings()
		})
	}
	s.assistButton(basic, "锁定目标血量", 12, 7+3*36, 240, 29, func() string {
		return assistToggleLabel("锁定目标血量", !s.assistOptions.HideTargetHUD)
	}, func() {
		s.assistOptions.HideTargetHUD = !s.assistOptions.HideTargetHUD
		s.saveAssistSettings()
	})
	view.OnDirectPaint = func(c *UIControl, proj [16]float32) {
		if s.text != nil {
			x, y := float32(c.AbsX()+12), float32(c.AbsY()+8)
			s.text.DrawText(fmt.Sprintf("地图缩放 %d%%", s.assistOptions.Zoom), x, y, 0.95, 0.84, 0.67, 1, proj)
			s.text.DrawText("缩放范围为 75%–125%，可见对象由服务器视野决定。", x, y+66, 0.8, 0.74, 0.65, 1, proj)
		}
	}
	for i, control := range []struct {
		label string
		delta int
	}{{"−5%", -5}, {"还原 100%", 0}, {"+5%", 5}} {
		s.assistButton(view, control.label, 12+i*94, 34, 88, 30, func() string { return control.label }, func() {
			if control.delta == 0 {
				s.assistOptions.Zoom = 100
			} else {
				s.assistOptions.Zoom = max(75, min(125, s.assistOptions.Zoom+control.delta))
			}
			s.saveAssistSettings()
		})
	}
	help.OnDirectPaint = func(c *UIControl, proj [16]float32) {
		if s.text == nil {
			return
		}
		for i, line := range []string{
			"F12 / Esc　关闭内挂设置",
			"Ctrl+Alt+X　开始或停止挂机",
			"Ctrl+P　切换普通自动拾取",
			"Ctrl+Z　切换地面物品名称",
			"Esc / 点击地图　停止挂机",
			"魔法锁定　自动选怪后持续锁定，指向施法换目标，Esc 解除。",
			"物品页可分别设置显示、普通拾取和挂机拾取。",
			"物品页底部可开关小极品单独展示、仅看小极品与必捡。",
			"设置按角色保存，挂机每次上线需手动开始。",
		} {
			s.text.DrawText(line, float32(c.AbsX()+12), float32(c.AbsY()+8+i*26), 0.91, 0.83, 0.68, 1, proj)
		}
	}
}

// updateAssistSpell 根据职业、锁定目标和自身状态尝试自动施法。
func (s *PlayScene) updateAssistSpell(now int64) {
	my := s.State.MySelf
	if s.sendSpell == nil || now < s.nextAutoSpell || my == nil || my.Death ||
		my.OnHorse || s.State.MP <= 0 || s.ui != nil && s.ui.Modal != nil {
		return
	}
	var magID int
	switch s.State.Job {
	case 0:
		a := s.targetCret
		if s.assistOptions.AutoFire && (!s.canFireHit || now-s.fireReadyAt >= 20000) && a != nil && !a.Death &&
			s.State.Actors.Get(a.RecogID) == a && s.shouldAttack(a) &&
			s.inMeleeRange(a) && s.State.UseItems[protocol.UWeapon] != nil && s.learnedCombatSkill(26) {
			magID = 26
		}
	case 1:
		if s.assistOptions.AutoShield && my.State&0x00100000 == 0 && s.learnedCombatSkill(31) {
			magID = 31
		}
	case 2:
		if s.assistOptions.AutoHeal && s.State.HP > 0 && s.State.HP*100 <= s.State.MaxHP*60 && s.learnedCombatSkill(2) {
			magID = 2
		} else if s.assistOptions.AutoSummon {
			for _, id := range [...]int{55, 41, 30, 17} {
				if s.learnedCombatSkill(id) {
					magID = id
					break
				}
			}
		}
	}
	if magID != 0 {
		s.nextAutoSpell = now + 1200
		s.sendSpell(magID|0x8000, my.CurrX, my.CurrY, my.RecogID)
	}
}
