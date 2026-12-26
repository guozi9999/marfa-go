// 本文件负责玩家魔法施放、目标锁定及伤害结算。
package main

import (
	"encoding/binary"
	"math"
	"math/rand"
	"slices"
	"time"

	"github.com/guozi9999/marfago/internal/log"
	"github.com/guozi9999/marfago/internal/netserver"
	"github.com/guozi9999/marfago/internal/protocol"
)

type PlayerMagic struct {
	MagID      int  `json:"magId"`
	Level      int  `json:"level"`
	Key        byte `json:"key"`
	TrainPoint int  `json:"trainPoint"`
}

// spellLockFlag 在 CMSpell.Param 中标记手动施法的魔法锁定。
const spellLockFlag = 0x4000

// amuletSkills 记录道术每次施法消耗的护身符数量。
var amuletSkills = map[int]int{
	13: 1, 14: 1, 15: 1, 16: 1, 17: 1, 18: 1, 19: 1, 30: 5, 50: 1,
}

// isImplementedActiveSpell 判断技能是否有主动施法结算，供施法和书店共用。
func isImplementedActiveSpell(magID int) bool {
	switch magID {
	case 26, 27, 35, 39, 41, // 战士主动技能
		1, 5, 8, 9, 10, 11, 20, 21, 22, 23, 24, 31, 32, 33, 44, 45, 46, 47, 58, 74, 1012, // 法师
		2, 6, 13, 14, 15, 16, 17, 18, 19, 28, 29, 30, 48, 50, 55: // 道士
		return true
	default:
		return false
	}
}

// HandleSpellFull 校验施法请求并结算技能和消耗。
func (p *PlayObject) HandleSpellFull(msg SendMessage, server *netserver.TCPServer) {
	magID := msg.Param1
	// CMSpell.Param 的高位标记内挂施法，技能沿用正常消耗和伤害结算。
	auto := magID&0x8000 != 0
	lock := magID&spellLockFlag != 0
	magID &^= 0x8000 | spellLockFlag
	huntAttack := false
	if auto {
		if p.Death || p.Ghost || p.OnHorse || p.envir == nil {
			return
		}
		switch magID {
		case 26:
			now := time.Now().UnixMilli()
			if (p.FireHitActive && now-p.FireHitTick < p.Engine.Config.GetFireHitWindow()) ||
				now-p.FireHitTick < p.Engine.Config.GetFireHitCooldown() || p.UseItems[protocol.UWeapon] == nil {
				return
			}
		case 31:
			if p.StatusTimeArr[STATE_BUBBLEDEFENCE] > 0 || p.HasMagicShield {
				return
			}
		case 2:
			if msg.TargetID != p.ID || p.WAbil.MaxHP == 0 || int(p.WAbil.HP)*100 > int(p.WAbil.MaxHP)*60 || p.IncHealing > 0 {
				return
			}
		case 17, 30, 41, 55:
			p.cleanSlaveList()
			if len(p.SlaveIDs) != 0 {
				return
			}
		case 1, 5, 11, 13, 44, 45:
			if p.envir.Flag.Safe || p.envir.Flag.NoHangup || IsSafeZone(p.envir, p.CurrX, p.CurrY) {
				return
			}
			mon, ok := p.envir.getObjectByID(msg.TargetID).(*MonsterObject)
			if !ok || mon.Death || mon.Ghost || mon.Hidden || (magID != 11 && p.findAttackTarget(mon.CurrX, mon.CurrY) != mon.BaseObject) {
				return
			}
			huntAttack = true
		default:
			return
		}
	}
	switch magID {
	case 3, 4, 7:
		// 基本剑术、精神力战法和攻杀剑术由属性或出刀流程结算。
		return
	case 12, 25, 40:
		// 剑法开关只影响后续出刀。
		if p.Job != 0 || p.findMagic(magID) == nil {
			return
		}
		// 内挂面板用坐标标记显式设置，技能快捷键仍使用切换行为。
		set := msg.Param2 == 0xffff
		switch magID {
		case 12:
			if set && p.longHitDisabled == (msg.Param3 == 0) {
				return
			}
			p.toggleSwordSkill(server, &p.longHitDisabled, "刺杀剑法", "LNG")
		case 25:
			if set && p.wideHitDisabled == (msg.Param3 == 0) {
				return
			}
			p.toggleSwordSkill(server, &p.wideHitDisabled, "半月弯刀", "WID")
		case 40:
			p.toggleSwordSkill(server, &p.twinHitDisabled, "双龙斩", "TWN")
		}
		return
	}
	if !p.CanCast() {
		if !auto {
			p.sendMagicFail(server)
		}
		return
	}
	equipmentMagic := p.findEquipmentMagic(magID)
	pm := equipmentMagic
	if pm == nil {
		pm = p.findMagic(magID)
	}
	if pm == nil || p.MagicDB == nil {
		p.sendMagicFail(server)
		return
	}
	def := p.MagicDB.GetByID(magID)
	if def == nil || (byte(def.Job) != p.Job && equipmentMagic == nil) {
		p.sendMagicFail(server)
		return
	}

	now := time.Now().UnixMilli()
	cost := def.spellCost(pm.Level)
	if auto && int(p.WAbil.MP) < cost {
		if huntAttack {
			server.SendRaw(p.Session.ID, "#+AHM!")
		}
		return
	}
	if magID == 26 {
		// 烈火蓄力使用独立冷却，不占用施法动作或依赖鼠标指向。
		if p.UseItems[protocol.UWeapon] == nil {
			p.sendMagicFail(server)
			return
		}
		if now-p.FireHitTick < p.Engine.Config.GetFireHitCooldown() {
			p.sysMsg(server, "烈火剑法尚在冷却。")
			return
		}
		if int(p.WAbil.MP) < cost {
			p.sysMsg(server, "魔法值不足，无法施放烈火剑法。")
			return
		}
		p.WAbil.MP -= uint16(cost)
		p.FireHitActive = true
		p.FireHitTick = now
		p.sendHealthSpell(server)
		server.SendRaw(p.Session.ID, "#+FIR!")
		return
	}
	if !isImplementedActiveSpell(magID) {
		p.sysMsg(server, def.MagName+"暂未实现。")
		return
	}

	targetX, targetY := msg.Param2, msg.Param3
	var healingTarget *PlayObject
	var lockID int32
	switch magID {
	case 8, 17, 18, 21, 24, 30, 31, 41, 46, 48, 50, 55, 74:
		// 自身技能以施法者为中心。
		targetX, targetY = p.CurrX, p.CurrY
	case 27, 35:
		// 冲撞和推击可朝锁定目标出手。
		targetX, targetY = p.CurrX, p.CurrY
		if lock {
			targetX, targetY, lockID = p.autoLockMagicTarget(magID, targetX, targetY, msg.TargetID)
		}
	case 2:
		healingTarget, _ = p.envir.getObjectByID(msg.TargetID).(*PlayObject)
		if healingTarget == nil || healingTarget.Death || healingTarget.Ghost {
			healingTarget, _ = p.envir.GetMovingObject(targetX, targetY).(*PlayObject)
		}
		if healingTarget == nil || healingTarget.Death || healingTarget.Ghost {
			healingTarget = p
		}
		targetX, targetY = healingTarget.CurrX, healingTarget.CurrY
	default:
		if lock {
			targetX, targetY, lockID = p.autoLockMagicTarget(magID, targetX, targetY, msg.TargetID)
		} else if autoTargetMagic(magID) {
			// 直接指向对象和挂机选择的对象仍按其当前坐标施法。
			if target := p.liveSpellTarget(msg.TargetID); target != nil {
				targetX, targetY = target.CurrX, target.CurrY
			}
		}
	}
	dir := p.Dir
	if targetX != p.CurrX || targetY != p.CurrY {
		dir = dirToward(p.CurrX, p.CurrY, targetX, targetY)
	}
	var blinkMap *Environment
	if magID == 21 && def.Job == 1 {
		if p.envir != nil && p.envir.Flag.NoRandomMove {
			p.sysMsg(server, "这张地图禁止随机传送。")
			p.sendMagicFail(server)
			return
		}
		if p.MapMgr != nil {
			blinkMap = p.MapMgr.FindMap(p.Engine.Config.GetHomeMap())
		}
		if blinkMap == nil {
			p.sysMsg(server, "瞬息移动的目的地图不可用。")
			p.sendMagicFail(server)
			return
		}
	}

	if int(p.WAbil.MP) < cost {
		p.sysMsg(server, "魔法值不足，无法施法。")
		p.sendMagicFail(server)
		return
	}

	reagentSlot, reagentCost, poisonKind := -1, uint16(0), POISON_DECHEALTH
	if def.Job == 2 {
		need := amuletSkills[magID]
		poison := magID == 6
		if poison {
			need = 1
		}
		if need > 0 {
			reagentCost = uint16(need * 100)
			reagentSlot, poisonKind = p.findSpellReagent(reagentCost, poison)
		}
		if need > 0 && reagentSlot < 0 {
			if auto {
				if huntAttack {
					server.SendRaw(p.Session.ID, "#+AHM!")
				}
				return
			}
			if poison {
				p.sysMsg(server, "缺少毒药，无法施法。")
			} else {
				p.sysMsg(server, "缺少护身符，无法施法。")
			}
			p.sendMagicFail(server)
			return
		}
	}

	// Delphi: 魔法射程校验 abs(我-目标) <= nMagicAttackRage (Magic.pas:266)
	dx := targetX - p.CurrX
	dy := targetY - p.CurrY
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx > dy {
		if dx > p.Engine.Config.GetMagicAttackRange() {
			p.sendMagicFail(server)
			return
		}
	} else {
		if dy > p.Engine.Config.GetMagicAttackRange() {
			p.sendMagicFail(server)
			return
		}
	}

	summon := def.Job == 2 && (magID == 17 || magID == 30 || magID == 41 || magID == 55)
	mirror := def.Job == 1 && (magID == 46 || magID == 74)
	petX := p.CurrX + 1
	if summon || mirror {
		p.cleanSlaveList()
		if len(p.SlaveIDs) >= p.Engine.Config.GetMaxSlaves() {
			p.sysMsg(server, "宠物数量已达上限，无法召唤。")
			p.sendMagicFail(server)
			return
		}
		if !p.envir.CanWalk(petX, p.CurrY) {
			petX = p.CurrX - 1
			if !p.envir.CanWalk(petX, p.CurrY) {
				p.sysMsg(server, "身边没有可供宠物落脚的位置。")
				p.sendMagicFail(server)
				return
			}
		}
	}

	// 失败的目标、蓝量和耗材校验不占用施法间隔。
	requestTick := msg.SpellRequestTick
	if requestTick == 0 {
		requestTick = now
	}
	spellTick := p.SpellTick
	spellInterval := p.Engine.Config.playerSpellInterval(def.Job)
	if spellInterval > p.Engine.Config.GetSpellInterval() && requestTick-spellTick < spellInterval && !p.TestSpeedMode {
		p.sendMagicFail(server)
		return
	}
	if !p.checkActionSpeed(requestTick, spellInterval, &spellTick, protocol.CMSpell, server) ||
		!p.checkActionTransition(requestTick, protocol.CMSpell, dir, server) {
		return
	}
	p.SpellTick = spellTick
	p.WAbil.MP -= uint16(cost)
	p.sendHealthSpell(server)

	// 视野广播会跳过施法者，自己也需要收到施法动作确认。
	p.Dir = dir
	if magID != 27 {
		p.sendSpellToClient(server, SendMessage{SourceID: p.ID, Param1: magID, TargetID: lockID})
		p.SendRefMsg(RM_SPELL, magID, p.CurrX, p.CurrY, "")
	}

	basePower := def.Power
	if def.MaxPower > def.Power {
		basePower += rand.Intn(def.MaxPower - def.Power)
	}
	power := def.scale(basePower, pm.Level) + def.DefPower
	if def.DefMaxPower > def.DefPower {
		power += rand.Intn(def.DefMaxPower - def.DefPower)
	}
	var ability uint32
	switch def.Job {
	case 1:
		ability = p.WAbil.MC
	case 2:
		ability = p.WAbil.SC
	}
	if magID == 2 || magID == 29 {
		power += 2 * getRPow(int(ability))
	} else if def.Job == 1 || def.Job == 2 {
		power = p.rollAttackPower(power, ability)
	}

	var selectedID int32
	if lock {
		selectedID = lockID
	} else if magID == 11 {
		selectedID = msg.TargetID
	}
	// 攻击法术在施法动作第 4 帧释放，弹道和落地时间从释放时起算。
	const releaseDelay = 4 * 60
	switch def.Job {
	case 0:
		p.castWarriorSpell(server, magID, power, targetX, targetY)
	case 1:
		if mirror {
			p.summonPet(magID, petX, p.CurrY)
			p.sendMagicFire(server, magID, petX, p.CurrY, 0, 0)
		} else if magID == 21 {
			// 瞬息移动按熟练度判定，成功时随机传送到出生省。
			p.sendMagicFire(server, magID, targetX, targetY, 0, 0)
			if rand.Intn(11) < pm.Level*2+4 {
				p.teleportRandomTo(server, blinkMap)
			} else {
				p.sysMsg(server, "瞬息移动失败。")
			}
		} else {
			if magID == 31 {
				p.bubbleLevel = pm.Level
			}
			cast := func() { p.castMageSpell(server, magID, power, targetX, targetY, selectedID, dir) }
			switch magID {
			case 31, 20:
				cast()
			default:
				p.combatActions = append(p.combatActions, combatAction{now + releaseDelay, p.envir, cast})
			}
		}
	case 2:
		if healingTarget != nil {
			p.healTarget(server, healingTarget, power)
			p.sendMagicFire(server, magID, targetX, targetY, 0, 0)
		} else if summon {
			p.summonPet(magID, petX, p.CurrY)
			p.sendMagicFire(server, magID, targetX, targetY, 0, 0)
		} else {
			cast := func() { p.castTaoistSpell(server, magID, power, targetX, targetY, poisonKind, selectedID) }
			switch magID {
			case 6, 13, 48:
				p.combatActions = append(p.combatActions, combatAction{now + releaseDelay, p.envir, cast})
			default:
				cast()
			}
		}
		if reagentSlot >= 0 {
			p.consumeSpellReagent(server, reagentSlot, reagentCost)
		}
	}

	if equipmentMagic == nil {
		p.trainSkill(pm, server)
	}

	log.Logf(log.LevelInfo, "Magic", "%s cast %s (id=%d, power=%d)", p.Name, def.MagName, magID, power)
}

// liveSpellTarget 在当前地图中查找存活且可见的角色或怪物。
func (p *PlayObject) liveSpellTarget(id int32) *BaseObject {
	switch obj := p.envir.getObjectByID(id).(type) {
	case *MonsterObject:
		if !obj.Death && !obj.Ghost && !obj.Hidden {
			return obj.BaseObject
		}
	case *PlayObject:
		if obj.ID != p.ID && !obj.Death && !obj.Ghost && !obj.Hidden {
			return obj.BaseObject
		}
	}
	return nil
}

// autoLockMagicTarget 用目标实时位置瞄准，没有选中对象时为攻击技能寻找附近怪物。
func (p *PlayObject) autoLockMagicTarget(magID, tx, ty int, targetID int32) (int, int, int32) {
	// 火墙只能按地面坐标铺设，旧客户端传来的锁定目标也不参与选点。
	if magID == 22 {
		return tx, ty, 0
	}
	target := p.liveSpellTarget(targetID)
	switch magID {
	case 14, 15, 19, 29:
		// 范围增益和治疗可跟随玩家，也可按光标位置施放。
		if p.envir.getPlayerByBase(target) != nil {
			return target.CurrX, target.CurrY, 0
		}
		return tx, ty, 0
	case 20, 32:
		// 诱惑之光和圣言术只有怪物目标。
		if p.envir.getMonsterByBase(target) != nil {
			return target.CurrX, target.CurrY, target.ID
		}
	default:
		if target != nil {
			return target.CurrX, target.CurrY, target.ID
		}
	}
	if target := p.findAttackTarget(tx, ty); target != nil && !target.Hidden && p.envir.getMonsterByBase(target) != nil {
		return tx, ty, target.ID
	}
	attackRange := p.Engine.Config.GetMagicAttackRange()
	lineSpell := magID == 9 || magID == 10
	switch magID {
	case 27:
		attackRange = min(attackRange, 3)
	case 35:
		attackRange = min(attackRange, 1)
	case 9:
		attackRange = min(attackRange, 4)
	case 10:
		attackRange = min(attackRange, 8)
	}
	needsClearPath := magID == 1 || magID == 5 || magID == 10 || magID == 13 || magID == 44 || magID == 45
	var bestID int32
	bestX, bestY := tx, ty
	bestDist := attackRange + 1
	for _, obj := range p.envir.GetRangeObjects(p.CurrX, p.CurrY, attackRange) {
		mon, ok := obj.(*MonsterObject)
		if !ok || mon.Death || mon.Ghost || mon.Hidden || mon.PlayerMasterID != 0 || mon.IsSafeZoneGuard ||
			(magID == 32 && mon.LifeAttrib != LA_UNDEAD) {
			continue
		}
		dx, dy := absInt(mon.CurrX-p.CurrX), absInt(mon.CurrY-p.CurrY)
		dist := max(dx, dy)
		if dist >= bestDist || (lineSpell && (dist == 0 || (dx != 0 && dy != 0 && dx != dy))) ||
			(needsClearPath && !p.magCanHitTarget(mon.CurrX, mon.CurrY)) ||
			(magID == 10 && !p.envir.CanWalkEx(mon.CurrX, mon.CurrY, true)) ||
			p.findAttackTarget(mon.CurrX, mon.CurrY) != mon.BaseObject {
			continue
		}
		bestX, bestY, bestDist, bestID = mon.CurrX, mon.CurrY, dist, mon.ID
	}
	return bestX, bestY, bestID
}

// autoTargetMagic 判断关闭魔法锁定时仍按对象直接瞄准的技能。
func autoTargetMagic(magID int) bool {
	switch magID {
	case 1, 5, 6, 9, 10, 11, 13, 20, 32, 44, 45:
		return true
	default:
		return false
	}
}

// spellVictim 优先取落点上锁定的对象，避免命中同格的其他对象。
func (p *PlayObject) spellVictim(tx, ty int, selectedID int32) *BaseObject {
	var target *BaseObject
	if selectedID == 0 {
		target = p.findAttackTarget(tx, ty)
	} else {
		target = p.liveSpellTarget(selectedID)
	}
	if target == nil || target.CurrX != tx || target.CurrY != ty {
		return nil
	}
	if player := p.envir.getPlayerByBase(target); player != nil &&
		(!p.canMeleeAttackTarget(target) || p.IsProtectTarget(player)) {
		return nil
	}
	return target
}

// castWarriorSpell 结算战士的主动技能。
func (p *PlayObject) castWarriorSpell(server *netserver.TCPServer, magID, power, tx, ty int) {
	switch magID {
	case 27: // 冲撞（RushKung）— F2: 含目标推动/伤害/回弹
		dx, dy := dirToOffset(p.Dir)
		if p.envir == nil {
			break
		}
		// 检测路径上的目标（1-3格）
		var target any
		var targetDist int
		rushDist := 0
		for dist := 1; dist <= 3; dist++ {
			tx, ty := p.CurrX+dx*dist, p.CurrY+dy*dist
			if !p.envir.CanWalkEx(tx, ty, true) {
				break
			}
			obj := p.envir.GetMovingObject(tx, ty)
			if obj != nil {
				target = obj
				targetDist = dist
				break
			}
			rushDist = dist
		}
		if target == nil {
			// 逐格检查地形，前方无路时不跨过障碍。
			if rushDist == 0 {
				p.sysMsg(server, "前方受阻，无法冲撞。")
				break
			}
			rushX := p.CurrX + dx*rushDist
			rushY := p.CurrY + dy*rushDist
			p.envir.RemoveObject(p.CurrX, p.CurrY, OS_MOVINGOBJECT, p)
			p.CurrX, p.CurrY = rushX, rushY
			p.envir.AddObject(rushX, rushY, OS_MOVINGOBJECT, p)
			p.broadcastRushMovement(server, p.Dir)
		} else {
			// 有目标：尝试推动目标
			pushX := p.CurrX + dx*(targetDist+1)
			pushY := p.CurrY + dy*(targetDist+1)
			pushed := false
			if p.envir.CanWalk(pushX, pushY) {
				// 推动目标
				switch t := target.(type) {
				case *MonsterObject:
					if !t.Death && !t.Ghost && !t.IsSafeZoneGuard && !t.IsStructure && !isTrainer(t) {
						p.envir.RemoveObject(t.CurrX, t.CurrY, OS_MOVINGOBJECT, t)
						t.CurrX, t.CurrY = pushX, pushY
						p.envir.AddObject(pushX, pushY, OS_MOVINGOBJECT, t)
						p.envir.broadcastRefMsg(t.BaseObject, RM_WALK, t.ID, pushX, pushY, p.Dir)
						// 伤害
						dmg := rand.Intn(power+1) + power/2
						p.applyDamage(server, t.BaseObject, dmg, protocol.StruckPhysical)
						pushed = true
					}
				case *PlayObject:
					if !t.Ghost && !t.Death && p.CanAttackTarget(t.BaseObject) {
						p.envir.RemoveObject(t.CurrX, t.CurrY, OS_MOVINGOBJECT, t)
						t.CurrX, t.CurrY = pushX, pushY
						p.envir.AddObject(pushX, pushY, OS_MOVINGOBJECT, t)
						t.Dir = (p.Dir + 4) % 8
						t.broadcastRushMovement(server, t.Dir|8)
						pushed = true
					}
				}
			}
			if pushed {
				// 冲到目标位置
				rushX := p.CurrX + dx*targetDist
				rushY := p.CurrY + dy*targetDist
				p.envir.RemoveObject(p.CurrX, p.CurrY, OS_MOVINGOBJECT, p)
				p.CurrX, p.CurrY = rushX, rushY
				p.envir.AddObject(rushX, rushY, OS_MOVINGOBJECT, p)
				p.broadcastRushMovement(server, p.Dir)
			} else {
				// 被阻挡：回弹1格
				backX := p.CurrX - dx
				backY := p.CurrY - dy
				if p.envir.CanWalk(backX, backY) {
					p.envir.RemoveObject(p.CurrX, p.CurrY, OS_MOVINGOBJECT, p)
					p.CurrX, p.CurrY = backX, backY
					p.envir.AddObject(backX, backY, OS_MOVINGOBJECT, p)
					p.broadcastRushMovement(server, p.Dir|8)
				} else {
					p.sysMsg(server, "前方受阻，无法冲撞。")
				}
			}
		}
	case 35: // Wind Tebo: push facing target
		dx, dy := dirToOffset(p.Dir)
		obj := p.envir.GetMovingObject(p.CurrX+dx, p.CurrY+dy)
		if obj != nil {
			if mon, ok := obj.(*MonsterObject); ok && !mon.Death {
				if int(p.WAbil.Level) > int(mon.WAbil.Level) && rand.Intn(20) < 12 {
					pushX := mon.CurrX + dx*2
					pushY := mon.CurrY + dy*2
					if p.envir.CanWalk(pushX, pushY) {
						p.envir.RemoveObject(mon.CurrX, mon.CurrY, OS_MOVINGOBJECT, mon)
						mon.CurrX, mon.CurrY = pushX, pushY
						p.envir.AddObject(pushX, pushY, OS_MOVINGOBJECT, mon)
						mon.SendRefMsg(RM_WALK, mon.Dir, pushX, pushY, "")
					}
				}
			}
		}
	case 41: // 狮子吼使施法者周围的低等级野怪暂时停止行动。
		until := time.Now().Add(time.Duration(3+p.findMagic(magID).Level) * time.Second).UnixMilli()
		stunned := false
		for _, obj := range p.envir.GetRangeObjects(p.CurrX, p.CurrY, 2) {
			mon, ok := obj.(*MonsterObject)
			if !ok || mon.Ghost || mon.Death || mon.Hidden || mon.FixedHide || mon.IsStructure ||
				mon.IsSafeZoneGuard || mon.PlayerMasterID != 0 || mon.WAbil.Level >= p.WAbil.Level {
				continue
			}
			mon.lionRoarUntil = max(mon.lionRoarUntil, until)
			stunned = true
		}
		p.sendMagicFire(server, magID, p.CurrX, p.CurrY, 0, 0)
		if !stunned {
			p.sysMsg(server, "附近没有可被狮子吼震慑的怪物。")
		}
	case 39: // Group DeDing: AoE physical around target
		radius := 1
		objs := p.envir.GetRangeObjects(tx, ty, radius)
		for _, obj := range objs {
			switch t := obj.(type) {
			case *MonsterObject:
				if !t.Death && !t.Ghost {
					damage := power
					if rand.Intn(int(t.SpeedPoint)+1) >= p.HitPoint {
						damage = 0
					}
					if damage > 0 {
						p.applyDamage(server, t.BaseObject, damage, protocol.StruckPhysical)
					}
				}
			case *PlayObject:
				if !t.Ghost && !t.Death && t.ID != p.ID {
					damage := power
					p.applyDamage(server, t.BaseObject, damage, protocol.StruckPhysical)
				}
			}
		}
	}
}

// broadcastRushMovement 将冲撞落点同步给自己及附近玩家。
func (p *PlayObject) broadcastRushMovement(server *netserver.TCPServer, direction int) {
	p.sendRushMovement(server, SendMessage{SourceID: p.ID, Param1: direction, Param2: p.CurrX, Param3: p.CurrY})
	p.SendRefMsg(RM_RUSHKUNG, direction, p.CurrX, p.CurrY, "")
}

// sendRushMovement 用方向的第 4 位区分前冲和回弹，协议中沿用各自的动作。
func (p *PlayObject) sendRushMovement(server *netserver.TCPServer, msg SendMessage) {
	if msg.Param1&8 != 0 {
		msg.Param1 &= 7
		p.sendMovementToClient(server, protocol.SMBackStep, msg)
		return
	}
	p.sendMovementToClient(server, protocol.SMRushKung, msg)
}

// launchProjectile 按发射距离计算飞行时间。配置值对应水平八格，火符速度为火球的一半。
func (p *PlayObject) launchProjectile(server *netserver.TCPServer, magID, power, tx, ty int, selectedID int32) {
	if selectedID != 0 {
		if target := p.liveSpellTarget(selectedID); target != nil {
			tx, ty = target.CurrX, target.CurrY
		}
	}
	dx, dy := tx-p.CurrX, ty-p.CurrY
	distance := math.Hypot(float64(dx), float64(dy)*32/48)
	delay := p.Engine.Config.GetProjectileDelay()
	if magID == 13 {
		delay *= 2
	}
	flight := max(int64(50), int64(math.Round(distance*float64(delay)/8)))
	var id int32
	target := p.spellVictim(tx, ty, selectedID)
	if target != nil {
		id = target.ID
	}
	if (id != 0 || (selectedID == 0 && magID != 13)) && max(absInt(dx), absInt(dy)) <= p.Engine.Config.GetMagicAttackRange() && p.magCanHitTarget(tx, ty) {
		p.PendingMagics = append(p.PendingMagics, PendingMagic{MagID: magID, Power: power, TargetX: tx, TargetY: ty, TargetID: id, OriginX: p.CurrX, OriginY: p.CurrY, Envir: p.envir, FireTick: time.Now().UnixMilli() + flight})
	}
	p.sendMagicFire(server, magID, tx, ty, id, flight)
}

// castMageSpell 处理法师技能的伤害和特效。
func (p *PlayObject) castMageSpell(server *netserver.TCPServer, magID, power, tx, ty int, selectedID int32, dir int) {
	switch magID {
	case 1, 5, 44:
		p.launchProjectile(server, magID, power, tx, ty, selectedID)
		return
	case 9, 10:
		// 保存射线的起点和方向，生效时再逐格判断命中。
		dx, dy := dirToOffset(dir)
		delay := int64(6 * 50)
		if magID == 10 {
			tx, ty = p.CurrX+dx, p.CurrY+dy
			delay = 3 * 80
		}
		p.PendingMagics = append(p.PendingMagics, PendingMagic{MagID: magID, Power: power, OriginX: p.CurrX, OriginY: p.CurrY, Dir: dir, Envir: p.envir, FireTick: time.Now().UnixMilli() + delay})
	case 11, 45:
		// 雷电和灭天火在第 4 帧落下，躲避和伤害在落点判定。
		delay := int64(4 * 50)
		if magID == 45 {
			delay = 4 * 80
		}
		if target := p.spellVictim(tx, ty, selectedID); target != nil && (magID == 11 || p.magCanHitTarget(tx, ty)) {
			p.PendingMagics = append(p.PendingMagics, PendingMagic{MagID: magID, Power: power, TargetX: tx, TargetY: ty, TargetID: target.ID, Envir: p.envir, FireTick: time.Now().UnixMilli() + delay})
		}
	case 23, 24, 33, 47, 1012, 58:
		// 范围法术先显示特效，落地时再查找覆盖范围内的目标。
		if magID == 24 {
			tx, ty = p.CurrX, p.CurrY
		}
		p.PendingMagics = append(p.PendingMagics, PendingMagic{MagID: magID, Power: power, TargetX: tx, TargetY: ty, Envir: p.envir, FireTick: time.Now().UnixMilli() + 600})
	case 20: // 诱惑之光只收服符合条件的野怪。
		mon, ok := p.envir.GetMovingObject(tx, ty).(*MonsterObject)
		if ok && !mon.Death && !mon.Ghost && mon.PlayerMasterID == 0 && mon.MasterID == 0 &&
			!mon.IsSafeZoneGuard && !mon.IsStructure && !isTrainer(mon) && mon.AIBehavior != AISoccerBall &&
			mon.LifeAttrib != LA_UNDEAD && mon.WAbil.Level <= p.WAbil.Level &&
			int(mon.WAbil.HP)*3 < mon.MaxHP && rand.Intn(100) < 30+int(p.WAbil.Level) && p.addSlave(mon.ID) {
			p.attachPet(mon, 0)
			p.sysMsg(server, "已收服"+mon.displayName()+"。")
		} else {
			p.sysMsg(server, "诱惑之光未能收服目标。")
		}
	case 32: // 圣言术按等级与技能熟练度判定是否消灭亡灵。
		mon, ok := p.envir.GetMovingObject(tx, ty).(*MonsterObject)
		if ok && !mon.Death && !mon.Ghost && mon.LifeAttrib == LA_UNDEAD && mon.WAbil.Level < 50 {
			levelDiff := int(p.WAbil.Level) - int(mon.WAbil.Level)
			skillLevel := p.findMagic(magID).Level
			if levelDiff-1+rand.Intn(2) > 0 && rand.Intn(100) < skillLevel*7+15+levelDiff {
				p.applyDamage(server, mon.BaseObject, int(mon.WAbil.HP), protocol.StruckMagic)
				break
			}
		}
		p.sysMsg(server, "圣言术未能消灭目标。")
	case 31:
		// 魔法盾基础持续 36 秒，每级增加 6 秒，按 10 毫秒计量。
		p.bubbleTick = time.Now().UnixMilli()
		p.StatusTimeArr[STATE_BUBBLEDEFENCE] = int16(3600 + 600*p.bubbleLevel)
		p.broadcastCharacterStatus()
	case 8:
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if dx == 0 && dy == 0 {
					continue
				}
				tx2, ty2 := p.CurrX+dx, p.CurrY+dy
				obj := p.envir.GetMovingObject(tx2, ty2)
				if obj == nil {
					continue
				}
				if mon, ok := obj.(*MonsterObject); ok && !mon.Death {
					pushX := mon.CurrX + dx*2
					pushY := mon.CurrY + dy*2
					if p.envir.CanWalk(pushX, pushY) {
						p.envir.RemoveObject(mon.CurrX, mon.CurrY, OS_MOVINGOBJECT, mon)
						mon.CurrX, mon.CurrY = pushX, pushY
						p.envir.AddObject(pushX, pushY, OS_MOVINGOBJECT, mon)
						mon.SendRefMsg(RM_WALK, mon.Dir, pushX, pushY, "")
					}
				}
			}
		}
	case 22:
		fireDuration := p.Engine.Config.GetFireWallDuration()
		// 沿用原先 8 秒、每 100 毫秒一次的伤害基准，延长持续时间不稀释每跳伤害。
		const baseTicks = 8000 / 100
		perTick := max(power/baseTicks, 1)
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				x, y := tx+dx, ty+dy
				p.envir.RemoveFireEvents(server, x, y, p.ID)
				p.envir.AddFireEvent(server, x, y, perTick, fireDuration, p.ID)
			}
		}
	}
	p.sendMagicFire(server, magID, tx, ty, 0, 0)
}

// castTaoistSpell 结算道术并发送对应的技能特效。
func (p *PlayObject) castTaoistSpell(server *netserver.TCPServer, magID, power, tx, ty, poisonKind int, selectedID int32) {

	switch magID {
	case 29: // Delphi Magic.pas:172-193，治疗指向格及其周围一格。
		for _, obj := range p.envir.GetRangeObjects(tx, ty, 1) {
			if other, ok := obj.(*PlayObject); ok && !other.Ghost && !other.Death {
				other.WAbil.HP = uint16(min(int(other.WAbil.HP)+power, int(other.WAbil.MaxHP)))
				other.sendHealthSpell(server)
				p.sendHealGuage(server, other)
			}
		}
	case 6:
		target := p.spellVictim(tx, ty, selectedID)
		if target != nil {
			switch victim := p.envir.getObjectByID(target.ID).(type) {
			case *PlayObject:
				victim.MakePoison(poisonKind, 100, 4)
			case *MonsterObject:
				if victim.StatusTimeArr[poisonKind] <= 100 {
					victim.StatusTimeArr[poisonKind] = 100
					if poisonKind == POISON_DECHEALTH {
						victim.GreenPoisonDamage = 4
					}
				}
			}
			target.broadcastCharacterStatus()
		}
	case 13:
		p.launchProjectile(server, magID, power, tx, ty, selectedID)
		return
	case 16: // 困魔咒定住目标区域内符合等级条件的野怪，并在周围显示圣幕。
		duration := int64(40+int(p.WAbil.SC&0xFFFF)*3) * 1000
		until := time.Now().UnixMilli() + duration
		trapped := false
		for _, obj := range p.envir.GetRangeObjects(tx, ty, 1) {
			if mon, ok := obj.(*MonsterObject); ok && !mon.Death && !mon.Ghost && !mon.Hidden &&
				mon.PlayerMasterID == 0 && mon.MasterID == 0 &&
				int(p.WAbil.Level)-1+rand.Intn(4) > int(mon.WAbil.Level) {
				mon.holySeizeUntil = max(mon.holySeizeUntil, until)
				trapped = true
			}
		}
		if trapped {
			for _, off := range [...][2]int{{-1, -2}, {1, -2}, {-2, -1}, {2, -1}, {-2, 1}, {2, 1}, {-1, 2}, {1, 2}} {
				p.envir.AddHolyCurtainEvent(server, tx+off[0], ty+off[1], 0, duration, p.ID)
			}
		} else {
			p.sysMsg(server, "附近没有可困住的怪物。")
		}
	case 14, 15: // 幽灵盾和神圣战甲术分别提升目标区域内的魔法、物理防御。
		status := STATE_DEFENCEUP
		if magID == 14 {
			status = STATE_MAGDEFENCEUP
		}
		scLo := int(p.WAbil.SC & 0xFFFF)
		duration := int16((60 + scLo*10) * 10) // 秒 → ticks（100ms）
		objs := p.envir.GetRangeObjects(tx, ty, 3)
		for _, obj := range objs {
			if other, ok := obj.(*PlayObject); ok && !other.Ghost && !other.Death {
				other.MakePoison(status, duration, 0)
				other.RecalcAbilitys()
				other.SendAbility(server)
			}
		}
	case 18:
		p.MakePoison(STATE_TRANSPARENT, 300, 0)
	case 19:
		objs := p.envir.GetRangeObjects(tx, ty, 3)
		for _, obj := range objs {
			if other, ok := obj.(*PlayObject); ok && !other.Ghost && !other.Death {
				other.MakePoison(STATE_TRANSPARENT, 300, 0)
			}
		}
	case 48: // 气功波（DB magId 48；Delphi SKILL_ENERGYREPULSOR=37，Magic.pas）：
		// 以自身为中心推开周围怪物。
		for dy2 := -1; dy2 <= 1; dy2++ {
			for dx2 := -1; dx2 <= 1; dx2++ {
				if dx2 == 0 && dy2 == 0 {
					continue
				}
				obj := p.envir.GetMovingObject(p.CurrX+dx2, p.CurrY+dy2)
				if obj == nil {
					continue
				}
				if mon, ok := obj.(*MonsterObject); ok && !mon.Death {
					pushX := mon.CurrX + dx2*3
					pushY := mon.CurrY + dy2*3
					if p.envir.CanWalk(pushX, pushY) {
						p.envir.RemoveObject(mon.CurrX, mon.CurrY, OS_MOVINGOBJECT, mon)
						mon.CurrX, mon.CurrY = pushX, pushY
						p.envir.AddObject(pushX, pushY, OS_MOVINGOBJECT, mon)
						damage := power / 3
						p.applyDamage(server, mon.BaseObject, damage, protocol.StruckMagic)
					}
				}
			}
		}
	case 28: // 心灵启示：延迟 1.5s 开启目标头顶血条（Delphi Magic.pas:522-531）
		target := p.spellVictim(tx, ty, selectedID)
		if target != nil && !target.ShowHP {
			lv := 0
			if m := p.findMagic(28); m != nil {
				lv = m.Level
			}
			if rand.Intn(6) <= lv+3 {
				now := time.Now().UnixMilli()
				target.ShowHPTick = now
				target.ShowHPInterval = int64(p.magicDuration13(28)) * 1000
				target.showHPPendingTick = now + 1500
			}
		}
	case 50: // 无极真气（DB magId 50；Delphi SKILL_UENHANCER=36，Magic.pas:681-700）：
		// 自身攻击提升，加值 = 等级+1+Random(等级)，持续 = 60 + SC下限×10 秒。
		// Delphi 效果为 DC 高字 +2+value（ObjBase.pas:3424-3425），
		// Go 复用 BuffDC 机制（上下字同时加，闭环近似）。
		lv := 0
		if m := p.findMagic(50); m != nil {
			lv = m.Level
		}
		value := lv + 1
		if lv > 0 {
			value += rand.Intn(lv)
		}
		scLo := int(p.WAbil.SC & 0xFFFF)
		durSec := 60 + scLo*10
		p.BuffDC = 2 + value
		p.BuffExpireTick = time.Now().UnixMilli() + int64(durSec)*1000
		p.RecalcAbilitys()
		p.SendAbility(server)
	}
	p.sendMagicFire(server, magID, tx, ty, 0, 0)
}

// summonPet 创建已通过数量和落点校验的宠物，并登记到主人名下。
func (p *PlayObject) summonPet(magID, x, y int) {
	cfg := p.Engine.Config
	level := int(p.WAbil.Level)
	petName := "骷髅"
	race, raceImg, appr := byte(86), byte(14), uint16(20)
	hit, speed := 11, 13
	switch magID {
	case 30:
		petName, race, raceImg, appr = "神兽", 113, 54, 170
		hit, speed = 10, 10
	case 41:
		petName, race, raceImg, appr = "天使", 19, 11, 160
	case 55:
		petName, race, raceImg, appr = "月灵", 137, 56, 172
	case 46, 74:
		petName, race, raceImg, appr = p.Name+"(影)", 19, 11, 160
	}
	petHP := cfg.GetSummonPetHPBase() + level*cfg.GetSummonPetHPPerLv()
	petDC := cfg.GetSummonPetDCBase() + level/cfg.GetSummonPetDCPerLv()
	if magID == 46 || magID == 74 {
		petHP = max(1, int(p.WAbil.MaxHP)/2)
		dc := p.WAbil.DC
		petDC = int((dc>>16)/2<<16 | (dc&0xffff)/2)
	} else if magID == 41 {
		petHP = cfg.GetAngelHPBase() + level*cfg.GetAngelHPPerLv()
		petDC = cfg.GetAngelDCBase() + level*cfg.GetAngelDCPerLv()
	} else if db := p.Engine.MonsterDB; db != nil {
		if def := db.GetByName(petName); def != nil {
			race, raceImg, appr = byte(def.Race), byte(def.RaceImg), uint16(def.Appr)
			hit, speed = max(1, def.Hit), max(1, def.Speed)
		}
	}
	pet := NewMonsterObject(petName, p.Engine.nextMonsterID, race, raceImg, appr, petHP, 400, 1000, 0)
	p.Engine.nextMonsterID++
	pet.MapName = p.MapName
	pet.CurrX, pet.CurrY = x, y
	pet.envir = p.envir
	pet.WAbil.Level = p.WAbil.Level
	pet.WAbil.DC = uint32(petDC)
	switch magID {
	case 17:
		pet.WAbil.DC = makeLong(300, 300)
	case 30:
		pet.WAbil.DC = 0
		pet.WAbil.MC = makeLong(300, 300)
		pet.meleeDamageType = protocol.StruckMagic
	}
	pet.HitPoint, pet.SpeedPoint = hit, speed
	if magID == 41 {
		pet.WAbil.MAC = uint32(3 + level/3)
	}
	pet.WAbil.MaxHP = uint16(petHP)
	pet.WAbil.HP = uint16(petHP)
	pet.initAITimers(time.Now().UnixMilli(), cfg)
	pet.PlayerMasterID = p.ID
	p.SlaveIDs = append(p.SlaveIDs, pet.ID)
	p.envir.AddObject(x, y, OS_MOVINGOBJECT, pet)
	p.Engine.addMonster(pet)
	pet.SendRefMsg(RM_TURN, pet.Dir, x, y, petName)
}

// doSpellDamageAt 查找格内目标，并为直线或弹道法术判定魔法躲避。
func (p *PlayObject) doSpellDamageAt(server *netserver.TCPServer, damage, tx, ty int) {
	if target := p.spellVictim(tx, ty, 0); target != nil && rand.Intn(10) >= target.AntiMagic {
		p.doSpellDamage(server, damage, target)
	}
}

// doSpellDamage 对命中的目标按魔御区间掷骰，扣除固定数值后结算伤害。
func (p *PlayObject) doSpellDamage(server *netserver.TCPServer, damage int, target *BaseObject) {
	damage -= getRPow(int(target.WAbil.MAC))
	if damage > 0 {
		p.applyDamage(server, target, damage, protocol.StruckMagic)
	}
}

// doSpellDamageAreaAt 对范围内各格的目标分别结算魔御与伤害。
func (p *PlayObject) doSpellDamageAreaAt(server *netserver.TCPServer, pm PendingMagic, radius int) {
	for dy := -radius; dy <= radius; dy++ {
		for dx := -radius; dx <= radius; dx++ {
			target := p.findAttackTarget(pm.TargetX+dx, pm.TargetY+dy)
			if target != nil {
				damage := pm.Power
				if pm.MagID == 24 {
					// 地狱雷光只对亡灵造成全额伤害。
					if mon := p.envir.getMonsterByBase(target); mon == nil || mon.LifeAttrib != LA_UNDEAD {
						damage /= 10
					}
				}
				p.doSpellDamage(server, damage, target)
			}
		}
	}
}

// healTarget 向目标添加持续治疗，并在施法者视角显示目标血条。
func (p *PlayObject) healTarget(server *netserver.TCPServer, target *PlayObject, amount int) {
	if target.WAbil.HP < target.WAbil.MaxHP {
		target.IncHealing = min(target.IncHealing+amount, p.Engine.Config.GetHealingPoolCap())
	}
	p.sendHealGuage(server, target)
}

// sendHealGuage — Delphi RM_10414→SM_INSTANCEHEALGUAGE（ObjBase.pas:6315-6323）：
// 治疗系魔法命中后向施法者展示被治疗目标的当前血量条。
func (p *PlayObject) sendHealGuage(server *netserver.TCPServer, target *PlayObject) {
	resp := protocol.MakeDefaultMsg(protocol.SMInstanceHealGuage, target.ID, target.WAbil.HP, target.WAbil.MaxHP, 0)
	server.Send(p.Session.ID, resp, "")
}

func (p *PlayObject) findMagic(magID int) *PlayerMagic {
	for _, pm := range p.LearnedMagics {
		if pm.MagID == magID {
			return pm
		}
	}
	return nil
}

// findEquipmentMagic 查找当前由装备提供的临时技能。
func (p *PlayObject) findEquipmentMagic(magID int) *PlayerMagic {
	for _, pm := range p.equipmentMagics {
		if pm.MagID == magID {
			return pm
		}
	}
	return nil
}

// recalcEquipmentMagics 汇总有效装备提供的跨职业技能，并保留仍可用技能的快捷键。
func (p *PlayObject) recalcEquipmentMagics() {
	var active []*PlayerMagic
	if p.MagicDB != nil {
		for _, item := range p.UseItems {
			if item == nil || item.Dura == 0 {
				continue
			}
			id, job, _ := protocol.LootBonusSkill(item.LootBonus)
			if id == 0 || job == p.Job {
				continue
			}
			def := p.MagicDB.GetByID(id)
			if def == nil || def.Job != int(job) || slices.ContainsFunc(active, func(pm *PlayerMagic) bool { return pm.MagID == id }) {
				continue
			}
			pm := p.findEquipmentMagic(id)
			if pm == nil {
				pm = &PlayerMagic{MagID: id, Level: 1}
			}
			active = append(active, pm)
		}
	}
	if !slices.Equal(active, p.equipmentMagics) {
		p.equipmentMagics = active
		p.equipmentSkillsChanged = true
	}
}

// availableMagics 合并已学和装备技能，同编号优先显示当前可施放的装备技能。
func (p *PlayObject) availableMagics() []*PlayerMagic {
	if len(p.equipmentMagics) == 0 {
		return p.LearnedMagics
	}
	magics := make([]*PlayerMagic, 0, len(p.LearnedMagics)+len(p.equipmentMagics))
	for _, pm := range p.LearnedMagics {
		if p.findEquipmentMagic(pm.MagID) == nil {
			magics = append(magics, pm)
		}
	}
	return append(magics, p.equipmentMagics...)
}

// getRPow 对应 Delphi GetRPow（Magic.pas:247-252）：打包 word 高字>低字时
// 在 [低字, 高字] 内随机，否则取低字。入参如 SC（低字下限/高字上限）。
func getRPow(w int) int {
	lo, hi := w&0xFFFF, w>>16
	if hi > lo {
		return rand.Intn(hi-lo+1) + lo
	}
	return lo
}

// magicDuration13 对应 Delphi GetPower13（Magic.pas:238-246），返回秒数。
// 心灵启示（技能 28）用它计算血条显示时长：
// GetPower13(GetRPow(SC)*2 + 30) * 1000 ms（Magic.pas:526）。
func (p *PlayObject) magicDuration13(magID int) int {
	trainLv, defPow, defMax := 3, 0, 0
	if p.MagicDB != nil {
		if def := p.MagicDB.GetByID(magID); def != nil {
			trainLv, defPow, defMax = def.MaxTrainLv, def.DefPower, def.DefMaxPower
		}
	}
	if trainLv <= 0 {
		trainLv = 3
	}
	lv := 0
	if m := p.findMagic(magID); m != nil {
		lv = m.Level
	}
	n := getRPow(int(p.WAbil.SC))*2 + 30
	d10 := float64(n) / 3.0
	extra := 0
	// Delphi Random(0)=0；Go rand.Intn(0) 会 panic，需 guard。
	if defMax > defPow {
		extra = rand.Intn(defMax - defPow)
	}
	d18 := float64(n) - d10
	return int(math.Round(d18/float64(trainLv+1)*float64(lv+1) + d10 + float64(defPow+extra)))
}

// learnStarterMagic 补发初始技能，保留存档里已经占用的快捷键。
func (p *PlayObject) learnStarterMagic(magID int, key byte) {
	for _, learned := range p.LearnedMagics {
		if learned.Key == key {
			key = 0
			break
		}
	}
	p.learnMagic(magID, 0, key)
}

func (p *PlayObject) learnMagic(magID, level int, key byte) {
	if p.findMagic(magID) != nil {
		return
	}
	p.LearnedMagics = append(p.LearnedMagics, &PlayerMagic{
		MagID: magID,
		Level: level,
		Key:   key,
	})
}

func (p *PlayObject) removeMagic(magID int) {
	for i, pm := range p.LearnedMagics {
		if pm.MagID == magID {
			p.LearnedMagics = append(p.LearnedMagics[:i], p.LearnedMagics[i+1:]...)
			return
		}
	}
}

func (p *PlayObject) sendMagicFail(server *netserver.TCPServer) {
	resp := protocol.MakeDefaultMsg(protocol.SMMagicFireFail, 0, 0, 0, 0)
	server.Send(p.Session.ID, resp, "")
}

// 客户端特效类型枚举，与 cmd/client/magiceffect.go 的 MagicEffectType 一一对应
// （打包进 SMMagicFire.Series 低字节）。
const (
	effExplosion    = 0  // 爆炸
	effFly          = 1  // 飞行弹道
	effGround       = 2  // 地面
	effFlyAxe       = 3  // 飞行斧
	effNone         = 4  // 无特效（Delphi mtFireWind/mtKyulKai）
	effFireGun      = 5  // 火枪（地狱火）
	effLightning    = 6  // 疾光电影
	effIce          = 7  // 雷电术（Delphi mtThunder，Magic2 基址10）
	effBujaukExplo  = 8  // 符咒爆炸（灵魂火符/集体隐身）
	effBujaukGround = 9  // 符咒地面（幽灵盾/神圣战甲术）
	effFlyArrow     = 11 // 飞行箭
	effReady        = 12 // 蓄力（Delphi mtReady）
	effThunder2     = 13 // 雷电2（Delphi mt14，Magic2 基址140）
	effFlyBug       = 14 // 飞行虫（Delphi mt15）
)

type magicEffDef struct {
	effType int // Go MagicEffectType 值
	effNum  int // 0 = 取 magic_db 的 effect 字段；>0 = 固定动画号
}

// magicEffType 完整映射 magID → 客户端特效类型，打包到 SMMagicFire.Series
// 低字节；effNum（高字节）默认取 magic_db 的 "effect" 字段。
//
// 依据：magic_db 的 effectType 字段 = Delphi TMagic.btEffectType
// （Grobal2.pas:637），即客户端 NewMagic 分发的 TMagicType
// （magiceff.pas:140-146）；Delphi 服务端原样转发（Magic.pas:496
// MakeWord(btEffectType, btEffect)），客户端在 Actor.pas:1684-1686 解码。
// Go 枚举数值与 Delphi 不同，此表按 magID 完成转换：
//
//	mtReady(0)→12  mtFly(1)→1  mtExplosion(2)→0  mtFlyAxe(3)→3
//	mtFireWind(4)→4(EffNone)  mtFireGun(5)→5  mtLightingThunder(6)→6
//	mtThunder(7)→7  mtExploBujauk(8)→8  mtBujaukGroundEffect(9)→9
//	mtKyulKai(10)→4(EffNone)  mtFlyArrow(11)→11  mt14(14)→13  mt15(15)→14
//
// EffNone：Delphi 不创建客户端特效——mtFireWind 直接 meff := nil
// （PlayScn.pas:1573-1574），mtKyulKai 的 TKyulKai 被注释禁用
// （PlayScn.pas:1607-1609）。火墙(22)的火由地图事件 SM_SHOWEVENT 渲染，
// 魔法盾(31)的盾绘制在角色身上，均不走特效通道。
// 未在表中的 magID 兜底为爆炸（effExplosion），保持旧行为。
var magicEffType = map[int]magicEffDef{
	// --- 战士（job=0）：被动/近战技，Go 目前不发 SMMagicFire，条目备查 ---
	3:  {effNone, 0},      // 基本剑术 mtReady effect=0，无动画帧（Magic.DB）
	7:  {effReady, 0},     // 攻杀剑术 mtReady effect=5（Magic.DB）
	12: {effReady, 0},     // 刺杀剑术 mtReady effect=13（Magic.DB）
	25: {effReady, 0},     // 半月弯刀 mtReady effect=23（Magic.DB）
	26: {effReady, 0},     // 烈火剑法 mtReady effect=24（Magic.DB）
	27: {effReady, 0},     // 野蛮冲撞 mtReady effect=25（Magic.DB）
	40: {effReady, 0},     // 双龙斩 mtReady effect=44（Magic.DB）
	42: {effNone, 0},      // 龙影剑法 mtReady effect=0，无动画帧（Magic.DB）
	43: {effReady, 0},     // 雷霆剑法 mtReady effect=38（Magic.DB）
	56: {effNone, 0},      // 逐日剑法 mtReady effect=0，无动画帧（Magic.DB）
	71: {effExplosion, 0}, // 擒龙手 mtExplosion effect=52（Magic.DB）

	// --- 法师（job=1） ---
	1:    {effFly, 0},        // 火球术 mtFly effect=1（Magic.pas:279-280, PlayScn.pas:1449-1450）
	5:    {effFly, 0},        // 大火球 mtFly effect=3（Magic.pas:279-280）
	8:    {effNone, 0},       // 抗拒火环 mtFireWind effect=6（Magic.pas:384）
	9:    {effFireGun, 0},    // 地狱火 mtFireGun effect=7（Magic.pas:387, PlayScn.pas:1575-1576）
	10:   {effLightning, 0},  // 疾光电影 mtLightingThunder effect=8（Magic.pas:397, PlayScn.pas:1583-1584）
	11:   {effIce, 0},        // 雷电术 mtThunder effect=9（Magic.pas:407, PlayScn.pas:1577-1582）
	20:   {effExplosion, 0},  // 诱惑之光 mtExplosion effect=18（Magic.pas:489, PlayScn.pas:1461-1466）
	21:   {effNone, 0},       // 瞬息移动 mtFireWind effect=19（Magic.pas:495）
	22:   {effNone, 0},       // 火墙 mtFireWind effect=20，火焰走地图事件（Magic.pas:501）
	23:   {effExplosion, 0},  // 爆裂火焰 mtExplosion effect=21（Magic.pas:510, PlayScn.pas:1467-1474）
	24:   {effNone, 0},       // 地狱雷光 mtFireWind effect=22（Magic.pas:518）
	31:   {effNone, 0},       // 魔法盾 mtFireWind effect=29，盾绘于角色（Magic.pas:568）
	32:   {effExplosion, 0},  // 圣言术 mtExplosion effect=30（Magic.pas:572, PlayScn.pas:1491-1498）
	33:   {effExplosion, 0},  // 冰咆哮 mtExplosion effect=31（Magic.pas:578, PlayScn.pas:1499-1506）
	44:   {effFly, 0},        // 寒冰掌 mtFly effect=39，飞行4帧+Magic2（PlayScn.pas:1452-1456）
	45:   {effThunder2, 0},   // 灭天火 mt14 effect=34；Go 最接近类型=雷电2（PlayScn.pas:1634-1638）
	47:   {effExplosion, 47}, // 火龙气焰 SKILL_47（Magic.pas:665-672）；不在 magic_db，固定 effNum=47 → 基址1010（PlayScn.pas:1537-1546）
	1012: {effExplosion, 47}, // 当前技能配置的火龙气焰复用原版特效。
	58:   {effExplosion, 0},  // 流星火雨 mtExplosion effect=51（Magic.DB）
	74:   {effFly, 0},        // 分身术 mtFly effect=74（Magic.DB）

	// --- 道士（job=2） ---
	2:  {effExplosion, 0},    // 治愈术 mtExplosion effect=2（Magic.pas:301）
	4:  {effNone, 0},         // 精神力战法 mtReady effect=0，无动画帧（Magic.DB）
	6:  {effExplosion, 0},    // 施毒术 mtExplosion effect=4（Magic.pas:318）
	13: {effBujaukExplo, 0},  // 灵魂火符 mtExploBujauk effect=10（Magic.pas:436, PlayScn.pas:1585-1590）
	14: {effBujaukGround, 0}, // 幽灵盾 mtBujaukGround effect=11，16帧（Magic.pas:451, PlayScn.pas:1598-1606）
	15: {effBujaukGround, 0}, // 神圣战甲术 mtBujaukGround effect=12，16帧（Magic.pas:456, PlayScn.pas:1598-1606）
	16: {effNone, 0},         // 困魔咒 mtKyulKai effect=14；Delphi 已禁用 TKyulKai（Magic.pas:461, PlayScn.pas:1607-1609）
	17: {effNone, 0},         // 召唤骷髅 mtFireWind effect=15（Magic.pas:465）
	18: {effNone, 0},         // 隐身术 mtFireWind effect=16（Magic.pas:476）
	19: {effBujaukExplo, 0},  // 集体隐身术 mtExploBujauk effect=17（Magic.pas:480, PlayScn.pas:1591-1595）
	28: {effExplosion, 0},    // 心灵启示 mtExplosion effect=26（Magic.pas:522, PlayScn.pas:1475-1482）
	29: {effExplosion, 0},    // 群体治愈术 mtExplosion effect=27（Magic.pas:532, PlayScn.pas:1483-1490）
	30: {effNone, 0},         // 召唤神兽 mtFireWind effect=28（Magic.pas:537）
	41: {effNone, 0},         // 狮子吼 mtFireWind effect=43（Magic.DB）
	48: {effNone, 0},         // 气功波 mtFireWind effect=36（Magic.DB）
	49: {effExplosion, 0},    // 净化术 mtExplosion effect=40（Magic.DB, PlayScn.pas:1517-1526）
	50: {effNone, 0},         // 无极真气 mtFireWind effect=35（Magic.DB）
	55: {effNone, 0},         // 召唤月灵 mtFireWind effect=41（Magic.DB）
}

func (p *PlayObject) magicEffectParams(magID int) (effType, effNum int) {
	def := magicEffType[magID] // 零值 = effExplosion(0) 兜底爆炸
	effType = def.effType
	effNum = def.effNum
	if effNum == 0 && p.MagicDB != nil {
		if md := p.MagicDB.GetByID(magID); md != nil {
			effNum = md.Effect
		}
	}
	return effType, effNum
}

// sendMagicFire 将同一份技能特效发送给施法者，并排在旁观者的施法动作之后。
func (p *PlayObject) sendMagicFire(server *netserver.TCPServer, magID, tx, ty int, targetID int32, flight int64) {
	effType, effNum := p.magicEffectParams(magID)
	origin := make([]byte, 6)
	binary.LittleEndian.PutUint16(origin[0:2], uint16(p.CurrX))
	binary.LittleEndian.PutUint16(origin[2:4], uint16(p.CurrY))
	binary.LittleEndian.PutUint16(origin[4:6], uint16(effType&0xFF)|uint16(effNum&0xFF)<<8)
	if flight > 0 {
		// 弹道消息在起点后依次携带目标编号和飞行毫秒数。
		origin = binary.LittleEndian.AppendUint32(origin, uint32(targetID))
		origin = binary.LittleEndian.AppendUint32(origin, uint32(flight))
	}
	body := string(origin)
	p.sendMagicFireToClient(server, SendMessage{Param1: magID, Param2: tx, Param3: ty, Msg: body})
	p.SendRefMsg(RM_MAGICFIRE, magID, tx, ty, body)
}

// sendMagicFireToClient 将特效消息转发给当前客户端。
func (p *PlayObject) sendMagicFireToClient(server *netserver.TCPServer, msg SendMessage) {
	raw := []byte(msg.Msg)
	series := binary.LittleEndian.Uint16(raw[4:6])
	resp := protocol.MakeDefaultMsg(protocol.SMMagicFire, int32(msg.Param1), uint16(msg.Param2), uint16(msg.Param3), series)
	body := append(raw[:4:4], raw[6:]...)
	server.Send(p.Session.ID, resp, protocol.EncodeBuffer(body))
}

// magicTrainThreshold 统一升级判定与客户端显示的熟练度上限。
func (p *PlayObject) magicTrainThreshold(level int) int {
	cfg := &ServerConfig{}
	if p.Engine != nil && p.Engine.Config != nil {
		cfg = p.Engine.Config
	}
	switch level {
	case 0:
		return cfg.GetTrainThreshold0()
	case 1:
		return cfg.GetTrainThreshold1()
	case 2:
		return cfg.GetTrainThreshold2()
	}
	return 0
}

// encodeMyMagicBody 序列化魔法列表。每个魔法：MagID u16,
// Level u8, Key u8, IconIdx u16 (def.Effect*2 — 对应 Delphi
// MagIcon[btEffect*2]), CurTrain u16, MaxTrain u16, NameLen u8 + Name。
// 客户端对应：GameState.ParseMagics。
func (p *PlayObject) encodeMyMagicBody(magics []*PlayerMagic) string {
	buf := make([]byte, 0, 2+len(magics)*20)
	var count [2]byte
	binary.LittleEndian.PutUint16(count[:], uint16(len(magics)))
	buf = append(buf, count[:]...)
	for _, pm := range magics {
		iconIdx := uint16(0)
		name := ""
		if p.MagicDB != nil {
			if def := p.MagicDB.GetByID(pm.MagID); def != nil {
				iconIdx = uint16(def.Effect * 2)
				name = def.MagName
			}
		}
		lv := min(pm.Level, 3)
		// MagID u16, Level u8, Key u8, IconIdx u16, CurTrain u16, MaxTrain u16。
		entry := make([]byte, 10)
		binary.LittleEndian.PutUint16(entry[0:2], uint16(pm.MagID))
		entry[2] = byte(lv)
		entry[3] = pm.Key
		binary.LittleEndian.PutUint16(entry[4:6], iconIdx)
		binary.LittleEndian.PutUint16(entry[6:8], uint16(pm.TrainPoint))
		if p.findEquipmentMagic(pm.MagID) != pm {
			binary.LittleEndian.PutUint16(entry[8:10], uint16(p.magicTrainThreshold(lv)))
		}
		buf = append(buf, entry...)
		nameBytes := []byte(name)
		if len(nameBytes) > 255 {
			nameBytes = nameBytes[:255]
		}
		buf = append(buf, byte(len(nameBytes)))
		buf = append(buf, nameBytes...)
	}
	return protocol.EncodeBuffer(buf)
}

// SendMyMagicFull 同步当前已学和装备提供的技能。
func (p *PlayObject) SendMyMagicFull(server *netserver.TCPServer) {
	magics := p.availableMagics()
	resp := protocol.MakeDefaultMsg(protocol.SMSendMyMagic, int32(len(magics)), 0, 0, 0)
	server.Send(p.Session.ID, resp, p.encodeMyMagicBody(magics))
	p.equipmentSkillsChanged = false
}

// HandleMagicKeyChange 重新绑定魔法快捷键。Recog=魔法 id（→Param1），
// Param=按键字节 '1'..'8' 或 0 表示解绑（→Param2）— 参考 ClMain.pas:3086-3092。
func (p *PlayObject) HandleMagicKeyChange(msg SendMessage, server *netserver.TCPServer) {
	magID := msg.Param1
	key := byte(msg.Param2)
	pm := p.findEquipmentMagic(magID)
	if pm == nil {
		pm = p.findMagic(magID)
	}
	if pm == nil {
		return
	}
	if key != 0 {
		// 解绑当前占用该按键的其他魔法（客户端发送前也会做同样的
		// 处理，参考 ClMain.pas:3522-3528；服务端同样强制执行）。
		for _, other := range slices.Concat(p.LearnedMagics, p.equipmentMagics) {
			if other != pm && other.Key == key {
				other.Key = 0
			}
		}
	}
	pm.Key = key
	p.SendMyMagicFull(server)
}

func (p *PlayObject) sendSpellToClient(server *netserver.TCPServer, msg SendMessage) {
	if p.envir == nil {
		return
	}
	obj := p.envir.getObjectByID(msg.SourceID)
	src := objectBase(obj)
	if src == nil {
		return
	}
	resp := protocol.MakeDefaultMsg(protocol.SMSpell, src.ID, uint16(src.CurrX), uint16(src.CurrY), uint16(src.Dir))
	desc := p.encodeCharDesc(objectFeature(obj), objectFeatureEx(obj))
	magID := msg.Param1
	magIDBytes := make([]byte, 4)
	binary.LittleEndian.PutUint32(magIDBytes, uint32(magID))
	// 追加魔法 Effect 号（对应 Delphi TUseMagicInfo.EffectNumber），供客户端施法身特效路由。
	eff := byte(0)
	if p.MagicDB != nil {
		if def := p.MagicDB.GetByID(magID); def != nil {
			eff = byte(def.Effect)
		}
	}
	raw := append(append(desc, magIDBytes...), eff)
	// 只向施法者确认实际选中的目标。0 表示未选中；原 13 字节前缀和旁观者消息不变。
	if src.ID == p.ID {
		raw = binary.LittleEndian.AppendUint32(raw, uint32(msg.TargetID))
	}
	body := protocol.EncodeBuffer(raw)
	server.Send(p.Session.ID, resp, body)
}

// trainSkill 结算并同步熟练度。升级时重发列表，让客户端同时更新下一等级的上限。
func (p *PlayObject) trainSkill(pm *PlayerMagic, server *netserver.TCPServer) {
	if pm.Level >= 3 {
		return
	}
	pm.TrainPoint++
	if pm.TrainPoint >= p.magicTrainThreshold(pm.Level) {
		pm.TrainPoint = 0
		pm.Level++
		if pm.MagID == 3 || pm.MagID == 7 {
			p.RecalcAbilitys()
			p.SendAbility(server)
		}
		p.SendMyMagicFull(server)
		log.Logf(log.LevelInfo, "Magic", "%s skill %d leveled up to %d", p.Name, pm.MagID, pm.Level)
		return
	}
	msg := protocol.MakeDefaultMsg(protocol.SMMagicLvExp, int32(pm.MagID), uint16(pm.Level), uint16(pm.TrainPoint), uint16(pm.TrainPoint>>16))
	server.Send(p.Session.ID, msg, "")
}

// findSpellReagent 按左手镯、护符槽的顺序查找足够施法的耗材。
func (p *PlayObject) findSpellReagent(cost uint16, poison bool) (slot, poisonKind int) {
	if p.ItemDB == nil {
		return -1, 0
	}
	for _, slot := range [...]int{protocol.UArmRingL, protocol.UBujuk} {
		item := p.UseItems[slot]
		if item == nil || item.Dura < cost {
			continue
		}
		def := p.ItemDB.GetByIdx(int(item.WIndex))
		if def == nil || def.StdMode != 25 {
			continue
		}
		if !poison && def.Shape == 5 {
			return slot, 0
		}
		if poison && def.Shape == 1 {
			return slot, POISON_DECHEALTH
		}
		if poison && def.Shape == 2 {
			return slot, POISON_DAMAGEARMOR
		}
	}
	return -1, 0
}

// consumeSpellReagent 扣除装备耗材的持久，耗尽时同步空槽和负重。
func (p *PlayObject) consumeSpellReagent(server *netserver.TCPServer, slot int, cost uint16) {
	item := p.UseItems[slot]
	item.Dura -= cost
	if item.Dura > 0 {
		p.sendDuraChange(server, item)
		return
	}
	p.UseItems[slot] = nil
	p.RecalcAbilitys()
	p.SendUseItemsFull(server)
	p.SendAbility(server)
	p.sendWeightChanged(server)
}

// toggleSwordSkill 切换已学剑法并同步聊天提示和攻击标记。
func (p *PlayObject) toggleSwordSkill(server *netserver.TCPServer, disabled *bool, name, flag string) {
	*disabled = !*disabled
	if *disabled {
		p.sysMsgGreen(server, "关闭"+name)
		server.SendRaw(p.Session.ID, "#+U"+flag+"!")
	} else {
		p.sysMsgGreen(server, "开启"+name)
		server.SendRaw(p.Session.ID, "#+"+flag+"!")
	}
}

// SendSpecialAttackFlags 根据已学魔法发送特殊攻击标记（ObjBase:8868-9200）。
// MagID 映射：7=攻杀(+PWR) 12=刺杀(+LNG) 25=半月(+WID) 40=双龙(+TWN)
func (p *PlayObject) SendSpecialAttackFlags(server *netserver.TCPServer) {
	has := map[int]bool{}
	for _, pm := range p.LearnedMagics {
		has[pm.MagID] = true
	}
	send := func(tag string) {
		server.SendRaw(p.Session.ID, "#+"+tag+"!")
	}
	if has[7] {
		send("PWR")
	}
	if has[12] && !p.longHitDisabled {
		send("LNG")
	} else {
		send("ULNG")
	}
	if has[25] && !p.wideHitDisabled {
		send("WID")
	} else {
		send("UWID")
	}
	if !p.FireHitActive {
		send("UFIR")
	}
	if has[40] && !p.twinHitDisabled {
		send("TWN")
	} else {
		send("UTWN")
	}
}

// magCanHitTarget 弹道遮挡检测（Delphi MagCanHitTarget, ObjBase.pas:24055-24089）。
// 沿施法者到目标的方向逐格检查，最多 13 格，有墙则不可命中。
func (p *PlayObject) magCanHitTarget(tx, ty int) bool {
	return p.magicPathClear(p.CurrX, p.CurrY, tx, ty)
}

// magicPathClear 从实际发射点检查遮挡，施法者之后的移动不改变弹道。
func (p *PlayObject) magicPathClear(x, y, tx, ty int) bool {
	if p.envir == nil {
		return true
	}
	dx := tx - x
	dy := ty - y
	// 沿起点到终点的连线取格，斜向弹道按长边等分。
	steps := max(absInt(dx), absInt(dy))
	for i := 1; i < min(steps, p.Engine.Config.GetMaxLOSCheck()); i++ {
		cx := x + int(math.Round(float64(dx*i)/float64(steps)))
		cy := y + int(math.Round(float64(dy*i)/float64(steps)))
		if !p.envir.CanWalkEx(cx, cy, true) {
			return false
		}
	}
	return true
}

// processPendingMagics 结算到期的延迟魔法伤害。
// Delphi: RM_DELAYMAGIC (ObjBase.pas:4565-4582)
func (p *PlayObject) processPendingMagics(server *netserver.TCPServer, now int64) {
	if len(p.PendingMagics) == 0 {
		return
	}
	remaining := p.PendingMagics[:0]
	for _, pm := range p.PendingMagics {
		if now < pm.FireTick {
			remaining = append(remaining, pm)
			continue
		}
		if p.envir == nil || p.envir != pm.Envir {
			continue
		}
		switch pm.MagID {
		case 9, 10:
			dx, dy := dirToOffset(pm.Dir)
			distance := 4
			if pm.MagID == 10 {
				distance = 8
			}
			for step := 1; step <= distance; step++ {
				x, y := pm.OriginX+dx*step, pm.OriginY+dy*step
				if !p.envir.CanWalkEx(x, y, true) {
					break
				}
				target := p.findAttackTarget(x, y)
				if target == nil || rand.Intn(10) < target.AntiMagic {
					continue
				}
				if pm.MagID == 10 {
					pm.Power = int(math.RoundToEven(float64(pm.Power) * 1.5))
				}
				p.doSpellDamage(server, pm.Power, target)
			}
			continue
		case 11, 45:
			target := p.spellVictim(pm.TargetX, pm.TargetY, pm.TargetID)
			if target != nil && rand.Intn(10) >= target.AntiMagic {
				if mon := p.envir.getMonsterByBase(target); mon != nil && mon.LifeAttrib == LA_UNDEAD {
					pm.Power = int(math.RoundToEven(float64(pm.Power) * 1.5))
				}
				p.doSpellDamage(server, pm.Power, target)
			}
			continue
		case 23, 24, 33:
			p.doSpellDamageAreaAt(server, pm, 2)
			continue
		case 47, 1012, 58:
			p.doSpellDamageAreaAt(server, pm, 1)
			continue
		}
		if pm.TargetID == 0 {
			p.doSpellDamageAt(server, pm.Power, pm.TargetX, pm.TargetY)
			continue
		}
		// 目标移动后按原对象结算，避免命中刚走进原地块的其他角色。
		target := objectBase(p.envir.getObjectByID(pm.TargetID))
		if target == nil || target.Death || target.Ghost || target.Hidden {
			continue
		}
		dist := max(absInt(target.CurrX-pm.OriginX), absInt(target.CurrY-pm.OriginY))
		if dist <= p.Engine.Config.GetMagicAttackRange() && p.magicPathClear(pm.OriginX, pm.OriginY, target.CurrX, target.CurrY) &&
			rand.Intn(10) >= target.AntiMagic {
			p.doSpellDamage(server, pm.Power, target)
		}
	}
	p.PendingMagics = remaining
}
