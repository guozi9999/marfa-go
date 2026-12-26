// 本文件验证游戏画面左上角锁定目标纯文字信息与血量的筛选、自动锁定、技能命中锁定与状态计算。
package main

import (
	"encoding/binary"
	"strings"
	"testing"

	"github.com/guozi9999/marfago/internal/engine"
	"github.com/guozi9999/marfago/internal/mapformat"
	"github.com/guozi9999/marfago/internal/protocol"
)

func TestTargetHUDMonsterAndMagicLock(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	self := NewActor(1, 10, 10, 0)
	self.IsSelf = true
	s.State.MySelf = self
	s.State.Actors.Add(self)

	if _, ok := s.buildTargetHUDInfo(); ok {
		t.Fatal("未锁定目标时不应展示左上角目标信息")
	}

	boss := NewActor(2, 12, 15, 0)
	boss.Type = ActorMonster
	boss.UserName = "祖玛教主"
	boss.HP, boss.MaxHP = 1250, 2000
	boss.State = -0x80000000 | 0x40000000 | protocol.StateStoneMode
	s.State.Actors.Add(boss)

	mage := NewActor(3, 14, 16, 0)
	mage.Type = ActorHuman
	mage.UserName = "红名法师"
	mage.NameColor = 249
	mage.HP, mage.MaxHP = 1, 5000
	mage.State = 0x00100000
	s.State.Actors.Add(mage)

	// 同时存在点击锁定与魔法锁定时优先展示点击锁定目标。
	s.targetCret = boss
	s.spellTarget = mage
	info, ok := s.buildTargetHUDInfo()
	if !ok {
		t.Fatal("锁定怪物后应生成目标信息")
	}
	if info.Actor != boss || info.Tag != "怪物" || info.Name != "祖玛教主" || info.Coord != "12:15" {
		t.Fatalf("怪物目标信息不符: %+v", info)
	}
	if info.HPText != "血量: 1250/2000 (62%)" || info.Ratio <= 0.62 || info.Ratio >= 0.63 {
		t.Fatalf("怪物血量显示不符: text=%q ratio=%v", info.HPText, info.Ratio)
	}
	if len(info.Statuses) != 3 || info.Statuses[0].Label != "绿毒" || info.Statuses[1].Label != "红毒" || info.Statuses[2].Label != "麻痹" {
		t.Fatalf("怪物异常状态标签不符: %+v", info.Statuses)
	}

	// 怪物死亡后自动回退到存活的魔法锁定目标，且 1/5000 血量显示 1% 而非 0%。
	boss.Death = true
	info, ok = s.buildTargetHUDInfo()
	if !ok || info.Actor != mage || info.Tag != "魔锁" {
		t.Fatalf("回退到魔法锁定目标失败: ok=%v info=%+v", ok, info)
	}
	if info.HPText != "血量: 1/5000 (1%)" {
		t.Fatalf("低血量百分比错误: got %q, want 血量: 1/5000 (1%%)", info.HPText)
	}
	if info.NameColor != ([4]float32{1, 0.2, 0.2, 1}) {
		t.Fatalf("红名颜色未保留: %+v", info.NameColor)
	}
	if len(info.Statuses) != 1 || info.Statuses[0].Label != "盾" {
		t.Fatalf("魔法盾标签不符: %+v", info.Statuses)
	}

	// 直接锁定玩家且尚未同步血量上限时显示“血量: 未知”。
	mage.HP, mage.MaxHP = 0, 0
	s.targetCret = mage
	info, ok = s.buildTargetHUDInfo()
	if !ok || info.Tag != "玩家" || info.HPText != "血量: 未知" || info.Ratio != 0 {
		t.Fatalf("玩家未知血量展示不符: ok=%v info=%+v", ok, info)
	}

	// 按 Esc 解锁后立即隐藏。
	s.OnKey(keyEscape, 1)
	if _, ok := s.buildTargetHUDInfo(); ok {
		t.Fatal("按 Esc 取消锁定后应隐藏左上角目标信息")
	}

	// 自己与潜地目标均不展示。
	s.targetCret = self
	if _, ok := s.buildTargetHUDInfo(); ok {
		t.Fatal("不应将自身作为锁定目标展示")
	}
	mage.Burrowed = true
	s.spellTarget = mage
	if _, ok := s.buildTargetHUDInfo(); ok {
		t.Fatal("潜地目标不应展示")
	}
	s.Update(0.016)
	if s.spellTarget != nil {
		t.Fatal("Update 应清理已潜地的魔法锁定目标")
	}
}

// TestTargetHUDAutoHuntAndSkillHit 验证挂机自动锁定目标与无锁定时技能命中谁即锁定展示谁。
func TestTargetHUDAutoHuntAndSkillHit(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.mapData = &mapformat.MapData{Width: 10, Height: 10, CellInfos: make([]mapformat.CellInfo, 100)}
	self := NewActor(1, 3, 3, 0)
	self.IsSelf = true
	s.State.MySelf = self
	s.State.Actors.Add(self)

	monA := NewActor(10, 6, 3, 0)
	monA.Type, monA.Race, monA.UserName = ActorMonster, 51, "白野猪"
	monA.HP, monA.MaxHP = 800, 1000
	s.State.Actors.Add(monA)

	monB := NewActor(11, 4, 4, 0)
	monB.Type, monB.Race, monB.UserName = ActorMonster, 51, "邪恶毒蛇"
	monB.HP, monB.MaxHP = 1500, 1500
	s.State.Actors.Add(monB)

	// 1. 挂机自动锁定：即使还在朝怪物寻路（尚未进入攻击距离），左上角也应展示挂机锁定的怪物。
	s.assistOptions.MonsterFilter = "白野猪"
	s.sendMove = func(ident, dir int) {}
	s.toggleAssistHunt()
	s.updateAssistHunt(1000)
	info, ok := s.buildTargetHUDInfo()
	if !ok || info.Actor != monA || info.Tag != "挂机" || info.HPText != "血量: 800/1000 (80%)" {
		t.Fatalf("挂机自动锁定寻路时未展示目标信息: ok=%v info=%+v", ok, info)
	}
	s.stopAssistHunt()
	if _, ok := s.buildTargetHUDInfo(); ok {
		t.Fatal("停止挂机后应清除挂机目标展示")
	}

	// 2. 无显式锁定时，使用技能打中谁就锁定展示谁，并随后续命中切换目标与血量。
	h := &NetHandler{playScene: s}
	sendSkillHit := func(victim *Actor, hp, maxHP, dmg uint16) {
		body := string(protocol.EncodeMessageBodyWL(&protocol.MessageBodyWL{
			LTag1: self.RecogID,
			LTag2: protocol.StruckMagic,
		}))
		h.HandleMessage(protocol.MakeDefaultMsg(protocol.SMStruck, victim.RecogID, hp, maxHP, dmg), body, "")
	}

	sendSkillHit(monB, 1200, 1500, 300)
	info, ok = s.buildTargetHUDInfo()
	if !ok || info.Actor != monB || info.Name != "邪恶毒蛇" || info.HPText != "血量: 1200/1500 (80%)" {
		t.Fatalf("技能命中邪恶毒蛇后未锁定展示: ok=%v info=%+v", ok, info)
	}

	// 再次用技能打中白野猪，展示目标立即切换到白野猪。
	sendSkillHit(monA, 600, 1000, 200)
	info, ok = s.buildTargetHUDInfo()
	if !ok || info.Actor != monA || info.Name != "白野猪" || info.HPText != "血量: 600/1000 (60%)" {
		t.Fatalf("技能命中新目标后未切换展示: ok=%v info=%+v", ok, info)
	}

	// 旧服务端只回传施法动作，随后用自己的首次命中补锁。
	s.assistOptions.MagicLock = true
	s.spellTarget = nil
	s.SetSendSpell(func(int, int, int, int32) {})
	s.castHotkeySpell(11, 0, 0, nil)
	raw := make([]byte, 13)
	binary.LittleEndian.PutUint32(raw[8:], 11)
	h.HandleMessage(protocol.MakeDefaultMsg(protocol.SMSpell, self.RecogID, 3, 3, 0), string(raw), "")
	sendSkillHit(monB, 900, 1500, 300)
	if s.spellTarget != monB {
		t.Fatal("开启魔法锁定且无当前目标时，技能命中后应自动锁定该目标")
	}

	// 按 Esc 清空全部锁定与命中展示。
	s.OnKey(keyEscape, 1)
	if _, ok := s.buildTargetHUDInfo(); ok {
		t.Fatal("按 Esc 后应清空技能命中锁定展示")
	}
}

// TestTargetHUDLineFormatAndToggle 验证目标信息为单行名称+血量、不含坐标与换行，并受内挂开关控制。
func TestTargetHUDLineFormatAndToggle(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	self := NewActor(1, 3, 3, 0)
	self.IsSelf = true
	s.State.MySelf = self
	s.State.Actors.Add(self)

	mon := NewActor(2, 10, 12, 0)
	mon.Type = ActorMonster
	mon.UserName = "牛魔侍卫"
	mon.HP, mon.MaxHP = 195, 550
	s.State.Actors.Add(mon)

	s.targetCret = mon
	info, ok := s.buildTargetHUDInfo()
	if !ok {
		t.Fatal("锁定怪物后应生成目标信息")
	}
	line := formatTargetHUDLine(info)
	if line != "牛魔侍卫 血量: 195/550 (35%)" {
		t.Fatalf("目标信息单行文本不符: got %q", line)
	}
	if strings.ContainsAny(line, "\r\n") || strings.Contains(line, "10:12") || strings.Contains(line, "[") {
		t.Fatalf("目标信息不应包含换行、坐标或标签: %q", line)
	}
	if !s.targetHUDVisible() {
		t.Fatal("内挂开关默认应显示目标信息")
	}
	s.assistOptions.HideTargetHUD = true
	if s.targetHUDVisible() {
		t.Fatal("关闭内挂开关后应隐藏目标信息")
	}
	s.assistOptions.HideTargetHUD = false
	if !s.targetHUDVisible() {
		t.Fatal("重新开启内挂开关后应显示目标信息")
	}
}

// TestAutoSpellLockBeforeDamage 验证从快捷键到服务器确认、换怪及取消的完整锁定流程。
func TestAutoSpellLockBeforeDamage(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.cam = engine.NewCamera(ScreenWidth, ScreenHeight)
	my := NewActor(1, 3, 3, 0)
	my.IsSelf = true
	s.State.MySelf = my
	s.State.Actors.Add(my)
	a := NewActor(0x1234567, 6, 4, 0)
	b := NewActor(3, 5, 4, 0)
	for _, m := range []*Actor{a, b} {
		m.Type = ActorMonster
		s.State.Actors.Add(m)
	}
	s.assistOptions.MagicLock = true
	s.State.Magics = []LearnedMagic{{MagID: 11, Key: '1'}, {MagID: 1, Key: '2'}, {MagID: 31, Key: '3'}, {MagID: 22, Key: '4'}}
	s.mouseY = MapSurfaceH
	var id int32
	s.SetSendSpell(func(_, _, _ int, target int32) { id = target })
	cast := func(key int, want int32) {
		t.Helper()
		id = -1
		s.lastSpellTick = 0
		s.OnKey(key, 1)
		if id != want {
			t.Fatalf("技能键 %d 实际目标 %d，预期 %d", key, id, want)
		}
	}
	h := NetHandler{playScene: s}
	confirm := func(src, target *Actor) {
		raw := make([]byte, 13)
		binary.LittleEndian.PutUint32(raw[8:], 11)
		raw = binary.LittleEndian.AppendUint32(raw, uint32(target.RecogID))
		msg := protocol.MakeDefaultMsg(protocol.SMSpell, src.RecogID, 3, 3, 0)
		e, ok := classifyPayload(protocol.EncodeMessage(msg) + protocol.EncodeBuffer(raw))
		if !ok {
			t.Fatal("施法确认无法解析")
		}
		h.HandleMessage(e.msg, e.body, e.rawBody)
	}
	cast(290, 0)
	// 上次施法的延迟伤害先到，不能抢走当前技能的目标。
	hit := func(m *Actor) {
		raw := protocol.EncodeMessageBodyWL(&protocol.MessageBodyWL{LTag1: my.RecogID, LTag2: protocol.StruckMagic})
		h.HandleMessage(protocol.MakeDefaultMsg(protocol.SMStruck, m.RecogID, 50, 100, 10), string(raw), "")
	}
	hit(b)
	confirm(b, b)
	if s.spellTarget != nil {
		t.Fatal("锁定了旁观者的技能目标")
	}
	confirm(my, a)
	hit(b)
	if s.lockedTargetActor() != a || s.targetCret != nil {
		t.Fatal("施法确认时应立即魔锁且不发起近战追击")
	}
	cast(291, a.RecogID)
	cast(292, 0)
	cast(293, 0)
	cast(290, a.RecogID)
	s.targetCret = b
	cast(291, b.RecogID)
	if s.lockedTargetActor() != b {
		t.Fatal("点击新怪后仍显示旧目标")
	}
	s.OnKey(keyEscape, 1)
	cast(290, 0)
	s.OnKey(keyEscape, 1)
	confirm(my, a)
	if s.spellTarget != nil {
		t.Fatal("Esc 后迟到的确认不应重新锁定")
	}
	cast(290, 0)
	a.Burrowed = true
	confirm(my, a)
	if s.spellTarget != nil {
		t.Fatal("已潜地的怪物不应锁定")
	}
	cast(290, 0)
	confirm(my, b)
	s.State.Actors.Remove(b.RecogID)
	cast(290, 0)
}
