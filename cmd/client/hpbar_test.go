// 本文件验证角色状态和头顶血量的协议处理。
package main

import (
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"
	"math"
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

// 怪物移动/攻击换帧时，头顶血条、血量和名称必须固定不动，不跟随当前帧；
// 血条黑框底边保持在站姿可见头顶上方约 4 像素（Boss 也不会被高举武器/翅膀拉远）。
func TestMonsterLabelsStayFixedAcrossFrames(t *testing.T) {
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
	res.Mon[0] = &wil.File{Count: 3, Images: []*wil.Image{frame(60, -160), frame(100, -168), frame(40, -200)}}
	s := &PlayScene{resources: res}
	a := &Actor{Type: ActorMonster, Race: 19, MaxHP: 100}
	const worldX, worldY = 240, 320
	a.CurrentFrame = 0
	stand := s.actorLabelLayout(a, worldX, worldY, 12, 14, true)
	x, y, w, h, ok := s.actorStandVisualBounds(a)
	if !ok {
		t.Fatal("站姿可见包围盒缺失")
	}
	_, top, _, _ := a.spriteBounds(x, y, w, h)
	if want := float32(math.Round(float64(worldY+float32(top)))) - 9; stand.hpBarY != want {
		t.Fatalf("血条 Y = %v，期望 %v（贴近站姿头顶）", stand.hpBarY, want)
	}
	if gap := worldY + float32(top) - (stand.hpBarY + 5); gap < 3.5 || gap > 4.5 {
		t.Fatalf("血条间距 %.1f，期望约 4 像素", gap)
	}
	if stand.hpTextY != stand.hpBarY-15 || stand.chatAnchorY != stand.hpTextY {
		t.Fatalf("血量/气泡位置异常: %+v", stand)
	}
	// 切换行走/攻击帧，标签位置必须完全不变。
	for _, f := range []int{1, 2, 0} {
		a.CurrentFrame = f
		if got := s.actorLabelLayout(a, worldX, worldY, 12, 14, true); got != stand {
			t.Fatalf("换帧 %d 后标签移动: %+v -> %+v", f, stand, got)
		}
	}
}

// 怪物标签必须按当前朝向的站姿帧计算包围盒：羊正面帧 40x66、侧面帧 56x47，
// 只用 dir=0 的帧会把侧身怪物的血条抬高约 27px、名称压到头顶。
func TestMonsterLabelFollowsDirectionStandFrame(t *testing.T) {
	opaque := func(w, h int, hotX, hotY int16) *wil.Image {
		rgba := image.NewRGBA(image.Rect(0, 0, w, h))
		draw.Draw(rgba, rgba.Bounds(), image.White, image.Point{}, draw.Src)
		return &wil.Image{Width: w, Height: h, HotX: hotX, HotY: hotY, RGBA: rgba}
	}
	const count = 51
	images := make([]*wil.Image, count)
	for i := range images {
		images[i] = &wil.Image{}
	}
	images[0] = opaque(40, 66, 13, -36)  // dir=0 正面站姿
	images[50] = opaque(56, 47, -8, -13) // dir=5 侧面站姿（MA19: Start 0, Frame 4, Skip 6）
	res := &engine.ResourceManager{}
	res.Mon[0] = &wil.File{Count: count, Images: images}
	s := &PlayScene{resources: res}
	a := &Actor{
		Type: ActorMonster, Race: 52, Appearance: 0, Dir: 5, CurrentFrame: 50, MaxHP: 20,
		MonAction: &MonsterAction{ActStand: ActionInfo{Start: 0, Frame: 4, Skip: 6}},
	}
	const worldX, worldY = 106, 153
	layout := s.actorLabelLayout(a, worldX, worldY, 12, 14, true)
	// 侧面帧放大后 top = 153 + 16 + (-13-16)*1.2 = 134.2，血条黑框底边应贴头顶 4px。
	if layout.hpBarY != 125 {
		t.Fatalf("侧面站姿血条 Y = %v，期望 125（紧贴侧面头顶）", layout.hpBarY)
	}
	if layout.nameY != 156 {
		t.Fatalf("侧面站姿名称 Y = %v，期望 156（身体中线）", layout.nameY)
	}
	if layout.centerX != 130 {
		t.Fatalf("侧面站姿水平中心 = %v，期望 130（固定格心）", layout.centerX)
	}
	a.Dir = 0
	a.CurrentFrame = 0
	if front := s.actorLabelLayout(a, worldX, worldY, 12, 14, true); front.hpBarY != 98 {
		t.Fatalf("正面站姿血条 Y = %v，期望 98", front.hpBarY)
	}
}

func TestMonsterBarFallbacks(t *testing.T) {
	blank := &wil.Image{Width: 120, Height: 140, RGBA: image.NewRGBA(image.Rect(0, 0, 120, 140))}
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
	if got.hpBarY != 95 {
		t.Fatalf("小怪布局改变: %+v", got)
	}
}
