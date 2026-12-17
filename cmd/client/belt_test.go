// 验证腰带绑定、增量补位和重登恢复。
package main

import (
	"github.com/pyq0109/mirgo/internal/protocol"
	"testing"
)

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
