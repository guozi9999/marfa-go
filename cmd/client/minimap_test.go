// 验证缺少预渲染地图时，地形示意图按世界坐标绘制碰撞区域。
package main

import (
	"testing"

	"github.com/guozi9999/marfago/internal/mapformat"
)

// TestWorldTerrainImage 检查地图不转置，且缩放后仍区分通行和阻挡。
func TestWorldTerrainImage(t *testing.T) {
	m := &mapformat.MapData{Width: 3, Height: 2, CellInfos: make([]mapformat.CellInfo, 6)}
	m.CellInfos[1].Collision = true
	m.CellInfos[5].Collision = true
	img := worldTerrainImage(m, 6, 4)
	clearColor, wallColor := img.RGBAAt(0, 0), img.RGBAAt(2, 0)
	if clearColor == wallColor || clearColor.A != 255 || wallColor.A != 255 {
		t.Fatal("可走格和阻挡格应使用不同的不透明颜色")
	}
	if img.RGBAAt(3, 1) != wallColor || img.RGBAAt(5, 3) != wallColor ||
		img.RGBAAt(5, 1) != clearColor || img.RGBAAt(3, 3) != clearColor {
		t.Fatal("缩放后的地形不匹配原地图")
	}
}
