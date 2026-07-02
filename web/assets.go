//go:build !nocode_dev

package web

import (
	"embed"
	"io/fs"
)

// distFiles 包含前端构建产物，发布版 exe 会直接从这里提供网页端。
//
//go:embed all:dist
var distFiles embed.FS

// Files 返回去掉 dist 前缀后的静态资源文件系统。
func Files() fs.FS {
	files, err := fs.Sub(distFiles, "dist")
	if err != nil {
		return distFiles
	}
	return files
}
