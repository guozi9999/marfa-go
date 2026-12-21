// 验证经验卷轴的使用、增益时长与杀怪经验结算。
package main

import (
	"testing"
	"time"

	"github.com/guozi9999/marfago/internal/protocol"
)

// TestExpScrolls 覆盖全部脚本规格，并检查重复使用与过期的结算。
func TestExpScrolls(t *testing.T) {
	for _, spec := range []struct {
		code        byte
		rate, hours int
	}{
		{31, 200, 3}, {32, 200, 6},
		{101, 130, 1}, {102, 130, 3}, {103, 130, 5}, {104, 130, 24},
		{105, 300, 3}, {106, 300, 24},
	} {
		p, server := newTestPlayer()
		p.Engine = &UserEngine{Config: &ServerConfig{}}
		p.WAbil.Level = 39
		p.ItemDB = newTestItemDB(ItemDef{Idx: 1, Name: "经验卷轴", StdMode: 31, AniCount: spec.code})
		p.ItemList = []*protocol.UserItem{
			{MakeIndex: 10, WIndex: 1, Dura: 1000},
			{MakeIndex: 11, WIndex: 1, Dura: 1000},
		}
		start := time.Now().UnixMilli()
		p.ProcessMessage(SendMessage{Ident: protocol.CMEat, Param1: 10}, server)
		end := p.KillMonExpRateTick
		duration := int64(time.Duration(spec.hours) * time.Hour / time.Millisecond)
		if p.findBagItem(10) >= 0 || !p.saveExpScroll || p.KillMonExpRate != spec.rate ||
			end < start+duration || end > time.Now().UnixMilli()+duration {
			t.Fatalf("脚本 %d 的倍率、时长或背包结算不符", spec.code)
		}
		p.ProcessMessage(SendMessage{Ident: protocol.CMEat, Param1: 11}, server)
		if p.findBagItem(11) < 0 || p.KillMonExpRateTick != end {
			t.Fatalf("脚本 %d 重复使用改变了背包或增益时长", spec.code)
		}
		monster := &MonsterObject{Exp: 100}
		p.awardExp(server, monster)
		if p.WAbil.Exp != uint32(spec.rate*100) {
			t.Fatalf("脚本 %d 实际杀怪经验为 %d，期望 %d", spec.code, p.WAbil.Exp, spec.rate*100)
		}
		p.KillMonExpRateTick = start - 1
		p.awardExp(server, monster)
		if p.WAbil.Exp != uint32(spec.rate*100+10000) {
			t.Fatalf("脚本 %d 到期后仍改变杀怪经验", spec.code)
		}
		p.ProcessMessage(SendMessage{Ident: protocol.CMEat, Param1: 11}, server)
		if p.findBagItem(11) >= 0 || p.KillMonExpRateTick <= start {
			t.Fatalf("脚本 %d 到期后无法再使用", spec.code)
		}
	}
}

// TestPartyKillExpLevelThreshold 验证组队后按个人等级应用倍率，
// 队友升到 40 级后改为 40~59 级倍率。
func TestPartyKillExpLevelThreshold(t *testing.T) {
	killer, server := newTestPlayer()
	member, _ := newTestPlayer()
	member.ID = 2
	killer.WAbil.Level = 40
	member.WAbil.Level = 39
	member.WAbil.Exp = member.GetMaxExp() - 1
	engine := &UserEngine{
		Config:         &ServerConfig{},
		PlayObjectList: map[int32]*PlayObject{killer.ID: killer, member.ID: member},
		Parties:        map[int32]*Party{killer.ID: {Leader: killer.ID, Members: []int32{killer.ID, member.ID}}},
	}
	killer.Engine, member.Engine = engine, engine
	mon := &MonsterObject{Exp: 100}

	// 击杀者 40 级按 30 倍结算 50×30=1500；队友 39 级按 100 倍结算 5000 并升到 40 级。
	killer.awardExp(server, mon)
	if killer.WAbil.Exp != 1500 || member.WAbil.Level != 40 || member.WAbil.Exp != 4999 {
		t.Fatalf("组队经验异常：击杀者经验 %d，队友等级 %d、经验 %d", killer.WAbil.Exp, member.WAbil.Level, member.WAbil.Exp)
	}

	// 队友升到 40 级后同样按 30 倍结算 1500。
	killer.awardExp(server, mon)
	if killer.WAbil.Exp != 3000 || member.WAbil.Exp != 6499 {
		t.Fatalf("达到 40 级后的组队经验异常：击杀者经验 %d，队友经验 %d", killer.WAbil.Exp, member.WAbil.Exp)
	}
}

// TestGemExpBonus 验证宝石槽强化神珠提供 10% 经验加成。
func TestGemExpBonus(t *testing.T) {
	p, server := newTestPlayer()
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.WAbil.Level = 40
	gem := ItemDef{Idx: 900, Name: "强化神珠", StdMode: 59, Weight: 1, DuraMax: 1000}
	p.ItemDB = &ItemDB{Items: []ItemDef{gem}}
	p.ItemDB.byName = map[string]*ItemDef{"强化神珠": &p.ItemDB.Items[0]}
	p.ItemDB.byIdx = map[int]*ItemDef{900: &p.ItemDB.Items[0]}
	p.UseItems[protocol.UCharm] = &protocol.UserItem{WIndex: 900, MakeIndex: 777, Dura: 1000}

	p.awardExp(server, &MonsterObject{Exp: 100})
	// 40 级倍率 30：100×30=3000，神珠 +10% → 3300。
	if p.WAbil.Exp != 3300 {
		t.Fatalf("装备强化神珠后经验 = %d，期望 3300", p.WAbil.Exp)
	}

	// 宝石持久耗尽后不再提供加成。
	p.WAbil.Exp = 0
	p.UseItems[protocol.UCharm].Dura = 0
	p.awardExp(server, &MonsterObject{Exp: 100})
	if p.WAbil.Exp != 3000 {
		t.Fatalf("强化神珠持久为 0 时经验 = %d，期望 3000", p.WAbil.Exp)
	}
}

// TestKillExpMultiplierTiers 验证按等级分档的杀怪经验倍率。
func TestKillExpMultiplierTiers(t *testing.T) {
	rates := defaultGameplayRates()
	cases := []struct {
		level uint16
		want  int
	}{
		{39, 100}, {40, 30}, {59, 30}, {60, 10}, {79, 10}, {80, 1}, {100, 1},
	}
	for _, tc := range cases {
		if got := rates.KillExpMultiplier(tc.level); got != tc.want {
			t.Errorf("等级 %d 经验倍率 = %d，期望 %d", tc.level, got, tc.want)
		}
	}
}

// TestKillExpMultipleLevels 验证单次击杀可连升多级，并保留剩余经验和各级奖励点。
func TestKillExpMultipleLevels(t *testing.T) {
	p, server := newTestPlayer()
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.WAbil.Level = 1
	p.awardExp(server, &MonsterObject{Exp: 15})
	if p.WAbil.Level != 4 || p.WAbil.Exp != 100 || p.BonusPoint != 9 {
		t.Fatalf("连升结算异常：等级 %d，经验 %d，奖励点 %d", p.WAbil.Level, p.WAbil.Exp, p.BonusPoint)
	}
}
