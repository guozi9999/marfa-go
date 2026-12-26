// 本文件提供 F12 保护设置，按血蓝比例通过现有物品使用流程用药或传送。
package main

import (
	"fmt"
	"strconv"
	"strings"
)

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
	Threshold int
	Enabled   bool
	Priority  int
	Interval  int64
	Item      string
	next      int64
}

// newAssistProtection 设置默认阈值，各规则均由玩家手动开启。
func newAssistProtection() assistProtection {
	return assistProtection{rules: [protectRuleCount]protectionRule{
		protectInstant: {Threshold: 35, Priority: 1, Interval: 1200},
		protectReturn:  {Threshold: 15, Priority: 2, Interval: 10000},
		protectRandom:  {Threshold: 20, Priority: 3, Interval: 10000},
		protectHealth:  {Threshold: 60, Priority: 4, Interval: 3000},
		protectMana:    {Threshold: 40, Priority: 5, Interval: 3000},
	}}
}

// buildAssistProtection 创建保护规则的开关和阈值调节按钮。
func (s *PlayScene) buildAssistProtection(page *UIControl) {
	page.OnDirectPaint = func(c *UIControl, proj [16]float32) {
		if s.text != nil {
			s.text.DrawText("点比例或间隔可修改，优先级 1 最先执行。",
				float32(c.AbsX()+12), float32(c.AbsY()+8), 0.81, 0.73, 0.59, 1, proj)
		}
	}
	for i, label := range [protectRuleCount]string{"瞬回药", "低血回城", "低血随机", "自动红药", "自动蓝药"} {
		rule := &s.protection.rules[i]
		y := 34 + i*39
		s.assistButton(page, label, 12, y, 116, 31, func() string {
			status := "关闭"
			if rule.Enabled {
				status = "开启"
			}
			return label + " · " + status
		}, func() {
			rule.Enabled = !rule.Enabled
			s.saveAssistSettings()
		})
		s.assistButton(page, label+"比例", 132, y, 48, 31, func() string { return fmt.Sprintf("%d%%", rule.Threshold) }, func() {
			s.assistInput("输入触发比例（5–95）", func(value string) {
				if n, err := strconv.Atoi(value); err == nil && n >= 5 && n <= 95 {
					rule.Threshold = n
				}
			})
		})
		s.assistButton(page, label+"间隔", 184, y, 69, 31, func() string { return fmt.Sprintf("%.1f 秒", float64(rule.Interval)/1000) }, func() {
			s.assistInput("输入使用间隔（700–60000 毫秒）", func(value string) {
				if n, err := strconv.Atoi(value); err == nil && n >= 700 && n <= 60000 {
					rule.Interval = int64(n)
				}
			})
		})
		s.assistButton(page, label+"优先级", 257, y, 45, 31, func() string { return fmt.Sprintf("第%d", rule.Priority) }, func() {
			rule.Priority = rule.Priority%protectRuleCount + 1
			s.saveAssistSettings()
		})
		s.assistButton(page, label+"物品", 306, y, 114, 31, func() string {
			if rule.Item == "" {
				return "自动选药"
			}
			name := []rune(rule.Item)
			if len(name) > 8 {
				return string(name[:7]) + "…"
			}
			return rule.Item
		}, func() {
			s.assistInput("输入完整物品名，留空恢复自动选择", func(value string) { rule.Item = value })
		})
	}
}

// assistInput 用游戏现有输入框修改设置，提交后回到原页。
func (s *PlayScene) assistInput(prompt string, apply func(string)) {
	s.ui.CloseModal(s.combatAssist)
	ShowInput(s, prompt, func(ok bool, value string) {
		if ok {
			apply(strings.TrimSpace(value))
			s.saveAssistSettings()
		}
		s.ui.ShowModal(s.combatAssist)
	})
}

// updateProtection 从满足条件的规则中执行优先级最高的一项。
func (s *PlayScene) updateProtection(now int64) {
	state := s.State
	if s.sendUseItem == nil || now < s.protection.next || state.MySelf == nil ||
		state.MySelf.Death || state.HP <= 0 || state.MaxHP <= 0 {
		return
	}
	var chosen *BagItem
	var packed uint16
	best := -1
	for i := range s.protection.rules {
		rule := &s.protection.rules[i]
		if !rule.Enabled || now < rule.next || (best >= 0 && rule.Priority >= s.protection.rules[best].Priority) {
			continue
		}
		if (s.assistMap&1 != 0 && (i == protectHealth || i == protectMana || i == protectInstant)) ||
			(s.assistMap&2 != 0 && i == protectRandom) {
			continue
		}
		value, limit := state.HP, state.MaxHP
		if i == protectMana {
			value, limit = state.MP, state.MaxMP
		}
		if limit <= 0 || value*100 > limit*rule.Threshold {
			continue
		}
		for _, list := range [][]*BagItem{state.BagItems[:], state.BeltItems[:]} {
			for _, item := range list {
				if item == nil || item.Def == nil || (rule.Item != "" && item.Def.Name != rule.Item) || !protectionItemMatches(i, item.Def) {
					continue
				}
				best, chosen, packed = i, item, 0
				break
			}
			if best == i {
				break
			}
		}
		if best != i && s.sendPackedDrug != nil {
			for _, list := range [][]*BagItem{state.BagItems[:], state.BeltItems[:]} {
				for _, item := range list {
					if item == nil {
						continue
					}
					drug := state.packDrugs[item.Idx]
					if drug == 0 {
						continue
					}
					def := state.ItemDefs[int(drug)]
					if def != nil && (rule.Item == "" || rule.Item == def.Name) && protectionItemMatches(i, def) {
						best, chosen, packed = i, item, drug
						break
					}
				}
				if best == i {
					break
				}
			}
		}
	}
	if chosen == nil {
		return
	}
	rule := &s.protection.rules[best]
	rule.next = now + rule.Interval
	if best == protectReturn || best == protectRandom {
		s.protection.rules[protectReturn].next = rule.next
		s.protection.rules[protectRandom].next = rule.next
	}
	s.protection.next = now + 700
	if packed != 0 {
		s.sendPackedDrug(chosen.MakeIndex, packed)
	} else {
		s.sendUseItem(chosen.MakeIndex)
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
