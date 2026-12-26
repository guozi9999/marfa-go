package gmconfig

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const (
	// GameplayRatesFile 是游戏倍率配置文件名。
	GameplayRatesFile = "gameplay_rates.json"
	// MaxSpawnMultiplier 是刷怪数量倍率上限。
	MaxSpawnMultiplier = 100
)

// GameplayRates 保存游戏当前使用的玩法倍率。
type GameplayRates struct {
	SpawnMultiplier   int   `json:"spawnMultiplier"`
	LowExpLevel       int   `json:"lowExpLevel"`
	LowExpMultiplier  int   `json:"lowExpMultiplier"`
	MidExpLevel       int   `json:"midExpLevel"`
	MidExpMultiplier  int   `json:"midExpMultiplier"`
	HighExpLevel      int   `json:"highExpLevel"`
	HighExpMultiplier int   `json:"highExpMultiplier"`
	ExpMultiplier     int   `json:"expMultiplier"`
	DropMultiplier    int   `json:"dropMultiplier"`
	MoveSpeed         int64 `json:"moveSpeed"`
	AttackSpeed       int64 `json:"attackSpeed"`
	MagicSpeed        int64 `json:"magicSpeed"`
	TaoistSpeed       int64 `json:"taoistSpeed"`
}

// DefaultGameplayRates 返回默认玩法倍率。
func DefaultGameplayRates() GameplayRates {
	return GameplayRates{
		SpawnMultiplier: 5, LowExpLevel: 40, LowExpMultiplier: 100,
		MidExpLevel: 60, MidExpMultiplier: 30,
		HighExpLevel: 80, HighExpMultiplier: 10,
		ExpMultiplier: 1, DropMultiplier: 5,
		MoveSpeed: 100, AttackSpeed: 100, MagicSpeed: 100, TaoistSpeed: 100,
	}
}

// Validate 检查倍率和等级门槛的有效范围。
func (rates GameplayRates) Validate() error {
	switch {
	case rates.SpawnMultiplier < 1 || rates.SpawnMultiplier > MaxSpawnMultiplier:
		return fmt.Errorf("刷怪数量倍率必须为 1 到 %d", MaxSpawnMultiplier)
	case rates.LowExpLevel < 1 || rates.LowExpLevel > 65535 ||
		rates.MidExpLevel < 1 || rates.MidExpLevel > 65535 ||
		rates.HighExpLevel < 1 || rates.HighExpLevel > 65535:
		return fmt.Errorf("经验加成等级界限必须为 1 到 65535")
	case rates.LowExpMultiplier < 1 || rates.LowExpMultiplier > 1000 ||
		rates.MidExpMultiplier < 1 || rates.MidExpMultiplier > 1000 ||
		rates.HighExpMultiplier < 1 || rates.HighExpMultiplier > 1000 ||
		rates.ExpMultiplier < 1 || rates.ExpMultiplier > 1000:
		return fmt.Errorf("经验倍率必须为 1 到 1000")
	case rates.DropMultiplier < 1 || rates.DropMultiplier > 1000:
		return fmt.Errorf("装备爆率倍率必须为 1 到 1000")
	case rates.MoveSpeed < 10 || rates.MoveSpeed > 300 || rates.AttackSpeed < 10 || rates.AttackSpeed > 300:
		return fmt.Errorf("移动和物理攻击速度必须为 10%% 到 300%%")
	case rates.MagicSpeed < 1 || rates.MagicSpeed > 500 || rates.TaoistSpeed < 1 || rates.TaoistSpeed > 500:
		return fmt.Errorf("魔法和道术施法速度必须为 1%% 到 500%%")
	}
	return nil
}

// KillExpMultiplier 按每名角色结算前的等级选择对应倍率：
// 低于 LowExpLevel 用 LowExpMultiplier，低于 MidExpLevel 用 MidExpMultiplier，
// 低于 HighExpLevel 用 HighExpMultiplier，其余用 ExpMultiplier。
func (rates GameplayRates) KillExpMultiplier(level uint16) int {
	lv := int(level)
	switch {
	case lv < rates.LowExpLevel:
		return rates.LowExpMultiplier
	case lv < rates.MidExpLevel:
		return rates.MidExpMultiplier
	case lv < rates.HighExpLevel:
		return rates.HighExpMultiplier
	default:
		return rates.ExpMultiplier
	}
}

// LoadGameplayRates 读取已保存的倍率，未创建文件时使用默认值。
func LoadGameplayRates(configDir string) (GameplayRates, error) {
	rates := DefaultGameplayRates()
	data, err := os.ReadFile(filepath.Join(configDir, GameplayRatesFile))
	if os.IsNotExist(err) {
		return rates, nil
	}
	if err != nil {
		return rates, err
	}
	if err := json.Unmarshal(data, &rates); err != nil {
		return rates, err
	}
	return rates, rates.Validate()
}
