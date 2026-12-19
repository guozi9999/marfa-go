// 结算宠物卷轴及宠物成长属性。
package main

import (
	"fmt"
	"time"

	"github.com/guozi9999/marfago/internal/netserver"
	"github.com/guozi9999/marfago/internal/protocol"
)

// raiseSlaveRank 按现有逐级成长公式一次结算至目标等级。
func (o *MonsterObject) raiseSlaveRank(rank int) bool {
	if rank <= o.slaveRank {
		return false
	}
	bonus := 3 * (rank*(rank+1) - o.slaveRank*(o.slaveRank+1)) / 2
	o.WAbil.Level = uint16(min(65535, int(o.WAbil.Level)+rank-o.slaveRank))
	power := &o.WAbil.DC
	if o.meleeDamageType == protocol.StruckMagic {
		power = &o.WAbil.MC
	}
	*power = makeLong(
		min(65535, int(*power&0xFFFF)+bonus),
		min(65535, int(*power>>16)+bonus),
	)
	o.MaxHP = min(65535, int(o.WAbil.MaxHP)+bonus*10)
	o.WAbil.MaxHP, o.WAbil.HP = uint16(o.MaxHP), uint16(o.MaxHP)
	o.slaveRank = rank
	if o.ShowHP && o.envir != nil {
		o.envir.broadcastRefMsg(o.BaseObject, RM_HEALTHSPELLCHANGED, o.ID, o.MaxHP, int(o.WAbil.MP), o.MaxHP)
	}
	return true
}

// upgradeSummonedPets 强化道士名下符合卷轴品种的存活宠物。
func (p *PlayObject) upgradeSummonedPets(server *netserver.TCPServer) bool {
	if p.Job != 2 {
		p.sysMsg(server, "召唤强化卷仅限道士使用。")
		return false
	}
	rank := min(7, p.Engine.Config.GetMaxSlaveLevel())
	upgraded := false
	for _, pet := range p.Engine.Monsters {
		if pet.PlayerMasterID != p.ID || pet.Death || pet.Ghost {
			continue
		}
		switch pet.Name {
		case "骷髅", "变异骷髅", "神兽", "神兽0", "月灵":
			if pet.raiseSlaveRank(rank) {
				upgraded = true
				p.sysMsg(server, fmt.Sprintf("%s已强化至%d级。", pet.Name, rank))
			}
		}
	}
	if !upgraded {
		p.sysMsg(server, "没有可以继续强化的召唤物。")
	}
	return upgraded
}

// recallTigerGuard 召唤一只三级虎卫。遵守卷轴上限和服务器宠物上限。
func (p *PlayObject) recallTigerGuard(server *netserver.TCPServer) bool {
	p.cleanSlaveList()
	if len(p.SlaveIDs) >= min(5, p.Engine.Config.GetMaxSlaves()) {
		p.sysMsg(server, "宠物数量已达上限，无法召唤虎卫。")
		return false
	}
	if p.Engine.MonsterDB == nil || p.Engine.MonsterDB.GetByName("虎卫") == nil {
		p.sysMsg(server, "找不到虎卫的怪物配置。")
		return false
	}
	dx, dy := dirToOffset(p.Dir)
	pet := p.Engine.SpawnMonsterByName(p.MapName, p.CurrX+dx, p.CurrY+dy, "虎卫", time.Now().UnixMilli())
	if pet == nil {
		p.sysMsg(server, "身边没有可供虎卫落脚的位置。")
		return false
	}
	pet.PlayerMasterID = p.ID
	pet.raiseSlaveRank(min(3, p.Engine.Config.GetMaxSlaveLevel()))
	p.SlaveIDs = append(p.SlaveIDs, pet.ID)
	p.sysMsg(server, fmt.Sprintf("已召唤%d级虎卫。", pet.slaveRank))
	return true
}
