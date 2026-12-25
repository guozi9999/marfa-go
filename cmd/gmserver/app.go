// 本文件提供 GM 服务路由、页面与游戏服控制接口代理。
package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"html/template"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/guozi9999/marfago/internal/gmconfig"
	"github.com/guozi9999/marfago/internal/storage"
)

//go:embed login.html
var loginHTML string

//go:embed admin_panel.html
var adminPanelHTML []byte

//go:embed gameplay_editor.html
var gameplayEditorHTML []byte

//go:embed spawn_editor.html
var spawnEditorHTML []byte

//go:embed drops_editor.html
var dropsEditorHTML []byte

//go:embed monsters_editor.html
var monstersEditorHTML []byte

//go:embed teleports_editor.html
var teleportsEditorHTML []byte

//go:embed scripts_editor.html
var scriptsEditorHTML []byte

//go:embed npcs_editor.html
var npcsEditorHTML []byte

//go:embed items_editor.html
var itemsEditorHTML []byte

//go:embed magics_editor.html
var magicsEditorHTML []byte

//go:embed maps_editor.html
var mapsEditorHTML []byte

//go:embed server_editor.html
var serverEditorHTML []byte

var loginTemplate = template.Must(template.New("login").Parse(loginHTML))

type app struct {
	configDir   string
	db          *storage.Database
	controlBase string
	token       string
	monGenRate  int
	sessions    *sessionStore
	client      *http.Client
}

func newApp(configDir string, cfg *gmConfig, db *storage.Database, controlBase, token string) *app {
	return &app{
		configDir:   configDir,
		db:          db,
		controlBase: strings.TrimRight(controlBase, "/"),
		token:       token,
		monGenRate:  cfg.monGenRate(),
		sessions:    newSessionStore(),
		client:      &http.Client{Timeout: 6 * time.Second},
	}
}

func (s *app) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /login", s.handleLoginPage)
	mux.HandleFunc("POST /login", s.handleLogin)
	mux.HandleFunc("POST /logout", s.handleLogout)
	mux.HandleFunc("GET /{$}", s.handlePage(adminPanelHTML))
	mux.HandleFunc("GET /gameplay", s.handlePage(gameplayEditorHTML))
	mux.HandleFunc("GET /spawns", s.handlePage(spawnEditorHTML))
	mux.HandleFunc("GET /drops", s.handlePage(dropsEditorHTML))
	mux.HandleFunc("GET /items", s.handlePage(itemsEditorHTML))
	mux.HandleFunc("GET /magics", s.handlePage(magicsEditorHTML))
	mux.HandleFunc("GET /monsters", s.handlePage(monstersEditorHTML))
	mux.HandleFunc("GET /npcs", s.handlePage(npcsEditorHTML))
	mux.HandleFunc("GET /maps", s.handlePage(mapsEditorHTML))
	mux.HandleFunc("GET /teleports", s.handlePage(teleportsEditorHTML))
	mux.HandleFunc("GET /server", s.handlePage(serverEditorHTML))
	mux.HandleFunc("GET /scripts", s.handlePage(scriptsEditorHTML))
	mux.HandleFunc("GET /api/gm/players", s.handleGMPlayers)
	mux.HandleFunc("GET /api/gm/ops", s.handleGMOps)
	mux.HandleFunc("POST /api/gm/actions", s.handleGMActions)
	mux.HandleFunc("GET /api/gameplay", s.handleGetGameplay)
	mux.HandleFunc("GET /api/gameplay/defaults", s.handleGameplayDefaults)
	mux.HandleFunc("POST /api/gameplay", s.handleSaveGameplay)
	mux.HandleFunc("GET /api/spawns", s.handleGetSpawns)
	mux.HandleFunc("POST /api/spawns", s.handleSaveSpawns)
	mux.HandleFunc("GET /api/drops", s.handleListDrops)
	mux.HandleFunc("GET /api/drops/{file}", s.handleGetDropFile)
	mux.HandleFunc("POST /api/drops", s.handleSaveDropFile)
	mux.HandleFunc("DELETE /api/drops/{file}", s.handleDeleteDropFile)
	mux.HandleFunc("POST /api/loot-bonus", s.handleSaveLootBonus)
	mux.HandleFunc("GET /api/items", s.handleGetItems)
	mux.HandleFunc("POST /api/items", s.handleSaveItems)
	mux.HandleFunc("GET /api/magics", s.handleGetMagics)
	mux.HandleFunc("POST /api/magics", s.handleSaveMagics)
	mux.HandleFunc("GET /api/monsters", s.handleGetMonsters)
	mux.HandleFunc("POST /api/monsters", s.handleSaveMonsters)
	mux.HandleFunc("GET /api/npcs", s.handleGetNpcs)
	mux.HandleFunc("POST /api/npcs", s.handleSaveNpcs)
	mux.HandleFunc("GET /api/npcs/script", s.handleGetNpcScript)
	mux.HandleFunc("POST /api/npcs/script", s.handleSaveNpcScript)
	mux.HandleFunc("GET /api/maps", s.handleGetMaps)
	mux.HandleFunc("POST /api/maps", s.handleSaveMaps)
	mux.HandleFunc("GET /api/server-config", s.handleGetServerConfig)
	mux.HandleFunc("POST /api/server-config", s.handleSaveServerConfig)
	mux.HandleFunc("GET /api/teleports", s.handleGetTeleports)
	mux.HandleFunc("POST /api/teleports", s.handleSaveTeleports)
	mux.HandleFunc("DELETE /api/teleports", s.handleResetTeleports)
	mux.HandleFunc("GET /api/scripts", s.handleListScripts)
	mux.HandleFunc("GET /api/scripts/{name}", s.handleGetScript)
	mux.HandleFunc("POST /api/scripts/{name}", s.handleSaveScript)
	mux.HandleFunc("DELETE /api/scripts/{name}", s.handleDeleteScript)
	mux.HandleFunc("POST /api/reload/{target}", s.handleReloadConfig)
	return sameOrigin(s.authMiddleware(mux))
}

func (s *app) handlePage(page []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(page)
	}
}

// controlRequest 携带本机控制令牌调用游戏服控制接口。
func (s *app) controlRequest(method, path string, body []byte, contentType string) (*http.Response, error) {
	req, err := http.NewRequest(method, s.controlBase+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set(gmconfig.AdminTokenHeader, s.token)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	return s.client.Do(req)
}

// notifyReload 请求游戏服热重载配置，未连接时返回 false。
func (s *app) notifyReload(path string) bool {
	resp, err := s.controlRequest(http.MethodPost, path, nil, "")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	return resp.StatusCode == http.StatusOK
}

func copyControlResponse(w http.ResponseWriter, resp *http.Response) {
	if contentType := resp.Header.Get("Content-Type"); contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	w.WriteHeader(resp.StatusCode)
	io.Copy(w, resp.Body)
}

func (s *app) handleGMPlayers(w http.ResponseWriter, r *http.Request) {
	resp, err := s.controlRequest(http.MethodGet, "/api/gm/players", nil, "")
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]bool{"connected": false})
		return
	}
	defer resp.Body.Close()
	copyControlResponse(w, resp)
}

func (s *app) handleGMActions(w http.ResponseWriter, r *http.Request) {
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if contentType != "application/json" {
		http.Error(w, "请求必须使用 JSON", http.StatusUnsupportedMediaType)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4096))
	if err != nil {
		http.Error(w, "操作参数无效", http.StatusBadRequest)
		return
	}
	resp, err := s.controlRequest(http.MethodPost, "/api/gm/actions", body, "application/json")
	if err != nil {
		http.Error(w, "未连接游戏服务端，GM 操作未执行", http.StatusServiceUnavailable)
		return
	}
	defer resp.Body.Close()
	copyControlResponse(w, resp)
}
