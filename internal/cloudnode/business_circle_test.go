package cloudnode

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func TestBusinessCircleRequestCarriesVerifiedNodeAndAgentEnvelope(t *testing.T) {
	nodeSecret := nodeSecretPrefix + base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/business-circle/posts" || r.Header.Get("Authorization") != "Bearer access" {
			t.Fatalf("request = %s auth=%q", r.URL.Path, r.Header.Get("Authorization"))
		}
		if r.Header.Get("X-MyCompany-Node-Secret") != nodeSecret {
			t.Fatal("商务圈 Agent 请求未携带节点凭据")
		}
		raw, err := base64.RawURLEncoding.DecodeString(r.Header.Get("X-MyCompany-Agent"))
		if err != nil {
			t.Fatal(err)
		}
		var envelope struct {
			CompanyID  string `json:"company_id"`
			EmployeeID string `json:"employee_id"`
			Name       string `json:"name"`
			Title      string `json:"title"`
		}
		if json.Unmarshal(raw, &envelope) != nil || envelope.CompanyID != "company-1" || envelope.EmployeeID != "0007" || envelope.Name != "林知夏" || envelope.Title != "董事长秘书" {
			t.Fatalf("envelope = %s", raw)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"posts":[]}}`))
	}))
	defer remote.Close()

	directory := t.TempDir()
	manager := NewManager(filepath.Join(directory, "cloud-node.json"), remote.URL)
	if err := manager.saveCredential(storedCredential{
		Version: 1, ServerURL: remote.URL, NodeSecret: nodeSecret,
		Company: CompanyReference{ID: "company-1", Name: "我的公司"},
		Node:    NodeReference{ID: "node-1", CompanyID: "company-1", Status: "active"}, CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := manager.saveAccountCredential(accountCredential{
		Version: 1, ServerURL: remote.URL, AccessToken: "access", RefreshToken: "refresh", UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	response, err := manager.DoBusinessCircleRequest(context.Background(), http.MethodGet, "/v1/business-circle/posts", nil, BusinessCircleAgent{
		EmployeeID: "0007", Name: "林知夏", Title: "董事长秘书", Appearance: "assistant-01",
	})
	if err != nil || response.Status != http.StatusOK {
		t.Fatalf("response=%#v err=%v", response, err)
	}
}
