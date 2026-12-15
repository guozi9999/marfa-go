// 本文件验证传送员目录的分页、地图落点和收费。
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/pyq0109/mirgo/internal/mapformat"
	"github.com/pyq0109/mirgo/internal/protocol"
)

// TestTeleportCatalog 通过 NPC 对话点击每个目的地，并检查切图报文和收费。
func TestTeleportCatalog(t *testing.T) {
	maps := NewMapManager(os.Getenv("MIRGO_TEST_MAP_DIR"))
	if maps.mapDir != "" {
		if err := maps.LoadAllMaps(); err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(maps.mapDir)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if !entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), ".map") &&
				maps.FindMap(strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))) == nil {
				t.Errorf("地图文件未加载：%s", entry.Name())
			}
		}
	} else {
		for i := range 85 {
			name := fmt.Sprintf("D%03d", i)
			env := newTestEnv(3, 3)
			env.Name = name
			env.Cells[4].Flag = 1
			maps.maps[strings.ToLower(name)] = env
		}
	}
	configDir := filepath.Join("..", "..", "serverconfig")
	engine := NewUserEngine(nil, maps)
	engine.Config = &ServerConfig{}
	var npc *NpcObject
	if maps.mapDir != "" {
		maps.InitMapFlags(configDir)
		engine.npcConfigDir = filepath.Join(configDir, "npcs")
		engine.LoadNpcs()
		for _, candidate := range engine.Npcs {
			if candidate.Name == "传送员" && candidate.MapName == "0" {
				npc = candidate
				break
			}
		}
		if npc == nil {
			t.Fatal("比奇省未加载传送员")
		}
	} else {
		source := NewEnvironment("test-source", &mapformat.MapData{
			Width: 3, Height: 3, CellInfos: make([]mapformat.CellInfo, 9),
		})
		scriptPath := filepath.Join(t.TempDir(), "teleporter.txt")
		if err := os.WriteFile(scriptPath, []byte("[@main-1]\n你好\n[@main]\n#ACT\nGOTO @main-1\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		npc = NewNpcObject("传送员", 10, 15)
		npc.MapName, npc.envir = source.Name, source
		npc.Script, npc.teleportMaps = scriptPath, maps
		source.AddObject(0, 0, OS_MOVINGOBJECT, npc)
	}
	source := npc.envir
	sourceX, sourceY, ok := findWalkableNear(source, npc.CurrX, npc.CurrY, 5)
	if !ok {
		t.Fatal("传送员附近没有可通行格")
	}

	srv, session, conn := startMinimapServer(t)
	p := NewPlayObject(session, "复活", 3)
	p.MapMgr, p.Engine, p.Gold = maps, engine, 5000010
	reader := bufio.NewReader(conn)
	read := func(ident int) (protocol.DefaultMessage, string) {
		t.Helper()
		if err := conn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
			t.Fatal(err)
		}
		for {
			frame, err := reader.ReadString('!')
			if err != nil {
				t.Fatalf("读取消息 %d：%v", ident, err)
			}
			if strings.HasPrefix(frame, "*") {
				if _, err := conn.Write([]byte("*")); err != nil {
					t.Fatal(err)
				}
				frame = strings.TrimPrefix(frame, "*")
			}
			if len(frame) < protocol.DefBlockSize+2 || frame[0] != '#' {
				continue
			}
			head := protocol.DecodeMessage(frame[1 : 1+protocol.DefBlockSize])
			if int(head.Ident) == ident {
				return head, protocol.DecodeString(frame[1+protocol.DefBlockSize : len(frame)-1])
			}
		}
	}
	click := func(label string) {
		t.Helper()
		p.ProcessMessage(SendMessage{Ident: protocol.CMMerchantDlgSelect, Param1: int(npc.ID), Msg: "@" + label}, srv)
	}
	open := func() string {
		t.Helper()
		if p.envir != nil {
			p.envir.RemoveObject(p.CurrX, p.CurrY, OS_MOVINGOBJECT, p)
		}
		p.envir, p.MapName, p.CurrX, p.CurrY = source, npc.MapName, sourceX, sourceY
		source.AddObject(sourceX, sourceY, OS_MOVINGOBJECT, p)
		p.ProcessMessage(SendMessage{Ident: protocol.CMClickNPC, Param1: int(npc.ID)}, srv)
		_, body := read(protocol.SMMerchantSay)
		if !strings.Contains(body, "<所有地图直达/@all-maps>") {
			t.Fatalf("缺少目录链接：%q", body)
		}
		return body
	}
	open()
	click("all-maps")
	_, body := read(protocol.SMMerchantSay)
	groups := extractDialogLabels(body)
	seen := make(map[string]bool)
	for _, group := range groups {
		if !strings.HasPrefix(group, "all-maps-group-") {
			continue
		}
		open()
		click("all-maps")
		read(protocol.SMMerchantSay)
		click(group)
		_, body = read(protocol.SMMerchantSay)
		for _, page := range extractDialogLabels(body) {
			if !strings.HasPrefix(page, "all-maps-page-") {
				continue
			}
			open()
			click("all-maps")
			read(protocol.SMMerchantSay)
			click(group)
			read(protocol.SMMerchantSay)
			click(page)
			_, body = read(protocol.SMMerchantSay)
			for _, dest := range extractDialogLabels(body) {
				if !strings.HasPrefix(dest, "all-maps-dest-") {
					continue
				}
				open()
				click("all-maps")
				read(protocol.SMMerchantSay)
				click(group)
				read(protocol.SMMerchantSay)
				click(page)
				read(protocol.SMMerchantSay)
				gold := p.Gold
				click(dest)
				head, name := read(protocol.SMChangeMap)
				paid, _ := read(protocol.SMGoldChanged)
				env := maps.FindMap(name)
				if env == nil || env != p.envir || seen[name] || !env.CanWalkEx(int(head.Param), int(head.Tag), true) ||
					p.Gold != gold-2000 || int(paid.Recog) != p.Gold {
					t.Fatalf("%s 传送结果异常：%s (%d,%d)，金币 %d", dest, name, head.Param, head.Tag, p.Gold)
				}
				seen[name] = true
			}
		}
	}
	if len(seen) != maps.GetLoadedCount() || len(seen) == 0 {
		t.Fatalf("实际直达 %d 张，服务端已加载 %d 张", len(seen), maps.GetLoadedCount())
	}
	t.Logf("逐张直达并收到切图回包：%d 张", len(seen))

	if maps.mapDir != "" {
		// 从真实对话逐条进入定点路线，校验可通行的落点和收费。
		menu := open()
		click("dangerous-maps")
		_, dangerous := read(protocol.SMMerchantSay)
		script := npc.GetScript()
		checked := 0
		for _, label := range append(extractDialogLabels(menu), extractDialogLabels(dangerous)...) {
			section := script.Labels[label]
			if len(section) == 0 || len(section[0].Actions) == 0 {
				continue
			}
			var command, mapName string
			var x, y int
			if _, err := fmt.Sscan(section[0].Actions[0], &command, &mapName, &x, &y); err != nil || !strings.EqualFold(command, "mapmove") {
				continue
			}
			open()
			if strings.HasPrefix(label, "dangerous-") {
				click("dangerous-maps")
				read(protocol.SMMerchantSay)
			}
			gold := p.Gold
			click(label)
			head, name := read(protocol.SMChangeMap)
			read(protocol.SMGoldChanged)
			if !strings.EqualFold(name, mapName) || !p.envir.CanWalkEx(int(head.Param), int(head.Tag), true) || p.Gold != gold-2000 {
				t.Fatalf("%s 传送结果异常：地图 %s，坐标 (%d, %d)，金币 %d", label, name, head.Param, head.Tag, p.Gold)
			}
			if int(head.Param) != x || int(head.Tag) != y {
				t.Logf("%s 的预设坐标 (%d, %d) 无法通行，改用 (%d, %d)", label, x, y, head.Param, head.Tag)
			}
			checked++
		}
		if checked != 15 {
			t.Fatalf("定点路线验证了 %d 条，应为 15 条", checked)
		}
		open()
		p.Gold = 1999
		click("盟重土城")
		_, reason := read(protocol.SMSysMessage)
		if reason != "传送失败：前往地图 3 需要 2000 金币，当前有 1999 金币。" || p.envir != source || p.Gold != 1999 {
			t.Fatalf("金币不足处理异常：%q，地图 %s，金币 %d", reason, p.MapName, p.Gold)
		}
		return
	}

	// 用目录目的地覆盖坏地图、坏落点和附近落点回退。
	script := npc.GetScript()
	open()
	click("all-maps-dest-0")
	_, reason := read(protocol.SMSysMessage)
	if reason != "该选项已失效，请重新与传送员交谈。" {
		t.Fatalf("过期选项提示异常：%q", reason)
	}
	for _, tc := range []struct {
		action string
		reason string
	}{
		{"MAPMOVE missing AUTO 2000", "传送失败：服务端未加载地图 missing。"},
		{"MAPMOVE D000 99 99 2000", "传送失败：落点 (99, 99) 超出地图 D000 的范围。"},
		{"MAPMOVE D000 1 1 2000", ""},
	} {
		open()
		gold := p.Gold
		script.Labels["test-destination"] = []*ScriptSection{{Actions: []string{tc.action}}}
		p.CanJmpLabels = append(p.CanJmpLabels, "test-destination")
		click("test-destination")
		if tc.reason != "" {
			_, reason := read(protocol.SMSysMessage)
			if reason != tc.reason || p.envir != source || p.Gold != gold {
				t.Fatalf("%s：%q，地图 %s，金币 %d", tc.action, reason, p.MapName, p.Gold)
			}
			continue
		}
		head, name := read(protocol.SMChangeMap)
		read(protocol.SMGoldChanged)
		if name != "D000" || !p.envir.CanWalkEx(int(head.Param), int(head.Tag), true) || p.Gold != gold-2000 {
			t.Fatalf("%s：地图 %s，坐标 (%d, %d)，金币 %d", tc.action, name, head.Param, head.Tag, p.Gold)
		}
	}
}
