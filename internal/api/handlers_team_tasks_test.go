package api

import (
	"context"
	"net/http"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/permissions"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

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
