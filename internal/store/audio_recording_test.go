package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"nocode_go/internal/domain"
)

func TestAudioRecordingStoreImplementations(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 7, 9, 30, 0, 0, time.UTC)
	tests := []struct {
		name  string
		store Store
		close func()
	}{
		{name: "memory", store: NewMemoryStore()},
	}
	dir := t.TempDir()
	sqliteStore, err := NewSQLiteStoreWithConfig(filepath.Join(dir, "state.db"), filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatalf("NewSQLiteStoreWithConfig() error = %v", err)
	}
	tests = append(tests, struct {
		name  string
		store Store
		close func()
	}{name: "sqlite", store: sqliteStore, close: func() { _ = sqliteStore.Close() }})
	jsonStore, err := NewJSONFileStoreWithConfig(filepath.Join(dir, "json-state"), filepath.Join(dir, "json-config.yaml"))
	if err != nil {
		t.Fatalf("NewJSONFileStoreWithConfig() error = %v", err)
	}
	tests = append(tests, struct {
		name  string
		store Store
		close func()
	}{name: "json", store: jsonStore})

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.close != nil {
				defer tt.close()
			}
			recording := domain.AudioRecording{
				ID:             domain.ID("rec-" + tt.name),
				Title:          "董事会讨论",
				Status:         domain.AudioRecordingStatusRecording,
				ConversationID: "conv-1",
				AgentID:        "agent-1",
				DirectoryPath:  filepath.Join(dir, tt.name),
				AudioPath:      filepath.Join(dir, tt.name, "full.wav"),
				StartedAt:      now,
				UpdatedAt:      now,
			}
			if err := tt.store.CreateAudioRecording(ctx, recording); err != nil {
				t.Fatalf("CreateAudioRecording() error = %v", err)
			}
			segment := domain.AudioRecordingSegment{
				ID:          domain.ID("seg-" + tt.name),
				RecordingID: recording.ID,
				Index:       0,
				AudioPath:   filepath.Join(dir, tt.name, "segments", "000.wav"),
				Text:        "今天讨论预算和产品节奏。",
				StartedAt:   now,
				EndedAt:     now.Add(15 * time.Second),
				CreatedAt:   now.Add(16 * time.Second),
			}
			if err := tt.store.AddAudioRecordingSegment(ctx, segment); err != nil {
				t.Fatalf("AddAudioRecordingSegment() error = %v", err)
			}
			recording.Status = domain.AudioRecordingStatusStopped
			recording.StoppedAt = timePtr(now.Add(time.Minute))
			recording.UpdatedAt = now.Add(time.Minute)
			if err := tt.store.UpdateAudioRecording(ctx, recording); err != nil {
				t.Fatalf("UpdateAudioRecording() error = %v", err)
			}
			got, err := tt.store.GetAudioRecording(ctx, recording.ID)
			if err != nil {
				t.Fatalf("GetAudioRecording() error = %v", err)
			}
			if got.Status != domain.AudioRecordingStatusStopped || got.Title != recording.Title || got.StoppedAt == nil {
				t.Fatalf("recording = %#v", got)
			}
			segments, err := tt.store.ListAudioRecordingSegments(ctx, recording.ID)
			if err != nil {
				t.Fatalf("ListAudioRecordingSegments() error = %v", err)
			}
			if len(segments) != 1 || segments[0].Text != segment.Text || segments[0].Index != 0 {
				t.Fatalf("segments = %#v", segments)
			}
			active, err := tt.store.ListAudioRecordings(ctx, domain.AudioRecordingFilter{Status: domain.AudioRecordingStatusRecording})
			if err != nil {
				t.Fatalf("ListAudioRecordings(recording) error = %v", err)
			}
			if len(active) != 0 {
				t.Fatalf("stopped recording should not be active: %#v", active)
			}
			stopped, err := tt.store.ListAudioRecordings(ctx, domain.AudioRecordingFilter{Status: domain.AudioRecordingStatusStopped})
			if err != nil {
				t.Fatalf("ListAudioRecordings(stopped) error = %v", err)
			}
			if len(stopped) != 1 || stopped[0].ID != recording.ID {
				t.Fatalf("stopped recordings = %#v", stopped)
			}
		})
	}
}

func TestAudioRecordingPersistsInSQLiteAndJSONFileStores(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 7, 9, 30, 0, 0, time.UTC)
	recording := domain.AudioRecording{
		ID:             "rec-persist",
		Title:          "现场讨论",
		Status:         domain.AudioRecordingStatusRecording,
		ConversationID: "conv-1",
		AgentID:        "agent-1",
		DirectoryPath:  "/tmp/nocode-recordings/rec-persist",
		AudioPath:      "/tmp/nocode-recordings/rec-persist/full.wav",
		StartedAt:      now,
		UpdatedAt:      now,
	}
	segment := domain.AudioRecordingSegment{
		ID:          "seg-persist-1",
		RecordingID: recording.ID,
		Index:       1,
		AudioPath:   "/tmp/nocode-recordings/rec-persist/segments/001.wav",
		Text:        "已经确认发布风险。",
		StartedAt:   now.Add(20 * time.Second),
		EndedAt:     now.Add(40 * time.Second),
		CreatedAt:   now.Add(41 * time.Second),
	}

	t.Run("sqlite", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "state.db")
		configPath := filepath.Join(dir, "config.yaml")
		st, err := NewSQLiteStoreWithConfig(dbPath, configPath)
		if err != nil {
			t.Fatalf("NewSQLiteStoreWithConfig() error = %v", err)
		}
		if err := st.CreateAudioRecording(ctx, recording); err != nil {
			t.Fatalf("CreateAudioRecording() error = %v", err)
		}
		if err := st.AddAudioRecordingSegment(ctx, segment); err != nil {
			t.Fatalf("AddAudioRecordingSegment() error = %v", err)
		}
		_ = st.Close()
		reloaded, err := NewSQLiteStoreWithConfig(dbPath, configPath)
		if err != nil {
			t.Fatalf("reload NewSQLiteStoreWithConfig() error = %v", err)
		}
		defer reloaded.Close()
		got, err := reloaded.GetAudioRecording(ctx, recording.ID)
		if err != nil {
			t.Fatalf("GetAudioRecording() error = %v", err)
		}
		if got.Title != recording.Title || got.AudioPath != recording.AudioPath {
			t.Fatalf("persisted recording = %#v", got)
		}
		segments, err := reloaded.ListAudioRecordingSegments(ctx, recording.ID)
		if err != nil {
			t.Fatalf("ListAudioRecordingSegments() error = %v", err)
		}
		if len(segments) != 1 || segments[0].Text != segment.Text {
			t.Fatalf("persisted segments = %#v", segments)
		}
	})

	t.Run("json", func(t *testing.T) {
		dir := t.TempDir()
		statePath := filepath.Join(dir, "state")
		configPath := filepath.Join(dir, "config.yaml")
		st, err := NewJSONFileStoreWithConfig(statePath, configPath)
		if err != nil {
			t.Fatalf("NewJSONFileStoreWithConfig() error = %v", err)
		}
		if err := st.CreateAudioRecording(ctx, recording); err != nil {
			t.Fatalf("CreateAudioRecording() error = %v", err)
		}
		if err := st.AddAudioRecordingSegment(ctx, segment); err != nil {
			t.Fatalf("AddAudioRecordingSegment() error = %v", err)
		}
		reloaded, err := NewJSONFileStoreWithConfig(statePath, configPath)
		if err != nil {
			t.Fatalf("reload NewJSONFileStoreWithConfig() error = %v", err)
		}
		got, err := reloaded.GetAudioRecording(ctx, recording.ID)
		if err != nil {
			t.Fatalf("GetAudioRecording() error = %v", err)
		}
		if got.Title != recording.Title || got.AudioPath != recording.AudioPath {
			t.Fatalf("persisted recording = %#v", got)
		}
		segments, err := reloaded.ListAudioRecordingSegments(ctx, recording.ID)
		if err != nil {
			t.Fatalf("ListAudioRecordingSegments() error = %v", err)
		}
		if len(segments) != 1 || segments[0].Text != segment.Text {
			t.Fatalf("persisted segments = %#v", segments)
		}
	})
}

func timePtr(value time.Time) *time.Time {
	return &value
}
