// 验证经验卷轴的使用、增益时长与杀怪经验结算。
package main

import (
	"testing"
	"time"

	"github.com/pyq0109/mirgo/internal/protocol"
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
		p.WAbil.Level = 20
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
		if p.WAbil.Exp != uint32(spec.rate) {
			t.Fatalf("脚本 %d 实际杀怪经验为 %d，期望 %d", spec.code, p.WAbil.Exp, spec.rate)
		}
		p.KillMonExpRateTick = start - 1
		p.awardExp(server, monster)
		if p.WAbil.Exp != uint32(spec.rate+100) {
			t.Fatalf("脚本 %d 到期后仍改变杀怪经验", spec.code)
		}
		p.ProcessMessage(SendMessage{Ident: protocol.CMEat, Param1: 11}, server)
		if p.findBagItem(11) >= 0 || p.KillMonExpRateTick <= start {
			t.Fatalf("脚本 %d 到期后无法再使用", spec.code)
		}
	}
}
