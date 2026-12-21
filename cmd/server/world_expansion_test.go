// 本文件使用实际地图验证新增地图的直达、退出和刷怪。
package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guozi9999/marfago/internal/protocol"
	"github.com/guozi9999/marfago/internal/worldexpansion"
)

// TestWorldExpansion 验证公开地图和原先缺少常规刷新点的怪物。
func TestWorldExpansion(t *testing.T) {
	mapDir := os.Getenv("MIRGO_TEST_MAP_DIR")
	if mapDir == "" {
		t.Skip("需要 MIRGO_TEST_MAP_DIR 指定原始地图目录")
	}
	configDir := filepath.Join("..", "..", "serverconfig")
	maps := NewMapManager(mapDir)
	if err := maps.LoadAllMaps(); err != nil {
		t.Fatal(err)
	}
	maps.InitRoutes(configDir)
	maps.InitMapFlags(configDir)
	maps.InitMiniMaps(configDir)
	engine := NewUserEngine(nil, maps)
	engine.Config = &ServerConfig{}
	rates := defaultGameplayRates()
	rates.SpawnMultiplier = 1
	engine.Config.gameplay.Store(&rates)
	var err error
	engine.MonsterDB, err = LoadMonsterDB(filepath.Join(configDir, "monsters", "monster_db.jsonc"))
	if err != nil {
		t.Fatal(err)
	}
	engine.monGenPath = filepath.Join(configDir, "monsters", "mon_gen.jsonc")
	engine.LoadMonGen()
	if len(maps.expansionEntries) != 26 {
		t.Fatalf("实际加载 %d 张新增地图，期望 26 张", len(maps.expansionEntries))
	}
	trialScarecrowCounts := make(map[string]int)
	for _, entry := range engine.MonGenList {
		if !strings.HasPrefix(strings.ToLower(entry.MapName), "d5x_trial") {
			continue
		}
		if entry.ZenTime != trialScarecrowZenTime {
			t.Errorf("试炼地图 %s 刷新间隔为 %d ms，期望 %d", entry.MapName, entry.ZenTime, trialScarecrowZenTime)
		}
		if entry.MonName == trialScarecrowMonster {
			trialScarecrowCounts[entry.MapName] = entry.Count
		}
	}
	if len(trialScarecrowCounts) != 6 {
		t.Fatalf("试炼地图稻草人刷新点 %d 个，期望 6 个", len(trialScarecrowCounts))
	}
	for mapName, count := range trialScarecrowCounts {
		if count < 100 {
			t.Errorf("试炼地图 %s 稻草人数量 %d，未按地图大小铺满", mapName, count)
		}
	}

	// 排除旧地图的刷新点，逐条验证新增地图能通过正常调度生成怪物。
	original := make(map[string]bool)
	var added []MonGenEntry
	for _, entry := range engine.MonGenList {
		if _, ok := maps.expansionEntries[maps.FindMap(entry.MapName)]; ok {
			added = append(added, entry)
		} else {
			original[entry.MonName] = true
		}
	}
	missing := make(map[string]bool)
	for _, def := range engine.MonsterDB.Monsters {
		if !original[def.Name] {
			missing[def.Name] = true
		}
	}
	if len(missing) != 107 {
		t.Fatalf("原始地图缺少刷新的种类 %d，期望 107", len(missing))
	}
	engine.MonGenList = added
	now := time.Now().UnixMilli()
	for range len(added) {
		engine.processMonsterSpawns(nil, now)
		if engine.MonGenList[len(added)-1].LastTick != 0 {
			break
		}
	}
	firstIDs := make([]int32, len(engine.MonGenList))
	for i := range engine.MonGenList {
		entry := &engine.MonGenList[i]
		if len(entry.LiveList) != entry.Count {
			t.Errorf("%s 的 %s 刷出 %d 只，期望 %d", entry.MapName, entry.MonName, len(entry.LiveList), entry.Count)
		}
		for _, mon := range entry.LiveList {
			delete(missing, mon.Name)
		}
		if len(entry.LiveList) > 0 {
			first := entry.LiveList[0]
			firstIDs[i] = first.ID
			first.Death = true
			first.envir.RemoveObject(first.CurrX, first.CurrY, OS_MOVINGOBJECT, first)
		}
	}
	for range len(added) {
		engine.processMonsterSpawns(nil, now+int64(time.Hour/time.Millisecond))
		if engine.MonGenList[len(added)-1].LastTick != now {
			break
		}
	}
	for i, entry := range engine.MonGenList {
		if len(entry.LiveList) != entry.Count || entry.LiveList[0].ID == firstIDs[i] {
			t.Errorf("%s 的 %s 未按预期补刷", entry.MapName, entry.MonName)
		}
	}
	castleConfig, err := LoadCastleConfig(configDir)
	if err != nil {
		t.Fatal(err)
	}
	castle := NewCastleObject(*castleConfig)
	castle.SpawnCastleStructures(engine, now)
	for _, mon := range engine.Monsters {
		delete(missing, mon.Name)
	}
	if len(missing) != 0 {
		t.Fatalf("未生成的怪物 %v", missing)
	}

	var config struct{ Routes []MapRoute }
	if err := json.Unmarshal(worldexpansion.Config, &config); err != nil {
		t.Fatal(err)
	}
	for _, route := range maps.routes {
		if strings.HasPrefix(strings.ToLower(route.DstMap), "d5x_trial") {
			t.Errorf("试炼地图只能通过传送员进入，发现坐标入口 %+v", route)
		}
	}
	for _, route := range config.Routes {
		source, target := maps.FindMap(route.SrcMap), maps.FindMap(route.DstMap)
		if source == nil || target == nil || !source.CanWalkEx(route.SrcX, route.SrcY, true) ||
			!target.CanWalkEx(route.DstX, route.DstY, true) ||
			maps.FindRoute(route.SrcMap, route.SrcX, route.SrcY) == nil ||
			maps.FindRoute(route.DstMap, route.DstX, route.DstY) != nil {
			t.Errorf("路线端点或落点异常 %+v", route)
		}
	}

	script := maps.buildTeleportCatalog(added, engine.MonsterDB)
	srv, session, conn := startMinimapServer(t)
	reader := bufio.NewReader(conn)
	player := NewPlayObject(session, "复活", 3)
	player.MapMgr, player.Engine = maps, engine
	npc := NewNpcObject("传送员", 10, 15)
	npc.teleportScript = script
	source := maps.FindMap("0")
	npc.envir, npc.MapName = source, source.Name
	npc.CurrX, npc.CurrY = 329, 270
	source.AddObject(npc.CurrX, npc.CurrY, OS_MOVINGOBJECT, npc)
	conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	read := func(ident uint16) string {
		t.Helper()
		for {
			frame, err := reader.ReadString('!')
			if err != nil {
				t.Fatal(err)
			}
			if i := strings.IndexByte(frame, '#'); i >= 0 {
				frame = frame[i+1:]
				if len(frame) > protocol.DefBlockSize && protocol.DecodeMessage(frame[:protocol.DefBlockSize]).Ident == ident {
					return protocol.DecodeString(frame[protocol.DefBlockSize : len(frame)-1])
				}
			}
		}
	}
	click := func(label string) {
		player.ProcessMessage(SendMessage{Ident: protocol.CMMerchantDlgSelect, Param1: int(npc.ID), Msg: "@" + label}, srv)
	}
	visited := make(map[string]bool)
	roots := []string{"teleport-deep-dungeons"}
	for _, region := range teleportMapRegions {
		key := "teleport-dangerous-maps-" + region.key
		if script.Labels[key] == nil {
			continue
		}
		roots = append(roots, key)
	}
	for _, root := range roots {
		for page, previous := root, ""; page != ""; {
			section := script.Labels[page][0]
			next := ""
			for _, tag := range extractDialogLabels(strings.Join(section.SayText, "\\")) {
				if !strings.HasPrefix(tag, root+"-dest-") {
					if strings.HasPrefix(tag, root+"-page-") && tag != previous {
						next = tag
					}
					continue
				}
				action := script.Labels[tag][0].Actions[0]
				fields := strings.Fields(action)
				target := maps.FindMap(fields[1])
				if _, ok := maps.expansionEntries[target]; !ok {
					continue
				}
				if player.envir != nil {
					player.envir.RemoveObject(player.CurrX, player.CurrY, OS_MOVINGOBJECT, player)
				}
				player.envir, player.MapName, player.CurrX, player.CurrY = source, source.Name, 330, 270
				source.AddObject(player.CurrX, player.CurrY, OS_MOVINGOBJECT, player)
				player.ProcessMessage(SendMessage{Ident: protocol.CMClickNPC, Param1: int(npc.ID)}, srv)
				read(protocol.SMMerchantSay)
				for link := root; ; {
					click(link)
					menu := read(protocol.SMMerchantSay)
					if link == page {
						break
					}
					_, after, _ := strings.Cut(menu, "<下一页/@")
					link, _, _ = strings.Cut(after, ">")
					if link == "" {
						t.Fatalf("无法翻到 %s", page)
					}
				}
				click(tag)
				name := read(protocol.SMChangeMap)
				point, ok := maps.expansionEntries[player.envir]
				if !ok || visited[name] || player.MapName != name || point != [2]int{player.CurrX, player.CurrY} || player.Gold != 0 {
					t.Fatalf("传送目的地异常 %s (%d,%d)", name, player.CurrX, player.CurrY)
				}
				visited[name] = true
				for _, route := range config.Routes {
					if route.SrcMap == name && abs(route.SrcX-point[0])+abs(route.SrcY-point[1]) == 1 {
						player.CheckMapRoute(srv, [2]int{route.SrcX, route.SrcY})
						if returned := read(protocol.SMChangeMap); !strings.EqualFold(returned, route.DstMap) {
							t.Errorf("%s 返回到 %s，期望 %s", name, returned, route.DstMap)
						}
						break
					}
				}
			}
			previous, page = page, next
		}
	}
	if len(visited) != 18 {
		t.Errorf("通过 NPC 实际直达 %d 张地图，期望 18（测试演武场不进入传送目录）", len(visited))
	}
	t.Logf("验证 %d 张地图可直达、%d 条路线及 107 种对象生成", len(visited), len(config.Routes))
}
