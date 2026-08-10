package tools

import (
	"context"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func TestTeamTaskToolsCompleteBoardWorkflowAndRecoverRevisionConflict(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	conversation := domain.Conversation{ID: "conv-board-tools", TeamID: "T1001", Kind: domain.ConversationKindTeam, Title: "研发组", Participants: []domain.ConversationAgent{
		{ID: "leader", EmployeeID: "emp-leader", Role: domain.EmployeeRoleTeamLeader, IsLeader: true},
		{ID: "worker", EmployeeID: "emp-worker", Role: domain.EmployeeRoleEmployee},
	}, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	if err := memory.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, employee := range []domain.Employee{
		{ID: "emp-leader", ParticipantID: "leader", ConversationID: conversation.ID, TeamID: conversation.TeamID, Name: "负责人", Role: domain.EmployeeRoleTeamLeader, Status: domain.EmployeeStatusActive},
		{ID: "emp-worker", ParticipantID: "worker", ConversationID: conversation.ID, TeamID: conversation.TeamID, Name: "开发", Role: domain.EmployeeRoleEmployee, Status: domain.EmployeeStatusActive},
	} {
		if err := memory.CreateEmployee(ctx, employee); err != nil {
			t.Fatal(err)
		}
	}

	leaderExec := Execution{Conversation: conversation, AgentConfig: domain.AgentConfig{ID: "leader"}, Store: memory, Call: domain.ToolCall{ID: "create", Name: "team_task_manage_create", Arguments: map[string]any{
		"title": "实现看板", "acceptance_criteria": "测试通过", "assignee_employee_id": "emp-worker",
	}}}
	if result, _ := (TeamTaskManageCreateTool{}).Execute(ctx, leaderExec); result.IsError {
		t.Fatalf("create result = %#v", result)
	}
	tasks, _ := memory.ListTeamTasks(ctx, domain.TeamTaskFilter{TeamID: conversation.TeamID})
	if len(tasks) != 1 {
		t.Fatalf("tasks = %#v", tasks)
	}
	task := tasks[0]

	workerExec := Execution{Conversation: conversation, AgentConfig: domain.AgentConfig{ID: "worker"}, Store: memory}
	workerExec.Call = domain.ToolCall{ID: "claim", Name: "team_task_work_action", Arguments: map[string]any{"id": string(task.ID), "action": "claim", "expected_revision": int(task.Revision)}}
	if result, _ := (TeamTaskWorkActionTool{}).Execute(ctx, workerExec); result.IsError {
		t.Fatalf("claim result = %#v", result)
	}
	claimed, _ := memory.GetTeamTask(ctx, task.ID)

	workerExec.Call = domain.ToolCall{ID: "stale", Name: "team_task_work_action", Arguments: map[string]any{"id": string(task.ID), "action": "block", "expected_revision": int(task.Revision), "blocker": "缺少权限"}}
	stale, _ := (TeamTaskWorkActionTool{}).Execute(ctx, workerExec)
	if !stale.IsError || !strings.Contains(stale.Content, "请刷新后重试") {
		t.Fatalf("stale result = %#v", stale)
	}

	workerExec.Call = domain.ToolCall{ID: "read", Name: "team_task_read", Arguments: map[string]any{"id": string(task.ID)}}
	if result, _ := (TeamTaskReadTool{}).Execute(ctx, workerExec); result.IsError || !strings.Contains(result.Content, `"revision":2`) {
		t.Fatalf("read result = %#v", result)
	}
	workerExec.Call = domain.ToolCall{ID: "submit", Name: "team_task_work_action", Arguments: map[string]any{
		"id": string(task.ID), "action": "submit", "expected_revision": int(claimed.Revision), "result_summary": "已实现", "verification_evidence": []any{"go test ./... 通过"},
	}}
	if result, _ := (TeamTaskWorkActionTool{}).Execute(ctx, workerExec); result.IsError {
		t.Fatalf("submit result = %#v", result)
	}
	submitted, _ := memory.GetTeamTask(ctx, task.ID)
	leaderExec.Call = domain.ToolCall{ID: "accept", Name: "team_task_manage_action", Arguments: map[string]any{"id": string(task.ID), "action": "accept", "expected_revision": int(submitted.Revision)}}
	if result, _ := (TeamTaskManageActionTool{}).Execute(ctx, leaderExec); result.IsError {
		t.Fatalf("accept result = %#v", result)
	}
	completed, _ := memory.GetTeamTask(ctx, task.ID)
	if completed.Status != domain.TeamTaskStatusCompleted {
		t.Fatalf("status = %s", completed.Status)
	}
}
