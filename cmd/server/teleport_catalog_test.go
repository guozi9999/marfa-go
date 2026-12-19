// 本文件验证传送员目录的分页、地图落点和收费。
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guozi9999/marfago/internal/mapformat"
	"github.com/guozi9999/marfago/internal/protocol"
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
			name := fmt.Sprintf("Z%03d", i)
			env := newTestEnv(3, 3)
			env.Name = name
			env.Cells[4].Flag = 1
			maps.maps[strings.ToLower(name)] = env
		}
		for _, name := range []string{"d001", "d002", "d003"} {
			env := newTestEnv(3, 3)
			env.Name = name
			env.Cells[4].Flag = 1
			maps.maps[name] = env
		}
		shop := newTestEnv(3, 3)
		shop.Name, shop.DisplayName = "test-shop", "测试客栈"
		maps.maps[shop.Name] = shop
	}
	configDir := filepath.Join("..", "..", "serverconfig")
	engine := NewUserEngine(nil, maps)
	engine.Config = &ServerConfig{}
	var npc, veteran, mongchonVeteran, alliance *NpcObject
	if maps.mapDir != "" {
		maps.InitMapFlags(configDir)
		maps.InitRoutes(configDir)
		var err error
		engine.MonsterDB, err = LoadMonsterDB(filepath.Join(configDir, "monsters", "monster_db.jsonc"))
		if err != nil {
			t.Fatal(err)
		}
		engine.monGenPath = filepath.Join(configDir, "monsters", "mon_gen.jsonc")
		engine.LoadMonGen()
		engine.npcConfigDir = filepath.Join(configDir, "npcs")
		engine.LoadNpcs()
		for _, candidate := range engine.Npcs {
			switch {
			case candidate.Name == "传送员" && candidate.MapName == "0" && candidate.CurrX == 329 && candidate.CurrY == 270:
				npc = candidate
			case candidate.MerchantID == "9Bsender" && candidate.MapName == "0":
				veteran = candidate
			case candidate.MerchantID == "9Msender" && candidate.MapName == "3":
				mongchonVeteran = candidate
			case candidate.Name == "传送员" && candidate.MapName == "3" && candidate.CurrX == 339 && candidate.CurrY == 333:
				alliance = candidate
			}
		}
		if npc == nil || veteran == nil || mongchonVeteran == nil || alliance == nil {
			t.Fatal("缺少比奇或盟重的传送员或老兵")
		}
		if absInt(npc.CurrX-veteran.CurrX)+absInt(npc.CurrY-veteran.CurrY) != 1 ||
			!npc.envir.CanWalkEx(npc.CurrX, npc.CurrY, true) || maps.FindRoute(npc.MapName, npc.CurrX, npc.CurrY) != nil {
			t.Fatal("比奇传送员应站在老兵相邻的可通行格")
		}
	} else {
		source := NewEnvironment("test-source", &mapformat.MapData{
			Width: 3, Height: 3, CellInfos: make([]mapformat.CellInfo, 9),
		})
		npc = NewNpcObject("传送员", 10, 15)
		npc.MapName, npc.envir = source.Name, source
		engine.MonsterDB = &MonsterDB{byName: map[string]*MonsterDef{
			"鸡": {Lvl: 2, HP: 5, DCMax: 1}, "弓箭守卫": {Lvl: 200, HP: 99999, DCMax: 200}, "测试首领": {Lvl: 60, HP: 25000, DCMax: 120},
		}}
		for i := range 85 {
			engine.MonGenList = append(engine.MonGenList, MonGenEntry{MapName: fmt.Sprintf("Z%03d", i), MonName: "鸡", Count: 1})
		}
		engine.MonGenList = append(engine.MonGenList,
			MonGenEntry{MapName: "Z000", MonName: "弓箭守卫", Count: 1},
			MonGenEntry{MapName: "Z003", MonName: "测试首领", Count: 1},
			MonGenEntry{MapName: "d001", MonName: "鸡", Count: 1},
			MonGenEntry{MapName: "d002", MonName: "鸡", Count: 1},
			MonGenEntry{MapName: "d003", MonName: "测试首领", Count: 1},
		)
		npc.teleportScript = maps.buildTeleportCatalog(engine.MonGenList, engine.MonsterDB)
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
	openStation := func(station *NpcObject, x, y int) string {
		t.Helper()
		if p.envir != nil {
			p.envir.RemoveObject(p.CurrX, p.CurrY, OS_MOVINGOBJECT, p)
		}
		p.envir, p.MapName, p.CurrX, p.CurrY = station.envir, station.MapName, x, y
		p.envir.AddObject(x, y, OS_MOVINGOBJECT, p)
		p.ProcessMessage(SendMessage{Ident: protocol.CMClickNPC, Param1: int(station.ID)}, srv)
		_, body := read(protocol.SMMerchantSay)
		var wantLabels []string
		for _, region := range teleportMapRegions {
			key := "teleport-dangerous-maps-" + region.key
			if npc.GetScript().Labels[key] != nil {
				wantLabels = append(wantLabels, key)
			}
		}
		wantLabels = append(wantLabels, "teleport-deep-dungeons", "teleport-towns", "exit")
		if labels := extractDialogLabels(body); !slices.Equal(labels, wantLabels) {
			t.Fatalf("传送员首页入口异常：%q", body)
		}
		return body
	}
	open := func() string { return openStation(npc, sourceX, sourceY) }
	if alliance != nil {
		x, y, found := findWalkableNear(alliance.envir, alliance.CurrX, alliance.CurrY, 5)
		if !found {
			t.Fatal("盟重土城传送员附近没有可通行格")
		}
		openStation(alliance, x, y)
	}
	script := npc.GetScript()
	for label := range script.Labels {
		if strings.HasPrefix(label, "teleport-shops") || strings.HasPrefix(label, "teleport-maps") {
			t.Fatalf("仍生成了旧目录：%s", label)
		}
	}
	type pagePath struct {
		labels []string
	}
	queue := []pagePath{{}}
	visited := make(map[string]bool)
	chineseLink := regexp.MustCompile(`<[^<>]*\p{Han}[^<>]*/@([^<>]+)>`)
	visibleID := regexp.MustCompile(`(?i)（[a-z]*\d+）|（[a-z]*\d+ 至 [a-z]*\d+）`)
	pageFeeRe := regexp.MustCompile(`每次 (\d+) 金币`)
	dangerousMaps := make(map[string]string)
	deepMaps := make(map[string]bool)
	mapFees := make(map[string]int)
	var firstDeepFee int
	openPath := func(path []string) string {
		body := open()
		for _, label := range path {
			click(label)
			_, body = read(protocol.SMMerchantSay)
		}
		return body
	}
	townCount := 0
	deepCount := 0
	dangerousPages := 0
	for len(queue) > 0 {
		path := queue[0].labels
		queue = queue[1:]
		body := openPath(path)
		if visibleID.MatchString(body) {
			t.Fatalf("传送目录仍显示地图编号：%q", body)
		}
		pageFee := 0
		if m := pageFeeRe.FindStringSubmatch(body); m != nil {
			var err error
			pageFee, err = strconv.Atoi(m[1])
			if err != nil {
				t.Fatalf("页标题收费无效：%q", body)
			}
		} else if !strings.Contains(body, "免费）") && len(path) > 0 {
			t.Fatal("页标题缺少统一收费")
		}
		inRegion := len(path) > 0 && strings.HasPrefix(path[0], "teleport-dangerous-maps-")
		if inRegion {
			dangerousPages++
			if count := strings.Count(body, path[0]+"-dest-"); count < 1 || count > 10 {
				t.Fatalf("怪物地图第 %d 页的目的地数量异常：%q", dangerousPages, body)
			}
			if len(path) > 1 && !strings.Contains(body, "<上一页/@"+path[len(path)-2]+">") {
				t.Fatalf("怪物地图第 %d 页缺少上一页入口：%q", dangerousPages, body)
			}
		}
		for _, match := range chineseLink.FindAllStringSubmatch(body, -1) {
			label := match[1]
			if visited[label] || !strings.HasPrefix(label, "teleport-") {
				continue
			}
			visited[label] = true
			if !strings.Contains(label, "-dest-") {
				if inRegion && !strings.HasPrefix(match[0], "<下一页/@") {
					t.Fatalf("怪物地图应通过下一页浏览：%q", match[0])
				}
				queue = append(queue, pagePath{append(append([]string(nil), path...), label)})
				continue
			}
			if strings.Contains(match[0], "金币") {
				t.Fatalf("目的地名称后不应展示费用：%q", match[0])
			}
			fields := strings.Fields(script.Labels[label][0].Actions[0])
			fee, err := strconv.Atoi(fields[len(fields)-1])
			if err != nil || fee < 0 {
				t.Fatalf("目的地收费无效：%q", match[0])
			}
			openPath(path)
			p.Gold = 15000010
			gold := p.Gold
			click(label)
			head, name := read(protocol.SMChangeMap)
			env := maps.FindMap(name)
			_, free := maps.expansionEntries[env]
			if free != (fee == 0) {
				t.Fatalf("免费直达状态不符：%s", name)
			}
			if !free && fee != pageFee {
				t.Fatalf("地图 %s 收费 %d 与分组统一收费 %d 不一致", name, fee, pageFee)
			}
			if fee > 0 {
				paid, _ := read(protocol.SMGoldChanged)
				if int(paid.Recog) != gold-fee {
					t.Fatalf("金币回包异常：%s", name)
				}
			}
			x, y := int(head.Param), int(head.Tag)
			id := strings.ToLower(name)
			deep := strings.HasPrefix(label, "teleport-deep-dungeons")
			topTitle := deepDungeonTitles[id]
			if strings.HasPrefix(label, "teleport-towns") {
				if fee != 2000 {
					t.Fatalf("城镇传送收费异常：%q", match[0])
				}
			} else {
				if previous, exists := mapFees[id]; exists && previous != fee {
					t.Fatalf("地图 %s 的两个入口收费不一致：%d 与 %d", name, previous, fee)
				}
				mapFees[id] = fee
			}
			if deep {
				deepCount++
				deepMaps[id] = true
				if label == "teleport-deep-dungeons-dest-0" {
					firstDeepFee = fee
				}
			}
			if env == nil || env != p.envir || !env.CanWalkEx(x, y, true) ||
				p.Gold != gold-fee {
				t.Fatalf("%s 传送结果异常：%s (%d,%d)，金币 %d", label, name, x, y, p.Gold)
			}
			if deep && (topTitle == "" || !strings.Contains(match[0], topTitle) || maps.FindRoute(name, x, y) != nil) {
				t.Fatalf("%s 的终点或落点异常：%s (%d,%d)", match[0], name, x, y)
			}
			switch {
			case strings.HasPrefix(label, "teleport-dangerous-maps"):
				if dangerousMaps[id] != "" {
					t.Fatalf("怪物地图重复展示 %s", name)
				}
				dangerousMaps[id] = path[0]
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
			}
		}
	}
	innerFloors := make(map[string]bool)
	topFloors := make(map[string]bool)
	nonBossTops := make(map[string]bool)
	omittedFloors := make(map[string]bool)
	for _, group := range teleportDungeonGroups {
		hasBossTop := false
		for _, id := range group.top {
			if deepDungeonTitles[strings.ToLower(id)] != "" {
				hasBossTop = true
				break
			}
		}
		if !hasBossTop {
			for _, id := range group.first {
				omittedFloors[strings.ToLower(id)] = true
			}
			for _, id := range group.top {
				omittedFloors[strings.ToLower(id)] = true
			}
			for _, id := range group.inner {
				omittedFloors[strings.ToLower(id)] = true
			}
			continue
		}
		for _, id := range group.inner {
			innerFloors[strings.ToLower(id)] = true
		}
		for _, id := range group.top {
			lower := strings.ToLower(id)
			if deepDungeonTitles[lower] == "" {
				nonBossTops[lower] = true
			} else {
				topFloors[lower] = true
			}
		}
	}
	for _, spawn := range engine.MonGenList {
		if spawn.Count <= 0 || spawn.MonName == "弓箭守卫" || spawn.MonName == "练功师" {
			continue
		}
		id := strings.ToLower(spawn.MapName)
		if innerFloors[id] || teleportNoDirectMaps[id] || nonBossTops[id] || omittedFloors[id] {
			continue
		}
		if topFloors[id] {
			if !deepMaps[id] {
				t.Errorf("顶层刷怪地图未出现在最高层目录：%s", spawn.MapName)
			}
			continue
		}
		if dangerousMaps[id] == "" {
			t.Errorf("有刷怪点的地图未出现在怪物地图：%s", spawn.MapName)
		}
	}
	if maps.mapDir == "" {
		if len(dangerousMaps) != 86 || dangerousPages != 10 || dangerousMaps["test-shop"] != "" {
			t.Fatalf("怪物地图应在 10 页展示 86 个目的地，实际为 %d 页、%d 个目的地", dangerousPages, len(dangerousMaps))
		}
		if dangerousMaps["d002"] != "" || deepMaps["d002"] || !deepMaps["d003"] || dangerousMaps["d003"] != "" {
			t.Fatal("多层地图应只提供首层和顶层")
		}
		if mapFees["z000"] != 2000 || mapFees["z003"] != 2000000 {
			t.Fatalf("应按分组统一收费，Z000 为 %d，Z003 为 %d", mapFees["z000"], mapFees["z003"])
		}
	} else {
		for id, fee := range map[string]int{
			"66": 2000000, "hero1": 2000000, "h106": 2000000, "h010": deepDungeonFee,
			"d2083": deepDungeonFee, "fox03": deepDungeonFee, "ygfx3": deepDungeonFee, "ygfx1": 2000000,
			"hsdk3": deepDungeonFee, "hsdk1": 250000,
		} {
			if maps.FindMap(id) == nil {
				continue
			}
			if (dangerousMaps[id] == "" && !deepMaps[id]) || mapFees[id] != fee {
				t.Errorf("地图 %s 的传送区域为 %q，顶层标记 %v，收费 %d，期望 %d 金币", id, dangerousMaps[id], deepMaps[id], mapFees[id], fee)
			}
		}
		if maps.FindMap("hero1") != nil &&
			(dangerousMaps["hero1"] != "teleport-dangerous-maps-holy" || teleportMapTitle(maps.FindMap("hero1")) != "魔龙教主刷怪区") {
			t.Error("魔龙教主刷怪区应在圣战区域目录内显示中文名称")
		}
	}
	if maps.mapDir == "" {
		if dangerousMaps["z000"] != "teleport-dangerous-maps-basic" || dangerousMaps["z003"] != "teleport-dangerous-maps-holy" {
			t.Fatal("守卫不应抬高分组，首领应决定地图强度")
		}
	} else {
		for id, region := range map[string]string{
			"d001": "basic", "d501": "high", "d022": "danger", "66": "holy",
		} {
			if dangerousMaps[id] != "teleport-dangerous-maps-"+region {
				t.Errorf("地图 %s 所在区域为 %q，期望 %s", id, dangerousMaps[id], region)
			}
		}
		if dangerousMaps["0111"] != "" {
			t.Error("只有练功师的研究院不应出现在传送目录")
		}
		for id := range teleportNoDirectMaps {
			if maps.FindMap(id) != nil && (dangerousMaps[id] != "" || deepMaps[id]) {
				t.Errorf("幻境迷宫 %s 不应提供直接传送", id)
			}
		}
		for _, id := range []string{"d5x_trialw1", "d5x_trialw2", "d5x_trialm1", "d5x_trialm2", "d5x_trialt1", "d5x_trialt2"} {
			if maps.FindMap(id) != nil && dangerousMaps[id] != "teleport-dangerous-maps-trial" {
				t.Errorf("试炼地图 %s 所在区域为 %q，期望 trial", id, dangerousMaps[id])
			}
		}
		for _, group := range teleportDungeonGroups {
			hasBossTop := false
			for _, id := range group.top {
				if deepDungeonTitles[strings.ToLower(id)] != "" {
					hasBossTop = true
					break
				}
			}
			if !hasBossTop {
				for _, ids := range [][]string{group.first, group.top, group.inner} {
					for _, id := range ids {
						lower := strings.ToLower(id)
						if maps.FindMap(id) != nil && (dangerousMaps[lower] != "" || deepMaps[lower]) {
							t.Errorf("无首领副本 %s 不应出现在传送目录", id)
						}
					}
				}
				continue
			}
			for _, id := range group.first {
				if maps.FindMap(id) != nil && dangerousMaps[strings.ToLower(id)] == "" {
					t.Errorf("首层 %s 未出现在区域目录", id)
				}
			}
			for _, id := range group.top {
				lower := strings.ToLower(id)
				if maps.FindMap(id) == nil {
					continue
				}
				if deepDungeonTitles[lower] == "" {
					if dangerousMaps[lower] != "" || deepMaps[lower] {
						t.Errorf("非首领顶层 %s 不应进入传送目录", id)
					}
					continue
				}
				if !deepMaps[lower] {
					t.Errorf("首领顶层 %s 未出现在最高层目录", id)
				}
				if dangerousMaps[lower] != "" {
					t.Errorf("顶层 %s 不应再出现在区域目录", id)
				}
			}
			for _, id := range group.inner {
				lower := strings.ToLower(id)
				if maps.FindMap(id) != nil && (dangerousMaps[lower] != "" || deepMaps[lower]) {
					t.Errorf("中间层 %s 不应出现在传送目录", id)
				}
			}
		}
		counts := make(map[string]int)
		for _, region := range dangerousMaps {
			counts[strings.TrimPrefix(region, "teleport-dangerous-maps-")]++
		}
		t.Logf("分区数量 %v", counts)
	}
	t.Logf("逐张直达并收到切图回包：%d 页怪物地图、%d 张怪物地图、%d 个城镇站点、%d 条最高层路线", dangerousPages, len(dangerousMaps), townCount, deepCount)
	openPath([]string{"teleport-deep-dungeons"})
	p.Gold = firstDeepFee - 1
	click("teleport-deep-dungeons-dest-0")
	_, deepReason := read(protocol.SMSysMessage)
	if !strings.Contains(deepReason, fmt.Sprintf("需要 %d 金币", firstDeepFee)) || p.envir != source || p.Gold != firstDeepFee-1 {
		t.Fatalf("最高层传送金币不足处理异常：%q，地图 %s，金币 %d", deepReason, p.MapName, p.Gold)
	}
	p.Gold = 15000010
	if maps.mapDir != "" {
		if deepCount != len(deepDungeonTitles) {
			t.Fatalf("验证了 %d 条最高层路线，期望 %d 条", deepCount, len(deepDungeonTitles))
		}
		if townCount != len(townTeleports) {
			t.Fatalf("验证了 %d 个城镇站点，期望 %d 个", townCount, len(townTeleports))
		}
		// 从两位老兵的对话逐项进入商店，检查室内落点和免费行为。
		for _, shop := range []struct {
			station      *NpcObject
			label, mapID string
			x, y         int
		}{
			{veteran, "move01", "0106", 21, 11},
			{veteran, "move02", "0103", 17, 24},
			{veteran, "move03", "0105", 20, 12},
			{mongchonVeteran, "move01", "0149", 17, 25},
			{mongchonVeteran, "move02", "0159", 5, 16},
			{mongchonVeteran, "move03", "0158", 22, 12},
		} {
			p.envir.RemoveObject(p.CurrX, p.CurrY, OS_MOVINGOBJECT, p)
			station := shop.station
			x, y, ok := findWalkableNear(station.envir, station.CurrX, station.CurrY, 5)
			if !ok {
				t.Fatalf("%s 附近没有可通行格", station.Name)
			}
			p.envir, p.MapName, p.CurrX, p.CurrY = station.envir, station.MapName, x, y
			p.envir.AddObject(x, y, OS_MOVINGOBJECT, p)
			p.ProcessMessage(SendMessage{Ident: protocol.CMClickNPC, Param1: int(station.ID)}, srv)
			read(protocol.SMMerchantSay)
			if station == veteran {
				p.ProcessMessage(SendMessage{Ident: protocol.CMMerchantDlgSelect, Param1: int(station.ID), Msg: "@talkwith"}, srv)
				read(protocol.SMMerchantSay)
			}
			p.ProcessMessage(SendMessage{Ident: protocol.CMMerchantDlgSelect, Param1: int(station.ID), Msg: "@move0"}, srv)
			read(protocol.SMMerchantSay)
			gold := p.Gold
			p.ProcessMessage(SendMessage{Ident: protocol.CMMerchantDlgSelect, Param1: int(station.ID), Msg: "@" + shop.label}, srv)
			head, name := read(protocol.SMChangeMap)
			x, y = int(head.Param), int(head.Tag)
			if name != shop.mapID || x != shop.x || y != shop.y || !p.envir.CanWalkEx(x, y, true) ||
				maps.FindRoute(name, x, y) != nil || p.Gold != gold {
				t.Errorf("%s %s 传送结果异常：地图 %s，坐标 (%d,%d)，金币 %d", station.Name, shop.label, name, x, y, p.Gold)
			} else {
				t.Logf("%s %s 免费传送至店内 %s (%d,%d)", station.Name, shop.label, name, x, y)
			}
		}
		// 比奇老兵的跨城链接使用目的城市的传送员落点。
		for _, route := range []struct {
			label, mapID string
			fee          int
		}{{"pay1", "11", 2000}, {"pay2", "2", 1000}, {"pay3", "4", 2000}} {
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
		openPath([]string{"teleport-towns"})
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
	click("teleport-dangerous-maps-basic-dest-0")
	_, reason := read(protocol.SMSysMessage)
	if reason != "该选项已失效，请重新与传送员交谈。" {
		t.Fatalf("过期选项提示异常：%q", reason)
	}
	for _, tc := range []struct {
		action string
		reason string
	}{
		{"MAPMOVE missing AUTO 2000", "传送失败：服务端未加载地图 missing。"},
		{"MAPMOVE Z000 99 99 2000", "传送失败：落点 (99, 99) 超出地图 Z000 的范围。"},
		{"MAPMOVE Z000 1 1 2000", ""},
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
		if name != "Z000" || !p.envir.CanWalkEx(int(head.Param), int(head.Tag), true) || p.Gold != gold-2000 {
			t.Fatalf("%s：地图 %s，坐标 (%d, %d)，金币 %d", tc.action, name, head.Param, head.Tag, p.Gold)
		}
	}
}
