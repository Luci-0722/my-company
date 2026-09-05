package permissions

import (
	"context"
	"errors"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func TestInteractiveServicePersistsApprovalOnce(t *testing.T) {
	st := store.NewMemoryStore()
	service := NewInteractiveService()
	service.AttachStore(st)
	request := permissionRequestFixture("perm-approve")
	done := make(chan Decision, 1)
	go func() {
		decision, _ := service.Decide(context.Background(), request)
		done <- decision
	}()
	waitForPermissionStatus(t, st, request.ID, domain.PermissionRecordPending)

	record, err := service.ResolveRecord(context.Background(), request.ID, Decision{Allowed: true, Reason: "当前 Run 允许", Scope: domain.PermissionGrantRun})
	if err != nil {
		t.Fatalf("ResolveRecord() error = %v", err)
	}
	if record.Status != domain.PermissionRecordApproved || record.Reason != "当前 Run 允许" || record.GrantedScope != domain.PermissionGrantRun || record.ResolvedAt.IsZero() {
		t.Fatalf("record = %#v", record)
	}
	select {
	case decision := <-done:
		if !decision.Allowed || decision.Scope != domain.PermissionGrantRun {
			t.Fatalf("decision.Allowed = false")
		}
	case <-time.After(time.Second):
		t.Fatal("permission decision timed out")
	}
	if _, err := service.ResolveRecord(context.Background(), request.ID, Decision{Allowed: false}); !errors.Is(err, ErrAlreadyResolved) {
		t.Fatalf("second ResolveRecord() error = %v, want ErrAlreadyResolved", err)
	}
}

func TestInteractiveServiceCancelsRecordWithRun(t *testing.T) {
	st := store.NewMemoryStore()
	service := NewInteractiveService()
	service.AttachStore(st)
	ctx, cancel := context.WithCancel(context.Background())
	request := permissionRequestFixture("perm-cancel")
	done := make(chan error, 1)
	go func() {
		_, err := service.Decide(ctx, request)
		done <- err
	}()
	waitForPermissionStatus(t, st, request.ID, domain.PermissionRecordPending)
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Decide() error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("permission cancellation timed out")
	}
	record := waitForPermissionStatus(t, st, request.ID, domain.PermissionRecordCancelled)
	if record.Reason == "" || record.ResolvedAt.IsZero() {
		t.Fatalf("cancelled record = %#v", record)
	}
}

func TestInteractiveServiceConcurrentResolutionSucceedsOnce(t *testing.T) {
	st := store.NewMemoryStore()
	service := NewInteractiveService()
	service.AttachStore(st)
	request := permissionRequestFixture("perm-concurrent")
	go func() {
		_, _ = service.Decide(context.Background(), request)
	}()
	waitForPermissionStatus(t, st, request.ID, domain.PermissionRecordPending)

	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			_, err := service.ResolveRecord(context.Background(), request.ID, Decision{Allowed: true, Reason: "允许本次"})
			results <- err
		}()
	}
	close(start)
	succeeded := 0
	alreadyResolved := 0
	for range 2 {
		err := <-results
		switch {
		case err == nil:
			succeeded++
		case errors.Is(err, ErrAlreadyResolved):
			alreadyResolved++
		default:
			t.Fatalf("ResolveRecord() error = %v", err)
		}
	}
	if succeeded != 1 || alreadyResolved != 1 {
		t.Fatalf("concurrent results: succeeded=%d alreadyResolved=%d", succeeded, alreadyResolved)
	}
}

func TestInteractiveServiceInvalidatesStalePendingOnAttach(t *testing.T) {
	st := store.NewMemoryStore()
	request := permissionRequestFixture("perm-stale")
	if err := st.CreatePermissionRecord(context.Background(), domain.PermissionRecord{Request: request, Status: domain.PermissionRecordPending}); err != nil {
		t.Fatalf("CreatePermissionRecord() error = %v", err)
	}

	service := NewInteractiveService()
	service.AttachStore(st)
	record := waitForPermissionStatus(t, st, request.ID, domain.PermissionRecordCancelled)
	if record.Reason != "服务已重启，本次权限申请已失效" {
		t.Fatalf("record.Reason = %q", record.Reason)
	}
}

func permissionRequestFixture(id domain.ID) Request {
	return Request{
		ID: id, RunID: "run-1", ConversationID: "conversation-1", AgentID: "agent-1",
		ToolCall:      domain.ToolCall{ID: domain.NewID("call"), Name: "shell", Arguments: map[string]any{"command": "pwd"}},
		ToolSpec:      ToolSpec{Name: "shell", Description: "执行命令", PermissionMode: "ask"},
		WorkspacePath: "/tmp/project", CreatedAt: time.Now().UTC(),
	}
}

func waitForPermissionStatus(t *testing.T, st store.Store, id domain.ID, status domain.PermissionRecordStatus) domain.PermissionRecord {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		record, err := st.GetPermissionRecord(context.Background(), id)
		if err == nil && record.Status == status {
			return record
		}
		time.Sleep(5 * time.Millisecond)
	}
	record, err := st.GetPermissionRecord(context.Background(), id)
	t.Fatalf("permission %s status = %s, error = %v, want %s", id, record.Status, err, status)
	return domain.PermissionRecord{}
}
