// 本文件验证背包末行物品的悬停、拿起和放回。
package main

import (
	"testing"

	"github.com/guozi9999/marfago/internal/engine"
)

// TestBagLastSlotHits 验证通过末行图标中心可以操作背包最后一格。
func TestBagLastSlotHits(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.State.ShowBag = true
	s.syncBagWindow()
	item := &BagItem{MakeIndex: 46}
	s.State.BagItems[45] = item
	x, y := s.hudBag.AbsX()+217, s.hudBag.AbsY()+189
	s.OnMouseMove(float64(x), float64(y))
	if s.bagHoverItem != item || !s.tooltip.visible {
		t.Fatal("悬停末格图标未显示对应物品提示")
	}
	s.ui.RouteMouseDown(x, y, 0)
	s.ui.RouteMouseUp(x, y, 0)
	if !s.itemMove.Moving || s.itemMove.Index != 45 || s.State.BagItems[45] != nil {
		t.Fatal("点击末格图标未拿起第 46 槽物品")
	}
	s.ui.RouteMouseDown(x+36, y, 0)
	s.ui.RouteMouseUp(x+36, y, 0)
	if s.itemMove.Moving || s.State.BagItems[46] == nil || s.State.BagItems[46].MakeIndex != item.MakeIndex {
		t.Fatal("未将手持物品放入第 47 槽")
	}
	s.ui.RouteMouseDown(x+36, y, 0)
	s.ui.RouteMouseUp(x+36, y, 0)
	s.ui.RouteMouseDown(x+72, y, 0)
	s.ui.RouteMouseUp(x+72, y, 0)
	if s.itemMove.Moving || s.State.BagItems[47] == nil || s.State.BagItems[47].MakeIndex != item.MakeIndex {
		t.Fatal("未将手持物品放入第 48 槽")
	}
}

// TestBeltItemDisjointFromBag 验证 6 格物品栏与 48 格背包互斥，不重叠占格。
func TestBeltItemDisjointFromBag(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.State.ShowBag = true
	s.syncBagWindow()
	redDef := &ClientItemDef{Name: "红药", StdMode: 0}
	blueDef := &ClientItemDef{Name: "蓝药", StdMode: 0}
	swordDef := &ClientItemDef{Name: "木剑", StdMode: 5}
	red := &BagItem{Idx: 1, MakeIndex: 50, Def: redDef}
	blue := &BagItem{Idx: 2, MakeIndex: 51, Def: blueDef}
	sword := &BagItem{Idx: 3, MakeIndex: 52, Def: swordDef}
	s.State.BagItems[0] = red
	s.State.BagItems[1] = blue
	s.State.BagItems[2] = sword

	// 从背包第 1 格拿起红药放到物品栏第 1 格：背包第 1 格应立即空出。
	x0, y0 := s.hudBag.AbsX()+25, s.hudBag.AbsY()+20
	s.ui.RouteMouseDown(x0, y0, 0)
	s.ui.RouteMouseUp(x0, y0, 0)
	s.beltClick(0)
	if s.itemMove.Moving {
		t.Fatal("放入物品栏后不应仍处于手持状态")
	}
	if s.State.BeltItems[0] == nil || s.State.BeltItems[0].MakeIndex != 50 {
		t.Fatal("红药未放入物品栏第 1 格")
	}
	if s.State.BagItems[0] != nil {
		t.Fatal("红药移入物品栏后仍重叠留在背包第 1 格")
	}
	s.OnMouseMove(float64(x0), float64(y0))
	if s.bagHoverItem != nil || s.tooltip.visible {
		t.Fatal("空出的背包第 1 格悬停不应再显示已移入物品栏的物品")
	}

	// 从物品栏拿起并取消，只恢复到物品栏且不会写回背包。
	s.beltClick(0)
	if !s.itemMove.Moving || s.itemMove.FromBelt != 0 || s.State.BeltItems[0] != nil {
		t.Fatal("未能从物品栏第 1 格拿起红药")
	}
	s.itemMove.Cancel(s.State)
	if s.State.BeltItems[0] == nil || s.State.BeltItems[0].MakeIndex != 50 || s.State.BagItems[0] != nil {
		t.Fatal("取消物品栏拖拽时未独立还原到物品栏")
	}

	// 从物品栏拿起红药点背包里的木剑：不应把非消耗品换进物品栏。
	s.beltClick(0)
	s.bagGridSelect(2, 0)
	if !s.itemMove.Moving || s.State.BeltItems[0] != nil || s.State.BagItems[2].MakeIndex != 52 {
		t.Fatal("不应允许把武器从背包换入物品栏")
	}

	// 点背包里的蓝药（消耗品）：红药进背包第 2 格，蓝药进物品栏第 1 格。
	s.bagGridSelect(1, 0)
	if s.itemMove.Moving || s.State.BagItems[1] == nil || s.State.BagItems[1].MakeIndex != 50 ||
		s.State.BeltItems[0] == nil || s.State.BeltItems[0].MakeIndex != 51 {
		t.Fatal("物品栏与背包消耗品互换失败")
	}

	// 从物品栏拿起蓝药放到空背包格 0：物品栏空出，蓝药回到背包第 1 格。
	s.beltClick(0)
	s.bagGridSelect(0, 0)
	if s.itemMove.Moving || s.State.BeltItems[0] != nil || s.State.BagItems[0] == nil || s.State.BagItems[0].MakeIndex != 51 {
		t.Fatal("从物品栏拖回空背包格失败")
	}
}

// TestBagDragSurvivesSync 验证普通背包拖动后，逐帧同步仍保留命中坐标。
func TestBagDragSurvivesSync(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.State.ShowBag = true
	s.syncBagWindow()
	bag := s.hudBag
	// 从网格与按钮之外的背包底框拖动。
	s.ui.RouteMouseDown(120, 270, 0)
	s.ui.RouteMouseMove(320, 350)
	s.syncBagWindow()
	s.ui.RouteMouseUp(320, 350, 0)
	if bag.Left != 200 || bag.Top != 80 {
		t.Fatalf("同步后背包坐标=(%d,%d)，期望 (200,80)", bag.Left, bag.Top)
	}
	item := &BagItem{MakeIndex: 46}
	s.State.BagItems[45] = item
	s.ui.RouteMouseMove(bag.AbsX()+217, bag.AbsY()+189)
	if s.bagHoverItem != item || s.tooltip.x != bag.AbsX()+199 || s.tooltip.y != bag.AbsY()+205 {
		t.Fatal("拖动后末格提示坐标未跟随背包")
	}

	s.State.ShowShop = true
	s.syncMerchantWindows()
	s.syncBagWindow()
	if !bag.Visible || bag.Left+bag.Width != ScreenWidth || bag.Top != 0 || s.tooltip.visible {
		t.Fatal("商店打开后背包未完整停靠在画布右缘，或残留旧提示")
	}
	s.State.InDeal = true
	s.syncBagWindow()
	if bag.Left != 0 || bag.Top != 0 {
		t.Fatal("交易打开后背包未回到左上角")
	}
}
