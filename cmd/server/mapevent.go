// 本文件管理地图事件及其持续效果。
package main

import (
	"time"

	"github.com/guozi9999/marfago/internal/netserver"
	"github.com/guozi9999/marfago/internal/protocol"
)

type MapEvent struct {
	ServerID       int32
	Type           int
	X, Y           int
	Damage         int
	Duration       int64
	EndTick        int64
	NextDamageTick int64
	OwnerID        int32
}

func (e *Environment) ProcessMapEvents(server *netserver.TCPServer, now int64) {
	if len(e.Events) == 0 {
		return
	}
	alive := e.Events[:0]
	for _, ev := range e.Events {
		if now > ev.EndTick {
			e.broadcastHideEvent(server, ev)
			continue
		}
		switch ev.Type {
		case protocol.ETFire:
			// 火墙每 100ms 结算一次，
			// 主循环 tickInterval=10ms 时不能每个 tick 都扣血。
			if ev.Damage > 0 && now >= ev.NextDamageTick {
				ev.NextDamageTick = now + 100
				e.processFireDamage(server, ev, now)
			}
		case protocol.ETMine:
			// 矿石再生：到期后重置 MineCount（由 mining.go 驱动）
		case protocol.ETPileStones:
			// 纯视觉事件，仅等待过期
		case protocol.ETHolyCurtain:
			e.processHolyCurtain(server, ev, now)
		case protocol.ETHealZone:
			e.processHealZone(server, ev)
		case protocol.ETDamageZone:
			e.processDamageZone(server, ev, now)
		case protocol.ETSculPiece:
			// 装饰事件，仅等待过期
		}
		alive = append(alive, ev)
	}
	e.Events = alive
}

// processFireDamage 结算火墙格上的伤害。
func (e *Environment) processFireDamage(server *netserver.TCPServer, ev *MapEvent, now int64) {
	obj := e.GetMovingObject(ev.X, ev.Y)
	switch o := obj.(type) {
	case *MonsterObject:
		if !o.Death && !o.IsSafeZoneGuard && !o.StoneMode {
			hp := int(o.WAbil.HP) - ev.Damage
			if hp <= 0 {
				o.Death = true
				o.DeathTick = now
				o.WAbil.HP = 0
				e.broadcastDeathMsg(o.BaseObject, o.ID, o.CurrX, o.CurrY, o.Dir, true)
				if owner := e.getPlayerByID(ev.OwnerID); owner != nil {
					owner.awardExp(server, o)
				}
			} else {
				o.WAbil.HP = uint16(hp)
			}
		}
	case *PlayObject:
		// Delphi TFireBurnEvent 通过施法者的 IsProperTarget 判定目标，
		// 火墙不会伤害施法者本人。
		if o.ID == ev.OwnerID {
			return
		}
		// 火墙对玩家造成伤害但不会致死：将 HP 钳制在 1 可以避免
		// 死亡/PK/掉落流程，地图事件无法干净地驱动这些流程。
		if !o.Ghost && !o.Death {
			hp := max(int(o.WAbil.HP)-ev.Damage, 1)
			o.WAbil.HP = uint16(hp)
			o.sendHealthSpell(server)
		}
	}
}

// processHolyCurtain 圣幕事件：对站在上面的亡灵/不死系怪物造成伤害。
func (e *Environment) processHolyCurtain(server *netserver.TCPServer, ev *MapEvent, now int64) {
	obj := e.GetMovingObject(ev.X, ev.Y)
	if mon, ok := obj.(*MonsterObject); ok && !mon.Death {
		if mon.LifeAttrib == LA_UNDEAD && !mon.StoneMode {
			hp := int(mon.WAbil.HP) - ev.Damage
			if hp <= 0 {
				mon.Death = true
				mon.DeathTick = now
				mon.WAbil.HP = 0
				e.broadcastDeathMsg(mon.BaseObject, mon.ID, mon.CurrX, mon.CurrY, mon.Dir, true)
				if owner := e.getPlayerByID(ev.OwnerID); owner != nil {
					owner.awardExp(server, mon)
				}
			} else {
				mon.WAbil.HP = uint16(hp)
			}
		}
	}
}

func (e *Environment) AddFireEvent(server *netserver.TCPServer, x, y, damage int, durationMs int64, ownerID int32) {
	now := time.Now().UnixMilli()
	e.eventIDSeq++
	ev := &MapEvent{
		ServerID:       e.eventIDSeq,
		Type:           protocol.ETFire,
		X:              x,
		Y:              y,
		Damage:         damage,
		Duration:       durationMs,
		EndTick:        now + durationMs,
		NextDamageTick: now,
		OwnerID:        ownerID,
	}
	e.Events = append(e.Events, ev)
	e.broadcastShowEvent(server, ev)
}

// RemoveFireEvents 移除指定格上该施法者已有的火墙并通知客户端隐藏。
// 重复施放火墙时先移除旧火墙再生成新火墙，使客户端重新播放火焰动画、
// 刷新持续时间，而不是叠加多份火墙。
func (e *Environment) RemoveFireEvents(server *netserver.TCPServer, x, y int, ownerID int32) {
	if len(e.Events) == 0 {
		return
	}
	alive := e.Events[:0]
	for _, ev := range e.Events {
		if ev.Type == protocol.ETFire && ev.X == x && ev.Y == y && ev.OwnerID == ownerID {
			e.broadcastHideEvent(server, ev)
			continue
		}
		alive = append(alive, ev)
	}
	e.Events = alive
}

// AddHolyCurtainEvent 创建圣幕事件（阻挡移动 + 伤害亡灵）。
func (e *Environment) AddHolyCurtainEvent(server *netserver.TCPServer, x, y, damage int, durationMs int64, ownerID int32) {
	e.eventIDSeq++
	ev := &MapEvent{
		ServerID: e.eventIDSeq,
		Type:     protocol.ETHolyCurtain,
		X:        x,
		Y:        y,
		Damage:   damage,
		Duration: durationMs,
		EndTick:  time.Now().UnixMilli() + durationMs,
		OwnerID:  ownerID,
	}
	e.Events = append(e.Events, ev)
	e.broadcastShowEvent(server, ev)
}

// AddZoneEvent 创建治疗区/伤害区事件（脚本 MAKEHEALZONE/MAKEDAMAGEZONE，
// Delphi ObjNpc.pas 区域命令）。amount>0 为每 tick 治疗量（治疗区）或
// 伤害量（伤害区）。
func (e *Environment) AddZoneEvent(server *netserver.TCPServer, zoneType, x, y, amount int, durationMs int64) {
	e.eventIDSeq++
	ev := &MapEvent{
		ServerID: e.eventIDSeq,
		Type:     zoneType,
		X:        x,
		Y:        y,
		Damage:   amount,
		Duration: durationMs,
		EndTick:  time.Now().UnixMilli() + durationMs,
	}
	e.Events = append(e.Events, ev)
	e.broadcastShowEvent(server, ev)
}

// processHealZone 治疗区：站立的玩家每 tick 恢复 Damage 点 HP。
func (e *Environment) processHealZone(server *netserver.TCPServer, ev *MapEvent) {
	if ev.Damage <= 0 {
		return
	}
	obj := e.GetMovingObject(ev.X, ev.Y)
	if p, ok := obj.(*PlayObject); ok && !p.Ghost && !p.Death {
		hp := min(int(p.WAbil.HP)+ev.Damage, int(p.WAbil.MaxHP))
		if hp != int(p.WAbil.HP) {
			p.WAbil.HP = uint16(hp)
			p.sendHealthSpell(server)
		}
	}
}

// processDamageZone 伤害区：站立的对象每 tick 受 Damage 点伤害（玩家钳制在 1 HP，
// 与火墙一致，地图事件不驱动死亡流程）。
func (e *Environment) processDamageZone(server *netserver.TCPServer, ev *MapEvent, now int64) {
	if ev.Damage <= 0 {
		return
	}
	obj := e.GetMovingObject(ev.X, ev.Y)
	switch o := obj.(type) {
	case *MonsterObject:
		if !o.Death && !o.IsSafeZoneGuard && !o.StoneMode {
			hp := int(o.WAbil.HP) - ev.Damage
			if hp <= 0 {
				o.Death = true
				o.DeathTick = now
				o.WAbil.HP = 0
				e.broadcastDeathMsg(o.BaseObject, o.ID, o.CurrX, o.CurrY, o.Dir, true)
			} else {
				o.WAbil.HP = uint16(hp)
			}
		}
	case *PlayObject:
		if !o.Ghost && !o.Death {
			hp := max(int(o.WAbil.HP)-ev.Damage, 1)
			o.WAbil.HP = uint16(hp)
			o.sendHealthSpell(server)
		}
	}
}

// AddPileStonesEvent 创建碎石堆视觉事件（无游戏逻辑）。
func (e *Environment) AddPileStonesEvent(server *netserver.TCPServer, x, y int, durationMs int64) {
	e.eventIDSeq++
	ev := &MapEvent{
		ServerID: e.eventIDSeq,
		Type:     protocol.ETPileStones,
		X:        x,
		Y:        y,
		Duration: durationMs,
		EndTick:  time.Now().UnixMilli() + durationMs,
	}
	e.Events = append(e.Events, ev)
	e.broadcastShowEvent(server, ev)
}

// AddMineEvent 创建矿石事件（采矿系统使用）。
func (e *Environment) AddMineEvent(server *netserver.TCPServer, x, y int, durationMs int64) {
	e.eventIDSeq++
	ev := &MapEvent{
		ServerID: e.eventIDSeq,
		Type:     protocol.ETMine,
		X:        x,
		Y:        y,
		Duration: durationMs,
		EndTick:  time.Now().UnixMilli() + durationMs,
	}
	e.Events = append(e.Events, ev)
	e.broadcastShowEvent(server, ev)
}

// HasHolyCurtainAt 检查指定位置是否有活跃的圣幕事件（用于碰撞检测）。
func (e *Environment) HasHolyCurtainAt(x, y int) bool {
	now := time.Now().UnixMilli()
	for _, ev := range e.Events {
		if ev.Type == protocol.ETHolyCurtain && ev.X == x && ev.Y == y && now <= ev.EndTick {
			return true
		}
	}
	return false
}

func (e *Environment) broadcastShowEvent(server *netserver.TCPServer, ev *MapEvent) {
	resp := protocol.MakeDefaultMsg(protocol.SMShowEvent, ev.ServerID, uint16(ev.Type), uint16(ev.X), uint16(ev.Y))
	e.sendToRangePlayers(server, ev.X, ev.Y, resp)
}

func (e *Environment) broadcastHideEvent(server *netserver.TCPServer, ev *MapEvent) {
	resp := protocol.MakeDefaultMsg(protocol.SMHideEvent, ev.ServerID, 0, 0, 0)
	e.sendToRangePlayers(server, ev.X, ev.Y, resp)
}

func (e *Environment) sendToRangePlayers(server *netserver.TCPServer, x, y int, resp protocol.DefaultMessage) {
	objs := e.GetRangeObjects(x, y, viewRange)
	for _, obj := range objs {
		p, ok := obj.(*PlayObject)
		if !ok || p.Ghost {
			continue
		}
		server.Send(p.Session.ID, resp, "")
	}
}
