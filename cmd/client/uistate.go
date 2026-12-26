// 本文件负责装备窗口、角色状态页和魔法快捷键的绘制与交互。
package main

import (
	"fmt"
	"math"

	"github.com/guozi9999/marfago/internal/protocol"
	"github.com/guozi9999/marfago/internal/wil"
)

// 装备窗使用 MirClient/FState.pas 的左侧按钮、内框和槽位布局。
const (
	stateInsetX = 38
	stateInsetY = 52
)

// stateSlotDef 定义装备槽的命中矩形。
type stateSlotDef struct {
	slot int // 对应 protocol.U*
	name string
	x, y int
	w, h int
}

var stateSlots = []stateSlotDef{
	{protocol.UNecklace, "Necklace", stateInsetX + 131, stateInsetY + 36, 34, 30},
	{protocol.UHelmet, "Helmet", stateInsetX + 77, stateInsetY + 33, 18, 18},
	{protocol.URightHand, "Torch", stateInsetX + 131, stateInsetY + 75, 34, 30},
	{protocol.UArmRingR, "Bracelet R", stateInsetX + 5, stateInsetY + 125, 34, 30},
	{protocol.UArmRingL, "Bracelet L", stateInsetX + 131, stateInsetY + 125, 34, 30},
	{protocol.URingR, "Ring R", stateInsetX + 5, stateInsetY + 165, 34, 30},
	{protocol.URingL, "Ring L", stateInsetX + 131, stateInsetY + 165, 34, 30},
	{protocol.UWeapon, "Weapon", stateInsetX + 9, stateInsetY + 18, 47, 87},
	{protocol.UDress, "Dress", stateInsetX + 58, stateInsetY + 70, 53, 112},
	// Go 服务端支持的扩展装备置于下框，左右边缘与上下两列装备槽（43..203）齐平。
	{protocol.UBujuk, "Amulet", stateInsetX + 5, 278, 34, 30},
	{protocol.UBelt, "Belt", stateInsetX + 47, 278, 34, 30},
	{protocol.UBoots, "Boots", stateInsetX + 89, 278, 34, 30},
	{protocol.UCharm, "Charm", stateInsetX + 131, 278, 34, 30},
}

func unpackLoHi(v uint32) (int, int) {
	return int(v & 0xFFFF), int(v >> 16)
}

// stateItemFile 根据装备的 Looks 值解析对应的 WIL 文件
// (ClMain.pas:6179-6210): Looks<10000 → StateItem.wil, 否则 St<N>.wil。
func (s *PlayScene) stateItemFile(looks int) (*wil.File, int) {
	if looks < 10000 {
		return s.resources.StateItem, looks
	}
	return s.resources.GetExtraWil(fmt.Sprintf("St%d.wil", looks/10000)), looks % 10000
}

// equippedLooks 解析已装备物品的 StateItem 精灵索引 —
// 即其 Looks 值 (FState:3051 等), 回退为原始数据库索引。
func (s *PlayScene) equippedLooks(item *protocol.UserItem) int {
	if def := s.State.ItemDefs[int(item.WIndex)]; def != nil {
		return int(def.Looks)
	}
	return int(item.WIndex)
}

// buildState 创建可拖动的角色状态窗，默认停靠右上角。
func (s *PlayScene) buildState() {
	ui := s.ui
	prg := s.resources.Prguse

	win := NewUIControl("DStateWin", KindWindow)
	win.Floating = true // DFM 实测 Floating=True: 可拖动 + 点击置顶
	if prg != nil {
		win.SetImgIndex(prg, ImgStateBg)
	} else {
		win.Width, win.Height = 232, 325
	}
	// 参考客户端将外框顶边贴齐屏幕，52px 属于内页偏移。
	win.Left = ScreenWidth - win.Width
	win.Visible = false
	win.OnDirectPaint = func(c *UIControl, proj [16]float32) { s.paintStatePage(c, proj) }
	// 第 3 页魔法行点击区域 (FState:3187-3198):
	// x∈[46,209], y∈[59,244], 行高 37 — 点击某行打开该魔法的
	// 快捷键绑定对话框。
	win.OnClick = func(c *UIControl, x, y int) {
		if s.State.StatePage != 3 {
			return
		}
		// 鼠标回调坐标相对父控件，魔法行使用窗口内坐标。
		x, y = x-c.Left, y-c.Top
		if x >= 46 && x <= 209 && y >= 59 && y < 244 {
			idx := s.magicPage*5 + (y-59)/37
			if idx < len(s.State.Magics) {
				s.openKeySelDlg(idx)
			}
		}
	}
	ui.Root.AddChild(win)
	s.hudState = win

	// 关闭/翻页按钮 (FState:1076-1084)。
	closeBtn := NewUIControl("DCloseState", KindButton)
	closeBtn.Left, closeBtn.Top = 8, 39
	if prg != nil {
		closeBtn.SetImgIndex(prg, ImgCloseSmall)
	}
	closeBtn.Width, closeBtn.Height = 16, 23
	closeBtn.OnClick = func(c *UIControl, x, y int) { s.State.ShowEquip = false }
	win.AddChild(closeBtn)

	prev := NewUIControl("DPrevState", KindButton)
	prev.Left, prev.Top = 7, 128
	prev.Width, prev.Height = 24, 23
	if prg != nil {
		prev.SetImgIndex(prg, ImgStatePageUp)
	}
	prev.OnClick = func(c *UIControl, x, y int) {
		s.State.StatePage = (s.State.StatePage + MaxStatePage - 1) % MaxStatePage
	}
	win.AddChild(prev)

	next := NewUIControl("DNextState", KindButton)
	next.Left, next.Top = 7, 187
	next.Width, next.Height = 24, 23
	if prg != nil {
		next.SetImgIndex(prg, ImgStatePageDown)
	}
	next.OnClick = func(c *UIControl, x, y int) {
		s.State.StatePage = (s.State.StatePage + 1) % MaxStatePage
	}
	win.AddChild(next)
	// 三个按钮的常态已画在窗框上，按下时才叠加按钮图像。
	for _, btn := range []*UIControl{closeBtn, prev, next} {
		btn.OnDirectPaint = func(c *UIControl, proj [16]float32) {
			if c.Downed {
				ui.BlitImage(prg, c.FaceIndex, c.AbsX(), c.AbsY(), proj)
			}
		}
	}

	// 魔法页滚动 (FState:1069-1074; 仅第 3 页可见)。
	pgUp := NewUIControl("DStPageUp", KindButton)
	pgUp.Left, pgUp.Top = 213, 113
	pgUp.Width, pgUp.Height = 12, 21
	if prg != nil {
		pgUp.SetImgIndex(prg, ImgStateMagicUp)
	}
	pgUp.OnClick = func(c *UIControl, x, y int) {
		if s.magicPage > 0 {
			s.magicPage--
		}
	}
	win.AddChild(pgUp)
	s.statePageUp = pgUp

	pgDown := NewUIControl("DStPageDown", KindButton)
	pgDown.Left, pgDown.Top = 213, 143
	pgDown.Width, pgDown.Height = 12, 21
	if prg != nil {
		pgDown.SetImgIndex(prg, ImgStateMagicDown)
	}
	pgDown.OnClick = func(c *UIControl, x, y int) {
		maxPage := (len(s.State.Magics) + 4) / 5
		if maxPage > 0 {
			maxPage--
		}
		if s.magicPage < maxPage {
			s.magicPage++
		}
	}
	win.AddChild(pgDown)
	s.statePageDown = pgDown

	// 武器、衣服和头盔只在纸娃娃上绘制。
	for _, d := range stateSlots {
		def := d
		btn := NewUIControl("DSW", KindButton)
		btn.Left, btn.Top = def.x, def.y
		btn.Width, btn.Height = def.w, def.h
		btn.Tag = def.slot
		switch def.slot {
		case protocol.UWeapon, protocol.UDress, protocol.UHelmet:
		default:
			btn.OnDirectPaint = func(c *UIControl, proj [16]float32) {
				s.paintEquipSlot(def, c.AbsX(), c.AbsY(), proj)
			}
		}
		btn.OnClick = func(c *UIControl, x, y int) { s.equipSlotClick(def.slot) }
		// 鼠标回调使用父空间坐标，加窗口原点即可跟随光标 (FState:3449-3452)。
		btn.OnMouseMove = func(c *UIControl, x, y int) { s.equipSlotHover(def, x+c.Parent.AbsX(), y+c.Parent.AbsY()) }
		win.AddChild(btn)
		s.stateSlotBtns[def.slot] = btn
	}

	// 魔法图标的命中位置与内页素材对齐（MirClient/FState.pas:1106）。
	magTops := [5]int{59, 96, 134, 171, 208}
	for i := range 5 {
		row := i
		btn := NewUIControl("DStMag", KindButton)
		btn.Left, btn.Top = 46, magTops[row]
		btn.Width, btn.Height = 31, 33
		btn.OnDirectPaint = func(c *UIControl, proj [16]float32) {
			idx := s.magicPage*5 + row
			if idx >= len(s.State.Magics) || s.resources.MagIcon == nil {
				return
			}
			iconIdx := int(s.State.Magics[idx].IconIdx)
			if c.Downed {
				iconIdx++
			}
			s.ui.BlitImage(s.resources.MagIcon, iconIdx, c.AbsX(), c.AbsY(), proj)
		}
		btn.OnClick = func(c *UIControl, x, y int) {
			idx := s.magicPage*5 + row
			if idx < len(s.State.Magics) {
				s.openKeySelDlg(idx)
			}
		}
		win.AddChild(btn)
		s.stateMagBtns[i] = btn
	}
	s.syncStateWindow()
}

// syncStateWindow 同步面板及各页子控件的可见状态。
func (s *PlayScene) syncStateWindow() {
	win := s.hudState
	if win == nil {
		return
	}
	// OpenMyStatus/PageChanged (FState:1784-1788, 3219-3239): 开关或
	// 翻页时清 hint; 进入(或重新打开于)第 3 页时 magicPage 归零。
	if s.stateShown != s.State.ShowEquip || s.statePage != s.State.StatePage {
		if s.State.StatePage == 3 {
			s.magicPage = 0
		}
		s.tooltip.Clear()
		s.stateShown = s.State.ShowEquip
		s.statePage = s.State.StatePage
	}
	win.Visible = s.State.ShowEquip
	page := s.State.StatePage
	for _, btn := range s.stateSlotBtns {
		if btn == nil {
			continue
		}
		btn.Visible = page == 0
	}
	for _, btn := range s.stateMagBtns {
		if btn != nil {
			btn.Visible = page == 3
		}
	}
	if s.statePageUp != nil {
		s.statePageUp.Visible = page == 3
	}
	if s.statePageDown != nil {
		s.statePageDown.Visible = page == 3
	}
}

// equipSlotLabel 返回扩展槽的空槽提示文字。
func equipSlotLabel(slot int) string {
	switch slot {
	case protocol.UBujuk:
		return "护符"
	case protocol.UBelt:
		return "腰带"
	case protocol.UBoots:
		return "靴子"
	case protocol.UCharm:
		return "宝石"
	}
	return ""
}

// fitEquipSlotIcon 将装备图标居中放入槽位内框；未超框时保持 1:1 原始像素，超框时等比缩放防溢出。
func fitEquipSlotIcon(slotW, slotH, imgW, imgH, pad int) (dx, dy, dw, dh float32) {
	if imgW <= 0 || imgH <= 0 {
		return 0, 0, 0, 0
	}
	maxW := float64(max(1, slotW-pad*2))
	maxH := float64(max(1, slotH-pad*2))
	scale := 1.0
	if float64(imgW) > maxW {
		scale = min(scale, maxW/float64(imgW))
	}
	if float64(imgH) > maxH {
		scale = min(scale, maxH/float64(imgH))
	}
	w := float32(math.Round(float64(imgW) * scale))
	h := float32(math.Round(float64(imgH) * scale))
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	dx = float32(math.Round(float64(float32(slotW)-w) / 2))
	dy = float32(math.Round(float64(float32(slotH)-h) / 2))
	return dx, dy, w, h
}

// paintExtendedEquipSlotFrame 为原版底图未烘焙的扩展四格（护符/腰带/靴子/宝石）绘制复古金属凹槽框。
func (s *PlayScene) paintExtendedEquipSlotFrame(ax, ay, w, h int, highlight bool, proj [16]float32) {
	x, y := float32(ax), float32(ay)
	fw, fh := float32(w), float32(h)
	// 外层暗边（顶/左）与古铜高光边（底/右），贴合上方烘焙装备槽的凹陷质感。
	topR, topG, topB := float32(0.14), float32(0.11), float32(0.08)
	botR, botG, botB := float32(0.48), float32(0.39), float32(0.25)
	if highlight {
		topR, topG, topB = 0.78, 0.62, 0.28
		botR, botG, botB = 0.90, 0.74, 0.34
	}
	// 底色 + 外框四边（1px）
	s.gl.DrawQuadColor(x, y, fw, fh, 0.04, 0.035, 0.03, 0.96, proj)
	s.gl.DrawQuadColor(x, y, fw, 1, topR, topG, topB, 0.96, proj)
	s.gl.DrawQuadColor(x, y, 1, fh, topR, topG, topB, 0.96, proj)
	s.gl.DrawQuadColor(x, y+fh-1, fw, 1, botR, botG, botB, 0.96, proj)
	s.gl.DrawQuadColor(x+fw-1, y, 1, fh, botR, botG, botB, 0.96, proj)
	// 内层 1px 暗沟 + 槽内深色底（空槽与已装备时一致保留，避免穿戴后槽框消失）
	s.gl.DrawQuadColor(x+2, y+2, fw-4, fh-4, 0.08, 0.072, 0.062, 0.94, proj)
}

// paintEquipSlot 在自身装备窗槽位中绘制底框（扩展四格）与已装备物品图标。
func (s *PlayScene) paintEquipSlot(def stateSlotDef, ax, ay int, proj [16]float32) {
	highlight := false
	if equipSlotLabel(def.slot) != "" && s.itemMove.Moving && s.itemMove.Item.Def != nil {
		highlight = takeOnSlotMatches(s.itemMove.Item.Def.StdMode, def.slot)
	}
	s.paintEquipSlotItem(def, s.State.UseItems[def.slot], ax, ay, highlight, proj)
}

// paintEquipSlotItem 绘制单个装备槽的底框、空槽标签和装备图标，供自身与查看他人共用。
func (s *PlayScene) paintEquipSlotItem(def stateSlotDef, item *protocol.UserItem, ax, ay int, highlight bool, proj [16]float32) {
	label := equipSlotLabel(def.slot)
	isExtended := label != ""
	if isExtended {
		s.paintExtendedEquipSlotFrame(ax, ay, def.w, def.h, highlight, proj)
	}
	if item == nil {
		if isExtended && s.text != nil {
			lw := s.text.RenderWidth(label)
			lh := float32(s.text.LineHeight())
			tx := float32(ax) + float32(math.Round(float64((float32(def.w)-lw)/2)))
			ty := float32(ay) + float32(math.Round(float64((float32(def.h)-lh)/2)))
			s.text.DrawText(label, tx, ty, 0.56, 0.50, 0.40, 1, proj)
		}
		return
	}
	looks := s.equippedLooks(item)
	f, idx := s.stateItemFile(looks)
	var img *wil.Image
	if f != nil {
		img = f.GetImage(idx)
	}
	// 十周年客户端的 StateItem.wil 用 1×1 透明帧占位（如宝玉和神珠）。
	// 扩展槽缺少装备图时，使用同一 Looks 的背包图标。
	if isExtended && (img == nil || img.Width <= 1 || img.Height <= 1) {
		f, idx = s.resources.Items, looks
		if f != nil {
			img = f.GetImage(idx)
		}
	}
	if img == nil {
		return
	}
	tex := s.resources.GetTexture(f, idx)
	if tex == 0 {
		return
	}
	if isExtended {
		dx, dy, dw, dh := fitEquipSlotIcon(def.w, def.h, img.Width, img.Height, 2)
		s.gl.DrawQuad(tex, float32(ax)+dx, float32(ay)+dy, dw, dh, proj)
		return
	}
	s.gl.DrawQuad(tex, float32(ax+(def.w-img.Width)/2), float32(ay+(def.h-img.Height)/2),
		float32(img.Width), float32(img.Height), proj)
}

// paintStatePage 在 DStateWin.OnDirectPaint 内渲染页面主体。
func (s *PlayScene) paintStatePage(c *UIControl, proj [16]float32) {
	st := s.State
	prg := s.resources.Prguse
	ax, ay := c.AbsX(), c.AbsY()

	// 面板背景。
	if prg != nil {
		s.ui.BlitImage(prg, ImgStateBg, ax, ay, proj)
	}

	switch st.StatePage {
	case 0:
		s.paintPaperDoll(ax, ay, proj)
	case 1:
		s.paintStateStats(ax, ay, proj)
	case 2:
		if prg != nil {
			s.ui.BlitImage(prg, ImgStatePage2Bg, ax+stateInsetX, ay+stateInsetY, proj)
		}
		s.paintStateDetails(ax, ay, proj)
	case 3:
		if prg != nil {
			s.ui.BlitImage(prg, ImgStatePage3Bg, ax+stateInsetX, ay+stateInsetY, proj)
		}
		s.paintMagicList(ax, ay, proj)
	}

	// 名字四页均绘, 颜色取名字调色板 (FState:3026-3030)。
	if s.text != nil && st.MySelf != nil {
		name := st.MySelf.UserName
		lw := s.text.MeasureText(name)
		r, g, b := nameColorRGB(st.MySelf.NameColor)
		s.text.DrawText(name, float32(ax+122-lw/2), float32(ay+22), r, g, b, 1, proj)
	}
}

// paintPaperDoll 渲染身体/头发/衣服/武器/头盔图层 (FState:2804-2853)。
func (s *PlayScene) paintPaperDoll(ax, ay int, proj [16]float32) {
	st := s.State
	prg := s.resources.Prguse
	if prg == nil {
		return
	}

	// 身体 (376 男 / 377 女)。
	body := ImgBodyMale
	if st.Sex == 1 {
		body = ImgBodyFemale
	}
	s.ui.BlitImage(prg, body, ax+stateInsetX, ay+stateInsetY, proj)

	// 叠加图层共享原点 (Left+31, Top+96), 各图使用自身的
	// px/py 偏移 (Delphi GetCachedImage ax/ay = 本项目的 HotX/HotY)。
	ox, oy := ax+31, ay+96
	hair := ImgHairMale + st.Hair/2
	if st.Sex == 1 {
		hair = ImgHairFemale + st.Hair/2
	}
	if img := prg.GetImage(hair); img != nil && img.RGBA != nil {
		if t := s.resources.GetTexture(prg, hair); t != 0 {
			s.gl.DrawQuad(t, float32(ox+int(img.HotX)), float32(oy+int(img.HotY)),
				float32(img.Width), float32(img.Height), proj)
		}
	}
	for _, slot := range []int{protocol.UDress, protocol.UWeapon, protocol.UHelmet} {
		item := st.UseItems[slot]
		if item == nil {
			continue
		}
		f, idx := s.stateItemFile(s.equippedLooks(item))
		if f == nil {
			continue
		}
		if img := f.GetImage(idx); img != nil && img.RGBA != nil {
			if t := s.resources.GetTexture(f, idx); t != 0 {
				s.gl.DrawQuad(t, float32(ox+int(img.HotX)), float32(oy+int(img.HotY)),
					float32(img.Width), float32(img.Height), proj)
			}
		}
	}

	// 行会仅页 0 (FState:3031-3035); 名字全页绘制, 见 paintStatePage。
	if s.text != nil && st.GuildName != "" {
		name := st.GuildName + " " + st.GuildRank
		s.text.DrawText(name, float32(ax+124-s.text.MeasureText(name)/2), float32(ay+55), 0.75, 0.75, 0.75, 1, proj)
	}
}

// paintStateStats 渲染第 1 页 (FState:2855-2870): 仅绘制数值 —
// 标签已烘焙在 [370] 底图中。数值行与底图黑条对齐：条顶 y=97，行距 20。
func (s *PlayScene) paintStateStats(ax, ay int, proj [16]float32) {
	if s.text == nil {
		return
	}
	st := s.State
	row := func(k int, v uint32) {
		lo, hi := unpackLoHi(v)
		s.paintStatValue(fmt.Sprintf("%d-%d", lo, hi), ax, ay+97+k*20, proj)
	}
	row(0, st.AC)
	row(1, st.MAC)
	row(2, st.DC)
	row(3, st.MC)
	row(4, st.SC)
	s.paintHpMpRow(ax, ay, proj)
}

// paintStatValue 在黑条内水平居中绘制数值（#370 黑条 x 107..178）。
func (s *PlayScene) paintStatValue(text string, ax, y int, proj [16]float32) {
	cx := float32(ax + 143)
	s.text.DrawText(text, cx-float32(s.text.MeasureText(text))/2, float32(y), 1, 1, 1, 1, proj)
}

// paintHpMpRow 在 HP/MP 两条黑条内绘制当前/上限值（#370 y=197/217）。
func (s *PlayScene) paintHpMpRow(ax, ay int, proj [16]float32) {
	if s.text == nil {
		return
	}
	st := s.State
	s.paintStatValue(fmt.Sprintf("%d/%d", st.HP, st.MaxHP), ax, ay+197, proj)
	if st.showsHUDMP() {
		s.paintStatValue(fmt.Sprintf("%d/%d", st.MP, st.MaxMP), ax, ay+217, proj)
	}
}

// paintStateDetails 渲染第 2 页 (FState:2871-2930)。
func (s *PlayScene) paintStateDetails(ax, ay int, proj [16]float32) {
	if s.text == nil {
		return
	}
	st := s.State
	bbx, bby := float32(ax+60), float32(ay+70)
	mmx := bbx + 85
	silver := [3]float32{0.75, 0.75, 0.75}
	// 标签保持银色; 仅数值列在溢出时变红
	// (FState:2884-2930)。
	line := func(k int, label, value string, warn bool) {
		s.text.DrawText(label, bbx, bby+float32(k*14), silver[0], silver[1], silver[2], 1, proj)
		r, g, b := silver[0], silver[1], silver[2]
		if warn {
			r, g, b = 1, 0.3, 0.3
		}
		s.text.DrawText(value, mmx, bby+float32(k*14), r, g, b, 1, proj)
	}
	expPct := 0.0
	if st.MaxExp > 0 {
		expPct = 100 * float64(st.Exp) / float64(st.MaxExp)
	}
	line(0, "经验值", fmt.Sprintf("%.2f%%", expPct), false)
	line(1, "负重能力", fmt.Sprintf("%d/%d", st.Weight, st.MaxWeight), st.Weight > st.MaxWeight)
	line(2, "装备重量", fmt.Sprintf("%d/%d", st.WearWeight, st.MaxWearWeight), st.WearWeight > st.MaxWearWeight)
	line(3, "手上重量", fmt.Sprintf("%d/%d", st.HandWeight, st.MaxHandWeight), st.HandWeight > st.MaxHandWeight)
	line(4, "准确度", fmt.Sprintf("%d", st.Hit), false)
	line(5, "敏捷度", fmt.Sprintf("%d", st.Speed), false)
	// 抗性/恢复（Delphi FState:2910-2917：值 ×10 显示为百分比）。
	line(6, "魔法防御", fmt.Sprintf("+%d%%", st.AntiMagic*10), false)
	line(7, "中毒防御", fmt.Sprintf("+%d%%", st.AntiPoison*10), false)
	line(8, "中毒恢复", fmt.Sprintf("+%d%%", st.PoisonRecover*10), false)
	line(9, "体力恢复", fmt.Sprintf("+%d%%", st.HealthRecover*10), false)
	line(10, "魔法恢复", fmt.Sprintf("+%d%%", st.SpellRecover*10), false)
}

// paintMagicList 渲染第 3 页文字/图标 (FState:2931-2998); 图标
// 按钮本身是 DStMag1..5 控件。
func (s *PlayScene) paintMagicList(ax, ay int, proj [16]float32) {
	if s.text == nil || s.resources.Prguse == nil {
		return
	}
	bbx, bby := ax, ay
	for m := range 5 {
		idx := s.magicPage*5 + m
		if idx >= len(s.State.Magics) {
			break
		}
		mag := s.State.Magics[idx]
		y := bby + 62 + m*37
		s.text.DrawText(mag.Name, float32(bbx+85), float32(y), 0.75, 0.75, 0.75, 1, proj)
		// "lv" 标记 + 等级。
		s.ui.BlitImage(s.resources.Prguse, ImgMagicLv, bbx+85, y+15, proj)
		s.text.DrawText(fmt.Sprintf("%d", mag.Level), float32(bbx+103), float32(y+15), 0.75, 0.75, 0.75, 1, proj)
		// "exp" 标记 + 修炼值。
		s.ui.BlitImage(s.resources.Prguse, ImgMagicExp, bbx+111, y+15, proj)
		train := fmt.Sprintf("%d/%d", mag.CurTrain, mag.MaxTrain)
		if mag.Level >= 3 {
			train = "-"
		}
		s.text.DrawText(train, float32(bbx+129), float32(y+15), 0.75, 0.75, 0.75, 1, proj)
		// 快捷键数字图片 ('1'..'8' → 248..255)。
		if mag.Key >= '1' && mag.Key <= '8' {
			s.ui.BlitImage(s.resources.Prguse, ImgKeyDigit1+int(mag.Key-'1'), bbx+183, y-1, proj)
		}
	}
}

// equipSlotClick: 将手持物品放入槽位, 或拿起已装备物品
// (FState:3257-3402)。
func (s *PlayScene) equipSlotClick(slot int) {
	st := s.State
	if s.itemMove.Moving {
		equipped := false
		if s.itemMove.FromInventory() && s.itemMove.Item.Def != nil {
			def := s.itemMove.Item.Def
			if takeOnSlotMatches(def.StdMode, slot) && dressSexOK(def.StdMode, st.Sex) && s.sendTakeOn != nil {
				fromBelt := s.itemMove.FromBelt
				s.sendTakeOn(s.itemMove.Item.MakeIndex, slot)
				// 乐观更新: 等待服务端同步确认。
				if s.itemMove.Index >= 0 && s.itemMove.Index < len(st.BagItems) {
					st.BagItems[s.itemMove.Index] = nil
				}
				it := s.itemMove.Item
				st.UseItems[slot] = &protocol.UserItem{
					MakeIndex: it.MakeIndex,
					WIndex:    it.Idx,
					Dura:      it.Dura,
					DuraMax:   it.DuraMax,
					LootBonus: it.LootBonus,
				}
				s.itemMove.End()
				if fromBelt >= 0 {
					s.saveAssistSettings()
				}
				equipped = true
			}
		}
		// 手持装备点击其他装备格 → 还原原槽（Delphi FState:3355-3362）。
		if !equipped && s.itemMove.Index >= -13 && s.itemMove.Index < 0 {
			orig := moveEquipSlot(s.itemMove.Index)
			if orig >= 0 && orig < 13 && st.UseItems[orig] == nil {
				it := s.itemMove.Item
				st.UseItems[orig] = &protocol.UserItem{
					MakeIndex: it.MakeIndex,
					WIndex:    it.Idx,
					Dura:      it.Dura,
					DuraMax:   it.DuraMax,
					LootBonus: it.LootBonus,
				}
			}
			s.itemMove.End()
		}
		return
	}
	// 未持物: 拿起已装备物品。
	item := st.UseItems[slot]
	if item == nil {
		return
	}
	bag := st.bagItemFromInstance(item)
	bi := &bag
	s.playItemClickSound(bi)
	st.UseItems[slot] = nil
	s.itemMove.Begin(-(slot + 1), bi)
}

// equipSlotHover 显示已装备物品的悬浮提示 (FState:3404-3467)。
func (s *PlayScene) equipSlotHover(def stateSlotDef, ax, ay int) {
	item := s.State.UseItems[def.slot]
	if item == nil {
		s.tooltip.Clear()
		return
	}
	bag := s.State.bagItemFromInstance(item)
	text, _ := GetMouseItemInfo(s.State, &bag)
	color := [4]float32{1, 1, 1, 1}
	if item.DuraMax > 0 && item.Dura == 0 {
		color = [4]float32{1, 0.3, 0.3, 1}
	}
	s.showItemTooltip(ax, ay, &bag, text, color, false)
}

// openKeySelDlg 显示魔法快捷键绑定对话框 (DKeySelDlg,
// FState:5277-5398)。
func (s *PlayScene) openKeySelDlg(magIdx int) {
	if magIdx >= len(s.State.Magics) {
		return
	}
	mag := s.State.Magics[magIdx]
	prg := s.resources.Prguse

	win := NewUIControl("DKeySelDlg", KindWindow)
	// Esc 取消预选，保留打开弹窗时的技能绑定。
	win.OnKeyDown = func(c *UIControl, key int) {
		if key == keyEscape {
			s.ui.CloseModal(c)
		}
	}
	if prg != nil {
		win.SetImgIndex(prg, ImgKeyDlg)
	} else {
		win.Width, win.Height = 376, 179
	}
	win.Left = (ScreenWidth - win.Width) / 2
	win.Top = (ScreenHeight - win.Height) / 2
	win.OnDirectPaint = func(c *UIControl, proj [16]float32) {
		if prg != nil {
			s.ui.BlitImage(prg, ImgKeyDlg, c.AbsX(), c.AbsY(), proj)
		}
		if s.resources.MagIcon != nil {
			s.ui.BlitImage(s.resources.MagIcon, int(mag.IconIdx), c.AbsX()+51, c.AbsY()+31, proj)
		}
		if s.text != nil {
			s.text.DrawText(mag.Name+" hotkey", float32(c.AbsX()+95), float32(c.AbsY()+38), 0.75, 0.75, 0.75, 1, proj)
		}
	}

	// 预选按键: F1..F8/无 仅更新选中状态 (带高亮); 绑定在点击确定
	// 关闭对话框时生效 (FState:5277-5398 — DKsF1Click 预选,
	// DKsOkClick 仅隐藏, 由调用方应用绑定)。
	selKey := mag.Key

	// 命中框对齐十周年 Prguse[229] 底图上已有的 F1..F8 按钮。
	xs := []int{33, 65, 97, 129, 170, 202, 234, 266}
	for i, x := range xs {
		key := byte('1' + i)
		img := ImgKeyF1 + i*2
		btn := NewUIControl("DKsF", KindButton)
		btn.EnableFocus = false
		btn.Left, btn.Top = x, 82
		btn.Width, btn.Height = 32, 30
		if prg != nil {
			btn.SetImgIndex(prg, img)
		}
		btn.OnDirectPaint = func(c *UIControl, proj [16]float32) {
			if selKey == key || c.Downed {
				s.ui.BlitImage(prg, img+1, c.AbsX(), c.AbsY(), proj)
			}
		}
		btn.OnClick = func(c *UIControl, x, y int) { selKey = key }
		win.AddChild(btn)
	}

	// 十周年资源缺少完整的 Ctrl+F 图素，用两行独立按钮留出标签间距。
	for i := range xs {
		key := byte('E' + i)
		label := fmt.Sprintf("Ctrl+F%d", i+1)
		btn := NewUIControl("DKsConF", KindButton)
		btn.EnableFocus = false
		btn.Left, btn.Top = 20+(i%4)*49, 114+(i/4)*17
		btn.Width, btn.Height = 48, 15
		btn.OnDirectPaint = func(c *UIControl, proj [16]float32) {
			x, y := float32(c.AbsX()), float32(c.AbsY())
			r, g, b := float32(0.20), float32(0.17), float32(0.13)
			if selKey == key || c.Downed {
				r, g, b = 0.33, 0.39, 0.14
			}
			s.gl.DrawQuadColor(x, y, float32(c.Width), float32(c.Height), r, g, b, 1, proj)
			if s.text != nil {
				labelX := x + float32(c.Width-s.text.MeasureText(label))/2
				labelY := y + float32(c.Height-s.text.LineHeight())/2
				s.text.DrawText(label, labelX, labelY, 0.9, 0.84, 0.72, 1, proj)
			}
		}
		btn.OnClick = func(c *UIControl, x, y int) { selKey = key }
		win.AddChild(btn)
	}

	ok := NewUIControl("DKsOk", KindButton)
	ok.EnableFocus = false
	ok.Left, ok.Top = 220, 129
	ok.Width, ok.Height = 80, 34
	if prg != nil {
		ok.SetImgIndex(prg, ImgKeyOk)
	}
	ok.OnDirectPaint = func(c *UIControl, proj [16]float32) {
		idx := ImgKeyOk
		if c.Downed {
			idx++
		}
		s.ui.BlitImage(prg, idx, c.AbsX(), c.AbsY(), proj)
	}
	ok.OnClick = func(c *UIControl, x, y int) {
		s.applyMagicKey(magIdx, selKey)
		s.ui.CloseModal(win)
	}
	win.AddChild(ok)

	none := NewUIControl("DKsNone", KindButton)
	none.EnableFocus = false
	none.Left, none.Top = 298, 82
	none.Width, none.Height = 40, 30
	if prg != nil {
		none.SetImgIndex(prg, ImgKeyNone)
	}
	none.OnDirectPaint = func(c *UIControl, proj [16]float32) {
		if selKey == 0 || c.Downed {
			s.ui.BlitImage(prg, ImgKeyNone, c.AbsX(), c.AbsY(), proj)
		}
	}
	none.OnClick = func(c *UIControl, x, y int) { selKey = 0 }
	win.AddChild(none)

	s.ui.ShowModal(win)
}

// applyMagicKey 本地重绑并通知服务端: 先解绑占用该键的其他魔法
// (ClMain.pas:3520-3532), 再发送新绑定。
func (s *PlayScene) applyMagicKey(magIdx int, key byte) {
	if magIdx >= len(s.State.Magics) {
		return
	}
	if key != 0 {
		for i := range s.State.Magics {
			if i != magIdx && s.State.Magics[i].Key == key {
				s.State.Magics[i].Key = 0
				if s.sendMagicKey != nil {
					s.sendMagicKey(int(s.State.Magics[i].MagID), 0)
				}
			}
		}
	}
	s.State.Magics[magIdx].Key = key
	if s.sendMagicKey != nil {
		s.sendMagicKey(int(s.State.Magics[magIdx].MagID), int(key))
	}
}
