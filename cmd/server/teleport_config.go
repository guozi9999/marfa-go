// 本文件从可选配置文件 serverconfig/gameplay/teleports.jsonc 加载传送员目录与费用配置。
package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/guozi9999/marfago/internal/log"
)

type townTeleportEntry struct {
	Name  string `json:"name"`
	MapID string `json:"map"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
}

type teleportRegionEntry struct {
	Key      string `json:"key"`
	Title    string `json:"title"`
	MinPower int    `json:"minPower"`
	Fee      int    `json:"fee"`
}

type teleportDungeonGroupEntry struct {
	First []string `json:"first"`
	Top   []string `json:"top"`
	Inner []string `json:"inner"`
}

// TeleportConfig 保存可配置化的传送员设置。所有字段均可选，缺省保留内置默认值。
type TeleportConfig struct {
	StandardFee       *int                        `json:"standardFee,omitempty"`
	DeepDungeonFee    *int                        `json:"deepDungeonFee,omitempty"`
	Towns             []townTeleportEntry         `json:"towns,omitempty"`
	DeepDungeonTitles map[string]string           `json:"deepDungeonTitles,omitempty"`
	NoDirectMaps      []string                    `json:"noDirectMaps,omitempty"`
	DungeonGroups     []teleportDungeonGroupEntry `json:"dungeonGroups,omitempty"`
	Regions           []teleportRegionEntry       `json:"regions,omitempty"`
}

var (
	activeStandardTeleportFee = standardTeleportFee
	activeDeepDungeonFee      = deepDungeonFee

	defaultTownTeleports = append([]struct {
		name, mapID string
		x, y        int
	}(nil), townTeleports...)
	defaultDeepDungeonTitles    = cloneStringMap(deepDungeonTitles)
	defaultTeleportNoDirectMaps = cloneBoolMap(teleportNoDirectMaps)
	defaultTeleportDungeonGrps  = append([]struct {
		first []string
		top   []string
		inner []string
	}(nil), teleportDungeonGroups...)
	defaultTeleportMapRegions = append([]struct {
		key, title string
		minPower   int
		fee        int
	}(nil), teleportMapRegions...)
)

func cloneStringMap(src map[string]string) map[string]string {
	dst := make(map[string]string, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func cloneBoolMap(src map[string]bool) map[string]bool {
	dst := make(map[string]bool, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

// ResetTeleportConfig 恢复传送员配置为内置默认值。
func ResetTeleportConfig() {
	activeStandardTeleportFee = standardTeleportFee
	activeDeepDungeonFee = deepDungeonFee
	townTeleports = append([]struct {
		name, mapID string
		x, y        int
	}(nil), defaultTownTeleports...)
	deepDungeonTitles = cloneStringMap(defaultDeepDungeonTitles)
	teleportNoDirectMaps = cloneBoolMap(defaultTeleportNoDirectMaps)
	teleportDungeonGroups = append([]struct {
		first []string
		top   []string
		inner []string
	}(nil), defaultTeleportDungeonGrps...)
	teleportMapRegions = append([]struct {
		key, title string
		minPower   int
		fee        int
	}(nil), defaultTeleportMapRegions...)
}

// LoadTeleportConfig 从 serverconfig/gameplay/teleports.jsonc 加载传送员配置。
// 文件不存在时恢复默认值且不报错，保证现有无此配置的环境完全兼容。
func LoadTeleportConfig(configDir string) error {
	ResetTeleportConfig()
	if configDir == "" {
		return nil
	}
	path := filepath.Join(configDir, "gameplay", "teleports.jsonc")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var cfg TeleportConfig
	if err := parseJSONC(data, &cfg); err != nil {
		return err
	}
	applyTeleportConfig(&cfg)
	log.Logf(log.LevelInfo, "Teleport", "loaded teleport config from %s", path)
	return nil
}

func applyTeleportConfig(cfg *TeleportConfig) {
	if cfg == nil {
		return
	}
	if cfg.StandardFee != nil && *cfg.StandardFee >= 0 {
		activeStandardTeleportFee = *cfg.StandardFee
	}
	if cfg.DeepDungeonFee != nil && *cfg.DeepDungeonFee >= 0 {
		activeDeepDungeonFee = *cfg.DeepDungeonFee
	}
	if len(cfg.Towns) > 0 {
		towns := make([]struct {
			name, mapID string
			x, y        int
		}, 0, len(cfg.Towns))
		for _, t := range cfg.Towns {
			if t.Name == "" || t.MapID == "" {
				continue
			}
			towns = append(towns, struct {
				name, mapID string
				x, y        int
			}{t.Name, t.MapID, t.X, t.Y})
		}
		if len(towns) > 0 {
			townTeleports = towns
		}
	}
	if len(cfg.DeepDungeonTitles) > 0 {
		m := make(map[string]string, len(cfg.DeepDungeonTitles))
		for k, v := range cfg.DeepDungeonTitles {
			m[strings.ToLower(strings.TrimSpace(k))] = v
		}
		deepDungeonTitles = m
	}
	if len(cfg.NoDirectMaps) > 0 {
		m := make(map[string]bool, len(cfg.NoDirectMaps))
		for _, id := range cfg.NoDirectMaps {
			if s := strings.ToLower(strings.TrimSpace(id)); s != "" {
				m[s] = true
			}
		}
		teleportNoDirectMaps = m
	}
	if len(cfg.DungeonGroups) > 0 {
		groups := make([]struct {
			first []string
			top   []string
			inner []string
		}, 0, len(cfg.DungeonGroups))
		for _, g := range cfg.DungeonGroups {
			groups = append(groups, struct {
				first []string
				top   []string
				inner []string
			}{g.First, g.Top, g.Inner})
		}
		teleportDungeonGroups = groups
	}
	if len(cfg.Regions) > 0 {
		regions := make([]struct {
			key, title string
			minPower   int
			fee        int
		}, 0, len(cfg.Regions))
		for _, r := range cfg.Regions {
			regions = append(regions, struct {
				key, title string
				minPower   int
				fee        int
			}{r.Key, r.Title, r.MinPower, r.Fee})
		}
		teleportMapRegions = regions
	}
}
