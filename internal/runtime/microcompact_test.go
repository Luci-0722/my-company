package runtime

import (
	"context"
	"strings"
	"testing"

	"nocode_go/internal/domain"
	"nocode_go/internal/llm"
)

func TestEstimateMessageTokensIncludesReasoningContent(t *testing.T) {
	messages := []domain.Message{{
		Role:             domain.RoleAssistant,
		ReasoningContent: strings.Repeat("a", 400),
	}}

	got, err := estimateMessageTokens(t.Context(), messages)
	if err != nil {
		t.Fatal(err)
	}
	if got != 101 {
		t.Fatalf("reasoning_content token 估算 = %d, want 101", got)
	}
}

func TestEstimateMessageTokensUsesEncryptedCodexReasoningInsteadOfSummary(t *testing.T) {
	messages := []domain.Message{{
		Role:             domain.RoleAssistant,
		ReasoningContent: strings.Repeat("不会发给 Codex", 400),
		ProviderMetadata: map[string]string{
			llm.ProviderMetadataOpenAICodexReasoningItems: `[{"type":"reasoning","encrypted_content":"` + strings.Repeat("a", 2000) + `"}]`,
		},
	}}

	got, err := estimateMessageTokens(t.Context(), messages)
	if err != nil {
		t.Fatal(err)
	}
	// 2000 个 base64 字节约解码为 1500 字节，扣除 650 字节固定封装后按 4 字节/token 估算。
	if got != 213 {
		t.Fatalf("Codex 加密 reasoning token 估算 = %d, want 213", got)
	}
}

func TestEstimateMessageTokensFallsBackToReasoningContentForInvalidMetadata(t *testing.T) {
	messages := []domain.Message{{
		Role:             domain.RoleAssistant,
		ReasoningContent: strings.Repeat("a", 400),
		ProviderMetadata: map[string]string{
			llm.ProviderMetadataOpenAICodexReasoningItems: "invalid-json",
		},
	}}

	got, err := estimateMessageTokens(t.Context(), messages)
	if err != nil {
		t.Fatal(err)
	}
	if got != 101 {
		t.Fatalf("无效元数据的 reasoning token 估算 = %d, want 101", got)
	}
}

func TestRunStartCompactionEstimateIncludesReasoning(t *testing.T) {
	runtime := &Runtime{}
	state := &domain.AgentState{Run: domain.Run{ID: "run-reasoning-estimate"}}
	runtime.runSnapshots.Store(state.Run.ID, &runSnapshot{})
	messages := []domain.Message{{
		Role:             domain.RoleAssistant,
		ReasoningContent: strings.Repeat("a", 400),
	}}

	got, err := contextCompressionTokenCount(t.Context(), runtime, state, messages)
	if err != nil {
		t.Fatal(err)
	}
	if got != 101 {
		t.Fatalf("run 开始时的 reasoning token 估算 = %d, want 101", got)
	}
}

func TestCompressionPostTokensIncludesReasoning(t *testing.T) {
	compressed := []domain.Message{{
		Role:             domain.RoleAssistant,
		ReasoningContent: strings.Repeat("a", 400),
	}}
	compressor := DefaultContextCompressor{Strategies: []ContextCompressionStrategy{
		fixedReasoningCompressionStrategy{messages: compressed},
	}}

	result, err := compressor.Compress(t.Context(), nil, &domain.AgentState{}, []domain.Message{{
		Role:    domain.RoleUser,
		Content: textContent(strings.Repeat("b", 400)),
	}}, ContextCompressionConfig{ContextWindow: 100, TriggerTokenPercent: 0.5})
	if err != nil {
		t.Fatal(err)
	}
	if result.PostTokens != 101 {
		t.Fatalf("压缩后的 reasoning token 估算 = %d, want 101", result.PostTokens)
	}
}

type fixedReasoningCompressionStrategy struct {
	messages []domain.Message
}

func (fixedReasoningCompressionStrategy) Name() string { return "fixed_reasoning" }

func (s fixedReasoningCompressionStrategy) Compress(context.Context, CompressionStrategyInput) (CompressionStrategyResult, error) {
	return CompressionStrategyResult{Messages: s.messages, Changed: true, Done: true}, nil
}
