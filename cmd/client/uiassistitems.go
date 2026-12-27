// 本文件提供 F12 地面物品分级、搜索和显示拾取设置。
package main

import (
	"fmt"
	"sort"
	"strings"

	"github.com/guozi9999/marfago/internal/protocol"
)

const assistItemRows = 5

// assistItemTier 表示 F12 物品页的分组。
// 枚举值按优先级从低到高排列，同名多定义时取更高优先级分组。
type assistItemTier int

const (
	itemAll        assistItemTier = iota
	itemMaterial                  // 材料：矿石、药材、肉、金币及未归类任务/杂物
	itemConsumable                // 消耗：卷轴、传送石、毒符、祝福油、经验卷、食物等
	itemMedicine                  // 药品：红蓝药水、太阳水、雪霜、捆装药包
	itemSkillBook                 // 技能：全部技能书
	itemShopEquip                 // 商店装：商店可买到的可穿戴装备
	itemRareEquip                 // 极品装：商店买不到的打宝/BOSS/特戒/高阶装备
)

// isAssistEquipment 判断是否为可穿戴装备（武器/衣服/头盔/首饰/靴子/腰带/勋章/宝石/照明）。
func (def *ClientItemDef) isAssistEquipment() bool {
	switch def.StdMode {
	case 5, 6, 10, 11, 15, 16, 19, 20, 21, 22, 23, 24, 26,
		28, 29, 30, 51, 52, 53, 54, 55, 57, 59, 62, 63, 64:
		return true
	}
	return false
}

// isMedicinePack 判断 StdMode=31 的解包物品是否为药包（含超级金创药及三种脚本药包）。
func (def *ClientItemDef) isMedicinePack() bool {
	if def.StdMode != 31 || def.Shape == 0 {
		return false
	}
	if def.AniCount == 3 && def.Shape >= 111 && def.Shape <= 113 {
		return true
	}
	if def.AniCount != 0 {
		return false
	}
	if strings.Contains(def.Name, "毒") || strings.Contains(def.Name, "药粉") {
		return false
	}
	for _, kw := range [...]string{"药", "太阳水", "雪霜", "疗伤", "金创"} {
		if strings.Contains(def.Name, kw) {
			return true
		}
	}
	return false
}

// assistTier 按「用途 + 装备商店可购买性」把物品归入 6 个子组。
func (def *ClientItemDef) assistTier() assistItemTier {
	if def.Name == "金币" {
		return itemMaterial
	}
	if def.isAssistEquipment() {
		if def.ShopBuyable {
			return itemShopEquip
		}
		return itemRareEquip
	}
	switch def.StdMode {
	case 0:
		if def.Shape == 2 {
			return itemConsumable // 解锁药
		}
		return itemMedicine
	case 4:
		return itemSkillBook
	case 1, 2, 3, 25:
		return itemConsumable
	case 31:
		if def.isMedicinePack() {
			return itemMedicine
		}
		return itemConsumable
	default:
		// 40(肉)、42(药材)、43(矿石)、任务物品及未归类杂物统一归材料。
		return itemMaterial
	}
}

// allTabOrder 定义「全部」分组中的大类展示顺序：高价值装备在前，材料杂物在后。
func allTabOrder(tier assistItemTier) int {
	switch tier {
	case itemRareEquip:
		return 0
	case itemShopEquip:
		return 1
	case itemMedicine:
		return 2
	case itemConsumable:
		return 3
	case itemSkillBook:
		return 4
	default:
		return 5
	}
}

// equipSlotOrder 定义装备组内的部位聚拢顺序。
func equipSlotOrder(def *ClientItemDef) int {
	if def == nil {
		return 9
	}
	switch def.StdMode {
	case 5, 6:
		return 0 // 武器
	case 10, 11:
		return 1 // 衣服
	case 15, 16:
		return 2 // 头盔
	case 19, 20, 21:
		return 3 // 项链
	case 24, 26:
		return 4 // 手镯
	case 22, 23:
		return 5 // 戒指
	case 54, 64:
		return 6 // 腰带
	case 52, 62:
		return 7 // 靴子
	default:
		return 8 // 勋章/宝石/照明/配饰
	}
}

func equipStatScore(def *ClientItemDef) int {
	if def == nil {
		return 0
	}
	atk := max(int(def.DCMax), max(int(def.MCMax), int(def.SCMax)))
	return atk*4 + int(def.ACMax+def.MACMax)*2
}

func medicineSubOrder(def *ClientItemDef) int {
	if def == nil {
		return 4
	}
	switch {
	case def.StdMode == 0 && def.Shape == 1:
		return 0 // 瞬回药（太阳水/万年雪霜/疗伤药）
	case def.StdMode == 31:
		return 1 // 捆装药包
	case def.AC > 0:
		return 2 // 红药
	case def.MAC > 0:
		return 3 // 蓝药
	default:
		return 4
	}
}

func consumableSubOrder(def *ClientItemDef) int {
	if def == nil {
		return 5
	}
	switch def.StdMode {
	case 3:
		return 0 // 卷轴/祝福油/特殊消耗
	case 2:
		return 1 // 传送石/捆药绳等
	case 25:
		return 2 // 护身符/毒药
	case 31:
		return 3 // 经验卷/卷轴包/脚本礼包
	default:
		return 4 // 食物/解锁药
	}
}

func materialSubOrder(name string, def *ClientItemDef) int {
	if name == "金币" {
		return 0
	}
	if def == nil {
		return 4
	}
	switch def.StdMode {
	case 43:
		return 1 // 矿石
	case 42:
		return 2 // 药材
	case 40:
		return 3 // 肉
	default:
		return 4 // 任务/杂物
	}
}

type assistItemEntry struct {
	name string
	tier assistItemTier
	def  *ClientItemDef
}

// compareAssistItems 按大类、子类/部位和等级价值排序，避免列表纯按编码混排。
func compareAssistItems(a, b assistItemEntry) bool {
	if oa, ob := allTabOrder(a.tier), allTabOrder(b.tier); oa != ob {
		return oa < ob
	}
	switch a.tier {
	case itemRareEquip:
		if sa, sb := equipSlotOrder(a.def), equipSlotOrder(b.def); sa != sb {
			return sa < sb
		}
		if pa, pb := itemPrice(a.def), itemPrice(b.def); pa != pb {
			return pa > pb
		}
		if va, vb := equipStatScore(a.def), equipStatScore(b.def); va != vb {
			return va > vb
		}
		if la, lb := itemNeedLevel(a.def), itemNeedLevel(b.def); la != lb {
			return la > lb
		}
	case itemShopEquip:
		if sa, sb := equipSlotOrder(a.def), equipSlotOrder(b.def); sa != sb {
			return sa < sb
		}
		if la, lb := itemEquipLevel(a.def), itemEquipLevel(b.def); la != lb {
			return la < lb
		}
		if pa, pb := itemPrice(a.def), itemPrice(b.def); pa != pb {
			return pa < pb
		}
	case itemMedicine:
		if sa, sb := medicineSubOrder(a.def), medicineSubOrder(b.def); sa != sb {
			return sa < sb
		}
		if ha, hb := itemHealAmount(a.def), itemHealAmount(b.def); ha != hb {
			return ha > hb
		}
		if pa, pb := itemPrice(a.def), itemPrice(b.def); pa != pb {
			return pa > pb
		}
	case itemConsumable:
		if sa, sb := consumableSubOrder(a.def), consumableSubOrder(b.def); sa != sb {
			return sa < sb
		}
		if pa, pb := itemPrice(a.def), itemPrice(b.def); pa != pb {
			return pa > pb
		}
	case itemSkillBook:
		if la, lb := itemNeedLevel(a.def), itemNeedLevel(b.def); la != lb {
			return la < lb
		}
		if pa, pb := itemPrice(a.def), itemPrice(b.def); pa != pb {
			return pa > pb
		}
	case itemMaterial:
		if sa, sb := materialSubOrder(a.name, a.def), materialSubOrder(b.name, b.def); sa != sb {
			return sa < sb
		}
		if pa, pb := itemPrice(a.def), itemPrice(b.def); pa != pb {
			return pa > pb
		}
	}
	return a.name < b.name
}

func itemPrice(def *ClientItemDef) uint32 {
	if def == nil {
		return 0
	}
	return def.Price
}

func itemNeedLevel(def *ClientItemDef) byte {
	if def == nil {
		return 0
	}
	return def.NeedLevel
}

// itemEquipLevel 仅在 Need==0（等级需求）时返回佩戴等级，避免把攻/魔/道需求点数当等级排序。
func itemEquipLevel(def *ClientItemDef) int {
	if def == nil {
		return 0
	}
	if def.Need == 0 {
		return int(def.NeedLevel)
	}
	return 1000 // 属性需求装排在同部位等级需求装之后，再按价格升序
}

func itemHealAmount(def *ClientItemDef) int {
	if def == nil {
		return 0
	}
	return int(def.AC) + int(def.MAC)
}

// assistItemSettings 保存当前角色会话中的地面物品显示设置。
type assistItemSettings struct {
	hideAll         bool
	showLootBonus   bool // 小极品单独展示：不受逐项隐藏、全部隐藏和关闭物品名称影响
	onlyLootBonus   bool // 仅看小极品：地面只展示小极品掉落物
	lootBonusPickup bool // 小极品必捡：自动/挂机拾取时优先拾取所有小极品
	rules           map[string]assistItemRule
	query           string
	tier            assistItemTier
	names           []string
	page            int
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
		{itemMedicine, "药品", 63, 52},
		{itemConsumable, "消耗", 118, 52},
		{itemSkillBook, "技能", 173, 52},
		{itemMaterial, "材料", 228, 52},
		{itemShopEquip, "商店装", 283, 67},
		{itemRareEquip, "极品装", 353, 67},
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
	s.assistButton(page, "小极品单独展示", 12, 248, 160, 26, func() string {
		return assistToggleLabel("小极品单独展示", items.showLootBonus)
	}, func() {
		items.showLootBonus = !items.showLootBonus
		s.saveAssistSettings()
	})
	s.assistButton(page, "仅看小极品", 178, 248, 118, 26, func() string {
		return assistToggleLabel("仅看小极品", items.onlyLootBonus)
	}, func() {
		items.onlyLootBonus = !items.onlyLootBonus
		s.saveAssistSettings()
	})
	s.assistButton(page, "小极品必捡", 302, 248, 118, 26, func() string {
		return assistToggleLabel("小极品必捡", items.lootBonusPickup)
	}, func() {
		items.lootBonusPickup = !items.lootBonusPickup
		s.saveAssistSettings()
	})
	page.OnDirectPaint = func(c *UIControl, proj [16]float32) {
		s.gl.DrawQuadColor(float32(c.AbsX()+12), float32(c.AbsY()+244), float32(c.Width-24), 1, 0.36, 0.30, 0.22, 1, proj)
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
	entries := make(map[string]assistItemEntry)
	query := strings.ToLower(items.query)
	for _, item := range s.groundItems {
		entries[item.Name] = assistItemEntry{name: item.Name, tier: itemMaterial}
	}
	for name := range items.rules {
		entries[name] = assistItemEntry{name: name, tier: itemMaterial}
	}
	// 同名物品共用显示规则，保留更高优先级分组与代表定义（同组取更高价值/属性者）。
	for _, def := range s.State.ItemDefs {
		if def == nil || def.Name == "" {
			continue
		}
		tier := def.assistTier()
		cur, ok := entries[def.Name]
		if !ok || tier > cur.tier ||
			(tier == cur.tier && (cur.def == nil || def.Price > cur.def.Price ||
				(def.Price == cur.def.Price && equipStatScore(def) > equipStatScore(cur.def)))) {
			entries[def.Name] = assistItemEntry{name: def.Name, tier: tier, def: def}
		}
	}
	filtered := make([]assistItemEntry, 0, len(entries))
	for _, e := range entries {
		if e.name != "" && (items.tier == itemAll || items.tier == e.tier) && strings.Contains(strings.ToLower(e.name), query) {
			filtered = append(filtered, e)
		}
	}
	sort.Slice(filtered, func(i, j int) bool {
		return compareAssistItems(filtered[i], filtered[j])
	})
	items.names = items.names[:0]
	for _, e := range filtered {
		items.names = append(items.names, e.name)
	}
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
	if item == nil {
		return false
	}
	lootBonus := isLootBonusItem(item.LootBonus)
	if s.assistItems.onlyLootBonus {
		return lootBonus
	}
	if lootBonus && s.assistItems.showLootBonus {
		return true
	}
	return !s.assistItems.hideAll && !s.assistItems.rules[item.Name].Hidden
}

// effectiveAssistItemRule 返回地面物品最终生效的拾取与优先级规则；
// 开启「小极品必捡」时，所有有效小极品均允许普通/挂机自动拾取并置为最高优先。
func (s *PlayScene) effectiveAssistItemRule(item *GroundItemInfo) assistItemRule {
	if item == nil {
		return assistItemRule{}
	}
	rule := s.assistItems.rules[item.Name]
	if s.assistItems.lootBonusPickup && isLootBonusItem(item.LootBonus) {
		rule.SkipPickup = false
		rule.HuntPickup = true
		rule.Priority = true
	}
	return rule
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
	var bestRule assistItemRule
	for _, item := range s.groundItems {
		if item.X != my.CurrX || item.Y != my.CurrY || now < item.nextPickup {
			continue
		}
		rule := s.effectiveAssistItemRule(item)
		if (s.assistHunt.active && !rule.HuntPickup) || (!s.assistHunt.active && rule.SkipPickup) {
			continue
		}
		if best == nil || (rule.Priority && !bestRule.Priority) ||
			(rule.Priority == bestRule.Priority && item.ID < best.ID) {
			best = item
			bestRule = rule
		}
	}
	if best != nil {
		best.nextPickup = now + 3000
		s.lastAutoPickupTick = now
		s.sendPickupItem(best.ID)
	}
}
