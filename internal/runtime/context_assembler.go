package runtime

import (
	"context"

	"nocode_go/internal/domain"
)

// ContextBlockRole 描述上下文块在模型输入中的职责。
type ContextBlockRole string

const (
	// ContextBlockStable 表示稳定上下文，应该尽量保持顺序和内容不变以利于 prompt cache。
	ContextBlockStable ContextBlockRole = "stable"
	// ContextBlockConversation 表示从当前会话消息派生的动态上下文。
	ContextBlockConversation ContextBlockRole = "conversation"
)

// ContextBlock 是一次模型调用中可审计的上下文组成单元。
type ContextBlock struct {
	// Name 是块的稳定名称。
	Name string `json:"name"`
	// Role 描述块的稳定性和用途。
	Role ContextBlockRole `json:"role"`
	// MessageCount 是该块贡献的消息数量。
	MessageCount int `json:"messageCount"`
}

// ContextAssembly 是 ContextAssembler 的组装结果。
type ContextAssembly struct {
	// Messages 是最终发送给模型的消息视图。
	Messages []domain.Message `json:"messages"`
	// Blocks 记录上下文由哪些块组成，后续可落审计日志。
	Blocks []ContextBlock `json:"blocks,omitempty"`
}

// ContextAssembler 负责把运行时状态组装成本轮模型可见上下文。
type ContextAssembler interface {
	AssembleModelMessages(ctx context.Context, runtime *Runtime, state *domain.AgentState) (ContextAssembly, error)
}

// DefaultContextAssembler 保持现有行为：系统提示在前，当前会话消息经过自动压缩和工具裁剪后在后。
type DefaultContextAssembler struct{}

// AssembleModelMessages 返回本轮模型调用使用的消息视图。
func (DefaultContextAssembler) AssembleModelMessages(ctx context.Context, runtime *Runtime, state *domain.AgentState) (ContextAssembly, error) {
	if runtime == nil {
		return ContextAssembly{}, ErrMissingDependency
	}
	baseMessages, err := runtime.autoCompactMessages(ctx, state, state.Messages)
	if err != nil {
		return ContextAssembly{}, err
	}
	baseMessages, err = runtime.microcompactMessages(ctx, state, baseMessages)
	if err != nil {
		return ContextAssembly{}, err
	}
	baseMessages = sanitizeToolMessageSequence(baseMessages)

	assembly := ContextAssembly{
		Messages: make([]domain.Message, 0, len(baseMessages)+1),
		Blocks:   make([]ContextBlock, 0, 2),
	}
	systemText := runtime.systemPrompt(state)
	if systemText != "" {
		assembly.Messages = append(assembly.Messages, domain.Message{
			ID:             "system-stable-context",
			ConversationID: state.Conversation.ID,
			AgentID:        state.AgentConfig.ID,
			Role:           domain.RoleSystem,
			Content:        textContent(systemText),
		})
		assembly.Blocks = append(assembly.Blocks, ContextBlock{
			Name:         "system_prompt",
			Role:         ContextBlockStable,
			MessageCount: 1,
		})
	}
	if len(baseMessages) > 0 {
		assembly.Messages = append(assembly.Messages, baseMessages...)
		assembly.Blocks = append(assembly.Blocks, ContextBlock{
			Name:         "conversation_messages",
			Role:         ContextBlockConversation,
			MessageCount: len(baseMessages),
		})
	}
	return assembly, nil
}
