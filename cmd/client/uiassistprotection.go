// 本文件提供 F12 保护设置，按血蓝比例通过现有物品使用流程用药或传送。
package main

import "fmt"

const (
	protectInstant = iota
	protectReturn
	protectRandom
	protectHealth
	protectMana
	protectRuleCount
)

// assistProtection 保存本次角色登录期间的保护开关、阈值和使用间隔。
type assistProtection struct {
	rules [protectRuleCount]protectionRule
	next  int64
}

// protectionRule 保存单项保护的设置和下次可发送请求的时间。
type protectionRule struct {
	threshold int
	enabled   bool
	next      int64
}

// newAssistProtection 设置默认阈值，各规则均由玩家手动开启。
func newAssistProtection() assistProtection {
	return assistProtection{rules: [protectRuleCount]protectionRule{
		protectInstant: {threshold: 35},
		protectReturn:  {threshold: 15},
		protectRandom:  {threshold: 20},
		protectHealth:  {threshold: 60},
		protectMana:    {threshold: 40},
	}}
}

// buildAssistProtection 创建保护规则的开关和阈值调节按钮。
func (s *PlayScene) buildAssistProtection(page *UIControl) {
	page.OnDirectPaint = func(c *UIControl, proj [16]float32) {
		if s.text != nil {
			s.text.DrawText("当前血量或蓝量达到阈值时，自动使用背包物品。",
				float32(c.AbsX()+12), float32(c.AbsY()+8), 0.81, 0.73, 0.59, 1, proj)
		}
	}
	for i, label := range [protectRuleCount]string{"瞬回药", "低血回城", "低血随机", "自动红药", "自动蓝药"} {
		rule := &s.protection.rules[i]
		y := 34 + i*39
		s.assistButton(page, label, 12, y, 222, 31, func() string {
			status := "关闭"
			if rule.enabled {
				status = "开启"
			}
			return fmt.Sprintf("%s · %s · %d%%", label, status, rule.threshold)
		}, func() { rule.enabled = !rule.enabled })
		s.assistButton(page, label+"降低", 242, y, 83, 31, func() string { return "− 5%" }, func() {
			rule.threshold = max(5, rule.threshold-5)
		})
		s.assistButton(page, label+"提高", 332, y, 88, 31, func() string { return "+ 5%" }, func() {
			rule.threshold = min(95, rule.threshold+5)
		})
	}
}

// updateProtection 按瞬回、回城、随机、红药、蓝药的顺序尝试一项满足条件的保护。
func (s *PlayScene) updateProtection(now int64) {
	state := s.State
	if s.sendUseItem == nil || now < s.protection.next || state.MySelf == nil ||
		state.MySelf.Death || state.HP <= 0 || state.MaxHP <= 0 {
		return
	}
	for i := range s.protection.rules {
		rule := &s.protection.rules[i]
		value, limit := state.HP, state.MaxHP
		if i == protectMana {
			value, limit = state.MP, state.MaxMP
		}
		if !rule.enabled || now < rule.next || limit <= 0 || value*100 > limit*rule.threshold {
			continue
		}
		for _, item := range state.BagItems {
			if item == nil || item.Def == nil || !protectionItemMatches(i, item.Def) {
				continue
			}
			interval := int64(3000) // 渐进药品留出回复时间，避免连续消耗。
			switch i {
			case protectInstant:
				interval = 1200
			case protectReturn, protectRandom:
				interval = 10000
				// 回城和随机共用间隔，避免刚传送就继续消耗另一种卷轴。
				s.protection.rules[protectReturn].next = now + interval
				s.protection.rules[protectRandom].next = now + interval
			}
			rule.next = now + interval
			s.protection.next = now + 700
			s.sendUseItem(item.MakeIndex)
			return
		}
	}
}

// protectionItemMatches 按服务端物品用途挑选药水或卷轴。
func protectionItemMatches(kind int, def *ClientItemDef) bool {
	switch kind {
	case protectInstant:
		return def.StdMode == 0 && def.Shape == 1 && def.AC > 0
	case protectReturn:
		return def.StdMode == 3 && def.Shape == 3
	case protectRandom:
		return def.StdMode == 3 && def.Shape == 2
	case protectHealth:
		return def.StdMode == 0 && def.Shape != 1 && def.Shape != 2 && def.AC > 0
	case protectMana:
		return def.StdMode == 0 && def.Shape != 1 && def.Shape != 2 && def.MAC > 0
	}
	return false
}
