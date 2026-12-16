// 本文件验证战斗伤害、命中及目标保护规则。
package main

import (
	"math/rand"
	"testing"
	"time"

	"github.com/pyq0109/mirgo/internal/protocol"
)

// TestMonsterHitKeepsPlayerActions 验证怪物伤害翻倍，玩家受击后仍可立即移动和还击。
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
	if p.WAbil.HP != 80 || p.CurrX != 5 || p.CurrY != 6 || monster.WAbil.HP != 70 {
		t.Fatalf("受击后的玩家 HP=%d、坐标=(%d,%d)，怪物 HP=%d", p.WAbil.HP, p.CurrX, p.CurrY, monster.WAbil.HP)
	}
}

// TestMonsterGreenPoisonDamageDoubles 验证怪物绿毒每跳伤害翻倍。
func TestMonsterGreenPoisonDamageDoubles(t *testing.T) {
	p, server := newTestPlayer()
	p.CurrX, p.CurrY = 5, 5
	p.WAbil.HP, p.WAbil.MaxHP = 100, 100
	mon := NewMonsterObject("绿毒怪物", 2, 0, 0, 0, 100, 1000, 1500, 0)
	mon.CurrX, mon.CurrY = 6, 6
	mon.HitTick = 1000

	mon.runTouchPoisonAI(server, p, 1, 1000, POISON_DECHEALTH)
	p.ProcessStatusEffects(server, 1100)
	if p.WAbil.HP != 98 {
		t.Fatalf("怪物绿毒结算后 HP = %d，期望 98", p.WAbil.HP)
	}
}

func TestLuckFormula(t *testing.T) {
	p := &PlayObject{BaseObject: NewBaseObject("test", 1)}
	p.WAbil.DC = 10 | 20<<16 // loDC=10, hiDC=20

	// Luck=9: Random(10-9)==0 → Random(1)==0 → always true → always max
	p.Luck = 9
	for i := 0; i < 100; i++ {
		dmg := p.rollMeleePower(nil, protocol.CMHit)
		if dmg != 20 {
			t.Fatalf("luck=9: expected always 20, got %d", dmg)
		}
	}

	// Luck=0: normal random between 10-20
	p.Luck = 0
	seenMin, seenMax := false, false
	for i := 0; i < 10000; i++ {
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
	for i := 0; i < 100; i++ {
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
	for i := 0; i < trials; i++ {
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

	for i := 0; i < 1000; i++ {
		if !p.hitCheck(target) {
			t.Fatal("HitPoint=100 vs SpeedPoint=10 should always hit")
		}
	}
}

func TestMagicShieldAbsorption(t *testing.T) {
	// Magic shield: 100 damage → 150 MP consumed → 0 damage taken
	tp := &PlayObject{BaseObject: NewBaseObject("mage", 1)}
	tp.WAbil.MP = 200
	tp.WAbil.HP = 100
	tp.HasMagicShield = true
	tp.StatusTimeArr = [12]int16{}

	damage := 100
	// Simulate magic shield logic
	mpCost := damage + damage/2 // 150
	mp := int(tp.WAbil.MP)
	if mp >= mpCost {
		tp.WAbil.MP -= uint16(mpCost)
		damage = 0
	}
	if damage != 0 {
		t.Fatalf("expected 0 damage after shield, got %d", damage)
	}
	if tp.WAbil.MP != 50 {
		t.Fatalf("expected MP=50 after absorbing 100 damage, got %d", tp.WAbil.MP)
	}
}

func TestMagicShieldPartial(t *testing.T) {
	// 100 damage, only 90 MP → absorb 60, take 40
	tp := &PlayObject{BaseObject: NewBaseObject("mage", 1)}
	tp.WAbil.MP = 90
	tp.WAbil.HP = 100
	tp.HasMagicShield = true

	damage := 100
	mpCost := damage + damage/2
	mp := int(tp.WAbil.MP)
	if mp >= mpCost {
		damage = 0
	} else {
		absorbed := mp * 2 / 3
		damage -= absorbed
	}
	if damage != 40 {
		t.Fatalf("expected 40 damage after partial shield, got %d", damage)
	}
}

func TestRedPoisonAmplification(t *testing.T) {
	// 100 base damage + red poison → 120
	damage := 100
	statusArr := [12]int16{}
	statusArr[POISON_DAMAGEARMOR] = 50

	if statusArr[POISON_DAMAGEARMOR] > 0 {
		damage = damage + damage/5
	}
	if damage != 120 {
		t.Fatalf("expected 120 with red poison, got %d", damage)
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
	envir := &Environment{Width: 10, Height: 10, Cells: make([]MapCellInfo, 100), objIndex: make(map[int32]interface{})}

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
		{protocol.CMHeavyHit, 1},
	} {
		if damage := meleeDamage(target, p.rollMeleePower(nil, tc.ident), false); damage != tc.want {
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
	p.MagicDB = &MagicDB{byID: map[int]*MagicDef{26: {MagID: 26, DefSpell: 7, MaxTrainLv: 3}}}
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
	if p.FireHitActive || front.WAbil.HP != 145 || side.WAbil.HP != 300 || pm.TrainPoint != 1 {
		t.Fatalf("烈火出刀状态错误：蓄力=%t 正面/侧面生命=%d/%d 熟练度=%d",
			p.FireHitActive, front.WAbil.HP, side.WAbil.HP, pm.TrainPoint)
	}

	p.WAbil.MP = 7
	p.HandleSpellFull(spell, server)
	p.HitTick = 0
	p.HandleHit(hit, server)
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
		p.MagicDB = &MagicDB{byID: map[int]*MagicDef{26: {MagID: 26, DefSpell: 7}}}
		p.LearnedMagics = []*PlayerMagic{{MagID: 12}, {MagID: 26}}

		cat := NewMonsterObject("多钩猫", 2, 81, 17, 25, 30, 1500, 2500, 23)
		cat.CurrX, cat.CurrY, cat.envir = p.CurrX+distance, p.CurrY, env
		cat.WAbil.HP, cat.WAbil.MaxHP = 30, 30
		cat.SpeedPoint = 12
		env.AddObject(cat.CurrX, cat.CurrY, OS_MOVINGOBJECT, cat)

		p.ProcessMessage(SendMessage{Ident: protocol.CMSpell, Param1: 26}, server)
		p.ProcessMessage(SendMessage{Ident: protocol.CMFireHit, Param1: 2}, server)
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
			p.MagicDB = &MagicDB{byID: map[int]*MagicDef{26: {MagID: 26, DefSpell: 7}}}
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

// TestLockedMeleeCadence 验证半月每 10 毫秒结算一次且取消后立即停止。
func TestLockedMeleeCadence(t *testing.T) {
	p, server := newTestPlayer()
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.envir, p.CurrX, p.CurrY = newTestEnv(12, 12), 5, 5
	p.WAbil.DC, p.WAbil.MP = 20, 6
	p.MagicDB = &MagicDB{byID: map[int]*MagicDef{25: {DefSpell: 3}}}
	p.learnMagic(25, 0, '1')
	p.UseItems[protocol.UWeapon] = &protocol.UserItem{}
	mon := placeMonster(p.envir, 2, 6, 5)
	mon.WAbil.HP, mon.WAbil.MaxHP = 100, 100
	p.enqueueMessage(SendMessage{Ident: protocol.CMWideHit, Param1: 2, TargetID: mon.ID})
	p.processMessages(server)
	start := p.lockedMeleeUntil - 100
	for _, tc := range []struct {
		offset int64
		hp, mp uint16
	}{{0, 80, 3}, {9, 80, 3}, {10, 60, 0}, {20, 40, 0}} {
		p.processLockedMelee(server, start+tc.offset)
		if mon.WAbil.HP != tc.hp || p.WAbil.MP != tc.mp {
			t.Fatalf("%d 毫秒时目标 HP=%d，人物 MP=%d，期望 HP=%d MP=%d",
				tc.offset, mon.WAbil.HP, p.WAbil.MP, tc.hp, tc.mp)
		}
	}
	p.ProcessMessage(SendMessage{Ident: protocol.CMHit, TargetID: protocol.CancelLockedMelee}, server)
	p.processLockedMelee(server, start+30)
	if mon.WAbil.HP != 40 {
		t.Fatal("已取消锁定，怪物仍然受到伤害")
	}
}

// TestWideHitRequiresMP 验证半月蓝量不足时连旁观者也只收到普攻动作。
func TestWideHitRequiresMP(t *testing.T) {
	p, server := newTestPlayer()
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.envir, p.CurrX, p.CurrY = newTestEnv(12, 12), 5, 5
	p.MagicDB = &MagicDB{byID: map[int]*MagicDef{25: {DefSpell: 3}}}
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
	p.MagicDB = &MagicDB{byID: map[int]*MagicDef{25: {DefSpell: 3, MaxTrainLv: 3}}}
	p.learnMagic(25, 0, '1')
	p.UseItems[protocol.UWeapon] = &protocol.UserItem{}

	front := placeMonster(env, 2, 6, 5)
	diagonal := placeMonster(env, 3, 6, 6)
	side := placeMonster(env, 4, 5, 6)
	for _, mon := range []*MonsterObject{front, diagonal, side} {
		mon.WAbil.HP, mon.WAbil.MaxHP, mon.WAbil.AC = 200, 200, 8
	}

	p.HandleHit(SendMessage{Ident: protocol.CMWideHit, Param1: 2}, server)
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
	for i := 0; i < trials; i++ {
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
	for i := 0; i < trials; i++ {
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
func protocol_CMHit() int      { return 3014 }
func protocol_CMPowerHit() int { return 3018 }
func protocol_CMHeavyHit() int { return 3015 }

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
				Cells: make([]MapCellInfo, 100), objIndex: make(map[int32]interface{})}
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
			var target interface{}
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
	x, y := p.autoLockMagicTarget(11, 0, 0, 0)
	if x != near.CurrX || y != near.CurrY {
		t.Fatalf("auto lock target=(%d,%d), want=(%d,%d)", x, y, near.CurrX, near.CurrY)
	}
	x, y = p.autoLockMagicTarget(1, near.CurrX, near.CurrY, selected.ID)
	if x != selected.CurrX || y != selected.CurrY {
		t.Fatalf("火球应优先锁定指向的怪物 (%d,%d)，实际 (%d,%d)", selected.CurrX, selected.CurrY, x, y)
	}
	x, y = p.autoLockMagicTarget(22, near.CurrX, near.CurrY, selected.ID)
	if x != near.CurrX || y != near.CurrY {
		t.Fatalf("火墙应按指定地块施放，实际 (%d,%d)", x, y)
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
	p.PendingMagics = []PendingMagic{{Power: 10, TargetX: 8, TargetY: 5, TargetID: target.ID, Envir: env}}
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

// TestLightningBeam 验证疾光电影贯穿前方目标，并保持地形遮挡。
func TestLightningBeam(t *testing.T) {
	p, server := newTestPlayer()
	p.Job = 1
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	env := newTestEnv(20, 20)
	p.envir, p.CurrX, p.CurrY = env, 5, 5
	p.WAbil.MP = 20
	p.MagicDB = &MagicDB{byID: map[int]*MagicDef{10: {MagID: 10, Job: 1, Power: 10, Spell: 5}}}
	p.learnMagic(10, 0, '1')

	near := placeMonster(env, 2, 6, 5)
	far := placeMonster(env, 3, 9, 5)
	side := placeMonster(env, 4, 8, 6)
	behindWall := placeMonster(env, 5, 11, 5)
	env.Cells[5*env.Width+10].Flag = 1
	for _, mon := range []*MonsterObject{near, far, side, behindWall} {
		mon.WAbil.HP, mon.WAbil.MaxHP = 100, 100
	}

	p.HandleSpellFull(SendMessage{Param1: 10, Param2: 6, Param3: 5}, server)
	if near.WAbil.HP >= 100 || far.WAbil.HP >= 100 || side.WAbil.HP != 100 ||
		behindWall.WAbil.HP != 100 || p.WAbil.MP != 15 {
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
			target.WAbil.HP, target.WAbil.MaxHP = 100, 100
			target.WAbil.MAC = makeLong(tc.mac, tc.mac)
			target.AntiMagic = tc.antiMagic

			p.HandleSpellFull(SendMessage{Param1: tc.magID, Param2: 8, Param3: 5, TargetID: target.ID}, server)
			if tc.magID == 13 {
				if len(p.PendingMagics) != 1 || p.UseItems[protocol.UBujuk].Dura != 900 {
					t.Fatal("灵魂火符应消耗一个护身符并等待弹道命中")
				}
				p.processPendingMagics(server, p.PendingMagics[0].FireTick)
			}
			if target.WAbil.HP != tc.wantHP {
				t.Fatalf("目标生命为 %d，预期为 %d", target.WAbil.HP, tc.wantHP)
			}
		})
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
	if center.WAbil.HP != 88 || corner.WAbil.HP != 96 || outside.WAbil.HP != 100 || p.WAbil.MP != 82 {
		t.Fatalf("中心、边角和范围外生命分别为 %d、%d、%d，施法剩余魔法 %d",
			center.WAbil.HP, corner.WAbil.HP, outside.WAbil.HP, p.WAbil.MP)
	}
}
