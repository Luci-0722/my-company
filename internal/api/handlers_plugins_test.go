package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"nocode_go/internal/events"
	"nocode_go/internal/permissions"
	pluginservice "nocode_go/internal/plugins"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

func TestPluginRoutesInstallGrantAndUninstall(t *testing.T) {
	memory := store.NewMemoryStore()
	rt := &runtime.Runtime{Store: memory}
	server := NewServer(memory, events.NewMemoryBus(), rt, permissions.NewInteractiveService())
	server.SetPluginService(pluginservice.New(t.TempDir(), memory))
	handler := server.Routes()

	installed := performJSON(t, handler, http.MethodPost, "/api/plugins/developer-tools/install", map[string]any{})
	if installed.Code != http.StatusOK {
		t.Fatalf("安装状态 = %d body=%s", installed.Code, installed.Body.String())
	}

	granted := performJSON(t, handler, http.MethodPut, "/api/plugins/developer-tools/grant", map[string]any{
		"subjectType": "position", "subjectId": "004", "enabled": true,
	})
	if granted.Code != http.StatusOK {
		t.Fatalf("授权状态 = %d body=%s", granted.Code, granted.Body.String())
	}
	settings, err := memory.GetSettings(context.Background())
	if err != nil || len(settings.Plugins.Grants) != 1 || !settings.Plugins.Grants[0].Enabled {
		t.Fatalf("授权没有持久化: %#v err=%v", settings.Plugins, err)
	}

	listed := httptest.NewRecorder()
	handler.ServeHTTP(listed, httptest.NewRequest(http.MethodGet, "/api/plugins", nil))
	if listed.Code != http.StatusOK {
		t.Fatalf("列表状态 = %d body=%s", listed.Code, listed.Body.String())
	}

	removed := performJSON(t, handler, http.MethodDelete, "/api/plugins/developer-tools/install", map[string]any{})
	if removed.Code != http.StatusOK {
		t.Fatalf("卸载状态 = %d body=%s", removed.Code, removed.Body.String())
	}
	settings, err = memory.GetSettings(context.Background())
	if err != nil || len(settings.Plugins.Installations) != 0 || len(settings.Plugins.Grants) != 0 {
		t.Fatalf("卸载没有清理状态: %#v err=%v", settings.Plugins, err)
	}
}
