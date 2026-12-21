package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// item_name_restore.json 记录整合包中被改名的装备 → 官服名称，转换完成后统一替换。
//
//go:embed item_name_restore.json
var itemNameRestoreJSON []byte

// applyItemNameRestore 将转换产物中的旧装备名统一替换为官服名称，返回修改的文件数。
func applyItemNameRestore(outputDir string) (int, error) {
	var rename map[string]string
	if err := json.Unmarshal(itemNameRestoreJSON, &rename); err != nil {
		return 0, fmt.Errorf("解析装备名称恢复表失败: %w", err)
	}
	if len(rename) == 0 {
		return 0, nil
	}
	pairs := make([]string, 0, len(rename)*2)
	for oldName, newName := range rename {
		pairs = append(pairs, oldName, newName)
	}
	replacer := strings.NewReplacer(pairs...)

	changed := 0
	err := filepath.WalkDir(outputDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		switch strings.ToLower(filepath.Ext(path)) {
		case ".jsonc", ".txt":
		default:
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		text := string(data)
		replaced := replacer.Replace(text)
		if replaced == text {
			return nil
		}
		if err := os.WriteFile(path, []byte(replaced), 0644); err != nil {
			return err
		}
		changed++
		return nil
	})
	if err != nil {
		return changed, err
	}
	return changed, nil
}
