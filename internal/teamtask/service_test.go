package teamtask

import (
	"context"
	"errors"
	"strings"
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

func TestServiceDependencyBlocksClaimUntilUpstreamCompleted(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemoryStore()
	now := time.Date(2026, 8, 13, 3, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-flow", TeamID: "T-FLOW", Kind: domain.ConversationKindTeam, CreatedAt: now, UpdatedAt: now}
	if err := st.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, employee := range []domain.Employee{
		{ID: "leader", ParticipantID: "leader-agent", ConversationID: conversation.ID, TeamID: conversation.TeamID, Role: domain.EmployeeRoleTeamLeader, Status: domain.EmployeeStatusActive},
		{ID: "worker-a", ParticipantID: "worker-a-agent", ConversationID: conversation.ID, TeamID: conversation.TeamID, Role: domain.EmployeeRoleEmployee, Status: domain.EmployeeStatusActive},
		{ID: "worker-b", ParticipantID: "worker-b-agent", ConversationID: conversation.ID, TeamID: conversation.TeamID, Role: domain.EmployeeRoleEmployee, Status: domain.EmployeeStatusActive},
	} {
		if err := st.CreateEmployee(ctx, employee); err != nil {
			t.Fatal(err)
		}
	}
	service := Service{Store: st, Now: func() time.Time { return now }}
	scope := Scope{TeamID: conversation.TeamID, CanManage: true, ActorEmployeeID: "leader"}
	root, err := service.Create(ctx, scope, CreateInput{Title: "交付根任务", AcceptanceCriteria: "全部子任务完成", AssigneeEmployeeID: "leader"})
	if err != nil {
		t.Fatal(err)
	}
	upstream, err := service.Create(ctx, scope, CreateInput{ParentTaskID: root.ID, Title: "上游实现", AcceptanceCriteria: "实现通过", AssigneeEmployeeID: "worker-a"})
	if err != nil {
		t.Fatal(err)
	}
	downstream, err := service.Create(ctx, scope, CreateInput{ParentTaskID: root.ID, DependencyTaskIDs: []domain.ID{upstream.ID}, Title: "下游集成", AcceptanceCriteria: "集成通过", AssigneeEmployeeID: "worker-b"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Action(ctx, Scope{TeamID: conversation.TeamID, ActorEmployeeID: "worker-b"}, downstream.ID, ActionInput{Action: "claim", ExpectedRevision: downstream.Revision})
	if !errors.Is(err, ErrDependenciesPending) {
		t.Fatalf("claim error=%v, want ErrDependenciesPending", err)
	}
	upstream.Status = domain.TeamTaskStatusCompleted
	upstream.Revision++
	if err := st.UpdateTeamTask(ctx, upstream, upstream.Revision-1); err != nil {
		t.Fatal(err)
	}
	claimed, err := service.Action(ctx, Scope{TeamID: conversation.TeamID, ActorEmployeeID: "worker-b"}, downstream.ID, ActionInput{Action: "claim", ExpectedRevision: downstream.Revision})
	if err != nil || claimed.Status != domain.TeamTaskStatusInProgress {
		t.Fatalf("claimed=%#v err=%v", claimed, err)
	}
}

func TestServiceSeparatesRejectResumeAndKeepsCompletedImmutable(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := domain.Conversation{ID: "conv-review-actions", TeamID: "T-REVIEW", Kind: domain.ConversationKindTeam, CreatedAt: now, UpdatedAt: now}
	if err := st.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, employee := range []domain.Employee{
		{ID: "leader", ParticipantID: "leader-agent", ConversationID: conversation.ID, TeamID: conversation.TeamID, Role: domain.EmployeeRoleTeamLeader, Status: domain.EmployeeStatusActive},
		{ID: "worker", ParticipantID: "worker-agent", ConversationID: conversation.ID, TeamID: conversation.TeamID, Role: domain.EmployeeRoleEmployee, Status: domain.EmployeeStatusActive},
	} {
		if err := st.CreateEmployee(ctx, employee); err != nil {
			t.Fatal(err)
		}
	}
	service := Service{Store: st, Now: func() time.Time { return now }}
	scope := Scope{TeamID: conversation.TeamID, CanManage: true, ActorEmployeeID: "leader"}
	task, err := service.Create(ctx, scope, CreateInput{Title: "交付", AcceptanceCriteria: "通过", AssigneeEmployeeID: "worker"})
	if err != nil {
		t.Fatal(err)
	}
	task.Status = domain.TeamTaskStatusReview
	task.ReviewerNotifiedAt = &now
	task.Revision++
	if err := st.UpdateTeamTask(ctx, task, task.Revision-1); err != nil {
		t.Fatal(err)
	}
	rejected, err := service.Action(ctx, scope, task.ID, ActionInput{Action: "reject", ExpectedRevision: task.Revision, Feedback: "补充端到端证据"})
	if err != nil || rejected.Status != domain.TeamTaskStatusInProgress || rejected.DispatchStatus != domain.TeamTaskDispatchPending || rejected.ReviewerNotifiedAt != nil {
		t.Fatalf("rejected=%#v err=%v", rejected, err)
	}
	rejected.Status = domain.TeamTaskStatusBlocked
	rejected.Revision++
	if err := st.UpdateTeamTask(ctx, rejected, rejected.Revision-1); err != nil {
		t.Fatal(err)
	}
	resumed, err := service.Action(ctx, scope, task.ID, ActionInput{Action: "resume", ExpectedRevision: rejected.Revision, Feedback: "依赖已补齐"})
	if err != nil || resumed.Status != domain.TeamTaskStatusInProgress || resumed.NeedsChairmanDecision {
		t.Fatalf("resumed=%#v err=%v", resumed, err)
	}
	resumed.Status = domain.TeamTaskStatusCompleted
	resumed.Revision++
	if err := st.UpdateTeamTask(ctx, resumed, resumed.Revision-1); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Action(ctx, scope, task.ID, ActionInput{Action: "reject", ExpectedRevision: resumed.Revision, Feedback: "不能重开"}); err == nil {
		t.Fatal("已完成任务不应通过驳回重新进入进行中")
	}
}

func TestServiceArchiveRecursivelyArchivesCompletedTaskTree(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemoryStore()
	now := time.Date(2026, 8, 13, 6, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-archive-tree", TeamID: "T-ARCHIVE", Kind: domain.ConversationKindTeam, CreatedAt: now, UpdatedAt: now}
	if err := st.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	tasks := []domain.TeamTask{
		{ID: "root", TeamID: conversation.TeamID, ConversationID: conversation.ID, Title: "整条任务流", AcceptanceCriteria: "全部完成", Status: domain.TeamTaskStatusCompleted, Revision: 4, CreatedAt: now, UpdatedAt: now},
		{ID: "child", ParentTaskID: "root", TeamID: conversation.TeamID, ConversationID: conversation.ID, Title: "已完成子任务", AcceptanceCriteria: "完成", Status: domain.TeamTaskStatusCompleted, Revision: 3, CreatedAt: now, UpdatedAt: now},
		{ID: "grandchild", ParentTaskID: "child", TeamID: conversation.TeamID, ConversationID: conversation.ID, Title: "已取消孙任务", AcceptanceCriteria: "取消", Status: domain.TeamTaskStatusCancelled, Revision: 2, CreatedAt: now, UpdatedAt: now},
		{ID: "other", TeamID: conversation.TeamID, ConversationID: conversation.ID, Title: "另一条任务流", AcceptanceCriteria: "完成", Status: domain.TeamTaskStatusCompleted, Revision: 1, CreatedAt: now, UpdatedAt: now},
	}
	for _, task := range tasks {
		if err := st.CreateTeamTask(ctx, task); err != nil {
			t.Fatal(err)
		}
	}
	service := Service{Store: st, Now: func() time.Time { return now }}
	archived, err := service.Action(ctx, Scope{Company: true, ActorEmployeeID: "chairman"}, "root", ActionInput{Action: "archive", ExpectedRevision: 4})
	if err != nil || archived.Status != domain.TeamTaskStatusArchived || archived.Revision != 5 || archived.ArchivedAt == nil {
		t.Fatalf("archived=%#v err=%v", archived, err)
	}
	for id, revision := range map[domain.ID]int64{"root": 5, "child": 4, "grandchild": 3} {
		task, readErr := st.GetTeamTask(ctx, id)
		if readErr != nil || task.Status != domain.TeamTaskStatusArchived || task.Revision != revision || task.ArchivedAt == nil || !task.ArchivedAt.Equal(now) {
			t.Fatalf("task %s=%#v err=%v", id, task, readErr)
		}
	}
	other, err := st.GetTeamTask(ctx, "other")
	if err != nil || other.Status != domain.TeamTaskStatusCompleted || other.Revision != 1 {
		t.Fatalf("unrelated task=%#v err=%v", other, err)
	}
}

func TestServiceArchiveRejectsTaskTreeWithActiveDescendant(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemoryStore()
	now := time.Now().UTC()
	root := domain.TeamTask{ID: "root", TeamID: "T-ARCHIVE", ConversationID: "conv-archive", Title: "根任务", AcceptanceCriteria: "完成", Status: domain.TeamTaskStatusCompleted, Revision: 2, CreatedAt: now, UpdatedAt: now}
	child := domain.TeamTask{ID: "child", ParentTaskID: root.ID, TeamID: root.TeamID, ConversationID: root.ConversationID, Title: "仍在执行的子任务", AcceptanceCriteria: "完成", Status: domain.TeamTaskStatusInProgress, Revision: 3, CreatedAt: now, UpdatedAt: now}
	for _, task := range []domain.TeamTask{root, child} {
		if err := st.CreateTeamTask(ctx, task); err != nil {
			t.Fatal(err)
		}
	}
	_, err := (Service{Store: st, Now: func() time.Time { return now }}).Action(ctx, Scope{Company: true}, root.ID, ActionInput{Action: "archive", ExpectedRevision: root.Revision})
	if err == nil || !strings.Contains(err.Error(), child.Title) {
		t.Fatalf("archive error=%v", err)
	}
	storedRoot, readErr := st.GetTeamTask(ctx, root.ID)
	if readErr != nil || storedRoot.Status != domain.TeamTaskStatusCompleted || storedRoot.Revision != root.Revision {
		t.Fatalf("root should remain unchanged: task=%#v err=%v", storedRoot, readErr)
	}
}
