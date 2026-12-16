// 本文件验证 GM 管理接口和在线角色操作。
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestAdminPanelActions 通过 HTTP 提交操作，由测试游戏循环执行。
func TestAdminPanelActions(t *testing.T) {
	player, server := newTestPlayer()
	maps := NewMapManager("")
	player.envir = newTestEnv(8, 8)
	player.MapName, player.CurrX, player.CurrY = player.envir.Name, 1, 1
	player.envir.AddObject(1, 1, OS_MOVINGOBJECT, player)
	dest := newTestEnv(8, 8)
	dest.Name = "3"
	maps.maps[dest.Name] = dest
	engine := NewUserEngine(nil, maps)
	engine.Config = &ServerConfig{}
	engine.PlayObjectList[player.ID] = player
	player.Engine = engine
	player.ItemDB = newTestItemDB(ItemDef{Idx: 1, Name: "木剑", StdMode: 5})
	player.WAbil.MaxHP, player.WAbil.MaxMP, player.Death = 100, 50, true

	jobs := make(chan adminJob)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for job := range jobs {
			job.run(engine, server)
		}
	}()
	defer func() { close(jobs); <-done }()
	panel := newAdminPanel(t.TempDir(), 10, jobs)

	request := func(method, path, origin, input string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "http://"+spawnEditorAddr+path, strings.NewReader(input))
		req.Header.Set("Origin", origin)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		panel.ServeHTTP(rec, req)
		return rec
	}
	call := func(method, path, payload string) adminPlayer {
		t.Helper()
		response := request(method, path, "http://"+spawnEditorAddr, payload)
		var result struct {
			Connected bool `json:"connected"`
			adminResult
		}
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil ||
			!result.Connected || len(result.Players) != 1 {
			t.Fatalf("GM 接口返回 %d %s", response.Code, response.Body)
		}
		return result.Players[0]
	}
	if got := call(http.MethodGet, "/api/gm/players", ""); got.Name != player.Name || !got.Dead {
		t.Fatalf("在线角色错误：%+v", got)
	}
	post := func(fields string) adminPlayer {
		t.Helper()
		return call(http.MethodPost, "/api/gm/actions", fmt.Sprintf(`{"player":%d,%s}`, player.ID, fields))
	}
	foreign := request(http.MethodPost, "/api/gm/actions", "http://example.test", `{"player":1,"action":"add-gold","amount":100}`)
	if foreign.Code != http.StatusForbidden || player.Gold != 0 {
		t.Fatalf("跨站请求返回 %d，金币为 %d", foreign.Code, player.Gold)
	}
	if got := post(`"action":"heal"`); got.Dead || player.WAbil.HP != 100 || player.WAbil.MP != 50 {
		t.Fatal("复活未恢复角色状态")
	}
	post(`"action":"give-item","item":"木剑","amount":2`)
	if len(player.ItemList) != 2 || player.ItemList[0].WIndex != 1 || player.ItemList[0].MakeIndex == player.ItemList[1].MakeIndex {
		t.Fatal("发放道具的数量或实例错误")
	}
	if got := post(`"action":"add-gold","amount":500`); got.Gold != 500 {
		t.Fatalf("发放金币后余额为 %d", got.Gold)
	}
	if got := post(`"action":"move","map":"3","x":0,"y":2`); got.Map != "3" || got.X != 0 || got.Y != 2 {
		t.Fatalf("传送后坐标错误：%+v", got)
	}
	bad := request(http.MethodPost, "/api/gm/actions", "http://"+spawnEditorAddr, `{"player":1,"action":"move","map":"3","x":9,"y":2}`)
	if bad.Code != http.StatusBadRequest || player.CurrX != 0 {
		t.Fatal("不可通行的坐标改变了角色位置")
	}
}

// TestAdminPanelStandalone 验证配置模式仍可打开面板，同时阻止在线操作。
func TestAdminPanelStandalone(t *testing.T) {
	panel := newAdminPanel(t.TempDir(), 10, nil)
	for _, endpoint := range []struct {
		method, path, contains string
		code                   int
	}{
		{http.MethodGet, "/", "在线角色", http.StatusOK},
		{http.MethodGet, "/spawns", "刷新点配置", http.StatusOK},
		{http.MethodGet, "/api/gm/players", `"connected":false`, http.StatusOK},
		{http.MethodPost, "/api/gm/actions", "独立配置模式", http.StatusServiceUnavailable},
	} {
		req := httptest.NewRequest(endpoint.method, "http://"+spawnEditorAddr+endpoint.path, nil)
		rec := httptest.NewRecorder()
		panel.ServeHTTP(rec, req)
		if rec.Code != endpoint.code || !strings.Contains(rec.Body.String(), endpoint.contains) {
			t.Errorf("%s %s 返回 %d", endpoint.method, endpoint.path, rec.Code)
		}
	}
}
