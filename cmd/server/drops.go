// 处理怪物掉落、掉落物生成和落点分配。
package main

import (
	"math/rand"
	"time"

	"github.com/guozi9999/marfago/internal/netserver"
	"github.com/guozi9999/marfago/internal/protocol"
)

// getDropPosition 从 (cx,cy) 逐圈向外扫描，返回最近的可用落点。
// Delphi: GetDropPosition (ObjBase.pas:1534-1584)：
//   - 优先选"无地面物品且可行走"的格子（GetItemEx = nil 且 bo2C，
//     bo2C 含地形/门/存活实体判定，尸体不阻挡，Envir.pas:702-723）；
//   - 找不到时退回物品最少的可行走格子（Delphi 阈值 <8，Go 每格
//     上限 maxGroundItemsPerCell，AddGroundItem 仍会拒绝超限落地）；
//   - 再不行退回原点。
//
// 循环次序与 Delphi 一致（圈→dy→dx，含原点本身，确定性落点）。
func getDropPosition(envir *Environment, cx, cy, scatterRange int) (int, int) {
	bestX, bestY, bestCount := cx, cy, maxGroundItemsPerCell
	for i := 1; i <= scatterRange; i++ {
		for dy := -i; dy <= i; dy++ {
			for dx := -i; dx <= i; dx++ {
				nx, ny := cx+dx, cy+dy
				if !envir.CanWalkEx(nx, ny, false) {
					continue
				}
				n := envir.GroundItemCountAt(nx, ny)
				if n == 0 {
					return nx, ny
				}
				if n < bestCount {
					bestCount, bestX, bestY = n, nx, ny
				}
			}
		}
	}
	return bestX, bestY
}

// createDropItem 创建掉落物品实例，含随机耐久和随机属性。
// onGround=true 为散落地面（肉扣 2000 耐久）；false 为留尸体
// （Delphi MonGetRandomItems，UsrEngn.pas:1581，无落地惩罚）。
func createDropItem(itemDB *ItemDB, name string, nextItemID *int32, cfg *ServerConfig, onGround bool) (int, *protocol.UserItem) {
	looks := 0
	var ui *protocol.UserItem
	if itemDB != nil {
		if def := itemDB.GetByName(name); def != nil {
			looks = int(def.Looks)
			// 矿石随机外观（Delphi DropItemDown，ObjBase.pas:1608-1611；
			// 源码 StdMode=45，GEEM2 库矿石为 43，两者均适用）。
			if (def.StdMode == 43 || def.StdMode == 45) && def.Shape > 0 {
				looks += rand.Intn(int(def.Shape))
			}
			ui = itemDB.CreateUserItem(def.Idx)
			if ui != nil {
				// 随机耐久（Delphi: MonGetRandomItems, UsrEngn.pas:1576-1581，
				// DuraMax/100*(20+rand(80))，装备与肉同公式）。
				if ui.DuraMax > 0 {
					ui.Dura = uint16(int(ui.DuraMax) * (cfg.GetEquipDuraMin() + rand.Intn(cfg.GetEquipDuraRand())) / 100)
				}
				// 肉落地扣 2000 耐久（ObjBase.pas:1597-1603，仅散落地面）。
				if onGround && def.StdMode == 40 {
					if int(ui.Dura) > 2000 {
						ui.Dura -= 2000
					} else {
						ui.Dura = 0
					}
				}
				// 命中时只生成属性或技能之一，符纸和毒粉属于消耗品。
				applyLootBonusToItem(ui, def, itemDB, cfg, nil)
				ui.MakeIndex = *nextItemID
			}
		}
	}
	return looks, ui
}

func applyLootBonusToItem(ui *protocol.UserItem, def *ItemDef, itemDB *ItemDB, cfg *ServerConfig, bonusCfg *LootBonusConfig) {
	if ui == nil || def == nil || !bonusCfg.isEnabled() {
		return
	}
	chance := bonusCfg.effectiveChance(cfg)
	if chance > 0 && isMonsterDropEquipment(def) && rand.Intn(chance) == 0 {
		ui.LootBonus = rollLootBonusConfigured(def, itemDB, bonusCfg)
	}
}

// isMonsterDropEquipment 识别可穿戴的掉落装备，排除符纸和毒粉。
func isMonsterDropEquipment(def *ItemDef) bool {
	return def != nil && def.StdMode != 25 && getEquipSlot(def.StdMode) >= 0
}

// monsterDropWeight 返回 Num/Chance 判定的命中格数，装备（或显式开启 ScaleWithRate）应用配置倍率，最高为必掉。
func monsterDropWeight(entry DropEntry, itemDB *ItemDB, multiplier int) int {
	if entry.Chance <= 0 {
		return 0
	}
	num := entry.Num
	if num <= 0 {
		num = 1
	}
	mult := 1
	scale := false
	if entry.ScaleWithRate != nil {
		scale = *entry.ScaleWithRate
	} else if entry.Gold == 0 && itemDB != nil && isMonsterDropEquipment(itemDB.GetByName(entry.ItemName)) {
		scale = true
	}
	if scale && multiplier > 1 {
		mult = multiplier
	}
	return min(num*mult, entry.Chance)
}

func poolDropWeight(pool DropPool, multiplier int) int {
	if pool.Chance <= 0 {
		return 0
	}
	num := pool.Num
	if num <= 0 {
		num = 1
	}
	mult := 1
	if pool.ScaleWithRate != nil && *pool.ScaleWithRate && multiplier > 1 {
		mult = multiplier
	}
	return min(num*mult, pool.Chance)
}

type weightedLootSkill struct {
	code   uint16
	weight int
}

// rollLootBonus 先等概率选择属性或技能，再从对应候选项抽取。
func rollLootBonus(def *ItemDef, skills []uint16) uint16 {
	return rollLootBonusWeighted(def, skills, 1, 1)
}

func rollLootBonusWeighted(def *ItemDef, skills []uint16, skillWeight, statWeight int) uint16 {
	return rollLootBonusConfigured(def, &ItemDB{lootSkillBonuses: skills}, &LootBonusConfig{
		SkillWeight: skillWeight,
		StatWeight:  statWeight,
	})
}

func resolveLootSkillCandidates(def *ItemDef, itemDB *ItemDB, cfg *LootBonusConfig) []weightedLootSkill {
	var out []weightedLootSkill
	canUse := func(code uint16) bool {
		_, job, name := protocol.LootBonusSkill(code)
		if name == "" {
			return false
		}
		if def != nil && def.Need >= 10 && def.Need <= 13 && uint16(def.NeedLevel) == uint16(job) {
			return false
		}
		return true
	}
	if cfg != nil && len(cfg.Skills) > 0 {
		for _, entry := range cfg.Skills {
			if entry.Enabled != nil && !*entry.Enabled {
				continue
			}
			var code uint16
			var ok bool
			if entry.ID > 0 {
				code, ok = protocol.LootBonusSkillByID(entry.ID)
			} else if entry.Name != "" {
				code, ok = protocol.LootBonusSkillByName(entry.Name)
			}
			if !ok || !canUse(code) {
				continue
			}
			// 若 ItemDB 已加载技能表，校验该技能确实存在于当前技能配置中。
			if itemDB != nil && len(itemDB.allLootSkillCodes) > 0 {
				magID, _, _ := protocol.LootBonusSkill(code)
				if _, exists := itemDB.allLootSkillCodes[magID]; !exists {
					continue
				}
			}
			w := entry.Weight
			if w <= 0 {
				w = 1
			}
			out = append(out, weightedLootSkill{code: code, weight: w})
		}
		return out
	}
	if itemDB != nil {
		for _, code := range itemDB.lootSkillBonuses {
			if canUse(code) {
				out = append(out, weightedLootSkill{code: code, weight: 1})
			}
		}
	}
	return out
}

func rollLootBonusConfigured(def *ItemDef, itemDB *ItemDB, cfg *LootBonusConfig) uint16 {
	skillWeight, statWeight := cfg.weights()
	candidates := resolveLootSkillCandidates(def, itemDB, cfg)
	totalWeight := skillWeight + statWeight
	if len(candidates) > 0 && skillWeight > 0 && (totalWeight <= 0 || rand.Intn(totalWeight) < skillWeight) {
		sumW := 0
		for _, c := range candidates {
			sumW += c.weight
		}
		if sumW > 0 {
			pick := rand.Intn(sumW)
			acc := 0
			for _, c := range candidates {
				acc += c.weight
				if pick < acc {
					return c.code
				}
			}
		}
	}
	kinds := cfg.allowedStatKinds()
	minPts, maxPts := cfg.statRange()
	kind := kinds[rand.Intn(len(kinds))]
	pts := minPts
	if maxPts > minPts {
		pts = minPts + rand.Intn(maxPts-minPts+1)
	}
	return protocol.EncodeLootBonusStat(kind, pts)
}

// plannedDrop 是实际落地前的待生成掉落项，便于掉落池与 Lua 钩子统一增删修改。
type plannedDrop struct {
	ItemName  string
	Gold      int
	Broadcast bool
}

func rollWeightedPoolItem(entries []DropPoolItem) (DropPoolItem, bool) {
	total := 0
	for _, e := range entries {
		if e.Weight > 0 {
			total += e.Weight
		}
	}
	if total <= 0 {
		return DropPoolItem{}, false
	}
	pick := rand.Intn(total)
	acc := 0
	for _, e := range entries {
		if e.Weight <= 0 {
			continue
		}
		acc += e.Weight
		if pick < acc {
			return e, true
		}
	}
	return entries[len(entries)-1], true
}

func resolveDropAmount(minVal, maxVal int) int {
	if maxVal <= 0 {
		maxVal = minVal
	}
	if minVal <= 0 {
		minVal = maxVal
	}
	if minVal <= 0 {
		return 1
	}
	if maxVal > minVal {
		return minVal + rand.Intn(maxVal-minVal+1)
	}
	return minVal
}

func (m *MonsterObject) DropLoot(envir *Environment, nextItemID *int32, server *netserver.TCPServer, itemDB *ItemDB, cfg *ServerConfig) {
	m.DropLootWithTable(envir, nextItemID, server, nil, itemDB, cfg)
}

func (m *MonsterObject) DropLootWithTable(envir *Environment, nextItemID *int32, server *netserver.TCPServer, dt *DropTable, itemDB *ItemDB, cfg *ServerConfig) {
	m.dropLootInternal(nil, envir, nextItemID, server, dt, itemDB, cfg)
}

// DropLootForEngine 走完整引擎掉落管线（支持小极品配置、单怪倍率、掉落池、全服公告与 Lua 钩子）。
func (m *MonsterObject) DropLootForEngine(e *UserEngine, server *netserver.TCPServer) {
	if e == nil || m.envir == nil {
		return
	}
	m.dropLootInternal(e, m.envir, &e.nextItemID, server, e.DropTables, e.ItemDB, e.Config)
}

func (m *MonsterObject) dropLootInternal(e *UserEngine, envir *Environment, nextItemID *int32, server *netserver.TCPServer, dt *DropTable, itemDB *ItemDB, cfg *ServerConfig) {
	now := time.Now().UnixMilli()
	ownerID := m.LastHiterID
	var killer *PlayObject
	if e != nil && ownerID != 0 {
		killer = e.GetPlayer(ownerID)
	}
	var bonusCfg *LootBonusConfig
	if e != nil {
		bonusCfg = e.LootBonus
	}

	multiplier := 1
	if cfg != nil {
		multiplier = max(1, cfg.getGameplayRates().DropMultiplier)
	}
	if m.DropMultiplier > 1 {
		multiplier *= m.DropMultiplier
	}

	var plan []plannedDrop
	if dt != nil {
		drops := dt.GetDrops(m.Name)
		for _, entry := range drops {
			if entry.Chance > 0 && rand.Intn(entry.Chance) < monsterDropWeight(entry, itemDB, multiplier) {
				if entry.Gold > 0 {
					minGold := entry.Gold
					if entry.MinCount > 0 && entry.MinCount < minGold {
						minGold = entry.MinCount
					}
					gold := resolveDropAmount(minGold, max(entry.Count, entry.Gold))
					plan = append(plan, plannedDrop{ItemName: "金币", Gold: gold, Broadcast: entry.Broadcast})
				} else {
					cnt := resolveDropAmount(entry.MinCount, entry.Count)
					for range cnt {
						plan = append(plan, plannedDrop{ItemName: entry.ItemName, Broadcast: entry.Broadcast})
					}
				}
			}
		}
		for _, pool := range dt.GetPools(m.Name) {
			if pool.Chance <= 0 || len(pool.Entries) == 0 {
				continue
			}
			if rand.Intn(pool.Chance) < poolDropWeight(pool, multiplier) {
				rolls := max(1, pool.Rolls)
				for range rolls {
					picked, ok := rollWeightedPoolItem(pool.Entries)
					if !ok {
						continue
					}
					bcast := pool.Broadcast || picked.Broadcast
					if picked.Gold > 0 || picked.ItemName == "金币" {
						gold := resolveDropAmount(max(picked.MinCount, picked.Gold), max(picked.Count, picked.Gold))
						plan = append(plan, plannedDrop{ItemName: "金币", Gold: gold, Broadcast: bcast})
					} else {
						cnt := resolveDropAmount(picked.MinCount, picked.Count)
						for range cnt {
							plan = append(plan, plannedDrop{ItemName: picked.ItemName, Broadcast: bcast})
						}
					}
				}
			}
		}
	} else {
		if rand.Intn(100) < cfg.GetFallbackGoldRate() {
			plan = append(plan, plannedDrop{ItemName: "金币", Gold: 10 + rand.Intn(41)})
		}
		if rand.Intn(100) < cfg.GetFallbackItemRate() {
			plan = append(plan, plannedDrop{ItemName: "金创药(小量)"})
		}
	}

	if e != nil && e.dropHook != nil {
		plan = e.dropHook(e, server, killer, m, plan)
	}

	var dropped []*GroundItem
	var broadcastNames []string

	addGold := func(totalGold int) {
		// 分堆（Delphi: ScatterGolds, ObjBase.pas:20655）
		for totalGold > 0 && len(dropped) < cfg.GetMaxGoldPiles() {
			pile := min(totalGold, cfg.GetMaxGoldPerPile())
			totalGold -= pile
			x, y := getDropPosition(envir, m.CurrX, m.CurrY, 3)
			item := &GroundItem{
				ID:        *nextItemID,
				Name:      "金币",
				Looks:     112,
				X:         x,
				Y:         y,
				DropTick:  now,
				Gold:      pile,
				OwnerID:   ownerID,
				OwnerTick: now,
			}
			*nextItemID++
			// 可能与已有金堆合并（返回已有堆）；合并/拒绝时跳过广播重复堆。
			if placed := envir.AddGroundItem(item); placed == item {
				dropped = append(dropped, item)
			}
		}
	}

	addItem := func(name string, broadcast bool) {
		x, y := getDropPosition(envir, m.CurrX, m.CurrY, 3)
		looks, ui := createDropItemWithBonus(itemDB, name, nextItemID, cfg, bonusCfg, true)
		gi := &GroundItem{
			ID:        *nextItemID,
			Name:      name,
			Looks:     looks,
			X:         x,
			Y:         y,
			DropTick:  now,
			UserItem:  ui,
			OwnerID:   ownerID,
			OwnerTick: now,
		}
		*nextItemID++
		// 每格满 5 件时拒绝落地（Delphi 同样丢弃该物品）。
		if envir.AddGroundItem(gi) != nil {
			dropped = append(dropped, gi)
			if broadcast {
				broadcastNames = append(broadcastNames, name)
			}
		}
	}

	for _, p := range plan {
		if p.Gold > 0 {
			addGold(p.Gold)
		} else if p.ItemName != "" {
			addItem(p.ItemName, p.Broadcast)
		}
	}

	if server != nil {
		for _, item := range dropped {
			resp := protocol.MakeDefaultMsg(protocol.SMItemShow, item.ID, uint16(item.X), uint16(item.Y), uint16(item.Looks))
			objs := envir.GetRangeObjects(item.X, item.Y, viewRange)
			for _, obj := range objs {
				p, ok := obj.(*PlayObject)
				if !ok || p.Ghost {
					continue
				}
				if p.knownItems != nil {
					p.knownItems[item.ID] = true
				}
				server.Send(p.Session.ID, resp, encodeGroundItemName(item))
			}
		}
		if e != nil && len(broadcastNames) > 0 {
			killerName := "勇士"
			if killer != nil {
				killerName = killer.Name
			}
			for _, itemName := range broadcastNames {
				e.BroadcastSysMsg(server, "[掉落播报] "+killerName+" 击杀 "+m.Name+" 爆出了 "+itemName+"！")
			}
		}
	}
}

func createDropItemWithBonus(itemDB *ItemDB, name string, nextItemID *int32, cfg *ServerConfig, bonusCfg *LootBonusConfig, onGround bool) (int, *protocol.UserItem) {
	if bonusCfg == nil {
		return createDropItem(itemDB, name, nextItemID, cfg, onGround)
	}
	looks := 0
	var ui *protocol.UserItem
	if itemDB != nil {
		if def := itemDB.GetByName(name); def != nil {
			looks = int(def.Looks)
			if (def.StdMode == 43 || def.StdMode == 45) && def.Shape > 0 {
				looks += rand.Intn(int(def.Shape))
			}
			ui = itemDB.CreateUserItem(def.Idx)
			if ui != nil {
				if ui.DuraMax > 0 {
					ui.Dura = uint16(int(ui.DuraMax) * (cfg.GetEquipDuraMin() + rand.Intn(cfg.GetEquipDuraRand())) / 100)
				}
				if onGround && def.StdMode == 40 {
					if int(ui.Dura) > 2000 {
						ui.Dura -= 2000
					} else {
						ui.Dura = 0
					}
				}
				applyLootBonusToItem(ui, def, itemDB, cfg, bonusCfg)
				ui.MakeIndex = *nextItemID
			}
		}
	}
	return looks, ui
}
