package runtime

import (
	"context"
	"strings"
	"time"

	"nocode_go/internal/domain"
)

const (
	defaultKeepRecentModelCalls       = 10
	defaultMicroPruneMinSavingsTokens = 3000
	defaultLLMSummaryMaxRetries       = 2
)

func summaryContextMessages(state *domain.AgentState, window ModelCallWindow, summary string) []domain.Message {
	out := append([]domain.Message(nil), window.Stable...)
	out = append(out, domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: state.Conversation.ID,
		AgentID:        state.AgentConfig.ID,
		Role:           domain.RoleUser,
		Content:        textContent("<context_summary>\n旧上下文摘要：\n" + strings.TrimSpace(summary) + "\n</context_summary>"),
		CreatedAt:      time.Now().UTC(),
	})
	out = append(out, window.Recent...)
	return out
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
