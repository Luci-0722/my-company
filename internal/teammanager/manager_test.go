package teammanager

import (
	"context"
	"testing"
	"time"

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

func TestInitialParticipantsCopiesAgentAppearance(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	settings := domain.DefaultSettings()
	settings.Agents.Items = []domain.AgentConfig{
		{ID: "main", Name: "主 Agent", Enabled: true, Appearance: "style-06"},
	}
	if err := mem.SaveSettings(ctx, settings); err != nil {
		t.Fatalf("SaveSettings() error = %v", err)
	}

	participants, err := New(mem).InitialParticipants(ctx, domain.ConversationTeam{
		ID:               "product",
		Name:             "产品团队",
		DefaultAgentType: "main",
		AgentTypes:       []domain.TeamAgentConfig{{Type: "main"}},
	}, time.Now().UTC())
	if err != nil {
		t.Fatalf("InitialParticipants() error = %v", err)
	}
	if len(participants) != 1 {
		t.Fatalf("参与者数量 = %d, want 1", len(participants))
	}
	if participants[0].Appearance != "style-06" {
		t.Fatalf("参与者没有继承员工形象: %#v", participants[0])
	}
}

func TestInitialParticipantsCreatesEveryTeamAgentWithDefaultFirst(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	settings := domain.DefaultSettings()
	settings.Agents.Items = []domain.AgentConfig{
		{ID: "main", Name: "主 Agent", Enabled: true, Description: "入口"},
		{ID: "explore", Name: "探索 Agent", Enabled: true, Description: "探索"},
		{ID: "verify", Name: "验证 Agent", Enabled: true, Description: "验证"},
	}
	if err := mem.SaveSettings(ctx, settings); err != nil {
		t.Fatalf("SaveSettings() error = %v", err)
	}

	participants, err := New(mem).InitialParticipants(ctx, domain.ConversationTeam{
		ID:               "dev",
		Name:             "开发团队",
		DefaultAgentType: "main",
		AgentTypes: []domain.TeamAgentConfig{
			{Type: "explore"},
			{Type: "main"},
			{Type: "verify"},
		},
	}, time.Now().UTC())
	if err != nil {
		t.Fatalf("InitialParticipants() error = %v", err)
	}
	if len(participants) != 3 {
		t.Fatalf("参与者数量 = %d, want 3: %#v", len(participants), participants)
	}
	gotTypes := []string{participants[0].Type, participants[1].Type, participants[2].Type}
	wantTypes := []string{"main", "explore", "verify"}
	for index := range wantTypes {
		if gotTypes[index] != wantTypes[index] {
			t.Fatalf("参与者顺序 = %#v, want %#v", gotTypes, wantTypes)
		}
	}
}

func TestParticipantNamesAreLargeAndUnique(t *testing.T) {
	if len(participantNames) < 120 {
		t.Fatalf("员工姓名池数量 = %d, want at least 120", len(participantNames))
	}
	seen := map[string]bool{}
	for _, name := range participantNames {
		if name == "" {
			t.Fatal("员工姓名池不能包含空名字")
		}
		if seen[name] {
			t.Fatalf("员工姓名池包含重复名字: %s", name)
		}
		seen[name] = true
	}
}
