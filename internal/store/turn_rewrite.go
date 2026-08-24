package store

import (
	"nocode_go/internal/domain"
)

// validateRewriteTarget 校验目标轮次是否可被原子重写。
// 要求：属于指定会话、状态为 cancelled、来源为 human、且是该 Agent 的最新轮次。
func validateRewriteTarget(conversationID domain.ID, target domain.ConversationTurn, allTurns []domain.ConversationTurn) error {
	if target.ConversationID != conversationID {
		return ErrNotFound
	}
	if target.Status != domain.RunCancelled {
		return ErrRewriteNotCancelled
	}
	if target.Source.Kind != domain.ConversationTurnSourceHuman {
		return ErrRewriteNotHuman
	}
	if target.Source.Channel != "chat" {
		return ErrRewriteNotHuman
	}
	// 该 Agent 在此会话中不存在比 target 更新的轮次。
	for _, turn := range allTurns {
		if turn.ConversationID != conversationID || turn.AgentID != target.AgentID {
			continue
		}
		if turn.ID == target.ID {
			continue
		}
		if turn.CreatedAt.After(target.CreatedAt) || (turn.CreatedAt.Equal(target.CreatedAt) && turn.ID > target.ID) {
			return ErrRewriteNotLatest
		}
	}
	return nil
}

// validateRewriteTriggerMessage 校验旧轮次的触发消息必须是真实用户消息。
func validateRewriteTriggerMessage(message domain.Message, found bool) error {
	if !found || message.ID == "" {
		return ErrNotFound
	}
	if message.Role != domain.RoleUser {
		return ErrRewriteNotHuman
	}
	if message.ContextOnly {
		return ErrRewriteNotHuman
	}
	return nil
}
