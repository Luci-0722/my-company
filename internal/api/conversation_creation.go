package api

import (
	"context"
	"fmt"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/employees"
	"nocode_go/internal/groups"
	"nocode_go/internal/teammanager"
	"nocode_go/internal/teams"
)

const (
	conversationCreationModeEmpty    = "empty"
	conversationCreationModeTemplate = "template"
)

func normalizeConversationCreationMode(value string) (string, error) {
	mode := strings.TrimSpace(value)
	switch mode {
	case conversationCreationModeEmpty, conversationCreationModeTemplate:
		return mode, nil
	default:
		return "", fmt.Errorf("请选择空团队或团队模版")
	}
}

func (s *Server) createTeamConversation(ctx context.Context, workspacePath string, teamName string, creationMode string, teamTemplateID string, now time.Time) (domain.Conversation, error) {
	mode, err := normalizeConversationCreationMode(creationMode)
	if err != nil {
		return domain.Conversation{}, err
	}
	manager := teammanager.New(s.store)
	var conversationTeam domain.ConversationTeam
	var participants []domain.ConversationAgent
	if mode == conversationCreationModeTemplate {
		teamTemplateID = strings.TrimSpace(teamTemplateID)
		if teamTemplateID == "" {
			return domain.Conversation{}, fmt.Errorf("请选择团队模版")
		}
		teamConfig, err := manager.Resolve(ctx, teamTemplateID)
		if err != nil {
			return domain.Conversation{}, fmt.Errorf("未知团队模版: %s", teamTemplateID)
		}
		if err := validateCreateConversationTeamTemplate(teamConfig); err != nil {
			return domain.Conversation{}, err
		}
		conversationTeam, err = manager.ConversationTeamFromConfig(ctx, teamConfig)
		if err != nil {
			return domain.Conversation{}, err
		}
		participants, err = manager.InitialParticipants(ctx, conversationTeam, now)
		if err != nil {
			return domain.Conversation{}, err
		}
	} else {
		settings, err := s.store.GetSettings(ctx)
		if err != nil {
			return domain.Conversation{}, err
		}
		agentTypes := make([]domain.TeamAgentConfig, 0, len(settings.Agents.Items))
		for _, config := range settings.Agents.Items {
			if !config.Enabled || !domain.AgentUserVisible(config) || strings.TrimSpace(config.ID) == "" {
				continue
			}
			agentTypes = append(agentTypes, domain.TeamAgentConfig{Type: strings.TrimSpace(config.ID)})
		}
		conversationTeam = domain.ConversationTeam{Name: teamName, AgentTypes: agentTypes}
	}
	conversationTeam.Name = teamName
	conversationID := domain.NewID("conv")
	conversation := domain.Conversation{
		ID:            conversationID,
		Kind:          domain.ConversationKindTeam,
		Title:         teamName,
		ThreadID:      domain.NewID("thread"),
		Team:          conversationTeam,
		Participants:  participants,
		WorkspacePath: workspacePath,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	conversation, err = groups.AssignConversationGroupID(ctx, s.store, conversation)
	if err != nil {
		return domain.Conversation{}, err
	}
	conversation, err = teams.AssignTeamID(ctx, s.store, conversation)
	if err != nil {
		return domain.Conversation{}, err
	}
	conversation, err = employees.BindConversationParticipants(ctx, s.store, conversation, now)
	if err != nil {
		return domain.Conversation{}, err
	}
	if err := s.store.CreateConversation(ctx, conversation); err != nil {
		return domain.Conversation{}, err
	}
	return conversation, nil
}
