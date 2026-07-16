package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"nocode_go/internal/domain"
)

func TestReminderTaskStoreImplementations(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 6, 10, 0, 0, 0, time.UTC)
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
			task := domain.ReminderTask{
				ID:               domain.ID("remtask-" + tt.name),
				ConversationID:   "conv-1",
				TargetAgentID:    "agent-1",
				TargetEmployeeID: "emp-1",
				Message:          "提醒",
				ScheduleType:     domain.ReminderScheduleInterval,
				NextRemindAt:     now.Add(-time.Minute),
				IntervalSeconds:  300,
				Status:           domain.ReminderTaskStatusActive,
				CreatedAt:        now,
				UpdatedAt:        now,
			}
			if err := tt.store.CreateReminderTask(ctx, task); err != nil {
				t.Fatalf("CreateReminderTask() error = %v", err)
			}
			listed, err := tt.store.ListReminderTasks(ctx, domain.ReminderTaskFilter{TargetEmployeeID: "emp-1"})
			if err != nil {
				t.Fatalf("ListReminderTasks() error = %v", err)
			}
			if len(listed) != 1 || listed[0].ID != task.ID {
				t.Fatalf("listed tasks = %#v", listed)
			}
			due, err := tt.store.ListDueReminderTasks(ctx, now)
			if err != nil {
				t.Fatalf("ListDueReminderTasks() error = %v", err)
			}
			if len(due) != 1 || due[0].ID != task.ID {
				t.Fatalf("due tasks = %#v", due)
			}
			task.Status = domain.ReminderTaskStatusPaused
			task.UpdatedAt = now.Add(time.Minute)
			if err := tt.store.UpdateReminderTask(ctx, task); err != nil {
				t.Fatalf("UpdateReminderTask() error = %v", err)
			}
			updated, err := tt.store.GetReminderTask(ctx, task.ID)
			if err != nil {
				t.Fatalf("GetReminderTask() error = %v", err)
			}
			if updated.Status != domain.ReminderTaskStatusPaused {
				t.Fatalf("updated task = %#v", updated)
			}
			due, err = tt.store.ListDueReminderTasks(ctx, now.Add(time.Hour))
			if err != nil {
				t.Fatalf("ListDueReminderTasks() after pause error = %v", err)
			}
			if len(due) != 0 {
				t.Fatalf("paused task should not be due: %#v", due)
			}
			task.Status = domain.ReminderTaskStatusArchived
			task.UpdatedAt = now.Add(2 * time.Minute)
			if err := tt.store.UpdateReminderTask(ctx, task); err != nil {
				t.Fatalf("archive UpdateReminderTask() error = %v", err)
			}
			defaultList, err := tt.store.ListReminderTasks(ctx, domain.ReminderTaskFilter{})
			if err != nil {
				t.Fatalf("default ListReminderTasks() error = %v", err)
			}
			if len(defaultList) != 0 {
				t.Fatalf("default list should hide archived tasks: %#v", defaultList)
			}
			archivedList, err := tt.store.ListReminderTasks(ctx, domain.ReminderTaskFilter{IncludeArchived: true})
			if err != nil {
				t.Fatalf("include archived ListReminderTasks() error = %v", err)
			}
			if len(archivedList) != 1 || archivedList[0].Status != domain.ReminderTaskStatusArchived {
				t.Fatalf("include archived list = %#v", archivedList)
			}
		})
	}
}

func TestReminderTaskPersistsInSQLiteAndJSONFileStores(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 6, 10, 0, 0, 0, time.UTC)
	task := domain.ReminderTask{
		ID:             "remtask-persist",
		ConversationID: "conv-1",
		TargetAgentID:  "agent-1",
		Message:        "持久化提醒",
		ScheduleType:   domain.ReminderScheduleCron,
		NextRemindAt:   now.Add(time.Hour),
		CronExpression: "0 0 9 * * *",
		TimeZone:       "Asia/Shanghai",
		RepeatCount:    5,
		TriggerCount:   2,
		Status:         domain.ReminderTaskStatusActive,
		CreatedAt:      now,
		UpdatedAt:      now,
	}

	t.Run("sqlite", func(t *testing.T) {
		dir := t.TempDir()
		dbPath := filepath.Join(dir, "state.db")
		configPath := filepath.Join(dir, "config.yaml")
		st, err := NewSQLiteStoreWithConfig(dbPath, configPath)
		if err != nil {
			t.Fatalf("NewSQLiteStoreWithConfig() error = %v", err)
		}
		if err := st.CreateReminderTask(ctx, task); err != nil {
			t.Fatalf("CreateReminderTask() error = %v", err)
		}
		_ = st.Close()
		reloaded, err := NewSQLiteStoreWithConfig(dbPath, configPath)
		if err != nil {
			t.Fatalf("reload NewSQLiteStoreWithConfig() error = %v", err)
		}
		defer reloaded.Close()
		got, err := reloaded.GetReminderTask(ctx, task.ID)
		if err != nil {
			t.Fatalf("GetReminderTask() error = %v", err)
		}
		if got.Message != task.Message || got.ScheduleType != task.ScheduleType || got.CronExpression != task.CronExpression || got.TimeZone != task.TimeZone || got.RepeatCount != task.RepeatCount || got.TriggerCount != task.TriggerCount {
			t.Fatalf("persisted task = %#v", got)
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
		if err := st.CreateReminderTask(ctx, task); err != nil {
			t.Fatalf("CreateReminderTask() error = %v", err)
		}
		reloaded, err := NewJSONFileStoreWithConfig(statePath, configPath)
		if err != nil {
			t.Fatalf("reload NewJSONFileStoreWithConfig() error = %v", err)
		}
		got, err := reloaded.GetReminderTask(ctx, task.ID)
		if err != nil {
			t.Fatalf("GetReminderTask() error = %v", err)
		}
		if got.Message != task.Message || got.ScheduleType != task.ScheduleType || got.CronExpression != task.CronExpression || got.TimeZone != task.TimeZone || got.RepeatCount != task.RepeatCount || got.TriggerCount != task.TriggerCount {
			t.Fatalf("persisted task = %#v", got)
		}
	})
}
