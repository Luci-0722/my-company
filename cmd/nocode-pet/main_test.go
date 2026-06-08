package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

func TestPetWindowOptionsUseTransparentPlatformBackdrops(t *testing.T) {
	options := petWindowOptions(10, 20, "http://127.0.0.1:8765")
	if options.Width != petWindowWidth || options.Height != petWindowHeight {
		t.Fatalf("window size = %dx%d", options.Width, options.Height)
	}
	if options.URL != "/" {
		t.Fatalf("桌宠窗口应通过 AssetServer URL 加载，got %q", options.URL)
	}
	if options.HTML != "" {
		t.Fatal("桌宠窗口不能使用 HTML 直塞页面，否则 macOS origin=null 会导致 /wails/runtime.js 加载失败")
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

func TestPetAssetHandlerServesHTMLFromRoot(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	response := httptest.NewRecorder()

	petAssetHandler("http://127.0.0.1:8765").ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.Code)
	}
	if contentType := response.Header().Get("Content-Type"); !strings.Contains(contentType, "text/html") {
		t.Fatalf("content type = %q, want text/html", contentType)
	}
	if body := response.Body.String(); !strings.Contains(body, `/wails/runtime.js`) || !strings.Contains(body, `id="pet"`) {
		t.Fatal("AssetServer 根路径应返回完整桌宠 HTML")
	}
}
