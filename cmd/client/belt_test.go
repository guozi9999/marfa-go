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

// TestBeltRefill 验证腰带与 48 格背包互斥、消耗后从背包移位补齐、耗尽后保留绑定。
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
	// 移入腰带第 3、4 格后，原背包第 1、2 格应空出且不再重叠。
	if gs.BagItems[0] != nil || gs.BagItems[1] != nil || gs.BagItems[2] == nil {
		t.Fatal("移入物品栏后背包不应再残留原物品")
	}
	if gs.BeltItems[2] == nil || gs.BeltItems[2].MakeIndex != 1 || gs.BeltItems[3] == nil || gs.BeltItems[3].MakeIndex != 2 {
		t.Fatal("物品未正确放入目标物品栏格")
	}
	h.HandleMessage(protocol.MakeDefaultMsg(protocol.SMDelItem, 1, 0, 0, 0), "", "")
	if gs.BeltItems[2] == nil || gs.BeltItems[2].MakeIndex != 3 || gs.BeltItems[3] == nil || gs.BeltItems[3].MakeIndex != 2 {
		t.Fatal("消耗后未正确从背包补位到空物品栏格")
	}
	if gs.BagItems[2] != nil {
		t.Fatal("补位到物品栏的物品不应继续残留在背包中")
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
	if gs.FindBagItemByMakeIndex(4) >= 0 {
		t.Fatal("直接补入物品栏的新物品不应同时出现在背包中")
	}
	s.loadAssistSettings("local", "a", "乙")
	if gs.BeltItems[2] != nil {
		t.Fatal("跨角色绑定")
	}
	if gs.FindBagItemByMakeIndex(4) < 0 {
		t.Fatal("切换无腰带绑定的角色时原物品不应丢失")
	}
}

// TestBagPlusBeltCapacity54 验证 48 格背包 + 6 格物品栏 = 54 件完整同步、重登顺序、耐久更新与内挂保护。
func TestBagPlusBeltCapacity54(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AppData", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)

	// 先为角色保存 6 格物品栏绑定。
	saver := &PlayScene{State: NewGameState()}
	saver.loadAssistSettings("local", "acct", "满包角色")
	for slot := range protocol.BeltSlots {
		saver.State.beltTypes[slot] = uint16(100 + slot)
	}
	saver.saveAssistSettings()

	// 构造 54 件物品：48 把木剑 + 6 瓶不同药品，模拟登录时 SMBagItems 先于 SMLogon/loadAssistSettings 到达。
	s := NewPlayScene(nil, &engine.ResourceManager{}, "")
	gs := s.State
	h := &NetHandler{playScene: s}
	gs.ItemDefs[1] = &ClientItemDef{Name: "木剑", StdMode: 5}
	for slot := range protocol.BeltSlots {
		gs.ItemDefs[100+slot] = &ClientItemDef{Name: "药品", StdMode: 0, AC: 50}
	}
	buf := make([]byte, 2+protocol.MaxBagItem*protocol.ItemInstanceSize)
	buf[0] = byte(protocol.MaxBagItem)
	for i := range protocol.BagGridSlots {
		protocol.PutItemInstance(buf[2+i*protocol.ItemInstanceSize:], &protocol.UserItem{
			WIndex: 1, MakeIndex: int32(1000 + i), Dura: 5000, DuraMax: 5000,
		})
	}
	for slot := range protocol.BeltSlots {
		off := 2 + (protocol.BagGridSlots+slot)*protocol.ItemInstanceSize
		protocol.PutItemInstance(buf[off:], &protocol.UserItem{
			WIndex: uint16(100 + slot), MakeIndex: int32(2000 + slot), Dura: 20000, DuraMax: 20000,
		})
	}

	gs.ParseBagItems(string(buf))
	s.loadAssistSettings("local", "acct", "满包角色")

	// 核对 48 格背包全部是木剑，6 格物品栏全部是对应药品，无重叠且无丢失。
	seen := make(map[int32]bool)
	for i, it := range gs.BagItems {
		if it == nil || it.Idx != 1 {
			t.Fatalf("背包第 %d 格期望木剑，实际=%v", i, it)
		}
		seen[it.MakeIndex] = true
	}
	for slot, it := range gs.BeltItems {
		wantIdx := uint16(100 + slot)
		if it == nil || it.Idx != wantIdx {
			t.Fatalf("物品栏第 %d 格期望 WIndex=%d，实际=%v", slot, wantIdx, it)
		}
		if seen[it.MakeIndex] {
			t.Fatalf("物品 %d 同时出现在背包与物品栏中", it.MakeIndex)
		}
		seen[it.MakeIndex] = true
	}
	if len(seen) != protocol.MaxBagItem {
		t.Fatalf("总物品数 = %d，期望 %d", len(seen), protocol.MaxBagItem)
	}

	// 核对 SMDuraChange 能更新物品栏中物品的持久。
	h.HandleMessage(protocol.MakeDefaultMsg(protocol.SMDuraChange, 2000, 18000, 20000, 0), "", "")
	if gs.BeltItems[0].Dura != 18000 {
		t.Fatalf("物品栏持久未更新: got %d, want 18000", gs.BeltItems[0].Dura)
	}

	// 核对 48 格背包已满且物品栏第 2 格空出时，SMAddItem 可直接补入物品栏第 2 格。
	h.HandleMessage(protocol.MakeDefaultMsg(protocol.SMDelItem, 2002, 0, 0, 0), "", "")
	if gs.BeltItems[2] != nil {
		t.Fatal("物品栏第 3 格应已清空")
	}
	var addRaw [protocol.ItemInstanceSize]byte
	protocol.PutItemInstance(addRaw[:], &protocol.UserItem{WIndex: 102, MakeIndex: 2999})
	h.HandleMessage(protocol.MakeDefaultMsg(protocol.SMAddItem, 2999, 0, 0, 0), string(addRaw[:]), "")
	if gs.BeltItems[2] == nil || gs.BeltItems[2].MakeIndex != 2999 {
		t.Fatal("背包满 48 格时新物品未直接补入空物品栏格")
	}

	// 核对内挂自动保护能使用仅存在于物品栏中的药品。
	gs.MySelf = NewActor(1, 10, 10, 0)
	gs.HP, gs.MaxHP = 10, 100
	s.protection.rules[protectHealth] = protectionRule{Enabled: true, Threshold: 50, Interval: 1000, Priority: 1}
	var usedID int32
	s.sendUseItem = func(id int32) { usedID = id }
	s.updateProtection(2000)
	if usedID < 2000 {
		t.Fatalf("内挂自动保护未使用物品栏药品: usedID=%d", usedID)
	}
}
