package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"nocode_go/internal/domain"
)

func TestPermissionRecordStores(t *testing.T) {
	tests := []struct {
		name string
		open func(*testing.T) Store
	}{
		{name: "memory", open: func(*testing.T) Store { return NewMemoryStore() }},
		{name: "json", open: func(t *testing.T) Store {
			st, err := NewJSONFileStore(t.TempDir())
			if err != nil {
				t.Fatalf("NewJSONFileStore() error = %v", err)
			}
			return st
		}},
		{name: "sqlite", open: func(t *testing.T) Store {
			dir := t.TempDir()
			st, err := NewSQLiteStoreWithConfig(filepath.Join(dir, "state.db"), filepath.Join(dir, "config.yaml"))
			if err != nil {
				t.Fatalf("NewSQLiteStoreWithConfig() error = %v", err)
			}
			return st
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			testPermissionRecordStore(t, test.open(t))
		})
	}
}

func testPermissionRecordStore(t *testing.T, st Store) {
	t.Helper()
	ctx := context.Background()
	base := time.Date(2026, 8, 4, 9, 0, 0, 0, time.UTC)
	for _, record := range []domain.PermissionRecord{
		permissionRecordFixture("perm-new", base.Add(time.Minute)),
		permissionRecordFixture("perm-old", base),
	} {
		if err := st.CreatePermissionRecord(ctx, record); err != nil {
			t.Fatalf("CreatePermissionRecord(%s) error = %v", record.Request.ID, err)
		}
	}

	pending, err := st.ListPermissionRecords(ctx, domain.PermissionRecordStatePending)
	if err != nil {
		t.Fatalf("ListPermissionRecords(pending) error = %v", err)
	}
	if len(pending) != 2 || pending[0].Request.ID != "perm-old" || pending[1].Request.ID != "perm-new" {
		t.Fatalf("pending order = %#v", pending)
	}

	old, err := st.GetPermissionRecord(ctx, "perm-old")
	if err != nil {
		t.Fatalf("GetPermissionRecord() error = %v", err)
	}
	old.Status = domain.PermissionRecordRejected
	old.Reason = "风险过高"
	old.ResolvedAt = base.Add(2 * time.Minute)
	if err := st.UpdatePermissionRecord(ctx, old); err != nil {
		t.Fatalf("UpdatePermissionRecord() error = %v", err)
	}

	newer, err := st.GetPermissionRecord(ctx, "perm-new")
	if err != nil {
		t.Fatalf("GetPermissionRecord() error = %v", err)
	}
	newer.Status = domain.PermissionRecordApproved
	newer.Reason = "允许本次"
	newer.ResolvedAt = base.Add(3 * time.Minute)
	if err := st.UpdatePermissionRecord(ctx, newer); err != nil {
		t.Fatalf("UpdatePermissionRecord() error = %v", err)
	}

	handled, err := st.ListPermissionRecords(ctx, domain.PermissionRecordStateHandled)
	if err != nil {
		t.Fatalf("ListPermissionRecords(handled) error = %v", err)
	}
	if len(handled) != 2 || handled[0].Request.ID != "perm-new" || handled[1].Request.ID != "perm-old" {
		t.Fatalf("handled order = %#v", handled)
	}
	if handled[1].Reason != "风险过高" {
		t.Fatalf("handled reason = %q", handled[1].Reason)
	}
}

func permissionRecordFixture(id domain.ID, createdAt time.Time) domain.PermissionRecord {
	return domain.PermissionRecord{
		Request: domain.PermissionRequest{
			ID: id, RunID: "run-1", ConversationID: "conversation-1", AgentID: "agent-1",
			ToolCall:      domain.ToolCall{ID: domain.NewID("call"), Name: "shell", Arguments: map[string]any{"command": "pwd"}},
			ToolSpec:      domain.PermissionToolSpec{Name: "shell", Description: "执行命令", PermissionMode: "ask"},
			WorkspacePath: "/tmp/project", CreatedAt: createdAt,
		},
		Status: domain.PermissionRecordPending,
	}
}
