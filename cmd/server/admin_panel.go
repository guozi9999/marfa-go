// 本文件提供仅本机可访问的 GM 控制接口，在线操作由游戏主循环执行。
package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/guozi9999/marfago/internal/gmconfig"
	"github.com/guozi9999/marfago/internal/log"
	"github.com/guozi9999/marfago/internal/netserver"
)

const adminControlAddr = "127.0.0.1:7072"

type adminJob struct {
	ctx    context.Context
	action adminAction
	task   func(*UserEngine, *netserver.TCPServer) error
	result chan adminResult
}

type adminAction struct {
	Action string `json:"action"`
	Player int32  `json:"player"`
	Item   string `json:"item"`
	Amount int    `json:"amount"`
	Map    string `json:"map"`
	X      *int   `json:"x"`
	Y      *int   `json:"y"`
}

type adminPlayer struct {
	ID    int32  `json:"id"`
	Name  string `json:"name"`
	Level uint16 `json:"level"`
	Map   string `json:"map"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	Gold  int    `json:"gold"`
	Dead  bool   `json:"dead"`
}

type adminResult struct {
	Message string        `json:"message,omitempty"`
	Players []adminPlayer `json:"players"`
}

// startAdminControl 在回环地址启动 GM 控制接口，并在端口不可用时返回错误。
func startAdminControl(configDir, token string, actions chan<- adminJob) (net.Listener, error) {
	listener, err := net.Listen("tcp", adminControlAddr)
	if err != nil {
		return nil, err
	}
	server := &http.Server{
		Handler: newAdminControl(configDir, token, actions), ReadHeaderTimeout: 5 * time.Second,
	}
	go func() { server.Serve(listener) }()
	log.Logf(log.LevelInfo, "AdminControl", "GM 控制接口：http://%s", adminControlAddr)
	return listener, nil
}

// newAdminControl 注册 GM 操作和配置热重载接口，所有请求必须携带本机控制令牌。
func newAdminControl(configDir, token string, jobs chan<- adminJob) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/gm/players", func(w http.ResponseWriter, r *http.Request) {
		if jobs == nil {
			http.Error(w, "游戏服务端不可用", http.StatusServiceUnavailable)
			return
		}
		runAdminRequest(w, r, jobs, adminAction{})
	})
	mux.HandleFunc("POST /api/gm/actions", func(w http.ResponseWriter, r *http.Request) {
		if jobs == nil {
			http.Error(w, "游戏服务端不可用", http.StatusServiceUnavailable)
			return
		}
		contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if contentType != "application/json" {
			http.Error(w, "请求必须使用 JSON", http.StatusUnsupportedMediaType)
			return
		}
		var action adminAction
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&action); err != nil || decoder.Decode(new(any)) != io.EOF || action.Action == "" {
			http.Error(w, "操作参数无效", http.StatusBadRequest)
			return
		}
		runAdminRequest(w, r, jobs, action)
	})
	mux.HandleFunc("POST /api/reload/gameplay", func(w http.ResponseWriter, r *http.Request) {
		runAdminTask(w, r, jobs, func(engine *UserEngine, server *netserver.TCPServer) error {
			return reloadGameplayRates(engine, server, configDir)
		})
	})
	mux.HandleFunc("POST /api/reload/spawns", func(w http.ResponseWriter, r *http.Request) {
		runAdminTask(w, r, jobs, func(engine *UserEngine, _ *netserver.TCPServer) error {
			return reloadSpawnTable(engine, configDir)
		})
	})
	mux.HandleFunc("POST /api/reload/drops", func(w http.ResponseWriter, r *http.Request) {
		runAdminTask(w, r, jobs, func(engine *UserEngine, _ *netserver.TCPServer) error {
			return reloadDropConfigs(engine, configDir)
		})
	})
	mux.HandleFunc("POST /api/reload/monsters", func(w http.ResponseWriter, r *http.Request) {
		runAdminTask(w, r, jobs, func(engine *UserEngine, _ *netserver.TCPServer) error {
			return reloadMonsterDB(engine, configDir)
		})
	})
	mux.HandleFunc("POST /api/reload/items", func(w http.ResponseWriter, r *http.Request) {
		runAdminTask(w, r, jobs, func(engine *UserEngine, _ *netserver.TCPServer) error {
			return reloadItemDB(engine, configDir)
		})
	})
	mux.HandleFunc("POST /api/reload/teleports", func(w http.ResponseWriter, r *http.Request) {
		runAdminTask(w, r, jobs, func(engine *UserEngine, _ *netserver.TCPServer) error {
			return reloadTeleports(engine, configDir)
		})
	})
	mux.HandleFunc("POST /api/reload/scripts", func(w http.ResponseWriter, r *http.Request) {
		runAdminTask(w, r, jobs, func(engine *UserEngine, _ *netserver.TCPServer) error {
			return reloadLuaScripts(engine, configDir)
		})
	})
	mux.HandleFunc("POST /api/reload/all", func(w http.ResponseWriter, r *http.Request) {
		runAdminTask(w, r, jobs, func(engine *UserEngine, server *netserver.TCPServer) error {
			return reloadAllConfigs(engine, server, configDir)
		})
	})
	return requireAdminToken(token, mux)
}

// requireAdminToken 拒绝未携带匹配控制令牌的请求。
func requireAdminToken(token string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get(gmconfig.AdminTokenHeader)
		if token == "" || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			http.Error(w, "控制接口令牌无效", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// reloadGameplayRates 读取磁盘上的玩法配置并在线生效。
func reloadGameplayRates(engine *UserEngine, server *netserver.TCPServer, configDir string) error {
	rates, err := loadGameplayRates(configDir)
	if err != nil {
		return fmt.Errorf("读取玩法配置失败：%w", err)
	}
	old := engine.Config.getGameplayRates()
	engine.applyGameplayRates(rates)
	if old.MoveSpeed != rates.MoveSpeed || old.AttackSpeed != rates.AttackSpeed ||
		old.MagicSpeed != rates.MagicSpeed || old.TaoistSpeed != rates.TaoistSpeed {
		for _, player := range engine.allPlayers() {
			engine.Config.sendPlayerActionSpeed(server, player.Session.ID)
		}
	}
	return nil
}

// reloadSpawnTable 读取磁盘上的刷怪配置并在线生效。
func reloadSpawnTable(engine *UserEngine, configDir string) error {
	data, err := os.ReadFile(filepath.Join(configDir, gmconfig.SpawnFile))
	if err != nil {
		return fmt.Errorf("读取刷新配置失败：%w", err)
	}
	var table spawnTable
	if err := parseJSONC(data, &table); err != nil || table.Spawns == nil {
		return fmt.Errorf("刷新表格式无效")
	}
	engine.applySpawnTable(table)
	return nil
}

// reloadDropConfigs 重载怪物爆率表与小极品配置。
func reloadDropConfigs(engine *UserEngine, configDir string) error {
	dir := engine.dropTablesDir
	if dir == "" {
		dir = filepath.Join(configDir, "monsters", "mon_items")
	}
	tables := LoadDropTables(dir)
	bonus := LoadLootBonusConfig(configDir)
	engine.mu.Lock()
	engine.DropTables = tables
	engine.LootBonus = bonus
	engine.mu.Unlock()
	return nil
}

// reloadMonsterDB 重载怪物定义表（monster_db.jsonc）。
func reloadMonsterDB(engine *UserEngine, configDir string) error {
	path := engine.monsterDBPath
	if path == "" {
		path = filepath.Join(configDir, "monsters", "monster_db.jsonc")
	}
	db, err := LoadMonsterDB(path)
	if err != nil {
		return fmt.Errorf("读取怪物配置失败：%w", err)
	}
	engine.mu.Lock()
	engine.MonsterDB = db
	engine.mu.Unlock()
	return nil
}

// reloadItemDB 重载物品定义表、解包表、禁脱表与小极品技能候选表。
func reloadItemDB(engine *UserEngine, configDir string) error {
	path := engine.itemDBPath
	if path == "" {
		path = filepath.Join(configDir, "items", "std_items.jsonc")
	}
	db, err := LoadItemDB(path)
	if err != nil {
		return fmt.Errorf("读取物品配置失败：%w", err)
	}
	db.LoadUnbindList(filepath.Join(configDir, "items", "unbind_list.jsonc"))
	db.LoadDisableTakeOffList(filepath.Join(configDir, "items", "disable_takeoff_list.jsonc"))
	if engine.MagicDB != nil {
		db.loadLootSkills(engine.MagicDB)
	}
	engine.mu.Lock()
	engine.ItemDB = db
	for _, p := range engine.PlayObjectList {
		if p != nil {
			p.ItemDB = db
		}
	}
	engine.mu.Unlock()
	return nil
}

// reloadTeleports 重载传送员目录配置并刷新在线传送员 NPC 菜单。
func reloadTeleports(engine *UserEngine, configDir string) error {
	if err := LoadTeleportConfig(configDir); err != nil {
		return fmt.Errorf("读取传送配置失败：%w", err)
	}
	if engine.mapMgr != nil {
		script := engine.mapMgr.buildTeleportCatalog(engine.MonGenList, engine.MonsterDB)
		engine.mu.RLock()
		for _, npc := range engine.Npcs {
			if npc != nil && (npc.teleportScript != nil || npc.Name == "传送员") {
				npc.teleportScript = script
			}
		}
		engine.mu.RUnlock()
	}
	return nil
}

// reloadLuaScripts 原子热重载 scripts/*.lua 后置脚本。
func reloadLuaScripts(engine *UserEngine, configDir string) error {
	dir := engine.scriptsDir
	if dir == "" {
		dir = filepath.Join(configDir, "scripts")
	}
	if engine.Lua == nil {
		le, err := NewLuaEngine(dir, engine)
		if err != nil {
			return fmt.Errorf("加载 Lua 脚本失败：%w", err)
		}
		engine.AttachLua(le)
		return nil
	}
	if _, err := engine.Lua.Reload(); err != nil {
		return fmt.Errorf("重载 Lua 脚本失败：%w", err)
	}
	return nil
}

// reloadAllConfigs 依次热重载全部可配置数据与 Lua 脚本。
func reloadAllConfigs(engine *UserEngine, server *netserver.TCPServer, configDir string) error {
	if err := reloadGameplayRates(engine, server, configDir); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(configDir, gmconfig.SpawnFile)); err == nil {
		if err := reloadSpawnTable(engine, configDir); err != nil {
			return err
		}
	}
	if _, err := os.Stat(filepath.Join(configDir, "monsters", "monster_db.jsonc")); err == nil || engine.monsterDBPath != "" {
		if err := reloadMonsterDB(engine, configDir); err != nil {
			return err
		}
	}
	if _, err := os.Stat(filepath.Join(configDir, "items", "std_items.jsonc")); err == nil || engine.itemDBPath != "" {
		if err := reloadItemDB(engine, configDir); err != nil {
			return err
		}
	}
	if err := reloadDropConfigs(engine, configDir); err != nil {
		return err
	}
	if err := reloadTeleports(engine, configDir); err != nil {
		return err
	}
	if err := reloadLuaScripts(engine, configDir); err != nil {
		return err
	}
	return nil
}

// runAdminRequest 把操作交给游戏主循环，避免 HTTP 线程直接修改角色状态。
func runAdminRequest(w http.ResponseWriter, r *http.Request, jobs chan<- adminJob, action adminAction) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	job := adminJob{ctx: ctx, action: action, result: make(chan adminResult, 1)}
	select {
	case jobs <- job:
	case <-ctx.Done():
		http.Error(w, "游戏服务端繁忙，操作未执行", http.StatusServiceUnavailable)
		return
	}
	result := <-job.result
	if result.Message != "" {
		http.Error(w, result.Message, http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		Connected bool `json:"connected"`
		adminResult
	}{true, result})
}

// runAdminTask 把配置热重载任务交给游戏主循环执行。
func runAdminTask(w http.ResponseWriter, r *http.Request, jobs chan<- adminJob, task func(*UserEngine, *netserver.TCPServer) error) {
	if jobs == nil {
		http.Error(w, "游戏服务端不可用", http.StatusServiceUnavailable)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	job := adminJob{ctx: ctx, task: task, result: make(chan adminResult, 1)}
	select {
	case jobs <- job:
	case <-ctx.Done():
		http.Error(w, "游戏服务端繁忙，操作未执行", http.StatusServiceUnavailable)
		return
	}
	result := <-job.result
	if result.Message != "" {
		http.Error(w, result.Message, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]bool{"ok": true})
}

// run 在主循环中执行一次授权的本机管理操作或配置重载。
func (job adminJob) run(engine *UserEngine, server *netserver.TCPServer) {
	if job.ctx.Err() != nil {
		job.result <- adminResult{Message: "游戏服务端繁忙，操作未执行"}
		return
	}
	if job.task != nil {
		if err := job.task(engine, server); err != nil {
			job.result <- adminResult{Message: err.Error()}
		} else {
			job.result <- adminResult{}
		}
		return
	}
	if job.action.Action != "" {
		if err := job.action.apply(engine, server); err != nil {
			job.result <- adminResult{Message: err.Error()}
			return
		}
		log.Logf(log.LevelInfo, "AdminControl", "GM 操作 %s，角色 ID=%d，物品=%q，数量=%d，地图=%q",
			job.action.Action, job.action.Player, job.action.Item, job.action.Amount, job.action.Map)
	}
	players := make([]adminPlayer, 0)
	for _, p := range engine.allPlayers() {
		if !p.Ghost {
			players = append(players, adminPlayer{p.ID, p.Name, p.WAbil.Level, p.MapName, p.CurrX, p.CurrY, p.Gold, p.Death})
		}
	}
	sort.Slice(players, func(i, j int) bool { return players[i].ID < players[j].ID })
	job.result <- adminResult{Players: players}
}

// apply 执行面板支持的角色操作，并同步客户端状态。
func (a adminAction) apply(engine *UserEngine, server *netserver.TCPServer) error {
	p := engine.GetPlayer(a.Player)
	if p == nil || p.Ghost {
		return fmt.Errorf("角色已离线，请刷新列表")
	}
	switch a.Action {
	case "give-item":
		if a.Amount < 1 || a.Amount > 100 {
			return fmt.Errorf("发放数量必须为 1–100")
		}
		def := p.ItemDB.GetByName(strings.TrimSpace(a.Item))
		if def == nil {
			return fmt.Errorf("物品不存在，请检查完整名称")
		}
		if len(p.ItemList)+a.Amount > engine.Config.GetMaxBagSlots() {
			return fmt.Errorf("背包空位不足，未发放物品")
		}
		for range a.Amount {
			p.GiveItem(def.Idx)
		}
		p.SendBagItemsFull(server)
		p.sendWeightChanged(server)
	case "add-gold":
		if a.Amount < 1 || a.Amount > engine.Config.GetMaxGold()-p.Gold {
			return fmt.Errorf("金额必须为正且不能超过角色金币上限")
		}
		p.cmdGold(server, []string{fmt.Sprint(a.Amount)})
	case "move":
		if p.Death {
			return fmt.Errorf("请先复活角色")
		}
		env := engine.mapMgr.FindMap(strings.TrimSpace(a.Map))
		if env == nil {
			return fmt.Errorf("地图不存在，请检查地图编号")
		}
		if a.X == nil || a.Y == nil || !env.CanWalk(*a.X, *a.Y) {
			return fmt.Errorf("该坐标不可通行或已被占用")
		}
		if !p.EnterAnotherMap(server, env, *a.X, *a.Y) {
			return fmt.Errorf("传送失败，坐标超出地图范围")
		}
	case "heal":
		if p.Death {
			revivePlayer(p, server)
		} else {
			p.cmdHeal(server, nil)
		}
	default:
		return fmt.Errorf("未知 GM 操作")
	}
	return nil
}
