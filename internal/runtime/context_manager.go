package runtime

import (
	"context"

	"nocode_go/internal/domain"
)

// ContextManager 负责运行时上下文生命周期：run 开始组装，model turn 前生成可见消息。
type ContextManager interface {
	PrepareRunContext(ctx context.Context, runtime *Runtime, state *domain.AgentState) error
	ModelMessages(ctx context.Context, runtime *Runtime, state *domain.AgentState) ([]domain.Message, error)
}

// ContextBlockRole 描述上下文块在模型输入中的职责。
type ContextBlockRole string

const (
	// ContextBlockStable 表示稳定上下文，应该尽量保持顺序和内容不变以利于 prompt cache。
	ContextBlockStable ContextBlockRole = "stable"
	// ContextBlockConversation 表示从当前会话消息派生的动态上下文。
	ContextBlockConversation ContextBlockRole = "conversation"
)

// ContextBlock 是一次 run 基础上下文中的可审计组成单元。
type ContextBlock struct {
	// Name 是块的稳定名称。
	Name string `json:"name"`
	// Role 描述块的稳定性和用途。
	Role ContextBlockRole `json:"role"`
	// MessageCount 是该块贡献的消息数量。
	MessageCount int `json:"messageCount"`
}

// DefaultContextManager 负责默认上下文组装，并委托压缩器处理模型调用前上下文治理。
type DefaultContextManager struct {
	Compressor ContextCompressor
}

// PrepareRunContext 在 run 开始时组装并冻结基础上下文。
func (m DefaultContextManager) PrepareRunContext(ctx context.Context, runtime *Runtime, state *domain.AgentState) error {
	messages, _ := m.assembleRunContext(ctx, runtime, state)
	state.RunContextMessages = messages
	state.RunContextSourceMessageCount = len(state.Messages)
	return nil
}

// ModelMessages 在每次模型调用前从冻结上下文和 run 内新增消息生成模型可见消息。
func (m DefaultContextManager) ModelMessages(ctx context.Context, runtime *Runtime, state *domain.AgentState) ([]domain.Message, error) {
	baseMessages := runContextMessages(state)
	baseMessages, err := m.contextCompressor().Compress(ctx, runtime, state, baseMessages)
	if err != nil {
		return nil, err
	}
	return sanitizeToolMessageSequence(baseMessages), nil
}

func (m DefaultContextManager) contextCompressor() ContextCompressor {
	if m.Compressor != nil {
		return m.Compressor
	}
	return DefaultContextCompressor{}
}

func (m DefaultContextManager) assembleRunContext(ctx context.Context, runtime *Runtime, state *domain.AgentState) ([]domain.Message, []ContextBlock) {
	baseMessages := append([]domain.Message(nil), state.Messages...)
	messages := make([]domain.Message, 0, len(baseMessages)+1)
	blocks := make([]ContextBlock, 0, 2)
	if runtime == nil {
		return baseMessages, nil
	}
	systemText := runtime.systemPrompt(state)
	if systemText != "" {
		messages = append(messages, domain.Message{
			ID:             "system-stable-context",
			ConversationID: state.Conversation.ID,
			AgentID:        state.AgentConfig.ID,
			Role:           domain.RoleSystem,
			Content:        textContent(systemText),
		})
		blocks = append(blocks, ContextBlock{
			Name:         "system_prompt",
			Role:         ContextBlockStable,
			MessageCount: 1,
		})
	}
	if len(baseMessages) > 0 {
		messages = append(messages, baseMessages...)
		blocks = append(blocks, ContextBlock{
			Name:         "conversation_messages",
			Role:         ContextBlockConversation,
			MessageCount: len(baseMessages),
		})
	}
	return messages, blocks
}

func runContextMessages(state *domain.AgentState) []domain.Message {
	if state == nil {
		return nil
	}
	if len(state.RunContextMessages) == 0 {
		return append([]domain.Message(nil), state.Messages...)
	}
	messages := append([]domain.Message(nil), state.RunContextMessages...)
	offset := state.RunContextSourceMessageCount
	if offset < 0 || offset > len(state.Messages) {
		offset = len(state.Messages)
	}
	if len(state.Messages) > offset {
		messages = append(messages, state.Messages[offset:]...)
	}
	return messages
}
