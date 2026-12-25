// 本文件提供核心玩法参数/经验表/公告/屏蔽词/GM权限、地图与传送门/安全区、以及运营状态查询的网页接口。
package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/guozi9999/marfago/internal/gmconfig"
)

var (
	serverCfgSaveMu sync.Mutex
	mapsSaveMu      sync.Mutex
)

type gmExpTable struct {
	HighLevel          int              `json:"highLevel"`
	KillMonExpMultiple int              `json:"killMonExpMultiple"`
	BaseExp            int64            `json:"baseExp"`
	Levels             map[string]int64 `json:"levels"`
}

type gmAdminEntry struct {
	Name  string `json:"name"`
	Level int    `json:"level"`
	IP    string `json:"ip"`
}

type gmMapInfoEntry struct {
	Index  string   `json:"index"`
	Name   string   `json:"name"`
	Props  []string `json:"props,omitempty"`
	Source string   `json:"source,omitempty"`
	Entry  *[2]int  `json:"entry,omitempty"`
}

type gmMapRouteEntry struct {
	SrcMap string `json:"srcMap"`
	SrcX   int    `json:"srcX"`
	SrcY   int    `json:"srcY"`
	DstMap string `json:"dstMap"`
	DstX   int    `json:"dstX"`
	DstY   int    `json:"dstY"`
}

type gmStartPointEntry struct {
	MapName string `json:"mapName"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
	Range   int    `json:"range"`
}

func (s *app) handleGetServerConfig(w http.ResponseWriter, r *http.Request) {
	srvPath := filepath.Join(s.configDir, "server.jsonc")
	srvData, _ := os.ReadFile(srvPath)
	srvObj := map[string]any{}
	if len(srvData) > 0 {
		_ = gmconfig.ParseJSONC(srvData, &srvObj)
	}
	// 避免暴露底层数据库路径与监听地址给前端编辑（后端保存时会保留原值）
	safeServer := map[string]any{}
	for _, section := range []string{"game", "login", "player", "combat", "pk", "monster", "monsterAI", "magic", "economy", "drop"} {
		if v, ok := srvObj[section]; ok {
			safeServer[section] = v
		} else {
			safeServer[section] = map[string]any{}
		}
	}

	expPath := filepath.Join(s.configDir, "exp_table.jsonc")
	expData, _ := os.ReadFile(expPath)
	expTable := gmExpTable{HighLevel: 1000, KillMonExpMultiple: 1, Levels: map[string]int64{}}
	if len(expData) > 0 {
		_ = gmconfig.ParseJSONC(expData, &expTable)
		if expTable.Levels == nil {
			expTable.Levels = map[string]int64{}
		}
	}

	noticePath := filepath.Join(s.configDir, "notice", "notice.jsonc")
	noticeData, _ := os.ReadFile(noticePath)
	var noticeRaw struct {
		Content string `json:"content"`
	}
	if len(noticeData) > 0 {
		_ = gmconfig.ParseJSONC(noticeData, &noticeRaw)
	}

	wordFilterData, _ := os.ReadFile(filepath.Join(s.configDir, "WordFilter.txt"))

	adminPath := filepath.Join(s.configDir, "guards", "admin_list.jsonc")
	adminData, _ := os.ReadFile(adminPath)
	var adminRaw struct {
		Admins []gmAdminEntry `json:"admins"`
	}
	if len(adminData) > 0 {
		_ = gmconfig.ParseJSONC(adminData, &adminRaw)
	}
	if adminRaw.Admins == nil {
		adminRaw.Admins = []gmAdminEntry{}
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{
		"server":     safeServer,
		"expTable":   expTable,
		"notice":     noticeRaw.Content,
		"wordFilter": string(wordFilterData),
		"admins":     adminRaw.Admins,
		"mapNames":   s.loadMapNames(),
		"items":      s.loadKnownItemNames(),
	})
}

func (s *app) handleSaveServerConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Server     map[string]map[string]any `json:"server,omitempty"`
		ExpTable   *gmExpTable               `json:"expTable,omitempty"`
		Notice     *string                   `json:"notice,omitempty"`
		WordFilter *string                   `json:"wordFilter,omitempty"`
		Admins     *[]gmAdminEntry           `json:"admins,omitempty"`
	}
	if !decodeStrictJSON(w, r, 4<<20, &req) {
		return
	}

	serverCfgSaveMu.Lock()
	defer serverCfgSaveMu.Unlock()

	if len(req.Server) > 0 {
		srvPath := filepath.Join(s.configDir, "server.jsonc")
		existing := map[string]any{}
		if data, err := os.ReadFile(srvPath); err == nil {
			_ = gmconfig.ParseJSONC(data, &existing)
		}
		allowedSections := map[string]bool{
			"game": true, "login": true, "player": true, "combat": true,
			"pk": true, "monster": true, "monsterAI": true, "magic": true,
			"economy": true, "drop": true,
		}
		for section, fields := range req.Server {
			if !allowedSections[section] {
				continue
			}
			cur, ok := existing[section].(map[string]any)
			if !ok || cur == nil {
				cur = map[string]any{}
			}
			for k, v := range fields {
				if v == nil {
					delete(cur, k)
				} else {
					cur[k] = v
				}
			}
			existing[section] = cur
		}
		if err := writeAtomicJSON(srvPath, existing); err != nil {
			http.Error(w, "保存 server.jsonc 失败："+err.Error(), http.StatusInternalServerError)
			return
		}
	}

	if req.ExpTable != nil {
		if req.ExpTable.Levels == nil {
			req.ExpTable.Levels = map[string]int64{}
		}
		if err := writeAtomicJSON(filepath.Join(s.configDir, "exp_table.jsonc"), req.ExpTable); err != nil {
			http.Error(w, "保存 exp_table.jsonc 失败："+err.Error(), http.StatusInternalServerError)
			return
		}
	}

	if req.Notice != nil {
		if err := writeAtomicJSON(filepath.Join(s.configDir, "notice", "notice.jsonc"), map[string]string{"content": *req.Notice}); err != nil {
			http.Error(w, "保存 notice.jsonc 失败："+err.Error(), http.StatusInternalServerError)
			return
		}
	}

	if req.WordFilter != nil {
		wfPath := filepath.Join(s.configDir, "WordFilter.txt")
		if err := os.MkdirAll(filepath.Dir(wfPath), 0755); err != nil {
			http.Error(w, "保存 WordFilter.txt 失败："+err.Error(), http.StatusInternalServerError)
			return
		}
		if err := gmconfig.ReplaceFile(wfPath, []byte(*req.WordFilter)); err != nil {
			http.Error(w, "保存 WordFilter.txt 失败："+err.Error(), http.StatusInternalServerError)
			return
		}
	}

	if req.Admins != nil {
		cleaned := make([]gmAdminEntry, 0, len(*req.Admins))
		for _, a := range *req.Admins {
			a.Name = strings.TrimSpace(a.Name)
			a.IP = strings.TrimSpace(a.IP)
			if a.Name == "" {
				continue
			}
			if a.IP == "" {
				a.IP = "*"
			}
			if a.Level < 1 || a.Level > 10 {
				a.Level = 10
			}
			cleaned = append(cleaned, a)
		}
		if err := writeAtomicJSON(filepath.Join(s.configDir, "guards", "admin_list.jsonc"), map[string]any{"admins": cleaned}); err != nil {
			http.Error(w, "保存 admin_list.jsonc 失败："+err.Error(), http.StatusInternalServerError)
			return
		}
	}

	applied, errMsg := s.notifyReloadDetailed("/api/reload/server")
	if applied {
		w.Header().Set("X-Config-Applied", "true")
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{
		"ok":          true,
		"applied":     applied,
		"reloadError": errMsg,
	})
}

func (s *app) readMapsState() ([]gmMapInfoEntry, []gmMapRouteEntry, []gmStartPointEntry, string) {
	infoData, _ := os.ReadFile(filepath.Join(s.configDir, "maps", "map_info.jsonc"))
	routeData, _ := os.ReadFile(filepath.Join(s.configDir, "maps", "map_routes.jsonc"))
	spData, _ := os.ReadFile(filepath.Join(s.configDir, "maps", "start_points.jsonc"))

	var infoRaw struct {
		Maps []gmMapInfoEntry `json:"maps"`
	}
	var routeRaw struct {
		Routes []gmMapRouteEntry `json:"routes"`
	}
	var spRaw struct {
		StartPoints []gmStartPointEntry `json:"startPoints"`
	}
	_ = gmconfig.ParseJSONC(infoData, &infoRaw)
	_ = gmconfig.ParseJSONC(routeData, &routeRaw)
	_ = gmconfig.ParseJSONC(spData, &spRaw)
	if infoRaw.Maps == nil {
		infoRaw.Maps = []gmMapInfoEntry{}
	}
	if routeRaw.Routes == nil {
		routeRaw.Routes = []gmMapRouteEntry{}
	}
	if spRaw.StartPoints == nil {
		spRaw.StartPoints = []gmStartPointEntry{}
	}
	h := sha256.New()
	h.Write(infoData)
	h.Write([]byte{0})
	h.Write(routeData)
	h.Write([]byte{0})
	h.Write(spData)
	return infoRaw.Maps, routeRaw.Routes, spRaw.StartPoints, fmt.Sprintf("%x", h.Sum(nil))
}

func (s *app) handleGetMaps(w http.ResponseWriter, r *http.Request) {
	maps, routes, startPoints, version := s.readMapsState()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{
		"version":     version,
		"maps":        maps,
		"routes":      routes,
		"startPoints": startPoints,
	})
}

func (s *app) handleSaveMaps(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version     string              `json:"version"`
		Maps        []gmMapInfoEntry    `json:"maps"`
		Routes      []gmMapRouteEntry   `json:"routes"`
		StartPoints []gmStartPointEntry `json:"startPoints"`
	}
	if !decodeStrictJSON(w, r, 8<<20, &req) {
		return
	}
	for i := range req.Maps {
		req.Maps[i].Index = strings.TrimSpace(req.Maps[i].Index)
		req.Maps[i].Name = strings.TrimSpace(req.Maps[i].Name)
		if req.Maps[i].Index == "" {
			http.Error(w, fmt.Sprintf("第 %d 条地图缺少地图编号", i+1), http.StatusBadRequest)
			return
		}
	}
	for i := range req.Routes {
		req.Routes[i].SrcMap = strings.TrimSpace(req.Routes[i].SrcMap)
		req.Routes[i].DstMap = strings.TrimSpace(req.Routes[i].DstMap)
		if req.Routes[i].SrcMap == "" || req.Routes[i].DstMap == "" {
			http.Error(w, fmt.Sprintf("第 %d 条传送门缺少源或目标地图", i+1), http.StatusBadRequest)
			return
		}
		if req.Routes[i].SrcX < 0 || req.Routes[i].SrcY < 0 || req.Routes[i].DstX < 0 || req.Routes[i].DstY < 0 {
			http.Error(w, fmt.Sprintf("第 %d 条传送门坐标不能为负数", i+1), http.StatusBadRequest)
			return
		}
	}
	for i := range req.StartPoints {
		req.StartPoints[i].MapName = strings.TrimSpace(req.StartPoints[i].MapName)
		if req.StartPoints[i].MapName == "" || req.StartPoints[i].X < 0 || req.StartPoints[i].Y < 0 {
			http.Error(w, fmt.Sprintf("第 %d 条安全区配置无效", i+1), http.StatusBadRequest)
			return
		}
		if req.StartPoints[i].Range <= 0 {
			req.StartPoints[i].Range = 5
		}
	}

	mapsSaveMu.Lock()
	defer mapsSaveMu.Unlock()
	_, _, _, curVersion := s.readMapsState()
	if req.Version != "" && req.Version != curVersion {
		http.Error(w, "地图配置已被其他窗口修改，请重新加载后再保存", http.StatusConflict)
		return
	}
	if req.Maps == nil {
		req.Maps = []gmMapInfoEntry{}
	}
	if req.Routes == nil {
		req.Routes = []gmMapRouteEntry{}
	}
	if req.StartPoints == nil {
		req.StartPoints = []gmStartPointEntry{}
	}
	if err := writeAtomicJSON(filepath.Join(s.configDir, "maps", "map_info.jsonc"), map[string]any{"maps": req.Maps}); err != nil {
		http.Error(w, "保存 map_info.jsonc 失败："+err.Error(), http.StatusInternalServerError)
		return
	}
	if err := writeAtomicJSON(filepath.Join(s.configDir, "maps", "map_routes.jsonc"), map[string]any{"routes": req.Routes}); err != nil {
		http.Error(w, "保存 map_routes.jsonc 失败："+err.Error(), http.StatusInternalServerError)
		return
	}
	if err := writeAtomicJSON(filepath.Join(s.configDir, "maps", "start_points.jsonc"), map[string]any{"startPoints": req.StartPoints}); err != nil {
		http.Error(w, "保存 start_points.jsonc 失败："+err.Error(), http.StatusInternalServerError)
		return
	}
	_, _, _, newVersion := s.readMapsState()
	applied, errMsg := s.notifyReloadDetailed("/api/reload/maps")
	if applied {
		w.Header().Set("X-Config-Applied", "true")
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{
		"version":     newVersion,
		"applied":     applied,
		"reloadError": errMsg,
	})
}

func (s *app) loadKnownMagicNames() []string {
	var raw struct {
		Magics []struct {
			MagName string `json:"magName"`
		} `json:"magic"`
	}
	data, err := os.ReadFile(filepath.Join(s.configDir, "magic", "magic_db.jsonc"))
	if err != nil || gmconfig.ParseJSONC(data, &raw) != nil {
		return nil
	}
	seen := make(map[string]bool, len(raw.Magics))
	names := make([]string, 0, len(raw.Magics))
	for _, m := range raw.Magics {
		if m.MagName != "" && !seen[m.MagName] {
			seen[m.MagName] = true
			names = append(names, m.MagName)
		}
	}
	return names
}

func (s *app) handleGMOps(w http.ResponseWriter, r *http.Request) {
	resp, err := s.controlRequest(http.MethodGet, "/api/gm/ops", nil, "")
	if err != nil {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(map[string]any{
			"connected": false,
			"items":     s.loadKnownItemNames(),
			"magics":    s.loadKnownMagicNames(),
			"mapNames":  s.loadMapNames(),
		})
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		copyControlResponse(w, resp)
		return
	}
	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		http.Error(w, "解析运营状态失败", http.StatusBadGateway)
		return
	}
	payload["items"] = s.loadKnownItemNames()
	payload["magics"] = s.loadKnownMagicNames()
	payload["mapNames"] = s.loadMapNames()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(payload)
}
