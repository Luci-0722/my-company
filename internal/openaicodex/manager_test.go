package openaicodex

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

type memoryCredentialStore struct {
	mu         sync.Mutex
	credential Credential
	missing    bool
}

func (s *memoryCredentialStore) Load(context.Context) (Credential, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.missing {
		return Credential{}, ErrCredentialNotFound
	}
	return s.credential, nil
}

func (s *memoryCredentialStore) Save(_ context.Context, credential Credential) error {
	s.mu.Lock()
	s.credential = credential
	s.missing = false
	s.mu.Unlock()
	return nil
}

func (s *memoryCredentialStore) Delete(context.Context) error {
	s.mu.Lock()
	s.credential = Credential{}
	s.missing = true
	s.mu.Unlock()
	return nil
}

func TestExtractAccountID(t *testing.T) {
	token := testJWT(t, "acct_123456")
	accountID, err := extractAccountID(token)
	if err != nil {
		t.Fatal(err)
	}
	if accountID != "acct_123456" {
		t.Fatalf("account id = %q", accountID)
	}
	if _, err := extractAccountID("invalid"); err == nil {
		t.Fatal("expected invalid jwt error")
	}
}

func TestAuthorizationURLUsesPiPKCEContract(t *testing.T) {
	manager := NewManager(&memoryCredentialStore{}, nil, "test")
	got := manager.authorizationURL("state-1", "challenge-1")
	parsed, err := url.Parse(got)
	if err != nil {
		t.Fatal(err)
	}
	values := parsed.Query()
	wants := map[string]string{
		"client_id": clientID, "redirect_uri": redirectURI, "scope": oauthScope,
		"code_challenge": "challenge-1", "code_challenge_method": "S256", "originator": "pi",
	}
	for key, want := range wants {
		if values.Get(key) != want {
			t.Fatalf("%s = %q, want %q; url=%s", key, values.Get(key), want, got)
		}
	}
}

func TestBrowserLoginRejectsWrongState(t *testing.T) {
	manager := NewManager(&memoryCredentialStore{missing: true}, nil, "test")
	manager.loginTTL = time.Second
	session, err := manager.StartLogin(t.Context(), LoginBrowser)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.Get(redirectURI + "?state=wrong&code=code")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d", response.StatusCode)
	}
	wantFailedLogin(t, manager, session.ID)
}

func TestBrowserLoginTimesOut(t *testing.T) {
	manager := NewManager(&memoryCredentialStore{missing: true}, nil, "test")
	manager.loginTTL = 20 * time.Millisecond
	session, err := manager.StartLogin(t.Context(), LoginBrowser)
	if err != nil {
		t.Fatal(err)
	}
	wantFailedLogin(t, manager, session.ID)
}

func TestDeviceCodeLoginCompletesAndStoresCredential(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/accounts/deviceauth/usercode":
			_ = json.NewEncoder(w).Encode(map[string]any{"device_auth_id": "device-1", "user_code": "ABCD-EFGH", "interval": 0.01})
		case "/api/accounts/deviceauth/token":
			_ = json.NewEncoder(w).Encode(map[string]any{"authorization_code": "device-code", "code_verifier": "device-verifier"})
		case "/oauth/token":
			if err := r.ParseForm(); err != nil {
				t.Fatal(err)
			}
			if r.Form.Get("redirect_uri") != deviceRedirectURI || r.Form.Get("code_verifier") != "device-verifier" {
				t.Fatalf("token form = %#v", r.Form)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": testJWT(t, "acct_device"), "refresh_token": "refresh-device", "expires_in": 3600})
		default:
			t.Fatalf("path = %s", r.URL.Path)
		}
	}))
	defer server.Close()
	store := &memoryCredentialStore{missing: true}
	manager := NewManager(store, func(context.Context) *http.Client { return server.Client() }, "test")
	manager.authURL = server.URL
	manager.loginTTL = time.Second
	session, err := manager.StartLogin(t.Context(), LoginDeviceCode)
	if err != nil {
		t.Fatal(err)
	}
	if session.UserCode != "ABCD-EFGH" || session.VerificationURL != deviceVerificationURI {
		t.Fatalf("session = %#v", session)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		current, _ := manager.LoginStatus(session.ID)
		if current.State == LoginCompleted {
			credential, loadErr := store.Load(t.Context())
			if loadErr != nil || credential.AccountID != "acct_device" || credential.RefreshToken != "refresh-device" {
				t.Fatalf("credential=%#v err=%v", credential, loadErr)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("设备码登录未完成")
}

func TestCredentialRefreshIsSerialized(t *testing.T) {
	var mu sync.Mutex
	refreshes := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/oauth/token" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		mu.Lock()
		refreshes++
		mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": testJWT(t, "acct_refresh"), "refresh_token": "refresh-new", "expires_in": 3600,
		})
	}))
	defer server.Close()

	store := &memoryCredentialStore{credential: Credential{AccessToken: testJWT(t, "acct_refresh"), RefreshToken: "refresh-old", ExpiresAt: time.Now().Add(-time.Minute), AccountID: "acct_refresh"}}
	manager := NewManager(store, func(context.Context) *http.Client { return server.Client() }, "test")
	manager.authURL = server.URL

	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			credential, err := manager.Credential(t.Context(), false)
			if err == nil && credential.RefreshToken != "refresh-new" {
				err = errors.New("refresh token was not rotated")
			}
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if refreshes != 1 {
		t.Fatalf("refreshes = %d, want 1", refreshes)
	}
}

func TestModelsRefreshesUnauthorizedCredentialAndParsesRateLimits(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth/token":
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": testJWT(t, "acct_models"), "refresh_token": "refresh-2", "expires_in": 3600})
		case "/codex/models":
			requests++
			if requests == 1 {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if r.Header.Get("chatgpt-account-id") != "acct_models" {
				t.Fatalf("account header = %q", r.Header.Get("chatgpt-account-id"))
			}
			w.Header().Set("x-codex-primary-used-percent", "12.5")
			w.Header().Set("x-codex-primary-window-minutes", "10080")
			w.Header().Set("x-codex-primary-reset-at", "1893456000")
			_ = json.NewEncoder(w).Encode(map[string]any{"models": []map[string]any{
				{"slug": "gpt-live", "display_name": "GPT Live", "supported_in_api": true, "visibility": "list"},
				{"slug": "hidden", "display_name": "Hidden", "supported_in_api": true, "visibility": "hide"},
			}})
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	store := &memoryCredentialStore{credential: Credential{AccessToken: "rejected", RefreshToken: "refresh-1", ExpiresAt: time.Now().Add(time.Hour), AccountID: "acct_models"}}
	manager := NewManager(store, func(context.Context) *http.Client { return server.Client() }, "test")
	manager.authURL = server.URL
	manager.backendURL = server.URL

	models, err := manager.Models(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 1 || models[0].ID != "gpt-live" {
		t.Fatalf("models = %#v", models)
	}
	limits := manager.RateLimits()
	if limits.Primary == nil || limits.Primary.UsedPercent != 12.5 || limits.Primary.WindowMinutes != 10080 {
		t.Fatalf("limits = %#v", limits)
	}
}

func TestModelsFiltersUnsupportedClientVersion(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("client_version") != "0.100.0" {
			t.Fatalf("client_version = %q", r.URL.Query().Get("client_version"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"models": []map[string]any{
			{"slug": "available", "supported_in_api": true, "minimal_client_version": "0.99.0"},
			{"slug": "too-new", "supported_in_api": true, "minimal_client_version": "0.101.0"},
			{"slug": "not-api", "supported_in_api": false, "minimal_client_version": "0.1.0"},
		}})
	}))
	defer server.Close()
	store := &memoryCredentialStore{credential: Credential{AccessToken: "access", RefreshToken: "refresh", ExpiresAt: time.Now().Add(time.Hour), AccountID: "acct"}}
	manager := NewManager(store, func(context.Context) *http.Client { return server.Client() }, "0.100.0")
	manager.backendURL = server.URL
	models, err := manager.Models(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 1 || models[0].ID != "available" {
		t.Fatalf("models = %#v", models)
	}
}

func testJWT(t *testing.T, accountID string) string {
	t.Helper()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`))
	payload, err := json.Marshal(map[string]any{"https://api.openai.com/auth": map[string]string{"chatgpt_account_id": accountID}})
	if err != nil {
		t.Fatal(err)
	}
	return header + "." + base64.RawURLEncoding.EncodeToString(payload) + ".signature"
}

func wantFailedLogin(t *testing.T, manager *Manager, id string) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		session, ok := manager.LoginStatus(id)
		if ok && session.State == LoginFailed {
			if !strings.Contains(session.Error, "登录") {
				t.Fatalf("error = %q", session.Error)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("登录任务未进入失败状态")
}
