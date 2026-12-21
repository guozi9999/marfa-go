// 本文件负责管理并绘制地图上的持续特效。
package main

import (
	"time"

	"github.com/go-gl/gl/v3.3-core/gl"
	"github.com/guozi9999/marfago/internal/engine"
	"github.com/guozi9999/marfago/internal/protocol"
)

// fireBurnBase 对应 Delphi clEvent.pas 的 ET_FIRE（非 CUSTOMLIB）：火焰动画
// 在 Magic.wil（g_WMagicImages）中从 FIREBURNBASE 起共 6 帧，
// 相邻格错开循环，避免整片火墙同步起伏。
const fireBurnBase = 1630

// holyCurtainBase 是 Magic.wil 中困魔咒圣幕的首帧。
const holyCurtainBase = 1390

type MapEvent struct {
	ServerID  int32
	X, Y      int
	EType     int
	Param     int
	Frame     int
	FrameTime int64
	LastTick  int64
}

type EventManager struct {
	events []*MapEvent
}

func NewEventManager() *EventManager {
	return &EventManager{}
}

func (em *EventManager) AddEvent(e *MapEvent) {
	for _, ev := range em.events {
		if ev.ServerID == e.ServerID {
			return
		}
	}
	if e.EType == protocol.ETFire {
		e.FrameTime = 70
		e.Frame = (2*e.X + 3*e.Y) % 6
	}
	e.LastTick = time.Now().UnixMilli()
	em.events = append(em.events, e)
}

func (em *EventManager) DelEventByID(serverID int32) {
	for i, ev := range em.events {
		if ev.ServerID == serverID {
			em.events = append(em.events[:i], em.events[i+1:]...)
			return
		}
	}
}

func (em *EventManager) Clear() {
	em.events = em.events[:0]
}

func (em *EventManager) Update(now int64) {
	for _, ev := range em.events {
		if ev.FrameTime > 0 && now-ev.LastTick >= ev.FrameTime {
			steps := (now - ev.LastTick) / ev.FrameTime
			ev.LastTick += steps * ev.FrameTime
			ev.Frame += int(steps)
		}
	}
}

func (em *EventManager) Render(glState *engine.GLState, resources *engine.ResourceManager, proj [16]float32) {
	for _, ev := range em.events {
		em.renderEvent(glState, resources, ev, proj)
	}
}

// RenderRow 仅渲染 Y 坐标等于指定瓦片行的事件，
// 用于 Y 排序绘制阶段（PlayScn.pas:1188-1195）。
func (em *EventManager) RenderRow(glState *engine.GLState, resources *engine.ResourceManager, proj [16]float32, row int) {
	for _, ev := range em.events {
		if ev.Y == row {
			em.renderEvent(glState, resources, ev, proj)
		}
	}
}

// LightSources 返回事件光源供迷雾合成（Delphi evn.m_nLight > 0，
// PlayScn.pas:1336-1342）。火墙的光源等级为 1。
func (em *EventManager) LightSources() []LightSource {
	var lights []LightSource
	for _, ev := range em.events {
		if ev.EType == protocol.ETFire {
			lights = append(lights, LightSource{
				X:     float64(ev.X*engine.TileWidth + engine.TileWidth/2),
				Y:     float64(ev.Y*engine.TileHeight + engine.TileHeight/2),
				Level: 1,
			})
		}
	}
	return lights
}

func (em *EventManager) renderEvent(glState *engine.GLState, resources *engine.ResourceManager, ev *MapEvent, proj [16]float32) {
	px := float32(ev.X*engine.TileWidth + engine.TileWidth/2)
	py := float32(ev.Y*engine.TileHeight + engine.TileHeight/2)

	idx := -1
	switch ev.EType {
	case protocol.ETFire:
		idx = fireBurnBase + ev.Frame%6
	case protocol.ETHolyCurtain:
		idx = holyCurtainBase + ev.Frame%10
	}
	if resources.Magic != nil {
		if idx >= 0 && idx < resources.Magic.Count {
			img := resources.Magic.GetImage(idx)
			if img != nil && img.RGBA != nil {
				if tex := resources.GetTexture(resources.Magic, idx); tex != 0 {
					w := float32(img.Width)
					h := float32(img.Height)
					gl.BlendFunc(gl.SRC_ALPHA, gl.ONE)
					if ev.EType == protocol.ETFire {
						// 以格心为缩放基准，保留各帧热点，避免裁剪高度变化带动火焰根部跳动。
						const heightScale = 0.65
						x := px - engine.TileWidth/2 + float32(img.HotX)
						y := py + (float32(img.HotY)-engine.TileHeight/2)*heightScale
						glState.DrawQuadTint(tex, x, y, w, h*heightScale, 1, 1, 1, 0.72, proj)
					} else {
						glState.DrawQuad(tex, px-w/2, py-h/2, w, h, proj)
					}
					gl.BlendFunc(gl.SRC_ALPHA, gl.ONE_MINUS_SRC_ALPHA)
					return
				}
			}
		}
	}

	glState.DrawQuadColor(px-engine.TileWidth/2, py-engine.TileHeight/2,
		engine.TileWidth, engine.TileHeight, 1.0, 0.4, 0.1, 0.5, proj)
}
