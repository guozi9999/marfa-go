// 本文件通过 embed.FS 托管构建后的 Ant Design 管理后台前端产物（webdist/）。
package main

import (
	"embed"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"

	"github.com/gin-gonic/gin"
)

//go:embed all:webdist
var webDistFS embed.FS

func (s *app) handleSPAPage(c *gin.Context) {
	data, err := webDistFS.ReadFile("webdist/index.html")
	if err != nil {
		c.String(http.StatusInternalServerError, "前端资源未构建，请先在 cmd/gmserver/web 执行 pnpm build")
		return
	}
	c.Data(http.StatusOK, "text/html; charset=utf-8", data)
}

func (s *app) handleStaticAsset(c *gin.Context) {
	rel := strings.TrimPrefix(path.Clean("/"+c.Param("filepath")), "/")
	if rel == "" || strings.HasPrefix(rel, "..") {
		c.Status(http.StatusNotFound)
		return
	}
	full := "webdist/assets/" + rel
	data, err := fs.ReadFile(webDistFS, full)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	ctype := mime.TypeByExtension(path.Ext(rel))
	if ctype == "" {
		ctype = "application/octet-stream"
	}
	c.Header("Cache-Control", "public, max-age=31536000, immutable")
	c.Data(http.StatusOK, ctype, data)
}

func (s *app) handleStaticFile(name string) gin.HandlerFunc {
	return func(c *gin.Context) {
		data, err := fs.ReadFile(webDistFS, "webdist/"+name)
		if err != nil {
			c.Status(http.StatusNotFound)
			return
		}
		ctype := mime.TypeByExtension(path.Ext(name))
		if ctype == "" {
			ctype = "application/octet-stream"
		}
		c.Data(http.StatusOK, ctype, data)
	}
}
