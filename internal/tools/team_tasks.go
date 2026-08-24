package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/teamtask"
)

type TeamTaskListTool struct{}
type TeamTaskReadTool struct{}
type TeamTaskManageCreateTool struct{}
type CompanyTeamTaskCreateTool struct{}
type TeamTaskClaimTool struct{}
type TeamTaskSubmitTool struct{}
type TeamTaskBlockTool struct{}
type TeamTaskUpdateTool struct{}
type TeamTaskDependenciesUpdateTool struct{}
type TeamTaskAssignTool struct{}
type TeamTaskAcceptTool struct{}
type TeamTaskRejectTool struct{}
type TeamTaskResumeTool struct{}
type TeamTaskArchiveTool struct{}
type TeamTaskRetryDispatchTool struct{}
type TeamTaskPlanUpdateTool struct{}
type TeamTaskCollaboratorsUpdateTool struct{}
type TeamTaskCancelTool struct{}

type teamTaskSummary struct {
	Task     domain.TeamTask         `json:"task"`
	Progress domain.TeamTaskProgress `json:"progress"`
}

type teamTaskDetail struct {
	Task     domain.TeamTask            `json:"task"`
	Plans    []domain.TeamTaskAgentPlan `json:"plans"`
	Progress domain.TeamTaskProgress    `json:"progress"`
}

func (TeamTaskListTool) Spec() Spec {
	return Spec{Name: "team_task_list", Description: "读取当前团队看板任务；董事长秘书可读取全公司任务。", PermissionMode: PermissionReadonly, Parameters: objectSchema(map[string]any{
		"status": map[string]any{"type": "string", "description": "可选状态"}, "team_id": map[string]any{"type": "string", "description": "公司看板可选主责团队"},
		"include_archived": map[string]any{"type": "boolean"},
	}, nil)}
}

func (TeamTaskListTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	_, scope, err := teamTaskActorScope(ctx, exec)
	if err != nil {
		return teamTaskResult(exec, err.Error(), true), nil
	}
	filter := domain.TeamTaskFilter{Status: domain.TeamTaskStatus(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "status"))), IncludeArchived: boolArg(exec.Call.Arguments, "include_archived")}
	if scope.Company {
		filter.TeamID = strings.TrimSpace(stringArgAny(exec.Call.Arguments, "team_id", "teamId"))
	}
	tasks, err := (teamtask.Service{Store: exec.Store}).List(ctx, scope, filter)
	if err != nil {
		return teamTaskResult(exec, err.Error(), true), nil
	}
	service := teamtask.Service{Store: exec.Store}
	summaries := make([]teamTaskSummary, 0, len(tasks))
	for _, task := range tasks {
		progress, progressErr := service.Progress(ctx, task)
		if progressErr != nil {
			return teamTaskResult(exec, progressErr.Error(), true), nil
		}
		summaries = append(summaries, teamTaskSummary{Task: task, Progress: progress})
	}
	data, _ := json.Marshal(summaries)
	return teamTaskResult(exec, string(data), false), nil
}

func (TeamTaskReadTool) Spec() Spec {
	return Spec{Name: "team_task_read", Description: "根据任务 ID 读取完整任务卡，开始工作前必须调用。", PermissionMode: PermissionReadonly, Parameters: objectSchema(map[string]any{"id": map[string]any{"type": "string"}}, []string{"id"})}
}

func (TeamTaskReadTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	_, scope, err := teamTaskActorScope(ctx, exec)
	if err != nil {
		return teamTaskResult(exec, err.Error(), true), nil
	}
	task, err := (teamtask.Service{Store: exec.Store}).Get(ctx, scope, domain.ID(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "id"))))
	if err != nil {
		return teamTaskResult(exec, err.Error(), true), nil
	}
	service := teamtask.Service{Store: exec.Store}
	plans, err := service.Plans(ctx, task)
	if err != nil {
		return teamTaskResult(exec, err.Error(), true), nil
	}
	progress, err := service.Progress(ctx, task)
	if err != nil {
		return teamTaskResult(exec, err.Error(), true), nil
	}
	data, _ := json.Marshal(teamTaskDetail{Task: task, Plans: plans, Progress: progress})
	return teamTaskResult(exec, string(data), false), nil
}

func (TeamTaskPlanUpdateTool) Spec() Spec {
	return Spec{Name: "team_task_plan_update", Description: "用完整快照创建或更新当前 Agent 在任务下的 Todo 计划；计划本身拥有独立 revision。", PermissionMode: PermissionNone, Parameters: objectSchema(map[string]any{
		"task_id":                map[string]any{"type": "string"},
		"expected_plan_revision": map[string]any{"type": "integer", "minimum": 0},
		"todos": map[string]any{"type": "array", "items": objectSchema(map[string]any{
			"id":      map[string]any{"type": "string", "description": "已有 Todo 必填；新增 Todo 不传，由系统生成。"},
			"content": map[string]any{"type": "string"},
			"status":  map[string]any{"type": "string", "enum": []string{"pending", "in_progress", "completed", "cancelled"}},
			"note":    map[string]any{"type": "string", "description": "取消时必填原因。"},
		}, []string{"content", "status"})},
	}, []string{"task_id", "expected_plan_revision", "todos"})}
}

func (TeamTaskPlanUpdateTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	_, scope, err := teamTaskActorScope(ctx, exec)
	if err != nil || scope.Company {
		return teamTaskResult(exec, "只有团队任务参与者可以维护自己的计划", true), nil
	}
	inputs, err := parseTeamTaskPlanTodos(exec.Call.Arguments["todos"])
	if err != nil {
		return teamTaskResult(exec, err.Error(), true), nil
	}
	plan, progress, err := (teamtask.Service{Store: exec.Store}).UpdatePlan(ctx, scope, domain.ID(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "task_id"))), int64(integerArg(exec.Call.Arguments, "expected_plan_revision")), inputs)
	if err != nil {
		return teamTaskResult(exec, err.Error(), true), nil
	}
	if exec.TeamTaskChanged != nil {
		if task, readErr := (teamtask.Service{Store: exec.Store}).Get(ctx, scope, plan.TaskID); readErr == nil {
			exec.TeamTaskChanged(ctx, task)
		}
	}
	data, _ := json.Marshal(struct {
		Plan     domain.TeamTaskAgentPlan `json:"plan"`
		Progress domain.TeamTaskProgress  `json:"progress"`
	}{Plan: plan, Progress: progress})
	return teamTaskResult(exec, string(data), false), nil
}

func (TeamTaskClaimTool) Spec() Spec {
	return Spec{Name: "team_task_claim", Description: "认领一张未开始的看板任务卡。", PermissionMode: PermissionNone, Parameters: teamTaskRevisionSchema(nil, nil)}
}

func (TeamTaskClaimTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	return executeMemberTeamTaskAction(ctx, exec, "claim")
}

func (TeamTaskSubmitTool) Spec() Spec {
	return Spec{Name: "team_task_submit", Description: "提交已完成的看板任务，等待负责人验收。", PermissionMode: PermissionNone, Parameters: teamTaskRevisionSchema(map[string]any{
		"result_summary":        map[string]any{"type": "string"},
		"verification_evidence": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
	}, []string{"result_summary", "verification_evidence"})}
}

func (TeamTaskSubmitTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	return executeMemberTeamTaskAction(ctx, exec, "submit")
}

func (TeamTaskBlockTool) Spec() Spec {
	return Spec{Name: "team_task_block", Description: "记录阻塞原因并把任务标记为受阻。", PermissionMode: PermissionNone, Parameters: teamTaskRevisionSchema(map[string]any{
		"blocker": map[string]any{"type": "string"},
	}, []string{"blocker"})}
}

func (TeamTaskBlockTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	return executeMemberTeamTaskAction(ctx, exec, "block")
}

func (TeamTaskManageCreateTool) Spec() Spec {
	return Spec{Name: "team_task_manage_create", Description: "团队负责人创建可验收的团队内部任务或子任务。", PermissionMode: PermissionNone, Parameters: teamTaskCreateSchema(false)}
}

func (TeamTaskManageCreateTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	_, scope, err := teamTaskActorScope(ctx, exec)
	if err != nil || !scope.CanManage || scope.Company {
		return teamTaskResult(exec, "只有团队负责人可以创建团队内部任务", true), nil
	}
	return executeTeamTaskCreate(ctx, exec, scope, "")
}

func (TeamTaskUpdateTool) Spec() Spec {
	return Spec{Name: "team_task_update", Description: "修改待认领、进行中或受阻任务的定义，并通知当前负责人重新读取任务卡。", PermissionMode: PermissionNone, Parameters: teamTaskRevisionSchema(map[string]any{
		"title":               map[string]any{"type": "string"},
		"detail":              map[string]any{"type": "string", "description": "传空字符串可清空任务说明。"},
		"acceptance_criteria": map[string]any{"type": "string"},
		"priority":            map[string]any{"type": "string", "enum": []string{"low", "normal", "high", "urgent"}},
		"due_at":              map[string]any{"type": "string", "description": "RFC3339 时间；传空字符串可清除截止时间。"},
	}, nil)}
}

func (TeamTaskUpdateTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	_, scope, err := teamTaskActorScope(ctx, exec)
	if err != nil {
		return teamTaskResult(exec, err.Error(), true), nil
	}
	if !scope.Company && !scope.CanManage {
		return teamTaskResult(exec, "只有团队负责人可以编辑任务定义", true), nil
	}

	input := teamtask.UpdateInput{}
	hasField := false
	if value, ok := exec.Call.Arguments["title"]; ok {
		text, valid := value.(string)
		if !valid {
			return teamTaskResult(exec, "任务标题必须是字符串", true), nil
		}
		input.Title, hasField = &text, true
	}
	if value, ok := exec.Call.Arguments["detail"]; ok {
		text, valid := value.(string)
		if !valid {
			return teamTaskResult(exec, "任务说明必须是字符串", true), nil
		}
		input.Detail, hasField = &text, true
	}
	if value, ok := exec.Call.Arguments["acceptance_criteria"]; ok {
		text, valid := value.(string)
		if !valid {
			return teamTaskResult(exec, "验收标准必须是字符串", true), nil
		}
		input.AcceptanceCriteria, hasField = &text, true
	}
	if value, ok := exec.Call.Arguments["priority"]; ok {
		text, valid := value.(string)
		if !valid {
			return teamTaskResult(exec, "任务优先级必须是字符串", true), nil
		}
		priority := domain.TeamTaskPriority(strings.TrimSpace(text))
		input.Priority, hasField = &priority, true
	}
	if value, ok := exec.Call.Arguments["due_at"]; ok {
		text, valid := value.(string)
		if !valid {
			return teamTaskResult(exec, "截止时间必须是字符串", true), nil
		}
		dueAt, parseErr := parseOptionalTime(text)
		if parseErr != nil {
			return teamTaskResult(exec, parseErr.Error(), true), nil
		}
		input.DueAt, input.DueAtSet, hasField = dueAt, true, true
	}
	if !hasField {
		return teamTaskResult(exec, "请至少提供一个需要修改的任务字段", true), nil
	}

	task, changed, err := (teamtask.Service{Store: exec.Store}).UpdateDefinition(ctx, scope, domain.ID(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "id"))), int64(integerArg(exec.Call.Arguments, "expected_revision")), input)
	if err != nil {
		return teamTaskResult(exec, err.Error(), true), nil
	}
	if exec.TeamTaskChanged != nil {
		exec.TeamTaskChanged(ctx, task)
	}
	message := fmt.Sprintf("看板任务已修改：[%s] %s\n修改字段：%s\nrevision=%d。请调用 team_task_read 重新读取完整任务卡，并按最新定义继续处理。", task.ID, task.Title, strings.Join(changed, "、"), task.Revision)
	if task.AssigneeEmployeeID != "" && exec.NotifyTeamTaskAssignee != nil {
		if notifyErr := exec.NotifyTeamTaskAssignee(ctx, task, scope.ActorEmployeeID, message); notifyErr != nil {
			return teamTaskResult(exec, notifyErr.Error(), true), nil
		}
	}
	return teamTaskResult(exec, fmt.Sprintf("任务已更新：%s（修改：%s，revision: %d）", task.Title, strings.Join(changed, "、"), task.Revision), false), nil
}

func (TeamTaskDependenciesUpdateTool) Spec() Spec {
	return Spec{Name: "team_task_dependencies_update", Description: "完整替换待认领、进行中或受阻任务的上游依赖，并通知当前负责人。", PermissionMode: PermissionNone, Parameters: teamTaskRevisionSchema(map[string]any{
		"dependency_task_ids": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "完整的上游任务 ID 列表；空数组表示清除依赖。"},
	}, []string{"dependency_task_ids"})}
}

func (TeamTaskDependenciesUpdateTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	_, scope, err := teamTaskActorScope(ctx, exec)
	if err != nil {
		return teamTaskResult(exec, err.Error(), true), nil
	}
	if !scope.Company && !scope.CanManage {
		return teamTaskResult(exec, "只有团队负责人可以调整任务依赖", true), nil
	}
	update, err := (teamtask.Service{Store: exec.Store}).UpdateDependencies(ctx, scope, domain.ID(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "id"))), int64(integerArg(exec.Call.Arguments, "expected_revision")), stringIDsArg(exec.Call.Arguments["dependency_task_ids"]))
	if err != nil {
		return teamTaskResult(exec, err.Error(), true), nil
	}
	task := update.Task
	if exec.TeamTaskChanged != nil {
		exec.TeamTaskChanged(ctx, task)
	}

	dispatched := false
	if task.Status == domain.TeamTaskStatusUnclaimed && len(update.PendingDependencies) == 0 && exec.DispatchTeamTask != nil {
		updated, dispatchErr := exec.DispatchTeamTask(ctx, task, teamtask.DispatchRequest{Reason: teamtask.DispatchReasonDependencyUpdated, ActorEmployeeID: scope.ActorEmployeeID})
		if updated.ID != "" {
			task = updated
		}
		if dispatchErr != nil && !errors.Is(dispatchErr, teamtask.ErrDependenciesPending) && !errors.Is(dispatchErr, teamtask.ErrAssigneeBusy) {
			return teamTaskResult(exec, fmt.Sprintf("任务依赖已更新，但派发失败：%s（revision: %d）", dispatchErr, task.Revision), true), nil
		}
		dispatched = dispatchErr == nil && task.DispatchStatus == domain.TeamTaskDispatchStarted
	}

	if !dispatched && task.AssigneeEmployeeID != "" && exec.NotifyTeamTaskAssignee != nil {
		message := dependencyUpdateMessage(task, update.PendingDependencies, update.Paused)
		if notifyErr := exec.NotifyTeamTaskAssignee(ctx, task, scope.ActorEmployeeID, message); notifyErr != nil {
			return teamTaskResult(exec, notifyErr.Error(), true), nil
		}
	}
	verb := "依赖已更新"
	if update.Paused {
		verb = "依赖已更新，任务已暂停等待上游"
	} else if dispatched {
		verb = "依赖已更新并重新派发"
	}
	return teamTaskResult(exec, fmt.Sprintf("%s：%s（revision: %d）", verb, task.Title, task.Revision), false), nil
}

func (TeamTaskAssignTool) Spec() Spec {
	return Spec{Name: "team_task_assign", Description: "把任务指派给团队内指定员工。", PermissionMode: PermissionNone, Parameters: teamTaskRevisionSchema(map[string]any{
		"assignee_employee_id": map[string]any{"type": "string"},
	}, []string{"assignee_employee_id"})}
}

func (TeamTaskAssignTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	return executeManagerTeamTaskAction(ctx, exec, "assign", true)
}

func (CompanyTeamTaskCreateTool) Spec() Spec {
	return Spec{Name: "company_team_task_create", Description: "董事长秘书向指定主责团队下发可验收任务。未指定 Agent 时默认派发给团队负责人。", PermissionMode: PermissionNone, Parameters: teamTaskCreateSchema(true)}
}

func (CompanyTeamTaskCreateTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	actor, scope, err := teamTaskActorScope(ctx, exec)
	if err != nil || actor.Role != domain.EmployeeRoleExecutiveAssistant {
		return teamTaskResult(exec, "只有董事长秘书可以使用公司看板派发能力", true), nil
	}
	return executeTeamTaskCreate(ctx, exec, scope, strings.TrimSpace(stringArgAny(exec.Call.Arguments, "team_id", "teamId")))
}

func (TeamTaskAcceptTool) Spec() Spec {
	return Spec{Name: "team_task_accept", Description: "验收处于待验收状态的团队任务。", PermissionMode: PermissionNone, Parameters: teamTaskRevisionSchema(nil, nil)}
}

func (TeamTaskAcceptTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	return executeManagerTeamTaskAction(ctx, exec, "accept", false)
}

func (TeamTaskRejectTool) Spec() Spec {
	return Spec{Name: "team_task_reject", Description: "驳回待验收任务并把修改意见派发给负责人。", PermissionMode: PermissionNone, Parameters: teamTaskRevisionSchema(map[string]any{
		"feedback": map[string]any{"type": "string"},
	}, []string{"feedback"})}
}

func (TeamTaskRejectTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	return executeManagerTeamTaskAction(ctx, exec, "reject", true)
}

func (TeamTaskResumeTool) Spec() Spec {
	return Spec{Name: "team_task_resume", Description: "确认阻塞已解除并重新派发任务。", PermissionMode: PermissionNone, Parameters: teamTaskRevisionSchema(map[string]any{
		"feedback": map[string]any{"type": "string", "description": "可选的恢复说明"},
	}, nil)}
}

func (TeamTaskResumeTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	return executeManagerTeamTaskAction(ctx, exec, "resume", true)
}

func (TeamTaskArchiveTool) Spec() Spec {
	return Spec{Name: "team_task_archive", Description: "归档已完成的看板任务，并递归归档其全部已结束后代任务。", PermissionMode: PermissionNone, Parameters: teamTaskRevisionSchema(nil, nil)}
}

func (TeamTaskArchiveTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	return executeManagerTeamTaskAction(ctx, exec, "archive", true)
}

func (TeamTaskRetryDispatchTool) Spec() Spec {
	return Spec{Name: "team_task_retry_dispatch", Description: "重试失败的任务通知与唤醒，不会重新创建或重新执行任务。", PermissionMode: PermissionNone, Parameters: teamTaskRevisionSchema(nil, nil)}
}

func (TeamTaskRetryDispatchTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	return executeManagerTeamTaskAction(ctx, exec, "retry_dispatch", true)
}

func (TeamTaskCollaboratorsUpdateTool) Spec() Spec {
	return Spec{Name: "team_task_collaborators_update", Description: "团队负责人更新任务协作者名单；每名协作者可维护自己的 Agent 计划。", PermissionMode: PermissionNone, Parameters: teamTaskRevisionSchema(map[string]any{
		"collaborator_employee_ids": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
	}, []string{"collaborator_employee_ids"})}
}

func (TeamTaskCollaboratorsUpdateTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	_, scope, err := teamTaskActorScope(ctx, exec)
	if err != nil || !scope.CanManage || scope.Company {
		return teamTaskResult(exec, "只有团队负责人可以更新任务协作者", true), nil
	}
	rawIDs := stringSliceArg(exec.Call.Arguments["collaborator_employee_ids"])
	ids := make([]domain.ID, 0, len(rawIDs))
	for _, id := range rawIDs {
		ids = append(ids, domain.ID(strings.TrimSpace(id)))
	}
	task, err := (teamtask.Service{Store: exec.Store}).Update(ctx, scope, domain.ID(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "id"))), int64(integerArg(exec.Call.Arguments, "expected_revision")), teamtask.UpdateInput{CollaboratorEmployeeIDs: &ids})
	if err != nil {
		return teamTaskResult(exec, err.Error(), true), nil
	}
	if exec.TeamTaskChanged != nil {
		exec.TeamTaskChanged(ctx, task)
	}
	return teamTaskResult(exec, fmt.Sprintf("协作者已更新：%s（revision: %d）", task.Title, task.Revision), false), nil
}

func (TeamTaskCancelTool) Spec() Spec {
	return Spec{Name: "team_task_cancel", Description: "取消一张尚未完成的正式任务卡并记录原因。", PermissionMode: PermissionNone, Parameters: teamTaskRevisionSchema(map[string]any{
		"reason": map[string]any{"type": "string"},
	}, []string{"reason"})}
}

func (TeamTaskCancelTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	return executeManagerTeamTaskAction(ctx, exec, "cancel", true)
}

func executeMemberTeamTaskAction(ctx context.Context, exec Execution, action string) (domain.ToolResult, error) {
	_, scope, err := teamTaskActorScope(ctx, exec)
	if err != nil {
		return teamTaskResult(exec, err.Error(), true), nil
	}
	if scope.Company {
		return teamTaskResult(exec, "董事长秘书不能代替团队成员操作任务", true), nil
	}
	return executeTeamTaskAction(ctx, exec, scope, action)
}

func executeManagerTeamTaskAction(ctx context.Context, exec Execution, action string, allowCompany bool) (domain.ToolResult, error) {
	actor, scope, err := teamTaskActorScope(ctx, exec)
	if err != nil {
		return teamTaskResult(exec, err.Error(), true), nil
	}
	if scope.Company {
		if !allowCompany || actor.Role != domain.EmployeeRoleExecutiveAssistant {
			return teamTaskResult(exec, "董事长秘书不能执行该操作", true), nil
		}
		return executeTeamTaskAction(ctx, exec, scope, action)
	}
	if !scope.CanManage {
		return teamTaskResult(exec, "只有团队负责人可以执行该操作", true), nil
	}
	return executeTeamTaskAction(ctx, exec, scope, action)
}

func executeTeamTaskCreate(ctx context.Context, exec Execution, scope teamtask.Scope, teamID string) (domain.ToolResult, error) {
	dueAt, err := parseOptionalTime(stringArgAny(exec.Call.Arguments, "due_at", "dueAt"))
	if err != nil {
		return teamTaskResult(exec, err.Error(), true), nil
	}
	task, err := (teamtask.Service{Store: exec.Store}).Create(ctx, scope, teamtask.CreateInput{
		TeamID: teamID, ParentTaskID: domain.ID(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "parent_task_id", "parentTaskId"))),
		DependencyTaskIDs: stringIDsArg(exec.Call.Arguments["dependency_task_ids"]),
		Title:             stringArgAny(exec.Call.Arguments, "title"), Detail: stringArgAny(exec.Call.Arguments, "detail"),
		AcceptanceCriteria: stringArgAny(exec.Call.Arguments, "acceptance_criteria", "acceptanceCriteria"),
		Priority:           domain.TeamTaskPriority(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "priority"))),
		AssigneeEmployeeID: domain.ID(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "assignee_employee_id", "assigneeEmployeeId"))), DueAt: dueAt,
	})
	if err != nil {
		return teamTaskResult(exec, err.Error(), true), nil
	}
	if exec.TeamTaskChanged != nil {
		exec.TeamTaskChanged(ctx, task)
	}
	dispatched := false
	if exec.DispatchTeamTask != nil {
		if updated, dispatchErr := exec.DispatchTeamTask(ctx, task, teamtask.DispatchRequest{Reason: teamtask.DispatchReasonCreate, ActorEmployeeID: scope.ActorEmployeeID}); updated.ID != "" {
			task = updated
			if dispatchErr != nil && !errors.Is(dispatchErr, teamtask.ErrDependenciesPending) && !errors.Is(dispatchErr, teamtask.ErrAssigneeBusy) {
				return teamTaskResult(exec, fmt.Sprintf("任务已保留，但派发失败：%s（ID: %s, revision: %d）", dispatchErr, task.ID, task.Revision), true), nil
			}
			dispatched = dispatchErr == nil && task.DispatchStatus == domain.TeamTaskDispatchStarted
		}
	}
	verb := "已创建"
	if dispatched {
		verb = "已创建并派发"
	}
	return teamTaskResult(exec, fmt.Sprintf("任务%s：%s（ID: %s, revision: %d）", verb, task.Title, task.ID, task.Revision), false), nil
}

func executeTeamTaskAction(ctx context.Context, exec Execution, scope teamtask.Scope, action string) (domain.ToolResult, error) {
	task, err := (teamtask.Service{Store: exec.Store}).Action(ctx, scope, domain.ID(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "id"))), teamtask.ActionInput{
		Action: action, ExpectedRevision: int64(integerArg(exec.Call.Arguments, "expected_revision")),
		AssigneeEmployeeID: domain.ID(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "assignee_employee_id", "assigneeEmployeeId"))),
		ResultSummary:      stringArgAny(exec.Call.Arguments, "result_summary", "resultSummary"), VerificationEvidence: stringSliceArg(exec.Call.Arguments["verification_evidence"]),
		Blocker: stringArgAny(exec.Call.Arguments, "blocker"), Feedback: stringArgAny(exec.Call.Arguments, "feedback"),
		CancelReason: stringArgAny(exec.Call.Arguments, "reason"),
	})
	if err != nil {
		return teamTaskResult(exec, err.Error(), true), nil
	}
	if exec.TeamTaskChanged != nil {
		exec.TeamTaskChanged(ctx, task)
	}
	if (action == "assign" || action == "retry_dispatch" || action == "submit" || action == "accept" || action == "reject" || action == "resume") && exec.DispatchTeamTask != nil {
		if updated, dispatchErr := exec.DispatchTeamTask(ctx, task, teamtask.DispatchRequest{Reason: teamtask.DispatchReasonForAction(action), ActorEmployeeID: scope.ActorEmployeeID}); updated.ID != "" {
			task = updated
			if dispatchErr != nil && !errors.Is(dispatchErr, teamtask.ErrDependenciesPending) && !errors.Is(dispatchErr, teamtask.ErrAssigneeBusy) {
				return teamTaskResult(exec, fmt.Sprintf("任务已更新，但派发失败：%s（revision: %d）", dispatchErr, task.Revision), true), nil
			}
		}
	}
	return teamTaskResult(exec, fmt.Sprintf("看板已更新：%s（%s, revision: %d）", task.Title, task.Status, task.Revision), false), nil
}

func parseTeamTaskPlanTodos(raw any) ([]teamtask.PlanTodoInput, error) {
	rawTodos, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("todos 必须是数组")
	}
	inputs := make([]teamtask.PlanTodoInput, 0, len(rawTodos))
	for _, rawTodo := range rawTodos {
		item, ok := rawTodo.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("todos 中的每一项都必须是对象")
		}
		inputs = append(inputs, teamtask.PlanTodoInput{
			ID:      domain.ID(strings.TrimSpace(stringArgAny(item, "id"))),
			Content: stringArgAny(item, "content"),
			Status:  domain.TeamTaskPlanTodoStatus(strings.TrimSpace(stringArgAny(item, "status"))),
			Note:    stringArgAny(item, "note"),
		})
	}
	return inputs, nil
}

func teamTaskActorScope(ctx context.Context, exec Execution) (domain.Employee, teamtask.Scope, error) {
	if exec.Store == nil {
		return domain.Employee{}, teamtask.Scope{}, fmt.Errorf("看板存储不可用")
	}
	employees, err := exec.Store.ListEmployees(ctx)
	if err != nil {
		return domain.Employee{}, teamtask.Scope{}, err
	}
	for _, employee := range employees {
		if employee.Status == domain.EmployeeStatusActive && employee.ParticipantID == exec.AgentConfig.ID {
			return employee, teamtask.Scope{TeamID: employee.TeamID, Company: employee.Role == domain.EmployeeRoleExecutiveAssistant, CanManage: employee.Role == domain.EmployeeRoleTeamLeader, ActorEmployeeID: employee.ID}, nil
		}
	}
	return domain.Employee{}, teamtask.Scope{}, fmt.Errorf("无法识别当前 Agent 的员工档案")
}

func teamTaskRevisionSchema(properties map[string]any, required []string) map[string]any {
	if properties == nil {
		properties = map[string]any{}
	}
	properties["id"] = map[string]any{"type": "string"}
	properties["expected_revision"] = map[string]any{"type": "integer", "minimum": 1}
	required = append([]string{"id", "expected_revision"}, required...)
	return objectSchema(properties, required)
}

func teamTaskCreateSchema(company bool) map[string]any {
	properties := map[string]any{
		"parent_task_id": map[string]any{"type": "string"}, "title": map[string]any{"type": "string"}, "detail": map[string]any{"type": "string"},
		"dependency_task_ids": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "同一根任务流中必须先完成的上游任务 ID；负责人可在创建后调整。"},
		"acceptance_criteria": map[string]any{"type": "string"}, "priority": map[string]any{"type": "string", "enum": []string{"low", "normal", "high", "urgent"}},
		"assignee_employee_id": map[string]any{"type": "string"}, "due_at": map[string]any{"type": "string", "description": "RFC3339 时间"},
	}
	required := []string{"title", "acceptance_criteria"}
	if company {
		properties["team_id"] = map[string]any{"type": "string"}
		required = append(required, "team_id")
	}
	return objectSchema(properties, required)
}

func stringIDsArg(raw any) []domain.ID {
	values := stringSliceArg(raw)
	ids := make([]domain.ID, 0, len(values))
	for _, value := range values {
		if id := domain.ID(strings.TrimSpace(value)); id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

func dependencyUpdateMessage(task domain.TeamTask, pending []domain.TeamTask, paused bool) string {
	dependencyIDs := make([]string, 0, len(task.DependencyTaskIDs))
	for _, id := range task.DependencyTaskIDs {
		dependencyIDs = append(dependencyIDs, string(id))
	}
	dependencyText := "无"
	if len(dependencyIDs) > 0 {
		dependencyText = strings.Join(dependencyIDs, "、")
	}
	lines := []string{
		fmt.Sprintf("看板任务依赖已调整：[%s] %s", task.ID, task.Title),
		"当前上游依赖：" + dependencyText,
	}
	if len(pending) > 0 {
		pendingText := make([]string, 0, len(pending))
		for _, dependency := range pending {
			pendingText = append(pendingText, fmt.Sprintf("[%s] %s", dependency.ID, dependency.Title))
		}
		lines = append(lines, "仍未完成的上游："+strings.Join(pendingText, "、"))
	}
	if paused {
		lines = append(lines, "该任务已暂停并退回待认领；上游完成并重新派发前请停止继续处理。")
	}
	lines = append(lines, fmt.Sprintf("revision=%d。请调用 team_task_read 重新读取完整任务卡。", task.Revision))
	return strings.Join(lines, "\n")
}

func teamTaskResult(exec Execution, content string, isError bool) domain.ToolResult {
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: content, IsError: isError}
}

func parseOptionalTime(raw string) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return nil, fmt.Errorf("截止时间必须使用 RFC3339 格式")
	}
	parsed = parsed.UTC()
	return &parsed, nil
}
