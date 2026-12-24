// 本文件提供纯 Go（gopher-lua）沙箱化 Lua 后置脚本引擎与玩法钩子。
// 脚本存放在 serverconfig/scripts/*.lua，支持不停服热重载与超时保护。
package main

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guozi9999/marfago/internal/log"
	"github.com/guozi9999/marfago/internal/netserver"
	"github.com/guozi9999/marfago/internal/protocol"
	lua "github.com/yuin/gopher-lua"
)

const defaultLuaTimeout = 50 * time.Millisecond

// LuaEngine 管理服务端 Lua 脚本虚拟机与热重载状态。
type LuaEngine struct {
	mu          sync.Mutex
	dir         string
	timeout     time.Duration
	L           *lua.LState
	engine      *UserEngine
	activeSrv   *netserver.TCPServer
	loadedFiles []string
	vars        map[string]string
}

// NewLuaEngine 创建并加载指定目录下的全部 *.lua 脚本。
// 目录不存在或无脚本文件时返回已就绪的空引擎（不报错）。
func NewLuaEngine(dir string, engine *UserEngine) (*LuaEngine, error) {
	le := &LuaEngine{
		dir:     dir,
		timeout: defaultLuaTimeout,
		engine:  engine,
		vars:    make(map[string]string),
	}
	if _, err := le.Reload(); err != nil {
		return le, err
	}
	return le, nil
}

// Close 释放底层 Lua 虚拟机资源。
func (le *LuaEngine) Close() {
	if le == nil {
		return
	}
	le.mu.Lock()
	defer le.mu.Unlock()
	if le.L != nil {
		le.L.Close()
		le.L = nil
	}
}

// LoadedFiles 返回当前已加载的脚本文件名列表（副本）。
func (le *LuaEngine) LoadedFiles() []string {
	if le == nil {
		return nil
	}
	le.mu.Lock()
	defer le.mu.Unlock()
	out := make([]string, len(le.loadedFiles))
	copy(out, le.loadedFiles)
	return out
}

// Reload 原子热重载 scripts 目录下所有 *.lua 文件。
// 若任意脚本编译或初始化报错，保留旧虚拟机不中断服务并返回错误。
func (le *LuaEngine) Reload() (int, error) {
	if le == nil {
		return 0, nil
	}
	le.mu.Lock()
	defer le.mu.Unlock()

	files, err := listLuaScripts(le.dir)
	if err != nil {
		return 0, err
	}

	nextState := le.newSandboxedState()
	ctx, cancel := context.WithTimeout(context.Background(), le.timeout*10)
	defer cancel()
	nextState.SetContext(ctx)

	loaded := make([]string, 0, len(files))
	for _, fullPath := range files {
		if err := nextState.DoFile(fullPath); err != nil {
			nextState.Close()
			return 0, fmt.Errorf("load lua %s: %w", filepath.Base(fullPath), err)
		}
		loaded = append(loaded, filepath.Base(fullPath))
	}
	nextState.SetContext(nil)

	if le.L != nil {
		le.L.Close()
	}
	le.L = nextState
	le.loadedFiles = loaded
	if len(loaded) > 0 {
		log.Logf(log.LevelInfo, "Lua", "loaded %d script(s) from %s: %s", len(loaded), le.dir, strings.Join(loaded, ", "))
	}
	return len(loaded), nil
}

func listLuaScripts(dir string) ([]string, error) {
	if dir == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var files []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".lua") {
			continue
		}
		files = append(files, filepath.Join(dir, entry.Name()))
	}
	sort.Strings(files)
	return files, nil
}

func (le *LuaEngine) newSandboxedState() *lua.LState {
	L := lua.NewState(lua.Options{SkipOpenLibs: true})
	for _, pair := range []struct {
		name string
		fn   lua.LGFunction
	}{
		{lua.BaseLibName, lua.OpenBase},
		{lua.TabLibName, lua.OpenTable},
		{lua.StringLibName, lua.OpenString},
		{lua.MathLibName, lua.OpenMath},
	} {
		L.Push(L.NewFunction(pair.fn))
		L.Push(lua.LString(pair.name))
		L.Call(1, 0)
	}
	// 屏蔽可逃逸沙箱的动态文件/代码加载函数。
	for _, blocked := range []string{"dofile", "loadfile", "load", "loadstring"} {
		L.SetGlobal(blocked, lua.LNil)
	}

	// 内置事件注册表：支持多文件通过 on("monster_drop", fn) 叠加挂钩。
	hooksTable := L.NewTable()
	L.SetGlobal("__hooks", hooksTable)
	L.SetGlobal("on", L.NewFunction(func(L *lua.LState) int {
		event := strings.TrimSpace(L.CheckString(1))
		fn := L.CheckFunction(2)
		if event == "" {
			return 0
		}
		list := hooksTable.RawGetString(event)
		tbl, ok := list.(*lua.LTable)
		if !ok {
			tbl = L.NewTable()
			hooksTable.RawSetString(event, tbl)
		}
		tbl.Append(fn)
		return 0
	}))

	le.registerWorldModule(L)
	return L
}

func (le *LuaEngine) registerWorldModule(L *lua.LState) {
	world := L.NewTable()

	world.RawSetString("broadcast", L.NewFunction(func(L *lua.LState) int {
		text := L.CheckString(1)
		if le.engine != nil && le.activeSrv != nil {
			le.engine.BroadcastSysMsg(le.activeSrv, text)
		}
		return 0
	}))

	world.RawSetString("log", L.NewFunction(func(L *lua.LState) int {
		log.Logf(log.LevelInfo, "LuaScript", "%s", L.CheckString(1))
		return 0
	}))

	world.RawSetString("online_count", L.NewFunction(func(L *lua.LState) int {
		if le.engine == nil {
			L.Push(lua.LNumber(0))
			return 1
		}
		L.Push(lua.LNumber(len(le.engine.allPlayers())))
		return 1
	}))

	world.RawSetString("rand", L.NewFunction(func(L *lua.LState) int {
		lo := L.CheckInt(1)
		hi := L.CheckInt(2)
		if hi <= lo {
			L.Push(lua.LNumber(lo))
			return 1
		}
		L.Push(lua.LNumber(lo + rand.Intn(hi-lo+1)))
		return 1
	}))

	world.RawSetString("get_rates", L.NewFunction(func(L *lua.LState) int {
		rates := defaultGameplayRates()
		if le.engine != nil && le.engine.Config != nil {
			rates = le.engine.Config.getGameplayRates()
		}
		tbl := L.NewTable()
		tbl.RawSetString("spawn_multiplier", lua.LNumber(rates.SpawnMultiplier))
		tbl.RawSetString("drop_multiplier", lua.LNumber(rates.DropMultiplier))
		tbl.RawSetString("exp_multiplier", lua.LNumber(rates.ExpMultiplier))
		tbl.RawSetString("move_speed", lua.LNumber(rates.MoveSpeed))
		tbl.RawSetString("attack_speed", lua.LNumber(rates.AttackSpeed))
		tbl.RawSetString("magic_speed", lua.LNumber(rates.MagicSpeed))
		tbl.RawSetString("taoist_speed", lua.LNumber(rates.TaoistSpeed))
		L.Push(tbl)
		return 1
	}))

	world.RawSetString("spawn_monster", L.NewFunction(func(L *lua.LState) int {
		mapName := L.CheckString(1)
		x := L.CheckInt(2)
		y := L.CheckInt(3)
		monName := L.CheckString(4)
		if le.engine == nil {
			L.Push(lua.LNil)
			return 1
		}
		mon := le.engine.SpawnMonsterByName(mapName, x, y, monName, time.Now().UnixMilli())
		if mon == nil {
			L.Push(lua.LNil)
			return 1
		}
		L.Push(le.monsterTable(L, mon))
		return 1
	}))

	world.RawSetString("get_var", L.NewFunction(func(L *lua.LState) int {
		key := L.CheckString(1)
		if v, ok := le.vars[key]; ok {
			L.Push(lua.LString(v))
		} else {
			L.Push(lua.LNil)
		}
		return 1
	}))

	world.RawSetString("set_var", L.NewFunction(func(L *lua.LState) int {
		key := L.CheckString(1)
		val := L.Get(2)
		if val == lua.LNil {
			delete(le.vars, key)
		} else {
			le.vars[key] = val.String()
		}
		return 0
	}))

	world.RawSetString("inc_var", L.NewFunction(func(L *lua.LState) int {
		key := L.CheckString(1)
		delta := L.OptInt(2, 1)
		cur, _ := strconv.Atoi(le.vars[key])
		cur += delta
		le.vars[key] = strconv.Itoa(cur)
		L.Push(lua.LNumber(cur))
		return 1
	}))

	L.SetGlobal("world", world)
}

func (le *LuaEngine) playerTable(L *lua.LState, p *PlayObject) lua.LValue {
	if p == nil {
		return lua.LNil
	}
	tbl := L.NewTable()
	tbl.RawSetString("id", lua.LNumber(p.ID))
	tbl.RawSetString("name", lua.LString(p.Name))
	tbl.RawSetString("level", lua.LNumber(p.WAbil.Level))
	tbl.RawSetString("job", lua.LNumber(p.Job))
	tbl.RawSetString("gender", lua.LNumber(p.Gender))
	tbl.RawSetString("map", lua.LString(p.MapName))
	tbl.RawSetString("x", lua.LNumber(p.CurrX))
	tbl.RawSetString("y", lua.LNumber(p.CurrY))
	tbl.RawSetString("gold", lua.LNumber(p.Gold))
	tbl.RawSetString("hp", lua.LNumber(p.WAbil.HP))
	tbl.RawSetString("max_hp", lua.LNumber(p.WAbil.MaxHP))
	tbl.RawSetString("mp", lua.LNumber(p.WAbil.MP))
	tbl.RawSetString("max_mp", lua.LNumber(p.WAbil.MaxMP))
	tbl.RawSetString("pk_point", lua.LNumber(p.PkPoint))

	tbl.RawSetString("sys_msg", L.NewFunction(func(L *lua.LState) int {
		text := L.CheckString(2)
		if le.activeSrv != nil && p.Session != nil {
			p.sysMsg(le.activeSrv, text)
		}
		return 0
	}))
	tbl.RawSetString("msg", tbl.RawGetString("sys_msg"))

	tbl.RawSetString("green_msg", L.NewFunction(func(L *lua.LState) int {
		text := L.CheckString(2)
		if le.activeSrv != nil && p.Session != nil {
			p.sysMsgGreen(le.activeSrv, text)
		}
		return 0
	}))

	tbl.RawSetString("give_item", L.NewFunction(func(L *lua.LState) int {
		name := strings.TrimSpace(L.CheckString(2))
		count := max(1, L.OptInt(3, 1))
		if p.ItemDB == nil {
			L.Push(lua.LFalse)
			return 1
		}
		def := p.ItemDB.GetByName(name)
		if def == nil {
			L.Push(lua.LFalse)
			return 1
		}
		maxSlots := 48
		if p.Engine != nil && p.Engine.Config != nil {
			maxSlots = p.Engine.Config.GetMaxBagSlots()
		}
		if len(p.ItemList)+count > maxSlots {
			L.Push(lua.LFalse)
			return 1
		}
		for range count {
			p.GiveItem(def.Idx)
		}
		if le.activeSrv != nil && p.Session != nil {
			p.SendBagItemsFull(le.activeSrv)
			p.sendWeightChanged(le.activeSrv)
		}
		L.Push(lua.LTrue)
		return 1
	}))

	tbl.RawSetString("has_item", L.NewFunction(func(L *lua.LState) int {
		name := strings.TrimSpace(L.CheckString(2))
		need := max(1, L.OptInt(3, 1))
		if p.ItemDB == nil {
			L.Push(lua.LFalse)
			return 1
		}
		have := 0
		for _, it := range p.ItemList {
			if def := p.ItemDB.GetByIdx(int(it.WIndex)); def != nil && def.Name == name {
				have++
			}
		}
		L.Push(lua.LBool(have >= need))
		return 1
	}))

	tbl.RawSetString("take_item", L.NewFunction(func(L *lua.LState) int {
		name := strings.TrimSpace(L.CheckString(2))
		need := max(1, L.OptInt(3, 1))
		if p.ItemDB == nil {
			L.Push(lua.LFalse)
			return 1
		}
		indices := make([]int, 0, need)
		for i, it := range p.ItemList {
			if def := p.ItemDB.GetByIdx(int(it.WIndex)); def != nil && def.Name == name {
				indices = append(indices, i)
				if len(indices) == need {
					break
				}
			}
		}
		if len(indices) < need {
			L.Push(lua.LFalse)
			return 1
		}
		for i := len(indices) - 1; i >= 0; i-- {
			idx := indices[i]
			p.ItemList = slices.Delete(p.ItemList, idx, idx+1)
		}
		if le.activeSrv != nil && p.Session != nil {
			p.SendBagItemsFull(le.activeSrv)
			p.sendWeightChanged(le.activeSrv)
		}
		L.Push(lua.LTrue)
		return 1
	}))

	tbl.RawSetString("add_gold", L.NewFunction(func(L *lua.LState) int {
		amount := L.CheckInt(2)
		if p.Gold+amount < 0 {
			L.Push(lua.LFalse)
			return 1
		}
		p.Gold += amount
		clampGold(p)
		tbl.RawSetString("gold", lua.LNumber(p.Gold))
		if le.activeSrv != nil && p.Session != nil {
			le.activeSrv.Send(p.Session.ID, protocol.MakeDefaultMsg(protocol.SMGoldChanged, int32(p.Gold), 0, 0, 0), "")
		}
		L.Push(lua.LTrue)
		return 1
	}))

	tbl.RawSetString("add_exp", L.NewFunction(func(L *lua.LState) int {
		amount := L.CheckInt(2)
		if amount > 0 && le.activeSrv != nil && p.Session != nil {
			p.addExp(le.activeSrv, amount)
			tbl.RawSetString("level", lua.LNumber(p.WAbil.Level))
		}
		return 0
	}))

	tbl.RawSetString("teleport", L.NewFunction(func(L *lua.LState) int {
		mapName := L.CheckString(2)
		x := L.CheckInt(3)
		y := L.CheckInt(4)
		ok := false
		if le.activeSrv != nil && p.Session != nil {
			ok = p.teleportToMap(le.activeSrv, mapName, x, y)
		}
		L.Push(lua.LBool(ok))
		return 1
	}))

	tbl.RawSetString("teleport_random", L.NewFunction(func(L *lua.LState) int {
		ok := false
		if le.activeSrv != nil && p.Session != nil {
			ok = p.teleportRandom(le.activeSrv)
		}
		L.Push(lua.LBool(ok))
		return 1
	}))

	tbl.RawSetString("summon_pet", L.NewFunction(func(L *lua.LState) int {
		monName := strings.TrimSpace(L.CheckString(2))
		rank := L.OptInt(3, 0)
		if p.Engine == nil || p.Engine.MonsterDB == nil || p.Engine.MonsterDB.GetByName(monName) == nil {
			L.Push(lua.LFalse)
			return 1
		}
		p.cleanSlaveList()
		maxSlaves := 5
		if p.Engine.Config != nil {
			maxSlaves = p.Engine.Config.GetMaxSlaves()
		}
		if len(p.SlaveIDs) >= maxSlaves {
			L.Push(lua.LFalse)
			return 1
		}
		dx, dy := dirToOffset(p.Dir)
		pet := p.Engine.SpawnMonsterByName(p.MapName, p.CurrX+dx, p.CurrY+dy, monName, time.Now().UnixMilli())
		if pet == nil {
			L.Push(lua.LFalse)
			return 1
		}
		pet.PlayerMasterID = p.ID
		if rank > 0 {
			maxRank := rank
			if p.Engine.Config != nil {
				maxRank = min(rank, p.Engine.Config.GetMaxSlaveLevel())
			}
			pet.raiseSlaveRank(maxRank)
		}
		p.SlaveIDs = append(p.SlaveIDs, pet.ID)
		L.Push(lua.LTrue)
		return 1
	}))

	tbl.RawSetString("upgrade_pets", L.NewFunction(func(L *lua.LState) int {
		targetRank := L.OptInt(2, 7)
		if p.Engine == nil {
			L.Push(lua.LFalse)
			return 1
		}
		if p.Engine.Config != nil {
			targetRank = min(targetRank, p.Engine.Config.GetMaxSlaveLevel())
		}
		upgraded := false
		for _, pet := range p.Engine.Monsters {
			if pet.PlayerMasterID == p.ID && !pet.Death && !pet.Ghost {
				if pet.raiseSlaveRank(targetRank) {
					upgraded = true
				}
			}
		}
		L.Push(lua.LBool(upgraded))
		return 1
	}))

	varPrefix := fmt.Sprintf("player:%d:", p.ID)
	tbl.RawSetString("get_var", L.NewFunction(func(L *lua.LState) int {
		k := varPrefix + L.CheckString(2)
		if v, ok := le.vars[k]; ok {
			L.Push(lua.LString(v))
		} else {
			L.Push(lua.LNil)
		}
		return 1
	}))
	tbl.RawSetString("set_var", L.NewFunction(func(L *lua.LState) int {
		k := varPrefix + L.CheckString(2)
		v := L.Get(3)
		if v == lua.LNil {
			delete(le.vars, k)
		} else {
			le.vars[k] = v.String()
		}
		return 0
	}))

	return tbl
}

func (le *LuaEngine) monsterTable(L *lua.LState, m *MonsterObject) lua.LValue {
	if m == nil {
		return lua.LNil
	}
	hpPct := 0
	if m.MaxHP > 0 {
		hpPct = int(m.WAbil.HP) * 100 / m.MaxHP
	}
	tbl := L.NewTable()
	tbl.RawSetString("id", lua.LNumber(m.ID))
	tbl.RawSetString("name", lua.LString(m.Name))
	tbl.RawSetString("race", lua.LNumber(m.Race))
	tbl.RawSetString("level", lua.LNumber(m.WAbil.Level))
	tbl.RawSetString("map", lua.LString(m.MapName))
	tbl.RawSetString("x", lua.LNumber(m.CurrX))
	tbl.RawSetString("y", lua.LNumber(m.CurrY))
	tbl.RawSetString("hp", lua.LNumber(m.WAbil.HP))
	tbl.RawSetString("max_hp", lua.LNumber(m.MaxHP))
	tbl.RawSetString("hp_percent", lua.LNumber(hpPct))
	tbl.RawSetString("exp", lua.LNumber(m.Exp))
	tbl.RawSetString("is_pet", lua.LBool(m.PlayerMasterID != 0))
	tbl.RawSetString("script", lua.LString(m.Script))

	tbl.RawSetString("heal", L.NewFunction(func(L *lua.LState) int {
		amount := L.CheckInt(2)
		if amount <= 0 || m.Death {
			return 0
		}
		newHP := min(m.MaxHP, int(m.WAbil.HP)+amount)
		m.WAbil.HP = uint16(newHP)
		tbl.RawSetString("hp", lua.LNumber(m.WAbil.HP))
		if m.ShowHP && m.envir != nil {
			m.envir.broadcastRefMsg(m.BaseObject, RM_HEALTHSPELLCHANGED, m.ID, int(m.WAbil.HP), int(m.WAbil.MP), m.MaxHP)
		}
		return 0
	}))

	tbl.RawSetString("set_speed", L.NewFunction(func(L *lua.LState) int {
		walkMs := L.CheckInt64(2)
		attackMs := L.CheckInt64(3)
		if walkMs > 0 {
			m.WalkSpeed = max(int64(200), walkMs)
		}
		if attackMs > 0 {
			m.AttackSpeed = max(int64(200), attackMs)
		}
		return 0
	}))

	tbl.RawSetString("spawn_minion", L.NewFunction(func(L *lua.LState) int {
		monName := strings.TrimSpace(L.CheckString(2))
		count := max(1, min(L.OptInt(3, 1), 10))
		spawned := 0
		if le.engine != nil {
			now := time.Now().UnixMilli()
			for range count {
				sx := m.CurrX + rand.Intn(5) - 2
				sy := m.CurrY + rand.Intn(5) - 2
				if child := le.engine.SpawnMonsterByName(m.MapName, sx, sy, monName, now); child != nil {
					child.MasterID = m.ID
					child.TargetID = m.TargetID
					spawned++
				}
			}
		}
		L.Push(lua.LNumber(spawned))
		return 1
	}))

	varPrefix := fmt.Sprintf("mon:%d:", m.ID)
	tbl.RawSetString("get_var", L.NewFunction(func(L *lua.LState) int {
		k := varPrefix + L.CheckString(2)
		if v, ok := le.vars[k]; ok {
			L.Push(lua.LString(v))
		} else {
			L.Push(lua.LNil)
		}
		return 1
	}))
	tbl.RawSetString("set_var", L.NewFunction(func(L *lua.LState) int {
		k := varPrefix + L.CheckString(2)
		v := L.Get(3)
		if v == lua.LNil {
			delete(le.vars, k)
		} else {
			le.vars[k] = v.String()
		}
		return 0
	}))

	return tbl
}

func (le *LuaEngine) itemTable(L *lua.LState, item *protocol.UserItem, def *ItemDef) lua.LValue {
	if item == nil || def == nil {
		return lua.LNil
	}
	tbl := L.NewTable()
	tbl.RawSetString("name", lua.LString(def.Name))
	tbl.RawSetString("idx", lua.LNumber(def.Idx))
	tbl.RawSetString("std_mode", lua.LNumber(def.StdMode))
	tbl.RawSetString("shape", lua.LNumber(def.Shape))
	tbl.RawSetString("ani_count", lua.LNumber(def.AniCount))
	tbl.RawSetString("dura", lua.LNumber(item.Dura))
	tbl.RawSetString("dura_max", lua.LNumber(item.DuraMax))
	tbl.RawSetString("make_index", lua.LNumber(item.MakeIndex))
	return tbl
}

func (le *LuaEngine) dropCtxTable(L *lua.LState, plan *[]plannedDrop) *lua.LTable {
	ctx := L.NewTable()

	ctx.RawSetString("add_item", L.NewFunction(func(L *lua.LState) int {
		name := strings.TrimSpace(L.CheckString(2))
		count := max(1, L.OptInt(3, 1))
		broadcast := L.OptBool(4, false)
		if name == "" {
			return 0
		}
		for range count {
			*plan = append(*plan, plannedDrop{ItemName: name, Broadcast: broadcast})
		}
		return 0
	}))

	ctx.RawSetString("add_gold", L.NewFunction(func(L *lua.LState) int {
		amount := L.CheckInt(2)
		broadcast := L.OptBool(3, false)
		if amount > 0 {
			*plan = append(*plan, plannedDrop{ItemName: "金币", Gold: amount, Broadcast: broadcast})
		}
		return 0
	}))

	ctx.RawSetString("add_pool", L.NewFunction(func(L *lua.LState) int {
		entriesTbl := L.CheckTable(2)
		rolls := max(1, L.OptInt(3, 1))
		var entries []DropPoolItem
		entriesTbl.ForEach(func(_, v lua.LValue) {
			row, ok := v.(*lua.LTable)
			if !ok {
				return
			}
			itemName := strings.TrimSpace(lua.LVAsString(row.RawGetString("item")))
			if itemName == "" {
				itemName = strings.TrimSpace(lua.LVAsString(row.RawGetString("name")))
			}
			if itemName == "" {
				return
			}
			weight := int(lua.LVAsNumber(row.RawGetString("weight")))
			if weight <= 0 {
				weight = 1
			}
			count := int(lua.LVAsNumber(row.RawGetString("count")))
			if count <= 0 {
				count = 1
			}
			bcast := lua.LVAsBool(row.RawGetString("broadcast"))
			pi := DropPoolItem{ItemName: itemName, Weight: weight, Count: count, MinCount: count, Broadcast: bcast}
			if itemName == "金币" {
				pi.Gold = count
			}
			entries = append(entries, pi)
		})
		for range rolls {
			picked, ok := rollWeightedPoolItem(entries)
			if !ok {
				continue
			}
			if picked.Gold > 0 {
				*plan = append(*plan, plannedDrop{ItemName: "金币", Gold: picked.Gold, Broadcast: picked.Broadcast})
			} else {
				for range max(1, picked.Count) {
					*plan = append(*plan, plannedDrop{ItemName: picked.ItemName, Broadcast: picked.Broadcast})
				}
			}
		}
		return 0
	}))

	ctx.RawSetString("remove_item", L.NewFunction(func(L *lua.LState) int {
		name := strings.TrimSpace(L.CheckString(2))
		filtered := (*plan)[:0]
		for _, p := range *plan {
			if p.ItemName != name {
				filtered = append(filtered, p)
			}
		}
		*plan = filtered
		return 0
	}))

	ctx.RawSetString("clear", L.NewFunction(func(L *lua.LState) int {
		*plan = (*plan)[:0]
		return 0
	}))

	ctx.RawSetString("has_item", L.NewFunction(func(L *lua.LState) int {
		name := strings.TrimSpace(L.CheckString(2))
		for _, p := range *plan {
			if p.ItemName == name {
				L.Push(lua.LTrue)
				return 1
			}
		}
		L.Push(lua.LFalse)
		return 1
	}))

	ctx.RawSetString("items", L.NewFunction(func(L *lua.LState) int {
		arr := L.NewTable()
		for _, p := range *plan {
			arr.Append(lua.LString(p.ItemName))
		}
		L.Push(arr)
		return 1
	}))

	return ctx
}

func (le *LuaEngine) collectHandlersLocked(event, globalName string) []*lua.LFunction {
	var handlers []*lua.LFunction
	if le.L == nil {
		return nil
	}
	if globalName != "" {
		if fn, ok := le.L.GetGlobal(globalName).(*lua.LFunction); ok {
			handlers = append(handlers, fn)
		}
	}
	if event != "" {
		if hooks, ok := le.L.GetGlobal("__hooks").(*lua.LTable); ok {
			if list, ok := hooks.RawGetString(event).(*lua.LTable); ok {
				list.ForEach(func(_, v lua.LValue) {
					if fn, ok := v.(*lua.LFunction); ok {
						handlers = append(handlers, fn)
					}
				})
			}
		}
	}
	return handlers
}

func (le *LuaEngine) callHandlerLocked(fn *lua.LFunction, nRet int, args ...lua.LValue) ([]lua.LValue, error) {
	ctx, cancel := context.WithTimeout(context.Background(), le.timeout)
	defer cancel()
	le.L.SetContext(ctx)
	defer le.L.SetContext(nil)

	top := le.L.GetTop()
	err := le.L.CallByParam(lua.P{
		Fn:      fn,
		NRet:    nRet,
		Protect: true,
	}, args...)
	if err != nil {
		le.L.SetTop(top)
		return nil, err
	}
	res := make([]lua.LValue, nRet)
	for i := nRet - 1; i >= 0; i-- {
		res[i] = le.L.Get(-1)
		le.L.Pop(1)
	}
	return res, nil
}

// OnMonsterDrop 在怪物生成地面掉落前触发，允许 Lua 增删修改掉落表或触发权重池/播报。
func (le *LuaEngine) OnMonsterDrop(server *netserver.TCPServer, killer *PlayObject, mon *MonsterObject, plan []plannedDrop) []plannedDrop {
	if le == nil {
		return plan
	}
	le.mu.Lock()
	defer le.mu.Unlock()
	handlers := le.collectHandlersLocked("monster_drop", "on_monster_drop")
	if len(handlers) == 0 {
		return plan
	}
	le.activeSrv = server
	defer func() { le.activeSrv = nil }()

	pVal := le.playerTable(le.L, killer)
	mVal := le.monsterTable(le.L, mon)
	ctxVal := le.dropCtxTable(le.L, &plan)
	for _, fn := range handlers {
		if _, err := le.callHandlerLocked(fn, 0, pVal, mVal, ctxVal); err != nil {
			log.Logf(log.LevelWarn, "Lua", "monster_drop hook error: %v", err)
		}
	}
	return plan
}

// OnMonsterKill 在玩家击杀怪物结算基础经验前触发；返回调整后的基础经验值。
func (le *LuaEngine) OnMonsterKill(server *netserver.TCPServer, killer *PlayObject, mon *MonsterObject, baseExp int) int {
	if le == nil {
		return baseExp
	}
	le.mu.Lock()
	defer le.mu.Unlock()
	handlers := le.collectHandlersLocked("monster_kill", "on_monster_kill")
	if len(handlers) == 0 {
		return baseExp
	}
	le.activeSrv = server
	defer func() { le.activeSrv = nil }()

	pVal := le.playerTable(le.L, killer)
	mVal := le.monsterTable(le.L, mon)
	exp := baseExp
	for _, fn := range handlers {
		rets, err := le.callHandlerLocked(fn, 1, pVal, mVal, lua.LNumber(exp))
		if err != nil {
			log.Logf(log.LevelWarn, "Lua", "monster_kill hook error: %v", err)
			continue
		}
		if len(rets) > 0 {
			if num, ok := rets[0].(lua.LNumber); ok && int(num) >= 0 {
				exp = int(num)
			}
		}
	}
	return exp
}

// OnUseItem 在玩家双击使用物品前触发。
// 返回 handled=true 表示由 Lua 处理；若 Lua 返回 "keep"，生效但不消耗该物品。
func (le *LuaEngine) OnUseItem(server *netserver.TCPServer, player *PlayObject, item *protocol.UserItem, def *ItemDef) (handled bool, keepItem bool) {
	if le == nil {
		return false, false
	}
	le.mu.Lock()
	defer le.mu.Unlock()
	handlers := le.collectHandlersLocked("use_item", "on_use_item")
	if len(handlers) == 0 {
		return false, false
	}
	le.activeSrv = server
	defer func() { le.activeSrv = nil }()

	pVal := le.playerTable(le.L, player)
	iVal := le.itemTable(le.L, item, def)
	for _, fn := range handlers {
		rets, err := le.callHandlerLocked(fn, 1, pVal, iVal)
		if err != nil {
			log.Logf(log.LevelWarn, "Lua", "use_item hook error: %v", err)
			continue
		}
		if len(rets) == 0 || rets[0] == lua.LNil || rets[0] == lua.LFalse {
			continue
		}
		if s, ok := rets[0].(lua.LString); ok && strings.EqualFold(string(s), "keep") {
			return true, true
		}
		return true, false
	}
	return false, false
}

// OnPlayerLevelUp 在角色升级后触发。
func (le *LuaEngine) OnPlayerLevelUp(server *netserver.TCPServer, player *PlayObject, oldLevel, newLevel uint16) {
	if le == nil {
		return
	}
	le.mu.Lock()
	defer le.mu.Unlock()
	handlers := le.collectHandlersLocked("player_levelup", "on_player_levelup")
	if len(handlers) == 0 {
		return
	}
	le.activeSrv = server
	defer func() { le.activeSrv = nil }()

	pVal := le.playerTable(le.L, player)
	for _, fn := range handlers {
		if _, err := le.callHandlerLocked(fn, 0, pVal, lua.LNumber(oldLevel), lua.LNumber(newLevel)); err != nil {
			log.Logf(log.LevelWarn, "Lua", "player_levelup hook error: %v", err)
		}
	}
}

// OnPlayerLogin 在角色确认公告正式进入游戏世界后触发。
func (le *LuaEngine) OnPlayerLogin(server *netserver.TCPServer, player *PlayObject) {
	if le == nil {
		return
	}
	le.mu.Lock()
	defer le.mu.Unlock()
	handlers := le.collectHandlersLocked("player_login", "on_player_login")
	if len(handlers) == 0 {
		return
	}
	le.activeSrv = server
	defer func() { le.activeSrv = nil }()

	pVal := le.playerTable(le.L, player)
	for _, fn := range handlers {
		if _, err := le.callHandlerLocked(fn, 0, pVal); err != nil {
			log.Logf(log.LevelWarn, "Lua", "player_login hook error: %v", err)
		}
	}
}

// OnMonsterAI 在怪物锁定目标准备行动时触发。
// 先执行 monster_db.jsonc 指定的专属 mon.Script 函数，再执行通用 monster_ai 钩子。
// 若任意钩子返回 true，跳过内置 AI 行动；返回 false/nil 则继续执行默认 AI（适合叠加 Boss 阶段狂暴/召唤）。
func (le *LuaEngine) OnMonsterAI(server *netserver.TCPServer, mon *MonsterObject, target *PlayObject, dist int, now int64) bool {
	if le == nil || mon == nil {
		return false
	}
	le.mu.Lock()
	defer le.mu.Unlock()
	if le.L == nil {
		return false
	}

	var handlers []*lua.LFunction
	if mon.Script != "" {
		if fn, ok := le.L.GetGlobal(mon.Script).(*lua.LFunction); ok {
			handlers = append(handlers, fn)
		}
	}
	handlers = append(handlers, le.collectHandlersLocked("monster_ai", "on_monster_ai")...)
	if len(handlers) == 0 {
		return false
	}

	le.activeSrv = server
	defer func() { le.activeSrv = nil }()

	mVal := le.monsterTable(le.L, mon)
	tVal := le.playerTable(le.L, target)
	for _, fn := range handlers {
		rets, err := le.callHandlerLocked(fn, 1, mVal, tVal, lua.LNumber(dist), lua.LNumber(now))
		if err != nil {
			log.Logf(log.LevelWarn, "Lua", "monster_ai hook error (%s): %v", mon.Name, err)
			continue
		}
		if len(rets) > 0 && lua.LVAsBool(rets[0]) {
			return true
		}
	}
	return false
}
