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
	{"比奇城", "0", 328, 273},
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

const (
	standardTeleportFee    = 2000
	deepDungeonTeleportFee = 500000
)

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

// teleportDestination 保存中文名称、地图和可选的定点落点。
type teleportDestination struct {
	title, mapID string
	point        [2]int
	fixed        bool
}

// buildTeleportCatalog 为整个世界生成一份脚本。城镇以实际 NPC 站位为中心，
// 其他地图优先使用原有进图路线的可通行落点。
func (m *MapManager) buildTeleportCatalog(npcs []*NpcObject) *NpcScript {
	script := &NpcScript{Labels: map[string][]*ScriptSection{
		"main": {{Conditions: []string{"CHECKPKPOINT 2"}, SayText: []string{
			"你的 PK 值达到 2，传送员暂不提供服务。", "<离开/@exit>",
		}, ElseAct: []string{"GOTO @main-1"}}},
		"main-1": {{SayText: []string{"<险恶地图传送/@dangerous-maps>", "<离开/@exit>"}}},
		"dangerous-maps": {{SayText: []string{
			"请选择目的地", "<洞穴最高层直达（50 万金币）/@teleport-deep-dungeons>",
			"<城镇传送/@teleport-towns>",
			"<商店传送/@teleport-shops>", "<其他地图/@teleport-maps>", "<返回/@main>    <离开/@exit>",
		}}},
	}}

	m.teleportLandings = make(map[*Environment][2]int)
	var towns, shops, maps, deepDungeons []teleportDestination
	shopMaps := make(map[*Environment]bool)
	for _, town := range townTeleports {
		env := m.FindMap(town.mapID)
		if env == nil {
			continue
		}
		point := [2]int{town.x, town.y}
		towns = append(towns, teleportDestination{town.name, env.Name, point, true})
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
		if _, city := m.teleportLandings[env]; city {
			continue
		}
		title := teleportMapTitle(env)
		route, hasEntrance := entrances[env]
		dest := teleportDestination{title, env.Name, [2]int{route.DstX, route.DstY}, hasEntrance}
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
			continue
		}
		if strings.ContainsAny(title, "店铺") || strings.Contains(title, "仓库") ||
			strings.Contains(title, "客栈") || strings.Contains(title, "旅馆") || strings.Contains(title, "钱庄") || strings.Contains(title, "药品屋") {
			shopMaps[env] = true
			if hasEntrance {
				dest.title = teleportRegion(route.SrcMap, route.SrcX, route.SrcY, m) + "·" + title
			}
			shops = append(shops, dest)
		} else {
			maps = append(maps, dest)
		}
	}

	// 无室内地图的商店也可以直接传送到店主旁边。
	for _, npc := range npcs {
		if !npc.IsMerchant || shopMaps[npc.envir] {
			continue
		}
		shop := npc.GetScript()
		if shop == nil || (!shop.Capabilities["buy"] && !shop.Capabilities["sell"] && !shop.Capabilities["trading"] &&
			!shop.Capabilities["storage"] && len(shop.Goods) == 0) {
			continue
		}
		title := teleportRegion(npc.MapName, npc.CurrX, npc.CurrY, m) + "·" + npc.Name
		shops = append(shops, teleportDestination{title, npc.envir.Name, [2]int{npc.CurrX, npc.CurrY}, true})
	}

	for _, category := range []struct {
		key, title   string
		destinations []teleportDestination
		fee          int
	}{
		{"teleport-towns", "城镇", towns, standardTeleportFee},
		{"teleport-shops", "商店", shops, standardTeleportFee},
		{"teleport-maps", "其他地图", maps, standardTeleportFee},
		{"teleport-deep-dungeons", "洞穴最高层", deepDungeons, deepDungeonTeleportFee},
	} {
		script.addTeleportPages(category.key, category.title, category.destinations, category.fee)
	}
	return script
}

// teleportRegion 按距城镇传送员的距离区分同一地图上的不同城镇。
func teleportRegion(mapID string, x, y int, maps *MapManager) string {
	best, name := int(^uint(0)>>1), ""
	for _, town := range townTeleports {
		if strings.EqualFold(town.mapID, mapID) {
			dx, dy := x-town.x, y-town.y
			if distance := dx*dx + dy*dy; distance < best {
				best, name = distance, town.name
			}
		}
	}
	if name != "" {
		return name
	}
	return teleportMapTitle(maps.FindMap(mapID))
}

// addTeleportPages 控制每页条数，避免超出客户端对话框。
func (s *NpcScript) addTeleportPages(key, title string, destinations []teleportDestination, fee int) {
	const pageSize, groupSize = 8, 80
	pageLabel := func(start int) string {
		return fmt.Sprintf("%s-page-%d", key, start)
	}
	index := &ScriptSection{SayText: []string{title}}
	s.Labels[key] = []*ScriptSection{index}
	for start := 0; start < len(destinations); start += groupSize {
		end := min(start+groupSize, len(destinations))
		label := fmt.Sprintf("%s-group-%d", key, start)
		index.SayText = append(index.SayText, fmt.Sprintf("<第 %d–%d 页/@%s>", start/pageSize+1, (end+pageSize-1)/pageSize, label))
		group := &ScriptSection{SayText: []string{title}}
		s.Labels[label] = []*ScriptSection{group}
		for offset := start; offset < end; offset += pageSize {
			first, last := destinations[offset].mapID, destinations[min(offset+pageSize, end)-1].mapID
			group.SayText = append(group.SayText, fmt.Sprintf("<第 %d 页（%s 至 %s）/@%s>", offset/pageSize+1, first, last, pageLabel(offset)))
		}
		group.SayText = append(group.SayText, fmt.Sprintf("<返回/@%s>", key))
	}
	index.SayText = append(index.SayText, "<返回/@dangerous-maps>")
	for start := 0; start < len(destinations) || start == 0; start += pageSize {
		page := pageLabel(start)
		menu := &ScriptSection{SayText: []string{fmt.Sprintf("%s（第 %d 页，每次 %d 金币）", title, start/pageSize+1, fee)}}
		s.Labels[page] = []*ScriptSection{menu}
		end := min(start+pageSize, len(destinations))
		for i, dest := range destinations[start:end] {
			label := fmt.Sprintf("%s-dest-%d", key, start+i)
			menu.SayText = append(menu.SayText, fmt.Sprintf("<%s（%s）/@%s>", dest.title, dest.mapID, label))
			action := fmt.Sprintf("MAPMOVE %s AUTO %d", dest.mapID, fee)
			if dest.fixed {
				action = fmt.Sprintf("MAPMOVE %s %d %d %d", dest.mapID, dest.point[0], dest.point[1], fee)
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
		nav = append(nav, "<返回/@dangerous-maps>")
		menu.SayText = append(menu.SayText, strings.Join(nav, "    "))
	}
	if len(destinations) <= groupSize {
		s.Labels[key] = s.Labels[pageLabel(0)]
	}
}

// teleportMapTitle 优先采用配置的中文地图名，并补充原配置缺名的地图。
func teleportMapTitle(env *Environment) string {
	if strings.ContainsFunc(env.DisplayName, func(r rune) bool { return unicode.Is(unicode.Han, r) }) && env.DisplayName != "待定" {
		return env.DisplayName
	}
	id := strings.ToLower(env.Name)
	if title := extraTeleportMapTitles[id]; title != "" {
		return title
	}
	if len(id) == 4 && (id[0] == 'b') && (id[1] == '1' || id[1] == '2' || id[1] == '3') {
		return "圣域房间"
	}
	if len(id) == 4 && id[0] == 'h' && strings.HasPrefix(id, "h0") {
		return "幻境第" + strings.TrimLeft(id[1:], "0") + "层"
	}
	if strings.HasPrefix(id, "t_") || strings.HasPrefix(id, "t1") || strings.HasPrefix(id, "t2") || strings.HasPrefix(id, "t3") {
		return "原版备用地图"
	}
	return "原版未命名地图"
}

// extraTeleportMapTitles 来自原版脚本用途、地图配置和同地形文件的名称。
var extraTeleportMapTitles = map[string]string{
	"d12": "丛林迷宫", "d1003": "赤月峡谷备用地图", "d10053": "山谷秘道备用地图", "d10054": "山谷秘道备用地图",
	"d423": "山谷矿区备用地图", "d619": "地牢备用地图", "g012": "热血足球场",
	"l002": "霸者大厅", "l003": "雷霆之路", "l004": "炼狱回廊", "l005": "封魔殿",
	"m100": "封魔道", "m101": "宫殿备用地图", "sd003": "小黑屋", "w0": "小黑屋", "w1": "小黑屋", "w2": "小黑屋",
}
