package tools

import (
	"context"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
	"nocode_go/internal/teamtask"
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

	var createDispatchRequest teamtask.DispatchRequest
	leaderExec := Execution{Conversation: conversation, AgentConfig: domain.AgentConfig{ID: "leader"}, Store: memory, Call: domain.ToolCall{ID: "create", Name: "team_task_manage_create", Arguments: map[string]any{
		"title": "实现看板", "acceptance_criteria": "测试通过", "assignee_employee_id": "emp-worker",
	}}}
	leaderExec.DispatchTeamTask = func(_ context.Context, task domain.TeamTask, request teamtask.DispatchRequest) (domain.TeamTask, error) {
		createDispatchRequest = request
		task.DispatchStatus = domain.TeamTaskDispatchStarted
		return task, nil
	}
	if result, _ := (TeamTaskManageCreateTool{}).Execute(ctx, leaderExec); result.IsError || !strings.Contains(result.Content, "已创建并派发") {
		t.Fatalf("create result = %#v", result)
	}
	if createDispatchRequest.Reason != teamtask.DispatchReasonCreate || createDispatchRequest.ActorEmployeeID != "emp-leader" {
		t.Fatalf("create dispatch request = %#v", createDispatchRequest)
	}
	tasks, _ := memory.ListTeamTasks(ctx, domain.TeamTaskFilter{TeamID: conversation.TeamID})
	if len(tasks) != 1 {
		t.Fatalf("tasks = %#v", tasks)
	}
	task := tasks[0]

	workerExec := Execution{Conversation: conversation, AgentConfig: domain.AgentConfig{ID: "worker"}, Store: memory}
	workerExec.Call = domain.ToolCall{ID: "claim", Name: "team_task_claim", Arguments: map[string]any{"id": string(task.ID), "expected_revision": int(task.Revision)}}
	if result, _ := (TeamTaskClaimTool{}).Execute(ctx, workerExec); result.IsError {
		t.Fatalf("claim result = %#v", result)
	}
	claimed, _ := memory.GetTeamTask(ctx, task.ID)

	workerExec.Call = domain.ToolCall{ID: "stale", Name: "team_task_block", Arguments: map[string]any{"id": string(task.ID), "expected_revision": int(task.Revision), "blocker": "缺少权限"}}
	stale, _ := (TeamTaskBlockTool{}).Execute(ctx, workerExec)
	if !stale.IsError || !strings.Contains(stale.Content, "请刷新后重试") {
		t.Fatalf("stale result = %#v", stale)
	}

	workerExec.Call = domain.ToolCall{ID: "read", Name: "team_task_read", Arguments: map[string]any{"id": string(task.ID)}}
	if result, _ := (TeamTaskReadTool{}).Execute(ctx, workerExec); result.IsError || !strings.Contains(result.Content, `"revision":2`) {
		t.Fatalf("read result = %#v", result)
	}
	workerExec.Call = domain.ToolCall{ID: "plan", Name: "team_task_plan_update", Arguments: map[string]any{
		"task_id": string(task.ID), "expected_plan_revision": 0, "todos": []any{
			map[string]any{"content": "实现并验证看板", "status": "completed"},
		},
	}}
	if result, _ := (TeamTaskPlanUpdateTool{}).Execute(ctx, workerExec); result.IsError || !strings.Contains(result.Content, `"percent":100`) {
		t.Fatalf("plan result = %#v", result)
	}
	workerExec.Call = domain.ToolCall{ID: "submit", Name: "team_task_submit", Arguments: map[string]any{
		"id": string(task.ID), "expected_revision": int(claimed.Revision), "result_summary": "已实现", "verification_evidence": []any{"go test ./... 通过"},
	}}
	if result, _ := (TeamTaskSubmitTool{}).Execute(ctx, workerExec); result.IsError {
		t.Fatalf("submit result = %#v", result)
	}
	submitted, _ := memory.GetTeamTask(ctx, task.ID)
	leaderExec.Call = domain.ToolCall{ID: "accept", Name: "team_task_accept", Arguments: map[string]any{"id": string(task.ID), "expected_revision": int(submitted.Revision)}}
	if result, _ := (TeamTaskAcceptTool{}).Execute(ctx, leaderExec); result.IsError {
		t.Fatalf("accept result = %#v", result)
	}
	completed, _ := memory.GetTeamTask(ctx, task.ID)
	if completed.Status != domain.TeamTaskStatusCompleted {
		t.Fatalf("status = %s", completed.Status)
	}
}

func TestTeamTaskAtomicToolsHaveFixedSchemas(t *testing.T) {
	registry := NewStaticRegistry(Builtins()...)
	for _, removed := range []string{"todo_read", "todo_write", "team_task_work_action", "team_task_manage_action", "company_team_task_action"} {
		if _, ok := registry.Get(removed); ok {
			t.Fatalf("已删除工具 %q 不应继续注册", removed)
		}
	}
	for _, name := range []string{
		"team_task_plan_update", "team_task_claim", "team_task_submit", "team_task_block", "team_task_assign",
		"team_task_update", "team_task_dependencies_update", "team_task_collaborators_update", "team_task_accept", "team_task_reject", "team_task_resume", "team_task_cancel", "team_task_archive", "team_task_retry_dispatch",
	} {
		tool, ok := registry.Get(name)
		if !ok {
			t.Fatalf("缺少原子工具 %q", name)
		}
		schema := tool.Spec().Parameters
		if schema["additionalProperties"] != false {
			t.Fatalf("工具 %q 必须拒绝未声明参数: %#v", name, schema)
		}
		properties, _ := schema["properties"].(map[string]any)
		if _, exists := properties["action"]; exists {
			t.Fatalf("原子工具 %q 不应暴露 action 参数", name)
		}
	}
}

func TestTeamTaskDynamicUpdateToolsNotifyAssigneeAndPauseDependencies(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	now := time.Date(2026, 8, 18, 10, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-dynamic-tools", TeamID: "T-DYNAMIC", Kind: domain.ConversationKindTeam, CreatedAt: now, UpdatedAt: now}
	if err := memory.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, employee := range []domain.Employee{
		{ID: "leader-id", ParticipantID: "leader", ConversationID: conversation.ID, TeamID: conversation.TeamID, Role: domain.EmployeeRoleTeamLeader, Status: domain.EmployeeStatusActive},
		{ID: "worker-id", ParticipantID: "worker", ConversationID: conversation.ID, TeamID: conversation.TeamID, Role: domain.EmployeeRoleEmployee, Status: domain.EmployeeStatusActive},
	} {
		if err := memory.CreateEmployee(ctx, employee); err != nil {
			t.Fatal(err)
		}
	}
	dueAt := now.Add(24 * time.Hour)
	for _, task := range []domain.TeamTask{
		{ID: "root", TeamID: conversation.TeamID, ConversationID: conversation.ID, Title: "任务流", AcceptanceCriteria: "完成", Status: domain.TeamTaskStatusInProgress, Revision: 1, CreatedAt: now, UpdatedAt: now},
		{ID: "upstream", ParentTaskID: "root", TeamID: conversation.TeamID, ConversationID: conversation.ID, Title: "上游实现", AcceptanceCriteria: "完成", Status: domain.TeamTaskStatusInProgress, Revision: 1, CreatedAt: now, UpdatedAt: now},
		{ID: "target", ParentTaskID: "root", TeamID: conversation.TeamID, ConversationID: conversation.ID, Title: "旧任务", Detail: "旧说明", AcceptanceCriteria: "旧标准", Priority: domain.TeamTaskPriorityNormal, DueAt: &dueAt, Status: domain.TeamTaskStatusInProgress, AssigneeEmployeeID: "worker-id", DispatchStatus: domain.TeamTaskDispatchStarted, Revision: 2, CreatedAt: now, UpdatedAt: now},
		{ID: "unassigned", TeamID: conversation.TeamID, ConversationID: conversation.ID, Title: "未指派任务", AcceptanceCriteria: "完成", Status: domain.TeamTaskStatusUnclaimed, Revision: 1, CreatedAt: now, UpdatedAt: now},
	} {
		if err := memory.CreateTeamTask(ctx, task); err != nil {
			t.Fatal(err)
		}
	}

	var notifications []string
	leaderExec := Execution{
		Conversation: conversation, AgentConfig: domain.AgentConfig{ID: "leader"}, Store: memory,
		NotifyTeamTaskAssignee: func(_ context.Context, _ domain.TeamTask, _ domain.ID, content string) error {
			notifications = append(notifications, content)
			return nil
		},
	}
	leaderExec.Call = domain.ToolCall{ID: "update", Name: "team_task_update", Arguments: map[string]any{
		"id": "target", "expected_revision": 2, "title": "新任务", "detail": "", "acceptance_criteria": "新标准", "priority": "urgent", "due_at": "",
	}}
	result, _ := (TeamTaskUpdateTool{}).Execute(ctx, leaderExec)
	if result.IsError {
		t.Fatalf("update result=%#v", result)
	}
	updated, _ := memory.GetTeamTask(ctx, "target")
	if updated.Title != "新任务" || updated.Detail != "" || updated.AcceptanceCriteria != "新标准" || updated.Priority != domain.TeamTaskPriorityUrgent || updated.DueAt != nil || updated.Revision != 3 {
		t.Fatalf("updated=%#v", updated)
	}
	if len(notifications) != 1 || !strings.Contains(notifications[0], "修改字段：任务标题、任务说明、验收标准、优先级、截止时间") || !strings.Contains(notifications[0], "revision=3") || !strings.Contains(notifications[0], "team_task_read") {
		t.Fatalf("notifications=%#v", notifications)
	}

	leaderExec.Call = domain.ToolCall{ID: "dependencies", Name: "team_task_dependencies_update", Arguments: map[string]any{
		"id": "target", "expected_revision": 3, "dependency_task_ids": []any{"upstream"},
	}}
	result, _ = (TeamTaskDependenciesUpdateTool{}).Execute(ctx, leaderExec)
	if result.IsError {
		t.Fatalf("dependencies result=%#v", result)
	}
	paused, _ := memory.GetTeamTask(ctx, "target")
	if paused.Status != domain.TeamTaskStatusUnclaimed || paused.DispatchStatus != domain.TeamTaskDispatchPending || paused.Revision != 4 {
		t.Fatalf("paused=%#v", paused)
	}
	if len(notifications) != 2 || !strings.Contains(notifications[1], "已暂停") || !strings.Contains(notifications[1], "[upstream] 上游实现") || !strings.Contains(notifications[1], "revision=4") {
		t.Fatalf("pause notifications=%#v", notifications)
	}

	dispatchCalls := 0
	var dispatchRequest teamtask.DispatchRequest
	leaderExec.DispatchTeamTask = func(_ context.Context, task domain.TeamTask, request teamtask.DispatchRequest) (domain.TeamTask, error) {
		dispatchCalls++
		dispatchRequest = request
		task.DispatchStatus = domain.TeamTaskDispatchStarted
		task.Revision++
		return task, nil
	}
	leaderExec.Call = domain.ToolCall{ID: "clear-dependencies", Name: "team_task_dependencies_update", Arguments: map[string]any{
		"id": "target", "expected_revision": 4, "dependency_task_ids": []any{},
	}}
	result, _ = (TeamTaskDependenciesUpdateTool{}).Execute(ctx, leaderExec)
	if result.IsError || dispatchCalls != 1 || dispatchRequest.Reason != teamtask.DispatchReasonDependencyUpdated || dispatchRequest.ActorEmployeeID != "leader-id" || len(notifications) != 2 || !strings.Contains(result.Content, "重新派发") {
		t.Fatalf("clear result=%#v dispatch=%d request=%#v notifications=%#v", result, dispatchCalls, dispatchRequest, notifications)
	}

	leaderExec.Call = domain.ToolCall{ID: "unassigned-update", Name: "team_task_update", Arguments: map[string]any{
		"id": "unassigned", "expected_revision": 1, "title": "未指派任务已改",
	}}
	result, _ = (TeamTaskUpdateTool{}).Execute(ctx, leaderExec)
	if result.IsError || len(notifications) != 2 {
		t.Fatalf("unassigned result=%#v notifications=%#v", result, notifications)
	}

	workerExec := leaderExec
	workerExec.AgentConfig = domain.AgentConfig{ID: "worker"}
	workerExec.Call = domain.ToolCall{ID: "worker-update", Name: "team_task_update", Arguments: map[string]any{
		"id": "unassigned", "expected_revision": 2, "title": "普通成员修改",
	}}
	result, _ = (TeamTaskUpdateTool{}).Execute(ctx, workerExec)
	if !result.IsError || !strings.Contains(result.Content, "只有团队负责人") {
		t.Fatalf("worker result=%#v", result)
	}
}
