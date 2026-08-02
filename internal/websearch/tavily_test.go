package websearch

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"nocode_go/internal/domain"
)

func TestTavilyProviderSearchNormalizesResults(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s", r.Method)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer tvly-test" {
			t.Fatalf("authorization = %q", got)
		}
		var request tavilySearchRequest
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatal(err)
		}
		if request.Query != "中文搜索" || request.SearchDepth != "basic" || request.MaxResults != 3 {
			t.Fatalf("request = %#v", request)
		}
		if request.IncludeAnswer || request.IncludeRawContent {
			t.Fatalf("不应请求供应商生成答案或返回整页正文: %#v", request)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"results":[{"title":" 结果一 ","url":"https://example.com/one","content":" 摘要一 "},{"title":"","url":"https://example.com/invalid","content":"忽略"}]}`))
	}))
	defer server.Close()

	provider := NewTavilyProvider("tvly-test", domain.ProxySettings{})
	provider.endpoint = server.URL
	results, err := provider.Search(context.Background(), Request{Query: "中文搜索", MaxResults: 3, SearchDepth: "unexpected"})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Title != "结果一" || results[0].Snippet != "摘要一" {
		t.Fatalf("results = %#v", results)
	}
}

func TestTavilyProviderMapsHTTPFailures(t *testing.T) {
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
			provider := NewTavilyProvider("tvly-test", domain.ProxySettings{})
			provider.endpoint = server.URL
			_, err := provider.Search(context.Background(), Request{Query: "test"})
			var searchErr *Error
			if !errors.As(err, &searchErr) || searchErr.Code != test.code {
				t.Fatalf("err = %#v", err)
			}
		})
	}
}

func TestTavilyProviderRejectsInvalidJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`not-json`))
	}))
	defer server.Close()
	provider := NewTavilyProvider("tvly-test", domain.ProxySettings{})
	provider.endpoint = server.URL
	_, err := provider.Search(context.Background(), Request{Query: "test"})
	var searchErr *Error
	if !errors.As(err, &searchErr) || searchErr.Code != ErrorInvalidReply {
		t.Fatalf("err = %#v", err)
	}
}

func TestNewProviderRequiresAPIKey(t *testing.T) {
	_, err := NewProvider(domain.WebSearchSettings{
		Provider:  "tavily",
		Providers: map[string]domain.WebSearchProviderSettings{"tavily": {}},
	}, domain.ProxySettings{})
	var searchErr *Error
	if !errors.As(err, &searchErr) || searchErr.Code != ErrorNotConfigured {
		t.Fatalf("err = %#v", err)
	}
	if got := UserMessage(err); got != "请先在“设置 → 公司网络 → 联网搜索”中配置搜索服务。" {
		t.Fatalf("message = %q", got)
	}
}

func TestNewProviderSelectsIndependentConfiguration(t *testing.T) {
	settings := domain.WebSearchSettings{
		Provider: "brave",
		Providers: map[string]domain.WebSearchProviderSettings{
			"tavily": {APIKey: "tvly-test"},
			"brave":  {APIKey: "brave-test"},
		},
	}
	provider, err := NewProvider(settings, domain.ProxySettings{})
	if err != nil {
		t.Fatal(err)
	}
	brave, ok := provider.(*BraveProvider)
	if !ok || brave.apiKey != "brave-test" {
		t.Fatalf("provider = %#v", provider)
	}
}
