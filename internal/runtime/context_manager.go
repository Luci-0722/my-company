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

// DefaultContextManager 使用默认组装器，并复用 runtime 现有压缩和裁剪策略。
type DefaultContextManager struct {
	Assembler ContextAssembler
}

// PrepareRunContext 在 run 开始时组装并冻结基础上下文。
func (m DefaultContextManager) PrepareRunContext(ctx context.Context, runtime *Runtime, state *domain.AgentState) error {
	assembly, err := m.contextAssembler().AssembleRunContext(ctx, runtime, state)
	if err != nil {
		return err
	}
	state.RunContextMessages = append([]domain.Message(nil), assembly.Messages...)
	state.RunContextSourceMessageCount = len(state.Messages)
	return nil
}

// ModelMessages 在每次模型调用前从冻结上下文和 run 内新增消息生成模型可见消息。
func (m DefaultContextManager) ModelMessages(ctx context.Context, runtime *Runtime, state *domain.AgentState) ([]domain.Message, error) {
	baseMessages := runContextMessages(state)
	baseMessages, err := runtime.autoCompactMessages(ctx, state, baseMessages)
	if err != nil {
		return nil, err
	}
	baseMessages, err = runtime.microcompactMessages(ctx, state, baseMessages)
	if err != nil {
		return nil, err
	}
	return sanitizeToolMessageSequence(baseMessages), nil
}

func (m DefaultContextManager) contextAssembler() ContextAssembler {
	if m.Assembler != nil {
		return m.Assembler
	}
	return DefaultContextAssembler{}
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
