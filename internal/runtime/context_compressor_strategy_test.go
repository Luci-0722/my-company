package runtime

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"nocode_go/internal/domain"
	"nocode_go/internal/llm"
)

func TestSplitMessagesBeforeRecentModelCallsKeepsLastTenAssistantCalls(t *testing.T) {
	messages := []domain.Message{{
		ID:      "system",
		Role:    domain.RoleSystem,
		Content: textContent("系统提示"),
	}}
	for i := 0; i < 12; i++ {
		messages = append(messages,
			domain.Message{ID: domain.ID(fmt.Sprintf("user-%02d", i)), Role: domain.RoleUser, Content: textContent(fmt.Sprintf("用户 %02d", i))},
			domain.Message{ID: domain.ID(fmt.Sprintf("assistant-%02d", i)), Role: domain.RoleAssistant, Content: textContent(fmt.Sprintf("助手 %02d", i))},
		)
	}

	window := splitMessagesBeforeRecentModelCalls(context.Background(), messages, 10)
	if len(window.Stable) != 1 || window.Stable[0].ID != "system" {
		t.Fatalf("stable messages = %#v", window.Stable)
	}
	if len(window.Older) == 0 || window.Older[len(window.Older)-1].ID != "user-02" {
		t.Fatalf("older boundary = %#v", idsOfMessages(window.Older))
	}
	if len(window.Recent) == 0 || window.Recent[0].ID != "assistant-02" {
		t.Fatalf("recent boundary = %#v", idsOfMessages(window.Recent))
	}
	if countMessagesByRole(window.Recent, domain.RoleAssistant) != 10 {
		t.Fatalf("recent assistant calls = %d, want 10", countMessagesByRole(window.Recent, domain.RoleAssistant))
	}
}

func TestDefaultCompressorStopsAfterEffectiveToolResultPrune(t *testing.T) {
	messages := compressionMessagesWithOldToolOutput(strings.Repeat("old-output\n", 600), "recent")
	result, err := (DefaultContextCompressor{}).Compress(context.Background(), &Runtime{}, compressionTestState(), messages, ContextCompressionConfig{
		ContextWindow:              600,
		TriggerTokenPercent:        0.50,
		KeepRecentModelCalls:       10,
		MicroPruneMinSavingsTokens: 300,
	})
	if err != nil {
		t.Fatal(err)
	}
	out := result.Messages
	old := findToolResult(out, "old-tool")
	if old == "" || !strings.Contains(old, "已裁剪") {
		t.Fatalf("old tool was not pruned: %q", old)
	}
	if !messageTextExists(out, "assistant 02") {
		t.Fatalf("recent model calls were not preserved: %#v", idsOfMessages(out))
	}
}

func TestDefaultCompressorUsesLLMSummaryAfterIneffectivePrune(t *testing.T) {
	messages := compressionMessagesWithOldToolOutput(strings.Repeat("old-output\n", 800), strings.Repeat("recent ", 60))
	client := &scriptedClient{streams: [][]llm.Chunk{{
		{Type: llm.ChunkText, Text: "LLM 临时摘要"},
		{Type: llm.ChunkDone},
	}}}
	runtime := Runtime{LLM: client}
	result, err := (DefaultContextCompressor{}).Compress(context.Background(), &runtime, compressionTestState(), messages, ContextCompressionConfig{
		ContextWindow:              500,
		TriggerTokenPercent:        0.50,
		KeepRecentModelCalls:       10,
		MicroPruneMinSavingsTokens: 10000,
		LLMSummaryMaxRetries:       2,
	})
	if err != nil {
		t.Fatal(err)
	}
	out := result.Messages
	if client.calls != 1 {
		t.Fatalf("LLM summary calls = %d, want 1", client.calls)
	}
	if !messageTextContains(out, "LLM 临时摘要") || !messageTextContains(out, "<context_summary>") {
		t.Fatalf("summary not injected: %#v", out)
	}
}

func TestDefaultCompressorDropsOldMessagesWhenSummaryFails(t *testing.T) {
	messages := compressionMessagesWithOldToolOutput(strings.Repeat("old-output\n", 800), strings.Repeat("recent ", 60))
	runtime := Runtime{LLM: streamErrorClient{err: errors.New("llm failed")}}
	result, err := (DefaultContextCompressor{}).Compress(context.Background(), &runtime, compressionTestState(), messages, ContextCompressionConfig{
		ContextWindow:              500,
		TriggerTokenPercent:        0.50,
		KeepRecentModelCalls:       10,
		MicroPruneMinSavingsTokens: 10000,
		LLMSummaryMaxRetries:       2,
	})
	if err != nil {
		t.Fatal(err)
	}
	out := result.Messages
	if messageTextExists(out, "old-output") {
		t.Fatalf("old messages should be dropped after summary failure")
	}
	if !messageTextContains(out, "早期上下文已省略") {
		t.Fatalf("drop fallback marker missing: %#v", out)
	}
	if countMessagesByRole(out, domain.RoleAssistant) != 10 {
		t.Fatalf("assistant calls kept = %d, want 10", countMessagesByRole(out, domain.RoleAssistant))
	}
}

func TestCompressForceUsesOnlyExistingLLMSummaryStrategy(t *testing.T) {
	messages := compressionMessagesWithOldToolOutput(strings.Repeat("old-output\n", 20), "recent")
	client := &scriptedClient{streams: [][]llm.Chunk{{
		{Type: llm.ChunkText, Text: "手动压缩摘要"},
		{Type: llm.ChunkDone},
	}}}
	runtime := Runtime{LLM: client}
	result, err := (DefaultContextCompressor{Strategies: []ContextCompressionStrategy{LLMSummaryStrategy{}}}).Compress(
		context.Background(), &runtime, compressionTestState(), messages, ContextCompressionConfig{
			ContextWindow:        100000,
			KeepRecentModelCalls: 10,
			Force:                true,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if client.calls != 1 {
		t.Fatalf("LLM summary calls = %d, want 1", client.calls)
	}
	if !result.Changed || result.Strategy != "llm_summary" || result.Summary != "手动压缩摘要" {
		t.Fatalf("result = %#v", result)
	}
	if result.SummaryMessage.ID == "" || result.ThroughMessageID == "" || result.SummarizedMessageCount == 0 {
		t.Fatalf("missing persistent result fields: %#v", result)
	}
	if countMessagesByRole(result.Messages, domain.RoleAssistant) != 10 {
		t.Fatalf("assistant calls kept = %d, want 10", countMessagesByRole(result.Messages, domain.RoleAssistant))
	}
}

func TestCompressForceSkipsLLMWhenNoOldContext(t *testing.T) {
	messages := compressionMessagesWithOldToolOutput("old-output", "recent")
	messages = messages[:10]
	client := &scriptedClient{}
	runtime := Runtime{LLM: client}
	result, err := (DefaultContextCompressor{Strategies: []ContextCompressionStrategy{LLMSummaryStrategy{}}}).Compress(
		context.Background(), &runtime, compressionTestState(), messages, ContextCompressionConfig{
			ContextWindow:        100,
			KeepRecentModelCalls: 10,
			Force:                true,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Changed || client.calls != 0 {
		t.Fatalf("result changed=%v calls=%d", result.Changed, client.calls)
	}
}

func TestCompressReportsLLMFailureWithoutDropFallback(t *testing.T) {
	messages := compressionMessagesWithOldToolOutput(strings.Repeat("old-output\n", 20), "recent")
	runtime := Runtime{LLM: streamErrorClient{err: errors.New("llm failed")}}
	result, err := (DefaultContextCompressor{Strategies: []ContextCompressionStrategy{LLMSummaryStrategy{}}}).Compress(
		context.Background(), &runtime, compressionTestState(), messages, ContextCompressionConfig{
			ContextWindow:        100,
			KeepRecentModelCalls: 10,
			LLMSummaryMaxRetries: 1,
			Force:                true,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Changed || !strings.Contains(result.StrategyFailureReason, "llm failed") {
		t.Fatalf("result = %#v", result)
	}
	if !messageTextContains(result.Messages, "old-output") || messageTextContains(result.Messages, "早期上下文已省略") {
		t.Fatalf("manual failure must preserve messages: %#v", result.Messages)
	}
}

func compressionMessagesWithOldToolOutput(oldToolContent string, recentText string) []domain.Message {
	messages := []domain.Message{{ID: "system", Role: domain.RoleSystem, Content: textContent("系统提示")}}
	for i := 0; i < 12; i++ {
		messages = append(messages, domain.Message{
			ID: domain.ID(fmt.Sprintf("assistant-%02d", i)), Role: domain.RoleAssistant, Content: textContent(fmt.Sprintf("assistant %02d", i)),
		})
		if i == 0 {
			messages = append(messages, domain.Message{
				ID: "old-tool-message", Role: domain.RoleTool,
				ToolResult: &domain.ToolResult{ToolCallID: "old-tool", Name: "read", Content: oldToolContent},
				Content:    textContent(oldToolContent),
			})
		}
		if i == 11 {
			messages = append(messages, domain.Message{ID: "recent-user", Role: domain.RoleUser, Content: textContent(recentText)})
		}
	}
	return messages
}

func compressionTestState() *domain.AgentState {
	return &domain.AgentState{
		Conversation:  domain.Conversation{ID: "conv-compress", WorkspacePath: "/workspace"},
		AgentConfig:   domain.AgentConfig{ID: "agent-compress"},
		Run:           domain.Run{ID: "run-compress"},
		ContextWindow: 500,
	}
}

func idsOfMessages(messages []domain.Message) []domain.ID {
	ids := make([]domain.ID, 0, len(messages))
	for _, message := range messages {
		ids = append(ids, message.ID)
	}
	return ids
}

func countMessagesByRole(messages []domain.Message, role domain.Role) int {
	count := 0
	for _, message := range messages {
		if message.Role == role {
			count++
		}
	}
	return count
}

func findToolResult(messages []domain.Message, toolCallID domain.ID) string {
	for _, message := range messages {
		if message.ToolResult != nil && message.ToolResult.ToolCallID == toolCallID {
			return message.ToolResult.Content
		}
	}
	return ""
}

func messageTextContains(messages []domain.Message, value string) bool {
	for _, message := range messages {
		if strings.Contains(messagePlainText(message), value) {
			return true
		}
	}
	return false
}
