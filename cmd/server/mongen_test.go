// 本文件验证怪物刷新配置和刷新结果。
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guozi9999/marfago/internal/netserver"
	"github.com/guozi9999/marfago/internal/protocol"
)

// TestMonsterVisibleName 验证协议展示名去掉数字，同时保留配置名和玩家名。
func TestMonsterVisibleName(t *testing.T) {
	p := &PlayObject{}
	monster := NewMonsterObject("白野猪10", 2, 81, 19, 112, 2000, 1000, 1500, 3600)
	_, body := p.newVisibleEntryMsg(monster)
	if !strings.HasSuffix(body, protocol.EncodeString("白野猪")) || monster.Name != "白野猪10" {
		t.Fatalf("展示名或配置名错误，配置名=%q", monster.Name)
	}
	player := &PlayObject{BaseObject: NewBaseObject("玩家10", 3)}
	_, body = p.newVisibleEntryMsg(player)
	if !strings.HasSuffix(body, protocol.EncodeString("玩家10")) {
		t.Fatal("玩家名字末尾的数字应保留")
	}
}

// TestZumaKingAwakens 验证教主生成时同步石像状态，玩家靠近两格后只解封一次。
func TestZumaKingAwakens(t *testing.T) {
	env := newTestEnv(30, 40)
	env.Name = "d515"
	maps := NewMapManager("")
	maps.maps[env.Name] = env
	engine := NewUserEngine(nil, maps)
	def := &MonsterDef{Name: "祖玛教主", Race: 102, RaceImg: 49, Appr: 63, HP: 12000}
	engine.MonsterDB = &MonsterDB{byName: map[string]*MonsterDef{def.Name: def}}
	entry := &MonGenEntry{MapName: env.Name, MonName: def.Name, X: 19, Y: 24}
	boss := engine.SpawnMonster(entry, nil, 1000)
	if boss == nil {
		t.Fatal("未生成祖玛教主")
	}
	player := newButchPlayer(env, 1, 19, 27)
	msg, body := player.newVisibleEntryMsg(boss)
	if msg.Ident != protocol.SMTurn || body != protocol.EncodeBuffer(player.encodeCharDesc(boss.Feature(), protocol.StateStoneMode))+protocol.EncodeString(boss.Name) {
		t.Fatal("进入视野时应同步祖玛教主的石像状态")
	}

	boss.Run(nil, 3000, engine)
	if !boss.StoneMode || boss.TargetID != 0 {
		t.Fatal("三格外的玩家不应唤醒教主")
	}
	env.RemoveObject(player.CurrX, player.CurrY, OS_MOVINGOBJECT, player)
	player.CurrX, player.CurrY = 17, 26
	env.AddObject(player.CurrX, player.CurrY, OS_MOVINGOBJECT, player)
	boss.Run(nil, 4000, engine)
	if boss.StoneMode || objectCharStatus(boss)&protocol.StateStoneMode != 0 {
		t.Fatal("玩家进入两格范围后应清除石像状态")
	}
	if msg, ok := player.GetMsg(); !ok || msg.Ident != RM_DIGUP || msg.SourceID != boss.ID {
		t.Fatalf("玩家应收到教主的解封消息，实际收到 %+v", msg)
	}
	boss.Run(nil, 5000, engine)
	if msg, ok := player.GetMsg(); ok && msg.Ident == RM_DIGUP {
		t.Fatal("已解封的教主不应重复发送解封消息")
	}
}

// TestStoneMonsterAwakensGroup 验证普通石像的两格触发和七格联动。
func TestStoneMonsterAwakensGroup(t *testing.T) {
	env := newTestEnv(32, 32)
	engine := NewUserEngine(nil, nil)
	trigger := placeNamedMonster(env, "祖玛雕像", 100, 101, 10, 10)
	linked := placeNamedMonster(env, "祖玛卫士", 101, 101, 17, 17)
	outside := placeNamedMonster(env, "封魔雕像", 102, 101, 18, 17)
	boss := placeNamedMonster(env, "封魔祖玛教主", 103, 102, 12, 10)
	for _, mon := range []*MonsterObject{trigger, linked, outside, boss} {
		engine.initMonsterFromDef(mon, &MonsterDef{Race: int(mon.Race), HP: 100}, 1000)
		if objectCharStatus(mon)&protocol.StateStoneMode == 0 {
			t.Fatalf("%s 出生时应同步石像状态", mon.Name)
		}
	}
	player := newButchPlayer(env, 1, 7, 10)

	trigger.Run(nil, 3000, engine)
	if !trigger.StoneMode || !linked.StoneMode {
		t.Fatal("三格外的玩家不应触发解封")
	}
	env.RemoveObject(player.CurrX, player.CurrY, OS_MOVINGOBJECT, player)
	player.CurrX, player.CurrY = 8, 10
	env.AddObject(8, 10, OS_MOVINGOBJECT, player)
	player.Hidden = true
	trigger.Run(nil, 4000, engine)
	if !trigger.StoneMode {
		t.Fatal("无反隐能力的石像不应被隐身玩家唤醒")
	}
	player.Hidden = false
	trigger.Run(nil, 5000, engine)
	if trigger.StoneMode || linked.StoneMode || !outside.StoneMode || !boss.StoneMode {
		t.Fatal("只应唤醒触发者与七格内的普通石像")
	}
	for _, mon := range []*MonsterObject{trigger, linked} {
		msg, ok := player.GetMsg()
		if !ok || msg.Ident != RM_DIGUP || msg.SourceID != mon.ID || objectCharStatus(mon)&protocol.StateStoneMode != 0 {
			t.Fatalf("%s 应清除石像状态并向视野内玩家发送解封消息，实际收到 %+v", mon.Name, msg)
		}
	}
	if msg, ok := player.GetMsg(); ok {
		t.Fatalf("收到额外的解封消息 %+v", msg)
	}
}

// TestStoneMonsterImmuneBeforeAwaken 验证石化伏击怪物未激活前不因玩家攻击、
// 火墙或绿毒掉血，解封后才正常受伤。
func TestStoneMonsterImmuneBeforeAwaken(t *testing.T) {
	env := newTestEnv(16, 16)
	engine := NewUserEngine(nil, nil)
	engine.Config = DefaultConfig()
	mon := placeNamedMonster(env, "祖玛卫士", 100, 101, 5, 5)
	engine.initMonsterFromDef(mon, &MonsterDef{Name: "祖玛卫士", Race: 101, HP: 1100}, 1000)
	if !mon.StoneMode || int(mon.WAbil.HP) != 1100 {
		t.Fatalf("石像初始状态错误: StoneMode=%v HP=%d", mon.StoneMode, mon.WAbil.HP)
	}
	player := newButchPlayer(env, 1, 8, 5)
	player.Engine = engine

	player.applyDamage(nil, mon.BaseObject, 300, protocol.StruckMelee)
	env.processFireDamage(nil, &MapEvent{X: 5, Y: 5, Damage: 200}, 2000)
	mon.StatusTimeArr[POISON_DECHEALTH] = 5
	mon.GreenPoisonDamage = 50
	mon.Run(nil, 2100, engine)
	if int(mon.WAbil.HP) != 1100 || mon.Death || !mon.StoneMode {
		t.Fatalf("未激活石像不应掉血: HP=%d Death=%v StoneMode=%v", mon.WAbil.HP, mon.Death, mon.StoneMode)
	}

	mon.meltStone()
	player.applyDamage(nil, mon.BaseObject, 300, protocol.StruckMelee)
	if int(mon.WAbil.HP) != 800 {
		t.Fatalf("解封后的怪物应正常受伤: HP=%d", mon.WAbil.HP)
	}
}

// mon_gen.jsonc 的 interval 单位是分钟（Delphi LocalDB.pas:1237
// dwZenTime := Str_ToInt(sData,-1)*60*1000），防止再被误按秒解释。
func TestMonGenIntervalIsMinutes(t *testing.T) {
	dir := t.TempDir()
	content := `{
  "spawns": [
    {"mapName": "0", "x": 100, "y": 100, "name": "鸡", "range": 5, "count": 3, "interval": 10},
    {"mapName": "0", "x": 200, "y": 200, "name": "鹿", "range": 5, "count": 2, "interval": 0}
  ]
}`
	path := filepath.Join(dir, "mon_gen.jsonc")
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	e := &UserEngine{monGenPath: path} // mapMgr 为 nil 时不过滤地图
	if !e.loadMonGenFromFile() {
		t.Fatal("loadMonGenFromFile 失败")
	}
	if len(e.MonGenList) != 2 {
		t.Fatalf("期望 2 个刷新点，实际 %d", len(e.MonGenList))
	}
	if got := e.MonGenList[0].ZenTime; got != 10*60*1000 {
		t.Errorf("interval=10 分钟应为 600000ms，实际 %d", got)
	}
	// interval<=0 回退默认 10 分钟
	if got := e.MonGenList[1].ZenTime; got != 10*60*1000 {
		t.Errorf("interval=0 应回退默认 10 分钟，实际 %d", got)
	}
}

// TestMonsterSpawnRefill 验证一次轮询可以刷新多个地图，且死亡后按间隔补怪。
func TestMonsterSpawnRefill(t *testing.T) {
	maps := NewMapManager("")
	for _, name := range []string{"a", "b"} {
		env := newTestEnv(5, 5)
		env.Name = name
		maps.maps[name] = env
	}
	engine := NewUserEngine(nil, maps)
	definition := &MonsterDef{Name: "鹿", Race: 51, RaceImg: 11, Appr: 162, HP: 20}
	engine.Config = DefaultConfig()
	rates := defaultGameplayRates()
	rates.SpawnMultiplier = 3
	engine.Config.gameplay.Store(&rates)
	engine.MonsterDB = &MonsterDB{byName: map[string]*MonsterDef{definition.Name: definition}}
	engine.MonGenList = []MonGenEntry{
		{MapName: "a", MonName: "鹿", Count: 2, X: 2, Y: 2, Range: 2, ZenTime: 60000},
		{MapName: "b", MonName: "鹿", Count: 1, X: 1, Y: 1, ZenTime: 60000},
	}
	engine.processMonsterSpawns(nil, 1)
	if len(engine.MonGenList[0].LiveList) != 6 || len(engine.MonGenList[1].LiveList) != 1 {
		t.Fatalf("首轮应生成 6 只范围怪和 1 只定点怪，实际为 %d 和 %d", len(engine.MonGenList[0].LiveList), len(engine.MonGenList[1].LiveList))
	}
	entry := &engine.MonGenList[0]
	dead := entry.LiveList[0]
	dead.Death = true
	engine.processMonsterSpawns(nil, 60000)
	if len(engine.Monsters) != 7 {
		t.Fatal("重生间隔到期前提前刷新")
	}
	engine.processMonsterSpawns(nil, 60001)
	if len(engine.Monsters) != 8 || len(entry.LiveList) != 6 || entry.LiveList[5].ID == dead.ID {
		t.Fatal("重生间隔到期后没有正确补怪")
	}
}

// TestMonsterProcessingResumesAtCursor 验证续跑和回收时不会跳过换入的怪物。
func TestMonsterProcessingResumesAtCursor(t *testing.T) {
	engine := NewUserEngine(nil, NewMapManager(""))
	engine.NoMonGen = true
	first := NewMonsterObject("首只", 1, 0, 0, 0, 100, 1000, 1500, 0)
	expired := NewMonsterObject("已过期", 2, 0, 0, 0, 100, 1000, 1500, 0)
	last := NewMonsterObject("末尾", 3, 0, 0, 0, 100, 1000, 1500, 0)
	first.AIBehavior, last.AIBehavior = AISoccerBall, AISoccerBall
	expired.Ghost, expired.ghostTick = true, 1
	engine.Monsters = []*MonsterObject{first, expired, last}
	engine.currMonster = 1
	server := &netserver.TCPServer{}
	const now = int64(400000)

	engine.ProcessMonsters(server, now)
	if first.runTick != 0 || last.runTick != now || len(engine.Monsters) != 2 || engine.currMonster != 0 {
		t.Fatalf("应从游标续跑并回收已过期对象，首只=%d，末尾=%d，数量=%d，游标=%d", first.runTick, last.runTick, len(engine.Monsters), engine.currMonster)
	}
	engine.ProcessMonsters(server, now+1)
	if first.runTick != now+1 || last.runTick != now {
		t.Fatal("下一轮应从头开始，怪物 AI 冷却仍需生效")
	}
}

// TestMonsterProcessingPrioritizesVisibleActors 验证视野内的怪物可以先于全局游标执行。
func TestMonsterProcessingPrioritizesVisibleActors(t *testing.T) {
	env := newTestEnv(40, 40)
	engine := NewUserEngine(nil, NewMapManager(""))
	engine.NoMonGen = true
	player := newButchPlayer(env, 1, 5, 5)
	engine.AddPlayer(player)
	nearby := placeMonster(env, 2, 6, 5)
	distant := placeMonster(env, 3, 30, 30)
	current := placeMonster(env, 4, 29, 30)
	nearby.AIBehavior, distant.AIBehavior, current.AIBehavior = AISoccerBall, AISoccerBall, AISoccerBall
	engine.Monsters = []*MonsterObject{nearby, distant, current}
	engine.currMonster = 2
	const now = int64(1000)

	engine.ProcessMonsters(&netserver.TCPServer{}, now)
	if nearby.runTick != now || distant.runTick != 0 || current.runTick != now {
		t.Fatalf("视野内怪物=%d，远处怪物=%d，游标处怪物=%d", nearby.runTick, distant.runTick, current.runTick)
	}
}

// TestSpawnedMonsterAttacksAcrossMapNameCasing 验证同一地图中的玩家可被主动追击和攻击。
func TestSpawnedMonsterAttacksAcrossMapNameCasing(t *testing.T) {
	env := newTestEnv(20, 20)
	env.Name = "d601"
	maps := NewMapManager("")
	maps.maps[env.Name] = env
	engine := NewUserEngine(nil, maps)
	engine.NoMonGen = true
	engine.Config = &ServerConfig{}

	player, server := newTestPlayer()
	player.Engine, player.envir, player.MapName = engine, env, env.Name
	player.CurrX, player.CurrY = 7, 5
	player.SpeedPoint = 1
	player.WAbil.HP, player.WAbil.MaxHP = 100, 100
	env.AddObject(player.CurrX, player.CurrY, OS_MOVINGOBJECT, player)
	engine.AddPlayer(player)

	def := &MonsterDef{Name: "主动怪", Race: 81, HP: 100, Hit: 1, DC: 10, DCMax: 10}
	engine.MonsterDB = &MonsterDB{byName: map[string]*MonsterDef{def.Name: def}}
	const spawnTick int64 = 10_000
	monster := engine.SpawnMonster(&MonGenEntry{MapName: "D601", MonName: def.Name, X: 5, Y: 5}, server, spawnTick)
	if monster == nil {
		t.Fatal("未生成怪物")
	}

	now := spawnTick + max(engine.Config.GetSearchNoTarget()+1, monster.WalkSpeed)
	engine.ProcessMonsters(server, now)
	if monster.TargetID != player.ID || monster.CurrX != 6 {
		t.Fatalf("怪物应主动追击同图玩家，目标=%d，坐标=(%d,%d)", monster.TargetID, monster.CurrX, monster.CurrY)
	}
	engine.ProcessMonsters(server, now+monster.AttackSpeed)
	if player.WAbil.HP != 90 {
		t.Fatalf("怪物应主动命中同图玩家，玩家生命值=%d", player.WAbil.HP)
	}
}

// TestConfiguredMonsterSpawns 使用实际地图和怪物库验证每个配表点都能生成正确的怪物。
func TestConfiguredMonsterSpawns(t *testing.T) {
	mapDir := os.Getenv("MIRGO_TEST_MAP_DIR")
	if mapDir == "" {
		t.Skip("需要 MIRGO_TEST_MAP_DIR 指定客户端地图目录")
	}
	maps := NewMapManager(mapDir)
	if err := maps.LoadAllMaps(); err != nil {
		t.Fatal(err)
	}
	configDir := filepath.Join("..", "..", "serverconfig")
	maps.InitRoutes(configDir)
	maps.InitMapFlags(configDir)
	configDir = filepath.Join(configDir, "monsters")
	engine := NewUserEngine(nil, maps)
	var err error
	engine.MonsterDB, err = LoadMonsterDB(filepath.Join(configDir, "monster_db.jsonc"))
	if err != nil {
		t.Fatal(err)
	}
	engine.monGenPath = filepath.Join(configDir, "mon_gen.jsonc")
	data, err := os.ReadFile(engine.monGenPath)
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		Spawns []monGenSpawn `json:"spawns"`
	}
	if err := parseJSONC(data, &raw); err != nil {
		t.Fatal(err)
	}
	engine.LoadMonGen()
	if len(engine.MonGenList) != len(raw.Spawns) {
		t.Fatalf("刷新表有 %d 个刷新点，加载了 %d 个", len(raw.Spawns), len(engine.MonGenList))
	}
	covered := make(map[string]bool)
	for i := range engine.MonGenList {
		entry := &engine.MonGenList[i]
		mon := engine.SpawnMonster(entry, nil, 1)
		if mon == nil {
			t.Errorf("%s (%d,%d) ±%d 无法刷新 %s", entry.MapName, entry.X, entry.Y, entry.Range, entry.MonName)
			continue
		}
		def := engine.MonsterDB.GetByName(entry.MonName)
		if mon.Name != def.Name || mon.Race != byte(def.Race) || mon.Appr != uint16(def.Appr) {
			t.Errorf("%s 生成的怪物与数据库定义不符：%s", entry.MapName, entry.MonName)
		}
		covered[strings.ToLower(mon.MapName)] = true
		mon.envir.RemoveObject(mon.CurrX, mon.CurrY, OS_MOVINGOBJECT, mon)
		engine.Monsters = engine.Monsters[:0]
		entry.LiveList = nil
	}
	for _, name := range []string{"d10053", "d10054", "d2000", "h001", "h010", "h202", "h203", "h204"} {
		if !covered[name] {
			t.Errorf("补配地图没有刷新怪物：%s", name)
		}
	}
	t.Logf("%d 个刷新点，%d/%d 张地图配置了刷怪", len(engine.MonGenList), len(covered), maps.GetLoadedCount())
}
