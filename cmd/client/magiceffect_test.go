// 本文件验证服务端弹道时长与客户端爆炸帧对齐。
package main

import "testing"

// TestFlightImpact 验证弹道经过多个动画周期仍按指定时间抵达。
func TestFlightImpact(t *testing.T) {
	em := NewEffectManager()
	for _, eff := range []*MagicEffect{em.AddFly(0, 0, 384, 0, 1, 6, 50), em.AddBujaukExplo(0, 0, 384, 0, 10, nil)} {
		eff.FlightStart, eff.FlightMillis = eff.LastTick, 600
	}
	start := em.effects[0].FlightStart
	for _, eff := range em.effects {
		eff.FlightStart = start
	}
	em.Update(start + 300)
	for _, eff := range em.effects {
		if eff.X != 192 || eff.Exploding {
			t.Fatal("飞行半程位置错误")
		}
	}
	em.Update(start + 599)
	for _, eff := range em.effects {
		if eff.Exploding {
			t.Fatal("提前爆炸")
		}
	}
	em.Update(start + 600)
	if len(em.effects) != 2 {
		t.Fatal("弹道提前消失")
	}
	for _, eff := range em.effects {
		if !eff.Exploding || eff.X != 384 || eff.Frame != 0 {
			t.Fatal("抵达时未在落点爆炸")
		}
	}
}
