// 本文件加载刷怪、经验、装备爆率和角色速度配置。
package main

import (
	"github.com/guozi9999/marfago/internal/gmconfig"
	"github.com/guozi9999/marfago/internal/netserver"
	"github.com/guozi9999/marfago/internal/protocol"
)

const gameplayRatesFile = gmconfig.GameplayRatesFile

// gameplayRates 保存游戏当前使用的玩法倍率。
type gameplayRates = gmconfig.GameplayRates

// defaultGameplayRates 沿用现有游戏倍率。
func defaultGameplayRates() gameplayRates {
	return gmconfig.DefaultGameplayRates()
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

// sendPlayerActionSpeed 在登录和保存配置后同步角色速度。
func (c *ServerConfig) sendPlayerActionSpeed(server *netserver.TCPServer, sessionID int64) {
	rates := c.getGameplayRates()
	msg := protocol.MakeDefaultMsg(protocol.SMPlayerActionSpeed, int32(rates.MoveSpeed), uint16(rates.AttackSpeed),
		uint16(min(c.playerSpellInterval(1), 65535)), uint16(min(c.playerSpellInterval(2), 65535)))
	server.Send(sessionID, msg, "")
}

// loadGameplayRates 读取已保存的倍率，未创建文件时使用默认值。
func loadGameplayRates(configDir string) (gameplayRates, error) {
	return gmconfig.LoadGameplayRates(configDir)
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
