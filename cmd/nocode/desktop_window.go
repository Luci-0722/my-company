package main

import (
	"fmt"
	"log/slog"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// runDesktopWindow 启动 Wails webview 窗口加载本地主服务，阻塞直到窗口关闭。
//
// 主程序前端通过 HTTP API 与后端通信，不依赖 Wails 运行时，因此窗口直接
// 加载本地地址 appURL（http://127.0.0.1:<port>），与浏览器打开等价，但容器
// 是内嵌 webview 窗口，不会弹出系统默认浏览器。
func runDesktopWindow(appURL string) error {
	app := application.New(application.Options{
		Name:        "My Company",
		Description: "NoCode 企业智能体工作台",
		LogLevel:    slog.LevelWarn,
		Mac: application.MacOptions{
			// 关闭最后一个窗口即退出应用，与桌宠保持一致。
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      "main",
		Title:     "My Company",
		URL:       appURL,
		Width:     1280,
		Height:    800,
		MinWidth:  960,
		MinHeight: 640,
	})

	if err := app.Run(); err != nil {
		return fmt.Errorf("桌面窗口运行失败: %w", err)
	}
	return nil
}
