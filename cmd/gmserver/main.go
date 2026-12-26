// 独立 GM 服务：提供本机管理页面、数据库权限鉴权与游戏服控制接口代理。
package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/guozi9999/marfago/internal/gmconfig"
	"github.com/guozi9999/marfago/internal/log"
	"github.com/guozi9999/marfago/internal/storage"
)

const (
	defaultListenAddr = "127.0.0.1:7071"
	defaultControlURL = "http://127.0.0.1:7072"
)

// gmConfig 是 GM 服务需要的服务端配置子集。
type gmConfig struct {
	Database struct {
		Path string `json:"path"`
	} `json:"database"`
	Game struct {
		MonGenRate int `json:"monGenRate"`
	} `json:"game"`
}

func loadGMConfig(configDir string) (*gmConfig, error) {
	data, err := os.ReadFile(filepath.Join(configDir, "server.jsonc"))
	if err != nil {
		return nil, fmt.Errorf("read server.jsonc: %w", err)
	}
	cfg := &gmConfig{}
	cfg.Database.Path = "serverdata/mir2.db"
	cfg.Game.MonGenRate = 10
	if err := gmconfig.ParseJSONC(data, cfg); err != nil {
		return nil, fmt.Errorf("parse server.jsonc: %w", err)
	}
	return cfg, nil
}

func (c *gmConfig) dbPath() string {
	if c.Database.Path == "" {
		return "serverdata/mir2.db"
	}
	return c.Database.Path
}

func (c *gmConfig) monGenRate() int {
	if c.Game.MonGenRate > 0 {
		return c.Game.MonGenRate
	}
	return 10
}

func main() {
	configDir := flag.String("config", "serverconfig", "Path to serverconfig directory")
	addr := flag.String("addr", defaultListenAddr, "GM panel listen address")
	control := flag.String("control", defaultControlURL, "Game server control base URL")
	flag.Parse()

	cfg, err := loadGMConfig(*configDir)
	if err != nil {
		log.Logf(log.LevelError, "GMServer", "加载配置失败：%v（请确认已执行 go run ./dev-tool/serverconfig -input asset/server -output serverconfig 生成配置）", err)
		os.Exit(1)
	}
	db, err := storage.Open(cfg.dbPath())
	if err != nil {
		log.Logf(log.LevelError, "GMServer", "打开数据库失败：%v", err)
		os.Exit(1)
	}
	defer db.Close()
	token, err := gmconfig.LoadOrCreateAdminToken(*configDir)
	if err != nil {
		log.Logf(log.LevelError, "GMServer", "读取控制令牌失败：%v", err)
		os.Exit(1)
	}
	app := newApp(*configDir, cfg, db, *control, token)
	server := &http.Server{
		Addr: *addr, Handler: app.handler(), ReadHeaderTimeout: 5 * time.Second,
	}
	log.Logf(log.LevelInfo, "GMServer", "GM 管理面板已启动：http://%s（游戏服控制接口 %s；请使用客户端注册的游戏账号和密码登录）", *addr, *control)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Logf(log.LevelError, "GMServer", "服务退出：%v", err)
		os.Exit(1)
	}
}
