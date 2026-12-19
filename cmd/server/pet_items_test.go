// 验证宠物卷轴从使用消息到扣除物品与更新宠物的结算。
package main

import (
	"testing"

	"github.com/guozi9999/marfago/internal/protocol"
)

// TestPetScrolls 验证虎卫落点、强化范围和失败时保留卷轴。
func TestPetScrolls(t *testing.T) {
	p, server := newTestPlayer()
	p.MapName, p.CurrX, p.CurrY = "0", 4, 4
	p.envir = newTestEnv(10, 10)
	p.envir.AddObject(4, 4, OS_MOVINGOBJECT, p)
	tigerDef := &MonsterDef{Name: "虎卫", HP: 100, Lvl: 10, DC: 10, DCMax: 20}
	p.Engine = &UserEngine{
		Config:        &ServerConfig{},
		mapMgr:        &MapManager{maps: map[string]*Environment{"0": p.envir}},
		MonsterDB:     &MonsterDB{byName: map[string]*MonsterDef{"虎卫": tigerDef}},
		nextMonsterID: 100,
	}
	p.Engine.Config.Player.MaxSlaves = 1
	p.ItemDB = newTestItemDB(
		ItemDef{Idx: 1, Name: "虎卫卷轴", StdMode: 2},
		ItemDef{Idx: 2, Name: "召唤强化卷", StdMode: 2},
	)
	use := func(id int32) {
		p.ProcessMessage(SendMessage{Ident: protocol.CMEat, Param1: int(id)}, server)
	}
	p.ItemList = []*protocol.UserItem{
		{MakeIndex: 10, WIndex: 1, Dura: 1000},
		{MakeIndex: 11, WIndex: 1, Dura: 1000},
		{MakeIndex: 12, WIndex: 2, Dura: 1000},
		{MakeIndex: 13, WIndex: 2, Dura: 1000},
	}
	for i := range p.envir.Cells {
		p.envir.Cells[i].Flag = 1
	}
	use(10)
	if len(p.Engine.Monsters) != 0 || p.findBagItem(10) < 0 {
		t.Fatal("无落点时生成了虎卫或消耗了卷轴")
	}
	for i := range p.envir.Cells {
		p.envir.Cells[i].Flag = 0
	}
	use(10)
	if len(p.SlaveIDs) != 1 || len(p.Engine.Monsters) != 1 || p.findBagItem(10) >= 0 {
		t.Fatal("虎卫未登记、生成数量错误或卷轴未消耗")
	}
	tiger := p.Engine.Monsters[0]
	if tiger.ID != p.SlaveIDs[0] || tiger.PlayerMasterID != p.ID || tiger.slaveRank != 3 ||
		tiger.WAbil.Level != 13 || tiger.MaxHP != 280 || tiger.WAbil.HP != 280 ||
		tiger.WAbil.DC != makeLong(28, 38) {
		t.Fatalf("虎卫主人或三级属性不正确，等级 %d，生命 %d，攻击 %d", tiger.WAbil.Level, tiger.MaxHP, tiger.WAbil.DC)
	}
	use(11)
	if len(p.Engine.Monsters) != 1 || p.findBagItem(11) < 0 {
		t.Fatal("达到上限时新增虎卫或消耗了卷轴")
	}

	p.Job = 2
	use(12)
	if p.findBagItem(12) < 0 || tiger.slaveRank != 3 {
		t.Fatal("没有可强化宠物时消耗了强化卷或强化了虎卫")
	}
	pet := NewMonsterObject("骷髅", 200, 0, 0, 0, 100, 0, 0, 0)
	p.Engine.initMonsterFromDef(pet, &MonsterDef{HP: 100}, 0)
	pet.PlayerMasterID = p.ID
	p.Engine.Monsters = append(p.Engine.Monsters, pet)
	p.Job = 1
	use(12)
	if p.findBagItem(12) < 0 || pet.slaveRank != 0 {
		t.Fatal("非道士使用强化卷改变了背包或宠物")
	}
	p.Job = 2
	use(12)
	if p.findBagItem(12) >= 0 || pet.slaveRank != 7 || pet.MaxHP != 940 ||
		tiger.slaveRank != 3 || p.highestSlaveRank() != 7 {
		t.Fatal("强化后卷轴、成长属性或最高等级不正确")
	}
	use(13)
	if p.findBagItem(13) < 0 || pet.MaxHP != 940 {
		t.Fatal("重复强化改变了背包或宠物属性")
	}
	pet.Death = true
	if p.highestSlaveRank() != 3 {
		t.Fatal("宠物死亡后仍计入最高等级")
	}
}
