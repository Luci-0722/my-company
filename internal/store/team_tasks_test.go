package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"nocode_go/internal/domain"
)

func TestTeamTaskStoresPersistFilterAndRejectStaleRevision(t *testing.T) {
	type taskStore interface {
		CreateTeamTask(context.Context, domain.TeamTask) error
		GetTeamTask(context.Context, domain.ID) (domain.TeamTask, error)
		ListTeamTasks(context.Context, domain.TeamTaskFilter) ([]domain.TeamTask, error)
		UpdateTeamTask(context.Context, domain.TeamTask, int64) error
		UpdateTeamTasks(context.Context, []TeamTaskUpdate) error
		DeleteTeamTasksByConversation(context.Context, domain.ID) error
		GetTeamTaskAgentPlan(context.Context, domain.ID, domain.ID) (domain.TeamTaskAgentPlan, error)
		ListTeamTaskAgentPlans(context.Context, domain.ID) ([]domain.TeamTaskAgentPlan, error)
		SaveTeamTaskAgentPlan(context.Context, domain.TeamTaskAgentPlan, int64) error
	}
	factories := map[string]func(*testing.T) taskStore{
		"memory": func(t *testing.T) taskStore { return NewMemoryStore() },
		"json": func(t *testing.T) taskStore {
			store, err := NewJSONFileStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			return store
		},
		"sqlite": func(t *testing.T) taskStore {
			store, err := NewSQLiteStoreWithConfig(filepath.Join(t.TempDir(), "state.db"), "")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = store.Close() })
			return store
		},
	}
	for name, factory := range factories {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			now := time.Now().UTC()
			store := factory(t)
			active := domain.TeamTask{ID: "task-active", TeamID: "T0001", ConversationID: "conv-1", Title: "交付", AcceptanceCriteria: "测试通过", Status: domain.TeamTaskStatusInProgress, Priority: domain.TeamTaskPriorityHigh, Revision: 1, CreatedAt: now, UpdatedAt: now}
			archived := domain.TeamTask{ID: "task-archived", TeamID: "T0002", ConversationID: "conv-2", Title: "旧任务", AcceptanceCriteria: "完成", Status: domain.TeamTaskStatusArchived, Priority: domain.TeamTaskPriorityNormal, Revision: 1, CreatedAt: now, UpdatedAt: now}
			if err := store.CreateTeamTask(ctx, active); err != nil {
				t.Fatal(err)
			}
			if err := store.CreateTeamTask(ctx, archived); err != nil {
				t.Fatal(err)
			}
			tasks, err := store.ListTeamTasks(ctx, domain.TeamTaskFilter{TeamID: "T0001"})
			if err != nil || len(tasks) != 1 || tasks[0].ID != active.ID {
				t.Fatalf("tasks=%#v err=%v", tasks, err)
			}
			active.Revision = 2
			if err := store.UpdateTeamTask(ctx, active, 1); err != nil {
				t.Fatal(err)
			}
			if err := store.UpdateTeamTask(ctx, active, 1); !errors.Is(err, ErrConflict) {
				t.Fatalf("stale update error=%v", err)
			}
			active.Title, active.Revision = "批量更新后的交付", 3
			archived.Title, archived.Revision = "批量更新后的旧任务", 2
			updates := []TeamTaskUpdate{{Task: active, ExpectedRevision: 2}, {Task: archived, ExpectedRevision: 99}}
			if err := store.UpdateTeamTasks(ctx, updates); !errors.Is(err, ErrConflict) {
				t.Fatalf("stale batch update error=%v", err)
			}
			unchanged, err := store.GetTeamTask(ctx, active.ID)
			if err != nil || unchanged.Title != "交付" || unchanged.Revision != 2 {
				t.Fatalf("failed batch should not partially persist: task=%#v err=%v", unchanged, err)
			}
			updates[1].ExpectedRevision = 1
			if err := store.UpdateTeamTasks(ctx, updates); err != nil {
				t.Fatal(err)
			}
			plan := domain.TeamTaskAgentPlan{TaskID: active.ID, EmployeeID: "employee-1", Revision: 1, Todos: []domain.TeamTaskPlanTodo{{ID: "todo-1", Content: "验证", Status: domain.TeamTaskPlanTodoCompleted, CreatedAt: now, UpdatedAt: now}}, CreatedAt: now, UpdatedAt: now}
			if err := store.SaveTeamTaskAgentPlan(ctx, plan, 0); err != nil {
				t.Fatal(err)
			}
			if err := store.SaveTeamTaskAgentPlan(ctx, plan, 0); !errors.Is(err, ErrConflict) {
				t.Fatalf("stale plan error=%v", err)
			}
			plans, err := store.ListTeamTaskAgentPlans(ctx, active.ID)
			if err != nil || len(plans) != 1 || plans[0].Revision != 1 {
				t.Fatalf("plans=%#v err=%v", plans, err)
			}
			if err := store.DeleteTeamTasksByConversation(ctx, active.ConversationID); err != nil {
				t.Fatal(err)
			}
			if _, err := store.GetTeamTask(ctx, active.ID); !errors.Is(err, ErrNotFound) {
				t.Fatalf("deleted task error=%v", err)
			}
			if _, err := store.GetTeamTaskAgentPlan(ctx, active.ID, "employee-1"); !errors.Is(err, ErrNotFound) {
				t.Fatalf("deleted plan error=%v", err)
			}
		})
	}
}
