// 本文件验证交易窗口的金币圆槽、物品网格与底图按钮的鼠标命中。
package main

import (
	"strings"
	"testing"

	"github.com/guozi9999/marfago/internal/engine"
)

// TestDealPanelClicks 验证金币输入、交易确认和红叉取消走各自的路由。
func TestDealPanelClicks(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.State.InDeal = true
	s.State.Gold = 100
	s.syncDealWindows()
	own, remote := s.hudDealOwn, s.hudDealRemote
	if own.AbsY() < remote.AbsY()+remote.Height {
		t.Fatal("双方交易面板的命中区重叠")
	}
	click := func(x, y int) {
		t.Helper()
		x += own.AbsX()
		y += own.AbsY()
		if !s.ui.RouteMouseDown(x, y, 0) || !s.ui.RouteMouseUp(x, y, 0) {
			t.Fatalf("交易面板未接收点击 (%d,%d)", x, y)
		}
	}
	var offered, confirmed, canceled int
	s.sendDealChgGold = func(amount int) { offered = amount }
	s.sendDealEnd = func() { confirmed++ }
	s.sendDealCancel = func() { canceled++ }
	confirmAmount := func() {
		t.Helper()
		if s.ui.Modal == nil {
			t.Fatal("未打开金币输入框")
		}
		s.ui.RouteChar('4')
		s.ui.RouteChar('2')
		s.ui.RouteKeyDown(keyEnter)
		if offered != 42 || s.ui.Modal != nil {
			t.Fatalf("金币输入结果为 %d", offered)
		}
	}
	click(8, 149) // 圆槽内、金币图标外
	confirmAmount()

	s.dealActionTick = 0
	offered = 0
	s.itemMove.Moving, s.itemMove.Index = true, moveIdxBagGold
	click(26, 65) // 手持金币点物品格，应打开同一个数量框
	confirmAmount()

	s.dealActionTick = 0
	click(154, 125)
	if confirmed != 1 || canceled != 0 {
		t.Fatal("交易标记的外圈未命中确认键")
	}
	s.dealActionTick = 0
	click(227, 51)
	if confirmed != 1 || canceled != 1 || s.State.InDeal {
		t.Fatal("红叉未独立取消交易")
	}
}

// TestDealItemHints 验证场景鼠标路由下双方交易槽的提示与对方栏只读。
func TestDealItemHints(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.State.InDeal = true
	s.syncDealWindows()
	s.State.DealItems[0] = &BagItem{Def: &ClientItemDef{Name: "己方物品"}}
	s.State.DealRemoteItems[9] = &BagItem{Def: &ClientItemDef{Name: "对方物品"}}
	own, remote := s.hudDealOwn, s.hudDealRemote
	// 检查最终布局的首格，并移动对方窗口验证末格坐标随窗口更新。
	x, y := own.AbsX()+39, own.AbsY()+72
	s.OnMouseMove(float64(x), float64(y))
	if !s.tooltip.visible || !strings.Contains(s.tooltip.lines[0], "己方物品") {
		t.Fatal("己方网格物品提示未保留")
	}
	remote.Left += 20
	x, y = remote.AbsX()+183, remote.AbsY()+105
	s.OnMouseMove(float64(x), float64(y))
	if !s.tooltip.visible || !strings.Contains(s.tooltip.lines[0], "对方物品") {
		t.Fatal("移位后对方网格末格未显示对应物品提示")
	}
	s.OnMouse(float64(x), float64(y), 0, 1, 0)
	s.OnMouse(float64(x), float64(y), 0, 0, 0)
	if s.itemMove.Moving || s.State.DealRemoteItems[9] == nil {
		t.Fatal("点击对方物品改变了只读交易槽")
	}
	s.OnMouseMove(float64(x-36), float64(y))
	if s.tooltip.visible {
		t.Fatal("移到空交易格后残留上一件物品提示")
	}
}
