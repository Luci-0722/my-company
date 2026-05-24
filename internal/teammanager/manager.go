package teammanager

import (
	"context"
	"fmt"
	"strings"
	"time"

	"nocode_go/internal/agentmanager"
	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

// Manager 负责读取和实例化团队配置。
type Manager struct {
	store store.Store
}

// New 创建团队配置管理器。
func New(store store.Store) Manager {
	return Manager{store: store}
}

// Resolve 返回请求的团队；requestedID 为空时使用用户默认团队。
func (m Manager) Resolve(ctx context.Context, requestedID string) (domain.TeamConfig, error) {
	settings, err := m.settings(ctx)
	if err != nil {
		return domain.TeamConfig{}, err
	}
	teamID := strings.TrimSpace(requestedID)
	if teamID == "" {
		teamID = strings.TrimSpace(settings.Teams.DefaultTeamID)
	}
	return findEnabled(settings.Teams.Items, teamID)
}

// ExistsEnabled 判断指定团队是否已启用。
func (m Manager) ExistsEnabled(ctx context.Context, teamID string) bool {
	_, err := m.Resolve(ctx, teamID)
	return err == nil
}

// ConversationTeamFromConfig 按团队配置创建会话团队快照。
func (m Manager) ConversationTeamFromConfig(ctx context.Context, config domain.TeamConfig, now time.Time) (domain.ConversationTeam, error) {
	if strings.TrimSpace(config.ID) == "" {
		return domain.ConversationTeam{}, fmt.Errorf("team id is required")
	}
	agentManager := agentmanager.New(m.store)
	agents := make([]domain.ConversationAgent, 0, len(config.Agents))
	seen := map[string]bool{}
	for _, member := range config.Agents {
		agentType := strings.TrimSpace(member.Type)
		if agentType == "" || seen[agentType] {
			continue
		}
		seen[agentType] = true
		agentConfig, err := agentManager.FindEnabled(ctx, agentType)
		if err != nil {
			return domain.ConversationTeam{}, fmt.Errorf("unknown Agent type in team %s: %s", config.ID, agentType)
		}
		agents = append(agents, domain.ConversationAgent{
			ID:          agentConfig.ID,
			Type:        agentConfig.ID,
			Name:        agentConfig.Name,
			Description: agentConfig.Description,
			InvitedAt:   now,
		})
	}
	if len(agents) == 0 {
		return domain.ConversationTeam{}, fmt.Errorf("team has no enabled Agent: %s", config.ID)
	}
	defaultAgentID := strings.TrimSpace(config.DefaultAgentID)
	if defaultAgentID == "" {
		defaultAgentID = agents[0].ID
	}
	if !hasConversationAgent(agents, defaultAgentID) {
		return domain.ConversationTeam{}, fmt.Errorf("team default Agent is not a member: %s", defaultAgentID)
	}
	return domain.ConversationTeam{
		ID:                    config.ID,
		Name:                  config.Name,
		Description:           config.Description,
		CollaborationProtocol: config.CollaborationProtocol,
		DefaultAgentID:        defaultAgentID,
		Agents:                agents,
	}, nil
}

func (m Manager) settings(ctx context.Context) (domain.Settings, error) {
	if m.store == nil {
		return domain.Settings{}, fmt.Errorf("missing store")
	}
	return m.store.GetSettings(ctx)
}

func findEnabled(teams []domain.TeamConfig, teamID string) (domain.TeamConfig, error) {
	teamID = strings.TrimSpace(teamID)
	for _, team := range teams {
		if team.ID == teamID && team.Enabled {
			return team, nil
		}
	}
	return domain.TeamConfig{}, store.ErrNotFound
}

func hasConversationAgent(agents []domain.ConversationAgent, id string) bool {
	for _, agent := range agents {
		if agent.ID == id {
			return true
		}
	}
	return false
}
