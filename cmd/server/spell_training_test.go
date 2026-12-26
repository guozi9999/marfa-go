// 验证成功施法后客户端收到熟练度与升级数据。
package main

import (
	"bufio"
	"encoding/binary"
	"testing"
	"time"

	"github.com/guozi9999/marfago/internal/netserver"
	"github.com/guozi9999/marfago/internal/protocol"
)

// TestSpellCadence 验证法师和道士在同一心跳中仍按接收时间判定 600 毫秒间隔。
func TestSpellCadence(t *testing.T) {
	for _, tc := range []struct {
		job byte
		mag int
	}{{1, 1}, {2, 2}} {
		p, server := newTestPlayer()
		p.Job, p.CurrX, p.CurrY = tc.job, 4, 4
		p.Engine = &UserEngine{Config: &ServerConfig{}}
		p.envir = newTestEnv(12, 12)
		p.WAbil.MP = 9
		p.MagicDB = &MagicDB{byID: map[int]*MagicDef{
			tc.mag: {Job: int(tc.job), DefSpell: 30, Power: 8, MaxTrainLv: 3},
		}}
		p.learnMagic(tc.mag, 0, '1')
		start := time.Now().UnixMilli()
		for _, offset := range []int64{0, 599, 600} {
			p.enqueueMessage(SendMessage{
				Ident: protocol.CMSpell, Param1: tc.mag, Param2: 5, Param3: 4,
				SpellRequestTick: start + offset,
			})
		}
		p.processMessages(server)
		if p.SpellTick != start+600 || p.WAbil.MP != 3 || p.OverSpeedCount != 1 {
			t.Fatalf("职业 %d 施法间隔错误，末次偏移 %d，剩余 MP %d，限速次数 %d",
				tc.job, p.SpellTick-start, p.WAbil.MP, p.OverSpeedCount)
		}

		rates := defaultGameplayRates()
		rates.MagicSpeed, rates.TaoistSpeed = 25, 200
		p.Engine.applyGameplayRates(rates)
		interval := int64(2400)
		if tc.job == 2 {
			interval = 300
		}
		p.WAbil.MP = 9
		for _, offset := range []int64{interval - 1, interval} {
			p.enqueueMessage(SendMessage{
				Ident: protocol.CMSpell, Param1: tc.mag, Param2: 5, Param3: 4,
				SpellRequestTick: start + 600 + offset,
			})
		}
		p.processMessages(server)
		if p.SpellTick != start+600+interval || p.WAbil.MP != 6 {
			t.Fatalf("职业 %d 在线调整后施法间隔错误，末次偏移 %d，剩余 MP %d",
				tc.job, p.SpellTick-start, p.WAbil.MP)
		}
	}
}

// TestSpellConsumesScaledMP 验证缺蓝能立即重试，火球结算使用魔法属性。
func TestSpellConsumesScaledMP(t *testing.T) {
	p, server := newTestPlayer()
	p.Job, p.CurrX, p.CurrY = 1, 4, 4
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.envir = newTestEnv(12, 12)
	p.WAbil.MP, p.WAbil.MC = 3, 10
	p.MagicDB = &MagicDB{byID: map[int]*MagicDef{
		1: {Job: 1, Spell: 40, DefSpell: 30, Power: 8, DefPower: 2, MaxTrainLv: 3},
	}}
	p.learnMagic(1, 0, '1')
	cast := SendMessage{Ident: protocol.CMSpell, Param1: 1, Param2: 5, Param3: 4}
	p.ProcessMessage(cast, server)
	if p.SpellTick != 0 || len(p.PendingMagics) != 0 || p.WAbil.MP != 3 {
		t.Fatal("缺蓝导致技能结算或占用施法间隔")
	}
	p.WAbil.MP = 4
	p.ProcessMessage(cast, server)
	p.processCombatActions(p.SpellTick + 239)
	if len(p.PendingMagics) != 0 {
		t.Fatal("火球在施法出手前发射")
	}
	p.processCombatActions(p.SpellTick + 240)
	if len(p.PendingMagics) != 1 || p.PendingMagics[0].Power != 14 || p.WAbil.MP != 0 {
		t.Fatalf("火球威力或消耗错误，弹道=%+v，剩余 MP=%d", p.PendingMagics, p.WAbil.MP)
	}
}

// TestHealTargetsPlayerOrSelf 验证治愈术跟随指定玩家，并在空点时治疗自身。
func TestHealTargetsPlayerOrSelf(t *testing.T) {
	p, server := newTestPlayer()
	p.Job, p.CurrX, p.CurrY = 2, 4, 4
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.envir = newTestEnv(12, 12)
	p.WAbil.HP, p.WAbil.MaxHP, p.WAbil.MP, p.WAbil.SC = 40, 100, 10, 5
	p.MagicDB = &MagicDB{byID: map[int]*MagicDef{2: {Job: 2, Spell: 4, Power: 8, MaxTrainLv: 3}}}
	p.learnMagic(2, 0, '1')
	other, _ := newTestPlayer()
	other.ID, other.CurrX, other.CurrY = 2, 6, 4
	other.WAbil.HP, other.WAbil.MaxHP = 50, 100
	p.envir.AddObject(6, 4, OS_MOVINGOBJECT, other)
	p.ProcessMessage(SendMessage{Ident: protocol.CMSpell, Param1: 2, Param2: 5, Param3: 4, TargetID: 2}, server)
	if other.IncHealing != 12 || p.IncHealing != 0 {
		t.Fatalf("治愈术误选目标，玩家和自身治疗量=%d/%d", other.IncHealing, p.IncHealing)
	}
	p.SpellTick, p.LastActionTick = 0, 0
	p.ProcessMessage(SendMessage{Ident: protocol.CMSpell, Param1: 2, Param2: 100, Param3: 100}, server)
	if p.IncHealing != 12 || p.WAbil.MP != 8 {
		t.Fatalf("空点治愈术未正确治疗自身，治疗量=%d，剩余 MP=%d", p.IncHealing, p.WAbil.MP)
	}
}

// TestLionRoarControlsNearbyMonsters 验证狮子吼结算及控制边界。
func TestLionRoarControlsNearbyMonsters(t *testing.T) {
	p, _ := newTestPlayer()
	p.envir = newTestEnv(15, 15)
	p.CurrX, p.CurrY = 6, 6
	p.WAbil.Level, p.WAbil.MP = 40, 80
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.MagicDB = &MagicDB{byID: map[int]*MagicDef{41: {Job: 0, Spell: 160, Effect: 43, MaxTrainLv: 3}}}
	p.learnMagic(41, 3, '1')
	near := placeMonster(p.envir, 2, 8, 8)
	far := placeMonster(p.envir, 3, 9, 6)
	strong := placeMonster(p.envir, 4, 7, 6)
	strong.WAbil.Level = p.WAbil.Level
	pet := placeMonster(p.envir, 5, 6, 7)
	pet.PlayerMasterID = p.ID
	before := time.Now().UnixMilli()
	p.HandleSpellFull(SendMessage{Param1: 41, Param2: 50, Param3: 50}, &netserver.TCPServer{})
	if p.WAbil.MP != 64 || near.lionRoarUntil < before+6000 || len(p.Engine.Monsters) != 0 {
		t.Fatal("战士狮子吼应消耗 16 点魔法并控制附近低等级怪物")
	}
	for _, mon := range []*MonsterObject{far, strong, pet} {
		if mon.lionRoarUntil != 0 {
			t.Errorf("怪物 %d 不应被狮子吼控制", mon.ID)
		}
	}
}

// TestSpellTrainingSync 验证普通熟练度增量、升级后的新上限与快捷键，以及缺蓝回包。
func TestSpellTrainingSync(t *testing.T) {
	server, session, conn := startMinimapServer(t)
	p := NewPlayObject(session, "法师", 1)
	p.Job = 1
	cfg := &ServerConfig{}
	cfg.Magic.TrainThreshold0, cfg.Magic.TrainThreshold1 = 2, 37
	p.Engine = &UserEngine{Config: cfg}
	p.envir = newTestEnv(10, 10)
	p.CurrX, p.CurrY = 4, 4
	p.WAbil.MP = 10
	p.MagicDB = &MagicDB{byID: map[int]*MagicDef{1: {MagID: 1, Job: 1, Spell: 50}}}
	p.learnMagic(1, 0, '1')

	reader := bufio.NewReader(conn)
	for _, want := range []uint16{protocol.SMMagicLvExp, protocol.SMSendMyMagic, protocol.SMMagicFireFail} {
		p.SpellTick, p.LastActionTick = 0, 0
		p.HandleSpellFull(SendMessage{Param1: 1, Param2: 5, Param3: 4}, server)
		if err := conn.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
			t.Fatal(err)
		}
		for {
			frame, err := reader.ReadString('!')
			if err != nil || len(frame) < protocol.DefBlockSize+2 || frame[0] != '#' {
				t.Fatalf("没有收到 %s，读取回包 %q: %v", protocol.MsgName(want), frame, err)
			}
			msg := protocol.DecodeMessage(frame[1 : 1+protocol.DefBlockSize])
			if msg.Ident != want {
				continue
			}
			switch want {
			case protocol.SMMagicLvExp:
				if msg.Recog != 1 || msg.Param != 0 || msg.Tag != 1 || msg.Series != 0 {
					t.Fatalf("熟练度增量错误: %+v", msg)
				}
			case protocol.SMSendMyMagic:
				raw := []byte(protocol.DecodeString(frame[1+protocol.DefBlockSize : len(frame)-1]))
				if len(raw) < 13 || binary.LittleEndian.Uint16(raw[:2]) != 1 ||
					raw[4] != 1 || raw[5] != '1' || binary.LittleEndian.Uint16(raw[8:10]) != 0 ||
					binary.LittleEndian.Uint16(raw[10:12]) != 37 {
					t.Fatalf("升级未同步等级、快捷键、熟练度和上限: %v", raw)
				}
			}
			break
		}
	}
	if pm := p.findMagic(1); pm.Level != 1 || pm.TrainPoint != 0 || p.WAbil.MP != 0 {
		t.Fatalf("缺蓝后状态异常: %+v，魔法 %d", pm, p.WAbil.MP)
	}
}
