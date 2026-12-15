// 本文件绘制行会和组队界面，并处理对应的界面操作。
package main

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// 行会面板 — 移植自 DGuildDlg (FState.pas:1495-1552 布局,
// 6187-6485 行为) 及组队对话框 DGroupDlg (:1435-1455,
// 5461-5566).

func (s *PlayScene) buildGuildPanels() {
	ui := s.ui
	prg := s.resources.Prguse

	// --- 行会面板 [180]，贴齐画布上沿 ---
	guild := NewUIControl("DGuildDlg", KindWindow)
	guild.Floating = false // DFM: 不可拖动
	if prg != nil {
		guild.SetImgIndex(prg, ImgGuildBg)
	} else {
		guild.Width, guild.Height = 628, 453
	}
	guild.Visible = false
	guild.OnDirectPaint = func(c *UIControl, proj [16]float32) { s.paintGuildPanel(c, proj) }
	ui.Root.AddChild(guild)
	s.hudGuild = guild

	guildBtns := []struct {
		name    string
		img     int
		x, y    int
		admin   bool // 非掌门时隐藏
		onClick func()
	}{
		{"DGDClose", -1, 583, 5, false, func() {
			// 关闭时同时退出行会聊天模式 (FState:6364-6368).
			s.State.ShowGuild = false
			s.guildChatMode = false
		}},
		{"DGDHome", 198, 27, 387, false, func() { s.sendGuildHomeSafe() }},
		{"DGDList", 200, 27, 407, false, func() { s.sendGuildMemberListSafe() }},
		{"DGDChat", 190, 112, 407, false, func() {
			s.guildChatMode = !s.guildChatMode
			s.State.GuildTopLine = 0
		}},
		{"DGDAddMem", 182, 235, 387, true, func() {
			ShowInput(s, "输入要加入的成员名字", func(ok bool, text string) {
				if ok && text != "" && s.sendGuildAdd != nil {
					s.sendGuildAdd(text)
				}
			})
		}},
		{"DGDDelMem", 192, 235, 407, true, func() {
			ShowInput(s, "输入要删除的成员名字", func(ok bool, text string) {
				if ok && text != "" && s.sendGuildDel != nil {
					s.sendGuildDel(text)
				}
			})
		}},
		{"DGDEditNotice", 196, 320, 387, true, func() { s.openGuildNoticeEditor() }},
		{"DGDEditGrade", 194, 320, 407, true, func() { s.openGuildRankEditor() }},
		{"DGDAlly", 184, 404, 387, true, func() {
			ShowConfirm(s, "确定要与对方行会结盟吗?", []ModalResult{MrYes, MrCancel}, DlgNormal, func(mr ModalResult) {
				if mr != MrYes {
					return
				}
				ShowInput(s, "输入结盟行会名字", func(ok bool, text string) {
					if ok && text != "" && s.sendGuildAlly != nil {
						s.sendGuildAlly(text)
					}
				})
			})
		}},
		{"DGDBreakAlly", 186, 404, 407, true, func() {
			ShowInput(s, "输入取消结盟的行会名字", func(ok bool, text string) {
				if ok && text != "" && s.sendGuildBreakAlly != nil {
					s.sendGuildBreakAlly(text)
				}
			})
		}},
		// 宣战按钮在原版中是死按钮 (FState.pas 中没有任何点击处理);
		// 为与掌门界面保持一致仍显示, 但无行为.
		{"DGDWar", 202, 488, 387, true, nil},
		{"DGDCancelWar", 188, 488, 407, true, nil},
	}
	for _, d := range guildBtns {
		def := d
		btn := NewUIControl(def.name, KindButton)
		btn.Left, btn.Top = def.x, def.y
		if def.img < 0 {
			btn.Width, btn.Height = 17, 23
			btn.OnDirectPaint = s.paintMerchantClose
		} else if prg != nil {
			btn.SetImgIndex(prg, def.img)
		} else {
			btn.Width, btn.Height = 40, 18
		}
		if def.onClick != nil {
			btn.OnClick = func(c *UIControl, x, y int) { def.onClick() }
		}
		guild.AddChild(btn)
		if def.admin {
			s.guildAdminBtns = append(s.guildAdminBtns, btn)
		}
	}

	// 成员列表滚动 (FState:1538-1543).
	up := NewUIControl("DGDUp", KindButton)
	up.Left, up.Top = 589, 232
	up.Width, up.Height = 35, 35
	up.OnDirectPaint = s.paintMerchantClose
	up.OnClick = func(c *UIControl, x, y int) { s.scrollGuildRows(-3) }
	guild.AddChild(up)

	down := NewUIControl("DGDDown", KindButton)
	down.Left, down.Top = 589, 285
	down.Width, down.Height = 35, 35
	down.OnDirectPaint = s.paintMerchantClose
	down.OnClick = func(c *UIControl, x, y int) { s.scrollGuildRows(3) }
	guild.AddChild(down)

	// --- 十周年组队底图 [120] 居中，关闭键与底部按钮已画在底图上 ---
	group := NewUIControl("DGroupDlg", KindWindow)
	group.Floating = false // DFM: 不可拖动
	if prg != nil {
		group.SetImgIndex(prg, ImgGroupBg)
	} else {
		group.Width, group.Height = 276, 242
	}
	group.Left = (ScreenWidth - group.Width) / 2
	group.Top = (ScreenHeight - group.Height) / 2
	group.Visible = false
	group.OnDirectPaint = func(c *UIControl, proj [16]float32) { s.paintGroupPanel(c, proj) }
	ui.Root.AddChild(group)
	s.hudGroup = group

	groupClose := NewUIControl("DGrpDlgClose", KindButton)
	groupClose.Left, groupClose.Top = 260, 0
	groupClose.Width, groupClose.Height = 16, 23
	groupClose.OnClick = func(c *UIControl, x, y int) { s.State.ShowGroupDlg = false }
	group.AddChild(groupClose)

	allow := NewUIControl("DGrpAllowGroup", KindButton)
	allow.Left, allow.Top = 16, 14
	allow.Width, allow.Height = 25, 25
	allow.OnDirectPaint = func(c *UIControl, proj [16]float32) {
		// 底图自带关闭状态。两张开关帧覆盖边框内的蓝色方块。
		if c.Downed {
			s.ui.BlitImage(prg, ImgGroupAllowPressed, c.AbsX()+3, c.AbsY()+3, proj)
		} else if s.State.AllowGroup {
			s.ui.BlitImage(prg, ImgGroupAllow, c.AbsX()+3, c.AbsY()+3, proj)
		}
	}
	allow.OnClick = func(c *UIControl, x, y int) {
		if s.groupThrottled() {
			return
		}
		s.State.AllowGroup = !s.State.AllowGroup
		if s.sendGroupMode != nil {
			v := 0
			if s.State.AllowGroup {
				v = 1
			}
			s.sendGroupMode(v)
		}
	}
	group.AddChild(allow)

	groupBtns := []struct {
		name    string
		x       int
		onClick func()
	}{
		{"DGrpCreate", 21, func() {
			if len(s.State.GroupMembers) > 0 { // 必须未组队 (FState:5527)
				return
			}
			ShowInput(s, "输入要邀请的玩家(空=独自组队)", func(ok bool, text string) {
				if ok && s.sendCreateGroup != nil {
					s.sendCreateGroup(text)
				}
			})
		}},
		{"DGrpAddMem", 96, func() {
			if len(s.State.GroupMembers) == 0 { // 必须已组队 (FState:5542)
				return
			}
			ShowInput(s, "输入要加入的成员名字", func(ok bool, text string) {
				if ok && text != "" && s.sendAddGroupMember != nil {
					s.sendAddGroupMember(text)
				}
			})
		}},
		{"DGrpDelMem", 171, func() {
			if len(s.State.GroupMembers) == 0 { // 必须已组队 (FState:5557)
				return
			}
			ShowInput(s, "输入要删除的成员名字", func(ok bool, text string) {
				if ok && text != "" && s.sendDelGroupMember != nil {
					s.sendDelGroupMember(text)
				}
			})
		}},
	}
	for _, d := range groupBtns {
		def := d
		btn := NewUIControl(def.name, KindButton)
		btn.Left, btn.Top = def.x, 202
		btn.Width, btn.Height = 72, 19
		btn.OnClick = func(c *UIControl, x, y int) {
			if s.groupThrottled() {
				return
			}
			def.onClick()
		}
		group.AddChild(btn)
	}
}

// groupThrottled 对所有组队操作强制执行共享的 5 秒间隔限制
// (Delphi g_dwChangeGroupModeTick, FState:5514-5520).
func (s *PlayScene) groupThrottled() bool {
	now := time.Now().UnixMilli()
	if now < s.guildActionTick {
		return true
	}
	s.guildActionTick = now + 5000
	return false
}

func (s *PlayScene) syncGuildWindows() {
	if s.hudGuild != nil {
		s.hudGuild.Visible = s.State.ShowGuild
		for _, btn := range s.guildAdminBtns {
			btn.Visible = s.State.GuildCommander
		}
	}
	if s.hudGroup != nil {
		if !s.State.ShowGroupDlg || !s.hudGroup.Visible {
			s.groupTopRow = 0
		}
		s.hudGroup.Visible = s.State.ShowGroupDlg
	}
}

const (
	guildBodyX      = 24
	guildBodyY      = 41
	guildBodyWidth  = 552 // 正文右沿位于底图滚动按钮之前。
	guildBodyBottom = 383 // 为 y=387 开始的第一排按钮保留间距。
)

// guildBodyRows 按绘制顺序生成可滚动的公告、成员或聊天行。
func (s *PlayScene) guildBodyRows() (rows []string, noticeRows int) {
	if s.guildChatMode {
		return s.guildChats, 0
	}
	if s.State.GuildNotice != "" {
		rows = append(rows, "<公告>")
		notice := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(s.State.GuildNotice)
		for _, line := range strings.Split(notice, "\n") {
			rows = append(rows, wrapDialogText(s.text, line, guildBodyWidth)...)
		}
	}
	return append(rows, s.State.GuildMembers...), len(rows)
}

// guildRowSize 返回正文的行高及可显示的总行数。
func (s *PlayScene) guildRowSize() (height, count int) {
	height = 14
	if s.text != nil {
		height = max(height, s.text.LineHeight())
	}
	return height, (guildBodyBottom - guildBodyY) / height
}

// scrollGuildRows 以绘制所用的行数限制滚动范围。
func (s *PlayScene) scrollGuildRows(delta int) {
	rows, _ := s.guildBodyRows()
	_, count := s.guildRowSize()
	s.State.GuildTopLine = min(max(0, s.State.GuildTopLine+delta), max(0, len(rows)-count))
}

// paintGuildPanel 将行会正文绘制在底部按钮上方的固定区域。
func (s *PlayScene) paintGuildPanel(c *UIControl, proj [16]float32) {
	if prg := s.resources.Prguse; prg != nil {
		s.ui.BlitImage(prg, ImgGuildBg, c.AbsX(), c.AbsY(), proj)
	}
	if s.text == nil {
		return
	}
	measure := s.text.MeasureChar
	s.text.DrawText(textPrefixWithin(s.State.GuildName, 134, measure), float32(c.AbsX()+320), float32(c.AbsY()+13), 1, 1, 1, 1, proj)
	rows, noticeRows := s.guildBodyRows()
	height, count := s.guildRowSize()
	start := min(s.State.GuildTopLine, max(0, len(rows)-count))
	for i := start; i < min(start+count, len(rows)); i++ {
		line := rows[i]
		r, g, b := float32(0.75), float32(0.75), float32(0.75)
		switch {
		case s.guildChatMode:
			r, g, b = 0.2, 0.8, 0.2
		case i >= noticeRows:
			name, rank, online := parseGuildMemberLine(line)
			line = name + " [" + rank + "]"
			if online {
				r, g, b = 0.9, 0.9, 0.9
			}
		case i == 0:
			r, g, b = 1, 1, 1
		}
		s.text.DrawText(textPrefixWithin(line, guildBodyWidth, measure), float32(c.AbsX()+guildBodyX),
			float32(c.AbsY()+guildBodyY+(i-start)*height), r, g, b, 1, proj)
	}
}

func parseGuildMemberLine(line string) (name, rank string, online bool) {
	parts := strings.Split(line, "/")
	if len(parts) > 0 {
		name = parts[0]
	}
	if len(parts) > 1 {
		rank = parts[1]
	}
	if len(parts) > 2 {
		online = parts[2] == "1"
	}
	return
}

const (
	groupMembersY      = 94
	groupMembersBottom = 190
	groupCols          = 2
)

// groupMemberRows 返回行高、可见行数以及最后一屏的起始行。
func (s *PlayScene) groupMemberRows() (lineHeight, visibleRows, lastRow int) {
	lineHeight = 16
	if s.text != nil {
		lineHeight = max(lineHeight, s.text.LineHeight())
	}
	visibleRows = (groupMembersBottom - groupMembersY) / lineHeight
	// 第一项是队长，其余成员按两列向上取整。
	rows := len(s.State.GroupMembers) / groupCols
	lastRow = max(0, rows-visibleRows)
	return
}

// paintGroupPanel 固定队长位置，将其余成员分列绘制在名单框内。
func (s *PlayScene) paintGroupPanel(c *UIControl, proj [16]float32) {
	if prg := s.resources.Prguse; prg != nil {
		s.ui.BlitImage(prg, ImgGroupBg, c.AbsX(), c.AbsY(), proj)
	}
	members := s.State.GroupMembers
	if s.text == nil || len(members) == 0 {
		return
	}
	ax, ay := c.AbsX(), c.AbsY()
	measure := s.text.MeasureChar
	s.text.DrawText(textPrefixWithin(members[0], 100, measure), float32(ax+24), float32(ay+49), 0.75, 0.75, 0.75, 1, proj)
	height, visible, lastRow := s.groupMemberRows()
	start := 1 + min(s.groupTopRow, lastRow)*groupCols
	end := min(start+visible*groupCols, len(members))
	for i, member := range members[start:end] {
		x := ax + 24 + (i%groupCols)*100
		y := ay + groupMembersY + (i/groupCols)*height
		s.text.DrawText(textPrefixWithin(member, 100, measure), float32(x), float32(y), 0.75, 0.75, 0.75, 1, proj)
	}
	if lastRow > 0 {
		count := fmt.Sprintf("%d–%d / %d", start, end-1, len(members)-1)
		s.text.DrawText(count, float32(ax+240-s.text.MeasureText(count)), float32(ay+49), 0.75, 0.75, 0.75, 1, proj)
	}
}

// toggleGuild 关闭面板, 或在打开时向服务端请求行会概况
// (Delphi DBotGuildClick, FState:5433-5442: 请求带 g_dwQueryMsgTick
// 3 秒节流).
func (s *PlayScene) toggleGuild() {
	if s.State.ShowGuild {
		s.State.ShowGuild = false
		return
	}
	now := time.Now().UnixMilli()
	if now < s.queryMsgTick {
		return
	}
	s.queryMsgTick = now + 3000
	if s.sendOpenGuild != nil {
		s.sendOpenGuild()
	} else {
		s.State.ShowGuild = true
	}
}

// sendGuildHomeSafe / sendGuildMemberListSafe 与小地图/交易/行会窗
// 共享 3 秒查询间隔 (Delphi g_dwQueryMsgTick, FState:6370-6386),
// 并退出行会聊天模式.
func (s *PlayScene) sendGuildHomeSafe() {
	now := time.Now().UnixMilli()
	if now < s.queryMsgTick {
		return
	}
	s.queryMsgTick = now + 3000
	s.guildChatMode = false
	s.State.GuildTopLine = 0
	if s.sendGuildHome != nil {
		s.sendGuildHome()
	}
}

func (s *PlayScene) sendGuildMemberListSafe() {
	now := time.Now().UnixMilli()
	if now < s.queryMsgTick {
		return
	}
	s.queryMsgTick = now + 3000
	s.guildChatMode = false
	s.State.GuildTopLine = 0
	if s.sendGuildMemberList != nil {
		s.sendGuildMemberList()
	}
}

// addGuildChat 追加一行行会聊天, 上限 500 条, 超出时裁掉最旧的
// 100 条 (FState:6465-6475).
func (s *PlayScene) addGuildChat(line string) {
	s.guildChats = append(s.guildChats, line)
	if len(s.guildChats) > 500 {
		s.guildChats = s.guildChats[100:]
	}
}

// openGuildNoticeEditor 弹出 [204] 模态窗口, 内含多行 Memo
// (DGuildEditNotice, FState:1546-1552, 6217-6263): Ok[361]@(514,287),
// Close[64]@(584,6), Memo @(16,36) 571×246, 上限 4000 字符.
func (s *PlayScene) openGuildNoticeEditor() {
	prg := s.resources.Prguse
	win := NewUIControl("DGuildEditNotice", KindWindow)
	if prg != nil {
		win.SetImgIndex(prg, ImgGuildNoticeBg)
	} else {
		win.Width, win.Height = 608, 327
	}
	win.Left = (ScreenWidth - win.Width) / 2
	win.Top = (ScreenHeight - win.Height) / 2

	memo := NewMemoBox(s.gl, s.text, "DGENMemo", 571, 246)
	memo.MaxLen = 4000
	memo.SetText(s.State.GuildNotice)
	memo.Ctrl.Left, memo.Ctrl.Top = 16, 36
	win.AddChild(memo.Ctrl)

	ok := NewUIControl("DGEOk", KindButton)
	ok.Left, ok.Top = 514, 287
	ok.Width, ok.Height = 80, 34
	if prg != nil {
		ok.SetImgIndex(prg, ImgModalOk)
	}
	ok.OnClick = func(c *UIControl, x, y int) {
		text := memo.JoinedText()
		if utf8.RuneCountInString(text) > 4000 {
			s.AddChatMessage("[系统] 公告内容过长,已截断至4000字符")
		}
		s.ui.CloseModal(win)
		if s.sendGuildUpdateNotice != nil {
			s.sendGuildUpdateNotice(text)
		}
	}
	win.AddChild(ok)

	closeBtn := NewUIControl("DGEClose", KindButton)
	closeBtn.Left, closeBtn.Top = 584, 6
	closeBtn.Width, closeBtn.Height = 16, 23
	if prg != nil {
		closeBtn.SetImgIndex(prg, ImgCloseMed)
	}
	closeBtn.OnClick = func(c *UIControl, x, y int) { s.ui.CloseModal(win) }
	win.AddChild(closeBtn)

	s.ui.ShowModal(win)
	s.ui.SetFocus(memo.Ctrl)
}

// openGuildRankEditor 将整张成员表载入 Memo 供编辑
// (FState:6265-6316, 上限 5000 字符). Go 服务端目前只解析单行
// "name/rank"; 整表提交在批次 B5 中跟踪.
func (s *PlayScene) openGuildRankEditor() {
	if len(s.State.GuildMembers) == 0 {
		s.AddChatMessage("[系统] 请先获取成员列表再编辑职位")
		return
	}
	prg := s.resources.Prguse
	win := NewUIControl("DGuildEditGrade", KindWindow)
	if prg != nil {
		win.SetImgIndex(prg, ImgGuildNoticeBg)
	} else {
		win.Width, win.Height = 608, 327
	}
	win.Left = (ScreenWidth - win.Width) / 2
	win.Top = (ScreenHeight - win.Height) / 2

	memo := NewMemoBox(s.gl, s.text, "DGEGMemo", 571, 246)
	memo.MaxLen = 5000
	lines := make([]string, 0, len(s.State.GuildMembers))
	for _, m := range s.State.GuildMembers {
		name, rank, _ := parseGuildMemberLine(m)
		lines = append(lines, name+"/"+rank)
	}
	memo.SetText(strings.Join(lines, "\n"))
	memo.Ctrl.Left, memo.Ctrl.Top = 16, 36
	win.AddChild(memo.Ctrl)

	ok := NewUIControl("DGEGOk", KindButton)
	ok.Left, ok.Top = 514, 287
	ok.Width, ok.Height = 80, 34
	if prg != nil {
		ok.SetImgIndex(prg, ImgModalOk)
	}
	ok.OnClick = func(c *UIControl, x, y int) {
		s.ui.CloseModal(win)
		if s.sendGuildUpdateRank != nil {
			s.sendGuildUpdateRank(memo.Lines[0])
		}
	}
	win.AddChild(ok)

	closeBtn := NewUIControl("DGEGClose", KindButton)
	closeBtn.Left, closeBtn.Top = 584, 6
	closeBtn.Width, closeBtn.Height = 16, 23
	if prg != nil {
		closeBtn.SetImgIndex(prg, ImgCloseMed)
	}
	closeBtn.OnClick = func(c *UIControl, x, y int) { s.ui.CloseModal(win) }
	win.AddChild(closeBtn)

	s.ui.ShowModal(win)
	s.ui.SetFocus(memo.Ctrl)
}
