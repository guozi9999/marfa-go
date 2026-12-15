// 本文件验证地图查看器鼠标事件的视口归属。
package main

import (
	"testing"

	ig "github.com/AllenDang/cimgui-go/imgui"
)

func TestPointerTargetsMap(t *testing.T) {
	state := &UIState{
		menuHeight: 20,

		minimapPos:  ig.NewVec2(60, 90),
		minimapSize: ig.NewVec2(220, 240),
	}
	cases := []struct {
		name string
		x, y float64
		want bool
	}{
		{"main viewport", 500, 400, true},
		{"menu", 500, 10, false},
		{"right panel", 1000, 400, false},
		{"minimap title", 100, 90, false},
		{"minimap body", 200, 200, false},
		{"last minimap column", 279, 200, false},
		{"first column after minimap", 280, 200, true},
		{"viewport below menu", 500, 20, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := state.pointerTargetsMap(tc.x, tc.y, 1280, 800); got != tc.want {
				t.Fatalf("pointerTargetsMap(%v,%v) = %v, want %v", tc.x, tc.y, got, tc.want)
			}
		})
	}
	state.menuOpen = true
	if state.pointerTargetsMap(500, 400, 1280, 800) {
		t.Fatal("菜单打开时主视口不应接收地图鼠标事件")
	}
}
