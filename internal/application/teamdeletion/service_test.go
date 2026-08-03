package teamdeletion

import (
	"context"
	"errors"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func TestDeleteByTeamIDDeletesConversationAndDeactivatesEmployees(t *testing.T) {
	ctx := context.Background()
	st, conversation, employee := seedTeamDeletionStore(t, ctx)
	deleted, err := DeleteByTeamID(ctx, st, conversation.TeamID, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if deleted.ID != conversation.ID {
		t.Fatalf("deleted = %#v", deleted)
	}
	if _, err := st.GetConversation(ctx, conversation.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("GetConversation() error = %v", err)
	}
	got, err := st.GetEmployee(ctx, employee.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.EmployeeStatusInactive {
		t.Fatalf("employee status = %q", got.Status)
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
	_, err := DeleteByTeamID(ctx, st, "T0001", now)
	if !errors.Is(err, ErrProtectedConversation) {
		t.Fatalf("error = %v", err)
	}
}

func TestDeleteByTeamIDRollsBackEmployeeStatusWhenConversationDeleteFails(t *testing.T) {
	ctx := context.Background()
	st, conversation, employee := seedTeamDeletionStore(t, ctx)
	deleteErr := errors.New("delete failed")
	failing := failingDeleteStore{Store: st, err: deleteErr}
	_, err := DeleteByTeamID(ctx, failing, conversation.TeamID, time.Now().UTC())
	if !errors.Is(err, deleteErr) {
		t.Fatalf("error = %v", err)
	}
	got, getErr := st.GetEmployee(ctx, employee.ID)
	if getErr != nil {
		t.Fatal(getErr)
	}
	if got.Status != domain.EmployeeStatusActive {
		t.Fatalf("employee status = %q", got.Status)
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
