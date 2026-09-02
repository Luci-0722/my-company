package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/tools"
)

func TestParseToolCallResultSupportsStructuredContentAndImages(t *testing.T) {
	raw := json.RawMessage(`{
		"content":[
			{"type":"text","text":"操作完成"},
			{"type":"image","mimeType":"image/png","data":"aW1hZ2U="}
		],
		"structuredContent":{"width":1440,"height":900}
	}`)
	result, err := parseToolCallResult(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Text, "操作完成") || !strings.Contains(result.Text, `"width": 1440`) {
		t.Fatalf("文本或结构化结果丢失: %q", result.Text)
	}
	if len(result.Images) != 1 || result.Images[0].ImageURL != "data:image/png;base64,aW1hZ2U=" {
		t.Fatalf("图片结果错误: %#v", result.Images)
	}
}

func TestLoadToolsSkipsDisabledServers(t *testing.T) {
	loaded, err := LoadTools(context.Background(), domain.McpSettings{Servers: []domain.McpServerSettings{{
		Name: "disabled", Command: "/path/that/must/not/start", Enabled: false,
	}}})
	if err != nil {
		t.Fatalf("LoadTools() error = %v", err)
	}
	if len(loaded) != 0 {
		t.Fatalf("disabled server tools = %#v", loaded)
	}
}

func TestLoadToolsAndCallStdioServer(t *testing.T) {
	command := os.Args[0]
	args := []string{"-test.run=TestMCPHelperProcess", "--"}
	settings := domain.McpSettings{Servers: []domain.McpServerSettings{{
		Name:           "local",
		Command:        command,
		Args:           args,
		Enabled:        true,
		PermissionMode: "none",
		Env:            []domain.McpEnvItem{{Name: "GO_WANT_HELPER_PROCESS", Value: "1"}},
	}}}

	loaded, err := LoadTools(context.Background(), settings)
	if err != nil {
		t.Fatalf("LoadTools() error = %v", err)
	}
	if len(loaded) != 1 {
		t.Fatalf("tools length = %d", len(loaded))
	}
	tool := loaded[0].(Tool)
	stdio := tool.client.(*stdioClient)
	t.Cleanup(stdio.close)
	spec := loaded[0].Spec()
	if spec.Name != "local__echo" {
		t.Fatalf("tool name = %q", spec.Name)
	}
	if spec.PermissionMode != tools.PermissionNone {
		t.Fatalf("permission mode = %q", spec.PermissionMode)
	}
	if spec.Source != tools.ToolSourceMCP || !spec.CompanyWide || spec.CompanyScope != "local" {
		t.Fatalf("MCP metadata = source:%q wide:%v scope:%q", spec.Source, spec.CompanyWide, spec.CompanyScope)
	}
	result, err := loaded[0].Execute(context.Background(), tools.Execution{
		Call: domain.ToolCall{
			ID:        "tool-1",
			Name:      spec.Name,
			Arguments: map[string]any{"text": "hello"},
		},
		RunID:        "run-1",
		Conversation: domain.Conversation{ID: "conversation-1"},
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result.Content != "echo: hello" {
		t.Fatalf("content = %q", result.Content)
	}
	metadataResult, err := loaded[0].Execute(context.Background(), tools.Execution{
		Call: domain.ToolCall{
			ID: "tool-meta", Name: spec.Name, Arguments: map[string]any{"return_meta": true},
		},
		RunID:        "run-meta",
		Conversation: domain.Conversation{ID: "conversation-meta"},
	})
	if err != nil {
		t.Fatalf("metadata Execute() error = %v", err)
	}
	if metadataResult.Content != "meta: run-meta/conversation-meta" {
		t.Fatalf("tools/call 没有传递 NoCode 轮次元数据: %q", metadataResult.Content)
	}
	for call, want := range []string{"session-call: 1", "session-call: 2"} {
		result, err := loaded[0].Execute(context.Background(), tools.Execution{
			Call: domain.ToolCall{
				ID:        domain.ID(fmt.Sprintf("stateful-%d", call)),
				Name:      spec.Name,
				Arguments: map[string]any{"stateful": true},
			},
		})
		if err != nil {
			t.Fatalf("stateful Execute() error = %v", err)
		}
		if result.Content != want {
			t.Fatalf("stdio MCP 没有复用同一进程: got %q want %q", result.Content, want)
		}
	}
	stdio.mu.Lock()
	stdio.idleTimeout = 10 * time.Millisecond
	stdio.resetIdleTimerLocked()
	stdio.mu.Unlock()
	time.Sleep(30 * time.Millisecond)
	restarted, err := loaded[0].Execute(context.Background(), tools.Execution{
		Call: domain.ToolCall{ID: "stateful-restarted", Name: spec.Name, Arguments: map[string]any{"stateful": true}},
	})
	if err != nil {
		t.Fatalf("idle restart Execute() error = %v", err)
	}
	if restarted.Content != "session-call: 1" {
		t.Fatalf("空闲后没有创建新 MCP 会话: %q", restarted.Content)
	}
}

func TestLoadToolsAndCallHTTPServer(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-Test"); got != "ok" {
			t.Fatalf("X-Test = %q", got)
		}
		var request struct {
			ID     int64           `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatalf("Decode() error = %v", err)
		}
		var result any
		switch request.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{}}
		case "tools/list":
			result = map[string]any{"tools": []map[string]any{{
				"name":        "sum",
				"description": "Sum values.",
				"inputSchema": map[string]any{"type": "object"},
			}}}
		case "tools/call":
			result = map[string]any{"content": []map[string]any{{"type": "text", "text": "42"}}}
		default:
			result = map[string]any{}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": request.ID, "result": result})
	}))
	defer server.Close()

	settings := domain.McpSettings{Servers: []domain.McpServerSettings{{
		Name:    "remote",
		Type:    "http",
		URL:     server.URL,
		Enabled: true,
		Headers: []domain.McpEnvItem{{Name: "X-Test", Value: "ok"}},
	}}}
	loaded, err := LoadTools(context.Background(), settings)
	if err != nil {
		t.Fatalf("LoadTools() error = %v", err)
	}
	if len(loaded) != 1 || loaded[0].Spec().Name != "remote__sum" {
		t.Fatalf("loaded tools = %#v", loaded)
	}
	result, err := loaded[0].Execute(context.Background(), tools.Execution{
		Call: domain.ToolCall{
			ID:        "tool-1",
			Name:      "remote__sum",
			Arguments: map[string]any{"a": 40, "b": 2},
		},
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result.Content != "42" {
		t.Fatalf("content = %q", result.Content)
	}
}

func TestLoadToolsAndCallSSEServer(t *testing.T) {
	messages := make(chan map[string]any, 8)
	var serverURL string
	mux := http.NewServeMux()
	mux.HandleFunc("/sse", func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("X-Test"); got != "ok" {
			t.Fatalf("X-Test = %q", got)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		flusher, ok := w.(http.Flusher)
		if !ok {
			t.Fatal("response writer cannot flush")
		}
		fmt.Fprintf(w, "event: endpoint\ndata: %s/message\n\n", serverURL)
		flusher.Flush()
		for {
			select {
			case <-r.Context().Done():
				return
			case message := <-messages:
				data, _ := json.Marshal(message)
				fmt.Fprintf(w, "event: message\ndata: %s\n\n", data)
				flusher.Flush()
			}
		}
	})
	mux.HandleFunc("/message", func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			ID     int64           `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Fatalf("Decode() error = %v", err)
		}
		var result any
		switch request.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{}}
		case "tools/list":
			result = map[string]any{"tools": []map[string]any{{
				"name":        "echo",
				"description": "Echo text.",
				"inputSchema": map[string]any{"type": "object"},
			}}}
		case "tools/call":
			result = map[string]any{"content": []map[string]any{{"type": "text", "text": "echo from sse"}}}
		default:
			result = map[string]any{}
		}
		messages <- map[string]any{"jsonrpc": "2.0", "id": request.ID, "result": result}
		w.WriteHeader(http.StatusAccepted)
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &httptest.Server{Listener: listener, Config: &http.Server{Handler: mux}}
	server.Start()
	defer server.Close()
	serverURL = server.URL

	settings := domain.McpSettings{Servers: []domain.McpServerSettings{{
		Name:    "events",
		Type:    "sse",
		URL:     server.URL + "/sse",
		Enabled: true,
		Headers: []domain.McpEnvItem{{Name: "X-Test", Value: "ok"}},
	}}}
	loaded, err := LoadTools(context.Background(), settings)
	if err != nil {
		t.Fatalf("LoadTools() error = %v", err)
	}
	if len(loaded) != 1 || loaded[0].Spec().Name != "events__echo" {
		t.Fatalf("loaded tools = %#v", loaded)
	}
	result, err := loaded[0].Execute(context.Background(), tools.Execution{
		Call: domain.ToolCall{
			ID:        "tool-1",
			Name:      "events__echo",
			Arguments: map[string]any{"text": "hello"},
		},
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if result.Content != "echo from sse" {
		t.Fatalf("content = %q", result.Content)
	}
}

func TestMCPHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}
	reader := bufio.NewReader(os.Stdin)
	statefulCalls := 0
	for {
		raw, err := readFrame(reader)
		if err != nil {
			os.Exit(0)
		}
		var request struct {
			ID     *int64          `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal(raw, &request); err != nil {
			os.Exit(2)
		}
		if request.ID == nil {
			continue
		}
		var result any
		switch request.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{}, "serverInfo": map[string]any{"name": "test"}}
		case "tools/list":
			result = map[string]any{"tools": []map[string]any{{
				"name":        "echo",
				"description": "Echo text.",
				"inputSchema": map[string]any{
					"type":       "object",
					"properties": map[string]any{"text": map[string]any{"type": "string"}},
				},
			}}}
		case "tools/call":
			var params struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
				Meta      struct {
					NoCode struct {
						RunID          string `json:"runId"`
						ConversationID string `json:"conversationId"`
					} `json:"nocode"`
				} `json:"_meta"`
			}
			_ = json.Unmarshal(request.Params, &params)
			text := "echo: " + strings.TrimSpace(fmt.Sprint(params.Arguments["text"]))
			if stateful, _ := params.Arguments["stateful"].(bool); stateful {
				statefulCalls++
				text = fmt.Sprintf("session-call: %d", statefulCalls)
			}
			if returnMeta, _ := params.Arguments["return_meta"].(bool); returnMeta {
				text = fmt.Sprintf("meta: %s/%s", params.Meta.NoCode.RunID, params.Meta.NoCode.ConversationID)
			}
			result = map[string]any{"content": []map[string]any{{"type": "text", "text": text}}}
		default:
			result = map[string]any{}
		}
		writeHelperResponse(*request.ID, result)
	}
}

func writeHelperResponse(id int64, result any) {
	payload, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
	fmt.Fprintf(os.Stdout, "%s\n", payload)
}

func TestCommandContextAvailable(t *testing.T) {
	if _, err := exec.LookPath(os.Args[0]); err != nil {
		t.Fatalf("test binary missing: %v", err)
	}
}

func TestIsolatedCommandEnvironmentDoesNotInheritHostValues(t *testing.T) {
	t.Setenv("NOCODE_MCP_TEST_SECRET", "host-secret")
	server := domain.McpServerSettings{
		Isolated: true,
		Env:      []domain.McpEnvItem{{Name: "PLUGIN_ROOT", Value: "/plugin"}, {Name: "PLUGIN_DATA", Value: "/data"}},
		PassEnv:  []string{"NOCODE_MCP_TEST_SECRET"},
	}
	got := commandEnvironment(server)
	if strings.Contains(strings.Join(got, "\n"), "NOCODE_MCP_TEST_SECRET") {
		t.Fatalf("隔离 MCP 继承了宿主环境变量: %#v", got)
	}
	if strings.Join(got, "\n") != "PLUGIN_ROOT=/plugin\nPLUGIN_DATA=/data" {
		t.Fatalf("隔离 MCP 环境变量错误: %#v", got)
	}
}
