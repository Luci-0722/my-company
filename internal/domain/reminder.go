package domain

import "time"

// ReminderScheduleType 表示提醒任务的调度类型。
type ReminderScheduleType string

const (
	ReminderScheduleInterval ReminderScheduleType = "interval"
	ReminderScheduleCron     ReminderScheduleType = "cron"
)

const ReminderSystemTimeZone = "Local"

// ReminderTaskStatus 表示提醒任务的生命周期状态。
type ReminderTaskStatus string

const (
	ReminderTaskStatusActive    ReminderTaskStatus = "active"
	ReminderTaskStatusPaused    ReminderTaskStatus = "paused"
	ReminderTaskStatusCancelled ReminderTaskStatus = "cancelled"
	ReminderTaskStatusCompleted ReminderTaskStatus = "completed"
	ReminderTaskStatusArchived  ReminderTaskStatus = "archived"
)

// ReminderTask 是可管理的提醒调度任务。
type ReminderTask struct {
	ID               ID                   `json:"id"`
	ConversationID   ID                   `json:"conversationId"`
	TargetAgentID    string               `json:"targetAgentId"`
	TargetEmployeeID ID                   `json:"targetEmployeeId"`
	Message          string               `json:"message"`
	ScheduleType     ReminderScheduleType `json:"scheduleType"`
	NextRemindAt     time.Time            `json:"nextRemindAt"`
	IntervalSeconds  int                  `json:"intervalSeconds,omitempty"`
	CronExpression   string               `json:"cronExpression,omitempty"`
	TimeZone         string               `json:"timeZone,omitempty"`
	RepeatCount      int                  `json:"repeatCount,omitempty"`
	Status           ReminderTaskStatus   `json:"status"`
	LastTriggeredAt  *time.Time           `json:"lastTriggeredAt,omitempty"`
	TriggerCount     int                  `json:"triggerCount"`
	CreatedAt        time.Time            `json:"createdAt"`
	UpdatedAt        time.Time            `json:"updatedAt"`
}

// ReminderTaskFilter 描述提醒任务列表过滤条件。
type ReminderTaskFilter struct {
	Status           ReminderTaskStatus
	ConversationID   ID
	TargetAgentID    string
	TargetEmployeeID ID
	IncludeArchived  bool
}
