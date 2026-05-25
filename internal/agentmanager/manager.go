package agentmanager

import (
	"context"
	"fmt"
	"strings"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

// Manager 负责读取和解析平级 Agent 配置。
type Manager struct {
	store store.Store
}

// New 创建 Agent 配置管理器。
func New(store store.Store) Manager {
	return Manager{store: store}
}

// EnabledAgents 返回所有已启用的 Agent。
func (m Manager) EnabledAgents(ctx context.Context) ([]domain.AgentConfig, error) {
	settings, err := m.settings(ctx)
	if err != nil {
		return nil, err
	}
	agents := make([]domain.AgentConfig, 0, len(settings.Agents.Items))
	for _, agent := range settings.Agents.Items {
		if agent.Enabled {
			agents = append(agents, attachUserIdentity(agent, settings.Agents.UserIdentity))
		}
	}
	return agents, nil
}

// Resolve 返回请求的 Agent；requestedID 为空时使用团队入口 Agent。
func (m Manager) Resolve(ctx context.Context, requestedID string, defaultID string) (domain.AgentConfig, error) {
	settings, err := m.settings(ctx)
	if err != nil {
		return domain.AgentConfig{}, err
	}
	agentID := strings.TrimSpace(requestedID)
	if agentID == "" {
		agentID = strings.TrimSpace(defaultID)
	}
	return findEnabled(settings.Agents.Items, agentID, settings.Agents.UserIdentity)
}

// FindEnabled 返回指定已启用 Agent。
func (m Manager) FindEnabled(ctx context.Context, agentID string) (domain.AgentConfig, error) {
	settings, err := m.settings(ctx)
	if err != nil {
		return domain.AgentConfig{}, err
	}
	return findEnabled(settings.Agents.Items, agentID, settings.Agents.UserIdentity)
}

// ExistsEnabled 判断指定 Agent 是否已启用。
func (m Manager) ExistsEnabled(ctx context.Context, agentID string) bool {
	_, err := m.FindEnabled(ctx, agentID)
	return err == nil
}

func (m Manager) settings(ctx context.Context) (domain.Settings, error) {
	if m.store == nil {
		return domain.Settings{}, fmt.Errorf("missing store")
	}
	return m.store.GetSettings(ctx)
}

func findEnabled(agents []domain.AgentConfig, agentID string, identity domain.UserIdentitySettings) (domain.AgentConfig, error) {
	agentID = strings.TrimSpace(agentID)
	for _, agent := range agents {
		if agent.ID == agentID && agent.Enabled {
			return attachUserIdentity(agent, identity), nil
		}
	}
	return domain.AgentConfig{}, store.ErrNotFound
}

func attachUserIdentity(agent domain.AgentConfig, identity domain.UserIdentitySettings) domain.AgentConfig {
	agent.UserIdentity = identity
	return agent
}
