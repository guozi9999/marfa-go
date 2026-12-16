// 本文件加载刷怪、经验、装备爆率和角色速度配置。
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/pyq0109/mirgo/internal/netserver"
	"github.com/pyq0109/mirgo/internal/protocol"
)

const (
	gameplayRatesFile  = "gameplay_rates.json"
	maxSpawnMultiplier = 100
)

// gameplayRates 保存游戏当前使用的玩法倍率。
type gameplayRates struct {
	SpawnMultiplier  int   `json:"spawnMultiplier"`
	LowExpLevel      int   `json:"lowExpLevel"`
	LowExpMultiplier int   `json:"lowExpMultiplier"`
	ExpMultiplier    int   `json:"expMultiplier"`
	DropMultiplier   int   `json:"dropMultiplier"`
	MoveSpeed        int64 `json:"moveSpeed"`
	AttackSpeed      int64 `json:"attackSpeed"`
	MagicSpeed       int64 `json:"magicSpeed"`
	TaoistSpeed      int64 `json:"taoistSpeed"`
}

// defaultGameplayRates 沿用现有游戏倍率。
func defaultGameplayRates() gameplayRates {
	return gameplayRates{
		SpawnMultiplier: 5, LowExpLevel: 40, LowExpMultiplier: 100, ExpMultiplier: 1, DropMultiplier: 5,
		MoveSpeed: 100, AttackSpeed: 100, MagicSpeed: 100, TaoistSpeed: 100,
	}
}

// validate 检查倍率和等级门槛的有效范围。
func (rates gameplayRates) validate() error {
	switch {
	case rates.SpawnMultiplier < 1 || rates.SpawnMultiplier > maxSpawnMultiplier:
		return fmt.Errorf("刷怪数量倍率必须为 1 到 %d", maxSpawnMultiplier)
	case rates.LowExpLevel < 1 || rates.LowExpLevel > 65535:
		return fmt.Errorf("经验加成等级界限必须为 1 到 65535")
	case rates.LowExpMultiplier < 1 || rates.LowExpMultiplier > 1000 || rates.ExpMultiplier < 1 || rates.ExpMultiplier > 1000:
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

// playerSpellInterval 按实际技能所属职业计算施法间隔。
func (c *ServerConfig) playerSpellInterval(job int) int64 {
	rates := c.getGameplayRates()
	switch job {
	case 1:
		return protocol.ScaleActionInterval(c.GetSpellInterval(), rates.MagicSpeed)
	case 2:
		return protocol.ScaleActionInterval(c.GetSpellInterval(), rates.TaoistSpeed)
	}
	return c.GetSpellInterval()
}

// playerLockedMeleeInterval 返回锁定目标时的近战结算间隔。
func (c *ServerConfig) playerLockedMeleeInterval() int64 {
	return protocol.ScaleActionInterval(lockedMeleeInterval, c.getGameplayRates().AttackSpeed)
}

// sendPlayerActionSpeed 在登录和保存配置后同步角色速度。
func (c *ServerConfig) sendPlayerActionSpeed(server *netserver.TCPServer, sessionID int64) {
	rates := c.getGameplayRates()
	msg := protocol.MakeDefaultMsg(protocol.SMPlayerActionSpeed, int32(rates.MoveSpeed), uint16(rates.AttackSpeed),
		uint16(min(c.playerSpellInterval(1), 65535)), uint16(min(c.playerSpellInterval(2), 65535)))
	server.Send(sessionID, msg, "")
}

// loadGameplayRates 读取已保存的倍率，未创建文件时使用默认值。
func loadGameplayRates(configDir string) (gameplayRates, error) {
	rates := defaultGameplayRates()
	data, err := os.ReadFile(filepath.Join(configDir, gameplayRatesFile))
	if os.IsNotExist(err) {
		return rates, nil
	}
	if err != nil {
		return rates, err
	}
	if err := json.Unmarshal(data, &rates); err != nil {
		return rates, err
	}
	return rates, rates.validate()
}

// killExpMultiplier 按每名角色结算前的等级选择对应倍率。
func (rates gameplayRates) killExpMultiplier(level uint16) int {
	if int(level) < rates.LowExpLevel {
		return rates.LowExpMultiplier
	}
	return rates.ExpMultiplier
}

// getGameplayRates 为未加载外部配置的调用方提供相同的默认倍率。
func (c *ServerConfig) getGameplayRates() gameplayRates {
	if c != nil {
		if rates := c.gameplay.Load(); rates != nil {
			return *rates
		}
	}
	return defaultGameplayRates()
}

// applyGameplayRates 在主循环更新倍率，数量增加时让各刷新点重新检查存量。
func (e *UserEngine) applyGameplayRates(rates gameplayRates) {
	if rates.SpawnMultiplier > e.Config.getGameplayRates().SpawnMultiplier {
		for i := range e.MonGenList {
			e.MonGenList[i].LastTick = 0
		}
	}
	e.Config.gameplay.Store(&rates)
}
