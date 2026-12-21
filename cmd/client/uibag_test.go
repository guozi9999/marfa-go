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

// 验证腰带引用的物品仍显示在背包中，且可正常悬停查看。
func TestBeltItemVisibleInBag(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.State.ShowBag = true
	s.syncBagWindow()
	item := &BagItem{MakeIndex: 50}
	s.State.BagItems[0] = item
	s.State.BeltItems[0] = item
	x, y := s.hudBag.AbsX()+25, s.hudBag.AbsY()+20
	s.OnMouseMove(float64(x), float64(y))
	if s.bagHoverItem != item || !s.tooltip.visible {
		t.Fatal("腰带中的物品在背包格内应可悬停")
	}
	s.ui.RouteMouseDown(x, y, 0)
	s.ui.RouteMouseUp(x, y, 0)
	if !s.itemMove.Moving || s.State.BagItems[0] != nil {
		t.Fatal("腰带中的物品应可从背包格拿起")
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
