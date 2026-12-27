// 本文件管理 NPC、商人库存及其持久化数据。
package main

import (
	"encoding/json"
	"math/rand"
	"slices"
	"sync"
	"time"

	"github.com/guozi9999/marfago/internal/protocol"
	"github.com/guozi9999/marfago/internal/storage"
)

type GoodsConfig struct {
	ItemName   string
	MaxCount   int
	RefillTime int   // 小时
	LastRefill int64 // unix ms
}

type GoodsStock struct {
	Items []*protocol.UserItem
}

type ItemPrice struct {
	ItemIdx int
	Price   int
}

type UpgradeInfo struct {
	PlayerName string
	Item       *protocol.UserItem
	BtDc       byte
	BtSc       byte
	BtMc       byte
	BtDura     byte
	Tick       int64
	DBRecordID int64 // 数据库记录ID，用于持久化删除
}

type NpcObject struct {
	*BaseObject
	Appr       uint16
	Script     string // 脚本文件路径
	IsMerchant bool
	MerchantID string // 商人脚本ID（如 "2Bwe"）
	Castle     bool
	Face       int
	Race       int

	teleportScript *NpcScript // 当前世界的传送员共用目录

	// Delphi TNormNpc 构造器字段 (ObjNpc.pas:5646-5658)
	SuperMan      bool // 无敌模式（HP/MP 每 tick 回满，Die() 跳过）
	AntiPoisonNpc int  // 抗毒（默认99）
	FixedHideMode bool // 城堡战隐藏状态

	// 商人能力标志
	CanBuy       bool
	CanSell      bool
	CanRepair    bool
	CanSRepair   bool
	CanMakeDrug  bool
	CanStorage   bool
	CanGetback   bool
	CanUpgrade   bool
	CanGetBackup bool
	CanPrices    bool
	CanSendMsg   bool

	// 商人数据
	PriceRate int   // 价格比率（默认100）
	ItemTypes []int // 可交易物品类型

	// 三层商品架构
	RefillConfig []*GoodsConfig
	GoodsList    map[string]*GoodsStock
	PriceList    map[int]*ItemPrice

	// 武器升级
	UpgradeWeaponList []*UpgradeInfo

	// 脚本缓存
	mu         sync.RWMutex
	script     *NpcScript
	scriptTime int64
	dirty      bool // 商品库存或价格变更后置位，供 ProcessNpcs 仅持久化脏商人
}

func NewNpcObject(name string, id int32, appr uint16) *NpcObject {
	base := NewBaseObject(name, id)
	// 普通 NPC 沿用原版基础生命值，SuperMan 仍由 NPC 自身处理。
	base.WAbil.HP, base.WAbil.MaxHP = 15, 15
	npc := &NpcObject{
		BaseObject:    base,
		Appr:          appr,
		PriceRate:     100,
		GoodsList:     make(map[string]*GoodsStock),
		PriceList:     make(map[int]*ItemPrice),
		SuperMan:      true, // Delphi ObjNpc.pas:5649
		AntiPoisonNpc: 99,   // Delphi ObjNpc.pas:5652
	}
	base.outer = npc
	return npc
}

func (o *NpcObject) Feature() int32 {
	raceImg := byte(10) // RC_NPC
	if o.IsMerchant {
		raceImg = 50 // RCC_MERCHANT
	} else if o.Race == 15 {
		raceImg = 15 // RC_PEACENPC
	}
	return protocol.MakeMonsterFeature(raceImg, 0, o.Appr)
}

func (o *NpcObject) GetScript() *NpcScript {
	if o.teleportScript != nil {
		return o.teleportScript
	}
	o.mu.RLock()
	if o.script != nil {
		s := o.script
		o.mu.RUnlock()
		return s
	}
	o.mu.RUnlock()

	if o.Script == "" {
		return nil
	}

	script, err := LoadNpcScript(o.Script)
	if err != nil {
		return nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	// 双重检查：可能在等待锁期间已被其他goroutine加载
	if o.script != nil {
		return o.script
	}
	o.script = script
	o.scriptTime = time.Now().UnixMilli()

	return script
}

func (o *NpcObject) InvalidateScript() {
	o.mu.Lock()
	o.script = nil
	o.scriptTime = 0
	o.mu.Unlock()
}

// isBookstore 按商人交易类型识别专营卷轴和技能书的书店。
func (o *NpcObject) isBookstore() bool {
	return len(o.ItemTypes) == 2 &&
		((o.ItemTypes[0] == 3 && o.ItemTypes[1] == 4) || (o.ItemTypes[0] == 4 && o.ItemTypes[1] == 3))
}

// fixedShopGoods 返回商人脚本之外固定补充的商品及库存上限，供初始化库存和
// 内挂商品分级（商店可购买判定）共用。
func fixedShopGoods(npcDataKey string) ([]string, int) {
	switch npcDataKey {
	case "4Bdu-0", "4Bdu-0108", "4Gdu-0119", "4Tdu-0", "4Wdu-1", "4Sdu-0117",
		"4Serpent_valley_reagent_store1-2", "4Mdu-3", "4Mdu-0160", "4Adu-0153",
		"4ndu-1006", "4Ddu-b343", "4Idu-5", "4Idu-b356", "魔龙城/药店-6", "南蛮药剂师-ygfx1":
		return []string{"万年雪霜包"}, 50
	case "7Bst-0", "7Gst-0", "7Sst-2", "7Mst-3", "7Ast-3", "4Edu-D5063",
		"7nst-1007", "7Dst-4", "7Ist-5", "魔龙城/杂货店-6", "南蛮杂货商-ygfx1":
		return []string{"比奇传送石", "盟重回城石", "盟重传送石", "随机传送石", "修复神水"}, 40
	}
	return nil, 0
}

// InitGoodsFromScript 应用商人脚本，并补齐书店、药店和杂货店的库存。
func (o *NpcObject) InitGoodsFromScript(script *NpcScript, itemDB *ItemDB, engine *UserEngine) {
	if !o.IsMerchant || script == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()

	// 应用脚本头中的价格比率和能力标志
	if script.PriceRate > 0 {
		o.PriceRate = script.PriceRate
	}
	if len(script.ItemTypes) > 0 && len(o.ItemTypes) == 0 {
		o.ItemTypes = script.ItemTypes
	}
	if len(script.Capabilities) > 0 {
		o.CanBuy = script.Capabilities["buy"] || script.Capabilities["trading"]
		o.CanSell = script.Capabilities["sell"] || script.Capabilities["trading"]
		o.CanRepair = script.Capabilities["repair"]
		o.CanSRepair = script.Capabilities["s_repair"]
		o.CanMakeDrug = script.Capabilities["makedrug"]
		o.CanStorage = script.Capabilities["storage"]
		o.CanGetback = script.Capabilities["getback"]
		o.CanUpgrade = script.Capabilities["upgradenow"]
		o.CanGetBackup = script.Capabilities["getbackupgnow"]
		o.CanPrices = script.Capabilities["prices"]
		o.CanSendMsg = script.Capabilities["sendmsg"]
	}

	// 初始化商品配置
	if len(o.RefillConfig) > 0 {
		return
	}

	bookstore := o.isBookstore()
	var magicDB *MagicDB
	if engine != nil {
		magicDB = engine.MagicDB
	}
	if bookstore && itemDB != nil {
		// 存档商品先于脚本加载，旧版上架的技能书需要在首次打开书店时清理。
		for name := range o.GoodsList {
			if def := itemDB.GetByName(name); def != nil && def.StdMode == 4 && !magicDB.supportsSkillBook(name) {
				delete(o.GoodsList, name)
				o.dirty = true
			}
		}
	}

	now := time.Now().UnixMilli()
	for _, g := range script.Goods {
		if bookstore && itemDB != nil {
			if def := itemDB.GetByName(g.ItemName); def != nil && def.StdMode == 4 && !magicDB.supportsSkillBook(def.Name) {
				continue
			}
		}
		o.RefillConfig = append(o.RefillConfig, &GoodsConfig{
			ItemName:   g.ItemName,
			MaxCount:   g.Count,
			RefillTime: g.RefillTime,
			LastRefill: now,
		})
	}

	if o.CanBuy {
		// 按商人脚本和地图识别店铺，沿用原脚本商品的库存和补货设置。
		extraGoods, stockCount := fixedShopGoods(o.NpcDataKey())
		for _, name := range extraGoods {
			if slices.ContainsFunc(o.RefillConfig, func(cfg *GoodsConfig) bool { return cfg.ItemName == name }) {
				continue
			}
			o.RefillConfig = append(o.RefillConfig, &GoodsConfig{
				ItemName: name, MaxCount: stockCount, RefillTime: 5, LastRefill: now,
			})
		}
	}

	if itemDB != nil && o.CanBuy && bookstore {
		configured := make(map[string]bool)
		for _, cfg := range o.RefillConfig {
			configured[cfg.ItemName] = true
		}
		for _, def := range itemDB.Items {
			if def.StdMode != 4 || configured[def.Name] || !magicDB.supportsSkillBook(def.Name) {
				continue
			}
			configured[def.Name] = true
			o.RefillConfig = append(o.RefillConfig, &GoodsConfig{
				ItemName: def.Name, MaxCount: 20, RefillTime: 1, LastRefill: now,
			})
		}
	}

	// 立即填充初始库存，避免首次点击时库存为空
	if itemDB != nil {
		for _, cfg := range o.RefillConfig {
			def := itemDB.GetByName(cfg.ItemName)
			if def == nil {
				continue
			}
			stock := o.GoodsList[cfg.ItemName]
			if stock == nil {
				stock = &GoodsStock{}
				o.GoodsList[cfg.ItemName] = stock
			}
			for len(stock.Items) < cfg.MaxCount {
				item := itemDB.CreateUserItem(def.Idx)
				if item == nil {
					break
				}
				if engine != nil {
					item.MakeIndex = engine.allocItemID()
				}
				stock.Items = append(stock.Items, item)
				o.dirty = true
			}
		}
	}
}

// syncGoodsFromScript 在热重载 NPC 脚本后按新脚本重建补货表，并清理已下架的旧库存。
func (o *NpcObject) syncGoodsFromScript(script *NpcScript, itemDB *ItemDB, engine *UserEngine) {
	if !o.IsMerchant || script == nil {
		return
	}
	o.mu.Lock()
	o.RefillConfig = nil
	if len(script.ItemTypes) > 0 {
		o.ItemTypes = script.ItemTypes
	}
	o.mu.Unlock()
	o.InitGoodsFromScript(script, itemDB, engine)
	o.mu.Lock()
	allowed := make(map[string]bool, len(o.RefillConfig))
	for _, cfg := range o.RefillConfig {
		allowed[cfg.ItemName] = true
	}
	for name := range o.GoodsList {
		if !allowed[name] {
			delete(o.GoodsList, name)
			o.dirty = true
		}
	}
	o.mu.Unlock()
}

func (o *NpcObject) RefillGoods(itemDB *ItemDB, engine *UserEngine) {
	if itemDB == nil {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()

	now := time.Now().UnixMilli()
	for _, cfg := range o.RefillConfig {
		intervalMs := int64(cfg.RefillTime) * 3600 * 1000
		if intervalMs <= 0 {
			intervalMs = 3600 * 1000
		}
		if now-cfg.LastRefill < intervalMs {
			continue
		}
		cfg.LastRefill = now

		stock := o.GoodsList[cfg.ItemName]
		if stock == nil {
			stock = &GoodsStock{}
			o.GoodsList[cfg.ItemName] = stock
		}

		def := itemDB.GetByName(cfg.ItemName)
		if def == nil {
			continue
		}

		current := len(stock.Items)
		if current < cfg.MaxCount {
			for i := current; i < cfg.MaxCount; i++ {
				item := itemDB.CreateUserItem(def.Idx)
				if item != nil {
					if engine != nil {
						item.MakeIndex = engine.allocItemID()
					}
					stock.Items = append(stock.Items, item)
					o.dirty = true
				}
			}
		} else if current > cfg.MaxCount {
			stock.Items = stock.Items[:cfg.MaxCount]
			o.dirty = true
		}

		// Delphi CheckItemPrice（ObjNpc.pas:798-823）：首次入表按
		// StdItem.Price×1.1；已有条目计算 ×1.1 后不回写（原版
		// 798-816 行 Exit 前未赋值），可观察行为即价格不再上涨。
		if _, ok := o.PriceList[def.Idx]; !ok {
			o.PriceList[def.Idx] = &ItemPrice{ItemIdx: def.Idx, Price: int(def.Price) * 11 / 10}
			o.dirty = true
		}
	}
}

func (o *NpcObject) idleAnimate() {
	if rand.Intn(50) != 0 {
		return
	}
	if rand.Intn(2) == 0 {
		o.Dir = rand.Intn(8)
		o.SendRefMsg(RM_TURN, o.Dir, o.CurrX, o.CurrY, "")
	} else {
		o.SendRefMsg(RM_HIT, o.Dir, o.CurrX, o.CurrY, "")
	}
}

// NpcDataKey 返回 NPC 数据持久化键（Delphi: m_sScript + '-' + m_sMapName）。
func (o *NpcObject) NpcDataKey() string {
	if o.MerchantID != "" {
		return o.MerchantID + "-" + o.MapName
	}
	return o.Name + "-" + o.MapName
}

// collectDirtyData 收集发生过库存/价格变动的商人持久化记录并清除脏标记。
func (o *NpcObject) collectDirtyData() []storage.NpcDataRecord {
	if !o.IsMerchant {
		return nil
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.dirty {
		return nil
	}
	records := o.marshalDataLocked()
	o.dirty = false
	return records
}

func (o *NpcObject) marshalDataLocked() []storage.NpcDataRecord {
	key := o.NpcDataKey()
	var records []storage.NpcDataRecord
	if data, err := json.Marshal(o.GoodsList); err == nil {
		records = append(records, storage.NpcDataRecord{NpcKey: key, DataType: "goods", JSONData: data})
	}
	if data, err := json.Marshal(o.PriceList); err == nil {
		records = append(records, storage.NpcDataRecord{NpcKey: key, DataType: "prices", JSONData: data})
	}
	return records
}

// SaveData 将商品库存和价格列表持久化到 SQLite。
func (o *NpcObject) SaveData(db *storage.Database) {
	if db == nil || !o.IsMerchant {
		return
	}
	o.mu.Lock()
	records := o.marshalDataLocked()
	o.dirty = false
	o.mu.Unlock()
	if len(records) > 0 {
		db.SaveNpcDataBatch(records)
	}
}

// LoadData 从 SQLite 加载商品库存和价格列表。
// 给恢复的库存重新分配会话内实例 ID，修复旧库存中已存在的撞号。
func (o *NpcObject) LoadData(db *storage.Database, engine *UserEngine) {
	if db == nil || !o.IsMerchant {
		return
	}
	key := o.NpcDataKey()

	if data, err := db.LoadNpcData(key, "goods"); err == nil && data != nil {
		o.mu.Lock()
		json.Unmarshal(data, &o.GoodsList)
		if engine != nil {
			for _, stock := range o.GoodsList {
				for _, item := range stock.Items {
					item.MakeIndex = engine.allocItemID()
				}
			}
		}
		o.mu.Unlock()
	}
	if data, err := db.LoadNpcData(key, "prices"); err == nil && data != nil {
		o.mu.Lock()
		json.Unmarshal(data, &o.PriceList)
		o.mu.Unlock()
	}
}
