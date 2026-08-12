package teamtask

import (
	"context"
	"errors"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func TestAgentPlansUseIndependentRevisionsAndAggregateProgress(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemoryStore()
	now := time.Date(2026, 8, 12, 9, 0, 0, 0, time.UTC)
	task := domain.TeamTask{
		ID: "task-plan", TeamID: "T0001", ConversationID: "conv-plan", Title: "实现看板", AcceptanceCriteria: "测试通过",
		Status: domain.TeamTaskStatusInProgress, Priority: domain.TeamTaskPriorityHigh, AssigneeEmployeeID: "employee-1",
		CollaboratorEmployeeIDs: []domain.ID{"employee-2"}, Revision: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := st.CreateTeamTask(ctx, task); err != nil {
		t.Fatal(err)
	}
	service := Service{Store: st, Now: func() time.Time { return now }}
	first, progress, err := service.UpdatePlan(ctx, Scope{TeamID: task.TeamID, ActorEmployeeID: "employee-1"}, task.ID, 0, []PlanTodoInput{{Content: "实现接口", Status: domain.TeamTaskPlanTodoPending}})
	if err != nil || first.Revision != 1 || progress.Total != 1 || progress.Percent != 0 {
		t.Fatalf("first=%#v progress=%#v err=%v", first, progress, err)
	}
	second, progress, err := service.UpdatePlan(ctx, Scope{TeamID: task.TeamID, ActorEmployeeID: "employee-2"}, task.ID, 0, []PlanTodoInput{{Content: "验证交互", Status: domain.TeamTaskPlanTodoCompleted}})
	if err != nil || second.Revision != 1 || progress.Completed != 1 || progress.Total != 2 || progress.Percent != 50 {
		t.Fatalf("second=%#v progress=%#v err=%v", second, progress, err)
	}
	if _, _, err := service.UpdatePlan(ctx, Scope{TeamID: task.TeamID, ActorEmployeeID: "employee-1"}, task.ID, 0, nil); !errors.Is(err, ErrPlanRevisionConflict) {
		t.Fatalf("stale plan update error=%v", err)
	}
	firstTodo := first.Todos[0]
	updated, progress, err := service.UpdatePlan(ctx, Scope{TeamID: task.TeamID, ActorEmployeeID: "employee-1"}, task.ID, first.Revision, []PlanTodoInput{{ID: firstTodo.ID, Content: firstTodo.Content, Status: domain.TeamTaskPlanTodoCompleted}})
	if err != nil || updated.Revision != 2 || progress.Completed != 2 || progress.Total != 2 || progress.Percent != 100 {
		t.Fatalf("updated=%#v progress=%#v err=%v", updated, progress, err)
	}
	if _, _, err := service.UpdatePlan(ctx, Scope{TeamID: task.TeamID, ActorEmployeeID: "employee-1"}, task.ID, updated.Revision, nil); err == nil {
		t.Fatal("已有 Todo 不应从完整快照中直接删除")
	}
}

func TestAgentPlanRejectsMultipleInProgressTodos(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemoryStore()
	now := time.Now().UTC()
	task := domain.TeamTask{ID: "task-plan-limit", TeamID: "T0001", ConversationID: "conv-plan", Title: "实现", AcceptanceCriteria: "完成", Status: domain.TeamTaskStatusInProgress, Priority: domain.TeamTaskPriorityNormal, AssigneeEmployeeID: "employee-1", Revision: 1, CreatedAt: now, UpdatedAt: now}
	if err := st.CreateTeamTask(ctx, task); err != nil {
		t.Fatal(err)
	}
	_, _, err := (Service{Store: st}).UpdatePlan(ctx, Scope{TeamID: task.TeamID, ActorEmployeeID: "employee-1"}, task.ID, 0, []PlanTodoInput{
		{Content: "第一项", Status: domain.TeamTaskPlanTodoInProgress},
		{Content: "第二项", Status: domain.TeamTaskPlanTodoInProgress},
	})
	if err == nil {
		t.Fatal("同一 Agent 计划不应同时存在两个进行中的 Todo")
	}
}
