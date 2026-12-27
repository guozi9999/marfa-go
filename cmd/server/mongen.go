// 处理怪物刷新和地图对象加载。
// 本文件加载怪物刷新点并推进刷怪、怪物行为与死亡结算。
package main

import (
	"encoding/json"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/guozi9999/marfago/internal/gmconfig"
	"github.com/guozi9999/marfago/internal/log"
	"github.com/guozi9999/marfago/internal/netserver"
	"github.com/guozi9999/marfago/internal/protocol"
)

type MonGenEntry struct {
	MapName   string
	X, Y      int
	MonName   string
	Range     int
	Count     int
	ZenTime   int64
	LastTick  int64
	LiveList  []*MonsterObject
	configRow int // 原表行号从 1 起，运行时创建的点为 0。
}

type monGenSpawn = gmconfig.Spawn

type spawnTable = gmconfig.SpawnTable

const defaultSpawnMinutes = gmconfig.DefaultSpawnMinutes

func (e *UserEngine) InitWorld(mapMgr *MapManager) {
	e.mapMgr = mapMgr
	e.LoadMonGen()
	e.LoadNpcs()
	e.LoadNpcUpgradeState()
	e.loadSafeZoneGuards()
}

// LoadMonGen 加载地图刷新表，缺少配置时在出生地图使用默认刷新点。
func (e *UserEngine) LoadMonGen() {
	homeMap := "0"
	if e.mapMgr != nil {
		if env := e.mapMgr.FindMap("0"); env == nil {
			if env2 := e.mapMgr.FindMap("3"); env2 != nil {
				homeMap = "3"
			}
		}
	}

	if !e.loadMonGenFromFile() && (e.MonsterDB == nil || e.MonsterDB.GetByName("鸡") != nil) {
		e.MonGenList = append(e.MonGenList, MonGenEntry{
			MapName: homeMap,
			X:       289,
			Y:       618,
			MonName: "鸡",
			Range:   10,
			Count:   5,
			ZenTime: 30000,
		})
	}
}

func (e *UserEngine) LoadNpcs() {
	if e.npcConfigDir == "" {
		return
	}

	npcListPath := filepath.Join(e.npcConfigDir, "npc_list.jsonc")
	merchantListPath := filepath.Join(e.npcConfigDir, "merchant_list.jsonc")
	npcScriptsDir := filepath.Join(e.npcConfigDir, "npc_scripts")
	merchantScriptsDir := filepath.Join(e.npcConfigDir, "merchant_scripts")

	npcDefs := addTownTeleporters(LoadNpcList(npcListPath))
	merchantDefs := LoadMerchantList(merchantListPath)

	npcCount := 0
	merchantCount := 0

	for _, def := range npcDefs {
		env := e.mapMgr.FindMap(def.MapName)
		if env == nil {
			continue
		}

		npc := NewNpcObject(def.Name, e.nextMonsterID, uint16(def.Body))
		e.nextMonsterID++
		npc.MapName = def.MapName
		npc.CurrX = def.X
		npc.CurrY = def.Y
		npc.Face = def.Face
		npc.Race = def.Race
		npc.envir = env

		scriptPath := filepath.Join(npcScriptsDir, def.Name+"-"+def.MapName+".txt")
		if _, err := os.Stat(scriptPath); err == nil {
			npc.Script = scriptPath
		}

		env.AddObject(npc.CurrX, npc.CurrY, OS_MOVINGOBJECT, npc)
		e.Npcs = append(e.Npcs, npc)
		npcCount++
	}

	for _, def := range merchantDefs {
		env := e.mapMgr.FindMap(def.MapName)
		if env == nil {
			continue
		}

		npc := NewNpcObject(def.Name, e.nextMonsterID, uint16(def.Body))
		e.nextMonsterID++
		npc.MapName = def.MapName
		npc.CurrX = def.X
		npc.CurrY = def.Y
		npc.Face = def.Face
		npc.IsMerchant = true
		npc.MerchantID = def.ID
		npc.Castle = def.Castle != 0
		npc.envir = env

		scriptPath := filepath.Join(merchantScriptsDir, def.ID+"-"+def.MapName+".txt")
		if _, err := os.Stat(scriptPath); err == nil {
			npc.Script = scriptPath
		}

		npc.LoadData(e.db, e)
		env.AddObject(npc.CurrX, npc.CurrY, OS_MOVINGOBJECT, npc)
		e.Npcs = append(e.Npcs, npc)
		merchantCount++
	}

	teleportScript := e.mapMgr.buildTeleportCatalog(e.MonGenList, e.MonsterDB)
	for _, npc := range e.Npcs {
		if !npc.IsMerchant && npc.Name == "传送员" {
			npc.teleportScript = teleportScript
		}
	}
	e.buildShopBuyableCatalog()
	log.Logf(log.LevelInfo, "MonGen", "spawned %d NPCs + %d merchants from config", npcCount, merchantCount)
}

// ReloadNpcs 热重载 NPC 列表、商人列表与商店商品脚本：
// 先保存脏数据并移除旧 NPC（通知视野内玩家消失），重新加载后再同步商人货架并通知视野出现。
func (e *UserEngine) ReloadNpcs() {
	if e.npcConfigDir == "" {
		return
	}
	e.ProcessNpcs()
	for _, old := range e.Npcs {
		if old == nil || old.envir == nil {
			continue
		}
		old.SendRefMsg(RM_DISAPPEAR, 0, 0, 0, "")
		old.envir.RemoveObject(old.CurrX, old.CurrY, OS_MOVINGOBJECT, old)
	}
	e.Npcs = nil
	e.LoadNpcs()
	for _, npc := range e.Npcs {
		if npc == nil {
			continue
		}
		if npc.IsMerchant {
			if script := npc.GetScript(); script != nil {
				npc.syncGoodsFromScript(script, e.ItemDB, e)
			}
		}
		if npc.envir != nil {
			npc.SendRefMsg(RM_TURN, npc.Dir, npc.CurrX, npc.CurrY, "")
		}
	}
}

// buildShopBuyableCatalog 汇总所有可购买商店实际出售的商品索引。
// 商人初始化是惰性的，这里按与 InitGoodsFromScript 相同的规则预扫描脚本，
// 让客户端内挂能把商店可买装备归入初级，其余装备归入中高级。
func (e *UserEngine) buildShopBuyableCatalog() {
	e.shopBuyable = make(map[int]bool)
	if e.ItemDB == nil {
		return
	}
	addName := func(name string) {
		if def := e.ItemDB.GetByName(name); def != nil {
			e.shopBuyable[def.Idx] = true
		}
	}
	for _, npc := range e.Npcs {
		if !npc.IsMerchant {
			continue
		}
		script := npc.GetScript()
		if script == nil {
			continue
		}
		if !script.Capabilities["buy"] && !script.Capabilities["trading"] {
			continue
		}
		for _, g := range script.Goods {
			addName(g.ItemName)
		}
		if extra, _ := fixedShopGoods(npc.NpcDataKey()); len(extra) > 0 {
			for _, name := range extra {
				addName(name)
			}
		}
		itemTypes := npc.ItemTypes
		if len(itemTypes) == 0 {
			itemTypes = script.ItemTypes
		}
		bookstore := len(itemTypes) == 2 &&
			((itemTypes[0] == 3 && itemTypes[1] == 4) || (itemTypes[0] == 4 && itemTypes[1] == 3))
		if bookstore && e.MagicDB != nil {
			for i := range e.ItemDB.Items {
				def := &e.ItemDB.Items[i]
				if def.StdMode == 4 && e.MagicDB.supportsSkillBook(def.Name) {
					e.shopBuyable[def.Idx] = true
				}
			}
		}
		if len(script.Goods) == 0 && !bookstore {
			for _, def := range e.ItemDB.fallbackGoods() {
				e.shopBuyable[def.Idx] = true
			}
		}
	}
}

// guardSpawnDef 对应 serverconfig/guards/guard_list.jsonc 中的一条卫兵配置。
type guardSpawnDef struct {
	Name    string `json:"name"`
	MapName string `json:"mapName"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
	Dir     int    `json:"dir"`
}

// loadSafeZoneGuards 按原版 GuardList（serverconfig/guards/guard_list.jsonc）在各城市
// 城门口/城内生成守卫（Delphi FrmDB.LoadGuardList + RegenMonsterByName）：
//   - 比奇/毒蛇/盟重/魔龙城/新手训练营等：大刀守卫（怪物表"卫士"，Race 11 TSuperGuard）
//   - 白日门（map 11）：锦衣卫（怪物表"带刀护卫"，Race 11 TSuperGuard）
//
// 卫兵表缺失或未覆盖的安全区地图，回退为在安全区中心两侧各生成一名近战守卫。
func (e *UserEngine) loadSafeZoneGuards() {
	now := time.Now().UnixMilli()
	guardViewRange := 7
	guardMaxHP := 65535
	if e.Config != nil {
		guardViewRange = e.Config.GetGuardViewRange()
		guardMaxHP = e.Config.GetGuardMaxHP()
	}

	spawn := func(mapName string, x, y, dir int, name string) bool {
		mon := e.SpawnMonsterByName(mapName, x, y, name, now)
		if mon == nil {
			return false
		}
		mon.IsSafeZoneGuard = true
		mon.StickMode = true
		// Race 11（卫士/带刀护卫）走大刀守卫近战 AI；其它守卫保留弓箭守卫炮台逻辑。
		if mon.Race == 11 {
			mon.AIBehavior = AIGuardMelee
		} else {
			mon.AIBehavior = AIGuard
		}
		mon.ViewRange = guardViewRange
		mon.MaxHP = guardMaxHP
		mon.WAbil.HP = uint16(guardMaxHP)
		mon.WAbil.MaxHP = uint16(guardMaxHP)
		mon.Dir = dir & 7
		return true
	}

	count := 0
	coveredMaps := make(map[string]bool)
	if defs := e.loadGuardList(); len(defs) > 0 {
		for _, g := range defs {
			if spawn(g.MapName, g.X, g.Y, g.Dir, g.Name) {
				coveredMaps[g.MapName] = true
				count++
			}
		}
	}
	if len(coveredMaps) == 0 {
		// 卫兵表不可用时的兜底：在每个安全区中心两侧各放一名近战守卫。
		for _, zone := range globalSafeZones.zones {
			guardName := "卫士" // 大刀守卫
			if zone.MapName == "11" {
				guardName = "带刀护卫" // 白日门锦衣卫
			}
			for _, off := range [][2]int{{-2, 0}, {2, 0}} {
				if spawn(zone.MapName, zone.X+off[0], zone.Y+off[1], 0, guardName) {
					count++
				}
			}
		}
	}
	if count > 0 {
		log.Logf(log.LevelInfo, "MonGen", "spawned %d guards", count)
	}
}

// loadGuardList 读取 serverconfig/guards/guard_list.jsonc；文件缺失或解析失败返回 nil。
func (e *UserEngine) loadGuardList() []guardSpawnDef {
	if e == nil || e.configDir == "" {
		return nil
	}
	path := filepath.Join(e.configDir, "guards", "guard_list.jsonc")
	data, err := os.ReadFile(path)
	if err != nil {
		log.Logf(log.LevelWarn, "MonGen", "failed to load %s: %v, fallback to safe zone guard placement", path, err)
		return nil
	}
	var raw struct {
		Guards []guardSpawnDef `json:"guards"`
	}
	if err := parseJSONC(data, &raw); err != nil {
		log.Logf(log.LevelWarn, "MonGen", "failed to parse %s: %v, fallback to safe zone guard placement", path, err)
		return nil
	}
	return raw.Guards
}

// LoadNpcUpgradeState 从数据库加载NPC武器升级队列状态
func (e *UserEngine) LoadNpcUpgradeState() {
	if e.db == nil {
		return
	}

	allUpgrades, err := e.db.LoadAllNpcUpgrades()
	if err != nil {
		log.Logf(log.LevelError, "MonGen", "failed to load npc upgrades: %v", err)
		return
	}

	totalCount := 0
	for npcID, records := range allUpgrades {
		// 查找对应的NPC
		var npc *NpcObject
		for _, n := range e.Npcs {
			if n.ID == npcID {
				npc = n
				break
			}
		}
		if npc == nil {
			continue
		}

		// 恢复升级队列
		for _, r := range records {
			var savedItem savedUserItem
			if err := json.Unmarshal(r.ItemData, &savedItem); err != nil {
				log.Logf(log.LevelWarn, "MonGen", "failed to unmarshal upgrade item for %s: %v", r.PlayerName, err)
				continue
			}

			info := &UpgradeInfo{
				PlayerName: r.PlayerName,
				Item: &protocol.UserItem{
					MakeIndex: savedItem.MakeIndex,
					WIndex:    savedItem.WIndex,
					Dura:      savedItem.Dura,
					DuraMax:   savedItem.DuraMax,
					BtValue:   savedItem.BtValue,
					LootBonus: savedItem.LootBonus,
				},
				BtDc:       r.BtDc,
				BtSc:       r.BtSc,
				BtMc:       r.BtMc,
				BtDura:     r.BtDura,
				Tick:       r.SubmittedAt,
				DBRecordID: r.ID,
			}

			npc.mu.Lock()
			npc.UpgradeWeaponList = append(npc.UpgradeWeaponList, info)
			npc.mu.Unlock()
			totalCount++
		}
	}

	if totalCount > 0 {
		log.Logf(log.LevelInfo, "MonGen", "restored %d weapon upgrades from database", totalCount)
	}
}

// loadMonGenFromFile 校验刷新表并加载当前地图集中的有效条目。
func (e *UserEngine) loadMonGenFromFile() bool {
	if e.monGenPath == "" {
		return false
	}

	data, err := os.ReadFile(e.monGenPath)
	if err != nil {
		log.Logf(log.LevelWarn, "MonGen", "failed to load %s: %v, using default config", e.monGenPath, err)
		return false
	}

	var raw spawnTable
	if err := parseJSONC(data, &raw); err != nil {
		log.Logf(log.LevelWarn, "MonGen", "failed to parse %s: %v", e.monGenPath, err)
		return false
	}

	e.MonGenList = append(e.MonGenList, e.monGenEntries(raw)...)
	log.Logf(log.LevelInfo, "MonGen", "loaded %d spawn points from %s", len(e.MonGenList), e.monGenPath)
	return len(e.MonGenList) > 0
}

// monGenEntries 将文件行转换为当前地图集可用的刷新点。
func (e *UserEngine) monGenEntries(table spawnTable) []MonGenEntry {
	entries := make([]MonGenEntry, 0, len(table.Spawns))
	for row, spawn := range table.Spawns {
		if spawn.Count <= 0 || spawn.Range < 0 {
			log.Logf(log.LevelWarn, "MonGen", "忽略无效刷新点：%s (%d,%d) %s", spawn.MapName, spawn.X, spawn.Y, spawn.Name)
			continue
		}
		if e.mapMgr != nil && e.mapMgr.FindMap(spawn.MapName) == nil {
			continue
		}
		if e.MonsterDB != nil && e.MonsterDB.GetByName(spawn.Name) == nil {
			log.Logf(log.LevelWarn, "MonGen", "刷新点引用了未定义怪物：%s (%d,%d) %s", spawn.MapName, spawn.X, spawn.Y, spawn.Name)
			continue
		}
		interval := spawn.Interval
		if interval <= 0 {
			interval = defaultSpawnMinutes
		}
		entries = append(entries, MonGenEntry{
			MapName: spawn.MapName,
			X:       spawn.X,
			Y:       spawn.Y,
			MonName: spawn.Name,
			Range:   spawn.Range,
			Count:   spawn.Count,
			// interval 单位是分钟（Delphi LocalDB.pas:1237
			// dwZenTime := Str_ToInt(sData,-1)*60*1000）。
			ZenTime:   int64(interval) * 60 * 1000,
			configRow: row + 1,
		})
	}
	return entries
}

// applySpawnTable 按刷怪点签名恢复存量和刷新时钟，支持在线新增、修改位置与删除刷怪点。
// 新增或数量增加的点立即进入补怪调度。
func (e *UserEngine) applySpawnTable(table spawnTable) {
	type spawnKey struct {
		mapName, monName string
		x, y, rng        int
	}
	entries := e.monGenEntries(table)
	previous := make(map[spawnKey][]MonGenEntry, len(e.MonGenList))
	for _, entry := range e.MonGenList {
		if entry.configRow == 0 {
			entries = append(entries, entry)
		} else {
			key := spawnKey{entry.MapName, entry.MonName, entry.X, entry.Y, entry.Range}
			previous[key] = append(previous[key], entry)
		}
	}
	for i := range entries {
		entry := &entries[i]
		if entry.configRow == 0 {
			continue
		}
		key := spawnKey{entry.MapName, entry.MonName, entry.X, entry.Y, entry.Range}
		queue := previous[key]
		if len(queue) == 0 {
			continue
		}
		old := queue[0]
		previous[key] = queue[1:]
		entry.LiveList = old.LiveList
		if entry.Count <= old.Count {
			entry.LastTick = old.LastTick
		}
	}
	e.MonGenList = entries
	if e.currMonGen >= len(entries) {
		e.currMonGen = 0
	}
}

// getZenTime — Delphi GetZenTime（UsrEngn.pas:1098-1113）：刷怪间隔按在线人数加速。
// 仅间隔 <30min 生效；r=(在线数−UserFull)/ZenFastStep 上限 6，间隔按 10%/档缩短（最多 60%）。
func (e *UserEngine) getZenTime(zenTime int64, online int) int64 {
	if zenTime >= 30*60*1000 {
		return zenTime
	}
	userFull, zenFastStep := 1000, 300
	if e.Config != nil {
		userFull = e.Config.GetUserFull()
		zenFastStep = e.Config.GetZenFastStep()
	}
	if zenFastStep <= 0 {
		return zenTime
	}
	r := float64(online-userFull) / float64(zenFastStep)
	if r <= 0 {
		return zenTime
	}
	if r > 6 {
		r = 6
	}
	return zenTime - int64(math.Round(float64(zenTime)/10*r))
}

// processMonsterSpawns 在本 tick 的刷怪预算内轮询，避免大地图集逐个点等待数分钟。
func (e *UserEngine) processMonsterSpawns(server *netserver.TCPServer, now int64) {
	if e.NoMonGen || len(e.MonGenList) == 0 {
		return
	}
	zenLimit, rate := int64(50), 10
	tickInterval := int64(100)
	if e.Config != nil {
		zenLimit = e.Config.GetZenLimit()
		rate = e.Config.GetMonGenRate()
		tickInterval = e.Config.GetTickInterval()
	}
	spawnMultiplier := e.Config.getGameplayRates().SpawnMultiplier
	deadline := time.Now().Add(time.Duration(min(zenLimit, max(1, tickInterval/4))) * time.Millisecond)
	online := e.GetPlayerCount()
	for range e.MonGenList {
		if time.Now().After(deadline) {
			return
		}
		entry := &e.MonGenList[e.currMonGen]
		e.currMonGen = (e.currMonGen + 1) % len(e.MonGenList)
		if entry.LastTick != 0 && now-entry.LastTick < e.getZenTime(entry.ZenTime, online) {
			continue
		}

		live := entry.LiveList[:0]
		for _, m := range entry.LiveList {
			if !m.Ghost && !m.Death {
				live = append(live, m)
			}
		}
		clear(entry.LiveList[len(live):])
		entry.LiveList = live

		// Delphi nMonGenRate 按配置比率调整刷怪数量。
		count := entry.Count
		if rate != 10 {
			count = max(1, int(math.Round(float64(count)*10/float64(rate))))
		}
		count *= spawnMultiplier
		for len(entry.LiveList) < count {
			if e.SpawnMonster(entry, server, now) == nil {
				break
			}
			if time.Now().After(deadline) && len(entry.LiveList) < count {
				// 保留到期状态，下次轮询到这个点时继续补齐。
				return
			}
		}
		entry.LastTick = now
	}
}

// ProcessMonsters 更新刷怪点、怪物行为和尸体。
func (e *UserEngine) ProcessMonsters(server *netserver.TCPServer, now int64) {
	e.processMonsterSpawns(server, now)
	aiTickInterval, corpseDelay, ghostDelay := int64(250), int64(180000), int64(300000)
	monLimit, tickInterval := int64(30), int64(100)
	if e.Config != nil {
		aiTickInterval = e.Config.GetAITickInterval()
		corpseDelay = e.Config.GetCorpseDelay()
		ghostDelay = e.Config.GetGhostDelay()
		monLimit = e.Config.GetMonLimit()
		tickInterval = e.Config.GetTickInterval()
	}
	// Delphi 用 MonLimit 限制单轮怪物处理时间，超时后从当前位置续跑。
	// 心跳较短时留出时间处理玩家指令以及怪物产生的通知。
	budget := time.Duration(min(monLimit, max(1, tickInterval/2))) * time.Millisecond
	start := time.Now()
	deadline := start.Add(budget)
	visibleDeadline := start.Add(budget / 2)
	// 先更新玩家周围的怪物，避免当前战斗排在空地图的怪物后面。
	// 可见怪物有独立的预算上限，剩余时间继续推进全局游标。
visible:
	for _, p := range e.allPlayers() {
		if time.Now().After(visibleDeadline) {
			break
		}
		if p.Ghost || p.envir == nil {
			continue
		}
		for _, obj := range p.envir.GetRangeObjects(p.CurrX, p.CurrY, viewRange) {
			if m, ok := obj.(*MonsterObject); ok {
				if time.Now().After(visibleDeadline) {
					break visible
				}
				e.processMonster(m, server, now, aiTickInterval, corpseDelay)
			}
		}
		// 在线玩家的宠物不依赖全局轮询游标，跨图或远距时也能立即跟进。
		for _, sid := range p.SlaveIDs {
			if m := e.GetMonster(sid); m != nil && m.PlayerMasterID == p.ID {
				e.processMonster(m, server, now, aiTickInterval, corpseDelay)
			}
		}
	}
	end := len(e.Monsters)
	for e.currMonster < end && time.Now().Before(deadline) {
		m := e.Monsters[e.currMonster]
		// 过期幽灵直接从轮询列表回收，换入的末尾对象留在当前位置处理。
		if m.ghostTick > 0 && now-m.ghostTick > ghostDelay {
			delete(e.monsterByID, m.ID)
			last := len(e.Monsters) - 1
			e.Monsters[e.currMonster] = e.Monsters[last]
			e.Monsters[last] = nil
			e.Monsters = e.Monsters[:last]
			end = min(end, last)
			continue
		}
		e.currMonster++
		e.processMonster(m, server, now, aiTickInterval, corpseDelay)
	}

	if e.currMonster >= len(e.Monsters) {
		e.currMonster = 0
	}
}

// processMonster 推进一只怪物的行为或死亡结算，同一心跳只执行一次 AI。
func (e *UserEngine) processMonster(m *MonsterObject, server *netserver.TCPServer, now, aiTickInterval, corpseDelay int64) {
	if m.Ghost {
		return
	}
	if m.Death {
		// 城门/城墙尸体常驻：不掉落、不 ghost（Delphi 城堡建筑持久存在）。
		if m.IsStructure {
			return
		}
		if !m.LootDropped {
			m.LootDropped = true
			// Delphi: m_boAnimal 的动物死亡不散落物品（ObjBase.pas:20983
			// not m_boAnimal 条件），掉落物留在尸体等挖肉（CM_BUTCH）。
			if m.Animal {
				e.rollCorpseItems(m)
			} else if m.envir != nil {
				m.DropLootForEngine(e, server)
			}
			if m.AnnounceKill != "" && server != nil {
				killerName := "勇士"
				if m.LastHiterID != 0 {
					if killer := e.GetPlayer(m.LastHiterID); killer != nil {
						killerName = killer.Name
					}
				}
				e.BroadcastSysMsg(server, formatMonsterAnnounce(m.AnnounceKill, m, killerName))
			}
			// Delphi TZilKinZombi: 死亡分裂
			if m.AIBehavior == AISplit && m.envir != nil {
				e.spawnSplitZombies(m, server, now)
			}
		}
		// Delphi 两阶段清理：3 min → ghost（从地图消失），+5 min → 从列表移除
		if m.ghostTick == 0 && m.DeathTick > 0 && now-m.DeathTick > corpseDelay {
			m.Ghost = true
			m.ghostTick = now
			if m.envir != nil {
				m.envir.RemoveObject(m.CurrX, m.CurrY, OS_MOVINGOBJECT, m)
				// Delphi MakeGhost→DisappearA 广播 RM_DISAPPEAR
				//（ObjBase.pas:20510-20515, 20144-20148）。
				m.envir.broadcastRefMsg(m.BaseObject, RM_DISAPPEAR, m.ID, 0, 0, 0)
			}
			log.Logf(log.LevelInfo, "MonGen", "corpse ghosted: %s (id=%d)", m.Name, m.ID)
		}
		return
	}
	if now-m.runTick < aiTickInterval {
		return
	}
	m.runTick = now
	m.Run(server, now, e)
}

const pickupProtectMs = 120000 // 拾取保护 2 分钟

func (e *UserEngine) despawnGroundItems(server *netserver.TCPServer, now int64) {
	// 默认 3 分钟（180000ms）清理地面物品，可通过 server.jsonc 的 drop.groundItemDespawnMs 配置。
	despawnMs := int64(180000)
	if e.Config != nil {
		despawnMs = e.Config.GetGroundItemDespawnMs()
	}
	e.mapMgr.mu.RLock()
	defer e.mapMgr.mu.RUnlock()
	for _, env := range e.mapMgr.maps {
		if len(env.GroundItems) == 0 {
			continue
		}
		remaining := make([]*GroundItem, 0, len(env.GroundItems))
		var expired []*GroundItem
		for _, item := range env.GroundItems {
			// 拾取保护过期后清除归属（Delphi: dwFloorItemCanPickUpTime）
			if item.OwnerID != 0 && now-item.OwnerTick > pickupProtectMs {
				item.OwnerID = 0
			}
			if now-item.DropTick >= despawnMs {
				expired = append(expired, item)
			} else {
				remaining = append(remaining, item)
			}
		}
		if len(expired) == 0 {
			continue
		}
		env.GroundItems = remaining
		for _, item := range expired {
			env.RemoveObject(item.X, item.Y, OS_ITEMOBJECT, item)
			resp := protocol.MakeDefaultMsg(protocol.SMItemHide, item.ID, 0, 0, 0)
			objs := env.GetRangeObjects(item.X, item.Y, viewRange)
			for _, obj := range objs {
				p, ok := obj.(*PlayObject)
				if !ok || p.Ghost {
					continue
				}
				delete(p.knownItems, item.ID)
				if server != nil && p.Session != nil {
					server.Send(p.Session.ID, resp, "")
				}
			}
		}
	}
}

// SpawnMonster 在刷新范围内生成配置指定的怪物。
func (e *UserEngine) SpawnMonster(entry *MonGenEntry, server *netserver.TCPServer, now int64) *MonsterObject {
	env := e.mapMgr.FindMap(entry.MapName)
	if env == nil {
		return nil
	}
	if e.MonsterDB == nil {
		return nil
	}
	def := e.MonsterDB.GetByName(entry.MonName)
	if def == nil {
		return nil
	}

	// Delphi AddBaseObject (UsrEngn.pas:1819)：CanWalk 含占用检查，31 次失败则放弃生成。
	spawnMaxTries := 31
	if e.Config != nil {
		spawnMaxTries = e.Config.GetSpawnMaxTries()
	}
	x, y := 0, 0
	placed := false
	minX, maxX := max(0, entry.X-entry.Range), min(env.Width-1, entry.X+entry.Range)
	minY, maxY := max(0, entry.Y-entry.Range), min(env.Height-1, entry.Y+entry.Range)
	if maxX < minX || maxY < minY {
		return nil
	}
	for tries := 0; tries < spawnMaxTries; tries++ {
		tx := minX + rand.Intn(maxX-minX+1)
		ty := minY + rand.Intn(maxY-minY+1)
		if env.CanWalk(tx, ty) {
			x, y = tx, ty
			placed = true
			break
		}
	}
	if !placed {
		// 小范围内的可走格可能很少，随机尝试之后再检查剩余候选格。
		for ty := minY; ty <= maxY && !placed; ty++ {
			for tx := minX; tx <= maxX; tx++ {
				if env.CanWalk(tx, ty) {
					x, y, placed = tx, ty, true
					break
				}
			}
		}
		if !placed {
			return nil
		}
	}

	id := e.nextMonsterID
	e.nextMonsterID++

	mon := NewMonsterObject(entry.MonName, id, byte(def.Race), byte(def.RaceImg), uint16(def.Appr), def.HP, 1400, 2000, def.Exp)
	mon.MapName = entry.MapName
	mon.CurrX = x
	mon.CurrY = y
	mon.HomeX = entry.X
	mon.HomeY = entry.Y
	mon.envir = env
	e.initMonsterFromDef(mon, def, now)
	initMeatQuality(mon)

	env.AddObject(x, y, OS_MOVINGOBJECT, mon)
	e.addMonster(mon)
	entry.LiveList = append(entry.LiveList, mon)

	if def.AnnounceSpawn != "" && server != nil {
		e.BroadcastSysMsg(server, formatMonsterAnnounce(def.AnnounceSpawn, mon, ""))
	}

	// log.Logf(log.LevelInfo, "MonGen", "spawned %s (id=%d) at %s(%d,%d)", mon.Name, mon.ID, mon.MapName, x, y)
	return mon
}

func formatMonsterAnnounce(tmpl string, mon *MonsterObject, killer string) string {
	mapName := mon.MapName
	if mon.envir != nil && mon.envir.DisplayName != "" {
		mapName = mon.envir.DisplayName
	}
	if strings.EqualFold(strings.TrimSpace(tmpl), "true") {
		if killer != "" {
			return "[全服公告] " + killer + " 击杀了 " + mon.Name + "（" + mapName + "）！"
		}
		return "[全服公告] " + mon.Name + " 已降临在 " + mapName + "！"
	}
	r := strings.NewReplacer(
		"{name}", mon.Name,
		"{map}", mapName,
		"{mapId}", mon.MapName,
		"{x}", strconv.Itoa(mon.CurrX),
		"{y}", strconv.Itoa(mon.CurrY),
		"{killer}", killer,
	)
	return r.Replace(tmpl)
}

// guardDamageMultiplier 是大刀守卫/锦衣卫（Race 11）攻击力相对怪物表的倍率。
const guardDamageMultiplier = 4

// initMonsterFromDef — Delphi MonInitialize (UsrEngn.pas:2578)：
// 从数据库定义加载完整属性，设置 AI 计时器与特殊 Race 初始状态。
func (e *UserEngine) initMonsterFromDef(mon *MonsterObject, def *MonsterDef, now int64) {
	// Delphi: m_nWalkSpeed 从 DB wWalkSpeed 列读取，默认 1400，min 200
	defaultWalkSpeed := int64(1400)
	minWalkSpeed := int64(200)
	attackSpeedOffset := int64(900)
	defaultWalkStep := 3
	defaultWalkWait := int64(1000)
	if e.Config != nil {
		defaultWalkSpeed = e.Config.GetDefaultWalkSpeed()
		minWalkSpeed = e.Config.GetMinWalkSpeed()
		attackSpeedOffset = e.Config.GetAttackSpeedOffset()
		defaultWalkStep = e.Config.GetDefaultWalkStep()
		defaultWalkWait = e.Config.GetDefaultWalkWait()
	}
	if def.WalkSpeed > 0 {
		mon.WalkSpeed = int64(def.WalkSpeed)
	} else {
		mon.WalkSpeed = defaultWalkSpeed
	}
	if mon.WalkSpeed < minWalkSpeed {
		mon.WalkSpeed = minWalkSpeed
	}
	if def.AttackSpd > 0 {
		mon.AttackSpeed = int64(def.AttackSpd)
	} else {
		mon.AttackSpeed = mon.WalkSpeed + attackSpeedOffset
	}
	mon.HitPoint = def.Hit
	mon.SpeedPoint = def.Speed
	mon.WAbil.Level = uint16(def.Lvl)
	mon.WAbil.MaxHP = uint16(def.HP)
	mon.WAbil.HP = uint16(def.HP)
	mon.WAbil.AC = uint32(def.AC) | uint32(def.AC)<<16    // MakeLong(wAC, wAC)
	mon.WAbil.MAC = uint32(def.MAC) | uint32(def.MAC)<<16 // MakeLong(wMAC, wMAC)
	mon.WAbil.DC = uint32(def.DC) | uint32(def.DCMax)<<16
	mon.WAbil.MC = uint32(def.MC) | uint32(def.MC)<<16
	mon.WAbil.SC = uint32(def.SC) | uint32(def.SC)<<16
	mon.ViewRange = def.ViewRange
	mon.CoolEye = def.CoolEye
	mon.MagID = def.MagID
	mon.slaveName = def.Slave
	mon.Script = strings.TrimSpace(def.Script)
	mon.DropMultiplier = def.DropMultiplier
	mon.AnnounceKill = strings.TrimSpace(def.AnnounceKill)
	if def.WalkStep > 0 {
		mon.WalkStep = def.WalkStep
	} else {
		mon.WalkStep = defaultWalkStep
	}
	if def.WalkWait > 0 {
		mon.WalkWait = int64(def.WalkWait)
	} else {
		mon.WalkWait = defaultWalkWait
	}
	mon.initAITimers(now, e.Config)

	// Delphi 对齐：不死属性
	if def.Undead > 0 {
		mon.LifeAttrib = LA_UNDEAD
	}

	// Delphi 对齐：特殊 Race 初始状态
	switch byte(def.Race) {
	case 51, 53, 84, 90:
		mon.Animal = true
	case 52: // Delphi: 1/30 概率为逃跑鹿（TChickenDeer），29/30 为被动鹿
		mon.Animal = true
		fleeChance := 30
		if e.Config != nil {
			fleeChance = e.Config.GetFleeChance()
		}
		if rand.Intn(fleeChance) == 0 {
			mon.AIBehavior = AIFlee
		} else {
			mon.AIBehavior = AIPassive
		}
	case 82, 119: // TSpitSpider/TBigPoisionSpider — 喷吐附带绿毒
		mon.spitPoison = true
	case 83: // TSlowATMonster — 慢速近战，攻击冷却翻倍
		mon.AttackSpeed *= 2
	case 85: // TStickMonster — 出生即潜地，固定不可移动
		mon.FixedHide = true
		mon.StickMode = true
	case 101: // TScultureMonster — 出生即石化
		mon.StoneMode = true
	case 102: // TScultureKingMonster — 出生即石化 + 危险等级召唤
		mon.StoneMode = true
		mon.dangerLevel = 5
	case 107: // TCentipedeKingMonster — 出生即潜地，固定不可移动
		mon.StickMode = true
		mon.FixedHide = true
	case 103, 116: // TBeeQueen/TSpiderHouseMonster — 固定召唤巢穴
		mon.StickMode = true
	case 11: // TSuperGuard — 大刀守卫/锦衣卫，固定站位
		mon.StickMode = true
		// 大刀守卫攻击偏低，DC 上下限统一提升 4 倍。
		lo := int(mon.WAbil.DC & 0xFFFF)
		hi := int(mon.WAbil.DC >> 16)
		mon.WAbil.DC = uint32(lo*guardDamageMultiplier) | uint32(hi*guardDamageMultiplier)<<16
	case 110, 111, 112: // TCastleDoor/TWallStructure/TCastleGuard — 固定
		mon.StickMode = true
		if def.Race == 110 || def.Race == 111 {
			mon.IsStructure = true
		}
	case 55: // TTrainer — 训练师沙袋，固定不动、无敌、仅统计伤害
		mon.StickMode = true
	case 115: // TBigHeartMonster — 固定脉冲，视野 16 格
		mon.StickMode = true
		if mon.ViewRange <= 0 {
			mon.ViewRange = 16
		}
	case 200: // TElectronicScolpionMon — 吸血除数
		mon.leechDivisor = 5
	case 113: // TElfMonster — 变形精灵，备用外观
		mon.transformAppr2 = uint16(def.Appr + 1)
	case 100: // TWhiteSkeleton — 升级骷髅初始等级
		mon.petLevel = 1
		mon.petMaxXP = 100
	}

	// 可选：通过 monster_db.jsonc 的 ai 字段覆盖默认 Race AI 行为。
	if ai, ok := ParseAIBehaviorName(def.AI); ok {
		mon.AIBehavior = ai
	}
}

// SpawnMonsterByName 按数据库定义在指定位置生成怪物（GM 命令/NPC 脚本/子体生成共用）。
// 数据库无对应条目时使用通用近战怪兜底。位置不可走时在 3×3 范围内另找空位。
// SpawnCastleStructure 在精确坐标生成城门/城墙结构 actor（跳过可行走
// 检查：建筑本身位于阻挡格，且不可被挪位）。
func (e *UserEngine) SpawnCastleStructure(mapName string, x, y int, name string, now int64) *MonsterObject {
	if e.mapMgr == nil {
		return nil
	}
	env := e.mapMgr.FindMap(mapName)
	if env == nil {
		return nil
	}
	def := e.MonsterDB.GetByName(name)
	if def == nil {
		return nil
	}
	e.mu.Lock()
	id := e.nextMonsterID
	e.nextMonsterID++
	e.mu.Unlock()

	mon := NewMonsterObject(def.Name, id, byte(def.Race), byte(def.RaceImg), uint16(def.Appr), def.HP, 1400, 2000, def.Exp)
	mon.MapName = mapName
	mon.CurrX, mon.CurrY = x, y
	mon.HomeX, mon.HomeY = x, y
	mon.envir = env
	e.initMonsterFromDef(mon, def, now)

	env.AddObject(x, y, OS_MOVINGOBJECT, mon)
	e.mu.Lock()
	e.addMonster(mon)
	e.mu.Unlock()
	return mon
}

func (e *UserEngine) SpawnMonsterByName(mapName string, x, y int, name string, now int64) *MonsterObject {
	if e.mapMgr == nil {
		return nil
	}
	env := e.mapMgr.FindMap(mapName)
	if env == nil {
		return nil
	}
	if !env.CanWalk(x, y) {
		placed := false
		for dy := -1; dy <= 1 && !placed; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if env.CanWalk(x+dx, y+dy) {
					x, y = x+dx, y+dy
					placed = true
					break
				}
			}
		}
		if !placed {
			return nil
		}
	}

	def := e.MonsterDB.GetByName(name)
	if def == nil {
		def = &MonsterDef{Name: name, Race: 81, RaceImg: 50, Appr: 190, HP: 100, Exp: 50, DC: 10, DCMax: 15, Speed: 12, Hit: 5}
	}

	e.mu.Lock()
	id := e.nextMonsterID
	e.nextMonsterID++
	e.mu.Unlock()

	mon := NewMonsterObject(def.Name, id, byte(def.Race), byte(def.RaceImg), uint16(def.Appr), def.HP, 1400, 2000, def.Exp)
	mon.MapName = mapName
	mon.CurrX, mon.CurrY = x, y
	mon.HomeX, mon.HomeY = x, y
	mon.envir = env
	e.initMonsterFromDef(mon, def, now)

	env.AddObject(x, y, OS_MOVINGOBJECT, mon)
	e.mu.Lock()
	e.addMonster(mon)
	e.mu.Unlock()
	mon.SendRefMsg(RM_TURN, mon.Dir, x, y, mon.Name)
	return mon
}

// countLiveChildren 统计 masterID 名下存活（未死亡、未幽灵）的子体数量。
func (e *UserEngine) countLiveChildren(masterID int32) int {
	n := 0
	for _, m := range e.Monsters {
		if m.MasterID == masterID && !m.Death && !m.Ghost {
			n++
		}
	}
	return n
}

// spawnChild 生成子体怪物（Delphi RegenMonsterByName 的对应实现）。
// childName 非空且数据库有定义时按定义生成；否则克隆父体属性（HP 减半）。
// 子体继承父体的目标，MasterID 记为父体 ID。位置不可走时返回 nil。
func (e *UserEngine) spawnChild(parent *MonsterObject, childName string, x, y int, now int64) *MonsterObject {
	if e.mapMgr == nil || parent.envir == nil {
		return nil
	}
	env := e.mapMgr.FindMap(parent.MapName)
	if env == nil || !env.CanWalk(x, y) {
		return nil
	}
	e.mu.Lock()
	id := e.nextMonsterID
	e.nextMonsterID++
	e.mu.Unlock()

	var child *MonsterObject
	var def *MonsterDef
	if childName != "" && e.MonsterDB != nil {
		def = e.MonsterDB.GetByName(childName)
	}
	if def != nil {
		// 按数据库定义生成（与 SpawnMonster 相同的属性接线）
		child = NewMonsterObject(def.Name, id, byte(def.Race), byte(def.RaceImg), uint16(def.Appr),
			def.HP, 1400, 2000, def.Exp)
		e.initMonsterFromDef(child, def, now)
	} else {
		// 数据库无对应条目：克隆父体（召唤惯例 HP 减半），强制普通近战
		// 避免子体继承召唤/蜂巢等特殊 AI
		child = NewMonsterObject(parent.Name+"(召唤)", id, parent.Race, parent.RaceImg, parent.Appr,
			parent.MaxHP/2, parent.WalkSpeed, parent.AttackSpeed, parent.Exp/3)
		child.AIBehavior = AIMelee
		child.HitPoint = parent.HitPoint
		child.SpeedPoint = parent.SpeedPoint
		child.WAbil.Level = parent.WAbil.Level
		child.WAbil.DC = parent.WAbil.DC
		child.WAbil.AC = parent.WAbil.AC
		child.WAbil.MAC = parent.WAbil.MAC
		child.WAbil.MaxHP = uint16(child.MaxHP)
		child.WAbil.HP = uint16(child.MaxHP)
		child.ViewRange = parent.ViewRange
		child.CoolEye = parent.CoolEye
	}
	child.MapName = parent.MapName
	child.CurrX = x
	child.CurrY = y
	child.HomeX = x
	child.HomeY = y
	child.envir = env
	child.MasterID = parent.ID
	child.TargetID = parent.TargetID
	child.initAITimers(now, e.Config)

	env.AddObject(x, y, OS_MOVINGOBJECT, child)
	e.mu.Lock()
	e.addMonster(child)
	e.mu.Unlock()
	child.SendRefMsg(RM_TURN, child.Dir, x, y, child.Name)
	return child
}

// spawnSplitZombies — TZilKinZombi 死亡分裂：生成 2-3 个小僵尸
func (e *UserEngine) spawnSplitZombies(parent *MonsterObject, _ *netserver.TCPServer, now int64) {
	count := 2 + rand.Intn(2) // 2-3 个
	for range count {
		cx := parent.CurrX + rand.Intn(3) - 1
		cy := parent.CurrY + rand.Intn(3) - 1
		if !parent.envir.CanWalk(cx, cy) {
			continue
		}
		id := e.nextMonsterID
		e.nextMonsterID++
		child := NewMonsterObject(parent.Name, id, parent.Race, parent.RaceImg, parent.Appr,
			parent.MaxHP/3, parent.WalkSpeed, parent.AttackSpeed, parent.Exp/3)
		child.MapName = parent.MapName
		child.CurrX = cx
		child.CurrY = cy
		child.HomeX = parent.HomeX
		child.HomeY = parent.HomeY
		child.envir = parent.envir
		child.MasterID = parent.ID
		child.HitPoint = parent.HitPoint
		child.SpeedPoint = parent.SpeedPoint
		child.WAbil.Level = parent.WAbil.Level
		child.WAbil.DC = parent.WAbil.DC
		child.WAbil.AC = parent.WAbil.AC
		child.WAbil.MAC = parent.WAbil.MAC
		child.WAbil.MaxHP = uint16(child.MaxHP)
		child.WAbil.HP = uint16(child.MaxHP)
		child.AIBehavior = AIMelee // 分裂体为普通近战
		child.initAITimers(now, e.Config)
		parent.envir.AddObject(cx, cy, OS_MOVINGOBJECT, child)
		e.addMonster(child)
		child.SendRefMsg(RM_TURN, child.Dir, cx, cy, child.Name)
	}
	log.Logf(log.LevelInfo, "Monster", "%s split into small zombies", parent.Name)
}
