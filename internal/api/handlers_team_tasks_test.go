package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/permissions"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
	"nocode_go/internal/teamtask"
)

func TestNotifyTeamTaskAssigneeDeliversBoardMessage(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	now := time.Date(2026, 8, 18, 11, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{
		ID: "conv-task-update-notice", TeamID: "T-NOTICE", Kind: domain.ConversationKindTeam,
		Participants: []domain.ConversationAgent{{ID: "worker-agent", EmployeeID: "worker", Role: domain.EmployeeRoleEmployee}},
		CreatedAt:    now, UpdatedAt: now,
	}
	if err := memory.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	if err := memory.CreateEmployee(ctx, domain.Employee{ID: "worker", ParticipantID: "worker-agent", ConversationID: conversation.ID, TeamID: conversation.TeamID, Name: "开发", Role: domain.EmployeeRoleEmployee, Status: domain.EmployeeStatusActive}); err != nil {
		t.Fatal(err)
	}
	server := NewServer(memory, events.NewMemoryBus(), &runtime.Runtime{Store: memory}, permissions.NewInteractiveService())
	server.gateway.StartRun = func(domain.ID, runtime.RunInput) {}
	content := "看板任务已修改：[task-notice] 新任务\nrevision=2。请调用 team_task_read 重新读取完整任务卡。"
	task := domain.TeamTask{ID: "task-notice", TeamID: conversation.TeamID, AssigneeEmployeeID: "worker", CreatedByEmployeeID: "worker"}
	if err := server.notifyTeamTaskAssignee(ctx, task, "leader", content); err != nil {
		t.Fatal(err)
	}
	page, err := memory.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{AgentID: "worker-agent"})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Turns) != 1 || page.Turns[0].Turn.Source.Kind != domain.ConversationTurnSourceBoard || page.Turns[0].Turn.Source.Channel != "board" {
		t.Fatalf("notice turns=%#v", page.Turns)
	}
	messages, err := memory.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || !strings.Contains(messages[0].Content[0].Text, "team_task_read") {
		t.Fatalf("notice messages=%#v", messages)
	}
	if err := server.notifyTeamTaskAssignee(ctx, task, "worker", "本人修改任务"); err != nil {
		t.Fatal(err)
	}
	page, err = memory.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{AgentID: "worker-agent"})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Turns) != 1 {
		t.Fatalf("本人修改任务不应生成新的看板消息：%#v", page.Turns)
	}
}

func TestTeamTaskCreateDispatchSkipsSelfNotification(t *testing.T) {
	for _, test := range []struct {
		name       string
		assigneeID domain.ID
	}{
		{name: "显式指派自己", assigneeID: "leader"},
		{name: "默认指派团队负责人"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			memory := store.NewMemoryStore()
			now := time.Now().UTC()
			conversation := domain.Conversation{
				ID: "conv-self-create", TeamID: "T-SELF-CREATE", Kind: domain.ConversationKindTeam,
				Participants: []domain.ConversationAgent{{ID: "leader-agent", EmployeeID: "leader", Role: domain.EmployeeRoleTeamLeader, IsLeader: true}},
				CreatedAt:    now, UpdatedAt: now,
			}
			if err := memory.CreateConversation(ctx, conversation); err != nil {
				t.Fatal(err)
			}
			if err := memory.CreateEmployee(ctx, domain.Employee{ID: "leader", ParticipantID: "leader-agent", ConversationID: conversation.ID, TeamID: conversation.TeamID, Role: domain.EmployeeRoleTeamLeader, Status: domain.EmployeeStatusActive}); err != nil {
				t.Fatal(err)
			}
			server := NewServer(memory, events.NewMemoryBus(), &runtime.Runtime{Store: memory}, permissions.NewInteractiveService())
			server.gateway.StartRun = func(domain.ID, runtime.RunInput) {}
			task := domain.TeamTask{
				ID: "task-self-create", TeamID: conversation.TeamID, ConversationID: conversation.ID, Title: "负责人任务",
				AcceptanceCriteria: "完成", Status: domain.TeamTaskStatusUnclaimed, Priority: domain.TeamTaskPriorityNormal,
				AssigneeEmployeeID: test.assigneeID, CreatedByEmployeeID: "leader", DispatchStatus: domain.TeamTaskDispatchPending,
				Revision: 1, CreatedAt: now, UpdatedAt: now,
			}
			if err := memory.CreateTeamTask(ctx, task); err != nil {
				t.Fatal(err)
			}
			updated, err := server.dispatchTeamTaskToAssignee(ctx, task, teamtask.DispatchRequest{Reason: teamtask.DispatchReasonCreate, ActorEmployeeID: "leader"})
			if err != nil {
				t.Fatal(err)
			}
			if updated.AssigneeEmployeeID != "leader" || updated.DispatchStatus != domain.TeamTaskDispatchStarted {
				t.Fatalf("updated=%#v", updated)
			}
			turns, err := memory.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{AgentID: "leader-agent"})
			if err != nil {
				t.Fatal(err)
			}
			if len(turns.Turns) != 0 {
				t.Fatalf("自建任务不应生成看板消息：%#v", turns.Turns)
			}
		})
	}
}

func TestTeamTaskRetryDispatchSuppressesOnlyActorEcho(t *testing.T) {
	for _, test := range []struct {
		name      string
		actorID   domain.ID
		wantTurns int
	}{
		{name: "本人重试静默", actorID: "leader", wantTurns: 0},
		{name: "系统重试通知", wantTurns: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			memory := store.NewMemoryStore()
			now := time.Now().UTC()
			conversation := domain.Conversation{
				ID: "conv-self-retry", TeamID: "T-SELF-RETRY", Kind: domain.ConversationKindTeam,
				Participants: []domain.ConversationAgent{{ID: "leader-agent", EmployeeID: "leader", Role: domain.EmployeeRoleTeamLeader, IsLeader: true}},
				CreatedAt:    now, UpdatedAt: now,
			}
			if err := memory.CreateConversation(ctx, conversation); err != nil {
				t.Fatal(err)
			}
			if err := memory.CreateEmployee(ctx, domain.Employee{ID: "leader", ParticipantID: "leader-agent", ConversationID: conversation.ID, TeamID: conversation.TeamID, Role: domain.EmployeeRoleTeamLeader, Status: domain.EmployeeStatusActive}); err != nil {
				t.Fatal(err)
			}
			server := NewServer(memory, events.NewMemoryBus(), &runtime.Runtime{Store: memory}, permissions.NewInteractiveService())
			server.gateway.StartRun = func(domain.ID, runtime.RunInput) {}
			task := domain.TeamTask{
				ID: "task-self-retry", TeamID: conversation.TeamID, ConversationID: conversation.ID, Title: "重试任务",
				AcceptanceCriteria: "完成", Status: domain.TeamTaskStatusUnclaimed, Priority: domain.TeamTaskPriorityNormal,
				AssigneeEmployeeID: "leader", CreatedByEmployeeID: "leader", DispatchStatus: domain.TeamTaskDispatchPending,
				Revision: 2, CreatedAt: now, UpdatedAt: now,
			}
			if err := memory.CreateTeamTask(ctx, task); err != nil {
				t.Fatal(err)
			}
			updated, err := server.dispatchTeamTaskToAssignee(ctx, task, teamtask.DispatchRequest{Reason: teamtask.DispatchReasonRetry, ActorEmployeeID: test.actorID})
			if err != nil {
				t.Fatal(err)
			}
			if updated.DispatchStatus != domain.TeamTaskDispatchStarted {
				t.Fatalf("updated=%#v", updated)
			}
			turns, err := memory.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{AgentID: "leader-agent"})
			if err != nil {
				t.Fatal(err)
			}
			if len(turns.Turns) != test.wantTurns {
				t.Fatalf("turns=%#v", turns.Turns)
			}
		})
	}
}

func TestTeamTaskReviewNotificationSkipsSubmittingLeader(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID: "conv-self-review-notice", TeamID: "T-SELF-REVIEW", Kind: domain.ConversationKindTeam,
		Participants: []domain.ConversationAgent{{ID: "leader-agent", EmployeeID: "leader", Role: domain.EmployeeRoleTeamLeader, IsLeader: true}},
		CreatedAt:    now, UpdatedAt: now,
	}
	if err := memory.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	if err := memory.CreateEmployee(ctx, domain.Employee{ID: "leader", ParticipantID: "leader-agent", ConversationID: conversation.ID, TeamID: conversation.TeamID, Role: domain.EmployeeRoleTeamLeader, Status: domain.EmployeeStatusActive}); err != nil {
		t.Fatal(err)
	}
	server := NewServer(memory, events.NewMemoryBus(), &runtime.Runtime{Store: memory}, permissions.NewInteractiveService())
	server.gateway.StartRun = func(domain.ID, runtime.RunInput) {}
	task := domain.TeamTask{
		ID: "task-self-review-notice", TeamID: conversation.TeamID, ConversationID: conversation.ID, Title: "负责人提交的任务",
		AcceptanceCriteria: "完成", Status: domain.TeamTaskStatusReview, Origin: domain.TeamTaskOriginTeam,
		AssigneeEmployeeID: "leader", Revision: 2, CreatedAt: now, UpdatedAt: now,
	}
	if err := memory.CreateTeamTask(ctx, task); err != nil {
		t.Fatal(err)
	}
	updated, err := server.notifyTeamTaskReviewer(ctx, task, "leader")
	if err != nil {
		t.Fatal(err)
	}
	if updated.ReviewerNotifiedAt == nil {
		t.Fatalf("静默后仍应记录验收通知已处理：%#v", updated)
	}
	turns, err := memory.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{AgentID: "leader-agent"})
	if err != nil {
		t.Fatal(err)
	}
	if len(turns.Turns) != 0 {
		t.Fatalf("本人提交任务不应收到验收消息：%#v", turns.Turns)
	}
}

func TestTeamTaskDispatchDoesNotWakeLeaderForWorkerAssignment(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID: "conv-no-leader-supervision", TeamID: "T-NO-SUPERVISION", Kind: domain.ConversationKindTeam,
		Participants: []domain.ConversationAgent{
			{ID: "leader-agent", EmployeeID: "leader", Role: domain.EmployeeRoleTeamLeader, IsLeader: true},
			{ID: "worker-agent", EmployeeID: "worker", Role: domain.EmployeeRoleEmployee},
		},
		CreatedAt: now, UpdatedAt: now,
	}
	if err := memory.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, employee := range []domain.Employee{
		{ID: "leader", ParticipantID: "leader-agent", ConversationID: conversation.ID, TeamID: conversation.TeamID, Role: domain.EmployeeRoleTeamLeader, Status: domain.EmployeeStatusActive},
		{ID: "worker", ParticipantID: "worker-agent", ConversationID: conversation.ID, TeamID: conversation.TeamID, Role: domain.EmployeeRoleEmployee, Status: domain.EmployeeStatusActive},
	} {
		if err := memory.CreateEmployee(ctx, employee); err != nil {
			t.Fatal(err)
		}
	}
	server := NewServer(memory, events.NewMemoryBus(), &runtime.Runtime{Store: memory}, permissions.NewInteractiveService())
	server.gateway.StartRun = func(domain.ID, runtime.RunInput) {}
	task := domain.TeamTask{
		ID: "task-worker-assignment", TeamID: conversation.TeamID, ConversationID: conversation.ID, Title: "员工任务",
		AcceptanceCriteria: "完成", Status: domain.TeamTaskStatusUnclaimed, Priority: domain.TeamTaskPriorityNormal,
		AssigneeEmployeeID: "worker", CreatedByEmployeeID: "leader", DispatchStatus: domain.TeamTaskDispatchPending, Revision: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := memory.CreateTeamTask(ctx, task); err != nil {
		t.Fatal(err)
	}
	if _, err := server.dispatchTeamTaskToAssignee(ctx, task, teamtask.DispatchRequest{Reason: teamtask.DispatchReasonCreate, ActorEmployeeID: "leader"}); err != nil {
		t.Fatal(err)
	}
	workerTurns, _ := memory.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{AgentID: "worker-agent"})
	leaderTurns, _ := memory.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{AgentID: "leader-agent"})
	if len(workerTurns.Turns) != 1 || len(leaderTurns.Turns) != 0 {
		t.Fatalf("员工应收到任务，负责人不应收到关注型消息：worker=%d leader=%d", len(workerTurns.Turns), len(leaderTurns.Turns))
	}
}

func TestBlockedAndDispatchFailedTasksWakeLeaderOnce(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID: "conv-leader-attention", TeamID: "T-LEADER-ATTENTION", Kind: domain.ConversationKindTeam,
		Participants: []domain.ConversationAgent{
			{ID: "leader-agent", EmployeeID: "leader", Role: domain.EmployeeRoleTeamLeader, IsLeader: true},
			{ID: "worker-agent", EmployeeID: "worker", Role: domain.EmployeeRoleEmployee},
		},
		CreatedAt: now, UpdatedAt: now,
	}
	if err := memory.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, employee := range []domain.Employee{
		{ID: "leader", ParticipantID: "leader-agent", ConversationID: conversation.ID, TeamID: conversation.TeamID, Role: domain.EmployeeRoleTeamLeader, Status: domain.EmployeeStatusActive},
		{ID: "worker", ParticipantID: "worker-agent", ConversationID: conversation.ID, TeamID: conversation.TeamID, Role: domain.EmployeeRoleEmployee, Status: domain.EmployeeStatusActive},
	} {
		if err := memory.CreateEmployee(ctx, employee); err != nil {
			t.Fatal(err)
		}
	}
	server := NewServer(memory, events.NewMemoryBus(), &runtime.Runtime{Store: memory}, permissions.NewInteractiveService())
	server.gateway.StartRun = func(domain.ID, runtime.RunInput) {}
	service := teamtask.Service{Store: memory, Now: func() time.Time { return now }}
	blockedSource := domain.TeamTask{
		ID: "task-blocked", TeamID: conversation.TeamID, ConversationID: conversation.ID, Title: "受阻任务", AcceptanceCriteria: "完成",
		Status: domain.TeamTaskStatusInProgress, Priority: domain.TeamTaskPriorityHigh, AssigneeEmployeeID: "worker",
		DispatchStatus: domain.TeamTaskDispatchStarted, Revision: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := memory.CreateTeamTask(ctx, blockedSource); err != nil {
		t.Fatal(err)
	}
	blocked, err := service.Action(ctx, teamtask.Scope{TeamID: conversation.TeamID, ActorEmployeeID: "worker"}, blockedSource.ID, teamtask.ActionInput{Action: "block", ExpectedRevision: 1, Blocker: "缺少测试环境"})
	if err != nil {
		t.Fatal(err)
	}
	server.publishTeamTaskChanged(ctx, blocked)
	server.publishTeamTaskChanged(ctx, blocked)

	failedSource := domain.TeamTask{
		ID: "task-dispatch-failed", TeamID: conversation.TeamID, ConversationID: conversation.ID, Title: "派发失败任务", AcceptanceCriteria: "完成",
		Status: domain.TeamTaskStatusUnclaimed, Priority: domain.TeamTaskPriorityHigh, AssigneeEmployeeID: "worker",
		DispatchStatus: domain.TeamTaskDispatchPending, Revision: 1, CreatedAt: now, UpdatedAt: now,
	}
	if err := memory.CreateTeamTask(ctx, failedSource); err != nil {
		t.Fatal(err)
	}
	failed, dispatchErr := server.markTeamTaskDispatchFailed(ctx, failedSource, errors.New("目标 Agent 不可用"))
	if dispatchErr == nil || failed.DispatchStatus != domain.TeamTaskDispatchFailed {
		t.Fatalf("failed=%#v err=%v", failed, dispatchErr)
	}
	server.publishTeamTaskChanged(ctx, failed)

	turns, err := memory.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{AgentID: "leader-agent"})
	if err != nil {
		t.Fatal(err)
	}
	if len(turns.Turns) != 2 {
		t.Fatalf("受阻和派发失败应分别只唤醒负责人一次：%d", len(turns.Turns))
	}
	messages, err := memory.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	content := make([]string, 0, len(messages))
	for _, message := range messages {
		if message.AgentID == "leader-agent" && len(message.Content) > 0 {
			content = append(content, message.Content[0].Text)
		}
	}
	joined := strings.Join(content, "\n")
	if !strings.Contains(joined, "团队任务受阻") || !strings.Contains(joined, "团队任务派发失败") {
		t.Fatalf("负责人消息不完整：%s", joined)
	}
}

func TestCompanyAndConversationTeamTaskAPIsEnforceScopeAndChairmanAcceptance(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	teamA := domain.Conversation{ID: "conv-team-a", TeamID: "T2001", Kind: domain.ConversationKindTeam, Title: "甲组", Participants: []domain.ConversationAgent{{ID: "leader-a", EmployeeID: "emp-leader-a", Role: domain.EmployeeRoleTeamLeader, IsLeader: true}}, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	teamB := domain.Conversation{ID: "conv-team-b", TeamID: "T2002", Kind: domain.ConversationKindTeam, Title: "乙组", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	for _, conversation := range []domain.Conversation{teamA, teamB} {
		if err := memory.CreateConversation(ctx, conversation); err != nil {
			t.Fatal(err)
		}
	}
	if err := memory.CreateEmployee(ctx, domain.Employee{ID: "emp-leader-a", ParticipantID: "leader-a", ConversationID: teamA.ID, TeamID: teamA.TeamID, Name: "甲组负责人", Role: domain.EmployeeRoleTeamLeader, Status: domain.EmployeeStatusActive}); err != nil {
		t.Fatal(err)
	}
	server := NewServer(memory, events.NewMemoryBus(), &runtime.Runtime{Store: memory}, permissions.NewInteractiveService())
	server.gateway.StartRun = func(domain.ID, runtime.RunInput) {}
	handler := server.Routes()

	createdResponse := performJSON(t, handler, http.MethodPost, "/api/company/team-tasks", map[string]any{
		"teamId": teamA.TeamID, "title": "公司任务", "acceptanceCriteria": "完成且有证据", "priority": "high",
	})
	if createdResponse.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", createdResponse.Code, createdResponse.Body.String())
	}
	var created struct {
		Task domain.TeamTask `json:"task"`
	}
	decodeBody(t, createdResponse, &created)
	if created.Task.AssigneeEmployeeID != "emp-leader-a" || created.Task.DispatchStatus != domain.TeamTaskDispatchStarted {
		t.Fatalf("created task = %#v", created.Task)
	}
	turnPage, err := memory.ListConversationTurnPage(ctx, teamA.ID, store.ConversationTurnPageOptions{AgentID: "leader-a"})
	if err != nil {
		t.Fatal(err)
	}
	if len(turnPage.Turns) != 1 || turnPage.Turns[0].Turn.Source.Kind != domain.ConversationTurnSourceBoard || turnPage.Turns[0].Turn.Source.Channel != "board" {
		t.Fatalf("dispatched task turn source = %#v", turnPage.Turns)
	}

	teamAResponse := performJSON(t, handler, http.MethodGet, "/api/conversations/conv-team-a/team-tasks", nil)
	if teamAResponse.Code != http.StatusOK {
		t.Fatalf("team A status=%d body=%s", teamAResponse.Code, teamAResponse.Body.String())
	}
	teamBResponse := performJSON(t, handler, http.MethodGet, "/api/conversations/conv-team-b/team-tasks", nil)
	var teamBTasks struct {
		Tasks []domain.TeamTask `json:"tasks"`
	}
	decodeBody(t, teamBResponse, &teamBTasks)
	if len(teamBTasks.Tasks) != 0 {
		t.Fatalf("team B leaked tasks = %#v", teamBTasks.Tasks)
	}

	claimed, err := memory.GetTeamTask(ctx, created.Task.ID)
	if err != nil {
		t.Fatal(err)
	}
	claimed.Status = domain.TeamTaskStatusReview
	claimed.ResultSummary = "完成"
	claimed.VerificationEvidence = []string{"测试通过"}
	claimed.Revision++
	if err := memory.UpdateTeamTask(ctx, claimed, claimed.Revision-1); err != nil {
		t.Fatal(err)
	}
	teamAccept := performJSON(t, handler, http.MethodPost, "/api/conversations/conv-team-a/team-tasks/"+string(claimed.ID)+"/accept", map[string]any{"expectedRevision": claimed.Revision})
	if teamAccept.Code != http.StatusBadRequest {
		t.Fatalf("team accept status=%d body=%s", teamAccept.Code, teamAccept.Body.String())
	}
	companyAccept := performJSON(t, handler, http.MethodPost, "/api/company/team-tasks/"+string(claimed.ID)+"/accept", map[string]any{"expectedRevision": claimed.Revision})
	if companyAccept.Code != http.StatusOK {
		t.Fatalf("company accept status=%d body=%s", companyAccept.Code, companyAccept.Body.String())
	}
}

func TestTeamTaskAPIRejectsStaleRevision(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	conversation := domain.Conversation{ID: "conv-revision", TeamID: "T3001", Kind: domain.ConversationKindTeam, Title: "版本组", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	if err := memory.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	server := NewServer(memory, events.NewMemoryBus(), nil, permissions.NewInteractiveService())
	handler := server.Routes()
	createdResponse := performJSON(t, handler, http.MethodPost, "/api/conversations/conv-revision/team-tasks", map[string]any{"title": "版本任务", "acceptanceCriteria": "无冲突"})
	var created struct {
		Task domain.TeamTask `json:"task"`
	}
	decodeBody(t, createdResponse, &created)
	first := performJSON(t, handler, http.MethodPatch, "/api/conversations/conv-revision/team-tasks/"+string(created.Task.ID), map[string]any{"expectedRevision": created.Task.Revision, "detail": "第一次"})
	if first.Code != http.StatusOK {
		t.Fatalf("first status=%d body=%s", first.Code, first.Body.String())
	}
	stale := performJSON(t, handler, http.MethodPatch, "/api/conversations/conv-revision/team-tasks/"+string(created.Task.ID), map[string]any{"expectedRevision": created.Task.Revision, "detail": "过期更新"})
	if stale.Code != http.StatusConflict {
		t.Fatalf("stale status=%d body=%s", stale.Code, stale.Body.String())
	}
}

func TestCompanyTeamTaskAPIRecursivelyArchivesTaskFlow(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	now := time.Now().UTC()
	root := domain.TeamTask{ID: "task-archive-root", TeamID: "T-ARCHIVE", ConversationID: "conv-archive", Title: "已完成任务流", AcceptanceCriteria: "全部完成", Status: domain.TeamTaskStatusCompleted, Revision: 3, CreatedAt: now, UpdatedAt: now}
	child := domain.TeamTask{ID: "task-archive-child", ParentTaskID: root.ID, TeamID: root.TeamID, ConversationID: root.ConversationID, Title: "已完成子任务", AcceptanceCriteria: "完成", Status: domain.TeamTaskStatusCompleted, Revision: 2, CreatedAt: now, UpdatedAt: now}
	for _, task := range []domain.TeamTask{root, child} {
		if err := memory.CreateTeamTask(ctx, task); err != nil {
			t.Fatal(err)
		}
	}
	server := NewServer(memory, events.NewMemoryBus(), nil, permissions.NewInteractiveService())
	response := performJSON(t, server.Routes(), http.MethodPost, "/api/company/team-tasks/"+string(root.ID)+"/archive", map[string]any{"expectedRevision": root.Revision})
	if response.Code != http.StatusOK {
		t.Fatalf("archive status=%d body=%s", response.Code, response.Body.String())
	}
	for _, id := range []domain.ID{root.ID, child.ID} {
		task, err := memory.GetTeamTask(ctx, id)
		if err != nil || task.Status != domain.TeamTaskStatusArchived || task.ArchivedAt == nil {
			t.Fatalf("archived task %s=%#v err=%v", id, task, err)
		}
	}
	listed := performJSON(t, server.Routes(), http.MethodGet, "/api/company/team-tasks?teamId="+root.TeamID, nil)
	var payload struct {
		Tasks []domain.TeamTask `json:"tasks"`
	}
	decodeBody(t, listed, &payload)
	if len(payload.Tasks) != 0 {
		t.Fatalf("default list should hide archived task flow: %#v", payload.Tasks)
	}
}

func TestTeamTaskBoardUICanStartAndSubmitAssignedTask(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	conversation := domain.Conversation{
		ID: "conv-board-ui", TeamID: "T4001", Kind: domain.ConversationKindTeam, Title: "看板组",
		Participants: []domain.ConversationAgent{{ID: "member-ui", EmployeeID: "emp-ui", Role: domain.EmployeeRoleEmployee}},
		CreatedAt:    time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if err := memory.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	if err := memory.CreateEmployee(ctx, domain.Employee{
		ID: "emp-ui", ParticipantID: "member-ui", ConversationID: conversation.ID, TeamID: conversation.TeamID,
		Name: "看板成员", Role: domain.EmployeeRoleEmployee, Status: domain.EmployeeStatusActive,
	}); err != nil {
		t.Fatal(err)
	}
	server := NewServer(memory, events.NewMemoryBus(), nil, permissions.NewInteractiveService())
	handler := server.Routes()
	createdResponse := performJSON(t, handler, http.MethodPost, "/api/conversations/conv-board-ui/team-tasks", map[string]any{
		"title": "实现交付", "acceptanceCriteria": "提交结果和证据", "assigneeEmployeeId": "emp-ui",
	})
	if createdResponse.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", createdResponse.Code, createdResponse.Body.String())
	}
	var created struct {
		Task domain.TeamTask `json:"task"`
	}
	decodeBody(t, createdResponse, &created)

	claimedResponse := performJSON(t, handler, http.MethodPost, "/api/conversations/conv-board-ui/team-tasks/"+string(created.Task.ID)+"/claim", map[string]any{
		"expectedRevision": created.Task.Revision,
	})
	if claimedResponse.Code != http.StatusOK {
		t.Fatalf("claim status=%d body=%s", claimedResponse.Code, claimedResponse.Body.String())
	}
	var claimed struct {
		Task domain.TeamTask `json:"task"`
	}
	decodeBody(t, claimedResponse, &claimed)
	if claimed.Task.Status != domain.TeamTaskStatusInProgress {
		t.Fatalf("claim task status=%s", claimed.Task.Status)
	}
	now := time.Now().UTC()
	if err := memory.SaveTeamTaskAgentPlan(ctx, domain.TeamTaskAgentPlan{
		TaskID: claimed.Task.ID, EmployeeID: "emp-ui", Revision: 1,
		Todos:     []domain.TeamTaskPlanTodo{{ID: "todo-ui", Content: "完成交付", Status: domain.TeamTaskPlanTodoCompleted, CreatedAt: now, UpdatedAt: now}},
		CreatedAt: now, UpdatedAt: now,
	}, 0); err != nil {
		t.Fatal(err)
	}
	detailResponse := performJSON(t, handler, http.MethodGet, "/api/conversations/conv-board-ui/team-tasks/"+string(claimed.Task.ID), nil)
	if detailResponse.Code != http.StatusOK {
		t.Fatalf("detail status=%d body=%s", detailResponse.Code, detailResponse.Body.String())
	}
	var detail struct {
		Task struct {
			domain.TeamTask
			Progress domain.TeamTaskProgress    `json:"progress"`
			Plans    []domain.TeamTaskAgentPlan `json:"plans"`
		} `json:"task"`
	}
	decodeBody(t, detailResponse, &detail)
	if detail.Task.Progress.Percent != 100 || len(detail.Task.Plans) != 1 || detail.Task.Plans[0].EmployeeID != "emp-ui" {
		t.Fatalf("detail task=%#v", detail.Task)
	}

	submittedResponse := performJSON(t, handler, http.MethodPost, "/api/conversations/conv-board-ui/team-tasks/"+string(claimed.Task.ID)+"/submit", map[string]any{
		"expectedRevision":     claimed.Task.Revision,
		"resultSummary":        "已完成交付",
		"verificationEvidence": []string{"测试通过"},
	})
	if submittedResponse.Code != http.StatusOK {
		t.Fatalf("submit status=%d body=%s", submittedResponse.Code, submittedResponse.Body.String())
	}
	var submitted struct {
		Task domain.TeamTask `json:"task"`
	}
	decodeBody(t, submittedResponse, &submitted)
	if submitted.Task.Status != domain.TeamTaskStatusReview || len(submitted.Task.VerificationEvidence) != 1 {
		t.Fatalf("submitted task=%#v", submitted.Task)
	}
}

func TestTeamTaskFlowAcceptUnlocksAndDispatchesDownstream(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID: "conv-auto-flow", TeamID: "T-AUTO", Kind: domain.ConversationKindTeam, Title: "自动接力组",
		Participants: []domain.ConversationAgent{
			{ID: "leader-agent", EmployeeID: "leader", Role: domain.EmployeeRoleTeamLeader, IsLeader: true},
			{ID: "worker-a-agent", EmployeeID: "worker-a", Role: domain.EmployeeRoleEmployee},
			{ID: "worker-b-agent", EmployeeID: "worker-b", Role: domain.EmployeeRoleEmployee},
		},
		CreatedAt: now, UpdatedAt: now,
	}
	if err := memory.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, employee := range []domain.Employee{
		{ID: "leader", Name: "负责人", ParticipantID: "leader-agent", ConversationID: conversation.ID, TeamID: conversation.TeamID, Role: domain.EmployeeRoleTeamLeader, Status: domain.EmployeeStatusActive},
		{ID: "worker-a", Name: "上游员工", ParticipantID: "worker-a-agent", ConversationID: conversation.ID, TeamID: conversation.TeamID, Role: domain.EmployeeRoleEmployee, Status: domain.EmployeeStatusActive},
		{ID: "worker-b", Name: "下游员工", ParticipantID: "worker-b-agent", ConversationID: conversation.ID, TeamID: conversation.TeamID, Role: domain.EmployeeRoleEmployee, Status: domain.EmployeeStatusActive},
	} {
		if err := memory.CreateEmployee(ctx, employee); err != nil {
			t.Fatal(err)
		}
	}
	server := NewServer(memory, events.NewMemoryBus(), &runtime.Runtime{Store: memory}, permissions.NewInteractiveService())
	server.gateway.StartRun = func(domain.ID, runtime.RunInput) {}
	handler := server.Routes()
	create := func(body map[string]any) domain.TeamTask {
		response := performJSON(t, handler, http.MethodPost, "/api/conversations/conv-auto-flow/team-tasks", body)
		if response.Code != http.StatusCreated {
			t.Fatalf("create status=%d body=%s", response.Code, response.Body.String())
		}
		var payload struct {
			Task domain.TeamTask `json:"task"`
		}
		decodeBody(t, response, &payload)
		return payload.Task
	}
	root := create(map[string]any{"title": "根任务", "acceptanceCriteria": "全部完成", "assigneeEmployeeId": "leader"})
	rootClaim := performJSON(t, handler, http.MethodPost, "/api/conversations/conv-auto-flow/team-tasks/"+string(root.ID)+"/claim", map[string]any{"expectedRevision": root.Revision})
	if rootClaim.Code != http.StatusOK {
		t.Fatalf("root claim status=%d body=%s", rootClaim.Code, rootClaim.Body.String())
	}
	upstream := create(map[string]any{"parentTaskId": root.ID, "title": "场景实现", "acceptanceCriteria": "场景可用", "assigneeEmployeeId": "worker-a"})
	downstream := create(map[string]any{"parentTaskId": root.ID, "dependencyTaskIds": []domain.ID{upstream.ID}, "title": "集成测试", "acceptanceCriteria": "集成通过", "assigneeEmployeeId": "worker-b"})
	if downstream.DispatchStatus != domain.TeamTaskDispatchPending {
		t.Fatalf("downstream dispatch=%s, want pending", downstream.DispatchStatus)
	}
	before, err := memory.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{AgentID: "worker-b-agent"})
	if err != nil {
		t.Fatal(err)
	}
	if len(before.Turns) != 0 {
		t.Fatalf("downstream woke before dependency completed: %#v", before.Turns)
	}
	claimedResponse := performJSON(t, handler, http.MethodPost, "/api/conversations/conv-auto-flow/team-tasks/"+string(upstream.ID)+"/claim", map[string]any{"expectedRevision": upstream.Revision})
	if claimedResponse.Code != http.StatusOK {
		t.Fatalf("claim status=%d body=%s", claimedResponse.Code, claimedResponse.Body.String())
	}
	var claimed struct {
		Task domain.TeamTask `json:"task"`
	}
	decodeBody(t, claimedResponse, &claimed)
	if err := memory.SaveTeamTaskAgentPlan(ctx, domain.TeamTaskAgentPlan{
		TaskID: upstream.ID, EmployeeID: "worker-a", Revision: 1,
		Todos:     []domain.TeamTaskPlanTodo{{ID: "todo-upstream", Content: "完成场景", Status: domain.TeamTaskPlanTodoCompleted, CreatedAt: now, UpdatedAt: now}},
		CreatedAt: now, UpdatedAt: now,
	}, 0); err != nil {
		t.Fatal(err)
	}
	leaderBefore, err := memory.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{AgentID: "leader-agent"})
	if err != nil {
		t.Fatal(err)
	}
	submittedResponse := performJSON(t, handler, http.MethodPost, "/api/conversations/conv-auto-flow/team-tasks/"+string(upstream.ID)+"/submit", map[string]any{
		"expectedRevision": claimed.Task.Revision, "resultSummary": "已实现", "verificationEvidence": []string{"测试通过"},
	})
	if submittedResponse.Code != http.StatusOK {
		t.Fatalf("submit status=%d body=%s", submittedResponse.Code, submittedResponse.Body.String())
	}
	var submitted struct {
		Task domain.TeamTask `json:"task"`
	}
	decodeBody(t, submittedResponse, &submitted)
	leaderAfter, err := memory.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{AgentID: "leader-agent"})
	if err != nil {
		t.Fatal(err)
	}
	if len(leaderAfter.Turns) != len(leaderBefore.Turns)+1 {
		t.Fatalf("submit did not wake reviewer: before=%d after=%d", len(leaderBefore.Turns), len(leaderAfter.Turns))
	}
	accepted := performJSON(t, handler, http.MethodPost, "/api/conversations/conv-auto-flow/team-tasks/"+string(upstream.ID)+"/accept", map[string]any{"expectedRevision": submitted.Task.Revision})
	if accepted.Code != http.StatusOK {
		t.Fatalf("accept status=%d body=%s", accepted.Code, accepted.Body.String())
	}
	after, err := memory.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{AgentID: "worker-b-agent"})
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Turns) != 1 || after.Turns[0].Turn.Source.Kind != domain.ConversationTurnSourceBoard {
		t.Fatalf("downstream turns=%#v", after.Turns)
	}
	updatedDownstream, err := memory.GetTeamTask(ctx, downstream.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updatedDownstream.DispatchStatus != domain.TeamTaskDispatchStarted {
		t.Fatalf("downstream dispatch=%s, want started", updatedDownstream.DispatchStatus)
	}
	downstreamClaim := performJSON(t, handler, http.MethodPost, "/api/conversations/conv-auto-flow/team-tasks/"+string(downstream.ID)+"/claim", map[string]any{"expectedRevision": updatedDownstream.Revision})
	if downstreamClaim.Code != http.StatusOK {
		t.Fatalf("downstream claim status=%d body=%s", downstreamClaim.Code, downstreamClaim.Body.String())
	}
	var claimedDownstream struct {
		Task domain.TeamTask `json:"task"`
	}
	decodeBody(t, downstreamClaim, &claimedDownstream)
	if err := memory.SaveTeamTaskAgentPlan(ctx, domain.TeamTaskAgentPlan{
		TaskID: downstream.ID, EmployeeID: "worker-b", Revision: 1,
		Todos:     []domain.TeamTaskPlanTodo{{ID: "todo-downstream", Content: "完成集成", Status: domain.TeamTaskPlanTodoCompleted, CreatedAt: now, UpdatedAt: now}},
		CreatedAt: now, UpdatedAt: now,
	}, 0); err != nil {
		t.Fatal(err)
	}
	downstreamSubmit := performJSON(t, handler, http.MethodPost, "/api/conversations/conv-auto-flow/team-tasks/"+string(downstream.ID)+"/submit", map[string]any{
		"expectedRevision": claimedDownstream.Task.Revision, "resultSummary": "集成通过", "verificationEvidence": []string{"端到端测试通过"},
	})
	if downstreamSubmit.Code != http.StatusOK {
		t.Fatalf("downstream submit status=%d body=%s", downstreamSubmit.Code, downstreamSubmit.Body.String())
	}
	var submittedDownstream struct {
		Task domain.TeamTask `json:"task"`
	}
	decodeBody(t, downstreamSubmit, &submittedDownstream)
	leaderBeforeFinalAccept, err := memory.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{AgentID: "leader-agent"})
	if err != nil {
		t.Fatal(err)
	}
	downstreamAccept := performJSON(t, handler, http.MethodPost, "/api/conversations/conv-auto-flow/team-tasks/"+string(downstream.ID)+"/accept", map[string]any{"expectedRevision": submittedDownstream.Task.Revision})
	if downstreamAccept.Code != http.StatusOK {
		t.Fatalf("downstream accept status=%d body=%s", downstreamAccept.Code, downstreamAccept.Body.String())
	}
	leaderAfterFinalAccept, err := memory.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{AgentID: "leader-agent"})
	if err != nil {
		t.Fatal(err)
	}
	if len(leaderAfterFinalAccept.Turns) != len(leaderBeforeFinalAccept.Turns)+1 {
		t.Fatalf("all children completed did not wake root owner: before=%d after=%d", len(leaderBeforeFinalAccept.Turns), len(leaderAfterFinalAccept.Turns))
	}
}

func TestAdvanceTeamTaskFlowConcurrentCompletionOnlyNotifiesRootOwnerOnce(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID: "conv-concurrent-flow-ready", TeamID: "T-CONCURRENT-FLOW", Kind: domain.ConversationKindTeam,
		Participants: []domain.ConversationAgent{{ID: "leader-agent", EmployeeID: "leader", Role: domain.EmployeeRoleTeamLeader, IsLeader: true}},
		CreatedAt:    now, UpdatedAt: now,
	}
	if err := memory.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	if err := memory.CreateEmployee(ctx, domain.Employee{
		ID: "leader", ParticipantID: "leader-agent", ConversationID: conversation.ID, TeamID: conversation.TeamID,
		Role: domain.EmployeeRoleTeamLeader, Status: domain.EmployeeStatusActive,
	}); err != nil {
		t.Fatal(err)
	}
	server := NewServer(memory, events.NewMemoryBus(), &runtime.Runtime{Store: memory}, permissions.NewInteractiveService())
	server.gateway.StartRun = func(domain.ID, runtime.RunInput) {}
	parent := domain.TeamTask{
		ID: "task-root", TeamID: conversation.TeamID, ConversationID: conversation.ID, Title: "根任务", AcceptanceCriteria: "全部完成",
		Status: domain.TeamTaskStatusInProgress, Priority: domain.TeamTaskPriorityHigh, AssigneeEmployeeID: "leader",
		DispatchStatus: domain.TeamTaskDispatchStarted, Revision: 1, CreatedAt: now, UpdatedAt: now,
	}
	children := []domain.TeamTask{
		{ID: "task-child-a", ParentTaskID: parent.ID, TeamID: conversation.TeamID, ConversationID: conversation.ID, Title: "子任务 A", AcceptanceCriteria: "完成", Status: domain.TeamTaskStatusCompleted, Priority: domain.TeamTaskPriorityNormal, DispatchStatus: domain.TeamTaskDispatchStarted, Revision: 2, CreatedAt: now, UpdatedAt: now},
		{ID: "task-child-b", ParentTaskID: parent.ID, TeamID: conversation.TeamID, ConversationID: conversation.ID, Title: "子任务 B", AcceptanceCriteria: "完成", Status: domain.TeamTaskStatusCompleted, Priority: domain.TeamTaskPriorityNormal, DispatchStatus: domain.TeamTaskDispatchStarted, Revision: 2, CreatedAt: now, UpdatedAt: now},
	}
	if err := memory.CreateTeamTask(ctx, parent); err != nil {
		t.Fatal(err)
	}
	for _, child := range children {
		if err := memory.CreateTeamTask(ctx, child); err != nil {
			t.Fatal(err)
		}
	}

	start := make(chan struct{})
	errs := make(chan error, len(children))
	for _, child := range children {
		child := child
		go func() {
			<-start
			errs <- server.advanceTeamTaskFlow(ctx, child)
		}()
	}
	close(start)
	for range children {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	turns, err := memory.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{AgentID: "leader-agent"})
	if err != nil {
		t.Fatal(err)
	}
	if len(turns.Turns) != 1 {
		t.Fatalf("并发完成只能创建一个根任务汇总轮次：%d", len(turns.Turns))
	}
	updatedParent, err := memory.GetTeamTask(ctx, parent.ID)
	if err != nil || updatedParent.FlowReadyNotifiedAt == nil {
		t.Fatalf("parent=%#v err=%v", updatedParent, err)
	}
}

func TestTeamTaskFlowKeepsOneActiveCardPerEmployee(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID: "conv-capacity", TeamID: "T-CAPACITY", Kind: domain.ConversationKindTeam,
		Participants: []domain.ConversationAgent{{ID: "leader-agent", EmployeeID: "leader", Role: domain.EmployeeRoleTeamLeader, IsLeader: true}, {ID: "worker-agent", EmployeeID: "worker", Role: domain.EmployeeRoleEmployee}},
		CreatedAt:    now, UpdatedAt: now,
	}
	if err := memory.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, employee := range []domain.Employee{
		{ID: "leader", ParticipantID: "leader-agent", ConversationID: conversation.ID, TeamID: conversation.TeamID, Role: domain.EmployeeRoleTeamLeader, Status: domain.EmployeeStatusActive},
		{ID: "worker", ParticipantID: "worker-agent", ConversationID: conversation.ID, TeamID: conversation.TeamID, Role: domain.EmployeeRoleEmployee, Status: domain.EmployeeStatusActive},
	} {
		if err := memory.CreateEmployee(ctx, employee); err != nil {
			t.Fatal(err)
		}
	}
	server := NewServer(memory, events.NewMemoryBus(), &runtime.Runtime{Store: memory}, permissions.NewInteractiveService())
	server.gateway.StartRun = func(domain.ID, runtime.RunInput) {}
	handler := server.Routes()
	create := func(title string) domain.TeamTask {
		response := performJSON(t, handler, http.MethodPost, "/api/conversations/conv-capacity/team-tasks", map[string]any{"title": title, "acceptanceCriteria": "完成", "assigneeEmployeeId": "worker"})
		if response.Code != http.StatusCreated {
			t.Fatalf("create status=%d body=%s", response.Code, response.Body.String())
		}
		var payload struct {
			Task domain.TeamTask `json:"task"`
		}
		decodeBody(t, response, &payload)
		return payload.Task
	}
	first := create("第一张卡")
	second := create("第二张卡")
	if first.DispatchStatus != domain.TeamTaskDispatchStarted || second.DispatchStatus != domain.TeamTaskDispatchPending {
		t.Fatalf("dispatch first=%s second=%s", first.DispatchStatus, second.DispatchStatus)
	}
	turns, err := memory.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{AgentID: "worker-agent"})
	if err != nil {
		t.Fatal(err)
	}
	if len(turns.Turns) != 1 {
		t.Fatalf("worker should receive one active card, turns=%d", len(turns.Turns))
	}
	storedFirst, err := memory.GetTeamTask(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	storedFirst.Status = domain.TeamTaskStatusReview
	storedFirst.Revision++
	if err := memory.UpdateTeamTask(ctx, storedFirst, storedFirst.Revision-1); err != nil {
		t.Fatal(err)
	}
	accepted := performJSON(t, handler, http.MethodPost, "/api/conversations/conv-capacity/team-tasks/"+string(first.ID)+"/accept", map[string]any{"expectedRevision": storedFirst.Revision})
	if accepted.Code != http.StatusOK {
		t.Fatalf("accept status=%d body=%s", accepted.Code, accepted.Body.String())
	}
	turns, err = memory.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{AgentID: "worker-agent"})
	if err != nil {
		t.Fatal(err)
	}
	if len(turns.Turns) != 2 {
		t.Fatalf("second card should dispatch after first completed, turns=%d", len(turns.Turns))
	}
}

func TestResumeTeamTaskFlowsRecoversReviewAndPendingDispatchOnce(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID: "conv-recover-flow", TeamID: "T-RECOVER", Kind: domain.ConversationKindTeam,
		Participants: []domain.ConversationAgent{{ID: "leader-agent", EmployeeID: "leader", Role: domain.EmployeeRoleTeamLeader, IsLeader: true}, {ID: "worker-agent", EmployeeID: "worker", Role: domain.EmployeeRoleEmployee}},
		CreatedAt:    now, UpdatedAt: now,
	}
	if err := memory.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, employee := range []domain.Employee{
		{ID: "leader", ParticipantID: "leader-agent", ConversationID: conversation.ID, TeamID: conversation.TeamID, Role: domain.EmployeeRoleTeamLeader, Status: domain.EmployeeStatusActive},
		{ID: "worker", ParticipantID: "worker-agent", ConversationID: conversation.ID, TeamID: conversation.TeamID, Role: domain.EmployeeRoleEmployee, Status: domain.EmployeeStatusActive},
	} {
		if err := memory.CreateEmployee(ctx, employee); err != nil {
			t.Fatal(err)
		}
	}
	review := domain.TeamTask{
		ID: "task-review-recover", TeamID: conversation.TeamID, ConversationID: conversation.ID, Title: "等待验收", AcceptanceCriteria: "通过",
		Status: domain.TeamTaskStatusReview, Priority: domain.TeamTaskPriorityNormal, AssigneeEmployeeID: "worker", Origin: domain.TeamTaskOriginTeam,
		DispatchStatus: domain.TeamTaskDispatchStarted, Revision: 1, CreatedAt: now, UpdatedAt: now,
	}
	ready := domain.TeamTask{
		ID: "task-ready-recover", TeamID: conversation.TeamID, ConversationID: conversation.ID, Title: "等待派发", AcceptanceCriteria: "通过",
		Status: domain.TeamTaskStatusUnclaimed, Priority: domain.TeamTaskPriorityNormal, AssigneeEmployeeID: "worker", Origin: domain.TeamTaskOriginTeam,
		DispatchStatus: domain.TeamTaskDispatchPending, Revision: 1, CreatedAt: now.Add(time.Second), UpdatedAt: now.Add(time.Second),
	}
	blockedAt := now.Add(2 * time.Second)
	blocked := domain.TeamTask{
		ID: "task-blocked-recover", TeamID: conversation.TeamID, ConversationID: conversation.ID, Title: "等待负责人处理阻塞", AcceptanceCriteria: "通过",
		Status: domain.TeamTaskStatusBlocked, Priority: domain.TeamTaskPriorityHigh, AssigneeEmployeeID: "worker", Blocker: "缺少依赖服务",
		NeedsChairmanDecision: true, BlockedAt: &blockedAt, DispatchStatus: domain.TeamTaskDispatchStarted, Revision: 2, CreatedAt: blockedAt, UpdatedAt: blockedAt,
	}
	failedAt := now.Add(3 * time.Second)
	failed := domain.TeamTask{
		ID: "task-failed-recover", TeamID: conversation.TeamID, ConversationID: conversation.ID, Title: "等待处理派发失败", AcceptanceCriteria: "通过",
		Status: domain.TeamTaskStatusUnclaimed, Priority: domain.TeamTaskPriorityHigh, AssigneeEmployeeID: "worker", DispatchMessage: "目标 Agent 不可用",
		LastDispatchedAt: &failedAt, DispatchStatus: domain.TeamTaskDispatchFailed, Revision: 2, CreatedAt: failedAt, UpdatedAt: failedAt,
	}
	server := NewServer(memory, events.NewMemoryBus(), nil, permissions.NewInteractiveService())
	server.gateway.StartRun = func(domain.ID, runtime.RunInput) {}
	for _, task := range []domain.TeamTask{review, ready, blocked, failed} {
		if err := memory.CreateTeamTask(ctx, task); err != nil {
			t.Fatal(err)
		}
	}
	server.resumeTeamTaskFlows(ctx)
	leaderTurns, err := memory.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{AgentID: "leader-agent"})
	if err != nil {
		t.Fatal(err)
	}
	workerTurns, err := memory.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{AgentID: "worker-agent"})
	if err != nil {
		t.Fatal(err)
	}
	server.resumeTeamTaskFlows(ctx)
	leaderAgain, _ := memory.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{AgentID: "leader-agent"})
	workerAgain, _ := memory.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{AgentID: "worker-agent"})
	if len(leaderTurns.Turns) != 3 || len(workerTurns.Turns) != 1 || len(leaderAgain.Turns) != len(leaderTurns.Turns) || len(workerAgain.Turns) != len(workerTurns.Turns) {
		t.Fatalf("recovery should notify once: first leader=%d worker=%d second leader=%d worker=%d", len(leaderTurns.Turns), len(workerTurns.Turns), len(leaderAgain.Turns), len(workerAgain.Turns))
	}
	recoveredReview, _ := memory.GetTeamTask(ctx, review.ID)
	recoveredReady, _ := memory.GetTeamTask(ctx, ready.ID)
	if recoveredReview.ReviewerNotifiedAt == nil || recoveredReady.DispatchStatus != domain.TeamTaskDispatchStarted {
		t.Fatalf("recovered review=%#v ready=%#v", recoveredReview, recoveredReady)
	}
}
