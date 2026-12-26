// 本文件实现双方交易面板及物品和金币交互。
package main

import "time"

// 交易窗口 — 移植自 DDealDlg/DDealRemoteDlg (FState.pas:1459-1491
// 布局, 5613-5865 行为): 己方 5×2 网格, 对方 5×2 网格, 金币输入,
// 确认/关闭带 4 秒操作节流 (g_dwDealActionTick)。
func (s *PlayScene) buildDealPanels() {
	ui := s.ui
	prg := s.resources.Prguse

	// 对方面板 [390] 在右上方, 己方面板 [389] 在其下方
	// (FState OpenDealDlg 重定位 :5617-5620)。
	remote := NewUIControl("DDealRemoteDlg", KindWindow)
	remote.Floating = true // DFM: 交易窗口可拖动
	if prg != nil {
		remote.SetImgIndex(prg, ImgDealRem)
	} else {
		remote.Width, remote.Height = 220, 175
	}
	remote.Left = ScreenWidth - 236 - 100
	remote.Top = 0
	remote.Visible = false
	remote.OnDirectPaint = func(c *UIControl, proj [16]float32) { s.paintDealRemote(c, proj) }
	ui.Root.AddChild(remote)
	s.hudDealRemote = remote

	own := NewUIControl("DDealDlg", KindWindow)
	own.Floating = true // DFM: 交易窗口可拖动
	if prg != nil {
		own.SetImgIndex(prg, ImgDealBg)
	} else {
		own.Width, own.Height = 236, 175
	}
	own.Left = ScreenWidth - 236 - 100
	own.Top = remote.Height + 4
	own.Visible = false
	own.OnDirectPaint = func(c *UIControl, proj [16]float32) { s.paintDealOwn(c, proj) }
	ui.Root.AddChild(own)
	s.hudDealOwn = own

	// 己方物品网格: 5×2 @21,56, 格子 36×33 (FState:1465-1468)。
	grid := NewUIControl("DDGrid", KindGrid)
	grid.Left, grid.Top = 21, 56
	grid.ColCount, grid.RowCount = 5, 2
	grid.ColWidth, grid.RowHeight = 36, 33
	grid.OnGridPaint = func(c *UIControl, col, row, x, y, w, h int, selected bool, proj [16]float32) {
		idx := col + row*5
		s.paintItemGridIcon(s.State.DealItems[idx], x, y, w, h, proj)
	}
	grid.OnGridSelect = func(c *UIControl, col, row int) { s.dealGridSelect(col + row*5) }
	grid.OnGridMouseMove = func(c *UIControl, col, row int) {
		s.dealCellHover(s.State.DealItems[col+row*5], c.AbsX()+col*36, c.AbsY()+(row+1)*33)
	}
	own.AddChild(grid)

	// 对方网格: 5×2 只读 (RowCount=2, FState:1485-1488; 绘制遍历
	// 0..9, DDRGridGridPaint :5789-5807)。
	rgrid := NewUIControl("DDRGrid", KindControl)
	rgrid.Left, rgrid.Top = grid.Left, grid.Top
	rgrid.Width, rgrid.Height = grid.effectiveSize()
	rgrid.OnDirectPaint = func(c *UIControl, proj [16]float32) {
		for idx, item := range s.State.DealRemoteItems {
			x := c.AbsX() + idx%grid.ColCount*grid.ColWidth
			y := c.AbsY() + idx/grid.ColCount*grid.RowHeight
			s.paintItemGridIcon(item, x, y, grid.ColWidth, grid.RowHeight, proj)
		}
	}
	rgrid.OnMouseMove = func(c *UIControl, x, y int) {
		col, row := (x-c.Left)/grid.ColWidth, (y-c.Top)/grid.RowHeight
		s.dealCellHover(s.State.DealRemoteItems[col+row*grid.ColCount], c.AbsX()+col*grid.ColWidth, c.AbsY()+(row+1)*grid.RowHeight)
	}
	remote.AddChild(rgrid)

	// 金币圆槽的可见区域参与命中，金币图标在圆槽内居中。
	goldBtn := NewUIControl("DDGold", KindButton)
	goldBtn.Left, goldBtn.Top = 1, 123
	goldBtn.Width, goldBtn.Height = 54, 52
	goldBtn.OnInRealArea = func(c *UIControl, x, y int) bool {
		dx, dy := x-c.Width/2, y-c.Height/2
		return dx*dx+dy*dy < 26*26
	}
	goldBtn.OnDirectPaint = func(c *UIControl, proj [16]float32) {
		s.ui.BlitImage(prg, ImgDealGold, c.AbsX()+9, c.AbsY()+15, proj)
	}
	goldBtn.OnClick = func(c *UIControl, x, y int) { s.dealGoldClick() }
	own.AddChild(goldBtn)

	// 确认和关闭复用底图上的图标。
	ok := NewUIControl("DDealOk", KindButton)
	ok.Left, ok.Top = 152, 124
	ok.Width, ok.Height = 49, 23
	ok.OnDirectPaint = s.paintMerchantClose
	ok.OnClick = func(c *UIControl, x, y int) { s.dealConfirm() }
	own.AddChild(ok)

	closeBtn := NewUIControl("DDealClose", KindButton)
	closeBtn.Left, closeBtn.Top = 220, 42
	closeBtn.Width, closeBtn.Height = 16, 23
	closeBtn.OnDirectPaint = s.paintMerchantClose
	// 关闭与确认共用节流门控 (FState:5667-5673)。
	closeBtn.OnClick = func(c *UIControl, x, y int) {
		if !s.dealThrottled() {
			s.cancelDeal()
		}
	}
	own.AddChild(closeBtn)
}

func (s *PlayScene) syncDealWindows() {
	if s.hudDealOwn != nil {
		s.hudDealOwn.Visible = s.State.InDeal
	}
	if s.hudDealRemote != nil {
		s.hudDealRemote.Visible = s.State.InDeal
	}
	// 交易打开的瞬间强制打开背包一次 (OpenDealDlg, FState:5623)。
	if s.State.InDeal && !s.dealWasOpen {
		s.State.ShowBag = true
	}
	s.dealWasOpen = s.State.InDeal
}

func (s *PlayScene) paintDealOwn(c *UIControl, proj [16]float32) {
	prg := s.resources.Prguse
	if prg != nil {
		s.ui.BlitImage(prg, ImgDealBg, c.AbsX(), c.AbsY(), proj)
	}
	if s.text == nil {
		return
	}
	name := ""
	if s.State.MySelf != nil {
		name = s.State.MySelf.UserName
	}
	s.paintDealName(c, name, proj)
	s.text.DrawText(goldStr(s.State.DealGold), float32(c.AbsX()+64), float32(c.AbsY()+131), 1, 0.9, 0.3, 1, proj)
}

func (s *PlayScene) paintDealRemote(c *UIControl, proj [16]float32) {
	prg := s.resources.Prguse
	if prg != nil {
		s.ui.BlitImage(prg, ImgDealRem, c.AbsX(), c.AbsY(), proj)
		// DDRGold: 对方侧仅展示的金币按钮 [28]@(11,137),
		// 无点击行为 (FState:1489-1491)。
		s.ui.BlitImage(prg, ImgDealGold, c.AbsX()+10, c.AbsY()+138, proj)
	}
	if s.text == nil {
		return
	}
	s.paintDealName(c, s.State.DealPartner, proj)
	s.text.DrawText(goldStr(s.State.DealRemoteGold), float32(c.AbsX()+64), float32(c.AbsY()+131), 1, 0.9, 0.3, 1, proj)
}

// paintDealName 在底图的姓名框内居中文字，超长时保留前缀和省略号。
func (s *PlayScene) paintDealName(c *UIControl, name string, proj [16]float32) {
	const nameLeft, nameWidth = 59, 106
	if s.text.MeasureText(name) > nameWidth {
		const ellipsis = "…"
		name = textPrefixWithin(name, nameWidth-s.text.MeasureText(ellipsis), s.text.MeasureChar) + ellipsis
	}
	width := s.text.MeasureText(name)
	s.text.DrawText(name, float32(c.AbsX()+nameLeft+(nameWidth-width)/2), float32(c.AbsY()+6), 1, 1, 1, 1, proj)
}

// dealThrottled 对应 g_dwDealActionTick (FState: 交易操作设置 4 秒
// 冷却; 各处理函数以此为门控)。
func (s *PlayScene) dealThrottled() bool {
	now := time.Now().UnixMilli()
	if now < s.dealActionTick {
		return true
	}
	s.dealActionTick = now + 4000
	return false
}

// dealGridSelect: 拿起/放置交易物品 (FState:5722-5756)。
func (s *PlayScene) dealGridSelect(idx int) {
	if idx < 0 || idx >= 10 || s.State.DealEnd {
		return
	}
	if s.itemMove.Moving && s.itemMove.Index == moveIdxBagGold {
		s.dealGoldClick()
		return
	}
	if s.dealThrottled() {
		return
	}
	st := s.State
	if !s.itemMove.Moving {
		if item := st.DealItems[idx]; item != nil {
			s.tooltip.Clear()
			s.playItemClickSound(item)
			s.itemMove.Begin(moveIdxDeal(idx), item)
			st.DealItems[idx] = nil
		}
		return
	}
	mi := s.itemMove.Index
	switch {
	case s.itemMove.FromInventory():
		// 从背包或物品栏 → 放入交易栏。Delphi 无条件发包（FState:5744-5747），
		// 目标格是否占用由服务端决定；回包按服务端指定槽位放置。
		if s.sendDealAdd != nil {
			fromBelt := s.itemMove.FromBelt
			s.sendDealAdd(s.itemMove.Item.MakeIndex)
			if fromBelt >= 0 {
				s.saveAssistSettings()
			}
			s.itemMove.End()
		}
	case mi >= -29 && mi <= -20:
		// 重新排列己方交易物品 (服务端列表顺序无关; 删除
		// 通过 MakeIndex 定位物品)。
		if st.DealItems[idx] == nil {
			it := s.itemMove.Item
			st.DealItems[idx] = &it
			s.itemMove.End()
		}
	}
}

func (s *PlayScene) dealCellHover(item *BagItem, x, y int) {
	if item == nil {
		s.tooltip.Clear()
		return
	}
	text, useable := GetMouseItemInfo(s.State, item)
	color := [4]float32{1, 1, 1, 1}
	if !useable {
		color = [4]float32{1, 0.3, 0.3, 1}
	}
	s.showItemTooltip(x, y, item, text, color, false)
}

// dealGoldClick: 拿起交易金币或弹出输入框输入金额
// (FState:5828-5865)。
func (s *PlayScene) dealGoldClick() {
	if s.State.DealEnd || s.dealThrottled() {
		return
	}
	gSound.PlaySound(sMoney)
	if (s.itemMove.Moving && (s.itemMove.Index == moveIdxBagGold || s.itemMove.Index == moveIdxDealGold)) ||
		(!s.itemMove.Moving && s.State.DealGold == 0 && s.State.Gold > 0) {
		s.itemMove.End()
		max := s.State.DealGold + s.State.Gold
		ShowInput(s, "请输入交易金币数量", func(ok bool, text string) {
			if !ok {
				return
			}
			amount := atoiClamped(text, 0, max)
			if amount > 0 && s.sendDealChgGold != nil {
				s.sendDealChgGold(amount)
			}
		})
		return
	}
	if !s.itemMove.Moving && s.State.DealGold > 0 {
		// 取回已放入的金币。
		s.itemMove.Moving = true
		s.itemMove.Index = moveIdxDealGold
		s.itemMove.FromBelt = -1
	}
}

// dealConfirm 锁定交易 (FState:5646-5665)。
func (s *PlayScene) dealConfirm() {
	if s.dealThrottled() {
		return
	}
	if s.sendDealEnd != nil {
		s.sendDealEnd()
	}
	s.State.DealEnd = true
	// 确认时若手持己方交易物品则自动放回交易栏
	// (FState:5656-5663: Index -29..-20 → AddDealItem + 结束拖拽)。
	if s.itemMove.Moving && s.itemMove.Index >= -29 && s.itemMove.Index <= -20 {
		if s.sendDealAdd != nil {
			s.sendDealAdd(s.itemMove.Item.MakeIndex)
		}
		s.itemMove.End()
	}
}

// resetDeal 在交易开始或结束时清空交易状态。
func (s *PlayScene) resetDeal() {
	st := s.State
	for i := range st.DealItems {
		st.DealItems[i] = nil
	}
	for i := range st.DealRemoteItems {
		st.DealRemoteItems[i] = nil
	}
	st.DealGold = 0
	st.DealRemoteGold = 0
	st.DealEnd = false
}

// cancelDeal 让关闭按钮和 Esc 共用交易取消逻辑。
func (s *PlayScene) cancelDeal() {
	if s.sendDealCancel != nil {
		s.sendDealCancel()
	}
	s.State.InDeal = false
}
