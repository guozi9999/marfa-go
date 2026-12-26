package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestApplyStdItemShapeOverride 验证祈祷套 4 件按老版本 Shape 修正，其余物品不变。
func TestApplyStdItemShapeOverride(t *testing.T) {
	cases := []struct {
		name      string
		shape     int
		wantShape int
	}{
		{"祈祷手镯", 0, 126},
		{"祈祷项链", 0, 127},
		{"祈祷戒指", 0, 128},
		{"祈祷头盔", 0, 129},
		{"普通戒指", 0, 0},
	}
	for _, tc := range cases {
		item := StdItem{Name: tc.name, Shape: tc.shape}
		applyStdItemShapeOverride(&item)
		if item.Shape != tc.wantShape {
			t.Errorf("%s shape = %d, want %d", tc.name, item.Shape, tc.wantShape)
		}
	}
}

// TestNormalizeMonItemName 验证掉落表中的全角括号物品名会统一为半角，与物品表匹配。
func TestNormalizeMonItemName(t *testing.T) {
	cases := map[string]string{
		"天衣无缝（男）": "天衣无缝(男)",
		"天衣无缝（女）": "天衣无缝(女)",
		"天衣无缝(男)": "天衣无缝(男)",
		"雷霆战甲(女)": "雷霆战甲(女)",
	}
	for in, want := range cases {
		if got := normalizeMonItemName(in); got != want {
			t.Errorf("normalizeMonItemName(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestLoadValidItemNames 验证过滤集合包含物品表物品名和金币。
func TestLoadValidItemNames(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "items"), 0755); err != nil {
		t.Fatal(err)
	}
	content := `// comment
{"items":[{"idx":1,"name":"独孤九剑"},{"idx":2,"name":"祝福油"}]}
`
	if err := os.WriteFile(filepath.Join(dir, "items", "std_items.jsonc"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	valid, err := loadValidItemNames(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"金币", "独孤九剑", "祝福油"} {
		if !valid[name] {
			t.Errorf("valid 缺少 %q", name)
		}
	}
	if valid["不存在"] {
		t.Error("valid 不应包含不存在物品")
	}
}
