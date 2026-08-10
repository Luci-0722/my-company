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
	SubmittedAt             *time.Time             `json:"submittedAt,omitempty"`
	CompletedAt             *time.Time             `json:"completedAt,omitempty"`
	ArchivedAt              *time.Time             `json:"archivedAt,omitempty"`
	Revision                int64                  `json:"revision"`
	CreatedAt               time.Time              `json:"createdAt"`
	UpdatedAt               time.Time              `json:"updatedAt"`
}

// TeamTaskFilter 描述团队任务查询条件。
type TeamTaskFilter struct {
	TeamID             string
	ConversationID     ID
	Status             TeamTaskStatus
	AssigneeEmployeeID ID
	IncludeArchived    bool
}
