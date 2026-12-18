// 验证假玩家通过世界 tick 自主养成、参与 PK 并恢复存档。
package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/pyq0109/mirgo/internal/netserver"
	"github.com/pyq0109/mirgo/internal/protocol"
	"github.com/pyq0109/mirgo/internal/storage"
)

// TestFakePlayerProgression 覆盖 GM 建角、绕路练级、拾取穿戴、PK 和重启。
func TestFakePlayerProgression(t *testing.T) {
	ensureGMTable(t)
	db, err := storage.Open(filepath.Join(t.TempDir(), "game.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	env := newTestEnv(30, 30)
	for y := 2; y <= 6; y++ {
		env.Cells[y*env.Width+4].Flag = 1
	}
	maps := NewMapManager("")
	maps.maps[env.Name] = env
	engine := NewUserEngine(db, maps)
	engine.Config = &ServerConfig{}
	engine.fakePlayerPath = filepath.Join(t.TempDir(), "game.db.fakeplayers.json")
	engine.ItemDB = newTestItemDB(
		ItemDef{Idx: 11, Name: "木剑", StdMode: 5, NeedLevel: 1, DuraMax: 4000, DC: 2, DCMax: 2},
		ItemDef{Idx: 12, Name: "好剑", StdMode: 5, NeedLevel: 2, DuraMax: 4000, DC: 5, DCMax: 5},
	)
	server := netserver.NewTCPServer("")
	gm := NewPlayObject(&netserver.Session{ID: 1}, "测试员", 1)
	gm.Engine, gm.MapMgr, gm.envir = engine, maps, env
	gm.MapName, gm.CurrX, gm.CurrY = env.Name, 2, 4
	env.AddObject(2, 4, OS_MOVINGOBJECT, gm)
	engine.AddPlayer(gm)
	gm.HandleGMCommand("BotAdd 林路客", server)
	if engine.fakePlayerNameExists("林路客") {
		t.Fatal("普通玩家创建了假玩家")
	}
	gm.Permission = 6
	gm.HandleGMCommand("BotAdd 林路客", server)
	bot := engine.fakePlayers["林路客"]
	if bot == nil || bot.character.Ghost {
		t.Fatal("GM 创建后假玩家没有入场")
	}
	p := bot.character
	if engine.GetPlayerCount() != 1 || p.UseItems[protocol.UWeapon] == nil {
		t.Fatal("假玩家应持木剑入场，在线人数只统计真人")
	}

	mon := placeNamedMonster(env, "练级怪", 100100, 81, 7, 4)
	mon.WAbil.HP, mon.WAbil.MaxHP, mon.WAbil.Level = 1, 1, 1
	mon.SpeedPoint, mon.Exp = 1, 1
	engine.Monsters = append(engine.Monsters, mon)
	// 使用真实动作入口，清除频限时间后推进一轮 AI。
	tick := func() {
		bot.nextThink, p.MoveTick, p.HitTick, p.LastActionTick = 0, 0, 0, 0
		engine.processFakePlayers(server, time.Now().UnixMilli())
		p.processCombatActions(p.HitTick + 200)
	}
	for i := 0; i < 20 && !mon.Death; i++ {
		tick()
	}
	if !mon.Death || p.WAbil.Level != 2 || mon.LastHiterID != p.ID {
		t.Fatalf("假玩家未绕过墙杀怪升级，坐标 (%d,%d) 等级 %d", p.CurrX, p.CurrY, p.WAbil.Level)
	}

	weapon := &protocol.UserItem{MakeIndex: engine.allocItemID(), WIndex: 12, Dura: 4000, DuraMax: 4000}
	drop := &GroundItem{ID: engine.allocItemID(), X: mon.CurrX, Y: mon.CurrY, UserItem: weapon,
		OwnerID: gm.ID, OwnerTick: time.Now().UnixMilli()}
	env.AddGroundItem(drop)
	tick()
	if p.UseItems[protocol.UWeapon] == weapon || env.GetGroundItemAt(drop.X, drop.Y) != drop {
		t.Fatal("假玩家拿走了受归属保护的装备")
	}
	drop.OwnerID = p.ID
	for i := 0; i < 20 && p.UseItems[protocol.UWeapon] != weapon; i++ {
		tick()
	}
	if p.UseItems[protocol.UWeapon] != weapon || env.GetGroundItemAt(drop.X, drop.Y) != nil {
		t.Fatal("假玩家没有拾取并穿戴更好的装备")
	}

	gm.RecalcAbilitys()
	gm.WAbil.Level, gm.WAbil.HP, gm.SpeedPoint = p.WAbil.Level, 100, 1
	env.RemoveObject(gm.CurrX, gm.CurrY, OS_MOVINGOBJECT, gm)
	gm.CurrX, gm.CurrY, _ = findWalkableNear(env, p.CurrX, p.CurrY, 1)
	env.AddObject(gm.CurrX, gm.CurrY, OS_MOVINGOBJECT, gm)
	p.MoveTick = time.Now().UnixMilli()
	bot.think(server, p.MoveTick)
	if gm.WAbil.HP != 100 {
		t.Fatal("默认防守的假玩家主动攻击了真人")
	}
	p.LastHiterID, p.LastHiterTick = gm.ID, time.Now().UnixMilli()
	env.Flag.Safe = true
	p.MoveTick = time.Now().UnixMilli()
	bot.think(server, p.MoveTick)
	if gm.WAbil.HP != 100 {
		t.Fatal("假玩家在安全区反击了真人")
	}
	env.Flag.Safe = false
	tick()
	if gm.WAbil.HP >= 100 || gm.LastHiterID != p.ID {
		t.Fatal("假玩家没有在野外通过玩家近战规则反击")
	}
	p.LastHiterID, p.LastHiterTick = 0, 0
	gm.HandleGMCommand("Bot 林路客 pk", server)
	hp := gm.WAbil.HP
	tick()
	if gm.WAbil.HP >= hp {
		t.Fatal("开启主动 PK 后假玩家没有攻击附近同等级真人")
	}

	training := newTestEnv(20, 20)
	training.Name = "training"
	maps.maps[training.Name] = training
	gm.HandleGMCommand("BotZone 林路客 2 training 10 10 6", server)
	gm.HandleGMCommand("Bot 林路客 pause", server)
	tick()
	if p.envir != env {
		t.Fatal("暂停后的假玩家仍在切换练级区")
	}
	gm.HandleGMCommand("Bot 林路客 resume", server)
	tick()
	if p.envir != training || env.getObjectByID(p.ID) != nil {
		t.Fatal("升级后未迁移到对应练级区")
	}
	p.Death, p.WAbil.HP = true, 0
	p.deathTick = time.Now().UnixMilli() - engine.Config.GetAutoReviveDelay() - 1
	engine.ProcessHumans(server)
	if p.Death || p.WAbil.HP == 0 {
		t.Fatal("假玩家死亡后没有通过世界 tick 复活")
	}
	gm.HandleGMCommand("Bot 林路客 offline", server)
	if engine.GetPlayer(p.ID) != nil || training.getObjectByID(p.ID) != nil {
		t.Fatal("下线后假玩家仍在世界中")
	}

	restarted := NewUserEngine(db, maps)
	restarted.Config, restarted.ItemDB, restarted.fakePlayerPath = engine.Config, engine.ItemDB, engine.fakePlayerPath
	if err := restarted.loadFakePlayers(); err != nil {
		t.Fatal(err)
	}
	restored := restarted.fakePlayers["林路客"]
	if restored == nil || !restored.character.Ghost || !restored.activePK || restored.character.WAbil.Level != 2 ||
		restored.character.UseItems[protocol.UWeapon] == nil ||
		*restored.character.UseItems[protocol.UWeapon] != *weapon || restarted.nextItemID <= weapon.MakeIndex {
		t.Fatal("存档没有完整恢复等级、装备、PK 策略或下线状态")
	}
	gm.Engine = restarted
	gm.HandleGMCommand("Bot 林路客 resume", server)
	if restored.character.Ghost || restarted.GetPlayer(restored.character.ID) != restored.character {
		t.Fatal("存档恢复后假玩家未能重新上线")
	}
}
