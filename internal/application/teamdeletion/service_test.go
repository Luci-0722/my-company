package teamdeletion

import (
	"context"
	"errors"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func TestDeleteByTeamIDDeletesConversationAndEmployees(t *testing.T) {
	ctx := context.Background()
	st, conversation, employee := seedTeamDeletionStore(t, ctx)
	deleted, err := DeleteByTeamID(ctx, st, conversation.TeamID)
	if err != nil {
		t.Fatal(err)
	}
	if deleted.ID != conversation.ID {
		t.Fatalf("deleted = %#v", deleted)
	}
	if _, err := st.GetConversation(ctx, conversation.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetConversation() error = %v", err)
	}
	if _, err := st.GetEmployee(ctx, employee.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetEmployee() error = %v", err)
	}
}

func TestDeleteByTeamIDRejectsCompanyConversation(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemoryStore()
	now := time.Now().UTC()
	if err := st.CreateConversation(ctx, domain.Conversation{
		ID: "conv-company", TeamID: "T0001", Kind: domain.ConversationKindCompany,
		Team: domain.ConversationTeam{Name: "董事长办公室"}, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	_, err := DeleteByTeamID(ctx, st, "T0001")
	if !errors.Is(err, ErrProtectedConversation) {
		t.Fatalf("error = %v", err)
	}
}

func TestDeleteByTeamIDRestoresEmployeesWhenConversationDeleteFails(t *testing.T) {
	ctx := context.Background()
	st, conversation, employee := seedTeamDeletionStore(t, ctx)
	deleteErr := errors.New("delete failed")
	failing := failingDeleteStore{Store: st, err: deleteErr}
	_, err := DeleteByTeamID(ctx, failing, conversation.TeamID)
	if !errors.Is(err, deleteErr) {
		t.Fatalf("error = %v", err)
	}
	got, getErr := st.GetEmployee(ctx, employee.ID)
	if getErr != nil {
		t.Fatal(getErr)
	}
	if got.ID != employee.ID || got.ConversationID != employee.ConversationID {
		t.Fatalf("employee = %#v", got)
	}
}

func TestDeleteByTeamIDKeepsEmployeeFromAnotherConversationWithSameTeamID(t *testing.T) {
	ctx := context.Background()
	st, conversation, _ := seedTeamDeletionStore(t, ctx)
	now := time.Now().UTC()
	assistant := domain.Employee{
		ID: "0002", ConversationID: "conv-company", TeamID: conversation.TeamID,
		Name: "苏晚", Role: domain.EmployeeRoleExecutiveAssistant, Status: domain.EmployeeStatusActive,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := st.CreateEmployee(ctx, assistant); err != nil {
		t.Fatal(err)
	}

	if _, err := DeleteByTeamID(ctx, st, conversation.TeamID); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetEmployee(ctx, assistant.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.ConversationID != assistant.ConversationID || got.Status != domain.EmployeeStatusActive {
		t.Fatalf("employee = %#v", got)
	}
}

type failingDeleteStore struct {
	store.Store
	err error
}

func (s failingDeleteStore) DeleteConversation(context.Context, domain.ID) error {
	return s.err
}

func seedTeamDeletionStore(t *testing.T, ctx context.Context) (*store.MemoryStore, domain.Conversation, domain.Employee) {
	t.Helper()
	st := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID: "conv-team", TeamID: "T0002", Kind: domain.ConversationKindTeam,
		Team: domain.ConversationTeam{Name: "研发团队"}, CreatedAt: now, UpdatedAt: now,
	}
	if err := st.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	employee := domain.Employee{
		ID: "0001", ConversationID: conversation.ID, TeamID: conversation.TeamID, TeamName: conversation.Team.Name,
		Name: "林舟", Role: domain.EmployeeRoleTeamLeader, Status: domain.EmployeeStatusActive, CreatedAt: now, UpdatedAt: now,
	}
	if err := st.CreateEmployee(ctx, employee); err != nil {
		t.Fatal(err)
	}
	return st, conversation, employee
}
