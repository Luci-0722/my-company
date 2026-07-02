package domain

import "time"

// ChairmanTodoStatus 表示董事长待办的处理状态。
type ChairmanTodoStatus string

const (
	ChairmanTodoStatusPending    ChairmanTodoStatus = "pending"
	ChairmanTodoStatusInProgress ChairmanTodoStatus = "in_progress"
	ChairmanTodoStatusBlocked    ChairmanTodoStatus = "blocked"
	ChairmanTodoStatusCompleted  ChairmanTodoStatus = "completed"
	ChairmanTodoStatusArchived   ChairmanTodoStatus = "archived"
)

// ChairmanTodoPriority 表示董事长待办优先级。
type ChairmanTodoPriority string

const (
	ChairmanTodoPriorityLow    ChairmanTodoPriority = "low"
	ChairmanTodoPriorityNormal ChairmanTodoPriority = "normal"
	ChairmanTodoPriorityHigh   ChairmanTodoPriority = "high"
	ChairmanTodoPriorityUrgent ChairmanTodoPriority = "urgent"
)

// ChairmanTodoSource 表示董事长待办来源。
type ChairmanTodoSource string

const (
	ChairmanTodoSourceUser ChairmanTodoSource = "user"
	ChairmanTodoSourceTool ChairmanTodoSource = "tool"
)

// ChairmanTodo 是用户全局董事长待办事项。
type ChairmanTodo struct {
	ID                    ID                   `json:"id"`
	Title                 string               `json:"title"`
	Detail                string               `json:"detail,omitempty"`
	Status                ChairmanTodoStatus   `json:"status"`
	Priority              ChairmanTodoPriority `json:"priority"`
	AssigneeEmployeeID    ID                   `json:"assigneeEmployeeId,omitempty"`
	RelatedConversationID ID                   `json:"relatedConversationId,omitempty"`
	RelatedEmployeeID     ID                   `json:"relatedEmployeeId,omitempty"`
	Tags                  []string             `json:"tags,omitempty"`
	Source                ChairmanTodoSource   `json:"source"`
	SourceAgentID         ID                   `json:"sourceAgentId,omitempty"`
	SourceEmployeeID      ID                   `json:"sourceEmployeeId,omitempty"`
	DueAt                 *time.Time           `json:"dueAt,omitempty"`
	CompletedAt           *time.Time           `json:"completedAt,omitempty"`
	ArchivedAt            *time.Time           `json:"archivedAt,omitempty"`
	CreatedAt             time.Time            `json:"createdAt"`
	UpdatedAt             time.Time            `json:"updatedAt"`
}

// ChairmanTodoFilter 描述董事长待办查询条件。
type ChairmanTodoFilter struct {
	Status             ChairmanTodoStatus
	Priority           ChairmanTodoPriority
	AssigneeEmployeeID ID
	IncludeArchived    bool
}
