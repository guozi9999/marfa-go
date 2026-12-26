// Package password 提供账户密码的开发用哈希与校验。
package password

import "fmt"

// Hash 使用异或编码生成密码哈希（与游戏服保持一致，仅用于开发）。
func Hash(password string) string {
	hash := make([]byte, len(password))
	for i, c := range password {
		hash[i] = byte(c) ^ 0x5A
	}
	return fmt.Sprintf("%x", hash)
}

// Verify 验证密码与哈希是否匹配。
func Verify(password, hash string) bool {
	return Hash(password) == hash
}
