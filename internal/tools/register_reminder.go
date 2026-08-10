package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/permissions"
	"nocode_go/internal/reminder"
)

// RegisterReminderTool 允许员工注册提醒任务，到点后系统自动发消息通知目标员工。
type RegisterReminderTool struct{}

const registerReminderToolName = "register_reminder"

func (RegisterReminderTool) Spec() Spec {
	return Spec{
		Name:           registerReminderToolName,
		Description:    "注册提醒任务，支持固定间隔 interval 和日历规则 cron。interval_seconds 与 cron_expression 都由服务端计算下一次触发时间，不需要也不应为了秒级间隔调用 bash 查询当前时间。repeat_count 表示总成功触发次数，传 1 即只提醒一次，不传则无限重复。普通员工只能提醒自己，负责人可以提醒本团队成员，董事长秘书可以提醒全公司员工。到点后系统自动向目标员工发送提醒消息，如果目标员工当前不在线，消息会触发他上线。",
		PermissionMode: PermissionNone,
		Parameters: map[string]any{
			"type":                 "object",
			"additionalProperties": false,
			"properties": map[string]any{
				"message":            map[string]any{"type": "string", "description": "提醒消息的内容，到点后会发送给目标员工"},
				"schedule_type":      map[string]any{"type": "string", "description": "调度类型：interval 表示固定秒数间隔；cron 表示 cron 日历规则。", "enum": []string{"interval", "cron"}},
				"interval_seconds":   map[string]any{"type": "integer", "minimum": 1, "description": "interval 调度必填。首次在注册后的一个完整间隔触发，后续按相同秒数重复。"},
				"cron_expression":    map[string]any{"type": "string", "description": "cron 调度必填。支持含秒的六段表达式，例如 0 0 9 * * *，也支持 @every 10s、@hourly、@daily。不要在表达式内嵌 TZ 或 CRON_TZ。"},
				"timezone":           map[string]any{"type": "string", "description": "cron 调度可选。IANA 时区名称，例如 Asia/Shanghai；不填时使用系统本地时区。"},
				"repeat_count":       map[string]any{"type": "integer", "minimum": 1, "description": "可选，总成功触发次数。传 1 表示只提醒一次；不传表示无限重复。"},
				"target_employee_id": map[string]any{"type": "string", "description": "目标员工工号（如 0001），必须在当前身份可管理范围内。不填时默认通知当前调用工具的员工"},
			},
			"required": []string{"message", "schedule_type"},
		},
	}
}

func (RegisterReminderTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	message := strings.TrimSpace(stringArgAny(exec.Call.Arguments, "message"))
	if message == "" {
		return reminderResult(exec, "参数 message 不能为空", true), nil
	}
	scheduleType := domain.ReminderScheduleType(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "schedule_type")))
	intervalSeconds, intervalProvided, err := reminderIntegerArgument(exec.Call.Arguments, "interval_seconds")
	if err != nil {
		return reminderResult(exec, err.Error(), true), nil
	}
	repeatCount, repeatProvided, err := reminderIntegerArgument(exec.Call.Arguments, "repeat_count")
	if err != nil {
		return reminderResult(exec, err.Error(), true), nil
	}
	if repeatProvided && repeatCount <= 0 {
		return reminderResult(exec, "repeat_count 必须大于 0；不传表示无限重复", true), nil
	}

	intervalSecondsForTask := 0
	cronExpression := strings.TrimSpace(stringArgAny(exec.Call.Arguments, "cron_expression"))
	timeZone := strings.TrimSpace(stringArgAny(exec.Call.Arguments, "timezone"))
	switch scheduleType {
	case domain.ReminderScheduleInterval:
		if !intervalProvided {
			return reminderResult(exec, "interval 调度必须提供 interval_seconds", true), nil
		}
		intervalSecondsForTask = intervalSeconds
	case domain.ReminderScheduleCron:
		if intervalProvided {
			return reminderResult(exec, "cron 调度不能提供 interval_seconds", true), nil
		}
	default:
		return reminderResult(exec, "schedule_type 只能是 interval 或 cron", true), nil
	}
	actor, err := currentReminderActor(ctx, exec)
	if err != nil {
		return reminderResult(exec, err.Error(), true), nil
	}
	target, err := resolveReminderTarget(ctx, exec)
	if err != nil {
		return reminderResult(exec, err.Error(), true), nil
	}
	targetEmployee, err := exec.Store.GetEmployee(ctx, target.EmployeeID)
	if err != nil || !(permissions.CompanyRolePolicy{}).CanManageReminderTarget(actor, targetEmployee) {
		return reminderResult(exec, "当前身份无权为该员工创建提醒", true), nil
	}
	task, err := reminder.CreateTask(ctx, exec.Store, reminder.CreateInput{
		Message:         message,
		ScheduleType:    scheduleType,
		IntervalSeconds: intervalSecondsForTask,
		CronExpression:  cronExpression,
		TimeZone:        timeZone,
		RepeatCount:     repeatCount,
		Target: reminder.Target{
			ConversationID: target.ConversationID,
			AgentID:        target.AgentID,
			EmployeeID:     target.EmployeeID,
			EmployeeName:   target.EmployeeName,
		},
	}, time.Now())
	if err != nil {
		return reminderResult(exec, err.Error(), true), nil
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
		Description:    "列出当前身份有权管理的提醒任务，可按状态、目标员工或当前会话筛选。普通员工只能查看自己，负责人可以查看本团队，董事长秘书可以查看全公司。返回任务 ID、状态、interval 或 cron 调度配置、下次提醒时间、触发进度和目标员工。",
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
	actor, err := currentReminderActor(ctx, exec)
	if err != nil {
		return reminderResult(exec, err.Error(), true), nil
	}
	requestedTargetID := domain.ID(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "target_employee_id", "targetEmployeeId")))
	if requestedTargetID != "" && !reminderTargetAllowed(ctx, exec, actor, requestedTargetID) {
		return reminderResult(exec, "当前身份无权查看该范围的提醒", true), nil
	}
	filter := domain.ReminderTaskFilter{
		Status:           domain.ReminderTaskStatus(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "status"))),
		ConversationID:   domain.ID(strings.TrimSpace(stringArgAny(exec.Call.Arguments, "conversation_id", "conversationId"))),
		TargetEmployeeID: requestedTargetID,
	}
	if actor.Role == domain.EmployeeRoleEmployee && filter.TargetEmployeeID == "" {
		filter.TargetEmployeeID = actor.ID
	}
	filter.IncludeArchived, _ = boolArgAny(exec.Call.Arguments, "include_archived", "includeArchived")
	tasks, err := exec.Store.ListReminderTasks(ctx, filter)
	if err != nil {
		return reminderResult(exec, fmt.Sprintf("读取提醒任务失败: %v", err), true), nil
	}
	visible := make([]domain.ReminderTask, 0, len(tasks))
	for _, task := range tasks {
		if reminderTaskAllowed(ctx, exec, actor, task) {
			visible = append(visible, task)
		}
	}
	return reminderResult(exec, renderReminderTasks(visible), false), nil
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
	if task.RepeatCount > 0 && task.TriggerCount >= task.RepeatCount {
		return reminderResult(exec, "提醒任务已经达到 repeat_count，不能恢复", true), nil
	}
	task.Status = domain.ReminderTaskStatusActive
	if !task.NextRemindAt.After(now) {
		next, err := reminder.NextTriggerTime(task, now)
		if err != nil {
			return reminderResult(exec, fmt.Sprintf("恢复提醒任务失败: %v", err), true), nil
		}
		task.NextRemindAt = next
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
	target, err := reminder.ResolveEmployeeTarget(ctx, exec.Store, targetEmployeeID)
	if err != nil {
		return reminderTarget{}, err
	}
	return reminderTarget{
		ConversationID: target.ConversationID,
		AgentID:        target.AgentID,
		EmployeeID:     target.EmployeeID,
		EmployeeName:   target.EmployeeName,
	}, nil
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
		return domain.ReminderTask{}, fmt.Errorf("找不到提醒任务或当前身份无权操作")
	}
	actor, err := currentReminderActor(ctx, exec)
	if err != nil || !reminderTaskAllowed(ctx, exec, actor, task) {
		return domain.ReminderTask{}, fmt.Errorf("找不到提醒任务或当前身份无权操作")
	}
	return task, nil
}

func currentReminderActor(ctx context.Context, exec Execution) (domain.Employee, error) {
	employee, ok := currentEmployee(ctx, exec.Store, exec.Conversation, exec.AgentConfig.ID)
	if !ok || employee.Status != domain.EmployeeStatusActive {
		return domain.Employee{}, fmt.Errorf("无法确认当前员工身份，不能管理提醒")
	}
	return employee, nil
}

func reminderTargetAllowed(ctx context.Context, exec Execution, actor domain.Employee, targetID domain.ID) bool {
	if actor.Role == domain.EmployeeRoleExecutiveAssistant || actor.Role == domain.EmployeeRoleChairman {
		return true
	}
	target, err := exec.Store.GetEmployee(ctx, targetID)
	return err == nil && (permissions.CompanyRolePolicy{}).CanManageReminderTarget(actor, target)
}

func reminderTaskAllowed(ctx context.Context, exec Execution, actor domain.Employee, task domain.ReminderTask) bool {
	if actor.Role == domain.EmployeeRoleExecutiveAssistant || actor.Role == domain.EmployeeRoleChairman {
		return true
	}
	if task.TargetEmployeeID == "" {
		return false
	}
	return reminderTargetAllowed(ctx, exec, actor, task.TargetEmployeeID)
}

func renderReminderTaskCreated(task domain.ReminderTask, employeeName string) string {
	var label string
	switch task.ScheduleType {
	case domain.ReminderScheduleInterval:
		if task.RepeatCount == 1 {
			label = fmt.Sprintf("延迟触发（%s后，共 1 次）", formatReminderInterval(task.IntervalSeconds))
		} else {
			label = fmt.Sprintf("固定间隔（每 %s；%s）", formatReminderInterval(task.IntervalSeconds), formatReminderRepeat(task))
		}
	case domain.ReminderScheduleCron:
		label = fmt.Sprintf("Cron（%s；%s；%s）", task.CronExpression, formatReminderTimeZone(task.TimeZone), formatReminderRepeat(task))
	default:
		label = string(task.ScheduleType)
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
		if task.CronExpression != "" {
			builder.WriteString("；Cron: ")
			builder.WriteString(task.CronExpression)
			builder.WriteString("；时区: ")
			builder.WriteString(formatReminderTimeZone(task.TimeZone))
		}
		builder.WriteString("；触发进度: ")
		builder.WriteString(formatReminderTriggerProgress(task))
		if task.TargetEmployeeID != "" {
			builder.WriteString("；目标员工: ")
			builder.WriteString(string(task.TargetEmployeeID))
		}
		builder.WriteString("；内容: ")
		builder.WriteString(task.Message)
	}
	return builder.String()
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

func formatReminderRepeat(task domain.ReminderTask) string {
	if task.RepeatCount <= 0 {
		return "无限重复"
	}
	return fmt.Sprintf("共 %d 次", task.RepeatCount)
}

func formatReminderTriggerProgress(task domain.ReminderTask) string {
	if task.RepeatCount <= 0 {
		return fmt.Sprintf("已触发 %d 次，无限重复", task.TriggerCount)
	}
	return fmt.Sprintf("已触发 %d/%d 次", task.TriggerCount, task.RepeatCount)
}

func formatReminderTimeZone(timeZone string) string {
	if strings.TrimSpace(timeZone) == "" || strings.EqualFold(timeZone, domain.ReminderSystemTimeZone) {
		return "系统本地时区"
	}
	return timeZone
}

func reminderIntegerArgument(args map[string]any, name string) (int, bool, error) {
	value, ok := args[name]
	if !ok {
		return 0, false, nil
	}
	switch typed := value.(type) {
	case int:
		return typed, true, nil
	case int8:
		return int(typed), true, nil
	case int16:
		return int(typed), true, nil
	case int32:
		return int(typed), true, nil
	case int64:
		if int64(int(typed)) != typed {
			return 0, true, fmt.Errorf("%s 超出整数范围", name)
		}
		return int(typed), true, nil
	case uint:
		if uint64(typed) > uint64(^uint(0)>>1) {
			return 0, true, fmt.Errorf("%s 超出整数范围", name)
		}
		return int(typed), true, nil
	case uint64:
		if typed > uint64(^uint(0)>>1) {
			return 0, true, fmt.Errorf("%s 超出整数范围", name)
		}
		return int(typed), true, nil
	case float64:
		integerLimit := math.Ldexp(1, strconv.IntSize-1)
		if math.IsNaN(typed) || math.IsInf(typed, 0) || math.Trunc(typed) != typed || typed < -integerLimit || typed >= integerLimit {
			return 0, true, fmt.Errorf("%s 必须是整数", name)
		}
		return int(typed), true, nil
	case json.Number:
		parsed, err := typed.Int64()
		if err != nil || int64(int(parsed)) != parsed {
			return 0, true, fmt.Errorf("%s 必须是整数", name)
		}
		return int(parsed), true, nil
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(typed))
		if err != nil {
			return 0, true, fmt.Errorf("%s 必须是整数", name)
		}
		return parsed, true, nil
	default:
		return 0, true, fmt.Errorf("%s 必须是整数", name)
	}
}
