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

	for _, path := range []string{"/drops", "/items", "/magics", "/monsters", "/npcs", "/maps", "/teleports", "/server", "/scripts"} {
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

func TestWebNpcsAndShopGoodsCRUD(t *testing.T) {
	env := newTestEnvironment(t)
	cookie := env.sessionCookie(t)

	rec := env.request(http.MethodPost, "/api/npcs", `{
		"npcs":[{"name":"新手向导","race":0,"mapName":"0","x":330,"y":270,"face":0,"body":2}],
		"merchants":[{"id":"custom_shop","name":"自定义神兵店","mapName":"0","x":332,"y":270,"face":0,"body":1,"castle":0}]
	}`, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("保存 NPC 列表失败 %d: %s", rec.Code, rec.Body)
	}
	if !env.control.called(http.MethodPost, "/api/reload/npcs") {
		t.Fatal("保存 NPC 列表后未通知 /api/reload/npcs")
	}

	// 保存商人商店货架与能力脚本
	rec = env.request(http.MethodPost, "/api/npcs/script", `{
		"kind":"merchant","key":"custom_shop-0","priceRate":110,
		"itemTypes":[5,6],"capabilities":["buy","sell","repair"],
		"goods":[{"itemName":"裁决之杖","count":5,"refillTime":2},{"itemName":"金创药(小量)","count":99,"refillTime":1}],
		"dialog":"[@main]\n欢迎选购神兵！\\\n<买东西/@buy> <卖东西/@sell>"
	}`, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("保存商店脚本失败 %d: %s", rec.Code, rec.Body)
	}

	// 读取解析结果
	rec = env.request(http.MethodGet, "/api/npcs/script?kind=merchant&key=custom_shop-0", "", cookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "裁决之杖") || !strings.Contains(rec.Body.String(), `"priceRate":110`) {
		t.Fatalf("读取商店脚本解析异常 %d: %s", rec.Code, rec.Body)
	}

	// 路径穿越拦截
	if bad := env.request(http.MethodGet, "/api/npcs/script?kind=merchant&key=..%2Fserver", "", cookie); bad.Code != http.StatusBadRequest {
		t.Fatalf("NPC 脚本路径穿越应返回 400，实际 %d", bad.Code)
	}
}

func TestWebItemsMagicsAndExtendedLootBonus(t *testing.T) {
	env := newTestEnvironment(t)
	cookie := env.sessionCookie(t)

	rec := env.request(http.MethodPost, "/api/items", `{"items":[{"idx":1,"name":"测试屠龙","stdMode":5,"dc":20,"dcMax":80,"price":99999}]}`, cookie)
	if rec.Code != http.StatusOK || !env.control.called(http.MethodPost, "/api/reload/items") {
		t.Fatalf("保存物品表失败 %d: %s", rec.Code, rec.Body)
	}

	rec = env.request(http.MethodPost, "/api/magics", `{"magic":[{"magId":26,"magName":"烈火剑法","job":0,"needL1":35,"power":50,"maxPower":120,"delay":3000}]}`, cookie)
	if rec.Code != http.StatusOK || !env.control.called(http.MethodPost, "/api/reload/magics") {
		t.Fatalf("保存技能表失败 %d: %s", rec.Code, rec.Body)
	}

	// 保存扩展小极品（最高 +100 与自定义技能池）
	rec = env.request(http.MethodPost, "/api/loot-bonus", `{
		"enabled":true,"chance":3,"skillWeight":2,"statWeight":3,
		"minStat":30,"maxStat":100,"allowDC":true,"allowMC":false,"allowSC":true,
		"skills":[{"id":33,"name":"冰咆哮","weight":5,"enabled":true},{"id":30,"name":"召唤神兽","weight":2,"enabled":true}]
	}`, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("保存扩展小极品失败 %d: %s", rec.Code, rec.Body)
	}
	// 非法属性范围应拒绝
	if bad := env.request(http.MethodPost, "/api/loot-bonus", `{"minStat":80,"maxStat":20}`, cookie); bad.Code != http.StatusBadRequest {
		t.Fatalf("minStat > maxStat 应返回 400，实际 %d", bad.Code)
	}
	if bad := env.request(http.MethodPost, "/api/loot-bonus", `{"maxStat":101}`, cookie); bad.Code != http.StatusBadRequest {
		t.Fatalf("maxStat > 100 应返回 400，实际 %d", bad.Code)
	}
}

// TestGetItemsAndMagicsVersionAfterJSONCParse 验证带注释/尾逗号的 JSONC 配置
// 在读取后返回的版本哈希仍与保存时的原始文件哈希一致，避免保存恒报 409 冲突。
func TestGetItemsAndMagicsVersionAfterJSONCParse(t *testing.T) {
	env := newTestEnvironment(t)
	cookie := env.sessionCookie(t)

	itemsDir := filepath.Join(env.configDir, "items")
	if err := os.MkdirAll(itemsDir, 0755); err != nil {
		t.Fatal(err)
	}
	itemsJSONC := "// 物品定义表\n{\n  \"items\": [\n    {\"idx\": 1, \"name\": \"测试剑\", \"stdMode\": 5,},\n  ],\n}\n"
	if err := os.WriteFile(filepath.Join(itemsDir, "std_items.jsonc"), []byte(itemsJSONC), 0644); err != nil {
		t.Fatal(err)
	}
	rec := env.request(http.MethodGet, "/api/items", "", cookie)
	var itemsResp struct {
		Version string `json:"version"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &itemsResp) != nil || itemsResp.Version == "" {
		t.Fatalf("读取物品表失败 %d: %s", rec.Code, rec.Body)
	}
	rec = env.request(http.MethodPost, "/api/items", `{"version":"`+itemsResp.Version+`","items":[{"idx":1,"name":"测试剑","stdMode":5}]}`, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("按读取版本保存物品表应成功，实际 %d: %s", rec.Code, rec.Body)
	}

	magicDir := filepath.Join(env.configDir, "magic")
	if err := os.MkdirAll(magicDir, 0755); err != nil {
		t.Fatal(err)
	}
	magicJSONC := "// 技能表\n{\n  \"magic\": [\n    {\"magId\": 26, \"magName\": \"烈火剑法\", \"job\": 0,},\n  ],\n}\n"
	if err := os.WriteFile(filepath.Join(magicDir, "magic_db.jsonc"), []byte(magicJSONC), 0644); err != nil {
		t.Fatal(err)
	}
	rec = env.request(http.MethodGet, "/api/magics", "", cookie)
	var magicsResp struct {
		Version string `json:"version"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &magicsResp) != nil || magicsResp.Version == "" {
		t.Fatalf("读取技能表失败 %d: %s", rec.Code, rec.Body)
	}
	rec = env.request(http.MethodPost, "/api/magics", `{"version":"`+magicsResp.Version+`","magic":[{"magId":26,"magName":"烈火剑法","job":0}]}`, cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("按读取版本保存技能表应成功，实际 %d: %s", rec.Code, rec.Body)
	}
}

func TestWebMapsAndServerConfigCRUD(t *testing.T) {
	env := newTestEnvironment(t)
	cookie := env.sessionCookie(t)

	rec := env.request(http.MethodPost, "/api/maps", `{
		"maps":[{"index":"0","name":"比奇省","props":["DAY","SAFE"]}],
		"routes":[{"srcMap":"0","srcX":100,"srcY":100,"dstMap":"3","dstX":330,"dstY":330}],
		"startPoints":[{"mapName":"0","x":330,"y":270,"range":12}]
	}`, cookie)
	if rec.Code != http.StatusOK || !env.control.called(http.MethodPost, "/api/reload/maps") {
		t.Fatalf("保存地图配置失败 %d: %s", rec.Code, rec.Body)
	}

	rec = env.request(http.MethodPost, "/api/server-config", `{
		"server":{"player":{"startingGold":8888,"startingItems":["乌木剑"]},"economy":{"upgradeFee":5000}},
		"expTable":{"highLevel":100,"killMonExpMultiple":1,"baseExp":100,"levels":{"Level1":50,"Level2":200}},
		"notice":"欢迎来到自定义服务器！",
		"wordFilter":"违禁词A\n违禁词B\n",
		"admins":[{"name":"GM老大","level":10,"ip":"*"}]
	}`, cookie)
	if rec.Code != http.StatusOK || !env.control.called(http.MethodPost, "/api/reload/server") {
		t.Fatalf("保存核心参数失败 %d: %s", rec.Code, rec.Body)
	}

	// 验证原 server.jsonc 的 database 字段未被覆盖丢失
	rawSrv, err := os.ReadFile(filepath.Join(env.configDir, "server.jsonc"))
	if err != nil || !strings.Contains(string(rawSrv), `"database"`) || !strings.Contains(string(rawSrv), "8888") {
		t.Fatalf("server.jsonc 合并保存异常：%s", rawSrv)
	}
}
