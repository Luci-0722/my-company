package teammanager

import (
	"context"
	"testing"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func TestConversationTeamFromConfigCopiesUserIdentity(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	settings := domain.DefaultSettings()
	settings.Agents.Items = []domain.AgentConfig{
		{ID: "main", Name: "主 Agent", Enabled: true},
	}
	if err := mem.SaveSettings(ctx, settings); err != nil {
		t.Fatalf("SaveSettings() error = %v", err)
	}

	team, err := New(mem).ConversationTeamFromConfig(ctx, domain.TeamConfig{
		ID:               "product",
		Name:             "产品团队",
		Enabled:          true,
		DefaultAgentType: "main",
		AgentTypes:       []domain.TeamAgentConfig{{Type: "main"}},
		UserIdentity: domain.UserIdentitySettings{
			Name:        "陆总",
			Role:        "产品负责人",
			Description: "负责需求优先级。",
		},
	})
	if err != nil {
		t.Fatalf("ConversationTeamFromConfig() error = %v", err)
	}
	if team.UserIdentity.Name != "陆总" || team.UserIdentity.Role != "产品负责人" || team.UserIdentity.Description != "负责需求优先级。" {
		t.Fatalf("团队快照没有保留用户身份: %#v", team.UserIdentity)
	}
}
