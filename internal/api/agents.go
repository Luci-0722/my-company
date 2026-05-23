package api

import (
	"context"
	"time"

	"nocode_go/internal/agentmanager"
	"nocode_go/internal/domain"
)

func conversationAgentFromConfig(manager agentmanager.Manager, ctx context.Context, agentID string, invitedAt time.Time) domain.ConversationAgent {
	config, err := manager.FindEnabled(ctx, agentID)
	if err != nil {
		return domain.ConversationAgent{ID: agentID, Type: agentID, Name: agentID, InvitedAt: invitedAt}
	}
	return domain.ConversationAgent{
		ID:          config.ID,
		Type:        config.ID,
		Name:        config.Name,
		Description: config.Description,
		InvitedAt:   invitedAt,
	}
}

func conversationHasAgent(conversation domain.Conversation, agentID string) bool {
	for _, agent := range conversation.Agents {
		if agent.ID == agentID {
			return true
		}
	}
	return false
}
