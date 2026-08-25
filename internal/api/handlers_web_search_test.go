package api

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWebSearchSettingsSaveRedactsAndPreservesIndependentAPIKeys(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()
	response := performJSON(t, handler, http.MethodPut, "/api/settings/web-search", map[string]any{
		"provider":   "tavily",
		"maxResults": 7,
		"providers": map[string]any{
			"tavily": map[string]any{"apiKey": "tvly-secret", "searchDepth": "advanced"},
			"brave":  map[string]any{"apiKey": "brave-secret"},
		},
	})
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	if strings.Contains(response.Body.String(), "tvly-secret") || strings.Contains(response.Body.String(), "brave-secret") || strings.Contains(response.Body.String(), `"apiKey":`) || strings.Count(response.Body.String(), `"apiKeyConfigured":true`) != 2 {
		t.Fatalf("响应泄露了 API Key 或缺少已配置标记: %s", response.Body.String())
	}

	preserved := performJSON(t, handler, http.MethodPut, "/api/settings/web-search", map[string]any{
		"provider":   "brave",
		"maxResults": 4,
		"providers": map[string]any{
			"tavily": map[string]any{"apiKey": "", "searchDepth": "basic"},
			"brave":  map[string]any{"apiKey": ""},
		},
	})
	if preserved.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", preserved.Code, preserved.Body.String())
	}
	settings, err := server.store.GetSettings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if settings.WebSearch.Provider != "brave" || settings.WebSearch.Providers["tavily"].APIKey != "tvly-secret" || settings.WebSearch.Providers["brave"].APIKey != "brave-secret" || settings.WebSearch.MaxResults != 4 || settings.WebSearch.Providers["tavily"].SearchDepth != "basic" {
		t.Fatalf("settings = %#v", settings.WebSearch)
	}

	loaded := httptest.NewRecorder()
	handler.ServeHTTP(loaded, httptest.NewRequest(http.MethodGet, "/api/settings/web-search", nil))
	if loaded.Code != http.StatusOK || strings.Contains(loaded.Body.String(), "tvly-secret") || strings.Contains(loaded.Body.String(), "brave-secret") || strings.Contains(loaded.Body.String(), `"apiKey":`) {
		t.Fatalf("load status=%d body=%s", loaded.Code, loaded.Body.String())
	}
}

func TestWebSearchAPIKeyRevealRequiresLocalOrigin(t *testing.T) {
	server := newTestServer()
	handler := server.Routes()
	saved := performJSON(t, handler, http.MethodPut, "/api/settings/web-search", map[string]any{
		"provider":   "brave",
		"maxResults": 5,
		"providers": map[string]any{
			"tavily": map[string]any{"apiKey": "", "searchDepth": "basic"},
			"brave":  map[string]any{"apiKey": "brave-secret"},
		},
	})
	if saved.Code != http.StatusOK {
		t.Fatalf("save status=%d body=%s", saved.Code, saved.Body.String())
	}

	localRequest := httptest.NewRequest(http.MethodPost, "/api/settings/web-search/reveal", bytes.NewBufferString(`{"provider":"brave"}`))
	localRequest.Header.Set("Content-Type", "application/json")
	localRequest.Header.Set("Origin", "http://127.0.0.1:5173")
	localResponse := httptest.NewRecorder()
	handler.ServeHTTP(localResponse, localRequest)
	if localResponse.Code != http.StatusOK || !strings.Contains(localResponse.Body.String(), "brave-secret") {
		t.Fatalf("local reveal status=%d body=%s", localResponse.Code, localResponse.Body.String())
	}

	remoteRequest := httptest.NewRequest(http.MethodPost, "/api/settings/web-search/reveal", bytes.NewBufferString(`{"provider":"brave"}`))
	remoteRequest.Header.Set("Content-Type", "application/json")
	remoteRequest.Header.Set("Origin", "https://example.com")
	remoteResponse := httptest.NewRecorder()
	handler.ServeHTTP(remoteResponse, remoteRequest)
	if remoteResponse.Code != http.StatusForbidden || strings.Contains(remoteResponse.Body.String(), "brave-secret") {
		t.Fatalf("remote reveal status=%d body=%s", remoteResponse.Code, remoteResponse.Body.String())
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
