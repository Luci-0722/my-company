package store

import (
	"sort"

	"nocode_go/internal/domain"
)

func permissionRecordMatchesState(record domain.PermissionRecord, state domain.PermissionRecordState) bool {
	switch state {
	case domain.PermissionRecordStatePending:
		return record.Status == domain.PermissionRecordPending
	case domain.PermissionRecordStateHandled:
		return record.Status != domain.PermissionRecordPending
	default:
		return true
	}
}

func sortPermissionRecords(records []domain.PermissionRecord, state domain.PermissionRecordState) {
	sort.SliceStable(records, func(i, j int) bool {
		left := records[i]
		right := records[j]
		if state == domain.PermissionRecordStateHandled {
			if !left.ResolvedAt.Equal(right.ResolvedAt) {
				return left.ResolvedAt.After(right.ResolvedAt)
			}
		} else if !left.Request.CreatedAt.Equal(right.Request.CreatedAt) {
			return left.Request.CreatedAt.Before(right.Request.CreatedAt)
		}
		return left.Request.ID < right.Request.ID
	})
}
