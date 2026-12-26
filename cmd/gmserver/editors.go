// 本文件提供玩法倍率与怪物刷新配置的读取、保存和热重载通知（Gin 接口实现）。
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

	"github.com/gin-gonic/gin"
	"github.com/guozi9999/marfago/internal/gmconfig"
	"github.com/guozi9999/marfago/internal/log"
)

var spawnSaveMu sync.Mutex

func (s *app) handleGetGameplay(c *gin.Context) {
	rates, err := gmconfig.LoadGameplayRates(s.configDir)
	if err != nil {
		log.Logf(log.LevelError, "GMServer", "读取玩法配置失败：%v", err)
		c.String(http.StatusInternalServerError, "无法读取玩法配置")
		return
	}
	c.JSON(http.StatusOK, rates)
}

func (s *app) handleGameplayDefaults(c *gin.Context) {
	c.JSON(http.StatusOK, gmconfig.DefaultGameplayRates())
}

func (s *app) handleSaveGameplay(c *gin.Context) {
	contentType, _, _ := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if contentType != "application/json" {
		c.String(http.StatusUnsupportedMediaType, "保存请求必须使用 JSON")
		return
	}
	var rates gmconfig.GameplayRates
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&rates); err != nil || decoder.Decode(new(any)) != io.EOF {
		c.String(http.StatusBadRequest, "玩法配置格式错误")
		return
	}
	if err := rates.Validate(); err != nil {
		c.String(http.StatusBadRequest, "%s", err.Error())
		return
	}
	data, _ := json.MarshalIndent(rates, "", "  ")
	path := filepath.Join(s.configDir, gmconfig.GameplayRatesFile)
	if err := gmconfig.ReplaceFile(path, append(data, '\n')); err != nil {
		log.Logf(log.LevelError, "GMServer", "保存 %s 失败：%v", path, err)
		c.String(http.StatusInternalServerError, "配置未保存，请检查 GM 服务日志")
		return
	}
	if s.notifyReload("/api/reload/gameplay") {
		c.Header("X-Config-Applied", "true")
	}
	c.Status(http.StatusNoContent)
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

func (s *app) handleGetSpawns(c *gin.Context) {
	path := filepath.Join(s.configDir, gmconfig.SpawnFile)
	data, err := os.ReadFile(path)
	var table gmconfig.SpawnTable
	if err != nil || gmconfig.ParseJSONC(bytes.Clone(data), &table) != nil || table.Spawns == nil {
		c.String(http.StatusInternalServerError, "无法读取刷新配置")
		return
	}
	rates, err := gmconfig.LoadGameplayRates(s.configDir)
	if err != nil {
		c.String(http.StatusInternalServerError, "无法读取玩法倍率配置")
		return
	}
	c.JSON(http.StatusOK, struct {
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

func (s *app) handleSaveSpawns(c *gin.Context) {
	contentType, _, _ := mime.ParseMediaType(c.GetHeader("Content-Type"))
	if contentType != "application/json" {
		c.String(http.StatusUnsupportedMediaType, "保存请求必须使用 JSON")
		return
	}
	var request struct {
		Version string               `json:"version"`
		Edits   []gmconfig.SpawnEdit `json:"edits"`
		Adds    []gmconfig.Spawn     `json:"adds"`
		Deletes []int                `json:"deletes"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&request); err != nil || decoder.Decode(new(any)) != io.EOF ||
		(len(request.Edits) == 0 && len(request.Adds) == 0 && len(request.Deletes) == 0) {
		c.String(http.StatusBadRequest, "保存请求格式错误")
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
		c.String(http.StatusInternalServerError, "无法读取刷新配置")
		return
	}
	if request.Version != fmt.Sprintf("%x", sha256.Sum256(data)) {
		c.String(http.StatusConflict, "文件已被修改。请重新加载后再保存。")
		return
	}
	updated, err := gmconfig.ApplySpawnChanges(data, request.Edits, request.Adds, request.Deletes)
	if err != nil {
		c.String(http.StatusBadRequest, "%s", err.Error())
		return
	}
	var table gmconfig.SpawnTable
	if err := gmconfig.ParseJSONC(bytes.Clone(updated), &table); err != nil {
		c.String(http.StatusBadRequest, "刷新表格式无效，配置未保存")
		return
	}
	if err := gmconfig.ReplaceFile(path, updated); err != nil {
		log.Logf(log.LevelError, "GMServer", "保存 %s 失败：%v", path, err)
		c.String(http.StatusInternalServerError, "配置未保存，请检查 GM 服务日志")
		return
	}
	if s.notifyReload("/api/reload/spawns") {
		c.Header("X-Config-Applied", "true")
	}
	c.JSON(http.StatusOK, struct {
		Version string           `json:"version"`
		Spawns  []gmconfig.Spawn `json:"spawns"`
	}{fmt.Sprintf("%x", sha256.Sum256(updated)), table.Spawns})
}

func (s *app) handleReloadConfig(c *gin.Context) {
	target := strings.TrimSpace(c.Param("target"))
	switch target {
	case "all", "drops", "monsters", "items", "magics", "npcs", "maps", "server", "teleports", "scripts", "gameplay", "spawns":
	default:
		c.String(http.StatusBadRequest, "不支持的重载项")
		return
	}
	resp, err := s.controlRequest(http.MethodPost, "/api/reload/"+target, nil, "")
	if err != nil {
		c.String(http.StatusBadGateway, "无法连接游戏服务端，请先启动游戏服务端")
		return
	}
	defer resp.Body.Close()
	copyControlResponse(c.Writer, resp)
}
