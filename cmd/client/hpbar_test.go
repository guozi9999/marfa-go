// 本文件验证角色状态和头顶血量的协议处理。
package main

import (
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"testing"

	"github.com/guozi9999/marfago/internal/engine"
	"github.com/guozi9999/marfago/internal/protocol"
	"github.com/guozi9999/marfago/internal/wil"
)

// TestQueuedMovePreservesEquipmentAppearance 验证先收到的移动消息不会覆盖较新的装备外观。
func TestQueuedMovePreservesEquipmentAppearance(t *testing.T) {
	h := &NetHandler{playScene: NewPlayScene(nil, &engine.ResourceManager{}, "")}
	a := NewActor(2, 15, 15, 2)
	h.playScene.State.Actors.Add(a)
	const armed = 2<<8 | 4<<16 | 2<<24
	const bare = 2 << 24
	for _, change := range []struct{ old, next int }{{bare, armed}, {armed, bare}, {armed, 0}} {
		a.CurrentAction = 0
		a.SendMsg(protocol.SMWalk, 16, 15, 2, change.old, 0)
		var body [8]byte
		binary.LittleEndian.PutUint32(body[:], uint32(change.next))
		h.HandleMessage(protocol.MakeDefaultMsg(protocol.SMFeatureChanged, a.RecogID, 0, 0, 0), string(body[:]), "")
		a.ProcMsg()
		_, dress, weapon, hair := protocol.ParseHumanFeature(int32(change.next))
		if a.CurrentAction != protocol.SMWalk || a.Dress != int(dress) || a.Weapon != int(weapon) || a.Hair != int(hair) {
			t.Fatalf("动作=%d，衣服/武器/发型=%d/%d/%d，期望行走且外观=%d/%d/%d", a.CurrentAction, a.Dress, a.Weapon, a.Hair, dress, weapon, hair)
		}
	}
}

// TestReadyActionOpenHealthStateBit 验证移动/出现消息按 charStatus 的
// STATE_OPENHEATH 位（$02）重置头顶血条开关（Delphi ReadyAction，
// Actor.pas:1452-1463）。
func TestReadyActionOpenHealthStateBit(t *testing.T) {
	moveIdents := []int{
		protocol.SMWalk, protocol.SMRun, protocol.SMTurn, protocol.SMRush,
		protocol.SMRushKung, protocol.SMBackStep, protocol.SMHorseRun,
		protocol.SMDigUp, protocol.SMAlive,
	}
	for _, ident := range moveIdents {
		// 带 STATE_OPENHEATH 位 → 开启
		a := &Actor{}
		a.ReadyAction(ActorMsg{Ident: ident, State: 0x02})
		if !a.ShowHP {
			t.Errorf("Ident=%d State=0x02: ShowHP = false, want true", ident)
		}
		// 无该位 → 关闭
		a.ReadyAction(ActorMsg{Ident: ident, State: 0})
		if a.ShowHP {
			t.Errorf("Ident=%d State=0: ShowHP = true, want false", ident)
		}
	}

	// 死亡中的角色不重置（Delphi not m_boDeath 守卫，Actor.pas:1452）
	d := &Actor{Death: true, ShowHP: true}
	d.ReadyAction(ActorMsg{Ident: protocol.SMWalk, State: 0})
	if !d.ShowHP {
		t.Error("死亡角色不应被移动消息重置血条开关")
	}
}

// TestQueuedMovePreservesLatestPoison 验证排队的动作不会覆盖施毒或解毒回包。
func TestQueuedMovePreservesLatestPoison(t *testing.T) {
	h := &NetHandler{playScene: NewPlayScene(nil, &engine.ResourceManager{}, "")}
	const actorID int32 = 2
	body := charDescBody(0, 0)
	h.HandleMessage(protocol.MakeDefaultMsg(protocol.SMTurn, actorID, 15, 15, 0), body, protocol.EncodeBuffer([]byte(body)))
	a := h.playScene.State.Actors.Get(actorID)
	if a == nil {
		t.Fatal("转向消息未创建角色")
	}
	a.ProcMsg()
	for _, poison := range []uint16{0x4000, 0x8000, 0} {
		a.CurrentAction = 0
		a.SendMsg(protocol.SMWalk, 16, 15, 2, 0, int(a.State))
		h.HandleMessage(protocol.MakeDefaultMsg(protocol.SMCharStatusChanged, actorID, poison, 0, 0), "", "")
		a.ProcMsg()
		if a.CurrentAction != protocol.SMWalk || uint32(a.State) != uint32(poison)<<16 {
			t.Fatalf("移动动作=%d，角色状态=%08x，期望移动且状态为 %08x", a.CurrentAction, uint32(a.State), uint32(poison)<<16)
		}
	}
}

// TestParseCharDesc 验证 TCharDesc{feature, charStatus} 解析。
func TestParseCharDesc(t *testing.T) {
	// 8 字节小端 {feature=0x11223344, status=0x00000002}
	body := string([]byte{0x44, 0x33, 0x22, 0x11, 0x02, 0x00, 0x00, 0x00})
	feature, status, ok := parseCharDesc(body)
	if !ok {
		t.Fatal("8 字节 body 应解析成功")
	}
	if feature != 0x11223344 {
		t.Errorf("feature = %x, want 0x11223344", feature)
	}
	if status != 0x02 {
		t.Errorf("status = %x, want 0x02", status)
	}

	// 短 body 失败
	if _, _, ok := parseCharDesc("abc"); ok {
		t.Error("短 body 不应解析成功")
	}
}

// TestActorLabelReceivesInitialStats 验证名字和血量在角色首次出现时即可读取。
func TestActorLabelReceivesInitialStats(t *testing.T) {
	h := &NetHandler{playScene: NewPlayScene(nil, &engine.ResourceManager{}, "")}
	for _, tc := range []struct {
		id   int32
		race int
		name string
		hp   uint16
	}{
		{2, 0, "玩家", 25}, {3, 51, "鸡", 10}, {4, protocol.RCMerchant, "铁匠铺老板", 15},
	} {
		body := charDescBody(tc.race, 0)
		raw := protocol.EncodeBuffer([]byte(body)) + protocol.EncodeString(tc.name)
		h.HandleMessage(protocol.MakeDefaultMsg(protocol.SMTurn, tc.id, 15, 15, 0), body, raw)
		h.HandleMessage(protocol.MakeDefaultMsg(protocol.SMHealthSpellChanged, tc.id, tc.hp, 0, tc.hp), "", "")
		a := h.playScene.State.Actors.Get(tc.id)
		if a == nil || a.UserName != tc.name || a.HP != int(tc.hp) || a.MaxHP != int(tc.hp) {
			t.Errorf("首次出现缺少名称或血量: %s", tc.name)
		}
	}
}

// 使用两帧不同姿态的合成怪物素材，验证血条跟随当前帧且不被边缘特效拉高。
func TestBossHealthBarFollowsBody(t *testing.T) {
	frame := func(top int, hotY int16) *wil.Image {
		rgba := image.NewRGBA(image.Rect(0, 0, 160, 192))
		solid := image.NewUniform(color.RGBA{255, 255, 255, 255})
		for _, r := range []image.Rectangle{
			image.Rect(50, top, 110, 180), // 身体
			image.Rect(5, 5, 25, 130),     // 侧面武器
			image.Rect(76, 7, 84, 12),     // 头顶光点
			image.Rect(80, 20, 81, top),   // 细线
		} {
			draw.Draw(rgba, r, solid, image.Point{}, draw.Src)
		}
		return &wil.Image{Width: 160, Height: 192, HotX: -56, HotY: hotY, RGBA: rgba}
	}
	res := &engine.ResourceManager{}
	res.Mon[0] = &wil.File{Count: 2, Images: []*wil.Image{frame(60, -160), frame(100, -168)}}
	s := &PlayScene{resources: res}
	a := &Actor{Type: ActorMonster, Race: 19, MaxHP: 100}
	const worldY = 320
	var nameY float32
	for _, tc := range []struct{ frame, top int }{{0, -100}, {1, -68}, {0, -100}, {2, -100}} {
		a.CurrentFrame = tc.frame
		layout := s.actorLabelLayout(a, 240, worldY, 12, 14, true)
		_, top, _, _ := a.spriteBounds(0, float64(tc.top), 0, 0)
		gap := worldY + float32(top) - (layout.hpBarY + 5)
		if gap < 3.5 || gap > 4.5 {
			t.Fatalf("帧 %d 血条间距 %.1f，期望约 4 像素", tc.frame, gap)
		}
		if layout.hpTextY != layout.hpBarY-15 || layout.chatAnchorY != layout.hpTextY {
			t.Fatalf("血量与气泡未随血条移动: %+v", layout)
		}
		if nameY != 0 && layout.nameY != nameY {
			t.Fatalf("名称随攻击动作跳动: %v -> %v", nameY, layout.nameY)
		}
		nameY = layout.nameY
	}
}

func TestMonsterBarFallbacks(t *testing.T) {
	blank := &wil.Image{Width: 120, Height: 140, RGBA: image.NewRGBA(image.Rect(0, 0, 120, 140))}
	if _, ok := monsterBodyTop(blank); ok {
		t.Fatal("透明帧不能作为主体")
	}
	for x := 0; x < 36; x++ {
		blank.RGBA.Pix[4*x+3] = 255
	}
	if _, ok := monsterBodyTop(blank); ok {
		t.Fatal("单行特效不能作为主体")
	}
	// 小怪攻击时的武器帧很高，血条仍取普通站姿高度。
	small := &wil.Image{Width: 40, Height: 60, HotX: 4, HotY: -44, RGBA: image.NewRGBA(image.Rect(0, 0, 40, 60))}
	draw.Draw(small.RGBA, small.RGBA.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(blank.RGBA, blank.RGBA.Bounds(), image.White, image.Point{}, draw.Src)
	blank.HotY = -124
	res := &engine.ResourceManager{}
	res.Mon[0] = &wil.File{Count: 2, Images: []*wil.Image{small, blank}}
	s := &PlayScene{resources: res}
	a := &Actor{Type: ActorMonster, Race: 19, CurrentFrame: 1}
	got := s.actorLabelLayout(a, 240, 160, 12, 14, true)
	if got.hpBarY != 95 || len(s.monsterTopCache) != 0 {
		t.Fatalf("小怪布局改变: %+v", got)
	}
}
