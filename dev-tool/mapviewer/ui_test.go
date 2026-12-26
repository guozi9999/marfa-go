// 本文件验证地图查看器鼠标事件的视口归属。
package main

import (
	"os"
	"path/filepath"
	"testing"

	ig "github.com/AllenDang/cimgui-go/imgui"
)

func TestCollectMapFiles(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"b.map", "A.MAP", "c.txt", "d.map"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files, idx := collectMapFiles(filepath.Join(dir, "b.map"))
	want := []string{"A.MAP", "b.map", "d.map"}
	if len(files) != len(want) || idx != 1 {
		t.Fatalf("collectMapFiles = %v, idx=%d", files, idx)
	}
	for i, name := range want {
		if filepath.Base(files[i]) != name {
			t.Fatalf("files[%d] = %s, want %s", i, files[i], name)
		}
	}
	if _, idx := collectMapFiles(filepath.Join(dir, "c.txt")); idx != 0 {
		t.Fatalf("非 .map 文件应回退到下标 0，实际 %d", idx)
	}
}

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
