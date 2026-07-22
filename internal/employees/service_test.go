package employees

import (
	"context"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func TestBindConversationParticipantsAssignsShortEmployeeIDs(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	settings := domain.DefaultSettings()
	settings.Agents.Items = []domain.AgentConfig{
		{ID: "main", Name: "负责人", Enabled: true, SystemPrompt: "你负责团队。"},
		{ID: "general", Name: "员工", Enabled: true, SystemPrompt: "你负责执行任务。"},
	}
	if err := mem.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID: "conv-dev",
		Team: domain.ConversationTeam{
			TemplateID: "dev",
			Name:       "内置团队",
		},
		Participants: []domain.ConversationAgent{
			{ID: "main", Type: "main", Name: "负责人", IsLeader: true, JoinedAt: now},
			{ID: "worker", Type: "general", Name: "员工", JoinedAt: now},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}

	updated, err := BindConversationParticipants(ctx, mem, conversation, now)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Participants[0].EmployeeID != "0001" || updated.Participants[1].EmployeeID != "0002" {
		t.Fatalf("employee ids = %q, %q", updated.Participants[0].EmployeeID, updated.Participants[1].EmployeeID)
	}
	if updated.Participants[0].Role != domain.EmployeeRoleTeamLeader || updated.Participants[1].Role != domain.EmployeeRoleEmployee {
		t.Fatalf("employee roles = %q, %q", updated.Participants[0].Role, updated.Participants[1].Role)
	}
}

func TestChairmanEmployeeIDIsReserved(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	employee := domain.Employee{
		Name:   "董事长",
		Title:  "董事长",
		Role:   domain.EmployeeRoleChairman,
		Status: domain.EmployeeStatusActive,
	}

	assigned, err := AssignEmployeeID(ctx, mem, employee)
	if err != nil {
		t.Fatal(err)
	}
	if assigned.ID != ChairmanEmployeeID {
		t.Fatalf("chairman id = %q", assigned.ID)
	}
}
