// 本文件验证战斗内挂的输入、隔位移动和智能半月选招。
package main

import (
	"testing"

	"github.com/guozi9999/marfago/internal/engine"
	"github.com/guozi9999/marfago/internal/mapformat"
	"github.com/guozi9999/marfago/internal/protocol"
)

// TestCombatAssistPanel 验证 F12 打开面板并发送已学剑法的开关请求。
func TestCombatAssistPanel(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.State.MySelf = NewActor(1, 3, 3, 0)
	s.State.Magics = []LearnedMagic{{MagID: 12}}
	var requests []int
	s.sendSpell = func(id, _, _ int, _ int32) { requests = append(requests, id) }
	s.OnKey(combatAssistKey, 1)
	if s.ui.Modal != s.combatAssist {
		t.Fatal("F12 未打开战斗面板")
	}
	for _, page := range s.combatAssist.Children {
		if page.Name != "战斗设置" {
			continue
		}
		for _, button := range page.Children {
			x, y := button.AbsX()+5, button.AbsY()+5
			s.ui.RouteMouseDown(x, y, 0)
			s.ui.RouteMouseUp(x, y, 0)
		}
	}
	if len(requests) != 1 || requests[0] != 12 || !s.gapThrust || s.smartWideHit || s.canLongHit {
		t.Fatalf("剑法请求=%v，隔位=%v，智能半月=%v，刺杀=%v", requests, s.gapThrust, s.smartWideHit, s.canLongHit)
	}
	s.OnKey(combatAssistKey, 1)
	if s.ui.Modal != nil {
		t.Fatal("再次按 F12 未关闭面板")
	}
}

// TestGapThrust 须在可通行时退一格，在受阻或已隔位时直接出刀。
func TestGapThrust(t *testing.T) {
	for _, tc := range []struct {
		name         string
		playerX      int
		blockRetreat bool
		wantWalk     bool
	}{
		{"贴身退一步", 4, false, true},
		{"背后受阻原地出刀", 4, true, false},
		{"已隔位直接出刀", 3, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewPlayScene(nil, &engine.ResourceManager{}, "")
			s.mapData = &mapformat.MapData{Width: 10, Height: 10, CellInfos: make([]mapformat.CellInfo, 100)}
			s.mapData.InfoAt(3, 3).Collision = tc.blockRetreat
			s.State.MySelf = NewActor(1, tc.playerX, 3, 2)
			s.State.UseItems[protocol.UWeapon] = &protocol.UserItem{}
			s.gapThrust, s.canLongHit = true, true
			monster := NewActor(2, 5, 3, 0)
			monster.Type, monster.Race = ActorMonster, 51
			s.State.Actors.Add(monster)
			var walked, attacked bool
			s.sendMove = func(ident, dir int) { walked = ident == protocol.CMWalk && dir == 6 }
			s.sendLockedAttack = func(ident, dir int, targetID int32) bool {
				attacked = ident == protocol.CMLongHit && dir == 2 && targetID == monster.RecogID
				return true
			}
			s.attackTarget(monster)
			if walked != tc.wantWalk || attacked == tc.wantWalk {
				t.Fatalf("后退=%v，刺杀=%v", walked, attacked)
			}
		})
	}
}

// TestSmartWideHitSelection 验证只有额外怪物进入半月剑气范围时才选择半月。
func TestSmartWideHitSelection(t *testing.T) {
	s := &PlayScene{State: NewGameState(), canWideHit: true, smartWideHit: true}
	s.State.MySelf = NewActor(1, 5, 5, 2)
	s.State.UseItems[protocol.UWeapon] = &protocol.UserItem{}
	s.State.MP = 3
	front, side := NewActor(2, 6, 5, 0), NewActor(3, 6, 6, 0)
	front.Type, front.Race = ActorMonster, 51
	s.State.Actors.Add(front)
	s.State.Actors.Add(side)
	if got := s.attackHitType(2); got != protocol.CMHit {
		t.Fatalf("侧面玩家不应触发智能半月，出刀=%d", got)
	}
	side.Type, side.Race = ActorMonster, 51
	if got := s.attackHitType(2); got != protocol.CMWideHit {
		t.Fatalf("侧面有怪时应使用半月，出刀=%d", got)
	}
	s.State.MP = 2
	if got := s.attackHitType(2); got != protocol.CMHit {
		t.Fatalf("蓝量不足时应使用普攻，出刀=%d", got)
	}
}
