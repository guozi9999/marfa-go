package main

import (
	"os"
	"path/filepath"
	"testing"
)

func newGuardTestEngine(t *testing.T, envs ...*Environment) *UserEngine {
	t.Helper()
	maps := make(map[string]*Environment, len(envs))
	for _, env := range envs {
		maps[env.Name] = env
	}
	return &UserEngine{
		Config: &ServerConfig{},
		mapMgr: &MapManager{maps: maps},
		MonsterDB: &MonsterDB{byName: map[string]*MonsterDef{
			"卫士":   {Name: "卫士", Race: 11, RaceImg: 12, Appr: 0, HP: 9999, Lvl: 99, DC: 200, DCMax: 200, Hit: 200, Speed: 200},
			"带刀护卫": {Name: "带刀护卫", Race: 11, RaceImg: 24, Appr: 2, HP: 9999, Lvl: 99, DC: 150, DCMax: 150, Hit: 200, Speed: 200},
		}},
		nextMonsterID:  100,
		PlayObjectList: map[int32]*PlayObject{},
	}
}

// TestGuardListSpawnsAtCityGates 验证按 GuardList 坐标/朝向生成大刀守卫与白日门锦衣卫。
func TestGuardListSpawnsAtCityGates(t *testing.T) {
	env0 := newTestEnv(20, 16)
	env0.Name = "0"
	env11 := newTestEnv(20, 16)
	env11.Name = "11"
	engine := newGuardTestEngine(t, env0, env11)

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "guards"), 0755); err != nil {
		t.Fatal(err)
	}
	guardList := `{
  "guards": [
    {"name": "卫士", "mapName": "0", "x": 5, "y": 6, "dir": 3},
    {"name": "带刀护卫", "mapName": "11", "x": 8, "y": 9, "dir": 7},
    {"name": "卫士", "mapName": "missing", "x": 1, "y": 1, "dir": 0}
  ]
}`
	if err := os.WriteFile(filepath.Join(dir, "guards", "guard_list.jsonc"), []byte(guardList), 0644); err != nil {
		t.Fatal(err)
	}
	engine.configDir = dir
	engine.loadSafeZoneGuards()

	if len(engine.Monsters) != 2 {
		t.Fatalf("期望生成 2 名守卫（缺失地图条目跳过），实际 %d", len(engine.Monsters))
	}
	for _, mon := range engine.Monsters {
		if !mon.IsSafeZoneGuard || !mon.StickMode || mon.AIBehavior != AIGuardMelee {
			t.Fatalf("%s 守卫状态错误: guard=%v stick=%v ai=%d", mon.Name, mon.IsSafeZoneGuard, mon.StickMode, mon.AIBehavior)
		}
		if mon.ViewRange != 7 || mon.MaxHP != 65535 {
			t.Fatalf("%s 守卫属性未应用配置: view=%d hp=%d", mon.Name, mon.ViewRange, mon.MaxHP)
		}
	}
	guard0 := env0.getObjectByID(engine.Monsters[0].ID)
	if guard0 == nil || engine.Monsters[0].CurrX != 5 || engine.Monsters[0].CurrY != 6 || engine.Monsters[0].Dir != 3 {
		t.Fatalf("比奇守卫未刷新在 GuardList 坐标/朝向: %+v", engine.Monsters[0])
	}
	if engine.Monsters[0].Name != "卫士" {
		t.Fatalf("比奇城门应为大刀守卫（卫士），实际 %s", engine.Monsters[0].Name)
	}
	if got := int(engine.Monsters[0].WAbil.DC & 0xFFFF); got != 200*guardDamageMultiplier {
		t.Fatalf("大刀守卫 DC 下限 = %d，期望 %d", got, 200*guardDamageMultiplier)
	}
	if got := int(engine.Monsters[0].WAbil.DC >> 16); got != 200*guardDamageMultiplier {
		t.Fatalf("大刀守卫 DC 上限 = %d，期望 %d", got, 200*guardDamageMultiplier)
	}
	if mon := engine.Monsters[1]; mon.Name != "带刀护卫" || mon.MapName != "11" || mon.CurrX != 8 || mon.CurrY != 9 || mon.Dir != 7 {
		t.Fatalf("白日门应刷新锦衣卫（带刀护卫）: %+v", mon)
	} else if got := int(mon.WAbil.DC & 0xFFFF); got != 150*guardDamageMultiplier {
		t.Fatalf("锦衣卫 DC 下限 = %d，期望 %d", got, 150*guardDamageMultiplier)
	}
}

// TestGuardFallbackUsesCityGuardNames 验证 GuardList 缺失时安全区兜底按城市选择大刀守卫/锦衣卫。
func TestGuardFallbackUsesCityGuardNames(t *testing.T) {
	oldZones := globalSafeZones.zones
	defer func() { globalSafeZones.zones = oldZones }()

	env3 := newTestEnv(20, 20)
	env3.Name = "3"
	env11 := newTestEnv(20, 20)
	env11.Name = "11"
	globalSafeZones.zones = []SafeZone{
		{MapName: "3", X: 10, Y: 10, Radius: 5},
		{MapName: "11", X: 10, Y: 10, Radius: 5},
	}
	engine := newGuardTestEngine(t, env3, env11)
	engine.configDir = t.TempDir() // 不含 guard_list.jsonc
	engine.loadSafeZoneGuards()

	namesByMap := map[string]map[string]int{}
	for _, mon := range engine.Monsters {
		if namesByMap[mon.MapName] == nil {
			namesByMap[mon.MapName] = map[string]int{}
		}
		namesByMap[mon.MapName][mon.Name]++
	}
	if namesByMap["3"]["卫士"] != 2 {
		t.Fatalf("盟重安全区应兜底生成 2 名大刀守卫（卫士），实际 %+v", namesByMap["3"])
	}
	if namesByMap["11"]["带刀护卫"] != 2 {
		t.Fatalf("白日门安全区应兜底生成 2 名锦衣卫（带刀护卫），实际 %+v", namesByMap["11"])
	}
}

// TestMeleeGuardActivelyAttacksMonsters 验证大刀守卫会主动攻击视野内怪物，且忽略动物。
func TestMeleeGuardActivelyAttacksMonsters(t *testing.T) {
	env := newTestEnv(20, 20)
	env.Name = "0"
	engine := newGuardTestEngine(t, env)

	guard := engine.SpawnMonsterByName("0", 5, 5, "卫士", 1000)
	if guard == nil {
		t.Fatal("生成大刀守卫失败")
	}
	guard.IsSafeZoneGuard = true
	guard.AIBehavior = AIGuardMelee
	guard.ViewRange = 7
	guard.WAbil.DC = 200
	guard.HitPoint = 1000
	guard.HitTick = 1000 - guard.AttackSpeed - 1

	animal := placeMonster(env, 201, 6, 5)
	animal.Race = 52 // 鹿（动物，< RC_MONSTER），不应被守卫攻击
	animal.WAbil.HP, animal.WAbil.MaxHP = 100, 100

	mob := NewMonsterObject("骷髅", 202, 81, 19, 0, 100, 1400, 2000, 10)
	mob.MapName = env.Name
	mob.CurrX, mob.CurrY = 9, 5 // 守卫视野内（距离 4 格）
	mob.envir = env
	mob.WAbil.HP, mob.WAbil.MaxHP = 100, 100
	env.AddObject(mob.CurrX, mob.CurrY, OS_MOVINGOBJECT, mob)

	guard.Run(nil, 2000, engine)

	if animal.WAbil.HP != 100 {
		t.Fatalf("大刀守卫不应攻击动物，动物 HP=%d", animal.WAbil.HP)
	}
	if mob.WAbil.HP >= 100 {
		t.Fatalf("大刀守卫未主动攻击视野内怪物，怪物 HP=%d", mob.WAbil.HP)
	}
	if guard.TargetID != mob.ID {
		t.Fatalf("大刀守卫目标应为怪物 %d，实际 %d", mob.ID, guard.TargetID)
	}
	if guard.CurrX != 5 || guard.CurrY != 5 {
		t.Fatalf("大刀守卫应固定站位，实际 (%d,%d)", guard.CurrX, guard.CurrY)
	}
}
