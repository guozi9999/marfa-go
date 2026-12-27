// 本文件验证游戏场景渲染缓存和世界输入。
package main

import (
	"image"
	"testing"
	"time"

	"github.com/guozi9999/marfago/internal/engine"
	"github.com/guozi9999/marfago/internal/mapformat"
	"github.com/guozi9999/marfago/internal/protocol"
	"github.com/guozi9999/marfago/internal/wil"
)

// TestSpellHotkeyUsesLockedMonster 验证鼠标离开怪物后，施法快捷键仍会提交手动锁定的目标。
func TestSpellHotkeyUsesLockedMonster(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.cam = engine.NewCamera(ScreenWidth, ScreenHeight)
	s.State.Magics = []LearnedMagic{{MagID: 11, Key: '1'}}
	s.mouseY = MapSurfaceH
	monster := NewActor(2, 6, 5, 0)
	monster.Type = ActorMonster
	s.State.Actors.Add(monster)
	s.targetCret = monster

	var got int32 = -1
	s.SetSendSpell(func(_, _, _ int, id int32) { got = id })
	s.OnKey(290, 1)
	if got != monster.RecogID {
		t.Fatalf("施法目标为 %d，预期为已锁定怪物 %d", got, monster.RecogID)
	}

	s.State.Actors.Remove(monster.RecogID)
	s.lastSpellTick = 0
	s.OnKey(290, 1)
	if got != 0 {
		t.Fatalf("怪物离开视野后应由服务端选择目标，实际提交 %d", got)
	}
}

// TestMonsterSpriteAndHitScale 验证怪物以格心缩放后的边界和点击范围，以及城墙的原尺寸。
func TestMonsterSpriteAndHitScale(t *testing.T) {
	monster := &Actor{Type: ActorMonster, Race: 19}
	// 原始 40×60 精灵居中站在格心 (24, 16)：hotX=4 (4+20=24), hotY=-44 (-44+60=16)。
	left, top, w, h := monster.spriteBounds(4, -44, 40, 60)
	if left != 0 || top != -56 || w != 48 || h != 72 {
		t.Fatalf("怪物精灵边界 = (%v,%v,%v,%v)，期望 (0,-56,48,72)", left, top, w, h)
	}
	if left+w/2 != float64(engine.TileWidth)/2 || top+h != float64(engine.TileHeight)/2 {
		t.Fatalf("怪物缩放后应保持格心对齐: centerX=%v feetY=%v", left+w/2, top+h)
	}
	s := &PlayScene{resources: &engine.ResourceManager{}}
	// 兜底包围盒居中于格心 (24, 16)，原高 70（top=-54），怪物 1.2× 放大后 top=-68。
	if !s.actorHitTest(monster, 24, -62) || s.actorHitTest(monster, 24, -75) {
		t.Fatal("怪物点击范围应跟随格心放大后的包围盒")
	}
	wall := &Actor{Type: ActorMonster, Race: 98}
	if s.actorHitTest(wall, 24, -62) || wall.spriteScale() != 1 {
		t.Fatal("城墙应按原尺寸绘制和命中")
	}
}

// TestScanOpaqueBoundsAndMonsterLabelAlignment 验证怪物名称、血条和血量数字的水平与垂直对齐。
func TestScanOpaqueBoundsAndMonsterLabelAlignment(t *testing.T) {
	// 构造带透明留白的 Boss 图像（120×160，可见像素集中在 x=[30,89], y=[50,149]）。
	rgba := image.NewRGBA(image.Rect(0, 0, 120, 160))
	for y := 50; y <= 149; y++ {
		for x := 30; x <= 89; x++ {
			off := y*rgba.Stride + x*4
			rgba.Pix[off+3] = 255
		}
	}
	ob := scanOpaqueBounds(&wil.Image{Width: 120, Height: 160, RGBA: rgba})
	if !ob.ok || ob.minX != 30 || ob.maxX != 89 || ob.minY != 50 || ob.maxY != 149 {
		t.Fatalf("非透明像素裁剪结果 = %+v，期望 [30..89, 50..149]", ob)
	}

	const worldX, worldY float32 = 240, 160
	const tileCenterX = worldX + engine.TileWidth/2 // 264
	monster := &Actor{Type: ActorMonster, Race: 19}

	// 1. 普通怪物（居中站在格心，原高 60 → 1.2× 放大后 top=-56, h=72）
	normal := computeActorLabelLayout(monster, worldX, worldY, true, 4, -44, 40, 60, 12, 14, true)
	if normal.centerX != tileCenterX {
		t.Fatalf("居中怪物水平中心 = %v，期望 %v", normal.centerX, tileCenterX)
	}
	// 头顶在 worldY - 56 = 104；黑框底边 (hpBarY+5) 应在头顶上方 4px 即 100 → hpBarY = 95。
	if normal.hpBarY != 95 {
		t.Fatalf("普通怪物血条 Y = %v，期望 95（黑框底边在头顶上方 4px）", normal.hpBarY)
	}
	// 血量文字在黑框上沿 (94) 上方 2px：94 - 12 - 2 = 80。
	if normal.hpTextY != 80 {
		t.Fatalf("普通怪物血量文字 Y = %v，期望 80", normal.hpTextY)
	}
	// 名称居中在身体中线 worldY + (-56 + 36) - 6 = 134。
	if normal.nameY != 134 {
		t.Fatalf("普通怪物名称 Y = %v，期望 134", normal.nameY)
	}

	// 2. 小体型怪物（如鸡：原高 28，hotY=-12 → 放大后 top=-17.6, h=33.6）：血条应紧贴头顶而非悬空。
	small := computeActorLabelLayout(monster, worldX, worldY, true, 10, -12, 28, 28, 12, 14, true)
	smallHeadTop := worldY + float32(16+(-12-16)*1.2) // 142.4
	if gap := smallHeadTop - (small.hpBarY + 5); gap < 3 || gap > 5 {
		t.Fatalf("小怪血条底边与头顶间距 = %.1f，期望约 4px（hpBarY=%v, headTop=%.1f）", gap, small.hpBarY, smallHeadTop)
	}
	if small.nameY < small.hpBarY+7 {
		t.Fatalf("小怪名称不应与血条重叠: nameY=%v, barBottom=%v", small.nameY, small.hpBarY+5)
	}

	// 3. 大型 Boss（剔除透明留白后可见高 100，hotY=-84 → 放大后 top=-104）：血条应在头顶上方而非没入身体。
	boss := computeActorLabelLayout(monster, worldX, worldY, true, -6, -84, 60, 100, 12, 14, true)
	bossHeadTop := worldY + float32(16+(-84-16)*1.2) // 56
	if boss.hpBarY+5 >= bossHeadTop {
		t.Fatalf("Boss 血条不应压住身体: barBottom=%v, headTop=%v", boss.hpBarY+5, bossHeadTop)
	}

	// 4. 极矮怪物：名称兜底位于血条下方至少 2px，不重叠。
	flat := computeActorLabelLayout(monster, worldX, worldY, true, 16, 10, 16, 6, 12, 14, true)
	if flat.nameY < flat.hpBarY+7 {
		t.Fatalf("极矮怪物名称与血条重叠: nameY=%v, barBottom=%v", flat.nameY, flat.hpBarY+5)
	}

	// 5. 可见包围盒偏心（如羊的右侧影子、单侧长武器）时水平中心仍固定格心，
	//    与玩家标签和原版 SayX 一致，避免整组标签偏向影子一侧。
	shifted := computeActorLabelLayout(monster, worldX, worldY, true, 9, -44, 40, 60, 12, 14, true)
	if shifted.centerX != tileCenterX {
		t.Fatalf("偏心怪物水平中心 = %v，期望 %v", shifted.centerX, tileCenterX)
	}
	extreme := computeActorLabelLayout(monster, worldX, worldY, true, 34, -44, 40, 60, 12, 14, true)
	if extreme.centerX != tileCenterX {
		t.Fatalf("极端偏心怪物水平中心 = %v，期望 %v", extreme.centerX, tileCenterX)
	}
}

// TestObjectsCacheLazyInit 防 "assignment to entry in nil map" 回归：
// frontImageData 直接把 s.objectsCaches[area] 传给 getTex 写入
// （sceneplay.go），getObjectsLoader 必须保证该 area 的缓存 map 已创建，
// 无论 LoadMap 是否跑过、resources 是否就绪。
func TestObjectsCacheLazyInit(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	loader := s.getObjectsLoader(0)
	if loader != nil {
		t.Fatalf("无资源时 loader 应为 nil, got %v", loader)
	}
	if s.objectsCaches[0] == nil {
		t.Fatal("objectsCaches[0] 未初始化 — getTex 写入会 panic")
	}
	// 模拟 getTex 的写入路径（崩溃点）。
	s.objectsCaches[0][1382] = mapTexture{id: 42, width: 48, height: 32}
	if got := s.getTex(s.objectsCaches[0], loader, 1382); got != (mapTexture{id: 42, width: 48, height: 32}) {
		t.Fatalf("缓存未直接返回纹理及尺寸，得到 %+v", got)
	}
	// 二次调用不得重置已有缓存（纹理 ID 跨地图复用）。
	s.getObjectsLoader(0)
	if got := s.objectsCaches[0][1382]; got.id != 42 {
		t.Fatalf("二次 getObjectsLoader 后缓存被重置: got %d, want 42", got)
	}
}

// TestRightMoveReleasesCombat 验证面板挡住右键，以及地图右键结束追击和挖矿。
func TestRightMoveReleasesCombat(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.mapData = &mapformat.MapData{Width: 30, Height: 30, CellInfos: make([]mapformat.CellInfo, 900)}
	s.cam = engine.NewCamera(ScreenWidth, ScreenHeight)
	s.State.MySelf = NewActor(1, 2, 2, 0)
	s.targetCret = NewActor(2, 3, 3, 0)
	s.autoDig = true
	var motion int
	s.sendMove = func(ident, _ int) { motion = ident }
	s.State.ShowBag = true
	s.syncBagWindow()
	clicked := false
	s.hudBag.OnClick = func(*UIControl, int, int) { clicked = true }
	s.OnMouse(150, 80, 1, 1, 0)
	s.OnMouse(150, 80, 1, 0, 0)
	if s.rightHeld || s.targetCret == nil || s.targetX != -1 || motion != 0 || clicked {
		t.Fatal("背包上的右键穿透到地图")
	}
	s.OnMouse(7*engine.TileWidth, 5*engine.TileHeight, 1, 1, 0)
	if !s.rightHeld || s.targetCret != nil || s.autoDig || s.targetX != -1 {
		t.Fatalf("右键移动没有接管战斗目标: held=%v target=%v dig=%v tile=(%d,%d)", s.rightHeld, s.targetCret != nil, s.autoDig, s.targetX, s.targetY)
	}
	if motion != protocol.CMRun {
		t.Fatalf("移动消息=%d，期望奔跑", motion)
	}
	s.OnMouse(7*engine.TileWidth, 5*engine.TileHeight, 1, 0, 0)
	if s.rightHeld || s.targetX != -1 {
		t.Fatal("释放右键后仍继续移动")
	}
}

// TestCtrlAToggleWithCtrlRepeat 验证按住 Ctrl 时产生的 repeat 事件不会把 ctrlDown 误判为释放，
// 连续按 A 仍能正常发送 @Rest 在宝宝休息/攻击间切换。
func TestCtrlAToggleWithCtrlRepeat(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	var sent []string
	s.SetSendChat(func(text string) { sent = append(sent, text) })
	s.OnKey(341, 1)
	s.OnKey(65, 1)
	s.OnKey(65, 0)
	s.OnKey(341, 2) // 按住 Ctrl 产生的自动重复
	s.OnKey(65, 1)
	s.OnKey(65, 0)
	s.OnKey(341, 0)
	if len(sent) != 2 || sent[0] != "@Rest" || sent[1] != "@Rest" {
		t.Fatalf("发送聊天=%v，期望两次 @Rest", sent)
	}
}

// TestBackquotePickup 验证 ` 键触发拾取，聊天输入时不响应。
func TestBackquotePickup(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.OnKey(keyBackquote, 1)
	if !s.pickupRequested {
		t.Fatal("` 键应触发拾取")
	}
	s.pickupRequested = false
	s.chatMode = true
	s.OnKey(keyBackquote, 1)
	if s.pickupRequested {
		t.Fatal("聊天模式下 ` 键不应触发拾取")
	}
}

// TestCtrlRRefreshBag 验证 Ctrl+R 只发送一次背包刷新请求。
func TestCtrlRRefreshBag(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	refreshes := 0
	s.SetSendRefreshBag(func() { refreshes++ })
	s.OnKey(341, 1)
	s.OnKey(keyR, 1)
	s.OnKey(keyR, 0)
	s.OnKey(341, 0)
	if refreshes != 1 {
		t.Fatalf("背包刷新次数=%d，want 1", refreshes)
	}
}

// TestChaseFollowsCurrentTarget 验证追击按来路方向接近，到攻击距离时停步，失去目标后不走旧坐标。
func TestChaseFollowsCurrentTarget(t *testing.T) {
	for _, state := range []string{"相邻", "死亡", "离开视野"} {
		t.Run(state, func(t *testing.T) {
			s := NewPlayScene(nil, &engine.ResourceManager{}, "")
			s.mapData = &mapformat.MapData{Width: 30, Height: 30, CellInfos: make([]mapformat.CellInfo, 900)}
			s.cam = engine.NewCamera(ScreenWidth, ScreenHeight)
			my := NewActor(1, 3, 3, 0)
			s.State.MySelf = my
			monster := NewActor(2, 5, 3, 0)
			monster.Type, monster.Race = ActorMonster, 51
			s.State.Actors.Add(monster)
			var moves, hits int
			s.sendMove = func(ident, dir int) {
				moves++
				if ident != protocol.CMWalk || dir != 2 {
					t.Fatalf("相距两格应沿来路走近，动作=%d 方向=%d", ident, dir)
				}
			}
			var stops int
			s.sendLockedAttack = func(ident, dir int, targetID int32) bool {
				if targetID == protocol.CancelLockedMelee {
					stops++
					return true
				}
				hits++
				if ident != protocol.CMHit || dir != 2 || targetID != monster.RecogID {
					t.Fatalf("相邻时应锁定怪物攻击，动作=%d 方向=%d 目标=%d", ident, dir, targetID)
				}
				return true
			}
			x, y := float64(5*engine.TileWidth), float64(3*engine.TileHeight-12)
			s.OnMouse(x, y, 0, 1, 0)
			s.OnMouse(x, y, 0, 0, 0)
			if s.targetCret != monster {
				t.Fatal("左键点怪后松手应继续锁定")
			}
			s.Update(0)
			if moves != 1 || s.targetX >= 0 {
				t.Fatal("应走近一步，且不能留下旧追击坐标")
			}
			// 模拟服务器确认走完一步后，怪物的最新状态。
			s.State.MySelf = NewActor(1, 4, 3, 2)
			s.ActionLock = false
			s.lastMoveTick = time.Now().UnixMilli()
			switch state {
			case "死亡":
				monster.Death = true
			case "离开视野":
				s.State.Actors.Remove(monster.RecogID)
			}
			s.Update(0)
			if moves != 1 {
				t.Fatal("继续向上一帧的追击坐标移动")
			}
			if state == "相邻" && hits != 1 || state != "相邻" && (hits != 0 || s.targetCret != nil) {
				t.Fatalf("%s时攻击或目标状态错误，攻击次数=%d", state, hits)
			}
			if state == "相邻" {
				my := s.State.MySelf
				my.CurrentFrame++
				frame := my.CurrentFrame
				s.lastHitTick -= 2000
				s.attackTarget(monster)
				if hits != 1 || my.CurrentFrame != frame {
					t.Fatalf("当前挥刀尚未结束，不应重复出刀，攻击次数=%d 动画帧=%d", hits, my.CurrentFrame)
				}
				monster.Death = true
				s.Update(0)
				if stops != 1 {
					t.Fatalf("目标死亡应取消连砍，取消次数=%d", stops)
				}
			}
		})
	}
}

// TestMoveAfterSpell 验证两步之间收到施法确认时，当帧即可继续走跑。
func TestMoveAfterSpell(t *testing.T) {
	for _, run := range []bool{false, true} {
		s := NewPlayScene(nil, &engine.ResourceManager{}, "")
		s.mapData = &mapformat.MapData{Width: 12, Height: 12, CellInfos: make([]mapformat.CellInfo, 144)}
		my := NewActor(1, 4, 4, 2)
		my.IsSelf = true
		s.State.MySelf = my
		var sent int
		s.sendMove = func(ident, dir int) { sent = ident }
		my.SendMsg(protocol.SMSpell, 3, 4, 0, 0, 0)
		if my.CurrentAction != protocol.SMSpell || my.CurrX != 4 {
			t.Fatal("空闲施法应立即开始并保持位置")
		}
		want := protocol.CMWalk
		if run {
			want = protocol.CMRun
		}
		if !s.tryMoveStep(8, 4, run) || sent != want || my.spellEffectTick == 0 {
			t.Fatalf("施法首帧未接续移动，期望 %d，实际 %d", want, sent)
		}
		my.ProcMsg()
		if my.CurrentAction == protocol.SMSpell || my.MsgCount() != 0 {
			t.Fatal("移动后仍有施法动作积压")
		}
	}
}

// TestWorldClickMovesOnce 验证短按立即发出一条移动消息，松开后不再接续。
func TestWorldClickMovesOnce(t *testing.T) {
	for _, tc := range []struct {
		name                                string
		button, mods, distance, want, tiles int
	}{
		{"左键走一格", 0, 0, 6, protocol.CMWalk, 1},
		{"右键跑两格", 1, 0, 6, protocol.CMRun, 2},
		{"右键正好两格", 1, 0, 2, protocol.CMRun, 2},
		{"右键相邻走一格", 1, 0, 1, protocol.CMWalk, 1},
		{"Ctrl 左键跑两格", 0, 2, 6, protocol.CMRun, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewPlayScene(nil, &engine.ResourceManager{}, "")
			s.mapData = &mapformat.MapData{Width: 30, Height: 30, CellInfos: make([]mapformat.CellInfo, 900)}
			s.cam = engine.NewCamera(ScreenWidth, ScreenHeight)
			s.State.MySelf = NewActor(1, 3, 3, 0)
			var moves int
			s.sendMove = func(ident, dir int) {
				moves++
				if ident != tc.want || dir != 2 {
					t.Fatalf("移动动作和方向为 (%d,%d)，期望 (%d,2)", ident, dir, tc.want)
				}
			}
			x, y := (float64(3+tc.distance)+0.5)*engine.TileWidth, 3.5*engine.TileHeight
			s.lastMoveTick = time.Now().UnixMilli()
			s.OnMouse(x, y, tc.button, 1, tc.mods)
			s.OnMouse(x, y, tc.button, 0, 0)
			if moves != 1 {
				t.Fatalf("未等移动时钟就应发出一条指令，实际 %d 条", moves)
			}
			msg, ok := s.State.MySelf.GetMessage()
			if !ok || msg.X != 3+tc.tiles || msg.Y != 3 {
				t.Fatalf("预测落点错误：%+v", msg)
			}
			s.State.MySelf = NewActor(1, 3+tc.tiles, 3, 2)
			s.ActionLock = false
			s.Update(0)
			if moves != 1 {
				t.Fatal("松开后继续向点击位置移动")
			}
		})
	}
}

// TestWorldClickWhileBusy 验证等待确认时的短按会保留最近一次输入，Esc 能取消它。
func TestWorldClickWhileBusy(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		s := NewPlayScene(nil, &engine.ResourceManager{}, "")
		s.mapData = &mapformat.MapData{Width: 30, Height: 30, CellInfos: make([]mapformat.CellInfo, 900)}
		s.cam = engine.NewCamera(ScreenWidth, ScreenHeight)
		s.State.MySelf = NewActor(1, 3, 3, 0)
		s.ActionLock = true
		s.ActionLockTime = time.Now().UnixMilli()
		var moves int
		s.sendMove = func(ident, dir int) {
			moves++
			if ident != protocol.CMRun || dir != 2 {
				t.Fatalf("应执行最近一次右键，动作和方向为 (%d,%d)", ident, dir)
			}
		}
		s.OnMouse(3.5*engine.TileWidth, 8.5*engine.TileHeight, 0, 1, 0)
		s.OnMouse(3.5*engine.TileWidth, 8.5*engine.TileHeight, 0, 0, 0)
		s.OnMouse(8.5*engine.TileWidth, 3.5*engine.TileHeight, 1, 1, 0)
		s.OnMouse(8.5*engine.TileWidth, 3.5*engine.TileHeight, 1, 0, 0)
		if moves != 0 {
			t.Fatal("服务器确认前提前发送了移动")
		}
		if cancel {
			s.OnKey(keyEscape, 1)
		}
		s.ActionLock = false
		s.lastMoveTick = time.Now().UnixMilli()
		s.Update(0)
		if cancel && moves != 0 || !cancel && moves != 1 {
			t.Fatalf("等待中的输入未正确处理，取消=%v，发送=%d", cancel, moves)
		}
	}
}

// TestHeldMovementTracksCursor 验证镜头移动时固定光标仍能更新目的地，松开即停止后续移动。
func TestHeldMovementTracksCursor(t *testing.T) {
	for _, button := range []int{0, 1} {
		s := NewPlayScene(nil, &engine.ResourceManager{}, "")
		s.mapData = &mapformat.MapData{Width: 30, Height: 30, CellInfos: make([]mapformat.CellInfo, 900)}
		s.cam = engine.NewCamera(ScreenWidth, ScreenHeight)
		s.State.MySelf = NewActor(1, 9, 5, 0)
		var moves int
		s.sendMove = func(_, _ int) { moves++ }
		positionMapCamera(s.cam, s.mapData, 9.5*engine.TileWidth, 5.5*engine.TileHeight)
		x, y := float64(ScreenWidth/2+4*engine.TileWidth), float64(MapSurfaceH/2)
		s.OnMouse(x, y, button, 1, 0)
		if moves != 1 {
			t.Fatalf("按下按钮 %d 时没有立即移动", button)
		}
		msg, _ := s.State.MySelf.GetMessage()
		s.State.MySelf = NewActor(1, msg.X, msg.Y, msg.Dir)
		s.ActionLock = false
		s.mouseDownTick = time.Now().UnixMilli() - 400
		s.Update(0)
		msg, _ = s.State.MySelf.GetMessage()
		if moves != 2 || msg.Dir != 2 {
			t.Fatalf("按住按钮 %d 后没有朝新镜头下的光标移动，方向=%d，移动次数=%d", button, msg.Dir, moves)
		}
		s.OnMouse(x, y, button, 0, 0)
		if s.leftHeld || s.rightHeld || s.targetX >= 0 {
			t.Fatalf("松开按钮 %d 后仍保留连续移动", button)
		}
	}
}

// TestHeldRunDetours 验证持续跑向远处时绕行墙面和活怪，保留近距离及单击交互。
func TestHeldRunDetours(t *testing.T) {
	for _, tc := range []struct {
		name          string
		wall          bool
		tx            int
		pendingTarget int
		wantMove      int
	}{
		{"墙面", true, 17, -1, protocol.CMWalk},
		{"远处目标之间有活怪", false, 17, -1, protocol.CMWalk},
		{"指向相邻活怪", false, 10, -1, 0},
		{"单击远处", false, 17, 17, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewPlayScene(nil, &engine.ResourceManager{}, "")
			s.mapData = &mapformat.MapData{Width: 30, Height: 30, Cells: make([]mapformat.Cell, 900), CellInfos: make([]mapformat.CellInfo, 900)}
			s.State.MySelf = NewActor(1, 9, 5, 0)
			s.rightHeld, s.targetX = true, tc.pendingTarget
			if tc.wall {
				s.mapData.CellInfos[5*30+10].Collision = true
			} else {
				s.State.Actors.Add(NewActor(2, 10, 5, 0))
			}
			var ident, dir int
			s.sendMove = func(move, direction int) { ident, dir = move, direction }
			s.tryMoveStep(tc.tx, 5, true)
			if ident != tc.wantMove || ident == protocol.CMWalk && dir != 1 {
				t.Fatalf("绕行结果错误，消息=%d，方向=%d，期望消息=%d", ident, dir, tc.wantMove)
			}
		})
	}
}

// 连续跑动遇到关门时优先发送开门请求。
func TestHeldRunOpensDoorBeforeDetour(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.mapData = &mapformat.MapData{Width: 30, Height: 30, Cells: make([]mapformat.Cell, 900), CellInfos: make([]mapformat.CellInfo, 900)}
	s.mapData.At(10, 5).DoorIndex = 0x81
	s.mapData.InfoAt(10, 5).FrontDoorIndex = 0x81
	s.State.MySelf = NewActor(1, 9, 5, 0)
	s.rightHeld, s.targetX = true, -1
	s.sendMove = func(_, _ int) { t.Fatal("关门时发送了移动请求") }
	opened := false
	s.sendOpenDoor = func(id, x, y int) { opened = id == 1 && x == 10 && y == 5 }
	s.tryMoveStep(17, 5, true)
	if !opened {
		t.Fatal("没有对前方关门发送开门请求")
	}
}

// TestHeldRunDetoursAroundHolyCurtain 验证圣幕出现和消失时更新跑动路线。
func TestHeldRunDetoursAroundHolyCurtain(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.mapData = &mapformat.MapData{Width: 30, Height: 30, Cells: make([]mapformat.Cell, 900), CellInfos: make([]mapformat.CellInfo, 900)}
	s.State.MySelf = NewActor(1, 9, 5, 0)
	s.rightHeld, s.targetX = true, -1
	h := &NetHandler{playScene: s}
	h.handleMessage(protocol.MakeDefaultMsg(protocol.SMShowEvent, 42, protocol.ETHolyCurtain, 10, 5), "", "", nil)
	var ident, dir int
	s.sendMove = func(move, direction int) { ident, dir = move, direction }
	s.tryMoveStep(17, 5, true)
	if ident != protocol.CMWalk || dir != 1 {
		t.Fatalf("应绕开圣幕，移动消息=%d，方向=%d", ident, dir)
	}

	h.handleMessage(protocol.MakeDefaultMsg(protocol.SMHideEvent, 42, 0, 0, 0), "", "", nil)
	s.State.MySelf.CleanUserMsgs()
	s.ActionLock = false
	s.tryMoveStep(17, 5, true)
	if ident != protocol.CMRun || dir != 2 {
		t.Fatalf("圣幕消失后应恢复直跑，移动消息=%d，方向=%d", ident, dir)
	}
}

// TestRightHoldStartsDetourSooner 验证持续右键提前绕行，短按遇阻时仍然停留。
func TestRightHoldStartsDetourSooner(t *testing.T) {
	for _, tc := range []struct {
		name string
		held bool
	}{
		{"短按", false},
		{"持续按住", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewPlayScene(nil, &engine.ResourceManager{}, "")
			s.mapData = &mapformat.MapData{Width: 30, Height: 30, Cells: make([]mapformat.Cell, 900), CellInfos: make([]mapformat.CellInfo, 900)}
			s.cam = engine.NewCamera(ScreenWidth, ScreenHeight)
			s.State.MySelf = NewActor(1, 9, 5, 0)
			s.mapData.InfoAt(10, 5).Collision = true
			var moves, ident, dir int
			s.sendMove = func(move, direction int) { moves++; ident, dir = move, direction }
			s.Update(0)
			left, top := s.cam.ScreenToWorld(0, 0)
			x, y := float64(15*engine.TileWidth+1)-left, float64(5*engine.TileHeight+1)-top
			s.OnMouse(x, y, 1, 1, 0)
			if moves != 0 || !s.rightHeld {
				t.Fatal("初次右键遇阻应等待持续输入")
			}
			if !tc.held {
				s.OnMouse(x, y, 1, 0, 0)
			}
			s.mouseDownTick -= 150
			s.Update(0)
			if tc.held && (moves != 1 || ident != protocol.CMWalk || dir != 1) || !tc.held && moves != 0 {
				t.Fatalf("移动次数=%d，消息=%d，方向=%d", moves, ident, dir)
			}
		})
	}
}

// TestBurrowPacketChangesWalkability 验证潜地通知到达后立刻放行，出土后恢复碰撞。
func TestBurrowPacketChangesWalkability(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.mapData = &mapformat.MapData{Width: 12, Height: 12, CellInfos: make([]mapformat.CellInfo, 144)}
	monster := NewActor(2, 5, 5, 0)
	s.State.Actors.Add(monster)
	h := &NetHandler{playScene: s}
	h.handleMessage(protocol.MakeDefaultMsg(protocol.SMDigDown, 2, 5, 5, 0), "", "", nil)
	if !s.CanWalk(5, 5) {
		t.Error("潜地怪在回潜动画开始前就应停止阻挡")
	}
	h.handleMessage(protocol.MakeDefaultMsg(protocol.SMDigUp, 2, 5, 5, 0), "", "", nil)
	if s.CanWalk(5, 5) {
		t.Error("收到出土通知后怪物应恢复阻挡")
	}
}

// TestCastleDoorWalkability 验证关闭的城门阻挡三格，开启或摧毁后放行。
func TestCastleDoorWalkability(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.mapData = &mapformat.MapData{Width: 12, Height: 12, CellInfos: make([]mapformat.CellInfo, 144)}
	door := NewActor(2, 5, 5, 1)
	door.Race, door.Appearance = 99, 900
	s.State.Actors.Add(door)
	for _, state := range []struct {
		dir  int
		dead bool
		walk bool
	}{
		{dir: 1},
		{dir: 7, walk: true},
		{dir: 1, dead: true, walk: true},
	} {
		door.Dir, door.Death = state.dir, state.dead
		for x := 4; x <= 6; x++ {
			if got := s.CanWalk(x, 5); got != state.walk {
				t.Errorf("城门朝向=%d 摧毁=%t，格子 (%d,5) 可走=%t，期望 %t", state.dir, state.dead, x, got, state.walk)
			}
		}
		if !s.CanWalk(3, 5) || !s.CanWalk(5, 6) {
			t.Error("城门不应挡住门外的格子")
		}
	}
}

// TestHUDMPVisibility 验证战士 28 级开启底栏 MP 显示，其他职业无需达到该等级。
func TestHUDMPVisibility(t *testing.T) {
	for _, tc := range []struct {
		job, level, maxMP int
		want              bool
	}{
		{0, 27, 106, false}, {0, 28, 109, true},
		{1, 1, 18, true}, {2, 1, 13, true}, {0, 28, 0, false},
	} {
		st := GameState{Job: tc.job, Level: tc.level, MaxMP: tc.maxMP}
		if got := st.showsHUDMP(); got != tc.want {
			t.Errorf("职业=%d 等级=%d 最大 MP=%d，显示 MP=%t，期望 %t", tc.job, tc.level, tc.maxMP, got, tc.want)
		}
	}
}

// TestBagDoubleClick 验证第二次抬起鼠标后，武器仍在原格且药品只使用一次。
func TestBagDoubleClick(t *testing.T) {
	for _, tc := range []struct {
		name     string
		stdMode  byte
		wantUses int
	}{
		{"武器", 5, 0},
		{"药品", 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := NewPlayScene(nil, &engine.ResourceManager{}, "")
			s.State.ShowBag = true
			s.syncBagWindow()
			item := BagItem{MakeIndex: 123, Def: &ClientItemDef{StdMode: tc.stdMode}}
			s.State.BagItems[0] = &item
			uses, equips := 0, 0
			s.sendUseItem = func(makeIndex int32) {
				uses++
				if makeIndex != item.MakeIndex {
					t.Errorf("使用了错误的物品 %d", makeIndex)
				}
			}
			s.sendTakeOn = func(int32, int) { equips++ }

			x := float64(s.hudBag.AbsX() + bagGridX + 8)
			y := float64(s.hudBag.AbsY() + bagGridY + 8)
			s.OnMouse(x, y, 0, 1, 0)
			s.OnMouse(x, y, 0, 0, 0)
			if !s.itemMove.Moving || s.itemMove.Item.MakeIndex != item.MakeIndex {
				t.Fatal("单击后应拿起原格中的物品")
			}
			s.OnMouse(x, y, 0, 1, 0)
			s.OnMouse(x, y, 0, 0, 0)

			if s.itemMove.Moving || uses != tc.wantUses || equips != 0 {
				t.Errorf("双击后手持=%t，使用次数=%d，装备次数=%d", s.itemMove.Moving, uses, equips)
			}
			if got := s.State.BagItems[0]; tc.wantUses == 0 && (got == nil || *got != item) {
				t.Error("双击武器后应放回原格")
			}
		})
	}
}

// TestMapViewportKeepsOverhangingSprites 验证可视裁剪保留从边界外伸进画面的物件。
func TestMapViewportKeepsOverhangingSprites(t *testing.T) {
	view := mapViewport{left: 100, top: 200, right: 900, bottom: 800}
	tex := mapTexture{width: 96, height: 160}
	for _, tt := range []struct {
		x, y float32
		want bool
	}{
		{x: 4, y: 300},
		{x: 5, y: 300, want: true},
		{x: 899, y: 300, want: true},
		{x: 900, y: 300},
		{x: 300, y: 40},
		{x: 300, y: 41, want: true},
		{x: 300, y: 799, want: true},
		{x: 300, y: 800},
	} {
		if got := view.intersects(tt.x, tt.y, tex); got != tt.want {
			t.Errorf("坐标 (%v, %v) 的纹理可见性为 %t，预期 %t", tt.x, tt.y, got, tt.want)
		}
	}
}

// TestOffscreenFrontDefersUpload 验证离屏前景保留尺寸，但尚未使用 OpenGL 上传。
func TestOffscreenFrontDefersUpload(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.objectsLoaders[0] = &wil.File{Count: 1, Images: []*wil.Image{{
		Width: 96, Height: 160, RGBA: image.NewRGBA(image.Rect(0, 0, 96, 160)),
	}}}
	view := mapViewport{left: 100, top: 200, right: 900, bottom: 800}
	info := &mapformat.CellInfo{FrontLib: 0, FrontImage: 0}
	s.drawFrontSmall(info, 20, 12, view, [16]float32{})
	s.drawFrontLarge(info, 20, 12, view, [16]float32{})
	s.drawFrontLarge(info, 4, 0, view, [16]float32{})
	if _, cached := s.objectsCaches[0][0]; cached {
		t.Fatal("前景绘制范围确定在画面外时不应读取图像")
	}
	// 前景格子在视口下方时，高物件仍可能向上伸进画面，需要读取尺寸。
	s.drawFrontLarge(info, 4, 31, view, [16]float32{})
	if got := s.objectsCaches[0][0]; got != (mapTexture{width: 96, height: 160}) {
		t.Fatalf("离屏前景应只缓存尺寸，得到 %+v", got)
	}
}

// 验证地面物品按 ID 稳定排序，叠放物品绘制层级不随 map 遍历顺序抖动。
func TestSortedGroundItemsByID(t *testing.T) {
	s := &PlayScene{groundItems: map[int32]*GroundItemInfo{
		9: {ID: 9}, 2: {ID: 2}, 5: {ID: 5},
	}}
	got := s.sortedGroundItems()
	if len(got) != 3 || got[0].ID != 2 || got[1].ID != 5 || got[2].ID != 9 {
		t.Fatalf("地面物品排序结果=%v", got)
	}
}

// TestSameMapTeleportKeepsMapState 验证同图传送复用地图和事件，清掉旧视野物品和特效。
func TestSameMapTeleportKeepsMapState(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, t.TempDir())
	loaded := &mapformat.MapData{Width: 100, Height: 100}
	s.mapData, s.State.MapName = loaded, "0"
	oldEvents, oldEffects := s.events, s.effects
	s.groundItems[7] = &GroundItemInfo{}
	s.floatingTexts = []FloatingText{{}}
	s.focusActor = NewActor(2, 1, 1, 0)

	if err := s.LoadMap("0"); err != nil {
		t.Fatal(err)
	}
	if s.mapData != loaded || s.events != oldEvents {
		t.Fatal("同图传送应保留地图和现有地图事件")
	}
	if s.effects == oldEffects || len(s.groundItems) != 0 || len(s.floatingTexts) != 0 || s.focusActor != nil {
		t.Fatal("同图传送后旧视野仍有残留")
	}
}

// TestEscapeClosesWindows 验证一次 Esc 关闭叠加窗口，保留底栏且不会确认操作。
func TestEscapeClosesWindows(t *testing.T) {
	ui := NewUIManager(nil, nil, nil)
	st := NewGameState()
	s := &PlayScene{State: st, ui: ui, showWorldMap: true, showInspect: true}
	s.hudBottom = NewUIControl("底栏", KindWindow)
	bag := NewUIControl("背包", KindWindow)
	for _, c := range []*UIControl{s.hudBottom, bag} {
		ui.Root.AddChild(c)
		c.Visible = true
	}
	st.ShowBag, st.ShowEquip, st.ShowNpcDialog, st.ShowShop, st.InDeal = true, true, true, true, true
	cancels := 0
	s.sendDealCancel = func() { cancels++ }
	ui.Capture = bag
	modal := NewUIControl("确认", KindWindow)
	result := MrNone
	d := &DialogBox{scene: s, win: modal, buttons: []ModalResult{MrYes, MrNo}, onResult: func(m ModalResult, _ string) { result = m }}
	modal.OnKeyDown = func(_ *UIControl, key int) { d.handleKey(key) }
	ui.ShowModal(modal)
	ui.SetFocus(modal)
	s.OnKey(keyEscape, 1)
	if st.ShowBag || st.ShowEquip || st.ShowNpcDialog || st.ShowShop || st.InDeal || s.showWorldMap || s.showInspect || bag.Visible || !s.hudBottom.Visible {
		t.Fatal("关闭面板后应保留底栏")
	}
	if ui.Modal != nil || ui.Capture != nil || ui.Focused != nil || result != MrNo || cancels != 1 {
		t.Fatal("应拒绝确认、取消交易并释放输入")
	}
}

// TestSpellWhileMoving 验证施法回包不阻塞移动，也不会把人物拉回施法前的位置。
func TestSpellWhileMoving(t *testing.T) {
	for _, move := range []int{protocol.CMWalk, protocol.CMRun, protocol.CMHorseRun} {
		a := NewActor(1, 4, 4, 2)
		a.IsSelf = true
		a.Type = ActorHuman
		a.UpdateMsg(move, 5, 4, 2, 0, 0, 1000)
		a.SendMsg(protocol.SMSpell, 4, 4, 0, 0, 0)
		a.ProcMsg()
		a.SendMsg(protocol.SMSpell, 4, 4, 0, 0, 0)
		if a.spellEffectTick == 0 || a.MsgCount() != 0 || a.Dir != 2 || !a.movePlayer(2000) || !a.IsIdle() {
			t.Fatalf("移动 %d 被施法打断或阻塞", move)
		}
		a.SendMsg(protocol.SMSpell, 4, 4, 0, 0, 0)
		a.ProcMsg()
		if a.CurrentAction != protocol.SMSpell || a.CurrX != 5 || a.Rx != 5 {
			t.Fatalf("移动 %d 结束后迟到的施法消息改变了位置", move)
		}
	}
}

// TestFireWallFrames 验证相邻火焰错帧播放，延迟更新时保留未满一帧的时间。
func TestFireWallFrames(t *testing.T) {
	events := NewEventManager()
	a := &MapEvent{ServerID: 1, EType: protocol.ETFire, X: 4, Y: 4}
	b := &MapEvent{ServerID: 2, EType: protocol.ETFire, X: 5, Y: 4}
	events.AddEvent(a)
	events.AddEvent(b)
	if a.Frame == b.Frame {
		t.Fatal("相邻火焰不应同步播放")
	}
	start, frame := a.LastTick, a.Frame
	events.Update(start + 205)
	if a.Frame != frame+2 || a.LastTick != start+140 {
		t.Fatal("火墙帧时间未正确累计")
	}
	events.Update(start + 420)
	if a.Frame%6 != frame {
		t.Fatal("六帧后应回到原帧")
	}
}

// TestPerAreaTileCachesIsolated 验证不同 BackArea/MiddleArea 使用独立纹理缓存，同图像索引互不串图。
func TestPerAreaTileCachesIsolated(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	_, c0 := s.getTilesLoader(0)
	_, c7 := s.getTilesLoader(7)
	c0[5] = mapTexture{id: 101, width: 96, height: 64}
	c7[5] = mapTexture{id: 207, width: 96, height: 64}
	if got := s.tilesCaches[0][5].id; got != 101 {
		t.Fatalf("BackArea 0 cache polluted: got %d, want 101", got)
	}
	if got := s.tilesCaches[7][5].id; got != 207 {
		t.Fatalf("BackArea 7 cache mismatch: got %d, want 207", got)
	}

	_, m0 := s.getSmTilesLoader(0)
	_, m2 := s.getSmTilesLoader(2)
	m0[3] = mapTexture{id: 301, width: 48, height: 32}
	m2[3] = mapTexture{id: 302, width: 48, height: 32}
	if s.smTilesCaches[0][3].id != 301 || s.smTilesCaches[2][3].id != 302 {
		t.Fatalf("MiddleArea caches collided: area0=%d area2=%d", s.smTilesCaches[0][3].id, s.smTilesCaches[2][3].id)
	}
}

// 新增的右下角地图区域仍按 48×32 像素一格拾取，底栏下方不触发移动。
func TestNativeViewportInput(t *testing.T) {
	if resolutions[resIdx] != [2]int{1024, 768} || ScreenWidth != 1024 || ScreenHeight != 768 {
		t.Fatal("默认窗口和逻辑视口应为 1024×768")
	}
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.cam = engine.NewCamera(ScreenWidth, ScreenHeight)
	s.mapData = &mapformat.MapData{Width: 64, Height: 64, CellInfos: make([]mapformat.CellInfo, 64*64)}
	s.State.MySelf = NewActor(1, 32, 32, 0)
	s.Update(0)
	wx, wy := s.cam.ScreenToWorld(512, 306)
	if wx != 32.5*engine.TileWidth || wy != 32.5*engine.TileHeight || s.cam.Zoom != 1 {
		t.Fatalf("角色未以原尺寸居中: %v,%v zoom=%v", wx, wy, s.cam.Zoom)
	}
	var moves, targetX, targetY int
	s.sendMove = func(_, _ int) {
		moves++
		// 发出移动后客户端会清空目标，在发送时记录鼠标指向的格子。
		targetX, targetY = s.targetX, s.targetY
	}
	s.OnMouse(992, 613, 0, 1, 0)
	if moves != 0 {
		t.Fatal("点击底栏侧边触发了移动")
	}
	s.OnMouse(992, 562, 0, 1, 0)
	if moves != 1 || targetX != 42 || targetY != 40 {
		t.Fatalf("新增视野内的移动目标为 (%d,%d)，发送 %d 次", targetX, targetY, moves)
	}
}
