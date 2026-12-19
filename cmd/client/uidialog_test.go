// 本文件验证游戏内提示框的换行和点击区域。
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/guozi9999/marfago/internal/engine"
	"github.com/guozi9999/marfago/internal/wil"
)

// TestSmallDialogTextAndButton 验证交易取消提示能完整换行，且底部按钮可点击。
func TestSmallDialogTextAndButton(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	const msg = "交易被取消. 要确实交易需要双方都确认."
	result := MrNone
	d := showDialog(s, DlgSmall, msg, []ModalResult{MrOk}, false, func(mr ModalResult, _ string) { result = mr })
	if len(d.msgLines) < 2 || strings.Join(d.msgLines, "") != msg {
		t.Fatalf("提示换行丢字或未换行: %q", d.msgLines)
	}
	btn := d.win.Children[0]
	message := dialogMsgLayout[DlgSmall]
	for _, line := range d.msgLines {
		if utf8.RuneCountInString(line)*12 > d.win.Width-2*message.lx {
			t.Errorf("提示行超出窗口: %q", line)
		}
	}
	if message.ly+14*len(d.msgLines) >= btn.Top || btn.Top+btn.Height > d.win.Height || btn.Left != (d.win.Width-btn.Width)/2 {
		t.Fatal("小提示框的按钮位置与正文或边框重叠")
	}
	x, y := btn.AbsX()+btn.Width/2, btn.AbsY()+btn.Height/2
	s.ui.RouteMouseDown(x, y, 0)
	s.ui.RouteMouseUp(x, y, 0)
	if result != MrOk || s.ui.Modal != nil {
		t.Fatal("点击确定未关闭提示框")
	}
}

// TestLongSmallDialogUsesNormalBackground 验证小框正文放不下时使用标准背景。
func TestLongSmallDialogUsesNormalBackground(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	d := showDialog(s, DlgSmall, strings.Repeat("交易提示", 14), []ModalResult{MrOk}, false, nil)
	if d.win.Width != 452 || d.win.Children[0].Top != dialogButtonLayout[DlgNormal].ly {
		t.Fatal("长消息未切换到标准提示框")
	}
}

// TestLongDialogPageNavigation 验证可通过点击读完所有正文，且分页区在输入框前。
func TestLongDialogPageNavigation(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	d := showDialog(s, DlgNormal, strings.Repeat("中文测试", 30), []ModalResult{MrOk}, true, nil)
	prev, next := d.win.Children[2], d.win.Children[3]
	if prev.Top+prev.Height > d.edit.Ctrl.Top || next.Top+next.Height > d.edit.Ctrl.Top {
		t.Fatal("导航区与输入框重叠")
	}
	lines := []string{"一", "二", "三", "四", "五"}
	win := NewUIControl("test", KindWindow)
	win.Width = 200
	page := addDialogPages(win, nil, nil, lines, 10, 60, 14)
	var read []string
	first := append([]string(nil), page()...)
	for range 3 {
		read = append(read, page()...)
		win.Children[1].OnClick(win.Children[1], 0, 0)
	}
	if got := page(); len(got) != 1 || got[0] != "五" {
		t.Fatalf("末页继续翻页后显示 %v", got)
	}
	win.Children[0].OnClick(win.Children[0], 0, 0)
	win.Children[0].OnClick(win.Children[0], 0, 0)
	if strings.Join(page(), "") != strings.Join(first, "") {
		t.Fatal("上一页无法返回首页")
	}
	if strings.Join(read, "") != strings.Join(lines, "") {
		t.Fatalf("分页阅读结果为 %v", read)
	}
}

// TestNoticePaginationAndConfirm 检查长公告的按钮间距、翻页和确认命中。
func TestNoticePaginationAndConfirm(t *testing.T) {
	resources := &engine.ResourceManager{}
	path := filepath.Join("..", "..", "asset", "client", "Data", "Prguse.wil")
	if _, err := os.Stat(path); err == nil {
		file, err := wil.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		resources.Prguse = file
	}
	s := NewNoticeScene(nil, resources, nil)
	s.Open()
	defer s.Close()
	count := 0
	s.SetNotice(strings.Repeat("长公告分页测试内容。", 60), func() { count++ })
	win := s.dlg
	if len(win.Children) != 3 {
		t.Fatalf("长公告应显示两个页键和确认键，得到 %d", len(win.Children))
	}
	prev, next, ok := win.Children[0], win.Children[1], win.Children[2]
	if ok.Left != (win.Width-ok.Width)/2 || ok.Top+ok.Height != win.Height-20 {
		t.Fatal("公告确认键未水平居中或底部留白不符")
	}
	if prev.Top+prev.Height >= ok.Top || next.Top+next.Height >= ok.Top {
		t.Fatal("公告翻页键与确认键重叠")
	}
	for _, button := range []*UIControl{next, prev, ok} {
		x, y := float64(button.AbsX()+button.Width/2), float64(button.AbsY()+button.Height/2)
		s.OnMouse(x, y, 0, 1, 0)
		s.OnMouse(x, y, 0, 0, 0)
		if button != ok && (count != 0 || s.ui.Modal != win) {
			t.Fatal("翻页点击关闭了公告")
		}
	}
	s.OnKey(keyEnter, 1)
	if count != 1 || s.ui.Modal != nil {
		t.Fatalf("公告应只确认一次，实际 %d", count)
	}
}
