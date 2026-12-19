// 本文件在切换地图时预解码落点视口中的地形图像。
package main

import (
	"github.com/guozi9999/marfago/internal/engine"
	"github.com/guozi9999/marfago/internal/mapformat"
	"github.com/guozi9999/marfago/internal/wil"
)

// positionMapCamera 将角色所在的格子中心对齐到逻辑视口的 (390,208)。
func positionMapCamera(cam *engine.Camera2D, m *mapformat.MapData, wx, wy float64) {
	cam.X = wx - 390/cam.Zoom
	cam.Y = wy - 208/cam.Zoom
	cam.ClampToBounds(m.Width, m.Height)
}

// warmMapView 用地图解码线程填充 WIL 像素缓存。纹理仍由渲染线程上传。
func warmMapView(m *mapformat.MapData, resources *engine.ResourceManager, cam engine.Camera2D, x, y, anim int, done <-chan struct{}) {
	positionMapCamera(&cam, m, float64(x)*engine.TileWidth+engine.TileWidth/2, float64(y)*engine.TileHeight+engine.TileHeight/2)
	left, top, right, bottom := cam.ViewportTiles(cullMargin, cullMargin)
	left, top = max(0, left&^1), max(0, top&^1)
	right = min(right, int((cam.X+float64(cam.ViewW)/cam.Zoom)/engine.TileWidth))
	bottom = min(bottom, int((cam.Y+float64(cam.ViewH)/cam.Zoom)/engine.TileHeight))
	frontLeft, frontTop, frontRight, frontBottom := cam.ViewportTiles(frontCullMargin, frontCullMargin)
	worldRight := cam.X + float64(cam.ViewW)/cam.Zoom
	type imageKey struct {
		file *wil.File
		idx  int
	}
	seen := make(map[imageKey]struct{})
	warm := func(file *wil.File, idx int) {
		if file == nil || idx < 0 || idx >= file.Count {
			return
		}
		key := imageKey{file, idx}
		if _, ok := seen[key]; !ok {
			seen[key] = struct{}{}
			file.GetImage(idx)
		}
	}
	for cy := max(0, frontTop); cy <= min(m.Height-1, frontBottom); cy++ {
		select {
		case <-done:
			return
		default:
		}
		for cx := max(0, frontLeft); cx <= min(m.Width-1, frontRight); cx++ {
			info := m.InfoAt(cx, cy)
			if cx >= left && cx <= right && cy >= top && cy <= bottom {
				if cx%2 == 0 && cy%2 == 0 && info.BackLib >= 0 {
					warm(resources.Tiles, info.BackImage)
				}
				if info.MiddleLib >= 0 {
					warm(resources.SmTiles, info.MiddleImage)
				}
			}
			if info.FrontLib < 0 || int(info.FrontArea) >= len(resources.Objects) {
				continue
			}
			// 普通物件从格底向上画。混合物件需读取图像热点后才能裁剪。
			if info.FrontAniFrame&0x80 != 0 || float64(cx*engine.TileWidth) < worldRight && float64((cy+1)*engine.TileHeight) > cam.Y {
				warm(resources.Objects[info.FrontArea], mapFrontFrame(info, anim))
			}
		}
	}
}
