// 本文件提供物品数据库（std_items.jsonc）与技能数据库（magic_db.jsonc）的网页读写和热重载接口。
package main

import (
	"bytes"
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
	itemsSaveMu  sync.Mutex
	magicsSaveMu sync.Mutex
)

type gmItemDef struct {
	Idx       int    `json:"idx"`
	Name      string `json:"name"`
	StdMode   byte   `json:"stdMode"`
	Shape     byte   `json:"shape"`
	Weight    byte   `json:"weight"`
	Looks     uint16 `json:"looks"`
	DuraMax   uint32 `json:"duraMax"`
	AC        uint32 `json:"ac"`
	ACMax     uint32 `json:"acMax"`
	MAC       uint32 `json:"mac"`
	MACMax    uint32 `json:"macMax"`
	DC        uint32 `json:"dc"`
	DCMax     uint32 `json:"dcMax"`
	MC        uint32 `json:"mc"`
	MCMax     uint32 `json:"mcMax"`
	SC        uint32 `json:"sc"`
	SCMax     uint32 `json:"scMax"`
	Need      byte   `json:"need"`
	NeedLevel uint32 `json:"needLevel"`
	Price     uint32 `json:"price"`
	Source    int16  `json:"source"`
	AniCount  byte   `json:"aniCount"`
	Reserved  int    `json:"reserved"`
	OverLap   int    `json:"overLap"`
	HP        int    `json:"hp"`
	MP        int    `json:"mp"`
	Light     int    `json:"light"`
}

type gmMagicDef struct {
	MagID       int    `json:"magId"`
	MagName     string `json:"magName"`
	EffectType  int    `json:"effectType"`
	Effect      int    `json:"effect"`
	Spell       int    `json:"spell"`
	DefSpell    int    `json:"defSpell"`
	Power       int    `json:"power"`
	MaxPower    int    `json:"maxPower"`
	Job         int    `json:"job"`
	NeedL1      int    `json:"needL1"`
	Delay       int    `json:"delay"`
	DefPower    int    `json:"defPower"`
	DefMaxPower int    `json:"defMaxPower"`
	MaxTrainLv  int    `json:"maxTrainLv"`
}

func (s *app) handleGetItems(w http.ResponseWriter, r *http.Request) {
	path := filepath.Join(s.configDir, "items", "std_items.jsonc")
	data, err := os.ReadFile(path)
	// ParseJSONC 会原地改写传入的 JSONC 字节（去注释/尾逗号），
	// 必须克隆后再解析，否则版本哈希与保存时对原始文件算出的哈希不一致。
	var raw struct {
		Items []gmItemDef `json:"items"`
	}
	if err == nil {
		if err := gmconfig.ParseJSONC(bytes.Clone(data), &raw); err != nil {
			http.Error(w, "解析 std_items.jsonc 失败："+err.Error(), http.StatusInternalServerError)
			return
		}
	}
	if raw.Items == nil {
		raw.Items = []gmItemDef{}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{
		"version": fmt.Sprintf("%x", sha256.Sum256(data)),
		"items":   raw.Items,
	})
}

func (s *app) handleSaveItems(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version string      `json:"version"`
		Items   []gmItemDef `json:"items"`
	}
	if !decodeStrictJSON(w, r, 16<<20, &req) {
		return
	}
	seenIdx := make(map[int]bool, len(req.Items))
	maxIdx := 0
	for _, it := range req.Items {
		if it.Idx > maxIdx {
			maxIdx = it.Idx
		}
	}
	for i := range req.Items {
		req.Items[i].Name = strings.TrimSpace(req.Items[i].Name)
		if req.Items[i].Name == "" {
			http.Error(w, fmt.Sprintf("第 %d 条物品名称不能为空", i+1), http.StatusBadRequest)
			return
		}
		if req.Items[i].Idx <= 0 || seenIdx[req.Items[i].Idx] {
			maxIdx++
			req.Items[i].Idx = maxIdx
		}
		seenIdx[req.Items[i].Idx] = true
	}

	itemsSaveMu.Lock()
	defer itemsSaveMu.Unlock()
	path := filepath.Join(s.configDir, "items", "std_items.jsonc")
	oldData, _ := os.ReadFile(path)
	if req.Version != "" && req.Version != fmt.Sprintf("%x", sha256.Sum256(oldData)) {
		http.Error(w, "物品表已被其他窗口修改，请重新加载后再保存", http.StatusConflict)
		return
	}
	if req.Items == nil {
		req.Items = []gmItemDef{}
	}
	if err := writeAtomicJSON(path, map[string]any{"items": req.Items}); err != nil {
		http.Error(w, "保存 std_items.jsonc 失败："+err.Error(), http.StatusInternalServerError)
		return
	}
	newData, _ := os.ReadFile(path)
	applied, errMsg := s.notifyReloadDetailed("/api/reload/items")
	if applied {
		w.Header().Set("X-Config-Applied", "true")
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{
		"version":     fmt.Sprintf("%x", sha256.Sum256(newData)),
		"items":       req.Items,
		"applied":     applied,
		"reloadError": errMsg,
	})
}

func (s *app) handleGetMagics(w http.ResponseWriter, r *http.Request) {
	path := filepath.Join(s.configDir, "magic", "magic_db.jsonc")
	data, err := os.ReadFile(path)
	var raw struct {
		Magics []gmMagicDef `json:"magic"`
	}
	if err == nil {
		if err := gmconfig.ParseJSONC(bytes.Clone(data), &raw); err != nil {
			http.Error(w, "解析 magic_db.jsonc 失败："+err.Error(), http.StatusInternalServerError)
			return
		}
	}
	if raw.Magics == nil {
		raw.Magics = []gmMagicDef{}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{
		"version": fmt.Sprintf("%x", sha256.Sum256(data)),
		"magic":   raw.Magics,
	})
}

func (s *app) handleSaveMagics(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version string       `json:"version"`
		Magics  []gmMagicDef `json:"magic"`
	}
	if !decodeStrictJSON(w, r, 8<<20, &req) {
		return
	}
	for i := range req.Magics {
		req.Magics[i].MagName = strings.TrimSpace(req.Magics[i].MagName)
		if req.Magics[i].MagName == "" || req.Magics[i].MagID <= 0 {
			http.Error(w, fmt.Sprintf("第 %d 条技能缺少有效编号或名称", i+1), http.StatusBadRequest)
			return
		}
		if req.Magics[i].Job < 0 || req.Magics[i].Job > 3 {
			http.Error(w, fmt.Sprintf("技能「%s」职业编号无效（应为 0–3）", req.Magics[i].MagName), http.StatusBadRequest)
			return
		}
	}

	magicsSaveMu.Lock()
	defer magicsSaveMu.Unlock()
	path := filepath.Join(s.configDir, "magic", "magic_db.jsonc")
	oldData, _ := os.ReadFile(path)
	if req.Version != "" && req.Version != fmt.Sprintf("%x", sha256.Sum256(oldData)) {
		http.Error(w, "技能表已被其他窗口修改，请重新加载后再保存", http.StatusConflict)
		return
	}
	if req.Magics == nil {
		req.Magics = []gmMagicDef{}
	}
	if err := writeAtomicJSON(path, map[string]any{"magic": req.Magics}); err != nil {
		http.Error(w, "保存 magic_db.jsonc 失败："+err.Error(), http.StatusInternalServerError)
		return
	}
	newData, _ := os.ReadFile(path)
	applied, errMsg := s.notifyReloadDetailed("/api/reload/magics")
	if applied {
		w.Header().Set("X-Config-Applied", "true")
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{
		"version":     fmt.Sprintf("%x", sha256.Sum256(newData)),
		"magic":       req.Magics,
		"applied":     applied,
		"reloadError": errMsg,
	})
}
