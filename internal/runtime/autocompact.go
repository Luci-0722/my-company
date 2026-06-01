package runtime

import (
	"context"
	"fmt"
	"strings"
	"time"

	"nocode_go/internal/domain"
)

const (
	defaultAutoCompactTriggerPercent       = 0.80
	defaultAutoCompactReservedOutputTokens = 4096
	defaultAutoCompactBufferTokens         = 13000
	defaultAutoCompactMaxFailures          = 3
	defaultAutoCompactKeepRecentMessages   = 8
	defaultAutoCompactSummaryChars         = 12000
)

// AutoCompactConfig 配置模型调用前的自动上下文摘要压缩。
type AutoCompactConfig struct {
	Enabled                bool
	ContextWindow          int
	TriggerPercent         float64
	ReservedOutputTokens   int
	BufferTokens           int
	MaxConsecutiveFailures int
	KeepRecentMessages     int
	MaxSummaryChars        int
}

func (c DefaultContextCompressor) autoCompactMessages(ctx context.Context, runtime *Runtime, state *domain.AgentState, messages []domain.Message) ([]domain.Message, error) {
	config := c.autoCompactConfig(runtime, state.ContextWindow)
	if !config.Enabled || runtime.autoCompactFailures >= config.MaxConsecutiveFailures {
		return messages, nil
	}
	preTokens, err := runtime.compactionTokenCount(ctx, state, messages)
	if err != nil {
		return nil, err
	}
	if preTokens < config.threshold() {
		return messages, nil
	}
	if err := runtime.publish(ctx, domain.EventRuntimeAutoCompactStart, state.Run.ID, map[string]any{}); err != nil {
		return nil, err
	}
	compacted, ok := buildHeuristicCompactMessages(state.Conversation.ID, messages, config)
	if !ok {
		runtime.autoCompactFailures++
		if err := runtime.publish(ctx, domain.EventRuntimeAutoCompactFailed, state.Run.ID, map[string]any{}); err != nil {
			return nil, err
		}
		return messages, nil
	}
	postTokens, err := estimateMessageTokens(ctx, compacted)
	if err != nil {
		return nil, err
	}
	runtime.autoCompactFailures = 0
	if err := runtime.publish(ctx, domain.EventRuntimeAutoCompactDone, state.Run.ID, map[string]any{
		"strategy":       "heuristic_summary",
		"pre_tokens":     preTokens,
		"post_tokens":    postTokens,
		"files_restored": 0,
	}); err != nil {
		return nil, err
	}
	return compacted, nil
}

func (c DefaultContextCompressor) autoCompactConfig(runtime *Runtime, contextWindow int64) AutoCompactConfig {
	config := runtime.AutoCompact
	if config.ContextWindow <= 0 {
		config.ContextWindow = int(contextWindow)
	}
	if config.ContextWindow <= 0 {
		config.ContextWindow = int(runtime.ContextWindow)
	}
	if config.ContextWindow <= 0 {
		config.ContextWindow = defaultMicrocompactContextWindow
	}
	if config.TriggerPercent <= 0 {
		config.TriggerPercent = defaultAutoCompactTriggerPercent
	}
	if config.ReservedOutputTokens <= 0 {
		config.ReservedOutputTokens = defaultAutoCompactReservedOutputTokens
	}
	if config.BufferTokens <= 0 {
		config.BufferTokens = defaultAutoCompactBufferTokens
	}
	if config.MaxConsecutiveFailures <= 0 {
		config.MaxConsecutiveFailures = defaultAutoCompactMaxFailures
	}
	if config.KeepRecentMessages <= 0 {
		config.KeepRecentMessages = defaultAutoCompactKeepRecentMessages
	}
	if config.MaxSummaryChars <= 0 {
		config.MaxSummaryChars = defaultAutoCompactSummaryChars
	}
	return config
}

func (c AutoCompactConfig) threshold() int {
	effective := c.ContextWindow - c.ReservedOutputTokens
	bufferBased := effective - c.BufferTokens
	percentBased := int(float64(c.ContextWindow) * c.TriggerPercent)
	if bufferBased <= 0 {
		return percentBased
	}
	if bufferBased < percentBased {
		return bufferBased
	}
	return percentBased
}

func buildHeuristicCompactMessages(conversationID domain.ID, messages []domain.Message, config AutoCompactConfig) ([]domain.Message, bool) {
	if len(messages) <= config.KeepRecentMessages {
		return nil, false
	}
	cutoff := len(messages) - config.KeepRecentMessages
	older := messages[:cutoff]
	recent := append([]domain.Message(nil), messages[cutoff:]...)
	summary := summarizeMessages(older, config.MaxSummaryChars)
	if strings.TrimSpace(summary) == "" {
		return nil, false
	}
	now := time.Now().UTC()
	compacted := make([]domain.Message, 0, len(recent)+2)
	compacted = append(compacted, domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: conversationID,
		Role:           domain.RoleUser,
		Content:        textContent("此会话从之前超出上下文长度的对话继续。以下摘要覆盖了对话的早期部分。\n\n" + summary),
		CreatedAt:      now,
	})
	compacted = append(compacted, domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: conversationID,
		Role:           domain.RoleUser,
		Content:        textContent("请基于以上压缩摘要和后续最近消息继续完成用户任务。"),
		CreatedAt:      now,
	})
	compacted = append(compacted, recent...)
	return compacted, true
}

func summarizeMessages(messages []domain.Message, maxChars int) string {
	var builder strings.Builder
	builder.WriteString("## 压缩摘要\n")
	for _, message := range messages {
		text := messagePlainText(message)
		if text == "" {
			continue
		}
		line := fmt.Sprintf("- %s: %s\n", message.Role, compactLine(text, 500))
		if builder.Len()+len(line) > maxChars {
			builder.WriteString("- ...早期上下文已继续压缩截断\n")
			break
		}
		builder.WriteString(line)
	}
	return builder.String()
}

func messagePlainText(message domain.Message) string {
	if message.ToolResult != nil && message.ToolResult.Content != "" {
		return message.ToolResult.Content
	}
	var builder strings.Builder
	for _, block := range message.Content {
		if block.Text != "" {
			if builder.Len() > 0 {
				builder.WriteString("\n")
			}
			builder.WriteString(block.Text)
		}
	}
	return strings.TrimSpace(builder.String())
}

func compactLine(text string, maxChars int) string {
	text = strings.Join(strings.Fields(text), " ")
	if len(text) <= maxChars {
		return text
	}
	return text[:maxChars] + "..."
}
