package cloudnode

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAccountTokensAreStoredWithRestrictedPermissionsAndRotated(t *testing.T) {
	var friendsAttempts int
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/auth/register":
			_, _ = w.Write([]byte(`{"data":{"user":{"id":"user-1","email":"owner@example.com"},"profile":{"display_name":"真实董事长"},"tokens":{"access_token":"access-old","refresh_token":"refresh-old"}}}`))
		case "/v1/auth/refresh":
			_, _ = w.Write([]byte(`{"data":{"tokens":{"access_token":"access-new","refresh_token":"refresh-new"}}}`))
		case "/v1/friends":
			friendsAttempts++
			if r.Header.Get("Authorization") != "Bearer access-new" {
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"error":{"code":"unauthorized"}}`))
				return
			}
			_, _ = w.Write([]byte(`{"data":{"friends":[]}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer remote.Close()

	directory := t.TempDir()
	manager := NewManager(filepath.Join(directory, "cloud-node.json"), remote.URL)
	response, err := manager.RegisterAccount(context.Background(), []byte(`{"email":"owner@example.com","password":"strong-password"}`))
	if err != nil || response.Status != http.StatusCreated {
		t.Fatalf("RegisterAccount() response=%#v err=%v", response, err)
	}
	if string(response.Body) == "" || containsTokenMaterial(response.Body) {
		t.Fatalf("注册响应不应向前端返回 Token: %s", response.Body)
	}
	info, err := os.Stat(filepath.Join(directory, "cloud-account.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("账号凭据权限 = %o, want 600", info.Mode().Perm())
	}

	proxyResponse, err := manager.DoSocialRequest(context.Background(), http.MethodGet, "/v1/friends", nil)
	if err != nil || proxyResponse.Status != http.StatusOK {
		t.Fatalf("DoSocialRequest() response=%#v err=%v", proxyResponse, err)
	}
	if friendsAttempts != 2 {
		t.Fatalf("好友接口请求次数 = %d, want 2", friendsAttempts)
	}
	var saved map[string]any
	content, _ := os.ReadFile(filepath.Join(directory, "cloud-account.json"))
	if json.Unmarshal(content, &saved) != nil || saved["accessToken"] != "access-new" || saved["refreshToken"] != "refresh-new" {
		t.Fatalf("轮换后的 Token 未原子保存: %s", content)
	}
}

func TestLoginAutomaticallyAssociatesBoundCompany(t *testing.T) {
	nodeSecret := nodeSecretPrefix + base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	var claimCalled bool
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/auth/login":
			_, _ = w.Write([]byte(`{"data":{"user":{"id":"user-1","email":"owner@example.com"},"profile":{"display_name":"本公司董事长"},"tokens":{"access_token":"access-owner","refresh_token":"refresh-owner"}}}`))
		case "/v1/companies/claim-current":
			if r.Header.Get("Authorization") != "Bearer access-owner" {
				t.Fatalf("自动关联未使用刚登录账号的 Access Token")
			}
			var request struct {
				NodeSecret string `json:"node_secret"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Fatal(err)
			}
			if request.NodeSecret != nodeSecret {
				t.Fatalf("自动关联节点密钥 = %q, want %q", request.NodeSecret, nodeSecret)
			}
			claimCalled = true
			_, _ = w.Write([]byte(`{"data":{"company":{"id":"company-1","role":"owner"}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer remote.Close()

	directory := t.TempDir()
	manager := NewManager(filepath.Join(directory, "cloud-node.json"), remote.URL)
	if err := manager.saveCredential(storedCredential{
		Version:    1,
		ServerURL:  remote.URL,
		NodeSecret: nodeSecret,
		Company:    CompanyReference{ID: "company-1", Name: "我的公司"},
		Node:       NodeReference{ID: "node-1", CompanyID: "company-1", Status: "active"},
		CreatedAt:  time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	response, err := manager.LoginAccount(context.Background(), []byte(`{"email":"owner@example.com","password":"password-123"}`))
	if err != nil || response.Status != http.StatusOK {
		t.Fatalf("LoginAccount() response=%#v err=%v", response, err)
	}
	if !claimCalled {
		t.Fatal("登录成功后未自动关联当前公司")
	}
	if _, err := os.Stat(filepath.Join(directory, "cloud-account.json")); err != nil {
		t.Fatalf("自动关联成功后未保存账号凭据: %v", err)
	}
}

func TestLoginDoesNotPersistAccountWhenCompanyAssociationFails(t *testing.T) {
	nodeSecret := nodeSecretPrefix + base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{8}, 32))
	var logoutCalled bool
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/auth/login":
			_, _ = w.Write([]byte(`{"data":{"user":{"id":"user-1"},"profile":{"display_name":"董事长"},"tokens":{"access_token":"access-owner","refresh_token":"refresh-owner"}}}`))
		case "/v1/companies/claim-current":
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":{"code":"company_owner_conflict"}}`))
		case "/v1/auth/logout":
			logoutCalled = true
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	defer remote.Close()

	directory := t.TempDir()
	manager := NewManager(filepath.Join(directory, "cloud-node.json"), remote.URL)
	if err := manager.saveCredential(storedCredential{
		Version:    1,
		ServerURL:  remote.URL,
		NodeSecret: nodeSecret,
		Company:    CompanyReference{ID: "company-1", Name: "我的公司"},
		Node:       NodeReference{ID: "node-1", CompanyID: "company-1", Status: "active"},
		CreatedAt:  time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := manager.LoginAccount(context.Background(), []byte(`{"email":"owner@example.com","password":"password-123"}`)); !errors.Is(err, ErrRemoteRejected) {
		t.Fatalf("LoginAccount() error = %v, want ErrRemoteRejected", err)
	}
	if !logoutCalled {
		t.Fatal("自动关联失败后未撤销刚创建的云端会话")
	}
	if _, err := os.Stat(filepath.Join(directory, "cloud-account.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("自动关联失败后不应保存账号凭据: %v", err)
	}
}

func TestStreamSocialEventsRefreshesExpiredAccessToken(t *testing.T) {
	var eventAttempts int
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/events":
			eventAttempts++
			if r.Header.Get("Authorization") != "Bearer access-new" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("event: update\ndata: {\"type\":\"friend_presence.changed\",\"data\":{\"online\":true}}\n\n"))
		case "/v1/auth/refresh":
			_, _ = w.Write([]byte(`{"data":{"tokens":{"access_token":"access-new","refresh_token":"refresh-new"}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer remote.Close()

	directory := t.TempDir()
	manager := NewManager(filepath.Join(directory, "cloud-node.json"), remote.URL)
	if err := manager.saveAccountCredential(accountCredential{
		Version: 1, ServerURL: remote.URL, AccessToken: "access-old", RefreshToken: "refresh-old",
		User: map[string]any{"id": "user-1"}, Profile: map[string]any{"display_name": "测试"}, UpdatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var received []byte
	err := manager.StreamSocialEvents(ctx, func(payload []byte) error {
		received = append([]byte(nil), payload...)
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("事件流结束原因 = %v, want context.Canceled", err)
	}
	if eventAttempts != 2 || !strings.Contains(string(received), "friend_presence.changed") {
		t.Fatalf("事件流刷新失败: attempts=%d payload=%s", eventAttempts, received)
	}
}

func TestExpiredRefreshClearsLocalAccount(t *testing.T) {
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"code":"unauthorized"}}`))
	}))
	defer remote.Close()

	directory := t.TempDir()
	manager := NewManager(filepath.Join(directory, "cloud-node.json"), remote.URL)
	if err := manager.saveAccountCredential(accountCredential{
		Version: 1, ServerURL: remote.URL, AccessToken: "access-old", RefreshToken: "refresh-old",
		User: map[string]any{"id": "user-1"}, Profile: map[string]any{"display_name": "测试"}, UpdatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	_, err := manager.DoSocialRequest(context.Background(), http.MethodGet, "/v1/friends", nil)
	if !errors.Is(err, ErrAccountSessionExpired) {
		t.Fatalf("DoSocialRequest() error = %v, want ErrAccountSessionExpired", err)
	}
	if _, err := os.Stat(filepath.Join(directory, "cloud-account.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("过期会话的本地凭据未清理: %v", err)
	}
	status, err := manager.AccountStatus()
	if err != nil || status.LoggedIn {
		t.Fatalf("AccountStatus() = %#v, %v, want logged out", status, err)
	}
}

func TestRefreshRateLimitKeepsLocalAccount(t *testing.T) {
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/auth/refresh" {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":{"code":"rate_limited"}}`))
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer remote.Close()

	directory := t.TempDir()
	manager := NewManager(filepath.Join(directory, "cloud-node.json"), remote.URL)
	if err := manager.saveAccountCredential(accountCredential{
		Version: 1, ServerURL: remote.URL, AccessToken: "access-old", RefreshToken: "refresh-old",
		User: map[string]any{"id": "user-1"}, Profile: map[string]any{"display_name": "测试"}, UpdatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	_, err := manager.DoSocialRequest(context.Background(), http.MethodGet, "/v1/friends", nil)
	if !errors.Is(err, ErrRemoteRejected) || errors.Is(err, ErrAccountSessionExpired) {
		t.Fatalf("DoSocialRequest() error = %v, want ErrRemoteRejected", err)
	}
	if _, err := os.Stat(filepath.Join(directory, "cloud-account.json")); err != nil {
		t.Fatalf("限流时不应清理本地凭据: %v", err)
	}
}

func containsTokenMaterial(body []byte) bool {
	text := string(body)
	return strings.Contains(text, "access-old") || strings.Contains(text, "refresh-old")
}
