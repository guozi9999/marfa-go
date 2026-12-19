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

// TestPartyKillExpLevelThreshold 验证组队后按个人等级应用倍率，升到 40 级后恢复常规经验。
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

	killer.awardExp(server, mon)
	if killer.WAbil.Exp != 50 || member.WAbil.Level != 40 || member.WAbil.Exp != 4999 {
		t.Fatalf("组队经验异常：击杀者经验 %d，队友等级 %d、经验 %d", killer.WAbil.Exp, member.WAbil.Level, member.WAbil.Exp)
	}

	killer.awardExp(server, mon)
	if killer.WAbil.Exp != 100 || member.WAbil.Exp != 5049 {
		t.Fatalf("达到 40 级后的组队经验异常：击杀者经验 %d，队友经验 %d", killer.WAbil.Exp, member.WAbil.Exp)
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
