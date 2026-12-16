// 本文件提供新增地图的配置和客户端地形别名。
package worldexpansion

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed maps.json
var Config []byte

var terrainByMap = func() map[string]string {
	var config struct {
		Maps []struct {
			Index  string
			Source string
		}
	}
	if err := json.Unmarshal(Config, &config); err != nil {
		panic(err)
	}
	terrain := make(map[string]string, len(config.Maps))
	for _, entry := range config.Maps {
		terrain[entry.Index] = entry.Source
	}
	return terrain
}()

// Terrain 返回地图编号对应的原始地形文件名。
func Terrain(mapID string) string {
	if source := terrainByMap[strings.ToLower(mapID)]; source != "" {
		return source
	}
	return mapID
}
