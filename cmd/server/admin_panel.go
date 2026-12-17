// 本文件提供本机 GM 管理面板，在线操作由游戏主循环执行。
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/pyq0109/mirgo/internal/log"
	"github.com/pyq0109/mirgo/internal/netserver"
)

//go:embed admin_panel.html
var adminPanelHTML []byte

type adminJob struct {
	ctx        context.Context
	action     adminAction
	saveConfig func(*UserEngine, *netserver.TCPServer) error
	result     chan adminResult
}

type adminAction struct {
	Action   string `json:"action"`
	Player   int32  `json:"player"`
	Item     string `json:"item"`
	Amount   int    `json:"amount"`
	Map      string `json:"map"`
	X        *int   `json:"x"`
	Y        *int   `json:"y"`
	Name     string `json:"name"`
	Level    uint16 `json:"level"`
	Range    int    `json:"range"`
	ActivePK bool   `json:"activePK"`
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
	Bots    []adminBot    `json:"bots"`
}

// adminBot 是主循环生成的假玩家配置和状态快照。
type adminBot struct {
	Name     string           `json:"name"`
	Level    uint16           `json:"level"`
	ActivePK bool             `json:"activePK"`
	Status   string           `json:"status"`
	Zones    []fakePlayerZone `json:"zones"`
}

// startAdminPanel 在回环地址启动管理服务，并在端口不可用时返回错误。
func startAdminPanel(configDir string, rate int, actions chan<- adminJob) (net.Listener, error) {
	listener, err := net.Listen("tcp", spawnEditorAddr)
	if err != nil {
		return nil, err
	}
	server := &http.Server{
		Handler: newAdminPanel(configDir, rate, actions), ReadHeaderTimeout: 5 * time.Second,
	}
	go func() { server.Serve(listener) }()
	log.Logf(log.LevelInfo, "AdminPanel", "游戏管理面板：http://%s", spawnEditorAddr)
	return listener, nil
}

// newAdminPanel 注册首页与 GM 接口，并保留原刷怪配置入口。
func newAdminPanel(configDir string, rate int, jobs chan<- adminJob) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(adminPanelHTML)
	})
	mux.HandleFunc("GET /api/gm/players", func(w http.ResponseWriter, r *http.Request) {
		if jobs == nil {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]bool{"connected": false})
			return
		}
		runAdminRequest(w, r, jobs, adminAction{})
	})
	mux.HandleFunc("POST /api/gm/actions", func(w http.ResponseWriter, r *http.Request) {
		if jobs == nil {
			http.Error(w, "当前为独立配置模式，请在游戏服务端开启管理面板", http.StatusServiceUnavailable)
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
	registerGameplayEditor(mux, configDir, jobs)
	mux.Handle("/", newSpawnEditor(configDir, rate, jobs))
	return localAdminOnly(mux)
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

// run 在主循环中执行一次查询或授权的本机管理操作。
func (job adminJob) run(engine *UserEngine, server *netserver.TCPServer) {
	if job.ctx.Err() != nil {
		job.result <- adminResult{Message: "游戏服务端繁忙，操作未执行"}
		return
	}
	if job.saveConfig != nil {
		var result adminResult
		if err := job.saveConfig(engine, server); err != nil {
			result.Message = err.Error()
		}
		job.result <- result
		return
	}
	if job.action.Action != "" {
		if err := job.action.apply(engine, server); err != nil {
			job.result <- adminResult{Message: err.Error()}
			return
		}
		log.Logf(log.LevelInfo, "AdminPanel", "GM 操作 %s，角色 ID=%d，假玩家=%q，物品=%q，数量=%d，地图=%q",
			job.action.Action, job.action.Player, job.action.Name, job.action.Item, job.action.Amount, job.action.Map)
	}
	players := make([]adminPlayer, 0)
	for _, p := range engine.allPlayers() {
		if !p.Ghost {
			players = append(players, adminPlayer{p.ID, p.Name, p.WAbil.Level, p.MapName, p.CurrX, p.CurrY, p.Gold, p.Death})
		}
	}
	sort.Slice(players, func(i, j int) bool { return players[i].ID < players[j].ID })
	bots := make([]adminBot, 0, len(engine.fakePlayers))
	for _, bot := range engine.fakePlayers {
		p := bot.character
		status := "活动中"
		switch {
		case p.Ghost:
			status = "已下线"
		case p.Death:
			status = "死亡"
		case bot.paused:
			status = "已暂停"
		}
		bots = append(bots, adminBot{p.Name, p.WAbil.Level, bot.activePK, status, slices.Clone(bot.zones)})
	}
	sort.Slice(bots, func(i, j int) bool { return bots[i].Name < bots[j].Name })
	job.result <- adminResult{Players: players, Bots: bots}
}

// saveAdminConfig 保存配置并等待在线主循环应用后才向页面确认。
func saveAdminConfig(w http.ResponseWriter, r *http.Request, jobs chan<- adminJob, path string, data []byte, apply func(*UserEngine, *netserver.TCPServer)) bool {
	save := func(engine *UserEngine, server *netserver.TCPServer) error {
		if err := replaceConfigFile(path, data); err != nil {
			return err
		}
		if engine != nil {
			apply(engine, server)
		}
		return nil
	}
	var message string
	if jobs == nil {
		if err := save(nil, nil); err != nil {
			message = err.Error()
		}
	} else {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		job := adminJob{ctx: ctx, saveConfig: save, result: make(chan adminResult, 1)}
		select {
		case jobs <- job:
			message = (<-job.result).Message
		case <-ctx.Done():
			http.Error(w, "游戏服务端繁忙，配置未保存", http.StatusServiceUnavailable)
			return false
		}
	}
	if message != "" {
		log.Logf(log.LevelError, "AdminPanel", "保存 %s 失败：%s", path, message)
		http.Error(w, "配置未保存，请检查服务端日志", http.StatusInternalServerError)
		return false
	}
	if jobs != nil {
		w.Header().Set("X-Config-Applied", "true")
	}
	return true
}

// apply 执行面板支持的角色操作，并同步客户端状态。
func (a adminAction) apply(engine *UserEngine, server *netserver.TCPServer) error {
	switch a.Action {
	case "bot-add", "bot-zone", "bot-pk":
		return a.applyBot(engine, server)
	}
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

// applyBot 创建假玩家或更新配置，并保存到假玩家存档。
func (a adminAction) applyBot(engine *UserEngine, server *netserver.TCPServer) error {
	name := strings.TrimSpace(a.Name)
	if a.Action == "bot-pk" {
		bot := engine.fakePlayers[strings.ToLower(name)]
		if bot == nil {
			return fmt.Errorf("找不到假玩家：%s", name)
		}
		bot.activePK = a.ActivePK
	} else {
		if a.X == nil || a.Y == nil {
			return fmt.Errorf("请填写练级中心的 X 和 Y 坐标")
		}
		zone := fakePlayerZone{Level: a.Level, Map: strings.TrimSpace(a.Map), X: *a.X, Y: *a.Y, Range: a.Range}
		if a.Action == "bot-add" {
			zone.Level = 1
			if err := engine.addFakePlayer(server, name, zone, a.ActivePK); err != nil {
				return err
			}
		} else if err := engine.setFakePlayerZone(name, zone); err != nil {
			return err
		}
	}
	if err := engine.saveFakePlayers(); err != nil {
		log.Logf(log.LevelError, "AdminPanel", "保存假玩家配置失败：%v", err)
		return fmt.Errorf("配置已在游戏内生效，写入存档失败，游戏服将定期重试")
	}
	return nil
}
