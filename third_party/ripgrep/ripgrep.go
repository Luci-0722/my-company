package ripgrep

import (
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

const Version = "15.1.0"

//go:embed */rg */rg.exe
var files embed.FS

var (
	pathOnce sync.Once
	path     string
	pathErr  error
)

// Path 返回随程序打包的 rg 可执行文件路径。
func Path() (string, error) {
	pathOnce.Do(func() {
		path, pathErr = extract()
	})
	return path, pathErr
}

func extract() (string, error) {
	name := "rg"
	if runtime.GOOS == "windows" {
		name = "rg.exe"
	}
	embedded := filepath.ToSlash(filepath.Join(runtime.GOOS+"-"+runtime.GOARCH, name))
	data, err := files.ReadFile(embedded)
	if err != nil {
		return "", fmt.Errorf("embedded ripgrep is not available for %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	root, err := os.UserCacheDir()
	if err != nil || root == "" {
		root = os.TempDir()
	}
	targetDir := filepath.Join(root, "nocode_go", "ripgrep", Version, runtime.GOOS+"-"+runtime.GOARCH)
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return "", err
	}
	target := filepath.Join(targetDir, name)
	if stat, err := os.Stat(target); err == nil && stat.Size() == int64(len(data)) {
		if runtime.GOOS != "windows" {
			_ = os.Chmod(target, 0o755)
		}
		return target, nil
	}
	mode := os.FileMode(0o755)
	if runtime.GOOS == "windows" {
		mode = 0o644
	}
	if err := os.WriteFile(target, data, mode); err != nil {
		return "", err
	}
	return target, nil
}
