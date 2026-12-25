package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWebEditorPagesRequireAuthAndRender(t *testing.T) {
	env := newTestEnvironment(t)
	cookie := env.sessionCookie(t)

	for _, path := range []string{"/drops", "/monsters", "/teleports", "/scripts"} {
		unauth := env.request(http.MethodGet, path, "", nil)
		if unauth.Code != http.StatusSeeOther && unauth.Code != http.StatusUnauthorized {
			t.Fatalf("未登录访问 %s 期望重定向或 401，实际 %d", path, unauth.Code)
		}
		authed := env.request(http.MethodGet, path, "", cookie)
		if authed.Code != http.StatusOK || !strings.Contains(authed.Body.String(), "<!doctype html>") {
			t.Fatalf("已登录访问 %s 失败：%d", path, authed.Code)
		}
	}
}

func TestWebDropsAndLootBonusCRUD(t *testing.T) {
	env := newTestEnvironment(t)
	cookie := env.sessionCookie(t)

	// 保存新怪物爆率表（含权重池）
	body := `{
		"monster": "白野猪",
		"items": [
			{"prob": "3/100", "name": "祝福油", "count": 1, "minCount": 1, "maxCount": 1, "broadcast": true}
		],
		"pools": [
			{
				"name": "武器池",
				"prob": "1/5",
				"rolls": 1,
				"entries": [{"name": "裁决之杖", "weight": 10, "count": 1, "broadcast": true}]
			}
		]
	}`
	rec := env.request(http.MethodPost, "/api/drops", body, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("保存爆率失败 %d: %s", rec.Code, rec.Body)
	}
	var saveResp struct {
		File    string `json:"file"`
		Applied bool   `json:"applied"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &saveResp); err != nil || saveResp.File != "白野猪.jsonc" || !saveResp.Applied {
		t.Fatalf("保存爆率返回异常：%s", rec.Body)
	}
	if !env.control.called(http.MethodPost, "/api/reload/drops") {
		t.Fatal("保存爆率后未通知游戏服 /api/reload/drops")
	}

	// 读取列表与单文件
	rec = env.request(http.MethodGet, "/api/drops", "", cookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "白野猪") {
		t.Fatalf("读取爆率列表失败 %d: %s", rec.Code, rec.Body)
	}
	rec = env.request(http.MethodGet, "/api/drops/"+saveResp.File, "", cookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "裁决之杖") {
		t.Fatalf("读取单怪爆率失败 %d: %s", rec.Code, rec.Body)
	}

	// 保存小极品配置
	rec = env.request(http.MethodPost, "/api/loot-bonus", `{"enabled":true,"chance":8,"skillWeight":2,"statWeight":3}`, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("保存小极品失败 %d: %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(filepath.Join(env.configDir, "gameplay", "loot_bonus.jsonc")); err != nil {
		t.Fatalf("未落盘 loot_bonus.jsonc: %v", err)
	}

	// 路径穿越拦截
	if bad := env.request(http.MethodGet, "/api/drops/..%2Fserver.jsonc", "", cookie); bad.Code != http.StatusBadRequest {
		t.Fatalf("路径穿越应返回 400，实际 %d", bad.Code)
	}

	// 删除爆率表
	rec = env.request(http.MethodDelete, "/api/drops/"+saveResp.File, "", cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("删除爆率失败 %d: %s", rec.Code, rec.Body)
	}
}

func TestWebMonstersCRUDAndVersionConflict(t *testing.T) {
	env := newTestEnvironment(t)
	cookie := env.sessionCookie(t)

	monPath := filepath.Join(env.configDir, "monsters", "monster_db.jsonc")
	if err := os.WriteFile(monPath, []byte(`{"monsters":[{"name":"稻草人","race":81,"hp":50,"exp":10}]}`), 0644); err != nil {
		t.Fatal(err)
	}

	rec := env.request(http.MethodGet, "/api/monsters", "", cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("读取怪物表失败 %d: %s", rec.Code, rec.Body)
	}
	var loaded struct {
		Version  string         `json:"version"`
		Monsters []gmMonsterDef `json:"monsters"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &loaded); err != nil || len(loaded.Monsters) != 1 {
		t.Fatalf("解析怪物表失败: %v %s", err, rec.Body)
	}

	loaded.Monsters = append(loaded.Monsters, gmMonsterDef{
		Name: "烈焰教主", Race: 81, HP: 5000, Exp: 2000,
		AI: "fireball", Script: "boss_flame_ai", DropMultiplier: 3, AnnounceKill: "true",
	})
	payload, _ := json.Marshal(map[string]any{"version": loaded.Version, "monsters": loaded.Monsters})
	rec = env.request(http.MethodPost, "/api/monsters", string(payload), cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("保存怪物表失败 %d: %s", rec.Code, rec.Body)
	}
	if !env.control.called(http.MethodPost, "/api/reload/monsters") {
		t.Fatal("保存怪物表后未通知 /api/reload/monsters")
	}

	// 过期版本应返回 409
	stale := env.request(http.MethodPost, "/api/monsters", string(payload), cookie)
	if stale.Code != http.StatusConflict {
		t.Fatalf("过期版本应返回 409，实际 %d", stale.Code)
	}
}

func TestWebTeleportsCRUDAndReset(t *testing.T) {
	env := newTestEnvironment(t)
	cookie := env.sessionCookie(t)

	rec := env.request(http.MethodPost, "/api/teleports", `{"standardFee":500,"deepDungeonFee":8888,"towns":[{"name":"新手村","map":"0","x":100,"y":100}]}`, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("保存传送配置失败 %d: %s", rec.Code, rec.Body)
	}
	if !env.control.called(http.MethodPost, "/api/reload/teleports") {
		t.Fatal("保存传送配置后未通知 /api/reload/teleports")
	}

	rec = env.request(http.MethodGet, "/api/teleports", "", cookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "新手村") {
		t.Fatalf("读取传送配置失败 %d: %s", rec.Code, rec.Body)
	}

	rec = env.request(http.MethodDelete, "/api/teleports", "", cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("重置传送配置失败 %d: %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(filepath.Join(env.configDir, "gameplay", "teleports.jsonc")); !os.IsNotExist(err) {
		t.Fatalf("重置后应删除 teleports.jsonc")
	}
}

func TestWebLuaScriptsCRUD(t *testing.T) {
	env := newTestEnvironment(t)
	cookie := env.sessionCookie(t)

	body := `{"content":"function on_monster_kill(p, m, exp) return exp * 2 end\n"}`
	rec := env.request(http.MethodPost, "/api/scripts/01_exp.lua", body, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("保存 Lua 脚本失败 %d: %s", rec.Code, rec.Body)
	}
	if !env.control.called(http.MethodPost, "/api/reload/scripts") {
		t.Fatal("保存脚本后未通知 /api/reload/scripts")
	}

	rec = env.request(http.MethodGet, "/api/scripts", "", cookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "01_exp.lua") {
		t.Fatalf("读取脚本列表失败 %d: %s", rec.Code, rec.Body)
	}
	rec = env.request(http.MethodGet, "/api/scripts/01_exp.lua", "", cookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "exp * 2") {
		t.Fatalf("读取脚本内容失败 %d: %s", rec.Code, rec.Body)
	}

	// 路径穿越拦截
	if bad := env.request(http.MethodPost, "/api/scripts/..%2Fevil.lua", body, cookie); bad.Code != http.StatusBadRequest {
		t.Fatalf("脚本路径穿越应返回 400，实际 %d", bad.Code)
	}

	rec = env.request(http.MethodDelete, "/api/scripts/01_exp.lua", "", cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("删除脚本失败 %d: %s", rec.Code, rec.Body)
	}
}

func TestWebSpawnsAddEditLocationDelete(t *testing.T) {
	env := newTestEnvironment(t)
	cookie := env.sessionCookie(t)

	monPath := filepath.Join(env.configDir, "monsters", "monster_db.jsonc")
	if err := os.WriteFile(monPath, []byte(`{"monsters":[{"name":"稻草人"},{"name":"赤月恶魔"}]}`), 0644); err != nil {
		t.Fatal(err)
	}
	spawnPath := filepath.Join(env.configDir, "monsters", "mon_gen.jsonc")
	initialSpawns := "{\n  // 刷新点\n  \"spawns\": [\n    // 比奇\n    {\"mapName\": \"0\", \"x\": 100, \"y\": 100, \"name\": \"鸡\", \"range\": 10, \"count\": 10, \"interval\": 10},\n    {\"mapName\": \"0\", \"x\": 200, \"y\": 200, \"name\": \"鹿\", \"range\": 8, \"count\": 5, \"interval\": 15}\n  ]\n}\n"
	if err := os.WriteFile(spawnPath, []byte(initialSpawns), 0644); err != nil {
		t.Fatal(err)
	}

	rec := env.request(http.MethodGet, "/api/spawns", "", cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("读取刷新点失败 %d: %s", rec.Code, rec.Body)
	}
	var loaded struct {
		Version  string   `json:"version"`
		Monsters []string `json:"monsters"`
		Spawns   []struct {
			MapName  string `json:"mapName"`
			X        int    `json:"x"`
			Y        int    `json:"y"`
			Name     string `json:"name"`
			Range    int    `json:"range"`
			Count    int    `json:"count"`
			Interval int    `json:"interval"`
		} `json:"spawns"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &loaded); err != nil {
		t.Fatalf("解析 /api/spawns 失败：%v", err)
	}
	if len(loaded.Spawns) != 2 || len(loaded.Monsters) < 2 {
		t.Fatalf("初始刷新点或怪物候选异常：%s", rec.Body)
	}

	// 同一次保存：修改第 0 条的位置/怪物/数量，删除第 1 条，并新增一条赤月魔穴刷新点。
	payload, _ := json.Marshal(map[string]any{
		"version": loaded.Version,
		"edits": []map[string]any{
			{"row": 0, "mapName": "3", "name": "稻草人", "x": 320, "y": 330, "range": 15, "count": 25, "interval": 5},
		},
		"deletes": []int{1},
		"adds": []map[string]any{
			{"mapName": "d10062", "x": 25, "y": 25, "name": "赤月恶魔", "range": 5, "count": 2, "interval": 30},
		},
	})
	rec = env.request(http.MethodPost, "/api/spawns", string(payload), cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("保存刷新点增删改失败 %d: %s", rec.Code, rec.Body)
	}
	if !env.control.called(http.MethodPost, "/api/reload/spawns") {
		t.Fatal("保存刷新点后未通知游戏服 /api/reload/spawns")
	}
	var saved struct {
		Version string `json:"version"`
		Spawns  []struct {
			MapName  string `json:"mapName"`
			X        int    `json:"x"`
			Y        int    `json:"y"`
			Name     string `json:"name"`
			Range    int    `json:"range"`
			Count    int    `json:"count"`
			Interval int    `json:"interval"`
		} `json:"spawns"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &saved); err != nil {
		t.Fatalf("解析保存返回失败：%v", err)
	}
	if len(saved.Spawns) != 2 {
		t.Fatalf("增删改后应剩 2 条刷新点，实际 %d：%s", len(saved.Spawns), rec.Body)
	}
	if saved.Spawns[0].MapName != "3" || saved.Spawns[0].X != 320 || saved.Spawns[0].Y != 330 ||
		saved.Spawns[0].Range != 15 || saved.Spawns[0].Count != 25 || saved.Spawns[0].Interval != 5 {
		t.Fatalf("第 0 条刷新点修改未生效：%+v", saved.Spawns[0])
	}
	if saved.Spawns[1].MapName != "d10062" || saved.Spawns[1].Name != "赤月恶魔" ||
		saved.Spawns[1].X != 25 || saved.Spawns[1].Count != 2 || saved.Spawns[1].Interval != 30 {
		t.Fatalf("新增刷新点未生效：%+v", saved.Spawns[1])
	}
	raw, err := os.ReadFile(filepath.Join(env.configDir, "monsters", "mon_gen.jsonc"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "// 刷新点") || !strings.Contains(string(raw), "// 比奇") {
		t.Fatalf("增删改后丢失了 JSONC 注释：\n%s", raw)
	}
}
