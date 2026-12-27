// 处理物品、装备操作与角色属性重算。
package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/rand"
	"slices"
	"time"

	"github.com/guozi9999/marfago/internal/log"
	"github.com/guozi9999/marfago/internal/netserver"
	"github.com/guozi9999/marfago/internal/protocol"
)

// GiveItem 向背包添加一件新物品。成功时返回创建的 UserItem
// （供 SM_ADDITEM 等需要物品实例的消息使用），失败返回 nil。
func (p *PlayObject) GiveItem(itemIdx int) (*protocol.UserItem, bool) {
	if p.Engine != nil && len(p.ItemList) >= p.Engine.Config.GetMaxBagSlots() {
		return nil, false
	}
	if p.ItemDB == nil {
		return nil, false
	}
	def := p.ItemDB.GetByIdx(itemIdx)
	if def == nil {
		return nil, false
	}
	// 唯一实例ID（Delphi g_MakeItemIdx）；DB idx 会在同名物品堆叠间冲突，
	// 导致基于 MakeIndex 寻址的操作出错。
	makeIndex := int32(itemIdx)
	if p.Engine != nil {
		p.Engine.mu.Lock()
		makeIndex = int32(p.Engine.nextItemID)
		p.Engine.nextItemID++
		p.Engine.mu.Unlock()
	}
	userItem := &protocol.UserItem{
		MakeIndex: makeIndex,
		WIndex:    uint16(itemIdx),
		Dura:      uint16(def.DuraMax),
		DuraMax:   uint16(def.DuraMax),
	}
	p.ItemList = append(p.ItemList, userItem)
	return userItem, true
}

// HandleAdjustBonus 应用已分配的加成点（CMAdjustBonus: Recog =
// 剩余点数，body = 按 TNakedAbility 顺序排列的 9×u16 增量
// DC,MC,SC,AC,MAC,HP,MP,Hit,Speed — Delphi SendAdjustBonus,
// ClMain.pas:3373-3379）。
func (p *PlayObject) HandleAdjustBonus(msg SendMessage, server *netserver.TCPServer) {
	raw := []byte(msg.Msg)
	if len(raw) < 18 {
		return
	}
	var deltas [9]int
	spent := 0
	for i := range 9 {
		deltas[i] = int(binary.LittleEndian.Uint16(raw[i*2 : i*2+2]))
		spent += deltas[i]
	}
	if spent <= 0 || spent > p.BonusPoint {
		return
	}
	p.BonusPoint -= spent
	// 每点加成效果（闭环数值）。
	p.WAbil.DC += uint32(deltas[0]) << 16
	p.WAbil.MC += uint32(deltas[1]) << 16
	p.WAbil.SC += uint32(deltas[2]) << 16
	p.WAbil.AC += uint32(deltas[3]) << 16
	p.WAbil.MAC += uint32(deltas[4]) << 16
	p.WAbil.MaxHP += uint16(deltas[5] * p.Engine.Config.GetBonusHPPerPoint())
	p.WAbil.MaxMP += uint16(deltas[6] * p.Engine.Config.GetBonusMPPerPoint())
	p.HitPoint += deltas[7]
	p.SpeedPoint += deltas[8]
	p.RecalcAbilitys()
	p.SendAbility(server)
	p.sendHealthSpell(server)
	resp := protocol.MakeDefaultMsg(protocol.SMAdjustBonus, int32(p.BonusPoint), 0, 0, 0)
	server.Send(p.Session.ID, resp, "")
	log.Logf(log.LevelInfo, "Items", "%s allocated %d bonus points", p.Name, spent)
}

// findBagItem 返回指定 MakeIndex 物品在背包中的位置，
// 未找到返回 -1。客户端所有物品 CM 消息通过 MakeIndex 寻址实例：
// 客户端槽位布局由客户端维护，因此背包下标不具权威性。
func (p *PlayObject) findBagItem(makeIndex int32) int {
	for i, item := range p.ItemList {
		if item != nil && item.MakeIndex == makeIndex {
			return i
		}
	}
	return -1
}

// sendDuraChange 同步耐久，归零且仍在装备槽的小极品立即停止生效。
func (p *PlayObject) sendDuraChange(server *netserver.TCPServer, item *protocol.UserItem) {
	if item == nil {
		return
	}
	resp := protocol.MakeDefaultMsg(protocol.SMDuraChange, item.MakeIndex, item.Dura, item.DuraMax, 0)
	server.Send(p.Session.ID, resp, "")
	if item.Dura == 0 && item.LootBonus != 0 && slices.Contains(p.UseItems[:], item) {
		p.RecalcAbilitys()
		p.SendAbility(server)
		if p.equipmentSkillsChanged {
			p.SendMyMagicFull(server)
		}
	}
}

// 同步完整背包，包含每件物品的小极品属性。
func (p *PlayObject) SendBagItemsFull(server *netserver.TCPServer) {
	buf := make([]byte, 2+len(p.ItemList)*protocol.ItemInstanceSize)
	binary.LittleEndian.PutUint16(buf, uint16(len(p.ItemList)))
	for i, item := range p.ItemList {
		protocol.PutItemInstance(buf[2+i*protocol.ItemInstanceSize:], item)
	}
	resp := protocol.MakeDefaultMsg(protocol.SMBagItems, int32(len(p.ItemList)), 0, 0, 0)
	server.Send(p.Session.ID, resp, protocol.EncodeBuffer(buf))
}

// repairItemIDs 修复旧角色存档中缺失或重复的编号，保留每组重复编号的首个实例。
func (p *PlayObject) repairItemIDs() {
	seen := make(map[int32]bool)
	for _, items := range [][]*protocol.UserItem{p.ItemList, p.UseItems[:], p.StorageItems} {
		for _, item := range items {
			if item == nil {
				continue
			}
			if item.MakeIndex <= 0 || seen[item.MakeIndex] {
				item.MakeIndex = p.Engine.allocItemID()
			}
			seen[item.MakeIndex] = true
		}
	}
}

// 同步角色各装备槽中的物品实例。
func (p *PlayObject) SendUseItemsFull(server *netserver.TCPServer) {
	buf := make([]byte, len(p.UseItems)*protocol.ItemInstanceSize)
	for i, item := range p.UseItems {
		protocol.PutItemInstance(buf[i*protocol.ItemInstanceSize:], item)
	}
	resp := protocol.MakeDefaultMsg(protocol.SMSendUseItems, 0, 0, 0, 0)
	server.Send(p.Session.ID, resp, protocol.EncodeBuffer(buf))
	if p.equipmentSkillsChanged {
		p.SendMyMagicFull(server)
	}
}

func (p *PlayObject) HandleTakeOnItem(msg SendMessage, server *netserver.TCPServer) {
	// Param1 = MakeIndex（实例ID），Param2 = 目标槽位。
	bagIdx := p.findBagItem(int32(msg.Param1))
	slot := msg.Param2

	if slot < 0 || slot > 12 {
		p.sendTakeOnFail(server, 0)
		return
	}
	if bagIdx < 0 {
		p.sendTakeOnFail(server, 0)
		return
	}

	item := p.ItemList[bagIdx]
	if p.ItemDB == nil {
		p.sendTakeOnFail(server, 0)
		return
	}
	def := p.ItemDB.GetByIdx(int(item.WIndex))
	if def == nil {
		p.sendTakeOnFail(server, 0)
		return
	}

	if code := p.takeOnFailure(def, slot); code != 0 {
		p.sendTakeOnFail(server, code)
		return
	}

	oldItem := p.UseItems[slot]
	// 穿上首饰时清除"神秘未鉴定"标记（Delphi ObjBase.pas:17153-17155）。
	if isAccessoryStdMode(def.StdMode) && item.BtValue[8] != 0 {
		item.BtValue[8] = 0
	}

	p.ItemList = append(p.ItemList[:bagIdx], p.ItemList[bagIdx+1:]...)
	p.UseItems[slot] = item

	if oldItem != nil {
		p.ItemList = append(p.ItemList, oldItem)
	}

	p.RecalcAbilitys()
	p.updateAppearance()
	p.broadcastFeatureChanged(server)

	resp := protocol.MakeDefaultMsg(protocol.SMTakeOnOK, int32(slot), uint16(bagIdx), 0, 0)
	server.Send(p.Session.ID, resp, "")

	p.SendBagItemsFull(server)
	p.SendUseItemsFull(server)
	p.sendHealthSpell(server)
	p.SendAbility(server)
	p.sendWeightChanged(server)

	log.Logf(log.LevelInfo, "Items", "%s equipped %s to slot %d", p.Name, def.Name, slot)
}

// takeOnFailure 按穿戴规则返回失败原因，0 表示可穿戴。
func (p *PlayObject) takeOnFailure(def *ItemDef, slot int) int {
	if !validEquipSlot(def.StdMode, slot) {
		return 1
	}
	// Delphi CheckTakeOnItems (ObjBase.pas:22970-23260)：性别和佩戴需求。
	if def.StdMode == 10 && p.Gender != 0 || def.StdMode == 11 && p.Gender != 1 || !p.checkItemNeed(def) {
		return 2
	}
	newWeight := int(def.Weight)
	if oldItem := p.UseItems[slot]; oldItem != nil {
		if oldDef := p.ItemDB.GetByIdx(int(oldItem.WIndex)); oldDef != nil {
			if !p.canTakeOffItem(oldItem, oldDef) {
				return 4
			}
			newWeight -= int(oldDef.Weight)
		}
	}
	weight, limit := p.WAbil.WearWeight, p.WAbil.MaxWearWeight
	if slot == protocol.UWeapon || slot == protocol.URightHand {
		weight, limit = p.WAbil.HandWeight, p.WAbil.MaxHandWeight
	}
	if limit > 0 && int(weight)+newWeight > int(limit) {
		return 3
	}
	return 0
}

func (p *PlayObject) HandleTakeOffItem(msg SendMessage, server *netserver.TCPServer) {
	slot := msg.Param1

	// Delphi ClientTakeOffItems（ObjBase.pas:17228）：交易中禁止脱下。
	if p.Deal != nil {
		p.sendTakeOffFail(server)
		return
	}
	if slot < 0 || slot > 12 {
		p.sendTakeOffFail(server)
		return
	}
	if p.UseItems[slot] == nil {
		p.sendTakeOffFail(server)
		return
	}
	if len(p.ItemList) >= p.Engine.Config.GetMaxBagSlots() {
		p.sendTakeOffFail(server)
		return
	}

	item := p.UseItems[slot]
	if p.ItemDB != nil {
		if def := p.ItemDB.GetByIdx(int(item.WIndex)); def != nil && !p.canTakeOffItem(item, def) {
			p.sysMsg(server, "无法取下物品！！！")
			p.sendTakeOffFail(server)
			return
		}
	}
	p.UseItems[slot] = nil
	p.ItemList = append(p.ItemList, item)

	p.RecalcAbilitys()
	p.updateAppearance()
	p.broadcastFeatureChanged(server)

	resp := protocol.MakeDefaultMsg(protocol.SMTakeOffOK, int32(slot), 0, 0, 0)
	server.Send(p.Session.ID, resp, "")

	p.SendBagItemsFull(server)
	p.SendUseItemsFull(server)
	p.sendHealthSpell(server)
	p.SendAbility(server)
	p.sendWeightChanged(server)

	name := "?"
	if p.ItemDB != nil {
		if def := p.ItemDB.GetByIdx(int(item.WIndex)); def != nil {
			name = def.Name
		}
	}
	log.Logf(log.LevelInfo, "Items", "%s unequipped %s from slot %d", p.Name, name, slot)
}

func (p *PlayObject) HandleEatItem(msg SendMessage, server *netserver.TCPServer) {
	bagIdx := p.findBagItem(int32(msg.Param1))
	if bagIdx < 0 {
		p.sendEatFail(server)
		return
	}

	item := p.ItemList[bagIdx]
	if p.ItemDB == nil {
		p.sendEatFail(server)
		return
	}
	def := p.ItemDB.GetByIdx(int(item.WIndex))
	if def == nil {
		p.sendEatFail(server)
		return
	}

	// 快捷栏仅剩药包时，按服务端解包表校验后服用其中一瓶。
	if msg.Param2 != 0 {
		drug := p.ItemDB.GetByName(p.ItemDB.UnbindList[int(def.Shape)])
		if def.StdMode != 31 || !def.canUnpack() || drug == nil || drug.StdMode != 0 || drug.Idx != msg.Param2 || (drug.AC == 0 && drug.MAC == 0) || (p.envir != nil && p.envir.Flag.NoDrug) {
			p.sendEatFail(server)
			return
		}
		if !p.usePackItem(def, bagIdx, server) {
			p.sendEatFail(server)
			return
		}
		bagIdx = len(p.ItemList) - 1
		item, def = p.ItemList[bagIdx], drug
	}
	used, keepItem := false, false
	luaHandled := false
	if p.Engine != nil && p.Engine.Lua != nil {
		if handled, keep := p.Engine.Lua.OnUseItem(server, p, item, def); handled {
			luaHandled, used, keepItem = true, true, keep
		}
	}
	if !luaHandled {
		switch def.StdMode {
		case 0: // 药水（Delphi EatItems, ObjBase.pas:23324）：AC=HP, MAC=MP。
			// Delphi: NODRUG 地图禁止使用药水（MapFlag.boNODRUG）
			if p.envir != nil && p.envir.Flag.NoDrug {
				p.sysMsg(server, "这张地图禁止使用药品")
				p.sendEatFail(server)
				return
			}
			switch def.Shape {
			case 1:
				// 太阳水：即时回复（Delphi IncHealthSpell）
				if def.AC > 0 {
					hp := min(int(p.WAbil.HP)+int(def.AC), int(p.WAbil.MaxHP))
					p.WAbil.HP = uint16(hp)
					used = true
				}
				if def.MAC > 0 {
					mp := min(int(p.WAbil.MP)+int(def.MAC), int(p.WAbil.MaxMP))
					p.WAbil.MP = uint16(mp)
					used = true
				}
			case 2:
				// 解锁药（Delphi ObjBase.pas:23344-23348）：解除 Reserved&2
				// 与首饰封印（btValue[7]）的禁脱状态。
				p.UserUnLockDurg = true
				used = true
			default:
				// 金创药/魔法药：渐进回复（Delphi m_nIncHealth/m_nIncSpell）
				if def.AC > 0 {
					p.IncHealth += int(def.AC)
					used = true
				}
				if def.MAC > 0 {
					p.IncSpell += int(def.MAC)
					used = true
				}
			}
		case 1: // 食物（Delphi ObjBase.pas:23371-23379）：饥饿度 += DuraMax/10，上限 5000。
			p.HungerStatus += int(def.DuraMax) / 10
			if p.HungerStatus > 5000 {
				p.HungerStatus = 5000
			}
			p.sendMyStatus(server)
			used = true
		case 2: // 杂项按实际用途结算，传送石仅在传送成功后扣持久。
			switch def.Name {
			case "比奇传送石", "盟重回城石", "盟重传送石", "随机传送石":
				const duraPerUse = 1000
				if item.Dura < duraPerUse {
					p.sysMsg(server, "传送石剩余持久不足。")
					break
				}
				// 城镇落点来自 QFunction-0.txt 的 StdModeFunc17 和 StdModeFunc18。
				switch def.Name {
				case "比奇传送石":
					used = p.teleportToMap(server, "0", 327, 272)
				case "盟重回城石", "盟重传送石":
					used = p.teleportToMap(server, "3", 330, 330)
				default:
					used = p.teleportRandom(server)
				}
				if used {
					item.Dura -= duraPerUse
					keepItem = item.Dura > 0
				}
			case "修复神水":
				used = p.repairAllEquipment(def, item, server)
			case "召唤强化卷":
				used = p.upgradeSummonedPets(server)
			case "虎卫卷轴":
				used = p.recallTigerGuard(server)
			case "太阳水捆药绳", "雪霜捆药绳", "疗伤药捆药绳":
				used = p.packMedicine(server, def.AniCount, item)
				if used {
					bagIdx = p.findBagItem(item.MakeIndex)
					keepItem = item.Dura > 0
				}
			case "包子":
				used = true
			default:
				p.sysMsg(server, "此物品暂无法直接使用。")
			}
		case 3: // 特殊消耗品，按 Shape 分发。
			used = p.useSpecialItem(def, server)
		case 4: // 技能书（Delphi ReadBook, ObjBase.pas:23443）。
			used = p.readBook(def, server)
		case 31: // 打包物品：解包或触发 @StdModeFunc（ObjBase.pas:17394-17413）。
			if def.Shape == 0 && (def.AniCount == 31 || def.AniCount == 32 || def.AniCount >= 101 && def.AniCount <= 106) {
				used = p.useExpScroll(def.AniCount, server)
			} else {
				used = p.usePackItem(def, bagIdx, server)
				if used {
					return // usePackItem 已处理消耗与回包
				}
			}
		}
	}

	if !used {
		p.sendEatFail(server)
		return
	}

	// 可多次使用的物品保留原实例，让腰带继续引用它。
	if !keepItem {
		if idx := p.findBagItem(item.MakeIndex); idx >= 0 {
			p.ItemList = slices.Delete(p.ItemList, idx, idx+1)
		}
	}
	server.Send(p.Session.ID, protocol.MakeDefaultMsg(protocol.SMEatOK, item.MakeIndex, 0, 0, 0), "")
	if keepItem {
		p.sendDuraChange(server, item)
	} else {
		server.Send(p.Session.ID, protocol.MakeDefaultMsg(protocol.SMDelItem, item.MakeIndex, 0, 0, 0), "")
	}
	if def.StdMode == 0 {
		// 普通药水沿用渐进恢复，太阳水立即同步。只在最后一瓶用尽时拆同种药包。
		if def.Shape == 1 {
			p.sendHealthSpell(server)
		}
		if p.Engine != nil && !slices.ContainsFunc(p.ItemList, func(it *protocol.UserItem) bool { return it.WIndex == item.WIndex }) {
			for i, it := range p.ItemList {
				pack := p.ItemDB.GetByIdx(int(it.WIndex))
				if pack != nil && pack.StdMode == 31 && pack.canUnpack() && p.ItemDB.UnbindList[int(pack.Shape)] == def.Name {
					if p.usePackItem(pack, i, server) {
						return
					}
					break
				}
			}
		}
		p.recalcBagWeight()
		p.sendWeightChanged(server)
		return
	}
	p.RecalcAbilitys()
	p.sendHealthSpell(server)
	p.SendAbility(server)
	p.sendWeightChanged(server)

	log.Logf(log.LevelInfo, "Items", "%s used %s", p.Name, def.Name)
}

// useSpecialItem 处理 StdMode=3 的特殊消耗品（Delphi EatUseItems，
// ObjBase.pas:23518-23575）。
func (p *PlayObject) useSpecialItem(def *ItemDef, server *netserver.TCPServer) bool {
	switch def.Shape {
	case 1: // 地牢逃脱卷：传送至回城点（ObjBase.pas:23519-23524）。
		return p.teleportToHome(server)
	case 2: // 随机传送卷：当前地图随机位置。
		return p.teleportRandom(server)
	case 3: // 回城卷 PK 版（ObjBase.pas:23534-23545）：红名进红名监狱，否则回回城点。
		if p.PKLevel() >= 2 {
			cfg := p.Engine.Config
			return p.teleportToMap(server, cfg.GetRedHomeMap(), cfg.GetRedHomeX(), cfg.GetRedHomeY())
		}
		return p.teleportToHome(server)
	case 4: // 祝福油：Delphi WeaptonMakeLuck (ObjBase.pas:23621-23671)
		weapon := p.UseItems[protocol.UWeapon]
		if weapon == nil {
			p.sysMsg(server, "请先装备武器")
			return false
		}
		p.weaponMakeLuck(server, weapon)
		return true
	case 5: // 行会回城卷（ObjBase.pas:23550-23574）：需行会且本行会占领城堡。
		if p.GuildName == "" {
			p.sysMsg(server, "此处无法使用")
			return false
		}
		if !p.isCastleMember() || p.Engine.Castle == nil {
			p.sysMsg(server, "无效")
			return false
		}
		cc := p.Engine.Castle.Config
		return p.teleportToMap(server, cc.MapName, cc.PalaceX, cc.PalaceY)
	case 9: // 修理卷轴（Delphi RepairWeapon，ObjBase.pas:23673-23690）。
		weapon := p.UseItems[protocol.UWeapon]
		if weapon == nil {
			p.sysMsg(server, "请先装备武器")
			return false
		}
		if weapon.DuraMax <= weapon.Dura {
			p.sysMsg(server, "当前武器无需修复。")
			return false
		}
		weapon.DuraMax -= (weapon.DuraMax - weapon.Dura) / 30
		add := min(int(weapon.DuraMax-weapon.Dura), 5000)
		if add <= 0 {
			return false
		}
		weapon.Dura += uint16(add)
		p.sendDuraChange(server, weapon)
		p.sysMsg(server, "武器修复成功...")
		return true
	case 10: // 特修卷轴（Delphi SuperRepairWeapon，ObjBase.pas:23692-23700）。
		weapon := p.UseItems[protocol.UWeapon]
		if weapon == nil {
			p.sysMsg(server, "请先装备武器")
			return false
		}
		if weapon.Dura >= weapon.DuraMax {
			p.sysMsg(server, "当前武器无需修复。")
			return false
		}
		weapon.Dura = weapon.DuraMax
		p.sendDuraChange(server, weapon)
		p.sysMsg(server, "武器修复成功...")
		return true
	case 12: // 临时 Buff（神水/精酿）。
		if p.applyBuff(def) {
			return true
		}
		p.sysMsg(server, "此物品没有配置有效的增益时长。")
		return false
	}
	p.sysMsg(server, "此物品暂无法直接使用。")
	return false
}

// repairAllEquipment 修复神水（GEE StdMode=2 Shape=9）：修复身上所穿装备的持久。
// 修复点数 = 神水持久/100，每点对应 1000 持久单位（GEE 文档示例 10000 持久 → 100 点），
// 直接补满（特修，不降低持久上限），整瓶消耗；全身装备均无需修复时不消耗。
func (p *PlayObject) repairAllEquipment(def *ItemDef, item *protocol.UserItem, server *netserver.TCPServer) bool {
	points := int(item.Dura) / 100
	if points <= 0 && def != nil {
		points = int(def.DuraMax) / 100
	}
	if points <= 0 {
		points = 100
	}
	repair := points * 1000
	changed := false
	for slot := range 13 {
		it := p.UseItems[slot]
		if it == nil || it.DuraMax == 0 || it.Dura >= it.DuraMax {
			continue
		}
		add := min(int(it.DuraMax-it.Dura), repair)
		if add <= 0 {
			continue
		}
		it.Dura += uint16(add)
		p.sendDuraChange(server, it)
		changed = true
	}
	if !changed {
		p.sysMsg(server, "当前装备无需修复。")
		return false
	}
	p.RecalcAbilitys()
	p.updateAppearance()
	p.SendUseItemsFull(server)
	p.sysMsg(server, "修复神水修复了全身装备的持久。")
	return true
}

// useExpScroll 按 QFunction-0 的倍率和时长结算经验卷轴。
func (p *PlayObject) useExpScroll(scriptID byte, server *netserver.TCPServer) bool {
	now := time.Now().UnixMilli()
	if p.KillMonExpRate > 100 && (p.KillMonExpRateTick == 0 || p.KillMonExpRateTick > now) {
		p.sysMsg(server, "当前经验增益尚未结束，卷轴已保留。")
		return false
	}
	rate, hours := 130, 1
	switch scriptID {
	case 31:
		rate, hours = 200, 3
	case 32:
		rate, hours = 200, 6
	case 102:
		hours = 3
	case 103:
		hours = 5
	case 104:
		hours = 24
	case 105:
		rate, hours = 300, 3
	case 106:
		rate, hours = 300, 24
	}
	p.KillMonExpRate = rate
	p.KillMonExpRateTick = now + int64(time.Duration(hours)*time.Hour/time.Millisecond)
	p.saveExpScroll = true
	p.sysMsg(server, fmt.Sprintf("杀怪经验提升至%d%%，持续%d小时。", rate, hours))
	return true
}

// teleportToMap 传送至指定地图坐标（Delphi BaseObjectMove）。
func (p *PlayObject) teleportToMap(server *netserver.TCPServer, mapName string, x, y int) bool {
	if p.MapMgr != nil {
		if env := p.MapMgr.FindMap(mapName); env != nil && env.CanWalkEx(x, y, true) {
			return p.SpaceMove(server, env, x, y)
		}
	}
	p.sysMsg(server, "目的地当前无法传送。")
	return false
}

// teleportToHome 传送至回城点（回城卷/地牢逃脱卷，配置 game.homeMap/homeX/homeY，默认盟重安全区）。
func (p *PlayObject) teleportToHome(server *netserver.TCPServer) bool {
	if p.Engine != nil && p.Engine.Config != nil {
		cfg := p.Engine.Config
		return p.teleportToMap(server, cfg.GetHomeMap(), cfg.GetHomeX(), cfg.GetHomeY())
	}
	safeMap, safeX, safeY := GetSafeZonePoint()
	return p.teleportToMap(server, safeMap, safeX, safeY)
}

// teleportRandom 当前地图随机传送。
func (p *PlayObject) teleportRandom(server *netserver.TCPServer) bool {
	return p.teleportRandomTo(server, p.envir)
}

// teleportRandomTo 在允许随机传送时寻找目的地图的可通行落点。
func (p *PlayObject) teleportRandomTo(server *netserver.TCPServer, env *Environment) bool {
	if p.envir != nil && p.envir.Flag.NoRandomMove {
		p.sysMsg(server, "这张地图禁止随机传送。")
		return false
	}
	if env != nil {
		for range 50 {
			x, y := rand.Intn(env.Width), rand.Intn(env.Height)
			if (env != p.envir || x != p.CurrX || y != p.CurrY) && env.CanWalk(x, y) {
				return p.SpaceMove(server, env, x, y)
			}
		}
	}
	p.sysMsg(server, "没有可用的随机传送落点。")
	return false
}

// applyBuff 应用临时 Buff（StdMode=3, Shape=12）。
// AC、MAC 和 ACMax 分别增加生命上限、魔法上限和攻击速度。MACMax 为持续秒数。
func (p *PlayObject) applyBuff(def *ItemDef) bool {
	duration := int(def.MACMax)
	if duration <= 0 {
		return false
	}
	p.BuffDC = int(def.DC)
	p.BuffMC = int(def.MC)
	p.BuffSC = int(def.SC)
	p.BuffHP = int(def.AC)
	p.BuffMP = int(def.MAC)
	p.BuffHitSpeed = int(def.ACMax)
	p.BuffExpireTick = time.Now().UnixMilli() + int64(duration)*1000
	return true
}

const medicinePackCount = 6

// recalcBagWeight 单独更新消耗品变化后的负重。
func (p *PlayObject) recalcBagWeight() {
	// 当前背包重量（各物品定义重量之和）。
	var bagWeight int
	if p.ItemDB != nil {
		for _, item := range p.ItemList {
			if item == nil {
				continue
			}
			if def := p.ItemDB.GetByIdx(int(item.WIndex)); def != nil {
				bagWeight += int(def.Weight)
			}
		}
	}
	p.WAbil.Weight = uint16(min(65535, bagWeight))
}

// sendBagAddition 复用背包实例格式发送单件新增物品。
func (p *PlayObject) sendBagAddition(server *netserver.TCPServer, item *protocol.UserItem) {
	var buf [protocol.ItemInstanceSize]byte
	protocol.PutItemInstance(buf[:], item)
	server.Send(p.Session.ID, protocol.MakeDefaultMsg(protocol.SMAddItem, item.MakeIndex, 0, 0, 0), protocol.EncodeBuffer(buf[:]))
}

// canUnpack 区分普通解包、三种药包与脚本物品。
func (def *ItemDef) canUnpack() bool {
	return def.AniCount == 0 || (def.AniCount == 3 && def.Shape >= 111 && def.Shape <= 113)
}

// packMedicine 按 QFunction 的捆药规则将六件药品换成一包，成功后才扣绳的持久。
func (p *PlayObject) packMedicine(server *netserver.TCPServer, scriptID byte, rope *protocol.UserItem) bool {
	const duraPerPack = 1000
	if rope.Dura < duraPerPack {
		p.sysMsg(server, "捆药绳剩余持久不足。")
		return false
	}
	var packName string
	switch scriptID {
	case 14:
		packName = "强效太阳水包"
	case 15:
		packName = "万年雪霜包"
	case 16:
		packName = "疗伤药包"
	}
	pack := p.ItemDB.GetByName(packName)
	if pack == nil {
		p.sysMsg(server, "无法找到对应的药包。")
		return false
	}
	medicine := p.ItemDB.GetByName(p.ItemDB.UnbindList[int(pack.Shape)])
	if medicine == nil {
		p.sysMsg(server, "无法找到药包所需的药品。")
		return false
	}
	count := 0
	for _, item := range p.ItemList {
		if item.WIndex == uint16(medicine.Idx) {
			count++
		}
	}
	if count < medicinePackCount {
		p.sysMsg(server, "需要六份"+medicine.Name+"才能打包。")
		return false
	}
	remaining := medicinePackCount
	p.ItemList = slices.DeleteFunc(p.ItemList, func(item *protocol.UserItem) bool {
		if remaining == 0 || item.WIndex != uint16(medicine.Idx) {
			return false
		}
		remaining--
		server.Send(p.Session.ID, protocol.MakeDefaultMsg(protocol.SMDelItem, item.MakeIndex, 0, 0, 0), "")
		return true
	})
	added, _ := p.GiveItem(pack.Idx)
	p.sendBagAddition(server, added)
	rope.Dura -= duraPerPack
	return true
}

// usePackItem 处理 StdMode=31 打包物品（Delphi ObjBase.pas:17394-17413）。
// AniCount=0 或对应三种脚本药包：校验背包空位，消耗本物品，
// 按解包表（Shape→物品名）发 6 件（ObjBase.pas:17301-17336）。
// AniCount≠0：触发 NPC 脚本 @StdModeFunc<AniCount>（Delphi
// UseStdmodeFunItem，ObjBase.pas:17447-17455；Go 无 FunctionNPC，
// 改为扫描全部 NPC 脚本找同名 label，找不到则不消耗）。
// 成功时本函数自行消耗物品并回包，调用方不再走通用流程。
func (p *PlayObject) usePackItem(def *ItemDef, bagIdx int, server *netserver.TCPServer) bool {
	id := p.ItemList[bagIdx].MakeIndex
	if def.canUnpack() {
		medicine := p.ItemDB.GetByName(p.ItemDB.UnbindList[int(def.Shape)])
		if medicine == nil {
			p.sysMsg(server, "无法找到包内物品。")
			return false
		}
		maxBag := p.Engine.Config.GetMaxBagSlots()
		if len(p.ItemList)+medicinePackCount-1 > maxBag {
			p.sysMsg(server, "你不能携带更多的物品.")
			return false
		}
		p.ItemList = append(p.ItemList[:bagIdx], p.ItemList[bagIdx+1:]...)
		server.Send(p.Session.ID, protocol.MakeDefaultMsg(protocol.SMDelItem, id, 0, 0, 0), "")
		for range medicinePackCount {
			added, _ := p.GiveItem(medicine.Idx)
			p.sendBagAddition(server, added)
		}
	} else {
		label := fmt.Sprintf("StdModeFunc%d", def.AniCount)
		var target *NpcObject
		var script *NpcScript
		for _, npc := range p.Engine.Npcs {
			if s := npc.GetScript(); s != nil {
				if _, ok := s.Labels[label]; ok {
					target, script = npc, s
					break
				}
			}
		}
		if target == nil {
			return false
		}
		p.ItemList = append(p.ItemList[:bagIdx], p.ItemList[bagIdx+1:]...)
		server.Send(p.Session.ID, protocol.MakeDefaultMsg(protocol.SMDelItem, id, 0, 0, 0), "")
		script.Execute(label, p, target, server)
	}

	resp := protocol.MakeDefaultMsg(protocol.SMEatOK, id, 0, 0, 0)
	server.Send(p.Session.ID, resp, "")
	p.recalcBagWeight()
	p.sendWeightChanged(server)
	log.Logf(log.LevelInfo, "Items", "%s opened pack item %s", p.Name, def.Name)
	return true
}

// readBook 学习技能书（StdMode=4, Delphi ReadBook ObjBase.pas:23443）。
func (p *PlayObject) readBook(def *ItemDef, server *netserver.TCPServer) bool {
	if p.MagicDB == nil {
		return false
	}
	magic := p.MagicDB.GetByName(def.Name)
	if magic == nil {
		p.sysMsg(server, "这本技能书无法学习")
		return false
	}
	if magic.Job >= 0 && magic.Job != int(p.Job) {
		p.sysMsg(server, "职业不符，无法学习")
		return false
	}
	if magic.NeedL1 > 0 && int(p.WAbil.Level) < magic.NeedL1 {
		p.sysMsg(server, "等级不足，无法学习")
		return false
	}
	for _, pm := range p.LearnedMagics {
		if pm.MagID == magic.MagID {
			p.sysMsg(server, "已经学会了这个技能")
			return false
		}
	}
	p.LearnedMagics = append(p.LearnedMagics, &PlayerMagic{
		MagID: magic.MagID,
		Level: 0,
	})
	p.SendMyMagicFull(server)
	p.SendSpecialAttackFlags(server)
	log.Logf(log.LevelInfo, "Items", "%s learned magic %s (ID=%d)", p.Name, def.Name, magic.MagID)
	return true
}

// makeLong 按 Delphi MakeLong 的方式打包 lo/hi 属性区间（lo word | hi word<<16）。
func makeLong(lo, hi int) uint32 {
	return uint32(uint16(lo)) | uint32(uint16(hi))<<16
}

// levelFormula 对应 Delphi Round((Level / X) * Level)，使用浮点除法。
func levelFormula(level int, divisor float64) int {
	return int(math.Round(float64(level) / divisor * float64(level)))
}

// RecalcAbilitys 按职业、装备和临时状态重新结算角色属性。
func (p *PlayObject) RecalcAbilitys() {
	level := max(int(p.WAbil.Level), 1)

	p.HitSpeed = 0
	// 各职业基础属性，Delphi RecalcLevelAbilitys（ObjBase.pas:1880-1941），
	// 即注释中的旧版公式（无配置等效值）。
	switch p.Job {
	case 0: // 战士 (jWarr, :1921-1936)
		p.HitSpeed = 5
		p.WAbil.MaxHP = uint16(min(65535, 14+int(math.Round((float64(level)/4.0+4.5+float64(level)/20.0)*float64(level)))))
		p.WAbil.MaxMP = uint16(min(65535, 11+int(math.Round(float64(level)*3.5))))
		p.WAbil.MaxWeight = uint16(50 + levelFormula(level, 3))
		p.WAbil.MaxWearWeight = uint16(15 + levelFormula(level, 20))
		p.WAbil.MaxHandWeight = uint16(12 + levelFormula(level, 13))
		p.WAbil.DC = makeLong(max(level/5-1, 1), max(1, level/5))
		p.WAbil.MC = 0
		p.WAbil.SC = 0
		p.WAbil.AC = makeLong(0, level/7)
		p.WAbil.MAC = 0
	case 1: // 法师 (jWizard, :1904-1920)
		p.WAbil.MaxHP = uint16(min(65535, 14+int(math.Round((float64(level)/15.0+1.8)*float64(level)))))
		p.WAbil.MaxMP = uint16(min(65535, 13+int(math.Round((float64(level)/5.0+2.0)*2.2*float64(level)))))
		p.WAbil.MaxWeight = uint16(50 + levelFormula(level, 5))
		p.WAbil.MaxWearWeight = uint16(15 + levelFormula(level, 100))
		p.WAbil.MaxHandWeight = uint16(12 + levelFormula(level, 90))
		n := level / 7
		p.WAbil.DC = makeLong(max(n-1, 0), max(1, n))
		p.WAbil.MC = makeLong(max(n-1, 0), max(1, n))
		p.WAbil.SC = 0
		p.WAbil.AC = 0
		p.WAbil.MAC = 0
	default: // 道士 (jTaos, :1883-1903)
		p.WAbil.MaxHP = uint16(min(65535, 14+int(math.Round((float64(level)/6.0+2.5)*float64(level)))))
		p.WAbil.MaxMP = uint16(min(65535, 13+int(math.Round(float64(level)/8.0*2.2*float64(level)))))
		p.WAbil.MaxWeight = uint16(50 + levelFormula(level, 4))
		p.WAbil.MaxWearWeight = uint16(15 + levelFormula(level, 50))
		p.WAbil.MaxHandWeight = uint16(12 + levelFormula(level, 42))
		n := level / 7
		p.WAbil.DC = makeLong(max(n-1, 0), max(1, n))
		p.WAbil.MC = 0
		p.WAbil.SC = makeLong(max(n-1, 0), max(1, n))
		p.WAbil.AC = 0
		n = int(math.Round(float64(level) / 6.0))
		p.WAbil.MAC = makeLong(n/2, n+1)
	}

	// 命中/敏捷基础值（ObjBase.pas:18563-18566；DEFHIT=5, DEFSPEED=15，
	// 道士天生 +3 敏捷）。
	p.HitPoint = 5
	p.SpeedPoint = 15
	if p.Job == 2 {
		p.SpeedPoint += 3
	}

	p.recalcBagWeight()

	if p.ItemDB != nil {
		// 重置特殊属性。
		p.Luck = 0
		p.AntiPoison = 0
		p.PoisonRecover = 0
		p.HealthRecover = 0
		p.SpellRecover = 0
		p.AntiMagic = 0

		for i := range 13 {
			if p.UseItems[i] == nil {
				continue
			}
			item := p.UseItems[i]
			// Delphi: 耐久为 0 的装备不提供属性 (ObjBase.pas:22478-22516)
			if item.Dura <= 0 {
				continue
			}
			def := p.ItemDB.GetByIdx(int(item.WIndex))
			if def == nil {
				continue
			}
			// 基础五维。
			p.WAbil.AC += uint32(def.AC) | uint32(def.ACMax)<<16
			p.WAbil.MAC += uint32(def.MAC) | uint32(def.MACMax)<<16
			p.WAbil.DC += uint32(def.DC) | uint32(def.DCMax)<<16
			p.WAbil.MC += uint32(def.MC) | uint32(def.MCMax)<<16
			p.WAbil.SC += uint32(def.SC) | uint32(def.SCMax)<<16

			// 小极品同时提高该项属性的上下限，和基础属性一同结算。
			dc, mc, sc := protocol.LootBonusStats(item.LootBonus)
			p.WAbil.DC += makeLong(dc, dc)
			p.WAbil.MC += makeLong(mc, mc)
			p.WAbil.SC += makeLong(sc, sc)

			// Delphi ApplyItemParameters (ItmUnit.pas:556): 按 StdMode 映射特殊属性。
			switch def.StdMode {
			case 5, 6: // 武器
				p.HitPoint += int(def.ACMax)
				if def.MACMax > 10 {
					p.HitSpeed += int(def.MACMax)
				} else {
					p.HitSpeed -= int(def.MACMax)
				}
				p.Luck += int(def.AC)
				// Delphi: BtValue[3]=祝福, BtValue[4]=诅咒 (ItmUnit.pas:569-570)
				p.Luck += int(item.BtValue[3])
				p.Luck -= int(item.BtValue[4])
				// BtValue[10]: 升级结果加成。
				switch {
				case item.BtValue[10] >= 10 && item.BtValue[10] <= 12:
					v := uint32(item.BtValue[10] - 9)
					p.WAbil.DC += v | v<<16
				case item.BtValue[10] >= 20 && item.BtValue[10] <= 22:
					v := uint32(item.BtValue[10] - 19)
					p.WAbil.MC += v | v<<16
				case item.BtValue[10] >= 30 && item.BtValue[10] <= 32:
					v := uint32(item.BtValue[10] - 29)
					p.WAbil.SC += v | v<<16
				}
				// BtValue[0..2]: 升级点数。
				if item.BtValue[0] > 0 {
					p.WAbil.DC += uint32(item.BtValue[0]) | uint32(item.BtValue[0])<<16
				}
				if item.BtValue[1] > 0 {
					p.WAbil.MC += uint32(item.BtValue[1]) | uint32(item.BtValue[1])<<16
				}
				if item.BtValue[2] > 0 {
					p.WAbil.SC += uint32(item.BtValue[2]) | uint32(item.BtValue[2])<<16
				}
				// BtValue[12]: 诅咒惩罚（每级 -5% DC）。
				if item.BtValue[12] > 0 {
					penalty := int(item.BtValue[12]) * 5
					dcMin := int(p.WAbil.DC & 0xFFFF)
					dcMax := int(p.WAbil.DC >> 16)
					dcMin = dcMin * (100 - penalty) / 100
					dcMax = dcMax * (100 - penalty) / 100
					p.WAbil.DC = uint32(dcMin) | uint32(dcMax)<<16
				}
			case 10, 11: // 衣服
				if def.Source > 0 {
					p.Luck += int(def.Source)
				} else if def.Source < 0 {
					p.Luck += int(def.Source)
				}
				// BtValue[0..4]: 随机加成 AC/MAC/DC/MC/SC。
				p.WAbil.AC += uint32(item.BtValue[0]) | uint32(item.BtValue[0])<<16
				p.WAbil.MAC += uint32(item.BtValue[1]) | uint32(item.BtValue[1])<<16
				p.WAbil.DC += uint32(item.BtValue[2]) | uint32(item.BtValue[2])<<16
				p.WAbil.MC += uint32(item.BtValue[3]) | uint32(item.BtValue[3])<<16
				p.WAbil.SC += uint32(item.BtValue[4]) | uint32(item.BtValue[4])<<16
			case 19: // 项链（抗魔）
				p.AntiMagic += int(def.ACMax)
				p.Luck += int(def.MACMax)
			case 20, 24: // 项链（命中+敏捷）
				p.HitPoint += int(def.ACMax)
				p.SpeedPoint += int(def.MACMax)
			case 21, 54, 64: // 项链（恢复）
				p.HealthRecover += int(def.ACMax)
				p.SpellRecover += int(def.MACMax)
				p.HitSpeed += int(def.AC)
				p.HitSpeed -= int(def.MAC)
			case 22, 23: // 戒指（抗毒）
				p.AntiPoison += int(def.ACMax)
				p.PoisonRecover += int(def.MACMax)
				if def.StdMode == 23 {
					// 狂风戒指等 23 类戒指用 AC/MAC 表示攻速加减（ItmUnit.pas:659-666）。
					p.HitSpeed += int(def.AC) - int(def.MAC)
				}
			case 62: // 腰带（负重）
				p.WAbil.MaxHandWeight += uint16(def.ACMax)
				p.WAbil.MaxWeight += uint16(def.MAC)
				p.WAbil.MaxWearWeight += uint16(def.MACMax)
			case 63: // 宝石（HP/MP）
				p.WAbil.MaxHP += uint16(def.AC)
				p.WAbil.MaxMP += uint16(def.ACMax)
			}

			// 饰品 BtValue[0..4] 随机加成（StdMode 15,19-26,51-54,62-64）。
			if def.StdMode >= 15 && def.StdMode <= 26 || def.StdMode >= 51 && def.StdMode <= 64 {
				if def.StdMode != 62 && def.StdMode != 63 {
					p.WAbil.AC += uint32(item.BtValue[0]) | uint32(item.BtValue[0])<<16
					p.WAbil.MAC += uint32(item.BtValue[1]) | uint32(item.BtValue[1])<<16
					p.WAbil.DC += uint32(item.BtValue[2]) | uint32(item.BtValue[2])<<16
					p.WAbil.MC += uint32(item.BtValue[3]) | uint32(item.BtValue[3])<<16
					p.WAbil.SC += uint32(item.BtValue[4]) | uint32(item.BtValue[4])<<16
				}
			}
		}

		var wearWeight, handWeight uint16
		for i := range 13 {
			if p.UseItems[i] == nil {
				continue
			}
			def := p.ItemDB.GetByIdx(int(p.UseItems[i].WIndex))
			if def == nil {
				continue
			}
			if i == protocol.UWeapon || i == protocol.URightHand {
				handWeight += uint16(def.Weight)
			} else {
				wearWeight += uint16(def.Weight)
			}
		}
		p.WAbil.WearWeight = wearWeight
		p.WAbil.HandWeight = handWeight

		p.checkSetBonuses()

		if p.HasMuscle {
			p.WAbil.MaxWeight *= 2
			p.WAbil.MaxWearWeight *= 2
			p.WAbil.MaxHandWeight *= 2
		}
	}

	// 临时 Buff 加成（StdMode 3, Shape 12 神水/精酿）。
	if p.BuffExpireTick > 0 && time.Now().UnixMilli() < p.BuffExpireTick {
		if p.BuffDC > 0 {
			v := uint32(p.BuffDC)
			p.WAbil.DC += v | v<<16
		}
		if p.BuffMC > 0 {
			v := uint32(p.BuffMC)
			p.WAbil.MC += v | v<<16
		}
		if p.BuffSC > 0 {
			v := uint32(p.BuffSC)
			p.WAbil.SC += v | v<<16
		}
		if p.BuffHP > 0 {
			p.WAbil.MaxHP = uint16(min(65535, int(p.WAbil.MaxHP)+p.BuffHP))
		}
		if p.BuffMP > 0 {
			p.WAbil.MaxMP = uint16(min(65535, int(p.WAbil.MaxMP)+p.BuffMP))
		}
		p.HitSpeed += p.BuffHitSpeed
	} else if p.BuffExpireTick > 0 {
		p.BuffExpireTick = 0
		p.BuffDC, p.BuffMC, p.BuffSC = 0, 0, 0
		p.BuffHP, p.BuffMP, p.BuffHitSpeed = 0, 0, 0
	}

	// Delphi: STATE_DEFENCEUP/STATE_MAGDEFENCEUP 状态加成 (ObjBase.pas:3418-3421)
	if p.StatusTimeArr[STATE_DEFENCEUP] > 0 {
		bonus := uint32(2 + int(p.WAbil.Level)/7)
		p.WAbil.AC += bonus << 16
	}
	if p.StatusTimeArr[STATE_MAGDEFENCEUP] > 0 {
		bonus := uint32(2 + int(p.WAbil.Level)/7)
		p.WAbil.MAC += bonus << 16
	}

	// 背包负重上限放大 10 倍（本服玩法调整，按最终值计算并封顶 uint16）。
	p.WAbil.MaxWeight = uint16(min(65535, int(p.WAbil.MaxWeight)*10))

	if p.WAbil.HP > p.WAbil.MaxHP {
		p.WAbil.HP = p.WAbil.MaxHP
	}
	if p.WAbil.MP > p.WAbil.MaxMP {
		p.WAbil.MP = p.WAbil.MaxMP
	}

	p.CheckSpecialItemEffects()
	p.recalcEquipmentMagics()
	p.calcSkillCombatStats()
}

// calcSkillCombatStats 在装备属性上叠加剑术准确和攻击加成（ObjBase.pas:18588-18605）。
func (p *PlayObject) calcSkillCombatStats() {
	p.HitPlus = 0
	p.HitDouble = 0

	if pm := p.findMagic(3); pm != nil {
		p.HitPoint += 3 * pm.Level
	}
	if pm := p.findMagic(7); pm != nil {
		p.HitPoint += pm.Level
		p.HitPlus = 5 + pm.Level
	}
	if pm := p.findMagic(26); pm != nil && p.MagicDB != nil {
		if def := p.MagicDB.GetByID(26); def != nil {
			p.HitDouble = def.Power + pm.Level*(def.MaxPower-def.Power)/3
		}
	}
	if pm := p.findMagic(38); pm != nil && p.MagicDB != nil {
		if def := p.MagicDB.GetByID(38); def != nil {
			v := def.Power + pm.Level*(def.MaxPower-def.Power)/3
			if v > p.HitDouble {
				p.HitDouble = v
			}
		}
	}

	// 初始化 PowerHit 蓄力计数器
	if p.findMagic(7) != nil && p.PowerHitCount <= 0 {
		maxCycle := 7
		if pm := p.findMagic(7); pm != nil {
			maxCycle = 7 - pm.Level
		}
		if maxCycle < 1 {
			maxCycle = 1
		}
		p.PowerHitCount = rand.Intn(maxCycle) + 1
	}
}

// 十周年客户端 Hum.wil 只有 24 组人物外形（衣服 Shape 0-11），
// Weapon.wil 只有 76 组武器外形（武器 Shape 0-37）。部分自定义装备
// 的 Shape 超出范围，会导致人物裸体或武器消失，这里回退到可用外形。
var customArmorShapeFallback = map[byte]byte{
	100: 6, // 赤魔甲 → 天魔神甲/圣战宝甲
	101: 6, // 绿魔甲
	102: 6, // 青魔甲
	105: 7, // 鹤羽圣衣 → 法神披风/霓裳羽衣
	106: 6, // 灵晶甲胄
	107: 6, // 黑虎甲胄
	108: 7, // 莲盛魔衣
	109: 6, // 监视者铠甲
}

var customWeaponShapeFallback = map[byte]byte{
	101: 30, // 魔血剑 → 血剑/赤血魔剑
	102: 25, // 龙血剑 → 龙纹剑
	103: 32, // 神血枪 → 怒斩
	105: 7,  // 黑虎斧 → 修罗/罗刹
	106: 28, // 火莲杖 → 骨玉权杖
	107: 33, // 鹤羽扇 → 逍遥扇
	108: 30, // 炎狱血剑 → 血剑/赤血魔剑
	114: 28, // 紫金嗜魂法杖 → 骨玉权杖
	115: 33, // 赤金逍遥扇 → 逍遥扇
	119: 26, // 黄金屠龙 → 屠龙
}

func normalizeArmorShape(shape byte) byte {
	if shape <= 11 {
		return shape
	}
	if mapped, ok := customArmorShapeFallback[shape]; ok {
		return mapped
	}
	return 6
}

func normalizeWeaponShape(shape byte) byte {
	if shape <= 37 {
		return shape
	}
	if mapped, ok := customWeaponShapeFallback[shape]; ok {
		return mapped
	}
	return 2
}

func (p *PlayObject) updateAppearance() {
	// 性别位无条件折叠进外观字节：裸体女=1（Hum.wil 奇数块为女体）。
	// Delphi: nDress/nWeapon := 0 后在 if 外执行 Inc(…, m_btGender)（ObjBase.pas:20010,20021）
	p.DressLook = p.Gender
	p.WeaponLook = p.Gender
	if p.ItemDB == nil {
		return
	}
	if p.UseItems[protocol.UDress] != nil {
		def := p.ItemDB.GetByIdx(int(p.UseItems[protocol.UDress].WIndex))
		if def != nil {
			p.DressLook = normalizeArmorShape(def.Shape)*2 + p.Gender
		}
	}
	if p.UseItems[protocol.UWeapon] != nil {
		def := p.ItemDB.GetByIdx(int(p.UseItems[protocol.UWeapon].WIndex))
		if def != nil {
			p.WeaponLook = normalizeWeaponShape(def.Shape)*2 + p.Gender
		}
	}
}

// getEquipSlot 将物品 StdMode 映射到主装备槽位
// （ClFunc.pas:618-634）。双槽位物品（戒指/手镯）返回左侧槽位；
// validEquipSlot 接受左右任一侧。
func getEquipSlot(stdMode byte) int {
	switch stdMode {
	case 5, 6:
		return protocol.UWeapon
	case 10, 11:
		return protocol.UDress
	case 15, 16:
		return protocol.UHelmet
	case 19, 20, 21:
		return protocol.UNecklace
	case 22, 23:
		return protocol.URingL
	case 24, 26:
		return protocol.UArmRingL
	case 28, 29, 30:
		return protocol.URightHand
	case 25, 51:
		return protocol.UBujuk
	case 52, 62:
		return protocol.UBoots
	case 53, 55, 57, 59, 63: // 53/63 宝石，55/57 宝玉，59 神珠
		return protocol.UCharm
	case 54, 64:
		return protocol.UBelt
	}
	return -1
}

// checkItemsNeed 行会/城堡类装备需求复查（Delphi CheckItemsNeed，
// ObjBase.pas:25985+）：仅 Need 6/7/60/70 会在装备后失效。
func (p *PlayObject) checkItemsNeed(def *ItemDef) bool {
	switch def.Need {
	case 6:
		return p.GuildName != ""
	case 60:
		return p.GuildName != "" && p.isGuildMaster()
	case 7:
		return p.GuildName != "" && p.isCastleMember()
	case 70:
		return p.GuildName != "" && p.isCastleMember() && p.isGuildMaster()
	}
	return true
}

// checkAutoTakeOff 需求不满足的装备自动脱下（Delphi ObjBase.pas:6622-6666）：
// 脱入背包，背包满则落地。行会/城堡状态变化后调用。
func (p *PlayObject) checkAutoTakeOff(server *netserver.TCPServer) {
	if p.ItemDB == nil {
		return
	}
	changed := false
	for i := range 13 {
		it := p.UseItems[i]
		if it == nil {
			continue
		}
		def := p.ItemDB.GetByIdx(int(it.WIndex))
		if def == nil {
			p.UseItems[i] = nil
			changed = true
			continue
		}
		if p.checkItemsNeed(def) {
			continue
		}
		if len(p.ItemList) < p.Engine.Config.GetMaxBagSlots() {
			p.ItemList = append(p.ItemList, it)
		} else if p.envir != nil {
			p.dropItemToGround(it, server, time.Now().UnixMilli())
		} else {
			continue
		}
		p.UseItems[i] = nil
		changed = true
	}
	if changed {
		p.RecalcAbilitys()
		p.updateAppearance()
		p.SendUseItemsFull(server)
		p.SendBagItemsFull(server)
		p.sendWeightChanged(server)
	}
}

// isGuildMaster 判断玩家是否行会掌门（Go 行会职务为字符串，
// 兼容 "master" 与 "掌门人" 两种取值）。
func (p *PlayObject) isGuildMaster() bool {
	return p.GuildRank == "master" || p.GuildRank == "掌门人"
}

// isCastleMember 判断玩家是否占领城堡行会的成员
// （Delphi g_CastleManager.IsCastleMember，Castle.pas:762）。
func (p *PlayObject) isCastleMember() bool {
	return p.Engine != nil && p.Engine.Castle != nil &&
		p.Engine.Castle.OwnerGuild != "" && p.Engine.Castle.OwnerGuild == p.GuildName
}

// checkItemNeed 装备需求全分支（Delphi CheckTakeOnItems 的 Need case，
// ObjBase.pas:23001-23260）。NeedLevel 打包约定：LoWord=条件1、HiWord=条件2。
// 会员系（8/81/82）依赖的会员系统未实装，按需求不满足处理。
func (p *PlayObject) checkItemNeed(def *ItemDef) bool {
	nl := def.NeedLevel
	lo := int(nl & 0xFFFF)
	hi := int(nl >> 16)
	switch def.Need {
	case 0:
		return int(p.WAbil.Level) >= int(nl)
	case 1:
		return int(p.WAbil.DC>>16) >= int(nl)
	case 2:
		return int(p.WAbil.MC>>16) >= int(nl)
	case 3:
		return int(p.WAbil.SC>>16) >= int(nl)
	case 4: // 转生等级
		return p.ReNewLevel >= int(nl)
	case 5: // 声望（Delphi m_btCreditPoint）
		return p.CreditPoint >= int(nl)
	case 6: // 已加入行会
		return p.GuildName != ""
	case 7: // 沙城成员（行会占领城堡）
		return p.GuildName != "" && p.isCastleMember()
	case 8, 81, 82: // 会员系：会员系统未实装
		return false
	case 10:
		return int(p.Job) == lo && int(p.WAbil.Level) >= hi
	case 11:
		return int(p.Job) == lo && int(p.WAbil.DC>>16) >= hi
	case 12:
		return int(p.Job) == lo && int(p.WAbil.MC>>16) >= hi
	case 13:
		return int(p.Job) == lo && int(p.WAbil.SC>>16) >= hi
	case 40:
		return p.ReNewLevel >= lo && int(p.WAbil.Level) >= hi
	case 41:
		return p.ReNewLevel >= lo && int(p.WAbil.DC>>16) >= hi
	case 42:
		return p.ReNewLevel >= lo && int(p.WAbil.MC>>16) >= hi
	case 43:
		return p.ReNewLevel >= lo && int(p.WAbil.SC>>16) >= hi
	case 44:
		return p.ReNewLevel >= lo && p.CreditPoint >= hi
	case 60: // 行会掌门
		return p.GuildName != "" && p.isGuildMaster()
	case 70: // 沙城掌门 + 等级
		return p.GuildName != "" && p.isCastleMember() && p.isGuildMaster() &&
			int(p.WAbil.Level) >= int(nl)
	default:
		// GEEM2 库存在 Need=200（宝玉类）等 Delphi 无对应分支的取值；
		// 兼容现有内容：NeedLevel=0 视为无需求，否则按等级判定。
		if nl == 0 {
			return true
		}
		return int(p.WAbil.Level) >= int(nl)
	}
}

// isAccessoryStdMode 首饰类 StdMode 集合（封印标记 btValue[7] 生效范围，
// ObjBase.pas:17123-17131）。
func isAccessoryStdMode(stdMode byte) bool {
	switch stdMode {
	case 15, 19, 20, 21, 22, 23, 24, 26:
		return true
	}
	return false
}

// canTakeOffItem 四道禁脱校验（Delphi ObjBase.pas:17119-17151/17237-17263）：
// ① 首饰封印 btValue[7]≠0；② Reserved&2 禁脱（①②可被解锁药绕过）；
// ③ Reserved&4 永久禁脱；④ 禁脱列表。
func (p *PlayObject) canTakeOffItem(item *protocol.UserItem, def *ItemDef) bool {
	if isAccessoryStdMode(def.StdMode) && !p.UserUnLockDurg && item.BtValue[7] != 0 {
		return false
	}
	if !p.UserUnLockDurg && def.Reserved&2 != 0 {
		return false
	}
	if def.Reserved&4 != 0 {
		return false
	}
	if p.ItemDB != nil && p.ItemDB.InDisableTakeOffList(item.WIndex) {
		return false
	}
	return true
}

// validEquipSlot 判断 slot 是否为 stdMode 的合法装备目标，
// 双槽位物品允许左右任一侧（FState:3300-3318）。
func validEquipSlot(stdMode byte, slot int) bool {
	switch stdMode {
	case 22, 23:
		return slot == protocol.URingL || slot == protocol.URingR
	case 24, 26:
		return slot == protocol.UArmRingL || slot == protocol.UArmRingR
	case 25:
		return slot == protocol.UArmRingL || slot == protocol.UBujuk
	}
	return getEquipSlot(stdMode) == slot
}

func (p *PlayObject) sendTakeOnFail(server *netserver.TCPServer, code int) {
	resp := protocol.MakeDefaultMsg(protocol.SMTakeOnFail, int32(code), 0, 0, 0)
	server.Send(p.Session.ID, resp, "")
	// 客户端采用乐观装备策略；全量刷新用于恢复权威的背包/装备状态
	//（SMBagItems/SMSendUseItems 处理逻辑）。
	p.SendBagItemsFull(server)
	p.SendUseItemsFull(server)
}

func (p *PlayObject) sendTakeOffFail(server *netserver.TCPServer) {
	resp := protocol.MakeDefaultMsg(protocol.SMTakeOffFail, 0, 0, 0, 0)
	server.Send(p.Session.ID, resp, "")
	p.SendBagItemsFull(server)
	p.SendUseItemsFull(server)
}

// sendMyStatus 发送饥饿状态（Delphi RefMyStatus，ObjBase.pas:6193-6196）。
func (p *PlayObject) sendMyStatus(server *netserver.TCPServer) {
	resp := protocol.MakeDefaultMsg(protocol.SMMyStatus, 0, uint16(p.HungerStatus), 0, 0)
	server.Send(p.Session.ID, resp, "")
}

func (p *PlayObject) sendEatFail(server *netserver.TCPServer) {
	resp := protocol.MakeDefaultMsg(protocol.SMEatFail, 0, 0, 0, 0)
	server.Send(p.Session.ID, resp, "")

}

func (p *PlayObject) CheckSpecialItemEffects() {
	hadFlame, hadRecovery := p.HasFlame, p.HasRecovery
	p.HasParalysis = false
	p.HasRevival = false
	p.HasTeleport = false
	p.HasProbe = false
	p.HasFlame = false
	p.HasRecovery = false
	p.HasAngry = false
	p.HasMagicShield = false
	p.HasMuscle = false
	p.HasUnParalysis = false
	p.HasSuperman = false
	p.HasUnMagicShield = false
	p.HasUnRevival = false
	p.HasGuildMove = false
	p.HasNoDropItem = false
	p.HasNoDropUseItem = false

	if p.ItemDB == nil {
		return
	}
	// Delphi（ObjBase.pas:2960-3060/3134-3310）同时按 AniCount 与
	// Shape 两套编码识别特效。
	applyCode := func(code byte) {
		switch code {
		case 112:
			p.HasTeleport = true
		case 113:
			p.HasParalysis = true
		case 114:
			p.HasRevival = true
		case 115:
			p.HasFlame = true
		case 116:
			p.HasRecovery = true
		case 117, 170:
			p.HasAngry = true
		case 118:
			p.HasMagicShield = true
		case 119:
			p.HasMuscle = true
		case 121:
			p.HasProbe = true
		case 139:
			p.HasUnParalysis = true
		case 140:
			p.HasSuperman = true
		case 143:
			p.HasUnMagicShield = true
		case 144:
			p.HasUnRevival = true
		case 145:
			p.HasGuildMove = true
		case 171:
			p.HasNoDropItem = true
		case 172:
			p.HasNoDropUseItem = true
		}
	}
	for i := range 13 {
		if p.UseItems[i] == nil {
			continue
		}
		def := p.ItemDB.GetByIdx(int(p.UseItems[i].WIndex))
		if def == nil {
			continue
		}
		applyCode(def.AniCount)
		applyCode(def.Shape)
	}

	p.applyRingSkills(hadFlame, hadRecovery)
}

// applyRingSkills 按 Delphi AddItemSkill/DelItemSkill 逻辑：
// 火焰和恢复戒指授予对应技能，失去装备效果时只收回跨职业技能。
func (p *PlayObject) applyRingSkills(hadFlame, hadRecovery bool) {
	const skillFireBall = 1
	const skillHealing = 2

	if p.HasFlame {
		if p.findMagic(skillFireBall) == nil {
			p.learnMagic(skillFireBall, 1, 0)
			p.equipmentSkillsChanged = true
		}
	} else if hadFlame && p.Job != 1 && p.findMagic(skillFireBall) != nil {
		p.removeMagic(skillFireBall)
		p.equipmentSkillsChanged = true
	}

	if p.HasRecovery {
		if p.findMagic(skillHealing) == nil {
			p.learnMagic(skillHealing, 1, 0)
			p.equipmentSkillsChanged = true
		}
	} else if hadRecovery && p.Job != 2 && p.findMagic(skillHealing) != nil {
		p.removeMagic(skillHealing)
		p.equipmentSkillsChanged = true
	}
}

// checkSetBonuses 对应 Delphi RecalcAbilitys 的套装判定（ObjBase.pas:3240-3358、3465-3512）：
// 按装备槽位与 Shape 识别，不按物品名；耐久为 0 的装备不参与。
// 只实现当前客户端资源存在的记忆/魔血/虹魔/祈祷四套；
// 老版本其余七套（力量/神秘/技巧/平凡/清心/道不/五行，Shape 200-218）在十周年客户端资源中无对应装备，已移除。
func (p *PlayObject) checkSetBonuses() {
	var (
		recallNeck, recallRing, recallArm, recallHelm bool
		moXieNeck, moXieRing, moXieArm                bool
		hongMoNeck, hongMoRing, hongMoArm             bool
		spiritNeck, spiritRing, spiritArm, spiritHelm bool
	)
	moXieAmount, hongMoAmount := 0, 0

	for _, slot := range []int{
		protocol.UNecklace, protocol.URingL, protocol.URingR,
		protocol.UArmRingL, protocol.UArmRingR, protocol.UHelmet,
	} {
		item := p.UseItems[slot]
		if item == nil || item.Dura <= 0 {
			continue
		}
		def := p.ItemDB.GetByIdx(int(item.WIndex))
		if def == nil {
			continue
		}
		switch slot {
		case protocol.UNecklace:
			switch def.Shape {
			case 123:
				recallNeck = true
			case 127:
				spiritNeck = true
			case 135:
				moXieNeck = true
				moXieAmount += int(def.AniCount)
			case 138:
				hongMoNeck = true
				hongMoAmount += int(def.AniCount)
			}
		case protocol.URingL, protocol.URingR:
			switch def.Shape {
			case 122:
				recallRing = true
			case 128:
				spiritRing = true
			case 133:
				moXieRing = true
				moXieAmount += int(def.AniCount)
			case 136:
				hongMoRing = true
				hongMoAmount += int(def.AniCount)
			}
		case protocol.UArmRingL, protocol.UArmRingR:
			switch def.Shape {
			case 124:
				recallArm = true
			case 126:
				spiritArm = true
			case 134:
				moXieArm = true
				moXieAmount += int(def.AniCount)
			case 137:
				hongMoArm = true
				hongMoAmount += int(def.AniCount)
			}
		case protocol.UHelmet:
			switch def.Shape {
			case 125:
				recallHelm = true
			case 129:
				spiritHelm = true
			}
		}
	}

	// 记忆套(4件)：允许行会传送（Delphi m_boRecallSuite → @recall 命令）
	p.HasRecallSuite = recallNeck && recallRing && recallArm && recallHelm

	// 魔血套：每件按 AniCount 把 MP 转 HP，集齐 3 件再 +50（Delphi m_nMoXieSuite）
	if moXieNeck && moXieRing && moXieArm {
		moXieAmount += 50
	}
	if moXieAmount > 0 {
		if int(p.WAbil.MaxMP) <= moXieAmount {
			moXieAmount = int(p.WAbil.MaxMP) - 1
		}
		if moXieAmount > 0 {
			p.WAbil.MaxMP -= uint16(moXieAmount)
			p.WAbil.MaxHP = uint16(min(65535, int(p.WAbil.MaxHP)+moXieAmount))
		}
	}

	// 虹魔套：每件按 AniCount 吸血（Delphi m_nHongMoSuite），集齐 3 件命中 +2
	p.HongMoSuite = hongMoAmount
	if hongMoNeck && hongMoRing && hongMoArm {
		p.HitPoint += 2
	}

	// 祈祷套(4件)：DC +2/+7，攻速 +2（Delphi m_bopirit）
	p.SpiritSuite = spiritNeck && spiritRing && spiritArm && spiritHelm
	if p.SpiritSuite {
		p.WAbil.DC += 2 | 7<<16
		p.HitSpeed += 2
	}
}

// processSpiritSuite 对应 Delphi TPlayObject.ProcessSpiritSuite（ObjBase.pas:7109-7140）：
// 开启祈祷叛变配置且祈祷套 4 件生效时，清空 4 件祈祷装备并重算属性，
// 设置全服宝宝叛变到期时间，同时广播系统消息。
func (p *PlayObject) processSpiritSuite(server *netserver.TCPServer) {
	if p.Engine == nil || p.Engine.Config == nil || !p.Engine.Config.GetSpiritMutiny() || !p.SpiritSuite {
		return
	}
	p.SpiritSuite = false
	for i := range p.UseItems {
		item := p.UseItems[i]
		if item == nil || item.WIndex == 0 || p.ItemDB == nil {
			continue
		}
		def := p.ItemDB.GetByIdx(int(item.WIndex))
		if def == nil {
			continue
		}
		if def.Shape == 126 || def.Shape == 127 || def.Shape == 128 || def.Shape == 129 {
			p.UseItems[i] = nil
			if server != nil && p.Session != nil {
				server.Send(p.Session.ID, protocol.MakeDefaultMsg(protocol.SMDelItem, item.MakeIndex, 0, 0, 0), "")
			}
		}
	}
	p.RecalcAbilitys()
	if server != nil && p.Session != nil {
		p.SendUseItemsFull(server)
		p.sendHealthSpell(server)
		p.SendAbility(server)
		p.sendWeightChanged(server)
	}
	p.Engine.mu.Lock()
	p.Engine.SpiritMutinyTick = time.Now().UnixMilli() + p.Engine.Config.GetSpiritMutinyTime()
	p.Engine.mu.Unlock()
	p.Engine.BroadcastSysMsg(server, "神之祈祷，天地震怒，尸横遍野...")
	if server != nil && p.Session != nil {
		p.sysMsgGreen(server, "祈祷发出强烈的宇宙效应")
	}
}

// questCheckItem 对应 Delphi QuestCheckItem（ObjBase.pas:24539-24567）：
// 按名字清点背包物品，返回数量与耐久最高的匹配实例，并把该实例
// 记入 CheckedItemMakeIndex 供 TAKECHECKITEM 收取（无命中则清除旧记录）。
func (p *PlayObject) questCheckItem(name string) (int, *protocol.UserItem) {
	p.CheckedItemMakeIndex = 0
	if p.ItemDB == nil {
		return 0, nil
	}
	def := p.ItemDB.GetByName(name)
	if def == nil {
		return 0, nil
	}
	count := 0
	var best *protocol.UserItem
	for _, item := range p.ItemList {
		if item == nil || int(item.WIndex) != def.Idx {
			continue
		}
		count++
		if best == nil || item.Dura > best.Dura {
			best = item
		}
	}
	if best != nil {
		p.CheckedItemMakeIndex = best.MakeIndex
	}
	return count, best
}

// questTakeCheckItem 收取 questCheckItem 记录的实例
// （Delphi QuestTakeCheckItem，ObjBase.pas:24588-24619）：先查背包再查装备。
func (p *PlayObject) questTakeCheckItem(server *netserver.TCPServer) {
	if p.CheckedItemMakeIndex == 0 {
		return
	}
	if idx := p.findBagItem(p.CheckedItemMakeIndex); idx >= 0 {
		p.ItemList = append(p.ItemList[:idx], p.ItemList[idx+1:]...)
		p.CheckedItemMakeIndex = 0
		p.RecalcAbilitys()
		p.SendBagItemsFull(server)
		p.sendWeightChanged(server)
		return
	}
	for i, item := range p.UseItems {
		if item != nil && item.MakeIndex == p.CheckedItemMakeIndex {
			p.UseItems[i] = nil
			p.CheckedItemMakeIndex = 0
			p.RecalcAbilitys()
			p.updateAppearance()
			p.SendUseItemsFull(server)
			p.sendWeightChanged(server)
			return
		}
	}
}

func (p *PlayObject) takeItem(name string, count int) {
	if p.ItemDB == nil {
		return
	}
	def := p.ItemDB.GetByName(name)
	if def == nil {
		return
	}
	remaining := make([]*protocol.UserItem, 0, len(p.ItemList))
	taken := 0
	for _, item := range p.ItemList {
		if taken < count && item != nil && int(item.WIndex) == def.Idx {
			taken++
			continue
		}
		remaining = append(remaining, item)
	}
	p.ItemList = remaining
}

// weaponMakeLuck — Delphi WeaptonMakeLuck (ObjBase.pas:23621-23671)
// BtValue[3] = 祝福等级(0~7), BtValue[4] = 诅咒等级(0~10)
func (p *PlayObject) weaponMakeLuck(server *netserver.TCPServer, weapon *protocol.UserItem) {
	// 1/20 概率失败 → 变诅咒
	if rand.Intn(20) == 0 {
		p.weaponMakeUnlock(server, weapon)
		return
	}

	made := false
	luck := weapon.BtValue[3]
	curse := weapon.BtValue[4]

	// 计算 nRand = |DCMax - DC| / 5
	nRand := 1
	if p.ItemDB != nil {
		if def := p.ItemDB.GetByIdx(int(weapon.WIndex)); def != nil {
			diff := int(def.DCMax) - int(def.DC)
			if diff < 0 {
				diff = -diff
			}
			nRand = max(diff/5, 1)
		}
	}

	switch {
	case curse > 0:
		// 有诅咒 → 先消诅咒（100%成功）
		weapon.BtValue[4]--
		p.sysMsg(server, "武器充满了祝福...")
		made = true
	case luck < 1:
		// 祝福 < 1 → 100%成功
		weapon.BtValue[3]++
		made = true
	case luck < 3:
		// 祝福 < 3 → 1/(nRand + 6) 概率
		if rand.Intn(nRand+6) == 0 {
			weapon.BtValue[3]++
			made = true
		}
	case luck < 7:
		// 祝福 < 7 → 1/(nRand * 40) 概率
		if rand.Intn(nRand*40) == 0 {
			weapon.BtValue[3]++
			made = true
		}
	}

	p.RecalcAbilitys()
	p.SendAbility(server)
	if !made {
		p.sysMsg(server, "无效")
	} else {
		p.sendDuraChange(server, weapon)
	}
}

// weaponMakeUnlock — Delphi MakeWeaponUnlock (ObjBase.pas:2393-2414)
func (p *PlayObject) weaponMakeUnlock(server *netserver.TCPServer, weapon *protocol.UserItem) {
	if weapon.BtValue[3] > 0 {
		weapon.BtValue[3]--
		p.sysMsg(server, "武器被诅咒了...")
	} else if weapon.BtValue[4] < 10 {
		weapon.BtValue[4]++
		p.sysMsg(server, "武器被诅咒了...")
	}
	p.RecalcAbilitys()
	p.SendAbility(server)
	p.sendDuraChange(server, weapon)
}
