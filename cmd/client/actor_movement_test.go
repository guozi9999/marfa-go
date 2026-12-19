// 验证本机跑动的逐帧位移、转向衔接和服务端确认边界。
package main

import (
	"math"
	"testing"

	"github.com/guozi9999/marfago/internal/engine"
	"github.com/guozi9999/marfago/internal/protocol"
)

// TestLocalRunMotion 验证连续跑步不会在两次动画更新之间停住或跳格。
func TestLocalRunMotion(t *testing.T) {
	actors := NewActorManager()
	my := NewActor(1, 20, 20, 2)
	my.IsSelf = true
	accepted := true
	my.AcceptNextAction = func() bool { return accepted }
	actors.Add(my)

	for step, dir := range []int{2, 2, 3, 0, 7} {
		startX, startY := my.CurrX, my.CurrY
		dx, dy := dirOffset(dir)
		start := int64(1000 + 500*step)
		my.UpdateMsg(protocol.CMRun, startX+2*dx, startY+2*dy, dir, 0, 0, start)
		for elapsed := int64(10); elapsed <= 500; elapsed += 10 {
			actors.Update(start+elapsed, elapsed%100 == 0)
			progress := float64(elapsed) / 500
			gotX := float64(my.Rx*engine.TileWidth) + my.ShiftX
			gotY := float64(my.Ry*engine.TileHeight) + my.ShiftY
			wantX := (float64(startX) + 2*float64(dx)*progress) * engine.TileWidth
			wantY := (float64(startY) + 2*float64(dy)*progress) * engine.TileHeight
			if math.Abs(gotX-wantX) > 1e-8 || math.Abs(gotY-wantY) > 1e-8 {
				t.Fatalf("方向 %d，%dms：位置 (%f,%f)，期望 (%f,%f)", dir, elapsed, gotX, gotY, wantX, wantY)
			}
			if my.IsIdle() != (elapsed == 500) {
				t.Fatalf("方向 %d，%dms：动作结束时机不正确", dir, elapsed)
			}
		}
	}

	startX, startY := my.CurrX, my.CurrY
	accepted = false
	my.UpdateMsg(protocol.CMRun, startX+2, startY, 2, 0, 0, 0)
	actors.Update(4000, true)
	actors.Update(4500, true)
	if my.IsIdle() || my.Rx != startX+2 || my.ShiftX != 0 {
		t.Fatal("迟到的确认应让角色停留在动作终点等待")
	}
	accepted = true
	actors.Update(4527, false)
	if !my.IsIdle() {
		t.Fatal("确认到达后的下一渲染帧应允许下一步")
	}

	my.UpdateMsg(protocol.CMRun, startX+4, startY, 2, 0, 0, 0)
	actors.Update(4537, false)
	actors.Update(4650, false)
	my.MoveFail()
	actors.Update(4660, false)
	if my.Rx != startX+2 || my.Ry != startY || my.ShiftX != 0 || my.ShiftY != 0 {
		t.Fatal("移动失败后应立即回到上一个已确认的格子")
	}
}
