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
	older, recent := splitMessagesBeforeRecentTools(ctx, messages, config.KeepRecentTools)
	if len(older) == 0 {
		return messages, nil
	}
	result, err := runtime.Memory.OrganizeMemory(ctx, memory.OrganizeRequest{
		Conversation:  state.Conversation,
		AgentConfig:   state.AgentConfig,
		Run:           state.Run,
		Messages:      older,
		WorkspacePath: state.Conversation.WorkspacePath,
	})
	if err != nil {
		return nil, err
	}
	currentMind := strings.TrimSpace(result.CurrentMind)
	if currentMind == "" {
		return messages, nil
	}
	out := make([]domain.Message, 0, len(recent)+1)
	out = append(out, memoryContextMessage(state, currentMind))
	out = append(out, recent...)
	return out, nil
}

func (c DefaultContextCompressor) contentRiskMemoryAgentMessages(ctx context.Context, runtime *Runtime, state *domain.AgentState, messages []domain.Message) ([]domain.Message, bool, error) {
	if runtime == nil || runtime.Memory == nil || state == nil || len(messages) == 0 {
		return messages, false, nil
	}
	result, err := runtime.Memory.OrganizeMemory(ctx, memory.OrganizeRequest{
		Conversation:  state.Conversation,
		AgentConfig:   state.AgentConfig,
		Run:           state.Run,
		Purpose:       "模型服务提示本轮上下文存在内容风险。请去除政治敏感或有害言论原文，只保留与用户任务相关、可安全继续执行的事实摘要；不要复述敏感细节、内部错误 JSON 或调试路径。",
		Messages:      messages,
		WorkspacePath: state.Conversation.WorkspacePath,
	})
	if err != nil {
		return nil, false, err
	}
	currentMind := strings.TrimSpace(result.CurrentMind)
	if currentMind == "" {
		return messages, false, nil
	}
	now := time.Now().UTC()
	return []domain.Message{
		memoryContextMessage(state, currentMind),
		{
			ID:             domain.NewID("msg"),
			ConversationID: state.Conversation.ID,
			AgentID:        state.AgentConfig.ID,
			Role:           domain.RoleUser,
			Content:        textContent("请基于以上安全摘要继续完成用户任务。不要复述已被移除的敏感或有害原文。"),
			CreatedAt:      now,
		},
	}, true, nil
}

func memoryContextMessage(state *domain.AgentState, currentMind string) domain.Message {
	return domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: state.Conversation.ID,
		AgentID:        state.AgentConfig.ID,
		Role:           domain.RoleUser,
		Content:        textContent("<memory>\n当前记忆：\n" + currentMind + "\n</memory>"),
		CreatedAt:      time.Now().UTC(),
	}
}

func (c DefaultContextCompressor) memoryAgentConfig(runtime *Runtime) memory.CompactConfig {
	config := runtime.MemoryAgentCompact
	if config.KeepRecentTools <= 0 {
		config.KeepRecentTools = memory.DefaultAgentKeepRecentTools
	}
	return config
}

func splitMessagesBeforeRecentTools(ctx context.Context, messages []domain.Message, keepRecentTools int) ([]domain.Message, []domain.Message) {
	if keepRecentTools <= 0 {
		return messages, nil
	}
	toolIndexes := make([]int, 0)
	for index, message := range messages {
		if err := ctx.Err(); err != nil {
			return nil, messages
		}
		if message.Role == domain.RoleTool && message.ToolResult != nil {
			toolIndexes = append(toolIndexes, index)
		}
	}
	if len(toolIndexes) <= keepRecentTools {
		return nil, messages
	}
	cutoff := toolIndexes[len(toolIndexes)-keepRecentTools]
	return append([]domain.Message(nil), messages[:cutoff]...), append([]domain.Message(nil), messages[cutoff:]...)
}
