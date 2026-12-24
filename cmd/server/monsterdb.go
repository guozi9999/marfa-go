package main

import (
	"os"

	"github.com/guozi9999/marfago/internal/log"
)

type MonsterDef struct {
	Name           string `json:"name"`
	Race           int    `json:"race"`
	RaceImg        int    `json:"raceImg"`
	Appr           int    `json:"appr"`
	Lvl            int    `json:"lvl"`
	Undead         int    `json:"undead"`
	Exp            int    `json:"exp"`
	HP             int    `json:"hp"`
	AC             int    `json:"ac"`
	MAC            int    `json:"mac"`
	DC             int    `json:"dc"`
	DCMax          int    `json:"dcMax"`
	MC             int    `json:"mc"`
	SC             int    `json:"sc"`
	Speed          int    `json:"speed"`
	Hit            int    `json:"hit"`
	ViewRange      int    `json:"viewRange"`
	CoolEye        int    `json:"coolEye"`
	WalkSpeed      int    `json:"walkSpeed"`
	AttackSpd      int    `json:"attackSpd"`
	WalkStep       int    `json:"walkStep"`
	WalkWait       int    `json:"walkWait"`
	Slave          string `json:"slave"`
	MagID          int    `json:"magId"`
	AI             string `json:"ai,omitempty"`             // 可选：用可读 AI 名称覆盖 Race 默认行为
	Script         string `json:"script,omitempty"`         // 可选：专属 Lua AI 回调函数名
	DropMultiplier int    `json:"dropMultiplier,omitempty"` // 可选：单怪独立爆率倍率（<=0 按 1 处理）
	AnnounceSpawn  string `json:"announceSpawn,omitempty"`  // 可选：刷新全服公告（支持 {name}/{map}/{x}/{y}）
	AnnounceKill   string `json:"announceKill,omitempty"`   // 可选：击杀全服公告（支持 {killer}/{name}/{map}）
}

type MonsterDB struct {
	Monsters []MonsterDef
	byName   map[string]*MonsterDef
}

func LoadMonsterDB(path string) (*MonsterDB, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var raw struct {
		Monsters []MonsterDef `json:"monsters"`
	}
	if err := parseJSONC(data, &raw); err != nil {
		return nil, err
	}

	db := &MonsterDB{
		Monsters: raw.Monsters,
		byName:   make(map[string]*MonsterDef),
	}
	for i := range db.Monsters {
		mon := &db.Monsters[i]
		db.byName[mon.Name] = mon
	}
	log.Logf(log.LevelInfo, "MonsterDB", "loaded %d monsters from %s", len(db.Monsters), path)
	return db, nil
}

func (db *MonsterDB) GetByName(name string) *MonsterDef {
	return db.byName[name]
}
