// 验证异步切图期间的网络消息顺序和失败反馈。
package main

import (
	"bytes"
	"encoding/binary"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/guozi9999/marfago/internal/engine"
	"github.com/guozi9999/marfago/internal/mapformat"
	"github.com/guozi9999/marfago/internal/protocol"
	"github.com/guozi9999/marfago/internal/wil"
)

// 测试先收到的切图后外观消息和等待期间收到的新消息依序应用。
func TestPumpWaitsForMapBeforeApplyingFeature(t *testing.T) {
	state := NewGameState()
	state.MapName = "old"
	oldActor := NewActor(7, 1, 1, 0)
	state.MySelf = oldActor
	state.Actors.Add(oldActor)
	scene := &PlayScene{State: state, mapData: &mapformat.MapData{Width: 1, Height: 1}}
	results := make(chan mapLoadResult, 1)
	h := &NetHandler{playScene: scene, mapLoad: results}

	var first, second [4]byte
	binary.LittleEndian.PutUint32(first[:], uint32(protocol.MakeHumanFeature(0, 2, 3, 0)))
	binary.LittleEndian.PutUint32(second[:], uint32(protocol.MakeHumanFeature(0, 4, 5, 0)))
	change := protocol.MakeDefaultMsg(protocol.SMChangeMap, 7, 2, 3, 0)
	feature := protocol.MakeDefaultMsg(protocol.SMFeatureChanged, 7, 0, 0, 0)
	h.enqueue(netEvent{msg: change, body: "next"})
	h.enqueue(netEvent{msg: feature, body: string(first[:])})
	h.Pump()
	if state.MapName != "old" || state.MySelf != oldActor || oldActor.Dress != 0 {
		t.Fatal("地图就绪前应用了切图或外观消息")
	}

	h.enqueue(netEvent{msg: feature, body: string(second[:])})
	nextMap := &mapformat.MapData{Width: 10, Height: 10}
	results <- mapLoadResult{data: nextMap}
	h.Pump()
	actor := state.MySelf
	if state.MapName != "next" || actor == oldActor || actor.MapRef != nextMap || actor.CurrX != 2 || actor.CurrY != 3 {
		t.Fatal("切图后角色未绑定到新地图及落点")
	}
	if actor.Dress != 4 || actor.Weapon != 5 {
		t.Fatalf("外观消息未按接收顺序应用，衣服=%d，武器=%d", actor.Dress, actor.Weapon)
	}
}

// 同图传送应直接更新落点并保留已经同步的门状态。
func TestPumpKeepsOpenDoorOnSameMap(t *testing.T) {
	state := NewGameState()
	state.MapName = "same"
	m := &mapformat.MapData{
		Width: 2, Height: 1,
		Cells:     []mapformat.Cell{{DoorIndex: 0x81}, {}},
		CellInfos: make([]mapformat.CellInfo, 2),
	}
	m.OpenDoor(0, 0)
	h := &NetHandler{playScene: &PlayScene{State: state, mapData: m}}
	h.enqueue(netEvent{msg: protocol.MakeDefaultMsg(protocol.SMChangeMap, 7, 1, 0, 0), body: "same"})
	h.Pump()
	if h.mapLoad != nil || state.MySelf == nil || state.MySelf.CurrX != 1 ||
		state.MySelf.MapRef != m || !m.IsDoorOpen(0, 0) {
		t.Fatal("同图传送未立即更新落点或丢失了开门状态")
	}
}

// 自身随机传送立即更新落点，登场特效绑定切图后创建的角色。
func TestPumpPlaysTeleportArrivalAfterMapChange(t *testing.T) {
	state := NewGameState()
	state.MapName = "same"
	oldActor := NewActor(7, 1, 1, 0)
	state.MySelf = oldActor
	state.Actors.Add(oldActor)
	m := &mapformat.MapData{Width: 2, Height: 1, CellInfos: make([]mapformat.CellInfo, 2)}
	h := &NetHandler{playScene: &PlayScene{State: state, mapData: m}}
	h.enqueue(netEvent{msg: protocol.MakeDefaultMsg(protocol.SMSpaceMoveHide, 7, 0, 0, 0)})
	h.enqueue(netEvent{msg: protocol.MakeDefaultMsg(protocol.SMClearObjects, 0, 0, 0, 0)})
	h.enqueue(netEvent{msg: protocol.MakeDefaultMsg(protocol.SMChangeMap, 7, 1, 0, 0), body: "same"})
	h.enqueue(netEvent{msg: protocol.MakeDefaultMsg(protocol.SMSpaceMoveShow, 7, 1, 0, 2)})
	h.Pump()
	actor := state.MySelf
	if actor == oldActor || actor == nil || actor.CurrX != 1 || actor.CurrY != 0 {
		t.Fatal("自身传送应直接更新至落点")
	}
	effects := h.playScene.effects
	if len(effects.effects) != 1 {
		t.Fatalf("自身传送特效数 = %d，期望 1", len(effects.effects))
	}
	effect := effects.effects[0]
	if effect.Target != actor || effect.BaseIdx != 260 || effect.MaxFrame != 10 || effect.FrameTime != 30 {
		t.Fatalf("登场特效没有按原版绑定落点角色或设置帧参数：%+v", effect)
	}
}

// 旁观者的离场特效保留在旧坐标，登场消息可在新坐标创建角色。
func TestTeleportEffectsForObserver(t *testing.T) {
	state := NewGameState()
	state.Actors.Add(NewActor(7, 2, 3, 0))
	effects := NewEffectManager()
	h := &NetHandler{playScene: &PlayScene{State: state, effects: effects}}
	h.HandleMessage(protocol.MakeDefaultMsg(protocol.SMSpaceMoveHide2, 7, 0, 0, 0), "", "")
	h.HandleMessage(protocol.MakeDefaultMsg(protocol.SMDisappear, 7, 0, 0, 0), "", "")
	h.HandleMessage(protocol.MakeDefaultMsg(protocol.SMSpaceMoveShow2, 7, 4, 5, 2), "", "")
	actor := state.Actors.Get(7)
	if actor == nil || actor.CurrX != 4 || actor.CurrY != 5 || actor.Dir != 2 {
		t.Fatal("旁观者未收到正确的登场角色")
	}
	if len(effects.effects) != 2 {
		t.Fatalf("旁观者特效数 = %d，期望 2", len(effects.effects))
	}
	hide, show := effects.effects[0], effects.effects[1]
	if hide.BaseIdx != 1590 || hide.Target != nil || hide.X != 2*engine.TileWidth || hide.Y != 3*engine.TileHeight ||
		show.BaseIdx != 1600 || show.Target != actor {
		t.Fatalf("旁观者离场或登场特效错误：%+v %+v", hide, show)
	}
}

// 缺图时走真实文件读取路径，并回到可重试的登录界面。
func TestPumpReturnsToLoginOnMissingMap(t *testing.T) {
	oldUI, oldFade := gActiveUI, globalFade
	t.Cleanup(func() { gActiveUI, globalFade = oldUI, oldFade })
	conn, peer := net.Pipe()
	t.Cleanup(func() { conn.Close(); peer.Close() })
	sceneMgr := engine.NewSceneManager()
	login := &LoginScene{resources: &engine.ResourceManager{}}
	sceneMgr.RegisterScene(engine.SceneLogin, login)
	sceneMgr.ChangeScene(engine.SceneLoginNotice)
	globalFade.startOut(true, nil)
	failed := false
	h := &NetHandler{
		conn: conn, done: make(chan struct{}), sceneMgr: sceneMgr, loginScene: login,
		playScene: &PlayScene{State: NewGameState(), mapDir: t.TempDir()},
		onFail:    func() { failed = true },
	}
	h.enqueue(netEvent{msg: protocol.MakeDefaultMsg(protocol.SMNewMap, 0, 0, 0, 0), body: "missing"})
	h.enqueue(netEvent{msg: protocol.MakeDefaultMsg(protocol.SMLogon, 7, 1, 1, 0)})
	deadline := time.Now().Add(2 * time.Second)
	for !failed && time.Now().Before(deadline) {
		h.Pump()
		time.Sleep(time.Millisecond)
	}
	if !failed || sceneMgr.CurrentType() != engine.SceneLogin || login.ui.Modal == nil || globalFade.active {
		t.Fatal("缺图后未返回登录界面并弹出提示")
	}
	if h.playScene.State.MySelf != nil {
		t.Fatal("缺图后仍应用了进入游戏消息")
	}
	select {
	case <-h.done:
	default:
		t.Fatal("缺图后连接未关闭")
	}
}

// 验证地图前景裁剪读取尺寸和热点时不触发像素解码，避免走动时离屏物件挤爆缓存。
func TestReadMapTextureHeaderOnly(t *testing.T) {
	dir := t.TempDir()
	wilPath := writeSyntheticWil(t, dir, "Objects.wil", 120, 200, -10, -180)
	f, err := wil.Load(wilPath)
	if err != nil {
		t.Fatalf("wil.Load: %v", err)
	}
	defer f.Close()

	cache := make(map[int]mapTexture)
	tex := readMapTexture(cache, f, 0)
	if tex.width != 120 || tex.height != 200 || tex.hotX != -10 || tex.hotY != -180 {
		t.Fatalf("readMapTexture = %+v, want 120x200 hot=(-10,-180)", tex)
	}
	if tex.id != 0 {
		t.Fatalf("readMapTexture should not upload texture, got id=%d", tex.id)
	}
	if f.Images[0] != nil {
		t.Fatal("readMapTexture must not decode pixel data into WIL cache")
	}
}

func writeSyntheticWil(t *testing.T, dir, name string, w, h, hotX, hotY int16) string {
	t.Helper()
	var buf bytes.Buffer
	write := func(v any) { binary.Write(&buf, binary.LittleEndian, v) }
	buf.WriteString("WMAGC")
	buf.Write(make([]byte, 36))
	write(int32(1))
	write(int32(256))
	write(int32(0))
	write(int32(1)) // btVersion=0
	pal := make([]byte, 256*4)
	pal[4], pal[5], pal[6] = 0x33, 0x22, 0x11
	buf.Write(pal)
	offset := int32(buf.Len())
	write(w)
	write(h)
	write(hotX)
	write(hotY)
	write(uint32(0))
	rowBytes := (((int(w) * 8) + 31) / 32) * 4
	buf.Write(bytes.Repeat([]byte{1}, rowBytes*int(h)))

	wilPath := filepath.Join(dir, name)
	if err := os.WriteFile(wilPath, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	var wix bytes.Buffer
	wix.WriteString("WIMAG")
	wix.Write(make([]byte, 36))
	binary.Write(&wix, binary.LittleEndian, int32(1))
	binary.Write(&wix, binary.LittleEndian, int32(1))
	binary.Write(&wix, binary.LittleEndian, offset)
	wixPath := wilPath[:len(wilPath)-4] + ".wix"
	if err := os.WriteFile(wixPath, wix.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return wilPath
}
