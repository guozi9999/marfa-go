package gmconfig

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const (
	// AdminTokenHeader 是 GM 服务调用游戏服控制接口时携带的令牌请求头。
	AdminTokenHeader = "X-Admin-Token"
	// AdminTokenFile 是保存本机控制令牌的相对路径。
	AdminTokenFile = "guards/admin_control.jsonc"
)

type tokenDocument struct {
	Token string `json:"token"`
}

// LoadOrCreateAdminToken 读取共用的本机控制令牌，文件缺失时生成并写入。
func LoadOrCreateAdminToken(configDir string) (string, error) {
	path := filepath.Join(configDir, AdminTokenFile)
	if token, err := readAdminToken(path); err == nil && token != "" {
		return token, nil
	} else if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return "", err
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := hex.EncodeToString(raw)
	data, err := json.MarshalIndent(tokenDocument{Token: token}, "", "  ")
	if err != nil {
		return "", err
	}
	data = append(data, '\n')
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		if os.IsExist(err) {
			if existing, readErr := readAdminToken(path); readErr == nil && existing != "" {
				return existing, nil
			}
		}
		return "", err
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		os.Remove(path)
		return "", err
	}
	if err := file.Close(); err != nil {
		os.Remove(path)
		return "", err
	}
	return token, nil
}

func readAdminToken(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var doc tokenDocument
	if err := ParseJSONC(data, &doc); err != nil {
		return "", fmt.Errorf("parse %s: %w", path, err)
	}
	if doc.Token == "" {
		return "", fmt.Errorf("%s 缺少 token", path)
	}
	return doc.Token, nil
}
