// 本文件提供 NPC / 商人列表增删改及商店商品与脚本的网页读写接口。
package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/guozi9999/marfago/internal/gmconfig"
)

var npcsSaveMu sync.Mutex

type gmNpcDef struct {
	Name    string `json:"name"`
	Race    int    `json:"race"`
	MapName string `json:"mapName"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
	Face    int    `json:"face"`
	Body    int    `json:"body"`
}

type gmMerchantDef struct {
	ID      string `json:"id"`
	MapName string `json:"mapName"`
	X       int    `json:"x"`
	Y       int    `json:"y"`
	Name    string `json:"name"`
	Face    int    `json:"face"`
	Body    int    `json:"body"`
	Castle  int    `json:"castle"`
}

type gmShopGood struct {
	ItemName   string `json:"itemName"`
	Count      int    `json:"count"`
	RefillTime int    `json:"refillTime"`
}

func (s *app) readNpcsState() ([]gmNpcDef, []gmMerchantDef, string) {
	npcPath := filepath.Join(s.configDir, "npcs", "npc_list.jsonc")
	merPath := filepath.Join(s.configDir, "npcs", "merchant_list.jsonc")
	npcData, _ := os.ReadFile(npcPath)
	merData, _ := os.ReadFile(merPath)

	var npcRaw struct {
		Npcs []gmNpcDef `json:"npcs"`
	}
	var merRaw struct {
		Merchants []gmMerchantDef `json:"merchants"`
	}
	_ = gmconfig.ParseJSONC(npcData, &npcRaw)
	_ = gmconfig.ParseJSONC(merData, &merRaw)
	if npcRaw.Npcs == nil {
		npcRaw.Npcs = []gmNpcDef{}
	}
	if merRaw.Merchants == nil {
		merRaw.Merchants = []gmMerchantDef{}
	}
	h := sha256.New()
	h.Write(npcData)
	h.Write([]byte{0})
	h.Write(merData)
	return npcRaw.Npcs, merRaw.Merchants, fmt.Sprintf("%x", h.Sum(nil))
}

func (s *app) handleGetNpcs(w http.ResponseWriter, r *http.Request) {
	npcs, merchants, version := s.readNpcsState()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{
		"version":   version,
		"npcs":      npcs,
		"merchants": merchants,
		"mapNames":  s.loadMapNames(),
		"items":     s.loadKnownItemNames(),
	})
}

func (s *app) handleSaveNpcs(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version   string          `json:"version"`
		Npcs      []gmNpcDef      `json:"npcs"`
		Merchants []gmMerchantDef `json:"merchants"`
	}
	if !decodeStrictJSON(w, r, 4<<20, &req) {
		return
	}
	for i := range req.Npcs {
		req.Npcs[i].Name = strings.TrimSpace(req.Npcs[i].Name)
		req.Npcs[i].MapName = strings.TrimSpace(req.Npcs[i].MapName)
		if req.Npcs[i].Name == "" || req.Npcs[i].MapName == "" {
			http.Error(w, fmt.Sprintf("第 %d 条普通 NPC 的名称和地图不能为空", i+1), http.StatusBadRequest)
			return
		}
		if req.Npcs[i].X < 0 || req.Npcs[i].Y < 0 {
			http.Error(w, fmt.Sprintf("普通 NPC「%s」坐标不能为负数", req.Npcs[i].Name), http.StatusBadRequest)
			return
		}
	}
	for i := range req.Merchants {
		req.Merchants[i].ID = strings.TrimSpace(req.Merchants[i].ID)
		req.Merchants[i].Name = strings.TrimSpace(req.Merchants[i].Name)
		req.Merchants[i].MapName = strings.TrimSpace(req.Merchants[i].MapName)
		if req.Merchants[i].ID == "" {
			req.Merchants[i].ID = req.Merchants[i].Name
		}
		if req.Merchants[i].Name == "" || req.Merchants[i].MapName == "" {
			http.Error(w, fmt.Sprintf("第 %d 条商人的名称和地图不能为空", i+1), http.StatusBadRequest)
			return
		}
		if req.Merchants[i].X < 0 || req.Merchants[i].Y < 0 {
			http.Error(w, fmt.Sprintf("商人「%s」坐标不能为负数", req.Merchants[i].Name), http.StatusBadRequest)
			return
		}
	}

	npcsSaveMu.Lock()
	defer npcsSaveMu.Unlock()
	_, _, curVersion := s.readNpcsState()
	if req.Version != "" && req.Version != curVersion {
		http.Error(w, "NPC 配置已被其他窗口修改，请重新加载后再保存", http.StatusConflict)
		return
	}
	npcPath := filepath.Join(s.configDir, "npcs", "npc_list.jsonc")
	merPath := filepath.Join(s.configDir, "npcs", "merchant_list.jsonc")
	if req.Npcs == nil {
		req.Npcs = []gmNpcDef{}
	}
	if req.Merchants == nil {
		req.Merchants = []gmMerchantDef{}
	}
	if err := writeAtomicJSON(npcPath, map[string]any{"npcs": req.Npcs}); err != nil {
		http.Error(w, "保存 npc_list.jsonc 失败："+err.Error(), http.StatusInternalServerError)
		return
	}
	if err := writeAtomicJSON(merPath, map[string]any{"merchants": req.Merchants}); err != nil {
		http.Error(w, "保存 merchant_list.jsonc 失败："+err.Error(), http.StatusInternalServerError)
		return
	}
	_, _, newVersion := s.readNpcsState()
	applied, errMsg := s.notifyReloadDetailed("/api/reload/npcs")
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

func (s *app) resolveNpcScriptPath(kind, key string) (string, error) {
	sub := "merchant_scripts"
	if kind == "npc" {
		sub = "npc_scripts"
	} else if kind != "merchant" {
		return "", fmt.Errorf("未知 NPC 类型")
	}
	key = strings.TrimSpace(key)
	if key == "" || strings.Contains(key, "..") || strings.ContainsAny(key, `\:*?"<>|`) {
		return "", fmt.Errorf("脚本标识无效")
	}
	if !strings.HasSuffix(strings.ToLower(key), ".txt") {
		key += ".txt"
	}
	baseDir := filepath.Join(s.configDir, "npcs", sub)
	full := filepath.Join(baseDir, filepath.FromSlash(key))
	rel, err := filepath.Rel(baseDir, full)
	if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return "", fmt.Errorf("脚本路径越界")
	}
	return full, nil
}

type parsedNpcScript struct {
	PriceRate    int          `json:"priceRate"`
	ItemTypes    []int        `json:"itemTypes"`
	Capabilities []string     `json:"capabilities"`
	Goods        []gmShopGood `json:"goods"`
	Dialog       string       `json:"dialog"`
}

func parseNpcScriptForWeb(raw string, isMerchant bool) parsedNpcScript {
	res := parsedNpcScript{
		PriceRate:    100,
		ItemTypes:    []int{},
		Capabilities: []string{},
		Goods:        []gmShopGood{},
	}
	if strings.TrimSpace(raw) == "" {
		if isMerchant {
			res.Capabilities = []string{"buy", "sell"}
			res.Dialog = "[@main]\n欢迎光临！需要什么尽管挑选。\\\n<购买物品/@buy>    <出售物品/@sell>\\\n<离开/@exit>\n"
		} else {
			res.Dialog = "[@main]\n你好，勇士！\\\n<离开/@exit>\n"
		}
		return res
	}
	capSeen := make(map[string]bool)
	var dialogLines []string
	inHeader := isMerchant
	inGoods := false

	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		orig := scanner.Text()
		line := strings.TrimSpace(orig)
		if strings.EqualFold(line, "[goods]") {
			inGoods = true
			inHeader = false
			continue
		}
		if inGoods {
			if strings.HasPrefix(line, "[") {
				inGoods = false
				dialogLines = append(dialogLines, orig)
			} else if line != "" && !strings.HasPrefix(line, ";") && !strings.HasPrefix(line, "//") {
				clean := strings.Trim(line, "\"")
				fields := strings.Fields(clean)
				if len(fields) >= 2 {
					name := strings.Trim(fields[0], "\"")
					cnt, _ := strconv.Atoi(fields[1])
					refill := 1
					if len(fields) >= 3 {
						if r, err := strconv.Atoi(fields[2]); err == nil && r > 0 {
							refill = r
						}
					}
					res.Goods = append(res.Goods, gmShopGood{ItemName: name, Count: cnt, RefillTime: refill})
				}
			}
			continue
		}
		if inHeader {
			if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "//") {
				continue
			}
			if strings.HasPrefix(line, "[") {
				inHeader = false
				dialogLines = append(dialogLines, orig)
				continue
			}
			if strings.HasPrefix(line, "%") {
				if rate, err := strconv.Atoi(line[1:]); err == nil && rate >= 55 {
					res.PriceRate = rate
				}
				continue
			}
			if strings.HasPrefix(line, "+") {
				if t, err := strconv.Atoi(line[1:]); err == nil {
					res.ItemTypes = append(res.ItemTypes, t)
				}
				continue
			}
			if strings.HasPrefix(line, "(") && strings.HasSuffix(line, ")") {
				for _, c := range strings.Fields(line[1 : len(line)-1]) {
					c = strings.ToLower(strings.TrimPrefix(c, "@"))
					if c != "" && !capSeen[c] {
						capSeen[c] = true
						res.Capabilities = append(res.Capabilities, c)
					}
				}
				continue
			}
			inHeader = false
		}
		dialogLines = append(dialogLines, orig)
	}
	res.Dialog = strings.TrimSpace(strings.Join(dialogLines, "\n"))
	if res.Dialog != "" {
		res.Dialog += "\n"
	}
	return res
}

func formatNpcScriptFromWeb(isMerchant bool, p parsedNpcScript) string {
	var b strings.Builder
	if isMerchant {
		if len(p.Capabilities) > 0 {
			caps := make([]string, 0, len(p.Capabilities))
			for _, c := range p.Capabilities {
				c = strings.TrimSpace(strings.TrimPrefix(c, "@"))
				if c != "" {
					caps = append(caps, "@"+c)
				}
			}
			if len(caps) > 0 {
				b.WriteString("(" + strings.Join(caps, " ") + ")\n")
			}
		}
		rate := p.PriceRate
		if rate < 55 {
			rate = 100
		}
		b.WriteString(fmt.Sprintf("%%%d\n", rate))
		for _, t := range p.ItemTypes {
			b.WriteString(fmt.Sprintf("+%d\n", t))
		}
	}
	dialog := strings.TrimSpace(p.Dialog)
	if dialog == "" {
		if isMerchant {
			dialog = "[@main]\n欢迎光临！\\\n<购买物品/@buy>    <出售物品/@sell>\\\n<离开/@exit>"
		} else {
			dialog = "[@main]\n你好！\\\n<离开/@exit>"
		}
	}
	b.WriteString(dialog)
	b.WriteString("\n")
	if isMerchant && len(p.Goods) > 0 {
		b.WriteString("\n[goods]\n")
		for _, g := range p.Goods {
			name := strings.TrimSpace(g.ItemName)
			if name == "" {
				continue
			}
			cnt := g.Count
			if cnt <= 0 {
				cnt = 10
			}
			refill := g.RefillTime
			if refill <= 0 {
				refill = 1
			}
			b.WriteString(fmt.Sprintf("%s %d %d\n", name, cnt, refill))
		}
	}
	return b.String()
}

func (s *app) handleGetNpcScript(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	key := r.URL.Query().Get("key")
	path, err := s.resolveNpcScriptPath(kind, key)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	data, err := os.ReadFile(path)
	exists := err == nil
	raw := string(data)
	parsed := parseNpcScriptForWeb(raw, kind == "merchant")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{
		"kind":         kind,
		"key":          key,
		"exists":       exists,
		"raw":          raw,
		"priceRate":    parsed.PriceRate,
		"itemTypes":    parsed.ItemTypes,
		"capabilities": parsed.Capabilities,
		"goods":        parsed.Goods,
		"dialog":       parsed.Dialog,
	})
}

func (s *app) handleSaveNpcScript(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Kind         string       `json:"kind"`
		Key          string       `json:"key"`
		RawMode      bool         `json:"rawMode"`
		Raw          string       `json:"raw"`
		PriceRate    int          `json:"priceRate"`
		ItemTypes    []int        `json:"itemTypes"`
		Capabilities []string     `json:"capabilities"`
		Goods        []gmShopGood `json:"goods"`
		Dialog       string       `json:"dialog"`
	}
	if !decodeStrictJSON(w, r, 2<<20, &req) {
		return
	}
	path, err := s.resolveNpcScriptPath(req.Kind, req.Key)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	content := req.Raw
	if !req.RawMode {
		content = formatNpcScriptFromWeb(req.Kind == "merchant", parsedNpcScript{
			PriceRate:    req.PriceRate,
			ItemTypes:    req.ItemTypes,
			Capabilities: req.Capabilities,
			Goods:        req.Goods,
			Dialog:       req.Dialog,
		})
	}
	npcsSaveMu.Lock()
	defer npcsSaveMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		http.Error(w, "创建脚本目录失败："+err.Error(), http.StatusInternalServerError)
		return
	}
	if err := gmconfig.ReplaceFile(path, []byte(content)); err != nil {
		http.Error(w, "保存 NPC 脚本失败："+err.Error(), http.StatusInternalServerError)
		return
	}
	applied, errMsg := s.notifyReloadDetailed("/api/reload/npcs")
	if applied {
		w.Header().Set("X-Config-Applied", "true")
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]any{
		"ok":          true,
		"raw":         content,
		"applied":     applied,
		"reloadError": errMsg,
	})
}
