package cloudnode

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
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

func containsTokenMaterial(body []byte) bool {
	text := string(body)
	return strings.Contains(text, "access-old") || strings.Contains(text, "refresh-old")
}
