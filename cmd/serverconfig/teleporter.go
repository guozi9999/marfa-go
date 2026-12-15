// 生成传送员的险恶地图菜单和各地图的直达脚本。
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// addDangerousMapTeleports 给配置转换生成的传送员脚本追加共用菜单。
func addDangerousMapTeleports(scriptDir string) error {
	const cost = 2000
	// 落点取自原始地图的入口路线，位于对应副本内的可通行格。
	destinations := []struct {
		name, mapID string
		x, y        int
	}{
		{"兽人古墓一层", "D001", 155, 358},
		{"沃玛寺庙一层", "D022", 338, 356},
		{"蜈蚣洞·地牢一层东", "D601", 203, 236},
		{"石墓一层", "D711", 205, 198},
		{"祖玛寺庙一层", "D501", 166, 216},
		{"赤月峡谷南入口", "D10012", 49, 282},
		{"骨魔洞一层", "D2061", 19, 173},
		{"牛魔寺庙一层", "D2071", 221, 223},
	}

	var menu, actions strings.Builder
	fmt.Fprintf(&menu, "\n\n[@dangerous-maps]\n请选择险恶地图（每次%d金币）：\\\n", cost)
	for i, dest := range destinations {
		label := "dangerous-" + dest.mapID
		fmt.Fprintf(&menu, "<%s/@%s>", dest.name, label)
		if i%2 == 0 {
			menu.WriteString("    ")
		} else {
			menu.WriteString("\\\n")
		}
		fmt.Fprintf(&actions, "\n[@%s]\n#IF\ncheckgold %d\n#ACT\nmapmove %s %d %d %d\n#ELSESAY\n金钱不足!\\\n<返回/@dangerous-maps>\n", label, cost, dest.mapID, dest.x, dest.y, cost)
	}
	menu.WriteString("<返回/@main>    <离开/@exit>\n")

	paths, err := filepath.Glob(filepath.Join(scriptDir, "传送员-*.txt"))
	if err != nil {
		return err
	}
	const prompt = `你好, 你要去什么地方?\`
	const entry = `<险恶地图传送/@dangerous-maps>\`
	for _, path := range paths {
		data, err := ReadGBKFile(path)
		if err != nil {
			return err
		}
		script := strings.ReplaceAll(string(data), "\r\n", "\n")
		if !strings.Contains(script, prompt) || strings.Contains(script, entry) {
			continue
		}
		script = strings.Replace(script, prompt, prompt+"\n"+entry, 1)
		script = strings.TrimRight(script, "\n") + menu.String() + actions.String()
		if err := os.WriteFile(path, []byte(script), 0644); err != nil {
			return err
		}
	}
	return nil
}
