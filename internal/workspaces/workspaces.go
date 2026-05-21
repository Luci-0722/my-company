package workspaces

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"nocode_go/internal/store"
)

// Option 是旧前端工作区选择器使用的工作区记录。
type Option struct {
	Path  string `json:"path"`
	Label string `json:"label"`
}

// ListOptions 返回当前工作目录和历史会话中出现过的工作区。
func ListOptions(ctx context.Context, store store.Store) ([]Option, error) {
	current, err := filepath.Abs(".")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{current: true}
	options := []Option{{Path: current, Label: current}}

	conversations, err := store.ListConversations(ctx)
	if err != nil {
		return nil, err
	}
	for _, conversation := range conversations {
		workspace := strings.TrimSpace(conversation.WorkspacePath)
		if workspace == "" || seen[workspace] {
			continue
		}
		seen[workspace] = true
		options = append(options, Option{Path: workspace, Label: workspace})
	}
	return options, nil
}

// PickDirectory 打开系统目录选择器；不支持的环境返回空字符串。
func PickDirectory(initialPath string) (string, error) {
	if runtime.GOOS != "darwin" {
		return "", nil
	}
	start := initialPickerPath(initialPath)
	script := `POSIX path of (choose folder with prompt "选择工作区目录" default location POSIX file "` + escapeAppleScript(start) + `")`
	output, err := exec.Command("osascript", "-e", script).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

func initialPickerPath(initialPath string) string {
	if initialPath != "" {
		if abs, err := filepath.Abs(initialPath); err == nil {
			if stat, err := os.Stat(abs); err == nil && stat.IsDir() {
				return abs
			}
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		return home
	}
	return "."
}

func escapeAppleScript(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `"`, `\"`)
	return value
}
