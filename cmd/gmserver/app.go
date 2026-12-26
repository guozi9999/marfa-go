// 本文件提供基于 Gin 的 GM 服务路由、SPA 页面托管与游戏服控制接口代理。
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

	"github.com/gin-gonic/gin"
	"github.com/guozi9999/marfago/internal/gmconfig"
	"github.com/guozi9999/marfago/internal/storage"
)

//go:embed login.html
var loginHTML string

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
	if gin.Mode() == gin.DebugMode {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Recovery(), sameOrigin())
	// 保留编码后的路径分隔符，确保安全校验能准确拦截 ..%2F 等穿越请求。
	r.UseRawPath = true
	r.UnescapePathValues = true
	r.RedirectTrailingSlash = false
	r.RedirectFixedPath = false

	// 登录与退出
	r.GET("/login", s.handleLoginPage)
	r.POST("/login", s.handleLogin)
	r.POST("/logout", s.handleLogout)

	// 静态资源（Vite 哈希构建产物）
	r.GET("/assets/*filepath", s.handleStaticAsset)
	r.GET("/favicon.svg", s.handleStaticFile("favicon.svg"))

	// 受会话保护的管理后台路由
	authed := r.Group("/")
	authed.Use(s.authMiddleware())

	// SPA 页面路由（全部托管统一管理后台前端）
	for _, p := range []string{
		"/", "/gameplay", "/spawns", "/drops", "/items", "/magics",
		"/monsters", "/npcs", "/maps", "/teleports", "/server", "/scripts",
	} {
		authed.GET(p, s.handleSPAPage)
	}

	// API 路由组
	api := authed.Group("/api")
	{
		api.GET("/auth/me", s.handleAuthMe)

		api.GET("/gm/players", s.handleGMPlayers)
		api.GET("/gm/ops", gin.WrapF(s.handleGMOps))
		api.POST("/gm/actions", s.handleGMActions)

		api.GET("/gameplay", s.handleGetGameplay)
		api.GET("/gameplay/defaults", s.handleGameplayDefaults)
		api.POST("/gameplay", s.handleSaveGameplay)

		api.GET("/spawns", s.handleGetSpawns)
		api.POST("/spawns", s.handleSaveSpawns)

		api.GET("/drops", gin.WrapF(s.handleListDrops))
		api.GET("/drops/:file", s.handleGetDropFile)
		api.POST("/drops", gin.WrapF(s.handleSaveDropFile))
		api.DELETE("/drops/:file", s.handleDeleteDropFile)
		api.POST("/loot-bonus", gin.WrapF(s.handleSaveLootBonus))

		api.GET("/items", gin.WrapF(s.handleGetItems))
		api.POST("/items", gin.WrapF(s.handleSaveItems))
		api.GET("/magics", gin.WrapF(s.handleGetMagics))
		api.POST("/magics", gin.WrapF(s.handleSaveMagics))

		api.GET("/monsters", gin.WrapF(s.handleGetMonsters))
		api.POST("/monsters", gin.WrapF(s.handleSaveMonsters))

		api.GET("/npcs", gin.WrapF(s.handleGetNpcs))
		api.POST("/npcs", gin.WrapF(s.handleSaveNpcs))
		api.GET("/npcs/script", gin.WrapF(s.handleGetNpcScript))
		api.POST("/npcs/script", gin.WrapF(s.handleSaveNpcScript))

		api.GET("/maps", gin.WrapF(s.handleGetMaps))
		api.POST("/maps", gin.WrapF(s.handleSaveMaps))

		api.GET("/server-config", gin.WrapF(s.handleGetServerConfig))
		api.POST("/server-config", gin.WrapF(s.handleSaveServerConfig))

		api.GET("/teleports", gin.WrapF(s.handleGetTeleports))
		api.POST("/teleports", gin.WrapF(s.handleSaveTeleports))
		api.DELETE("/teleports", gin.WrapF(s.handleResetTeleports))

		api.GET("/scripts", gin.WrapF(s.handleListScripts))
		api.GET("/scripts/:name", s.handleGetScript)
		api.POST("/scripts/:name", s.handleSaveScript)
		api.DELETE("/scripts/:name", s.handleDeleteScript)

		api.POST("/reload/:target", s.handleReloadConfig)
	}

	return r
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

func (s *app) handleGMPlayers(c *gin.Context) {
	resp, err := s.controlRequest(http.MethodGet, "/api/gm/players", nil, "")
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"connected": false})
		return
	}
	defer resp.Body.Close()
	copyControlResponse(c.Writer, resp)
}

func (s *app) handleGMActions(c *gin.Context) {
	contentType, _, _ := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if contentType != "application/json" {
		c.String(http.StatusUnsupportedMediaType, "请求必须使用 JSON")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
	if err != nil {
		c.String(http.StatusBadRequest, "操作参数无效")
		return
	}
	// 校验 JSON 合法性但原样转发，保留数字精度和未知字段检测由游戏服处理。
	if !json.Valid(body) {
		c.String(http.StatusBadRequest, "操作参数无效")
		return
	}
	resp, err := s.controlRequest(http.MethodPost, "/api/gm/actions", body, "application/json")
	if err != nil {
		c.String(http.StatusServiceUnavailable, "未连接游戏服务端，GM 操作未执行")
		return
	}
	defer resp.Body.Close()
	copyControlResponse(c.Writer, resp)
}
