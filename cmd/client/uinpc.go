// 本文件负责 NPC 对话、商品明细和商店交互。
package main

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// NPC 对话框 + 商店面板 — 移植自 DMerchantDlg (FState.pas:4806-4880
// 富文本绘制, 5116-5162 点击), DMenuDlg 购买列表 (4887-5075) 及
// DSellDlg 出售/修理/寄存槽 (5164-5264)。
const (
	npcTextX                    = 30 // FState:4820
	npcTextY                    = 30 // FState:4821
	npcLineH                    = 16 // FState:4874
	menuMaxRows                 = 10 // MAXMENU
	menuRowH                    = 13 // LISTLINEHEIGHT
	menuRowY                    = 32 // 首行绘制、命中和提示共用的起点
	menuListLeft, menuListRight = 10, 284
)

type npcSegment struct {
	text      string
	tag       string // 非空 = 可点击链接, 携带此值
	pageDelta int    // 本地翻页方向
}

type npcClickPoint struct {
	x, y, w, h int
	tag        string
	pageDelta  int
}

// parseNpcDialog 解析 SMMerchantSay 消息体 (Delphi 标签语法:
// <显示文本/链接值>, 行以 '\' 分隔; FState:4830-4870)。
func (s *PlayScene) parseNpcDialog(body string) {
	s.npcLines = nil
	s.npcLineCentered = nil
	s.npcClicks = nil
	s.npcSelectTag = ""
	s.npcLastClickTag = ""
	s.npcPage = 0
	maxWidth := s.hudNpc.Width - 2*npcTextX
	measure := func(value string) int { return utf8.RuneCountInString(value) * 12 }
	if s.text != nil {
		measure = s.text.MeasureText
	}
	for line := range strings.SplitSeq(body, "\\") {
		var segs []npcSegment
		centered := false
		rest := line
		for {
			lt := strings.IndexByte(rest, '<')
			if lt < 0 {
				if rest != "" {
					segs = append(segs, npcSegment{text: rest})
				}
				break
			}
			gt := strings.IndexByte(rest[lt:], '>')
			if gt < 0 {
				segs = append(segs, npcSegment{text: rest})
				break
			}
			if lt > 0 {
				segs = append(segs, npcSegment{text: rest[:lt]})
			}
			tag := rest[lt+1 : lt+gt]
			rest = rest[lt+gt+1:]
			if tag == "C" {
				centered = true
				continue
			}
			if tag == "/C" {
				continue
			}
			if tag == "" {
				// 空标签隐藏商店窗口 (FState:4847-4850)。
				s.State.ShowShop = false
				continue
			}
			// <显示文本/链接值>
			display, link := tag, ""
			if before, after, ok := strings.Cut(tag, "/"); ok {
				display, link = before, after
			}
			segs = append(segs, npcSegment{text: display, tag: link})
		}
		// 同一份视觉行用于绘制、分页和链接命中。拆开的链接保留原标签。
		var row []npcSegment
		var rowWidth int
		for _, seg := range segs {
			start := 0
			for offset := 0; offset < len(seg.text); {
				_, size := utf8.DecodeRuneInString(seg.text[offset:])
				end := offset + size
				if rowWidth+measure(seg.text[start:end]) > maxWidth && (len(row) > 0 || offset > start) {
					if offset > start {
						row = append(row, npcSegment{text: seg.text[start:offset], tag: seg.tag})
					}
					s.npcLines = append(s.npcLines, row)
					s.npcLineCentered = append(s.npcLineCentered, centered)
					row, rowWidth, start = nil, 0, offset
				}
				offset = end
			}
			if start < len(seg.text) {
				value := seg.text[start:]
				row = append(row, npcSegment{text: value, tag: seg.tag})
				rowWidth += measure(value)
			}
		}
		s.npcLines = append(s.npcLines, row)
		s.npcLineCentered = append(s.npcLineCentered, centered)
	}
}

// parseGoodsText 解析 Delphi 商品列表文本 "名字/子菜单/价格/库存/..."
// （ClientGetSendGoodsList / ClientGetSendMakeDrugList，ClMain.pas:5565-5580：
// 每 4 段一组，名字/价格/库存任一为空则终止）。
func parseGoodsText(body string) []ShopItem {
	var goods []ShopItem
	fields := strings.Split(body, "/")
	for i := 0; i+3 < len(fields); i += 4 {
		name, sub, price, stock := fields[i], fields[i+1], fields[i+2], fields[i+3]
		if name == "" || price == "" || stock == "" {
			break
		}
		atoi := func(s string) int {
			n, _ := strconv.Atoi(s)
			return n
		}
		goods = append(goods, ShopItem{
			Name:    name,
			SubMenu: atoi(sub),
			Price:   atoi(price),
			Stock:   atoi(stock),
			Grade:   -1,
		})
	}
	return goods
}

func (s *PlayScene) buildNpcPanels() {
	ui := s.ui
	prg := s.resources.Prguse

	// --- NPC 对话框 (DMerchantDlg [384] @0,0) ---
	npc := NewUIControl("DMerchantDlg", KindWindow)
	npc.Floating = false // DFM: 不可拖动
	if prg != nil {
		npc.SetImgIndex(prg, ImgNpcDlg)
	} else {
		npc.Width, npc.Height = 416, 176
	}
	npc.Left, npc.Top = 0, 0
	npc.Visible = false
	npc.OnDirectPaint = func(c *UIControl, proj [16]float32) { s.paintNpcDialog(c, proj) }
	npc.OnMouseDown = func(c *UIControl, button, x, y int) { s.npcClick(x, y) }
	npc.OnMouseUp = func(c *UIControl, button, x, y int) { s.npcSelectTag = "" } // FState:5158-5162
	ui.Root.AddChild(npc)
	s.hudNpc = npc

	npcClose := NewUIControl("DMerchantDlgClose", KindButton)
	npcClose.Left, npcClose.Top = 399, 1 // 对齐 #384 右上角烘焙红叉
	npcClose.Width, npcClose.Height = 16, 23
	npcClose.OnDirectPaint = s.paintMerchantClose
	npcClose.OnClick = func(c *UIControl, x, y int) {
		s.State.ShowNpcDialog = false
		s.State.ShowShop = false
		s.syncMerchantWindows()
	}
	npc.AddChild(npcClose)

	// DMenuDlg 使用十周年底图 [385]，紧接 NPC 对话框下边。
	menu := NewUIControl("DMenuDlg", KindWindow)
	menu.Floating = false // DFM: 不可拖动
	if prg != nil {
		menu.SetImgIndex(prg, ImgShopBg)
	} else {
		menu.Width, menu.Height = 308, 205
	}
	menu.Left, menu.Top = npc.Left, npc.Top+npc.Height
	menu.Visible = false
	menu.OnDirectPaint = func(c *UIControl, proj [16]float32) { s.paintShopMenu(c, proj) }
	menu.OnMouseDown = func(c *UIControl, button, x, y int) {
		if button == 0 {
			s.menuRowClick(x-c.Left, y-c.Top)
		}
	}
	menu.OnMouseMove = func(c *UIControl, x, y int) {
		// 鼠标移出列表有效区清 Hint（DMenuDlgMouseMove，FState:5019-5026）。
		lx := x - c.Left
		ly := y - c.Top
		if lx < menuListLeft || lx >= menuListRight || ly < menuRowY || ly >= menuRowY+menuMaxRows*menuRowH {
			s.tooltip.Clear()
		}
	}
	ui.Root.AddChild(menu)
	s.hudMenu = menu

	// #385 背景中可见的圆形翻页按钮比箭头贴图大，点击区覆盖圆框。
	// 快速连点时场景会把第二次按下分发为双击，仍应翻一页。
	menuPrev := NewUIControl("DMenuPrev", KindButton)
	menuPrev.Left, menuPrev.Top = 35, 169
	menuPrev.Width, menuPrev.Height = 38, 36
	menuPrev.OnDirectPaint = s.paintShopPageButton(ImgShopPagePrev, -1)
	menuPrev.OnClick = func(c *UIControl, x, y int) { s.turnShopPage(-1) }
	menuPrev.OnDblClick = menuPrev.OnClick
	menu.AddChild(menuPrev)

	menuNext := NewUIControl("DMenuNext", KindButton)
	menuNext.Left, menuNext.Top = 82, 169
	menuNext.Width, menuNext.Height = 38, 36
	menuNext.OnDirectPaint = s.paintShopPageButton(ImgShopPageNext, 1)
	menuNext.OnClick = func(c *UIControl, x, y int) { s.turnShopPage(1) }
	menuNext.OnDblClick = menuNext.OnClick
	menu.AddChild(menuNext)

	// 点击区覆盖底图中的整个 OK 按钮，前景贴图仍画在原处。
	menuBuy := NewUIControl("DMenuBuy", KindButton)
	menuBuy.Left, menuBuy.Top = 212, 168
	menuBuy.Width, menuBuy.Height = 50, 24
	menuBuy.OnDirectPaint = func(c *UIControl, proj [16]float32) {
		if c.Downed {
			s.gl.DrawQuadColor(float32(c.AbsX()+4), float32(c.AbsY()+5), 43, 16, 0.58, 0.42, 0.18, 0.8, proj)
		}
		label := ""
		switch s.State.ShopMode {
		case 3:
			label = "取回"
		case 4:
			label = "制药"
		}
		if label == "" {
			s.ui.BlitImage(prg, ImgShopBuy, c.AbsX()+2, c.AbsY()+2, proj)
			return
		}
		x, y := float32(c.AbsX()+2), float32(c.AbsY()+2)
		const labelWidth, labelHeight = 44, 16
		s.gl.DrawQuadColor(x, y, labelWidth, labelHeight, 0.20, 0.16, 0.12, 1, proj)
		if s.text != nil {
			s.text.DrawText(label, x+float32(labelWidth-s.text.MeasureText(label))/2, y+2, 1, 1, 0.85, 1, proj)
		}
	}
	menuBuy.OnClick = func(c *UIControl, x, y int) { s.buySelected() }
	menu.AddChild(menuBuy)

	menuClose := NewUIControl("DMenuClose", KindButton)
	menuClose.Left, menuClose.Top = 291, 0
	menuClose.Width, menuClose.Height = 16, 23
	menuClose.OnDirectPaint = s.paintMerchantClose
	menuClose.OnClick = func(c *UIControl, x, y int) {
		s.State.ShowShop = false
		s.syncMerchantWindows()
	}
	menu.AddChild(menuClose)

	// --- 出售/修理/寄存槽 (DSellDlg [392], 运行时位置 260,170) ---
	sell := NewUIControl("DSellDlg", KindWindow)
	sell.Floating = false // DFM: 不可拖动
	if prg != nil {
		sell.SetImgIndex(prg, ImgSellBg)
	} else {
		sell.Width, sell.Height = 140, 181
	}
	sell.Left, sell.Top = 260, 170
	sell.Visible = false
	sell.OnDirectPaint = func(c *UIControl, proj [16]float32) { s.paintSellDlg(c, proj) }
	ui.Root.AddChild(sell)
	s.hudSell = sell

	// 根据 #392 的圆槽内侧定位物品及命中区。
	spot := NewUIControl("DSellDlgSpot", KindButton)
	spot.Left, spot.Top = 16, 51
	spot.Width, spot.Height = 82, 82
	spot.OnDirectPaint = func(c *UIControl, proj [16]float32) {
		if s.sellItem == nil || s.resources.Items == nil {
			return
		}
		looks := int(s.sellItem.Looks())
		if looks < 0 || looks >= s.resources.Items.Count {
			return
		}
		img := s.resources.Items.GetImage(looks)
		tex := s.resources.GetTexture(s.resources.Items, looks)
		if img == nil || img.RGBA == nil || tex == 0 {
			return
		}
		// 在槽位中居中 (FState:5235-5241)。
		s.gl.DrawQuad(tex, float32(c.AbsX())+float32(c.Width-img.Width)/2,
			float32(c.AbsY())+float32(c.Height-img.Height)/2,
			float32(img.Width), float32(img.Height), proj)
	}
	spot.OnClick = func(c *UIControl, x, y int) { s.sellSpotClick() }
	spot.OnMouseMove = func(c *UIControl, x, y int) {
		if s.sellItem == nil {
			return
		}
		text, useable := GetMouseItemInfo(s.State, s.sellItem)
		color := [4]float32{1, 1, 1, 1}
		if !useable {
			color = [4]float32{1, 0.3, 0.3, 1}
		}
		s.showItemTooltip(c.AbsX(), c.AbsY()+c.Height, s.sellItem, text, color, false)
	}
	sell.AddChild(spot)

	// OK 和红叉由 #392 底图提供，子控件仅负责命中和按下反馈。
	sellOk := NewUIControl("DSellDlgOk", KindButton)
	sellOk.Left, sellOk.Top = 73, 134
	sellOk.Width, sellOk.Height = 48, 47
	sellOk.OnInRealArea = func(c *UIControl, x, y int) bool {
		dx, dy := x-24, y-23
		return dx*dx+dy*dy <= 24*24
	}
	sellOk.OnDirectPaint = s.paintMerchantClose
	sellOk.OnClick = func(c *UIControl, x, y int) { s.sellOk() }
	sell.AddChild(sellOk)

	sellClose := NewUIControl("DSellDlgClose", KindButton)
	sellClose.Left, sellClose.Top = 113, 0
	sellClose.Width, sellClose.Height = 18, 23
	sellClose.OnDirectPaint = s.paintMerchantClose
	sellClose.OnClick = func(c *UIControl, x, y int) {
		s.State.ShowShop = false
		s.syncMerchantWindows()
	}
	sell.AddChild(sellClose)
}

// paintMerchantClose 为底图自带按钮绘制按下反馈。
func (s *PlayScene) paintMerchantClose(c *UIControl, proj [16]float32) {
	if c.Downed {
		s.gl.DrawQuadColor(float32(c.AbsX()+1), float32(c.AbsY()+1),
			float32(c.Width-2), float32(c.Height-2), 0, 0, 0, 0.35, proj)
	}
}

// syncMerchantWindows 根据状态控制对话框/商店窗口可见性,
// 全部关闭后清除临时状态。
func (s *PlayScene) syncMerchantWindows() {
	if s.hudNpc != nil {
		s.hudNpc.Visible = s.State.ShowNpcDialog
	}
	mode := s.State.ShopMode
	if s.hudMenu != nil {
		s.hudMenu.Visible = s.State.ShowShop && (mode == 0 || mode == 3 || mode == 4)
	}
	if s.hudSell != nil {
		s.hudSell.Visible = s.State.ShowShop && (mode == 1 || mode == 2 || mode == 3)
		s.hudSell.Left, s.hudSell.Top = 260, 170
		if mode == 3 {
			// 仓库同时显示取回列表和寄存槽，避免两个窗口的点击区重叠。
			s.hudSell.Left = s.hudMenu.Left + s.hudMenu.Width + 8
			s.hudSell.Top = s.hudMenu.Top
		}
	}
	// 商店窗口打开的瞬间强制打开背包一次 (ShowShopMenuDlg/
	// ShowShopSellDlg, FState:4758,4773)。纯 NPC 对话不开
	// (ShowMDlg 只挪位, :4707-4708)。
	if s.State.ShowShop && !s.shopWasOpen {
		s.State.ShowBag = true
	}
	if s.shopWasOpen && !s.State.ShowShop {
		s.tooltip.Clear()
	}
	s.shopWasOpen = s.State.ShowShop
	open := s.State.ShowNpcDialog || s.State.ShowShop
	if s.merchantWasOpen && !open {
		s.clearMerchantState()
	}
	s.merchantWasOpen = open
}

// npcDialogPageLayout 按弹窗高度计算每页正文行数，长对话留一行给翻页按钮。
func npcDialogPageLayout(height, lines int) (rows, pages, step int) {
	const bottomPadding, linkHeight = 10, 14
	available := height - npcTextY - bottomPadding
	rows = max(1, available/npcLineH)
	if lines <= rows {
		return rows, 1, npcLineH
	}
	if (lines-1)*(npcLineH-1)+linkHeight <= available {
		return lines, 1, npcLineH - 1
	}
	rows = max(1, rows-1)
	return rows, (lines + rows - 1) / rows, npcLineH
}

// paintNpcDialog 渲染解析后的富文本及可点击链接
// (FState:4806-4880)。
func (s *PlayScene) paintNpcDialog(c *UIControl, proj [16]float32) {
	prg := s.resources.Prguse
	if prg != nil {
		s.ui.BlitImage(prg, ImgNpcDlg, c.AbsX(), c.AbsY(), proj)
	}
	if s.text == nil {
		return
	}
	// 每次绘制重建点击区域 (Delphi 只构建一次; 我们需要
	// 实时区域用于命中检测)。
	s.npcClicks = s.npcClicks[:0]
	ax, ay := c.AbsX(), c.AbsY()
	// NPC 名字：Go 增强——Delphi 保存 MerchantName 但从不绘制
	//（FState:533-534,4703-4704 仅存不画），此处有意补画以提示对话对象。
	if s.State.NpcDialogName != "" {
		// 标题沿用正文左右留白，另留一个像素给描边。
		name := fitTextWidth(s.State.NpcDialogName, c.Width-2*npcTextX-1, s.text.MeasureText)
		s.text.DrawTextOutline(name, float32(ax+npcTextX), float32(ay+10),
			1, 1, 0, 1, 0, 0, 0, 1, proj)
	}
	rows, pages, lineStep := npcDialogPageLayout(c.Height, len(s.npcLines))
	start := s.npcPage * rows
	page := s.npcLines[start:min(start+rows, len(s.npcLines))]
	var nav []npcSegment
	if s.npcPage > 0 {
		nav = append(nav, npcSegment{text: "上一页", pageDelta: -1})
	}
	if s.npcPage+1 < pages {
		if len(nav) > 0 {
			nav = append(nav, npcSegment{text: "    "})
		}
		nav = append(nav, npcSegment{text: "下一页", pageDelta: 1})
	}
	for row := 0; row <= len(page); row++ {
		segs := nav
		y := npcTextY + row*lineStep
		x := npcTextX
		centered := false
		if row < len(page) {
			segs = page[row]
			i := start + row
			centered = i < len(s.npcLineCentered) && s.npcLineCentered[i]
		} else {
			y = npcTextY + rows*lineStep
		}
		if centered {
			totalW := 0
			for _, seg := range segs {
				totalW += s.text.MeasureText(seg.text)
			}
			x = max((c.Width-totalW)/2, npcTextX)
		}
		for _, seg := range segs {
			w := s.text.MeasureText(seg.text)
			if seg.tag != "" || seg.pageDelta != 0 {
				r, g, b := 1.0, 1.0, 0.0
				if seg.tag != "" && s.npcSelectTag == seg.tag {
					r, g, b = 1.0, 0.0, 0.0 // 按下链接, clRed (FState:4864-4865)
				}
				s.text.DrawTextOutline(seg.text, float32(ax+x), float32(ay+y),
					float32(r), float32(g), float32(b), 1, 0, 0, 0, 1, proj)
				// 下划线 (Delphi 中链接带 fsUnderline)。
				s.gl.DrawQuadColor(float32(ax+x), float32(ay+y+13), float32(w), 1,
					float32(r), float32(g), float32(b), 1, proj)
				s.npcClicks = append(s.npcClicks, npcClickPoint{
					x: ax + x, y: ay + y, w: w, h: 14, tag: seg.tag, pageDelta: seg.pageDelta,
				})
			} else {
				s.text.DrawTextOutline(seg.text, float32(ax+x), float32(ay+y),
					1, 1, 1, 1, 0, 0, 0, 1, proj)
			}
			x += w
		}
	}
}

// npcClick 命中检测链接并发送选择 (FState:5116-5135)。
func (s *PlayScene) npcClick(x, y int) {
	// x,y 为父空间坐标 (uicontrol.go:162); 点击区域以绝对坐标登记
	// (paintNpcDialog 用 AbsX/AbsY), 用 ParentSpace 换算到父空间再命中检测,
	// 避免依赖对话框恰好在原点。
	for _, cp := range s.npcClicks {
		cx := s.hudNpc.ParentSpaceX(cp.x)
		cy := s.hudNpc.ParentSpaceY(cp.y)
		if x < cx || x >= cx+cp.w || y < cy || y >= cy+cp.h {
			continue
		}
		// 链接有自己的防连点，后续按下仍需走普通点击路由。
		s.lastPressTick = 0
		if cp.pageDelta != 0 {
			s.npcPage += cp.pageDelta
			s.npcClicks = nil
			return
		}
		// 只过滤当前对话中连续点击同一选项。新对话会清空上次点击的标签。
		now := time.Now()
		if cp.tag == s.npcLastClickTag && now.Sub(s.npcLastClickAt) < 300*time.Millisecond {
			return
		}
		s.npcLastClickAt = now
		s.npcLastClickTag = cp.tag
		gSound.PlaySound(sGlassButtonClick)
		s.npcSelectTag = cp.tag
		s.selectNpcTag(cp.tag)
		return
	}
}

// selectNpcTag 发送链接标签; '@@' 前缀标签先弹出输入框
// (ClMain.pas:3094-3110)。
func (s *PlayScene) selectNpcTag(tag string) {
	if strings.HasPrefix(tag, "@@") {
		ShowInput(s, tag, func(ok bool, text string) {
			if ok {
				s.sendNpcSelect(tag + "\r\n" + text)
			} else {
				s.npcLastClickTag = ""
			}
		})
		return
	}
	s.sendNpcSelect(tag)
}

func (s *PlayScene) sendNpcSelect(tag string) {
	if s.sendMerchantSelect != nil {
		s.sendMerchantSelect(int32(s.State.ShopNpcID), tag)
	}
}

// canTurnShopPage 让箭头状态、点击和滚轮使用同一套页边界。
func (s *PlayScene) canTurnShopPage(direction int) bool {
	if s.State.ShopDetailMode {
		if s.sendGetDetailItem == nil {
			return false
		}
		if direction < 0 {
			return s.State.ShopDetailTop > 0
		}
		return !s.State.ShopDetailLast && len(s.State.ShopGoods) >= menuMaxRows
	}
	if direction < 0 {
		return s.menuTop > 0
	}
	return s.menuTop+menuMaxRows < len(s.State.ShopGoods)
}

// paintShopPageButton 绘制可用、按下及到达页边界时的翻页按钮。
func (s *PlayScene) paintShopPageButton(img, direction int) func(*UIControl, [16]float32) {
	return func(c *UIControl, proj [16]float32) {
		x, y := c.AbsX(), c.AbsY()
		enabled := s.canTurnShopPage(direction)
		if enabled && c.Downed {
			s.gl.DrawQuadColor(float32(x+5), float32(y+5), 27, 21, 0.58, 0.42, 0.18, 0.8, proj)
		}
		s.ui.BlitImage(s.resources.Prguse, img, x+8, y+6, proj)
		if !enabled {
			s.gl.DrawQuadColor(float32(x+5), float32(y+5), 27, 21, 0, 0, 0, 0.55, proj)
		}
	}
}

// turnShopPage 统一处理商店按钮和滚轮，目录移动本地行，明细请求服务端分页。
func (s *PlayScene) turnShopPage(direction int) {
	if !s.canTurnShopPage(direction) {
		return
	}
	s.menuIndex = -1
	s.tooltip.Clear()
	if s.State.ShopDetailMode {
		next := max(0, s.State.ShopDetailTop+direction*menuMaxRows)
		s.sendGetDetailItem(s.State.ShopNpcID, next, s.curDetailItem)
		return
	}
	s.menuTop = max(0, s.menuTop+direction*(menuMaxRows-1))
}

// requestDetailPage 按当前滚动位置重新请求详细商品列表
// （Delphi DMenuPrev/NextClick 明细分支，FState.pas:5059-5074）。
func (s *PlayScene) requestDetailPage() {
	if s.sendGetDetailItem != nil {
		s.sendGetDetailItem(s.State.ShopNpcID, s.State.ShopDetailTop, s.curDetailItem)
	}
}

// paintShopMenu 渲染购买列表 (FState:4887-4944)。
// 主列表与详细列表共用同一绘制：第三列为"耐久"，
// 主列表行 Grade=-1 留空，详细列表行显示 Grade（耐久/1000）。
func (s *PlayScene) paintShopMenu(c *UIControl, proj [16]float32) {
	prg := s.resources.Prguse
	if prg != nil {
		s.ui.BlitImage(prg, ImgShopBg, c.AbsX(), c.AbsY(), proj)
	}
	if s.text == nil {
		return
	}
	ax, ay := c.AbsX(), c.AbsY()
	const itemColX, submenuColX, nameDividerX, priceColX, priceDividerX, gradeColX = 27, 137, 151, 156, 240, 262
	itemX := ax + itemColX
	// 表头 (FState:4913-4917 购买模式 / 4943-4946 寄存模式), 白色。
	if s.State.ShopMode == 3 {
		itemX = ax + 38
		s.text.DrawText("保管物品", float32(ax+27), float32(ay+10), 1, 1, 1, 1, proj)
		s.text.DrawText("持久度", float32(ax+164), float32(ay+10), 1, 1, 1, 1, proj)
	} else {
		s.text.DrawText("物品列表", float32(itemX), float32(ay+10), 1, 1, 1, 1, proj)
		s.text.DrawText("价格", float32(ax+priceColX), float32(ay+10), 1, 1, 1, 1, proj)
		s.text.DrawText("耐久", float32(ax+gradeColX), float32(ay+10), 1, 1, 1, 1, proj)
	}
	goods := s.State.ShopGoods
	rows := min(len(goods)-s.menuTop, menuMaxRows)
	for m := range rows {
		idx := s.menuTop + m
		g := goods[idx]
		y := ay + menuRowY + m*menuRowH
		// 选中行整行 clRed（Delphi Font.Color 在行首设置, :4923-4926）；
		// char(7) 箭头因引擎字体无该字形以 '>' 替代。
		r, gc, b := float32(1), float32(1), float32(1)
		if idx == s.menuIndex {
			r, gc, b = 1, 0, 0
			s.text.DrawText(">", float32(itemX-13), float32(y), r, gc, b, 1, proj)
		}
		// #385 的列分隔线在价格文本起点左侧。
		nameEnd := nameDividerX
		if g.SubMenu >= 1 {
			nameEnd = submenuColX
		}
		name := fitTextWidth(g.Name, ax+nameEnd-itemX-4, s.text.MeasureText)
		nameR, nameG, nameB := r, gc, b
		if idx != s.menuIndex {
			rowItem := g.Item
			if rowItem == nil && s.State.ShopMode == 3 {
				for i := range s.State.StorageItems {
					if s.State.StorageItems[i].MakeIndex == int32(g.Price) {
						rowItem = &s.State.StorageItems[i]
						break
					}
				}
			}
			if rowItem != nil {
				if c, ok := lootBonusNameColor(rowItem.LootBonus); ok {
					nameR, nameG, nameB = c[0], c[1], c[2]
				}
			}
		}
		s.text.DrawText(name, float32(itemX), float32(y), nameR, nameG, nameB, 1, proj)
		if g.SubMenu >= 1 {
			// Delphi #31（▼）@(137,y)（:4929-4930）；字体无该字形以 'v' 替代。
			s.text.DrawText("v", float32(ax+submenuColX), float32(y), r, gc, b, 1, proj)
		}
		if s.State.ShopMode == 3 {
			// 持久度列 (寄存物品的 Dura/DuraMax)。
			dura := ""
			for i := range s.State.StorageItems {
				if s.State.StorageItems[i].MakeIndex == int32(g.Price) {
					it := s.State.StorageItems[i]
					dura = strconv.Itoa(int(it.Dura)) + "/" + strconv.Itoa(int(it.DuraMax))
					break
				}
			}
			s.text.DrawText(dura, float32(ax+170), float32(y), r, gc, b, 1, proj)
		} else {
			price := strconv.Itoa(g.Price)
			// 价格列空间不足时省略单位，保留完整金额。
			if withUnit := price + " 金币"; s.text.MeasureText(withUnit) <= priceDividerX-priceColX-4 {
				price = withUnit
			}
			s.text.DrawText(price, float32(ax+priceColX), float32(y), r, gc, b, 1, proj)
			// 第三列：主列表 Grade=-1 留空；详细列表显示耐久等级
			//（FState:4932-4934）。
			if g.Grade >= 0 {
				s.text.DrawText(strconv.Itoa(g.Grade), float32(ax+265), float32(y), r, gc, b, 1, proj)
			}
		}
	}
}

// fitTextWidth 保留能放进指定宽度的完整字形，超宽时在末尾显示省略号。
func fitTextWidth(value string, width int, measure func(string) int) string {
	if measure(value) <= width {
		return value
	}
	const ellipsis = "…"
	width -= measure(ellipsis)
	if width < 0 {
		return ""
	}
	end := 0
	for offset := range value {
		if measure(value[:offset]) > width {
			break
		}
		end = offset
	}
	return value[:end] + ellipsis
}

// menuRowClick 按菜单本地坐标选择当前页可见的商品行。
func (s *PlayScene) menuRowClick(x, y int) {
	if x < menuListLeft || x >= menuListRight || y < menuRowY || y >= menuRowY+menuMaxRows*menuRowH {
		return
	}
	idx := s.menuTop + (y-menuRowY)/menuRowH
	if idx < len(s.State.ShopGoods) {
		s.tooltip.Clear()
		s.menuIndex = idx
		gSound.PlaySound(sGlassButtonClick)
		s.showShopItemHint(idx)
	}
}

// showShopItemHint 商店行物品属性 Hint（FState:4986-5016）：仓库模式用
// StorageItems（按 MakeIndex 关联），明细模式用下行完整 ClientItem；
// 主列表/制药列表无物品数据（Delphi g_MenuItemList 为空）不显示。
// 提示贴在对应商品行右侧。
func (s *PlayScene) showShopItemHint(idx int) {
	var item *BagItem
	switch {
	case s.State.ShopMode == 3:
		g := s.State.ShopGoods[idx]
		for i := range s.State.StorageItems {
			if s.State.StorageItems[i].MakeIndex == int32(g.Price) {
				item = &s.State.StorageItems[i]
				break
			}
		}
	case s.State.ShopDetailMode:
		item = s.State.ShopGoods[idx].Item
	}
	if item == nil {
		return
	}
	text, _ := GetMouseItemInfo(s.State, item)
	if text == "" {
		return
	}
	row := idx - s.menuTop
	width, _ := s.hudMenu.effectiveSize()
	x := s.hudMenu.AbsX() + width + 4
	y := s.hudMenu.AbsY() + menuRowY + row*menuRowH
	if s.State.ShopMode == 3 && s.hudSell.Visible {
		// 仓库提示避开列表右侧的寄存槽和确认按钮。
		_, height := s.hudSell.effectiveSize()
		y = s.hudSell.AbsY() + height + 4
	}
	s.showItemTooltip(x, y, item, text, [4]float32{1, 1, 0, 1}, false)
}

// buySelected 对选中行执行操作 (FState:5028-5052)：
// 子菜单行请求详细列表；寄存行取回；制药行制药；其余直接购买。
func (s *PlayScene) buySelected() {
	if s.menuIndex < 0 || s.menuIndex >= len(s.State.ShopGoods) {
		s.AddChatMessage("请先选择列表中的物品。")
		return
	}
	g := s.State.ShopGoods[s.menuIndex]
	if s.State.ShopMode == 0 && g.SubMenu > 0 {
		// 浏览装备明细不触发购买冷却。
		s.curDetailItem = g.Name
		s.State.ShopDetailTop = 0
		s.menuTop = 0
		s.menuIndex = -1
		s.requestDetailPage()
		return
	}
	now := time.Now().UnixMilli()
	if now < s.lastBuyTick {
		s.AddChatMessage("正在处理，请稍候。")
		return
	}
	s.lastBuyTick = now + 5000
	switch s.State.ShopMode {
	case 3:
		// 寄存行的 Price 携带 MakeIndex。
		if s.sendTakeBackStorage != nil {
			s.sendTakeBackStorage(int32(g.Price))
		}
	case 4:
		if s.sendMakeDrugItem != nil {
			s.sendMakeDrugItem(s.State.ShopNpcID, g.Name)
		}
	default:
		// 主列表的 Stock 是库存数量，明细列表的 Stock 是实例 ID。
		if s.sendBuyItem != nil {
			s.sendBuyItem(s.State.ShopNpcID, g.Stock, g.Name)
		}
	}
}

// paintSellDlg 渲染出售/修理/寄存槽面板 (FState:5164-5188)。
func (s *PlayScene) paintSellDlg(c *UIControl, proj [16]float32) {
	prg := s.resources.Prguse
	if prg != nil {
		s.ui.BlitImage(prg, ImgSellBg, c.AbsX(), c.AbsY(), proj)
	}
	if s.text == nil {
		return
	}
	label := "价格: "
	switch s.State.ShopMode {
	case 1:
		label = "价格: "
	case 2:
		label = "修理: "
	case 3:
		label = "保管物品: "
	}
	// 底图标题框在红叉左侧，优先保留完整报价数字。
	const titleLeft, titleRight = 7, 109
	title := label + s.sellPriceStr
	if s.text.MeasureText(title) > titleRight-titleLeft {
		title = strings.TrimSuffix(title, " 金币")
	}
	title = fitTextWidth(title, titleRight-titleLeft, s.text.MeasureText)
	s.text.DrawText(title, float32(c.AbsX()+titleLeft), float32(c.AbsY()+5), 1, 1, 1, 1, proj)
}

// sellSpotClick 拿起/放置待出售物品 (FState:5195-5227)。
func (s *PlayScene) sellSpotClick() {
	s.sellPriceStr = ""
	if s.itemMove.Moving {
		mi := s.itemMove.Index
		// 接受背包、物品栏及槽位自身物品的重新放置
		// (FState:5210)。
		if s.itemMove.FromInventory() || mi == moveIdxSellSpot {
			fromBelt := s.itemMove.FromBelt
			if s.sellItem != nil {
				// 槽位已占用: 交换手持 ↔ 槽位; 光标保留原槽位物品
				// (Index = -99, FState:5212-5216)。
				old := *s.sellItem
				held := s.itemMove.Item
				s.sellItem = &held
				s.itemMove.Item = old
				s.itemMove.Index = moveIdxSellSpot
				s.itemMove.FromBelt = -1
			} else {
				it := s.itemMove.Item
				s.sellItem = &it
				s.itemMove.End()
			}
			if fromBelt >= 0 {
				s.saveAssistSettings()
			}
			s.queryPrice = true
			s.queryPriceTick = time.Now().UnixMilli()
		}
		return
	}
	if s.sellItem != nil {
		// 取回槽位物品。
		s.playItemClickSound(s.sellItem)
		s.itemMove.Begin(moveIdxSellSpot, s.sellItem)
		s.sellItem = nil
	}
}

// pumpSellQuery 发送延迟价格查询 (ClMain.pas:3513-3521:
// 物品放入槽位 500ms 后)。
func (s *PlayScene) pumpSellQuery() {
	if !s.queryPrice || s.sellItem == nil {
		return
	}
	if time.Now().UnixMilli()-s.queryPriceTick < 500 {
		return
	}
	s.queryPrice = false
	switch s.State.ShopMode {
	case 1: // 出售
		if s.sendQueryPrice != nil {
			s.sendQueryPrice(s.sellItem.MakeIndex)
		}
	case 2: // 修理
		if s.sendQueryRepair != nil {
			s.sendQueryRepair(s.sellItem.MakeIndex)
		}
	}
}

// sellOk 确认出售/修理/寄存 (FState:5251-5264)。物品从槽位移除;
// sellWait 暂存以便 SMUserSellItemFail 时恢复
// (Delphi g_SellDlgItemSellWait, :5253,5260)。
func (s *PlayScene) sellOk() {
	now := time.Now().UnixMilli()
	if now < s.lastBuyTick || s.sellItem == nil {
		return
	}
	s.lastBuyTick = now + 5000
	mi := s.sellItem.MakeIndex
	s.sellWait = s.sellItem
	s.sellItem = nil
	s.sellPriceStr = ""
	switch s.State.ShopMode {
	case 1:
		if s.sendSellItem != nil {
			s.sendSellItem(mi)
		}
	case 2:
		if s.sendRepairItem != nil {
			s.sendRepairItem(mi)
		}
	case 3:
		if s.sendStorageItem != nil {
			s.sendStorageItem(mi)
		}
	}
}

// sellConfirmed 服务端确认出售或寄存后清除待处理物品;
// 背包全量刷新会将其从背包移除。
func (s *PlayScene) sellConfirmed() {
	s.sellItem = nil
	s.sellWait = nil
	s.sellPriceStr = ""
}

// sellFailed 将待处理物品恢复到出售槽位。
func (s *PlayScene) sellFailed() {
	if s.sellWait != nil {
		s.sellItem = s.sellWait
		s.sellWait = nil
	}
}

// clearMerchantState 窗口关闭时重置临时商店/对话框状态。
func (s *PlayScene) clearMerchantState() {
	// 槽位物品从未离开背包 (客户端本地显示), 关闭时只需
	// 丢弃引用 — Delphi AddItemBag 的效果在此无意义
	// (FState:4795-4801)。
	s.sellItem = nil
	s.sellWait = nil
	s.sellPriceStr = ""
	s.queryPrice = false
	s.menuTop = 0
	s.menuIndex = -1
	s.curDetailItem = ""
	s.State.ShopDetailMode = false
	s.State.ShopDetailTop = 0
	s.npcLines = nil
	s.npcPage = 0
	s.npcClicks = nil
}
