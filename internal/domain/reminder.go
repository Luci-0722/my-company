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
