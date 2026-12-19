// 验证瞬息移动在目的地图不可用时保留施法资源。
package main

import (
	"bufio"
	"testing"
	"time"

	"github.com/guozi9999/marfago/internal/protocol"
)

// TestBlinkMissingDestination 检查缺图时的原位、魔法、熟练度及失败回包。
func TestBlinkMissingDestination(t *testing.T) {
	server, session, conn := startMinimapServer(t)
	p := NewPlayObject(session, "法师", 1)
	p.Job = 1
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.envir = newTestEnv(10, 10)
	p.MapName, p.CurrX, p.CurrY = p.envir.Name, 4, 4
	p.MapMgr = NewMapManager("")
	p.WAbil.MP = 80
	p.MagicDB = &MagicDB{byID: map[int]*MagicDef{21: {Job: 1, Spell: 10}}}
	p.learnMagic(21, 0, '1')

	p.HandleSpellFull(SendMessage{Param1: 21}, server)
	if p.CurrX != 4 || p.CurrY != 4 || p.MapName != p.envir.Name ||
		p.WAbil.MP != 80 || p.findMagic(21).TrainPoint != 0 {
		t.Fatal("目的地图缺失时改变了位置、魔法或熟练度")
	}
	if err := conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(conn)
	for _, want := range []uint16{protocol.SMSysMessage, protocol.SMMagicFireFail} {
		frame, err := reader.ReadString('!')
		if err != nil || len(frame) < protocol.DefBlockSize+2 || frame[0] != '#' {
			t.Fatalf("读取瞬息移动回包 %q: %v", frame, err)
		}
		msg := protocol.DecodeMessage(frame[1 : 1+protocol.DefBlockSize])
		if msg.Ident != want {
			t.Fatalf("瞬息移动回包为 %d，期望 %d", msg.Ident, want)
		}
		if want == protocol.SMSysMessage {
			if body := protocol.DecodeString(frame[1+protocol.DefBlockSize : len(frame)-1]); body != "瞬息移动的目的地图不可用。" {
				t.Fatalf("瞬息移动提示为 %q", body)
			}
		}
	}
}
