// 假玩家的寻路、打怪、拾取、换装及 PK 决策。
package main

import (
	"math/rand"

	"github.com/pyq0109/mirgo/internal/netserver"
	"github.com/pyq0109/mirgo/internal/protocol"
)

// fakePlayerSight 是单次搜索半径，限制假玩家每轮寻路的工作量。
const fakePlayerSight = 10

// processFakePlayers 在世界 tick 内驱动在线假玩家。
func (e *UserEngine) processFakePlayers(server *netserver.TCPServer, now int64) {
	for _, bot := range e.fakePlayers {
		p := bot.character
		if bot.paused || p.Ghost || p.Death || now < bot.nextThink {
			continue
		}
		bot.nextThink = now + 500
		bot.think(server, now)
	}
}

// think 选择本轮动作，结算交给普通玩家的动作入口。
func (bot *fakePlayer) think(server *netserver.TCPServer, now int64) {
	p := bot.character
	if p.Deal != nil || !p.CanMoveCheck() {
		return
	}
	if int(p.WAbil.HP)*2 <= int(p.WAbil.MaxHP) && p.ItemDB != nil && !p.envir.Flag.NoDrug {
		for _, item := range p.ItemList {
			def := p.ItemDB.GetByIdx(int(item.WIndex))
			if def != nil && def.StdMode == 0 && def.AC > 0 && def.Shape != 2 && (def.Shape == 1 || p.IncHealth == 0) {
				p.HandleEatItem(SendMessage{Param1: int(item.MakeIndex)}, server)
				return
			}
		}
	}
	if bot.manageGear(server) {
		return
	}
	if int(p.WAbil.HP)*3 <= int(p.WAbil.MaxHP) {
		bot.resting = true
	} else if int(p.WAbil.HP)*4 >= int(p.WAbil.MaxHP)*3 {
		bot.resting = false
	}

	zone := bot.zone()
	origin := [2]int{p.CurrX, p.CurrY}
	if p.MapName != zone.Map || bot.lastZone != zone && !zone.contains(origin) {
		if !bot.resting {
			env := p.MapMgr.FindMap(zone.Map)
			if x, y, ok := findWalkableNear(env, zone.X, zone.Y, zone.Range); ok {
				p.EnterAnotherMap(server, env, x, y)
				p.SendRefMsg(RM_TURN, p.Dir, x, y, p.Name)
				bot.lastZone = zone
				bot.patrolEnd = 0
			}
		}
		return
	}
	bot.lastZone = zone

	paths, order := bot.reachable()
	var best fakePlayerAction
	consider := func(kind int, position [2]int, reach int, target *BaseObject, item *GroundItem) {
		if reach == 1 && p.findAttackTarget(position[0], position[1]) != target {
			return
		}
		for y := position[1] - reach; y <= position[1]+reach; y++ {
			for x := position[0] - reach; x <= position[0]+reach; x++ {
				path, found := paths[[2]int{x, y}]
				if !found || reach == 1 && x == position[0] && y == position[1] {
					continue
				}
				if best.kind == 0 || kind < best.kind || kind == best.kind && path.steps < best.path.steps {
					best = fakePlayerAction{kind: kind, path: path, target: target, item: item}
				}
			}
		}
	}
	for _, obj := range p.envir.GetRangeObjects(p.CurrX, p.CurrY, fakePlayerSight) {
		switch target := obj.(type) {
		case *PlayObject:
			if target == p || target.Ghost || target.Death || target.SuperManMode ||
				!p.canMeleeAttackTarget(target.BaseObject) || p.IsProtectTarget(target) {
				continue
			}
			position := [2]int{target.CurrX, target.CurrY}
			if target.ID == p.LastHiterID && now-p.LastHiterTick < p.Engine.Config.GetSelfDefenseDuration() {
				consider(fakeRetaliate, position, 1, target.BaseObject, nil)
			} else if !bot.resting && bot.activePK && zone.contains(position) &&
				abs(int(p.WAbil.Level)-int(target.WAbil.Level)) <= 5 {
				consider(fakeFight, position, 1, target.BaseObject, nil)
			}
		case *MonsterObject:
			position := [2]int{target.CurrX, target.CurrY}
			if target.Ghost || !zone.contains(position) || target.PlayerMasterID != 0 ||
				target.IsSafeZoneGuard || target.IsStructure || isTrainer(target) || target.AIBehavior == AISoccerBall {
				continue
			}
			if target.Death {
				if !bot.resting && target.Animal && !target.Skeleton && target.LastHiterID == p.ID && len(target.CorpseItems) > 0 &&
					len(p.ItemList) < p.Engine.Config.GetMaxBagSlots() {
					consider(fakeButch, position, 2, target.BaseObject, nil)
				}
			} else if target.TargetID == p.ID || !bot.resting && int(target.WAbil.Level) <= int(p.WAbil.Level)+4 {
				consider(fakeFightMonster, position, 1, target.BaseObject, nil)
			}
		case *GroundItem:
			position := [2]int{target.X, target.Y}
			if !bot.resting && zone.contains(position) && bot.wantsLoot(target, now) {
				consider(fakeLoot, position, 0, nil, target)
			}
		}
	}
	if best.kind != 0 {
		if best.path.steps > 0 {
			bot.walk(server, now, best.path.dir)
			return
		}
		switch best.kind {
		case fakeLoot:
			p.HandlePickup(SendMessage{Param1: int(best.item.ID)}, server)
		case fakeButch:
			p.HandleButch(SendMessage{SourceID: best.target.ID}, server)
		default:
			if now-p.HitTick >= p.Engine.Config.GetHitIntervalTime() {
				dir := dirToward(p.CurrX, p.CurrY, best.target.CurrX, best.target.CurrY)
				p.HandleHit(SendMessage{Ident: protocol.CMHit, Param1: dir}, server)
			}
		}
		return
	}
	if bot.resting || len(order) <= 1 {
		return
	}

	// 搜索不到目标时巡视，走出练级区后先返回区域中心。
	if !zone.contains(origin) {
		bot.patrol, bot.patrolEnd = [2]int{zone.X, zone.Y}, 0
	} else if now >= bot.patrolEnd || origin == bot.patrol {
		candidates := make([][2]int, 0, len(order)-1)
		for _, pos := range order[1:] {
			if zone.contains(pos) {
				candidates = append(candidates, pos)
			}
		}
		if len(candidates) == 0 {
			return
		}
		bot.patrol = candidates[rand.Intn(len(candidates))]
		bot.patrolEnd = now + 8000
	}
	closest := origin
	for _, pos := range order[1:] {
		if fakeDistance(pos, bot.patrol) < fakeDistance(closest, bot.patrol) {
			closest = pos
		}
	}
	if closest != origin {
		bot.walk(server, now, paths[closest].dir)
	} else {
		bot.patrolEnd = 0
	}
}

const (
	fakeRetaliate = iota + 1
	fakeLoot
	fakeButch
	fakeFight
	fakeFightMonster
)

// fakePlayerAction 保存按优先级和路径长度选出的动作。
type fakePlayerAction struct {
	kind   int
	path   fakePlayerPath
	target *BaseObject
	item   *GroundItem
}

// fakePlayerPath 记录最短路径的长度及首步方向。
type fakePlayerPath struct {
	steps, dir int
}

// reachable 用一次广度优先搜索为附近目标计算可达位置。
func (bot *fakePlayer) reachable() (map[[2]int]fakePlayerPath, [][2]int) {
	p := bot.character
	origin := [2]int{p.CurrX, p.CurrY}
	paths := map[[2]int]fakePlayerPath{origin: {}}
	order := [][2]int{origin}
	for index := 0; index < len(order); index++ {
		pos := order[index]
		path := paths[pos]
		for dir := range 8 {
			dx, dy := dirToOffset(dir)
			next := [2]int{pos[0] + dx, pos[1] + dy}
			if _, found := paths[next]; found || fakeDistance(origin, next) > fakePlayerSight ||
				!p.envir.CanWalk(next[0], next[1]) {
				continue
			}
			first := path.dir
			if path.steps == 0 {
				first = dir
			}
			paths[next] = fakePlayerPath{steps: path.steps + 1, dir: first}
			order = append(order, next)
		}
	}
	return paths, order
}

// walk 按玩家步频发起一步移动。阻挡和地图传送由 HandleWalk 处理。
func (bot *fakePlayer) walk(server *netserver.TCPServer, now int64, dir int) {
	p := bot.character
	interval := p.Engine.Config.GetWalkInterval()
	if p.WAbil.Weight > p.WAbil.MaxWeight && p.WAbil.MaxWeight > 0 {
		interval *= 2
	}
	if now-p.MoveTick >= interval {
		p.HandleWalk(SendMessage{Ident: protocol.CMWalk, Param1: dir}, server)
	}
}

// fakeDistance 返回地图上允许斜向移动时的格子距离。
func fakeDistance(a, b [2]int) int {
	return max(abs(a[0]-b[0]), abs(a[1]-b[1]))
}

// contains 判断坐标是否处于当前练级范围。
func (zone fakePlayerZone) contains(pos [2]int) bool {
	return fakeDistance(pos, [2]int{zone.X, zone.Y}) <= zone.Range
}

// wantsLoot 只选择可拾取的金币、生命药水和可提升战斗属性的装备。
func (bot *fakePlayer) wantsLoot(item *GroundItem, now int64) bool {
	p := bot.character
	cfg := p.Engine.Config
	if item.OwnerID != 0 && item.OwnerID != p.ID && now-item.OwnerTick < pickupProtectMs {
		return false
	}
	if item.Gold > 0 {
		return item.Gold <= cfg.GetMaxGold()-p.Gold
	}
	if p.ItemDB == nil || len(p.ItemList) >= cfg.GetMaxBagSlots() {
		return false
	}
	instance := item.UserItem
	if instance == nil {
		def := p.ItemDB.GetByName(item.Name)
		if def == nil {
			return false
		}
		instance = p.ItemDB.CreateUserItem(def.Idx)
	}
	def := p.ItemDB.GetByIdx(int(instance.WIndex))
	if def == nil || int(p.WAbil.Weight)+int(def.Weight) > int(p.WAbil.MaxWeight) {
		return false
	}
	if def.StdMode == 0 && def.AC > 0 && def.Shape != 2 {
		return len(p.ItemList) < cfg.GetMaxBagSlots()/2
	}
	_, improvement := bot.gearUpgrade(instance)
	return improvement > 0
}

// manageGear 装备一件可穿戴的升级，或在野外腾出装满的背包。
func (bot *fakePlayer) manageGear(server *netserver.TCPServer) bool {
	p := bot.character
	if p.ItemDB == nil {
		return false
	}
	for _, item := range p.ItemList {
		slot, score := bot.gearUpgrade(item)
		if score <= 0 {
			continue
		}
		p.HandleTakeOnItem(SendMessage{Param1: int(item.MakeIndex), Param2: slot}, server)
		if p.UseItems[slot] == item {
			return true
		}
	}
	if len(p.ItemList) < p.Engine.Config.GetMaxBagSlots() || p.envir.Flag.NoDropItem || p.envir.Flag.NoThrowItem ||
		IsSafeZone(p.envir, p.CurrX, p.CurrY) {
		return false
	}
	for _, item := range p.ItemList {
		def := p.ItemDB.GetByIdx(int(item.WIndex))
		if def != nil && def.StdMode == 0 && def.AC > 0 && def.Shape != 2 {
			continue
		}
		before := len(p.ItemList)
		p.HandleDropItem(SendMessage{Param1: int(item.MakeIndex)}, server)
		return len(p.ItemList) < before
	}
	return false
}

// gearUpgrade 根据战士属性比较可用装备，最终穿戴仍由物品系统检查。
func (bot *fakePlayer) gearUpgrade(item *protocol.UserItem) (int, int) {
	p := bot.character
	def := p.ItemDB.GetByIdx(int(item.WIndex))
	if def == nil || item.Dura == 0 || getEquipSlot(def.StdMode) < 0 {
		return -1, 0
	}
	itemScore := fakeGearScore(def)
	bestSlot, bestGain := -1, 0
	for slot, worn := range p.UseItems {
		if p.takeOnFailure(def, slot) != 0 {
			continue
		}
		gain := itemScore
		if worn != nil && worn.Dura > 0 {
			if old := p.ItemDB.GetByIdx(int(worn.WIndex)); old != nil {
				gain -= fakeGearScore(old)
			}
		}
		if gain > bestGain {
			bestSlot, bestGain = slot, gain
		}
	}
	return bestSlot, bestGain
}

// fakeGearScore 用战士常用的物攻、双防和生命比较装备。
func fakeGearScore(def *ItemDef) int {
	return 1 + 4*(int(def.DC)+int(def.DCMax)) + 2*(int(def.AC)+int(def.ACMax)) +
		int(def.MAC) + int(def.MACMax) + def.HP/5
}
