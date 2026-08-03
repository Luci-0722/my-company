package tools

import "strings"

// isUsableWindowsBashPath 排除 Windows 自带的 WSL 启动器。
// 这些 bash.exe 只是把命令转交给 WSL；机器没有安装 Linux 发行版时会直接失败。
func isUsableWindowsBashPath(path string) bool {
	normalized := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(path), `\`, "/"))
	if normalized == "" {
		return false
	}
	blockedSuffixes := []string{
		"/windows/system32/bash.exe",
		"/windows/sysnative/bash.exe",
		"/windows/syswow64/bash.exe",
		"/microsoft/windowsapps/bash.exe",
	}
	for _, suffix := range blockedSuffixes {
		if strings.HasSuffix(normalized, suffix) {
			return false
		}
	}
	return true
}
