package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWebSearchSettingsSaveRedactsAndPreservesAPIKey(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()
	response := performJSON(t, handler, http.MethodPut, "/api/settings/web-search", map[string]any{
		"provider":    "tavily",
		"apiKey":      "tvly-secret",
		"maxResults":  7,
		"searchDepth": "advanced",
	})
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	if strings.Contains(response.Body.String(), "tvly-secret") || !strings.Contains(response.Body.String(), `"apiKeyConfigured":true`) {
		t.Fatalf("响应泄露了 API Key 或缺少已配置标记: %s", response.Body.String())
	}

	preserved := performJSON(t, handler, http.MethodPut, "/api/settings/web-search", map[string]any{
		"provider":    "tavily",
		"apiKey":      "",
		"maxResults":  4,
		"searchDepth": "basic",
	})
	if preserved.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", preserved.Code, preserved.Body.String())
	}
	settings, err := server.store.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if settings.WebSearch.APIKey != "tvly-secret" || settings.WebSearch.MaxResults != 4 || settings.WebSearch.SearchDepth != "basic" {
		t.Fatalf("settings = %#v", settings.WebSearch)
	}

	loaded := httptest.NewRecorder()
	handler.ServeHTTP(loaded, httptest.NewRequest(http.MethodGet, "/api/settings/web-search", nil))
	if loaded.Code != http.StatusOK || strings.Contains(loaded.Body.String(), "tvly-secret") {
		t.Fatalf("load status=%d body=%s", loaded.Code, loaded.Body.String())
	}
}

func TestWebSearchSettingsRejectsUnsupportedProvider(t *testing.T) {
	response := performJSON(t, newTestServer().Routes(), http.MethodPut, "/api/settings/web-search", map[string]any{
		"provider": "duckduckgo",
	})
	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "暂不支持该搜索服务") {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
}
