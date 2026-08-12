package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	if !options.IgnoreMouseEvents {
		t.Fatal("桌宠透明窗口默认应穿透鼠标事件，避免遮挡底层按钮")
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

func TestPetMacOptionsHideIndependentDockIcon(t *testing.T) {
	options := petMacOptions()
	if options.ActivationPolicy != application.ActivationPolicyAccessory {
		t.Fatalf("macOS 桌宠应作为辅助应用运行并隐藏独立 Dock 图标，got %v", options.ActivationPolicy)
	}
	if !options.ApplicationShouldTerminateAfterLastWindowClosed {
		t.Fatal("关闭最后一个桌宠窗口后应退出桌宠进程")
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

func TestPetInstanceLockAllowsOnlyOnePetPerServerURL(t *testing.T) {
	restorePetLockTestHooks(t)
	tempDir := t.TempDir()
	currentPetLockBaseDir = func() string { return tempDir }
	currentProcessRunning = func(pid int) bool { return pid == os.Getpid() }
	currentPetProcessRunning = func(serverURL string) bool { return false }

	first, err := acquirePetInstanceLock("http://127.0.0.1:8765")
	if err != nil {
		t.Fatalf("第一次获取桌宠锁失败：%v", err)
	}
	defer first.Release()

	second, err := acquirePetInstanceLock("http://127.0.0.1:8765")
	if !errors.Is(err, errPetInstanceAlreadyRunning) {
		if second != nil {
			second.Release()
		}
		t.Fatalf("同一个后端地址应拒绝第二个桌宠，err=%v", err)
	}

	other, err := acquirePetInstanceLock("http://127.0.0.1:9876")
	if err != nil {
		t.Fatalf("不同后端地址应允许单独桌宠：%v", err)
	}
	other.Release()
}

func TestPetInstanceLockRemovesStalePID(t *testing.T) {
	restorePetLockTestHooks(t)
	tempDir := t.TempDir()
	currentPetLockBaseDir = func() string { return tempDir }
	currentProcessRunning = func(pid int) bool { return false }
	currentPetProcessRunning = func(serverURL string) bool { return false }

	path, err := petInstanceLockPath("http://127.0.0.1:8765")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"pid":999999,"serverURL":"http://127.0.0.1:8765"}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	lock, err := acquirePetInstanceLock("http://127.0.0.1:8765")
	if err != nil {
		t.Fatalf("应清理死进程锁并启动桌宠：%v", err)
	}
	lock.Release()
}

func TestPetInstanceLockRejectsExistingPetProcess(t *testing.T) {
	restorePetLockTestHooks(t)
	currentPetLockBaseDir = func() string { return t.TempDir() }
	currentPetProcessRunning = func(serverURL string) bool {
		return serverURL == "http://127.0.0.1:8765"
	}

	lock, err := acquirePetInstanceLock("http://127.0.0.1:8765")
	if !errors.Is(err, errPetInstanceAlreadyRunning) {
		if lock != nil {
			lock.Release()
		}
		t.Fatalf("已有同后端桌宠进程时应拒绝启动，err=%v", err)
	}
}

func restorePetLockTestHooks(t *testing.T) {
	t.Helper()
	oldBaseDir := currentPetLockBaseDir
	oldProcessRunning := currentProcessRunning
	oldPetProcessRunning := currentPetProcessRunning
	t.Cleanup(func() {
		currentPetLockBaseDir = oldBaseDir
		currentProcessRunning = oldProcessRunning
		currentPetProcessRunning = oldPetProcessRunning
	})
}
