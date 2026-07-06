package domain

import "time"

// ReminderStatus 表示一次定时提醒的状态。
type ReminderStatus string

const (
	ReminderStatusPending ReminderStatus = "pending"
	ReminderStatusSent    ReminderStatus = "sent"
)

// Reminder 是员工注册的一次定时提醒。
type Reminder struct {
	ID             ID             `json:"id"`
	EmployeeID     ID             `json:"employeeId"`
	ConversationID ID             `json:"conversationId"`
	AgentID        string         `json:"agentId"`
	Message        string         `json:"message"`
	RemindAt       time.Time      `json:"remindAt"`
	Status         ReminderStatus `json:"status"`
	CreatedAt      time.Time      `json:"createdAt"`
}

// ReminderScheduleType 表示提醒任务的调度类型。
type ReminderScheduleType string

const (
	ReminderScheduleOnce     ReminderScheduleType = "once"
	ReminderScheduleInterval ReminderScheduleType = "interval"
)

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
