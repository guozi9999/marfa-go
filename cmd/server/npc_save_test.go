// 本文件验证商人 NPC 脏标记与批量存盘逻辑。
package main

import (
	"path/filepath"
	"testing"

	"github.com/guozi9999/marfago/internal/protocol"
	"github.com/guozi9999/marfago/internal/storage"
)

func TestProcessNpcsSavesOnlyDirtyMerchants(t *testing.T) {
	db, err := storage.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()

	cleanNpc := NewNpcObject("杂货商", 1, 1)
	cleanNpc.IsMerchant = true
	cleanNpc.MerchantID = "clean"
	cleanNpc.MapName = "0"

	dirtyNpc := NewNpcObject("武器商", 2, 1)
	dirtyNpc.IsMerchant = true
	dirtyNpc.MerchantID = "dirty"
	dirtyNpc.MapName = "0"
	dirtyNpc.GoodsList["乌木剑"] = &GoodsStock{Items: []*protocol.UserItem{{MakeIndex: 10, WIndex: 1}}}
	dirtyNpc.dirty = true

	engine := NewUserEngine(db, NewMapManager(""))
	engine.Npcs = []*NpcObject{cleanNpc, dirtyNpc}

	engine.ProcessNpcs()

	if data, err := db.LoadNpcData(cleanNpc.NpcDataKey(), "goods"); err != nil || data != nil {
		t.Fatalf("clean merchant should not be written, got data=%q err=%v", data, err)
	}
	if data, err := db.LoadNpcData(dirtyNpc.NpcDataKey(), "goods"); err != nil || len(data) == 0 {
		t.Fatalf("dirty merchant should be persisted, got data=%q err=%v", data, err)
	}
	if dirtyNpc.dirty {
		t.Fatal("dirty flag should be cleared after ProcessNpcs")
	}

	// 二次运行在未再改动库存时不再收集任何脏记录。
	if recs := dirtyNpc.collectDirtyData(); len(recs) != 0 {
		t.Fatalf("expected 0 dirty records on unchanged merchant, got %d", len(recs))
	}
}

func TestEnvironmentPlayersBroadcast(t *testing.T) {
	env := &Environment{
		Name:     "0",
		Width:    50,
		Height:   50,
		Cells:    make([]MapCellInfo, 50*50),
		objIndex: make(map[int32]any),
		players:  make(map[int32]*PlayObject),
	}

	near := NewPlayObject(nil, "near", 1)
	near.CurrX, near.CurrY, near.envir = 10, 10, env
	env.AddObject(10, 10, OS_MOVINGOBJECT, near)

	far := NewPlayObject(nil, "far", 2)
	far.CurrX, far.CurrY, far.envir = 40, 40, env
	env.AddObject(40, 40, OS_MOVINGOBJECT, far)

	sender := NewBaseObject("mon", 100)
	sender.CurrX, sender.CurrY, sender.envir, sender.ViewRange = 12, 12, env, 12

	sender.SendRefMsg(RM_WALK, 1, 12, 12, "")

	if _, ok := near.GetMsg(); !ok {
		t.Fatal("nearby player should receive SendRefMsg")
	}
	if _, ok := far.GetMsg(); ok {
		t.Fatal("out-of-range player should not receive SendRefMsg")
	}

	// 玩家离开地图后 players 集合清空，不应再收到广播。
	env.RemoveObject(10, 10, OS_MOVINGOBJECT, near)
	sender.SendRefMsg(RM_WALK, 1, 12, 12, "")
	if _, ok := near.GetMsg(); ok {
		t.Fatal("removed player should not receive SendRefMsg")
	}
}

func TestUserEngineMonsterIndex(t *testing.T) {
	engine := NewUserEngine(nil, NewMapManager(""))
	mon := &MonsterObject{BaseObject: NewBaseObject("鸡", 100001)}
	engine.addMonster(mon)

	if got := engine.GetMonster(100001); got != mon {
		t.Fatalf("GetMonster(100001) = %v, want %v", got, mon)
	}
	mon.Ghost = true
	if got := engine.GetMonster(100001); got != nil {
		t.Fatalf("ghost monster should not be returned, got %v", got)
	}
}
