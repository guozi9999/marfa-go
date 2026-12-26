package main

import (
	"bufio"
	"testing"
	"time"

	"github.com/guozi9999/marfago/internal/protocol"
)

// TestDespawnGroundItemsBatchAndClientSync 验证地面物品默认过期时间、批量过期清理与客户端 SMItemHide 同步。
func TestDespawnGroundItemsBatchAndClientSync(t *testing.T) {
	cfg := &ServerConfig{}
	if got := cfg.GetGroundItemDespawnMs(); got != 180000 {
		t.Fatalf("默认地面物品过期时间应为 180000ms，实际=%d", got)
	}

	server, session, conn := startMinimapServer(t)
	reader := bufio.NewReader(conn)
	readMsg := func() protocol.DefaultMessage {
		t.Helper()
		if err := conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
			t.Fatal(err)
		}
		frame, err := reader.ReadString('!')
		if err != nil || len(frame) < protocol.DefBlockSize+2 || frame[0] != '#' {
			t.Fatalf("读取回包失败 %q: %v", frame, err)
		}
		return protocol.DecodeMessage(frame[1 : 1+protocol.DefBlockSize])
	}

	env := newTestEnv(20, 20)
	env.Name = "0"
	p := NewPlayObject(session, "拾取者", 1)
	p.envir = env
	p.MapName = env.Name
	p.CurrX, p.CurrY = 5, 5
	env.AddObject(5, 5, OS_MOVINGOBJECT, p)

	engine := &UserEngine{
		Config:         cfg,
		mapMgr:         &MapManager{maps: map[string]*Environment{env.Name: env}},
		PlayObjectList: map[int32]*PlayObject{p.ID: p},
	}
	p.Engine = engine

	const dropTick int64 = 1_000_000
	itemIDs := []int32{501, 502, 503, 504}
	for i, id := range itemIDs {
		gi := &GroundItem{
			ID:       id,
			Name:     "金创药",
			Looks:    100,
			X:        6 + i,
			Y:        5,
			DropTick: dropTick,
		}
		if env.AddGroundItem(gi) == nil {
			t.Fatalf("添加地面物品 %d 失败", id)
		}
	}

	// 视野刷新后客户端应收到全部 4 件 SMItemShow，并登记在 knownItems。
	p.SearchViewRange(server)
	shown := make(map[int32]bool)
	for range len(itemIDs) {
		msg := readMsg()
		if msg.Ident == protocol.SMItemShow {
			shown[msg.Recog] = true
		}
	}
	if len(shown) != len(itemIDs) || len(p.knownItems) != len(itemIDs) {
		t.Fatalf("地面物品展示不完整: shown=%d known=%d", len(shown), len(p.knownItems))
	}

	// 未到过期时间不应清理。
	engine.despawnGroundItems(server, dropTick+cfg.GetGroundItemDespawnMs()-1)
	if len(env.GroundItems) != len(itemIDs) {
		t.Fatalf("未过期物品被提前清理，剩余=%d", len(env.GroundItems))
	}

	// 到期后同一批 4 件物品必须全部清理，无残留格子对象，且客户端收到全部 SMItemHide。
	engine.despawnGroundItems(server, dropTick+cfg.GetGroundItemDespawnMs())
	if len(env.GroundItems) != 0 {
		t.Fatalf("到期物品未全部清理，剩余=%d", len(env.GroundItems))
	}
	for i := range env.Cells {
		for _, obj := range env.Cells[i].ObjList {
			if obj.Type == OS_ITEMOBJECT {
				t.Fatalf("地图格子 %d 残留已过期物品对象", i)
			}
		}
	}
	if len(p.knownItems) != 0 {
		t.Fatalf("玩家 knownItems 未清空，剩余=%d", len(p.knownItems))
	}
	hidden := make(map[int32]bool)
	for range len(itemIDs) {
		msg := readMsg()
		if msg.Ident == protocol.SMItemHide {
			hidden[msg.Recog] = true
		}
	}
	for _, id := range itemIDs {
		if !hidden[id] {
			t.Fatalf("物品 %d 过期后未发送 SMItemHide", id)
		}
	}

	// 兜底验证：若物品在视野同步外被移除，SearchViewRange 也必须补发 SMItemHide。
	orphan := &GroundItem{ID: 601, Name: "裁决之杖", Looks: 200, X: 6, Y: 5, DropTick: dropTick}
	env.AddGroundItem(orphan)
	p.SearchViewRange(server)
	if msg := readMsg(); msg.Ident != protocol.SMItemShow || msg.Recog != orphan.ID {
		t.Fatalf("期望收到 SMItemShow(%d)，实际=%+v", orphan.ID, msg)
	}
	env.RemoveGroundItem(orphan.ID)
	p.SearchViewRange(server)
	if msg := readMsg(); msg.Ident != protocol.SMItemHide || msg.Recog != orphan.ID {
		t.Fatalf("期望 SearchViewRange 补发 SMItemHide(%d)，实际=%+v", orphan.ID, msg)
	}
	if p.knownItems[orphan.ID] {
		t.Fatal("补发 SMItemHide 后 knownItems 仍未移除")
	}
}

// TestNPCRecallMobFollowsAcrossMapsAndAttacks 验证 NPC RECALLMOB 购买的宠物归属正确、随主人飞图并主动攻击野怪。
func TestNPCRecallMobFollowsAcrossMapsAndAttacks(t *testing.T) {
	p, server := newTestPlayer()
	env1 := newTestEnv(20, 20)
	env1.Name = "3"
	env2 := newTestEnv(20, 20)
	env2.Name = "D021"

	p.envir = env1
	p.MapName = env1.Name
	p.CurrX, p.CurrY = 5, 5
	p.Dir = 2
	env1.AddObject(5, 5, OS_MOVINGOBJECT, p)

	engine := &UserEngine{
		Config: &ServerConfig{},
		mapMgr: &MapManager{maps: map[string]*Environment{
			env1.Name: env1,
			env2.Name: env2,
		}},
		MonsterDB: &MonsterDB{byName: map[string]*MonsterDef{
			// 刻意使用守卫型 Race=112，验证购买为宠物后会转为可移动/主动战斗 AI。
			"虎卫": {Name: "虎卫", Race: 112, RaceImg: 14, Appr: 20, HP: 300, Lvl: 10, DC: 40, DCMax: 40, Hit: 30, Speed: 8},
		}},
		PlayObjectList: map[int32]*PlayObject{p.ID: p},
		nextMonsterID:  1000,
	}
	p.Engine = engine

	script := &NpcScript{}
	if !script.execOneAction("RECALLMOB 虎卫 3", p, nil, server) {
		t.Fatal("RECALLMOB 执行失败")
	}
	if len(engine.Monsters) != 1 || len(p.SlaveIDs) != 1 {
		t.Fatalf("期望生成并登记 1 只宠物，实际 Monsters=%d SlaveIDs=%d", len(engine.Monsters), len(p.SlaveIDs))
	}
	pet := engine.Monsters[0]
	if pet.PlayerMasterID != p.ID || pet.MasterID != 0 {
		t.Fatalf("宠物主人归属错误: PlayerMasterID=%d MasterID=%d (期望 %d/0)", pet.PlayerMasterID, pet.MasterID, p.ID)
	}
	if pet.AIBehavior != AIMelee || pet.StickMode || pet.IsSafeZoneGuard || pet.slaveRank != 3 {
		t.Fatalf("宠物 AI/状态修正错误: AI=%d Stick=%v Guard=%v Rank=%d", pet.AIBehavior, pet.StickMode, pet.IsSafeZoneGuard, pet.slaveRank)
	}

	// 主人跨图传送后，宠物应立即随主人落地新地图并进入主人视野。
	if !p.EnterAnotherMap(server, env2, 10, 10) {
		t.Fatal("跨图传送失败")
	}
	if pet.envir != env2 || pet.MapName != env2.Name {
		t.Fatalf("宠物未跟随飞图: env=%v map=%q (期望 %q)", pet.envir, pet.MapName, env2.Name)
	}
	if env1.getObjectByID(pet.ID) != nil || env2.getObjectByID(pet.ID) != pet {
		t.Fatal("宠物旧地图未移除或新地图未登记")
	}
	if dist := max(abs(pet.CurrX-p.CurrX), abs(pet.CurrY-p.CurrY)); dist > 3 {
		t.Fatalf("宠物传送落点距离主人过远: (%d,%d) vs (%d,%d)", pet.CurrX, pet.CurrY, p.CurrX, p.CurrY)
	}
	if _, visible := p.VisibleActors[pet.ID]; !visible {
		t.Fatal("飞图后宠物未立即同步到主人视野")
	}

	// 新地图出现野怪，宠物应主动索敌并击杀，归属和经验计入主人。
	mobX, mobY := pet.CurrX+1, pet.CurrY
	if mobX == p.CurrX && mobY == p.CurrY {
		mobX, mobY = pet.CurrX, pet.CurrY+1
	}
	mob := placeMonster(env2, 2001, mobX, mobY)
	mob.WAbil.HP, mob.WAbil.MaxHP = 20, 20
	mob.Exp = 150
	engine.addMonster(mob)

	now := time.Now().UnixMilli() + 20000
	pet.Run(server, now, engine)
	if pet.TargetID != mob.ID {
		t.Fatalf("购买的宠物未主动锁定附近野怪(%d)，实际目标=%d", mob.ID, pet.TargetID)
	}
	if !mob.Death || mob.WAbil.HP != 0 {
		t.Fatalf("宠物未成功击杀相邻野怪，HP=%d Death=%v", mob.WAbil.HP, mob.Death)
	}
	if mob.LastHiterID != p.ID {
		t.Fatalf("野怪击杀归属应为主人(%d)，实际=%d", p.ID, mob.LastHiterID)
	}
	if p.WAbil.Level <= 1 && p.WAbil.Exp == 0 {
		t.Fatal("宠物击杀野怪后未给主人发放经验")
	}

	// 休息状态下不跟随飞图也不主动攻击。
	pet.SlaveRelax = true
	if !p.EnterAnotherMap(server, env1, 5, 5) {
		t.Fatal("返回原地图失败")
	}
	if pet.MapName != env2.Name {
		t.Fatalf("休息状态宠物不应跟随飞图，实际地图=%q", pet.MapName)
	}
}
