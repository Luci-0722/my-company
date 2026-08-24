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

func TestPluginRoutesListAndUninstall(t *testing.T) {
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

	listed := httptest.NewRecorder()
	handler.ServeHTTP(listed, httptest.NewRequest(http.MethodGet, "/api/plugins", nil))
	if listed.Code != http.StatusOK {
		t.Fatalf("列表状态 = %d body=%s", listed.Code, listed.Body.String())
	}
	obsoleteGrant := performJSON(t, handler, http.MethodPut, "/api/plugins/fixture-plugin/grant", map[string]any{})
	if obsoleteGrant.Code != http.StatusNotFound {
		t.Fatalf("旧员工授权接口状态 = %d body=%s", obsoleteGrant.Code, obsoleteGrant.Body.String())
	}

	removed := performJSON(t, handler, http.MethodDelete, "/api/plugins/fixture-plugin/install", map[string]any{})
	if removed.Code != http.StatusOK {
		t.Fatalf("卸载状态 = %d body=%s", removed.Code, removed.Body.String())
	}
	settings, err := memory.GetSettings(context.Background())
	if err != nil || len(settings.Plugins.Installations) != 0 {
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
	if len(settings.Plugins.Installations) != 1 || !settings.Plugins.Installations[0].Enabled {
		t.Fatalf("官方插件安装后应对公司启用: %#v", settings.Plugins.Installations)
	}

	mentions := httptest.NewRecorder()
	handler.ServeHTTP(mentions, httptest.NewRequest(http.MethodGet, "/api/plugins/mentions", nil))
	if mentions.Code != http.StatusOK {
		t.Fatalf("插件候选状态 = %d body=%s", mentions.Code, mentions.Body.String())
	}
	var mentionPayload struct {
		Plugins []pluginservice.MentionPlugin `json:"plugins"`
	}
	if err := json.Unmarshal(mentions.Body.Bytes(), &mentionPayload); err != nil {
		t.Fatal(err)
	}
	if len(mentionPayload.Plugins) != 1 || mentionPayload.Plugins[0].ID != supported.ID {
		t.Fatalf("插件候选没有只返回已安装插件: %#v", mentionPayload.Plugins)
	}
}
