// 本文件验证商店的库存、购买和入口移动行为。
package main

import (
	"testing"

	"github.com/guozi9999/marfago/internal/mapformat"
	"github.com/guozi9999/marfago/internal/protocol"
)

// TestBookstoreStocksImplementedSkillBooks 验证书店补齐已实现的技能书并过滤旧库存。
func TestBookstoreStocksImplementedSkillBooks(t *testing.T) {
	p, server := newTestPlayer()
	p.MagicDB = &MagicDB{byName: map[string]*MagicDef{
		"基本剑术":   {MagID: 3},
		"流星火雨":   {MagID: 58},
		"逐日剑法":   {MagID: 56},
		"英雄基本剑术": {MagID: 3},
	}}
	p.Engine = &UserEngine{Config: &ServerConfig{}, MagicDB: p.MagicDB, nextItemID: 200000}
	p.Gold = 50000
	p.ItemDB = &ItemDB{Items: []ItemDef{
		{Idx: 1, Name: "基本剑术", StdMode: 4, Price: 500},
		{Idx: 2, Name: "流星火雨", StdMode: 4, Price: 30000},
		{Idx: 3, Name: "乌木剑", StdMode: 5, Price: 100},
		{Idx: 4, Name: "逐日剑法", StdMode: 4, Price: 10000},
		{Idx: 5, Name: "开天斩", StdMode: 4, Price: 10000},
		{Idx: 6, Name: "英雄基本剑术", StdMode: 4, Price: 500},
		{Idx: 7, Name: "随机传送卷", StdMode: 3, Price: 100},
	}}
	p.ItemDB.byName = make(map[string]*ItemDef)
	p.ItemDB.byIdx = make(map[int]*ItemDef)
	for i := range p.ItemDB.Items {
		def := &p.ItemDB.Items[i]
		p.ItemDB.byName[def.Name] = def
		p.ItemDB.byIdx[def.Idx] = def
	}
	npc := NewNpcObject("书店老板", 2, 0)
	npc.IsMerchant = true
	oldBook := p.ItemDB.CreateUserItem(4)
	oldBook.MakeIndex = 42
	npc.GoodsList["逐日剑法"] = &GoodsStock{Items: []*protocol.UserItem{oldBook}}
	p.envir = &Environment{objIndex: map[int32]any{npc.ID: npc}}
	script := &NpcScript{
		ItemTypes:    []int{3, 4},
		Capabilities: map[string]bool{"buy": true, "sell": true},
		Goods: []ScriptGoods{
			{ItemName: "基本剑术", Count: 100, RefillTime: 1},
			{ItemName: "逐日剑法", Count: 10, RefillTime: 1},
			{ItemName: "随机传送卷", Count: 10, RefillTime: 1},
		},
	}
	npc.InitGoodsFromScript(script, p.ItemDB, p.Engine)
	if len(npc.GoodsList) != 3 || len(npc.RefillConfig) != 3 || npc.GoodsList["随机传送卷"] == nil ||
		npc.GoodsList["基本剑术"] == nil || len(npc.GoodsList["基本剑术"].Items) != 100 {
		t.Fatalf("书店初始商品或脚本库存异常")
	}
	p.HandleBuyItem(SendMessage{Param1: int(npc.ID), Msg: "逐日剑法"}, server)
	if len(p.ItemList) != 0 || p.Gold != 50000 {
		t.Fatal("未实现的技能书仍可购买")
	}
	p.HandleBuyItem(SendMessage{Param1: int(npc.ID), Msg: "流星火雨"}, server)
	if len(p.ItemList) != 1 || p.ItemList[0].WIndex != 2 || p.Gold != 20000 {
		t.Fatalf("购买流星火雨失败，背包件数=%d，金币=%d", len(p.ItemList), p.Gold)
	}
	p.CurrentNpc = npc
	p.ItemList = append(p.ItemList, oldBook)
	p.HandleSellItem(SendMessage{Param1: int(oldBook.MakeIndex)}, server)
	if len(p.ItemList) != 1 || p.Gold != 25000 || npc.GoodsList["逐日剑法"] != nil {
		t.Fatal("书店回收未实现的技能书后仍将其上架，或回收结算有误")
	}

	empty := NewNpcObject("空书店", 3, 0)
	empty.ItemTypes = []int{4, 3}
	if empty.usesFallbackGoods() {
		t.Fatal("空书店不能回退到通用目录")
	}
}

// TestShopDoorAndRunRoute 验证开门命中请求的门组，并在跑过入口时切图。
// TestPharmacyAndGeneralStorePurchases 验证新品可购买，且原脚本库存不会被重复添加。
func TestPharmacyAndGeneralStorePurchases(t *testing.T) {
	itemDB := newTestItemDB(
		ItemDef{Idx: 1, Name: "万年雪霜包", StdMode: 31, Price: 15200},
		ItemDef{Idx: 2, Name: "比奇传送石", StdMode: 2, Price: 20000, DuraMax: 20000},
		ItemDef{Idx: 3, Name: "盟重回城石", StdMode: 2, Price: 20000, DuraMax: 20000},
		ItemDef{Idx: 4, Name: "随机传送石", StdMode: 2, Price: 20000, DuraMax: 50000},
		ItemDef{Idx: 5, Name: "盟重传送石", StdMode: 2, Price: 20000, DuraMax: 20000},
		ItemDef{Idx: 6, Name: "修复神水", StdMode: 2, Shape: 9, Price: 120, DuraMax: 10000},
	)
	for _, shop := range []struct {
		id, mapName string
		goods       []ScriptGoods
		wantStock   []int
	}{
		{id: "4Mdu", mapName: "3", wantStock: []int{50, 0, 0, 0, 0, 0}},
		{id: "7Bst", mapName: "0", goods: []ScriptGoods{{ItemName: "比奇传送石", Count: 8, RefillTime: 2}}, wantStock: []int{0, 8, 40, 40, 40, 40}},
		{id: "4Edu", mapName: "D71653", wantStock: []int{0, 0, 0, 0, 0, 0}},
	} {
		t.Run(shop.id+"-"+shop.mapName, func(t *testing.T) {
			p, server := newTestPlayer()
			p.ItemDB = itemDB
			p.Engine = &UserEngine{Config: &ServerConfig{}, nextItemID: 200000}
			p.Gold = 100000
			p.MapName = shop.mapName
			npc := NewNpcObject("商人", 2, 0)
			npc.IsMerchant, npc.MerchantID, npc.MapName = true, shop.id, shop.mapName
			p.envir = &Environment{objIndex: map[int32]any{npc.ID: npc}}
			npc.InitGoodsFromScript(&NpcScript{
				Capabilities: map[string]bool{"buy": true},
				Goods:        shop.goods,
			}, itemDB, p.Engine)
			configCount := 0
			for i, want := range shop.wantStock {
				def := itemDB.Items[i]
				stock := npc.GoodsList[def.Name]
				if want == 0 {
					if stock != nil {
						t.Fatalf("意外上架 %s", def.Name)
					}
					continue
				}
				configCount++
				if stock == nil || len(stock.Items) != want {
					t.Fatalf("%s 库存未达到 %d", def.Name, want)
				}
				gold, itemCount := p.Gold, len(p.ItemList)
				p.HandleBuyItem(SendMessage{Param1: int(npc.ID), Msg: def.Name}, server)
				if len(p.ItemList) != itemCount+1 || int(p.ItemList[itemCount].WIndex) != def.Idx ||
					p.Gold != gold-int(def.Price) || len(stock.Items) != want-1 {
					t.Fatalf("%s 未正确结算背包、金币和库存", def.Name)
				}
			}
			if len(npc.RefillConfig) != configCount {
				t.Fatalf("补货条目数 = %d，预期 %d", len(npc.RefillConfig), configCount)
			}
		})
	}
}

func TestShopDoorAndRunRoute(t *testing.T) {
	p, server := newTestPlayer()
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	md := &mapformat.MapData{
		Width: 8, Height: 4,
		Cells:     make([]mapformat.Cell, 32),
		CellInfos: make([]mapformat.CellInfo, 32),
	}
	for _, door := range []struct {
		x, y int
		id   uint8
	}{{1, 0, 1}, {2, 1, 2}, {3, 1, 2}} {
		md.At(door.x, door.y).DoorIndex = 0x80 | door.id
		md.InfoAt(door.x, door.y).FrontDoorIndex = 0x80 | door.id
	}
	town := NewEnvironment("town", md)
	shop := newTestEnv(8, 6)
	shop.Name = "shop"
	p.MapMgr = NewMapManager("")
	p.MapMgr.maps = map[string]*Environment{town.Name: town, shop.Name: shop}
	p.MapMgr.AddRoute(town.Name, 2, 1, shop.Name, 2, 4)
	p.MapMgr.AddRoute(shop.Name, 2, 2, town.Name, 1, 1)
	p.envir, p.MapName, p.CurrX, p.CurrY = town, town.Name, 1, 1
	town.AddObject(1, 1, OS_MOVINGOBJECT, p)
	p.HandleOpenDoor(SendMessage{Param1: 2, Param2: 2, Param3: 1}, server)
	if town.CanWalk(1, 0) || !town.CanWalk(2, 1) || !town.CanWalk(3, 1) {
		t.Fatal("应打开目标门组，旁边的门应保持关闭")
	}
	p.HandleRun(SendMessage{Param1: 2}, server)
	if p.envir != shop || p.CurrX != 2 || p.CurrY != 4 {
		t.Fatalf("跑过入口后到达 %s (%d,%d)，期望进入商店", p.MapName, p.CurrX, p.CurrY)
	}
	p.HandleHorseRun(SendMessage{Param1: 0, Param2: 2, Param3: 4, LateDelivery: true}, server)
	if p.envir != town || p.CurrX != 1 || p.CurrY != 1 {
		t.Fatalf("离开商店后到达 %s (%d,%d)，期望回到城内", p.MapName, p.CurrX, p.CurrY)
	}
	ProcessDoors(town, town.Doors[1].OpenTick+p.Engine.Config.GetDoorCloseDelay()+1, p.Engine.Config, server)
	if town.CanWalk(2, 1) || town.CanWalk(3, 1) {
		t.Fatal("应关闭目标门组")
	}
}
