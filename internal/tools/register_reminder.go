package tools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"nocode_go/internal/domain"
)

// RegisterReminderTool 允许员工注册提醒任务，到点后系统自动发消息通知目标员工。
type RegisterReminderTool struct{}

const registerReminderToolName = "register_reminder"

func (RegisterReminderTool) Spec() Spec {
	return Spec{
		Name:           registerReminderToolName,
		Description:    "注册提醒任务，支持一次性定时和无限间隔重复。到点后系统自动向目标员工发送提醒消息，如果目标员工当前不在线，消息会触发他上线，不需要等他主动查看。遇到“几分钟后、今天下午、明天早上、下周”等相对时间时，调用 register_reminder 前必须先用当前可用的只读方式确认当前时间和时区；如果可用 bash，推荐运行 date -Iseconds 或等价命令。无法确认当前时间且用户只给了相对时间时，不要调用 register_reminder，应先向用户确认具体绝对时间。",
		PermissionMode: PermissionNone,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"message":            map[string]any{"type": "string", "description": "提醒消息的内容，到点后会发送给目标员工"},
				"schedule_type":      map[string]any{"type": "string", "description": "调度类型：once 表示一次性定时；interval 表示按固定间隔无限重复。不填默认为 once。", "enum": []string{"once", "interval"}},
				"remind_at":          map[string]any{"type": "string", "description": "首次提醒时间。once 必填；interval 可选，不填则按 interval_seconds 从当前时间后开始。传入值必须是基于已确认当前时间和时区换算出的 RFC3339 / ISO 8601 绝对时间，例如 2026-06-22T14:00:00+08:00。"},
				"interval_seconds":   map[string]any{"type": "integer", "description": "interval 调度必填，表示重复间隔秒数，必须大于 0。once 不需要传。"},
				"target_employee_id": map[string]any{"type": "string", "description": "目标员工工号（如 0001）。不填时默认通知当前调用工具的员工"},
			},
			"required": []string{"message"},
		},
	}
}

func (RegisterReminderTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	message := strings.TrimSpace(stringArgAny(exec.Call.Arguments, "message"))
	if message == "" {
		return reminderResult(exec, "参数 message 不能为空", true), nil
	}
	now := time.Now().UTC()
	scheduleType := domain.ReminderScheduleType(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "schedule_type", "scheduleType")))
	if scheduleType == "" {
		scheduleType = domain.ReminderScheduleOnce
	}
	if scheduleType != domain.ReminderScheduleOnce && scheduleType != domain.ReminderScheduleInterval {
		return reminderResult(exec, "schedule_type 只能是 once 或 interval", true), nil
	}
	intervalSeconds := intArg(exec.Call.Arguments, "interval_seconds", 0)
	if intervalSeconds == 0 {
		intervalSeconds = intArg(exec.Call.Arguments, "intervalSeconds", 0)
	}
	if scheduleType == domain.ReminderScheduleInterval && intervalSeconds <= 0 {
		return reminderResult(exec, "interval 调度必须提供大于 0 的 interval_seconds", true), nil
	}
	remindAt, err := reminderFirstTime(exec.Call.Arguments, scheduleType, intervalSeconds, now)
	if err != nil {
		return reminderResult(exec, err.Error(), true), nil
	}
	if remindAt.Before(now) {
		return reminderResult(exec, "remind_at 不能是过去的时间", true), nil
	}

	target, err := resolveReminderTarget(ctx, exec)
	if err != nil {
		return reminderResult(exec, err.Error(), true), nil
	}
	task := domain.ReminderTask{
		ID:               domain.NewID("remtask"),
		ConversationID:   target.ConversationID,
		TargetAgentID:    target.AgentID,
		TargetEmployeeID: target.EmployeeID,
		Message:          message,
		ScheduleType:     scheduleType,
		NextRemindAt:     remindAt,
		IntervalSeconds:  intervalSeconds,
		Status:           domain.ReminderTaskStatusActive,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := exec.Store.CreateReminderTask(ctx, task); err != nil {
		return reminderResult(exec, fmt.Sprintf("注册提醒失败: %v", err), true), nil
	}
	return reminderResult(exec, renderReminderTaskCreated(task, target.EmployeeName), false), nil
}

func reminderResult(exec Execution, content string, isError bool) domain.ToolResult {
	return domain.ToolResult{
		ToolCallID: exec.Call.ID,
		Name:       exec.Call.Name,
		Content:    content,
		IsError:    isError,
	}
}

// ListRemindersTool 读取提醒任务列表。
type ListRemindersTool struct{}

// CancelReminderTool 取消提醒任务。
type CancelReminderTool struct{}

// PauseReminderTool 暂停提醒任务。
type PauseReminderTool struct{}

// ResumeReminderTool 恢复提醒任务。
type ResumeReminderTool struct{}

// ArchiveReminderTool 关闭已结束的提醒任务。
type ArchiveReminderTool struct{}

func (ListRemindersTool) Spec() Spec {
	return Spec{
		Name:           "list_reminders",
		Description:    "列出提醒任务，可按状态、目标员工或当前会话筛选。返回任务 ID、状态、调度类型、下次提醒时间、间隔和目标员工。",
		PermissionMode: PermissionReadonly,
		Parameters: objectSchema(map[string]any{
			"status":             map[string]any{"type": "string", "description": "可选：active、paused、cancelled、completed"},
			"target_employee_id": map[string]any{"type": "string", "description": "可选：目标员工工号"},
			"conversation_id":    map[string]any{"type": "string", "description": "可选：会话 ID；不填则不按会话过滤"},
			"include_archived":   map[string]any{"type": "boolean", "description": "是否包含已关闭/已归档的提醒任务。默认不包含。"},
		}, nil),
	}
}

func (ListRemindersTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	filter := domain.ReminderTaskFilter{
		Status:           domain.ReminderTaskStatus(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "status"))),
		ConversationID:   domain.ID(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "conversation_id", "conversationId"))),
		TargetEmployeeID: domain.ID(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "target_employee_id", "targetEmployeeId"))),
	}
	filter.IncludeArchived, _ = boolArgAny(exec.Call.Arguments, "include_archived", "includeArchived")
	tasks, err := exec.Store.ListReminderTasks(ctx, filter)
	if err != nil {
		return reminderResult(exec, fmt.Sprintf("读取提醒任务失败: %v", err), true), nil
	}
	return reminderResult(exec, renderReminderTasks(tasks), false), nil
}

func (CancelReminderTool) Spec() Spec {
	return reminderActionSpec("cancel_reminder", "取消一条提醒任务。取消后不会再触发。")
}

func (CancelReminderTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	return updateReminderTaskStatus(ctx, exec, domain.ReminderTaskStatusCancelled, "已取消提醒任务")
}

func (PauseReminderTool) Spec() Spec {
	return reminderActionSpec("pause_reminder", "暂停一条 active 提醒任务。暂停期间不会补发错过的提醒。")
}

func (PauseReminderTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	return updateReminderTaskStatus(ctx, exec, domain.ReminderTaskStatusPaused, "已暂停提醒任务")
}

func (ResumeReminderTool) Spec() Spec {
	return reminderActionSpec("resume_reminder", "恢复一条 paused 提醒任务。如果恢复时下次提醒时间已经过期，系统会把它推进到恢复时间之后，不补发暂停期间错过的提醒。")
}

func (ResumeReminderTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	task, err := reminderTaskByID(ctx, exec)
	if err != nil {
		return reminderResult(exec, err.Error(), true), nil
	}
	now := time.Now().UTC()
	if task.Status != domain.ReminderTaskStatusPaused {
		return reminderResult(exec, fmt.Sprintf("只有 paused 状态的提醒任务可以恢复，当前状态是 %s", task.Status), true), nil
	}
	task.Status = domain.ReminderTaskStatusActive
	if !task.NextRemindAt.After(now) {
		if task.ScheduleType == domain.ReminderScheduleInterval {
			task.NextRemindAt = nextReminderIntervalTime(task.NextRemindAt, task.IntervalSeconds, now)
		} else {
			task.NextRemindAt = now
		}
	}
	task.UpdatedAt = now
	if err := exec.Store.UpdateReminderTask(ctx, task); err != nil {
		return reminderResult(exec, fmt.Sprintf("恢复提醒任务失败: %v", err), true), nil
	}
	return reminderResult(exec, fmt.Sprintf("已恢复提醒任务：%s，下次提醒时间：%s", task.ID, formatReminderTime(task.NextRemindAt)), false), nil
}

func (ArchiveReminderTool) Spec() Spec {
	return reminderActionSpec("archive_reminder", "关闭一条已完成或已取消的提醒任务。关闭后默认列表不再显示它。")
}

func (ArchiveReminderTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	task, err := reminderTaskByID(ctx, exec)
	if err != nil {
		return reminderResult(exec, err.Error(), true), nil
	}
	if task.Status != domain.ReminderTaskStatusCompleted && task.Status != domain.ReminderTaskStatusCancelled {
		return reminderResult(exec, "只能关闭已完成或已取消的提醒任务；运行中或已暂停的提醒请先取消。", true), nil
	}
	task.Status = domain.ReminderTaskStatusArchived
	task.UpdatedAt = time.Now().UTC()
	if err := exec.Store.UpdateReminderTask(ctx, task); err != nil {
		return reminderResult(exec, fmt.Sprintf("关闭提醒任务失败: %v", err), true), nil
	}
	return reminderResult(exec, fmt.Sprintf("已关闭提醒任务：%s。它不会再默认显示。", task.ID), false), nil
}

type reminderTarget struct {
	ConversationID domain.ID
	AgentID        string
	EmployeeID     domain.ID
	EmployeeName   string
}

func resolveReminderTarget(ctx context.Context, exec Execution) (reminderTarget, error) {
	targetEmployeeID := domain.ID(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "target_employee_id", "targetEmployeeId")))
	if targetEmployeeID == "" {
		target := reminderTarget{ConversationID: exec.Conversation.ID, AgentID: exec.AgentConfig.ID}
		if employee, ok := currentEmployee(ctx, exec.Store, exec.Conversation, exec.AgentConfig.ID); ok {
			target.EmployeeID = employee.ID
			target.EmployeeName = employee.Name
		}
		return target, nil
	}
	employee, err := exec.Store.GetEmployee(ctx, targetEmployeeID)
	if err != nil {
		return reminderTarget{}, fmt.Errorf("找不到目标员工 %s", targetEmployeeID)
	}
	conversationID := employee.ConversationID
	if conversationID == "" {
		conversationID = exec.Conversation.ID
	}
	conversation, err := exec.Store.GetConversation(ctx, conversationID)
	if err != nil {
		return reminderTarget{}, fmt.Errorf("读取目标员工会话失败: %v", err)
	}
	participant, ok := findConversationAgentByEmployeeID(conversation.Participants, targetEmployeeID)
	if !ok {
		return reminderTarget{}, fmt.Errorf("目标员工 %s 不在会话参与者中，无法注册提醒", targetEmployeeID)
	}
	return reminderTarget{
		ConversationID: conversation.ID,
		AgentID:        participant.ID,
		EmployeeID:     employee.ID,
		EmployeeName:   employee.Name,
	}, nil
}

func reminderFirstTime(args map[string]any, scheduleType domain.ReminderScheduleType, intervalSeconds int, now time.Time) (time.Time, error) {
	raw := strings.TrimSpace(stringArgAny(args, "remind_at", "remindAt"))
	if raw == "" {
		if scheduleType == domain.ReminderScheduleOnce {
			return time.Time{}, fmt.Errorf("once 调度必须提供 remind_at")
		}
		return now.Add(time.Duration(intervalSeconds) * time.Second), nil
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("remind_at 格式无效，需要 ISO 8601（如 2026-06-22T14:00:00+08:00）: %v", err)
	}
	return parsed.UTC(), nil
}

func reminderActionSpec(name string, description string) Spec {
	return Spec{
		Name:           name,
		Description:    description,
		PermissionMode: PermissionNone,
		Parameters: objectSchema(map[string]any{
			"id": map[string]any{"type": "string", "description": "提醒任务 ID，必填"},
		}, []string{"id"}),
	}
}

func updateReminderTaskStatus(ctx context.Context, exec Execution, status domain.ReminderTaskStatus, okPrefix string) (domain.ToolResult, error) {
	if err := ctx.Err(); err != nil {
		return domain.ToolResult{}, err
	}
	task, err := reminderTaskByID(ctx, exec)
	if err != nil {
		return reminderResult(exec, err.Error(), true), nil
	}
	now := time.Now().UTC()
	task.Status = status
	task.UpdatedAt = now
	if err := exec.Store.UpdateReminderTask(ctx, task); err != nil {
		return reminderResult(exec, fmt.Sprintf("%s失败: %v", okPrefix, err), true), nil
	}
	return reminderResult(exec, fmt.Sprintf("%s：%s（当前状态：%s）", okPrefix, task.ID, task.Status), false), nil
}

func reminderTaskByID(ctx context.Context, exec Execution) (domain.ReminderTask, error) {
	id := domain.ID(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "id")))
	if id == "" {
		return domain.ReminderTask{}, fmt.Errorf("缺少提醒任务 ID")
	}
	task, err := exec.Store.GetReminderTask(ctx, id)
	if err != nil {
		return domain.ReminderTask{}, fmt.Errorf("找不到提醒任务 %s", id)
	}
	return task, nil
}

func renderReminderTaskCreated(task domain.ReminderTask, employeeName string) string {
	label := "一次性"
	if task.ScheduleType == domain.ReminderScheduleInterval {
		label = fmt.Sprintf("间隔重复（每 %s）", formatReminderInterval(task.IntervalSeconds))
	}
	target := string(task.TargetEmployeeID)
	if employeeName != "" {
		target = fmt.Sprintf("%s(%s)", employeeName, task.TargetEmployeeID)
	}
	if strings.TrimSpace(target) == "" {
		target = task.TargetAgentID
	}
	return fmt.Sprintf("提醒任务已注册：ID %s；类型：%s；状态：%s；下次提醒：%s；目标员工：%s。", task.ID, label, task.Status, formatReminderTime(task.NextRemindAt), target)
}

func renderReminderTasks(tasks []domain.ReminderTask) string {
	if len(tasks) == 0 {
		return "当前没有提醒任务。"
	}
	var builder strings.Builder
	builder.WriteString("提醒任务：")
	for _, task := range tasks {
		builder.WriteString("\n- ID: ")
		builder.WriteString(string(task.ID))
		builder.WriteString("；状态: ")
		builder.WriteString(string(task.Status))
		builder.WriteString("；类型: ")
		builder.WriteString(string(task.ScheduleType))
		builder.WriteString("；下次提醒: ")
		builder.WriteString(formatReminderTime(task.NextRemindAt))
		if task.IntervalSeconds > 0 {
			builder.WriteString("；间隔: ")
			builder.WriteString(formatReminderInterval(task.IntervalSeconds))
		}
		if task.TargetEmployeeID != "" {
			builder.WriteString("；目标员工: ")
			builder.WriteString(string(task.TargetEmployeeID))
		}
		builder.WriteString("；内容: ")
		builder.WriteString(task.Message)
	}
	return builder.String()
}

func nextReminderIntervalTime(previous time.Time, intervalSeconds int, now time.Time) time.Time {
	if intervalSeconds <= 0 {
		return now
	}
	next := previous
	if next.IsZero() {
		next = now
	}
	interval := time.Duration(intervalSeconds) * time.Second
	for !next.After(now) {
		next = next.Add(interval)
	}
	return next
}

func formatReminderTime(value time.Time) string {
	if value.IsZero() {
		return "未设置"
	}
	return value.Format(time.RFC3339)
}

func formatReminderInterval(seconds int) string {
	if seconds <= 0 {
		return "未设置"
	}
	if seconds%3600 == 0 {
		return fmt.Sprintf("%d 小时", seconds/3600)
	}
	if seconds%60 == 0 {
		return fmt.Sprintf("%d 分钟", seconds/60)
	}
	return fmt.Sprintf("%d 秒", seconds)
}
