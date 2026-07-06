package tools

import (
	"context"
	"fmt"
	"strings"
	"time"

	"nocode_go/internal/domain"
)

// RegisterReminderTool 允许员工注册一次定时提醒，到点后系统自动发消息通知目标员工。
type RegisterReminderTool struct{}

const registerReminderToolName = "register_reminder"

func (RegisterReminderTool) Spec() Spec {
	return Spec{
		Name:           registerReminderToolName,
		Description:    "注册一次定时提醒，到指定时间后系统自动向目标员工发送提醒消息。如果目标员工当前不在线，消息会触发他上线，不需要等他主动查看。遇到“几分钟后、今天下午、明天早上、下周”等相对时间时，调用 register_reminder 前必须先用当前可用的只读方式确认当前时间和时区；如果可用 bash，推荐运行 date -Iseconds 或等价命令。无法确认当前时间且用户只给了相对时间时，不要调用 register_reminder，应先向用户确认具体绝对时间。",
		PermissionMode: PermissionNone,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"message":            map[string]any{"type": "string", "description": "提醒消息的内容，到点后会发送给目标员工"},
				"remind_at":          map[string]any{"type": "string", "description": "提醒时间。必须是基于已确认当前时间和时区换算出的 RFC3339 / ISO 8601 绝对时间，例如 2026-06-22T14:00:00+08:00。"},
				"target_employee_id": map[string]any{"type": "string", "description": "目标员工工号（如 0001）。不填时默认通知当前会话的负责人"},
			},
			"required": []string{"message", "remind_at"},
		},
	}
}

func (RegisterReminderTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	message := strings.TrimSpace(stringArgAny(exec.Call.Arguments, "message"))
	if message == "" {
		return reminderResult(exec, "参数 message 不能为空", true), nil
	}
	remindAtStr := strings.TrimSpace(stringArgAny(exec.Call.Arguments, "remind_at"))
	remindAt, err := time.Parse(time.RFC3339, remindAtStr)
	if err != nil {
		return reminderResult(exec, fmt.Sprintf("remind_at 格式无效，需要 ISO 8601（如 2026-06-22T14:00:00+08:00）: %v", err), true), nil
	}
	if remindAt.Before(time.Now()) {
		return reminderResult(exec, "remind_at 不能是过去的时间", true), nil
	}
	targetID := strings.TrimSpace(stringArgAny(exec.Call.Arguments, "target_employee_id"))
	reminder := domain.Reminder{
		ID:             domain.NewID("rem"),
		EmployeeID:     domain.ID(targetID),
		ConversationID: exec.Conversation.ID,
		AgentID:        exec.AgentConfig.ID,
		Message:        message,
		RemindAt:       remindAt,
		Status:         domain.ReminderStatusPending,
		CreatedAt:      time.Now().UTC(),
	}
	if err := exec.Store.CreateReminder(ctx, reminder); err != nil {
		return reminderResult(exec, fmt.Sprintf("注册提醒失败: %v", err), true), nil
	}
	return reminderResult(exec, fmt.Sprintf("提醒已注册，将在 %s 通知。提醒 ID: %s", remindAt.Format("2006-01-02 15:04:05"), reminder.ID), false), nil
}

func reminderResult(exec Execution, content string, isError bool) domain.ToolResult {
	return domain.ToolResult{
		ToolCallID: exec.Call.ID,
		Name:       exec.Call.Name,
		Content:    content,
		IsError:    isError,
	}
}
