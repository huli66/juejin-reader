// Package web 提供打包到程序中的前端静态资源
package web

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed all:dist
var files embed.FS

// Handler 创建前端静态文件处理器
func Handler() (http.Handler, error) {
	root, err := fs.Sub(files, "dist")
	if err != nil {
		return nil, err
	}
	return http.FileServerFS(root), nil
}
