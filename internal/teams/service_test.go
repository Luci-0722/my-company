package teams

import (
	"context"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func TestNextTeamIDFromUsed(t *testing.T) {
	id, err := NextTeamIDFromUsed(map[domain.ID]bool{"T0001": true})
	if err != nil {
		t.Fatal(err)
	}
	if id != "T0002" {
		t.Fatalf("id = %s, want T0002", id)
	}
}

func TestNextTeamIDIncludesEmployeeTeamIDs(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemoryStore()
	now := time.Now().UTC()
	if err := st.CreateEmployee(ctx, domain.Employee{
		ID: "0001", TeamID: "T0001", Status: domain.EmployeeStatusActive, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	id, err := NextTeamID(ctx, st)
	if err != nil {
		t.Fatal(err)
	}
	if id != "T0002" {
		t.Fatalf("id = %s, want T0002", id)
	}
}

func TestIsTeamID(t *testing.T) {
	for _, value := range []string{"T0001", "t9999"} {
		if !IsTeamID(value) {
			t.Fatalf("IsTeamID(%q) = false, want true", value)
		}
	}
	for _, value := range []string{"0001", "T001", "team:T0001", "G0001"} {
		if IsTeamID(value) {
			t.Fatalf("IsTeamID(%q) = true, want false", value)
		}
	}
}
