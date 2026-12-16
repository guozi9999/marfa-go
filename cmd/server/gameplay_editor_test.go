// 本文件验证管理面板的配置保存、在线生效和启动加载。
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGameplayEditorSave 验证默认值、保存、无效请求校验及刷新点页面读取。
func TestGameplayEditorSave(t *testing.T) {
	configDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(configDir, "server.jsonc"), []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	spawnDir := filepath.Join(configDir, "monsters")
	if err := os.Mkdir(spawnDir, 0755); err != nil {
		t.Fatal(err)
	}
	spawnPath := filepath.Join(spawnDir, "mon_gen.jsonc")
	if err := os.WriteFile(spawnPath, []byte(`{"spawns":[
		{"mapName":"missing","name":"鹿","count":1,"interval":10},
		{"mapName":"0","name":"鹿","count":2,"interval":10,"x":4,"y":4,"range":3}
	]}`), 0644); err != nil {
		t.Fatal(err)
	}
	maps := NewMapManager("")
	maps.maps["0"] = newTestEnv(10, 10)
	player, server := newTestPlayer()
	player.WAbil.Level = 35
	engine := NewUserEngine(nil, maps)
	engine.Config = DefaultConfig()
	engine.monGenPath = spawnPath
	def := &MonsterDef{Name: "鹿", Race: 52, HP: 20}
	engine.MonsterDB = &MonsterDB{byName: map[string]*MonsterDef{def.Name: def}}
	engine.ItemDB = newTestItemDB(ItemDef{Idx: 1, Name: "木剑", StdMode: 5})
	engine.DropTables = &DropTable{tables: map[string][]DropEntry{
		"鹿": {{ItemName: "木剑", Chance: 7, Count: 1}},
	}}
	player.Engine = engine
	engine.LoadMonGen()
	// 测试关注刷新规则，给单轮补怪留出充足时间。
	engine.Config.Game.ZenLimit = 1000
	engine.processMonsterSpawns(server, 1)
	entry := engine.MonGenList[0]
	if len(entry.LiveList) != 10 {
		t.Fatalf("修改前的刷新点存量为 %d", len(entry.LiveList))
	}
	jobs := make(chan adminJob)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for job := range jobs {
			job.run(engine, server)
		}
	}()
	defer func() { close(jobs); <-done }()
	handler := newAdminPanel(configDir, 10, jobs)
	request := func(method, endpoint, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "http://"+spawnEditorAddr+endpoint, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	for endpoint, text := range map[string]string{
		"/":         `href="/gameplay"`,
		"/spawns":   `href="/gameplay"`,
		"/gameplay": `name="taoistSpeed"`,
	} {
		response := request(http.MethodGet, endpoint, "")
		if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), text) {
			t.Fatalf("页面 %s 返回 %d 或缺少 %s", endpoint, response.Code, text)
		}
	}
	response := request(http.MethodGet, "/api/gameplay", "")
	var initial gameplayRates
	if err := json.Unmarshal(response.Body.Bytes(), &initial); err != nil || initial != defaultGameplayRates() || response.Code != http.StatusOK {
		t.Fatalf("默认倍率读取失败，返回 %d %s", response.Code, response.Body.String())
	}

	want := gameplayRates{
		SpawnMultiplier: 3, LowExpLevel: 32, LowExpMultiplier: 60, ExpMultiplier: 2, DropMultiplier: 7,
		MoveSpeed: 200, AttackSpeed: 50, MagicSpeed: 25, TaoistSpeed: 200,
	}
	body, _ := json.Marshal(want)
	for range 2 {
		if response := request(http.MethodPost, "/api/gameplay", string(body)); response.Code != http.StatusNoContent || response.Header().Get("X-Config-Applied") != "true" {
			t.Fatalf("保存失败，返回 %d %s", response.Code, response.Body.String())
		}
	}
	invalid := strings.Replace(string(body), `"spawnMultiplier":3`, `"spawnMultiplier":101`, 1)
	if response := request(http.MethodPost, "/api/gameplay", invalid); response.Code != http.StatusBadRequest {
		t.Fatalf("无效倍率返回 %d", response.Code)
	}
	config, err := LoadConfig(configDir)
	if err != nil {
		t.Fatal(err)
	}
	if rates := config.getGameplayRates(); rates != want || rates.killExpMultiplier(31) != 60 || rates.killExpMultiplier(32) != 2 {
		t.Fatalf("重启加载的倍率异常，得到 %+v", rates)
	}
	response = request(http.MethodGet, "/api/spawns", "")
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"multiplier":3`) {
		t.Fatalf("刷新点接口倍率错误，返回 %d %s", response.Code, response.Body.String())
	}
	var spawns struct{ Version string }
	if err := json.Unmarshal(response.Body.Bytes(), &spawns); err != nil {
		t.Fatal(err)
	}
	edit := fmt.Sprintf(`{"version":%q,"edits":[{"row":1,"count":4,"interval":1}]}`, spawns.Version)
	response = request(http.MethodPost, "/api/spawns", edit)
	if response.Code != http.StatusOK || response.Header().Get("X-Config-Applied") != "true" {
		t.Fatalf("刷新点保存失败，返回 %d %s", response.Code, response.Body.String())
	}
	if engine.Config.getGameplayRates() != want {
		t.Fatal("保存后仍在使用旧倍率")
	}
	if cfg := engine.Config; cfg.GetWalkInterval() != 300 || cfg.GetRunInterval() != 300 ||
		cfg.GetHitIntervalTime() != 2800 || cfg.playerLockedMeleeInterval() != 20 ||
		cfg.playerSpellInterval(1) != 40 || cfg.playerSpellInterval(2) != 5 {
		t.Fatal("运行中的角色动作未读取已保存的速度")
	}
	if live := engine.MonGenList[0]; live.Count != 4 || live.ZenTime != 60000 || live.LastTick != 0 ||
		len(live.LiveList) != 10 || live.LiveList[0] != entry.LiveList[0] {
		t.Fatalf("在线刷新点状态错误：%+v", live)
	}
	engine.processMonsterSpawns(server, 2)
	if got := len(engine.MonGenList[0].LiveList); got != 12 {
		t.Fatalf("改变数量后应立即安排补充到 12 只，实际 %d", got)
	}
	player.awardExp(server, &MonsterObject{Exp: 100})
	if player.WAbil.Exp != 200 {
		t.Fatalf("存量怪物经验应使用新倍率，实际 %d", player.WAbil.Exp)
	}
	animal := entry.LiveList[0]
	animal.Death = true
	engine.ProcessMonsters(server, 3)
	if len(animal.CorpseItems) != 1 || animal.CorpseItems[0].WIndex != 1 {
		t.Fatal("保存前生成的动物死亡时应按新掉率必掉木剑")
	}

	// 单独修改间隔时沿用上次刷新时间，后续按新的分钟数补怪。
	var saved struct{ Version string }
	if err := json.Unmarshal(response.Body.Bytes(), &saved); err != nil {
		t.Fatal(err)
	}
	edit = fmt.Sprintf(`{"version":%q,"edits":[{"row":1,"interval":2}]}`, saved.Version)
	if response := request(http.MethodPost, "/api/spawns", edit); response.Code != http.StatusOK {
		t.Fatalf("修改间隔失败，返回 %d %s", response.Code, response.Body.String())
	}
	engine.processMonsterSpawns(server, 60002)
	if got := len(engine.Monsters); got != 12 {
		t.Fatalf("延长后的间隔到期前应维持 12 个怪物对象，实际 %d", got)
	}
	engine.processMonsterSpawns(server, 120002)
	if got := len(engine.Monsters); got != 13 {
		t.Fatalf("新的间隔到期后应补 1 只怪，实际怪物对象数 %d", got)
	}

	want.SpawnMultiplier = 4
	body, _ = json.Marshal(want)
	if response := request(http.MethodPost, "/api/gameplay", string(body)); response.Code != http.StatusNoContent {
		t.Fatalf("提高全局刷怪倍率失败，返回 %d %s", response.Code, response.Body.String())
	}
	engine.processMonsterSpawns(server, 120003)
	if got := len(engine.MonGenList[0].LiveList); got != 16 {
		t.Fatalf("提高全局倍率后应安排补充到 16 只，实际 %d", got)
	}

	defaults := request(http.MethodGet, "/api/gameplay/defaults", "")
	var reset gameplayRates
	if defaults.Code != http.StatusOK || json.Unmarshal(defaults.Body.Bytes(), &reset) != nil || reset != defaultGameplayRates() {
		t.Fatalf("读取默认配置失败，返回 %d %s", defaults.Code, defaults.Body.String())
	}
	if engine.Config.getGameplayRates() != want {
		t.Fatal("读取默认值时改变了运行中的配置")
	}
	response = request(http.MethodPost, "/api/gameplay", defaults.Body.String())
	if response.Code != http.StatusNoContent || response.Header().Get("X-Config-Applied") != "true" || engine.Config.getGameplayRates() != reset {
		t.Fatalf("保存默认值后未在线生效，返回 %d %s", response.Code, response.Body.String())
	}
	persisted, err := loadGameplayRates(configDir)
	if err != nil || persisted != reset {
		t.Fatalf("默认值未保存到磁盘，得到 %+v，错误 %v", persisted, err)
	}
}
