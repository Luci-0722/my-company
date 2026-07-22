//go:build windows

package main

import "os/exec"

// openSystemBrowser 使用 Windows 默认浏览器打开 My Company 页面。
func openSystemBrowser(url string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}
