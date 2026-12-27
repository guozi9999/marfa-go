// 本文件验证物品槽、物品使用与装备属性。
package main

import (
	"bufio"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guozi9999/marfago/internal/netserver"
	"github.com/guozi9999/marfago/internal/protocol"
)

// ClFunc.pas:618-634 是 StdMode→装备槽 的权威映射表。
func TestGetEquipSlotMapping(t *testing.T) {
	cases := []struct {
		stdMode byte
		want    int
	}{
		{5, protocol.UWeapon}, {6, protocol.UWeapon},
		{10, protocol.UDress}, {11, protocol.UDress},
		{15, protocol.UHelmet}, {16, protocol.UHelmet},
		{19, protocol.UNecklace}, {20, protocol.UNecklace}, {21, protocol.UNecklace},
		{22, protocol.URingL}, {23, protocol.URingL},
		{24, protocol.UArmRingL}, {26, protocol.UArmRingL},
		{28, protocol.URightHand}, {29, protocol.URightHand}, {30, protocol.URightHand},
		{25, protocol.UBujuk}, {51, protocol.UBujuk},
		{52, protocol.UBoots}, {62, protocol.UBoots},
		{53, protocol.UCharm}, {63, protocol.UCharm},
		{55, protocol.UCharm}, {57, protocol.UCharm}, {59, protocol.UCharm},
		{54, protocol.UBelt}, {64, protocol.UBelt},
		{0, -1}, {99, -1},
	}
	for _, c := range cases {
		if got := getEquipSlot(c.stdMode); got != c.want {
			t.Errorf("getEquipSlot(%d) = %d, want %d", c.stdMode, got, c.want)
		}
	}
}

func TestValidEquipSlot(t *testing.T) {
	// 双槽物品可装备任一侧 (FState:3300-3318)。
	if !validEquipSlot(22, protocol.URingL) || !validEquipSlot(23, protocol.URingR) {
		t.Error("rings should fit either ring slot")
	}
	if !validEquipSlot(24, protocol.UArmRingL) || !validEquipSlot(26, protocol.UArmRingR) {
		t.Error("bracelets should fit either bracelet slot")
	}
	if validEquipSlot(22, protocol.UArmRingL) {
		t.Error("ring must not fit bracelet slot")
	}
	if !validEquipSlot(25, protocol.UArmRingL) || !validEquipSlot(25, protocol.UBujuk) || validEquipSlot(25, protocol.UArmRingR) {
		t.Error("护身符和药粉只可放入左手镯位或护符槽")
	}
	// 单槽物品只能装备主槽位。
	if !validEquipSlot(15, protocol.UHelmet) || validEquipSlot(15, protocol.UNecklace) {
		t.Error("helmet fits only UHelmet")
	}
	if !validEquipSlot(52, protocol.UBoots) || validEquipSlot(52, protocol.UBelt) {
		t.Error("boots fit only UBoots")
	}
	if validEquipSlot(0, protocol.UDress) {
		t.Error("unmappable StdMode fits no slot")
	}
}

// newTestPlayer 构造带空会话的测试玩家（sysMsg 等发送路径安全）。
func newTestPlayer() (*PlayObject, *netserver.TCPServer) {
	p := &PlayObject{BaseObject: NewBaseObject("tester", 1)}
	p.Session = &netserver.Session{ID: 1}
	return p, &netserver.TCPServer{}
}

// TestGoldShape 金币堆外观阈值（Delphi GetGoldShape，M2Share.pas:3568-3576）。
func TestGoldShape(t *testing.T) {
	cases := []struct{ gold, want int }{
		{1, 112}, {29, 112}, {30, 113}, {69, 113}, {70, 114},
		{299, 114}, {300, 115}, {999, 115}, {1000, 116}, {5000, 116},
	}
	for _, c := range cases {
		if got := goldShape(c.gold); got != c.want {
			t.Errorf("goldShape(%d) = %d, want %d", c.gold, got, c.want)
		}
	}
}

// TestAddGroundItemGoldMerge 金币合并（Envir.pas:205-228）：
// 同格合并 ≤2000；超限不合并；外观随数量变化。
func TestAddGroundItemGoldMerge(t *testing.T) {
	env := newTestEnv(40, 40)
	now := time.Now().UnixMilli()

	first := &GroundItem{ID: 1, Name: "金币", X: 10, Y: 10, Gold: 500, DropTick: now}
	if placed := env.AddGroundItem(first); placed != first {
		t.Fatal("first gold pile should be placed as new")
	}
	if first.Looks != 115 {
		t.Errorf("500 gold looks = %d, want 115", first.Looks)
	}

	// 合并：500+1500 = 2000 恰好不超限。
	second := &GroundItem{ID: 2, Name: "金币", X: 10, Y: 10, Gold: 1500, DropTick: now}
	if placed := env.AddGroundItem(second); placed != first {
		t.Fatal("second pile should merge into first")
	}
	if first.Gold != 2000 || first.Looks != 116 {
		t.Errorf("merged pile = %d gold looks=%d, want 2000/116", first.Gold, first.Looks)
	}
	if len(env.GroundItems) != 1 {
		t.Fatalf("ground items = %d, want 1", len(env.GroundItems))
	}

	// 再堆 1 金币：2001 > 2000，另起新堆。
	third := &GroundItem{ID: 3, Name: "金币", X: 10, Y: 10, Gold: 1, DropTick: now}
	if placed := env.AddGroundItem(third); placed != third {
		t.Fatal("over-cap gold should start a new pile")
	}
	if len(env.GroundItems) != 2 {
		t.Fatalf("ground items = %d, want 2", len(env.GroundItems))
	}
}

// TestAddGroundItemCellCap 每格地面物品 ≤5 件（Envir.pas:230-234）。
func TestAddGroundItemCellCap(t *testing.T) {
	env := newTestEnv(40, 40)
	now := time.Now().UnixMilli()
	for i := range 5 {
		gi := &GroundItem{ID: int32(i + 1), Name: "金创药", X: 5, Y: 5, DropTick: now}
		if env.AddGroundItem(gi) == nil {
			t.Fatalf("item %d should be placed", i+1)
		}
	}
	sixth := &GroundItem{ID: 6, Name: "金创药", X: 5, Y: 5, DropTick: now}
	if env.AddGroundItem(sixth) != nil {
		t.Fatal("6th item in same cell should be rejected")
	}
	if len(env.GroundItems) != 5 {
		t.Fatalf("ground items = %d, want 5", len(env.GroundItems))
	}
	// 相邻格不受影响。
	other := &GroundItem{ID: 7, Name: "金创药", X: 6, Y: 5, DropTick: now}
	if env.AddGroundItem(other) == nil {
		t.Fatal("adjacent cell should accept item")
	}
}

// TestCheckItemNeed 装备需求全分支（ObjBase.pas:23001-23260）。
func TestCheckItemNeed(t *testing.T) {
	p := &PlayObject{BaseObject: NewBaseObject("tester", 1)}
	p.WAbil.Level = 30
	p.WAbil.DC = 20 << 16
	p.WAbil.MC = 10 << 16
	p.WAbil.SC = 5 << 16
	p.ReNewLevel = 2
	p.CreditPoint = 50
	p.Job = 0

	cases := []struct {
		name string
		def  ItemDef
		want bool
	}{
		{"Need0 等级满足", ItemDef{Need: 0, NeedLevel: 30}, true},
		{"Need0 等级不足", ItemDef{Need: 0, NeedLevel: 31}, false},
		{"Need1 DC满足", ItemDef{Need: 1, NeedLevel: 20}, true},
		{"Need1 DC不足", ItemDef{Need: 1, NeedLevel: 21}, false},
		{"Need2 MC满足", ItemDef{Need: 2, NeedLevel: 10}, true},
		{"Need3 SC满足", ItemDef{Need: 3, NeedLevel: 5}, true},
		{"Need4 转生满足", ItemDef{Need: 4, NeedLevel: 2}, true},
		{"Need4 转生不足", ItemDef{Need: 4, NeedLevel: 3}, false},
		{"Need5 声望满足", ItemDef{Need: 5, NeedLevel: 50}, true},
		{"Need5 声望不足", ItemDef{Need: 5, NeedLevel: 51}, false},
		{"Need6 无行会", ItemDef{Need: 6}, false},
		{"Need8 会员系统未实装", ItemDef{Need: 8}, false},
		{"Need10 职业+等级满足", ItemDef{Need: 10, NeedLevel: 0 | 30<<16}, true},
		{"Need10 职业不符", ItemDef{Need: 10, NeedLevel: 1 | 30<<16}, false},
		{"Need11 职业+DC", ItemDef{Need: 11, NeedLevel: 0 | 20<<16}, true},
		{"Need40 转生+等级", ItemDef{Need: 40, NeedLevel: 2 | 30<<16}, true},
		{"Need40 转生不足", ItemDef{Need: 40, NeedLevel: 3 | 30<<16}, false},
		{"Need44 转生+声望", ItemDef{Need: 44, NeedLevel: 2 | 50<<16}, true},
		{"GEEM2 Need200 无需求", ItemDef{Need: 200, NeedLevel: 0}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := p.checkItemNeed(&c.def); got != c.want {
				t.Errorf("checkItemNeed(%+v) = %v, want %v", c.def, got, c.want)
			}
		})
	}

	// 行会/城堡分支。
	p.GuildName = "测试行会"
	p.GuildRank = "掌门人"
	if !p.checkItemNeed(&ItemDef{Need: 6}) {
		t.Error("Need6 with guild should pass")
	}
	if !p.checkItemNeed(&ItemDef{Need: 60}) {
		t.Error("Need60 guild master should pass")
	}
	p.GuildRank = "成员"
	if p.checkItemNeed(&ItemDef{Need: 60}) {
		t.Error("Need60 non-master should fail")
	}
}

// TestCanTakeOffItem 四道禁脱校验（ObjBase.pas:17119-17151）。
func TestCanTakeOffItem(t *testing.T) {
	p, _ := newTestPlayer()
	p.ItemDB = newTestItemDB(ItemDef{Idx: 10, Name: "戒指", StdMode: 22, Reserved: 0})

	item := &protocol.UserItem{MakeIndex: 1, WIndex: 10}
	def := p.ItemDB.GetByIdx(10)

	// 普通物品可脱。
	if !p.canTakeOffItem(item, def) {
		t.Fatal("plain item should be removable")
	}
	// 首饰封印 btValue[7]≠0 禁脱。
	item.BtValue[7] = 1
	if p.canTakeOffItem(item, def) {
		t.Fatal("sealed accessory should be locked")
	}
	// 解锁药绕过封印。
	p.UserUnLockDurg = true
	if !p.canTakeOffItem(item, def) {
		t.Fatal("unlock potion should bypass seal")
	}
	item.BtValue[7] = 0
	p.UserUnLockDurg = false

	// Reserved&2 禁脱（可被解锁药绕过）。
	def.Reserved = 2
	if p.canTakeOffItem(item, def) {
		t.Fatal("Reserved&2 should be locked")
	}
	p.UserUnLockDurg = true
	if !p.canTakeOffItem(item, def) {
		t.Fatal("unlock potion should bypass Reserved&2")
	}
	p.UserUnLockDurg = false

	// Reserved&4 永久禁脱（解锁药无效）。
	def.Reserved = 4
	if p.canTakeOffItem(item, def) {
		t.Fatal("Reserved&4 should be permanently locked")
	}
	def.Reserved = 0

	// 禁脱列表。
	p.ItemDB.DisableTakeOff[10] = true
	if p.canTakeOffItem(item, def) {
		t.Fatal("disable-takeoff list item should be locked")
	}
}

// TestUsePackItem StdMode 31 解包（ObjBase.pas:17394-17413）：
// (count+6-1) ≤ maxBag 校验 + 发 6 件 + 消耗打包物品。
func TestUsePackItem(t *testing.T) {
	p, srv := newTestPlayer()
	p.ItemDB = newTestItemDB(
		ItemDef{Idx: 1, Name: "打包药材", StdMode: 31, AniCount: 0, Shape: 100},
		ItemDef{Idx: 2, Name: "强效金创药", StdMode: 0},
	)
	p.ItemDB.UnbindList[100] = "强效金创药"
	p.Engine = &UserEngine{nextItemID: 1000, Config: &ServerConfig{}}
	p.ItemList = []*protocol.UserItem{{MakeIndex: 5, WIndex: 1}}

	def := p.ItemDB.GetByIdx(1)
	if !p.usePackItem(def, 0, srv) {
		t.Fatal("unpack should succeed")
	}
	if len(p.ItemList) != 6 {
		t.Fatalf("bag = %d items, want 6", len(p.ItemList))
	}
	for _, it := range p.ItemList {
		if it.WIndex != 2 {
			t.Fatalf("unbound item WIndex = %d, want 2", it.WIndex)
		}
	}

	// 背包空位不足（count+6-1 > maxBag=54）拒绝且不消耗。
	p2, srv2 := newTestPlayer()
	p2.ItemDB = p.ItemDB
	p2.Engine = &UserEngine{nextItemID: 2000, Config: &ServerConfig{}}
	maxBag := p2.Engine.Config.GetMaxBagSlots()
	if maxBag != protocol.MaxBagItem {
		t.Fatalf("default maxBag = %d, want %d", maxBag, protocol.MaxBagItem)
	}
	fillCount := maxBag - 5
	for i := range fillCount {
		p2.ItemList = append(p2.ItemList, &protocol.UserItem{MakeIndex: int32(i + 10), WIndex: 2})
	}
	p2.ItemList = append(p2.ItemList, &protocol.UserItem{MakeIndex: 99, WIndex: 1})
	if p2.usePackItem(p2.ItemDB.GetByIdx(1), fillCount, srv2) {
		t.Fatal("unpack should fail with insufficient bag space")
	}
	if len(p2.ItemList) != fillCount+1 {
		t.Fatalf("bag unchanged = %d, want %d", len(p2.ItemList), fillCount+1)
	}

	// 无解包表项 → 失败。
	p3, srv3 := newTestPlayer()
	p3.ItemDB = newTestItemDB(ItemDef{Idx: 1, Name: "神秘包", StdMode: 31, AniCount: 0, Shape: 99})
	p3.Engine = &UserEngine{nextItemID: 3000, Config: &ServerConfig{}}
	p3.ItemList = []*protocol.UserItem{{MakeIndex: 5, WIndex: 1}}
	if p3.usePackItem(p3.ItemDB.GetByIdx(1), 0, srv3) {
		t.Fatal("unpack without unbind entry should fail")
	}
}

// TestQuestCheckItemAndTake CHECKITEM 记录最高耐久实例，
// TAKECHECKITEM 精确扣除（ObjBase.pas:24539-24619）。
func TestQuestCheckItemAndTake(t *testing.T) {
	p, srv := newTestPlayer()
	p.ItemDB = newTestItemDB(ItemDef{Idx: 20, Name: "肉", StdMode: 40})
	p.ItemList = []*protocol.UserItem{
		{MakeIndex: 1, WIndex: 20, Dura: 100},
		{MakeIndex: 2, WIndex: 20, Dura: 900},
		{MakeIndex: 3, WIndex: 20, Dura: 500},
	}

	n, best := p.questCheckItem("肉")
	if n != 3 || best == nil || best.MakeIndex != 2 {
		t.Fatalf("questCheckItem = (%d,%v), want (3, MakeIndex=2)", n, best)
	}

	p.questTakeCheckItem(srv)
	if len(p.ItemList) != 2 {
		t.Fatalf("bag = %d after take, want 2", len(p.ItemList))
	}
	for _, it := range p.ItemList {
		if it.MakeIndex == 2 {
			t.Fatal("taken item should be MakeIndex=2")
		}
	}
}

// TestIncGold 金币上限整体拒收（ObjBase.pas:1978-1987）。
func TestIncGold(t *testing.T) {
	p, _ := newTestPlayer()
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.Gold = 9999999
	if p.incGold(1) != true {
		t.Fatal("9999999+1 should succeed")
	}
	if p.Gold != 10000000 {
		t.Fatalf("gold = %d, want 10000000", p.Gold)
	}
	if p.incGold(1) != false {
		t.Fatal("over-cap incGold should fail without partial accept")
	}
	if p.Gold != 10000000 {
		t.Fatalf("gold unchanged = %d", p.Gold)
	}
}

// TestStoragePassword 仓库密码流程（ObjBase.pas:7229-7323）：
// 4-7 位、设置后上锁、解锁、错 >3 次锁定。
func TestStoragePassword(t *testing.T) {
	p, srv := newTestPlayer()

	p.setStoragePassword(srv, "abc") // 太短
	if p.StoragePassword != "" {
		t.Fatal("3-char password should be rejected")
	}
	p.setStoragePassword(srv, "12345678") // 太长
	if p.StoragePassword != "" {
		t.Fatal("8-char password should be rejected")
	}
	p.setStoragePassword(srv, "abcd")
	if p.StoragePassword != "abcd" || !p.StoragePwdLocked {
		t.Fatal("valid password should be set and lock storage")
	}
	p.setStoragePassword(srv, "xxxx") // 重复设置
	if p.StoragePassword != "abcd" {
		t.Fatal("second set should be rejected")
	}

	// 错误解锁 4 次 → 仍锁定；正确密码解锁。
	for range 4 {
		p.unlockStorage(srv, "wrong")
	}
	if !p.StoragePwdLocked {
		t.Fatal("storage should stay locked after wrong attempts")
	}
	p.unlockStorage(srv, "abcd")
	if p.StoragePwdLocked {
		t.Fatal("correct password should unlock")
	}

	// 修改密码。
	p.changeStoragePassword(srv, "wrong", "efgh")
	if p.StoragePassword != "abcd" {
		t.Fatal("change with wrong old password should fail")
	}
	p.changeStoragePassword(srv, "abcd", "efgh")
	if p.StoragePassword != "efgh" {
		t.Fatal("change with correct old password should succeed")
	}
}

// TestCheckItemsNeedAutoTakeOff Need 6/7/60/70 复查与自动脱下
// （ObjBase.pas:6622-6666/25985+）。
func TestCheckItemsNeedAutoTakeOff(t *testing.T) {
	p, srv := newTestPlayer()
	p.ItemDB = newTestItemDB(
		ItemDef{Idx: 30, Name: "行会戒指", StdMode: 22, Need: 6},
		ItemDef{Idx: 31, Name: "普通戒指", StdMode: 22, Need: 0},
	)
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.GuildName = ""
	p.UseItems[protocol.URingL] = &protocol.UserItem{MakeIndex: 1, WIndex: 30}
	p.UseItems[protocol.URingR] = &protocol.UserItem{MakeIndex: 2, WIndex: 31}

	p.checkAutoTakeOff(srv)

	if p.UseItems[protocol.URingL] != nil {
		t.Fatal("guild item should be auto-removed without guild")
	}
	if p.UseItems[protocol.URingR] == nil {
		t.Fatal("plain item should stay equipped")
	}
	if len(p.ItemList) != 1 || p.ItemList[0].MakeIndex != 1 {
		t.Fatal("removed guild item should go to bag")
	}
}

// TestFoodHungerStatus 食物（StdMode 1）饥饿度 += DuraMax/10 上限 5000
// （ObjBase.pas:23371-23379）。
func TestFoodHungerStatus(t *testing.T) {
	p, srv := newTestPlayer()
	p.ItemDB = newTestItemDB(ItemDef{Idx: 40, Name: "烤肉", StdMode: 1, DuraMax: 3000})
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.HungerStatus = 4900
	p.ItemList = []*protocol.UserItem{{MakeIndex: 1, WIndex: 40, Dura: 3000}}

	msg := SendMessage{Param1: 1}
	p.HandleEatItem(msg, srv)

	if len(p.ItemList) != 0 {
		t.Fatal("food should be consumed")
	}
	if p.HungerStatus != 5000 {
		t.Fatalf("hunger = %d, want capped 5000", p.HungerStatus)
	}
}

// TestDropDeathItemsPvP 被玩家杀默认不掉装备（Delphi
// boKillByHumanDropUseItem=False）；被怪杀才掉。
func TestDropDeathItemsPvP(t *testing.T) {
	srv := &netserver.TCPServer{}
	newPlayer := func() *PlayObject {
		p := &PlayObject{BaseObject: NewBaseObject("victim", 1)}
		p.Session = &netserver.Session{ID: 1}
		p.ItemDB = newTestItemDB(ItemDef{Idx: 50, Name: "铁剑", StdMode: 5})
		p.Engine = &UserEngine{Config: &ServerConfig{}}
		p.envir = newTestEnv(40, 40)
		p.UseItems[protocol.UWeapon] = &protocol.UserItem{MakeIndex: 1, WIndex: 50}
		return p
	}

	// PvP：装备保留。
	p1 := newPlayer()
	p1.DropDeathItems(srv, false)
	if p1.UseItems[protocol.UWeapon] == nil {
		t.Fatal("PvP death should keep equipment (Delphi default)")
	}

	// PvE：多次尝试后装备应按概率掉落（1/30）。
	dropped := 0
	for range 300 {
		p := newPlayer()
		p.DropDeathItems(srv, true)
		if p.UseItems[protocol.UWeapon] == nil {
			dropped++
		}
	}
	if dropped == 0 {
		t.Fatal("PvE death should drop equipment with 1/30 probability")
	}
	if dropped > 60 {
		t.Fatalf("PvE drop count %d too high for 1/30 rate", dropped)
	}
}

// TestDropDeathItemsReserved Reserved&8 死亡销毁；Reserved&2（即
// Delphi "Reserved and 10" 检查中存活的位）死亡保护
// （ObjBase.pas:20689-20763，修正原版"地上副本+身上仍装备"复制 bug
// 为落地前拦截）。
func TestDropDeathItemsReserved(t *testing.T) {
	srv := &netserver.TCPServer{}
	newPlayer := func(reserved int) *PlayObject {
		p := &PlayObject{BaseObject: NewBaseObject("victim", 1)}
		p.Session = &netserver.Session{ID: 1}
		p.ItemDB = newTestItemDB(ItemDef{Idx: 50, Name: "铁剑", StdMode: 5, Reserved: reserved})
		p.Engine = &UserEngine{Config: &ServerConfig{}}
		p.envir = newTestEnv(40, 40)
		p.UseItems[protocol.UWeapon] = &protocol.UserItem{MakeIndex: 1, WIndex: 50}
		return p
	}

	// &8：跑多次确保销毁（不受 1/30 概率影响）。
	for range 5 {
		p := newPlayer(8)
		p.DropDeathItems(srv, true)
		if p.UseItems[protocol.UWeapon] != nil {
			t.Fatal("Reserved&8 item should be destroyed on death")
		}
		if len(p.envir.GroundItems) != 0 {
			t.Fatal("Reserved&8 item should not land on ground")
		}
	}

	// &2（Reserved and 10 ≠ 0 的存活位）：始终保留在身上，不落地。
	for range 300 {
		p := newPlayer(2)
		p.DropDeathItems(srv, true)
		if p.UseItems[protocol.UWeapon] == nil {
			t.Fatal("Reserved&2 item should stay equipped on death")
		}
		if len(p.envir.GroundItems) != 0 {
			t.Fatal("Reserved&2 item should never land on ground")
		}
	}
}

// TestBaseHitSpeed 验证职业基础攻速与装备叠加，重算时不会累积。
func TestBaseHitSpeed(t *testing.T) {
	for job, base := range []int{5, 0, 0} {
		p := NewPlayObject(nil, "tester", 1)
		p.Job = byte(job)
		p.RecalcAbilitys()
		if p.HitSpeed != base {
			t.Fatalf("职业 %d 的基础攻速为 %d，期望 %d", job, p.HitSpeed, base)
		}
		p.ItemDB = &ItemDB{byIdx: map[int]*ItemDef{1: {StdMode: 21, AC: 2}}}
		p.UseItems[protocol.UNecklace] = &protocol.UserItem{WIndex: 1, Dura: 1000}
		p.RecalcAbilitys()
		p.RecalcAbilitys()
		if p.HitSpeed != base+2 {
			t.Fatalf("职业 %d 装备后的攻速为 %d，期望 %d", job, p.HitSpeed, base+2)
		}
	}
}

// TestWindSetHitSpeed 验证狂风套三件的攻速叠加和耐久归零后的重算。
func TestWindSetHitSpeed(t *testing.T) {
	p := NewPlayObject(nil, "tester", 1)
	p.ItemDB = &ItemDB{byIdx: map[int]*ItemDef{
		144: {StdMode: 23, AC: 2},
		146: {StdMode: 21, AC: 4},
	}}
	p.UseItems[protocol.UNecklace] = &protocol.UserItem{WIndex: 146, Dura: 8000}
	p.UseItems[protocol.URingL] = &protocol.UserItem{WIndex: 144, Dura: 5000}
	p.UseItems[protocol.URingR] = &protocol.UserItem{WIndex: 144, Dura: 5000}
	p.RecalcAbilitys()
	if p.HitSpeed != 13 {
		t.Fatalf("狂风套总攻速为 %d，期望 13", p.HitSpeed)
	}
	p.UseItems[protocol.URingL].Dura = 0
	p.RecalcAbilitys()
	if p.HitSpeed != 11 {
		t.Fatalf("一枚戒指耐久归零后总攻速为 %d，期望 11", p.HitSpeed)
	}
}

// TestSetBonuses 验证记忆/魔血/虹魔/祈祷四套按老版本 Shape 与 AniCount 结算。
func TestSetBonuses(t *testing.T) {
	newPlayer := func() *PlayObject {
		p := NewPlayObject(nil, "tester", 1)
		p.WAbil.Level = 50
		p.ItemDB = newTestItemDB(
			ItemDef{Idx: 1, Name: "记忆戒指", StdMode: 22, Shape: 122},
			ItemDef{Idx: 2, Name: "记忆项链", StdMode: 19, Shape: 123},
			ItemDef{Idx: 3, Name: "记忆手镯", StdMode: 24, Shape: 124},
			ItemDef{Idx: 4, Name: "记忆头盔", StdMode: 15, Shape: 125},
			ItemDef{Idx: 5, Name: "魔血戒指", StdMode: 22, Shape: 133, AniCount: 25},
			ItemDef{Idx: 6, Name: "魔血手镯", StdMode: 26, Shape: 134, AniCount: 25},
			ItemDef{Idx: 7, Name: "魔血项链", StdMode: 20, Shape: 135, AniCount: 25},
			ItemDef{Idx: 8, Name: "虹魔戒指", StdMode: 22, Shape: 136, AniCount: 5},
			ItemDef{Idx: 9, Name: "虹魔手镯", StdMode: 26, Shape: 137, AniCount: 5},
			ItemDef{Idx: 10, Name: "虹魔项链", StdMode: 20, Shape: 138, AniCount: 5},
			ItemDef{Idx: 11, Name: "祈祷手镯", StdMode: 26, Shape: 126},
			ItemDef{Idx: 12, Name: "祈祷项链", StdMode: 21, Shape: 127},
			ItemDef{Idx: 13, Name: "祈祷戒指", StdMode: 22, Shape: 128},
			ItemDef{Idx: 14, Name: "祈祷头盔", StdMode: 15, Shape: 129},
		)
		return p
	}

	t.Run("记忆套", func(t *testing.T) {
		p := newPlayer()
		// 两枚记忆戒指 + 项链 + 头盔不能凑数，必须手镯槽也有一件。
		p.UseItems[protocol.URingL] = &protocol.UserItem{WIndex: 1, Dura: 5000}
		p.UseItems[protocol.URingR] = &protocol.UserItem{WIndex: 1, Dura: 5000}
		p.UseItems[protocol.UNecklace] = &protocol.UserItem{WIndex: 2, Dura: 5000}
		p.UseItems[protocol.UHelmet] = &protocol.UserItem{WIndex: 4, Dura: 5000}
		p.RecalcAbilitys()
		if p.HasRecallSuite {
			t.Fatal("缺少手镯时不应触发记忆套")
		}
		p.UseItems[protocol.UArmRingL] = &protocol.UserItem{WIndex: 3, Dura: 5000}
		p.RecalcAbilitys()
		if !p.HasRecallSuite {
			t.Fatal("4 件记忆套应触发行会传送")
		}
		p.UseItems[protocol.UArmRingL].Dura = 0
		p.RecalcAbilitys()
		if p.HasRecallSuite {
			t.Fatal("手镯耐久为 0 时不应触发记忆套")
		}
	})

	t.Run("魔血套", func(t *testing.T) {
		p := newPlayer()
		p.RecalcAbilitys()
		baseHP, baseMP := int(p.WAbil.MaxHP), int(p.WAbil.MaxMP)
		p.UseItems[protocol.URingL] = &protocol.UserItem{WIndex: 5, Dura: 5000}
		p.RecalcAbilitys()
		if int(p.WAbil.MaxHP) != baseHP+25 || int(p.WAbil.MaxMP) != baseMP-25 {
			t.Fatalf("单件魔血套 HP=%d MP=%d，期望 %d/%d", p.WAbil.MaxHP, p.WAbil.MaxMP, baseHP+25, baseMP-25)
		}
		p.UseItems[protocol.UArmRingL] = &protocol.UserItem{WIndex: 6, Dura: 5000}
		p.UseItems[protocol.UNecklace] = &protocol.UserItem{WIndex: 7, Dura: 5000}
		p.RecalcAbilitys()
		if int(p.WAbil.MaxHP) != baseHP+125 || int(p.WAbil.MaxMP) != baseMP-125 {
			t.Fatalf("三件魔血套 HP=%d MP=%d，期望 %d/%d", p.WAbil.MaxHP, p.WAbil.MaxMP, baseHP+125, baseMP-125)
		}
	})

	t.Run("虹魔套", func(t *testing.T) {
		p := newPlayer()
		p.RecalcAbilitys()
		baseHit := p.HitPoint
		p.UseItems[protocol.URingL] = &protocol.UserItem{WIndex: 8, Dura: 5000}
		p.RecalcAbilitys()
		if p.HongMoSuite != 5 || p.HitPoint != baseHit {
			t.Fatalf("单件虹魔套吸血=%d 命中=%d", p.HongMoSuite, p.HitPoint)
		}
		p.UseItems[protocol.UArmRingL] = &protocol.UserItem{WIndex: 9, Dura: 5000}
		p.RecalcAbilitys()
		if p.HongMoSuite != 10 {
			t.Fatalf("两件虹魔套吸血=%d，期望 10", p.HongMoSuite)
		}
		p.UseItems[protocol.UNecklace] = &protocol.UserItem{WIndex: 10, Dura: 5000}
		p.RecalcAbilitys()
		if p.HongMoSuite != 15 || p.HitPoint != baseHit+2 {
			t.Fatalf("三件虹魔套吸血=%d 命中=%d，期望 15/%d", p.HongMoSuite, p.HitPoint, baseHit+2)
		}
	})

	t.Run("祈祷套", func(t *testing.T) {
		p := newPlayer()
		p.RecalcAbilitys()
		baseDC, baseSpeed := p.WAbil.DC, p.HitSpeed
		p.UseItems[protocol.UArmRingL] = &protocol.UserItem{WIndex: 11, Dura: 5000}
		p.UseItems[protocol.UNecklace] = &protocol.UserItem{WIndex: 12, Dura: 5000}
		p.UseItems[protocol.URingL] = &protocol.UserItem{WIndex: 13, Dura: 5000}
		p.RecalcAbilitys()
		if p.WAbil.DC != baseDC || p.HitSpeed != baseSpeed {
			t.Fatalf("三件祈祷套不应生效：DC=%d 攻速=%d", p.WAbil.DC, p.HitSpeed)
		}
		p.UseItems[protocol.UHelmet] = &protocol.UserItem{WIndex: 14, Dura: 5000}
		p.RecalcAbilitys()
		if p.WAbil.DC != baseDC+(2|7<<16) || p.HitSpeed != baseSpeed+2 {
			t.Fatalf("四件祈祷套 DC=%d 攻速=%d，期望 %d/%d", p.WAbil.DC, p.HitSpeed, baseDC+(2|7<<16), baseSpeed+2)
		}
	})

	t.Run("神秘物品不误触发", func(t *testing.T) {
		p := newPlayer()
		p.RecalcAbilitys()
		baseHand, baseWeight := p.WAbil.MaxHandWeight, p.WAbil.MaxWeight
		p.ItemDB = newTestItemDB(
			ItemDef{Idx: 15, Name: "神秘戒指", StdMode: 22, Shape: 130},
			ItemDef{Idx: 16, Name: "神秘腰带", StdMode: 26, Shape: 131},
			ItemDef{Idx: 17, Name: "神秘头盔", StdMode: 15, Shape: 132},
		)
		p.UseItems[protocol.URingL] = &protocol.UserItem{WIndex: 15, Dura: 5000}
		p.UseItems[protocol.UArmRingL] = &protocol.UserItem{WIndex: 16, Dura: 5000}
		p.UseItems[protocol.UHelmet] = &protocol.UserItem{WIndex: 17, Dura: 5000}
		p.RecalcAbilitys()
		if p.WAbil.MaxHandWeight != baseHand || p.WAbil.MaxWeight != baseWeight {
			t.Fatalf("神秘物品误触发套装：负重 %d/%d，期望 %d/%d", p.WAbil.MaxHandWeight, p.WAbil.MaxWeight, baseHand, baseWeight)
		}
	})

	t.Run("祈祷套触发神之祈祷", func(t *testing.T) {
		p := newPlayer()
		p.RecalcAbilitys()
		baseDC := p.WAbil.DC
		p.Engine = &UserEngine{Config: &ServerConfig{}}
		p.Engine.Config.Game.SpiritMutiny = true
		p.Engine.Config.Game.SpiritMutinyTime = 60000
		p.UseItems[protocol.UArmRingL] = &protocol.UserItem{WIndex: 11, MakeIndex: 101, Dura: 5000}
		p.UseItems[protocol.UNecklace] = &protocol.UserItem{WIndex: 12, MakeIndex: 102, Dura: 5000}
		p.UseItems[protocol.URingL] = &protocol.UserItem{WIndex: 13, MakeIndex: 103, Dura: 5000}
		p.UseItems[protocol.UHelmet] = &protocol.UserItem{WIndex: 14, MakeIndex: 104, Dura: 5000}
		p.RecalcAbilitys()
		if !p.SpiritSuite {
			t.Fatal("4 件祈祷套应标记 SpiritSuite")
		}
		before := time.Now().UnixMilli()
		p.processSpiritSuite(nil)
		for _, slot := range []int{protocol.UArmRingL, protocol.UNecklace, protocol.URingL, protocol.UHelmet} {
			if p.UseItems[slot] != nil {
				t.Fatalf("槽位 %d 的祈祷装备应被清空", slot)
			}
		}
		if p.SpiritSuite {
			t.Fatal("触发神之祈祷后应清除 SpiritSuite")
		}
		if p.WAbil.DC != baseDC {
			t.Fatalf("清除祈祷套后 DC=%d，期望回到 %d", p.WAbil.DC, baseDC)
		}
		if p.Engine.SpiritMutinyTick < before+59000 || p.Engine.SpiritMutinyTick > before+61000 {
			t.Fatalf("SpiritMutinyTick=%d，期望 now+60000 左右", p.Engine.SpiritMutinyTick)
		}
	})

	t.Run("关闭祈祷叛变开关不触发", func(t *testing.T) {
		p := newPlayer()
		p.Engine = &UserEngine{Config: &ServerConfig{}}
		p.UseItems[protocol.UArmRingL] = &protocol.UserItem{WIndex: 11, Dura: 5000}
		p.UseItems[protocol.UNecklace] = &protocol.UserItem{WIndex: 12, Dura: 5000}
		p.UseItems[protocol.URingL] = &protocol.UserItem{WIndex: 13, Dura: 5000}
		p.UseItems[protocol.UHelmet] = &protocol.UserItem{WIndex: 14, Dura: 5000}
		p.RecalcAbilitys()
		p.processSpiritSuite(nil)
		if p.UseItems[protocol.UArmRingL] == nil || !p.SpiritSuite {
			t.Fatal("关闭开关时不应清空祈祷装备")
		}
		if p.Engine.SpiritMutinyTick != 0 {
			t.Fatal("关闭开关时不应设置叛变时间")
		}
	})
}

// TestTeleportStones 验证三种传送石的落点、耐久结算和客户端切图回包。
func TestTeleportStones(t *testing.T) {
	cases := []struct {
		name, mapName                       string
		dura, wantDura                      uint16
		restrict, missing, blocked, changed bool
	}{
		{name: "比奇传送石", mapName: "0", dura: 20000, wantDura: 19000, changed: true},
		{name: "比奇传送石", mapName: "d501", dura: 20000, wantDura: 20000, missing: true},
		{name: "比奇传送石", mapName: "d501", dura: 20000, wantDura: 20000, blocked: true},
		{name: "盟重传送石", mapName: "3", dura: 20000, wantDura: 19000, changed: true},
		{name: "盟重回城石", mapName: "3", dura: 20000, wantDura: 19000, changed: true},
		{name: "盟重回城石", mapName: "d501", dura: 20000, wantDura: 20000, missing: true},
		{name: "随机传送石", mapName: "d501", dura: 50000, wantDura: 49000, changed: true},
		{name: "随机传送石", mapName: "d501", dura: 1000, wantDura: 0, changed: true},
		{name: "随机传送石", mapName: "d501", dura: 50000, wantDura: 50000, restrict: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server, session, conn := startMinimapServer(t)
			env := newTestEnv(2, 2)
			env.Name, env.Flag.NoRandomMove = "d501", tc.restrict
			maps := NewMapManager("")
			maps.maps[env.Name] = env
			if !tc.missing {
				for _, name := range []string{"0", "3"} {
					home := newTestEnv(400, 400)
					home.Name = name
					maps.maps[name] = home
				}
				if tc.blocked {
					home := maps.maps["0"]
					home.Cells[272*home.Width+327].Flag = 1
				}
			}
			p := NewPlayObject(session, "tester", 1)
			p.MapMgr, p.envir, p.MapName = maps, env, env.Name
			p.Dir = 2
			env.AddObject(0, 0, OS_MOVINGOBJECT, p)
			observer := NewPlayObject(session, "observer", 2)
			observer.envir, observer.MapName = env, env.Name
			env.AddObject(0, 0, OS_MOVINGOBJECT, observer)
			def := &ItemDef{Idx: 1, Name: tc.name, StdMode: 2}
			p.ItemDB = &ItemDB{byIdx: map[int]*ItemDef{1: def}}
			stone := &protocol.UserItem{MakeIndex: 500, WIndex: 1, Dura: tc.dura, DuraMax: tc.dura}
			p.ItemList = []*protocol.UserItem{stone}

			p.ProcessMessage(SendMessage{Ident: protocol.CMEat, Param1: 500}, server)
			if p.MapName != tc.mapName || stone.Dura != tc.wantDura || (len(p.ItemList) == 0) != (tc.wantDura == 0) {
				t.Fatalf("地图 %s，持久 %d，背包物品数 %d", p.MapName, stone.Dura, len(p.ItemList))
			}
			if tc.mapName == "0" && (p.CurrX != 327 || p.CurrY != 272) {
				t.Fatalf("比奇落点 (%d,%d)", p.CurrX, p.CurrY)
			}
			if tc.mapName == "3" && (p.CurrX != 330 || p.CurrY != 330) {
				t.Fatalf("盟重落点 (%d,%d)", p.CurrX, p.CurrY)
			}
			if (p.CurrX != 0 || p.CurrY != 0) != tc.changed {
				t.Fatalf("坐标 (%d,%d)，预期是否移动 %t", p.CurrX, p.CurrY, tc.changed)
			}
			var observerMessages []int
			for {
				msg, ok := observer.GetMsg()
				if !ok {
					break
				}
				observerMessages = append(observerMessages, msg.Ident)
			}
			var wantObserverMessages []int
			if tc.changed {
				wantObserverMessages = append(wantObserverMessages, RM_SPACEMOVE_FIRE, RM_DISAPPEAR)
				if p.envir == env {
					wantObserverMessages = append(wantObserverMessages, RM_SPACEMOVE_SHOW)
				}
			}
			if !slices.Equal(observerMessages, wantObserverMessages) {
				t.Fatalf("旁观者传送消息 %v，期望 %v", observerMessages, wantObserverMessages)
			}

			// TCP 可能合包，逐帧核对客户端获得的移动、使用和背包同步消息。
			conn.SetReadDeadline(time.Now().Add(3 * time.Second))
			reader := bufio.NewReader(conn)
			var mapChanged, useOK, useFail, notified, showAnimated bool
			for {
				frame, err := reader.ReadString('!')
				if strings.HasPrefix(frame, "*") {
					if _, err := conn.Write([]byte{'*'}); err != nil {
						t.Fatal(err)
					}
					frame = strings.TrimLeft(frame, "*")
				}
				if err != nil || len(frame) < protocol.DefBlockSize+2 || frame[0] != '#' {
					t.Fatalf("读取服务端回包失败 %q: %v", frame, err)
				}
				msg := protocol.DecodeMessage(frame[1 : 1+protocol.DefBlockSize])
				switch msg.Ident {
				case protocol.SMSpaceMoveHide, protocol.SMSpaceMoveHide2, protocol.SMSpaceMoveShow2:
					t.Fatalf("本人收到多余的传送消息 %+v", msg)
				case protocol.SMSpaceMoveShow:
					if !mapChanged || msg.Recog != p.ID || int(msg.Param) != p.CurrX || int(msg.Tag) != p.CurrY || int(msg.Series) != p.Dir {
						t.Fatalf("本人登场消息未跟在切图后或落点错误：%+v", msg)
					}
					showAnimated = true
				case protocol.SMChangeMap:
					mapChanged = int(msg.Param) == p.CurrX && int(msg.Tag) == p.CurrY
				case protocol.SMEatOK:
					useOK = true
				case protocol.SMSysMessage:
					notified = true
				case protocol.SMBagItems:
					t.Fatal("使用物品不应全量刷新背包")
				case protocol.SMEatFail, protocol.SMDelItem, protocol.SMDuraChange:
					useFail = msg.Ident == protocol.SMEatFail
					if mapChanged != tc.changed || useOK != tc.changed || useFail == tc.changed || notified == tc.changed {
						t.Fatalf("切图 %t，成功 %t，失败 %t，提示 %t", mapChanged, useOK, useFail, notified)
					}
					if showAnimated != tc.changed {
						t.Fatalf("登场动画 %t，期望 %t", showAnimated, tc.changed)
					}
					if useOK && (msg.Recog != 500 || (msg.Ident == protocol.SMDelItem) != (tc.wantDura == 0) || msg.Param != tc.wantDura) {
						t.Fatalf("传送石增量错误 %+v", msg)
					}
					return
				}
			}
		})
	}
}

// TestSpecialItemFailures 检查失败回包、道具保留及战神油的正常修复。
func TestSpecialItemFailures(t *testing.T) {
	server, session, conn := startMinimapServer(t)
	reader := bufio.NewReader(conn)
	p := NewPlayObject(session, "tester", 1)
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.ItemDB = newTestItemDB(
		ItemDef{Idx: 1, Name: "地牢逃脱卷", StdMode: 3, Shape: 1},
		ItemDef{Idx: 2, Name: "战神油", StdMode: 3, Shape: 10},
		ItemDef{Idx: 3, Name: "未接入的特殊品", StdMode: 3, Shape: 99},
	)
	weapon := &protocol.UserItem{Dura: 8000, DuraMax: 8000}
	p.UseItems[protocol.UWeapon] = weapon
	for _, tc := range []struct {
		idx    uint16
		reason string
	}{
		{1, "目的地当前无法传送。"},
		{2, "当前武器无需修复。"},
		{3, "此物品暂无法直接使用。"},
	} {
		item := &protocol.UserItem{MakeIndex: 500, WIndex: tc.idx, Dura: 1000}
		p.ItemList = []*protocol.UserItem{item}
		if err := conn.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
			t.Fatal(err)
		}
		p.ProcessMessage(SendMessage{Ident: protocol.CMEat, Param1: 500}, server)
		for _, ident := range []uint16{protocol.SMSysMessage, protocol.SMEatFail} {
			frame, err := reader.ReadString('!')
			if err != nil || len(frame) < protocol.DefBlockSize+2 || frame[0] != '#' {
				t.Fatalf("读取使用失败回包 %q: %v", frame, err)
			}
			msg := protocol.DecodeMessage(frame[1 : 1+protocol.DefBlockSize])
			if msg.Ident != ident {
				t.Fatalf("回包为 %d，期望 %d", msg.Ident, ident)
			}
			if ident == protocol.SMSysMessage {
				if reason := protocol.DecodeString(frame[1+protocol.DefBlockSize : len(frame)-1]); reason != tc.reason {
					t.Fatalf("物品 %d 提示为 %q，期望 %q", tc.idx, reason, tc.reason)
				}
			}
		}
		if len(p.ItemList) != 1 || p.ItemList[0] != item || item.Dura != 1000 {
			t.Fatalf("物品 %d 使用失败后发生变化", tc.idx)
		}
	}
	weapon.Dura = 3000
	p.ItemList = []*protocol.UserItem{{MakeIndex: 500, WIndex: 2}}
	p.ProcessMessage(SendMessage{Ident: protocol.CMEat, Param1: 500}, server)
	if len(p.ItemList) != 0 || weapon.Dura != 8000 || weapon.DuraMax != 8000 {
		t.Fatal("战神油未修满武器或未正确消耗")
	}
}

// TestRecallScrollsUseHomePoint 验证回城卷/地牢逃脱卷按 game.homeMap/homeX/homeY 传送（默认盟重安全区）。
func TestRecallScrollsUseHomePoint(t *testing.T) {
	server, session, _ := startMinimapServer(t)
	source := newTestEnv(10, 10)
	source.Name = "d501"
	home := newTestEnv(30, 30)
	home.Name = "3"
	maps := NewMapManager("")
	maps.maps["d501"] = source
	maps.maps["3"] = home

	p := NewPlayObject(session, "tester", 1)
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.Engine.Config.Game.HomeMap = "3"
	p.Engine.Config.Game.HomeX = 15
	p.Engine.Config.Game.HomeY = 16
	p.MapMgr, p.envir, p.MapName = maps, source, "d501"
	source.AddObject(2, 2, OS_MOVINGOBJECT, p)
	p.ItemDB = newTestItemDB(
		ItemDef{Idx: 1, Name: "回城卷", StdMode: 3, Shape: 3},
		ItemDef{Idx: 2, Name: "地牢逃脱卷", StdMode: 3, Shape: 1},
	)

	for _, tc := range []struct {
		idx  uint16
		name string
	}{
		{1, "回城卷"},
		{2, "地牢逃脱卷"},
	} {
		item := &protocol.UserItem{MakeIndex: int32(600 + tc.idx), WIndex: tc.idx, Dura: 1000}
		p.ItemList = []*protocol.UserItem{item}
		p.envir, p.MapName = source, "d501"
		p.CurrX, p.CurrY = 2, 2
		source.AddObject(2, 2, OS_MOVINGOBJECT, p)
		p.ProcessMessage(SendMessage{Ident: protocol.CMEat, Param1: int(item.MakeIndex)}, server)
		if p.MapName != "3" || p.CurrX != 15 || p.CurrY != 16 {
			t.Fatalf("%s 应传送到配置的回城点盟重(15,16)，实际 map=%s (%d,%d)", tc.name, p.MapName, p.CurrX, p.CurrY)
		}
	}
}

// TestEquipDuraWearScaling 验证装备磨损按配置比例放缓，以及持久跌破 30% 的判定。
func TestEquipDuraWearScaling(t *testing.T) {
	cfg := &ServerConfig{}
	if got := cfg.GetEquipDuraWearPercent(); got != 25 {
		t.Fatalf("默认磨损比例 = %d，期望 25", got)
	}
	for _, c := range []struct{ wear, want int }{
		{0, 0}, {1, 1}, {2, 1}, {4, 1}, {8, 2}, {14, 3},
	} {
		if got := cfg.ScaleEquipDuraWear(c.wear); got != c.want {
			t.Errorf("默认比例下磨损 %d -> %d，期望 %d", c.wear, got, c.want)
		}
	}
	// 配置 100 恢复原版磨损速度。
	full := &ServerConfig{}
	full.Game.EquipDuraWearPercent = 100
	if got := full.ScaleEquipDuraWear(6); got != 6 {
		t.Errorf("100%% 磨损比例下 6 -> %d，期望 6", got)
	}
	// 跌破 30% 判定：10000 上限的 30% 为 3000。
	for _, c := range []struct {
		oldDura, newDura, duraMax uint16
		want                      bool
	}{
		{3100, 2950, 10000, true},
		{3000, 2999, 10000, true},
		{3000, 3000, 10000, false},
		{2900, 2800, 10000, false},
		{100, 0, 10000, false},
		{3100, 2950, 0, false},
	} {
		if got := duraBelow30Crossed(c.oldDura, c.newDura, c.duraMax); got != c.want {
			t.Errorf("duraBelow30Crossed(%d,%d,%d) = %v，期望 %v", c.oldDura, c.newDura, c.duraMax, got, c.want)
		}
	}
}

// TestMiscItemEffects 验证修复神水、脚本杂项以及临时药品的结算和到期。
func TestMiscItemEffects(t *testing.T) {
	p, server := newTestPlayer()
	p.Engine = &UserEngine{Config: &ServerConfig{}}
	p.envir = newTestEnv(4, 4)
	p.ItemDB = newTestItemDB(
		ItemDef{Idx: 1, Name: "虎卫卷轴", StdMode: 2, AniCount: 34},
		ItemDef{Idx: 2, Name: "修复神水", StdMode: 2, Shape: 9, DuraMax: 10000},
		ItemDef{Idx: 3, Name: "魔力强效神水", StdMode: 3, Shape: 12, MAC: 50, MACMax: 120},
		ItemDef{Idx: 4, Name: "木剑", StdMode: 5},
		ItemDef{Idx: 5, Name: "布衣(男)", StdMode: 10},
	)
	scroll := &protocol.UserItem{MakeIndex: 10, WIndex: 1, Dura: 1000}
	oil := &protocol.UserItem{MakeIndex: 20, WIndex: 2, Dura: 10000, DuraMax: 10000}
	potion := &protocol.UserItem{MakeIndex: 30, WIndex: 3}
	p.ItemList = []*protocol.UserItem{scroll, oil, potion}
	p.RecalcAbilitys()
	baseMaxMP := p.WAbil.MaxMP

	p.ProcessMessage(SendMessage{Ident: protocol.CMEat, Param1: 10}, server)
	p.ProcessMessage(SendMessage{Ident: protocol.CMEat, Param1: 20}, server)
	if len(p.ItemList) != 3 || p.ItemList[0] != scroll || scroll.Dura != 1000 {
		t.Fatal("未结算效果的杂项被消耗")
	}
	// 修复神水：特修全身装备到满持久（不降上限），全身无需修复时不消耗。
	weapon := &protocol.UserItem{MakeIndex: 40, WIndex: 4, Dura: 2000, DuraMax: 8000}
	dress := &protocol.UserItem{MakeIndex: 41, WIndex: 5, Dura: 1000, DuraMax: 5000}
	p.UseItems[protocol.UWeapon] = weapon
	p.UseItems[protocol.UDress] = dress
	p.ProcessMessage(SendMessage{Ident: protocol.CMEat, Param1: 20}, server)
	if len(p.ItemList) != 2 || p.ItemList[1] != potion || weapon.Dura != 8000 || weapon.DuraMax != 8000 ||
		dress.Dura != 5000 || dress.DuraMax != 5000 {
		t.Fatalf("修复神水未将全身装备修复到满持久: 武器 %d/%d 衣服 %d/%d",
			weapon.Dura, weapon.DuraMax, dress.Dura, dress.DuraMax)
	}

	p.ProcessMessage(SendMessage{Ident: protocol.CMEat, Param1: 30}, server)
	if len(p.ItemList) != 1 || p.ItemList[0] != scroll || p.WAbil.MaxMP != baseMaxMP+50 {
		t.Fatal("魔力强效神水未结算魔法上限或未消耗")
	}
	p.WAbil.MP = p.WAbil.MaxMP
	p.BuffExpireTick = time.Now().UnixMilli() - 1
	p.Operate(server)
	if p.BuffExpireTick != 0 || p.WAbil.MP != baseMaxMP || p.WAbil.MaxMP != baseMaxMP {
		t.Fatal("临时属性到期后未恢复魔法上限或未下调当前魔法值")
	}
}

// TestMedicinePackRoundTrip 验证缺药、背包已满及从打包到解包的完整结算。
func TestMedicinePackRoundTrip(t *testing.T) {
	p, server := newTestPlayer()
	p.Engine = &UserEngine{Config: &ServerConfig{}, nextItemID: 1000}
	p.ItemDB = newTestItemDB(
		ItemDef{Idx: 1, Name: "太阳水捆药绳", StdMode: 2, AniCount: 14},
		ItemDef{Idx: 2, Name: "强效太阳水", Weight: 1},
		ItemDef{Idx: 3, Name: "强效太阳水包", StdMode: 31, Shape: 111, AniCount: 3, Weight: 2},
	)
	p.ItemDB.UnbindList[111] = "强效太阳水"
	for range 5 {
		p.GiveItem(2)
	}
	rope := &protocol.UserItem{MakeIndex: 20, WIndex: 1, Dura: 1000}
	p.ItemList = append(p.ItemList, rope)
	use := func(id int32) {
		p.ProcessMessage(SendMessage{Ident: protocol.CMEat, Param1: int(id)}, server)
	}
	use(rope.MakeIndex)
	if len(p.ItemList) != 6 || p.ItemList[5] != rope || rope.Dura != 1000 {
		t.Fatal("材料不足时改变了背包")
	}
	p.GiveItem(2)
	use(rope.MakeIndex)
	if len(p.ItemList) != 1 || p.ItemList[0].WIndex != 3 || rope.Dura != 0 || p.WAbil.Weight != 2 {
		t.Fatal("打包未结算一条持久、六份药和一包产物")
	}
	pack := p.ItemList[0]
	for range p.Engine.Config.GetMaxBagSlots() - 1 {
		p.GiveItem(2)
	}
	use(pack.MakeIndex)
	if len(p.ItemList) != p.Engine.Config.GetMaxBagSlots() || p.ItemList[0] != pack {
		t.Fatal("解包空间不足时改变了背包")
	}
	p.ItemList = p.ItemList[:1]
	use(pack.MakeIndex)
	if len(p.ItemList) != 6 || p.WAbil.Weight != 6 {
		t.Fatal("解包数量或负重不正确")
	}
	for _, item := range p.ItemList {
		if item.WIndex != 2 {
			t.Fatal("解包返回了错误的物品")
		}
	}
}

// TestReplaceEquipmentNetWeight 验证替换武器时扣除旧装备重量，失败时保留装备和背包。
func TestReplaceEquipmentNetWeight(t *testing.T) {
	for _, tc := range []struct {
		name   string
		limit  uint16
		locked bool
		wantOK bool
	}{
		{name: "恰好达到上限", limit: 10, wantOK: true},
		{name: "替换后超重", limit: 9},
		{name: "旧装备禁止取下", limit: 10, locked: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, server := newTestPlayer()
			old := &protocol.UserItem{MakeIndex: 1, WIndex: 1, Dura: 1000, DuraMax: 1000}
			next := &protocol.UserItem{MakeIndex: 2, WIndex: 2, Dura: 1000, DuraMax: 1000}
			p.ItemDB = newTestItemDB(
				ItemDef{Idx: 1, StdMode: 5, Weight: 8, Shape: 1},
				ItemDef{Idx: 2, StdMode: 5, Weight: 10, Shape: 2},
			)
			if tc.locked {
				p.ItemDB.DisableTakeOff = map[int]bool{1: true}
			}
			p.WAbil.HandWeight, p.WAbil.MaxHandWeight = 8, tc.limit
			p.UseItems[protocol.UWeapon] = old
			p.ItemList = []*protocol.UserItem{next}
			p.updateAppearance()
			p.HandleTakeOnItem(SendMessage{Param1: 2, Param2: protocol.UWeapon}, server)
			wantWorn, wantBag, wantLook := old, next, byte(2)
			if tc.wantOK {
				wantWorn, wantBag, wantLook = next, old, 4
			}
			if p.UseItems[protocol.UWeapon] != wantWorn || len(p.ItemList) != 1 || p.ItemList[0] != wantBag || p.WeaponLook != wantLook {
				t.Fatalf("武器替换结果或外形不匹配，当前外形 %d，预期 %d", p.WeaponLook, wantLook)
			}
		})
	}
}

// TestUpdateAppearanceNormalizesCustomShapes 验证超出客户端资源范围的自定义衣服/武器
// 会映射到可用外形，避免人物裸体或武器不显示。
func TestUpdateAppearanceNormalizesCustomShapes(t *testing.T) {
	p, _ := newTestPlayer()
	p.ItemDB = newTestItemDB(
		ItemDef{Idx: 1, Name: "灵晶甲胄(男)", StdMode: 10, Shape: 106},
		ItemDef{Idx: 2, Name: "赤魔甲(女)", StdMode: 11, Shape: 100},
		ItemDef{Idx: 3, Name: "魔血剑", StdMode: 5, Shape: 101},
		ItemDef{Idx: 4, Name: "鹤羽扇", StdMode: 6, Shape: 107},
		ItemDef{Idx: 5, Name: "未知衣服", StdMode: 10, Shape: 120},
		ItemDef{Idx: 6, Name: "未知武器", StdMode: 5, Shape: 120},
	)
	p.Gender = 0
	p.UseItems[protocol.UDress] = &protocol.UserItem{WIndex: 1}
	p.UseItems[protocol.UWeapon] = &protocol.UserItem{WIndex: 3}
	p.updateAppearance()
	if p.DressLook != 6*2 || p.WeaponLook != 30*2 {
		t.Fatalf("男角色外观 dress=%d weapon=%d", p.DressLook, p.WeaponLook)
	}
	p.Gender = 1
	p.UseItems[protocol.UDress] = &protocol.UserItem{WIndex: 2}
	p.UseItems[protocol.UWeapon] = &protocol.UserItem{WIndex: 4}
	p.updateAppearance()
	if p.DressLook != 6*2+1 || p.WeaponLook != 33*2+1 {
		t.Fatalf("女角色外观 dress=%d weapon=%d", p.DressLook, p.WeaponLook)
	}
	p.UseItems[protocol.UDress] = &protocol.UserItem{WIndex: 5}
	p.UseItems[protocol.UWeapon] = &protocol.UserItem{WIndex: 6}
	p.updateAppearance()
	if p.DressLook != 6*2+1 || p.WeaponLook != 2*2+1 {
		t.Fatalf("未知外形回退 dress=%d weapon=%d", p.DressLook, p.WeaponLook)
	}
}

// TestRingSkillRemoval 验证脱下戒指后收回跨职业技能，保留本职业技能及原快捷键。
func TestRingSkillRemoval(t *testing.T) {
	for _, tc := range []struct {
		name      string
		code      byte
		skill     int
		nativeJob byte
	}{
		{name: "火焰戒指", code: 115, skill: 1, nativeJob: 1},
		{name: "恢复戒指", code: 116, skill: 2, nativeJob: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, server := newTestPlayer()
			p.Engine = &UserEngine{Config: &ServerConfig{}}
			p.ItemDB = newTestItemDB(ItemDef{Idx: 1, Name: tc.name, StdMode: 22, Shape: tc.code})
			p.ItemList = []*protocol.UserItem{{MakeIndex: 11, WIndex: 1, Dura: 5000, DuraMax: 5000}}
			equip := SendMessage{Param1: 11, Param2: protocol.URingL}
			remove := SendMessage{Param1: protocol.URingL}

			p.HandleTakeOnItem(equip, server)
			pm := p.findMagic(tc.skill)
			if pm == nil || pm.Level != 1 {
				t.Fatal("戒指未授予一级技能")
			}
			pm.TrainPoint = 1
			p.HandleTakeOffItem(remove, server)
			if p.findMagic(tc.skill) != nil {
				t.Fatal("脱下戒指后仍保留跨职业技能")
			}

			p.Job = tc.nativeJob
			p.learnMagic(tc.skill, 0, '3')
			p.HandleTakeOnItem(equip, server)
			p.HandleTakeOffItem(remove, server)
			pm = p.findMagic(tc.skill)
			if pm == nil || pm.Level != 0 || pm.Key != '3' {
				t.Fatal("穿脱戒指改变了本职业原有技能")
			}
		})
	}
}

// TestLastPotionUnpacks 验证只在最后一瓶用尽后拆一包同类药。
func TestLastPotionUnpacks(t *testing.T) {
	p, srv := newTestPlayer()
	p.Engine = &UserEngine{Config: &ServerConfig{}, nextItemID: 100}
	p.ItemDB = newTestItemDB(ItemDef{Idx: 1, Name: "红药", AC: 10, Weight: 1}, ItemDef{Idx: 2, Name: "红药包", StdMode: 31, Shape: 100})
	p.ItemDB.UnbindList[100] = "红药"
	first, _ := p.GiveItem(1)
	last, _ := p.GiveItem(1)
	p.GiveItem(2)
	p.HandleEatItem(SendMessage{Param1: int(first.MakeIndex)}, srv)
	if len(p.ItemList) != 2 || p.ItemList[1].WIndex != 2 {
		t.Fatal("提前拆包")
	}
	p.HandleEatItem(SendMessage{Param1: int(last.MakeIndex)}, srv)
	if len(p.ItemList) != 6 || p.IncHealth != 20 || p.WAbil.Weight != 6 {
		t.Fatal("用药或拆包结算错误")
	}

	p.ItemList = nil
	pack, _ := p.GiveItem(2)
	p.HandleEatItem(SendMessage{Param1: int(pack.MakeIndex), Param2: 1}, srv)
	if len(p.ItemList) != 5 || p.IncHealth != 30 || p.WAbil.Weight != 5 {
		t.Fatal("仅剩药包时未服用一瓶")
	}
}
