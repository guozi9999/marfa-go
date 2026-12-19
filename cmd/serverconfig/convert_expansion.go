// 本文件将新增地图及远古传送脚本纳入配置转换。
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/guozi9999/marfago/internal/worldexpansion"
)

var expansionConfig = func() (config struct {
	Maps []struct {
		MapInfo
		MiniMapID int
	}
	Routes  []MapRoute
	Spawns  []MonGen
	Ancient []struct {
		File, MapID, Title string
		X, Y               int
	}
}) {
	if err := json.Unmarshal(worldexpansion.Config, &config); err != nil {
		panic(err)
	}
	return config
}()

// writeAncientTeleportScripts 将原远古入口改为公开地图的直达传送。
func writeAncientTeleportScripts(dir string) error {
	for _, entry := range expansionConfig.Ancient {
		script := fmt.Sprintf("[@main]\n<前往%s/@enter>\\\n<离开/@exit>\n\n[@enter]\n#ACT\nMAPMOVE %s %d %d\n",
			entry.Title, entry.MapID, entry.X, entry.Y)
		if err := os.WriteFile(filepath.Join(dir, entry.File), []byte(script), 0o644); err != nil {
			return err
		}
	}
	return nil
}
