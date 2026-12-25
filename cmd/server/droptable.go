package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/guozi9999/marfago/internal/log"
	"github.com/guozi9999/marfago/internal/protocol"
)

type DropEntry struct {
	ItemName      string
	Num           int // 分子，<=0 按 1 处理（兼容旧字面量）
	Chance        int // 分母（Num/Chance 概率）
	Count         int
	MinCount      int // 金币/数量下限，<=0 时回退 Gold/Count
	Gold          int
	ScaleWithRate *bool // nil=沿用默认（仅装备吃全局爆率倍率）；true/false 显式控制
	Broadcast     bool  // 掉落时全服公告
}

// DropPoolItem 表示权重掉落池中的单个候选项。
type DropPoolItem struct {
	ItemName  string
	Weight    int
	Count     int
	MinCount  int
	Gold      int
	Broadcast bool
}

// DropPool 表示按概率触发后从候选项中按权重抽取若干次的掉落池。
type DropPool struct {
	Name          string
	Num           int
	Chance        int
	Rolls         int
	ScaleWithRate *bool
	Broadcast     bool
	Entries       []DropPoolItem
}

type DropTable struct {
	tables map[string][]DropEntry
	pools  map[string][]DropPool
}

// LootBonusSkillEntry 描述小极品可选技能池中的单个技能及其权重。
type LootBonusSkillEntry struct {
	ID      int    `json:"id,omitempty"`      // 技能 MagID（与 Name 任填其一）
	Name    string `json:"name,omitempty"`    // 技能名称
	Weight  int    `json:"weight,omitempty"`  // 权重（<=0 按 1 处理）
	Enabled *bool  `json:"enabled,omitempty"` // nil 或 true 表示启用
}

// LootBonusConfig 控制怪物掉落装备的小极品生成规则（serverconfig/gameplay/loot_bonus.jsonc）。
type LootBonusConfig struct {
	Enabled     *bool                 `json:"enabled,omitempty"`
	Chance      *int                  `json:"chance,omitempty"`
	SkillWeight int                   `json:"skillWeight,omitempty"`
	StatWeight  int                   `json:"statWeight,omitempty"`
	MinStat     *int                  `json:"minStat,omitempty"` // 属性最小增幅（默认 0，范围 0..100）
	MaxStat     *int                  `json:"maxStat,omitempty"` // 属性最大增幅（默认 20，范围 0..100）
	AllowDC     *bool                 `json:"allowDC,omitempty"` // 是否允许随机攻击（默认 true）
	AllowMC     *bool                 `json:"allowMC,omitempty"` // 是否允许随机魔法（默认 true）
	AllowSC     *bool                 `json:"allowSC,omitempty"` // 是否允许随机道术（默认 true）
	Skills      []LootBonusSkillEntry `json:"skills,omitempty"`  // 自定义附带技能池；为空则沿用默认 5 项经典技能
}

func (c *LootBonusConfig) isEnabled() bool {
	if c == nil || c.Enabled == nil {
		return true
	}
	return *c.Enabled
}

func (c *LootBonusConfig) effectiveChance(cfg *ServerConfig) int {
	if c != nil && c.Chance != nil {
		return *c.Chance
	}
	if cfg != nil {
		return cfg.GetAddValueChance()
	}
	return 0
}

func (c *LootBonusConfig) weights() (skillWeight, statWeight int) {
	if c == nil {
		return 1, 1
	}
	sw, stw := c.SkillWeight, c.StatWeight
	if sw <= 0 && stw <= 0 {
		return 1, 1
	}
	if sw < 0 {
		sw = 0
	}
	if stw < 0 {
		stw = 0
	}
	return sw, stw
}

func (c *LootBonusConfig) statRange() (minPts, maxPts int) {
	minPts, maxPts = 0, 20
	if c == nil {
		return minPts, maxPts
	}
	if c.MinStat != nil {
		minPts = *c.MinStat
	}
	if c.MaxStat != nil {
		maxPts = *c.MaxStat
	}
	if minPts < 0 {
		minPts = 0
	}
	if minPts > protocol.LootBonusMaxStat {
		minPts = protocol.LootBonusMaxStat
	}
	if maxPts < 0 {
		maxPts = 0
	}
	if maxPts > protocol.LootBonusMaxStat {
		maxPts = protocol.LootBonusMaxStat
	}
	if maxPts < minPts {
		maxPts = minPts
	}
	return minPts, maxPts
}

func (c *LootBonusConfig) allowedStatKinds() []int {
	if c == nil {
		return []int{0, 1, 2}
	}
	kinds := make([]int, 0, 3)
	if c.AllowDC == nil || *c.AllowDC {
		kinds = append(kinds, 0)
	}
	if c.AllowMC == nil || *c.AllowMC {
		kinds = append(kinds, 1)
	}
	if c.AllowSC == nil || *c.AllowSC {
		kinds = append(kinds, 2)
	}
	if len(kinds) == 0 {
		return []int{0, 1, 2}
	}
	return kinds
}

// LoadLootBonusConfig 读取可选的小极品配置文件；文件缺失时返回 nil（沿用默认规则）。
func LoadLootBonusConfig(configDir string) *LootBonusConfig {
	if configDir == "" {
		return nil
	}
	path := filepath.Join(configDir, "gameplay", "loot_bonus.jsonc")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var cfg LootBonusConfig
	if err := parseJSONC(data, &cfg); err != nil {
		log.Logf(log.LevelWarn, "DropTable", "failed to parse %s: %v", path, err)
		return nil
	}
	log.Logf(log.LevelInfo, "DropTable", "loaded loot bonus config from %s", path)
	return &cfg
}

type dropFileItem struct {
	Prob          string `json:"prob"`
	Name          string `json:"name"`
	Count         int    `json:"count"`
	MinCount      int    `json:"minCount,omitempty"`
	MaxCount      int    `json:"maxCount,omitempty"`
	ScaleWithRate *bool  `json:"scaleWithRate,omitempty"`
	Broadcast     bool   `json:"broadcast,omitempty"`
}

type dropFilePoolEntry struct {
	Name      string `json:"name"`
	Weight    int    `json:"weight"`
	Count     int    `json:"count,omitempty"`
	MinCount  int    `json:"minCount,omitempty"`
	MaxCount  int    `json:"maxCount,omitempty"`
	Broadcast bool   `json:"broadcast,omitempty"`
}

type dropFilePool struct {
	Name          string              `json:"name,omitempty"`
	Prob          string              `json:"prob"`
	Rolls         int                 `json:"rolls,omitempty"`
	ScaleWithRate *bool               `json:"scaleWithRate,omitempty"`
	Broadcast     bool                `json:"broadcast,omitempty"`
	Entries       []dropFilePoolEntry `json:"entries"`
}

type dropFile struct {
	Items   []dropFileItem `json:"items"`
	Pools   []dropFilePool `json:"pools,omitempty"`
	Monster string         `json:"monster"`
}

func LoadDropTables(dir string) *DropTable {
	dt := &DropTable{
		tables: make(map[string][]DropEntry),
		pools:  make(map[string][]DropPool),
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		log.Logf(log.LevelWarn, "DropTable", "directory not found: %s, using default drop tables", dir)
		dt.loadDefaults()
		return dt
	}

	count := 0
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".jsonc") {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if err := dt.loadFile(path); err != nil {
			log.Logf(log.LevelWarn, "DropTable", "failed to load %s: %v", path, err)
			continue
		}
		count++
	}

	if count == 0 {
		log.Logf(log.LevelWarn, "DropTable", "no drop files found in %s, using default drop tables", dir)
		dt.loadDefaults()
		return dt
	}

	log.Logf(log.LevelInfo, "DropTable", "loaded %d drop tables from %s", count, dir)
	return dt
}

func (dt *DropTable) loadFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	var df dropFile
	if err := parseJSONC(data, &df); err != nil {
		return err
	}

	if df.Monster == "" {
		return fmt.Errorf("missing monster field")
	}

	var drops []DropEntry
	for _, item := range df.Items {
		num, denom := parseProbFraction(item.Prob)
		if num <= 0 || denom <= 0 {
			continue
		}
		minCnt, maxCnt := normalizeDropCounts(item.Count, item.MinCount, item.MaxCount)
		entry := DropEntry{
			ItemName:      item.Name,
			Num:           num,
			Chance:        denom,
			Count:         maxCnt,
			MinCount:      minCnt,
			ScaleWithRate: item.ScaleWithRate,
			Broadcast:     item.Broadcast,
		}
		if item.Name == "金币" {
			entry.Gold = minCnt
		}
		drops = append(drops, entry)
	}

	var pools []DropPool
	for _, p := range df.Pools {
		num, denom := parseProbFraction(p.Prob)
		if num <= 0 || denom <= 0 || len(p.Entries) == 0 {
			continue
		}
		rolls := p.Rolls
		if rolls <= 0 {
			rolls = 1
		}
		pool := DropPool{
			Name:          p.Name,
			Num:           num,
			Chance:        denom,
			Rolls:         rolls,
			ScaleWithRate: p.ScaleWithRate,
			Broadcast:     p.Broadcast,
		}
		for _, pe := range p.Entries {
			w := pe.Weight
			if w <= 0 {
				w = 1
			}
			minCnt, maxCnt := normalizeDropCounts(pe.Count, pe.MinCount, pe.MaxCount)
			pi := DropPoolItem{
				ItemName:  pe.Name,
				Weight:    w,
				Count:     maxCnt,
				MinCount:  minCnt,
				Broadcast: pe.Broadcast,
			}
			if pe.Name == "金币" {
				pi.Gold = minCnt
			}
			pool.Entries = append(pool.Entries, pi)
		}
		if len(pool.Entries) > 0 {
			pools = append(pools, pool)
		}
	}

	dt.tables[df.Monster] = drops
	if len(pools) > 0 {
		if dt.pools == nil {
			dt.pools = make(map[string][]DropPool)
		}
		dt.pools[df.Monster] = pools
	}
	return nil
}

func normalizeDropCounts(count, minCount, maxCount int) (int, int) {
	if maxCount <= 0 {
		maxCount = count
	}
	if maxCount <= 0 {
		maxCount = 1
	}
	if minCount <= 0 {
		minCount = maxCount
	}
	if minCount > maxCount {
		maxCount = minCount
	}
	return minCount, maxCount
}

// parseProbFraction 解析掉落概率字符串，支持 "1/10"、"3/100"、"25%"、"0.5%"、"1"。
func parseProbFraction(prob string) (num, denom int) {
	s := strings.TrimSpace(prob)
	if s == "" {
		return 0, 0
	}
	if strings.HasSuffix(s, "%") {
		pctStr := strings.TrimSpace(strings.TrimSuffix(s, "%"))
		v, err := strconv.ParseFloat(pctStr, 64)
		if err != nil || v <= 0 {
			return 0, 0
		}
		const scale = 10000
		n := int(math.Round(v * scale / 100.0))
		if n <= 0 {
			n = 1
		}
		return n, scale
	}
	parts := strings.Split(s, "/")
	if len(parts) == 1 {
		v, err := strconv.Atoi(strings.TrimSpace(parts[0]))
		if err != nil || v <= 0 {
			return 0, 0
		}
		return 1, v
	}
	if len(parts) != 2 {
		return 0, 0
	}
	n, err1 := strconv.Atoi(strings.TrimSpace(parts[0]))
	d, err2 := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil || n <= 0 || d <= 0 {
		return 0, 0
	}
	return n, d
}

func parseProb(prob string) int {
	_, denom := parseProbFraction(prob)
	return denom
}

func (dt *DropTable) loadDefaults() {
	defaultDrops := []DropEntry{
		{ItemName: "金币", Num: 1, Chance: 3, Count: 30, MinCount: 30, Gold: 30},
		{ItemName: "金创药(小量)", Num: 1, Chance: 10, Count: 1, MinCount: 1},
	}
	dt.tables["*"] = defaultDrops
}

func (dt *DropTable) GetDrops(monsterName string) []DropEntry {
	if dt == nil {
		return nil
	}
	if drops, ok := dt.tables[monsterName]; ok {
		return drops
	}
	if drops, ok := dt.tables["*"]; ok {
		return drops
	}
	return nil
}

func (dt *DropTable) GetPools(monsterName string) []DropPool {
	if dt == nil || dt.pools == nil {
		return nil
	}
	if pools, ok := dt.pools[monsterName]; ok {
		return pools
	}
	if pools, ok := dt.pools["*"]; ok {
		return pools
	}
	return nil
}
