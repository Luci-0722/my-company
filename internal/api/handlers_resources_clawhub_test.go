package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFetchClawhubSkillsRetriesTrendingWithoutSuspiciousFilterWhenEmpty(t *testing.T) {
	requests := 0
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/skills" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		requests++
		if r.URL.Query().Get("nonSuspiciousOnly") == "true" {
			writeJSON(w, http.StatusOK, map[string]any{"items": []map[string]any{}})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"items": []map[string]any{
				{
					"slug":        "sonoscli",
					"displayName": "Sonoscli",
					"summary":     "Control Sonos speakers.",
					"tags":        map[string]any{"latest": "1.0.0"},
					"stats":       map[string]any{"downloads": 84426, "installsAllTime": 2782, "installsCurrent": 2654, "stars": 55},
				},
			},
		})
	}))
	defer apiServer.Close()
	withClawhubResourceTestAPI(t, apiServer)

	items, err := fetchClawhubSkills(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if requests != 2 {
		t.Fatalf("requests = %d", requests)
	}
	if len(items) != 1 || items[0].Slug != "sonoscli" {
		t.Fatalf("items = %#v", items)
	}
}

func withClawhubResourceTestAPI(t *testing.T, server *httptest.Server) {
	t.Helper()
	oldBaseURL := clawhubAPIBaseURL
	oldClient := clawhubHTTPClient
	clawhubAPIBaseURL = server.URL
	clawhubHTTPClient = server.Client()
	t.Cleanup(func() {
		clawhubAPIBaseURL = oldBaseURL
		clawhubHTTPClient = oldClient
	})
}
