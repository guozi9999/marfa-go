// 本文件验证客户端控件布局和鼠标命中。
package main

// 布局快照 + 命中断言 — headless (无 GLFW/GL/资源依赖):
//
//  1. 快照: 各场景建树后 dump DebugTree 与 testdata/*.snap 比对,
//     防结构与坐标回归。故意调整布局后跑 -update 重生成基线
//     (在提交说明里解释原因)。
//  2. 命中断言: 按钮中心必须命中自己、间隙不得命中、网格裁剪区外
//     不得命中 — 机器判定 "点得到/点得准", 不靠人眼。
//
// 注意: nil 资源走回退尺寸, 快照记录的是回退布局; 真实资源下的
// 尺寸/偏移问题由 ui audit (size-override/img-offset) 与 Delphi
// 真值对照 (uidelphi_test.go) 覆盖, 三者互补。

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/guozi9999/marfago/internal/engine"
	"github.com/guozi9999/marfago/internal/protocol"
)

var updateSnaps = flag.Bool("update", false, "重新生成 UI 布局快照 (go test ./cmd/client/ -update)")

func snapCheck(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *updateSnaps {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("快照已更新: %s", path)
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("快照 %s 缺失: 请先运行 go test ./cmd/client/ -update (%v)", path, err)
	}
	if string(want) == got {
		return
	}
	wl := strings.Split(string(want), "\n")
	gl := strings.Split(got, "\n")
	n := max(len(gl), len(wl))
	var sb strings.Builder
	shown := 0
	for i := 0; i < n && shown < 20; i++ {
		w, g := "", ""
		if i < len(wl) {
			w = wl[i]
		}
		if i < len(gl) {
			g = gl[i]
		}
		if w != g {
			fmt.Fprintf(&sb, "  行%d:\n    基线: %s\n    实际: %s\n", i+1, w, g)
			shown++
		}
	}
	t.Errorf("布局快照 %s 变化 (故意调整请用 -update 重生成并说明原因), want %d 行 got %d 行:\n%s",
		name, len(wl), len(gl), sb.String())
}

// newTestText 构造 headless TextRenderer (gl=nil 只存指针不解引用;
// 需要系统字体, 缺失时跳过依赖它的场景快照)。
func newTestText(t *testing.T) *engine.TextRenderer {
	t.Helper()
	tr, err := engine.NewTextRenderer(nil, "", 9)
	if err != nil {
		t.Skipf("无法 headless 构造 TextRenderer (缺系统字体?): %v", err)
	}
	return tr
}

func TestPlaySceneLayoutSnapshot(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	snapCheck(t, "play_layout.snap", s.ui.DebugTree(99))
}

func TestLoginSceneLayoutSnapshot(t *testing.T) {
	tr := newTestText(t)
	s := NewLoginScene(nil, &engine.ResourceManager{}, tr)
	s.ui = NewUIManager(nil, s.resources, s.textSmall)
	s.buildLoginUI()
	snapCheck(t, "login_layout.snap", s.ui.DebugTree(99))
}

func TestSelectChrSceneLayoutSnapshot(t *testing.T) {
	tr := newTestText(t)
	s := NewSelectChrScene(nil, &engine.ResourceManager{}, tr)
	s.ui = NewUIManager(nil, s.resources, s.text)
	s.buildUI()
	snapCheck(t, "selectchr_layout.snap", s.ui.DebugTree(99))
}

// TestCreateChrPanelHits 验证两个槽位的建角面板及底图按钮边缘命中。
func TestCreateChrPanelHits(t *testing.T) {
	for _, slot := range []int{0, 1} {
		s := NewSelectChrScene(nil, &engine.ResourceManager{}, nil)
		s.ui = NewUIManager(nil, s.resources, nil)
		s.buildUI()
		s.Characters[0].Valid = slot == 1
		s.startCreate()
		s.syncUI()
		panel := s.createPanel
		if s.createIndex != slot || panel.Top+panel.Height >= int(selButtonAreas[0].Y) {
			t.Fatalf("槽位 %d 的建角面板位置错误", slot)
		}
		click := func(x, y int) {
			s.ui.RouteMouseDown(panel.AbsX()+x, panel.AbsY()+y, 0)
			s.ui.RouteMouseUp(panel.AbsX()+x, panel.AbsY()+y, 0)
		}
		click(242, 51)
		if s.createMode {
			t.Fatal("点击红叉左下侧未关闭建角面板")
		}
		s.startCreate()
		s.syncUI()
		s.editName.Text = "建角测试"
		click(154, 173)
		click(154, 246)
		created := false
		s.SetNewChrFunc(func(name string, hair, job, sex int) {
			created = name == "建角测试" && job == 2 && sex == 1
		})
		click(183, 375)
		if created || !s.createMode {
			t.Fatal("点击提交按钮右侧空白不应提交")
		}
		click(135, 390)
		if !created || s.createMode {
			t.Fatal("点击提交按钮下沿未提交当前职业和性别")
		}
	}
}

// TestSelectChrAdjacentButtons 验证创建与删除的相邻行各自命中对应按钮。
func TestSelectChrAdjacentButtons(t *testing.T) {
	s := NewSelectChrScene(nil, &engine.ResourceManager{}, nil)
	s.ui = NewUIManager(nil, s.resources, nil)
	s.buildUI()
	s.Characters[0] = CharacterSlot{Name: "角色", Valid: true}
	s.Selected = 0
	click := func(x, y int) {
		s.ui.RouteMouseDown(x, y, 0)
		s.ui.RouteMouseUp(x, y, 0)
	}
	if s.mainButtons[3].InRange(ClassicLeft+400, ClassicTop+506) || !s.mainButtons[4].InRange(ClassicLeft+400, ClassicTop+506) {
		t.Fatal("相邻行应只落在删除区域")
	}
	click(ClassicLeft+400, ClassicTop+505)
	if !s.createMode || s.deleteConfirm {
		t.Fatal("创建区域最后一行未打开创建窗口")
	}
	s.createMode = false
	s.syncUI()
	click(ClassicLeft+400, ClassicTop+506)
	if !s.deleteConfirm || s.createMode {
		t.Fatal("删除区域首行未打开删除确认窗口")
	}
	s.syncUI()
	s.SetDelChrFunc(func(string) { t.Fatal("点击取消不应提交删除") })
	click(ClassicLeft+455, ClassicTop+353)
	if s.deleteConfirm {
		t.Fatal("点击居中的取消按钮未关闭删除确认窗口")
	}
}

// TestEditVisibleStart 验证窄输入框用像素宽度保留行尾，且不截断汉字。
func TestEditVisibleStart(t *testing.T) {
	measure := func(r rune) int {
		if r > 127 {
			return 12
		}
		return 6
	}
	const text = "备注abc输入"
	for width, want := range map[int]string{66: text, 42: "abc输入", 13: "入", 11: ""} {
		if got := text[editVisibleStart(text, width, measure):]; got != want {
			t.Errorf("宽度 %d 显示 %q，预期 %q", width, got, want)
		}
	}
}

// --- 命中断言 ---

func collectVisibleButtons(c *UIControl, out *[]*UIControl) {
	if c.Visible && c.Kind == KindButton && !c.Background {
		*out = append(*out, c)
	}
	for _, ch := range c.Children {
		collectVisibleButtons(ch, out)
	}
}

// overlapsSibling 判断按钮是否与同级可见按钮矩形相交。
// 回退尺寸下部分按钮人为重叠 (真实图素更窄), 这类重叠由
// ui audit 的 sibling-overlap 规则负责, 命中断言跳过。
func overlapsSibling(b *UIControl) bool {
	if b.Parent == nil {
		return false
	}
	w, h := b.effectiveSize()
	for _, s := range b.Parent.Children {
		if s == b || s.Kind != KindButton || !s.Visible || s.Background {
			continue
		}
		sw, sh := s.effectiveSize()
		if b.Left < s.Left+sw && s.Left < b.Left+w && b.Top < s.Top+sh && s.Top < b.Top+h {
			return true
		}
	}
	return false
}

// TestStatePanelReferenceHits 校验左侧翻页、关闭和右上角的装备命中。
func TestStatePanelReferenceHits(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.State.ShowEquip = true
	s.syncStateWindow()
	for _, point := range []struct {
		x, y int
		name string
	}{
		{ScreenWidth - 215, 49, "DCloseState"},
		{ScreenWidth - 214, 139, "DPrevState"},
		{ScreenWidth - 214, 200, "DNextState"},
	} {
		if control := s.ui.HoveredControl(point.x, point.y); control == nil || control.Name != point.name {
			t.Fatalf("点位 (%d,%d) 命中 %s，期望 %s", point.x, point.y, debugCtlName(control), point.name)
		}
	}
	if got := s.ui.HoveredControl(ScreenWidth-50, 100); got != s.stateSlotBtns[protocol.UNecklace] {
		t.Fatalf("项链槽命中 %s", debugCtlName(got))
	}
	if !s.ui.RouteMouseDown(ScreenWidth-214, 200, 0) || !s.ui.RouteMouseUp(ScreenWidth-214, 200, 0) || s.State.StatePage != 1 {
		t.Fatal("点击左侧下箭头应翻到属性页")
	}
	s.syncStateWindow()
	if s.stateSlotBtns[protocol.UNecklace].Visible {
		t.Fatal("属性页应隐藏装备槽")
	}
	if !s.ui.RouteMouseDown(ScreenWidth-215, 49, 0) || !s.ui.RouteMouseUp(ScreenWidth-215, 49, 0) || s.State.ShowEquip {
		t.Fatal("点击左上角关闭按钮应隐藏面板")
	}
}

// TestPlaySceneHitAssertions 逐面板验证命中: 每次只显示一个顶层面板
// (与实际游玩时一次只开一个面板一致), 其内每个无重叠按钮的中心点
// 必须命中自己。
func TestPlaySceneHitAssertions(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	ui := s.ui

	tops := append([]*UIControl{}, ui.Root.Children...)
	if len(tops) == 0 {
		t.Fatal("Root 下无顶层面板")
	}
	checked := 0
	for _, p := range tops {
		for _, q := range tops {
			q.Visible = q == p
		}
		var btns []*UIControl
		collectVisibleButtons(p, &btns)
		for _, b := range btns {
			if overlapsSibling(b) {
				continue
			}
			w, h := b.effectiveSize()
			if w <= 0 || h <= 0 {
				continue
			}
			cx, cy := b.AbsX()+w/2, b.AbsY()+h/2
			if got := ui.HoveredControl(cx, cy); got != b {
				t.Errorf("面板 %s: 按钮 %s 中心 (%d,%d) 命中 %s, 期望命中自己 (矩形 [%d,%d %dx%d])",
					p.Name, b.DebugPath(), cx, cy, debugCtlName(got), b.AbsX(), b.AbsY(), w, h)
			}
			checked++
		}
	}
	if checked == 0 {
		t.Fatal("没有执行任何按钮命中断言")
	}
	t.Logf("按钮中心命中断言: %d 个", checked)

	// showOnly 只保留指定名字的顶层面板可见 (还原真实游玩时
	// 一次只开一个面板的状态), 供后续点位断言使用。
	showOnly := func(name string) {
		for _, q := range tops {
			q.Visible = q.Name == name
		}
	}

	// 腰带相邻格间隙中点不得命中任何控件 (防格子命中区外溢)。
	showOnly("DBottom")
	// 圆按钮外环与中心共用命中，贴图外的透明角落不接收按钮事件。
	for _, point := range []struct {
		x, y int
		name string
	}{
		{655, 403, "DMyState"}, {694, 384, "DMyBag"},
		{734, 364, "DMyMagic"}, {776, 353, "DOption"},
		{391, 459, "DBotFriend"},
	} {
		point.x += ClassicLeft
		point.y += ScreenHeight - ClassicHeight
		got := ui.HoveredControl(point.x, point.y)
		if got == nil || got.Name != point.name {
			t.Errorf("底栏 (%d,%d) 命中 %s，期望 %s", point.x, point.y, debugCtlName(got), point.name)
		}
	}
	if got := ui.HoveredControl(ClassicLeft+635, ScreenHeight-199); got != nil {
		t.Errorf("圆钮透明角落命中 %s", got.Name)
	}
	ui.RouteMouseDown(ClassicLeft+391, ScreenHeight-141, 0)
	ui.RouteMouseUp(ClassicLeft+391, ScreenHeight-141, 0)
	if !s.State.ShowFriend {
		t.Error("好友按钮未打开好友面板")
	}
	var belts []*UIControl
	var walk func(c *UIControl)
	walk = func(c *UIControl) {
		if c.Name == "DBelt" && c.Kind == KindButton {
			belts = append(belts, c)
		}
		for _, ch := range c.Children {
			walk(ch)
		}
	}
	walk(ui.Root)
	sort.Slice(belts, func(i, j int) bool { return belts[i].AbsX() < belts[j].AbsX() })
	if len(belts) != 6 {
		t.Fatalf("腰带格数量 = %d, want 6", len(belts))
	}
	for i := 0; i+1 < len(belts); i++ {
		a, b := belts[i], belts[i+1]
		aw, ah := a.effectiveSize()
		gap := b.AbsX() - (a.AbsX() + aw)
		if gap < 2 {
			continue
		}
		px := a.AbsX() + aw + gap/2
		py := a.AbsY() + ah/2
		if got := ui.HoveredControl(px, py); got != nil {
			t.Errorf("腰带格 %d/%d 间隙点 (%d,%d) 命中 %s, 期望无命中", i, i+1, px, py, got.Name)
		}
	}

	// 背包六排格线与命中区一致。
	showOnly("DItemBag")
	var grid *UIControl
	var findGrid func(c *UIControl)
	findGrid = func(c *UIControl) {
		if c.Name == "DItemGrid" && c.Kind == KindGrid {
			grid = c
			return
		}
		for _, ch := range c.Children {
			findGrid(ch)
		}
	}
	findGrid(ui.Root)
	if grid == nil {
		t.Fatal("未找到 DItemGrid")
	}
	gw, gh := grid.effectiveSize()
	if gw != 288 || gh != 192 {
		t.Fatalf("DItemGrid 点击区 = %dx%d, want 288x192", gw, gh)
	}
	inX, inY := grid.AbsX()+5*grid.ColWidth+18, grid.AbsY()+5*grid.RowHeight+16
	if got := ui.HoveredControl(inX, inY); got != grid {
		t.Errorf("网格内点 (%d,%d) 命中 %s, 期望 DItemGrid", inX, inY, debugCtlName(got))
	}
	outX, outY := grid.AbsX()+5, grid.AbsY()+gh+5
	if got := ui.HoveredControl(outX, outY); got == grid {
		t.Errorf("网格外点 (%d,%d) 仍命中 DItemGrid", outX, outY)
	}

	// 十周年组队底图内的可见按钮须对应各自的操作区域。
	showOnly("DGroupDlg")
	group := s.hudGroup
	for _, point := range []struct {
		x, y int
		name string
	}{
		{268, 10, "DGrpDlgClose"}, {28, 27, "DGrpAllowGroup"},
		{56, 211, "DGrpCreate"}, {131, 211, "DGrpAddMem"}, {206, 211, "DGrpDelMem"},
	} {
		got := ui.HoveredControl(group.AbsX()+point.x, group.AbsY()+point.y)
		if got == nil || got.Name != point.name {
			t.Errorf("组队底图 (%d,%d) 命中 %s，期望 %s", point.x, point.y, debugCtlName(got), point.name)
		}
	}
	// 原先绘错的按钮位置不再响应点击。
	for _, point := range [][2]int{{304, 30}, {82, 264}, {159, 264}, {238, 264}} {
		if got := ui.HoveredControl(group.AbsX()+point[0], group.AbsY()+point[1]); got != nil {
			t.Errorf("组队底图外 %v 仍命中 %s", point, debugCtlName(got))
		}
	}
	s.State.ShowGroupDlg = true
	allowX, allowY := group.AbsX()+28, group.AbsY()+27
	allowBefore := s.State.AllowGroup
	ui.RouteMouseDown(allowX, allowY, 0)
	ui.RouteMouseUp(allowX, allowY, 0)
	if s.State.AllowGroup == allowBefore {
		t.Error("点击复选框未切换允许组队")
	}
	closeX, closeY := group.AbsX()+268, group.AbsY()+10
	ui.RouteMouseDown(closeX, closeY, 0)
	ui.RouteMouseUp(closeX, closeY, 0)
	if s.State.ShowGroupDlg {
		t.Error("点击组队窗口关闭键未关闭")
	}

	// 左上角空白区不得命中任何控件 (仅底栏的真实初始状态)。
	showOnly("DBottom")
	if got := ui.HoveredControl(10, 10); got != nil {
		t.Errorf("空白点 (10,10) 命中 %s, 期望无命中", got.Name)
	}
}

// TestVisibleInputTail 验证聊天输入超宽时保留光标附近的完整字符和预编辑内容。
func TestVisibleInputTail(t *testing.T) {
	measure := func(r rune) int {
		if r > 127 {
			return 12
		}
		return 6
	}
	for _, tc := range []struct {
		name, input, preedit   string
		width                  int
		wantInput, wantPreedit string
	}{
		{"短输入", "聊天", "pin", 42, "聊天", "pin"},
		{"长中文输入", "一二三四", "pin", 42, "三四", "pin"},
		{"预编辑也超宽", "聊天", "拼音pin", 24, "", "pin"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input, preedit := visibleInputTail(tc.input, tc.preedit, tc.width, measure)
			if input != tc.wantInput || preedit != tc.wantPreedit {
				t.Fatalf("显示输入 %q，预编辑 %q，期望 %q 和 %q", input, preedit, tc.wantInput, tc.wantPreedit)
			}
		})
	}
}

func TestBottomChatHit(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.AddChatMessage("甲: 第一行")
	s.AddChatMessage("乙: 第二行")
	s.ui.RouteMouseDown(330, 655, 0)
	if !s.chatMode || s.chatInput != "/乙 " {
		t.Fatalf("底栏第二行未正确选中私聊对象: %q", s.chatInput)
	}
}
