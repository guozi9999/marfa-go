// 验证腰带快捷键、绑定、增量补位和重登恢复。
package main

import (
	"testing"

	"github.com/guozi9999/marfago/internal/engine"
	"github.com/guozi9999/marfago/internal/protocol"
)

// TestWorldMapBeltKeys 验证查看大地图时每次按下数字键只使用一次对应物品。
func TestWorldMapBeltKeys(t *testing.T) {
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	s.OnKey(keyTab, 1)
	var used []int32
	s.sendUseItem = func(id int32) { used = append(used, id) }
	for slot := range s.State.BeltItems {
		id := int32(100 + slot)
		s.State.BeltItems[slot] = &BagItem{MakeIndex: id, Def: &ClientItemDef{}}
		key := '1' + slot
		s.OnKey(key, 1)
		s.OnKey(key, 2)
		s.OnKey(key, 0)
		if !s.showWorldMap || len(used) != slot+1 || used[slot] != id {
			t.Fatalf("腰带第%d格，大地图显示=%v，使用记录=%v", slot+1, s.showWorldMap, used)
		}
	}
	s.OnKey('B', 1)
	if s.State.ShowBag {
		t.Fatal("大地图应拦截背包快捷键")
	}
	s.OnKey(keyTab, 1)
	if s.showWorldMap {
		t.Fatal("再次按 Tab 应关闭大地图")
	}
}

// TestBeltRefill 验证同种物品不会重复占格，耗尽后保留绑定。
func TestBeltRefill(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AppData", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	s := &PlayScene{State: NewGameState()}
	s.loadAssistSettings("local", "a", "甲")
	gs := s.State
	h := &NetHandler{playScene: s}
	gs.ItemDefs[1] = &ClientItemDef{Name: "红药"}
	for i := range 3 {
		gs.BagItems[i] = &BagItem{Idx: 1, MakeIndex: int32(i + 1), Def: gs.ItemDefs[1]}
	}
	for i := range 2 {
		s.itemMove.Begin(i, gs.BagItems[i])
		gs.BagItems[i] = nil
		s.beltClick(i + 2)
	}
	h.HandleMessage(protocol.MakeDefaultMsg(protocol.SMDelItem, 1, 0, 0, 0), "", "")
	if gs.BeltItems[2] != gs.BagItems[2] || gs.BeltItems[3] != gs.BagItems[1] {
		t.Fatal("错误占用其他腰带格")
	}
	if gs.BagItems[2] == nil || gs.BagItems[1] == nil {
		t.Fatal("腰带物品应仍显示在背包中")
	}
	for _, id := range []int32{2, 3} {
		h.HandleMessage(protocol.MakeDefaultMsg(protocol.SMDelItem, id, 0, 0, 0), "", "")
	}
	s.loadAssistSettings("local", "a", "甲")
	gs.packDrugs = map[uint16]uint16{8: 1}
	gs.BagItems[5] = &BagItem{Idx: 8, MakeIndex: 55}
	var sent int32
	s.sendPackedDrug = func(id int32, drug uint16) {
		if drug == 1 {
			sent = id
		}
	}
	s.useBeltSlot(2)
	if sent != 55 {
		t.Fatal("快捷键未选择药包")
	}
	var raw [protocol.ItemInstanceSize]byte
	protocol.PutItemInstance(raw[:], &protocol.UserItem{WIndex: 1, MakeIndex: 4})
	h.HandleMessage(protocol.MakeDefaultMsg(protocol.SMAddItem, 4, 0, 0, 0), string(raw[:]), "")
	if gs.BeltItems[2] == nil || gs.BeltItems[2].MakeIndex != 4 || gs.BeltItems[3] != nil {
		t.Fatal("重登后补位失败")
	}
	s.loadAssistSettings("local", "a", "乙")
	if gs.BeltItems[2] != nil {
		t.Fatal("跨角色绑定")
	}
}
