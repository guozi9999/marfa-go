// 验证选角服务器拒绝连接后的重试入口。
package main

import (
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/guozi9999/marfago/internal/engine"
	"github.com/guozi9999/marfago/internal/protocol"
)

// 测试选角服务器拒绝连接时，帧循环能收到失败结果并展示提示。
func TestSelectServerReconnectFailureReturnsToLogin(t *testing.T) {
	oldUI := gActiveUI
	t.Cleanup(func() { gActiveUI = oldUI })
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()

	conn, peer := net.Pipe()
	t.Cleanup(func() { peer.Close() })
	sceneMgr := engine.NewSceneManager()
	login := &LoginScene{resources: &engine.ResourceManager{}}
	sceneMgr.RegisterScene(engine.SceneLogin, login)
	sceneMgr.ChangeScene(engine.SceneLogin)
	failed := false
	h := &NetHandler{
		conn: conn, done: make(chan struct{}), readDone: make(chan struct{}),
		loginScene: login, sceneMgr: sceneMgr,
		onFail: func() { failed = true },
	}
	t.Cleanup(h.Close)
	go h.ReadLoop()
	h.enqueue(netEvent{
		msg:  protocol.MakeDefaultMsg(protocol.SMSelectServerOK, 0, 0, 0, 0),
		body: fmt.Sprintf("127.0.0.1/%d/42", port),
	})
	h.Pump()
	if h.reconnect == nil || h.certification != 42 || failed {
		t.Fatal("选服消息未启动后台重连")
	}
	deadline := time.Now().Add(3 * time.Second)
	for !failed && time.Now().Before(deadline) {
		h.Pump()
		time.Sleep(time.Millisecond)
	}
	if !failed || h.reconnect != nil || login.ui.Modal == nil || sceneMgr.CurrentType() != engine.SceneLogin {
		t.Fatal("选服重连失败后未返回可重试的登录场景")
	}
}
