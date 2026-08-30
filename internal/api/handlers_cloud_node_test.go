package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"nocode_go/internal/cloudnode"
)

func TestCloudNodeBindingStatusStartsDisconnected(t *testing.T) {
	server := newTestServer()
	server.SetCloudNodeManager(cloudnode.NewManager(filepath.Join(t.TempDir(), "cloud-node.json"), "https://cloud.example.test"))
	request := httptest.NewRequest(http.MethodGet, "/api/cloud/node-binding", nil)
	response := httptest.NewRecorder()

	server.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), `"status":"disconnected"`) || !strings.Contains(response.Body.String(), `"serverUrl":"https://cloud.example.test"`) {
		t.Fatalf("response = %d %s", response.Code, response.Body.String())
	}
}

func TestCloudNodeBindingRejectsInvalidCloudConfigWithoutLeakingDetails(t *testing.T) {
	server := newTestServer()
	server.SetCloudNodeManager(cloudnode.NewManager(filepath.Join(t.TempDir(), "cloud-node.json"), "http://public.example.test"))
	request := httptest.NewRequest(http.MethodPost, "/api/cloud/node-binding", strings.NewReader(`{"companyName":"我的公司"}`))
	request = request.WithContext(context.Background())
	response := httptest.NewRecorder()

	server.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("response = %d %s", response.Code, response.Body.String())
	}
	if strings.Contains(response.Body.String(), "cloud-node.json") || strings.Contains(response.Body.String(), "public.example.test") || strings.Contains(response.Body.String(), "Server") {
		t.Fatalf("response leaked internal details: %s", response.Body.String())
	}
}

func TestCloudNodeBindingRequiresCompanyName(t *testing.T) {
	server := newTestServer()
	server.SetCloudNodeManager(cloudnode.NewManager(filepath.Join(t.TempDir(), "cloud-node.json"), "http://localhost:8080"))
	request := httptest.NewRequest(http.MethodPost, "/api/cloud/node-binding", strings.NewReader(`{"companyName":" "}`))
	response := httptest.NewRecorder()

	server.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), "请先设置公司名称") {
		t.Fatalf("response = %d %s", response.Code, response.Body.String())
	}
}

func TestCloudNodeDeviceReconnectRequiresExistingNode(t *testing.T) {
	server := newTestServer()
	server.SetCloudNodeManager(cloudnode.NewManager(filepath.Join(t.TempDir(), "cloud-node.json"), "https://cloud.example.test"))
	request := httptest.NewRequest(http.MethodPost, "/api/cloud/node-binding/device-reconnect", nil)
	response := httptest.NewRecorder()

	server.Routes().ServeHTTP(response, request)

	if response.Code != http.StatusConflict || !strings.Contains(response.Body.String(), "请先连接云端公司") {
		t.Fatalf("response = %d %s", response.Code, response.Body.String())
	}
}
