package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/teamtask"
)

type TeamTaskListTool struct{}
type TeamTaskReadTool struct{}
type TeamTaskWorkActionTool struct{}
type TeamTaskManageCreateTool struct{}
type TeamTaskManageActionTool struct{}
type CompanyTeamTaskCreateTool struct{}
type CompanyTeamTaskActionTool struct{}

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
	data, _ := json.Marshal(tasks)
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
	data, _ := json.Marshal(task)
	return teamTaskResult(exec, string(data), false), nil
}

func (TeamTaskWorkActionTool) Spec() Spec {
	return Spec{Name: "team_task_work_action", Description: "执行成员看板动作。必须传入最新 revision；可认领、提交待验收或记录受阻。", PermissionMode: PermissionNone, Parameters: teamTaskActionSchema([]string{"claim", "submit", "block"})}
}

func (TeamTaskWorkActionTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	_, scope, err := teamTaskActorScope(ctx, exec)
	if err != nil {
		return teamTaskResult(exec, err.Error(), true), nil
	}
	if scope.Company {
		return teamTaskResult(exec, "董事长秘书不能代替团队成员认领或提交任务", true), nil
	}
	action := strings.TrimSpace(stringArgAny(exec.Call.Arguments, "action"))
	if action != "claim" && action != "submit" && action != "block" {
		return teamTaskResult(exec, "成员工具只支持 claim、submit 或 block", true), nil
	}
	return executeTeamTaskAction(ctx, exec, scope, action)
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

func (TeamTaskManageActionTool) Spec() Spec {
	return Spec{Name: "team_task_manage_action", Description: "团队负责人执行指派、验收、带反馈重开、归档或重新派发。", PermissionMode: PermissionNone, Parameters: teamTaskActionSchema([]string{"assign", "accept", "reopen", "archive", "retry_dispatch"})}
}

func (TeamTaskManageActionTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	_, scope, err := teamTaskActorScope(ctx, exec)
	if err != nil || !scope.CanManage || scope.Company {
		return teamTaskResult(exec, "只有团队负责人可以执行该操作", true), nil
	}
	action := strings.TrimSpace(stringArgAny(exec.Call.Arguments, "action"))
	if action != "assign" && action != "accept" && action != "reopen" && action != "archive" && action != "retry_dispatch" {
		return teamTaskResult(exec, "不支持的负责人动作", true), nil
	}
	return executeTeamTaskAction(ctx, exec, scope, action)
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

func (CompanyTeamTaskActionTool) Spec() Spec {
	return Spec{Name: "company_team_task_action", Description: "董事长秘书可指派、重开、归档或重新派发公司任务，不能验收。", PermissionMode: PermissionNone, Parameters: teamTaskActionSchema([]string{"assign", "reopen", "archive", "retry_dispatch"})}
}

func (CompanyTeamTaskActionTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	actor, scope, err := teamTaskActorScope(ctx, exec)
	if err != nil || actor.Role != domain.EmployeeRoleExecutiveAssistant {
		return teamTaskResult(exec, "只有董事长秘书可以管理公司看板派发", true), nil
	}
	action := strings.TrimSpace(stringArgAny(exec.Call.Arguments, "action"))
	if action != "assign" && action != "reopen" && action != "archive" && action != "retry_dispatch" {
		return teamTaskResult(exec, "秘书不得验收任务", true), nil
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
		Title: stringArgAny(exec.Call.Arguments, "title"), Detail: stringArgAny(exec.Call.Arguments, "detail"),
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
		if updated, dispatchErr := exec.DispatchTeamTask(ctx, task); updated.ID != "" {
			task = updated
			if dispatchErr != nil {
				return teamTaskResult(exec, fmt.Sprintf("任务已保留，但派发失败：%s（ID: %s, revision: %d）", dispatchErr, task.ID, task.Revision), true), nil
			}
			dispatched = true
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
	})
	if err != nil {
		return teamTaskResult(exec, err.Error(), true), nil
	}
	if exec.TeamTaskChanged != nil {
		exec.TeamTaskChanged(ctx, task)
	}
	if (action == "assign" || action == "retry_dispatch") && exec.DispatchTeamTask != nil {
		if updated, dispatchErr := exec.DispatchTeamTask(ctx, task); updated.ID != "" {
			task = updated
			if dispatchErr != nil {
				return teamTaskResult(exec, fmt.Sprintf("任务已更新，但派发失败：%s（revision: %d）", dispatchErr, task.Revision), true), nil
			}
		}
	}
	return teamTaskResult(exec, fmt.Sprintf("看板已更新：%s（%s, revision: %d）", task.Title, task.Status, task.Revision), false), nil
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

func teamTaskActionSchema(actions []string) map[string]any {
	return objectSchema(map[string]any{
		"id": map[string]any{"type": "string"}, "action": map[string]any{"type": "string", "enum": actions},
		"expected_revision":    map[string]any{"type": "integer", "minimum": 1},
		"assignee_employee_id": map[string]any{"type": "string"}, "result_summary": map[string]any{"type": "string"},
		"verification_evidence": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		"blocker":               map[string]any{"type": "string"}, "feedback": map[string]any{"type": "string"},
	}, []string{"id", "action", "expected_revision"})
}

func teamTaskCreateSchema(company bool) map[string]any {
	properties := map[string]any{
		"parent_task_id": map[string]any{"type": "string"}, "title": map[string]any{"type": "string"}, "detail": map[string]any{"type": "string"},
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
