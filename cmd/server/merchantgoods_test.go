// 本文件验证商店目录、库存翻页和交易回包。
package main

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guozi9999/marfago/internal/protocol"
)

// TestBuildShopBuyableCatalog 验证商店可购买集合只统计具备购买能力的商人，
// 无购买能力的合成/制造 NPC 的 [goods] 不计入。
func TestBuildShopBuyableCatalog(t *testing.T) {
	dir := t.TempDir()
	shopPath := filepath.Join(dir, "shop-0.txt")
	makerPath := filepath.Join(dir, "maker-0.txt")
	script := "武器店\n(@buy @sell)\n\n[@main]\n#say\n欢迎\n\n[goods]\n木剑 10 1\n圣战戒指 10 1\n"
	if err := os.WriteFile(shopPath, []byte(script), 0o644); err != nil {
		t.Fatal(err)
	}
	maker := "合成师\n(@makedrug)\n\n[@main]\n#say\n欢迎\n\n[goods]\n凤天魔甲(男) 1 1\n"
	if err := os.WriteFile(makerPath, []byte(maker), 0o644); err != nil {
		t.Fatal(err)
	}
	itemDB := newTestItemDB(
		ItemDef{Idx: 1, Name: "木剑", StdMode: 5, Price: 50},
		ItemDef{Idx: 2, Name: "圣战戒指", StdMode: 22, Price: 35000},
		ItemDef{Idx: 3, Name: "凤天魔甲(男)", StdMode: 10, Price: 40000},
	)
	shop := NewNpcObject("武器店", 1, 0)
	shop.IsMerchant = true
	shop.Script = shopPath
	makerNPC := NewNpcObject("合成师", 2, 0)
	makerNPC.IsMerchant = true
	makerNPC.Script = makerPath
	e := &UserEngine{ItemDB: itemDB, Npcs: []*NpcObject{shop, makerNPC}}
	e.buildShopBuyableCatalog()
	if !e.shopBuyable[1] || !e.shopBuyable[2] {
		t.Fatalf("商店商品未收录：%v", e.shopBuyable)
	}
	if e.shopBuyable[3] {
		t.Fatal("无购买能力的制造 NPC 商品不应视为商店可购买")
	}
}

// TestMakeDrugCatalogMatchesCheckout 验证两种目录使用标价成交，并拒绝目录外商品。
func TestMakeDrugCatalogMatchesCheckout(t *testing.T) {
	previous := drugRecipes
	t.Cleanup(func() { drugRecipes = previous })
	for _, withRecipe := range []bool{false, true} {
		server, session, conn := startMinimapServer(t)
		p := NewPlayObject(session, "tester", 1)
		p.Engine = &UserEngine{Config: &ServerConfig{}, nextItemID: 200000}
		p.Gold = 1000
		p.CurrentNpc = NewNpcObject("药店", 2, 0)
		p.CurrentNpc.CanMakeDrug = true
		p.ItemDB = &ItemDB{Items: []ItemDef{
			{Idx: 7, Name: "红药", Price: 100, Weight: 3},
			{Idx: 8, Name: "木剑", Price: 100, StdMode: 5},
			{Idx: 9, Name: "蓝药", Price: 100},
		}}
		p.ItemDB.byIdx, p.ItemDB.byName = make(map[int]*ItemDef), make(map[string]*ItemDef)
		for i := range p.ItemDB.Items {
			item := &p.ItemDB.Items[i]
			p.ItemDB.byIdx[item.Idx], p.ItemDB.byName[item.Name] = item, item
		}
		drugRecipes = nil
		price, count := p.Engine.Config.GetDrugBasePrice(), 2
		rejected := "木剑"
		if withRecipe {
			price, count, rejected = 650, 1, "蓝药"
			drugRecipes = map[string]*DrugRecipe{"红药": {Product: "红药", GoldCost: price}}
		}
		p.sendMakeDrugList(server, p.CurrentNpc)
		reader := bufio.NewReader(conn)
		conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		frame, err := reader.ReadString('!')
		frame = strings.TrimLeft(frame, "*")
		if err != nil || len(frame) < protocol.DefBlockSize+2 || frame[0] != '#' {
			t.Fatalf("读取制药目录失败：%q，%v", frame, err)
		}
		msg := protocol.DecodeMessage(frame[1 : 1+protocol.DefBlockSize])
		body := protocol.DecodeString(frame[1+protocol.DefBlockSize : len(frame)-1])
		if msg.Ident != protocol.SMSendUserMakeDrugItemList || int(msg.Param) != count || !strings.HasPrefix(body, "红药/0/"+strconv.Itoa(price)+"/9999/") {
			t.Fatalf("制药目录不符：%+v %q", msg, body)
		}
		req := SendMessage{Param1: int(p.CurrentNpc.ID), Msg: "红药"}
		p.CurrX = 100
		p.HandleMakeDrugItem(req, server)
		frame, err = reader.ReadString('!')
		if err != nil || len(frame) < protocol.DefBlockSize+2 || frame[0] != '#' || protocol.DecodeMessage(frame[1:1+protocol.DefBlockSize]).Ident != protocol.SMMakeDrugFail || p.Gold != 1000 || len(p.ItemList) != 0 {
			t.Fatalf("超出制药距离时的回包或状态不符：%q，%v", frame, err)
		}
		p.CurrX = 0
		p.HandleMakeDrugItem(SendMessage{Param1: req.Param1, Msg: rejected}, server)
		if p.Gold != 1000 || len(p.ItemList) != 0 {
			t.Fatalf("目录外商品 %q 改变了余额或背包", rejected)
		}
		p.HandleMakeDrugItem(req, server)
		if p.Gold != 1000-price || len(p.ItemList) != 1 || p.ItemList[0].WIndex != 7 || p.WAbil.Weight != 3 {
			t.Fatalf("制药结算不符，金币 %d，背包 %+v，负重 %d", p.Gold, p.ItemList, p.WAbil.Weight)
		}
	}
}

// TestGoodsSubMenu 验证子菜单判定（Delphi ObjNpc.pas:1435-1437）：
// StdMode<=4 / 42 / 31 为消耗品（无子菜单），其余装备类有子菜单。
func TestGoodsSubMenu(t *testing.T) {
	tests := []struct {
		stdMode byte
		want    int
	}{
		{0, 0}, {2, 0}, {4, 0}, // 消耗品
		{31, 0}, {42, 0}, // 特殊消耗品
		{5, 1}, {6, 1}, {10, 1}, {25, 1}, {30, 1}, // 武器/衣服/药品等
	}
	for _, tt := range tests {
		if got := goodsSubMenu(&ItemDef{StdMode: tt.stdMode}); got != tt.want {
			t.Errorf("goodsSubMenu(StdMode=%d) = %d, want %d", tt.stdMode, got, tt.want)
		}
	}
}

// TestStdItemOf 验证 ItemDef → protocol.StdItem 的 Lo/Hi 打包
// （详细商品列表 TClientItem.S 用）。
func TestStdItemOf(t *testing.T) {
	def := &ItemDef{
		Idx:     42,
		Name:    "乌木剑",
		StdMode: 5,
		Shape:   1,
		Weight:  7,
		Looks:   100,
		DuraMax: 22000,
		AC:      1, ACMax: 3,
		DC: 2, DCMax: 5,
		Need: 1, NeedLevel: 10,
		Price:  3000,
		Source: -2,
	}
	s := StdItemOf(def)
	if s.GetName() != "乌木剑" {
		t.Errorf("Name = %q, want 乌木剑", s.GetName())
	}
	if s.AC != 3<<16|1 {
		t.Errorf("AC = %#x, want lo=1 hi=3", s.AC)
	}
	if s.DC != 5<<16|2 {
		t.Errorf("DC = %#x, want lo=2 hi=5", s.DC)
	}
	if s.Source != -2 || s.StdMode != 5 || s.Looks != 100 || s.DuraMax != 22000 {
		t.Errorf("fields mismatch: %+v", s)
	}
	if s.Need != 1 || s.NeedLevel != 10 || s.Price != 3000 {
		t.Errorf("need/price mismatch: %+v", s)
	}
}

// TestMerchantGoodsFlow 验证目录、装备明细和购买使用同一份库存规则。
func TestMerchantGoodsFlow(t *testing.T) {
	server, session, conn := startMinimapServer(t)
	p := NewPlayObject(session, "tester", 1)
	p.Engine = &UserEngine{Config: &ServerConfig{}, nextItemID: 200000}
	npc := NewNpcObject("商人", 2, 0)
	npc.IsMerchant, npc.CanBuy = true, true
	p.envir = &Environment{objIndex: map[int32]any{npc.ID: npc}}
	p.ItemDB = &ItemDB{Items: []ItemDef{{Idx: 7, Name: "乌木剑", Price: 100, StdMode: 5, DuraMax: 2000}}}
	def := &p.ItemDB.Items[0]
	p.ItemDB.byIdx = map[int]*ItemDef{def.Idx: def}
	p.ItemDB.byName = map[string]*ItemDef{def.Name: def}
	req := SendMessage{Param1: int(npc.ID), Msg: def.Name}
	reader := bufio.NewReader(conn)
	read := func(ident uint16) (protocol.DefaultMessage, string) {
		t.Helper()
		conn.SetReadDeadline(time.Now().Add(3 * time.Second))
		frame, err := reader.ReadString('!')
		if strings.HasPrefix(frame, "*") {
			if _, err := conn.Write([]byte{'*'}); err != nil {
				t.Fatal(err)
			}
			frame = strings.TrimLeft(frame, "*")
		}
		if err != nil || len(frame) < protocol.DefBlockSize+2 || frame[0] != '#' {
			t.Fatalf("读取消息 %d: %q, %v", ident, frame, err)
		}
		msg := protocol.DecodeMessage(frame[1 : 1+protocol.DefBlockSize])
		if msg.Ident != ident {
			t.Fatalf("消息类型=%d，期望 %d", msg.Ident, ident)
		}
		return msg, protocol.DecodeString(frame[1+protocol.DefBlockSize : len(frame)-1])
	}
	checkPage := func(offset, wantCount int, wantFirst int32, last bool) {
		t.Helper()
		req.Param2 = offset
		p.HandleGetDetailItem(req, server)
		msg, body := read(protocol.SMSendDetailGoodsList)
		first, _, _ := strings.Cut(body, "/")
		item, ok := protocol.DecodeClientItem(protocol.Decode6BitBuf([]byte(first)))
		if int(msg.Param) != wantCount || int(msg.Tag) != offset || (msg.Series != 0) != last || !ok || item.MakeIndex != wantFirst || item.DuraMax != 100 {
			t.Fatalf("明细页=%+v, 首件=%+v", msg, item)
		}
	}
	p.sendGoodsList(server, npc)
	msg, body := read(protocol.SMSendGoodsList)
	if msg.Param != 1 || body != "乌木剑/1/100/9999/" {
		t.Fatalf("通用目录 = %q (%d)", body, msg.Param)
	}
	checkPage(0, 1, 0, true)
	p.HandleBuyItem(req, server)
	msg, _ = read(protocol.SMBuyItemFail)
	if msg.Recog != 1 || len(npc.GoodsList) != 0 {
		t.Fatalf("金币不足时失败码=%d，库存条目=%d", msg.Recog, len(npc.GoodsList))
	}
	p.Gold = 600
	p.HandleBuyItem(req, server)
	msg, _ = read(protocol.SMBuyItemSuccess)
	if msg.Recog != 500 || len(p.ItemList) != 1 || p.ItemList[0].MakeIndex == 0 {
		t.Fatalf("通用装备未正常成交: %+v", msg)
	}
	read(protocol.SMBagItems)
	read(protocol.SMWeightChanged)
	read(protocol.SMGoldChanged)

	npc.RefillConfig = []*GoodsConfig{{ItemName: def.Name, MaxCount: 12}}
	stock := &GoodsStock{}
	for i := range 12 {
		item := p.ItemDB.CreateUserItem(def.Idx)
		item.MakeIndex = int32(100 + i)
		stock.Items = append(stock.Items, item)
	}
	npc.GoodsList[def.Name] = stock
	// 铁匠铺的购买选项既是对话标签也是内置命令，客户端需要按序收到两条消息。
	npc.script = &NpcScript{Labels: map[string][]*ScriptSection{
		"main": {{SayText: []string{"<买/@buy> 武器"}}},
		"buy":  {{SayText: []string{"您想买些什么武器?", "<返回/@main>"}}},
	}}
	p.HandleMerchantDlgSelect(SendMessage{Param1: int(npc.ID), Msg: "@main"}, server)
	read(protocol.SMMerchantSay)
	p.HandleMerchantDlgSelect(SendMessage{Param1: int(npc.ID), Msg: "@buy"}, server)
	read(protocol.SMMerchantSay)
	msg, body = read(protocol.SMSendGoodsList)
	if msg.Recog != npc.ID || msg.Param != 1 || body != "乌木剑/1/100/12/" {
		t.Fatalf("点击购买未返回商人库存: %q (%+v)", body, msg)
	}
	checkPage(0, 10, 111, false)
	checkPage(10, 2, 101, true)
	stock.Items = stock.Items[:10]
	checkPage(0, 10, 109, true)
	delete(npc.GoodsList, def.Name)
	p.sendGoodsList(server, npc)
	msg, body = read(protocol.SMSendGoodsList)
	if msg.Param != 0 || body != "" {
		t.Fatalf("售罄商人错误展示目录: %q (%d)", body, msg.Param)
	}
	req.Param2 = 111
	p.HandleBuyItem(req, server)
	msg, _ = read(protocol.SMBuyItemFail)
	if msg.Recog != 4 || p.Gold != 500 || len(p.ItemList) != 1 {
		t.Fatalf("售罄后的库存成交状态不正确: %+v", msg)
	}

	// 用手镯店的显式换行布局重现出售链接被挤出首屏的问题。
	npc.script = &NpcScript{
		Capabilities: map[string]bool{"buy": true, "sell": true},
		Labels: map[string][]*ScriptSection{
			"main": {{SayText: []string{
				`欢迎. 我可以帮你什么吗?\ \`, `\`, `<打开/@trading> 交易市场\`,
				`<购买/@buy> 手镯\`, `<出售/@sell> 手镯\`, `<修理/@repair> 手镯\`,
				`<特殊修理/@s_repair>\`, `<退出/@exit>`,
			}}},
			"sell": {{SayText: []string{"您出售哪种手镯?", "<返回/@main>"}}},
		},
	}
	p.HandleNpcClick(SendMessage{Param1: int(npc.ID)}, server)
	_, body = read(protocol.SMMerchantSay)
	_, menu, _ := strings.Cut(body, "/")
	lines := strings.Split(menu, `\`)
	if len(lines) != 9 || lines[5] != "<出售/@sell> 手镯" {
		t.Fatalf("出售入口应位于菜单第六行，实际菜单为 %q", lines)
	}
	p.HandleMerchantDlgSelect(SendMessage{Param1: int(npc.ID), Msg: "@sell"}, server)
	_, body = read(protocol.SMMerchantSay)
	if !strings.HasSuffix(body, `您出售哪种手镯?\<返回/@main>`) {
		t.Fatalf("无显式行尾的对话应保留换行，实际对话为 %q", body)
	}
	msg, _ = read(protocol.SMSendUserSell)
	if msg.Recog != npc.ID {
		t.Fatalf("出售面板关联错误商人 %d", msg.Recog)
	}
	item := p.ItemList[0]
	sale := SendMessage{Param1: int(item.MakeIndex)}
	p.HandleQuerySellPrice(sale, server)
	quote, _ := read(protocol.SMSendBuyPrice)
	p.HandleSellItem(sale, server)
	msg, _ = read(protocol.SMUserSellItemOK)
	read(protocol.SMBagItems)
	read(protocol.SMWeightChanged)
	gold, _ := read(protocol.SMGoldChanged)
	if quote.Recog != 50 || msg.Recog != 550 || gold.Recog != 550 || len(p.ItemList) != 0 {
		t.Fatalf("出售后状态异常，报价=%d，成交=%d，金币=%d，背包=%d", quote.Recog, msg.Recog, gold.Recog, len(p.ItemList))
	}
}
