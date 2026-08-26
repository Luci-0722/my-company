package clipboardfiles

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// FileReference 是桌面剪贴板提供的本地普通文件引用。
type FileReference struct {
	Type      string `json:"type"`
	Path      string `json:"path"`
	Name      string `json:"name"`
	SizeBytes int64  `json:"sizeBytes"`
}

// Reader 抽象系统剪贴板，便于 API 在测试中注入确定输入。
type Reader interface {
	Supported() bool
	ReadPaths() ([]string, error)
}

// SystemReader 使用当前平台的原生剪贴板实现。
type SystemReader struct{}

// Supported 返回当前构建是否包含原生文件剪贴板支持。
func (SystemReader) Supported() bool {
	return platformClipboardSupported()
}

// ReadPaths 读取 Finder 或资源管理器写入剪贴板的文件路径。
func (SystemReader) ReadPaths() ([]string, error) {
	return readPlatformClipboardPaths()
}

// Collect 读取并清理剪贴板路径，只保留存在的普通文件。
func Collect(reader Reader) ([]FileReference, error) {
	if reader == nil || !reader.Supported() {
		return []FileReference{}, nil
	}
	paths, err := reader.ReadPaths()
	if err != nil {
		return nil, err
	}
	return Resolve(paths), nil
}

// Resolve 清理、去重并解析一组路径；无效路径和目录不会成为附件。
func Resolve(paths []string) []FileReference {
	files := make([]FileReference, 0, len(paths))
	seen := make(map[string]struct{}, len(paths))
	for _, rawPath := range paths {
		file, err := Validate(rawPath)
		if err != nil {
			continue
		}
		key := PathKey(file.Path)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		files = append(files, file)
	}
	return files
}

// PathKey 返回用于同平台路径去重的稳定键；Windows 路径不区分大小写。
func PathKey(path string) string {
	key := filepath.Clean(path)
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}
	return key
}

// Validate 校验消息提交携带的精确路径，并返回可信的名称和文件大小。
func Validate(rawPath string) (FileReference, error) {
	if strings.TrimSpace(rawPath) == "" {
		return FileReference{}, fmt.Errorf("本地文件必须使用绝对路径")
	}
	path := filepath.Clean(rawPath)
	if path == "." || !filepath.IsAbs(path) {
		return FileReference{}, fmt.Errorf("本地文件必须使用绝对路径")
	}
	info, err := os.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return FileReference{}, fmt.Errorf("本地文件已被移动或删除：%s", filepath.Base(path))
		}
		return FileReference{}, fmt.Errorf("无法访问本地文件 %s", filepath.Base(path))
	}
	if !info.Mode().IsRegular() {
		return FileReference{}, fmt.Errorf("仅支持粘贴普通文件，不支持文件夹：%s", filepath.Base(path))
	}
	return FileReference{Type: "local_file", Path: path, Name: filepath.Base(path), SizeBytes: info.Size()}, nil
}
