// 本文件在切换地图时预解码并分批上传落点视口中的地形图像。
package main

import (
	"time"

	"github.com/guozi9999/marfago/internal/engine"
	"github.com/guozi9999/marfago/internal/mapformat"
	"github.com/guozi9999/marfago/internal/wil"
)

const (
	mapLayerBack uint8 = iota
	mapLayerMiddle
	mapLayerFront
	mapUploadBudget = 4 * time.Millisecond
)

// mapImageRef 标识已预解码的图像及其对应的地形纹理缓存。
type mapImageRef struct {
	file  *wil.File
	idx   int
	area  int
	layer uint8
}

// positionMapCamera 将角色所在的格子中心对齐到操作区上方的地图中心，使用整数像素。
func positionMapCamera(cam *engine.Camera2D, m *mapformat.MapData, wx, wy float64) {
	cam.X = wx - float64(cam.ViewW/2)/cam.Zoom
	cam.Y = wy - float64((cam.ViewH-HUDHeight)/2)/cam.Zoom
	cam.ClampToBounds(m.Width, m.Height)
}

// warmMapView 填充 WIL/WZL 像素缓存，并收集落点视口内需要上传的图像。
func warmMapView(m *mapformat.MapData, resources *engine.ResourceManager, cam engine.Camera2D, x, y, anim int, done <-chan struct{}) []mapImageRef {
	positionMapCamera(&cam, m, float64(x)*engine.TileWidth+engine.TileWidth/2, float64(y)*engine.TileHeight+engine.TileHeight/2)
	left, top, right, bottom := cam.ViewportTiles(cullMargin, cullMargin)
	left, top = max(0, left&^1), max(0, top&^1)
	right = min(right, int((cam.X+float64(cam.ViewW)/cam.Zoom)/engine.TileWidth))
	bottom = min(bottom, int((cam.Y+float64(cam.ViewH)/cam.Zoom)/engine.TileHeight))
	frontLeft, frontTop, frontRight, frontBottom := cam.ViewportTiles(frontCullMargin, frontCullMargin)
	view := mapViewport{left: float32(cam.X), top: float32(cam.Y),
		right: float32(cam.X + float64(cam.ViewW)/cam.Zoom), bottom: float32(cam.Y + float64(cam.ViewH)/cam.Zoom)}
	var uploads []mapImageRef
	seen := make(map[mapImageRef]mapTexture)
	warm := func(ref mapImageRef, wx, wy float32, front, blend bool) {
		tex, ok := seen[ref]
		if !ok {
			if ref.file != nil {
				if info, ok := ref.file.Info(ref.idx); ok {
					tex = mapTexture{width: info.Width, height: info.Height, hotX: info.HotX, hotY: info.HotY}
				}
			}
			seen[ref] = tex
		}
		if tex.width <= 0 || tex.height <= 0 {
			return
		}
		if front && (blend || tex.width != engine.TileWidth || tex.height != engine.TileHeight) {
			wx, wy = largeFrontPosition(wx, wy, tex, blend)
		}
		if view.intersects(wx, wy, tex) {
			// 仅预解码真正落在视口内、随后会被 uploadMapView 上传并释放像素的图像。
			if ref.file != nil {
				ref.file.GetImage(ref.idx)
			}
			uploads = append(uploads, ref)
			// 同一帧只上传一次，同图像后续出现的位置无需再检查。
			seen[ref] = mapTexture{}
		}
	}
	for cy := max(0, frontTop); cy <= min(m.Height-1, frontBottom); cy++ {
		select {
		case <-done:
			return nil
		default:
		}
		for cx := max(0, frontLeft); cx <= min(m.Width-1, frontRight); cx++ {
			info := m.InfoAt(cx, cy)
			wx, wy := float32(cx*engine.TileWidth), float32(cy*engine.TileHeight)
			if cx >= left && cx <= right && cy >= top && cy <= bottom {
				if cx%2 == 0 && cy%2 == 0 && info.BackLib >= 0 {
					area := int(info.BackArea)
					warm(mapImageRef{file: resources.GetTilesFile(area), idx: info.BackImage, area: area, layer: mapLayerBack}, wx, wy, false, false)
				}
				if info.MiddleLib >= 0 {
					area := int(info.MiddleArea)
					warm(mapImageRef{file: resources.GetSmTilesFile(area), idx: info.MiddleImage, area: area, layer: mapLayerMiddle}, wx, wy, false, false)
				}
			}
			if info.FrontLib < 0 {
				continue
			}
			area := int(info.FrontArea)
			objFile := resources.GetObjectsFile(area)
			if objFile == nil {
				continue
			}
			// 普通物件从格底向上画。混合物件需读取图像热点后才能裁剪。
			blend := info.FrontAniFrame&0x80 != 0
			if blend || wx < view.right && wy+engine.TileHeight > view.top {
				warm(mapImageRef{file: objFile, idx: mapFrontFrame(info, anim), area: area, layer: mapLayerFront}, wx, wy, true, blend)
			}
		}
	}
	return uploads
}

// uploadMapView 在渲染线程上传一批落点纹理，返回下一帧待上传的图像。
func (s *PlayScene) uploadMapView(images []mapImageRef) []mapImageRef {
	deadline := time.Now().Add(mapUploadBudget)
	for i, ref := range images {
		var cache map[int]mapTexture
		switch ref.layer {
		case mapLayerBack:
			_, cache = s.getTilesLoader(ref.area)
		case mapLayerMiddle:
			_, cache = s.getSmTilesLoader(ref.area)
		default:
			s.getObjectsLoader(ref.area)
			cache = s.objectsCaches[ref.area]
		}
		s.getTex(cache, ref.file, ref.idx)
		if time.Now().After(deadline) {
			return images[i+1:]
		}
	}
	return nil
}
