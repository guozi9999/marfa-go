// 本文件提供 GM 面板的登录鉴权、会话管理与 Gin 安全中间件。
package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/guozi9999/marfago/internal/password"
)

const (
	sessionCookie = "gm_session"
	sessionTTL    = 12 * time.Hour
	sessionCtxKey = "gm_account"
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

// authMiddleware 要求受保护路由先通过会话校验。
func (s *app) authMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		sess, ok := s.currentSession(c.Request)
		if !ok {
			if strings.HasPrefix(c.Request.URL.Path, "/api/") {
				c.String(http.StatusUnauthorized, "请先登录")
			} else {
				c.Redirect(http.StatusSeeOther, "/login")
			}
			c.Abort()
			return
		}
		c.Set(sessionCtxKey, sess.Account)
		c.Next()
	}
}

// sameOrigin 拒绝跨站来源并禁止缓存页面与接口响应。
func sameOrigin() gin.HandlerFunc {
	return func(c *gin.Context) {
		if origin := c.GetHeader("Origin"); origin != "" && origin != "http://"+c.Request.Host {
			c.String(http.StatusForbidden, "跨站请求被拒绝")
			c.Abort()
			return
		}
		if !strings.HasPrefix(c.Request.URL.Path, "/assets/") {
			c.Header("Cache-Control", "no-store")
		}
		c.Next()
	}
}

func (s *app) handleAuthMe(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"account": c.GetString(sessionCtxKey)})
}

func (s *app) handleLoginPage(c *gin.Context) {
	c.Header("Content-Type", "text/html; charset=utf-8")
	c.Status(http.StatusOK)
	_ = loginTemplate.Execute(c.Writer, struct{ Error string }{})
}

func (s *app) handleLogin(c *gin.Context) {
	if err := c.Request.ParseForm(); err != nil {
		c.String(http.StatusBadRequest, "登录参数无效")
		return
	}
	username := c.PostForm("username")
	if err := s.authenticate(username, c.PostForm("password")); err != nil {
		c.Header("Content-Type", "text/html; charset=utf-8")
		c.Status(http.StatusUnauthorized)
		_ = loginTemplate.Execute(c.Writer, struct{ Error string }{Error: err.Error()})
		return
	}
	token := s.sessions.create(strings.TrimSpace(username))
	http.SetCookie(c.Writer, &http.Cookie{
		Name: sessionCookie, Value: token, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, MaxAge: int(sessionTTL.Seconds()),
	})
	c.Redirect(http.StatusSeeOther, "/")
}

func (s *app) handleLogout(c *gin.Context) {
	if cookie, err := c.Request.Cookie(sessionCookie); err == nil && cookie.Value != "" {
		s.sessions.remove(cookie.Value)
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name: sessionCookie, Value: "", Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, MaxAge: -1,
	})
	c.Redirect(http.StatusSeeOther, "/login")
}
