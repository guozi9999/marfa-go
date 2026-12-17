// 假玩家的生命周期、练级区域、存档及 GM 管理命令。
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/pyq0109/mirgo/internal/log"
	"github.com/pyq0109/mirgo/internal/netserver"
	"github.com/pyq0109/mirgo/internal/protocol"
)

// fakePlayerZone 指定达到对应等级后使用的练级区域。
type fakePlayerZone struct {
	Level uint16 `json:"level"`
	Map   string `json:"map"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	Range int    `json:"range"`
}

// fakePlayerSave 保存跨重启的角色状态。运行时对象编号随世界重建。
type fakePlayerSave struct {
	Name          string
	Map           string
	X, Y, Dir     int
	Level, HP, MP uint16
	Exp           uint32
	Gold, PkPoint int
	BonusPoint    int
	DeathTick     int64
	ActivePK      bool
	Paused        bool
	Offline       bool
	Zones         []fakePlayerZone
	Bag           []*protocol.UserItem
	Equipment     [13]*protocol.UserItem
}

// fakePlayer 将 AI 状态附加到普通玩家角色。
type fakePlayer struct {
	character *PlayObject
	zones     []fakePlayerZone
	activePK  bool
	paused    bool
	nextThink int64
	resting   bool
	lastZone  fakePlayerZone
	patrol    [2]int
	patrolEnd int64
}

// init 注册假玩家 GM 命令。
func init() {
	registerGMCommand(&gmCmdDef{key: "BotAdd", name: "BotAdd", permMin: 6, usage: "名称 [主动PK:0或1]", handler: (*PlayObject).cmdBotAdd})
	registerGMCommand(&gmCmdDef{key: "BotZone", name: "BotZone", permMin: 6, usage: "名称 等级 地图 X Y 半径", handler: (*PlayObject).cmdBotZone})
	registerGMCommand(&gmCmdDef{key: "Bot", name: "Bot", permMin: 6, usage: "[名称 [pause|resume|offline|pk|defend]]", handler: (*PlayObject).cmdBot})
}

// fakePlayerNameExists 为真人建角保留已有假玩家的名字，包括已下线的角色。
func (e *UserEngine) fakePlayerNameExists(name string) bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	_, exists := e.fakePlayers[strings.ToLower(name)]
	return exists
}

// restoreFakePlayer 根据存档重建角色，并恢复物品编号的分配起点。
func (e *UserEngine) restoreFakePlayer(saved fakePlayerSave) *fakePlayer {
	p := NewPlayObject(&netserver.Session{State: netserver.StateInGame}, saved.Name, e.nextMonsterID)
	e.nextMonsterID++
	p.isFakePlayer = true
	p.Engine, p.MapMgr, p.ItemDB, p.MagicDB = e, e.mapMgr, e.ItemDB, e.MagicDB
	p.WalkSpeed, p.RunSpeed = e.Config.GetDefaultWalkSpeed(), e.Config.GetDefaultWalkSpeed()
	p.ViewRange = e.Config.GetViewRange()
	p.AllowDeal, p.HearWhisper = false, false
	p.AttackMode = AttackModeAll
	p.WAbil.Level, p.WAbil.Exp = saved.Level, saved.Exp
	p.MapName, p.CurrX, p.CurrY, p.Dir = saved.Map, saved.X, saved.Y, saved.Dir
	p.Gold, p.PkPoint, p.BonusPoint = saved.Gold, saved.PkPoint, saved.BonusPoint
	p.ItemList, p.UseItems = saved.Bag, saved.Equipment
	for _, items := range [][]*protocol.UserItem{p.ItemList, p.UseItems[:]} {
		for _, item := range items {
			if item != nil {
				e.nextItemID = max(e.nextItemID, item.MakeIndex+1)
			}
		}
	}
	p.repairItemIDs()
	p.RecalcAbilitys()
	p.updateAppearance()
	p.WAbil.HP, p.WAbil.MP = min(saved.HP, p.WAbil.MaxHP), min(saved.MP, p.WAbil.MaxMP)
	p.Death, p.deathTick = saved.HP == 0, saved.DeathTick
	p.LastPkDecayTick = time.Now().UnixMilli()
	p.Ghost = true
	return &fakePlayer{character: p, zones: saved.Zones, activePK: saved.ActivePK, paused: saved.Paused}
}

// zone 按角色等级选择已解锁的最高阶练级区域。
func (bot *fakePlayer) zone() fakePlayerZone {
	zone := bot.zones[0]
	for _, candidate := range bot.zones[1:] {
		if candidate.Level > bot.character.WAbil.Level {
			break
		}
		zone = candidate
	}
	return zone
}

// enter 将角色放回世界，优先使用上次离场的位置。
func (bot *fakePlayer) enter() bool {
	p := bot.character
	env := p.MapMgr.FindMap(p.MapName)
	x, y, ok := findWalkableNear(env, p.CurrX, p.CurrY, 5)
	if !ok {
		zone := bot.zone()
		env = p.MapMgr.FindMap(zone.Map)
		x, y, ok = findWalkableNear(env, zone.X, zone.Y, zone.Range)
		if !ok {
			return false
		}
	}
	p.envir, p.MapName, p.CurrX, p.CurrY = env, env.Name, x, y
	p.Ghost, p.ReadyToRun = false, true
	p.EnterMapTick = time.Now().UnixMilli()
	env.AddObject(x, y, OS_MOVINGOBJECT, p)
	p.Engine.AddPlayer(p)
	if p.Death {
		env.broadcastDeathMsg(p.BaseObject, p.ID, x, y, p.Dir, false)
	} else {
		p.SendRefMsg(RM_TURN, p.Dir, x, y, p.Name)
	}
	return true
}

// leave 移出假玩家并保留它的养成进度。
func (bot *fakePlayer) leave(server *netserver.TCPServer) {
	p := bot.character
	p.CancelDeal(server)
	p.Ghost, p.ReadyToRun = true, false
	p.SendRefMsg(RM_DISAPPEAR, 0, 0, 0, "")
	p.envir.RemoveObject(p.CurrX, p.CurrY, OS_MOVINGOBJECT, p)
	p.envir = nil
	p.LastHiterID, p.LastHiterTick = 0, 0
	bot.lastZone = fakePlayerZone{}
	p.Engine.RemovePlayer(p.ID)
}

// loadFakePlayers 启动时读取与角色数据库配套的假玩家存档。
func (e *UserEngine) loadFakePlayers() error {
	data, err := os.ReadFile(e.fakePlayerPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var saved []fakePlayerSave
	if err := json.Unmarshal(data, &saved); err != nil {
		return err
	}
	for _, record := range saved {
		if record.Name == "" || record.Level == 0 || len(record.Zones) == 0 || record.Zones[0].Level != 1 {
			return fmt.Errorf("假玩家 %q 缺少名称、等级或一级练级区域", record.Name)
		}
		key := strings.ToLower(record.Name)
		exists, err := e.db.CharacterNameExists(record.Name)
		if err != nil {
			return err
		}
		if exists || e.fakePlayers[key] != nil {
			return fmt.Errorf("假玩家名称重复：%s", record.Name)
		}
		bot := e.restoreFakePlayer(record)
		e.fakePlayers[key] = bot
		if !record.Offline && !bot.enter() {
			log.Logf(log.LevelWarn, "FakePlayer", "%s 没有可用的入场落点，暂时下线", record.Name)
		}
	}
	return nil
}

// saveFakePlayers 写完临时文件后替换存档，避免部分写入覆盖上一次存档。
func (e *UserEngine) saveFakePlayers() error {
	if len(e.fakePlayers) == 0 {
		return nil
	}
	saved := make([]fakePlayerSave, 0, len(e.fakePlayers))
	for _, bot := range e.fakePlayers {
		p := bot.character
		saved = append(saved, fakePlayerSave{
			Name: p.Name, Map: p.MapName, X: p.CurrX, Y: p.CurrY, Dir: p.Dir,
			Level: p.WAbil.Level, Exp: p.WAbil.Exp, HP: p.WAbil.HP, MP: p.WAbil.MP,
			Gold: p.Gold, PkPoint: p.PkPoint, BonusPoint: p.BonusPoint, DeathTick: p.deathTick,
			ActivePK: bot.activePK, Paused: bot.paused, Offline: p.Ghost,
			Zones: bot.zones, Bag: p.ItemList, Equipment: p.UseItems,
		})
	}
	slices.SortFunc(saved, func(a, b fakePlayerSave) int { return strings.Compare(a.Name, b.Name) })
	file, err := os.CreateTemp(filepath.Dir(e.fakePlayerPath), ".fakeplayers-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	writeErr := encoder.Encode(saved)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), e.fakePlayerPath)
}

// cmdBotAdd 在 GM 所在地图创建一级战士，并将附近设为首个练级区。
func (p *PlayObject) cmdBotAdd(server *netserver.TCPServer, params []string) bool {
	if len(params) < 1 || len(params) > 2 || len(params) == 2 && params[1] != "0" && params[1] != "1" {
		p.sysMsg(server, "用法：@BotAdd 名称 [主动PK:0或1]")
		return true
	}
	zone := fakePlayerZone{Level: 1, Map: p.MapName, X: p.CurrX, Y: p.CurrY, Range: 24}
	if err := p.Engine.addFakePlayer(server, params[0], zone, len(params) == 2 && params[1] == "1"); err != nil {
		p.sysMsg(server, err.Error())
		return true
	}
	p.reportBotChange(server, "假玩家已入场："+params[0])
	return true
}

// validateFakePlayerZone 校验练级区，并使用地图的正式编号。
func (e *UserEngine) validateFakePlayerZone(zone *fakePlayerZone) error {
	env := e.mapMgr.FindMap(zone.Map)
	if env == nil || !env.CanWalkAdmin(zone.X, zone.Y) {
		return fmt.Errorf("地图不存在或练级中心坐标不可通行")
	}
	if zone.Level == 0 || zone.Range < 4 || zone.Range > 64 {
		return fmt.Errorf("起始等级必须大于 0，半径必须为 4 至 64 格")
	}
	zone.Map = env.Name
	return nil
}

// addFakePlayer 创建一级战士并将其放入首个练级区。
func (e *UserEngine) addFakePlayer(server *netserver.TCPServer, name string, zone fakePlayerZone, activePK bool) error {
	name = strings.TrimSpace(name)
	length := utf8.RuneCountInString(name)
	cfg := e.Config
	if len(name) < cfg.GetMinNameLen() || length < 2 || length > cfg.GetMaxNameLen() ||
		!checkChrName(name) || !checkDenyChrName(name, denyChrNameList) {
		return fmt.Errorf("假玩家名称不符合角色命名规则")
	}
	exists, err := e.db.CharacterNameExists(name)
	if err != nil || exists || e.fakePlayerNameExists(name) {
		return fmt.Errorf("角色名已使用或无法查询角色名")
	}
	if e.ItemDB == nil {
		return fmt.Errorf("物品表不可用")
	}
	if err := e.validateFakePlayerZone(&zone); err != nil {
		return err
	}
	bot := e.restoreFakePlayer(fakePlayerSave{
		Name: name, Map: zone.Map, X: zone.X, Y: zone.Y,
		Level: 1, HP: 65535, MP: 65535, ActivePK: activePK,
		Zones: []fakePlayerZone{zone},
	})
	if !bot.enter() {
		return fmt.Errorf("附近没有可用的入场落点")
	}
	fighter := bot.character
	for _, name := range []string{"木剑", "布衣(男)"} {
		if starter := e.ItemDB.GetByName(name); starter != nil {
			fighter.GiveItem(starter.Idx)
		}
	}
	for range 2 {
		fighter.GiveItem(1)
	}
	fighter.RecalcAbilitys()
	bot.manageGear(server)
	e.mu.Lock()
	e.fakePlayers[strings.ToLower(name)] = bot
	e.mu.Unlock()
	return nil
}

// cmdBotZone 增加或替换指定起始等级的练级区。
func (p *PlayObject) cmdBotZone(server *netserver.TCPServer, params []string) bool {
	if len(params) != 6 {
		p.sysMsg(server, "用法：@BotZone 名称 等级 地图 X Y 半径")
		return true
	}
	level, errLevel := strconv.ParseUint(params[1], 10, 16)
	x, errX := strconv.Atoi(params[3])
	y, errY := strconv.Atoi(params[4])
	radius, errRange := strconv.Atoi(params[5])
	if errLevel != nil || errX != nil || errY != nil || errRange != nil {
		p.sysMsg(server, "等级、坐标和半径必须为整数")
		return true
	}
	zone := fakePlayerZone{Level: uint16(level), Map: params[2], X: x, Y: y, Range: radius}
	if err := p.Engine.setFakePlayerZone(params[0], zone); err != nil {
		p.sysMsg(server, err.Error())
		return true
	}
	p.reportBotChange(server, "练级区域已更新")
	return true
}

// setFakePlayerZone 以起始等级为键新增或更新练级区域。
func (e *UserEngine) setFakePlayerZone(name string, zone fakePlayerZone) error {
	bot := e.fakePlayers[strings.ToLower(strings.TrimSpace(name))]
	if bot == nil {
		return fmt.Errorf("找不到假玩家：%s", name)
	}
	if err := e.validateFakePlayerZone(&zone); err != nil {
		return err
	}
	idx, found := slices.BinarySearchFunc(bot.zones, zone, func(a, b fakePlayerZone) int {
		return int(a.Level) - int(b.Level)
	})
	if found {
		bot.zones[idx] = zone
	} else {
		bot.zones = slices.Insert(bot.zones, idx, zone)
	}
	bot.patrolEnd = 0
	return nil
}

// cmdBot 查看假玩家状态，或调整在线状态和 PK 策略。
func (p *PlayObject) cmdBot(server *netserver.TCPServer, params []string) bool {
	e := p.Engine
	if len(params) == 0 {
		names := make([]string, 0, len(e.fakePlayers))
		for _, bot := range e.fakePlayers {
			names = append(names, bot.character.Name)
		}
		slices.Sort(names)
		p.sysMsg(server, fmt.Sprintf("假玩家 %d 个 %s", len(names), strings.Join(names, "、")))
		return true
	}
	bot := e.fakePlayers[strings.ToLower(params[0])]
	if bot == nil {
		p.sysMsg(server, "找不到假玩家："+params[0])
		return true
	}
	character := bot.character
	if len(params) == 1 {
		status := "活动中"
		if character.Ghost {
			status = "已下线"
		} else if bot.paused {
			status = "已暂停"
		}
		p.sysMsg(server, fmt.Sprintf("%s %s 等级 %d 经验 %d/%d 地图 %s(%d,%d) 主动PK %t",
			character.Name, status, character.WAbil.Level, character.WAbil.Exp, character.GetMaxExp(),
			character.MapName, character.CurrX, character.CurrY, bot.activePK))
		return true
	}
	if len(params) > 2 {
		p.sysMsg(server, "用法：@Bot [名称 [pause|resume|offline|pk|defend]]")
		return true
	}
	switch strings.ToLower(params[1]) {
	case "pause":
		bot.paused = true
	case "resume":
		if character.Ghost && !bot.enter() {
			p.sysMsg(server, "没有可用的入场落点")
			return true
		}
		bot.paused = false
	case "offline":
		if !character.Ghost {
			bot.leave(server)
		}
	case "pk":
		bot.activePK = true
	case "defend":
		bot.activePK = false
	default:
		p.sysMsg(server, "用法：@Bot [名称 [pause|resume|offline|pk|defend]]")
		return true
	}
	p.reportBotChange(server, "假玩家状态已更新："+character.Name)
	return true
}

// reportBotChange 立即保存 GM 修改并报告结果。
func (p *PlayObject) reportBotChange(server *netserver.TCPServer, message string) {
	if err := p.Engine.saveFakePlayers(); err != nil {
		log.Logf(log.LevelError, "FakePlayer", "存档失败：%v", err)
		message += "，存档失败，游戏服将定期重试"
	}
	p.sysMsg(server, message)
}
