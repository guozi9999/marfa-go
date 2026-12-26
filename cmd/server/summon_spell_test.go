// 验证召唤技能的落点、宠物上限和失败回包。
package main

import (
	"bufio"
	"errors"
	"io/fs"
	"path/filepath"
	"testing"
	"time"

	"github.com/guozi9999/marfago/internal/netserver"
	"github.com/guozi9999/marfago/internal/protocol"
)

// TestMirrorSpellUsesConfiguredID 验证实际技能定义能创建分身，失败时保留魔法值。
func TestMirrorSpellUsesConfiguredID(t *testing.T) {
	db, err := LoadMagicDB(filepath.Join("..", "..", "serverconfig", "magic", "magic_db.jsonc"))
	if errors.Is(err, fs.ErrNotExist) {
		t.Skipf("本地技能配置不可用: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	def := db.GetByID(74)
	if def == nil || def.Job != 1 {
		t.Fatal("缺少法师的 74 号技能定义")
	}
	p, _ := newTestPlayer()
	p.Job = 1
	p.envir = newTestEnv(12, 12)
	p.MapName, p.CurrX, p.CurrY = p.envir.Name, 5, 5
	p.envir.AddObject(5, 5, OS_MOVINGOBJECT, p)
	p.Engine = &UserEngine{Config: &ServerConfig{}, nextMonsterID: 100}
	p.MagicDB = db
	p.WAbil.MP, p.WAbil.MaxHP = 80, 120
	p.learnMagic(def.MagID, 0, '1')
	server := &netserver.TCPServer{}
	cast := func() {
		p.SpellTick, p.LastActionTick = 0, 0
		p.HandleSpellFull(SendMessage{Param1: def.MagID, Param2: 5, Param3: 5}, server)
	}
	right := placeMonster(p.envir, 11, 6, 5)
	placeMonster(p.envir, 12, 4, 5)
	cast()
	if p.WAbil.MP != 80 || len(p.Engine.Monsters) != 0 {
		t.Fatal("无落点时应保留魔法且不创建分身")
	}
	p.envir.RemoveObject(right.CurrX, right.CurrY, OS_MOVINGOBJECT, right)
	cast()
	if len(p.Engine.Monsters) != 1 || p.WAbil.MP != 78 {
		t.Fatalf("分身数=%d，魔法值=%d", len(p.Engine.Monsters), p.WAbil.MP)
	}
	mirror := p.Engine.Monsters[0]
	if mirror.PlayerMasterID != p.ID || mirror.WAbil.HP != 60 || mirror.CurrX != 6 ||
		p.envir.getObjectByID(mirror.ID) != mirror || len(p.SlaveIDs) != 1 {
		t.Fatal("分身属性、地图位置或主人登记错误")
	}
}

// TestSummonedPetHitsMonster 验证技能召唤物在休息时不主动攻击、战斗模式下主动索敌并命中相邻怪物。
func TestSummonedPetHitsMonster(t *testing.T) {
	p, server := newTestPlayer()
	p.envir = newTestEnv(12, 12)
	p.CurrX, p.CurrY = 5, 5
	p.MapName = p.envir.Name
	p.envir.AddObject(5, 5, OS_MOVINGOBJECT, p)
	p.Engine = &UserEngine{Config: &ServerConfig{}, nextMonsterID: 100, MonsterDB: &MonsterDB{
		byName: map[string]*MonsterDef{"骷髅": {Race: 86, RaceImg: 14, Appr: 20, Hit: 12, Speed: 8}},
	}}
	p.Engine.PlayObjectList = map[int32]*PlayObject{p.ID: p}
	p.summonPet(17, 6, 5)
	pet := p.Engine.Monsters[0]
	target := placeMonster(p.envir, 2, 7, 5)
	target.WAbil.HP, target.WAbil.MaxHP = 100, 100
	p.Engine.Monsters = append(p.Engine.Monsters, target)

	now := time.Now().UnixMilli() + 10000
	pet.SlaveRelax = true
	pet.Run(server, now, p.Engine)
	if pet.TargetID != 0 {
		t.Fatalf("休息模式下宠物不应主动锁定目标，目标=%d", pet.TargetID)
	}

	pet.SlaveRelax = false
	now += 10000
	pet.Run(server, now, p.Engine)
	if pet.TargetID != target.ID {
		t.Fatalf("战斗模式下宠物应主动锁定附近野怪(%d)，实际目标=%d", target.ID, pet.TargetID)
	}
	if pet.HitPoint != 12 || pet.SpeedPoint != 8 || target.WAbil.HP >= 100 {
		t.Fatalf("宠物命中=%d 敏捷=%d，目标生命=%d", pet.HitPoint, pet.SpeedPoint, target.WAbil.HP)
	}
	if target.LastHiterID != p.ID {
		t.Fatalf("宠物攻击应记为主人(%d)伤害归属，实际=%d", p.ID, target.LastHiterID)
	}
}

// TestToggleSlaveRelax 验证 Ctrl+A 对应的 @Rest 能在休息与攻击间来回切换。
func TestToggleSlaveRelax(t *testing.T) {
	p, server := newTestPlayer()
	p.envir = newTestEnv(12, 12)
	p.CurrX, p.CurrY = 5, 5
	p.MapName = p.envir.Name
	p.envir.AddObject(5, 5, OS_MOVINGOBJECT, p)
	p.Engine = &UserEngine{Config: &ServerConfig{}, nextMonsterID: 100, MonsterDB: &MonsterDB{
		byName: map[string]*MonsterDef{"骷髅": {Race: 86, RaceImg: 14, Appr: 20, Hit: 12, Speed: 8}},
	}}
	p.Engine.PlayObjectList = map[int32]*PlayObject{p.ID: p}
	p.summonPet(17, 6, 5)
	pet := p.Engine.Monsters[0]

	p.toggleSlaveRelax(server)
	if !pet.SlaveRelax {
		t.Fatal("首次 Ctrl+A 应让宝宝休息")
	}
	p.toggleSlaveRelax(server)
	if pet.SlaveRelax {
		t.Fatal("再次 Ctrl+A 应让宝宝恢复攻击")
	}
	p.toggleSlaveRelax(server)
	if !pet.SlaveRelax {
		t.Fatal("第三次 Ctrl+A 应再次切回休息")
	}
}

// TestTaoistSummonDamage 验证召唤物对怪物和玩家的减伤类型，以及升级加成。
func TestTaoistSummonDamage(t *testing.T) {
	for _, tc := range []struct {
		name       string
		spell      int
		damageType int
		afterHitHP uint16
	}{
		{"骷髅", 17, protocol.StruckPhysical, 780},
		{"神兽", 30, protocol.StruckMagic, 720},
	} {
		t.Run(tc.name, func(t *testing.T) {
			owner, server := newTestPlayer()
			owner.Job, owner.WAbil.Level = 2, 40
			owner.envir = newTestEnv(12, 12)
			owner.MapName = owner.envir.Name
			owner.Engine = &UserEngine{Config: &ServerConfig{}, nextMonsterID: 100}
			owner.summonPet(tc.spell, 6, 5)
			pet := owner.Engine.Monsters[0]
			attack, other := &pet.WAbil.DC, &pet.WAbil.MC
			if tc.damageType == protocol.StruckMagic {
				attack, other = other, attack
			}
			if *attack != makeLong(300, 300) || *other != 0 {
				t.Fatalf("初始攻击属性错误，DC=%d，MC=%d", pet.WAbil.DC, pet.WAbil.MC)
			}

			monster := placeMonster(owner.envir, 2, 7, 5)
			monster.WAbil.HP, monster.WAbil.MaxHP = 1000, 1000
			monster.WAbil.AC, monster.WAbil.MAC = makeLong(80, 80), makeLong(20, 20)
			now := time.Now().UnixMilli() + 10000
			pet.attackMonsterTarget(server, monster, now)
			if monster.WAbil.HP != tc.afterHitHP {
				t.Fatalf("攻击怪物后的生命为 %d，期望 %d", monster.WAbil.HP, tc.afterHitHP)
			}

			player, _ := newTestPlayer()
			player.ID, player.CurrX, player.CurrY = 3, 6, 6
			player.envir, player.MapName = owner.envir, owner.MapName
			player.WAbil = monster.WAbil
			player.WAbil.HP = 1000
			owner.envir.AddObject(6, 6, OS_MOVINGOBJECT, player)
			pet.meleeAttack(server, player, now+2000)
			if player.WAbil.HP != tc.afterHitHP {
				t.Fatalf("攻击玩家后的生命为 %d，期望 %d", player.WAbil.HP, tc.afterHitHP)
			}
			for _, msg := range player.msgList {
				if msg.Ident == RM_STRUCK && msg.Dir != tc.damageType {
					t.Fatalf("玩家受击类型为 %d，期望 %d", msg.Dir, tc.damageType)
				}
			}
			pet.raiseSlaveRank(1)
			if *attack != makeLong(303, 303) || *other != 0 {
				t.Fatalf("成长后的攻击属性错误，DC=%d，MC=%d", pet.WAbil.DC, pet.WAbil.MC)
			}
		})
	}
}

// TestSummonSpellBlocked 验证召唤失败时保留资源，畅通时落到可用的另一侧。
func TestSummonSpellBlocked(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   int
		cost uint16
	}{
		{"骷髅", 17, 100},
		{"神兽", 30, 500},
		{"天使", 41, 0},
		{"月灵", 55, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server, session, conn := startMinimapServer(t)
			reader := bufio.NewReader(conn)
			p := NewPlayObject(session, "道士", 1)
			p.Job = 2
			p.CurrX, p.CurrY = 5, 5
			p.envir = newTestEnv(12, 12)
			p.envir.AddObject(5, 5, OS_MOVINGOBJECT, p)
			p.WAbil.MP = 80
			p.Engine = &UserEngine{Config: &ServerConfig{}, nextMonsterID: 100}
			p.Engine.Config.Player.MaxSlaves = 1
			p.MagicDB = &MagicDB{byID: map[int]*MagicDef{tc.id: {Job: 2, Spell: 160}}}
			p.learnMagic(tc.id, 0, '1')
			p.ItemDB = &ItemDB{byIdx: map[int]*ItemDef{1: {StdMode: 25, Shape: 5}}}
			amulet := &protocol.UserItem{WIndex: 1, Dura: 1000}
			p.UseItems[protocol.UBujuk] = amulet

			observer := NewPlayObject(session, "旁观者", 2)
			observer.CurrX, observer.CurrY = 6, 5
			other := NewPlayObject(session, "挡路者", 3)
			other.CurrX, other.CurrY = 4, 5
			p.envir.AddObject(6, 5, OS_MOVINGOBJECT, observer)
			p.envir.AddObject(4, 5, OS_MOVINGOBJECT, other)
			cast := func() {
				p.SpellTick, p.LastActionTick = 0, 0
				p.HandleSpellFull(SendMessage{Param1: tc.id, Param2: 5, Param3: 5}, server)
			}
			read := func() (int, string) {
				t.Helper()
				if err := conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
					t.Fatal(err)
				}
				frame, err := reader.ReadString('!')
				if err != nil || len(frame) < protocol.DefBlockSize+2 || frame[0] != '#' {
					t.Fatalf("读取召唤回包 %q: %v", frame, err)
				}
				return int(protocol.DecodeMessage(frame[1 : 1+protocol.DefBlockSize]).Ident),
					protocol.DecodeString(frame[1+protocol.DefBlockSize : len(frame)-1])
			}
			checkFailure := func(reason string) {
				t.Helper()
				if ident, body := read(); ident != protocol.SMSysMessage || body != reason {
					t.Fatalf("召唤失败提示为 (%d, %q)，期望 %q", ident, body, reason)
				}
				if ident, _ := read(); ident != protocol.SMMagicFireFail {
					t.Fatalf("召唤失败回包为 %d", ident)
				}
			}

			cast()
			checkFailure("身边没有可供宠物落脚的位置。")
			if p.WAbil.MP != 80 || amulet.Dura != 1000 || len(p.Engine.Monsters) != 0 ||
				p.findMagic(tc.id).TrainPoint != 0 || observer.QueuedMsgCount(RM_SPELL) != 0 {
				t.Fatal("召唤无落点时改变了资源、宠物、熟练度或旁观者动画")
			}

			p.envir.RemoveObject(4, 5, OS_MOVINGOBJECT, other)
			cast()
			seenSpell := false
			for ident, _ := read(); ident != protocol.SMMagicFire; ident, _ = read() {
				if ident == protocol.SMSpell {
					seenSpell = true
				}
			}
			if tc.cost > 0 {
				if ident, _ := read(); ident != protocol.SMDuraChange {
					t.Fatalf("护符持久回包为 %d", ident)
				}
			}
			if ident, _ := read(); ident != protocol.SMMagicLvExp {
				t.Fatalf("召唤熟练度回包为 %d", ident)
			}
			if !seenSpell || p.WAbil.MP != 64 || amulet.Dura != 1000-tc.cost ||
				len(p.SlaveIDs) != 1 || len(p.Engine.Monsters) != 1 {
				t.Fatal("召唤成功后资源、宠物或施法动作不符")
			}
			pet, ok := p.envir.GetMovingObject(4, 5).(*MonsterObject)
			if !ok || pet.ID != p.SlaveIDs[0] || pet.Name != tc.name || pet.PlayerMasterID != p.ID {
				t.Fatal("召唤物未在左侧落点登记到主人名下")
			}
			queued := observer.QueuedMsgCount(RM_SPELL)
			cast()
			checkFailure("宠物数量已达上限，无法召唤。")
			if p.WAbil.MP != 64 || amulet.Dura != 1000-tc.cost || len(p.Engine.Monsters) != 1 ||
				observer.QueuedMsgCount(RM_SPELL) != queued {
				t.Fatal("宠物数量达到配置上限后仍消耗资源、生成宠物或广播动作")
			}
		})
	}
}
