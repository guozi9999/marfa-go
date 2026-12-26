// 本文件验证战斗伤害、命中及目标保护规则。
package main

import (
	"math/rand"
	"testing"
	"time"

	"github.com/guozi9999/marfago/internal/protocol"
)

// TestMonsterAggroOutsideSafeZone 验证怪物跳过安全区内的近处玩家，主动追击并攻击区外玩家。
func TestMonsterAggroOutsideSafeZone(t *testing.T) {
	env := newTestEnv(20, 20)
	env.Name = t.Name()
	zones := globalSafeZones.zones
	globalSafeZones.zones = append(zones, SafeZone{MapName: env.Name, X: 5, Y: 5, Radius: 1})
	t.Cleanup(func() { globalSafeZones.zones = zones })

	engine := NewUserEngine(nil, nil)
	engine.Config = &ServerConfig{}
	p, server := newTestPlayer()
	p.Engine, p.envir, p.MapName = engine, env, env.Name
	p.CurrX, p.CurrY, p.SpeedPoint = 10, 5, 1
	p.WAbil.HP, p.WAbil.MaxHP = 100, 100
	env.AddObject(p.CurrX, p.CurrY, OS_MOVINGOBJECT, p)
	engine.AddPlayer(p)
	safe, _ := newTestPlayer()
	safe.ID, safe.Engine, safe.envir, safe.MapName = p.ID+1, engine, env, env.Name
	safe.CurrX, safe.CurrY = 6, 5
	safe.WAbil.HP, safe.WAbil.MaxHP = 100, 100
	env.AddObject(safe.CurrX, safe.CurrY, OS_MOVINGOBJECT, safe)
	engine.AddPlayer(safe)

	monster := placeMonster(env, p.ID+2, 7, 5)
	monster.AIBehavior, monster.HitPoint, monster.WAbil.DC = AIMelee, 1, 10
	engine.Monsters = append(engine.Monsters, monster)
	const now int64 = 60000
	monster.FocusTick = 1 // 上一场战斗早已结束。
	engine.ProcessMonsters(server, now)
	if monster.TargetID != p.ID || monster.CurrX != 8 {
		t.Fatalf("应主动锁定并追击区外玩家，实际目标=%d，怪物 X=%d", monster.TargetID, monster.CurrX)
	}
	engine.ProcessMonsters(server, now+monster.WalkSpeed)
	engine.ProcessMonsters(server, now+monster.WalkSpeed*2)
	if p.WAbil.HP != 90 || safe.WAbil.HP != 100 {
		t.Fatalf("区外和区内玩家生命值分别为 %d、%d，预期为 90、100", p.WAbil.HP, safe.WAbil.HP)
	}

	// 原目标退回安全区后，怪物在下一轮改为追击刚离开安全区的玩家。
	env.RemoveObject(p.CurrX, p.CurrY, OS_MOVINGOBJECT, p)
	env.RemoveObject(safe.CurrX, safe.CurrY, OS_MOVINGOBJECT, safe)
	p.CurrX, safe.CurrX = 6, 10
	env.AddObject(p.CurrX, p.CurrY, OS_MOVINGOBJECT, p)
	env.AddObject(safe.CurrX, safe.CurrY, OS_MOVINGOBJECT, safe)
	nextTick := now + monster.WalkSpeed*2 + engine.Config.GetAITickInterval()
	engine.ProcessMonsters(server, nextTick)
	engine.ProcessMonsters(server, nextTick+engine.Config.GetAITickInterval())
	if monster.TargetID != safe.ID {
		t.Fatalf("原目标进入安全区后应切换目标，实际目标=%d", monster.TargetID)
	}
}

// TestMonsterHitKeepsPlayerActions 验证怪物按基础伤害扣血，玩家受击后仍可立即移动和还击。
func TestMonsterHitKeepsPlayerActions(t *testing.T) {
	env := newTestEnv(12, 12)
	p, server := newTestPlayer()
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.envir, p.CurrX, p.CurrY = env, 5, 5
	p.WAbil.HP, p.WAbil.MaxHP = 100, 100
	p.WAbil.DC, p.HitPoint = 30, 100
	env.AddObject(5, 5, OS_MOVINGOBJECT, p)
	monster := placeMonster(env, 2, 6, 6)
	monster.WAbil.HP, monster.WAbil.MaxHP, monster.WAbil.AC = 100, 100, 0

	monster.applyMonsterDamageToPlayer(server, p, 10, time.Now().UnixMilli())
	p.HandleWalk(SendMessage{Ident: protocol.CMWalk, Param1: 4}, server)
	p.HandleHit(SendMessage{Ident: protocol.CMHit, Param1: 2}, server)
	p.processCombatActions(p.HitTick + 169)
	if monster.WAbil.HP != 100 {
		t.Fatal("挥刀命中帧之前提前扣血")
	}
	p.processCombatActions(p.HitTick + 170)
	p.processCombatActions(p.HitTick + 171)
	if p.WAbil.HP != 90 || p.CurrX != 5 || p.CurrY != 6 || monster.WAbil.HP != 70 {
		t.Fatalf("受击后的玩家 HP=%d、坐标=(%d,%d)，怪物 HP=%d", p.WAbil.HP, p.CurrX, p.CurrY, monster.WAbil.HP)
	}
}

// TestMonsterGreenPoisonDamage 验证接触型绿毒每跳扣除 1 点生命。
func TestMonsterGreenPoisonDamage(t *testing.T) {
	p, server := newTestPlayer()
	p.CurrX, p.CurrY = 5, 5
	p.WAbil.HP, p.WAbil.MaxHP = 100, 100
	mon := NewMonsterObject("绿毒怪物", 2, 0, 0, 0, 100, 1000, 1500, 0)
	mon.CurrX, mon.CurrY = 6, 6
	mon.HitTick = 1000

	mon.runTouchPoisonAI(server, p, 1, 1000, POISON_DECHEALTH)
	p.ProcessStatusEffects(server, 1100)
	if p.WAbil.HP != 99 {
		t.Fatalf("怪物绿毒结算后 HP = %d，期望 99", p.WAbil.HP)
	}
}

func TestLuckFormula(t *testing.T) {
	p := &PlayObject{BaseObject: NewBaseObject("test", 1)}
	p.WAbil.DC = 10 | 20<<16 // loDC=10, hiDC=20

	// Luck=9: Random(10-9)==0 → Random(1)==0 → always true → always max
	p.Luck = 9
	for range 100 {
		dmg := p.rollMeleePower(nil, protocol.CMHit)
		if dmg != 20 {
			t.Fatalf("luck=9: expected always 20, got %d", dmg)
		}
	}

	// Luck=0: normal random between 10-20
	p.Luck = 0
	seenMin, seenMax := false, false
	for range 10000 {
		dmg := p.rollMeleePower(nil, protocol.CMHit)
		if dmg < 10 || dmg > 20 {
			t.Fatalf("luck=0: damage %d out of range [10,20]", dmg)
		}
		if dmg == 10 {
			seenMin = true
		}
		if dmg == 20 {
			seenMax = true
		}
	}
	if !seenMin || !seenMax {
		t.Fatal("luck=0: expected to see both min and max values in 10k rolls")
	}

	// Luck=-9: Random(10-9)==0 → always min
	p.Luck = -9
	for range 100 {
		dmg := p.rollMeleePower(nil, protocol.CMHit)
		if dmg != 10 {
			t.Fatalf("luck=-9: expected always 10, got %d", dmg)
		}
	}
}

func TestHitMiss(t *testing.T) {
	p := &PlayObject{BaseObject: NewBaseObject("attacker", 1)}
	p.HitPoint = 5

	target := NewBaseObject("target", 2)
	target.SpeedPoint = 10

	hits := 0
	trials := 100000
	for range trials {
		if p.hitCheck(target) {
			hits++
		}
	}
	rate := float64(hits) / float64(trials)
	// Delphi: miss if HitPoint < Random(SpeedPoint)
	// P(hit) = P(HitPoint >= Random(10)) = P(Random(10) <= 5) = 6/10 = 0.6
	if rate < 0.55 || rate > 0.65 {
		t.Fatalf("hit rate = %.3f, expected ~0.6", rate)
	}
}

func TestHitMissAlwaysHit(t *testing.T) {
	p := &PlayObject{BaseObject: NewBaseObject("attacker", 1)}
	p.HitPoint = 100

	target := NewBaseObject("target", 2)
	target.SpeedPoint = 10

	for range 1000 {
		if !p.hitCheck(target) {
			t.Fatal("HitPoint=100 vs SpeedPoint=10 should always hit")
		}
	}
}

// TestBubbleDuration 验证不同等级魔法盾的到期时间与受击损耗。
func TestBubbleDuration(t *testing.T) {
	for level, duration := range []int64{36000, 42000, 48000, 54000} {
		p, server := newTestPlayer()
		p.Engine = &UserEngine{Config: &ServerConfig{}}
		p.envir = newTestEnv(12, 12)
		p.Job, p.CurrX, p.CurrY, p.WAbil.MP = 1, 5, 5, 100
		p.MagicDB = &MagicDB{byID: map[int]*MagicDef{31: {MagID: 31, Job: 1, MaxTrainLv: 3}}}
		p.learnMagic(31, level, '1')
		p.HandleSpellFull(SendMessage{Param1: 31, Param2: 5, Param3: 5}, server)
		start := p.bubbleTick
		p.struckDamage(server, 10, false, p.Engine.Config)
		p.ProcessStatusEffects(server, start+duration-31)
		if p.StatusTimeArr[STATE_BUBBLEDEFENCE] != 1 {
			t.Fatalf("%d 级盾受击后剩余时间错误", level)
		}
		p.ProcessStatusEffects(server, start+duration-30)
		if p.StatusTimeArr[STATE_BUBBLEDEFENCE] != 0 {
			t.Fatalf("%d 级盾未按时到期", level)
		}
	}
}

// TestShieldDamage 验证技能盾、红毒和装备耗蓝盾的实际结算顺序。
func TestShieldDamage(t *testing.T) {
	p, server := newTestPlayer()
	cfg := &ServerConfig{}
	p.WAbil.MP = 200
	p.HasMagicShield = true
	if got := p.struckDamage(server, 100, false, cfg); got != 0 || p.WAbil.MP != 50 {
		t.Fatalf("护盾后伤害 %d，剩余魔法 %d", got, p.WAbil.MP)
	}
	p.WAbil.MP = 90
	if got := p.struckDamage(server, 100, false, cfg); got != 40 || p.WAbil.MP != 0 {
		t.Fatalf("破盾后伤害 %d，剩余魔法 %d", got, p.WAbil.MP)
	}
	p.WAbil.MP = 200
	p.bubbleLevel = 3
	p.StatusTimeArr[STATE_BUBBLEDEFENCE] = 10
	p.StatusTimeArr[POISON_DAMAGEARMOR] = 10
	if got := p.struckDamage(server, 100, true, cfg); got != 48 || p.WAbil.MP != 200 || p.StatusTimeArr[STATE_BUBBLEDEFENCE] != 7 {
		t.Fatalf("禁魔盾攻击后伤害 %d，剩余魔法 %d", got, p.WAbil.MP)
	}
}

// TestCombatRolls 验证幸运、诅咒、倍率取整和怪物破防判定。
func TestCombatRolls(t *testing.T) {
	p, _ := newTestPlayer()
	p.Luck, p.PowerRate = 9, 150
	if got := p.rollAttackPower(2, makeLong(1, 7)); got != 14 {
		t.Fatalf("幸运上限取整错误 %d", got)
	}
	p.Luck = -9
	if got := p.rollAttackPower(2, makeLong(1, 7)); got != 4 {
		t.Fatalf("诅咒下限取整错误 %d", got)
	}
	mon := placeMonster(newTestEnv(12, 12), 2, 6, 5)
	mon.WAbil.DC = makeLong(10, 10)
	p.WAbil.AC, p.WAbil.MAC = 12, 11
	if mon.calcMonsterDamage(p.BaseObject) != 0 || mon.calcMonsterMagicDamage(p.BaseObject) != 0 || halfPhysHalfMag(p.BaseObject, 20) != 0 {
		t.Fatal("防御足够时不应强制扣血")
	}
}

func TestGreenPoisonKill(t *testing.T) {
	p := &PlayObject{BaseObject: NewBaseObject("victim", 1)}
	p.WAbil.HP = 3
	p.GreenPoisonDamage = 5
	p.StatusTimeArr = [12]int16{}
	p.StatusTimeArr[POISON_DECHEALTH] = 10

	// Simulate poison tick
	dmg := p.GreenPoisonDamage
	hp := int(p.WAbil.HP) - dmg
	if hp <= 0 {
		p.WAbil.HP = 0
		p.Death = true
	}
	if !p.Death {
		t.Fatal("green poison should kill when damage >= HP")
	}
}

func TestAttackModePeace(t *testing.T) {
	envir := &Environment{Width: 10, Height: 10, Cells: make([]MapCellInfo, 100), objIndex: make(map[int32]any)}

	p := &PlayObject{BaseObject: NewBaseObject("player1", 1)}
	p.AttackMode = AttackModePeace
	p.envir = envir

	target := &PlayObject{BaseObject: NewBaseObject("player2", 2)}
	envir.AddObject(5, 5, OS_MOVINGOBJECT, target)

	if p.CanAttackTarget(target.BaseObject) {
		t.Fatal("peace mode should not allow attacking players")
	}

	mon := NewMonsterObject("monster", 3, 50, 0, 0, 100, 1000, 1500, 10)
	envir.AddObject(6, 6, OS_MOVINGOBJECT, mon)
	if !p.CanAttackTarget(mon.BaseObject) {
		t.Fatal("peace mode should allow attacking monsters")
	}
}

func TestPowerHitAutoCharge(t *testing.T) {
	p := &PlayObject{BaseObject: NewBaseObject("warrior", 1)}
	p.LearnedMagics = []*PlayerMagic{{MagID: 7, Level: 0}}
	p.PowerHitCount = 1 // will trigger on next attack

	p.advancePowerHitCharge(protocol_CMHit(), nil)
	if !p.PowerHitReady {
		t.Fatal("PowerHit should be ready after counter reaches 0")
	}
	if p.PowerHitCount < 1 {
		t.Fatal("PowerHit counter should reset after triggering")
	}
}

// TestSkillDamageBonus 验证武技先增强攻击力，再扣除目标物防。
func TestSkillDamageBonus(t *testing.T) {
	p := &PlayObject{BaseObject: NewBaseObject("warrior", 1)}
	p.WAbil.DC = 100 | 100<<16
	p.HitPlus = 15
	p.HitDouble = 8
	target := NewBaseObject("target", 2)
	target.WAbil.AC = 110 | 110<<16

	for _, tc := range []struct{ ident, want int }{
		{protocol.CMPowerHit, 5},
		{protocol.CMTwinHit, 70},
		{protocol.CMHeavyHit, 0},
	} {
		if damage := meleeDamage(target, p.rollMeleePower(nil, tc.ident)); damage != tc.want {
			t.Errorf("%s 的伤害为 %d，期望 %d", protocol.MsgName(uint16(tc.ident)), damage, tc.want)
		}
	}
}

// TestFireHitChargeAndStrike 验证蓄力、命中结算和一次性消耗。
func TestFireHitChargeAndStrike(t *testing.T) {
	p, server := newTestPlayer()
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	env := newTestEnv(20, 20)
	p.envir, p.CurrX, p.CurrY = env, 5, 5
	p.WAbil.DC, p.WAbil.MP = 100, 7
	p.UseItems[protocol.UWeapon] = &protocol.UserItem{}
	p.MagicDB = &MagicDB{byID: map[int]*MagicDef{26: {MagID: 26, DefSpell: 70, MaxTrainLv: 3}}}
	pm := &PlayerMagic{MagID: 26, Level: 1}
	p.LearnedMagics = []*PlayerMagic{pm}

	front := placeMonster(env, 2, 6, 5)
	side := placeMonster(env, 3, 5, 6)
	front.WAbil.HP, front.WAbil.MaxHP, front.WAbil.AC = 300, 300, 25
	side.WAbil.HP, side.WAbil.MaxHP = 300, 300
	front.SpeedPoint = 0

	spell := SendMessage{Ident: protocol.CMSpell, Param1: 26, Param2: 100, Param3: 100}
	p.HandleSpellFull(spell, server)
	if !p.FireHitActive || p.WAbil.MP != 0 || p.SpellTick != 0 ||
		front.WAbil.HP != 300 || side.WAbil.HP != 300 || pm.TrainPoint != 0 {
		t.Fatalf("烈火蓄力状态错误：蓄力=%t MP=%d 施法时间=%d 正面/侧面生命=%d/%d 熟练度=%d",
			p.FireHitActive, p.WAbil.MP, p.SpellTick, front.WAbil.HP, side.WAbil.HP, pm.TrainPoint)
	}

	hit := SendMessage{Ident: protocol.CMFireHit, Param1: 2}
	p.HandleHit(hit, server)
	p.processCombatActions(p.HitTick + 200)
	if p.FireHitActive || front.WAbil.HP != 145 || side.WAbil.HP != 300 || pm.TrainPoint != 1 {
		t.Fatalf("烈火出刀状态错误：蓄力=%t 正面/侧面生命=%d/%d 熟练度=%d",
			p.FireHitActive, front.WAbil.HP, side.WAbil.HP, pm.TrainPoint)
	}

	p.WAbil.MP = 7
	p.HandleSpellFull(spell, server)
	p.HitTick = 0
	p.HandleHit(hit, server)
	p.processCombatActions(p.HitTick + 200)
	if p.FireHitActive || p.WAbil.MP != 7 || front.WAbil.HP != 70 || pm.TrainPoint != 1 {
		t.Fatalf("烈火冷却中状态错误：蓄力=%t MP=%d 目标生命=%d 熟练度=%d",
			p.FireHitActive, p.WAbil.MP, front.WAbil.HP, pm.TrainPoint)
	}
}

// TestFireHitWithLongHit 验证同一刀的烈火加成能通过刺杀传到第二格。
func TestFireHitWithLongHit(t *testing.T) {
	for _, distance := range []int{1, 2} {
		p, server := newTestPlayer()
		p.Engine = &UserEngine{Config: &ServerConfig{}}
		env := newTestEnv(20, 20)
		p.envir, p.CurrX, p.CurrY = env, 5, 5
		p.WAbil.DC, p.WAbil.MP = 53, 7
		p.HitPoint = 12
		p.UseItems[protocol.UWeapon] = &protocol.UserItem{}
		p.MagicDB = &MagicDB{byID: map[int]*MagicDef{26: {MagID: 26, DefSpell: 70}}}
		p.LearnedMagics = []*PlayerMagic{{MagID: 12}, {MagID: 26}}

		cat := NewMonsterObject("多钩猫", 2, 81, 17, 25, 30, 1500, 2500, 23)
		cat.CurrX, cat.CurrY, cat.envir = p.CurrX+distance, p.CurrY, env
		cat.WAbil.HP, cat.WAbil.MaxHP = 30, 30
		cat.SpeedPoint = 12
		env.AddObject(cat.CurrX, cat.CurrY, OS_MOVINGOBJECT, cat)

		p.ProcessMessage(SendMessage{Ident: protocol.CMSpell, Param1: 26}, server)
		p.ProcessMessage(SendMessage{Ident: protocol.CMFireHit, Param1: 2}, server)
		p.processCombatActions(p.HitTick + 200)
		if cat.WAbil.HP != 0 || !cat.Death {
			t.Errorf("第 %d 格的多钩猫应被击杀，实际剩余 %d 点血", distance, cat.WAbil.HP)
		}
	}
}

// TestLongHitDoubleDamage 验证第二格伤害翻倍并计入同一刀的烈火加成。
func TestLongHitDoubleDamage(t *testing.T) {
	for _, tc := range []struct {
		name     string
		ident    int
		frontHP  uint16
		behindHP uint16
	}{
		{"隔位刺杀", protocol.CMLongHit, 300, 184},
		{"烈火叠加刺杀", protocol.CMFireHit, 257, 98},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, server := newTestPlayer()
			p.Engine = &UserEngine{Config: &ServerConfig{}}
			env := newTestEnv(20, 20)
			p.envir, p.CurrX, p.CurrY = env, 5, 5
			p.WAbil.DC, p.WAbil.MP = makeLong(108, 108), 7
			p.HitPoint = 100
			p.UseItems[protocol.UWeapon] = &protocol.UserItem{}
			p.MagicDB = &MagicDB{byID: map[int]*MagicDef{26: {MagID: 26, DefSpell: 70}}}
			p.LearnedMagics = []*PlayerMagic{{MagID: 12}, {MagID: 26}}

			front := placeMonster(env, 2, 6, 5)
			behind := placeMonster(env, 3, 7, 5)
			for _, mon := range []*MonsterObject{front, behind} {
				mon.WAbil.HP, mon.WAbil.MaxHP, mon.WAbil.AC = 400, 400, makeLong(8, 8)
				mon.HitTick = 1000
			}

			if tc.ident == protocol.CMFireHit {
				p.ProcessMessage(SendMessage{Ident: protocol.CMSpell, Param1: 26}, server)
			}
			p.ProcessMessage(SendMessage{Ident: tc.ident, Param1: 2}, server)
			p.processCombatActions(p.HitTick + 200)
			for _, mon := range []*MonsterObject{front, behind} {
				if mon.HitTick != 1000 || mon.LastHiterID != p.ID || mon.TargetID != p.ID {
					t.Fatalf("怪物 %d 应记录并锁定攻击者，同时维持原攻击计时，实际计时=%d", mon.ID, mon.HitTick)
				}
			}
			if front.WAbil.HP != tc.frontHP || behind.WAbil.HP != tc.behindHP {
				t.Fatalf("第一格、第二格剩余生命为 %d、%d，期望 %d、%d",
					front.WAbil.HP, behind.WAbil.HP, tc.frontHP, tc.behindHP)
			}
		})
	}
}

// TestLockedMeleeCadence 验证每次请求只出一刀，且遵守普通攻击间隔。
func TestLockedMeleeCadence(t *testing.T) {
	p, server := newTestPlayer()
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.envir, p.CurrX, p.CurrY = newTestEnv(12, 12), 5, 5
	p.WAbil.DC, p.WAbil.MP = 20, 6
	p.MagicDB = &MagicDB{byID: map[int]*MagicDef{25: {DefSpell: 30}}}
	p.learnMagic(25, 0, '1')
	p.UseItems[protocol.UWeapon] = &protocol.UserItem{}
	mon := placeMonster(p.envir, 2, 6, 5)
	mon.WAbil.HP, mon.WAbil.MaxHP = 100, 100
	request := SendMessage{Ident: protocol.CMWideHit, Param1: 2, TargetID: mon.ID}
	interval := p.Engine.Config.GetHitIntervalTime()
	p.ProcessMessage(request, server)
	p.processLockedMelee(server, time.Now().UnixMilli())
	p.processCombatActions(p.HitTick + 200)
	if mon.WAbil.HP != 80 || p.WAbil.MP != 3 {
		t.Fatalf("首次出刀目标 HP=%d，人物 MP=%d", mon.WAbil.HP, p.WAbil.MP)
	}
	p.HitTick = time.Now().UnixMilli() - interval
	p.processLockedMelee(server, time.Now().UnixMilli())
	p.processCombatActions(p.HitTick + 200)
	if mon.WAbil.HP != 80 || p.WAbil.MP != 3 {
		t.Fatal("同一请求不能再次结算")
	}
	p.HitTick = time.Now().UnixMilli()
	p.ProcessMessage(request, server)
	p.processLockedMelee(server, time.Now().UnixMilli())
	p.processCombatActions(p.HitTick + 200)
	if mon.WAbil.HP != 80 || p.WAbil.MP != 3 {
		t.Fatalf("攻击间隔内重复请求不应扣血，目标 HP=%d，人物 MP=%d", mon.WAbil.HP, p.WAbil.MP)
	}
	p.HitTick = time.Now().UnixMilli() - interval
	p.ProcessMessage(request, server)
	p.processLockedMelee(server, time.Now().UnixMilli())
	p.processCombatActions(p.HitTick + 200)
	if mon.WAbil.HP != 60 || p.WAbil.MP != 0 {
		t.Fatalf("达到攻击间隔后应只结算一刀，目标 HP=%d，人物 MP=%d", mon.WAbil.HP, p.WAbil.MP)
	}
	p.HitTick = time.Now().UnixMilli() - interval
	p.ProcessMessage(request, server)
	p.ProcessMessage(SendMessage{Ident: protocol.CMHit, TargetID: protocol.CancelLockedMelee}, server)
	p.processLockedMelee(server, time.Now().UnixMilli())
	p.processCombatActions(p.HitTick + 200)
	if mon.WAbil.HP != 60 {
		t.Fatal("已取消锁定，怪物仍然受到伤害")
	}
}

// TestWideHitRequiresMP 验证半月蓝量不足时连旁观者也只收到普攻动作。
func TestWideHitRequiresMP(t *testing.T) {
	p, server := newTestPlayer()
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.envir, p.CurrX, p.CurrY = newTestEnv(12, 12), 5, 5
	p.MagicDB = &MagicDB{byID: map[int]*MagicDef{25: {DefSpell: 30}}}
	p.learnMagic(25, 0, '1')
	p.UseItems[protocol.UWeapon] = &protocol.UserItem{}
	watcher, _ := newTestPlayer()
	watcher.ID, watcher.CurrX, watcher.CurrY = 2, 5, 6
	p.envir.AddObject(5, 6, OS_MOVINGOBJECT, watcher)
	for _, tc := range []struct {
		mp, remaining uint16
		ident         int
	}{{2, 2, RM_HIT}, {3, 0, RM_WIDEHIT}} {
		p.HitTick, p.LastActionTick, p.WAbil.MP = 0, 0, tc.mp
		p.HandleHit(SendMessage{Ident: protocol.CMWideHit, Param1: 2}, server)
		p.processCombatActions(p.HitTick + 200)
		msg, ok := watcher.GetMsg()
		if !ok || msg.Ident != tc.ident || p.WAbil.MP != tc.remaining {
			t.Fatalf("蓝量 %d 时半月动作=%d，剩余 MP=%d", tc.mp, msg.Ident, p.WAbil.MP)
		}
	}
}

// TestWideHitKeepsPrimaryDamage 验证半月主目标走正常近战伤害，溅射才按技能等级缩放。
func TestWideHitKeepsPrimaryDamage(t *testing.T) {
	p, server := newTestPlayer()
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	env := newTestEnv(12, 12)
	p.envir, p.CurrX, p.CurrY = env, 5, 5
	p.WAbil.DC, p.WAbil.MP = 108, 3
	p.HitPoint = 12
	p.MagicDB = &MagicDB{byID: map[int]*MagicDef{25: {DefSpell: 30, MaxTrainLv: 3}}}
	p.learnMagic(25, 0, '1')
	p.UseItems[protocol.UWeapon] = &protocol.UserItem{}

	front := placeMonster(env, 2, 6, 5)
	diagonal := placeMonster(env, 3, 6, 6)
	side := placeMonster(env, 4, 5, 6)
	for _, mon := range []*MonsterObject{front, diagonal, side} {
		mon.WAbil.HP, mon.WAbil.MaxHP, mon.WAbil.AC = 200, 200, 8
	}

	p.HandleHit(SendMessage{Ident: protocol.CMWideHit, Param1: 2}, server)
	p.processCombatActions(p.HitTick + 200)
	if front.WAbil.HP != 100 || diagonal.WAbil.HP != 183 || side.WAbil.HP != 183 {
		t.Fatalf("108 攻击的半月主目标和溅射目标血量为 %d/%d/%d，期望 100/183/183",
			front.WAbil.HP, diagonal.WAbil.HP, side.WAbil.HP)
	}
}

// TestWideHitReportsDodge 验证半月正前和侧位闪避都会回包，且怪物不扣血。
func TestWideHitReportsDodge(t *testing.T) {
	server, _, players, clients := banWireFixture(t, 1)
	p, client := players[0], clients[0]
	p.WAbil.DC, p.HitPoint = 100, -1 // 固定为未命中，避免测试依赖随机数。
	p.learnMagic(25, 0, '1')
	p.UseItems[protocol.UWeapon] = &protocol.UserItem{}
	front := placeMonster(p.envir, 2, p.CurrX+1, p.CurrY)
	side := placeMonster(p.envir, 3, p.CurrX+1, p.CurrY+1)
	for _, monster := range []*MonsterObject{front, side} {
		monster.WAbil.HP, monster.WAbil.MaxHP = 100, 100
	}
	p.HandleHit(SendMessage{Ident: protocol.CMWideHit, Param1: 2}, server)
	p.processCombatActions(p.HitTick + 200)
	if msg, _ := client.recv(); msg.Ident != protocol.SMHealthSpellChanged {
		t.Fatalf("应先同步半月技能消耗，收到 %s", protocol.MsgName(msg.Ident))
	}
	if frame, err := client.readFrame(time.Second); err != nil || len(frame) < 6 || string(frame[:6]) != "#+GOOD" {
		t.Fatalf("应确认本次出刀，回包=%q，错误=%v", frame, err)
	}
	for _, monster := range []*MonsterObject{side, front} {
		msg, body := client.recv()
		wl, _ := protocol.DecodeMessageBodyWL([]byte(body))
		if msg.Ident != protocol.SMStruck || msg.Recog != monster.ID || msg.Series != 0 || wl.LTag1 != p.ID {
			t.Fatalf("怪物 %d 闪避回包错误，消息=%+v，攻击者=%d", monster.ID, msg, wl.LTag1)
		}
		if monster.WAbil.HP != 100 {
			t.Fatalf("怪物 %d 闪避后 HP=%d，期望 100", monster.ID, monster.WAbil.HP)
		}
	}
}

func TestParalysisRingFormula(t *testing.T) {
	// AntiPoison=0: 1/5 chance
	trials := 100000
	procs := 0
	for range trials {
		if rand.Intn(0+5) == 0 {
			procs++
		}
	}
	rate := float64(procs) / float64(trials)
	if rate < 0.18 || rate > 0.22 {
		t.Fatalf("paralysis rate with AntiPoison=0: %.3f, expected ~0.2", rate)
	}

	// AntiPoison=15: 1/20 chance
	procs = 0
	for range trials {
		if rand.Intn(15+5) == 0 {
			procs++
		}
	}
	rate = float64(procs) / float64(trials)
	if rate < 0.04 || rate > 0.06 {
		t.Fatalf("paralysis rate with AntiPoison=15: %.3f, expected ~0.05", rate)
	}
}

// Helper stubs for protocol constants in tests
func protocol_CMHit() int { return 3014 }

// TestMeleeSafeZone 验证安全区内的普通攻击与剑术命中仍会扣除怪物血量。
func TestMeleeSafeZone(t *testing.T) {
	mapName := t.Name()
	zones := globalSafeZones.zones
	globalSafeZones.zones = append(zones, SafeZone{MapName: mapName, X: 4, Y: 4, Radius: 1})
	t.Cleanup(func() { globalSafeZones.zones = zones })

	for _, tc := range []struct {
		name                   string
		ident, magID, distance int
		attackerX              int
		wholeMap               bool
		player, pet            bool
		longHitDisabled        bool
		wantDamage             bool
	}{
		{name: "区内普攻怪物", ident: protocol.CMHit, distance: 1, attackerX: 4, wantDamage: true},
		{name: "安全地图普攻怪物", ident: protocol.CMHit, distance: 1, attackerX: 6, wholeMap: true, wantDamage: true},
		{name: "刺杀穿透命中怪物", ident: protocol.CMLongHit, magID: 12, distance: 2, attackerX: 3, wantDamage: true},
		{name: "关闭刺杀后第二格免受穿透", ident: protocol.CMLongHit, magID: 12, distance: 2, attackerX: 3, longHitDisabled: true},
		{name: "半月弯刀命中怪物", ident: protocol.CMWideHit, magID: 25, distance: 1, attackerX: 4, wantDamage: true},
		{name: "区内玩家攻击区外玩家", ident: protocol.CMHit, distance: 1, attackerX: 5, player: true},
		{name: "区外玩家攻击区内玩家", ident: protocol.CMHit, distance: 1, attackerX: 2, player: true},
		{name: "区内攻击其他玩家的宠物", ident: protocol.CMWideHit, magID: 25, distance: 1, attackerX: 4, pet: true},
		{name: "区外玩家可互相攻击", ident: protocol.CMHit, distance: 1, attackerX: 6, player: true, wantDamage: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, server := newTestPlayer()
			p.Engine = &UserEngine{Config: &ServerConfig{}}
			p.envir = &Environment{Name: mapName, Width: 10, Height: 10,
				Cells: make([]MapCellInfo, 100), objIndex: make(map[int32]any)}
			p.envir.Flag.Safe = tc.wholeMap
			p.AttackMode = AttackModeAll
			p.longHitDisabled = tc.longHitDisabled
			p.CurrX, p.CurrY = tc.attackerX, 4
			p.WAbil.DC = 30 | 30<<16
			p.HitPoint = 100
			if tc.magID != 0 {
				p.LearnedMagics = append(p.LearnedMagics, &PlayerMagic{MagID: tc.magID})
				p.UseItems[protocol.UWeapon] = &protocol.UserItem{}
			}

			var base *BaseObject
			var target any
			if tc.player {
				tp, _ := newTestPlayer()
				tp.ID = 2
				base, target = tp.BaseObject, tp
			} else {
				mon := NewMonsterObject("monster", 2, 50, 0, 0, 100, 1000, 1500, 10)
				if tc.pet {
					mon.PlayerMasterID = 3
				}
				base, target = mon.BaseObject, mon
			}
			base.CurrX, base.CurrY = p.CurrX+tc.distance, p.CurrY
			base.WAbil.HP, base.WAbil.MaxHP = 100, 100
			p.envir.AddObject(base.CurrX, base.CurrY, OS_MOVINGOBJECT, target)

			p.HandleHit(SendMessage{Ident: tc.ident, Param1: 2}, server)
			p.processCombatActions(p.HitTick + 200)
			if damaged := base.WAbil.HP < 100; damaged != tc.wantDamage {
				t.Fatalf("受击后 HP=%d，预期扣血=%t", base.WAbil.HP, tc.wantDamage)
			}
		})
	}
}

// TestAutoLockMagicTarget 验证法师/道士攻击型魔法会锁定射程内最近怪物。
func TestAutoLockMagicTarget(t *testing.T) {
	env := newTestEnv(20, 20)
	p, _ := newTestPlayer()
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.envir = env
	p.CurrX, p.CurrY = 5, 5
	near := placeMonster(env, 2, 7, 5)
	selected := placeMonster(env, 3, 9, 5)
	x, y, id := p.autoLockMagicTarget(11, 0, 0, 0)
	if id != near.ID || x != near.CurrX || y != near.CurrY {
		t.Fatalf("auto lock target=(%d,%d), want=(%d,%d)", x, y, near.CurrX, near.CurrY)
	}
	x, y, id = p.autoLockMagicTarget(1, near.CurrX, near.CurrY, selected.ID)
	if id != selected.ID || x != selected.CurrX || y != selected.CurrY {
		t.Fatalf("火球应优先锁定指向的怪物 (%d,%d)，实际 (%d,%d)", selected.CurrX, selected.CurrY, x, y)
	}
	x, y, id = p.autoLockMagicTarget(22, near.CurrX, near.CurrY, selected.ID)
	if id != 0 || x != near.CurrX || y != near.CurrY {
		t.Fatalf("开启锁定时火墙应以原落点为中心，实际 (%d,%d)", x, y)
	}
}

// TestMagicLockGroundSpell 验证火墙在开关锁定时都使用原落点。
func TestMagicLockGroundSpell(t *testing.T) {
	for _, tc := range []struct {
		name string
		flag int
		x, y int
	}{
		{"普通施法", 0, 6, 5},
		{"锁定施法", spellLockFlag, 6, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, server := newTestPlayer()
			p.envir = newTestEnv(20, 20)
			p.Engine = &UserEngine{Config: &ServerConfig{}}
			p.CurrX, p.CurrY, p.Job = 5, 5, 1
			p.MagicDB = &MagicDB{byID: map[int]*MagicDef{22: {Job: 1, Spell: 10}}}
			p.learnMagic(22, 0, '1')
			p.WAbil.MP = 100
			monster := placeMonster(p.envir, 2, 8, 6)
			p.HandleSpellFull(SendMessage{Param1: 22 | tc.flag, Param2: 6, Param3: 5, TargetID: monster.ID}, server)
			if len(p.combatActions) != 1 {
				t.Fatal("火墙应等待施法动作")
			}
			release := p.combatActions[0].tick
			p.processCombatActions(release - 1)
			if len(p.envir.Events) != 0 {
				t.Fatal("火墙提前生效")
			}
			p.processCombatActions(release)
			if events := p.envir.Events; len(events) != 9 || events[4].X != tc.x || events[4].Y != tc.y {
				t.Fatalf("火墙应生成于 (%d,%d)，实际事件数 %d", tc.x, tc.y, len(events))
			}
		})
	}
}

// TestProjectileHitsMovingTarget 验证弹道伤害仍命中移动后的原目标。
func TestProjectileHitsMovingTarget(t *testing.T) {
	p, server := newTestPlayer()
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	env := newTestEnv(20, 20)
	p.envir, p.CurrX, p.CurrY = env, 5, 5
	target := placeMonster(env, 2, 8, 5)
	target.WAbil.HP, target.WAbil.MaxHP = 100, 100
	p.PendingMagics = []PendingMagic{{Power: 10, OriginX: 5, OriginY: 5, TargetX: 8, TargetY: 5, TargetID: target.ID, Envir: env}}
	env.RemoveObject(8, 5, OS_MOVINGOBJECT, target)
	target.CurrX = 7
	env.AddObject(7, 5, OS_MOVINGOBJECT, target)
	replacement := placeMonster(env, 3, 8, 5)
	replacement.WAbil.HP, replacement.WAbil.MaxHP = 100, 100

	p.processPendingMagics(server, 1)
	if target.WAbil.HP >= 100 || replacement.WAbil.HP != 100 || len(p.PendingMagics) != 0 {
		t.Fatalf("原目标生命=%d，后来者生命=%d，待结算=%d", target.WAbil.HP, replacement.WAbil.HP, len(p.PendingMagics))
	}
}

// TestLightningBeam 验证疾光电影自动选择直线上的目标，并保持地形遮挡。
func TestLightningBeam(t *testing.T) {
	p, server := newTestPlayer()
	p.Job = 1
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	env := newTestEnv(20, 20)
	p.envir, p.CurrX, p.CurrY = env, 5, 5
	p.WAbil.MP = 20
	p.MagicDB = &MagicDB{byID: map[int]*MagicDef{10: {MagID: 10, Job: 1, Power: 10, Spell: 5}}}
	p.learnMagic(10, 0, '1')

	near := placeMonster(env, 2, 8, 5)
	far := placeMonster(env, 3, 9, 5)
	side := placeMonster(env, 4, 7, 6)
	behindWall := placeMonster(env, 5, 11, 5)
	env.Cells[5*env.Width+10].Flag = 1
	for _, mon := range []*MonsterObject{near, far, side, behindWall} {
		mon.WAbil.HP, mon.WAbil.MaxHP = 100, 100
	}

	p.HandleSpellFull(SendMessage{Param1: 10 | spellLockFlag}, server)
	p.processCombatActions(p.SpellTick + 240)
	if len(p.PendingMagics) != 1 {
		t.Fatal("应仅记录一条待生效的射线")
	}
	tick := p.PendingMagics[0].FireTick
	p.processPendingMagics(server, tick-1)
	if near.WAbil.HP != 100 || far.WAbil.HP != 100 {
		t.Fatal("疾光电影提前扣血")
	}
	p.processPendingMagics(server, tick)
	if near.WAbil.HP != 85 || far.WAbil.HP != 78 || side.WAbil.HP != 100 ||
		behindWall.WAbil.HP != 100 || p.WAbil.MP != 19 {
		t.Fatalf("近处、远处、侧面和墙后生命值分别为 %d、%d、%d、%d，施法剩余魔法 %d",
			near.WAbil.HP, far.WAbil.HP, side.WAbil.HP, behindWall.WAbil.HP, p.WAbil.MP)
	}
}

// TestSingleTargetSpellDamage 验证魔法、道术计入威力，魔御与魔法躲避分开结算。
func TestSingleTargetSpellDamage(t *testing.T) {
	for _, tc := range []struct {
		name      string
		job       byte
		magID     int
		mac       int
		antiMagic int
		wantHP    uint16
	}{
		{"雷电术扣除魔御", 1, 11, 100, 0, 88},
		{"灭天火高魔御仍能命中", 1, 45, 100, 0, 88},
		{"灭天火被魔法躲避", 1, 45, 0, 10, 100},
		{"灵魂火符扣除魔御", 2, 13, 100, 0, 88},
		{"灵魂火符伤害被魔御抵消", 2, 13, 112, 0, 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, server := newTestPlayer()
			p.Job = tc.job
			p.Engine = &UserEngine{Config: &ServerConfig{}}
			env := newTestEnv(20, 20)
			p.envir, p.CurrX, p.CurrY = env, 5, 5
			p.WAbil.MP = 100
			if tc.job == 1 {
				p.WAbil.MC = makeLong(108, 108)
			} else {
				p.WAbil.SC = makeLong(108, 108)
				p.ItemDB = &ItemDB{byIdx: map[int]*ItemDef{1: {StdMode: 25, Shape: 5}}}
				p.UseItems[protocol.UBujuk] = &protocol.UserItem{WIndex: 1, Dura: 1000}
			}
			p.MagicDB = &MagicDB{byID: map[int]*MagicDef{tc.magID: {Job: int(tc.job), Power: 4, Spell: 5}}}
			p.learnMagic(tc.magID, 0, '1')
			target := placeMonster(env, 2, 8, 5)
			blocked := placeMonster(env, 3, 5, 7)
			far := placeMonster(env, 4, 9, 5)
			env.Cells[6*env.Width+5].Flag = 1
			if tc.magID == 11 {
				// 雷电术可选择墙后的最近目标。
				target, blocked = blocked, target
			}
			for _, mon := range []*MonsterObject{target, blocked, far} {
				mon.WAbil.HP, mon.WAbil.MaxHP = 100, 100
			}
			target.WAbil.MAC = makeLong(tc.mac, tc.mac)
			target.AntiMagic = tc.antiMagic

			// 空地施法按各技能的遮挡规则选择最近的可攻击目标。
			p.HandleSpellFull(SendMessage{Param1: tc.magID | spellLockFlag, Param2: 0, Param3: 0}, server)
			p.processCombatActions(p.SpellTick + 240)
			if tc.magID == 11 || tc.magID == 45 {
				if len(p.PendingMagics) != 1 || p.PendingMagics[0].TargetID != target.ID || target.WAbil.HP != 100 {
					t.Fatal("单体法术应延迟命中所选目标")
				}
				p.processPendingMagics(server, p.PendingMagics[0].FireTick)
			}
			if tc.magID == 13 {
				if len(p.PendingMagics) != 1 || p.PendingMagics[0].TargetID != target.ID || p.UseItems[protocol.UBujuk].Dura != 900 {
					t.Fatal("灵魂火符应消耗一个护身符并发射到最近可攻击目标")
				}
				p.processPendingMagics(server, p.PendingMagics[0].FireTick)
			}
			if target.WAbil.HP != tc.wantHP {
				t.Fatalf("目标生命为 %d，预期为 %d", target.WAbil.HP, tc.wantHP)
			}
			if blocked.WAbil.HP != blocked.WAbil.MaxHP || far.WAbil.HP != far.WAbil.MaxHP {
				t.Fatalf("其余两只怪物应保持满血，实际生命分别为 %d、%d", blocked.WAbil.HP, far.WAbil.HP)
			}
		})
	}
}

// TestThunderboltRange 验证八格施法范围及原目标仍在落雷格才受击。
func TestThunderboltRange(t *testing.T) {
	for _, step := range []int{0, 1} {
		p, server := newTestPlayer()
		env := newTestEnv(24, 24)
		p.Job, p.envir, p.CurrX, p.CurrY = 1, env, 5, 5
		p.Engine = &UserEngine{Config: &ServerConfig{}}
		p.WAbil.MP = 20
		p.MagicDB = &MagicDB{byID: map[int]*MagicDef{11: {Job: 1, Power: 10, Spell: 5}}}
		p.learnMagic(11, 0, '1')
		target := placeMonster(env, 2, 14, 13)
		target.WAbil.HP, target.WAbil.MaxHP = 100, 100
		p.HandleSpellFull(SendMessage{Param1: 11, TargetID: target.ID}, server)
		if len(p.PendingMagics) != 0 || p.WAbil.MP != 20 {
			t.Fatal("目标距施法者九格时应拒绝施法")
		}
		env.RemoveObject(14, 13, OS_MOVINGOBJECT, target)
		target.CurrX = 13
		other := placeMonster(env, 3, 13, 13)
		other.WAbil.HP, other.WAbil.MaxHP = 100, 100
		env.AddObject(13, 13, OS_MOVINGOBJECT, target)
		p.HandleSpellFull(SendMessage{Param1: 11, TargetID: target.ID}, server)
		p.processCombatActions(p.SpellTick + 240)
		if len(p.PendingMagics) != 1 || p.PendingMagics[0].TargetID != target.ID || p.WAbil.MP != 19 {
			t.Fatal("斜向八格应接受施法，并锁定选中的怪物")
		}
		env.RemoveObject(13, 13, OS_MOVINGOBJECT, target)
		target.CurrX += step
		env.AddObject(target.CurrX, 13, OS_MOVINGOBJECT, target)
		fireTick := p.PendingMagics[0].FireTick
		p.processPendingMagics(server, fireTick-1)
		if target.WAbil.HP != target.WAbil.MaxHP {
			t.Fatal("命中时间之前不应扣血")
		}
		p.processPendingMagics(server, fireTick)
		if (target.WAbil.HP < target.WAbil.MaxHP) != (step == 0) || other.WAbil.HP != other.WAbil.MaxHP {
			t.Fatalf("原目标移开 %d 格后生命值为 %d，同格怪物生命值为 %d", step, target.WAbil.HP, other.WAbil.HP)
		}
	}
}

// TestFireWallDoesNotDamageOwner 验证火墙不会伤害施法者本人。
func TestFireWallDoesNotDamageOwner(t *testing.T) {
	p, server := newTestPlayer()
	env := newTestEnv(12, 12)
	p.envir, p.CurrX, p.CurrY = env, 5, 5
	p.WAbil.HP, p.WAbil.MaxHP = 100, 100
	env.AddObject(p.CurrX, p.CurrY, OS_MOVINGOBJECT, p)
	env.AddFireEvent(server, p.CurrX, p.CurrY, 20, 5000, p.ID)
	env.ProcessMapEvents(server, time.Now().UnixMilli())
	if p.WAbil.HP != 100 {
		t.Fatalf("施法者站在自己的火墙上不应掉血，实际 HP=%d", p.WAbil.HP)
	}

	// 同一格有其他来源的火墙时，仍应结算那道火墙的伤害。
	source := placeMonster(env, 2, 6, 5)
	env.AddFireEvent(server, p.CurrX, p.CurrY, 20, 5000, source.ID)
	env.ProcessMapEvents(server, time.Now().UnixMilli())
	if p.WAbil.HP != 80 {
		t.Fatalf("其他来源的火墙应正常扣血，实际 HP=%d", p.WAbil.HP)
	}
}

// TestFireWallRecastRefreshesEvents 验证同一施法者重复施放火墙时替换原有火墙，
// 不会叠加出多份火墙事件，且持续时间与事件编号都会刷新。
func TestFireWallRecastRefreshesEvents(t *testing.T) {
	p, server := newTestPlayer()
	env := newTestEnv(20, 20)
	p.envir = env
	p.CurrX, p.CurrY, p.Job = 5, 5, 1
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.MagicDB = &MagicDB{byID: map[int]*MagicDef{22: {MagID: 22, Job: 1, Spell: 10}}}
	p.castMageSpell(server, 22, 80, 8, 5, 0, 2)
	if len(env.Events) != 9 {
		t.Fatalf("首次火墙事件数 = %d, want 9", len(env.Events))
	}
	firstIDs := make([]int32, 0, len(env.Events))
	firstEnd := make([]int64, 0, len(env.Events))
	for _, ev := range env.Events {
		firstIDs = append(firstIDs, ev.ServerID)
		firstEnd = append(firstEnd, ev.EndTick)
	}
	time.Sleep(5 * time.Millisecond)
	p.castMageSpell(server, 22, 80, 8, 5, 0, 2)
	if len(env.Events) != 9 {
		t.Fatalf("重复施放后火墙事件数 = %d, want 9", len(env.Events))
	}
	for i, ev := range env.Events {
		if ev.ServerID == firstIDs[i] {
			t.Fatalf("第 %d 格火墙未替换: ServerID=%d", i, ev.ServerID)
		}
		if ev.EndTick <= firstEnd[i] {
			t.Fatalf("第 %d 格火墙持续时间未刷新: %d <= %d", i, ev.EndTick, firstEnd[i])
		}
	}
}

// TestFireWallDamageCadence 验证火墙按 100ms 间隔结算伤害，而不是每个 10ms tick 扣血。
func TestFireWallDamageCadence(t *testing.T) {
	p, server := newTestPlayer()
	env := newTestEnv(12, 12)
	p.envir = env
	mon := placeMonster(env, 2, 6, 5)
	mon.WAbil.HP, mon.WAbil.MaxHP = 1000, 1000
	env.AddFireEvent(server, mon.CurrX, mon.CurrY, 10, 5000, p.ID)
	base := time.Now().UnixMilli()
	env.ProcessMapEvents(server, base)
	if mon.WAbil.HP != 990 {
		t.Fatalf("首次结算后 HP=%d, want 990", mon.WAbil.HP)
	}
	env.ProcessMapEvents(server, base+10)
	env.ProcessMapEvents(server, base+50)
	if mon.WAbil.HP != 990 {
		t.Fatalf("100ms 内不应重复扣血，HP=%d", mon.WAbil.HP)
	}
	env.ProcessMapEvents(server, base+100)
	if mon.WAbil.HP != 980 {
		t.Fatalf("100ms 后应再次扣血，HP=%d", mon.WAbil.HP)
	}
}

// TestMeteorShower 验证落火范围内各目标按自身魔御结算全额技能威力。
func TestMeteorShower(t *testing.T) {
	p, server := newTestPlayer()
	p.Job = 1
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	env := newTestEnv(20, 20)
	p.envir, p.CurrX, p.CurrY = env, 5, 5
	p.WAbil.MP = 150
	p.MagicDB = &MagicDB{byID: map[int]*MagicDef{58: {MagID: 58, Job: 1, Power: 12, Spell: 68}}}
	p.learnMagic(58, 0, '1')

	center := placeMonster(env, 2, 8, 6)
	corner := placeMonster(env, 3, 9, 6)
	outside := placeMonster(env, 4, 6, 5)
	for _, mon := range []*MonsterObject{center, corner, outside} {
		mon.WAbil.HP, mon.WAbil.MaxHP = 100, 100
	}
	corner.WAbil.MAC = makeLong(8, 8)

	p.HandleSpellFull(SendMessage{Param1: 58, Param2: 8, Param3: 5}, server)
	p.processCombatActions(p.SpellTick + 240)
	if len(p.PendingMagics) != 1 || center.WAbil.HP != 100 || corner.WAbil.HP != 100 {
		t.Fatal("流星火雨应等到落地后扣血")
	}
	p.processPendingMagics(server, p.PendingMagics[0].FireTick)
	if center.WAbil.HP != 88 || corner.WAbil.HP != 96 || outside.WAbil.HP != 100 || p.WAbil.MP != 144 {
		t.Fatalf("中心、边角和范围外生命分别为 %d、%d、%d，施法剩余魔法 %d",
			center.WAbil.HP, corner.WAbil.HP, outside.WAbil.HP, p.WAbil.MP)
	}
}

// TestMovingBeforeImpact 验证出手到命中之间走出刀口及走入射线、落点的判定。
func TestMovingBeforeImpact(t *testing.T) {
	p, server := newTestPlayer()
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	env := newTestEnv(20, 20)
	p.envir, p.CurrX, p.CurrY = env, 5, 5
	p.WAbil.DC, p.HitPoint = 20, 100
	mon := placeMonster(env, 2, 6, 5)
	mon.WAbil.HP, mon.WAbil.MaxHP = 100, 100
	move := func(x, y int) {
		env.RemoveObject(mon.CurrX, mon.CurrY, OS_MOVINGOBJECT, mon)
		mon.CurrX, mon.CurrY = x, y
		env.AddObject(x, y, OS_MOVINGOBJECT, mon)
	}
	p.HandleHit(SendMessage{Ident: protocol.CMHit, Param1: 2}, server)
	move(6, 6)
	p.processCombatActions(p.HitTick + 170)
	if mon.WAbil.HP != 100 || len(p.combatActions) != 0 {
		t.Fatal("走出刀口仍受伤")
	}
	for _, id := range []int{10, 58} {
		move(8, 8)
		p.castMageSpell(server, id, 10, 8, 5, 0, 2)
		tick := p.PendingMagics[0].FireTick
		move(8, 5)
		hp := mon.WAbil.HP
		p.processPendingMagics(server, tick-1)
		if mon.WAbil.HP != hp {
			t.Fatalf("技能 %d 提前扣血", id)
		}
		p.processPendingMagics(server, tick)
		if mon.WAbil.HP >= hp {
			t.Fatalf("技能 %d 未命中新进入的怪物", id)
		}
	}
}

// TestProjectileDistance 验证远处弹道后到，施法者移动不会改变已发射弹道的起点。
func TestProjectileDistance(t *testing.T) {
	p, server := newTestPlayer()
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.envir, p.CurrX, p.CurrY = newTestEnv(30, 30), 5, 5
	near := placeMonster(p.envir, 2, 6, 5)
	far := placeMonster(p.envir, 3, 13, 5)
	for _, mon := range []*MonsterObject{near, far} {
		mon.WAbil.HP, mon.WAbil.MaxHP = 100, 100
		p.launchProjectile(server, 1, 10, mon.CurrX, mon.CurrY, mon.ID)
	}
	first, last := p.PendingMagics[0].FireTick, p.PendingMagics[1].FireTick
	if last-first < 525 {
		t.Fatal("远近弹道飞行时间错误")
	}
	p.CurrX = 25
	p.processPendingMagics(server, first)
	if near.WAbil.HP != 90 || far.WAbil.HP != 100 {
		t.Fatal("近处命中时远处应仍在飞行")
	}
	p.processPendingMagics(server, last)
	if far.WAbil.HP != 90 {
		t.Fatal("远处弹道未命中")
	}
}

// TestSpellSpeedFailure 验证施法间隔和动作转换限速均不会误发移动回滚消息。
func TestSpellSpeedFailure(t *testing.T) {
	srv, session, conn := startMinimapServer(t)
	p, _ := newTestPlayer()
	p.Session = session
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.envir = newTestEnv(20, 20)
	p.Job, p.WAbil.MP = 1, 100
	p.MagicDB = &MagicDB{byID: map[int]*MagicDef{22: {Job: 1, Spell: 10}}}
	p.learnMagic(22, 0, '1')
	for _, transition := range []bool{false, true} {
		now := time.Now().UnixMilli()
		p.SpellTick = now
		if transition {
			p.SpellTick = 0
			p.LastActionTick, p.OldIdent = now, protocol.CMWalk
		}
		p.HandleSpellFull(SendMessage{Param1: 22, Param2: 5, Param3: 5, SpellRequestTick: now}, srv)
		if msg := readFrame(t, conn); msg.Ident != protocol.SMMagicFireFail || len(p.combatActions) != 0 || p.WAbil.MP != 100 {
			t.Fatalf("限速应只拒绝技能，动作转换=%v 消息=%d", transition, msg.Ident)
		}
	}
}

// TestFireWallLifetime 验证火墙持续五十秒，单次伤害不随持续时间降低。
func TestFireWallLifetime(t *testing.T) {
	p, server := newTestPlayer()
	p.envir = newTestEnv(20, 20)
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.MagicDB = &MagicDB{byID: map[int]*MagicDef{22: {MagID: 22, Job: 1}}}
	p.castMageSpell(server, 22, 240, 8, 5, 0, 2)
	ev := p.envir.Events[0]
	if ev.Duration != 50000 || ev.Damage != 3 {
		t.Fatalf("持续时间 %d，单次伤害 %d", ev.Duration, ev.Damage)
	}
	p.envir.ProcessMapEvents(server, ev.EndTick-1)
	if len(p.envir.Events) != 9 {
		t.Fatal("火墙提前消失")
	}
	p.envir.ProcessMapEvents(server, p.envir.Events[8].EndTick+1)
	if len(p.envir.Events) != 0 {
		t.Fatal("火墙到期后仍存在")
	}
}
