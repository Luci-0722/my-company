//go:build darwin

package main

import "os/exec"

// openSystemBrowser 使用系统默认浏览器打开 My Company 页面。
func openSystemBrowser(url string) error {
	return exec.Command("open", url).Start()
}
