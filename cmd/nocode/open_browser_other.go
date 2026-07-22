//go:build !darwin && !windows

package main

import "fmt"

// openSystemBrowser 在未维护的桌面平台上返回明确错误。
func openSystemBrowser(string) error {
	return fmt.Errorf("当前平台不支持自动打开浏览器")
}
