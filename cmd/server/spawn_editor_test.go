// 本文件验证刷怪配置接口保存、校验与旧配置兼容。
package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSpawnEditorSave 验证批量保存保留注释，并拒绝无效请求与过期页面。
func TestSpawnEditorSave(t *testing.T) {
	configDir := t.TempDir()
	dir := filepath.Join(configDir, "monsters")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "mon_gen.jsonc")
	original := []byte(`{
  // 刷新点
  "spawns": [
    {"mapName":"0","name":"鸡","x":3,"y":4,"count":2,"range":5,"interval":10}, // 比奇
    {"mapName":"3","name":"羊","x":5,"y":6,"count":4,"range":8},
  ],
}`)
	if err := os.WriteFile(path, original, 0644); err != nil {
		t.Fatal(err)
	}
	handler := newSpawnEditor(configDir, 10, nil)
	request := func(method, endpoint, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "http://"+spawnEditorAddr+endpoint, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	version := fmt.Sprintf("%x", sha256.Sum256(original))
	rec := request(http.MethodGet, "/api/spawns", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), version) {
		t.Fatalf("读取配置失败，返回 %d %s", rec.Code, rec.Body.String())
	}
	bad := fmt.Sprintf(`{"version":%q,"edits":[{"row":0,"count":7},{"row":1,"interval":0}]}`, version)
	rec = request(http.MethodPost, "/api/spawns", bad)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("无效间隔返回 %d", rec.Code)
	}
	unchanged, err := os.ReadFile(path)
	if err != nil || string(unchanged) != string(original) {
		t.Fatalf("无效批次改写了刷新表，读取错误 %v", err)
	}
	good := fmt.Sprintf(`{"version":%q,"edits":[{"row":0,"count":7,"interval":3},{"row":1,"interval":12}]}`, version)
	rec = request(http.MethodPost, "/api/spawns", good)
	if rec.Code != http.StatusOK {
		t.Fatalf("保存失败，返回 %d %s", rec.Code, rec.Body.String())
	}
	updated, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var table spawnTable
	if err := parseJSONC(bytes.Clone(updated), &table); err != nil {
		t.Fatal(err)
	}
	if len(table.Spawns) != 2 || table.Spawns[0].Count != 7 || table.Spawns[0].Interval != 3 ||
		table.Spawns[1].Count != 4 || table.Spawns[1].Interval != 12 ||
		!strings.Contains(string(updated), "// 刷新点") || !strings.Contains(string(updated), "// 比奇") {
		t.Fatalf("保存结果错误\n%s", updated)
	}
	rec = request(http.MethodPost, "/api/spawns", good)
	if rec.Code != http.StatusConflict {
		t.Fatalf("过期配置返回 %d", rec.Code)
	}
}
