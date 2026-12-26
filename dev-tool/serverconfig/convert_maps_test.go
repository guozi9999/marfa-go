// 本文件验证地图传送路线的坐标转换。
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestConvertMapRoutes 覆盖两种坐标分隔格式及原配置中的已知笔误。
func TestConvertMapRoutes(t *testing.T) {
	root := t.TempDir()
	input := "0 346,186 -> 0122 11,41\n" +
		"20122 12,43 -> 0 348,188\n" +
		"622 265 36 -> 63 358 365\n" +
		"622 621 40 -> 63 255 369\n" +
		"622 620 41 -> 63 254 370\n" +
		"63 258 366 -> 622 265,38 ; return\n" +
		"63 255 369 -> 622 262 31\n" +
		"63 254 370 -> 622 261 32\n" +
		"2 414,546 -> 0 667,88\n" +
		"2 298,50 -> 3 279,748\n" +
		"2 299,50 -> 3 280,748\n" +
		"12 328,473 -> 11 351,239\n" +
		"0157 20,15 -> D501 166,216\n" +
		"0157 20,5 -> D501 166,216\n"
	if err := os.WriteFile(filepath.Join(root, "mapinfo.txt"), []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	if err := convertMapInfo(root, root); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "maps", "map_routes.jsonc"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		lines[i], _, _ = strings.Cut(line, "//")
	}
	var got struct{ Routes []MapRoute }
	if err := json.Unmarshal([]byte(strings.Join(lines, "\n")), &got); err != nil {
		t.Fatal(err)
	}
	want := []MapRoute{
		{"0", 346, 186, "0122", 11, 41},
		{"0122", 12, 43, "0", 348, 188},
		{"622", 265, 36, "63", 258, 365},
		{"622", 261, 40, "63", 255, 369},
		{"622", 260, 41, "63", 254, 370},
		{"63", 258, 366, "622", 265, 38},
		{"63", 255, 369, "622", 262, 41},
		{"63", 254, 370, "622", 261, 42},
		{"2", 414, 566, "0", 667, 88},
		{"2", 298, 60, "3", 279, 748},
		{"2", 299, 60, "3", 280, 748},
		{"12", 326, 473, "11", 351, 239},
		{"0157", 20, 15, "D501", 166, 216},
	}
	if len(got.Routes) != len(want) {
		t.Fatalf("路线数量 %d，期望 %d", len(got.Routes), len(want))
	}
	for i, route := range got.Routes {
		if route != want[i] {
			t.Errorf("路线 %d = %+v，期望 %+v", i, route, want[i])
		}
	}
}

// TestFilterMiniMapsByMaps 验证小地图映射会过滤掉 map_info 中不存在的地图。
func TestFilterMiniMapsByMaps(t *testing.T) {
	valid := map[string]bool{"0": true, "d001": true}
	in := []MiniMap{
		{MapName: "0", MiniMapID: 1},
		{MapName: "D718", MiniMapID: 57},
		{MapName: "D001", MiniMapID: 2},
	}
	out, skipped := filterMiniMapsByMaps(in, valid)
	if skipped != 1 || len(out) != 2 {
		t.Fatalf("filter skipped=%d len=%d, want 1/2", skipped, len(out))
	}
	if out[0].MapName != "0" || out[1].MapName != "D001" {
		t.Errorf("过滤结果异常: %+v", out)
	}
}
