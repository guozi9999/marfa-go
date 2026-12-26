// 本文件验证角色状态页的互斥命中和魔法快捷键弹窗。
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guozi9999/marfago/internal/engine"
	"github.com/guozi9999/marfago/internal/protocol"
	"github.com/guozi9999/marfago/internal/wil"
)

// TestStateMagicPageHits 验证装备槽和魔法行切换，以及绑定对话框的按钮边界。
func TestStateMagicPageHits(t *testing.T) {
	res := &engine.ResourceManager{}
	path := filepath.Join("..", "..", "asset", "client", "Data", "Prguse.wil")
	if _, err := os.Stat(path); err == nil {
		res.Prguse, err = wil.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Prguse.Close()
	}
	s := NewPlayScene(nil, res, "")
	assertNoOverlap := func() {
		t.Helper()
		for _, issue := range s.ui.Audit() {
			if issue.Rule == "sibling-overlap" && (strings.Contains(issue.Path, "DStateWin") || issue.Path == "DKeySelDlg") {
				t.Errorf("%s: %s", issue.Path, issue.Msg)
			}
		}
	}
	click := func(c *UIControl, x, y int) {
		t.Helper()
		x, y = c.AbsX()+x, c.AbsY()+y
		if !s.ui.RouteMouseDown(x, y, 0) || !s.ui.RouteMouseUp(x, y, 0) {
			t.Fatalf("点击 %s 的 (%d,%d) 未处理", c.Name, x, y)
		}
	}
	assertNoOverlap()
	s.State.ShowEquip = true
	s.State.Magics = make([]LearnedMagic, 6)
	s.syncStateWindow()
	win := s.hudState
	if s.ui.HoveredControl(win.AbsX()+55, win.AbsY()+75) != s.stateSlotBtns[protocol.UWeapon] {
		t.Fatal("装备页重合点应命中武器槽")
	}
	s.State.StatePage = 3
	s.syncStateWindow()
	assertNoOverlap()
	if s.ui.HoveredControl(win.AbsX()+55, win.AbsY()+75) != s.stateMagBtns[0] {
		t.Fatal("魔法页重合点应命中第一枚魔法图标")
	}
	click(s.statePageDown, 5, 10)
	if s.magicPage != 1 {
		t.Fatal("魔法下箭头未翻到第二页")
	}
	// 从文字区域打开第二页第一行快捷键对话框。
	click(win, 110, 63)
	dlg := s.ui.Modal
	if dlg == nil || dlg.Name != "DKeySelDlg" {
		t.Fatal("点击魔法行文字未打开快捷键窗口")
	}
	assertNoOverlap()
	for _, point := range []struct {
		x, y int
		name string
	}{
		{33, 82, "DKsF"}, {294, 107, "DKsF"}, {298, 82, "DKsNone"},
		{20, 114, "DKsConF"}, {214, 145, "DKsConF"},
		{220, 129, "DKsOk"}, {299, 162, "DKsOk"},
	} {
		s.ui.RouteMouseDown(dlg.AbsX()+point.x, dlg.AbsY()+point.y, 0)
		got := s.ui.Capture
		s.ui.RouteMouseUp(dlg.AbsX()+1, dlg.AbsY()+1, 0)
		if got == nil || got.Name != point.name {
			t.Errorf("快捷键窗口 (%d,%d) 命中 %s，期望 %s", point.x, point.y, debugCtlName(got), point.name)
		}
	}
	click(dlg, 280, 96) // F8
	if s.State.Magics[5].Key != 0 || s.ui.Modal != dlg {
		t.Fatal("预选按键不应直接绑定或关闭弹窗")
	}
	click(dlg, 260, 145)
	if s.State.Magics[5].Key != '8' || s.ui.Modal != nil {
		t.Fatal("确认后应仅绑定第二页第一行的 F8")
	}
	click(s.stateMagBtns[0], 15, 16)
	dlg = s.ui.Modal
	if dlg == nil {
		t.Fatal("点击魔法图标未打开快捷键窗口")
	}
	click(dlg, 190, 138) // Ctrl+F8
	sent := false
	s.SetSendMagicKey(func(_, _ int) { sent = true })
	if !s.ui.RouteKeyDown(keyEscape) || s.ui.Modal != nil || s.ui.Focused == dlg || sent || s.State.Magics[5].Key != '8' {
		t.Fatal("Esc 应关闭弹窗并保留已有绑定")
	}
	click(s.stateMagBtns[0], 15, 16)
	dlg = s.ui.Modal
	if dlg == nil {
		t.Fatal("重新打开快捷键窗口失败")
	}
	click(dlg, 190, 138) // Ctrl+F8
	click(dlg, 260, 145)
	if s.State.Magics[5].Key != 'L' || s.ui.Modal != nil {
		t.Fatal("Ctrl+F8 未正确绑定")
	}
	click(s.stateMagBtns[0], 15, 16)
	dlg = s.ui.Modal
	if dlg == nil {
		t.Fatal("重新打开快捷键窗口失败")
	}
	click(dlg, 318, 96) // None
	click(dlg, 260, 145)
	if s.State.Magics[5].Key != 0 || s.ui.Modal != nil {
		t.Fatal("None 未正确清除绑定")
	}
	click(s.statePageUp, 5, 10)
	if s.magicPage != 0 {
		t.Fatal("魔法上箭头未回到第一页")
	}
}

// TestEquipTooltipFollowsPointer 验证移动状态窗后的装备提示坐标及空槽清理。
func TestEquipTooltipFollowsPointer(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.State.ShowEquip = true
	s.syncStateWindow()
	s.hudState.Left, s.hudState.Top = 300, 70
	s.State.ItemDefs[1] = &ClientItemDef{Name: "测试戒指", StdMode: 22}
	s.State.UseItems[protocol.URingL] = &protocol.UserItem{WIndex: 1}
	ring := s.stateSlotBtns[protocol.URingL]
	x, y := ring.AbsX()+8, ring.AbsY()+8
	s.OnMouseMove(float64(x), float64(y))
	if !s.tooltip.visible || s.tooltip.x != x || s.tooltip.y != y {
		t.Fatalf("装备提示可见=%v，锚点 (%d,%d)，期望 (%d,%d)", s.tooltip.visible, s.tooltip.x, s.tooltip.y, x, y)
	}
	empty := s.stateSlotBtns[protocol.URingR]
	s.OnMouseMove(float64(empty.AbsX()+8), float64(empty.AbsY()+8))
	if s.tooltip.visible {
		t.Fatal("移动到空装备槽后仍显示上一件装备的提示")
	}
}

// TestInspectHoverUsesPanelCoordinates 验证查看他人面板按可见槽位显示提示。
func TestInspectHoverUsesPanelCoordinates(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.showInspect = true
	s.syncAbilWindows()
	panel := s.hudInspect
	s.State.ItemDefs[1] = &ClientItemDef{Name: "古铜戒指", StdMode: 22}
	s.inspectItems[protocol.URingL] = &protocol.UserItem{WIndex: 1}
	s.OnMouseMove(float64(panel.AbsX()+180), float64(panel.AbsY()+230))
	if !s.tooltip.visible || !strings.Contains(s.tooltip.lines[0], "古铜戒指") {
		t.Fatal("悬停查看面板的左戒指槽未显示物品提示")
	}
	s.OnMouseMove(float64(panel.AbsX()+54), float64(panel.AbsY()+230))
	if s.tooltip.visible {
		t.Fatal("查看面板空槽残留上一件物品提示")
	}
	for _, point := range [][2]int{{16, 49}, {28, 234}} {
		s.showInspect = true
		s.syncAbilWindows()
		x, y := panel.AbsX()+point[0], panel.AbsY()+point[1]
		s.ui.RouteMouseDown(x, y, 0)
		s.ui.RouteMouseUp(x, y, 0)
		if s.showInspect {
			t.Fatalf("点击查看面板红叉 %v 未关闭", point)
		}
	}
}

// TestExtendedFourSlotLayoutAndIconFit 验证四格装备与上排装备列齐平，以及超尺寸图标等比缩放不溢出。
func TestExtendedFourSlotLayoutAndIconFit(t *testing.T) {
	wantX := [4]int{43, 85, 127, 169}
	wantSlots := [4]int{protocol.UBujuk, protocol.UBelt, protocol.UBoots, protocol.UCharm}
	checkList := func(name string, list []stateSlotDef) {
		t.Helper()
		bySlot := map[int]stateSlotDef{}
		for _, d := range list {
			bySlot[d.slot] = d
		}
		for i, slot := range wantSlots {
			d := bySlot[slot]
			if d.x != wantX[i] || d.y != 278 || d.w != 34 || d.h != 30 {
				t.Errorf("%s 槽位 %d 布局 = (%d,%d %dx%d)，期望 (%d,278 34x30)", name, slot, d.x, d.y, d.w, d.h, wantX[i])
			}
		}
	}
	checkList("stateSlots", stateSlots)
	checkList("inspectSlots", inspectSlots)

	// 正常图标保持 1:1 居中，超框图标等比缩小到内框 (30x26) 内。
	dx, dy, dw, dh := fitEquipSlotIcon(34, 30, 24, 22, 2)
	if dx != 5 || dy != 4 || dw != 24 || dh != 22 {
		t.Fatalf("正常图标定位 = (%.0f,%.0f %.0fx%.0f)，期望 (5,4 24x22)", dx, dy, dw, dh)
	}
	dx, dy, dw, dh = fitEquipSlotIcon(34, 30, 52, 52, 2)
	if dw > 30 || dh > 26 || dw != dh || dx < 2 || dy < 2 {
		t.Fatalf("超框图标未等比收敛到槽内框: (%.0f,%.0f %.0fx%.0f)", dx, dy, dw, dh)
	}
}
