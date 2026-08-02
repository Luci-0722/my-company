package websearch

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"nocode_go/internal/domain"
)

func TestBraveProviderSearchNormalizesResults(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("method = %s", r.Method)
		}
		if got := r.Header.Get("X-Subscription-Token"); got != "brave-test" {
			t.Fatalf("subscription token = %q", got)
		}
		if got := r.Header.Get("Accept"); got != "application/json" {
			t.Fatalf("accept = %q", got)
		}
		if r.URL.Query().Get("q") != "中文搜索" || r.URL.Query().Get("count") != "3" {
			t.Fatalf("query = %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"web":{"results":[{"title":" 结果一 ","url":"https://example.com/one","description":" 摘要一 ","page_age":"2026-08-01"},{"title":"","url":"https://example.com/invalid","description":"忽略"}]}}`))
	}))
	defer server.Close()

	provider := NewBraveProvider("brave-test", domain.ProxySettings{})
	provider.endpoint = server.URL
	results, err := provider.Search(context.Background(), Request{Query: "中文搜索", MaxResults: 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Title != "结果一" || results[0].Snippet != "摘要一" || results[0].PublishedAt != "2026-08-01" {
		t.Fatalf("results = %#v", results)
	}
}

func TestBraveProviderReturnsEmptyResults(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"web":{"results":[]}}`))
	}))
	defer server.Close()
	provider := NewBraveProvider("brave-test", domain.ProxySettings{})
	provider.endpoint = server.URL
	results, err := provider.Search(context.Background(), Request{Query: "test"})
	if err != nil || len(results) != 0 {
		t.Fatalf("results = %#v, err = %v", results, err)
	}
}

func TestBraveProviderMapsHTTPFailures(t *testing.T) {
	tests := []struct {
		status int
		code   ErrorCode
	}{
		{status: http.StatusUnauthorized, code: ErrorUnauthorized},
		{status: http.StatusForbidden, code: ErrorUnauthorized},
		{status: http.StatusTooManyRequests, code: ErrorRateLimited},
		{status: http.StatusInternalServerError, code: ErrorUnavailable},
	}
	for _, test := range tests {
		t.Run(http.StatusText(test.status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(test.status)
			}))
			defer server.Close()
			provider := NewBraveProvider("brave-test", domain.ProxySettings{})
			provider.endpoint = server.URL
			_, err := provider.Search(context.Background(), Request{Query: "test"})
			var searchErr *Error
			if !errors.As(err, &searchErr) || searchErr.Code != test.code {
				t.Fatalf("err = %#v", err)
			}
		})
	}
}

func TestBraveProviderRejectsInvalidJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`not-json`))
	}))
	defer server.Close()
	provider := NewBraveProvider("brave-test", domain.ProxySettings{})
	provider.endpoint = server.URL
	_, err := provider.Search(context.Background(), Request{Query: "test"})
	var searchErr *Error
	if !errors.As(err, &searchErr) || searchErr.Code != ErrorInvalidReply {
		t.Fatalf("err = %#v", err)
	}
}
