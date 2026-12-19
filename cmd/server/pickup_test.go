// 本文件验证服务端拾取只能作用于人物脚下的物品。
package main

import (
	"testing"
	"time"

	"github.com/guozi9999/marfago/internal/netserver"
	"github.com/guozi9999/marfago/internal/protocol"
)

// TestPickupOnlyAtFeet 回归：只能拾取人物脚下格子的物品。
// Delphi ClientPickUpItem 只取 GetItem(m_nCurrX, m_nCurrY)
// （ObjBase.pas:1696），不扫描周围格子；旧 Go 实现扫 3×3，
// 站着不动就能吸走身边物品。
func TestPickupOnlyAtFeet(t *testing.T) {
	env := newTestEnv(40, 40)
	p := &PlayObject{BaseObject: NewBaseObject("picker", 1)}
	p.Session = &netserver.Session{ID: 1}
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.envir = env
	p.CurrX, p.CurrY = 20, 20

	now := time.Now().UnixMilli()
	server := &netserver.TCPServer{}

	// 相邻格的物品不可拾取
	adjacent := &GroundItem{ID: 1, Name: "金创药", X: 21, Y: 20, DropTick: now,
		UserItem: &protocol.UserItem{MakeIndex: 1, WIndex: 1}}
	if env.AddGroundItem(adjacent) == nil {
		t.Fatal("setup: 相邻格物品放置失败")
	}
	p.HandlePickup(SendMessage{Ident: int(protocol.CMPickup)}, server)
	if len(p.ItemList) != 0 {
		t.Errorf("相邻格物品不应被拾取，背包却有 %d 件", len(p.ItemList))
	}
	if env.GetGroundItemAt(21, 20) == nil {
		t.Error("相邻格物品应仍在原地")
	}

	// 脚下格的物品可拾取
	feet := &GroundItem{ID: 2, Name: "金创药", X: 20, Y: 20, DropTick: now,
		UserItem: &protocol.UserItem{MakeIndex: 2, WIndex: 1}}
	if env.AddGroundItem(feet) == nil {
		t.Fatal("setup: 脚下格物品放置失败")
	}
	p.HandlePickup(SendMessage{Ident: int(protocol.CMPickup)}, server)
	if len(p.ItemList) != 1 {
		t.Fatalf("脚下格物品应被拾取，背包有 %d 件", len(p.ItemList))
	}
	if env.GetGroundItemAt(20, 20) != nil {
		t.Error("脚下格物品应已从地面移除")
	}
}

// TestPickupSelectedItem 验证指定物品能够跳过同格其他物品，且不能隔格拾取。
func TestPickupSelectedItem(t *testing.T) {
	env := newTestEnv(40, 40)
	p := &PlayObject{BaseObject: NewBaseObject("picker", 1)}
	p.Session = &netserver.Session{ID: 1}
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.envir, p.CurrX, p.CurrY = env, 20, 20
	server := &netserver.TCPServer{}
	for id, x := range []int{20, 20, 21} {
		n := int32(id + 1)
		if env.AddGroundItem(&GroundItem{ID: n, Name: "药水", X: x, Y: 20, UserItem: &protocol.UserItem{MakeIndex: n, WIndex: 1}}) == nil {
			t.Fatalf("放置拾取测试物品 %d 失败", n)
		}
	}
	p.HandlePickup(SendMessage{Ident: protocol.CMPickup, Param1: 3}, server)
	if len(p.ItemList) != 0 {
		t.Fatal("指定相邻格物品时不应拾取")
	}
	p.HandlePickup(SendMessage{Ident: protocol.CMPickup, Param1: 2}, server)
	if len(p.ItemList) != 1 || p.ItemList[0].MakeIndex != 2 || env.GetGroundItemAt(20, 20).ID != 1 {
		t.Fatal("服务端应只拾取编号 2，保留同格编号 1")
	}
}
