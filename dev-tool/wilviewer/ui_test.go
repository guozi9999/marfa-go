// 本文件测试 WIL 查看器的预览滚轮区域和事件顺序。
package main

import (
	"testing"

	ig "github.com/AllenDang/cimgui-go/imgui"

	"github.com/guozi9999/marfago/internal/wil"
)

// TestCrossPanelWheelRouting 验证直接跨入网格的首个滚轮事件与预览事件分别排队。
func TestCrossPanelWheelRouting(t *testing.T) {
	state := UIState{WILFile: &wil.File{}, previewMin: ig.Vec2{X: 700, Y: 300}, previewMax: ig.Vec2{X: 990, Y: 620}}
	if !state.queueWheel(800, 400, 1, 1000, 640) || !state.queueWheel(400, 400, -2, 1000, 640) {
		t.Fatal("预览或网格滚轮被丢弃")
	}
	if state.queueWheel(249, 400, -1, 1000, 640) || state.queueWheel(680, 400, -1, 1000, 640) || state.queueWheel(400, 640, -1, 1000, 640) {
		t.Fatal("网格接收了边界之外的滚轮")
	}
	if state.gridWheel != -2 || len(state.previewWheel) != 1 || state.previewWheel[0].delta != 1 {
		t.Fatalf("跨栏滚轮分流错误：网格 %v，预览 %+v", state.gridWheel, state.previewWheel)
	}
}

// TestPreviewWheelRouting 确认跨栏连续滚动时，仅预览内容区的事件进入缩放队列。
func TestPreviewWheelRouting(t *testing.T) {
	state := UIState{previewMin: ig.Vec2{X: 100, Y: 80}, previewMax: ig.Vec2{X: 300, Y: 400}}
	if !state.queuePreviewWheel(150, 160, 1) || state.queuePreviewWheel(99, 160, -1) ||
		state.queuePreviewWheel(150, 79, -1) || state.queuePreviewWheel(300, 160, -1) ||
		state.queuePreviewWheel(150, 400, -1) || state.queuePreviewWheel(150, 160, 0) ||
		!state.queuePreviewWheel(100, 80, -2) {
		t.Fatal("预览滚轮分流结果不正确")
	}
	events := state.previewWheel
	if len(events) != 2 || events[0] != (previewWheelEvent{x: 150, y: 160, delta: 1}) ||
		events[1] != (previewWheelEvent{x: 100, y: 80, delta: -2}) {
		t.Fatalf("未保留预览滚轮坐标和顺序: %+v", events)
	}
}
