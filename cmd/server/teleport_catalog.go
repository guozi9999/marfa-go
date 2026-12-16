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
	{"苍月岛", "5", 141, 335},
	{"魔龙城", "6", 124, 156},
	{"白日门", "11", 181, 322},
	{"南蛮城", "nanm", 175, 175},
}

const standardTeleportFee = 2000

// mapTeleportFee 按地图中最高的非守卫刷新怪物等级分档收费。
func mapTeleportFee(level int) int {
	switch {
	case level >= 100:
		return 1000000
	case level >= 80:
		return 500000
	case level >= 60:
		return 250000
	case level >= 40:
		return 100000
	case level >= 20:
		return 20000
	default:
		return standardTeleportFee
	}
}

// deepDungeonTitles 标明各洞穴的最高层或最终首领房，编号以地图路线为准。
var deepDungeonTitles = map[string]string{
	"d003":   "兽人古墓三层",
	"d012":   "洞穴二层",
	"d024":   "沃玛寺庙三层",
	"d404":   "比奇废矿·矿区B二层",
	"d422":   "毒蛇山谷矿区深处",
	"d515":   "祖玛教主之家",
	"d606":   "蜈蚣洞·死亡棺材",
	"d717":   "石墓七层",
	"d10061": "赤月峡谷·恶魔祭坛",
	"d10062": "赤月峡谷·赤月魔穴",
	"d2013":  "封魔殿",
	"d2052":  "尸魔洞三层",
	"d2067":  "骨魔洞五层",
	"d2079":  "牛魔寺庙大厅",
	"d2083":  "雷炎洞穴·火龙殿",
	"e002":   "沃玛自然洞穴深处",
	"e703":   "香石墓穴三层",
	"fox03":  "狐月神殿",
	"h010":   "幻境十层",
	"hsdk3":  "血红洞窟·邪恶之心",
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

// teleportDestination 保存中文名称、地图、费用和可选的定点落点。
type teleportDestination struct {
	title, mapID string
	point        [2]int
	fixed        bool
	fee          int
}

// teleportMapRegions 按原版地图编号归并同一区域的洞穴、楼层和房间。
var teleportMapRegions = []struct {
	key, title string
	prefixes   []string
}{
	{"bichon", "比奇与沃玛", []string{"0", "d00", "d01", "d02", "d03", "d04", "d05", "dm0", "d40", "d41", "e00"}},
	{"snake", "毒蛇山谷", []string{"d42", "e40"}},
	{"mongchon", "盟重与沙巴克", []string{"3", "d5", "d6", "d7", "e60", "e70", "m001", "s001", "h20"}},
	{"redmoon", "白日门与赤月", []string{"11", "d100", "d12"}},
	{"fengmo", "封魔谷", []string{"4", "d200", "d201", "b34", "l00", "m100"}},
	{"cangyue", "苍月与雷炎", []string{"5", "d205", "d206", "d207", "d208", "h301", "hl", "ev00"}},
	{"dragon", "魔龙、狐月与南蛮", []string{"6", "ga1", "b357", "fox", "hsdk", "dygw", "ygfx", "nanm", "hero1"}},
	{"illusion", "幻境与圣域", []string{"h0", "h10", "b0", "b1", "b2", "b30", "b31", "b32"}},
	{"other", "其他场景", []string{""}},
}

// buildTeleportCatalog 为整个世界生成一份脚本。城镇以实际 NPC 站位为中心，
// 地图目的地优先使用原有进图路线的可通行落点。
func (m *MapManager) buildTeleportCatalog(spawns []MonGenEntry, monsters *MonsterDB) *NpcScript {
	script := &NpcScript{Labels: map[string][]*ScriptSection{
		"main": {{Conditions: []string{"CHECKPKPOINT 2"}, SayText: []string{
			"你的 PK 值达到 2，传送员暂不提供服务。", "<离开/@exit>",
		}, ElseAct: []string{"GOTO @main-1"}}},
		"main-1": {{SayText: []string{
			"<险恶地图/@teleport-dangerous-maps>", "<洞穴最高层直达/@teleport-deep-dungeons>",
			"<城镇传送/@teleport-towns>", "<离开/@exit>",
		}}},
	}}

	m.teleportLandings = make(map[*Environment][2]int)
	var towns, otherMaps, dangerous, deepDungeons []teleportDestination
	var expansionMaps []teleportDestination
	monsterLevels := make(map[*Environment]int)
	for _, spawn := range spawns {
		if spawn.Count <= 0 || spawn.MonName == "弓箭守卫" {
			continue
		}
		env := m.FindMap(spawn.MapName)
		level := monsterLevels[env]
		if monsters != nil {
			if def := monsters.GetByName(spawn.MonName); def != nil {
				level = max(level, def.Lvl)
			}
		}
		monsterLevels[env] = level
	}
	for _, town := range townTeleports {
		env := m.FindMap(town.mapID)
		if env == nil {
			continue
		}
		point := [2]int{town.x, town.y}
		towns = append(towns, teleportDestination{town.name, env.Name, point, true, standardTeleportFee})
		if _, exists := m.teleportLandings[env]; !exists {
			m.teleportLandings[env] = point
		}
	}

	// 记录进入地图的原版路线。避开出口触发格，室内落点留在入口一侧。
	entrances := make(map[*Environment]MapRoute)
	for _, route := range m.routes {
		env := m.FindMap(route.DstMap)
		if env == nil || strings.EqualFold(route.SrcMap, route.DstMap) || m.FindMap(route.SrcMap) == nil {
			continue
		}
		if _, exists := entrances[env]; !exists && env.CanWalk(route.DstX, route.DstY) &&
			m.FindRoute(env.Name, route.DstX, route.DstY) == nil {
			entrances[env] = route
		}
	}

	names := m.GetMapList()
	sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
	for _, name := range names {
		env := m.FindMap(name)
		title := teleportMapTitle(env)
		if point, ok := m.expansionEntries[env]; ok {
			m.teleportLandings[env] = point
			expansionMaps = append(expansionMaps, teleportDestination{title, env.Name, point, true, 0})
			continue
		}
		level, hasMonsters := monsterLevels[env]
		fee := mapTeleportFee(level)
		if point, city := m.teleportLandings[env]; city {
			if hasMonsters {
				dangerous = append(dangerous, teleportDestination{title, env.Name, point, true, fee})
			}
			continue
		}
		route, hasEntrance := entrances[env]
		dest := teleportDestination{title, env.Name, [2]int{route.DstX, route.DstY}, hasEntrance, fee}
		if hasEntrance {
			m.teleportLandings[env] = dest.point
		}
		id := strings.ToLower(name)
		if title := deepDungeonTitles[id]; title != "" {
			dest.title = title
			if id == "fox03" {
				// 狐月墓石脚本的进殿点不在地图路线表里。
				dest.point, dest.fixed = [2]int{43, 55}, true
			}
			deepDungeons = append(deepDungeons, dest)
		}
		if hasMonsters {
			dangerous = append(dangerous, dest)
			continue
		}
		if strings.ContainsAny(title, "店铺") || strings.Contains(title, "仓库") ||
			strings.Contains(title, "客栈") || strings.Contains(title, "旅馆") || strings.Contains(title, "钱庄") || strings.Contains(title, "药品屋") {
			continue
		}
		otherMaps = append(otherMaps, dest)
	}

	const regionMenu = "teleport-dangerous-maps"
	regions := make([][]teleportDestination, len(teleportMapRegions))
	for _, dest := range append(dangerous, otherMaps...) {
		id := strings.ToLower(dest.mapID)
		for i, region := range teleportMapRegions {
			if slices.ContainsFunc(region.prefixes, func(prefix string) bool { return strings.HasPrefix(id, prefix) }) {
				regions[i] = append(regions[i], dest)
				break
			}
		}
	}
	menu := &ScriptSection{SayText: []string{"险恶地图 · 请选择区域"}}
	script.Labels[regionMenu] = []*ScriptSection{menu}
	var regionLinks []string
	for i, region := range teleportMapRegions {
		destinations := regions[i]
		if len(destinations) == 0 {
			continue
		}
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
		key := regionMenu + "-" + region.key
		regionLinks = append(regionLinks, fmt.Sprintf("<%s/@%s>", region.title, key))
		script.addTeleportPages(key, region.title, regionMenu, destinations)
	}
	for i := 0; i < len(regionLinks); i += 2 {
		menu.SayText = append(menu.SayText, strings.Join(regionLinks[i:min(i+2, len(regionLinks))], "    "))
	}
	menu.SayText = append(menu.SayText, "<返回/@main>")
	script.addTeleportPages("teleport-towns", "城镇", "main", towns)
	script.addTeleportPages("teleport-deep-dungeons", "洞穴最高层", "main", deepDungeons)
	if len(expansionMaps) > 0 {
		main := script.Labels["main-1"][0]
		main.SayText = append([]string{"<新增地图直达/@teleport-expansion>"}, main.SayText...)
		script.addTeleportPages("teleport-expansion", "新增地图", "main", expansionMaps)
	}
	return script
}

// addTeleportPages 控制每页条数，避免超出客户端对话框。
func (s *NpcScript) addTeleportPages(key, title, parent string, destinations []teleportDestination) {
	const pageSize = 6
	pageLabel := func(start int) string {
		if start == 0 {
			return key
		}
		return fmt.Sprintf("%s-page-%d", key, start)
	}
	for start := 0; start < len(destinations) || start == 0; start += pageSize {
		page := pageLabel(start)
		menu := &ScriptSection{SayText: []string{fmt.Sprintf("%s（第 %d 页）", title, start/pageSize+1)}}
		s.Labels[page] = []*ScriptSection{menu}
		end := min(start+pageSize, len(destinations))
		for i, dest := range destinations[start:end] {
			label := fmt.Sprintf("%s-dest-%d", key, start+i)
			menu.SayText = append(menu.SayText, fmt.Sprintf("<%s（%d 金币）/@%s>", dest.title, dest.fee, label))
			action := fmt.Sprintf("MAPMOVE %s AUTO %d", dest.mapID, dest.fee)
			if dest.fixed {
				action = fmt.Sprintf("MAPMOVE %s %d %d %d", dest.mapID, dest.point[0], dest.point[1], dest.fee)
			}
			s.Labels[label] = []*ScriptSection{{Actions: []string{action}}}
		}
		var nav []string
		if start > 0 {
			nav = append(nav, fmt.Sprintf("<上一页/@%s>", pageLabel(start-pageSize)))
		}
		if end < len(destinations) {
			nav = append(nav, fmt.Sprintf("<下一页/@%s>", pageLabel(end)))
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
	"h201": "沙巴克影之道一层", "h202": "沙巴克影之道二层", "h203": "沙巴克影之道三层", "h204": "沙巴克藏宝阁",
	"h301": "雷炎殿", "hl001": "雷炎之路一层", "hl002": "雷炎之路二层",
	"zlg002": "祖玛教主之家备用地图", "zlg003": "宫殿备用地图", "r001": "桃源之门备用地图",
	"t0007": "行会战场备用地图", "t105": "屠宰作坊备用地图", "t205": "屠宰作坊备用地图", "t305": "屠宰作坊备用地图",
}
