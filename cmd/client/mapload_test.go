// 验证异步切图期间的网络消息顺序和失败反馈。
package main

import (
	"encoding/binary"
	"net"
	"testing"
	"time"

	"github.com/guozi9999/marfago/internal/engine"
	"github.com/guozi9999/marfago/internal/mapformat"
	"github.com/guozi9999/marfago/internal/protocol"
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

// 自身传送先播放收缩动画，延迟切图后在落点播放展开动画。
func TestPumpPlaysTeleportHideBeforeMapChange(t *testing.T) {
	state := NewGameState()
	state.MapName = "same"
	oldActor := NewActor(7, 1, 1, 0)
	state.MySelf = oldActor
	state.Actors.Add(oldActor)
	m := &mapformat.MapData{Width: 2, Height: 1, CellInfos: make([]mapformat.CellInfo, 2)}
	h := &NetHandler{playScene: &PlayScene{State: state, mapData: m}}
	h.enqueue(netEvent{msg: protocol.MakeDefaultMsg(protocol.SMSpaceMoveHide2, 7, 0, 0, 0)})
	h.enqueue(netEvent{msg: protocol.MakeDefaultMsg(protocol.SMClearObjects, 0, 0, 0, 0)})
	h.enqueue(netEvent{msg: protocol.MakeDefaultMsg(protocol.SMChangeMap, 7, 1, 0, 0), body: "same"})
	h.enqueue(netEvent{msg: protocol.MakeDefaultMsg(protocol.SMSpaceMoveShow2, 7, 0, 0, 0)})
	h.Pump()
	if oldActor.ScrollHideState != 1 || state.MySelf != oldActor || state.MySelf.CurrX != 1 {
		t.Fatal("收缩动画期间不应提前应用切图")
	}
	h.teleportHoldUntil = time.Now().UnixMilli() - 1
	h.Pump()
	actor := state.MySelf
	if actor == oldActor || actor == nil || actor.CurrX != 1 || actor.CurrY != 0 || actor.ScrollHideState != 3 {
		t.Fatalf("收缩结束后未切图或未播放展开动画：%+v", actor)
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
