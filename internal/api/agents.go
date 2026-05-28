package api

import "nocode_go/internal/domain"

func conversationHasAgent(conversation domain.Conversation, agentID string) bool {
	for _, agent := range conversation.Participants {
		if agent.ID == agentID {
			return true
		}
	}
	return false
}

func conversationDefaultAgentID(conversation domain.Conversation) string {
	if len(conversation.Participants) > 0 {
		return conversation.Participants[0].ID
	}
	return ""
}
