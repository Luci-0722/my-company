package domain

import "time"

// TeamTaskStatus 表示团队交付任务在看板中的状态。
type TeamTaskStatus string

const (
	TeamTaskStatusUnclaimed  TeamTaskStatus = "unclaimed"
	TeamTaskStatusInProgress TeamTaskStatus = "in_progress"
	TeamTaskStatusReview     TeamTaskStatus = "review"
	TeamTaskStatusBlocked    TeamTaskStatus = "blocked"
	TeamTaskStatusCompleted  TeamTaskStatus = "completed"
	TeamTaskStatusCancelled  TeamTaskStatus = "cancelled"
	TeamTaskStatusArchived   TeamTaskStatus = "archived"
)

// TeamTaskPriority 表示团队任务优先级。
type TeamTaskPriority string

const (
	TeamTaskPriorityLow    TeamTaskPriority = "low"
	TeamTaskPriorityNormal TeamTaskPriority = "normal"
	TeamTaskPriorityHigh   TeamTaskPriority = "high"
	TeamTaskPriorityUrgent TeamTaskPriority = "urgent"
)

// TeamTaskOrigin 表示任务由公司级还是团队内部发起。
type TeamTaskOrigin string

const (
	TeamTaskOriginChairman TeamTaskOrigin = "chairman"
	TeamTaskOriginTeam     TeamTaskOrigin = "team"
)

// TeamTaskDispatchStatus 表示任务通知目标 Agent 的结果。
type TeamTaskDispatchStatus string

const (
	TeamTaskDispatchPending TeamTaskDispatchStatus = "pending"
	TeamTaskDispatchStarted TeamTaskDispatchStatus = "started"
	TeamTaskDispatchFailed  TeamTaskDispatchStatus = "failed"
)

// TeamTask 是团队共享看板上的可验收交付任务。
type TeamTask struct {
	ID                      ID                     `json:"id"`
	TeamID                  string                 `json:"teamId"`
	ConversationID          ID                     `json:"conversationId"`
	ParentTaskID            ID                     `json:"parentTaskId,omitempty"`
	DependencyTaskIDs       []ID                   `json:"dependencyTaskIds,omitempty"`
	Title                   string                 `json:"title"`
	Detail                  string                 `json:"detail,omitempty"`
	AcceptanceCriteria      string                 `json:"acceptanceCriteria"`
	Status                  TeamTaskStatus         `json:"status"`
	Priority                TeamTaskPriority       `json:"priority"`
	AssigneeEmployeeID      ID                     `json:"assigneeEmployeeId,omitempty"`
	CollaboratorEmployeeIDs []ID                   `json:"collaboratorEmployeeIds,omitempty"`
	DueAt                   *time.Time             `json:"dueAt,omitempty"`
	ResultSummary           string                 `json:"resultSummary,omitempty"`
	VerificationEvidence    []string               `json:"verificationEvidence,omitempty"`
	Blocker                 string                 `json:"blocker,omitempty"`
	NeedsChairmanDecision   bool                   `json:"needsChairmanDecision,omitempty"`
	Origin                  TeamTaskOrigin         `json:"origin"`
	CreatedByEmployeeID     ID                     `json:"createdByEmployeeId,omitempty"`
	UpdatedByEmployeeID     ID                     `json:"updatedByEmployeeId,omitempty"`
	DispatchStatus          TeamTaskDispatchStatus `json:"dispatchStatus"`
	DispatchMessage         string                 `json:"dispatchMessage,omitempty"`
	LastDispatchedAt        *time.Time             `json:"lastDispatchedAt,omitempty"`
	ReviewerNotifiedAt      *time.Time             `json:"reviewerNotifiedAt,omitempty"`
	FlowReadyNotifiedAt     *time.Time             `json:"flowReadyNotifiedAt,omitempty"`
	SubmittedAt             *time.Time             `json:"submittedAt,omitempty"`
	BlockedAt               *time.Time             `json:"blockedAt,omitempty"`
	CompletedAt             *time.Time             `json:"completedAt,omitempty"`
	CancelledAt             *time.Time             `json:"cancelledAt,omitempty"`
	CancelReason            string                 `json:"cancelReason,omitempty"`
	ArchivedAt              *time.Time             `json:"archivedAt,omitempty"`
	Revision                int64                  `json:"revision"`
	CreatedAt               time.Time              `json:"createdAt"`
	UpdatedAt               time.Time              `json:"updatedAt"`
}

// TeamTaskPlanTodoStatus 表示 Agent 计划中一个待办项的状态。
type TeamTaskPlanTodoStatus string

const (
	TeamTaskPlanTodoPending    TeamTaskPlanTodoStatus = "pending"
	TeamTaskPlanTodoInProgress TeamTaskPlanTodoStatus = "in_progress"
	TeamTaskPlanTodoCompleted  TeamTaskPlanTodoStatus = "completed"
	TeamTaskPlanTodoCancelled  TeamTaskPlanTodoStatus = "cancelled"
)

// TeamTaskPlanTodo 是 Agent 为完成一张任务卡维护的执行项。
type TeamTaskPlanTodo struct {
	ID        ID                     `json:"id"`
	Content   string                 `json:"content"`
	Status    TeamTaskPlanTodoStatus `json:"status"`
	Note      string                 `json:"note,omitempty"`
	Order     int                    `json:"order"`
	CreatedAt time.Time              `json:"createdAt"`
	UpdatedAt time.Time              `json:"updatedAt"`
}

// TeamTaskAgentPlan 是一名 Agent 在一张正式任务卡下的持久化计划。
type TeamTaskAgentPlan struct {
	TaskID     ID                 `json:"taskId"`
	EmployeeID ID                 `json:"employeeId"`
	Revision   int64              `json:"revision"`
	Todos      []TeamTaskPlanTodo `json:"todos"`
	CreatedAt  time.Time          `json:"createdAt"`
	UpdatedAt  time.Time          `json:"updatedAt"`
}

// TeamTaskProgress 是由所有当前参与者计划实时计算出的任务进度。
type TeamTaskProgress struct {
	Completed int `json:"completed"`
	Total     int `json:"total"`
	Percent   int `json:"percent"`
}

// TeamTaskFilter 描述团队任务查询条件。
type TeamTaskFilter struct {
	TeamID             string
	ConversationID     ID
	Status             TeamTaskStatus
	AssigneeEmployeeID ID
	IncludeArchived    bool
}
