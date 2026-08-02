package tools

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
	"nocode_go/internal/websearch"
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

func TestWebSearchToolRequiresConfiguredProvider(t *testing.T) {
	result, err := WebSearchTool{}.Execute(context.Background(), Execution{
		Call:  domain.ToolCall{ID: "call-web-search", Name: "web_search", Arguments: map[string]any{"query": "OpenAI"}},
		Store: store.NewMemoryStore(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.IsError || result.Content != "请先在“设置 → 公司网络 → 联网搜索”中配置搜索服务。" {
		t.Fatalf("result = %#v", result)
	}
}

func TestRenderSearchResults(t *testing.T) {
	content := renderSearchResults([]websearch.Result{{Title: "示例", URL: "https://example.com", Snippet: "摘要"}})
	if content != "1. 示例\n   URL: https://example.com\n   摘要: 摘要" {
		t.Fatalf("content = %q", content)
	}
	if got := renderSearchResults(nil); got != "没有找到匹配的网页结果。" {
		t.Fatalf("empty content = %q", got)
	}
}

func TestChairmanTodoToolsShareStoreState(t *testing.T) {
	memStore := store.NewMemoryStore()
	ctx := context.Background()
	createResult, err := ChairmanTodoCreateTool{}.Execute(ctx, Execution{
		Store: memStore,
		Call: domain.ToolCall{
			ID:   "call-create-chairman-todo",
			Name: "chairman_todo_create",
			Arguments: map[string]any{
				"title":                "确认发布窗口",
				"detail":               "研发团队等待董事长确认发布时间",
				"priority":             "urgent",
				"assignee_employee_id": "005",
				"tags":                 []any{"发布", "决策"},
			},
		},
		AgentConfig: domain.AgentConfig{ID: "agent-005"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if createResult.IsError || !strings.Contains(createResult.Content, "已加入董事长待办") {
		t.Fatalf("create result = %#v", createResult)
	}
	todos, err := memStore.ListChairmanTodos(ctx, domain.ChairmanTodoFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(todos) != 1 {
		t.Fatalf("todos = %#v", todos)
	}

	updateResult, err := ChairmanTodoUpdateTool{}.Execute(ctx, Execution{
		Store: memStore,
		Call: domain.ToolCall{
			ID:   "call-update-chairman-todo",
			Name: "chairman_todo_update",
			Arguments: map[string]any{
				"id":     string(todos[0].ID),
				"status": "completed",
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if updateResult.IsError || !strings.Contains(updateResult.Content, "已更新董事长待办") {
		t.Fatalf("update result = %#v", updateResult)
	}

	listResult, err := ChairmanTodoListTool{}.Execute(ctx, Execution{
		Store: memStore,
		Call:  domain.ToolCall{ID: "call-list-chairman-todo", Name: "chairman_todo_list", Arguments: map[string]any{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if listResult.IsError || !strings.Contains(listResult.Content, "确认发布窗口") || !strings.Contains(listResult.Content, "completed") {
		t.Fatalf("list result = %#v", listResult)
	}

	archiveResult, err := ChairmanTodoArchiveTool{}.Execute(ctx, Execution{
		Store: memStore,
		Call: domain.ToolCall{
			ID:        "call-archive-chairman-todo",
			Name:      "chairman_todo_archive",
			Arguments: map[string]any{"id": string(todos[0].ID)},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if archiveResult.IsError || !strings.Contains(archiveResult.Content, "已归档董事长待办") {
		t.Fatalf("archive result = %#v", archiveResult)
	}
	visible, err := memStore.ListChairmanTodos(ctx, domain.ChairmanTodoFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if len(visible) != 0 {
		t.Fatalf("archived todo should be hidden by default: %#v", visible)
	}
}

func TestBuiltinsIncludeChairmanTodoTools(t *testing.T) {
	registry := NewStaticRegistry(Builtins()...)
	for _, name := range []string{"chairman_todo_list", "chairman_todo_create", "chairman_todo_update", "chairman_todo_archive"} {
		if _, ok := registry.Get(name); !ok {
			t.Fatalf("expected builtin chairman todo tool %q", name)
		}
	}
}
