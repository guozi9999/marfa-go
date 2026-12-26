// 本文件按服务器、账号和角色保存 F12 内挂设置。
package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/guozi9999/marfago/internal/log"
	"github.com/guozi9999/marfago/internal/protocol"
)

// assistOptions 保存基础、视距、自动技能和挂机选项。
type assistOptions struct {
	Zoom, HuntRadius int
	MonsterFilter    string
	HideNames        bool
	HideCorpses      bool
	HideTargetHUD    bool
	AutoFire         bool
	CloseFire        bool
	AutoShield       bool
	MagicLock        bool
	AutoHeal         bool
	AutoSummon       bool
	DisableThrust    bool
	DisableWide      bool
}

// assistProfile 是本地配置文件格式，运行时计时器和挂机状态不写入。
type assistProfile struct {
	Belt            [protocol.BeltSlots]uint16
	Options         assistOptions
	ItemRules       map[string]assistItemRule
	Protection      [protectRuleCount]protectionRule
	HideDrops       bool
	ShowLootBonus   bool
	OnlyLootBonus   bool
	LootBonusPickup bool
	ItemNames       bool
	AutoPickup      bool
	GapThrust       bool
	SmartWide       bool
}

// defaultAssistOptions 返回当前角色未配置时的视距和挂机范围。
func defaultAssistOptions() assistOptions { return assistOptions{Zoom: 100, HuntRadius: 8} }

// loadAssistSettings 初始化角色的设置，然后读取独立的本地文件。
func (s *PlayScene) loadAssistSettings(server, account, character string) {
	items := s.State.collectInventoryItems()
	s.State.BeltItems = [protocol.BeltSlots]*BagItem{}
	s.State.beltTypes = [protocol.BeltSlots]uint16{}
	defer s.State.layoutInventory(items, [protocol.BeltSlots]int32{})
	s.assistOptions = defaultAssistOptions()
	s.spellTarget = nil
	s.assistItems = assistItemSettings{}
	s.protection = newAssistProtection()
	s.autoPickup, s.gapThrust, s.smartWideHit = false, false, false
	s.showAllItemNames = true
	s.assistFile = ""
	s.restoreSwords = true
	s.nextAutoSpell = 0
	dir, err := os.UserConfigDir()
	if err != nil || character == "" {
		return
	}
	key := sha256.Sum256([]byte(strings.ToLower(server + "\x00" + account + "\x00" + character)))
	s.assistFile = filepath.Join(dir, "mirgo", "assist", fmt.Sprintf("%x.json", key))
	data, err := os.ReadFile(s.assistFile)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Logf(log.LevelWarn, "Assist", "读取内挂设置失败: %v", err)
		}
		return
	}
	var profile assistProfile
	if err := json.Unmarshal(data, &profile); err != nil {
		log.Logf(log.LevelWarn, "Assist", "内挂设置格式错误: %v", err)
		return
	}
	profile.Options.Zoom = max(75, min(profile.Options.Zoom, 125))
	profile.Options.HuntRadius = max(3, min(profile.Options.HuntRadius, 16))
	for i := range profile.Protection {
		rule := &profile.Protection[i]
		rule.Threshold = max(5, min(rule.Threshold, 95))
		rule.Interval = max(700, min(rule.Interval, 60000))
		rule.Priority = max(1, min(rule.Priority, protectRuleCount))
	}
	s.State.beltTypes = profile.Belt
	s.assistOptions = profile.Options
	s.assistItems.rules, s.assistItems.hideAll = profile.ItemRules, profile.HideDrops
	s.assistItems.showLootBonus = profile.ShowLootBonus
	s.assistItems.onlyLootBonus = profile.OnlyLootBonus
	s.assistItems.lootBonusPickup = profile.LootBonusPickup
	s.protection.rules = profile.Protection
	s.showAllItemNames, s.autoPickup = profile.ItemNames, profile.AutoPickup
	s.gapThrust, s.smartWideHit = profile.GapThrust, profile.SmartWide
}

// saveAssistSettings 原子替换当前角色的配置文件。
func (s *PlayScene) saveAssistSettings() {
	if s.assistFile == "" {
		return
	}
	profile := assistProfile{
		Belt:            s.State.beltTypes,
		Options:         s.assistOptions,
		ItemRules:       s.assistItems.rules,
		Protection:      s.protection.rules,
		HideDrops:       s.assistItems.hideAll,
		ShowLootBonus:   s.assistItems.showLootBonus,
		OnlyLootBonus:   s.assistItems.onlyLootBonus,
		LootBonusPickup: s.assistItems.lootBonusPickup,
		ItemNames:       s.showAllItemNames,
		AutoPickup:      s.autoPickup,
		GapThrust:       s.gapThrust,
		SmartWide:       s.smartWideHit,
	}
	data, err := json.MarshalIndent(profile, "", "  ")
	if err != nil {
		log.Logf(log.LevelWarn, "Assist", "编码内挂设置失败: %v", err)
		return
	}
	dir := filepath.Dir(s.assistFile)
	if err := os.MkdirAll(dir, 0700); err != nil {
		log.Logf(log.LevelWarn, "Assist", "创建内挂配置目录失败: %v", err)
		return
	}
	file, err := os.CreateTemp(dir, "settings-*.tmp")
	if err != nil {
		log.Logf(log.LevelWarn, "Assist", "创建内挂配置失败: %v", err)
		return
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(file.Name(), s.assistFile)
	}
	if err != nil {
		log.Logf(log.LevelWarn, "Assist", "保存内挂配置失败: %v", err)
		s.AddSysMsg("保存内挂配置失败")
	}
}
