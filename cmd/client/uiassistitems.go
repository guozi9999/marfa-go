// 本文件提供 F12 地面物品显示设置和按名称过滤的列表。
package main

import (
	"fmt"
	"sort"
	"strings"
)

const assistItemRows = 6

// assistItemSettings 保存当前角色会话中的地面物品显示设置。
type assistItemSettings struct {
	hideAll bool
	rules   map[string]assistItemRule
	query   string
	names   []string
	page    int
}

// assistItemRule 将显示、普通拾取、挂机拾取和拾取优先级分开配置。
type assistItemRule struct {
	Hidden, SkipPickup, HuntPickup, Priority bool
}

// assistButton 创建内挂页共用的文字按钮，保持焦点在面板上。
func (s *PlayScene) assistButton(parent *UIControl, name string, x, y, w, h int, label func() string, click func()) *UIControl {
	btn := NewUIControl(name, KindButton)
	btn.EnableFocus = false
	btn.Left, btn.Top, btn.Width, btn.Height = x, y, w, h
	btn.OnDirectPaint = func(c *UIControl, proj [16]float32) {
		x, y := float32(c.AbsX()), float32(c.AbsY())
		shade := float32(0.22)
		if c.Downed {
			shade = 0.15
		}
		s.gl.DrawQuadColor(x, y, float32(c.Width), float32(c.Height), shade, shade*0.84, shade*0.68, 1, proj)
		if s.text != nil {
			s.text.DrawText(label(), x+7, y+4, 0.94, 0.85, 0.68, 1, proj)
		}
	}
	btn.OnClick = func(*UIControl, int, int) { click() }
	parent.AddChild(btn)
	return btn
}

// buildAssistItems 创建名称总开关、地面物品总开关和逐项显示设置。
func (s *PlayScene) buildAssistItems(page *UIControl) {
	items := &s.assistItems
	stateText := func(label string, visible bool) string {
		if visible {
			return label + " · 显示"
		}
		return label + " · 隐藏"
	}
	s.assistButton(page, "地面物品", 12, 3, 128, 26, func() string {
		return stateText("地面物品", !items.hideAll)
	}, func() { items.hideAll = !items.hideAll; s.saveAssistSettings() })
	s.assistButton(page, "物品名称", 146, 3, 128, 26, func() string {
		return stateText("物品名称", s.showAllItemNames)
	}, func() { s.showAllItemNames = !s.showAllItemNames; s.saveAssistSettings() })
	s.assistButton(page, "搜索物品", 280, 3, 82, 26, func() string { return "搜索物品" }, func() {
		s.ui.CloseModal(s.combatAssist)
		ShowInput(s, "输入物品名称，可模糊搜索", func(ok bool, value string) {
			if ok {
				items.query, items.page = strings.TrimSpace(value), 0
				s.refreshAssistItems()
			}
			s.ui.ShowModal(s.combatAssist)
		})
	})
	s.assistButton(page, "清空搜索", 368, 3, 52, 26, func() string { return "清空" }, func() {
		items.query, items.page = "", 0
		s.refreshAssistItems()
	})
	for row := range assistItemRows {
		y := 36 + row*29
		s.assistButton(page, fmt.Sprintf("物品%d", row), 12, y, 188, 25, func() string {
			index := items.page*assistItemRows + row
			if index < len(items.names) {
				name := []rune(items.names[index])
				if len(name) > 12 {
					return string(name[:11]) + "…"
				}
				return string(name)
			}
			if row == 0 {
				return "没有匹配的物品"
			}
			return ""
		}, func() {})
		for column, labels := range [][2]string{{"显示", "隐藏"}, {"普捡", "禁捡"}, {"挂捡×", "挂捡√"}, {"普通", "优先"}} {
			s.assistButton(page, fmt.Sprintf("物品%d列%d", row, column), 204+column*54, y, 52, 25, func() string {
				index := items.page*assistItemRows + row
				if index >= len(items.names) {
					return ""
				}
				rule := items.rules[items.names[index]]
				if [...]bool{rule.Hidden, rule.SkipPickup, rule.HuntPickup, rule.Priority}[column] {
					return labels[1]
				}
				return labels[0]
			}, func() {
				index := items.page*assistItemRows + row
				if index >= len(items.names) {
					return
				}
				name := items.names[index]
				rule := items.rules[name]
				field := [...]*bool{&rule.Hidden, &rule.SkipPickup, &rule.HuntPickup, &rule.Priority}[column]
				*field = !*field
				if items.rules == nil {
					items.rules = make(map[string]assistItemRule)
				}
				items.rules[name] = rule
				s.saveAssistSettings()
			})
		}
	}
	s.assistButton(page, "物品上页", 12, 214, 70, 26, func() string { return "上一页" }, func() {
		items.page = max(0, items.page-1)
	})
	s.assistButton(page, "物品下页", 88, 214, 70, 26, func() string { return "下一页" }, func() {
		if (items.page+1)*assistItemRows < len(items.names) {
			items.page++
		}
	})
	page.OnDirectPaint = func(c *UIControl, proj [16]float32) {
		if s.text != nil {
			pages := max(1, (len(items.names)+assistItemRows-1)/assistItemRows)
			s.text.DrawText(fmt.Sprintf("%d / %d 页 · %d 项", items.page+1, pages, len(items.names)),
				float32(c.AbsX()+174), float32(c.AbsY()+218), 0.88, 0.79, 0.64, 1, proj)
		}
	}
}

// refreshAssistItems 从物品数据库、当前掉落和已有隐藏设置构建搜索结果。
func (s *PlayScene) refreshAssistItems() {
	items := &s.assistItems
	names := make(map[string]bool)
	query := strings.ToLower(items.query)
	for _, def := range s.State.ItemDefs {
		if def.Name != "" && strings.Contains(strings.ToLower(def.Name), query) {
			names[def.Name] = true
		}
	}
	for _, item := range s.groundItems {
		if item.Name != "" && strings.Contains(strings.ToLower(item.Name), query) {
			names[item.Name] = true
		}
	}
	for name := range items.rules {
		if strings.Contains(strings.ToLower(name), query) {
			names[name] = true
		}
	}
	items.names = items.names[:0]
	for name := range names {
		items.names = append(items.names, name)
	}
	sort.Strings(items.names)
	items.page = min(items.page, max(0, (len(items.names)-1)/assistItemRows))
}

// groundItemVisible 统一决定地面物品图标、闪光、名称和悬停提示是否显示。
func (s *PlayScene) groundItemVisible(item *GroundItemInfo) bool {
	return !s.assistItems.hideAll && !s.assistItems.rules[item.Name].Hidden
}

// updateAssistPickup 只请求当前格上符合拾取规则的指定物品。
func (s *PlayScene) updateAssistPickup(now int64) {
	my := s.State.MySelf
	if my == nil || my.Death || s.sendPickupItem == nil || s.State.InDeal ||
		s.ui.Modal != nil ||
		(!s.autoPickup && !s.assistHunt.active) || now-s.lastAutoPickupTick < 300 {
		return
	}
	var best *GroundItemInfo
	for _, item := range s.groundItems {
		if item.X != my.CurrX || item.Y != my.CurrY || now < item.nextPickup {
			continue
		}
		rule := s.assistItems.rules[item.Name]
		if (s.assistHunt.active && !rule.HuntPickup) || (!s.assistHunt.active && rule.SkipPickup) {
			continue
		}
		if best == nil || (rule.Priority && !s.assistItems.rules[best.Name].Priority) ||
			(rule.Priority == s.assistItems.rules[best.Name].Priority && item.ID < best.ID) {
			best = item
		}
	}
	if best != nil {
		best.nextPickup = now + 3000
		s.lastAutoPickupTick = now
		s.sendPickupItem(best.ID)
	}
}
