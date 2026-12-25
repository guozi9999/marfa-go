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
		wantLabels := []string{"teleport-towns"}
		var otherLabel string
		for _, region := range teleportMapRegions {
			key := "teleport-dangerous-maps-" + region.key
			if npc.GetScript().Labels[key] == nil {
				continue
			}
			if region.key == "other" {
				otherLabel = key
			} else {
				wantLabels = append(wantLabels, key)
			}
		}
		wantLabels = append(wantLabels, "teleport-deep-dungeons")
		if otherLabel != "" {
			wantLabels = append(wantLabels, otherLabel)
		}
		wantLabels = append(wantLabels, "exit")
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
			maxPerPage := teleportMaxPerRow * teleportMaxRowsPage
			if count := strings.Count(body, path[0]+"-dest-"); count < 1 || count > maxPerPage {
				t.Fatalf("怪物地图第 %d 页的目的地数量异常：%q", dangerousPages, body)
			}
			if lines := strings.Split(body, "\\"); len(lines) > teleportMaxRowsPage+2 {
				t.Fatalf("怪物地图第 %d 页行数超出单屏上限（%d 行）：%q", dangerousPages, len(lines), body)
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
		if len(dangerousMaps) != 86 || dangerousPages != 9 || dangerousMaps["test-shop"] != "" {
			t.Fatalf("怪物地图应在 9 页展示 86 个目的地，实际为 %d 页、%d 个目的地", dangerousPages, len(dangerousMaps))
		}
		if dangerousMaps["d002"] != "" || deepMaps["d002"] || !deepMaps["d003"] || dangerousMaps["d003"] != "" {
			t.Fatal("多层地图应只提供首层和顶层")
		}
		if mapFees["z000"] != 2000 || mapFees["z003"] != 100000 {
			t.Fatalf("应按分组统一收费，Z000 为 %d，Z003 为 %d", mapFees["z000"], mapFees["z003"])
		}
	} else {
		for id, fee := range map[string]int{
			"66": 100000, "hero1": 100000, "h106": 100000, "h010": deepDungeonFee,
			"d2083": deepDungeonFee, "fox03": deepDungeonFee, "ygfx3": deepDungeonFee, "ygfx1": 100000,
			"hsdk3": deepDungeonFee, "hsdk1": 100000, "d022": 2000, "d501": 20000, "d2001": 20000,
		} {
			if maps.FindMap(id) == nil {
				continue
			}
			if (dangerousMaps[id] == "" && !deepMaps[id]) || mapFees[id] != fee {
				t.Errorf("地图 %s 的传送区域为 %q，顶层标记 %v，收费 %d，期望 %d 金币", id, dangerousMaps[id], deepMaps[id], mapFees[id], fee)
			}
		}
		if maps.FindMap("hero1") != nil &&
			(dangerousMaps["hero1"] != "teleport-dangerous-maps-high" || teleportMapTitle(maps.FindMap("hero1")) != "魔龙教主刷怪区") {
			t.Error("魔龙教主刷怪区应在高阶秘境目录内显示中文名称")
		}
	}
	if maps.mapDir == "" {
		if dangerousMaps["z000"] != "teleport-dangerous-maps-basic" || dangerousMaps["z003"] != "teleport-dangerous-maps-high" {
			t.Fatal("守卫不应抬高分组，首领应决定地图强度")
		}
	} else {
		for id, region := range map[string]string{
			"d001": "basic", "d022": "basic", "d421": "basic", "d711": "basic",
			"d501": "middle", "d2001": "middle", "d10012": "middle", "h001": "middle",
			"66": "high", "hsdk1": "high", "ygfx1": "high",
			"d00x_ancient": "ancient", "d5x_ancient": "ancient",
		} {
			if maps.FindMap(id) != nil && dangerousMaps[id] != "teleport-dangerous-maps-"+region {
				t.Errorf("地图 %s 所在区域为 %q，期望 %s", id, dangerousMaps[id], region)
			}
		}
		if dangerousMaps["0111"] != "" {
			t.Error("只有练功师的研究院不应出现在传送目录")
		}
		for id := range teleportNoDirectMaps {
			if maps.FindMap(id) != nil && (dangerousMaps[id] != "" || deepMaps[id]) {
				t.Errorf("禁止直传地图 %s 不应提供直接传送", id)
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

// TestTeleportCatalogGroupingAndOrder 验证按成长阶段分组、组内由浅入深排序、免费扩展标注及杂图排除。
func TestTeleportCatalogGroupingAndOrder(t *testing.T) {
	maps := NewMapManager("")
	maps.expansionEntries = make(map[*Environment][2]int)
	addEnv := func(id, display string, expansion bool) {
		env := newTestEnv(5, 5)
		env.Name, env.DisplayName = id, display
		maps.maps[strings.ToLower(id)] = env
		if expansion {
			maps.expansionEntries[env] = [2]int{1, 1}
		}
	}

	// 经典图（特意给沃玛森林/沃玛一层/崎路配高强度怪物，验证不会被机械拉偏到高价区）
	addEnv("d001", "兽人古墓一层", false)
	addEnv("d00x_bq1", "比奇郊外洞穴一层", true)
	addEnv("d421", "山谷矿区", false)
	addEnv("1", "沃玛森林", false)
	addEnv("d022", "沃玛寺庙一层", false)
	addEnv("d711", "石墓一层", false)

	addEnv("d501", "祖玛寺庙一层", false)
	addEnv("d2001", "崎路", false)
	addEnv("d2061", "骨魔洞一层", false)
	addEnv("d10012", "赤月峡谷南入口", false)
	addEnv("h202", "沙巴克影之道二层", false)

	addEnv("d2081", "雷炎洞穴一层", false)
	addEnv("d208x_guard", "火龙殿支洞", true)
	addEnv("hsdk1", "血红洞窟1层", false)
	addEnv("h204", "沙巴克藏宝阁", false)
	addEnv("66", "魔龙血域", false)
	addEnv("ygfx1", "南蛮", false)

	// 远古洞窟与职业试炼
	addEnv("d5x_ancient", "远古祖玛洞窟", true)
	addEnv("d00x_ancient", "远古骷髅洞窟", true)
	addEnv("d7x_ancient", "远古石墓洞窟", true)
	addEnv("d5x_trialm1", "法师初阶试炼", true)
	addEnv("d5x_trialw1", "战士初阶试炼", true)

	// BOSS 顶层（刻意乱序加入，验证按由弱到强排序）
	addEnv("ygfx3", "古代城市遗迹", false)
	addEnv("d003", "兽人古墓三层", false)
	addEnv("d00x_bq3", "比奇郊外洞穴三层", true)
	addEnv("d024", "沃玛寺庙", false)
	addEnv("d515", "祖玛教主之家", false)
	addEnv("d2083", "火龙殿", false)

	// 未命名备用图应被排除
	addEnv("em100", "", false)

	monsters := &MonsterDB{byName: map[string]*MonsterDef{
		"小怪":   {Lvl: 15, HP: 100, DCMax: 10},
		"寒虎":   {Lvl: 47, HP: 1000, DCMax: 55},
		"虹魔蝎卫": {Lvl: 60, HP: 5000, DCMax: 65},
		"魔龙教主": {Lvl: 60, HP: 25000, DCMax: 120},
	}}
	spawns := []MonGenEntry{
		{MapName: "d001", MonName: "小怪", Count: 1},
		{MapName: "d00x_bq1", MonName: "小怪", Count: 1},
		{MapName: "d421", MonName: "寒虎", Count: 1},
		{MapName: "1", MonName: "寒虎", Count: 1},
		{MapName: "d022", MonName: "寒虎", Count: 1},
		{MapName: "d711", MonName: "小怪", Count: 1},
		{MapName: "d501", MonName: "小怪", Count: 1},
		{MapName: "d2001", MonName: "虹魔蝎卫", Count: 1},
		{MapName: "d2061", MonName: "小怪", Count: 1},
		{MapName: "d10012", MonName: "虹魔蝎卫", Count: 1},
		{MapName: "h202", MonName: "寒虎", Count: 1},
		{MapName: "d2081", MonName: "寒虎", Count: 1},
		{MapName: "d208x_guard", MonName: "魔龙教主", Count: 1},
		{MapName: "hsdk1", MonName: "寒虎", Count: 1},
		{MapName: "h204", MonName: "魔龙教主", Count: 1},
		{MapName: "66", MonName: "魔龙教主", Count: 1},
		{MapName: "ygfx1", MonName: "魔龙教主", Count: 1},
		{MapName: "d5x_ancient", MonName: "魔龙教主", Count: 1},
		{MapName: "d00x_ancient", MonName: "虹魔蝎卫", Count: 1},
		{MapName: "d7x_ancient", MonName: "虹魔蝎卫", Count: 1},
		{MapName: "d5x_trialm1", MonName: "小怪", Count: 1},
		{MapName: "d5x_trialw1", MonName: "小怪", Count: 1},
		{MapName: "em100", MonName: "虹魔蝎卫", Count: 1},
	}

	script := maps.buildTeleportCatalog(spawns, monsters)

	// 收集某分组全部页的目的地标题与 MAPMOVE 目标
	collect := func(root string) (titles []string, mapIDs []string, fees []int) {
		linkRe := regexp.MustCompile(`<([^<>]+)/@([^<>]+)>`)
		for page := root; page != ""; {
			sections := script.Labels[page]
			if len(sections) == 0 {
				t.Fatalf("缺少页面 %s", page)
			}
			next := ""
			for _, line := range sections[0].SayText {
				for _, m := range linkRe.FindAllStringSubmatch(line, -1) {
					title, label := m[1], m[2]
					if strings.HasPrefix(label, root+"-dest-") {
						fields := strings.Fields(script.Labels[label][0].Actions[0])
						fee, err := strconv.Atoi(fields[len(fields)-1])
						if err != nil {
							t.Fatalf("费用解析失败 %s: %v", label, err)
						}
						titles = append(titles, title)
						mapIDs = append(mapIDs, strings.ToLower(fields[1]))
						fees = append(fees, fee)
					} else if title == "下一页" {
						next = label
					}
				}
			}
			page = next
		}
		return titles, mapIDs, fees
	}

	// 校验初级练级：沃玛森林、沃玛一层、山谷矿区均归初级 2000，扩展图免费并标（免费）
	basicTitles, basicIDs, basicFees := collect("teleport-dangerous-maps-basic")
	wantBasicIDs := []string{"d001", "d00x_bq1", "d421", "1", "d022", "d711"}
	if !slices.Equal(basicIDs, wantBasicIDs) {
		t.Fatalf("初级练级顺序 = %v，期望 %v", basicIDs, wantBasicIDs)
	}
	if basicTitles[1] != "比奇郊外洞穴一层（免费）" || basicFees[1] != 0 || basicFees[3] != 2000 || basicFees[4] != 2000 {
		t.Fatalf("初级练级标题/收费异常：%v %v", basicTitles, basicFees)
	}

	// 校验中期打宝：崎路与影之道二层都在中期 20000
	_, midIDs, midFees := collect("teleport-dangerous-maps-middle")
	wantMidIDs := []string{"d501", "d2001", "d2061", "d10012", "h202"}
	if !slices.Equal(midIDs, wantMidIDs) {
		t.Fatalf("中期打宝顺序 = %v，期望 %v", midIDs, wantMidIDs)
	}
	for i, fee := range midFees {
		if fee != 20000 {
			t.Fatalf("中期打宝 %s 收费 = %d，期望 20000", midIDs[i], fee)
		}
	}

	// 校验高阶秘境：100000 金币，火龙殿支洞免费并标（免费）
	highTitles, highIDs, highFees := collect("teleport-dangerous-maps-high")
	wantHighIDs := []string{"d2081", "d208x_guard", "hsdk1", "h204", "66", "ygfx1"}
	if !slices.Equal(highIDs, wantHighIDs) {
		t.Fatalf("高阶秘境顺序 = %v，期望 %v", highIDs, wantHighIDs)
	}
	if highTitles[1] != "火龙殿支洞（免费）" || highFees[1] != 0 || highFees[4] != 100000 {
		t.Fatalf("高阶秘境标题/收费异常：%v %v", highTitles, highFees)
	}

	// 校验远古洞窟独立免费分组及由浅入深顺序（页头已标免费，单项不重复加“（免费）”）
	ancTitles, ancIDs, ancFees := collect("teleport-dangerous-maps-ancient")
	wantAncIDs := []string{"d00x_ancient", "d7x_ancient", "d5x_ancient"}
	if !slices.Equal(ancIDs, wantAncIDs) {
		t.Fatalf("远古洞窟顺序 = %v，期望 %v", ancIDs, wantAncIDs)
	}
	if strings.Contains(ancTitles[0], "免费") || ancFees[0] != 0 || ancFees[2] != 0 {
		t.Fatalf("远古洞窟标题/收费异常：%v %v", ancTitles, ancFees)
	}

	// 校验职业试炼顺序
	_, trialIDs, trialFees := collect("teleport-dangerous-maps-trial")
	if !slices.Equal(trialIDs, []string{"d5x_trialw1", "d5x_trialm1"}) || trialFees[0] != 0 {
		t.Fatalf("职业试炼顺序/收费异常：%v %v", trialIDs, trialFees)
	}

	// 校验 BOSS 顶层直达按从弱到强顺序排列，收费 200000（不低于高阶秘境 100000），扩展顶层免费并标（免费）
	deepTitles, deepIDs, deepFees := collect("teleport-deep-dungeons")
	wantDeepIDs := []string{"d003", "d00x_bq3", "d024", "d515", "d2083", "ygfx3"}
	if !slices.Equal(deepIDs, wantDeepIDs) {
		t.Fatalf("BOSS顶层顺序 = %v，期望 %v", deepIDs, wantDeepIDs)
	}
	if deepTitles[1] != "比奇郊外洞穴三层（免费）" || deepFees[1] != 0 || deepFees[0] != 200000 || deepFees[5] != 200000 {
		t.Fatalf("BOSS顶层标题/收费异常：%v %v", deepTitles, deepFees)
	}

	// 校验多列排布：每行 2～3 个地图（尾行除外），显示宽度不超过对话框安全宽度且每页 <= 8 行
	linkRe := regexp.MustCompile(`<([^<>]+)/@([^<>]+)>`)
	for _, root := range []string{
		"teleport-dangerous-maps-basic",
		"teleport-dangerous-maps-middle",
		"teleport-dangerous-maps-high",
		"teleport-dangerous-maps-ancient",
		"teleport-deep-dungeons",
	} {
		lines := script.Labels[root][0].SayText
		if len(lines) > teleportMaxRowsPage+2 {
			t.Fatalf("%s 首页行数 = %d，超出单屏上限", root, len(lines))
		}
		mapRows := lines[1 : len(lines)-1]
		if len(mapRows) == 0 {
			t.Fatalf("%s 没有地图行", root)
		}
		if got := len(linkRe.FindAllStringSubmatch(mapRows[0], -1)); got < 2 || got > teleportMaxPerRow {
			t.Fatalf("%s 首行地图数 = %d（行内容：%q），期望 2～3 个", root, got, mapRows[0])
		}
		for _, row := range mapRows {
			matches := linkRe.FindAllStringSubmatch(row, -1)
			if len(matches) < 1 || len(matches) > teleportMaxPerRow {
				t.Fatalf("%s 单行地图数异常：%q", root, row)
			}
			plain := make([]string, 0, len(matches))
			for _, m := range matches {
				plain = append(plain, m[1])
			}
			if w := teleportTextWidth(strings.Join(plain, teleportRowSep)); w > teleportMaxLineWidth {
				t.Fatalf("%s 行宽 %dpx 超出上限 %dpx：%q", root, w, teleportMaxLineWidth, row)
			}
		}
	}

	// 校验 em100 未命名备用图不会出现在任何分组中
	for label, sections := range script.Labels {
		for _, sec := range sections {
			for _, act := range sec.Actions {
				if strings.Contains(strings.ToLower(act), "em100") {
					t.Fatalf("备用图 em100 不应进入传送目录：%s -> %s", label, act)
				}
			}
		}
	}
}

// TestTeleportCrowdedBossRoomD10062 验证满怪小首领房（如赤月魔穴 d10062）在以下场景均可直传成功：
// 1. 进图路线目标格与出口重合或被怪物占据时，传送目录仍能选出安全入口落点；
// 2. 房内所有可行走格被怪物完全填满时，MAPMOVE（定点/AUTO/免费）与 randomMapPosition 均能可靠落位。
func TestTeleportCrowdedBossRoomD10062(t *testing.T) {
	maps := NewMapManager("")
	src := newTestEnv(5, 5)
	src.Name, src.DisplayName = "d10052", "山谷秘道"
	maps.maps["d10052"] = src

	// 构造 6x6 赤月魔穴，仅 (2,2)~(3,3) 为可行走房间，其余全为墙壁。
	boss := newTestEnv(6, 6)
	boss.Name, boss.DisplayName = "d10062", "赤月魔穴"
	for y := range 6 {
		for x := range 6 {
			if x < 2 || x > 3 || y < 2 || y > 3 {
				boss.Cells[y*6+x].Flag = 1
			}
		}
	}
	maps.maps["d10062"] = boss

	// 进图目标 (2,2) 同时是回程出口格，且放一只怪物占位。
	maps.AddRoute("d10052", 1, 1, "d10062", 2, 2)
	maps.AddRoute("d10062", 2, 2, "d10052", 1, 1)

	// 将房内 4 个可行走格全部用怪物占满，模拟 5 倍刷怪满怪场景。
	for i, pos := range [][2]int{{2, 2}, {2, 3}, {3, 2}, {3, 3}} {
		mon := NewMonsterObject("赤月恶魔", int32(100+i), 81, 0, 0, 5000, 1000, 1000, 5000)
		mon.MapName, mon.envir, mon.CurrX, mon.CurrY = "d10062", boss, pos[0], pos[1]
		boss.AddObject(pos[0], pos[1], OS_MOVINGOBJECT, mon)
	}

	// 构造目录：入口 (2,2) 与出口重合且被怪物占用，应避开出口选到房间内非出口地形格。
	catalog := maps.buildTeleportCatalog([]MonGenEntry{{MapName: "d10062", MonName: "赤月恶魔", Count: 1}}, &MonsterDB{
		byName: map[string]*MonsterDef{"赤月恶魔": {Name: "赤月恶魔", HP: 5000, DCMax: 80}},
	})
	landing, ok := maps.teleportLandings[boss]
	if !ok {
		t.Fatal("d10062 未生成传送目录落点")
	}
	if !boss.CanWalkEx(landing[0], landing[1], true) || maps.FindRoute("d10062", landing[0], landing[1]) != nil {
		t.Fatalf("d10062 落点 (%d,%d) 应为可行走且非出口格", landing[0], landing[1])
	}

	// 实际执行 MAPMOVE（定点收费、定点免费、AUTO）：全部满怪仍应成功传入 d10062 非出口格。
	srv, session, _ := startMinimapServer(t)
	p := NewPlayObject(session, "tester", 1)
	p.MapMgr, p.Gold = maps, 500000
	resetPlayer := func() {
		if p.envir != nil {
			p.envir.RemoveObject(p.CurrX, p.CurrY, OS_MOVINGOBJECT, p)
		}
		p.envir, p.MapName, p.CurrX, p.CurrY = src, "d10052", 2, 2
		src.AddObject(2, 2, OS_MOVINGOBJECT, p)
	}

	for _, cmd := range []string{
		fmt.Sprintf("MAPMOVE d10062 %d %d 200000", landing[0], landing[1]),
		"MAPMOVE d10062 2 2 0",
		"MAPMOVE d10062 AUTO 200000",
	} {
		resetPlayer()
		if !catalog.execOneAction(cmd, p, nil, srv) {
			t.Fatalf("%s 满怪时直传失败", cmd)
		}
		if p.MapName != "d10062" || !boss.CanWalkEx(p.CurrX, p.CurrY, true) || maps.FindRoute("d10062", p.CurrX, p.CurrY) != nil {
			t.Fatalf("%s 落位异常：map=%s pos=(%d,%d)", cmd, p.MapName, p.CurrX, p.CurrY)
		}
	}

	// randomMapPosition 在满怪小图上也应落到可行走地形而非墙内。
	rx, ry := randomMapPosition(boss, 5)
	if !boss.CanWalkEx(rx, ry, true) {
		t.Fatalf("randomMapPosition 落入不可行走格 (%d,%d)", rx, ry)
	}
}
