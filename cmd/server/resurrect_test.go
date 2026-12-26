// 验证自动复活时的地图、角色位置和血量回包。
package main

import (
	"bufio"
	"testing"
	"time"

	"github.com/guozi9999/marfago/internal/protocol"
)

// TestAutoResurrectChangesMap 验证客户端先切到安全区地图，再接收复活和血量。
func TestAutoResurrectChangesMap(t *testing.T) {
	server, session, conn := startMinimapServer(t)
	zones := globalSafeZones.zones
	globalSafeZones.zones = []SafeZone{{MapName: "safe", X: 3, Y: 4, Radius: 1}}
	t.Cleanup(func() { globalSafeZones.zones = zones })

	origin, safe := newTestEnv(10, 10), newTestEnv(10, 10)
	origin.Name, safe.Name = "field", "safe"
	p := NewPlayObject(session, "复活测试", 1)
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.Engine.Config.Player.ReviveHPRatio = 10
	p.MapMgr = &MapManager{maps: map[string]*Environment{"field": origin, "safe": safe}}
	p.envir, p.MapName, p.CurrX, p.CurrY = origin, origin.Name, 5, 5
	p.Death, p.WAbil.HP, p.WAbil.MaxHP = true, 0, 100
	p.lastRegenTick = time.Now().Add(-time.Minute).UnixMilli()
	origin.AddObject(5, 5, OS_MOVINGOBJECT, p)

	p.resurrect(server)
	p.Regenerate(server, time.Now().UnixMilli())
	if p.Death || p.WAbil.HP != 10 || p.MapName != "safe" ||
		origin.GetMovingObject(5, 5) != nil || safe.GetMovingObject(3, 4) != p {
		t.Fatal("复活后服务器地图、位置或血量不正确")
	}

	if err := conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(conn)
	seenMap, seenAlive := false, false
	for {
		frame, err := reader.ReadString('!')
		if err != nil || len(frame) < protocol.DefBlockSize+2 || frame[0] != '#' {
			t.Fatalf("读取复活回包 %q: %v", frame, err)
		}
		msg := protocol.DecodeMessage(frame[1 : 1+protocol.DefBlockSize])
		switch msg.Ident {
		case protocol.SMChangeMap:
			body := protocol.DecodeString(frame[1+protocol.DefBlockSize : len(frame)-1])
			if body != "safe" || msg.Param != 3 || msg.Tag != 4 {
				t.Fatalf("复活切图回包的地图或坐标不正确: %q %d,%d", body, msg.Param, msg.Tag)
			}
			seenMap = true
		case protocol.SMAlive:
			if !seenMap || msg.Param != 3 || msg.Tag != 4 {
				t.Fatal("复活前未发送安全区切图回包，或复活坐标错误")
			}
			seenAlive = true
		case protocol.SMHealthSpellChanged:
			if !seenAlive || msg.Param != 10 {
				t.Fatalf("复活后血量回包不正确: %d", msg.Param)
			}
			return
		}
	}
}
