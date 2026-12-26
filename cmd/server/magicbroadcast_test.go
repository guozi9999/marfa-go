// 验证施法广播及剑术开关的客户端回包。
package main

import (
	"bufio"
	"encoding/binary"
	"strings"
	"testing"
	"time"

	"github.com/guozi9999/marfago/internal/protocol"
)

// TestSwordSkillToggle 验证剑法快捷键只回送系统提示和开关标记。
func TestSwordSkillToggle(t *testing.T) {
	server, session, conn := startMinimapServer(t)
	player := NewPlayObject(session, "战士", 1)
	player.Engine = &UserEngine{Config: &ServerConfig{}}
	player.envir, player.CurrX, player.CurrY = newTestEnv(25, 25), 8, 9
	player.Dir, player.WAbil.MP = 4, 10
	player.LearnedMagics = []*PlayerMagic{{MagID: 12}, {MagID: 25}, {MagID: 40}}

	reader := bufio.NewReader(conn)
	conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	for _, step := range []struct {
		magID      int
		hint, flag string
		disabled   *bool
		want       bool
	}{
		{12, "关闭刺杀剑法", "#+ULNG!", &player.longHitDisabled, true},
		{12, "开启刺杀剑法", "#+LNG!", &player.longHitDisabled, false},
		{25, "关闭半月弯刀", "#+UWID!", &player.wideHitDisabled, true},
		{25, "开启半月弯刀", "#+WID!", &player.wideHitDisabled, false},
		{40, "关闭双龙斩", "#+UTWN!", &player.twinHitDisabled, true},
		{40, "开启双龙斩", "#+TWN!", &player.twinHitDisabled, false},
	} {
		player.ProcessMessage(SendMessage{Ident: protocol.CMSpell, Param1: step.magID, Param2: 9, Param3: 9}, server)
		frame, err := reader.ReadString('!')
		frame = strings.TrimLeft(frame, "*")
		if err != nil || len(frame) < protocol.DefBlockSize+2 || frame[0] != '#' {
			t.Fatalf("读取剑法提示 %q: %v", frame, err)
		}
		msg := protocol.DecodeMessage(frame[1 : 1+protocol.DefBlockSize])
		hint := protocol.DecodeString(frame[1+protocol.DefBlockSize : len(frame)-1])
		if msg.Ident != protocol.SMSysMessage || hint != step.hint {
			t.Fatalf("剑法提示为 %d %q，预期 %q", msg.Ident, hint, step.hint)
		}
		if flag, err := reader.ReadString('!'); err != nil || flag != step.flag {
			t.Fatalf("剑法标记为 %q，预期 %q: %v", flag, step.flag, err)
		}
		if *step.disabled != step.want || player.CurrX != 8 || player.CurrY != 9 ||
			player.Dir != 4 || player.WAbil.MP != 10 || player.SpellTick != 0 {
			t.Fatal("剑法开关状态错误或切换改变了角色位置、朝向、魔法值、施法计时")
		}
	}
}

// TestNonCastableSwordSkills 验证被动与未接入的剑法不会消耗魔法值或占用施法动作。
func TestNonCastableSwordSkills(t *testing.T) {
	player, server := newTestPlayer()
	player.Engine = &UserEngine{Config: &ServerConfig{}}
	player.envir, player.CurrX, player.CurrY = newTestEnv(25, 25), 8, 9
	player.Dir, player.WAbil.MP = 4, 30
	player.MagicDB = &MagicDB{byID: map[int]*MagicDef{
		3: {MagName: "基本剑术"}, 4: {MagName: "精神力战法", Job: 2},
		7: {MagName: "攻杀剑术", Power: 10}, 43: {MagName: "雷霆剑法", Spell: 10},
	}}
	for _, magID := range []int{3, 4, 7, 43} {
		player.LearnedMagics = append(player.LearnedMagics, &PlayerMagic{MagID: magID})
		player.ProcessMessage(SendMessage{Ident: protocol.CMSpell, Param1: magID, Param2: 9, Param3: 9}, server)
		if player.CurrX != 8 || player.CurrY != 9 || player.Dir != 4 ||
			player.WAbil.MP != 30 || player.SpellTick != 0 {
			t.Fatalf("技能 %d 误走施法动作", magID)
		}
	}
}

// TestFireballBroadcast 验证本人收到施法回包，旁观者按顺序收到动作和弹道快照。
func TestFireballBroadcast(t *testing.T) {
	for _, mp := range []uint16{0, 10} {
		name := "魔法值不足"
		if mp > 0 {
			name = "释放火球"
		}
		t.Run(name, func(t *testing.T) {
			server, session, conn := startMinimapServer(t)
			caster := NewPlayObject(session, "法师", 1)
			watcher, _ := newTestPlayer()
			watcher.ID = 2
			env := newTestEnv(25, 25)
			caster.envir, caster.CurrX, caster.CurrY = env, 8, 9
			env.AddObject(8, 9, OS_MOVINGOBJECT, caster)
			env.AddObject(9, 9, OS_MOVINGOBJECT, watcher)
			caster.Engine = &UserEngine{Config: &ServerConfig{}}
			caster.Job, caster.WAbil.MP = 1, mp
			caster.MagicDB = &MagicDB{byID: map[int]*MagicDef{1: {MagID: 1, MagName: "火球术", Job: 1, Spell: 50, Power: 5}}}
			caster.LearnedMagics = []*PlayerMagic{{MagID: 1}}
			caster.ProcessMessage(SendMessage{Ident: protocol.CMSpell, Param1: 1, Param2: 10, Param3: 9}, server)
			caster.processCombatActions(caster.SpellTick + 240)

			conn.SetReadDeadline(time.Now().Add(3 * time.Second))
			reader := bufio.NewReader(conn)
			var cast, warned bool
			for {
				frame, err := reader.ReadString('!')
				if strings.HasPrefix(frame, "*") {
					if _, err := conn.Write([]byte{'*'}); err != nil {
						t.Fatal(err)
					}
					frame = strings.TrimLeft(frame, "*")
				}
				if err != nil || len(frame) < protocol.DefBlockSize+2 || frame[0] != '#' {
					t.Fatalf("读取施法回包 %q: %v", frame, err)
				}
				msg := protocol.DecodeMessage(frame[1 : 1+protocol.DefBlockSize])
				switch msg.Ident {
				case protocol.SMSpell:
					cast = true
				case protocol.SMSysMessage:
					warned = strings.Contains(protocol.DecodeString(frame[1+protocol.DefBlockSize:len(frame)-1]), "魔法值不足")
				case protocol.SMMagicFireFail:
					if mp != 0 || cast || !warned || len(watcher.msgList) != 0 {
						t.Fatalf("缺蓝反馈错误，动作 %t，提醒 %t，旁观者消息 %v", cast, warned, watcher.msgList)
					}
					return
				case protocol.SMMagicFire:
					if mp == 0 || !cast || caster.WAbil.MP != mp-5 || msg.Recog != 1 || msg.Param != 10 || msg.Tag != 9 {
						t.Fatalf("施法回包异常 %+v，动作 %t，当前魔法值 %d", msg, cast, caster.WAbil.MP)
					}
					queued := watcher.msgList
					if len(queued) != 2 || queued[0].Ident != RM_SPELL || queued[1].Ident != RM_MAGICFIRE || queued[1].SourceID != caster.ID {
						t.Fatalf("旁观者消息顺序错误 %v", queued)
					}
					raw := []byte(queued[1].Msg)
					if len(raw) != 14 || binary.LittleEndian.Uint32(raw[10:]) != 150 || binary.LittleEndian.Uint16(raw[:2]) != 8 || binary.LittleEndian.Uint16(raw[2:4]) != 9 || binary.LittleEndian.Uint16(raw[4:]) != msg.Series {
						t.Fatalf("旁观者弹道起点或特效错误 %x", raw)
					}
					return
				}
			}
		})
	}
}

// TestAutoLockSpellConfirmation 验证自动选怪在释放和伤害之前通过本人的施法动作回传。
func TestAutoLockSpellConfirmation(t *testing.T) {
	server, session, conn := startMinimapServer(t)
	p := NewPlayObject(session, "法师", 1)
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	env := newTestEnv(25, 25)
	p.envir, p.CurrX, p.CurrY = env, 8, 9
	env.AddObject(8, 9, OS_MOVINGOBJECT, p)
	near := placeMonster(env, 0x1234567, 10, 9)
	placeMonster(env, 3, 12, 9)
	p.Job, p.WAbil.MP = 1, 100
	p.MagicDB = &MagicDB{byID: map[int]*MagicDef{11: {MagID: 11, Job: 1, Spell: 10, Effect: 7}}}
	p.learnMagic(11, 0, '1')
	p.HandleSpellFull(SendMessage{Param1: 11 | spellLockFlag}, server)
	if len(p.combatActions) != 1 {
		t.Fatal("雷电术未排入释放队列")
	}
	c := mockClient{conn: conn, t: t}
	for {
		msg, body := c.recv()
		if msg.Ident != protocol.SMSpell {
			continue
		}
		raw := []byte(body)
		if msg.Recog != p.ID || len(raw) != 17 || binary.LittleEndian.Uint32(raw[8:12]) != 11 || raw[12] != 7 || int32(binary.LittleEndian.Uint32(raw[13:])) != near.ID {
			t.Fatalf("未收到带有自动选怪编号的施法确认: %+v %x", msg, raw)
		}
		break
	}
	// 出手前原目标离开，原位置的新怪不能顶替它承受单体伤害。
	env.RemoveObject(10, 9, OS_MOVINGOBJECT, near)
	near.CurrX = 11
	env.AddObject(11, 9, OS_MOVINGOBJECT, near)
	placeMonster(env, 4, 10, 9)
	p.processCombatActions(p.combatActions[0].tick)
	if len(p.PendingMagics) != 0 {
		t.Fatal("自动锁定被原位置的其他怪物顶替")
	}
	x, y, id := p.autoLockMagicTarget(11, 0, 0, near.ID)
	if id != near.ID || x != 11 || y != 9 {
		t.Fatalf("下次施法没有跟随已选怪物: %d (%d,%d)", id, x, y)
	}
}
