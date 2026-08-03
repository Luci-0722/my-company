package workspaces

import (
	"context"
	"fmt"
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
	switch runtime.GOOS {
	case "darwin":
		return pickDirectoryDarwin(initialPath)
	case "windows":
		return pickDirectoryWindows(initialPath)
	default:
		return "", nil
	}
}

func pickDirectoryDarwin(initialPath string) (string, error) {
	start := initialPickerPath(initialPath)
	script := `POSIX path of (choose folder with prompt "选择工作区目录" default location POSIX file "` + escapeAppleScript(start) + `")`
	output, err := exec.Command("osascript", "-e", script).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

func pickDirectoryWindows(initialPath string) (string, error) {
	start := initialPickerPath(initialPath)
	script := windowsDirectoryPickerScript(start)
	output, err := exec.Command("powershell.exe", "-NoProfile", "-STA", "-Command", script).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

func windowsDirectoryPickerScript(start string) string {
	return fmt.Sprintf(`
Add-Type -AssemblyName System.Windows.Forms
[System.Windows.Forms.Application]::EnableVisualStyles()
$dialog = New-Object System.Windows.Forms.FolderBrowserDialog
$dialog.Description = '选择工作区目录'
$dialog.ShowNewFolderButton = $true
$dialog.SelectedPath = %s
$owner = New-Object System.Windows.Forms.Form
$owner.TopMost = $true
$owner.ShowInTaskbar = $false
$owner.StartPosition = [System.Windows.Forms.FormStartPosition]::Manual
$owner.Location = New-Object System.Drawing.Point(-32000, -32000)
$owner.Size = New-Object System.Drawing.Size(1, 1)
$owner.Opacity = 0
$owner.Show()
$owner.Activate()
try {
  if ($dialog.ShowDialog($owner) -eq [System.Windows.Forms.DialogResult]::OK) {
    [Console]::OutputEncoding = [System.Text.Encoding]::UTF8
    Write-Output $dialog.SelectedPath
  }
} finally {
  $dialog.Dispose()
  $owner.Close()
  $owner.Dispose()
}
`, powershellString(start))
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

func powershellString(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

func escapeAppleScript(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `"`, `\"`)
	return value
}
