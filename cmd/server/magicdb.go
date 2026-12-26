// 加载技能配置并建立角色技能的按编号和按名称索引。
package main

import (
	"math"
	"os"
	"strings"

	"github.com/guozi9999/marfago/internal/log"
)

type MagicDef struct {
	MagID       int    `json:"magId"`
	MagName     string `json:"magName"`
	EffectType  int    `json:"effectType"`
	Effect      int    `json:"effect"`
	Spell       int    `json:"spell"`
	DefSpell    int    `json:"defSpell"` // 基础魔法值消耗
	Power       int    `json:"power"`
	MaxPower    int    `json:"maxPower"`
	Job         int    `json:"job"`
	NeedL1      int    `json:"needL1"`
	Delay       int    `json:"delay"`
	DefPower    int    `json:"defPower"`    // Delphi MagicInfo.btDefPower
	DefMaxPower int    `json:"defMaxPower"` // Delphi MagicInfo.btDefMaxPower
	MaxTrainLv  int    `json:"maxTrainLv"`  // Delphi MagicInfo.btTrainLv
}

type MagicDB struct {
	Magics []MagicDef
	byID   map[int]*MagicDef
	byName map[string]*MagicDef
}

// scale 按技能等级缩放基础值，遵循 Delphi Round 的取整规则。
func (def *MagicDef) scale(value, level int) int {
	return int(math.RoundToEven(float64(value*(level+1)) / float64(def.MaxTrainLv+1)))
}

// spellCost 返回配置中的基础消耗加上受技能等级影响的消耗，并按当前规则降低为十分之一。
func (def *MagicDef) spellCost(level int) int {
	cost := (def.DefSpell + def.scale(def.Spell, level)) / 10
	if cost < 1 {
		return 1
	}
	return cost
}

func LoadMagicDB(path string) (*MagicDB, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var raw struct {
		Magics []MagicDef `json:"magic"`
	}
	if err := parseJSONC(data, &raw); err != nil {
		return nil, err
	}

	db := &MagicDB{
		Magics: raw.Magics,
		byID:   make(map[int]*MagicDef),
		byName: make(map[string]*MagicDef),
	}
	for i := range db.Magics {
		magic := &db.Magics[i]
		// 玩家和英雄技能共用编号，玩家查询优先取玩家定义。
		current := db.byID[magic.MagID]
		if current == nil || (strings.HasPrefix(current.MagName, "英雄") && !strings.HasPrefix(magic.MagName, "英雄")) {
			db.byID[magic.MagID] = magic
		}
		db.byName[magic.MagName] = magic
	}
	log.Logf(log.LevelInfo, "MagicDB", "loaded %d magics from %s", len(db.Magics), path)
	return db, nil
}

func (db *MagicDB) GetByID(id int) *MagicDef {
	return db.byID[id]
}

func (db *MagicDB) GetByName(name string) *MagicDef {
	return db.byName[name]
}

// supportsSkillBook 按学习技能书的同名规则匹配已实现的玩家技能。
func (db *MagicDB) supportsSkillBook(name string) bool {
	if db == nil || strings.HasPrefix(name, "英雄") {
		return false
	}
	def := db.GetByName(name)
	if def == nil {
		return false
	}
	switch def.MagID {
	case 3, 4, 7, 12, 25, 40: // 在角色属性或出刀时结算的技能
		return true
	default:
		return isImplementedActiveSpell(def.MagID)
	}
}
