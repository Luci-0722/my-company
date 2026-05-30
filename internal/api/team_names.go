package api

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"nocode_go/internal/domain"
)

var errDuplicateTeamName = errors.New("团队名称已存在")
var errTeamNameRequired = errors.New("请输入团队名称")
var errHiddenTeamTemplateForbidden = errors.New("创建团队不能选择隐藏团队模版")

func validateCreateConversationTeamName(requestedName string) (string, error) {
	name := strings.TrimSpace(requestedName)
	if name == "" {
		return "", errTeamNameRequired
	}
	return name, nil
}

func validateCreateConversationTeamTemplate(team domain.TeamConfig) error {
	if !domain.TeamUserVisible(team) {
		return errHiddenTeamTemplateForbidden
	}
	return nil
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
			return fmt.Errorf("%w：%s", errDuplicateTeamName, name)
		}
	}
	return nil
}
