// 本文件验证背包末行物品的悬停、拿起和放回。
package main

import (
	"testing"

	"github.com/guozi9999/marfago/internal/engine"
)

// TestBagLastSlotHits 验证通过末行图标中心可以操作第 46 槽。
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
	s.OnMouseMove(float64(x+36), float64(y)) // 第 47 格超出背包容量
	if s.bagHoverItem != nil || s.tooltip.visible {
		t.Fatal("移到末行无效格后仍显示上一件背包物品的提示")
	}
	s.ui.RouteMouseDown(x, y, 0)
	s.ui.RouteMouseUp(x, y, 0)
	if !s.itemMove.Moving || s.itemMove.Index != 45 || s.State.BagItems[45] != nil {
		t.Fatal("点击末格图标未拿起第 46 槽物品")
	}
	s.ui.RouteMouseDown(x, y, 0)
	s.ui.RouteMouseUp(x, y, 0)
	if s.itemMove.Moving || s.State.BagItems[45] == nil || s.State.BagItems[45].MakeIndex != item.MakeIndex {
		t.Fatal("再次点击未将手持物品放回第 46 槽")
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
