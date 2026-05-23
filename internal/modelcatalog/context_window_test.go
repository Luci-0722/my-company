package modelcatalog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLookupContextWindowUsesModelsDevLimit(t *testing.T) {
	oldURL := modelsDevAPIURL
	oldCache := modelsDevCache
	t.Cleanup(func() {
		modelsDevAPIURL = oldURL
		modelsDevCache = oldCache
	})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{
			"deepseek": {
				"models": {
					"deepseek-chat": {
						"id": "deepseek-chat",
						"limit": { "context": 64000 }
					}
				}
			}
		}`))
	}))
	t.Cleanup(server.Close)
	modelsDevAPIURL = server.URL
	modelsDevCache = nil

	got, ok, err := LookupContextWindow(context.Background(), server.Client(), "custom/deepseek-chat")
	if err != nil {
		t.Fatal(err)
	}
	if !ok || got != 64000 {
		t.Fatalf("context window = %d, %v", got, ok)
	}
}

func TestLookupContextWindowMatchesProviderQualifiedID(t *testing.T) {
	oldURL := modelsDevAPIURL
	oldCache := modelsDevCache
	t.Cleanup(func() {
		modelsDevAPIURL = oldURL
		modelsDevCache = oldCache
	})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{
			"openrouter": {
				"models": {
					"anthropic/claude-sonnet-4-5": {
						"id": "anthropic/claude-sonnet-4-5",
						"limit": { "context": 200000 }
					}
				}
			}
		}`))
	}))
	t.Cleanup(server.Close)
	modelsDevAPIURL = server.URL
	modelsDevCache = nil

	got, ok, err := LookupContextWindow(context.Background(), server.Client(), "openrouter/anthropic/claude-sonnet-4-5")
	if err != nil {
		t.Fatal(err)
	}
	if !ok || got != 200000 {
		t.Fatalf("context window = %d, %v", got, ok)
	}
}
