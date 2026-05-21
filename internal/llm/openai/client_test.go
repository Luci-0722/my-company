package openai

import (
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

func TestDecodeIgnoresNestedUsageFields(t *testing.T) {
	stream := &stream{}

	chunk, ok, err := stream.decode(`{
		"choices": [],
		"usage": {
			"prompt_tokens": 12,
			"completion_tokens": 3,
			"total_tokens": 15,
			"prompt_tokens_details": {"cached_tokens": 4}
		}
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
	if chunk.Usage["prompt_tokens"] != 12 || chunk.Usage["completion_tokens"] != 3 || chunk.Usage["total_tokens"] != 15 {
		t.Fatalf("usage = %#v", chunk.Usage)
	}
	if _, ok := chunk.Usage["prompt_tokens_details"]; ok {
		t.Fatalf("nested usage should be ignored: %#v", chunk.Usage)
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
				Name:      "list_dir",
				Arguments: map[string]any{"path": "."},
			}},
		},
	})

	if len(messages) != 1 {
		t.Fatalf("messages = %d", len(messages))
	}
	if messages[0].ReasoningContent != "内部推理" {
		t.Fatalf("reasoning content = %q", messages[0].ReasoningContent)
	}
}
