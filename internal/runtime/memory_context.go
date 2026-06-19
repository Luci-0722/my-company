package runtime

import (
	"context"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/memory"
)

func (c DefaultContextCompressor) memoryAgentMessages(ctx context.Context, runtime *Runtime, state *domain.AgentState, messages []domain.Message) ([]domain.Message, error) {
	if runtime == nil || runtime.Memory == nil || state == nil {
		return messages, nil
	}
	config := c.memoryAgentConfig(runtime)
	if !config.Enabled {
		return messages, nil
	}
	window := splitMessagesBeforeRecentModelCalls(ctx, messages, config.KeepRecentModelCalls)
	if len(window.Older) == 0 {
		return messages, nil
	}
	result, err := runtime.Memory.OrganizeMemory(ctx, memory.OrganizeRequest{
		Conversation:  state.Conversation,
		AgentConfig:   state.AgentConfig,
		Run:           state.Run,
		Messages:      window.Older,
		WorkspacePath: state.Conversation.WorkspacePath,
	})
	if err != nil {
		return nil, err
	}
	currentMind := strings.TrimSpace(result.CurrentMind)
	if currentMind == "" {
		return messages, nil
	}
	return memoryContextMessages(state, window, currentMind), nil
}

func memoryContextMessages(state *domain.AgentState, window ModelCallWindow, currentMind string) []domain.Message {
	out := append([]domain.Message(nil), window.Stable...)
	out = append(out, domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: state.Conversation.ID,
		AgentID:        state.AgentConfig.ID,
		Role:           domain.RoleUser,
		Content:        textContent("<memory>\n当前记忆：\n" + currentMind + "\n</memory>"),
		CreatedAt:      time.Now().UTC(),
	})
	out = append(out, window.Recent...)
	return out
}

func summaryContextMessages(state *domain.AgentState, window ModelCallWindow, summary string) []domain.Message {
	out := append([]domain.Message(nil), window.Stable...)
	out = append(out, domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: state.Conversation.ID,
		AgentID:        state.AgentConfig.ID,
		Role:           domain.RoleUser,
		Content:        textContent("<memory>\n上下文兜底摘要：\n" + strings.TrimSpace(summary) + "\n</memory>"),
		CreatedAt:      time.Now().UTC(),
	})
	out = append(out, window.Recent...)
	return out
}

func (c DefaultContextCompressor) memoryAgentConfig(runtime *Runtime) memory.CompactConfig {
	config := memory.CompactConfig{}
	if runtime != nil {
		config = runtime.MemoryAgentCompact
	}
	if config.KeepRecentModelCalls <= 0 {
		config.KeepRecentModelCalls = memory.DefaultAgentKeepRecentModelCalls
	}
	if config.MicroPruneMinSavingsTokens <= 0 {
		config.MicroPruneMinSavingsTokens = memory.DefaultAgentMicroPruneMinSavingsToken
	}
	if config.MemoryAgentMaxRetries < 0 {
		config.MemoryAgentMaxRetries = 0
	}
	if config.MemoryAgentMaxRetries == 0 {
		config.MemoryAgentMaxRetries = memory.DefaultAgentMemoryMaxRetries
	}
	if config.LLMSummaryMaxRetries < 0 {
		config.LLMSummaryMaxRetries = 0
	}
	if config.LLMSummaryMaxRetries == 0 {
		config.LLMSummaryMaxRetries = memory.DefaultAgentLLMSummaryMaxRetries
	}
	return config
}

func splitMessagesBeforeRecentModelCalls(ctx context.Context, messages []domain.Message, keepRecentModelCalls int) ModelCallWindow {
	if keepRecentModelCalls <= 0 {
		return ModelCallWindow{Older: append([]domain.Message(nil), messages...)}
	}
	stableEnd := 0
	for stableEnd < len(messages) && messages[stableEnd].Role == domain.RoleSystem {
		stableEnd++
	}
	assistantIndexes := make([]int, 0)
	for index, message := range messages {
		if err := ctx.Err(); err != nil {
			return ModelCallWindow{Recent: append([]domain.Message(nil), messages...)}
		}
		if index < stableEnd {
			continue
		}
		if message.Role == domain.RoleAssistant {
			assistantIndexes = append(assistantIndexes, index)
		}
	}
	stable := append([]domain.Message(nil), messages[:stableEnd]...)
	if len(assistantIndexes) <= keepRecentModelCalls {
		return ModelCallWindow{Stable: stable, Recent: append([]domain.Message(nil), messages[stableEnd:]...)}
	}
	cutoff := assistantIndexes[len(assistantIndexes)-keepRecentModelCalls]
	return ModelCallWindow{
		Stable: stable,
		Older:  append([]domain.Message(nil), messages[stableEnd:cutoff]...),
		Recent: append([]domain.Message(nil), messages[cutoff:]...),
	}
}

func joinCompressionWindow(stable, older, recent []domain.Message) []domain.Message {
	out := make([]domain.Message, 0, len(stable)+len(older)+len(recent))
	out = append(out, stable...)
	out = append(out, older...)
	out = append(out, recent...)
	return out
}
