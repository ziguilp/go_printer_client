package api

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

// webdist 内嵌前端构建产物（make web 生成）。
// 开发占位文件保证无前端构建时核心程序仍可编译运行。
//
//go:embed all:webdist
var webdist embed.FS

// webUIHandler 返回 SPA 静态文件处理器（未知路径回退 index.html）。
func webUIHandler() http.Handler {
	sub, err := fs.Sub(webdist, "webdist")
	if err != nil {
		return http.NotFoundHandler()
	}
	fileServer := http.FileServerFS(sub)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" {
			path = "index.html"
		}
		// 存在的静态资源直接返回；否则回退 SPA 入口
		if _, err := fs.Stat(sub, path); err != nil {
			r.URL.Path = "/"
		}
		fileServer.ServeHTTP(w, r)
	})
}
