// 本文件提供本机管理面板中的玩法倍率查看和保存接口。
package main

import (
	_ "embed"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"path/filepath"

	"github.com/pyq0109/mirgo/internal/log"
	"github.com/pyq0109/mirgo/internal/netserver"
)

//go:embed gameplay_editor.html
var gameplayEditorHTML []byte

// registerGameplayEditor 在管理面板注册玩法配置页面与 API。
func registerGameplayEditor(mux *http.ServeMux, configDir string, jobs chan<- adminJob) {
	mux.HandleFunc("GET /gameplay", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(gameplayEditorHTML)
	})
	mux.HandleFunc("GET /api/gameplay", func(w http.ResponseWriter, r *http.Request) {
		rates, err := loadGameplayRates(configDir)
		if err != nil {
			log.Logf(log.LevelError, "GameplayEditor", "读取玩法配置失败：%v", err)
			http.Error(w, "无法读取玩法配置", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(rates)
	})
	mux.HandleFunc("GET /api/gameplay/defaults", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(defaultGameplayRates())
	})
	mux.HandleFunc("POST /api/gameplay", func(w http.ResponseWriter, r *http.Request) {
		contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if contentType != "application/json" {
			http.Error(w, "保存请求必须使用 JSON", http.StatusUnsupportedMediaType)
			return
		}
		var rates gameplayRates
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&rates); err != nil || decoder.Decode(new(any)) != io.EOF {
			http.Error(w, "玩法配置格式错误", http.StatusBadRequest)
			return
		}
		if err := rates.validate(); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		data, _ := json.MarshalIndent(rates, "", "  ")
		if !saveAdminConfig(w, r, jobs, filepath.Join(configDir, gameplayRatesFile), append(data, '\n'), func(engine *UserEngine, server *netserver.TCPServer) {
			old := engine.Config.getGameplayRates()
			engine.applyGameplayRates(rates)
			if old.MoveSpeed != rates.MoveSpeed || old.AttackSpeed != rates.AttackSpeed ||
				old.MagicSpeed != rates.MagicSpeed || old.TaoistSpeed != rates.TaoistSpeed {
				for _, player := range engine.allPlayers() {
					engine.Config.sendPlayerActionSpeed(server, player.Session.ID)
				}
			}
		}) {
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
