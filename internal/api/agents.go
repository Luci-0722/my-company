package api

import "nocode_go/internal/domain"

func conversationHasAgent(conversation domain.Conversation, agentID string) bool {
	for _, agent := range conversation.Team.Agents {
		if agent.ID == agentID {
			return true
		}
	}
	return false
}
