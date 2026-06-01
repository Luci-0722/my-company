package runtime

import (
	"context"
	"time"

	"nocode_go/internal/domain"
)

// ContextManager 负责运行时上下文生命周期：run 开始组装，model turn 前生成可见消息，run 结束后沉淀。
type ContextManager interface {
	PrepareRunContext(ctx context.Context, runtime *Runtime, state *domain.AgentState) error
	ModelMessages(ctx context.Context, runtime *Runtime, state *domain.AgentState) ([]domain.Message, error)
	FinishRunContext(ctx context.Context, runtime *Runtime, state *domain.AgentState) error
}

// DefaultContextManager 负责默认上下文组装，并委托压缩器处理模型调用前上下文治理。
type DefaultContextManager struct {
	Compressor ContextCompressor
}

// PrepareRunContext 在 run 开始时组装并冻结基础上下文。
func (m DefaultContextManager) PrepareRunContext(ctx context.Context, runtime *Runtime, state *domain.AgentState) error {
	messages, blocks := m.assembleRunContext(ctx, runtime, state)
	state.RunContextSnapshot = domain.RunContextSnapshot{
		RunID:              state.Run.ID,
		Blocks:             blocks,
		Messages:           messages,
		SourceMessageCount: len(state.Messages),
		CreatedAt:          time.Now().UTC(),
	}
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

// FinishRunContext 预留 run 结束后的上下文沉淀入口。
func (m DefaultContextManager) FinishRunContext(ctx context.Context, runtime *Runtime, state *domain.AgentState) error {
	return nil
}

func (m DefaultContextManager) contextCompressor() ContextCompressor {
	if m.Compressor != nil {
		return m.Compressor
	}
	return DefaultContextCompressor{}
}

func (m DefaultContextManager) assembleRunContext(ctx context.Context, runtime *Runtime, state *domain.AgentState) ([]domain.Message, []domain.ContextBlock) {
	baseMessages := append([]domain.Message(nil), state.Messages...)
	messages := make([]domain.Message, 0, len(baseMessages)+1)
	blocks := make([]domain.ContextBlock, 0, 2)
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
		blocks = append(blocks, domain.ContextBlock{
			Name:         "system_prompt",
			Role:         domain.ContextBlockStable,
			MessageCount: 1,
		})
	}
	if len(baseMessages) > 0 {
		messages = append(messages, baseMessages...)
		blocks = append(blocks, domain.ContextBlock{
			Name:         "conversation_messages",
			Role:         domain.ContextBlockConversation,
			MessageCount: len(baseMessages),
		})
	}
	return messages, blocks
}

func runContextMessages(state *domain.AgentState) []domain.Message {
	if state == nil {
		return nil
	}
	if len(state.RunContextSnapshot.Messages) == 0 {
		return append([]domain.Message(nil), state.Messages...)
	}
	messages := append([]domain.Message(nil), state.RunContextSnapshot.Messages...)
	offset := state.RunContextSnapshot.SourceMessageCount
	if offset < 0 || offset > len(state.Messages) {
		offset = len(state.Messages)
	}
	if len(state.Messages) > offset {
		messages = append(messages, state.Messages[offset:]...)
	}
	return messages
}
