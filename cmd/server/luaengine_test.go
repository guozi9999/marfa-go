package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/guozi9999/marfago/internal/gmconfig"
	"github.com/guozi9999/marfago/internal/mapformat"
	"github.com/guozi9999/marfago/internal/protocol"
)

func TestParseProbFraction(t *testing.T) {
	cases := []struct {
		in        string
		wantNum   int
		wantDenom int
	}{
		{"1/10", 1, 10},
		{"3/100", 3, 100},
		{"25%", 2500, 10000},
		{"0.5%", 50, 10000},
		{"1", 1, 1},
		{"bad", 0, 0},
		{"0/10", 0, 0},
	}
	for _, tc := range cases {
		n, d := parseProbFraction(tc.in)
		if n != tc.wantNum || d != tc.wantDenom {
			t.Errorf("parseProbFraction(%q) = (%d, %d), want (%d, %d)", tc.in, n, d, tc.wantNum, tc.wantDenom)
		}
	}
}

func TestDropTablePoolsAndScaleFlags(t *testing.T) {
	dir := t.TempDir()
	content := `{
		// 支持 M/N、百分比、显式倍率开关与权重掉落池
		"monster": "白野猪",
		"items": [
			{ "prob": "3/100", "name": "金币", "minCount": 100, "maxCount": 200 },
			{ "prob": "1/1", "name": "祝福油", "count": 2, "scaleWithRate": false, "broadcast": true }
		],
		"pools": [
			{
				"name": "武器必掉池",
				"prob": "100%",
				"rolls": 2,
				"entries": [
					{ "name": "裁决之杖", "weight": 10, "broadcast": true }
				]
			}
		]
	}`
	if err := os.WriteFile(filepath.Join(dir, "white_boar.jsonc"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	dt := LoadDropTables(dir)
	drops := dt.GetDrops("白野猪")
	if len(drops) != 2 {
		t.Fatalf("expected 2 drops, got %d", len(drops))
	}
	if drops[0].Num != 3 || drops[0].Chance != 100 || drops[0].MinCount != 100 || drops[0].Count != 200 {
		t.Fatalf("unexpected gold drop entry: %+v", drops[0])
	}
	if drops[1].ScaleWithRate == nil || *drops[1].ScaleWithRate || !drops[1].Broadcast || drops[1].Count != 2 {
		t.Fatalf("unexpected item drop entry: %+v", drops[1])
	}

	pools := dt.GetPools("白野猪")
	if len(pools) != 1 || pools[0].Rolls != 2 || len(pools[0].Entries) != 1 {
		t.Fatalf("unexpected drop pools: %+v", pools)
	}

	// 验证掉落池落地
	env := newTestWalkableEnv("3", 20, 20)
	items := &ItemDB{
		byName: map[string]*ItemDef{
			"祝福油":  {Idx: 10, Name: "祝福油", StdMode: 3},
			"裁决之杖": {Idx: 11, Name: "裁决之杖", StdMode: 5, DuraMax: 30000},
		},
		byIdx: map[int]*ItemDef{
			10: {Idx: 10, Name: "祝福油", StdMode: 3},
			11: {Idx: 11, Name: "裁决之杖", StdMode: 5, DuraMax: 30000},
		},
	}
	mon := NewMonsterObject("白野猪", 1001, 81, 0, 0, 1000, 1000, 1000, 500)
	mon.CurrX, mon.CurrY, mon.envir = 10, 10, env
	cfg := &ServerConfig{}
	e := &UserEngine{DropTables: dt, ItemDB: items, Config: cfg, nextItemID: 1}
	mon.DropLootForEngine(e, nil)

	counts := map[string]int{}
	for _, gi := range env.GroundItems {
		counts[gi.Name]++
	}
	if counts["祝福油"] != 2 {
		t.Fatalf("expected 2 祝福油, got %d", counts["祝福油"])
	}
	if counts["裁决之杖"] != 2 {
		t.Fatalf("expected 2 裁决之杖 from pool, got %d", counts["裁决之杖"])
	}
}

func TestMonsterDefConfigOverrides(t *testing.T) {
	e := &UserEngine{Config: &ServerConfig{}}
	def := &MonsterDef{
		Name:           "烈焰教主",
		Race:           81,
		HP:             5000,
		AI:             "fireball",
		Script:         "boss_flame_ai",
		DropMultiplier: 3,
		AnnounceSpawn:  "BOSS {name} 出现在 {map}({x},{y})",
		AnnounceKill:   "{killer} 击杀了 {name}",
	}
	mon := NewMonsterObject(def.Name, 2001, byte(def.Race), 0, 0, def.HP, 1000, 1000, 100)
	mon.MapName, mon.CurrX, mon.CurrY = "3", 12, 34
	e.initMonsterFromDef(mon, def, 1000)

	if mon.AIBehavior != AIFireball {
		t.Fatalf("expected AI override AIFireball (%d), got %d", AIFireball, mon.AIBehavior)
	}
	if mon.Script != "boss_flame_ai" || mon.DropMultiplier != 3 || mon.AnnounceKill != "{killer} 击杀了 {name}" {
		t.Fatalf("unexpected monster config fields: script=%q dropMult=%d kill=%q", mon.Script, mon.DropMultiplier, mon.AnnounceKill)
	}
	if got := formatMonsterAnnounce(def.AnnounceSpawn, mon, ""); got != "BOSS 烈焰教主 出现在 3(12,34)" {
		t.Fatalf("unexpected formatted announce: %q", got)
	}
}

func TestLoadTeleportConfigOverridesAndReset(t *testing.T) {
	t.Cleanup(ResetTeleportConfig)
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "gameplay"), 0755); err != nil {
		t.Fatal(err)
	}
	cfgText := `{
		"standardFee": 500,
		"deepDungeonFee": 8888,
		"towns": [
			{ "name": "新手村", "map": "0", "x": 100, "y": 100 }
		],
		"presets": {
			"basic": ["d001", "XYWK"]
		},
		"deepDungeons": [
			{ "id": "D003", "title": "测试顶层" }
		],
		"extraTitles": { "d999": "测试地图" }
	}`
	if err := os.WriteFile(filepath.Join(dir, "gameplay", "teleports.jsonc"), []byte(cfgText), 0644); err != nil {
		t.Fatal(err)
	}
	if err := LoadTeleportConfig(dir); err != nil {
		t.Fatalf("LoadTeleportConfig failed: %v", err)
	}
	if activeStandardTeleportFee != 500 || activeDeepDungeonFee != 8888 {
		t.Fatalf("expected fees 500/8888, got %d/%d", activeStandardTeleportFee, activeDeepDungeonFee)
	}
	if len(townTeleports) != 1 || townTeleports[0].name != "新手村" {
		t.Fatalf("unexpected townTeleports: %+v", townTeleports)
	}
	if pos, ok := teleportPresetIndex["xywk"]; !ok || pos.regionKey != "basic" || pos.order != 1 {
		t.Fatalf("unexpected preset index: %+v", pos)
	}
	if deepDungeonTitles["d003"] != "测试顶层" || deepDungeonRank["d003"] != 0 {
		t.Fatalf("unexpected deep dungeon config: %v %v", deepDungeonTitles, deepDungeonRank)
	}
	if extraTeleportMapTitles["d999"] != "测试地图" {
		t.Fatalf("unexpected extra title: %v", extraTeleportMapTitles)
	}
	ResetTeleportConfig()
	if activeStandardTeleportFee != standardTeleportFee || len(townTeleports) != len(defaultTownTeleports) {
		t.Fatalf("ResetTeleportConfig did not restore defaults")
	}
	if len(teleportRegionPresets) != len(defaultTeleportRegionPresets) {
		t.Fatalf("ResetTeleportConfig did not restore presets")
	}
	if deepDungeonTitles["d003"] != "兽人古墓三层" || deepDungeonRank["d003"] != 0 {
		t.Fatalf("ResetTeleportConfig did not restore deep dungeons")
	}
	if len(extraTeleportMapTitles) != len(defaultExtraTeleportMapTitles) {
		t.Fatalf("ResetTeleportConfig did not restore extra titles")
	}
}

func TestLuaEngineSandboxTimeoutAndAtomicReload(t *testing.T) {
	scriptsDir := t.TempDir()
	goodScript := `
		assert(io == nil, "io must be blocked")
		assert(os == nil, "os must be blocked")
		assert(dofile == nil, "dofile must be blocked")
		function on_monster_kill(player, monster, exp)
			return exp * 2
		end
	`
	scriptPath := filepath.Join(scriptsDir, "01_test.lua")
	if err := os.WriteFile(scriptPath, []byte(goodScript), 0644); err != nil {
		t.Fatal(err)
	}

	le, err := NewLuaEngine(scriptsDir, nil)
	if err != nil {
		t.Fatalf("NewLuaEngine failed: %v", err)
	}
	defer le.Close()

	if got := le.OnMonsterKill(nil, nil, nil, 100); got != 200 {
		t.Fatalf("expected doubled exp 200, got %d", got)
	}

	// 写入语法错误脚本：Reload 应报错但保留旧虚拟机继续正常工作
	if err := os.WriteFile(scriptPath, []byte(`function broken( end`), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := le.Reload(); err == nil {
		t.Fatal("expected Reload error for broken script")
	}
	if got := le.OnMonsterKill(nil, nil, nil, 100); got != 200 {
		t.Fatalf("old Lua state should remain active after failed reload, got %d", got)
	}

	// 死循环超时保护：不能阻塞主线程
	if err := os.WriteFile(scriptPath, []byte(`function on_monster_kill(p, m, exp) while true do end end`), 0644); err != nil {
		t.Fatal(err)
	}
	le.timeout = 20 * time.Millisecond
	if _, err := le.Reload(); err != nil {
		t.Fatalf("reload loop script failed: %v", err)
	}
	start := time.Now()
	if got := le.OnMonsterKill(nil, nil, nil, 123); got != 123 {
		t.Fatalf("expected original exp 123 on timeout, got %d", got)
	}
	if time.Since(start) > 500*time.Millisecond {
		t.Fatalf("timeout protection took too long: %v", time.Since(start))
	}
}

func TestLuaGameplayHooksDropUseItemAndBossAI(t *testing.T) {
	scriptsDir := t.TempDir()
	script := `
		-- 掉落钩子：统计保底计数、清空旧掉落并从权重池追加必掉物
		on("monster_drop", function(player, monster, ctx)
			local kills = world.inc_var("boss_kills", 1)
			ctx:clear()
			ctx:add_gold(500)
			ctx:add_pool({
				{ item = "裁决之杖", weight = 10, broadcast = true }
			}, 1)
			if kills >= 1 then
				ctx:add_item("祝福油", 1)
			end
		end)

		-- 自定义物品使用钩子：礼包发金币+道具；无限石返回 "keep" 不消耗
		on("use_item", function(player, item)
			if item.name == "新手礼包" then
				player:add_gold(1000)
				player:give_item("祝福油", 1)
				return true
			elseif item.name == "神石" then
				player:add_gold(50)
				return "keep"
			end
			return false
		end)

		-- Boss 专属 AI 钩子：血量 <= 50% 触发一次狂暴加速与召唤
		function boss_enrage(monster, target, dist, now)
			if monster.hp_percent <= 50 and monster:get_var("enraged") == nil then
				monster:set_var("enraged", "1")
				monster:set_speed(400, 500)
				monster:heal(200)
				monster:spawn_minion("稻草人", 2)
				return true
			end
			return false
		end
	`
	if err := os.WriteFile(filepath.Join(scriptsDir, "gameplay.lua"), []byte(script), 0644); err != nil {
		t.Fatal(err)
	}

	env := newTestWalkableEnv("3", 20, 20)
	mapMgr := &MapManager{maps: map[string]*Environment{"3": env}}
	items := &ItemDB{
		byName: map[string]*ItemDef{
			"裁决之杖": {Idx: 1, Name: "裁决之杖", StdMode: 5, DuraMax: 30000},
			"祝福油":  {Idx: 2, Name: "祝福油", StdMode: 3},
			"新手礼包": {Idx: 3, Name: "新手礼包", StdMode: 2},
			"神石":   {Idx: 4, Name: "神石", StdMode: 2},
		},
		byIdx: map[int]*ItemDef{
			1: {Idx: 1, Name: "裁决之杖", StdMode: 5, DuraMax: 30000},
			2: {Idx: 2, Name: "祝福油", StdMode: 3},
			3: {Idx: 3, Name: "新手礼包", StdMode: 2},
			4: {Idx: 4, Name: "神石", StdMode: 2},
		},
	}
	monDB := &MonsterDB{
		byName: map[string]*MonsterDef{
			"稻草人": {Name: "稻草人", Race: 81, HP: 50, DC: 5, DCMax: 8},
		},
	}

	e := NewUserEngine(nil, mapMgr)
	e.Config = &ServerConfig{}
	e.ItemDB = items
	e.MonsterDB = monDB
	e.DropTables = &DropTable{tables: map[string][]DropEntry{
		"白野猪": {{ItemName: "旧物品", Chance: 1, Count: 1}},
	}}

	le, err := NewLuaEngine(scriptsDir, e)
	if err != nil {
		t.Fatalf("NewLuaEngine failed: %v", err)
	}
	defer le.Close()
	e.AttachLua(le)

	// 1. 验证掉落钩子
	boss := NewMonsterObject("白野猪", 3001, 81, 0, 0, 1000, 1200, 1500, 500)
	boss.MapName, boss.CurrX, boss.CurrY, boss.envir = "3", 10, 10, env
	boss.Script = "boss_enrage"
	boss.WAbil.HP = 400
	boss.DropLootForEngine(e, nil)

	gotItems := map[string]int{}
	for _, gi := range env.GroundItems {
		gotItems[gi.Name]++
	}
	if gotItems["旧物品"] != 0 || gotItems["裁决之杖"] != 1 || gotItems["祝福油"] != 1 || gotItems["金币"] != 1 {
		t.Fatalf("unexpected lua drops: %+v", gotItems)
	}

	// 2. 验证使用物品钩子
	p := &PlayObject{
		BaseObject: NewBaseObject("测试勇士", 10),
		Engine:     e,
		ItemDB:     items,
	}
	p.MapName = "3"
	gift := &protocol.UserItem{MakeIndex: 100, WIndex: 3}
	handled, keep := le.OnUseItem(nil, p, gift, items.byIdx[3])
	if !handled || keep || p.Gold != 1000 || len(p.ItemList) != 1 {
		t.Fatalf("unexpected gift hook result: handled=%v keep=%v gold=%d bag=%d", handled, keep, p.Gold, len(p.ItemList))
	}
	stone := &protocol.UserItem{MakeIndex: 101, WIndex: 4}
	handled, keep = le.OnUseItem(nil, p, stone, items.byIdx[4])
	if !handled || !keep || p.Gold != 1050 {
		t.Fatalf("unexpected keep-stone hook result: handled=%v keep=%v gold=%d", handled, keep, p.Gold)
	}

	// 3. 验证 Boss AI 钩子（只触发一次阶段狂暴+回血+招小怪）
	if !le.OnMonsterAI(nil, boss, p, 3, 2000) {
		t.Fatal("expected boss_enrage to handle first tick at 40% HP")
	}
	if boss.WalkSpeed != 400 || boss.AttackSpeed != 500 || boss.WAbil.HP != 600 {
		t.Fatalf("unexpected boss state after enrage: walk=%d atk=%d hp=%d", boss.WalkSpeed, boss.AttackSpeed, boss.WAbil.HP)
	}
	if len(e.Monsters) != 2 {
		t.Fatalf("expected 2 spawned minions, got %d", len(e.Monsters))
	}
	if le.OnMonsterAI(nil, boss, p, 3, 3000) {
		t.Fatal("expected boss_enrage to fall through on second tick")
	}
}

func TestAdminReloadEndpoints(t *testing.T) {
	t.Cleanup(ResetTeleportConfig)
	configDir := t.TempDir()
	for _, sub := range []string{"monsters/mon_items", "items", "gameplay", "scripts"} {
		if err := os.MkdirAll(filepath.Join(configDir, sub), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(configDir, "monsters", "monster_db.jsonc"), []byte(`{"monsters":[{"name":"测试怪","race":81,"hp":999,"ai":"ranged"}]}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "items", "std_items.jsonc"), []byte(`{"items":[{"idx":1,"name":"测试剑","stdMode":5}]}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "monsters", "mon_items", "test.jsonc"), []byte(`{"monster":"测试怪","items":[{"prob":"1/1","name":"测试剑","count":1}]}`), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "scripts", "hook.lua"), []byte(`function on_monster_kill(p, m, exp) return exp + 50 end`), 0644); err != nil {
		t.Fatal(err)
	}

	engine := NewUserEngine(nil, nil)
	engine.Config = &ServerConfig{}
	engine.configDir = configDir
	engine.scriptsDir = filepath.Join(configDir, "scripts")
	engine.dropTablesDir = filepath.Join(configDir, "monsters", "mon_items")
	engine.monsterDBPath = filepath.Join(configDir, "monsters", "monster_db.jsonc")
	engine.itemDBPath = filepath.Join(configDir, "items", "std_items.jsonc")

	jobs := make(chan adminJob, 4)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for job := range jobs {
			job.run(engine, nil)
		}
	}()
	defer func() {
		close(jobs)
		<-done
		if engine.Lua != nil {
			engine.Lua.Close()
		}
	}()

	const tok = "secret-reload-token"
	handler := newAdminControl(configDir, tok, jobs)

	for _, path := range []string{"/api/reload/drops", "/api/reload/monsters", "/api/reload/items", "/api/reload/teleports", "/api/reload/scripts", "/api/reload/all"} {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.Header.Set(gmconfig.AdminTokenHeader, tok)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST %s returned %d: %s", path, rec.Code, rec.Body.String())
		}
		var resp map[string]bool
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || !resp["ok"] {
			t.Fatalf("POST %s unexpected body: %s", path, rec.Body.String())
		}
	}

	if engine.MonsterDB == nil || engine.MonsterDB.GetByName("测试怪") == nil {
		t.Fatal("expected MonsterDB to reload 测试怪")
	}
	if engine.ItemDB == nil || engine.ItemDB.GetByName("测试剑") == nil {
		t.Fatal("expected ItemDB to reload 测试剑")
	}
	if engine.Lua == nil || engine.Lua.OnMonsterKill(nil, nil, nil, 10) != 60 {
		t.Fatal("expected Lua script to be active after reload")
	}
}

func newTestWalkableEnv(name string, w, h int) *Environment {
	md := &mapformat.MapData{
		Width:     w,
		Height:    h,
		Cells:     make([]mapformat.Cell, w*h),
		CellInfos: make([]mapformat.CellInfo, w*h),
	}
	return NewEnvironment(name, md)
}
