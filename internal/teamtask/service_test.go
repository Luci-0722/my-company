package teamtask

import (
	"context"
	"errors"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func TestServiceBoardWorkflowAndRevisionConflict(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemoryStore()
	now := time.Date(2026, 8, 10, 8, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-team", TeamID: "T0001", Kind: domain.ConversationKindTeam, Team: domain.ConversationTeam{Name: "研发团队"}, CreatedAt: now, UpdatedAt: now}
	if err := st.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, employee := range []domain.Employee{
		{ID: "001", ParticipantID: "leader", ConversationID: conversation.ID, TeamID: conversation.TeamID, Role: domain.EmployeeRoleTeamLeader, Status: domain.EmployeeStatusActive, CreatedAt: now, UpdatedAt: now},
		{ID: "002", ParticipantID: "engineer", ConversationID: conversation.ID, TeamID: conversation.TeamID, Role: domain.EmployeeRoleEmployee, Status: domain.EmployeeStatusActive, CreatedAt: now, UpdatedAt: now},
	} {
		if err := st.CreateEmployee(ctx, employee); err != nil {
			t.Fatal(err)
		}
	}
	service := Service{Store: st, Now: func() time.Time { return now }}
	created, err := service.Create(ctx, Scope{Company: true, ActorEmployeeID: "chairman"}, CreateInput{TeamID: conversation.TeamID, Title: "发布新版", AcceptanceCriteria: "构建和测试通过", AssigneeEmployeeID: "002", Priority: domain.TeamTaskPriorityHigh})
	if err != nil {
		t.Fatal(err)
	}
	claimed, err := service.Action(ctx, Scope{TeamID: conversation.TeamID, ActorEmployeeID: "002"}, created.ID, ActionInput{Action: "claim", ExpectedRevision: created.Revision})
	if err != nil || claimed.Status != domain.TeamTaskStatusInProgress {
		t.Fatalf("claimed=%#v err=%v", claimed, err)
	}
	if _, err := service.Action(ctx, Scope{TeamID: conversation.TeamID, ActorEmployeeID: "002"}, created.ID, ActionInput{Action: "block", ExpectedRevision: created.Revision, Blocker: "等待预算"}); !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("stale action error=%v", err)
	}
	if _, err := service.Action(ctx, Scope{TeamID: conversation.TeamID, ActorEmployeeID: "002"}, created.ID, ActionInput{Action: "submit", ExpectedRevision: claimed.Revision, ResultSummary: "已完成发布", VerificationEvidence: []string{"go test ./..."}}); err == nil {
		t.Fatal("没有 Agent Todo 计划时不应提交验收")
	}
	if _, _, err := service.UpdatePlan(ctx, Scope{TeamID: conversation.TeamID, ActorEmployeeID: "002"}, created.ID, 0, []PlanTodoInput{{Content: "完成构建和测试", Status: domain.TeamTaskPlanTodoCompleted}}); err != nil {
		t.Fatal(err)
	}
	submitted, err := service.Action(ctx, Scope{TeamID: conversation.TeamID, ActorEmployeeID: "002"}, created.ID, ActionInput{Action: "submit", ExpectedRevision: claimed.Revision, ResultSummary: "已完成发布", VerificationEvidence: []string{"go test ./..."}})
	if err != nil || submitted.Status != domain.TeamTaskStatusReview {
		t.Fatalf("submitted=%#v err=%v", submitted, err)
	}
	if _, err := service.Action(ctx, Scope{TeamID: conversation.TeamID, CanManage: true, ActorEmployeeID: "001"}, created.ID, ActionInput{Action: "accept", ExpectedRevision: submitted.Revision}); err == nil {
		t.Fatal("团队负责人不应验收董事长来源任务")
	}
	completed, err := service.Action(ctx, Scope{Company: true, ActorEmployeeID: "chairman"}, created.ID, ActionInput{Action: "accept", ExpectedRevision: submitted.Revision})
	if err != nil || completed.Status != domain.TeamTaskStatusCompleted {
		t.Fatalf("completed=%#v err=%v", completed, err)
	}
}

func TestServiceRejectsCrossTeamMember(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := domain.Conversation{ID: "conv-team", TeamID: "T0001", Kind: domain.ConversationKindTeam, CreatedAt: now, UpdatedAt: now}
	if err := st.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateEmployee(ctx, domain.Employee{ID: "other", ConversationID: "conv-other", TeamID: "T0002", Status: domain.EmployeeStatusActive, CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	_, err := (Service{Store: st}).Create(ctx, Scope{Company: true}, CreateInput{TeamID: conversation.TeamID, Title: "任务", AcceptanceCriteria: "完成", AssigneeEmployeeID: "other"})
	if err == nil {
		t.Fatal("跨团队负责人应被拒绝")
	}
}
