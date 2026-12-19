// 本文件提供 GM 面板的登录鉴权与会话管理。
package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/guozi9999/marfago/internal/password"
)

const (
	sessionCookie = "gm_session"
	sessionTTL    = 12 * time.Hour
)

var (
	errInvalidCredentials = errors.New("账号或密码错误")
)

type session struct {
	Account string
	Expires time.Time
}

type sessionStore struct {
	mu    sync.Mutex
	items map[string]session
}

func newSessionStore() *sessionStore {
	return &sessionStore{items: make(map[string]session)}
}

func (st *sessionStore) create(account string) string {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	token := hex.EncodeToString(raw)
	st.mu.Lock()
	defer st.mu.Unlock()
	now := time.Now()
	for key, item := range st.items {
		if now.After(item.Expires) {
			delete(st.items, key)
		}
	}
	st.items[token] = session{Account: account, Expires: now.Add(sessionTTL)}
	return token
}

func (st *sessionStore) get(token string) (session, bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	item, ok := st.items[token]
	if !ok {
		return session{}, false
	}
	if time.Now().After(item.Expires) {
		delete(st.items, token)
		return session{}, false
	}
	return item, true
}

func (st *sessionStore) remove(token string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	delete(st.items, token)
}

// authenticate 校验游戏账号与密码。
func (s *app) authenticate(username, pw string) error {
	username = strings.TrimSpace(username)
	if username == "" || pw == "" {
		return errInvalidCredentials
	}
	_, hash, err := s.db.GetAccountByUsername(username)
	if err != nil || !password.Verify(pw, hash) {
		return errInvalidCredentials
	}
	return nil
}

func (s *app) currentSession(r *http.Request) (session, bool) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || cookie.Value == "" {
		return session{}, false
	}
	return s.sessions.get(cookie.Value)
}

// authMiddleware 要求除登录页外的请求先通过会话校验。
func (s *app) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/login" || r.URL.Path == "/logout" {
			next.ServeHTTP(w, r)
			return
		}
		if _, ok := s.currentSession(r); !ok {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				http.Error(w, "请先登录", http.StatusUnauthorized)
			} else {
				http.Redirect(w, r, "/login", http.StatusSeeOther)
			}
			return
		}
		next.ServeHTTP(w, r)
	})
}

// sameOrigin 拒绝跨站来源并禁止缓存页面与接口响应。
func sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host {
			http.Error(w, "跨站请求被拒绝", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (s *app) handleLoginPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = loginTemplate.Execute(w, struct{ Error string }{})
}

func (s *app) handleLogin(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "登录参数无效", http.StatusBadRequest)
		return
	}
	username := r.PostFormValue("username")
	if err := s.authenticate(username, r.PostFormValue("password")); err != nil {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		_ = loginTemplate.Execute(w, struct{ Error string }{Error: err.Error()})
		return
	}
	token := s.sessions.create(strings.TrimSpace(username))
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, MaxAge: int(sessionTTL.Seconds()),
	})
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *app) handleLogout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil && cookie.Value != "" {
		s.sessions.remove(cookie.Value)
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, MaxAge: -1,
	})
	http.Redirect(w, r, "/login", http.StatusSeeOther)
}
