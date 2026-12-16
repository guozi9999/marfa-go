// 处理怪物掉落、掉落物生成和落点分配。
package main

import (
	"math/rand"
	"time"

	"github.com/pyq0109/mirgo/internal/netserver"
	"github.com/pyq0109/mirgo/internal/protocol"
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
				chance := cfg.GetAddValueChance()
				if chance > 0 && isMonsterDropEquipment(def) && rand.Intn(chance) == 0 {
					ui.LootBonus = rollLootBonus(def, itemDB.lootSkillBonuses)
				}
				ui.MakeIndex = *nextItemID
			}
		}
	}
	return looks, ui
}

// isMonsterDropEquipment 识别可穿戴的掉落装备，排除符纸和毒粉。
func isMonsterDropEquipment(def *ItemDef) bool {
	return def != nil && def.StdMode != 25 && getEquipSlot(def.StdMode) >= 0
}

// monsterDropWeight 返回 1/N 判定的命中格数，装备应用配置倍率，最高为必掉。
func monsterDropWeight(entry DropEntry, itemDB *ItemDB, multiplier int) int {
	if entry.Gold == 0 && itemDB != nil && isMonsterDropEquipment(itemDB.GetByName(entry.ItemName)) {
		return min(multiplier, entry.Chance)
	}
	return min(1, entry.Chance)
}

// rollLootBonus 先等概率选择属性或技能，再从对应候选项抽取。
func rollLootBonus(def *ItemDef, skills []byte) byte {
	if len(skills) > 0 && rand.Intn(2) == 0 {
		var eligible [protocol.LootBonusSkillCount]byte
		count := 0
		for _, code := range skills {
			_, job, _ := protocol.LootBonusSkill(code)
			if def.Need >= 10 && def.Need <= 13 && uint16(def.NeedLevel) == uint16(job) {
				continue
			}
			eligible[count] = code
			count++
		}
		if count > 0 {
			return eligible[rand.Intn(count)]
		}
	}
	return byte(protocol.LootBonusStatFirst + rand.Intn(protocol.LootBonusStatRolls))
}

func (m *MonsterObject) DropLoot(envir *Environment, nextItemID *int32, server *netserver.TCPServer, itemDB *ItemDB, cfg *ServerConfig) {
	m.DropLootWithTable(envir, nextItemID, server, nil, itemDB, cfg)
}

func (m *MonsterObject) DropLootWithTable(envir *Environment, nextItemID *int32, server *netserver.TCPServer, dt *DropTable, itemDB *ItemDB, cfg *ServerConfig) {
	now := time.Now().UnixMilli()
	ownerID := m.LastHiterID
	var dropped []*GroundItem

	addGold := func(totalGold int) {
		// 分堆（Delphi: ScatterGolds, ObjBase.pas:20655）
		for totalGold > 0 && len(dropped) < cfg.GetMaxGoldPiles() {
			pile := totalGold
			if pile > cfg.GetMaxGoldPerPile() {
				pile = cfg.GetMaxGoldPerPile()
			}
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

	addItem := func(name string) {
		x, y := getDropPosition(envir, m.CurrX, m.CurrY, 3)
		looks, ui := createDropItem(itemDB, name, nextItemID, cfg, true)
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
		}
	}

	if dt != nil {
		drops := dt.GetDrops(m.Name)
		multiplier := cfg.getGameplayRates().DropMultiplier
		for _, entry := range drops {
			if entry.Chance > 0 && rand.Intn(entry.Chance) < monsterDropWeight(entry, itemDB, multiplier) {
				if entry.Gold > 0 {
					gold := entry.Gold
					if entry.Count > entry.Gold {
						gold = entry.Gold + rand.Intn(entry.Count-entry.Gold+1)
					}
					addGold(gold)
				} else {
					addItem(entry.ItemName)
				}
			}
		}
	} else {
		if rand.Intn(100) < cfg.GetFallbackGoldRate() {
			addGold(10 + rand.Intn(41))
		}
		if rand.Intn(100) < cfg.GetFallbackItemRate() {
			addItem("金创药(小量)")
		}
	}

	for _, item := range dropped {
		resp := protocol.MakeDefaultMsg(protocol.SMItemShow, item.ID, uint16(item.X), uint16(item.Y), uint16(item.Looks))
		objs := envir.GetRangeObjects(item.X, item.Y, viewRange)
		for _, obj := range objs {
			p, ok := obj.(*PlayObject)
			if !ok || p.Ghost {
				continue
			}
			server.Send(p.Session.ID, resp, protocol.EncodeString(item.Name))
		}
	}
}
