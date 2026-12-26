// 本文件实现 F12 内挂面板的导航、战斗设置和智能半月的范围判断。
package main

const combatAssistKey = 301 // GLFW F12

// spellLockFlag 在 CMSpell.Param 中标记手动施法的魔法锁定。
const spellLockFlag = 0x4000

// buildCombatAssist 创建战斗设置面板，剑法开关显示服务端确认的状态。
func (s *PlayScene) buildCombatAssist() {
	win := NewUIControl("DCombatAssist", KindWindow)
	win.EnableFocus = true
	win.Width, win.Height = 432, 362
	win.Left, win.Top = (ScreenWidth-win.Width)/2, (MapSurfaceH-win.Height)/2
	win.Visible = false
	win.OnKeyDown = func(c *UIControl, key int) {
		if key == keyEscape || key == combatAssistKey {
			s.ui.CloseModal(win)
		}
	}
	win.OnDirectPaint = func(c *UIControl, proj [16]float32) {
		x, y := float32(c.AbsX()), float32(c.AbsY())
		w, h := float32(c.Width), float32(c.Height)
		s.gl.DrawQuadColor(x+3, y+4, w, h, 0, 0, 0, 0.42, proj)
		s.gl.DrawQuadColor(x, y, w, h, 0.54, 0.44, 0.30, 1, proj)
		s.gl.DrawQuadColor(x+1, y+1, w-2, h-2, 0.08, 0.075, 0.07, 1, proj)
		s.gl.DrawQuadColor(x+4, y+4, w-8, h-8, 0.13, 0.125, 0.115, 1, proj)
		s.gl.DrawQuadColor(x+4, y+4, w-8, 32, 0.19, 0.16, 0.13, 1, proj)
		s.gl.DrawQuadColor(x+12, y+68, w-24, 1, 0.36, 0.30, 0.22, 1, proj)
		if s.text != nil {
			s.text.DrawTextBold("内挂设置", x+16, y+14, 0.87, 0.75, 0.54, 1, proj)
			s.text.DrawText("F12", x+74, y+14, 0.66, 0.60, 0.49, 1, proj)
		}
	}
	closeBtn := NewUIControl("DCombatAssistClose", KindButton)
	closeBtn.EnableFocus = false
	closeBtn.Left, closeBtn.Top = win.Width-30, 10
	closeBtn.Width, closeBtn.Height = 20, 23
	closeBtn.OnDirectPaint = func(c *UIControl, proj [16]float32) {
		if s.text != nil {
			s.text.DrawText("×", float32(c.AbsX()+4), float32(c.AbsY()+5), 0.84, 0.73, 0.56, 1, proj)
		}
	}
	closeBtn.OnClick = func(c *UIControl, x, y int) { s.ui.CloseModal(win) }
	win.AddChild(closeBtn)

	var pages [7]*UIControl
	for i, title := range []string{"战斗", "物品", "保护", "挂机", "基础", "视距", "帮助"} {
		page := NewUIControl(title+"设置", KindWindow)
		page.Top, page.Width, page.Height = 75, win.Width, win.Height-75
		page.Visible = i == 0
		pages[i] = page
		win.AddChild(page)
		tab := s.assistButton(win, title, 12+i*59, 40, 54, 28, func() string { return title }, func() {
			for j, other := range pages {
				other.Visible = j == i
			}
			if i == 1 {
				s.refreshAssistItems()
			}
		})
		paint := tab.OnDirectPaint
		tab.OnDirectPaint = func(c *UIControl, proj [16]float32) {
			if !page.Visible {
				paint(c, proj)
				return
			}
			x, y := float32(c.AbsX()), float32(c.AbsY())
			s.gl.DrawQuadColor(x, y, 54, 28, 0.30, 0.24, 0.17, 1, proj)
			s.gl.DrawQuadColor(x, y+26, 54, 2, 0.76, 0.60, 0.36, 1, proj)
			if s.text != nil {
				s.text.DrawText(title, x+float32((c.Width-s.text.MeasureText(title))/2), y+8, 0.91, 0.80, 0.60, 1, proj)
			}
		}
	}
	s.buildCombatAssistPage(pages[0])
	s.buildAssistItems(pages[1])
	s.protection = newAssistProtection()
	s.buildAssistProtection(pages[2])
	s.buildAssistHunt(pages[3])
	s.buildAssistBasics(pages[4], pages[5], pages[6])
	s.combatAssist = win
}

// buildCombatAssistPage 创建战斗页的剑法、自动技能和魔法锁定开关。
func (s *PlayScene) buildCombatAssistPage(page *UIControl) {
	for i, option := range []struct {
		label, detail string
		magID         int
		active        *bool
		serverToggle  bool
	}{
		{"刀刀刺杀", "持武器出刀时，攻击正前方第二格", 12, &s.canLongHit, true},
		{"隔位刺杀", "刺杀开启时，贴身锁怪且身后可走就退一格", 12, &s.gapThrust, false},
		{"半月弯刀", "开启半月剑气，攻击时消耗魔法值", 25, &s.canWideHit, true},
		{"智能半月", "半月开启时，正前方和剑气范围内都有怪才用", 25, &s.smartWideHit, false},
	} {
		btn := NewUIControl(option.label, KindButton)
		btn.EnableFocus = false
		btn.Left, btn.Top = 12, 3+i*39
		btn.Width, btn.Height = page.Width-24, 36
		btn.OnDirectPaint = func(c *UIControl, proj [16]float32) {
			x, y := float32(c.AbsX()), float32(c.AbsY())
			s.gl.DrawQuadColor(x, y, float32(c.Width), float32(c.Height), 0.17, 0.165, 0.15, 1, proj)
			if s.text == nil {
				return
			}
			status := "关闭"
			if s.State.Job != 0 {
				status = "战士专用"
			} else if !s.learnedCombatSkill(option.magID) {
				status = "未学习"
			} else if *option.active {
				status = "开启"
			}
			s.text.DrawText(option.label, x+10, y+5, 0.84, 0.76, 0.61, 1, proj)
			s.text.DrawText(option.detail, x+10, y+20, 0.68, 0.66, 0.61, 1, proj)
			statusX := x + float32(c.Width-10-s.text.MeasureText(status))
			if status == "开启" {
				s.text.DrawText(status, statusX, y+12, 0.62, 0.78, 0.61, 1, proj)
			} else {
				s.text.DrawText(status, statusX, y+12, 0.65, 0.62, 0.56, 1, proj)
			}
		}
		btn.OnClick = func(c *UIControl, x, y int) {
			if s.State.Job != 0 || !s.learnedCombatSkill(option.magID) {
				return
			}
			if option.serverToggle {
				if s.sendSpell != nil {
					s.setAssistSword(option.magID, !*option.active)
				}
			} else {
				*option.active = !*option.active
				s.saveAssistSettings()
			}
		}
		page.AddChild(btn)
	}
	for i, option := range []struct {
		name  string
		job   int
		state *bool
	}{
		{"自动烈火", 0, &s.assistOptions.AutoFire},
		{"近身烈火", 0, &s.assistOptions.CloseFire},
		{"自动魔法盾", 1, &s.assistOptions.AutoShield},
		{"低血自疗", 2, &s.assistOptions.AutoHeal},
		{"自动召唤", 2, &s.assistOptions.AutoSummon},
	} {
		s.assistButton(page, option.name, 12+i%3*137, 159+i/3*29, 130, 25, func() string {
			if s.State.Job != option.job {
				return option.name + " · 不可用"
			}
			return assistToggleLabel(option.name, *option.state)
		}, func() {
			if s.State.Job == option.job {
				*option.state = !*option.state
				s.saveAssistSettings()
			}
		})
	}
	s.assistButton(page, "魔法锁定", 286, 188, 130, 25, func() string {
		return assistToggleLabel("魔法锁定", s.assistOptions.MagicLock)
	}, func() {
		s.assistOptions.MagicLock = !s.assistOptions.MagicLock
		s.spellTarget = nil
		s.saveAssistSettings()
	})
	s.assistButton(page, "隐藏怪物尸体", 12, 217, 404, 25, func() string {
		return assistToggleLabel("隐藏怪物尸体", s.assistOptions.HideCorpses)
	}, func() {
		s.assistOptions.HideCorpses = !s.assistOptions.HideCorpses
		s.saveAssistSettings()
	})
}

// setAssistSword 设置剑法开关并保存选择，面板状态仍由服务端确认。
func (s *PlayScene) setAssistSword(magID int, enabled bool) {
	value := 0
	if enabled {
		value = 1
	}
	s.sendSpell(magID, 0xffff, value, 0)
	if magID == 12 {
		s.assistOptions.DisableThrust = !enabled
	} else {
		s.assistOptions.DisableWide = !enabled
	}
	s.saveAssistSettings()
}

// openCombatAssist 打开面板前停下锁定出刀和鼠标移动。
func (s *PlayScene) openCombatAssist() {
	s.assistHunt.melee = false
	s.stopLockedMelee()
	s.targetCret = nil
	s.targetX, s.targetY = -1, -1
	s.leftHeld, s.rightHeld = false, false
	s.autoDig = false
	s.tooltip.Clear()
	s.refreshAssistItems()
	s.ui.ShowModal(s.combatAssist)
}

// learnedCombatSkill 检查角色已学技能，装备附带技能不能切换剑法。
func (s *PlayScene) learnedCombatSkill(magID int) bool {
	for _, magic := range s.State.Magics {
		if int(magic.MagID) == magID {
			return true
		}
	}
	return false
}

// smartWideHitInRange 检查正前方和半月覆盖的三格是否各有可攻击怪物。
func (s *PlayScene) smartWideHitInRange(dir int) bool {
	my := s.State.MySelf
	var front, side bool
	for _, a := range s.State.Actors.All() {
		dx, dy := a.CurrX-my.CurrX, a.CurrY-my.CurrY
		if a.Type != ActorMonster || a.Death || a.Burrowed ||
			max(absInt(dx), absInt(dy)) != 1 || !s.shouldAttack(a) {
			continue
		}
		switch (dirToward(my.CurrX, my.CurrY, a.CurrX, a.CurrY) - dir + 8) % 8 {
		case 0:
			front = true
		case 1, 2, 7:
			side = true
		}
		if front && side {
			return true
		}
	}
	return false
}
