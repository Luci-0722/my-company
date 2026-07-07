package store

import (
	"sort"

	"nocode_go/internal/domain"
)

func audioRecordingMatchesFilter(recording domain.AudioRecording, filter domain.AudioRecordingFilter) bool {
	return filter.Status == "" || recording.Status == filter.Status
}

func sortAudioRecordings(recordings []domain.AudioRecording) {
	sort.Slice(recordings, func(i, j int) bool {
		left := recordings[i]
		right := recordings[j]
		if left.StartedAt.Equal(right.StartedAt) {
			return left.ID > right.ID
		}
		return left.StartedAt.After(right.StartedAt)
	})
}

func sortAudioRecordingSegments(segments []domain.AudioRecordingSegment) {
	sort.Slice(segments, func(i, j int) bool {
		if segments[i].Index == segments[j].Index {
			return segments[i].ID < segments[j].ID
		}
		return segments[i].Index < segments[j].Index
	})
}
