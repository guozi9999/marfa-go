// 本文件负责游戏底栏、属性仪表、腰带与聊天区域的绘制和交互。
package main

import (
	"fmt"
	"math"
	"time"

	"github.com/guozi9999/marfago/internal/log"
)

// 底部 HUD — 移植自 DBottom + DBottomDirectPaint (FState.pas:1179-1189,
// 3560-3708): 两段混合底板、HP/MP 球、经验/负重条、昼夜图标、聊天板;
// 另有 4 个状态按钮 (:1194-1205, :3733-3821)、9 个功能按钮
// (DlgConf MShare:474-494, 处理函数 :5409-5603, 提示 :6739-6770)
// 以及腰带 (:1245-1273, :3836-3920).
const (
	chatBoardTop = ScreenHeight - 130 // FState:3694
	chatLineH    = 12                 // FState:3703
)

func (s *PlayScene) buildHUD() {
	ui := s.ui
	prg := s.resources.Prguse
	barWil := bottomBarWil
	if barWil == nil {
		barWil = prg
	}

	bottom := NewUIControl("DBottom", KindWindow)
	bottom.Left = uiLeft()
	bottom.Width, bottom.Height = uiWidth(), bottomBarH
	if barWil != nil {
		bottom.SetImgIndex(barWil, bottomBarImg)
		if img := barWil.GetImage(bottomBarImg); img != nil {
			log.Logf(log.LevelInfo, "UI", "DBottom: %s[%d] %dx%d RGBA=%v", barWil.Title, bottomBarImg, img.Width, img.Height, img.RGBA != nil)
		} else {
			log.Logf(log.LevelWarn, "UI", "DBottom: %s[%d] returned nil", barWil.Title, bottomBarImg)
		}
	} else {
		log.Logf(log.LevelWarn, "UI", "DBottom: bar image source is nil")
	}
	bottom.Top = ScreenHeight - bottom.Height
	log.Logf(log.LevelInfo, "UI", "DBottom: W=%d H=%d Top=%d", bottom.Width, bottom.Height, bottom.Top)
	bottom.OnDirectPaint = func(c *UIControl, proj [16]float32) { s.paintBottomBar(c.Top, proj) }
	bottom.OnMouseDown = func(c *UIControl, button, x, y int) { s.bottomMouseDown(x, y) }
	ui.Root.AddChild(bottom)
	s.hudBottom = bottom

	// 4 个状态按钮 (DlgConf 坐标, 相对 DBottom). Delphi 只在按下时
	// 绘制它们 — 常态由底板美术呈现 (DMyStateDirectPaint :3733-3747).
	stateDefs := []struct {
		name      string
		img, page int
		bag       bool
		hint      string
	}{
		{"DMyState", ImgBtnState, 0, false, "装备(F10,C)"},
		{"DMyBag", ImgBtnBag, -1, true, "物品(F9,B)"},
		{"DMyMagic", ImgBtnMagic, 3, false, "魔法(F11,E)"},
		{"DOption", ImgBtnOption, -2, false, "声音"},
	}
	for i, d := range stateDefs {
		btn := NewUIControl(d.name, KindButton)
		// 常态圆钮烘焙在底栏，按下贴图只覆盖中心图标。
		const radius = 21
		centerX, centerY := stateDrawX[i]+12, stateDrawY[i]+11
		btn.Left, btn.Top = centerX-radius, centerY-radius
		btn.Width, btn.Height = 2*radius+1, 2*radius+1
		btn.ClickSound = sGlassButtonClick
		btn.OnInRealArea = func(c *UIControl, x, y int) bool {
			dx, dy := x-radius, y-radius
			return dx*dx+dy*dy <= radius*radius
		}
		btn.OnDirectPaint = func(c *UIControl, proj [16]float32) {
			if c.Downed {
				ui.BlitImage(prg, d.img, c.AbsX()+radius-12, c.AbsY()+radius-11, proj)
			}
		}
		page, bag := d.page, d.bag
		btn.OnClick = func(c *UIControl, x, y int) {
			switch {
			case bag:
				// OpenItemBag = toggle (FState:1797-1802)
				s.State.ShowBag = !s.State.ShowBag
			case page == -2:
				if gSound != nil {
					if gSound.ToggleSFX() {
						s.AddChatMessage("[音乐打开]")
					} else {
						s.AddChatMessage("[音乐关闭]")
					}
				}
			default:
				// OpenMyStatus = toggle (FState:1784-1788),
				// DMyStateClick 按 Sender 分派 (FState:3799-3811)
				s.State.StatePage = page
				s.State.ShowEquip = !s.State.ShowEquip
			}
		}
		hint := d.hint
		btn.OnMouseMove = func(c *UIControl, x, y int) { s.buttonHint(hint) }
		bottom.AddChild(btn)
	}

	// 沿底栏排列的功能按钮 (DlgConf, Top=104).
	botDefs := []struct {
		name    string
		img     int
		x       int
		hint    string
		onClick func()
	}{
		{"DBotMiniMap", ImgBotMinimap, 219, "小地图(M)", func() { s.toggleMinimap() }},
		{"DBotTrade", ImgBotTrade, 249, "交易(W)", func() { s.tryDeal() }},
		{"DBotGuild", ImgBotGuild, 279, "行会(G)", func() { s.toggleGuild() }},
		{"DBotGroup", ImgBotGroup, 309, "组队(S)", func() { s.State.ShowGroupDlg = !s.State.ShowGroupDlg }},
		{"DBotPlusAbil", ImgBotPlusAbil, 339, "技能点(N)", func() { s.State.ShowPlusAbil = true }}, // OpenAdjustAbility 只开不 toggle (FState:5600-5603)
		{"DBotFriend", ImgBotFriend, 377, "好友(V)", func() { s.toggleFriend() }},
		// 登出/退出走与 Alt+X/Q 相同的确认流程
		// (DBotLogoutClick/DBotExitClick → AppLogOut/AppExit,
		// FState:5568-5598 → ClMain:1167-1195)。
		{"DBotLogout", ImgBotLogout, botLogoutX, "选择人物\\Alt-X", func() { s.tryLogout() }},
		{"DBotExit", ImgBotExit, botExitX, "退出游戏\\Alt-Q", func() { s.tryExit() }},
	}
	for _, d := range botDefs {
		btn := NewUIControl(d.name, KindButton)
		btn.Left, btn.Top = d.x, 104
		btn.Width, btn.Height = 28, 13
		if d.name == "DBotPlusAbil" {
			btn.Width = 36
		}
		if prg != nil {
			if image := prg.GetImage(d.img); image != nil && image.Width > 1 && image.Height > 1 {
				btn.SetImgIndex(prg, d.img)
			}
		}
		img := d.img
		isPlus := d.name == "DBotPlusAbil"
		btn.OnDirectPaint = func(c *UIControl, proj [16]float32) {
			if img == ImgBotFriend && c.WLib == nil {
				// 十周年资源的好友图是透明占位，直接绘制可见按钮。
				x, y := float32(c.AbsX()), float32(c.AbsY())
				shade := float32(0.22)
				if c.Downed {
					shade = 0.14
				}
				s.gl.DrawQuadColor(x, y, float32(c.Width), float32(c.Height), shade, shade, shade, 1, proj)
				if s.text != nil {
					const label = "好友"
					s.text.DrawText(label, x+float32(c.Width-s.text.MeasureText(label))/2, y, 1, 0.9, 0.65, 1, proj)
				}
				return
			}
			idx := img
			switch {
			case c.Downed:
				idx = img + 1 // 抬起/按下成对图素的约定
			case isPlus && s.State.ShowPlusAbil:
				idx = img + 2 // 面板打开时常亮 (FState:3779)
			case isPlus && time.Now().UnixMilli()/500%2 == 1:
				idx = img + 2 // 有技能点时闪烁 (FState:3770-3795)
			}
			ui.BlitImage(prg, idx, c.AbsX(), c.AbsY(), proj)
		}
		cb := d.onClick
		btn.OnClick = func(c *UIControl, x, y int) { cb() }
		hint := d.hint
		btn.OnMouseMove = func(c *UIControl, x, y int) { s.buttonHint(hint) }
		bottom.AddChild(btn)
		if isPlus {
			btn.Visible = false // 仅有技能点时显示 (ClMain:3523-3527)
			s.hudPlusAbil = btn
		}
	}

	// HP/MP 悬停按钮: 隐形命中区域, 显示当前/上限提示
	// (DButtonHP/DButtonMP, FState:1727-1735, 6761-6762).
	hpBtn := NewUIControl("DButtonHP", KindButton)
	hpBtn.Left, hpBtn.Top = 40, 91
	hpBtn.Width, hpBtn.Height = 45, 90
	hpBtn.OnMouseMove = func(c *UIControl, x, y int) {
		s.buttonHint(fmt.Sprintf("生命值(%d/%d)", s.State.HP, s.State.MaxHP))
	}
	bottom.AddChild(hpBtn)
	mpBtn := NewUIControl("DButtonMP", KindButton)
	mpBtn.Left, mpBtn.Top = 87, 91
	mpBtn.Width, mpBtn.Height = 45, 90
	mpBtn.OnMouseMove = func(c *UIControl, x, y int) {
		if !s.State.showsHUDMP() {
			hpBtn.OnMouseMove(c, x, y)
			return
		}
		s.buttonHint(fmt.Sprintf("魔法值(%d/%d)", s.State.MP, s.State.MaxMP))
	}
	bottom.AddChild(mpBtn)

	// 经验条悬停提示保留完整的当前值和升级所需值。
	expHint := NewUIControl("DExpHint", KindControl)
	expHint.Left, expHint.Top = expHintX, 178
	expHint.Width, expHint.Height = 74, 14
	expHint.OnMouseMove = func(c *UIControl, x, y int) {
		s.buttonHint(fmt.Sprintf("经验值(%d/%d)", s.State.Exp, s.State.MaxExp))
	}
	bottom.AddChild(expHint)

	// 腰带: 6 个隐形命中格, 物品图标居中 (FState:1245-1273,
	// 3836-3920).
	for i := range 6 {
		slot := i
		btn := NewUIControl("DBelt", KindButton)
		btn.Left, btn.Top = beltLefts[slot], beltTop
		btn.Width, btn.Height = beltSlotW, beltSlotH
		btn.OnDirectPaint = func(c *UIControl, proj [16]float32) {
			s.paintBeltSlot(slot, c.AbsX(), c.AbsY(), proj)
		}
		btn.OnClick = func(c *UIControl, x, y int) { s.beltClick(slot) }
		btn.OnDblClick = func(c *UIControl, x, y int) { s.beltDblClick(slot) }
		btn.OnMouseMove = func(c *UIControl, x, y int) { s.beltHint(slot, c.AbsX(), c.AbsY()) }
		bottom.AddChild(btn)
	}
}

// buttonHint 在光标处显示黄色悬停提示 (DBotMouseMove,
// FState:6739-6770; 其中 Local/Surface 换算结果即光标坐标).
func (s *PlayScene) buttonHint(text string) {
	s.tooltip.Show(int(s.mouseX), int(s.mouseY), text, [4]float32{1, 1, 0, 1}, false)
}

// showsHUDMP 判断底栏是否把魔法值与生命值分开显示（FState.pas:3606-3638）。
func (st *GameState) showsHUDMP() bool {
	return st.MaxMP > 0 && (st.Job != 0 || st.Level >= 28)
}

// paintBottomBar 绘制底板及 DBottomDirectPaint 内的全部内容
// (FState.pas:3560-3708). barY 是底板控件的绝对顶边.
func (s *PlayScene) paintBottomBar(barY int, proj [16]float32) {
	st := s.State
	showMP := st.showsHUDMP()
	prg := s.resources.Prguse
	barWil := bottomBarWil
	if barWil == nil {
		barWil = prg
	}
	bx, by := float32(uiLeft()), float32(barY)
	// 底栏素材以外的两侧补底色，避免把不可操作的区域显示成地图（1024 底栏铺满时无需补底）。
	if uiLeft() > 0 {
		for _, x := range []float32{0, float32(uiLeft() + uiWidth())} {
			s.gl.DrawQuadColor(x, MapSurfaceH, float32(uiLeft()), HUDHeight, 0.08, 0.08, 0.12, 1, proj)
		}
	}

	if s.hudPlusAbil != nil {
		s.hudPlusAbil.Visible = st.BonusPoint > 0
	}

	// 底板: 上 120px 做颜色键混合 (WIL 解码器已将黑色烘焙为 alpha=0,
	// 因此 alpha 1.0 即可精确复现 DDBLTFAST_SRCCOLORKEY,
	// FState:3577-3586), 下半部分不透明 (:3587-3593).
	barH := float32(ScreenHeight - barY)
	if barWil != nil {
		img := barWil.GetImage(bottomBarImg)
		tex := img != nil && img.RGBA != nil
		if debugRenderFrame <= 2 {
			log.Logf(log.LevelInfo, "UI", "paintBottomBar: barY=%d barH=%.0f img=%v rgba=%v tex=%v", barY, barH, img != nil, img != nil && img.RGBA != nil, tex)
		}
		if tex {
			t := s.resources.GetTexture(barWil, bottomBarImg)
			w, h := float32(img.Width), float32(img.Height)
			blendH := float32(120)
			if blendH > h {
				blendH = h
			}
			s.gl.DrawQuadSub(t, w, h, 0, 0, w, blendH, bx, by, w, blendH, 1, 1, 1, 1, proj)
			if h > blendH {
				// 下半不透明：Delphi 普通 Blit（FState:3587-3593）。WIL 解码器
				// 把黑色烘焙为 alpha=0 且着色器丢弃 t.a<0.01（shader.go:34），
				// 直接画会露出清屏色——先垫黑底再正常混合复现原版不透明效果。
				s.gl.DrawQuadColor(bx, by+blendH, w, h-blendH, 0, 0, 0, 1, proj)
				s.gl.DrawQuadSub(t, w, h, 0, blendH, w, h-blendH, bx, by+blendH, w, h-blendH, 1, 1, 1, 1, proj)
			}
		} else {
			s.gl.DrawQuadColor(bx, by, float32(uiWidth()), barH, 0.08, 0.08, 0.12, 0.95, proj)
		}
	} else {
		s.gl.DrawQuadColor(bx, by, float32(uiWidth()), barH, 0.08, 0.08, 0.12, 0.95, proj)
	}

	if prg != nil {
		// 昼夜图标 (FState:3597-3604).
		dayImg := 0
		switch st.DayBright {
		case 0:
			dayImg = ImgDayNight
		case 1:
			dayImg = ImgDayMorning
		case 2:
			dayImg = ImgDayNoon
		case 3:
			dayImg = ImgDayDusk
		}
		if dayImg != 0 {
			s.ui.BlitImage(prg, dayImg, uiLeft()+dayIconX, barY+79, proj)
		}

		// HP/MP 球 (FState:3606-3638).
		if st.MaxHP > 0 {
			if !showMP {
				if base := prg.GetImage(ImgWarHPBase); base != nil && base.RGBA != nil {
					t := s.resources.GetTexture(prg, ImgWarHPBase)
					s.gl.DrawQuadSub(t, float32(base.Width), float32(base.Height),
						0, 0, float32(base.Width)-2, float32(base.Height),
						bx+38, by+90, float32(base.Width)-2, float32(base.Height), 1, 1, 1, 1, proj)
				}
				if fill := prg.GetImage(ImgWarHPFill); fill != nil && fill.RGBA != nil {
					t := s.resources.GetTexture(prg, ImgWarHPFill)
					fh := float32(fill.Height)
					crop := float32(math.RoundToEven(float64(fh) * float64(st.MaxHP-st.HP) / float64(st.MaxHP)))
					crop = min(max(crop, 0), fh)
					s.gl.DrawQuadSub(t, float32(fill.Width), fh,
						0, crop, float32(fill.Width)-2, fh-crop,
						bx+38, by+90+crop, float32(fill.Width)-2, fh-crop, 1, 1, 1, 1, proj)
				}
			} else if orb := prg.GetImage(ImgHPMPBar); orb != nil && orb.RGBA != nil {
				t := s.resources.GetTexture(prg, ImgHPMPBar)
				w, h := float32(orb.Width), float32(orb.Height)
				half := float32(int(w) / 2)
				hpCrop := float32(math.RoundToEven(float64(h) * float64(st.MaxHP-st.HP) / float64(st.MaxHP)))
				hpCrop = min(max(hpCrop, 0), h)
				s.gl.DrawQuadSub(t, w, h, 0, hpCrop, half-1, h-hpCrop,
					bx+40, by+91+hpCrop, half-1, h-hpCrop, 1, 1, 1, 1, proj)
				mpCrop := float32(math.RoundToEven(float64(h) * float64(st.MaxMP-st.MP) / float64(st.MaxMP)))
				mpCrop = min(max(mpCrop, 0), h)
				s.gl.DrawQuadSub(t, w, h, half+1, mpCrop, half-2, h-mpCrop,
					bx+40+half+1, by+91+mpCrop, half-2, h-mpCrop, 1, 1, 1, 1, proj)
			}
		}

		// 经验条和负重条 (FState:3646-3676), 共用图素 [7].
		if strip := prg.GetImage(ImgStripBar); strip != nil && strip.RGBA != nil {
			t := s.resources.GetTexture(prg, ImgStripBar)
			sw, sh := float32(strip.Width), float32(strip.Height)
			if st.MaxExp > 0 {
				ew := sw * float32(st.Exp) / float32(st.MaxExp)
				if ew > sw {
					ew = sw
				}
				s.gl.DrawQuadSub(t, sw, sh, 0, 0, ew, sh, bx+float32(stripX), by+178, ew, sh, 1, 1, 1, 1, proj)
			}
			if st.MaxWeight > 0 {
				ww := sw * float32(st.Weight) / float32(st.MaxWeight)
				if ww > sw {
					ww = sw
				}
				s.gl.DrawQuadSub(t, sw, sh, 0, 0, ww, sh, bx+float32(stripX), by+211, ww, sh, 1, 1, 1, 1, proj)
			}
		}
	}

	if s.text != nil {
		// 文字按底图槽位中心对齐，数字位数变化时仍保持居中。
		halfLine := float32(s.text.LineHeight()) / 2
		drawCentered := func(text string, x, y float32) {
			x -= float32(s.text.MeasureText(text)) / 2
			s.text.DrawTextOutline(text, bx+x, y-halfLine, 1, 1, 1, 1, 0, 0, 0, 1, proj)
		}
		drawCentered(fmt.Sprintf("%d", st.Level), float32(levelTextX), by+153)
		exp := fmt.Sprintf("%d/%d", st.Exp, st.MaxExp)
		if st.MaxExp > 0 && s.text.MeasureText(exp) > 72 {
			// 经验槽容不下完整数值时，沿用角色详情页的百分比显示。
			exp = fmt.Sprintf("%.2f%%", 100*float64(st.Exp)/float64(st.MaxExp))
		}
		drawCentered(exp, float32(expTextX), by+185)
		drawCentered(fmt.Sprintf("%d/%d", st.Weight, st.MaxWeight), float32(weightTextX), by+217)

		// 短数值对齐半球中心，宽数值向左侧底板的两端展开。
		hp := fmt.Sprintf("%d/%d", st.HP, st.MaxHP)
		if showMP {
			mp := fmt.Sprintf("%d/%d", st.MP, st.MaxMP)
			hpX, mpX := float32(55), float32(105)
			if s.text.MeasureText(hp)+s.text.MeasureText(mp) > 92 {
				hpX, mpX = 44, 124
			}
			drawCentered(hp, hpX, by+220)
			drawCentered(mp, mpX, by+220)
		} else if st.MaxHP > 0 {
			drawCentered(hp, 80, by+220)
		}

		// 地图名和坐标留在底板左侧，先给坐标预留完整宽度。
		if st.MySelf != nil {
			const mapTextLeft, mapTextRight = 8, 171
			title := fmt.Sprintf("%d:%d", st.MySelf.CurrX, st.MySelf.CurrY)
			if st.MapTitle != "" {
				nameWidth := mapTextRight - mapTextLeft - s.text.MeasureText(" "+title)
				if name := fitTextWidth(st.MapTitle, nameWidth, s.text.MeasureText); name != "" {
					title = name + " " + title
				}
			}
			s.text.DrawTextOutline(title, float32(uiLeft()+mapTextLeft), ScreenHeight-19, 1, 1, 1, 1, 0, 0, 0, 1, proj)
		}

		// 聊天板: 9 行 × 12px (FState:3692-3706).
		total := len(s.chatMessages)
		end := min(total-s.chatScroll, total)
		start := max(end-ViewChatLine, 0)
		for i, row := start, 0; i < end; i, row = i+1, row+1 {
			msg := s.chatMessages[i]
			lw := s.text.MeasureText(msg.Text)
			s.gl.DrawQuadColor(float32(chatBoardX), float32(chatBoardTop+row*chatLineH),
				float32(lw), chatLineH, msg.Bg[0], msg.Bg[1], msg.Bg[2], msg.Bg[3], proj)
			s.text.DrawText(msg.Text, float32(chatBoardX), float32(chatBoardTop+row*chatLineH),
				msg.Fg[0], msg.Fg[1], msg.Fg[2], msg.Fg[3], proj)
		}

		// 聊天输入行 — EdChat (208,581) 宽随布局变化（800: 386，1024: 612）。
		if s.chatMode && s.ui.Modal == nil {
			const inputY, inputH, pad = ScreenHeight - 19, 12, 2
			inputW := chatInputW
			notifyTextInputRect(chatBoardX, inputY, inputW, inputH)
			s.gl.DrawQuadColor(float32(chatBoardX), inputY, float32(inputW), inputH, 0.75, 0.75, 0.75, 1, proj)
			// 单行只绘制光标附近的文字，保留提交时使用的完整聊天内容。
			text, preedit := visibleInputTail(s.chatInput, imePreedit,
				inputW-2*pad-s.text.MeasureText("|"), s.text.MeasureChar)
			s.text.DrawText(text, float32(chatBoardX+pad), inputY, 0, 0, 0, 1, proj)
			cursorX := float32(chatBoardX+pad) + float32(s.text.MeasureText(text))
			if preedit != "" {
				s.text.DrawText(preedit, cursorX, inputY, 0.6, 0, 0, 1, proj)
				cursorX += float32(s.text.MeasureText(preedit))
			}
			if time.Now().UnixMilli()%1000 < 500 {
				s.text.DrawText("|", cursorX, inputY, 0, 0, 0, 1, proj)
			}
		}
	}
}

// paintBeltSlot 绘制腰带格图标 + 格号 (FState:3836-3853).
// 格子本身没有背景 — 格位美术已烘焙在底板图像中; 图标按原始尺寸
// 居中 (不缩放), 格号绘制于 (Left+13, Top+19).
func (s *PlayScene) paintBeltSlot(slot, ax, ay int, proj [16]float32) {
	item := s.State.BeltItems[slot]
	if item != nil && s.resources.Items != nil {
		looks := int(item.Looks())
		if looks >= 0 && looks < s.resources.Items.Count {
			img := s.resources.Items.GetImage(looks)
			tex := s.resources.GetTexture(s.resources.Items, looks)
			if img != nil && img.RGBA != nil && tex != 0 {
				iw, ih := float32(img.Width), float32(img.Height)
				s.gl.DrawQuad(tex, float32(ax)+(float32(beltSlotW)-iw)/2, float32(ay)+(float32(beltSlotH)-ih)/2, iw, ih, proj)
			}
		}
	}
	if s.text != nil {
		s.text.DrawTextOutline(fmt.Sprintf("%d", slot+1), float32(ax)+13, float32(ay)+19,
			1, 1, 1, 1, 0, 0, 0, 1, proj)
	}
}

// beltClick 拾取/放置腰带物品 (FState:3868-3900).
func (s *PlayScene) beltClick(slot int) {
	st := s.State
	if s.itemMove.Moving {
		// 放置: 只有药品/消耗品类物品可放上物品栏 (StdMode <= 3, :3883-3897).
		// 物品从背包移入底部 6 格物品栏后不再占用 48 格背包槽位。
		if s.itemMove.FromInventory() && s.itemMove.Item.Def != nil && s.itemMove.Item.Def.StdMode <= 3 {
			held := s.itemMove.Item
			old := st.BeltItems[slot]
			fromBag := s.itemMove.Index
			fromBelt := s.itemMove.FromBelt
			st.BeltItems[slot] = &held
			st.beltTypes[slot] = held.Idx
			if old != nil {
				if fromBelt >= 0 {
					s.itemMove.BeginBelt(fromBelt, old)
				} else {
					s.itemMove.Begin(fromBag, old)
				}
			} else {
				s.itemMove.End()
			}
			s.saveAssistSettings()
		}
		return
	}
	item := st.BeltItems[slot]
	if item == nil {
		return
	}
	s.playItemClickSound(item)
	s.itemMove.BeginBelt(slot, item)
	st.BeltItems[slot] = nil
	st.beltTypes[slot] = 0
}

// beltDblClick 使用该格的物品 (FState:3902-3920). 双击的第一下会拿起
// 物品, 因此通常走手持分支 (:3912-3917 → EatItem(-1), 技能书弹学习
// 确认). 槽位分支经 EatItem(idx) 的 StdMode<=3 门限, 实际只有药品
// 生效 (ClMain:1950).
func (s *PlayScene) beltDblClick(slot int) {
	if s.itemMove.Moving {
		if s.itemMove.FromBelt == slot && s.itemMove.Item.Def != nil {
			stdMode := s.itemMove.Item.Def.StdMode
			if stdMode <= 4 || stdMode == 31 {
				item := s.itemMove.Item
				s.itemMove.Cancel(s.State)
				s.useHeldItem(item)
			}
		}
		return
	}
	s.useBeltSlot(slot)
}

// useBeltSlot 优先用散药，已耗尽的格位可以直接使用同种药包。
func (s *PlayScene) useBeltSlot(slot int) {
	if s.State.BeltItems[slot] == nil {
		if drug := s.State.beltTypes[slot]; drug != 0 && s.sendPackedDrug != nil {
			for _, it := range s.State.BagItems {
				if it != nil && s.State.packDrugs[it.Idx] == drug {
					s.sendPackedDrug(it.MakeIndex, drug)
					return
				}
			}
		}
		return
	}
	if item := s.State.BeltItems[slot]; item != nil && item.Def != nil && s.sendUseItem != nil {
		if stdMode := item.Def.StdMode; stdMode <= 3 {
			if idx := itemUseSoundIdx(stdMode); idx >= 0 {
				gSound.PlaySound(idx)
			}
			s.sendUseItem(item.MakeIndex)
		}
	}
}

// beltHint 显示物品提示 (FState:3855-3866).
func (s *PlayScene) beltHint(slot, ax, ay int) {
	item := s.State.BeltItems[slot]
	if item == nil {
		return
	}
	text, useable := GetMouseItemInfo(s.State, item)
	color := [4]float32{1, 1, 1, 1}
	if !useable {
		color = [4]float32{1, 0.3, 0.3, 1}
	}
	s.showItemTooltip(ax, ay+beltSlotH, item, text, color, false)
}

// bottomMouseDown: 点击聊天行预填私聊 (FState:1896-1927).
// dispatchMouseDown 传入父控件（根窗口）坐标。
func (s *PlayScene) bottomMouseDown(x, y int) {
	if x < chatBoardX || x > chatBoardX+chatBoardW || y < chatBoardTop || y >= chatBoardTop+chatLineH*ViewChatLine {
		return
	}
	row := (y - chatBoardTop) / chatLineH
	total := len(s.chatMessages)
	end := total - s.chatScroll
	start := max(end-ViewChatLine, 0)
	idx := start + row
	if idx < 0 || idx >= total {
		return
	}
	name := extractUserName(s.chatMessages[idx].Text)
	if name == "" {
		return
	}
	s.chatInput = "/" + name + " "
	s.chatMode = true
}

// extractUserName 从聊天行中提取发送者名字 (FState:1898-1908).
func extractUserName(line string) string {
	s := line
	if len(s) > 0 && s[0] == '[' { // 跳过 "[频道]" 前缀
		if i := indexByte(s, ']'); i >= 0 {
			s = s[i+1:]
		}
	}
	end := len(s)
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ', ':', '=', '!', '(', ')', '*', '/', '[':
			end = i
		}
		if end != len(s) {
			break
		}
	}
	name := s[:end]
	if name == "" {
		return ""
	}
	switch name[0] {
	case '/', '(', ' ', '[':
		return ""
	}
	return name
}

func indexByte(s string, b byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return i
		}
	}
	return -1
}

// tryDeal 发送 CMDealTry, 3 秒共享节流
// (DBotTradeClick, FState:5425-5431, g_dwQueryMsgTick).
func (s *PlayScene) tryDeal() {
	now := time.Now().UnixMilli()
	if now < s.queryMsgTick {
		return
	}
	s.queryMsgTick = now + 3000
	if s.sendDealTry != nil {
		s.sendDealTry()
	}
}
