// 本文件绘制当前地图全图及其展开入口。
package main

import (
	"image"
	"image/color"

	"github.com/go-gl/gl/v3.3-core/gl"
	"github.com/pyq0109/mirgo/internal/engine"
	"github.com/pyq0109/mirgo/internal/mapformat"
)

// 全图按钮位于小地图左侧。
var worldMapButton = image.Rect(ScreenWidth-244, 4, ScreenWidth-124, 28)

// openWorldMap 展开当前地图，并停止地图面板背后的本地移动。
func (s *PlayScene) openWorldMap() {
	if s.chatMode || s.itemMove.Moving {
		return
	}
	s.showWorldMap = true
	s.leftHeld, s.rightHeld = false, false
	s.targetX, s.targetY, s.targetCret = -1, -1, nil
	s.autoDig = false
	s.tooltip.Clear()
	if s.State.MinimapIndex < 0 && s.sendWantMinimap != nil {
		s.sendWantMinimap()
	}
}

// renderWorldMapButton 绘制点击入口和键盘快捷键。
func (s *PlayScene) renderWorldMapButton(proj [16]float32) {
	b := worldMapButton
	s.gl.DrawQuadColor(float32(b.Min.X), float32(b.Min.Y), float32(b.Dx()), float32(b.Dy()), 0.17, 0.13, 0.08, 0.94, proj)
	if s.text != nil {
		s.text.DrawText("当前地图 [Tab]", float32(b.Min.X+12), float32(b.Min.Y+4), 1, 0.9, 0.66, 1, proj)
	}
}

// renderWorldMap 等比缩放当前地图全图，并标记角色所在坐标。
func (s *PlayScene) renderWorldMap(proj [16]float32) {
	const panelX, panelY, panelW, panelH = 60, 24, 680, 520
	const mapTop, mapMaxW, mapMaxH = panelY + 42, panelW - 32, panelH - 58
	s.gl.DrawQuadColor(panelX, panelY, panelW, panelH, 0.07, 0.06, 0.04, 0.98, proj)

	m := s.mapData
	width, height := float32(m.Width)*engine.TileWidth, float32(m.Height)*engine.TileHeight
	var tex uint32
	file, idx := s.resources.Mmap, s.State.MinimapIndex
	if file != nil && idx >= 0 {
		img := file.GetImage(idx)
		// WIL 底图按每格 1.5×1 像素绘制，允许边缘的取整和留白。
		if img != nil && absInt(img.Width*2-m.Width*3) <= 4 && absInt(img.Height-m.Height) <= 2 {
			tex = s.resources.GetTexture(file, idx)
			if tex != 0 {
				width, height = float32(img.Width), float32(img.Height)
			}
		}
	}
	markerTileW, markerTileH := float32(1.5), float32(1)
	var markerOffset float32
	if tex == 0 {
		if s.worldTerrainTex == 0 {
			scale := min(float32(mapMaxW)/width, float32(mapMaxH)/height)
			w, h := max(1, int(width*scale)), max(1, int(height*scale))
			s.worldTerrainTex = s.gl.UploadTexture(worldTerrainImage(m, w, h))
		}
		tex = s.worldTerrainTex
		markerTileW, markerTileH, markerOffset = engine.TileWidth, engine.TileHeight, 0.5
	}
	if s.text != nil {
		title := s.State.MapTitle
		if title == "" {
			title = s.State.MapName
		}
		if tex == s.worldTerrainTex {
			title += " · 地形示意图"
		}
		s.text.DrawText(title, panelX+16, panelY+12, 1, 0.9, 0.66, 1, proj)
		s.text.DrawText("Tab / Esc 关闭", panelX+panelW-124, panelY+12, 1, 0.9, 0.66, 1, proj)
	}
	scale := min(float32(mapMaxW)/width, float32(mapMaxH)/height)
	w, h := width*scale, height*scale
	x, y := panelX+(panelW-w)/2, mapTop+(mapMaxH-h)/2
	s.gl.DrawQuad(tex, x, y, w, h, proj)
	if me := s.State.MySelf; me != nil {
		markerX := (float32(me.CurrX) + markerOffset) * markerTileW
		markerY := (float32(me.CurrY) + markerOffset) * markerTileH
		mx := x + min(max(markerX*scale-2, 0), max(w-5, 0))
		my := y + min(max(markerY*scale-2, 0), max(h-5, 0))
		s.gl.DrawQuadColor(mx, my, 5, 5, 1, 0.87, 0.15, 1, proj)
	}
}

// worldTerrainImage 将地图地形采样到面板尺寸，深色表示不可通行区域。
func worldTerrainImage(m *mapformat.MapData, w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	walkable := color.RGBA{91, 113, 82, 255}
	blocked := color.RGBA{37, 42, 37, 255}
	for y := range h {
		row := y * m.Height / h * m.Width
		for x := range w {
			c := walkable
			if m.CellInfos[row+x*m.Width/w].Collision {
				c = blocked
			}
			img.SetRGBA(x, y, c)
		}
	}
	return img
}

// clearWorldTerrain 释放前一张地图的地形纹理。
func (s *PlayScene) clearWorldTerrain() {
	if s.worldTerrainTex != 0 {
		gl.DeleteTextures(1, &s.worldTerrainTex)
		s.worldTerrainTex = 0
	}
}
