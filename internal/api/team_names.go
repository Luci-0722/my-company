package api

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"nocode_go/internal/domain"
)

var errDuplicateTeamName = errors.New("team name already exists")

func requestedConversationTeamName(team domain.ConversationTeam, requestedName string) string {
	name := strings.TrimSpace(requestedName)
	if name != "" {
		return name
	}
	return strings.TrimSpace(team.Name)
}

func (s *Server) ensureUniqueConversationTeamName(ctx context.Context, workspacePath string, teamName string, excludeID domain.ID) error {
	workspacePath = strings.TrimSpace(workspacePath)
	name := strings.TrimSpace(teamName)
	if name == "" {
		return nil
	}
	conversations, err := s.store.ListConversations(ctx)
	if err != nil {
		return err
	}
	for _, conversation := range conversations {
		if conversation.ID == excludeID || conversation.Kind == domain.ConversationKindCompany {
			continue
		}
		if strings.TrimSpace(conversation.WorkspacePath) == workspacePath && strings.TrimSpace(conversation.Team.Name) == name {
			return fmt.Errorf("%w: %s/%s", errDuplicateTeamName, workspacePath, name)
		}
	}
	return nil
}
