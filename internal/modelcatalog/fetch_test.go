package modelcatalog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNormalizeBaseURL(t *testing.T) {
	if got := NormalizeBaseURL("https://api.example.test/chat/completions"); got != "https://api.example.test/v1" {
		t.Fatalf("NormalizeBaseURL() = %q", got)
	}
	if got := NormalizeBaseURL("https://api.example.test"); got != "https://api.example.test/v1" {
		t.Fatalf("NormalizeBaseURL() = %q", got)
	}
}

func TestFetchOptionsOllamaCompatible(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "" {
			t.Fatalf("Authorization = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"models":[{"name":"demo-model"}]}`))
	}))
	defer server.Close()

	models, err := FetchOptions(context.Background(), server.Client(), "ollama", server.URL, "")
	if err != nil {
		t.Fatalf("FetchOptions() error = %v", err)
	}
	if len(models) != 1 {
		t.Fatalf("models length = %d", len(models))
	}
	if models[0].ID != "demo-model" || models[0].DisplayName != "demo-model" {
		t.Fatalf("model = %#v", models[0])
	}
}
