// 本文件验证独立 GM 服务的登录鉴权、GM 代理与配置编辑接口。
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/guozi9999/marfago/internal/gmconfig"
	"github.com/guozi9999/marfago/internal/password"
	"github.com/guozi9999/marfago/internal/storage"
)

const testToken = "gm-test-token"

type testEnvironment struct {
	handler    http.Handler
	app        *app
	configDir  string
	dbPath     string
	controlURL string
	control    *stubControl
}

type stubControl struct {
	mu     sync.Mutex
	token  string
	paths  []string
	bodies []string
	server *httptest.Server
}

func newStubControl(t *testing.T, token string) *stubControl {
	t.Helper()
	stub := &stubControl{token: token}
	stub.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		stub.mu.Lock()
		stub.paths = append(stub.paths, r.Method+" "+r.URL.Path)
		body := new(strings.Builder)
		if r.Body != nil {
			buf := new(bytes.Buffer)
			buf.ReadFrom(r.Body)
			body.Write(buf.Bytes())
			stub.bodies = append(stub.bodies, buf.String())
		}
		stub.mu.Unlock()
		if r.Header.Get(gmconfig.AdminTokenHeader) != token {
			http.Error(w, "bad token", http.StatusForbidden)
			return
		}
		switch r.URL.Path {
		case "/api/gm/players":
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"connected":true,"players":[{"id":1,"name":"复活"}],"bots":[]}`))
		case "/api/gm/actions":
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"connected":true,"players":[],"bots":[]}`))
		case "/api/reload/gameplay", "/api/reload/spawns", "/api/reload/drops",
			"/api/reload/monsters", "/api/reload/items", "/api/reload/teleports",
			"/api/reload/scripts", "/api/reload/all":
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"ok":true}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(stub.server.Close)
	return stub
}

func (s *stubControl) called(method, path string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, entry := range s.paths {
		if entry == method+" "+path {
			return true
		}
	}
	return false
}

func newTestEnvironment(t *testing.T) *testEnvironment {
	t.Helper()
	configDir := t.TempDir()
	dbPath := filepath.Join(configDir, "game.db")
	db, err := storage.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.CreateAccount("gm", password.Hash("123456")); err != nil {
		t.Fatal(err)
	}

	serverConfig, _ := json.Marshal(map[string]any{
		"database": map[string]string{"path": dbPath},
		"game":     map[string]int{"monGenRate": 10},
	})
	if err := os.WriteFile(filepath.Join(configDir, "server.jsonc"), serverConfig, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(configDir, "monsters"), 0755); err != nil {
		t.Fatal(err)
	}
	cfg, err := loadGMConfig(configDir)
	if err != nil {
		t.Fatal(err)
	}
	stub := newStubControl(t, testToken)
	app := newApp(configDir, cfg, db, stub.server.URL, testToken)
	return &testEnvironment{
		handler: app.handler(), app: app, configDir: configDir, dbPath: dbPath,
		controlURL: stub.server.URL, control: stub,
	}
}

func (e *testEnvironment) login(t *testing.T, username, pw string) *httptest.ResponseRecorder {
	t.Helper()
	form := url.Values{"username": {username}, "password": {pw}}
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:7071/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func (e *testEnvironment) sessionCookie(t *testing.T) *http.Cookie {
	t.Helper()
	rec := e.login(t, "gm", "123456")
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("管理员登录返回 %d %s", rec.Code, rec.Body)
	}
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == sessionCookie {
			return cookie
		}
	}
	t.Fatal("登录未返回会话 Cookie")
	return nil
}

func (e *testEnvironment) request(method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "http://127.0.0.1:7071"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func TestLoginAndAuth(t *testing.T) {
	env := newTestEnvironment(t)
	rec := env.request(http.MethodGet, "/", "", nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Fatalf("未登录首页返回 %d %s", rec.Code, rec.Header().Get("Location"))
	}
	if rec := env.request(http.MethodGet, "/api/gm/players", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("未登录接口返回 %d", rec.Code)
	}
	if rec := env.login(t, "gm", "bad"); rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "账号或密码错误") {
		t.Fatalf("错误密码返回 %d", rec.Code)
	}
	if rec := env.login(t, "不存在账号", "123456"); rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "账号或密码错误") {
		t.Fatalf("不存在账号返回 %d", rec.Code)
	}
	cookie := env.sessionCookie(t)
	for path, text := range map[string]string{
		"/":         `id="root"`,
		"/gameplay": `id="root"`,
		"/spawns":   `MarfaGo GM 管理后台`,
	} {
		rec := env.request(http.MethodGet, path, "", cookie)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), text) {
			t.Fatalf("页面 %s 返回 %d 或缺少 %s", path, rec.Code, text)
		}
	}
	if rec := env.request(http.MethodPost, "/api/gm/actions", `{"action":"heal","player":1}`, nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("未登录操作返回 %d", rec.Code)
	}
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:7071/api/gm/actions", strings.NewReader(`{"action":"heal","player":1}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://example.test")
	req.AddCookie(cookie)
	cross := httptest.NewRecorder()
	env.handler.ServeHTTP(cross, req)
	if cross.Code != http.StatusForbidden {
		t.Fatalf("跨站请求返回 %d", cross.Code)
	}
	logoutReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:7071/logout", nil)
	logoutReq.AddCookie(cookie)
	logout := httptest.NewRecorder()
	env.handler.ServeHTTP(logout, logoutReq)
	if logout.Code != http.StatusSeeOther {
		t.Fatalf("退出返回 %d", logout.Code)
	}
	if rec := env.request(http.MethodGet, "/api/gm/players", "", cookie); rec.Code != http.StatusUnauthorized {
		t.Fatalf("退出后仍可访问接口：%d", rec.Code)
	}
}

func TestGMProxy(t *testing.T) {
	env := newTestEnvironment(t)
	cookie := env.sessionCookie(t)
	rec := env.request(http.MethodGet, "/api/gm/players", "", cookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"connected":true`) || !strings.Contains(rec.Body.String(), `"name":"复活"`) {
		t.Fatalf("在线角色代理返回 %d %s", rec.Code, rec.Body)
	}
	if !env.control.called(http.MethodGet, "/api/gm/players") {
		t.Fatal("未调用游戏服查询接口")
	}
	rec = env.request(http.MethodPost, "/api/gm/actions", `{"action":"add-gold","player":1,"amount":100}`, cookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"connected":true`) {
		t.Fatalf("GM 操作代理返回 %d %s", rec.Code, rec.Body)
	}
	if !env.control.called(http.MethodPost, "/api/gm/actions") {
		t.Fatal("未调用游戏服操作接口")
	}
	env.control.mu.Lock()
	if len(env.control.bodies) < 2 || !strings.Contains(env.control.bodies[len(env.control.bodies)-1], `"add-gold"`) {
		env.control.mu.Unlock()
		t.Fatal("GM 操作请求体未转发")
	}
	env.control.mu.Unlock()

	// 游戏服不可用时页面得到 disconnected 状态，操作请求返回 503。
	env.app.controlBase = "http://127.0.0.1:1"
	rec = env.request(http.MethodGet, "/api/gm/players", "", cookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"connected":false`) {
		t.Fatalf("离线状态返回 %d %s", rec.Code, rec.Body)
	}
	rec = env.request(http.MethodPost, "/api/gm/actions", `{"action":"add-gold","player":1,"amount":100}`, cookie)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("离线操作返回 %d", rec.Code)
	}
}

func TestGameplayEditor(t *testing.T) {
	env := newTestEnvironment(t)
	cookie := env.sessionCookie(t)
	rec := env.request(http.MethodGet, "/api/gameplay", "", cookie)
	var initial gmconfig.GameplayRates
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &initial) != nil || initial != gmconfig.DefaultGameplayRates() {
		t.Fatalf("默认倍率读取失败，返回 %d %s", rec.Code, rec.Body)
	}
	want := gmconfig.GameplayRates{
		SpawnMultiplier: 3, LowExpLevel: 32, LowExpMultiplier: 60,
		MidExpLevel: 60, MidExpMultiplier: 30, HighExpLevel: 80, HighExpMultiplier: 10,
		ExpMultiplier: 2, DropMultiplier: 7,
		MoveSpeed: 200, AttackSpeed: 50, MagicSpeed: 25, TaoistSpeed: 200,
	}
	body, _ := json.Marshal(want)
	if rec := env.request(http.MethodPost, "/api/gameplay", string(body), cookie); rec.Code != http.StatusNoContent || rec.Header().Get("X-Config-Applied") != "true" {
		t.Fatalf("保存倍率失败，返回 %d %s", rec.Code, rec.Body)
	}
	if !env.control.called(http.MethodPost, "/api/reload/gameplay") {
		t.Fatal("保存倍率后未通知游戏服热重载")
	}
	persisted, err := gmconfig.LoadGameplayRates(env.configDir)
	if err != nil || persisted != want {
		t.Fatalf("保存结果错误：%+v %v", persisted, err)
	}
	invalid := strings.Replace(string(body), `"spawnMultiplier":3`, `"spawnMultiplier":101`, 1)
	if rec := env.request(http.MethodPost, "/api/gameplay", invalid, cookie); rec.Code != http.StatusBadRequest {
		t.Fatalf("无效倍率返回 %d", rec.Code)
	}
	defaults := env.request(http.MethodGet, "/api/gameplay/defaults", "", cookie)
	var reset gmconfig.GameplayRates
	if defaults.Code != http.StatusOK || json.Unmarshal(defaults.Body.Bytes(), &reset) != nil || reset != gmconfig.DefaultGameplayRates() {
		t.Fatalf("读取默认配置失败，返回 %d %s", defaults.Code, defaults.Body)
	}
}

func TestSpawnEditor(t *testing.T) {
	env := newTestEnvironment(t)
	if err := os.WriteFile(filepath.Join(env.configDir, gmconfig.GameplayRatesFile),
		[]byte(`{"spawnMultiplier":3,"lowExpLevel":40,"lowExpMultiplier":100,"expMultiplier":1,"dropMultiplier":5,"moveSpeed":100,"attackSpeed":100,"magicSpeed":100,"taoistSpeed":100}`), 0644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(env.configDir, gmconfig.SpawnFile)
	original := []byte(`{
  // 刷新点
  "spawns": [
    {"mapName":"0","name":"鸡","x":3,"y":4,"count":2,"range":5,"interval":10}, // 比奇
    {"mapName":"3","name":"羊","x":5,"y":6,"count":4,"range":8},
  ],
}`)
	if err := os.WriteFile(path, original, 0644); err != nil {
		t.Fatal(err)
	}
	cookie := env.sessionCookie(t)
	rec := env.request(http.MethodGet, "/api/spawns", "", cookie)
	version := fmt.Sprintf("%x", sha256.Sum256(original))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), version) || !strings.Contains(rec.Body.String(), `"multiplier":3`) {
		t.Fatalf("读取配置失败，返回 %d %s", rec.Code, rec.Body)
	}
	bad := fmt.Sprintf(`{"version":%q,"edits":[{"row":0,"count":7},{"row":1,"interval":0}]}`, version)
	if rec := env.request(http.MethodPost, "/api/spawns", bad, cookie); rec.Code != http.StatusBadRequest {
		t.Fatalf("无效间隔返回 %d", rec.Code)
	}
	unchanged, err := os.ReadFile(path)
	if err != nil || string(unchanged) != string(original) {
		t.Fatalf("无效批次改写了刷新表，读取错误 %v", err)
	}
	good := fmt.Sprintf(`{"version":%q,"edits":[{"row":0,"count":7,"interval":3},{"row":1,"interval":12}]}`, version)
	rec = env.request(http.MethodPost, "/api/spawns", good, cookie)
	if rec.Code != http.StatusOK || rec.Header().Get("X-Config-Applied") != "true" {
		t.Fatalf("保存失败，返回 %d %s", rec.Code, rec.Body)
	}
	if !env.control.called(http.MethodPost, "/api/reload/spawns") {
		t.Fatal("保存刷新点后未通知游戏服热重载")
	}
	updated, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var table gmconfig.SpawnTable
	if err := gmconfig.ParseJSONC(bytes.Clone(updated), &table); err != nil {
		t.Fatal(err)
	}
	if len(table.Spawns) != 2 || table.Spawns[0].Count != 7 || table.Spawns[0].Interval != 3 ||
		table.Spawns[1].Count != 4 || table.Spawns[1].Interval != 12 ||
		!strings.Contains(string(updated), "// 刷新点") || !strings.Contains(string(updated), "// 比奇") {
		t.Fatalf("保存结果错误\n%s", updated)
	}
	if rec := env.request(http.MethodPost, "/api/spawns", good, cookie); rec.Code != http.StatusConflict {
		t.Fatalf("过期配置返回 %d", rec.Code)
	}
}

func TestConfigSaveWithoutGameServer(t *testing.T) {
	env := newTestEnvironment(t)
	env.app.controlBase = "http://127.0.0.1:1"
	cookie := env.sessionCookie(t)
	want := gmconfig.DefaultGameplayRates()
	want.ExpMultiplier = 3
	body, _ := json.Marshal(want)
	rec := env.request(http.MethodPost, "/api/gameplay", string(body), cookie)
	if rec.Code != http.StatusNoContent || rec.Header().Get("X-Config-Applied") != "" {
		t.Fatalf("游戏服离线保存返回 %d，生效标记 %q", rec.Code, rec.Header().Get("X-Config-Applied"))
	}
	persisted, err := gmconfig.LoadGameplayRates(env.configDir)
	if err != nil || persisted != want {
		t.Fatalf("离线保存未落盘：%+v %v", persisted, err)
	}
}

func TestReloadConfigProxy(t *testing.T) {
	env := newTestEnvironment(t)
	cookie := env.sessionCookie(t)

	for _, target := range []string{"drops", "monsters", "items", "teleports", "scripts", "all"} {
		rec := env.request(http.MethodPost, "/api/reload/"+target, "", cookie)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST /api/reload/%s 返回 %d: %s", target, rec.Code, rec.Body)
		}
		if !env.control.called(http.MethodPost, "/api/reload/"+target) {
			t.Fatalf("未向游戏服转发 /api/reload/%s", target)
		}
	}

	rec := env.request(http.MethodPost, "/api/reload/invalid_target", "", cookie)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("无效重载目标应返回 400，实际返回 %d", rec.Code)
	}
}
