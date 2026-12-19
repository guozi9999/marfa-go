package main

import "github.com/guozi9999/marfago/internal/gmconfig"

// parseJSONC 解析 JSONC 数据（允许 // 与 /* */ 注释、尾逗号）到 v。
func parseJSONC(data []byte, v any) error {
	return gmconfig.ParseJSONC(data, v)
}
