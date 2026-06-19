package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"nocode_go/internal/domain"
	"nocode_go/internal/llm"
	"nocode_go/internal/memory"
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
	ctx := context.Background()
	messages := compressionMessagesWithOldToolOutput(strings.Repeat("old-output\n", 600), "recent")
	agent := &fixedMemoryAgent{summary: "不应该调用"}
	runtime := Runtime{
		Memory: agent,
		MemoryAgentCompact: memory.CompactConfig{
			Enabled:                    true,
			KeepRecentModelCalls:       10,
			MicroPruneMinSavingsTokens: 300,
		},
	}
	state := compressionTestState()

	out, err := (DefaultContextCompressor{}).Compress(ctx, &runtime, state, messages, ContextCompressionConfig{
		ContextWindow:       600,
		TriggerTokenPercent: 0.50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if agent.calls != 0 {
		t.Fatalf("memory agent calls = %d, want 0", agent.calls)
	}
	old := findToolResult(out, "old-tool")
	if old == "" || !strings.Contains(old, "已裁剪") {
		t.Fatalf("old tool was not pruned: %q", old)
	}
	if !messageTextExists(out, "assistant 02") {
		t.Fatalf("recent model calls were not preserved: %#v", idsOfMessages(out))
	}
}

func TestDefaultCompressorRetriesMemoryAgentThenUsesLLMSummary(t *testing.T) {
	ctx := context.Background()
	messages := compressionMessagesWithOldToolOutput(strings.Repeat("old-output\n", 800), strings.Repeat("recent ", 60))
	agent := &failingMemoryAgent{err: errors.New("memory agent failed")}
	client := &scriptedClient{streams: [][]llm.Chunk{{
		{Type: llm.ChunkText, Text: "LLM 兜底摘要"},
		{Type: llm.ChunkDone},
	}}}
	runtime := Runtime{
		LLM:    client,
		Memory: agent,
		MemoryAgentCompact: memory.CompactConfig{
			Enabled:                    true,
			KeepRecentModelCalls:       10,
			MicroPruneMinSavingsTokens: 10000,
			MemoryAgentMaxRetries:      2,
			LLMSummaryMaxRetries:       2,
		},
	}
	state := compressionTestState()

	out, err := (DefaultContextCompressor{}).Compress(ctx, &runtime, state, messages, ContextCompressionConfig{
		ContextWindow:       500,
		TriggerTokenPercent: 0.50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if agent.calls != 3 {
		t.Fatalf("memory agent calls = %d, want first attempt + 2 retries", agent.calls)
	}
	if client.calls != 1 {
		t.Fatalf("LLM summary calls = %d, want 1", client.calls)
	}
	if !messageTextContains(out, "LLM 兜底摘要") {
		t.Fatalf("fallback summary not injected: %#v", out)
	}
}

func TestDefaultCompressorDropsOldMessagesWhenAllSummariesFail(t *testing.T) {
	ctx := context.Background()
	messages := compressionMessagesWithOldToolOutput(strings.Repeat("old-output\n", 800), strings.Repeat("recent ", 60))
	agent := &failingMemoryAgent{err: errors.New("memory agent failed")}
	runtime := Runtime{
		LLM:    streamErrorClient{err: errors.New("llm failed")},
		Memory: agent,
		MemoryAgentCompact: memory.CompactConfig{
			Enabled:                    true,
			KeepRecentModelCalls:       10,
			MicroPruneMinSavingsTokens: 10000,
			MemoryAgentMaxRetries:      1,
			LLMSummaryMaxRetries:       2,
		},
	}
	state := compressionTestState()

	out, err := (DefaultContextCompressor{}).Compress(ctx, &runtime, state, messages, ContextCompressionConfig{
		ContextWindow:       500,
		TriggerTokenPercent: 0.50,
	})
	if err != nil {
		t.Fatal(err)
	}
	if agent.calls != 2 {
		t.Fatalf("memory agent calls = %d, want first attempt + 1 retry", agent.calls)
	}
	if messageTextExists(out, "old-output") {
		t.Fatalf("old messages should be dropped after all fallbacks fail")
	}
	if !messageTextContains(out, "早期上下文已省略") {
		t.Fatalf("drop fallback marker missing: %#v", out)
	}
	if countMessagesByRole(out, domain.RoleAssistant) != 10 {
		t.Fatalf("assistant calls kept = %d, want 10", countMessagesByRole(out, domain.RoleAssistant))
	}
}

func compressionMessagesWithOldToolOutput(oldToolContent string, recentText string) []domain.Message {
	messages := []domain.Message{{
		ID:      "system",
		Role:    domain.RoleSystem,
		Content: textContent("系统提示"),
	}}
	for i := 0; i < 12; i++ {
		messages = append(messages, domain.Message{
			ID:      domain.ID(fmt.Sprintf("assistant-%02d", i)),
			Role:    domain.RoleAssistant,
			Content: textContent(fmt.Sprintf("assistant %02d", i)),
		})
		if i == 0 {
			messages = append(messages, domain.Message{
				ID:         "old-tool-message",
				Role:       domain.RoleTool,
				ToolResult: &domain.ToolResult{ToolCallID: "old-tool", Name: "read", Content: oldToolContent},
				Content:    textContent(oldToolContent),
			})
		}
		if i == 11 {
			messages = append(messages, domain.Message{
				ID:      "recent-user",
				Role:    domain.RoleUser,
				Content: textContent(recentText),
			})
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

func messageTextContains(messages []domain.Message, text string) bool {
	for _, message := range messages {
		if strings.Contains(messagePlainText(message), text) {
			return true
		}
	}
	return false
}

type failingMemoryAgent struct {
	err   error
	calls int
}

func (a *failingMemoryAgent) OrganizeMemory(ctx context.Context, request memory.OrganizeRequest) (memory.OrganizeResult, error) {
	a.calls++
	return memory.OrganizeResult{}, a.err
}

func (a *failingMemoryAgent) RecallMemory(ctx context.Context, request memory.RecallRequest) (memory.RecallResult, error) {
	return memory.RecallResult{}, nil
}

func (a *failingMemoryAgent) ReviewRecallImpact(ctx context.Context, request memory.ImpactReviewRequest) error {
	return nil
}

type emptyStreamClient struct {
	calls int
}

func (c *emptyStreamClient) Stream(ctx context.Context, req llm.Request) (llm.Stream, error) {
	c.calls++
	return emptyStream{}, nil
}

type emptyStream struct{}

func (emptyStream) Recv() (llm.Chunk, error) {
	return llm.Chunk{}, io.EOF
}

func (emptyStream) Close() error {
	return nil
}
