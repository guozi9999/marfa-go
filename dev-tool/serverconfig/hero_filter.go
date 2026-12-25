package main

import "strings"

// comboSkillBookNames 是仅用于英雄合击系统的技能书名称。
// 「火龙气焰」同时存在合击书（StdItems idx=412, shape=99, aniCount=98）与
// 普通法师技能书（idx=671, shape=1），不放入此集合，改由结构字段或去重区分。
var comboSkillBookNames = map[string]bool{
	"破魂斩":  true,
	"劈星斩":  true,
	"雷霆一击": true,
	"噬魂沼泽": true,
	"末日审判": true,
}

// isHeroStdItem 判断 StdItems 记录是否属于英雄技能书或合击技能书。
// 普通装备（如「英雄头盔」stdMode=15）与普通「火龙气焰」（shape=1）返回 false。
func isHeroStdItem(item StdItem) bool {
	if item.StdMode != 4 {
		return false
	}
	return strings.HasPrefix(item.Name, "英雄") || (item.Shape == 99 && item.AniCount == 98)
}

// isHeroMagic 判断 Magic 记录是否属于英雄技能。
func isHeroMagic(m MagicDef) bool {
	return strings.HasPrefix(m.MagName, "英雄")
}

// isHeroNamedEntry 用于仅含物品名的辅助配置表（filter_items / item_rules），
// 过滤英雄技能书与纯合击书，保留普通装备「英雄头盔」。
func isHeroNamedEntry(name string) bool {
	if comboSkillBookNames[name] {
		return true
	}
	return strings.HasPrefix(name, "英雄") && name != "英雄头盔"
}

// isHeroStringKey 判断 String.ini 消息键是否属于英雄系统。
func isHeroStringKey(key string) bool {
	return strings.Contains(strings.ToLower(key), "hero")
}

// isHeroMerchant 判断商人定义或脚本文件名是否属于英雄使者。
func isHeroMerchant(id, name string) bool {
	return id == "英雄使者" || name == "英雄使者"
}

func isHeroNpcScript(filename string) bool {
	return strings.HasPrefix(filename, "英雄使者-")
}
