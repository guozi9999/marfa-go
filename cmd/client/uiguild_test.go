// 本文件验证行会权限切换与编辑框长行布局。
package main

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/guozi9999/marfago/internal/engine"
	"github.com/guozi9999/marfago/internal/protocol"
)

// TestGuildEditorPermission 验证行会概况回包决定管理按钮的可见性与点击命中。
func TestGuildEditorPermission(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	h := &NetHandler{playScene: s}
	msg := protocol.MakeDefaultMsg(protocol.SMOpenGuildDlg, 1, 0, 0, 0)
	click := func(x, y int) {
		s.ui.RouteMouseDown(x, y, 0)
		s.ui.RouteMouseUp(x, y, 0)
	}
	for _, permission := range []string{"0", "1", "0"} {
		h.HandleMessage(msg, "测试行会\n成员\n"+permission+"\n测试公告", "")
		s.syncGuildWindows()
		for _, button := range s.guildAdminBtns {
			if button.treeVisible() != (permission == "1") {
				t.Fatalf("权限 %s 下 %s 可见性错误", permission, button.Name)
			}
		}
		click(330, 393)
		win := s.ui.Modal
		if permission == "0" {
			if win != nil {
				t.Fatal("普通成员可以打开公告编辑框")
			}
			continue
		}
		if win == nil || win.Name != "DGuildEditNotice" {
			t.Fatal("掌门无法通过按钮打开公告编辑框")
		}
		click(win.AbsX()+591, win.AbsY()+16)
		if s.ui.Modal != nil {
			t.Fatal("公告编辑框红叉未关闭窗口")
		}
	}
}

// TestInputAroundCaret 验证中文长行显示到光标附近，并保持输入原文。
func TestInputAroundCaret(t *testing.T) {
	measure := func(r rune) int {
		if r == '|' {
			return 4
		}
		return 10
	}
	const line = "甲乙丙丁戊己"
	for _, tc := range []struct {
		caret int
		want  string
		x     int
	}{{0, "甲乙丙", 0}, {2, "甲乙丙", 20}, {5, "丙丁戊", 30}, {6, "丁戊己", 30}} {
		before, _, after := inputAroundCaret(line, tc.caret, "", 34, measure('|'), measure)
		got, x := before+after, utf8.RuneCountInString(before)*10
		if got != tc.want || x != tc.x {
			t.Fatalf("光标 %d 得到 %q / %d，期望 %q / %d", tc.caret, got, x, tc.want, tc.x)
		}
	}
	before, composing, after := inputAroundCaret(line, 4, "拼音", 44, 4, measure)
	if before != "丙丁" || composing != "拼音" || after != "" {
		t.Fatalf("带预编辑的长行得到 %q / %q / %q", before, composing, after)
	}
}

// TestGuildScrollPastLongNotice 验证长公告可以滚过，且正文不会侵入按钮区。
func TestGuildScrollPastLongNotice(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.State.ShowGuild = true
	s.State.GuildNotice = strings.Repeat("公告\r", 34) + strings.Repeat("测试", 70)
	s.State.GuildMembers = []string{"末尾成员/成员/1"}
	s.syncGuildWindows()
	rows, noticeRows := s.guildBodyRows()
	height, count := s.guildRowSize()
	if noticeRows <= 35 || guildBodyY+count*height > guildBodyBottom {
		t.Fatalf("长公告分行或正文边界异常：%d / %d", noticeRows, count)
	}
	for range len(rows) {
		s.ui.RouteMouseDown(605, 302, 0)
		s.ui.RouteMouseUp(605, 302, 0)
	}
	if s.State.GuildTopLine != len(rows)-count || rows[s.State.GuildTopLine+count-1] != s.State.GuildMembers[0] {
		t.Fatalf("向下滚动未停在成员末行：%d", s.State.GuildTopLine)
	}
	s.ui.RouteMouseDown(605, 250, 0)
	s.ui.RouteMouseUp(605, 250, 0)
	if s.State.GuildTopLine != len(rows)-count-3 {
		t.Fatalf("向上滚动未回退三行：%d", s.State.GuildTopLine)
	}
}

// TestLongGroupListScroll 验证超长名单可滚到底，且滚轮归顶层面板。
func TestLongGroupListScroll(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.State.ShowGroupDlg, s.State.ShowGuild = true, true
	s.State.GroupMembers = make([]string, 20)
	s.State.GuildMembers = make([]string, 40)
	s.syncGuildWindows()
	group := s.hudGroup
	s.OnMouseMove(float64(group.AbsX()+44), float64(group.AbsY()+100))
	s.OnScroll(0, -20)
	height, count, last := s.groupMemberRows()
	if height != 16 || count != 6 || last != 4 || s.groupTopRow != last || s.State.GuildTopLine != 0 {
		t.Fatalf("组队名单行高=%d 可见行=%d 最后起始行=%d 当前行=%d 行会起始行=%d", height, count, last, s.groupTopRow, s.State.GuildTopLine)
	}
	s.State.GroupMembers = s.State.GroupMembers[:2]
	s.OnScroll(0, 1)
	if s.groupTopRow != 0 {
		t.Fatal("名单缩短后未回到首行")
	}
	s.State.ShowGroupDlg = false
	s.syncGuildWindows()
	s.OnScroll(0, -3)
	if s.State.GuildTopLine != 3 {
		t.Fatal("露出的行会正文未收到滚轮")
	}
}
