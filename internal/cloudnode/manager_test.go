package cloudnode

import (
	"context"
	"crypto/sha256"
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

func TestManagerCompletesBindingWithoutExposingSecrets(t *testing.T) {
	now := time.Date(2026, 7, 16, 12, 0, 0, 0, time.UTC)
	bindingID := "11111111-1111-1111-1111-111111111111"
	deviceCode := deviceCodePrefix + base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	var credentialHash string
	var verifiedNodeSecret string

	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/node-bindings":
			var request remoteCreateBindingRequest
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
				t.Fatalf("decode create binding: %v", err)
			}
			credentialHash = request.CredentialHash
			if request.CompanyName != "我的公司" {
				t.Fatalf("company name = %q", request.CompanyName)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
				"binding_id":    bindingID,
				"pairing_code":  "ABCD-EFGH",
				"device_code":   deviceCode,
				"expires_at":    now.Add(10 * time.Minute),
				"poll_interval": 3,
			}})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/node-bindings/"+bindingID+"/status":
			var request map[string]string
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || request["device_code"] != deviceCode {
				t.Fatalf("unexpected status request: %#v err=%v", request, err)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
				"status":  "confirmed",
				"company": map[string]any{"id": "company-1", "name": "我的公司"},
				"node": map[string]any{
					"id": "node-1", "company_id": "company-1", "display_name": "MacBook Pro",
					"platform": "darwin-arm64", "app_version": "", "status": "active",
				},
			}})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/node/me":
			verifiedNodeSecret = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
				"node": map[string]any{
					"id": "node-1", "company_id": "company-1", "display_name": "MacBook Pro",
					"platform": "darwin-arm64", "app_version": "", "status": "active",
				},
			}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer remote.Close()

	credentialPath := filepath.Join(t.TempDir(), "cloud-node.json")
	manager := NewManager(credentialPath, remote.URL)
	manager.now = func() time.Time { return now }

	pending, err := manager.StartBinding(context.Background(), "我的公司", "MacBook Pro", "darwin-arm64", "")
	if err != nil {
		t.Fatalf("StartBinding() error = %v", err)
	}
	if pending.Status != "pending" || !strings.HasPrefix(pending.QRURL, "data:image/png;base64,") {
		t.Fatalf("pending status = %#v", pending)
	}
	var payload devicePairingPayload
	if err := json.Unmarshal([]byte(pending.PairingPayload), &payload); err != nil {
		t.Fatalf("decode pairing payload: %v", err)
	}
	if payload.Type != devicePairingPayloadType || payload.Version != 1 || payload.ServerURL != remote.URL || payload.PairingCode != "ABCD-EFGH" {
		t.Fatalf("pairing payload = %#v", payload)
	}
	serialized, err := json.Marshal(pending)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(serialized), nodeSecretPrefix) || strings.Contains(string(serialized), deviceCodePrefix) {
		t.Fatalf("public status leaked a secret")
	}

	connected, err := manager.PollBinding(context.Background())
	if err != nil {
		t.Fatalf("PollBinding() error = %v", err)
	}
	if connected.Status != "connected" || connected.Company == nil || connected.Company.ID != "company-1" {
		t.Fatalf("connected status = %#v", connected)
	}
	if !validToken(verifiedNodeSecret, nodeSecretPrefix) {
		t.Fatal("node verification did not receive a valid node secret")
	}
	digest := sha256.Sum256([]byte(verifiedNodeSecret))
	if credentialHash != base64.RawURLEncoding.EncodeToString(digest[:]) {
		t.Fatal("binding credential hash does not match the generated node secret")
	}

	info, err := os.Stat(credentialPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("credential mode = %o, want 600", info.Mode().Perm())
	}
	reloaded := NewManager(credentialPath, "")
	status, err := reloaded.CurrentStatus()
	if err != nil {
		t.Fatalf("reloaded CurrentStatus() error = %v", err)
	}
	if status.Status != "connected" || status.PairingPayload != "" || status.QRURL != "" {
		t.Fatalf("reloaded status = %#v", status)
	}
}

func TestManagerReconnectsOriginalPhoneWithExistingNode(t *testing.T) {
	now := time.Date(2026, 8, 30, 12, 0, 0, 0, time.UTC)
	createdAt := now.Add(-30 * 24 * time.Hour)
	bindingID := "22222222-2222-2222-2222-222222222222"
	deviceCode := deviceCodePrefix + base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	nodeSecret := nodeSecretPrefix + base64.RawURLEncoding.EncodeToString(bytesOf(7, 32))
	createRequests := 0

	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/node/device-reconnect-pairings":
			createRequests++
			if r.Header.Get("Authorization") != "Bearer "+nodeSecret {
				t.Fatalf("authorization = %q", r.Header.Get("Authorization"))
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
				"binding_id":    bindingID,
				"pairing_code":  "WXYZ-2345",
				"device_code":   deviceCode,
				"expires_at":    now.Add(10 * time.Minute),
				"poll_interval": 2,
			}})
		case r.Method == http.MethodPost && r.URL.Path == "/v1/node-bindings/"+bindingID+"/status":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
				"status":  "confirmed",
				"company": map[string]any{"id": "company-1", "name": "世界"},
				"node": map[string]any{
					"id": "node-1", "company_id": "company-1", "display_name": "Luci 的 Mac",
					"platform": "darwin-arm64", "app_version": "0.1.0", "status": "active",
				},
			}})
		case r.Method == http.MethodGet && r.URL.Path == "/v1/node/me":
			if r.Header.Get("Authorization") != "Bearer "+nodeSecret {
				t.Fatalf("node verification authorization = %q", r.Header.Get("Authorization"))
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
				"node": map[string]any{
					"id": "node-1", "company_id": "company-1", "display_name": "Luci 的 Mac",
					"platform": "darwin-arm64", "app_version": "0.1.0", "status": "active",
				},
			}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer remote.Close()

	credentialPath := filepath.Join(t.TempDir(), "cloud-node.json")
	manager := NewManager(credentialPath, "")
	manager.now = func() time.Time { return now }
	if err := manager.saveCredential(storedCredential{
		Version:    1,
		ServerURL:  remote.URL,
		NodeSecret: nodeSecret,
		Company:    CompanyReference{ID: "company-1", Name: "世界"},
		Node:       NodeReference{ID: "node-1", CompanyID: "company-1", DisplayName: "Luci 的 Mac", Platform: "darwin-arm64", AppVersion: "0.1.0", Status: "active"},
		CreatedAt:  createdAt,
	}); err != nil {
		t.Fatal(err)
	}
	manager.setRelayOnline(true)

	pending, err := manager.StartDeviceReconnect(context.Background())
	if err != nil {
		t.Fatalf("StartDeviceReconnect() error = %v", err)
	}
	if pending.Status != "pending" || !strings.Contains(pending.Message, "原来的手机") || !strings.HasPrefix(pending.QRURL, "data:image/png;base64,") {
		t.Fatalf("pending = %#v", pending)
	}
	var payload devicePairingPayload
	if err := json.Unmarshal([]byte(pending.PairingPayload), &payload); err != nil || payload.Version != 1 || payload.PairingCode != "WXYZ-2345" || payload.ServerURL != remote.URL {
		t.Fatalf("payload = %#v err=%v", payload, err)
	}
	if _, err := manager.StartDeviceReconnect(context.Background()); err != nil || createRequests != 1 {
		t.Fatalf("repeated reconnect err=%v requests=%d", err, createRequests)
	}

	connected, err := manager.PollBinding(context.Background())
	if err != nil {
		t.Fatalf("PollBinding() error = %v", err)
	}
	if connected.Status != "connected" || !connected.Online || connected.Company == nil || connected.Company.ID != "company-1" || connected.Node == nil || connected.Node.ID != "node-1" {
		t.Fatalf("connected = %#v", connected)
	}
	saved, err := manager.loadCredential()
	if err != nil {
		t.Fatal(err)
	}
	if saved.NodeSecret != nodeSecret || !saved.CreatedAt.Equal(createdAt) {
		t.Fatalf("saved credential changed identity: %#v", saved)
	}
}

func TestManagerReconnectRequiresExistingNode(t *testing.T) {
	manager := NewManager(filepath.Join(t.TempDir(), "cloud-node.json"), "https://cloud.example.test")
	if _, err := manager.StartDeviceReconnect(context.Background()); !errors.Is(err, ErrNotConnected) {
		t.Fatalf("StartDeviceReconnect() error = %v", err)
	}
}

func bytesOf(value byte, count int) []byte {
	result := make([]byte, count)
	for index := range result {
		result[index] = value
	}
	return result
}

func TestManagerRejectsPublicPlainHTTPServer(t *testing.T) {
	manager := NewManager(filepath.Join(t.TempDir(), "cloud-node.json"), "http://example.com")
	_, err := manager.StartBinding(context.Background(), "我的公司", "Mac", "darwin-arm64", "")
	if err != ErrInvalidServerURL {
		t.Fatalf("StartBinding() error = %v", err)
	}
}

func TestManagerRejectsEmptyCompanyName(t *testing.T) {
	manager := NewManager(filepath.Join(t.TempDir(), "cloud-node.json"), "http://localhost:8080")
	_, err := manager.StartBinding(context.Background(), " ", "Mac", "darwin-arm64", "")
	if err != ErrInvalidCompanyName {
		t.Fatalf("StartBinding() error = %v", err)
	}
}

func TestManagerRejectsUnsafeCredentialPermissions(t *testing.T) {
	credentialPath := filepath.Join(t.TempDir(), "cloud-node.json")
	if err := os.WriteFile(credentialPath, []byte(`{"version":1}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(credentialPath, 0o644); err != nil {
		t.Fatal(err)
	}
	manager := NewManager(credentialPath, "")
	if _, err := manager.CurrentStatus(); !strings.Contains(err.Error(), ErrCredentialStorage.Error()) {
		t.Fatalf("CurrentStatus() error = %v", err)
	}
}
