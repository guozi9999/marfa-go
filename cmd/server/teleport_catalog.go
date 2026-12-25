// 本文件生成传送员的中文目录，并为城镇、商店和地图选择落点。
package main

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"unicode"
)

// townTeleports 的坐标是传送员站位。每张城镇地图的第一站也是默认落点。
var townTeleports = []struct {
	name, mapID string
	x, y        int
}{
	{"比奇城", "0", 329, 270},
	{"边界村", "0", 287, 614},
	{"银杏山谷", "0", 640, 624},
	{"毒蛇山谷", "2", 499, 483},
	{"盟重土城", "3", 339, 333},
	{"沙巴克城", "3", 657, 304},
	{"封魔谷", "4", 240, 201},
	{"白日门", "11", 181, 322},
	{"苍月岛", "5", 141, 335},
	{"魔龙城", "6", 124, 156},
	{"南蛮城", "nanm", 175, 175},
}

const (
	standardTeleportFee = 2000
	deepDungeonFee      = 200000
)

// deepDungeonEntry 定义“BOSS顶层直达”中的地图编号与中文展示名，切片顺序即展示顺序（从弱到强）。
type deepDungeonEntry struct {
	id, title string
}

var deepDungeonOrder = []deepDungeonEntry{
	{"d003", "兽人古墓三层"},
	{"d012", "洞穴二层"},
	{"d00x_bq3", "比奇郊外洞穴三层"},
	{"d404", "比奇废矿·矿区B二层"},
	{"d422", "毒蛇山谷矿区深处"},
	{"d024", "沃玛寺庙三层"},
	{"d606", "蜈蚣洞·死亡棺材"},
	{"d717", "石墓七层"},
	{"d200x_fm3", "封魔蛇窟三层"},
	{"q015", "天地迷宫·生死之间"},
	{"d2052", "尸魔洞三层"},
	{"d2067", "骨魔洞五层"},
	{"d205x_bone3", "苍月骨魔支洞三层"},
	{"d515", "祖玛教主之家"},
	{"d10062", "赤月峡谷·赤月魔穴"},
	{"d2079", "牛魔寺庙大厅"},
	{"d2013", "封魔殿"},
	{"h010", "幻境十层"},
	{"fox03", "狐月神殿"},
	{"hsdk3", "血红洞窟·邪恶之心"},
	{"d2083", "雷炎洞穴·火龙殿"},
	{"ygfx3", "南蛮·古代城市遗迹"},
}

// deepDungeonTitles 标明各洞穴的最高层或最终首领房，编号以地图路线为准。
var deepDungeonTitles = func() map[string]string {
	m := make(map[string]string, len(deepDungeonOrder))
	for _, entry := range deepDungeonOrder {
		m[entry.id] = entry.title
	}
	return m
}()

// deepDungeonRank 记录 BOSS 顶层的展示顺序，未配置者按兜底顺序排在末尾。
var deepDungeonRank = func() map[string]int {
	m := make(map[string]int, len(deepDungeonOrder))
	for i, entry := range deepDungeonOrder {
		m[entry.id] = i
	}
	return m
}()

// teleportNoDirectMaps 不提供传送员直达：迷宫、已由城镇覆盖的重复入口、魔龙郊野中间图和备用图。
var teleportNoDirectMaps = map[string]bool{
	// 幻境迷宫
	"t1061": true, "t2061": true, "t2062": true, "t2063": true,
	"t3061": true, "t3062": true, "t3063": true,
	// 旧版重复地图与香石墓穴入口通道
	"d12": true, "d701": true,
	// 城镇传送已覆盖的地图
	"0": true, "2": true, "3": true, "4": true, "5": true, "6": true, "11": true,
	// 魔龙郊野链中间地图，仅保留城镇魔龙城与首领图魔龙血域
	"61": true, "611": true, "612": true, "613": true, "62": true, "621": true, "622": true,
	"63": true, "631": true, "632": true, "64": true, "65": true,
	// 山谷秘道备用地图与未命名活动备用图
	"d10053": true, "d10054": true, "em100": true,
	// 开发测试地图：任务占位图与守卫/召唤演武场
	"q011": true, "d5x_guard": true, "d5x_summon": true,
}

// deepDungeonTitle 返回顶层在“BOSS顶层直达”中的显示名，缺省沿用地图标题。
func deepDungeonTitle(id, fallback string) string {
	if title := deepDungeonTitles[strings.ToLower(id)]; title != "" {
		return title
	}
	return fallback
}

// teleportDungeonGroups 列出多层地图的首层、顶层和中间层编号。
// 传送员只提供首层和顶层，中间楼层与迷宫不进入目录。
var teleportDungeonGroups = []struct {
	first []string
	top   []string
	inner []string
}{
	{[]string{"d001"}, []string{"d003"}, []string{"d002"}},
	{[]string{"e001"}, []string{"e002"}, nil},
	{[]string{"e401"}, []string{"e404"}, []string{"e402", "e403"}},
	{[]string{"e601"}, []string{"e605"}, []string{"e602", "e603", "e604"}},
	{[]string{"d00x_bq1"}, []string{"d00x_bq3"}, []string{"d00x_bq2"}},
	{[]string{"d011"}, []string{"d012"}, nil},
	{[]string{"d022"}, []string{"d024"}, []string{"d021", "d023"}},
	{
		[]string{"d10012"},
		[]string{"d10061", "d10062"},
		[]string{"d10011", "d10013", "d1002", "d10031", "d10032", "d1004", "d10051", "d10052"},
	},
	{
		[]string{"d2001"},
		[]string{"d2013"},
		[]string{"d2002", "d2003", "d2004", "d2005", "d2006", "d2007", "d2008", "d2009", "d2010", "d2011", "d2012"},
	},
	{[]string{"d200x_fm1"}, []string{"d200x_fm3"}, []string{"d200x_fm2"}},
	{[]string{"d2051"}, []string{"d2052"}, []string{"d2053"}},
	{[]string{"d2061"}, []string{"d2067"}, []string{"d2062", "d2063", "d2064"}},
	{[]string{"d205x_bone1"}, []string{"d205x_bone3"}, []string{"d205x_bone2"}},
	{[]string{"d2071"}, []string{"d2079"}, []string{"d2072", "d2073", "d2075", "d2076", "d2078"}},
	{[]string{"d2081"}, []string{"d2083"}, []string{"d2082"}},
	{
		[]string{"d401"},
		[]string{"d404"},
		[]string{"d402", "d403", "d405", "d406", "d411", "d412", "d413", "d414", "d415", "d416"},
	},
	{[]string{"d421"}, []string{"d422"}, nil},
	{
		[]string{"d501"},
		[]string{"d515"},
		[]string{
			"d502", "d503", "d504", "d505",
			"d5061", "d5062", "d5063", "d5064", "d5065", "d5066", "d5067", "d5068", "d5069",
			"d5072", "d5073", "d5074",
		},
	},
	{
		[]string{"d711"},
		[]string{"d717"},
		[]string{
			"d712", "d713", "d714", "d715", "d716",
			"d71601", "d71602", "d71603", "d71604", "d71605", "d71606", "d71607", "d71608", "d71609",
			"d71610", "d71611", "d71612", "d71613", "d71614", "d71615", "d71616", "d71617", "d71618",
			"d71619", "d71620", "d71621", "d71622", "d71623", "d71624", "d71625",
		},
	},
	{
		[]string{"d601"},
		[]string{"d606"},
		[]string{"d602", "d603", "d604", "d605", "d608", "d609", "d610", "d611", "d612", "d613", "d614", "d615", "d616", "d617", "d618"},
	},
	{[]string{"e701"}, []string{"e703"}, []string{"e702"}},
	{[]string{"t1341"}, []string{"t1343"}, []string{"t1342"}},
	{
		[]string{"hsdk1"},
		[]string{"hsdk3"},
		[]string{
			"hsdk2", "hsdk777", "hsdk778", "hsdk779", "hsdk780", "hsdk781", "hsdk782", "hsdk783", "hsdk784", "hsdk785", "hsdk786",
		},
	},
	{[]string{"hsdkx_red1"}, []string{"hsdkx_red3"}, []string{"hsdkx_red2"}},
	{[]string{"fox01"}, []string{"fox03"}, []string{"fox02"}},
	{[]string{"h001"}, []string{"h010"}, []string{"h002", "h003", "h004", "h005", "h006", "h007", "h008", "h009"}},
	{[]string{"q012"}, []string{"q015"}, []string{"q013", "q014"}},
	{[]string{"ygfx1"}, []string{"ygfx3"}, []string{"ygfx2"}},
}

// addTownTeleporters 在缺少站点的城镇补上可双向使用的传送员。
func addTownTeleporters(defs []NpcDef) []NpcDef {
	for _, town := range townTeleports {
		if !slices.ContainsFunc(defs, func(npc NpcDef) bool {
			return npc.Name == "传送员" && strings.EqualFold(npc.MapName, town.mapID) && npc.X == town.x && npc.Y == town.y
		}) {
			defs = append(defs, NpcDef{Name: "传送员", MapName: town.mapID, X: town.x, Y: town.y, Body: 15})
		}
	}
	return defs
}

// teleportDestination 保存中文名称、地图、费用、排序权重和可选的定点落点。
type teleportDestination struct {
	title, mapID string
	point        [2]int
	fixed        bool
	fee          int
	order        int
	power        int
}

// teleportMapRegions 按传奇经典成长阶段与玩法划分区域，每组统一阶梯收费且与 BOSS 顶层价格不倒挂。
// 未在显式清单中的自定义地图按 minPower 兜底归入初级/中期/高阶，无怪地图归入其他场景。
var teleportMapRegions = []struct {
	key, title string
	minPower   int
	fee        int
}{
	{"basic", "初级练级", 1, 2000},
	{"middle", "中期打宝", 20000, 20000},
	{"high", "高阶秘境", 120000, 100000},
	{"ancient", "远古洞窟", 0, 0},
	{"trial", "职业试炼", 0, 0},
	{"other", "其他场景", 0, 2000},
}

// teleportRegionPreset 定义经典地图与扩展地图的固定分组和组内推荐顺序（由浅入深），
// 避免单个精英怪把新手图（如沃玛森林、毒蛇矿区）拉进高价区域。
var teleportRegionPresets = map[string][]string{
	"basic": {
		"d001", "d011", "d00x_bq1", "d401", "d421", "q004",
		"1", "d022", "d601", "d711", "m001", "d2000", "dygw",
	},
	"middle": {
		"d501", "d2001", "m100", "d200x_fm1",
		"d2051", "d2061", "d205x_bone1", "d2071",
		"12", "d10012", "h001", "q012", "h201", "h202", "h203",
	},
	"high": {
		"d2081", "d208x_guard", "fox01", "hsdk1",
		"h204", "h106", "66", "hero1", "ygfx1",
	},
	"ancient": {
		"d00x_ancient", "d7x_ancient", "d205x_ancient", "d02x_ancient", "d5x_ancient",
	},
	"trial": {
		"d5x_trialw1", "d5x_trialw2", "d5x_trialm1", "d5x_trialm2", "d5x_trialt1", "d5x_trialt2",
	},
}

type teleportPresetPos struct {
	regionKey string
	order     int
}

var teleportPresetIndex = func() map[string]teleportPresetPos {
	m := make(map[string]teleportPresetPos)
	for key, ids := range teleportRegionPresets {
		for i, id := range ids {
			m[strings.ToLower(id)] = teleportPresetPos{regionKey: key, order: i}
		}
	}
	return m
}()

const teleportFallbackOrder = 1 << 20

// sortTeleportDestinations 按预设成长顺序排列，未配置预设者排在末尾并按怪物强度升序。
func sortTeleportDestinations(dests []teleportDestination) {
	sort.Slice(dests, func(i, j int) bool {
		if dests[i].order != dests[j].order {
			return dests[i].order < dests[j].order
		}
		if dests[i].power != dests[j].power {
			return dests[i].power < dests[j].power
		}
		return strings.ToLower(dests[i].mapID) < strings.ToLower(dests[j].mapID)
	})
}

// findSafeTerrainNear 按由内向外圈层搜索地形可通行格；avoidRoutes=true 时避开传送门触发格。
// ignoreEntities=false 时同时避开存活实体占用。
func findSafeTerrainNear(env *Environment, maps *MapManager, cx, cy, radius int, checkEntities bool) (int, int, bool) {
	if env == nil {
		return 0, 0, false
	}
	for r := 0; r <= radius; r++ {
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				if r > 0 && dx != r && dx != -r && dy != r && dy != -r {
					continue
				}
				nx, ny := cx+dx, cy+dy
				if !env.CanWalkEx(nx, ny, !checkEntities) {
					continue
				}
				if maps != nil && maps.FindRoute(env.Name, nx, ny) != nil {
					continue
				}
				return nx, ny, true
			}
		}
	}
	return 0, 0, false
}

func findAnyTerrainNear(env *Environment, cx, cy, radius int) (int, int, bool) {
	if env == nil {
		return 0, 0, false
	}
	for r := 0; r <= radius; r++ {
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				if r > 0 && dx != r && dx != -r && dy != r && dy != -r {
					continue
				}
				if env.CanWalkEx(cx+dx, cy+dy, true) {
					return cx + dx, cy + dy, true
				}
			}
		}
	}
	return 0, 0, false
}

// findTeleportLanding 为 NPC MAPMOVE 选择可靠落点：
// 1. 定点模式先在 5 格内找无实体空位（避开出口优先）；
// 2. 再扩展到全图找无实体空位（避开出口优先）；
// 3. 若小图被怪物完全占满（如 5 倍刷怪的赤月魔穴 d10062），回退到仅校验地形的落点（避开出口优先）。
func findTeleportLanding(env *Environment, maps *MapManager, cx, cy int, auto bool) (int, int, bool) {
	if env == nil {
		return 0, 0, false
	}
	fullRadius := max(env.Width, env.Height)
	if !auto {
		if x, y, ok := findSafeTerrainNear(env, maps, cx, cy, 5, true); ok {
			return x, y, true
		}
		if x, y, ok := findWalkableNear(env, cx, cy, 5); ok {
			return x, y, true
		}
	}
	if x, y, ok := findSafeTerrainNear(env, maps, cx, cy, fullRadius, true); ok {
		return x, y, true
	}
	if x, y, ok := findWalkableNear(env, cx, cy, fullRadius); ok {
		return x, y, true
	}
	if x, y, ok := findSafeTerrainNear(env, maps, cx, cy, fullRadius, false); ok {
		return x, y, true
	}
	return findAnyTerrainNear(env, cx, cy, fullRadius)
}

// buildTeleportCatalog 为整个世界生成一份脚本。城镇以实际 NPC 站位为中心，
// 地图目的地优先使用原有进图路线的可通行落点。
func (m *MapManager) buildTeleportCatalog(spawns []MonGenEntry, monsters *MonsterDB) *NpcScript {
	script := &NpcScript{Labels: map[string][]*ScriptSection{
		"main": {{Conditions: []string{"CHECKPKPOINT 2"}, SayText: []string{
			"你的 PK 值达到 2，传送员暂不提供服务。", "<离开/@exit>",
		}, ElseAct: []string{"GOTO @main-1"}}},
	}}

	m.teleportLandings = make(map[*Environment][2]int)
	var towns, deepDungeons []teleportDestination
	regions := make([][]teleportDestination, len(teleportMapRegions))
	regionIndexByKey := make(map[string]int, len(teleportMapRegions))
	for i, region := range teleportMapRegions {
		regionIndexByKey[region.key] = i
	}
	power := make(map[*Environment]int)
	// 分组强度单独排除守卫和练功师，传送费按分组统一；只有非战斗单位的地图不进入目录。
	for _, spawn := range spawns {
		if spawn.Count <= 0 || spawn.MonName == "弓箭守卫" {
			continue
		}
		env := m.FindMap(spawn.MapName)
		if env == nil {
			continue
		}
		if monsters != nil {
			if def := monsters.GetByName(spawn.MonName); def != nil {
				if def.Race != 11 && def.Race != 55 && spawn.MonName != "带刀护卫1" {
					power[env] = max(power[env], def.HP*max(def.DCMax, def.MC, 1))
				}
			}
		}
	}
	for i, town := range townTeleports {
		env := m.FindMap(town.mapID)
		if env == nil {
			continue
		}
		point := [2]int{town.x, town.y}
		towns = append(towns, teleportDestination{
			title: town.name, mapID: env.Name, point: point, fixed: true, fee: activeStandardTeleportFee, order: i,
		})
		if _, exists := m.teleportLandings[env]; !exists {
			m.teleportLandings[env] = point
		}
	}

	// 记录进入地图的原版路线。避开出口触发格，室内落点留在入口一侧；
	// 仅检查地形（忽略已刷新怪物占用），若原落点与出口重合或不可站立，则在周围 8 格内寻找安全落点。
	entrances := make(map[*Environment]MapRoute)
	for _, route := range m.routes {
		env := m.FindMap(route.DstMap)
		if env == nil || strings.EqualFold(route.SrcMap, route.DstMap) || m.FindMap(route.SrcMap) == nil {
			continue
		}
		if _, exists := entrances[env]; exists {
			continue
		}
		if env.CanWalkEx(route.DstX, route.DstY, true) && m.FindRoute(env.Name, route.DstX, route.DstY) == nil {
			entrances[env] = route
			continue
		}
		if sx, sy, ok := findSafeTerrainNear(env, m, route.DstX, route.DstY, 8, false); ok {
			adjusted := route
			adjusted.DstX, adjusted.DstY = sx, sy
			entrances[env] = adjusted
		}
	}

	trialIndex := regionIndexByKey["trial"]
	ancientIndex := regionIndexByKey["ancient"]
	otherIndex := regionIndexByKey["other"]
	// 优先采用经典阶段预设；未列出的地图按前后缀和刷怪强度兜底分组，收费与分组对齐。
	addMap := func(env *Environment, dest teleportDestination) {
		id := strings.ToLower(env.Name)
		dest.power = power[env]
		dest.order = teleportFallbackOrder
		i := otherIndex
		if preset, ok := teleportPresetIndex[id]; ok {
			i = regionIndexByKey[preset.regionKey]
			dest.order = preset.order
		} else if strings.HasPrefix(id, "d5x_trial") {
			i = trialIndex
		} else if strings.HasSuffix(id, "_ancient") {
			i = ancientIndex
		} else {
			for j, region := range teleportMapRegions {
				if region.minPower <= 0 {
					continue
				}
				if power[env] < region.minPower {
					break
				}
				i = j
			}
		}
		if teleportMapRegions[i].fee == 0 {
			dest.fee = 0
		} else if dest.fee > 0 {
			dest.fee = teleportMapRegions[i].fee
		}
		regions[i] = append(regions[i], dest)
	}
	firstFloors := make(map[string]bool)
	topFloors := make(map[string]bool)
	skippedFloors := make(map[string]bool)
	for _, group := range teleportDungeonGroups {
		hasBossTop := false
		for _, id := range group.top {
			if deepDungeonTitles[strings.ToLower(id)] != "" {
				hasBossTop = true
				break
			}
		}
		if !hasBossTop {
			// 没有首领顶层的副本系列不提供直传。
			for _, id := range group.first {
				skippedFloors[strings.ToLower(id)] = true
			}
			for _, id := range group.top {
				skippedFloors[strings.ToLower(id)] = true
			}
			for _, id := range group.inner {
				skippedFloors[strings.ToLower(id)] = true
			}
			continue
		}
		for _, id := range group.first {
			firstFloors[strings.ToLower(id)] = true
		}
		for _, id := range group.top {
			topFloors[strings.ToLower(id)] = true
		}
		for _, id := range group.inner {
			skippedFloors[strings.ToLower(id)] = true
		}
	}
	for id := range firstFloors {
		delete(skippedFloors, id)
	}
	for id := range topFloors {
		delete(skippedFloors, id)
	}

	names := m.GetMapList()
	sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
	for _, name := range names {
		env := m.FindMap(name)
		id := strings.ToLower(name)
		if skippedFloors[id] || teleportNoDirectMaps[id] {
			continue
		}
		isTop := topFloors[id]
		title := teleportMapTitle(env)
		if point, ok := m.expansionEntries[env]; ok {
			m.teleportLandings[env] = point
			if isTop {
				if deepDungeonTitles[id] == "" {
					continue
				}
				rank, ok := deepDungeonRank[id]
				if !ok {
					rank = teleportFallbackOrder
				}
				deepDungeons = append(deepDungeons, teleportDestination{
					title: deepDungeonTitle(id, title), mapID: env.Name, point: point, fixed: true, fee: 0,
					order: rank, power: power[env],
				})
				continue
			}
			addMap(env, teleportDestination{title: title, mapID: env.Name, point: point, fixed: true, fee: 0})
			continue
		}
		hasMonsters := power[env] > 0
		fee := activeStandardTeleportFee
		if point, city := m.teleportLandings[env]; city {
			if hasMonsters && !isTop {
				addMap(env, teleportDestination{title: title, mapID: env.Name, point: point, fixed: true, fee: fee})
			}
			continue
		}
		route, hasEntrance := entrances[env]
		dest := teleportDestination{title: title, mapID: env.Name, point: [2]int{route.DstX, route.DstY}, fixed: hasEntrance, fee: fee}
		if hasEntrance {
			m.teleportLandings[env] = dest.point
		}
		if isTop {
			if deepDungeonTitles[id] == "" {
				continue
			}
			dest.title = deepDungeonTitle(id, dest.title)
			dest.fee = activeDeepDungeonFee
			dest.power = power[env]
			if rank, ok := deepDungeonRank[id]; ok {
				dest.order = rank
			} else {
				dest.order = teleportFallbackOrder
			}
			if id == "fox03" {
				// 狐月墓石脚本的进殿点不在地图路线表里。
				dest.point, dest.fixed = [2]int{43, 55}, true
			}
			deepDungeons = append(deepDungeons, dest)
			continue
		}
		if !hasMonsters && !firstFloors[id] {
			continue
		}
		addMap(env, dest)
	}

	sortTeleportDestinations(deepDungeons)

	menu := &ScriptSection{}
	script.Labels["main-1"] = []*ScriptSection{menu}
	// 首页按玩家常用顺序双列展示：城镇传送、各经典阶段区域、BOSS 顶层直达，最后兜底其他场景。
	var mainLinks []string
	mainLinks = append(mainLinks, "<城镇传送/@teleport-towns>")
	var otherLink string
	for i, region := range teleportMapRegions {
		destinations := regions[i]
		if len(destinations) == 0 {
			continue
		}
		sortTeleportDestinations(destinations)
		// 同一区域内的同名地图显示分区号。
		totals := make(map[string]int)
		for _, dest := range destinations {
			totals[dest.title]++
		}
		positions := make(map[string]int)
		for j, dest := range destinations {
			if totals[dest.title] > 1 {
				positions[dest.title]++
				destinations[j].title = fmt.Sprintf("%s·第 %d 区", dest.title, positions[dest.title])
			}
		}
		key := "teleport-dangerous-maps-" + region.key
		link := fmt.Sprintf("<%s/@%s>", region.title, key)
		if region.key == "other" {
			otherLink = link
		} else {
			mainLinks = append(mainLinks, link)
		}
		script.addTeleportPages(key, region.title, "main", destinations, region.fee)
	}
	mainLinks = append(mainLinks, "<BOSS顶层直达/@teleport-deep-dungeons>")
	if otherLink != "" {
		mainLinks = append(mainLinks, otherLink)
	}
	for i := 0; i < len(mainLinks); i += 2 {
		menu.SayText = append(menu.SayText, strings.Join(mainLinks[i:min(i+2, len(mainLinks))], "    "))
	}
	menu.SayText = append(menu.SayText, "<离开/@exit>")
	script.addTeleportPages("teleport-towns", "城镇", "main", towns, activeStandardTeleportFee)
	script.addTeleportPages("teleport-deep-dungeons", "BOSS顶层直达", "main", deepDungeons, activeDeepDungeonFee)
	return script
}

const (
	teleportMaxLineWidth = 336 // 客户端 NPC 对话框正文可用宽 356px，预留安全余量防止折断链接
	teleportMaxPerRow    = 3   // 每行最多展示 3 个地图
	teleportMaxRowsPage  = 6   // 1 行标题 + 最多 6 行地图 + 1 行导航 = 8 行，一屏完整展示
	teleportRowSep       = "   "
)

// teleportTextWidth 估算客户端 12px 宋体下的逻辑显示宽度（ASCII 约 6px，全角/中文约 12px）。
func teleportTextWidth(s string) int {
	w := 0
	for _, r := range s {
		if r < 128 {
			w += 6
		} else {
			w += 12
		}
	}
	return w
}

// addTeleportPages 按对话框宽度将每行排布 2～3 个地图，按行分页使每页一屏展示，
// 页标题展示分组统一收费，收费组内的免费扩展地图单独标明免费。
func (s *NpcScript) addTeleportPages(key, title, parent string, destinations []teleportDestination, fee int) {
	type rowItem struct {
		dest    teleportDestination
		caption string
		index   int
	}
	sepWidth := teleportTextWidth(teleportRowSep)
	var rows [][]rowItem
	var cur []rowItem
	curWidth := 0
	for i, dest := range destinations {
		caption := dest.title
		if fee > 0 && dest.fee == 0 {
			caption += "（免费）"
		}
		itemWidth := teleportTextWidth(caption)
		if len(cur) > 0 && (len(cur) >= teleportMaxPerRow || curWidth+sepWidth+itemWidth > teleportMaxLineWidth) {
			rows = append(rows, cur)
			cur, curWidth = nil, 0
		}
		if len(cur) > 0 {
			curWidth += sepWidth
		}
		cur = append(cur, rowItem{dest: dest, caption: caption, index: i})
		curWidth += itemWidth
	}
	if len(cur) > 0 {
		rows = append(rows, cur)
	}

	pageLabel := func(startRow int) string {
		if startRow == 0 {
			return key
		}
		return fmt.Sprintf("%s-page-%d", key, startRow)
	}
	for startRow := 0; startRow < len(rows) || startRow == 0; startRow += teleportMaxRowsPage {
		page := pageLabel(startRow)
		header := fmt.Sprintf("%s（第 %d 页，每次 %d 金币）", title, startRow/teleportMaxRowsPage+1, fee)
		if fee == 0 {
			header = fmt.Sprintf("%s（第 %d 页，免费）", title, startRow/teleportMaxRowsPage+1)
		}
		menu := &ScriptSection{SayText: []string{header}}
		s.Labels[page] = []*ScriptSection{menu}
		endRow := min(startRow+teleportMaxRowsPage, len(rows))
		for _, row := range rows[startRow:endRow] {
			links := make([]string, 0, len(row))
			for _, item := range row {
				label := fmt.Sprintf("%s-dest-%d", key, item.index)
				links = append(links, fmt.Sprintf("<%s/@%s>", item.caption, label))
				action := fmt.Sprintf("MAPMOVE %s AUTO %d", item.dest.mapID, item.dest.fee)
				if item.dest.fixed {
					action = fmt.Sprintf("MAPMOVE %s %d %d %d", item.dest.mapID, item.dest.point[0], item.dest.point[1], item.dest.fee)
				}
				s.Labels[label] = []*ScriptSection{{Actions: []string{action}}}
			}
			menu.SayText = append(menu.SayText, strings.Join(links, teleportRowSep))
		}
		var nav []string
		if startRow > 0 {
			nav = append(nav, fmt.Sprintf("<上一页/@%s>", pageLabel(startRow-teleportMaxRowsPage)))
		}
		if endRow < len(rows) {
			nav = append(nav, fmt.Sprintf("<下一页/@%s>", pageLabel(endRow)))
		}
		nav = append(nav, fmt.Sprintf("<返回/@%s>", parent))
		menu.SayText = append(menu.SayText, strings.Join(nav, "    "))
	}
}

// teleportMapTitle 优先采用配置的中文地图名，并补充原配置缺名的地图。
func teleportMapTitle(env *Environment) string {
	id := strings.ToLower(env.Name)
	if strings.HasPrefix(env.DisplayName, "行会战争地图") {
		return "行会战场"
	}
	if strings.ContainsFunc(env.DisplayName, func(r rune) bool { return unicode.Is(unicode.Han, r) }) && env.DisplayName != "待定" {
		return env.DisplayName
	}
	if title := extraTeleportMapTitles[id]; title != "" {
		return title
	}
	if len(id) == 4 && id[0] == 'b' && id[1] >= '0' && id[1] <= '3' {
		return "圣域房间"
	}
	if len(id) == 4 && id[0] == 'h' && strings.HasPrefix(id, "h0") {
		return "幻境"
	}
	if strings.HasPrefix(id, "t_") || strings.HasPrefix(id, "t1") || strings.HasPrefix(id, "t2") || strings.HasPrefix(id, "t3") {
		return "原版备用地图"
	}
	return "未命名地图"
}

// extraTeleportMapTitles 来自原版脚本用途、地图配置和同地形文件的名称。
var extraTeleportMapTitles = map[string]string{
	"d12": "丛林迷宫", "d1003": "赤月峡谷备用地图", "d10053": "山谷秘道备用地图", "d10054": "山谷秘道备用地图",
	"d423": "山谷矿区备用地图", "d619": "地牢备用地图", "g012": "热血足球场",
	"l002": "霸者大厅", "l003": "雷霆之路", "l004": "炼狱回廊", "l005": "封魔殿",
	"m100": "封魔道", "m101": "宫殿备用地图", "sd003": "小黑屋", "w0": "小黑屋", "w1": "小黑屋", "w2": "小黑屋",
	"b101": "圣域之门", "em000": "竞技之家一楼备用地图", "ev002": "竞技之家一楼备用地图",
	"ev000": "雷炎洞穴二层备用地图", "ev001": "雷炎洞穴一层备用地图", "s001": "石墓阵备用地图",
	"h001": "幻境一层", "h002": "幻境二层", "h003": "幻境三层", "h004": "幻境四层", "h005": "幻境五层",
	"h006": "幻境六层", "h007": "幻境七层", "h008": "幻境八层", "h009": "幻境九层", "h010": "幻境十层",
	"h102": "幻境二层北", "h104": "幻境四层北", "h105": "幻境五层北", "h106": "王者禁地", "hero1": "魔龙教主刷怪区",
	"t1061": "幻境迷宫·幽蛾入口", "t2061": "幻境迷宫·蛾影回廊", "t2062": "幻境迷宫·盘蛾石道",
	"t2063": "幻境迷宫·暗蛾岔口", "t3061": "幻境迷宫·蛾穴险径", "t3062": "幻境迷宫·深窟蛾影",
	"t3063": "幻境迷宫·楔蛾迷巢",
	"h201":  "沙巴克影之道一层", "h202": "沙巴克影之道二层", "h203": "沙巴克影之道三层", "h204": "沙巴克藏宝阁",
	"h301": "雷炎殿", "hl001": "雷炎之路一层", "hl002": "雷炎之路二层",
	"zlg002": "祖玛教主之家备用地图", "zlg003": "宫殿备用地图", "r001": "桃源之门备用地图",
	"t0007": "行会战场备用地图", "t105": "屠宰作坊备用地图", "t205": "屠宰作坊备用地图", "t305": "屠宰作坊备用地图",
}
