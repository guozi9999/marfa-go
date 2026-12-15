// 本文件为传送员生成按地图编号排列的直达目录。
package main

import (
	"fmt"
	"sort"
	"strings"
)

// addTeleportCatalog 将目录和目的地加入原有脚本，沿用 NPC 对话和传送流程。
func (s *NpcScript) addTeleportCatalog(maps *MapManager) {
	const (
		catalog   = "all-maps"
		fee       = 2000
		pageSize  = 10
		groupSize = 80
	)
	main := s.Labels["main-1"]
	names := maps.GetMapList()
	if len(main) == 0 || len(names) == 0 {
		return
	}
	sort.Slice(names, func(i, j int) bool {
		return strings.ToLower(names[i]) < strings.ToLower(names[j])
	})
	main[0].SayText = append([]string{"<所有地图直达/@all-maps>"}, main[0].SayText...)

	index := &ScriptSection{SayText: []string{"选择地图编号范围"}}
	s.Labels[catalog] = []*ScriptSection{index}
	for groupStart := 0; groupStart < len(names); groupStart += groupSize {
		groupEnd := min(groupStart+groupSize, len(names))
		groupLabel := fmt.Sprintf("all-maps-group-%d", groupStart)
		index.SayText = append(index.SayText, fmt.Sprintf("<%s 至 %s/@%s>", names[groupStart], names[groupEnd-1], groupLabel))
		group := &ScriptSection{SayText: []string{"选择地图编号范围"}}
		s.Labels[groupLabel] = []*ScriptSection{group}
		for pageStart := groupStart; pageStart < groupEnd; pageStart += pageSize {
			pageEnd := min(pageStart+pageSize, groupEnd)
			pageLabel := fmt.Sprintf("all-maps-page-%d", pageStart)
			group.SayText = append(group.SayText, fmt.Sprintf("<%s 至 %s/@%s>", names[pageStart], names[pageEnd-1], pageLabel))
			page := &ScriptSection{SayText: []string{fmt.Sprintf("选择目的地（每次 %d 金币）", fee)}}
			s.Labels[pageLabel] = []*ScriptSection{page}
			for i, name := range names[pageStart:pageEnd] {
				label := fmt.Sprintf("all-maps-dest-%d", pageStart+i)
				display := name
				if title := maps.FindMap(name).DisplayName; title != "" {
					display = fmt.Sprintf("%s（%s）", title, name)
				}
				page.SayText = append(page.SayText, fmt.Sprintf("<%s/@%s>", display, label))
				s.Labels[label] = []*ScriptSection{{Actions: []string{fmt.Sprintf("MAPMOVE %s AUTO %d", name, fee)}}}
			}
			page.SayText = append(page.SayText, fmt.Sprintf("<返回/@%s>    <地图目录/@%s>", groupLabel, catalog))
		}
		group.SayText = append(group.SayText, "<返回地图目录/@all-maps>")
	}
	index.SayText = append(index.SayText, "<返回传送员/@main>    <离开/@exit>")
}
