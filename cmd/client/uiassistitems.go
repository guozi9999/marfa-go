// 本文件提供 F12 地面物品分级、搜索和显示拾取设置。
package main

import (
	"fmt"
	"sort"
	"strings"

	"github.com/guozi9999/marfago/internal/protocol"
)

const assistItemRows = 5

// 物品按使用等级分组，属性需求数值不能当作等级。
type assistItemTier int

const (
	itemAll assistItemTier = iota
	itemOther
	itemAttribute
	itemBasic
	itemMiddle
	itemHigh
)

// isAssistEquipment 判断是否为可穿戴的基础装备（武器/衣服/头盔/首饰）。
func (def *ClientItemDef) isAssistEquipment() bool {
	switch def.StdMode {
	case 5, 6, 10, 11, 15, 16, 19, 20, 21, 22, 23, 24, 26:
		return true
	}
	return false
}

// assistTier 对基础装备按商店可购买性分级：商店能买到的统一归初级，
// 商店买不到的按佩戴等级/价值归中高级；非装备物品保持原分类逻辑。
func (def *ClientItemDef) assistTier() assistItemTier {
	if def.isAssistEquipment() {
		if def.ShopBuyable {
			return itemBasic
		}
		if def.NeedLevel > 35 || def.Price >= 20000 {
			return itemHigh
		}
		return itemMiddle
	}
	switch {
	case def.Need >= 1 && def.Need <= 3:
		return itemAttribute
	case def.Need != 0 || def.NeedLevel == 0:
		return itemOther
	}
	var tier assistItemTier
	switch {
	case def.NeedLevel <= 20:
		tier = itemBasic
	case def.NeedLevel <= 35:
		tier = itemMiddle
	default:
		tier = itemHigh
	}
	switch {
	case def.Price >= 20000:
		tier = max(tier, itemHigh)
	case def.Price >= 8000:
		tier = max(tier, itemMiddle)
	}
	return tier
}

// assistItemSettings 保存当前角色会话中的地面物品显示设置。
type assistItemSettings struct {
	hideAll bool
	rules   map[string]assistItemRule
	query   string
	tier    assistItemTier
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
		if s.text == nil {
			return
		}
		caption := label()
		if caption == "" {
			return
		}
		w, h := float32(c.Width), float32(c.Height)
		// 名称列只展示文字，左对齐并与可点击的规则列区分。
		if click == nil {
			s.gl.DrawQuadColor(x, y, w, h, 0.17, 0.165, 0.15, 1, proj)
			s.text.DrawText(caption, x+9, y+6, 0.82, 0.79, 0.70, 1, proj)
			return
		}
		s.gl.DrawQuadColor(x, y, w, h, 0.32, 0.28, 0.22, 1, proj)
		shade := float32(0.20)
		if c.Downed {
			shade = 0.14
		}
		s.gl.DrawQuadColor(x+1, y+1, w-2, h-2, shade, shade*0.93, shade*0.82, 1, proj)
		x += float32((c.Width - s.text.MeasureText(caption)) / 2)
		y += float32((c.Height - 12) / 2)
		switch {
		case strings.HasSuffix(caption, " · 开启"), caption == "挂捡√":
			s.text.DrawText(caption, x, y, 0.62, 0.78, 0.61, 1, proj)
		case strings.HasSuffix(caption, " · 不可用"), caption == "隐藏", caption == "禁捡":
			s.text.DrawText(caption, x, y, 0.65, 0.62, 0.56, 1, proj)
		case caption == "优先":
			s.text.DrawText(caption, x, y, 0.89, 0.73, 0.47, 1, proj)
		default:
			s.text.DrawText(caption, x, y, 0.82, 0.79, 0.70, 1, proj)
		}
	}
	if click != nil {
		btn.OnClick = func(*UIControl, int, int) { click() }
	}
	parent.AddChild(btn)
	return btn
}

// buildAssistItems 创建显示总开关、分级筛选和批量及逐项设置。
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
		}, nil)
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
	for _, tab := range []struct {
		tier     assistItemTier
		label    string
		x, width int
	}{
		{itemAll, "全部", 12, 48},
		{itemBasic, "初级", 63, 76},
		{itemMiddle, "中级", 142, 82},
		{itemHigh, "高级", 227, 70},
		{itemAttribute, "属性", 300, 58},
		{itemOther, "其他", 361, 59},
	} {
		s.assistButton(page, tab.label, tab.x, 182, tab.width, 26, func() string {
			if items.tier == tab.tier {
				return "[" + tab.label + "]"
			}
			return tab.label
		}, func() {
			items.tier, items.page = tab.tier, 0
			s.refreshAssistItems()
		})
	}
	for i, action := range []string{"显示", "隐藏"} {
		s.assistButton(page, action+"本组", 284+i*70, 214, 66, 26, func() string {
			if items.query != "" {
				return action + "结果"
			}
			return action + "本组"
		}, func() {
			if len(items.names) == 0 {
				return
			}
			if items.rules == nil {
				items.rules = make(map[string]assistItemRule)
			}
			// 跨页应用当前筛选结果，保留每件物品的拾取规则。
			for _, name := range items.names {
				rule := items.rules[name]
				rule.Hidden = i == 1
				if rule == (assistItemRule{}) {
					delete(items.rules, name)
				} else {
					items.rules[name] = rule
				}
			}
			s.saveAssistSettings()
		})
	}
	s.assistButton(page, "物品上页", 12, 214, 58, 26, func() string { return "上一页" }, func() {
		items.page = max(0, items.page-1)
	})
	s.assistButton(page, "物品下页", 74, 214, 58, 26, func() string { return "下一页" }, func() {
		if (items.page+1)*assistItemRows < len(items.names) {
			items.page++
		}
	})
	page.OnDirectPaint = func(c *UIControl, proj [16]float32) {
		if s.text != nil {
			pages := max(1, (len(items.names)+assistItemRows-1)/assistItemRows)
			s.text.DrawText(fmt.Sprintf("%d/%d 页 · %d 项", items.page+1, pages, len(items.names)),
				float32(c.AbsX()+143), float32(c.AbsY()+221), 0.72, 0.68, 0.60, 1, proj)
		}
	}
}

// refreshAssistItems 从物品数据库、当前掉落和已有隐藏设置构建搜索结果。
func (s *PlayScene) refreshAssistItems() {
	items := &s.assistItems
	tiers := make(map[string]assistItemTier)
	query := strings.ToLower(items.query)
	for _, item := range s.groundItems {
		tiers[item.Name] = itemOther
	}
	for name := range items.rules {
		tiers[name] = itemOther
	}
	// 同名物品共用显示规则，按最高等级归组。
	for _, def := range s.State.ItemDefs {
		tiers[def.Name] = max(tiers[def.Name], def.assistTier())
	}
	items.names = items.names[:0]
	for name, tier := range tiers {
		if name != "" && (items.tier == itemAll || items.tier == tier) && strings.Contains(strings.ToLower(name), query) {
			items.names = append(items.names, name)
		}
	}
	sort.Strings(items.names)
	items.page = min(items.page, max(0, (len(items.names)-1)/assistItemRows))
}

// sortedGroundItems 按物品 ID 升序排列地面物品。map 遍历顺序随机，
// 直接遍历会导致叠放物品的图标、名称层级和悬停焦点每帧变化而互相闪动。
func (s *PlayScene) sortedGroundItems() []*GroundItemInfo {
	items := make([]*GroundItemInfo, 0, len(s.groundItems))
	for _, gi := range s.groundItems {
		items = append(items, gi)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	return items
}

// groundItemVisible 统一决定地面物品图标、闪光、名称和悬停提示是否显示。
func (s *PlayScene) groundItemVisible(item *GroundItemInfo) bool {
	return !s.assistItems.hideAll && !s.assistItems.rules[item.Name].Hidden
}

// updateAssistPickup 只请求当前格上符合拾取规则的指定物品。
func (s *PlayScene) updateAssistPickup(now int64) {
	my := s.State.MySelf
	if my == nil || my.Death {
		s.pickupRequested = false
		return
	}
	// 预测位置在起步时就指向终点，等移动插值结束后再拾取。
	switch my.CurrentAction {
	case protocol.SMWalk, protocol.SMRun, protocol.SMHorseRun, protocol.SMRush, protocol.SMRushKung, protocol.SMBackStep:
		return
	}
	if s.pickupRequested {
		s.pickupRequested = false
		if s.sendPickup != nil {
			s.sendPickup()
		}
		return
	}
	if s.sendPickupItem == nil || s.State.InDeal ||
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
