// 本文件验证传送员目录的分页、地图落点和收费。
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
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
		maps.InitRoutes(configDir)
		engine.npcConfigDir = filepath.Join(configDir, "npcs")
		engine.LoadNpcs()
		for _, candidate := range engine.Npcs {
			if candidate.Name == "传送员" && candidate.MapName == "0" && candidate.CurrX == 328 && candidate.CurrY == 273 {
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
		npc = NewNpcObject("传送员", 10, 15)
		npc.MapName, npc.envir = source.Name, source
		npc.teleportScript = maps.buildTeleportCatalog(nil)
		source.AddObject(0, 0, OS_MOVINGOBJECT, npc)
	}
	source := npc.envir
	sourceX, sourceY, ok := findWalkableNear(source, npc.CurrX, npc.CurrY, 5)
	if !ok {
		t.Fatal("传送员附近没有可通行格")
	}

	srv, session, conn := startMinimapServer(t)
	p := NewPlayObject(session, "复活", 3)
	p.MapMgr, p.Engine, p.Gold = maps, engine, 15000010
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
		if !strings.Contains(body, "<险恶地图传送/@dangerous-maps>") {
			t.Fatalf("缺少目录链接：%q", body)
		}
		return body
	}
	script := npc.GetScript()
	type pagePath struct {
		labels []string
	}
	queue := []pagePath{{[]string{"dangerous-maps"}}}
	visited := map[string]bool{"dangerous-maps": true}
	chineseLink := regexp.MustCompile(`<[^<>]*\p{Han}[^<>]*/@([^<>]+)>`)
	seenMaps := make(map[string]bool)
	openPath := func(path []string) string {
		body := open()
		for _, label := range path {
			click(label)
			_, body = read(protocol.SMMerchantSay)
		}
		return body
	}
	townCount, shopCount := 0, 0
	deepCount := 0
	for len(queue) > 0 {
		path := queue[0].labels
		queue = queue[1:]
		body := openPath(path)
		for _, match := range chineseLink.FindAllStringSubmatch(body, -1) {
			label := match[1]
			if visited[label] || !strings.HasPrefix(label, "teleport-") {
				continue
			}
			visited[label] = true
			if !strings.Contains(label, "-dest-") {
				queue = append(queue, pagePath{append(append([]string(nil), path...), label)})
				continue
			}
			openPath(path)
			gold := p.Gold
			click(label)
			head, name := read(protocol.SMChangeMap)
			paid, _ := read(protocol.SMGoldChanged)
			env := maps.FindMap(name)
			x, y := int(head.Param), int(head.Tag)
			fee := standardTeleportFee
			deep := strings.HasPrefix(label, "teleport-deep-dungeons")
			if deep {
				deepCount++
				fee = 500000
			}
			if env == nil || env != p.envir || !env.CanWalkEx(x, y, true) ||
				p.Gold != gold-fee || int(paid.Recog) != p.Gold {
				t.Fatalf("%s 传送结果异常：%s (%d,%d)，金币 %d", label, name, x, y, p.Gold)
			}
			if title := deepDungeonTitles[strings.ToLower(name)]; deep != (title != "") ||
				deep && (!strings.Contains(match[0], title) || maps.FindRoute(name, x, y) != nil) {
				t.Fatalf("%s 的终点或落点异常：%s (%d,%d)", match[0], name, x, y)
			}
			seenMaps[env.Name] = true
			switch {
			case strings.HasPrefix(label, "teleport-towns"):
				townCount++
				var command, mapID string
				var tx, ty int
				fmt.Sscan(script.Labels[label][0].Actions[0], &command, &mapID, &tx, &ty)
				townNPC := false
				for _, station := range engine.Npcs {
					if station.envir == env && station.Name == "传送员" && station.CurrX == tx && station.CurrY == ty {
						townNPC = p.isNearNpc(station) && (x != tx || y != ty) && station.GetScript() == script
						break
					}
				}
				if !townNPC {
					t.Fatalf("%s 未落到可继续交谈的城镇传送员旁边", match[0])
				}
			case strings.HasPrefix(label, "teleport-shops"):
				shopCount++
				if maps.FindRoute(name, x, y) != nil {
					t.Fatalf("%s 落在切图触发格上", match[0])
				}
			}
		}
	}
	if len(seenMaps) != maps.GetLoadedCount() || len(seenMaps) == 0 {
		t.Fatalf("实际直达 %d 张，服务端已加载 %d 张", len(seenMaps), maps.GetLoadedCount())
	}
	t.Logf("逐张直达并收到切图回包：%d 张地图、%d 个城镇站点、%d 条商店入口、%d 条最高层路线", len(seenMaps), townCount, shopCount, deepCount)
	openPath([]string{"dangerous-maps", "teleport-deep-dungeons"})
	p.Gold = 499999
	click("teleport-deep-dungeons-dest-0")
	_, deepReason := read(protocol.SMSysMessage)
	if !strings.Contains(deepReason, "需要 500000 金币") || p.envir != source || p.Gold != 499999 {
		t.Fatalf("最高层传送金币不足处理异常：%q，地图 %s，金币 %d", deepReason, p.MapName, p.Gold)
	}
	p.Gold = 15000010
	if maps.mapDir != "" {
		if deepCount != len(deepDungeonTitles) {
			t.Fatalf("验证了 %d 条最高层路线，期望 %d 条", deepCount, len(deepDungeonTitles))
		}
		if townCount != len(townTeleports) || shopCount == 0 {
			t.Fatalf("只验证了 %d 个城镇和 %d 条商店入口", townCount, shopCount)
		}
		// 比奇老兵的旧商店和跨城链接沿用同一组真实落点。
		var veteran *NpcObject
		for _, candidate := range engine.Npcs {
			if candidate.MerchantID == "9Bsender" && candidate.MapName == "0" {
				veteran = candidate
				break
			}
		}
		if veteran == nil {
			t.Fatal("没有加载比奇老兵")
		}
		for _, route := range []struct {
			label, mapID string
			fee          int
		}{{"move01", "0106", 0}, {"move02", "0103", 0}, {"move03", "0105", 0},
			{"pay1", "11", 2000}, {"pay2", "2", 1000}, {"pay3", "4", 2000}} {
			open()
			gold := p.Gold
			veteran.GetScript().Execute(route.label, p, veteran, srv)
			head, name := read(protocol.SMChangeMap)
			if route.fee > 0 {
				read(protocol.SMGoldChanged)
			}
			point := maps.teleportLandings[p.envir]
			x, y := int(head.Param), int(head.Tag)
			if name != route.mapID || !p.envir.CanWalkEx(x, y, true) || p.Gold != gold-route.fee ||
				max(absInt(x-point[0]), absInt(y-point[1])) > 1 {
				t.Fatalf("比奇老兵 %s 传送结果异常：地图 %s，坐标 (%d,%d)，金币 %d", route.label, name, x, y, p.Gold)
			}
		}
		openPath([]string{"dangerous-maps", "teleport-towns"})
		p.Gold = 1999
		click("teleport-towns-dest-0")
		_, reason := read(protocol.SMSysMessage)
		if !strings.Contains(reason, "需要 2000 金币") || p.envir != source || p.Gold != 1999 {
			t.Fatalf("金币不足处理异常：%q，地图 %s，金币 %d", reason, p.MapName, p.Gold)
		}
		return
	}

	// 用目录目的地覆盖坏地图、坏落点和附近落点回退。
	open()
	click("teleport-maps-dest-0")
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
