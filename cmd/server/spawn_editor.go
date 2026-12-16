// 本文件提供仅本机可访问的刷怪配置页面，并保留原刷新表的 JSONC 注释。
package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pyq0109/mirgo/internal/log"
	"github.com/pyq0109/mirgo/internal/netserver"
	"github.com/tailscale/hujson"
)

//go:embed spawn_editor.html
var spawnEditorHTML []byte

const spawnEditorAddr = "127.0.0.1:7071"

const (
	maxSpawnCount   = math.MaxInt32 / (10 * maxSpawnMultiplier)
	maxSpawnMinutes = math.MaxInt64 / int64(time.Minute/time.Millisecond)
)

type spawnEdit struct {
	Row      int  `json:"row"`
	Count    *int `json:"count"`
	Interval *int `json:"interval"`
}

// serveSpawnEditor 启动独立的本机配置进程，无需连接游戏数据库。
func serveSpawnEditor(configDir string, rate int) error {
	path := filepath.Join(configDir, "monsters", "mon_gen.jsonc")
	if _, err := os.Stat(path); err != nil {
		return err
	}
	server := &http.Server{
		Addr: spawnEditorAddr, Handler: newAdminPanel(configDir, rate, nil),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Logf(log.LevelInfo, "SpawnEditor", "刷怪配置页面：http://%s", server.Addr)
	return server.ListenAndServe()
}

// newSpawnEditor 提供页面、当前配置和按行批量保存接口。
func newSpawnEditor(configDir string, rate int, jobs chan<- adminJob) http.Handler {
	path := filepath.Join(configDir, "monsters", "mon_gen.jsonc")
	mapNames := make(map[string]string)
	var mapInfo struct {
		Maps []struct{ Index, Name string } `json:"maps"`
	}
	if data, err := os.ReadFile(filepath.Join(configDir, "maps", "map_info.jsonc")); err == nil && parseJSONC(data, &mapInfo) == nil {
		for _, entry := range mapInfo.Maps {
			mapNames[strings.ToLower(entry.Index)] = entry.Name
		}
	}
	var saveMu sync.Mutex
	mux := http.NewServeMux()
	showSpawns := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(spawnEditorHTML)
	}
	mux.HandleFunc("GET /{$}", showSpawns)
	mux.HandleFunc("GET /spawns", showSpawns)
	mux.HandleFunc("GET /api/spawns", func(w http.ResponseWriter, r *http.Request) {
		data, err := os.ReadFile(path)
		var table spawnTable
		if err != nil || parseJSONC(bytes.Clone(data), &table) != nil || table.Spawns == nil {
			http.Error(w, "无法读取刷新配置", http.StatusInternalServerError)
			return
		}
		rates, err := loadGameplayRates(configDir)
		if err != nil {
			http.Error(w, "无法读取玩法倍率配置", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(struct {
			spawnTable
			Version        string            `json:"version"`
			MapNames       map[string]string `json:"mapNames"`
			Rate           int               `json:"rate"`
			Multiplier     int               `json:"multiplier"`
			DefaultMinutes int               `json:"defaultMinutes"`
			MaxCount       int               `json:"maxCount"`
			MaxInterval    int64             `json:"maxInterval"`
		}{table, fmt.Sprintf("%x", sha256.Sum256(data)), mapNames, rate, rates.SpawnMultiplier,
			defaultSpawnMinutes, maxSpawnCount, maxSpawnMinutes})
	})
	mux.HandleFunc("POST /api/spawns", func(w http.ResponseWriter, r *http.Request) {
		contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if contentType != "application/json" {
			http.Error(w, "保存请求必须使用 JSON", http.StatusUnsupportedMediaType)
			return
		}
		var request struct {
			Version string      `json:"version"`
			Edits   []spawnEdit `json:"edits"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&request); err != nil || decoder.Decode(new(any)) != io.EOF || len(request.Edits) == 0 {
			http.Error(w, "保存请求格式错误", http.StatusBadRequest)
			return
		}
		saveMu.Lock()
		defer saveMu.Unlock()
		data, err := os.ReadFile(path)
		if err != nil {
			http.Error(w, "无法读取刷新配置", http.StatusInternalServerError)
			return
		}
		if request.Version != fmt.Sprintf("%x", sha256.Sum256(data)) {
			http.Error(w, "文件已被修改。请重新加载后再保存。", http.StatusConflict)
			return
		}
		updated, err := editSpawnTable(data, request.Edits)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var table spawnTable
		if err := parseJSONC(bytes.Clone(updated), &table); err != nil {
			http.Error(w, "刷新表格式无效，配置未保存", http.StatusBadRequest)
			return
		}
		if !saveAdminConfig(w, r, jobs, path, updated, func(engine *UserEngine, _ *netserver.TCPServer) {
			engine.applySpawnTable(table)
		}) {
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"version": fmt.Sprintf("%x", sha256.Sum256(updated))})
	})
	return localAdminOnly(mux)
}

// localAdminOnly 仅允许从本机管理页面访问，拒绝跨站请求和非预期主机名。
func localAdminOnly(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if r.Host != spawnEditorAddr || (origin != "" && origin != "http://"+spawnEditorAddr) {
			http.Error(w, "请从本机配置页面访问", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		handler.ServeHTTP(w, r)
	})
}

// editSpawnTable 只替换指定刷新点的数量和分钟数，保留其他字段和注释。
func editSpawnTable(data []byte, edits []spawnEdit) ([]byte, error) {
	if len(data) > 0 && data[len(data)-1] != '\n' {
		data = append(append([]byte(nil), data...), '\n')
	}
	document, err := hujson.Parse(data)
	if err != nil {
		return nil, err
	}
	seen := make(map[int]bool, len(edits))
	for _, edit := range edits {
		if seen[edit.Row] || edit.Row < 0 || (edit.Count == nil && edit.Interval == nil) {
			return nil, fmt.Errorf("第 %d 条刷新记录无效或重复", edit.Row+1)
		}
		seen[edit.Row] = true
		row := document.Find("/spawns/" + strconv.Itoa(edit.Row))
		if row == nil {
			return nil, fmt.Errorf("第 %d 条刷新记录不存在", edit.Row+1)
		}
		if edit.Count != nil {
			field := row.Find("/count")
			if field == nil || *edit.Count < 1 || *edit.Count > maxSpawnCount {
				return nil, fmt.Errorf("第 %d 条刷新记录的数量无效", edit.Row+1)
			}
			field.Value = hujson.Int(int64(*edit.Count))
		}
		if edit.Interval != nil {
			object, ok := row.Value.(*hujson.Object)
			if !ok || *edit.Interval < 1 || int64(*edit.Interval) > maxSpawnMinutes {
				return nil, fmt.Errorf("第 %d 条刷新记录的间隔无效", edit.Row+1)
			}
			value := hujson.Int(int64(*edit.Interval))
			if field := row.Find("/interval"); field != nil {
				field.Value = value
			} else {
				object.Members = append(object.Members, hujson.ObjectMember{
					Name:  hujson.Value{BeforeExtra: []byte(" "), Value: hujson.String("interval")},
					Value: hujson.Value{BeforeExtra: []byte(" "), Value: value},
				})
			}
		}
	}
	return document.Pack(), nil
}

// replaceConfigFile 先写完整的临时文件，再替换配置文件。
func replaceConfigFile(path string, data []byte) error {
	info, err := os.Stat(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+"-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if info != nil {
		if err := tmp.Chmod(info.Mode().Perm()); err != nil {
			tmp.Close()
			return err
		}
	}
	_, writeErr := tmp.Write(data)
	closeErr := tmp.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}
