package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/openaicodex"
	"nocode_go/internal/permissions"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

type apiCredentialStore struct {
	credential openaicodex.Credential
	missing    bool
}

func (s *apiCredentialStore) Load(context.Context) (openaicodex.Credential, error) {
	if s.missing {
		return openaicodex.Credential{}, openaicodex.ErrCredentialNotFound
	}
	return s.credential, nil
}

func (s *apiCredentialStore) Save(_ context.Context, credential openaicodex.Credential) error {
	s.credential = credential
	s.missing = false
	return nil
}

func (s *apiCredentialStore) Delete(context.Context) error {
	s.missing = true
	s.credential = openaicodex.Credential{}
	return nil
}

func TestOpenAICodexStatusAndLogoutDoNotExposeTokens(t *testing.T) {
	memory := store.NewMemoryStore()
	credentials := &apiCredentialStore{credential: openaicodex.Credential{
		AccessToken: "secret-access", RefreshToken: "secret-refresh", ExpiresAt: time.Now().Add(time.Hour), AccountID: "acct_123456789",
	}}
	manager := openaicodex.NewManager(credentials, nil, "test")
	server := NewServer(memory, events.NewMemoryBus(), &runtime.Runtime{Store: memory}, permissions.NewInteractiveService())
	server.SetOpenAICodexManager(manager)
	handler := server.Routes()

	status := httptest.NewRecorder()
	handler.ServeHTTP(status, httptest.NewRequest(http.MethodGet, "/api/settings/openai-codex/status", nil))
	if status.Code != http.StatusOK {
		t.Fatalf("status code = %d body=%s", status.Code, status.Body.String())
	}
	if body := status.Body.String(); containsAny(body, "secret-access", "secret-refresh") {
		t.Fatalf("status leaked token: %s", body)
	}
	var payload struct {
		Status openaicodex.Status `json:"status"`
	}
	if err := json.Unmarshal(status.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if !payload.Status.Authenticated || payload.Status.AccountIDHint == "acct_123456789" {
		t.Fatalf("status = %#v", payload.Status)
	}

	logout := httptest.NewRecorder()
	handler.ServeHTTP(logout, httptest.NewRequest(http.MethodPost, "/api/settings/openai-codex/logout", nil))
	if logout.Code != http.StatusOK || !credentials.missing {
		t.Fatalf("logout code=%d body=%s missing=%t", logout.Code, logout.Body.String(), credentials.missing)
	}
}

func TestOpenAICodexLoginRejectsUnknownMethodWithChineseError(t *testing.T) {
	memory := store.NewMemoryStore()
	manager := openaicodex.NewManager(&apiCredentialStore{missing: true}, nil, "test")
	server := NewServer(memory, events.NewMemoryBus(), nil, permissions.NewInteractiveService())
	server.SetOpenAICodexManager(manager)
	recorder := performJSON(t, server.Routes(), http.MethodPost, "/api/settings/openai-codex/login", map[string]any{"method": "unknown"})
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	if body := recorder.Body.String(); body == "" || containsAny(body, "Error:", "invalid_login_method") {
		t.Fatalf("error should be user-facing Chinese: %s", body)
	}
}

func TestSaveOpenAICodexProviderForcesOAuthContract(t *testing.T) {
	memory := store.NewMemoryStore()
	rt := &runtime.Runtime{Store: memory}
	server := NewServer(memory, events.NewMemoryBus(), rt, permissions.NewInteractiveService())
	server.SetOpenAICodexManager(newAPICodexManager(t, "gpt-5.4"))
	recorder := performJSON(t, server.Routes(), http.MethodPut, "/api/settings/model", map[string]any{
		"provider_name": "openai-codex", "previous_provider_name": "openai-codex",
		"base_url": "https://malicious.example/v1", "api_key": "must-not-save", "model": "gpt-5.4",
		"default_model": "openai-codex/gpt-5.4", "models": []string{"gpt-5.4"},
		"providers": []map[string]any{{
			"name": "openai-codex", "authType": "api_key", "baseUrl": "https://malicious.example/v1",
			"apiKey": "must-not-save", "models": []string{"gpt-5.4"}, "enabled": true,
		}},
	})
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if containsAny(recorder.Body.String(), "must-not-save", "malicious.example") {
		t.Fatalf("response kept forbidden provider fields: %s", recorder.Body.String())
	}
	settings, err := memory.GetSettings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var provider domain.ProviderSettings
	for _, item := range settings.Model.Providers {
		if item.Name == "openai-codex" {
			provider = item
		}
	}
	if provider.AuthType != openaicodex.AuthType || provider.BaseURL != "https://chatgpt.com/backend-api" || provider.APIKey != "" || provider.APIKeyConfigured {
		t.Fatalf("provider = %#v", provider)
	}
}

func TestSaveEmptyOpenAICodexDraftDoesNotRequireLogin(t *testing.T) {
	memory := store.NewMemoryStore()
	rt := &runtime.Runtime{Store: memory}
	server := NewServer(memory, events.NewMemoryBus(), rt, permissions.NewInteractiveService())
	server.SetOpenAICodexManager(openaicodex.NewManager(&apiCredentialStore{missing: true}, nil, "test"))
	recorder := performJSON(t, server.Routes(), http.MethodPut, "/api/settings/model", map[string]any{
		"provider_name": "openai-codex", "previous_provider_name": "openai-codex",
		"base_url": "https://chatgpt.com/backend-api", "model": "", "default_model": "", "models": []string{},
		"providers": []map[string]any{{
			"name": "openai-codex", "authType": "chatgpt_oauth", "baseUrl": "https://chatgpt.com/backend-api",
			"models": []string{}, "enabled": false,
		}},
	})
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func TestSaveOpenAICodexProviderRejectsArbitraryModel(t *testing.T) {
	memory := store.NewMemoryStore()
	rt := &runtime.Runtime{Store: memory}
	server := NewServer(memory, events.NewMemoryBus(), rt, permissions.NewInteractiveService())
	server.SetOpenAICodexManager(newAPICodexManager(t, "gpt-5.4"))
	recorder := performJSON(t, server.Routes(), http.MethodPut, "/api/settings/model", map[string]any{
		"provider_name": "openai-codex", "previous_provider_name": "openai-codex",
		"model": "user-invented-model", "default_model": "openai-codex/user-invented-model",
		"models": []string{"user-invented-model"},
	})
	if recorder.Code != http.StatusBadRequest || !strings.Contains(recorder.Body.String(), "不在当前账号的可用目录") {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

func newAPICodexManager(t *testing.T, modelIDs ...string) *openaicodex.Manager {
	t.Helper()
	client := &http.Client{Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		models := make([]map[string]any, 0, len(modelIDs))
		for _, id := range modelIDs {
			models = append(models, map[string]any{"slug": id, "display_name": id, "supported_in_api": true, "minimal_client_version": "0.1.0"})
		}
		body, err := json.Marshal(map[string]any{"models": models})
		if err != nil {
			return nil, err
		}
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(body))}, nil
	})}
	credentials := &apiCredentialStore{credential: openaicodex.Credential{
		AccessToken: "access", RefreshToken: "refresh", ExpiresAt: time.Now().Add(time.Hour), AccountID: "acct_test",
	}}
	return openaicodex.NewManager(credentials, func(context.Context) *http.Client { return client }, "1.4.6")
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return fn(request)
}

func containsAny(value string, candidates ...string) bool {
	for _, candidate := range candidates {
		if strings.Contains(value, candidate) {
			return true
		}
	}
	return false
}
