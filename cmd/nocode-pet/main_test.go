package main

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestPetWindowOptionsUseTransparentPlatformBackdrops(t *testing.T) {
	options := petWindowOptions(10, 20, "http://127.0.0.1:8765")
	if options.Width != petWindowWidth || options.Height != petWindowHeight {
		t.Fatalf("window size = %dx%d", options.Width, options.Height)
	}
	if options.BackgroundType != application.BackgroundTypeTransparent {
		t.Fatalf("background type = %v, want transparent", options.BackgroundType)
	}
	if options.Mac.Backdrop != application.MacBackdropTransparent {
		t.Fatalf("mac backdrop = %v, want transparent", options.Mac.Backdrop)
	}
	if !options.Mac.DisableShadow {
		t.Fatal("macOS 桌宠窗口不应显示系统窗口阴影")
	}
	if !options.Windows.DisableFramelessWindowDecorations {
		t.Fatal("Windows 桌宠窗口不应显示无边框窗口装饰")
	}
}
