// 本文件负责背包网格、金币显示与物品交互。
package main

import (
	"fmt"
	"strings"

	"github.com/guozi9999/marfago/internal/protocol"
)

// 背包面板 — 移植自 DItemBag/DItemGrid (FState.pas:1167-1174 窗口+网格,
// 4527-4661 网格交互, 4602-4641 双击, 1279-1292 金币/关闭,
// 4451-4520 背包直接绘制 + 修理/关闭按钮)。
const (
	bagGridCols = 8
	bagGridRows = 6

	// 网格几何必须与 Prguse[3] 背景图里烘焙好的格线重合：实测格线
	// 起点 (19,13)、每格 36×32。底图只有五排，在第五排的起点拼接一排。
	// Delphi 记录里的 (33,43)/286×162 对不上这张图 — 会让物品图标
	// 整体下沉一格、右移 14px（"物品不在格子里"）。
	bagGridX      = 19
	bagGridY      = 13
	bagGridCellW  = 36
	bagGridCellH  = 32
	bagRowInsertY = 142
)

// bagLayout 记录最近一次同步的背包布局。
type bagLayout uint8

const (
	bagLayoutNormal bagLayout = iota
	bagLayoutMerchant
	bagLayoutTrade
)

func (s *PlayScene) buildBag() {
	ui := s.ui
	prg := s.resources.Prguse

	bag := NewUIControl("DItemBag", KindWindow)
	bag.Floating = true
	bag.Left, bag.Top = 0, 0
	if prg != nil {
		bag.SetImgIndex(prg, ImgBagBg)
	} else {
		bag.Width, bag.Height = 336, 270
	}
	bag.Height += bagGridCellH
	if prg != nil {
		bag.OnInRealArea = func(c *UIControl, x, y int) bool {
			if y >= bagRowInsertY {
				y -= bagGridCellH
			}
			img := prg.GetImage(ImgBagBg)
			return img == nil || img.RGBA == nil || img.RGBA.RGBAAt(x, y).A != 0
		}
	}
	bag.Visible = false
	// 背包直接绘制: 背景 + 金币数 + 悬浮物品信息
	// (DItemBagDirectPaint, FState:4451-4484)。
	bag.OnDirectPaint = func(c *UIControl, proj [16]float32) {
		s.paintBagWindow(c, proj)
	}
	ui.Root.AddChild(bag)
	s.hudBag = bag

	// 物品网格：几何与背景图烘焙的格线一致（见 bagGridX/bagGridY 注释）。
	// 点击区覆盖底图内完整的 8×6 格线，避免第六排只剩 2px 可命中。
	grid := NewUIControl("DItemGrid", KindGrid)
	grid.Left, grid.Top = bagGridX, bagGridY
	grid.ColCount, grid.RowCount = bagGridCols, bagGridRows
	grid.ColWidth, grid.RowHeight = bagGridCellW, bagGridCellH
	grid.OnGridPaint = func(c *UIControl, col, row, x, y, w, h int, selected bool, proj [16]float32) {
		s.paintBagCell(col, row, x, y, w, h, selected, proj)
	}
	grid.OnGridSelect = func(c *UIControl, col, row int) { s.bagGridSelect(col, row) }
	grid.OnDblClick = func(c *UIControl, x, y int) {
		if col, row, ok := c.ColRowAt(x, y); ok {
			s.bagGridDblClick(col, row)
		}
	}
	grid.OnGridMouseMove = func(c *UIControl, col, row int) { s.bagGridHover(col, row) }
	bag.AddChild(grid)

	// 金币按钮: 对齐 #3 左下角圆形凹槽 (DlgConf: DGold@(10,190))。
	// 拿起金币堆 (Index = moveIdxBagGold) 以便丢到地上。
	gold := NewUIControl("DGold", KindButton)
	gold.Left, gold.Top = 10, 190+bagGridCellH
	if prg != nil {
		gold.SetImgIndex(prg, ImgGoldBtn)
	} else {
		gold.Width, gold.Height = 40, 30
	}
	gold.OnClick = func(c *UIControl, x, y int) {
		// 手持交易金币点背包金币按钮 = 交易金币归零
		//（Delphi DGoldClick → DealZeroGold，FState:4673-4681/5820-5826）。
		if s.itemMove.Moving && s.itemMove.Index == moveIdxDealGold {
			if s.sendDealChgGold != nil {
				s.sendDealChgGold(0)
			}
			s.itemMove.End()
			return
		}
		// 手持其他物品时点击 = 取消手持（Delphi 二次点击取消）。
		if s.itemMove.Moving {
			s.itemMove.Cancel(s.State)
			return
		}
		if s.State.Gold <= 0 {
			return
		}
		gSound.PlaySound(sMoney)
		// 金币无物品实例; 放置目标会弹出数量输入。
		s.itemMove.Moving = true
		s.itemMove.Index = moveIdxBagGold
		s.itemMove.FromBelt = -1
	}
	bag.AddChild(gold)

	// 修理按钮: 对齐 #3 右下角烘焙的 USE 图素 (DlgConf: DRepairItem@(253,182))。
	repair := NewUIControl("DRepairItem", KindButton)
	repair.Left, repair.Top = 253, 182+bagGridCellH
	if prg != nil {
		repair.SetImgIndex(prg, ImgRepairBtn)
	} else {
		repair.Width, repair.Height = 44, 16
	}
	repair.OnDirectPaint = func(c *UIControl, proj [16]float32) {
		// 常态由图底烘焙, 按下时重绘一次提供反馈。
		if c.Downed && prg != nil {
			s.ui.BlitImage(prg, ImgRepairBtn, c.AbsX(), c.AbsY(), proj)
		}
	}
	bag.AddChild(repair)

	// 关闭按钮: 对齐 #3 右下角烘焙红叉 (DlgConf: DClosebag@(309,203))。
	closeBtn := NewUIControl("DClosebag", KindButton)
	closeBtn.Left, closeBtn.Top = 309, 203+bagGridCellH
	if prg != nil {
		closeBtn.SetImgIndex(prg, ImgCloseSmall)
	} else {
		closeBtn.Width, closeBtn.Height = 16, 23
	}
	closeBtn.OnDirectPaint = func(c *UIControl, proj [16]float32) {
		if c.Downed && prg != nil {
			s.ui.BlitImage(prg, ImgCloseSmall, c.AbsX(), c.AbsY(), proj)
		}
	}
	closeBtn.OnClick = func(c *UIControl, x, y int) { s.State.ShowBag = false }
	bag.AddChild(closeBtn)
}

// paintBagWindow 绘制背包背景及窗口内的金币数和悬浮物品信息行
// (DItemBagDirectPaint, FState:4451-4484)。
func (s *PlayScene) paintBagWindow(c *UIControl, proj [16]float32) {
	prg := s.resources.Prguse
	if prg != nil {
		if tex := s.resources.GetTexture(prg, ImgBagBg); tex != 0 {
			x, y := float32(c.AbsX()), float32(c.AbsY())
			w, h := float32(c.Width), float32(c.Height-bagGridCellH)
			// 重复一排原有格线，金币栏和底框随下半段移下 32 像素。
			s.gl.DrawQuadSub(tex, w, h, 0, 0, w, bagRowInsertY, x, y, w, bagRowInsertY, 1, 1, 1, 1, proj)
			s.gl.DrawQuadSub(tex, w, h, 0, bagRowInsertY-bagGridCellH, w, h-bagRowInsertY+bagGridCellH,
				x, y+bagRowInsertY, w, h-bagRowInsertY+bagGridCellH, 1, 1, 1, 1, proj)
		}
	}
	if s.text == nil {
		return
	}
	// 金币数绘在钱袋右侧的黑色长条中（MirClient/FState.pas:4643）。
	s.text.DrawText(goldStr(s.State.Gold), float32(c.AbsX()+65), float32(c.AbsY()+185+bagGridCellH), 1, 1, 1, 1, proj)
	// 悬浮物品信息: 名称黄色, 后续行白色, 不可用时末行红色
	// (Left+70, Top+215 / +229 / +243)。
	it := s.bagHoverItem
	if it == nil || s.State.FindBagItemByMakeIndex(it.MakeIndex) < 0 {
		return
	}
	text, useable := GetMouseItemInfo(s.State, it)
	lines := strings.Split(text, "\\")
	dc, mc, sc := protocol.LootBonusStats(it.LootBonus)
	_, _, skill := protocol.LootBonusSkill(it.LootBonus)
	hasBonusStat := dc+mc+sc > 0
	hasBonusSkill := skill != ""
	const infoLeft, infoRight = 70, 297 // Prguse[3] 底部信息框内的左右留白。
	ax, ay := c.AbsX()+infoLeft, c.AbsY()+215+bagGridCellH
	for i, ln := range lines {
		if i > 2 {
			break
		}
		col := [4]float32{1, 1, 1, 1}
		switch {
		case i == 0:
			col = [4]float32{1, 1, 0, 1}
			if nc, ok := lootBonusNameColor(it.LootBonus); ok {
				col = nc
			}
		case i == 2 && !useable:
			col = [4]float32{1, 0, 0, 1}
		}
		ln = fitTextWidth(ln, infoRight-infoLeft, s.text.MeasureText)
		if i == 0 {
			s.text.DrawText(ln, float32(ax), float32(ay+i*14), col[0], col[1], col[2], col[3], proj)
		} else {
			drawTooltipLineSpans(s.text, ln, float32(ax), float32(ay+i*14), col, hasBonusStat, hasBonusSkill, proj)
		}
	}
}

// syncBagWindow 仅在切换普通、商店或交易布局时重新定位背包。
func (s *PlayScene) syncBagWindow() {
	bag := s.hudBag
	if bag == nil {
		return
	}
	var layout bagLayout
	switch {
	case s.State.InDeal:
		layout = bagLayoutTrade
	case s.State.ShowNpcDialog || s.State.ShowShop:
		layout = bagLayoutMerchant
	}
	if layout != s.bagLayout {
		bag.Left, bag.Top = 0, 0
		if layout == bagLayoutMerchant {
			bag.Left = min(475, ScreenWidth-bag.Width)
		}
		s.bagLayout = layout
		s.bagHoverItem = nil
		s.tooltip.Clear()
	}
	bag.Visible = s.State.ShowBag
}

// bagSlotIndex 将网格坐标映射为背包槽位 (超出 48 格背包网格的格子无效)。
func bagSlotIndex(col, row int) int {
	idx := col + row*bagGridCols
	if idx >= protocol.BagGridSlots {
		return -1
	}
	return idx
}

// paintBagCell 绘制单个背包格 (DItemGridGridPaint, FState:
// 4643-4661): 无格子背景 (已烘焙在 [3] 中), 图标原始尺寸居中
// 带 (-1,+1) 偏移, 无选中高亮 (处理函数忽略 gdSelected)。
func (s *PlayScene) paintBagCell(col, row, x, y, w, h int, _ bool, proj [16]float32) {
	idx := bagSlotIndex(col, row)
	if idx < 0 {
		return
	}
	item := s.State.BagItems[idx]
	if item != nil {
		s.paintItemGridIcon(item, x, y, w, h, proj)
	}
}

// paintItemGridIcon 绘制背包或交易格的图标，缩小超出格子内框的图标。
func (s *PlayScene) paintItemGridIcon(item *BagItem, x, y, w, h int, proj [16]float32) {
	items := s.resources.Items
	if item == nil || items == nil {
		return
	}
	looks := int(item.Looks())
	if looks < 0 || looks >= items.Count {
		return
	}
	img := items.GetImage(looks)
	if img == nil || img.Width <= 0 || img.Height <= 0 {
		return
	}
	tex := s.resources.GetTexture(items, looks)
	if tex == 0 {
		return
	}
	iw, ih := float32(img.Width), float32(img.Height)
	// 留出格线的像素，尽可能保留原来的 -1/+1 绘制偏移。
	innerW, innerH := float32(w-2), float32(h-2)
	scale := min(1, innerW/iw, innerH/ih)
	iw, ih = iw*scale, ih*scale
	dx := max(0, (innerW-iw)/2-1)
	dy := max(0, min((innerH-ih)/2+1, innerH-ih))
	s.gl.DrawQuad(tex, float32(x+1)+dx, float32(y+1)+dy, iw, ih, proj)
}

// bagGridSelect: 拿起/放下/交换 (FState.pas:4557-4600)。
func (s *PlayScene) bagGridSelect(col, row int) {
	idx := bagSlotIndex(col, row)
	if idx < 0 {
		return
	}
	st := s.State

	if !s.itemMove.Moving {
		// 拿起此格中的物品。
		if item := st.BagItems[idx]; item != nil {
			s.playItemClickSound(item)
			s.itemMove.Begin(idx, item)
			st.BagItems[idx] = nil
		}
		return
	}

	mi := s.itemMove.Index
	switch {
	case mi >= -13 && mi < 0:
		// 装备 → 背包: 服务端脱装备。Delphi 无空格限制，
		// 直接发包（FState:4577-4582），服务端放入首个空位。
		if s.sendTakeOff != nil {
			s.sendTakeOff(moveEquipSlot(mi))
			s.itemMove.End()
		}
	case mi >= -29 && mi <= -20:
		// 交易物品 → 背包: 取回交易品 (FState:4584-4585)。
		if st.BagItems[idx] == nil && s.sendDealDel != nil {
			s.sendDealDel(s.itemMove.Item.MakeIndex)
			s.itemMove.End()
		}
	case s.itemMove.FromBelt >= 0:
		// 物品栏 → 背包：目标为空直接移入；目标为消耗品且原物品栏格为空时互换。
		fromBelt := s.itemMove.FromBelt
		target := st.BagItems[idx]
		held := s.itemMove.Item
		if target == nil {
			st.BagItems[idx] = &held
			s.itemMove.End()
			s.saveAssistSettings()
		} else if canPlaceInBelt(target) && fromBelt < len(st.BeltItems) && st.BeltItems[fromBelt] == nil {
			st.BagItems[idx] = &held
			st.BeltItems[fromBelt] = target
			st.beltTypes[fromBelt] = target.Idx
			s.itemMove.End()
			s.saveAssistSettings()
		}
	case mi >= 0:
		// 背包 → 背包: 客户端本地放置/交换 (服务端维护物品列表;
		// 布局由客户端管理直到下次服务端同步)。
		if mi < len(st.BagItems) {
			target := st.BagItems[idx]
			held := s.itemMove.Item
			st.BagItems[mi], st.BagItems[idx] = target, &held
		}
		s.itemMove.End()
	}
}

// bagGridDblClick 双击背包格 (FState:4602-4641)。双击的第一次点击
// 会拿起格子物品, 因此双击触发时走的是手持分支 (:4622-4637):
// Ctrl+双击 = 整理到背包首个空位; 普通双击 = 使用 (Delphi 双击
// 不穿装备, 装备须拖到格位)。
func (s *PlayScene) bagGridDblClick(col, row int) {
	idx := bagSlotIndex(col, row)
	if idx < 0 {
		return
	}
	if !s.itemMove.Moving {
		return
	}
	if s.ctrlDown {
		// Ctrl+双击 = 整理 (FState:4626-4631, AddItemBag)。
		fromBelt := s.itemMove.FromBelt
		it := s.itemMove.Item
		s.itemMove.End()
		returnItemToBag(s.State, it)
		if fromBelt >= 0 {
			s.saveAssistSettings()
		}
		return
	}
	if s.itemMove.Index == idx {
		item := s.itemMove.Item
		if item.Def != nil && (item.Def.StdMode <= 4 || item.Def.StdMode == 31) {
			s.itemMove.Cancel(s.State)
			s.useHeldItem(item)
		} else {
			// 武器等不能直接使用的物品，双击时放回原格。
			s.itemMove.Cancel(s.State)
		}
	}
}

// returnItemToBag 将物品放回 48 格背包首个空位；若背包已满则兜底放入空物品栏格。
// 仅本地视觉恢复, 背包内容仍以服务端为准。
func returnItemToBag(gs *GameState, item BagItem) {
	for i := range gs.BagItems {
		if gs.BagItems[i] == nil {
			it := item
			gs.BagItems[i] = &it
			return
		}
	}
	for slot := range gs.BeltItems {
		if gs.BeltItems[slot] == nil {
			it := item
			gs.BeltItems[slot] = &it
			return
		}
	}
}

// useHeldItem 使用手持物品 (Delphi EatItem -1 分支,
// ClMain.pas:1975-1999)。StdMode=4 且 Shape<100 的技能书先弹学习
// 确认; 确认前保留原格，收到服务端删除消息后再移除。
func (s *PlayScene) useHeldItem(item BagItem) {
	if item.Def == nil || s.sendUseItem == nil {
		return
	}
	send := func() {
		if idx := itemUseSoundIdx(item.Def.StdMode); idx >= 0 {
			gSound.PlaySound(idx)
		}
		if s.sendUseItem != nil {
			s.sendUseItem(item.MakeIndex)
		}
	}
	if item.Def.StdMode == 4 && item.Def.Shape < 100 {
		prompt := "确认开始学习"
		if item.Def.Shape >= 50 {
			prompt = "您确认开始学习"
		}
		ShowConfirm(s, fmt.Sprintf("%s \"%s\"?", prompt, item.Def.Name),
			[]ModalResult{MrYes, MrNo}, DlgNormal, func(mr ModalResult) {
				if mr == MrYes {
					send()
				}
			})
		return
	}
	send()
}

// bagGridHover 在格子下方显示物品提示 (FState:4527-4555) 并
// 更新窗口内信息区域。
func (s *PlayScene) bagGridHover(col, row int) {
	idx := bagSlotIndex(col, row)
	if idx < 0 || s.hudBag == nil {
		s.bagHoverItem = nil
		s.tooltip.Clear()
		return
	}
	item := s.State.BagItems[idx]
	if item == nil {
		s.bagHoverItem = nil
		s.tooltip.Clear()
		return
	}
	s.bagHoverItem = item
	text, useable := GetMouseItemInfo(s.State, item)
	color := [4]float32{1, 1, 1, 1}
	if !useable {
		color = [4]float32{1, 0.3, 0.3, 1}
	}
	// 锚定在格子左下角, 向下展开 (Delphi
	// ShowHint drawUp=FALSE, FState:4548-4550)。
	ax := s.hudBag.AbsX() + bagGridX + col*bagGridCellW
	ay := s.hudBag.AbsY() + bagGridY + (row+1)*bagGridCellH
	s.showItemTooltip(ax, ay, item, text, color, false)
}

// playItemClickSound 按物品类型播放点击音效（Delphi SoundUtil:293-310）。
func (s *PlayScene) playItemClickSound(item *BagItem) {
	if item == nil || item.Def == nil {
		gSound.PlaySound(sItmClick)
		return
	}
	name := ""
	if item.Def != nil {
		name = item.Def.Name
	}
	gSound.PlaySound(itemClickSoundIdx(item.Def.StdMode, name))
}
