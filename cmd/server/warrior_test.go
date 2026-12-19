// 验证战士近战命中、剑术成长和多目标熟练度结算。
package main

import (
	"github.com/guozi9999/marfago/internal/protocol"
	"testing"
)

// TestWarriorPigAccuracy 验证满级剑术叠加打怪准确后能稳定命中白野猪。
func TestWarriorPigAccuracy(t *testing.T) {
	p, _ := newTestPlayer()
	p.envir = newTestEnv(12, 12)
	p.WAbil.Level = 50
	p.LearnedMagics = []*PlayerMagic{{MagID: 3, Level: 3}, {MagID: 7, Level: 3}}
	p.RecalcAbilitys()
	p.RecalcAbilitys()
	if p.HitPoint != 17 || p.HitPlus != 8 {
		t.Fatalf("满级剑术准确=%d，攻杀加成=%d", p.HitPoint, p.HitPlus)
	}
	pig := placeMonster(p.envir, 2, 6, 5)
	pig.SpeedPoint = 25
	pig.WAbil.AC = makeLong(15, 15)
	p.WAbil.DC = makeLong(100, 100)
	for range 100 {
		if !p.hitCheck(pig.BaseObject) {
			t.Fatal("50 级满剑术应命中敏捷 25 的怪物")
		}
	}
	if got := meleeDamage(pig.BaseObject, p.rollMeleePower(nil, protocol.CMPowerHit)); got != 93 {
		t.Fatalf("攻杀伤害=%d，期望 93", got)
	}
	// 用必定闪避的准确值区分玩家与怪物的命中路径。
	other, _ := newTestPlayer()
	other.SpeedPoint = 1
	p.HitPoint = -1
	if p.hitCheck(other.BaseObject) {
		t.Fatal("打怪等级加成不应作用于玩家")
	}
	p.Job = 1
	pig.SpeedPoint = 1
	if p.hitCheck(pig.BaseObject) {
		t.Fatal("法师不应获得战士打怪加成")
	}
}

// TestWarriorSwordTraining 验证一刀命中两格只练一次，剑术升级后立即重算属性。
func TestWarriorSwordTraining(t *testing.T) {
	p, server := newTestPlayer()
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.envir, p.CurrX, p.CurrY = newTestEnv(12, 12), 5, 5
	p.UseItems[protocol.UWeapon] = &protocol.UserItem{}
	p.WAbil.DC = 100
	p.PowerHitCount = 1
	last := p.magicTrainThreshold(0) - 1
	basic, power, pierce := &PlayerMagic{MagID: 3, TrainPoint: last}, &PlayerMagic{MagID: 7, TrainPoint: last}, &PlayerMagic{MagID: 12}
	p.LearnedMagics = []*PlayerMagic{basic, power, pierce}
	for i := range 2 {
		m := placeMonster(p.envir, int32(i+2), 6+i, 5)
		m.WAbil.HP, m.WAbil.MaxHP, m.SpeedPoint = 500, 500, 1
	}
	p.HandleHit(SendMessage{Ident: protocol.CMHit, Param1: 2}, server)
	p.processCombatActions(p.HitTick + 170)
	if basic.Level != 1 || basic.TrainPoint != 0 || power.Level != 1 || pierce.TrainPoint != 1 || p.HitPoint != 9 || p.HitPlus != 6 {
		t.Fatalf("基本=%+v 攻杀=%+v 刺杀=%+v 准确=%d 加成=%d", basic, power, pierce, p.HitPoint, p.HitPlus)
	}
}
