// 本文件验证物品存档、旧编号修复及重启后的实例编号。
package main

import (
	"bufio"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guozi9999/marfago/internal/protocol"
	"github.com/guozi9999/marfago/internal/storage"
)

// 仓库物品必须完整保存 BtValue（升级/幸运/诅咒等附加属性），
// 否则存仓库再取回会丢失强化数据（对照 Delphi THumData 整体
// 序列化，仓库与背包同格式）。
func TestStorageBtValueRoundTrip(t *testing.T) {
	item := &protocol.UserItem{
		MakeIndex: 42,
		WIndex:    100,
		Dura:      5000,
		DuraMax:   7000,
	}
	item.BtValue[0] = 3 // DC 升级
	item.BtValue[3] = 2 // 祝福
	item.BtValue[4] = 1 // 诅咒
	item.BtValue[10] = 11

	saved := savedUserItem{
		MakeIndex: item.MakeIndex,
		WIndex:    item.WIndex,
		Dura:      item.Dura,
		DuraMax:   item.DuraMax,
		BtValue:   item.BtValue,
	}
	data, err := json.Marshal(saved)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var loaded savedUserItem
	if err := json.Unmarshal(data, &loaded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if loaded.BtValue != item.BtValue {
		t.Fatalf("BtValue mismatch: got %v want %v", loaded.BtValue, item.BtValue)
	}
}

// 旧存档无 btValue 字段时加载为零值，向后兼容。
func TestStorageBtValueLegacyArchive(t *testing.T) {
	legacy := `{"makeIndex":1,"wIndex":2,"dura":3,"duraMax":4}`
	var loaded savedUserItem
	if err := json.Unmarshal([]byte(legacy), &loaded); err != nil {
		t.Fatalf("unmarshal legacy: %v", err)
	}
	var zero [14]byte
	if loaded.BtValue != zero {
		t.Fatalf("legacy BtValue should be zero, got %v", loaded.BtValue)
	}
}

// TestItemIDsAfterRestart 加载旧 SQLite 存档并验证新编号与库存明细均可区分。
func TestItemIDsAfterRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mir2.db")
	db, err := storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	npc := NewNpcObject("铁匠", 1, 0)
	npc.MapName, npc.IsMerchant = "0", true
	sold := &protocol.UserItem{MakeIndex: 260000, WIndex: 7, Dura: 700, DuraMax: 700}
	npc.GoodsList["木剑"] = &GoodsStock{Items: []*protocol.UserItem{
		{MakeIndex: sold.MakeIndex, WIndex: 7, Dura: 1000, DuraMax: 1000}, sold,
	}}
	npc.SaveData(db)
	if err := db.SaveCharacterItems(1, []byte(`[{"makeIndex":240000}]`), []byte(`[{"makeIndex":250000}]`)); err != nil {
		t.Fatal(err)
	}
	if err := db.SaveCharacterMeta(1, []byte(`{"storage":[{"makeIndex":270000}]}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SaveNpcUpgrade(npc.ID, "tester", []byte(`{"makeIndex":280000}`), 0, 0, 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = storage.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	engine := NewUserEngine(db, nil)
	if err := engine.initItemIDs(); err != nil {
		t.Fatal(err)
	}
	if id := engine.allocItemID(); id != 280001 {
		t.Fatalf("重启后首次分配编号 %d，期望 280001", id)
	}
	npc.LoadData(db, engine)
	stock := npc.GoodsList["木剑"].Items
	if stock[0].MakeIndex <= 280001 || stock[1].MakeIndex <= 280001 || stock[0].MakeIndex == stock[1].MakeIndex || stock[1].Dura != 700 {
		t.Fatalf("恢复库存后编号或持久异常：%+v, %+v", stock[0], stock[1])
	}

	server, session, conn := startMinimapServer(t)
	p := NewPlayObject(session, "tester", 1)
	p.Engine = engine
	p.ItemList = []*protocol.UserItem{{MakeIndex: 240000}}
	p.UseItems[protocol.UWeapon] = &protocol.UserItem{MakeIndex: 240000}
	p.StorageItems = []*protocol.UserItem{{MakeIndex: 240000}}
	p.repairItemIDs()
	weapon, storageItem := p.UseItems[protocol.UWeapon], p.StorageItems[0]
	if p.ItemList[0].MakeIndex != 240000 || weapon.MakeIndex <= 280001 || storageItem.MakeIndex <= 280001 || weapon.MakeIndex == storageItem.MakeIndex {
		t.Fatalf("角色存档修复后编号异常：背包 %d，装备 %d，仓库 %d", p.ItemList[0].MakeIndex, weapon.MakeIndex, storageItem.MakeIndex)
	}

	// 用明细回包里的实例编号购买低价木剑，核对余额、入包和剩余库存。
	def := &ItemDef{Idx: 7, Name: "木剑", StdMode: 5, Price: 50, DuraMax: 1000}
	p.ItemDB = &ItemDB{byIdx: map[int]*ItemDef{def.Idx: def}, byName: map[string]*ItemDef{def.Name: def}}
	engine.Config = &ServerConfig{}
	npc.CanBuy = true
	p.envir = newTestEnv(2, 2)
	p.MapName = npc.MapName
	p.envir.AddObject(0, 0, OS_MOVINGOBJECT, npc)
	p.Gold = 100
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
			t.Fatalf("读取商店回包失败：%q，%v", frame, err)
		}
		msg := protocol.DecodeMessage(frame[1 : 1+protocol.DefBlockSize])
		if msg.Ident != ident {
			t.Fatalf("收到消息 %d，期望 %d", msg.Ident, ident)
		}
		return msg, protocol.DecodeString(frame[1+protocol.DefBlockSize : len(frame)-1])
	}
	p.HandleGetDetailItem(SendMessage{Param1: int(npc.ID), Msg: def.Name}, server)
	_, body := read(protocol.SMSendDetailGoodsList)
	first, _, _ := strings.Cut(body, "/")
	detail, ok := protocol.DecodeClientItem(protocol.Decode6BitBuf([]byte(first)))
	if !ok || detail.DuraMax != 35 || detail.MakeIndex != stock[1].MakeIndex {
		t.Fatalf("低价商品明细异常：%+v", detail)
	}
	p.HandleBuyItem(SendMessage{Param1: int(npc.ID), Param2: int(detail.MakeIndex), Msg: def.Name}, server)
	result, _ := read(protocol.SMBuyItemSuccess)
	if result.Recog != 65 || len(p.ItemList) != 2 || p.ItemList[1].Dura != 700 || len(npc.GoodsList[def.Name].Items) != 1 || npc.GoodsList[def.Name].Items[0].Dura != 1000 {
		t.Fatalf("选中低价商品后成交结果异常：余额 %d，背包 %+v", result.Recog, p.ItemList)
	}
}
