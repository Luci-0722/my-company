package store

import (
	"sort"

	"nocode_go/internal/domain"
)

func messageNoticeMatches(notice domain.MessageNotice, filter domain.MessageNoticeFilter) bool {
	if len(filter.IDs) > 0 && !messageNoticeIDMatches(notice.ID, filter.IDs) {
		return false
	}
	if filter.Status != "" && notice.Status != filter.Status {
		return false
	}
	if filter.Scope != "" && notice.Scope != filter.Scope {
		return false
	}
	if filter.ConversationID != "" && notice.ConversationID != filter.ConversationID {
		return false
	}
	if filter.RunID != "" && notice.RunID != filter.RunID {
		return false
	}
	if filter.AgentID != "" && notice.AgentID != filter.AgentID {
		return false
	}
	if filter.EmployeeID != "" && notice.EmployeeID != filter.EmployeeID {
		return false
	}
	if filter.TargetType != "" && notice.TargetType != filter.TargetType {
		return false
	}
	if filter.TargetID != "" && notice.TargetID != filter.TargetID {
		return false
	}
	return true
}

func messageNoticeIDMatches(id domain.ID, ids []domain.ID) bool {
	for _, candidate := range ids {
		if id == candidate {
			return true
		}
	}
	return false
}

func sortMessageNotices(notices []domain.MessageNotice) {
	sort.SliceStable(notices, func(i, j int) bool {
		if notices[i].CreatedAt.Equal(notices[j].CreatedAt) {
			return notices[i].ID < notices[j].ID
		}
		return notices[i].CreatedAt.Before(notices[j].CreatedAt)
	})
}
