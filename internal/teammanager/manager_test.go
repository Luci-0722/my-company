package teammanager

import (
	"context"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func TestConversationTeamFromConfigBuildsTeamSnapshot(t *testing.T) {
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
		ID:              "product",
		Name:            "产品团队",
		Enabled:         true,
		LeaderAgentType: "main",
		AgentTypes:      []domain.TeamAgentConfig{{Type: "main"}},
	})
	if err != nil {
		t.Fatalf("ConversationTeamFromConfig() error = %v", err)
	}
	if team.TemplateID != "product" || team.Name != "产品团队" || team.LeaderAgentType != "main" || len(team.AgentTypes) != 1 {
		t.Fatalf("团队快照不正确: %#v", team)
	}
}

func TestInitialParticipantsAssignsRandomOfficeAppearance(t *testing.T) {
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
		TemplateID:      "product",
		Name:            "产品团队",
		LeaderAgentType: "main",
		AgentTypes:      []domain.TeamAgentConfig{{Type: "main"}},
	}, time.Now().UTC())
	if err != nil {
		t.Fatalf("InitialParticipants() error = %v", err)
	}
	if len(participants) != 1 {
		t.Fatalf("参与者数量 = %d, want 1", len(participants))
	}
	if !containsOfficeAppearance(participants[0].Appearance) {
		t.Fatalf("参与者没有随机分配有效员工形象: %#v", participants[0])
	}
	if participants[0].Gender != domain.EmployeeGenderFromAppearance(participants[0].Appearance) {
		t.Fatalf("参与者性别没有按形象写入: %#v", participants[0])
	}
}

func containsOfficeAppearance(value string) bool {
	for _, appearance := range officeAppearances {
		if appearance == value {
			return true
		}
	}
	return false
}

func TestInitialParticipantsCreatesOnlyTeamLeader(t *testing.T) {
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
		TemplateID:      "dev",
		Name:            "内置团队",
		LeaderAgentType: "main",
		AgentTypes: []domain.TeamAgentConfig{
			{Type: "explore"},
			{Type: "main"},
			{Type: "verify"},
		},
	}, time.Now().UTC())
	if err != nil {
		t.Fatalf("InitialParticipants() error = %v", err)
	}
	if len(participants) != 1 {
		t.Fatalf("参与者数量 = %d, want 1: %#v", len(participants), participants)
	}
	if participants[0].Type != "main" || !participants[0].IsLeader {
		t.Fatalf("团队负责人 = %#v", participants[0])
	}
}

func TestInitialParticipantsCreatesAutoJoinPositions(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	settings := domain.DefaultSettings()
	settings.Agents.Items = []domain.AgentConfig{
		{ID: "main", Name: "主 Agent", Enabled: true},
		{ID: "explore", Name: "探索 Agent", Enabled: true},
		{ID: "verify", Name: "验证 Agent", Enabled: true},
	}
	if err := mem.SaveSettings(ctx, settings); err != nil {
		t.Fatalf("SaveSettings() error = %v", err)
	}

	participants, err := New(mem).InitialParticipants(ctx, domain.ConversationTeam{
		TemplateID:      "dev",
		Name:            "内置团队",
		LeaderAgentType: "main",
		AgentTypes: []domain.TeamAgentConfig{
			{Type: "explore", AutoJoin: true},
			{Type: "main"},
			{Type: "verify"},
		},
	}, time.Now().UTC())
	if err != nil {
		t.Fatalf("InitialParticipants() error = %v", err)
	}
	if len(participants) != 2 {
		t.Fatalf("参与者数量 = %d, want 2: %#v", len(participants), participants)
	}
	if participants[0].Type != "main" || !participants[0].IsLeader || participants[1].Type != "explore" || participants[1].IsLeader {
		t.Fatalf("自动招聘参与者 = %#v", participants)
	}
}

func TestInitialParticipantsCreatesConfiguredInitialCount(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	settings := domain.DefaultSettings()
	settings.Agents.Items = []domain.AgentConfig{
		{ID: "main", Name: "主 Agent", Enabled: true},
		{ID: "verify", Name: "验证 Agent", Enabled: true},
	}
	if err := mem.SaveSettings(ctx, settings); err != nil {
		t.Fatalf("SaveSettings() error = %v", err)
	}

	participants, err := New(mem).InitialParticipants(ctx, domain.ConversationTeam{
		TemplateID:      "dev",
		Name:            "内置团队",
		LeaderAgentType: "main",
		AgentTypes: []domain.TeamAgentConfig{
			{Type: "main", AutoJoin: true, InitialCount: 1},
			{Type: "verify", AutoJoin: true, InitialCount: 2},
		},
	}, time.Now().UTC())
	if err != nil {
		t.Fatalf("InitialParticipants() error = %v", err)
	}
	if len(participants) != 3 {
		t.Fatalf("参与者数量 = %d, want 3: %#v", len(participants), participants)
	}
	verifyCount := 0
	for _, participant := range participants {
		if participant.Type == "verify" {
			verifyCount++
		}
	}
	if verifyCount != 2 {
		t.Fatalf("验证 Agent 数量 = %d, want 2: %#v", verifyCount, participants)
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
