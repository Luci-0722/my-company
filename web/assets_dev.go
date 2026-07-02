//go:build nocode_dev

package web

import (
	"io/fs"
	"os"
	"path/filepath"
)

// Files 在本地开发模式下直接指向磁盘目录，避免每次 go run 都重新内嵌前端构建产物。
func Files() fs.FS {
	return os.DirFS(filepath.Join("web", "dist"))
}
