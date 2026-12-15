// 验证技能配置中的同编号英雄条目不会覆盖角色技能。
package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLoadMagicDBPrefersPlayerSkill 验证两种配置顺序和按名称访问。
func TestLoadMagicDBPrefersPlayerSkill(t *testing.T) {
	path := filepath.Join(t.TempDir(), "magic.jsonc")
	const player = `{"magId":1,"magName":"火球术","spell":4}`
	const hero = `{"magId":1,"magName":"英雄火球术","spell":8}`
	for _, entries := range []string{player + "," + hero, hero + "," + player} {
		if err := os.WriteFile(path, []byte(`{"magic":[`+entries+`]}`), 0600); err != nil {
			t.Fatal(err)
		}
		db, err := LoadMagicDB(path)
		if err != nil {
			t.Fatal(err)
		}
		skill := db.GetByID(1)
		if skill == nil || skill.MagName != "火球术" || skill.Spell != 4 {
			t.Fatalf("玩家技能索引错误：%+v", skill)
		}
		if heroDef := db.GetByName("英雄火球术"); heroDef == nil || heroDef.Spell != 8 {
			t.Fatalf("英雄技能名称索引错误：%+v", heroDef)
		}
	}
}
