package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/permissions"
	pluginservice "nocode_go/internal/plugins"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

func TestPluginRoutesListGrantAndUninstall(t *testing.T) {
	memory := store.NewMemoryStore()
	_, err := memory.UpdateSettings(context.Background(), func(settings domain.Settings) (domain.Settings, error) {
		settings.Plugins.Installations = []domain.PluginInstallation{{
			ID: "fixture-plugin", Name: "测试插件", Version: "0.1.0", Enabled: true,
			SignatureVerified: true, ApprovalMode: "plugin-grant",
		}}
		return settings, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	rt := &runtime.Runtime{Store: memory}
	server := NewServer(memory, events.NewMemoryBus(), rt, permissions.NewInteractiveService())
	server.SetPluginService(pluginservice.New(t.TempDir(), memory))
	handler := server.Routes()

	granted := performJSON(t, handler, http.MethodPut, "/api/plugins/fixture-plugin/grant", map[string]any{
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

	removed := performJSON(t, handler, http.MethodDelete, "/api/plugins/fixture-plugin/install", map[string]any{})
	if removed.Code != http.StatusOK {
		t.Fatalf("卸载状态 = %d body=%s", removed.Code, removed.Body.String())
	}
	settings, err = memory.GetSettings(context.Background())
	if err != nil || len(settings.Plugins.Installations) != 0 || len(settings.Plugins.Grants) != 0 {
		t.Fatalf("卸载没有清理状态: %#v err=%v", settings.Plugins, err)
	}
}

func TestOfficialPluginRouteInstallsSignedPackage(t *testing.T) {
	memory := store.NewMemoryStore()
	rt := &runtime.Runtime{Store: memory}
	server := NewServer(memory, events.NewMemoryBus(), rt, permissions.NewInteractiveService())
	server.SetPluginService(pluginservice.New(t.TempDir(), memory))
	handler := server.Routes()

	listed := httptest.NewRecorder()
	handler.ServeHTTP(listed, httptest.NewRequest(http.MethodGet, "/api/plugins", nil))
	if listed.Code != http.StatusOK {
		t.Fatalf("官方插件列表状态 = %d body=%s", listed.Code, listed.Body.String())
	}
	var payload struct {
		Official []pluginservice.OfficialPlugin `json:"official"`
	}
	if err := json.Unmarshal(listed.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	var supported *pluginservice.OfficialPlugin
	for index := range payload.Official {
		if payload.Official[index].Supported {
			supported = &payload.Official[index]
			break
		}
	}
	if supported == nil {
		t.Skip("当前平台没有可安装的官方插件")
	}

	installed := performJSON(t, handler, http.MethodPost, "/api/plugins/"+supported.ID+"/install", map[string]any{})
	if installed.Code != http.StatusOK {
		t.Fatalf("官方插件安装状态 = %d body=%s", installed.Code, installed.Body.String())
	}
	var installedPayload struct {
		Installation domain.PluginInstallation `json:"installation"`
	}
	if err := json.Unmarshal(installed.Body.Bytes(), &installedPayload); err != nil {
		t.Fatal(err)
	}
	if installedPayload.Installation.Source != "official" || !installedPayload.Installation.SignatureVerified {
		t.Fatalf("官方插件安装信息错误: %#v", installedPayload.Installation)
	}
	settings, err := memory.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(settings.Plugins.Grants) != 0 {
		t.Fatalf("官方插件不应默认授权: %#v", settings.Plugins.Grants)
	}
}
