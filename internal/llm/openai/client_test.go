package openai

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"nocode_go/internal/domain"
	"nocode_go/internal/llm"
)

func TestChatCompletionsURLUsesConfiguredBaseURL(t *testing.T) {
	tests := []struct {
		name string
		base string
		want string
	}{
		{name: "default", base: "", want: "https://api.openai.com/v1/chat/completions"},
		{name: "deepseek", base: "https://api.deepseek.com/v1", want: "https://api.deepseek.com/v1/chat/completions"},
		{name: "zhipu", base: "https://open.bigmodel.cn/api/coding/paas/v4", want: "https://open.bigmodel.cn/api/coding/paas/v4/chat/completions"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := (Client{BaseURL: tt.base}).chatCompletionsURL(); got != tt.want {
				t.Fatalf("url = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDecodeNormalizesCacheUsage(t *testing.T) {
	tests := []struct {
		name           string
		usage          string
		wantCache      int64
		wantCacheKnown bool
	}{
		{
			name:           "DeepSeek 顶层命中字段",
			usage:          `"prompt_tokens": 12, "completion_tokens": 3, "prompt_cache_hit_tokens": 4`,
			wantCache:      4,
			wantCacheKnown: true,
		},
		{
			name:           "OpenAI 嵌套命中字段",
			usage:          `"prompt_tokens": 12, "completion_tokens": 3, "prompt_tokens_details": {"cached_tokens": 4}`,
			wantCache:      4,
			wantCacheKnown: true,
		},
		{
			name:           "真实零命中",
			usage:          `"prompt_tokens": 12, "completion_tokens": 3, "prompt_tokens_details": {"cached_tokens": 0}`,
			wantCache:      0,
			wantCacheKnown: true,
		},
		{
			name:           "未返回命中统计",
			usage:          `"prompt_tokens": 12, "completion_tokens": 3`,
			wantCacheKnown: false,
		},
		{
			name:           "忽略无关嵌套字段",
			usage:          `"prompt_tokens": 12, "completion_tokens": 3, "completion_tokens_details": {"reasoning_tokens": 2}`,
			wantCacheKnown: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stream := &stream{}

			chunk, ok, err := stream.decode(`{
		"choices": [],
		"usage": {` + tt.usage + `}
	}`)
			if err != nil {
				t.Fatal(err)
			}
			if !ok {
				t.Fatal("expected usage chunk")
			}
			if chunk.Type != llm.ChunkDone {
				t.Fatalf("chunk type = %s", chunk.Type)
			}
			if chunk.Usage["prompt_tokens"] != 12 || chunk.Usage["completion_tokens"] != 3 {
				t.Fatalf("usage = %#v", chunk.Usage)
			}
			cache, cacheKnown := chunk.Usage["cache_read_input_tokens"]
			if cacheKnown != tt.wantCacheKnown || cache != tt.wantCache {
				t.Fatalf("cache = %d, known = %t, usage = %#v", cache, cacheKnown, chunk.Usage)
			}
			if _, ok := chunk.Usage["prompt_tokens_details"]; ok {
				t.Fatalf("嵌套 usage 不应直接透传: %#v", chunk.Usage)
			}
		})
	}
}

func TestDecodeReasoningContent(t *testing.T) {
	stream := &stream{}

	chunk, ok, err := stream.decode(`{
		"choices": [
			{"delta": {"reasoning_content": "思考", "content": "回答"}}
		]
	}`)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected thinking chunk")
	}
	if chunk.Type != llm.ChunkThinking || chunk.Text != "思考" {
		t.Fatalf("chunk = %#v", chunk)
	}
	next, err := stream.Recv()
	if err != nil {
		t.Fatal(err)
	}
	if next.Type != llm.ChunkText || next.Text != "回答" {
		t.Fatalf("queued chunk = %#v", next)
	}
}

func TestConvertMessagesIncludesReasoningContent(t *testing.T) {
	messages := convertMessages([]domain.Message{
		{
			Role:             domain.RoleAssistant,
			Content:          []domain.ContentBlock{{Type: domain.ContentText, Text: "需要工具"}},
			ReasoningContent: "内部推理",
			ToolCalls: []domain.ToolCall{{
				ID:        "tool-1",
				Name:      "read",
				Arguments: map[string]any{"path": "."},
			}},
		},
	}, true)

	if len(messages) != 1 {
		t.Fatalf("messages = %d", len(messages))
	}
	if messages[0].ReasoningContent != "内部推理" {
		t.Fatalf("reasoning content = %q", messages[0].ReasoningContent)
	}
}

func TestStreamReturnsProviderImageErrorWithoutRetry(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		hasImageURL := strings.Contains(string(data), `"image_url"`)
		if !hasImageURL {
			t.Fatalf("多模态请求应包含 image_url：%s", string(data))
		}
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"code":"1210","message":"messages.content.type 参数非法，取值范围 ['text']"}}`))
	}))
	defer server.Close()

	_, err := (Client{APIKey: "key", BaseURL: server.URL}).Stream(t.Context(), llm.Request{
		Model: "chat",
		Messages: []domain.Message{{
			Role: domain.RoleUser,
			Content: []domain.ContentBlock{
				{Type: domain.ContentText, Text: "看图"},
				{Type: domain.ContentImageURL, ImageURL: "data:image/png;base64,aaa"},
			},
		}},
	})
	if err == nil || !strings.Contains(err.Error(), "messages.content.type") {
		t.Fatalf("应直接返回供应商错误，实际为 %v", err)
	}
	if requests != 1 {
		t.Fatalf("requests = %d", requests)
	}
}

func TestConvertContentIncludesEscapedLocalFileReferenceWithoutBytes(t *testing.T) {
	content := convertContent([]domain.ContentBlock{
		{Type: domain.ContentText, Text: "请检查"},
		{Type: domain.ContentLocalFilePath, FilePath: "/tmp/a\"b.txt", FileName: "a\"b.txt", FileSizeBytes: 42},
	}, true)
	rendered, ok := content.(string)
	if !ok {
		t.Fatalf("content=%#v", content)
	}
	if !strings.Contains(rendered, `<local_file_references>`) || !strings.Contains(rendered, `"path":"/tmp/a\"b.txt"`) || strings.Contains(rendered, "FILE_BYTES") {
		t.Fatalf("rendered=%q", rendered)
	}
}
