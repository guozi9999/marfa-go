// 本文件提供玩法倍率与怪物刷新配置的读取、保存和热重载通知。
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/guozi9999/marfago/internal/gmconfig"
	"github.com/guozi9999/marfago/internal/log"
)

var spawnSaveMu sync.Mutex

func (s *app) handleGetGameplay(w http.ResponseWriter, r *http.Request) {
	rates, err := gmconfig.LoadGameplayRates(s.configDir)
	if err != nil {
		log.Logf(log.LevelError, "GMServer", "读取玩法配置失败：%v", err)
		http.Error(w, "无法读取玩法配置", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(rates)
}

func (s *app) handleGameplayDefaults(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(gmconfig.DefaultGameplayRates())
}

func (s *app) handleSaveGameplay(w http.ResponseWriter, r *http.Request) {
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if contentType != "application/json" {
		http.Error(w, "保存请求必须使用 JSON", http.StatusUnsupportedMediaType)
		return
	}
	var rates gmconfig.GameplayRates
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&rates); err != nil || decoder.Decode(new(any)) != io.EOF {
		http.Error(w, "玩法配置格式错误", http.StatusBadRequest)
		return
	}
	if err := rates.Validate(); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	data, _ := json.MarshalIndent(rates, "", "  ")
	path := filepath.Join(s.configDir, gmconfig.GameplayRatesFile)
	if err := gmconfig.ReplaceFile(path, append(data, '\n')); err != nil {
		log.Logf(log.LevelError, "GMServer", "保存 %s 失败：%v", path, err)
		http.Error(w, "配置未保存，请检查 GM 服务日志", http.StatusInternalServerError)
		return
	}
	if s.notifyReload("/api/reload/gameplay") {
		w.Header().Set("X-Config-Applied", "true")
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *app) loadMapNames() map[string]string {
	mapNames := make(map[string]string)
	var mapInfo struct {
		Maps []struct{ Index, Name string } `json:"maps"`
	}
	data, err := os.ReadFile(filepath.Join(s.configDir, "maps", "map_info.jsonc"))
	if err == nil && gmconfig.ParseJSONC(data, &mapInfo) == nil {
		for _, entry := range mapInfo.Maps {
			mapNames[strings.ToLower(entry.Index)] = entry.Name
		}
	}
	return mapNames
}

func (s *app) handleGetSpawns(w http.ResponseWriter, r *http.Request) {
	path := filepath.Join(s.configDir, gmconfig.SpawnFile)
	data, err := os.ReadFile(path)
	var table gmconfig.SpawnTable
	if err != nil || gmconfig.ParseJSONC(bytes.Clone(data), &table) != nil || table.Spawns == nil {
		http.Error(w, "无法读取刷新配置", http.StatusInternalServerError)
		return
	}
	rates, err := gmconfig.LoadGameplayRates(s.configDir)
	if err != nil {
		http.Error(w, "无法读取玩法倍率配置", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(struct {
		gmconfig.SpawnTable
		Version        string            `json:"version"`
		MapNames       map[string]string `json:"mapNames"`
		Monsters       []string          `json:"monsters"`
		Rate           int               `json:"rate"`
		Multiplier     int               `json:"multiplier"`
		DefaultMinutes int               `json:"defaultMinutes"`
		MaxCount       int               `json:"maxCount"`
		MaxInterval    int64             `json:"maxInterval"`
	}{table, fmt.Sprintf("%x", sha256.Sum256(data)), s.loadMapNames(), s.loadKnownMonsterNames(), s.monGenRate, rates.SpawnMultiplier,
		gmconfig.DefaultSpawnMinutes, gmconfig.MaxSpawnCount, gmconfig.MaxSpawnMinutes})
}

func (s *app) handleSaveSpawns(w http.ResponseWriter, r *http.Request) {
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if contentType != "application/json" {
		http.Error(w, "保存请求必须使用 JSON", http.StatusUnsupportedMediaType)
		return
	}
	var request struct {
		Version string               `json:"version"`
		Edits   []gmconfig.SpawnEdit `json:"edits"`
		Adds    []gmconfig.Spawn     `json:"adds"`
		Deletes []int                `json:"deletes"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil || decoder.Decode(new(any)) != io.EOF ||
		(len(request.Edits) == 0 && len(request.Adds) == 0 && len(request.Deletes) == 0) {
		http.Error(w, "保存请求格式错误", http.StatusBadRequest)
		return
	}
	for i := range request.Adds {
		request.Adds[i].MapName = strings.TrimSpace(request.Adds[i].MapName)
		request.Adds[i].Name = strings.TrimSpace(request.Adds[i].Name)
	}
	for i := range request.Edits {
		if request.Edits[i].MapName != nil {
			v := strings.TrimSpace(*request.Edits[i].MapName)
			request.Edits[i].MapName = &v
		}
		if request.Edits[i].Name != nil {
			v := strings.TrimSpace(*request.Edits[i].Name)
			request.Edits[i].Name = &v
		}
	}
	spawnSaveMu.Lock()
	defer spawnSaveMu.Unlock()
	path := filepath.Join(s.configDir, gmconfig.SpawnFile)
	data, err := os.ReadFile(path)
	if err != nil {
		http.Error(w, "无法读取刷新配置", http.StatusInternalServerError)
		return
	}
	if request.Version != fmt.Sprintf("%x", sha256.Sum256(data)) {
		http.Error(w, "文件已被修改。请重新加载后再保存。", http.StatusConflict)
		return
	}
	updated, err := gmconfig.ApplySpawnChanges(data, request.Edits, request.Adds, request.Deletes)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var table gmconfig.SpawnTable
	if err := gmconfig.ParseJSONC(bytes.Clone(updated), &table); err != nil {
		http.Error(w, "刷新表格式无效，配置未保存", http.StatusBadRequest)
		return
	}
	if err := gmconfig.ReplaceFile(path, updated); err != nil {
		log.Logf(log.LevelError, "GMServer", "保存 %s 失败：%v", path, err)
		http.Error(w, "配置未保存，请检查 GM 服务日志", http.StatusInternalServerError)
		return
	}
	if s.notifyReload("/api/reload/spawns") {
		w.Header().Set("X-Config-Applied", "true")
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		Version string           `json:"version"`
		Spawns  []gmconfig.Spawn `json:"spawns"`
	}{fmt.Sprintf("%x", sha256.Sum256(updated)), table.Spawns})
}

func (s *app) handleReloadConfig(w http.ResponseWriter, r *http.Request) {
	target := strings.TrimSpace(r.PathValue("target"))
	switch target {
	case "all", "drops", "monsters", "items", "magics", "npcs", "maps", "server", "teleports", "scripts", "gameplay", "spawns":
	default:
		http.Error(w, "不支持的重载项", http.StatusBadRequest)
		return
	}
	resp, err := s.controlRequest(http.MethodPost, "/api/reload/"+target, nil, "")
	if err != nil {
		http.Error(w, "无法连接游戏服务端，请先启动游戏服务端", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	copyControlResponse(w, resp)
}
