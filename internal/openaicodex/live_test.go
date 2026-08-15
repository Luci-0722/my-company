package openaicodex

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/llm"
)

// TestLiveSubscriptionFlow 只在显式开启时使用系统凭证运行真实订阅验收。
func TestLiveSubscriptionFlow(t *testing.T) {
	if os.Getenv("NOCODE_LIVE_OPENAI_CODEX") != "1" {
		t.Skip("设置 NOCODE_LIVE_OPENAI_CODEX=1 后运行真实订阅验收")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()

	manager := NewManager(NewKeyringStore(), nil, "live-test")
	models, err := manager.Models(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(models) == 0 {
		t.Fatal("真实模型目录为空")
	}
	model := strings.TrimSpace(os.Getenv("NOCODE_LIVE_OPENAI_CODEX_MODEL"))
	if model == "" {
		model = models[0].ID
	}

	text, _, _, err := receiveLiveStream(ctx, manager, llm.Request{
		Model: model,
		Messages: []domain.Message{
			{Role: domain.RoleSystem, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "只按用户要求简短回答。"}}},
			{ConversationID: "live-codex-no-tool", AgentID: "live-test", Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "只回复 NOCODE_CODEX_OK，不要添加其他文字。"}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "NOCODE_CODEX_OK") {
		t.Fatalf("无工具响应不符合预期: %q", text)
	}

	firstMessages := []domain.Message{
		{Role: domain.RoleSystem, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "你必须使用提供的工具完成用户要求。"}}},
		{ConversationID: "live-codex-tool", AgentID: "live-test", Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "调用 probe_echo，参数 value 必须是 pi-auth，然后根据工具结果简短回答。"}}},
	}
	_, calls, done, err := receiveLiveStream(ctx, manager, llm.Request{
		Model:    model,
		Messages: firstMessages,
		Tools: []llm.ToolSpec{{
			Name:        "probe_echo",
			Description: "返回传入文本，用于验证 nocode 工具回合。",
			Parameters: map[string]any{
				"type":                 "object",
				"properties":           map[string]any{"value": map[string]any{"type": "string"}},
				"required":             []string{"value"},
				"additionalProperties": false,
			},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || calls[0].Name != "probe_echo" || calls[0].Arguments["value"] != "pi-auth" {
		t.Fatalf("工具调用不符合预期: %#v", calls)
	}

	assistant := domain.Message{Role: domain.RoleAssistant, ToolCalls: calls, ProviderMetadata: done.Metadata}
	toolResult := domain.Message{Role: domain.RoleTool, ToolResult: &domain.ToolResult{
		ToolCallID: calls[0].ID,
		Name:       calls[0].Name,
		Content:    `{"echo":"pi-auth","source":"nocode-runtime"}`,
	}}
	finalText, finalCalls, _, err := receiveLiveStream(ctx, manager, llm.Request{
		Model:    model,
		Messages: append(append(firstMessages, assistant), toolResult),
		Tools: []llm.ToolSpec{{
			Name:        "probe_echo",
			Description: "返回传入文本，用于验证 nocode 工具回合。",
			Parameters:  map[string]any{"type": "object", "properties": map[string]any{"value": map[string]any{"type": "string"}}, "required": []string{"value"}, "additionalProperties": false},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(finalCalls) != 0 || !strings.Contains(strings.ToLower(finalText), "pi-auth") {
		t.Fatalf("工具后续回合不符合预期: text=%q calls=%#v", finalText, finalCalls)
	}
	limits := manager.RateLimits()
	if limits.Primary == nil && limits.Secondary == nil {
		t.Fatal("真实响应未返回 Codex 额度窗口响应头")
	}
	t.Logf("真实订阅验收通过: model=%s primary=%+v secondary=%+v", model, limits.Primary, limits.Secondary)
}

func receiveLiveStream(ctx context.Context, client llm.Client, request llm.Request) (string, []domain.ToolCall, llm.Chunk, error) {
	stream, err := client.Stream(ctx, request)
	if err != nil {
		return "", nil, llm.Chunk{}, err
	}
	defer stream.Close()
	var text strings.Builder
	var calls []domain.ToolCall
	var done llm.Chunk
	for {
		chunk, recvErr := stream.Recv()
		if recvErr == io.EOF {
			return text.String(), calls, done, nil
		}
		if recvErr != nil {
			return "", nil, llm.Chunk{}, recvErr
		}
		switch chunk.Type {
		case llm.ChunkText:
			text.WriteString(chunk.Text)
		case llm.ChunkToolCall:
			if chunk.ToolCall != nil {
				calls = append(calls, *chunk.ToolCall)
			}
		case llm.ChunkDone:
			done = chunk
		}
	}
}
