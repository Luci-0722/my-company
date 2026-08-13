package store

import "nocode_go/internal/domain"

// TeamTaskUpdate 描述批量更新中的一条任务及其期望版本。
type TeamTaskUpdate struct {
	Task             domain.TeamTask
	ExpectedRevision int64
}

func teamTaskMatchesFilter(task domain.TeamTask, filter domain.TeamTaskFilter) bool {
	if !filter.IncludeArchived && (task.Status == domain.TeamTaskStatusArchived || task.Status == domain.TeamTaskStatusCancelled) {
		return false
	}
	if filter.TeamID != "" && task.TeamID != filter.TeamID {
		return false
	}
	if filter.ConversationID != "" && task.ConversationID != filter.ConversationID {
		return false
	}
	if filter.Status != "" && task.Status != filter.Status {
		return false
	}
	return filter.AssigneeEmployeeID == "" || task.AssigneeEmployeeID == filter.AssigneeEmployeeID
}

func teamTaskPriorityRank(priority domain.TeamTaskPriority) int {
	switch priority {
	case domain.TeamTaskPriorityUrgent:
		return 0
	case domain.TeamTaskPriorityHigh:
		return 1
	case domain.TeamTaskPriorityNormal:
		return 2
	default:
		return 3
	}
}

func teamTaskLess(left, right domain.TeamTask) bool {
	if left.Status == domain.TeamTaskStatusBlocked && right.Status != domain.TeamTaskStatusBlocked {
		return true
	}
	if left.Status != domain.TeamTaskStatusBlocked && right.Status == domain.TeamTaskStatusBlocked {
		return false
	}
	if rankLeft, rankRight := teamTaskPriorityRank(left.Priority), teamTaskPriorityRank(right.Priority); rankLeft != rankRight {
		return rankLeft < rankRight
	}
	if left.DueAt != nil && right.DueAt == nil {
		return true
	}
	if left.DueAt == nil && right.DueAt != nil {
		return false
	}
	if left.DueAt != nil && right.DueAt != nil && !left.DueAt.Equal(*right.DueAt) {
		return left.DueAt.Before(*right.DueAt)
	}
	if !left.UpdatedAt.Equal(right.UpdatedAt) {
		return left.UpdatedAt.After(right.UpdatedAt)
	}
	return left.ID < right.ID
}
