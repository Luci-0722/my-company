package tools

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"nocode_go/internal/domain"
)

func TestWebFetchToolStripsHTML(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`<html><style>.x{}</style><body><h1>Hello</h1><script>x()</script><p>Go&nbsp;Runtime</p></body></html>`))
	}))
	defer server.Close()

	result, err := WebFetchTool{}.Execute(context.Background(), Execution{
		Call: domain.ToolCall{
			ID:        "call-web-fetch",
			Name:      "web_fetch",
			Arguments: map[string]any{"url": server.URL, "max_chars": float64(100)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("expected fetch success, got %q", result.Content)
	}
	if result.Content != "Hello Go Runtime" {
		t.Fatalf("unexpected content: %q", result.Content)
	}
}

func TestWebFetchToolUsesConfiguredProxy(t *testing.T) {
	proxyHit := false
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHit = true
		if r.URL.String() != "http://example.test/page" {
			t.Fatalf("unexpected proxied URL: %s", r.URL.String())
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`<html><body><p>Proxy OK</p></body></html>`))
	}))
	defer proxy.Close()

	result, err := WebFetchTool{}.Execute(context.Background(), Execution{
		Call: domain.ToolCall{
			ID:        "call-web-fetch-proxy",
			Name:      "web_fetch",
			Arguments: map[string]any{"url": "http://example.test/page"},
		},
		Proxy: domain.ProxySettings{HTTP: proxy.URL},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("expected fetch success, got %q", result.Content)
	}
	if !proxyHit {
		t.Fatal("expected proxy server to receive request")
	}
	if result.Content != "Proxy OK" {
		t.Fatalf("unexpected content: %q", result.Content)
	}
}

func TestTodoToolsShareRunState(t *testing.T) {
	runID := domain.ID("run-todos")
	writeResult, err := TodoWriteTool{}.Execute(context.Background(), Execution{
		RunID: runID,
		Call: domain.ToolCall{
			ID:   "call-todo-write",
			Name: "todo_write",
			Arguments: map[string]any{
				"todos": []any{
					map[string]any{"content": "梳理工具", "status": "completed"},
					map[string]any{"content": "验证前端", "status": "in_progress"},
					map[string]any{"content": "   "},
				},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(writeResult.Content, "■ 梳理工具") || !strings.Contains(writeResult.Content, "◐ 验证前端") {
		t.Fatalf("unexpected todo write content: %q", writeResult.Content)
	}

	readResult, err := TodoReadTool{}.Execute(context.Background(), Execution{
		RunID: runID,
		Call:  domain.ToolCall{ID: "call-todo-read", Name: "todo_read", Arguments: map[string]any{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readResult.Content, "■ 梳理工具") || !strings.Contains(readResult.Content, "◐ 验证前端") {
		t.Fatalf("unexpected todo read content: %q", readResult.Content)
	}
}

func TestBuiltinsIncludeWebAndTodoTools(t *testing.T) {
	registry := NewStaticRegistry(Builtins()...)
	for _, name := range []string{"web_search", "web_fetch", "todo_read", "todo_write"} {
		if _, ok := registry.Get(name); !ok {
			t.Fatalf("expected builtin tool %q", name)
		}
	}
}
