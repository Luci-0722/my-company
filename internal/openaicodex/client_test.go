package openaicodex

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/llm"
)

func TestStreamBuildsPiRequestAndDecodesTextThinkingToolAndUsage(t *testing.T) {
	var requestBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/codex/responses" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer access" || r.Header.Get("chatgpt-account-id") != "acct_stream" || r.Header.Get("originator") != "pi" {
			t.Fatalf("headers = %#v", r.Header)
		}
		if r.Header.Get("OpenAI-Beta") != "responses=experimental" {
			t.Fatalf("beta header = %q", r.Header.Get("OpenAI-Beta"))
		}
		if r.Header.Get("session-id") != "nocode_conv-1_agent-1" {
			t.Fatalf("session header = %q", r.Header.Get("session-id"))
		}
		if err := json.NewDecoder(r.Body).Decode(&requestBody); err != nil {
			t.Fatal(err)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("x-codex-primary-used-percent", "4")
		events := []string{
			`{"type":"response.output_item.added","output_index":0,"item":{"type":"reasoning","id":"rs_1","summary":[]}}`,
			`{"type":"response.reasoning_summary_text.delta","output_index":0,"delta":"思考"}`,
			`{"type":"response.output_item.done","output_index":0,"item":{"type":"reasoning","id":"rs_1","summary":[{"type":"summary_text","text":"思考"}],"encrypted_content":"encrypted"}}`,
			`{"type":"response.output_item.added","output_index":1,"item":{"type":"message","id":"msg_1","role":"assistant","phase":"commentary","content":[]}}`,
			`{"type":"response.output_text.delta","output_index":1,"delta":"回答"}`,
			`{"type":"response.output_item.done","output_index":1,"item":{"type":"message","id":"msg_1","role":"assistant","phase":"commentary","content":[{"type":"output_text","text":"回答","annotations":[]}]}}`,
			`{"type":"response.output_item.added","output_index":2,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"read","arguments":""}}`,
			`{"type":"response.function_call_arguments.delta","output_index":2,"delta":"{\"path\":\"."}`,
			`{"type":"response.function_call_arguments.done","output_index":2,"arguments":"{\"path\":\".\"}"}`,
			`{"type":"response.output_item.done","output_index":2,"item":{"type":"function_call","id":"fc_1","call_id":"call_1","name":"read","arguments":"{\"path\":\".\"}"}}`,
			`{"type":"response.completed","response":{"status":"completed","output":[{"type":"reasoning","id":"rs_1","encrypted_content":"encrypted","summary":[]}],"usage":{"input_tokens":12,"output_tokens":3,"total_tokens":15,"input_tokens_details":{"cached_tokens":4},"output_tokens_details":{"reasoning_tokens":2}}}}`,
		}
		for _, event := range events {
			_, _ = io.WriteString(w, "data: "+event+"\n\n")
		}
	}))
	defer server.Close()

	store := &memoryCredentialStore{credential: Credential{AccessToken: "access", RefreshToken: "refresh", ExpiresAt: time.Now().Add(time.Hour), AccountID: "acct_stream"}}
	manager := NewManager(store, func(context.Context) *http.Client { return server.Client() }, "test")
	manager.backendURL = server.URL
	stream, err := manager.Stream(t.Context(), llm.Request{
		Model: "gpt-live", ReasoningEffort: "high",
		Messages: []domain.Message{
			{Role: domain.RoleSystem, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "系统提示"}}},
			{ConversationID: "conv-1", AgentID: "agent-1", Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "开始"}}},
		},
		Tools: []llm.ToolSpec{{Name: "read", Description: "读取", Parameters: map[string]any{"type": "object"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()

	var thinking, text string
	var call domain.ToolCall
	var done llm.Chunk
	for {
		chunk, err := stream.Recv()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		switch chunk.Type {
		case llm.ChunkThinking:
			thinking += chunk.Text
		case llm.ChunkText:
			text += chunk.Text
		case llm.ChunkToolCall:
			call = *chunk.ToolCall
		case llm.ChunkDone:
			done = chunk
		}
	}
	if thinking != "思考" || text != "回答" {
		t.Fatalf("thinking=%q text=%q", thinking, text)
	}
	if call.ID != "call_1|fc_1" || call.Name != "read" || call.Arguments["path"] != "." {
		t.Fatalf("call = %#v", call)
	}
	if done.Usage["prompt_tokens"] != 12 || done.Usage["cache_read_input_tokens"] != 4 || done.Usage["reasoning_tokens"] != 2 {
		t.Fatalf("usage = %#v", done.Usage)
	}
	if !strings.Contains(done.Metadata[llm.ProviderMetadataOpenAICodexReasoningItems], "encrypted") {
		t.Fatalf("metadata = %#v", done.Metadata)
	}
	if done.Metadata[messagePhaseMetadataKey] != "commentary" {
		t.Fatalf("message phase metadata = %#v", done.Metadata)
	}
	if requestBody["store"] != false || requestBody["stream"] != true || requestBody["instructions"] != "系统提示" {
		t.Fatalf("request = %#v", requestBody)
	}
	if requestBody["prompt_cache_key"] != "nocode_conv-1_agent-1" {
		t.Fatalf("cache key = %#v", requestBody["prompt_cache_key"])
	}
	if manager.RateLimits().Primary == nil || manager.RateLimits().Primary.UsedPercent != 4 {
		t.Fatalf("rate limits = %#v", manager.RateLimits())
	}
}

func TestBuildResponsesRequestReplaysReasoningAndToolPair(t *testing.T) {
	reasoning := `[{"type":"reasoning","id":"rs_1","encrypted_content":"secret","summary":[]}]`
	request, err := buildResponsesRequest(llm.Request{Model: "gpt-live", Messages: []domain.Message{
		{Role: domain.RoleAssistant, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "调用工具"}}, ProviderMetadata: map[string]string{llm.ProviderMetadataOpenAICodexReasoningItems: reasoning, messagePhaseMetadataKey: "commentary"}, ToolCalls: []domain.ToolCall{{ID: "call_1|fc_1", Name: "read", Arguments: map[string]any{"path": "."}}}},
		{Role: domain.RoleTool, ToolResult: &domain.ToolResult{ToolCallID: "call_1|fc_1", Name: "read", Content: "内容"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(request.Input)
	text := string(data)
	for _, want := range []string{`"encrypted_content":"secret"`, `"phase":"commentary"`, `"type":"function_call"`, `"id":"fc_1"`, `"call_id":"call_1"`, `"type":"function_call_output"`} {
		if !strings.Contains(text, want) {
			t.Fatalf("input missing %s: %s", want, text)
		}
	}
}

func TestStreamDoesNotRetryAfterSuccessfulResponseStarts(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: {\"type\":\"response.output_text.delta\",\"output_index\":0,\"delta\":\"部分\"}\n\n")
	}))
	defer server.Close()
	store := &memoryCredentialStore{credential: Credential{AccessToken: "access", RefreshToken: "refresh", ExpiresAt: time.Now().Add(time.Hour), AccountID: "acct"}}
	manager := NewManager(store, func(context.Context) *http.Client { return server.Client() }, "test")
	manager.backendURL = server.URL
	stream, err := manager.Stream(t.Context(), llm.Request{Model: "gpt", Messages: []domain.Message{{Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "hi"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if _, err := stream.Recv(); err != nil {
		t.Fatal(err)
	}
	if _, err := stream.Recv(); err == nil {
		t.Fatal("expected incomplete stream error")
	}
	if requests != 1 {
		t.Fatalf("requests = %d", requests)
	}
}

func TestStreamRefreshesOnceBeforeResponseStarts(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth/token":
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": testJWT(t, "acct-refreshed"), "refresh_token": "refresh-new", "expires_in": 3600})
		case "/codex/responses":
			requests++
			if requests == 1 {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			if r.Header.Get("chatgpt-account-id") != "acct-refreshed" {
				t.Fatalf("account = %q", r.Header.Get("chatgpt-account-id"))
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"usage\":{}}}\n\n")
		default:
			t.Fatalf("path = %s", r.URL.Path)
		}
	}))
	defer server.Close()
	store := &memoryCredentialStore{credential: Credential{AccessToken: "rejected", RefreshToken: "refresh-old", ExpiresAt: time.Now().Add(time.Hour), AccountID: "acct-old"}}
	manager := NewManager(store, func(context.Context) *http.Client { return server.Client() }, "test")
	manager.authURL = server.URL
	manager.backendURL = server.URL
	stream, err := manager.Stream(t.Context(), llm.Request{Model: "gpt", Messages: []domain.Message{{Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "hi"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if chunk, err := stream.Recv(); err != nil || chunk.Type != llm.ChunkDone {
		t.Fatalf("chunk=%#v err=%v", chunk, err)
	}
	if requests != 2 {
		t.Fatalf("requests = %d", requests)
	}
}

func TestStreamReturnsChineseQuotaError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"error":{"code":"usage_limit_reached","message":"raw quota detail"}}`)
	}))
	defer server.Close()
	store := &memoryCredentialStore{credential: Credential{AccessToken: "access", RefreshToken: "refresh", ExpiresAt: time.Now().Add(time.Hour), AccountID: "acct"}}
	manager := NewManager(store, func(context.Context) *http.Client { return server.Client() }, "test")
	manager.backendURL = server.URL
	_, err := manager.Stream(t.Context(), llm.Request{Model: "gpt", Messages: []domain.Message{{Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "hi"}}}}})
	var userErr *UserError
	if !errors.As(err, &userErr) || userErr.Code != "usage_limit_reached" || strings.Contains(err.Error(), "raw quota detail") || !strings.Contains(err.Error(), "额度") {
		t.Fatalf("err = %#v", err)
	}
}

func TestConvertUserContentAddsLocalFileAsStructuredTextOnly(t *testing.T) {
	content := convertUserContent([]domain.ContentBlock{{
		Type: domain.ContentLocalFilePath, FilePath: `C:\Users\路成\报告.xlsx`, FileName: "报告.xlsx", FileSizeBytes: 88,
	}})
	if len(content) != 1 {
		t.Fatalf("content=%#v", content)
	}
	item, ok := content[0].(map[string]any)
	if !ok || item["type"] != "input_text" {
		t.Fatalf("item=%#v", content[0])
	}
	text, _ := item["text"].(string)
	if !strings.Contains(text, `C:\\Users\\路成\\报告.xlsx`) || strings.Contains(text, "input_file") {
		t.Fatalf("text=%q", text)
	}
}
