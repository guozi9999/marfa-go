// 本文件验证游戏服 GM 控制接口的令牌校验、在线角色操作与配置热重载。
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

	"github.com/guozi9999/marfago/internal/gmconfig"
	"github.com/guozi9999/marfago/internal/netserver"
)

const testAdminToken = "test-control-token"

func startTestAdminControl(t *testing.T, configDir string, engine *UserEngine, server *netserver.TCPServer) http.Handler {
	t.Helper()
	jobs := make(chan adminJob)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for job := range jobs {
			job.run(engine, server)
		}
	}()
	t.Cleanup(func() { close(jobs); <-done })
	return newAdminControl(configDir, testAdminToken, jobs)
}

func controlRequest(handler http.Handler, method, path, body, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "http://"+adminControlAddr+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set(gmconfig.AdminTokenHeader, token)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

// TestAdminControlActions 通过控制接口提交操作，由测试游戏循环执行。
func TestAdminControlActions(t *testing.T) {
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

	panel := startTestAdminControl(t, t.TempDir(), engine, server)
	if rec := controlRequest(panel, http.MethodGet, "/api/gm/players", "", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("缺少令牌返回 %d", rec.Code)
	}
	if rec := controlRequest(panel, http.MethodGet, "/api/gm/players", "", "wrong"); rec.Code != http.StatusForbidden {
		t.Fatalf("错误令牌返回 %d", rec.Code)
	}
	call := func(method, path, payload string) adminPlayer {
		t.Helper()
		response := controlRequest(panel, method, path, payload, testAdminToken)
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
	bad := controlRequest(panel, http.MethodPost, "/api/gm/actions", `{"player":1,"action":"move","map":"3","x":9,"y":2}`, testAdminToken)
	if bad.Code != http.StatusBadRequest || player.CurrX != 0 {
		t.Fatal("不可通行的坐标改变了角色位置")
	}
}

// TestAdminControlReloadConfig 验证玩法倍率与刷怪配置热重载。
func TestAdminControlReloadConfig(t *testing.T) {
	configDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(configDir, "monsters"), 0755); err != nil {
		t.Fatal(err)
	}
	spawnPath := filepath.Join(configDir, gmconfig.SpawnFile)
	if err := os.WriteFile(spawnPath, []byte(`{"spawns":[
		{"mapName":"0","name":"鹿","count":2,"interval":10,"x":4,"y":4,"range":3}
	]}`), 0644); err != nil {
		t.Fatal(err)
	}
	maps := NewMapManager("")
	maps.maps["0"] = newTestEnv(10, 10)
	_, server := newTestPlayer()
	engine := NewUserEngine(nil, maps)
	engine.Config = DefaultConfig()
	engine.monGenPath = spawnPath
	def := &MonsterDef{Name: "鹿", Race: 52, HP: 20}
	engine.MonsterDB = &MonsterDB{byName: map[string]*MonsterDef{def.Name: def}}
	engine.LoadMonGen()
	engine.Config.Game.ZenLimit = 1000
	engine.processMonsterSpawns(server, 1)
	entry := engine.MonGenList[0]
	if len(entry.LiveList) != 10 {
		t.Fatalf("修改前的刷新点存量为 %d", len(entry.LiveList))
	}
	panel := startTestAdminControl(t, configDir, engine, server)

	want := gmconfig.GameplayRates{
		SpawnMultiplier: 3, LowExpLevel: 32, LowExpMultiplier: 60,
		MidExpLevel: 60, MidExpMultiplier: 30, HighExpLevel: 80, HighExpMultiplier: 10,
		ExpMultiplier: 2, DropMultiplier: 7,
		MoveSpeed: 200, AttackSpeed: 50, MagicSpeed: 25, TaoistSpeed: 200,
	}
	body, _ := json.Marshal(want)
	if err := os.WriteFile(filepath.Join(configDir, gmconfig.GameplayRatesFile), body, 0644); err != nil {
		t.Fatal(err)
	}
	if rec := controlRequest(panel, http.MethodPost, "/api/reload/gameplay", "", testAdminToken); rec.Code != http.StatusOK {
		t.Fatalf("重载玩法配置返回 %d %s", rec.Code, rec.Body)
	}
	if engine.Config.getGameplayRates() != want {
		t.Fatalf("在线倍率未更新：%+v", engine.Config.getGameplayRates())
	}
	if cfg := engine.Config; cfg.GetWalkInterval() != 300 || cfg.GetRunInterval() != 300 ||
		cfg.GetHitIntervalTime() != 2800 || cfg.playerSpellInterval(1) != 2400 || cfg.playerSpellInterval(2) != 300 {
		t.Fatalf("速度配置未按新倍率生效：%d %d %d %d %d", cfg.GetWalkInterval(), cfg.GetRunInterval(),
			cfg.GetHitIntervalTime(), cfg.playerSpellInterval(1), cfg.playerSpellInterval(2))
	}
	if err := os.WriteFile(filepath.Join(configDir, gmconfig.GameplayRatesFile), []byte(`{"spawnMultiplier":0}`), 0644); err != nil {
		t.Fatal(err)
	}
	if rec := controlRequest(panel, http.MethodPost, "/api/reload/gameplay", "", testAdminToken); rec.Code != http.StatusInternalServerError {
		t.Fatalf("无效玩法配置返回 %d", rec.Code)
	}
	if engine.Config.getGameplayRates() != want {
		t.Fatal("无效配置覆盖了在线倍率")
	}

	updated := `{"spawns":[{"mapName":"0","name":"鹿","count":4,"interval":1,"x":4,"y":4,"range":3}]}`
	if err := os.WriteFile(spawnPath, []byte(updated), 0644); err != nil {
		t.Fatal(err)
	}
	if rec := controlRequest(panel, http.MethodPost, "/api/reload/spawns", "", testAdminToken); rec.Code != http.StatusOK {
		t.Fatalf("重载刷怪配置返回 %d %s", rec.Code, rec.Body)
	}
	if live := engine.MonGenList[0]; live.Count != 4 || live.ZenTime != 60000 ||
		len(live.LiveList) != 10 || live.LiveList[0] != entry.LiveList[0] {
		t.Fatalf("在线刷新点状态错误：%+v", live)
	}
	if err := os.WriteFile(spawnPath, []byte(`{`), 0644); err != nil {
		t.Fatal(err)
	}
	if rec := controlRequest(panel, http.MethodPost, "/api/reload/spawns", "", testAdminToken); rec.Code != http.StatusInternalServerError {
		t.Fatalf("无效刷怪配置返回 %d", rec.Code)
	}
	if got := engine.MonGenList[0].Count; got != 4 {
		t.Fatalf("无效配置覆盖了在线刷新点：%d", got)
	}
}

func TestAdminExtendedOpsAndReloads(t *testing.T) {
	configDir := t.TempDir()
	env := newTestEnv(10, 10)
	env.Name = "0"
	maps := NewMapManager("")
	maps.maps["0"] = env
	engine := NewUserEngine(nil, maps)
	engine.Config = &ServerConfig{}
	engine.ItemDB = newTestItemDB(ItemDef{Idx: 1, Name: "裁决之杖", StdMode: 5, Price: 1000})
	engine.MagicDB = &MagicDB{
		byID:   map[int]*MagicDef{26: {MagID: 26, MagName: "烈火剑法", Job: 0}},
		byName: map[string]*MagicDef{"烈火剑法": {MagID: 26, MagName: "烈火剑法", Job: 0}},
	}
	engine.Castle = NewCastleObject(*DefaultCastleConfig())

	p, server := newTestPlayer()
	p.ID = 77
	p.Name = "测试勇士"
	p.Engine = engine
	p.ItemDB = engine.ItemDB
	p.MagicDB = engine.MagicDB
	p.envir = env
	p.MapName = "0"
	p.WAbil.Level = 10
	engine.AddPlayer(p)

	panel := startTestAdminControl(t, configDir, engine, server)

	// 1. 调等级与授予技能
	if rec := controlRequest(panel, http.MethodPost, "/api/gm/actions", `{"action":"set-level","player":77,"amount":45}`, testAdminToken); rec.Code != http.StatusOK {
		t.Fatalf("set-level 失败：%d %s", rec.Code, rec.Body)
	}
	if p.WAbil.Level != 45 {
		t.Fatalf("等级期望 45，实际 %d", p.WAbil.Level)
	}
	if rec := controlRequest(panel, http.MethodPost, "/api/gm/actions", `{"action":"set-skill","player":77,"item":"烈火剑法","amount":3}`, testAdminToken); rec.Code != http.StatusOK {
		t.Fatalf("set-skill 失败：%d %s", rec.Code, rec.Body)
	}
	if pm := p.findMagic(26); pm == nil || pm.Level != 3 {
		t.Fatalf("技能未授予或等级不对：%+v", pm)
	}

	// 2. 全服公告、封禁/解封与沙巴克攻城
	if rec := controlRequest(panel, http.MethodPost, "/api/gm/actions", `{"action":"broadcast","message":"系统维护通知"}`, testAdminToken); rec.Code != http.StatusOK {
		t.Fatalf("broadcast 失败：%d %s", rec.Code, rec.Body)
	}
	if rec := controlRequest(panel, http.MethodPost, "/api/gm/actions", `{"action":"ban-char","target":"外挂号","permanent":false}`, testAdminToken); rec.Code != http.StatusOK {
		t.Fatalf("ban-char 失败：%d %s", rec.Code, rec.Body)
	}
	if rec := controlRequest(panel, http.MethodPost, "/api/gm/actions", `{"action":"castle-start-war"}`, testAdminToken); rec.Code != http.StatusOK || !engine.Castle.IsAtWar() {
		t.Fatalf("castle-start-war 失败：%d %s", rec.Code, rec.Body)
	}
	if rec := controlRequest(panel, http.MethodGet, "/api/gm/ops", "", testAdminToken); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "外挂号") {
		t.Fatalf("GET /api/gm/ops 异常：%d %s", rec.Code, rec.Body)
	}
	if rec := controlRequest(panel, http.MethodPost, "/api/gm/actions", `{"action":"unban-char","target":"外挂号"}`, testAdminToken); rec.Code != http.StatusOK {
		t.Fatalf("unban-char 失败：%d %s", rec.Code, rec.Body)
	}
	if rec := controlRequest(panel, http.MethodPost, "/api/gm/actions", `{"action":"castle-end-war"}`, testAdminToken); rec.Code != http.StatusOK || engine.Castle.IsAtWar() {
		t.Fatalf("castle-end-war 失败：%d %s", rec.Code, rec.Body)
	}

	// 3. 经验表热重载生效
	if err := os.WriteFile(filepath.Join(configDir, "exp_table.jsonc"), []byte(`{"levels":{"Level45":123456}}`), 0644); err != nil {
		t.Fatal(err)
	}
	if rec := controlRequest(panel, http.MethodPost, "/api/reload/server", "", testAdminToken); rec.Code != http.StatusOK {
		t.Fatalf("重载 /api/reload/server 失败：%d %s", rec.Code, rec.Body)
	}
	if got := p.GetMaxExp(); got != 123456 {
		t.Fatalf("经验表热重载未生效：GetMaxExp=%d want=123456", got)
	}

	// 4. NPC 与商店货架热重载生效
	if err := os.MkdirAll(filepath.Join(configDir, "npcs", "merchant_scripts"), 0755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(configDir, "npcs", "npc_list.jsonc"), []byte(`{"npcs":[]}`), 0644)
	_ = os.WriteFile(filepath.Join(configDir, "npcs", "merchant_list.jsonc"), []byte(`{"merchants":[{"id":"shop1","mapName":"0","x":3,"y":3,"name":"神兵店","body":1}]}`), 0644)
	_ = os.WriteFile(filepath.Join(configDir, "npcs", "merchant_scripts", "shop1-0.txt"), []byte("(@buy @sell)\n%100\n+5\n[@main]\n欢迎\\\n<买/@buy>\n[goods]\n裁决之杖 3 1\n"), 0644)
	if rec := controlRequest(panel, http.MethodPost, "/api/reload/npcs", "", testAdminToken); rec.Code != http.StatusOK {
		t.Fatalf("重载 /api/reload/npcs 失败：%d %s", rec.Code, rec.Body)
	}
	foundShop := false
	for _, npc := range engine.Npcs {
		if npc.IsMerchant && npc.Name == "神兵店" && npc.GoodsList["裁决之杖"] != nil && len(npc.GoodsList["裁决之杖"].Items) == 3 {
			foundShop = true
		}
	}
	if !foundShop {
		t.Fatal("热重载 NPC 后未找到新商人或未同步裁决之杖库存")
	}
}

// TestReloadItemDBRefreshesOnlinePlayers 验证物品表热重载后，在线玩家立即拿到新物品定义，
// 避免 GM 面板新建装备在客户端因缺少定义而显示为 Item / 错误图标。
func TestReloadItemDBRefreshesOnlinePlayers(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "items"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "items", "std_items.jsonc"),
		[]byte(`{"items":[{"idx":1,"name":"木剑","stdMode":5},{"idx":751,"name":"自定义神兵","stdMode":5,"looks":42,"duraMax":30000}]}`), 0644); err != nil {
		t.Fatal(err)
	}
	player, _ := newTestPlayer()
	player.ItemDB = newTestItemDB(ItemDef{Idx: 1, Name: "木剑", StdMode: 5})
	engine := &UserEngine{Config: &ServerConfig{}, PlayObjectList: map[int32]*PlayObject{player.ID: player}}
	if err := reloadItemDB(engine, nil, dir); err != nil {
		t.Fatalf("reloadItemDB 失败：%v", err)
	}
	if engine.ItemDB == nil || player.ItemDB != engine.ItemDB {
		t.Fatal("在线玩家未切换到新物品库")
	}
	if def := player.ItemDB.GetByIdx(751); def == nil || def.Name != "自定义神兵" || def.Looks != 42 {
		t.Fatalf("新物品定义未生效：%+v", def)
	}
}
