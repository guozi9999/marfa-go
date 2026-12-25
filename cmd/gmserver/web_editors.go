// 本文件提供爆率表、小极品、怪物表、传送员与 Lua 后置脚本的网页读写和热重载接口。
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/guozi9999/marfago/internal/gmconfig"
	"github.com/guozi9999/marfago/internal/log"
	"github.com/guozi9999/marfago/internal/protocol"
)

var (
	dropsSaveMu     sync.Mutex
	monstersSaveMu  sync.Mutex
	teleportsSaveMu sync.Mutex
	scriptsSaveMu   sync.Mutex
)

// --- 公共工具 ---

func safeConfigFilename(name, suffix string) (string, error) {
	cleaned := strings.TrimSpace(name)
	if cleaned == "" {
		return "", fmt.Errorf("文件名不能为空")
	}
	if strings.ContainsAny(cleaned, `/\:*?"<>|`) || strings.Contains(cleaned, "..") {
		return "", fmt.Errorf("文件名包含非法字符")
	}
	if !strings.HasSuffix(strings.ToLower(cleaned), strings.ToLower(suffix)) {
		cleaned += suffix
	}
	if filepath.Base(cleaned) != cleaned || cleaned == suffix {
		return "", fmt.Errorf("文件名无效")
	}
	return cleaned, nil
}

func (s *app) notifyReloadDetailed(path string) (applied bool, errMsg string) {
	resp, err := s.controlRequest(http.MethodPost, path, nil, "")
	if err != nil {
		return false, ""
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode == http.StatusOK {
		return true, ""
	}
	return false, strings.TrimSpace(string(body))
}

func writeAtomicJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return gmconfig.ReplaceFile(path, append(data, '\n'))
}

func decodeStrictJSON(w http.ResponseWriter, r *http.Request, maxBytes int64, dst any) bool {
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if contentType != "application/json" {
		http.Error(w, "请求必须使用 JSON", http.StatusUnsupportedMediaType)
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBytes))
	if err := dec.Decode(dst); err != nil || dec.Decode(new(any)) != io.EOF {
		http.Error(w, "JSON 格式无效", http.StatusBadRequest)
		return false
	}
	return true
}

// --- 爆率表与小极品 ---

type gmDropItem struct {
	Prob          string `json:"prob"`
	Name          string `json:"name"`
	Count         int    `json:"count,omitempty"`
	MinCount      int    `json:"minCount,omitempty"`
	MaxCount      int    `json:"maxCount,omitempty"`
	ScaleWithRate *bool  `json:"scaleWithRate,omitempty"`
	Broadcast     bool   `json:"broadcast,omitempty"`
}

type gmDropPoolEntry struct {
	Name      string `json:"name"`
	Weight    int    `json:"weight"`
	Count     int    `json:"count,omitempty"`
	MinCount  int    `json:"minCount,omitempty"`
	MaxCount  int    `json:"maxCount,omitempty"`
	Broadcast bool   `json:"broadcast,omitempty"`
}

type gmDropPool struct {
	Name          string            `json:"name,omitempty"`
	Prob          string            `json:"prob"`
	Rolls         int               `json:"rolls,omitempty"`
	ScaleWithRate *bool             `json:"scaleWithRate,omitempty"`
	Broadcast     bool              `json:"broadcast,omitempty"`
	Entries       []gmDropPoolEntry `json:"entries"`
}

type gmDropFile struct {
	Monster string       `json:"monster"`
	Items   []gmDropItem `json:"items"`
	Pools   []gmDropPool `json:"pools,omitempty"`
}

type gmDropSummary struct {
	File      string `json:"file"`
	Monster   string `json:"monster"`
	ItemCount int    `json:"itemCount"`
	PoolCount int    `json:"poolCount"`
}

type gmLootBonusSkillEntry struct {
	ID      int    `json:"id,omitempty"`
	Name    string `json:"name,omitempty"`
	Weight  int    `json:"weight,omitempty"`
	Enabled *bool  `json:"enabled,omitempty"`
}

type gmLootBonus struct {
	Enabled     *bool                   `json:"enabled,omitempty"`
	Chance      *int                    `json:"chance,omitempty"`
	SkillWeight int                     `json:"skillWeight,omitempty"`
	StatWeight  int                     `json:"statWeight,omitempty"`
	MinStat     *int                    `json:"minStat,omitempty"`
	MaxStat     *int                    `json:"maxStat,omitempty"`
	AllowDC     *bool                   `json:"allowDC,omitempty"`
	AllowMC     *bool                   `json:"allowMC,omitempty"`
	AllowSC     *bool                   `json:"allowSC,omitempty"`
	Skills      []gmLootBonusSkillEntry `json:"skills,omitempty"`
}

func (s *app) loadKnownItemNames() []string {
	var raw struct {
		Items []struct {
			Name string `json:"name"`
		} `json:"items"`
	}
	data, err := os.ReadFile(filepath.Join(s.configDir, "items", "std_items.jsonc"))
	if err != nil || gmconfig.ParseJSONC(data, &raw) != nil {
		return nil
	}
	seen := make(map[string]bool, len(raw.Items)+1)
	names := make([]string, 0, len(raw.Items)+1)
	seen["金币"] = true
	names = append(names, "金币")
	for _, it := range raw.Items {
		if it.Name != "" && !seen[it.Name] {
			seen[it.Name] = true
			names = append(names, it.Name)
		}
	}
	return names
}

func (s *app) loadKnownMonsterNames() []string {
	var raw struct {
		Monsters []struct {
			Name string `json:"name"`
		} `json:"monsters"`
	}
	data, err := os.ReadFile(filepath.Join(s.configDir, "monsters", "monster_db.jsonc"))
	if err != nil || gmconfig.ParseJSONC(data, &raw) != nil {
		return nil
	}
	seen := make(map[string]bool, len(raw.Monsters))
	names := make([]string, 0, len(raw.Monsters))
	for _, m := range raw.Monsters {
		if m.Name != "" && !seen[m.Name] {
			seen[m.Name] = true
			names = append(names, m.Name)
		}
	}
	sort.Strings(names)
	return names
}

func defaultLootBonusWeb() gmLootBonus {
	t := true
	minS, maxS := 0, 20
	return gmLootBonus{
		Enabled: &t, SkillWeight: 1, StatWeight: 1,
		MinStat: &minS, MaxStat: &maxS,
		AllowDC: &t, AllowMC: &t, AllowSC: &t,
	}
}

func (s *app) loadLootBonusForWeb() (gmLootBonus, bool) {
	path := filepath.Join(s.configDir, "gameplay", "loot_bonus.jsonc")
	data, err := os.ReadFile(path)
	if err != nil {
		return defaultLootBonusWeb(), false
	}
	var cfg gmLootBonus
	if err := gmconfig.ParseJSONC(data, &cfg); err != nil {
		return defaultLootBonusWeb(), false
	}
	t := true
	if cfg.Enabled == nil {
		cfg.Enabled = &t
	}
	if cfg.AllowDC == nil {
		cfg.AllowDC = &t
	}
	if cfg.AllowMC == nil {
		cfg.AllowMC = &t
	}
	if cfg.AllowSC == nil {
		cfg.AllowSC = &t
	}
	if cfg.MinStat == nil {
		v := 0
		cfg.MinStat = &v
	}
	if cfg.MaxStat == nil {
		v := 20
		cfg.MaxStat = &v
	}
	if cfg.SkillWeight == 0 && cfg.StatWeight == 0 {
		cfg.SkillWeight, cfg.StatWeight = 1, 1
	}
	return cfg, true
}

func (s *app) handleListDrops(w http.ResponseWriter, r *http.Request) {
	dir := filepath.Join(s.configDir, "monsters", "mon_items")
	entries, err := os.ReadDir(dir)
	list := make([]gmDropSummary, 0)
	if err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".jsonc") {
				continue
			}
			data, readErr := os.ReadFile(filepath.Join(dir, e.Name()))
			if readErr != nil {
				continue
			}
			var df gmDropFile
			if gmconfig.ParseJSONC(data, &df) != nil {
				continue
			}
			list = append(list, gmDropSummary{
				File:      e.Name(),
				Monster:   df.Monster,
				ItemCount: len(df.Items),
				PoolCount: len(df.Pools),
			})
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].Monster != list[j].Monster {
				return list[i].Monster < list[j].Monster
			}
			return list[i].File < list[j].File
		})
	}
	lootBonus, lootBonusExists := s.loadLootBonusForWeb()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(struct {
		Tables          []gmDropSummary               `json:"tables"`
		Monsters        []string                      `json:"monsters"`
		Items           []string                      `json:"items"`
		LootBonus       gmLootBonus                   `json:"lootBonus"`
		LootBonusExists bool                          `json:"lootBonusExists"`
		AllLootSkills   []protocol.LootBonusSkillInfo `json:"allLootSkills"`
		MaxLootStat     int                           `json:"maxLootStat"`
	}{list, s.loadKnownMonsterNames(), s.loadKnownItemNames(), lootBonus, lootBonusExists, protocol.LootBonusAllSkills(), protocol.LootBonusMaxStat})
}

func (s *app) handleGetDropFile(w http.ResponseWriter, r *http.Request) {
	file, err := safeConfigFilename(r.PathValue("file"), ".jsonc")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	path := filepath.Join(s.configDir, "monsters", "mon_items", file)
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		http.Error(w, "爆率文件不存在", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "无法读取爆率文件", http.StatusInternalServerError)
		return
	}
	var df gmDropFile
	if err := gmconfig.ParseJSONC(data, &df); err != nil {
		http.Error(w, "爆率文件格式无效", http.StatusInternalServerError)
		return
	}
	if df.Items == nil {
		df.Items = []gmDropItem{}
	}
	if df.Pools == nil {
		df.Pools = []gmDropPool{}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(struct {
		File string `json:"file"`
		gmDropFile
	}{file, df})
}

func (s *app) handleSaveDropFile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		File    string       `json:"file"`
		Monster string       `json:"monster"`
		Items   []gmDropItem `json:"items"`
		Pools   []gmDropPool `json:"pools"`
	}
	if !decodeStrictJSON(w, r, 4<<20, &req) {
		return
	}
	req.Monster = strings.TrimSpace(req.Monster)
	if req.Monster == "" {
		http.Error(w, "怪物名称不能为空", http.StatusBadRequest)
		return
	}
	fileName := strings.TrimSpace(req.File)
	if fileName == "" {
		fileName = req.Monster
	}
	safeFile, err := safeConfigFilename(fileName, ".jsonc")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	for i := range req.Items {
		req.Items[i].Prob = strings.TrimSpace(req.Items[i].Prob)
		req.Items[i].Name = strings.TrimSpace(req.Items[i].Name)
		if req.Items[i].Prob == "" || req.Items[i].Name == "" {
			http.Error(w, fmt.Sprintf("第 %d 条掉落缺少概率或物品名称", i+1), http.StatusBadRequest)
			return
		}
	}
	for i := range req.Pools {
		req.Pools[i].Prob = strings.TrimSpace(req.Pools[i].Prob)
		if req.Pools[i].Prob == "" || len(req.Pools[i].Entries) == 0 {
			http.Error(w, fmt.Sprintf("第 %d 个掉落池缺少概率或候选项", i+1), http.StatusBadRequest)
			return
		}
		for j := range req.Pools[i].Entries {
			req.Pools[i].Entries[j].Name = strings.TrimSpace(req.Pools[i].Entries[j].Name)
			if req.Pools[i].Entries[j].Name == "" {
				http.Error(w, fmt.Sprintf("第 %d 个掉落池第 %d 项缺少物品名称", i+1, j+1), http.StatusBadRequest)
				return
			}
			if req.Pools[i].Entries[j].Weight <= 0 {
				req.Pools[i].Entries[j].Weight = 1
			}
		}
	}

	dropsSaveMu.Lock()
	defer dropsSaveMu.Unlock()

	df := gmDropFile{Monster: req.Monster, Items: req.Items, Pools: req.Pools}
	if df.Items == nil {
		df.Items = []gmDropItem{}
	}
	path := filepath.Join(s.configDir, "monsters", "mon_items", safeFile)
	if err := writeAtomicJSON(path, df); err != nil {
		log.Logf(log.LevelError, "GMServer", "保存爆率文件 %s 失败：%v", path, err)
		http.Error(w, "保存爆率文件失败", http.StatusInternalServerError)
		return
	}
	applied, reloadErr := s.notifyReloadDetailed("/api/reload/drops")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{
		"file":        safeFile,
		"applied":     applied,
		"reloadError": reloadErr,
	})
}

func (s *app) handleDeleteDropFile(w http.ResponseWriter, r *http.Request) {
	file, err := safeConfigFilename(r.PathValue("file"), ".jsonc")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	dropsSaveMu.Lock()
	defer dropsSaveMu.Unlock()

	path := filepath.Join(s.configDir, "monsters", "mon_items", file)
	if err := os.Remove(path); err != nil {
		if os.IsNotExist(err) {
			http.Error(w, "爆率文件不存在", http.StatusNotFound)
			return
		}
		http.Error(w, "删除爆率文件失败", http.StatusInternalServerError)
		return
	}
	applied, reloadErr := s.notifyReloadDetailed("/api/reload/drops")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{
		"applied":     applied,
		"reloadError": reloadErr,
	})
}

func (s *app) handleSaveLootBonus(w http.ResponseWriter, r *http.Request) {
	var cfg gmLootBonus
	if !decodeStrictJSON(w, r, 64<<10, &cfg) {
		return
	}
	if cfg.Chance != nil && *cfg.Chance < 0 {
		http.Error(w, "小极品概率分母不能为负数", http.StatusBadRequest)
		return
	}
	if cfg.SkillWeight < 0 || cfg.StatWeight < 0 {
		http.Error(w, "权重不能为负数", http.StatusBadRequest)
		return
	}
	if cfg.MinStat != nil && (*cfg.MinStat < 0 || *cfg.MinStat > protocol.LootBonusMaxStat) {
		http.Error(w, fmt.Sprintf("属性下限必须在 0–%d 之间", protocol.LootBonusMaxStat), http.StatusBadRequest)
		return
	}
	if cfg.MaxStat != nil && (*cfg.MaxStat < 0 || *cfg.MaxStat > protocol.LootBonusMaxStat) {
		http.Error(w, fmt.Sprintf("属性上限必须在 0–%d 之间", protocol.LootBonusMaxStat), http.StatusBadRequest)
		return
	}
	if cfg.MinStat != nil && cfg.MaxStat != nil && *cfg.MinStat > *cfg.MaxStat {
		http.Error(w, "属性下限不能大于属性上限", http.StatusBadRequest)
		return
	}
	for i := range cfg.Skills {
		if cfg.Skills[i].Weight < 0 {
			http.Error(w, "技能权重不能为负数", http.StatusBadRequest)
			return
		}
		if cfg.Skills[i].ID <= 0 && strings.TrimSpace(cfg.Skills[i].Name) == "" {
			http.Error(w, "技能池中存在无效条目", http.StatusBadRequest)
			return
		}
	}
	dropsSaveMu.Lock()
	defer dropsSaveMu.Unlock()

	path := filepath.Join(s.configDir, "gameplay", "loot_bonus.jsonc")
	if err := writeAtomicJSON(path, cfg); err != nil {
		log.Logf(log.LevelError, "GMServer", "保存小极品配置失败：%v", err)
		http.Error(w, "保存小极品配置失败", http.StatusInternalServerError)
		return
	}
	applied, reloadErr := s.notifyReloadDetailed("/api/reload/drops")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{
		"applied":     applied,
		"reloadError": reloadErr,
	})
}

// --- 怪物表 ---

type gmMonsterDef struct {
	Name           string `json:"name"`
	Race           int    `json:"race"`
	RaceImg        int    `json:"raceImg"`
	Appr           int    `json:"appr"`
	Lvl            int    `json:"lvl"`
	Undead         int    `json:"undead"`
	Exp            int    `json:"exp"`
	HP             int    `json:"hp"`
	AC             int    `json:"ac"`
	MAC            int    `json:"mac"`
	DC             int    `json:"dc"`
	DCMax          int    `json:"dcMax"`
	MC             int    `json:"mc"`
	SC             int    `json:"sc"`
	Speed          int    `json:"speed"`
	Hit            int    `json:"hit"`
	ViewRange      int    `json:"viewRange"`
	CoolEye        int    `json:"coolEye"`
	WalkSpeed      int    `json:"walkSpeed"`
	AttackSpd      int    `json:"attackSpd"`
	WalkStep       int    `json:"walkStep"`
	WalkWait       int    `json:"walkWait"`
	Slave          string `json:"slave"`
	MagID          int    `json:"magId"`
	AI             string `json:"ai,omitempty"`
	Script         string `json:"script,omitempty"`
	DropMultiplier int    `json:"dropMultiplier,omitempty"`
	AnnounceSpawn  string `json:"announceSpawn,omitempty"`
	AnnounceKill   string `json:"announceKill,omitempty"`
}

var gmAIOptions = []struct {
	Value string `json:"value"`
	Label string `json:"label"`
}{
	{"", "默认（按 Race 决定）"},
	{"melee", "melee · 近战追击"},
	{"ranged", "ranged · 远程攻击"},
	{"flee", "flee · 逃跑"},
	{"area", "area · 范围 AoE"},
	{"summoner", "summoner · 召唤教主"},
	{"burrow", "burrow · 潜地伏击"},
	{"explode", "explode · 自爆"},
	{"teleport", "teleport · 瞬移"},
	{"magic", "magic · 魔法攻击"},
	{"clone", "clone · 分身"},
	{"poison", "poison · 毒气近战"},
	{"guard", "guard · 守卫炮台"},
	{"passive", "passive · 被动反击"},
	{"dualaxe", "dualaxe · 飞斧连射"},
	{"split", "split · 死亡分裂"},
	{"stone", "stone · 石化伏击"},
	{"leech", "leech · 闪电吸血"},
	{"critical", "critical · 远程双暴击"},
	{"fireball", "fireball · 远程火球"},
	{"spit", "spit · 锥形喷吐"},
	{"hive", "hive · 固定巢穴召唤"},
	{"centiking", "centiking · 蜈蚣王潜地毒"},
	{"cowking", "cowking · 牛魔王狂暴"},
	{"pulse", "pulse · 固定脉冲"},
	{"lightning", "lightning · 线性闪电"},
	{"fireaura", "fireaura · 火焰光环"},
	{"transform", "transform · 双形态变形"},
	{"boneking", "boneking · 骷髅王召唤"},
	{"greenpoison", "greenpoison · 触碰绿毒"},
	{"redpoison", "redpoison · 触碰红毒"},
	{"khazard", "khazard · 拖拽+绿毒"},
	{"frosttiger", "frosttiger · 隐身伏击"},
	{"trainer", "trainer · 练功师沙袋"},
}

func (s *app) handleGetMonsters(w http.ResponseWriter, r *http.Request) {
	path := filepath.Join(s.configDir, "monsters", "monster_db.jsonc")
	data, err := os.ReadFile(path)
	if err != nil {
		http.Error(w, "无法读取怪物表 monster_db.jsonc", http.StatusInternalServerError)
		return
	}
	var raw struct {
		Monsters []gmMonsterDef `json:"monsters"`
	}
	if err := gmconfig.ParseJSONC(bytes.Clone(data), &raw); err != nil {
		http.Error(w, "怪物表格式无效", http.StatusInternalServerError)
		return
	}
	if raw.Monsters == nil {
		raw.Monsters = []gmMonsterDef{}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(struct {
		Version   string         `json:"version"`
		Monsters  []gmMonsterDef `json:"monsters"`
		AIOptions any            `json:"aiOptions"`
	}{fmt.Sprintf("%x", sha256.Sum256(data)), raw.Monsters, gmAIOptions})
}

func (s *app) handleSaveMonsters(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version  string         `json:"version"`
		Monsters []gmMonsterDef `json:"monsters"`
	}
	if !decodeStrictJSON(w, r, 8<<20, &req) {
		return
	}
	if len(req.Monsters) == 0 {
		http.Error(w, "怪物列表不能为空", http.StatusBadRequest)
		return
	}
	seen := make(map[string]bool, len(req.Monsters))
	for i := range req.Monsters {
		req.Monsters[i].Name = strings.TrimSpace(req.Monsters[i].Name)
		if req.Monsters[i].Name == "" {
			http.Error(w, fmt.Sprintf("第 %d 条怪物名称不能为空", i+1), http.StatusBadRequest)
			return
		}
		if seen[req.Monsters[i].Name] {
			http.Error(w, fmt.Sprintf("怪物名称重复：%s", req.Monsters[i].Name), http.StatusBadRequest)
			return
		}
		seen[req.Monsters[i].Name] = true
		if req.Monsters[i].HP < 0 || req.Monsters[i].DropMultiplier < 0 {
			http.Error(w, fmt.Sprintf("怪物 %s 数值不能为负", req.Monsters[i].Name), http.StatusBadRequest)
			return
		}
	}

	monstersSaveMu.Lock()
	defer monstersSaveMu.Unlock()

	path := filepath.Join(s.configDir, "monsters", "monster_db.jsonc")
	if req.Version != "" {
		if existing, err := os.ReadFile(path); err == nil {
			if fmt.Sprintf("%x", sha256.Sum256(existing)) != req.Version {
				http.Error(w, "怪物表已被其他操作更新，请刷新后重试", http.StatusConflict)
				return
			}
		}
	}
	payload := struct {
		Monsters []gmMonsterDef `json:"monsters"`
	}{Monsters: req.Monsters}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		http.Error(w, "序列化怪物表失败", http.StatusInternalServerError)
		return
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		http.Error(w, "无法创建怪物配置目录", http.StatusInternalServerError)
		return
	}
	if err := gmconfig.ReplaceFile(path, data); err != nil {
		log.Logf(log.LevelError, "GMServer", "保存怪物表失败：%v", err)
		http.Error(w, "保存怪物表失败", http.StatusInternalServerError)
		return
	}
	applied, reloadErr := s.notifyReloadDetailed("/api/reload/monsters")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{
		"version":     fmt.Sprintf("%x", sha256.Sum256(data)),
		"applied":     applied,
		"reloadError": reloadErr,
	})
}

// --- 传送员配置 ---

type gmTeleportConfig struct {
	StandardFee       *int              `json:"standardFee,omitempty"`
	DeepDungeonFee    *int              `json:"deepDungeonFee,omitempty"`
	Towns             []gmTeleportTown  `json:"towns,omitempty"`
	DeepDungeonTitles map[string]string `json:"deepDungeonTitles,omitempty"`
	NoDirectMaps      []string          `json:"noDirectMaps,omitempty"`
	Regions           []gmTeleportReg   `json:"regions,omitempty"`
}

type gmTeleportTown struct {
	Name  string `json:"name"`
	MapID string `json:"map"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
}

type gmTeleportReg struct {
	Key      string `json:"key"`
	Title    string `json:"title"`
	MinPower int    `json:"minPower"`
	Fee      int    `json:"fee"`
}

func (s *app) handleGetTeleports(w http.ResponseWriter, r *http.Request) {
	path := filepath.Join(s.configDir, "gameplay", "teleports.jsonc")
	data, err := os.ReadFile(path)
	exists := err == nil
	var cfg gmTeleportConfig
	if exists {
		if parseErr := gmconfig.ParseJSONC(data, &cfg); parseErr != nil {
			http.Error(w, "传送配置文件格式无效", http.StatusInternalServerError)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(struct {
		Exists   bool              `json:"exists"`
		Config   gmTeleportConfig  `json:"config"`
		MapNames map[string]string `json:"mapNames"`
		Defaults map[string]any    `json:"defaults"`
	}{
		Exists:   exists,
		Config:   cfg,
		MapNames: s.loadMapNames(),
		Defaults: map[string]any{
			"standardFee":    2000,
			"deepDungeonFee": 200000,
		},
	})
}

func (s *app) handleSaveTeleports(w http.ResponseWriter, r *http.Request) {
	var cfg gmTeleportConfig
	if !decodeStrictJSON(w, r, 1<<20, &cfg) {
		return
	}
	if cfg.StandardFee != nil && *cfg.StandardFee < 0 {
		http.Error(w, "标准传送费不能为负数", http.StatusBadRequest)
		return
	}
	if cfg.DeepDungeonFee != nil && *cfg.DeepDungeonFee < 0 {
		http.Error(w, "BOSS 顶层传送费不能为负数", http.StatusBadRequest)
		return
	}
	for i := range cfg.Towns {
		cfg.Towns[i].Name = strings.TrimSpace(cfg.Towns[i].Name)
		cfg.Towns[i].MapID = strings.TrimSpace(cfg.Towns[i].MapID)
		if cfg.Towns[i].Name == "" || cfg.Towns[i].MapID == "" {
			http.Error(w, fmt.Sprintf("第 %d 个城镇传送点缺少名称或地图编号", i+1), http.StatusBadRequest)
			return
		}
	}
	for i := range cfg.Regions {
		cfg.Regions[i].Key = strings.TrimSpace(cfg.Regions[i].Key)
		cfg.Regions[i].Title = strings.TrimSpace(cfg.Regions[i].Title)
		if cfg.Regions[i].Key == "" || cfg.Regions[i].Title == "" {
			http.Error(w, fmt.Sprintf("第 %d 个区域分组缺少键名或标题", i+1), http.StatusBadRequest)
			return
		}
	}

	teleportsSaveMu.Lock()
	defer teleportsSaveMu.Unlock()

	path := filepath.Join(s.configDir, "gameplay", "teleports.jsonc")
	if err := writeAtomicJSON(path, cfg); err != nil {
		log.Logf(log.LevelError, "GMServer", "保存传送配置失败：%v", err)
		http.Error(w, "保存传送配置失败", http.StatusInternalServerError)
		return
	}
	applied, reloadErr := s.notifyReloadDetailed("/api/reload/teleports")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{
		"applied":     applied,
		"reloadError": reloadErr,
	})
}

func (s *app) handleResetTeleports(w http.ResponseWriter, r *http.Request) {
	teleportsSaveMu.Lock()
	defer teleportsSaveMu.Unlock()

	path := filepath.Join(s.configDir, "gameplay", "teleports.jsonc")
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		http.Error(w, "重置传送配置失败", http.StatusInternalServerError)
		return
	}
	applied, reloadErr := s.notifyReloadDetailed("/api/reload/teleports")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{
		"applied":     applied,
		"reloadError": reloadErr,
	})
}

// --- Lua 后置脚本 ---

type gmScriptSummary struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

func (s *app) handleListScripts(w http.ResponseWriter, r *http.Request) {
	dir := filepath.Join(s.configDir, "scripts")
	entries, err := os.ReadDir(dir)
	list := make([]gmScriptSummary, 0)
	if err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".lua") {
				continue
			}
			info, infoErr := e.Info()
			var size int64
			if infoErr == nil {
				size = info.Size()
			}
			list = append(list, gmScriptSummary{Name: e.Name(), Size: size})
		}
		sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{"scripts": list})
}

func (s *app) handleGetScript(w http.ResponseWriter, r *http.Request) {
	name, err := safeConfigFilename(r.PathValue("name"), ".lua")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	path := filepath.Join(s.configDir, "scripts", name)
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		http.Error(w, "脚本文件不存在", http.StatusNotFound)
		return
	}
	if err != nil {
		http.Error(w, "无法读取脚本文件", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{
		"name":    name,
		"content": string(data),
	})
}

func (s *app) handleSaveScript(w http.ResponseWriter, r *http.Request) {
	name, err := safeConfigFilename(r.PathValue("name"), ".lua")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var req struct {
		Content string `json:"content"`
	}
	if !decodeStrictJSON(w, r, 1<<20, &req) {
		return
	}

	scriptsSaveMu.Lock()
	defer scriptsSaveMu.Unlock()

	path := filepath.Join(s.configDir, "scripts", name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		http.Error(w, "无法创建脚本目录", http.StatusInternalServerError)
		return
	}
	if err := gmconfig.ReplaceFile(path, []byte(req.Content)); err != nil {
		log.Logf(log.LevelError, "GMServer", "保存脚本 %s 失败：%v", path, err)
		http.Error(w, "保存脚本失败", http.StatusInternalServerError)
		return
	}
	applied, reloadErr := s.notifyReloadDetailed("/api/reload/scripts")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{
		"name":        name,
		"saved":       true,
		"applied":     applied,
		"reloadError": reloadErr,
	})
}

func (s *app) handleDeleteScript(w http.ResponseWriter, r *http.Request) {
	name, err := safeConfigFilename(r.PathValue("name"), ".lua")
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	scriptsSaveMu.Lock()
	defer scriptsSaveMu.Unlock()

	path := filepath.Join(s.configDir, "scripts", name)
	if err := os.Remove(path); err != nil {
		if os.IsNotExist(err) {
			http.Error(w, "脚本文件不存在", http.StatusNotFound)
			return
		}
		http.Error(w, "删除脚本失败", http.StatusInternalServerError)
		return
	}
	applied, reloadErr := s.notifyReloadDetailed("/api/reload/scripts")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{
		"applied":     applied,
		"reloadError": reloadErr,
	})
}
