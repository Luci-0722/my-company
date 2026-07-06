package reminder

import (
	"context"
	"errors"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func TestScannerProcessesOnceAndIntervalReminderTasks(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Date(2026, 7, 6, 10, 0, 0, 0, time.UTC)
	once := domain.ReminderTask{
		ID:             "reminder-once",
		ConversationID: "conv-1",
		TargetAgentID:  "agent-1",
		Message:        "一次提醒",
		ScheduleType:   domain.ReminderScheduleOnce,
		NextRemindAt:   now.Add(-time.Minute),
		Status:         domain.ReminderTaskStatusActive,
		CreatedAt:      now.Add(-time.Hour),
		UpdatedAt:      now.Add(-time.Hour),
	}
	interval := domain.ReminderTask{
		ID:              "reminder-interval",
		ConversationID:  "conv-1",
		TargetAgentID:   "agent-1",
		Message:         "间隔提醒",
		ScheduleType:    domain.ReminderScheduleInterval,
		NextRemindAt:    now.Add(-10 * time.Minute),
		IntervalSeconds: 300,
		Status:          domain.ReminderTaskStatusActive,
		CreatedAt:       now.Add(-time.Hour),
		UpdatedAt:       now.Add(-time.Hour),
	}
	for _, task := range []domain.ReminderTask{once, interval} {
		if err := mem.CreateReminderTask(ctx, task); err != nil {
			t.Fatal(err)
		}
	}
	var sent []domain.ID
	scanner := &Scanner{
		Store: mem,
		SendMessage: func(ctx context.Context, conversationID domain.ID, agentID string, text string) error {
			sent = append(sent, domain.ID(text))
			return nil
		},
	}

	scanner.ProcessDue(ctx, now)

	if len(sent) != 2 {
		t.Fatalf("sent = %#v", sent)
	}
	gotOnce, err := mem.GetReminderTask(ctx, once.ID)
	if err != nil {
		t.Fatal(err)
	}
	if gotOnce.Status != domain.ReminderTaskStatusCompleted || gotOnce.TriggerCount != 1 || gotOnce.LastTriggeredAt == nil || !gotOnce.LastTriggeredAt.Equal(now) {
		t.Fatalf("once task = %#v", gotOnce)
	}
	gotInterval, err := mem.GetReminderTask(ctx, interval.ID)
	if err != nil {
		t.Fatal(err)
	}
	if gotInterval.Status != domain.ReminderTaskStatusActive || gotInterval.TriggerCount != 1 || gotInterval.LastTriggeredAt == nil || !gotInterval.LastTriggeredAt.Equal(now) {
		t.Fatalf("interval task = %#v", gotInterval)
	}
	if !gotInterval.NextRemindAt.After(now) || gotInterval.NextRemindAt.Sub(now) > 5*time.Minute {
		t.Fatalf("interval next_remind_at = %s, now = %s", gotInterval.NextRemindAt, now)
	}
}

func TestScannerSkipsPausedAndCancelledReminderTasks(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Date(2026, 7, 6, 10, 0, 0, 0, time.UTC)
	for _, task := range []domain.ReminderTask{
		{ID: "paused", ConversationID: "conv-1", TargetAgentID: "agent-1", Message: "暂停", ScheduleType: domain.ReminderScheduleOnce, NextRemindAt: now.Add(-time.Minute), Status: domain.ReminderTaskStatusPaused, CreatedAt: now, UpdatedAt: now},
		{ID: "cancelled", ConversationID: "conv-1", TargetAgentID: "agent-1", Message: "取消", ScheduleType: domain.ReminderScheduleOnce, NextRemindAt: now.Add(-time.Minute), Status: domain.ReminderTaskStatusCancelled, CreatedAt: now, UpdatedAt: now},
	} {
		if err := mem.CreateReminderTask(ctx, task); err != nil {
			t.Fatal(err)
		}
	}
	scanner := &Scanner{
		Store: mem,
		SendMessage: func(ctx context.Context, conversationID domain.ID, agentID string, text string) error {
			t.Fatalf("paused/cancelled task should not send: %s", text)
			return nil
		},
	}

	scanner.ProcessDue(ctx, now)
}

func TestScannerKeepsReminderTaskDueWhenSendFails(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Date(2026, 7, 6, 10, 0, 0, 0, time.UTC)
	task := domain.ReminderTask{
		ID:             "reminder-fail",
		ConversationID: "conv-1",
		TargetAgentID:  "agent-1",
		Message:        "失败提醒",
		ScheduleType:   domain.ReminderScheduleOnce,
		NextRemindAt:   now.Add(-time.Minute),
		Status:         domain.ReminderTaskStatusActive,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := mem.CreateReminderTask(ctx, task); err != nil {
		t.Fatal(err)
	}
	scanner := &Scanner{
		Store: mem,
		SendMessage: func(ctx context.Context, conversationID domain.ID, agentID string, text string) error {
			return errors.New("send failed")
		},
	}

	scanner.ProcessDue(ctx, now)

	got, err := mem.GetReminderTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.ReminderTaskStatusActive || got.TriggerCount != 0 || !got.NextRemindAt.Equal(task.NextRemindAt) {
		t.Fatalf("failed task should not advance: %#v", got)
	}
}
