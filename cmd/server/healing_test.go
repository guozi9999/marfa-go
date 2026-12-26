// 验证单体治愈和群体治愈的目标、范围与回血上限。
package main

import (
	"testing"

	"github.com/guozi9999/marfago/internal/protocol"
)

// 补发初始技能时已有快捷键优先，已经学过的技能保留绑定。
func TestStarterMagicKeepsExistingHotkeys(t *testing.T) {
	p, _ := newTestPlayer()
	p.learnMagic(29, 1, '1')
	p.learnStarterMagic(2, '1')
	if healing := p.findMagic(2); healing == nil || healing.Key != 0 || p.findMagic(29).Key != '1' {
		t.Fatal("补发治愈术覆盖或重复使用了群体治愈术快捷键")
	}
	p.findMagic(2).Key = '2'
	p.learnStarterMagic(2, '1')
	if p.findMagic(2).Key != '2' || len(p.LearnedMagics) != 2 {
		t.Fatal("补发初始技能改变了已学习技能的快捷键")
	}
}

// 测试群体治愈命中目标格和相邻格，单体治愈只命中一个玩家。
func TestTaoistHealingTargets(t *testing.T) {
	caster, server := newTestPlayer()
	env := newTestEnv(20, 20)
	caster.Engine = &UserEngine{Config: &ServerConfig{}}
	caster.envir = env
	caster.CurrX, caster.CurrY = 5, 5
	caster.Job = 2
	caster.WAbil.MP = 1
	caster.MagicDB = &MagicDB{byID: map[int]*MagicDef{2: {Job: 2, Power: 10}}}
	caster.learnMagic(2, 0, '1')
	caster.WAbil.HP, caster.WAbil.MaxHP = 40, 100
	env.AddObject(5, 5, OS_MOVINGOBJECT, caster)

	placePlayer := func(id int32, x, y int, hp uint16) *PlayObject {
		p, _ := newTestPlayer()
		p.ID = id
		p.CurrX, p.CurrY = x, y
		p.envir = env
		p.WAbil.HP, p.WAbil.MaxHP = hp, 100
		env.AddObject(x, y, OS_MOVINGOBJECT, p)
		return p
	}
	target := placePlayer(2, 8, 5, 40)
	edge := placePlayer(3, 9, 6, 95)
	outside := placePlayer(4, 6, 5, 40)
	dead := placePlayer(5, 8, 6, 0)
	dead.Death = true

	caster.ProcessMessage(SendMessage{Ident: protocol.CMSpell, Param1: 2, Param2: 8, Param3: 5}, server)
	if target.IncHealing != 10 || caster.IncHealing != 0 || edge.IncHealing != 0 {
		t.Fatal("单体治愈没有只命中指向的玩家")
	}
	target.processIncHealth(server, 1000)
	if target.WAbil.HP != 45 {
		t.Fatalf("单体治愈结算后目标血量为 %d，期望 45", target.WAbil.HP)
	}

	caster.castTaoistSpell(server, 29, 10, 8, 5, 0, 0)
	if target.WAbil.HP != 55 || edge.WAbil.HP != 100 || outside.WAbil.HP != 40 ||
		caster.WAbil.HP != 40 || dead.WAbil.HP != 0 {
		t.Fatalf("群体治愈范围错误：施法者=%d 目标=%d 范围边缘=%d 范围外=%d 死亡角色=%d",
			caster.WAbil.HP, target.WAbil.HP, edge.WAbil.HP, outside.WAbil.HP, dead.WAbil.HP)
	}
}
