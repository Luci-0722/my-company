package reminder

import (
	"context"
	"errors"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func TestScannerProcessesIntervalAndCronTasks(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Date(2026, 7, 16, 10, 0, 0, 0, time.UTC)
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
	cronTask := domain.ReminderTask{
		ID:             "reminder-cron",
		ConversationID: "conv-1",
		TargetAgentID:  "agent-1",
		Message:        "每天提醒",
		ScheduleType:   domain.ReminderScheduleCron,
		NextRemindAt:   now.Add(-time.Hour),
		CronExpression: "0 0 9 * * *",
		TimeZone:       "Asia/Shanghai",
		Status:         domain.ReminderTaskStatusActive,
		CreatedAt:      now.Add(-24 * time.Hour),
		UpdatedAt:      now.Add(-24 * time.Hour),
	}
	for _, task := range []domain.ReminderTask{interval, cronTask} {
		if err := mem.CreateReminderTask(ctx, task); err != nil {
			t.Fatal(err)
		}
	}
	var sent []string
	scanner := &Scanner{
		Store: mem,
		SendMessage: func(ctx context.Context, conversationID domain.ID, agentID string, text string) error {
			sent = append(sent, text)
			return nil
		},
	}

	scanner.ProcessDue(ctx, now)

	if len(sent) != 2 {
		t.Fatalf("sent = %#v", sent)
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
	gotCron, err := mem.GetReminderTask(ctx, cronTask.ID)
	if err != nil {
		t.Fatal(err)
	}
	if gotCron.Status != domain.ReminderTaskStatusActive || gotCron.TriggerCount != 1 || gotCron.LastTriggeredAt == nil || !gotCron.LastTriggeredAt.Equal(now) {
		t.Fatalf("cron task = %#v", gotCron)
	}
	if !gotCron.NextRemindAt.After(now) {
		t.Fatalf("cron next_remind_at = %s, want after %s", gotCron.NextRemindAt, now)
	}
}

func TestScannerCompletesAtRepeatCount(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Date(2026, 7, 16, 10, 0, 0, 0, time.UTC)
	task := domain.ReminderTask{
		ID:              "reminder-single-by-count",
		ConversationID:  "conv-1",
		TargetAgentID:   "agent-1",
		Message:         "十秒后提醒一次",
		ScheduleType:    domain.ReminderScheduleInterval,
		NextRemindAt:    now.Add(-time.Second),
		IntervalSeconds: 10,
		RepeatCount:     1,
		Status:          domain.ReminderTaskStatusActive,
		CreatedAt:       now.Add(-time.Minute),
		UpdatedAt:       now.Add(-time.Minute),
	}
	if err := mem.CreateReminderTask(ctx, task); err != nil {
		t.Fatal(err)
	}
	scanner := &Scanner{
		Store: mem,
		SendMessage: func(context.Context, domain.ID, string, string) error {
			return nil
		},
	}

	scanner.ProcessDue(ctx, now)

	got, err := mem.GetReminderTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.ReminderTaskStatusCompleted || got.TriggerCount != 1 {
		t.Fatalf("completed task = %#v", got)
	}
}

func TestScannerCompletesAfterConfiguredTotalTriggers(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Date(2026, 7, 16, 10, 0, 0, 0, time.UTC)
	task := domain.ReminderTask{
		ID:              "reminder-five-times",
		ConversationID:  "conv-1",
		TargetAgentID:   "agent-1",
		Message:         "共提醒五次",
		ScheduleType:    domain.ReminderScheduleInterval,
		NextRemindAt:    now.Add(-time.Second),
		IntervalSeconds: 10,
		RepeatCount:     5,
		TriggerCount:    4,
		Status:          domain.ReminderTaskStatusActive,
		CreatedAt:       now.Add(-time.Minute),
		UpdatedAt:       now.Add(-time.Minute),
	}
	if err := mem.CreateReminderTask(ctx, task); err != nil {
		t.Fatal(err)
	}
	scanner := &Scanner{
		Store: mem,
		SendMessage: func(context.Context, domain.ID, string, string) error {
			return nil
		},
	}

	scanner.ProcessDue(ctx, now)

	got, err := mem.GetReminderTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.ReminderTaskStatusCompleted || got.TriggerCount != 5 {
		t.Fatalf("completed task = %#v", got)
	}
}

func TestScannerDoesNotRedeliverTaskAlreadyAtRepeatCount(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Date(2026, 7, 16, 10, 0, 0, 0, time.UTC)
	task := domain.ReminderTask{
		ID:              "reminder-already-complete",
		ConversationID:  "conv-1",
		TargetAgentID:   "agent-1",
		Message:         "不应重复发送",
		ScheduleType:    domain.ReminderScheduleInterval,
		NextRemindAt:    now.Add(-time.Second),
		IntervalSeconds: 10,
		RepeatCount:     1,
		TriggerCount:    1,
		Status:          domain.ReminderTaskStatusActive,
		CreatedAt:       now.Add(-time.Minute),
		UpdatedAt:       now.Add(-time.Minute),
	}
	if err := mem.CreateReminderTask(ctx, task); err != nil {
		t.Fatal(err)
	}
	scanner := &Scanner{
		Store: mem,
		SendMessage: func(context.Context, domain.ID, string, string) error {
			t.Fatal("task already at repeat_count should not be sent again")
			return nil
		},
	}

	scanner.ProcessDue(ctx, now)

	got, err := mem.GetReminderTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != domain.ReminderTaskStatusCompleted || got.TriggerCount != 1 {
		t.Fatalf("completed task = %#v", got)
	}
}

func TestScannerSkipsPausedAndCancelledReminderTasks(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Date(2026, 7, 16, 10, 0, 0, 0, time.UTC)
	for _, task := range []domain.ReminderTask{
		{ID: "paused", ConversationID: "conv-1", TargetAgentID: "agent-1", Message: "暂停", ScheduleType: domain.ReminderScheduleInterval, NextRemindAt: now.Add(-time.Minute), IntervalSeconds: 10, Status: domain.ReminderTaskStatusPaused, CreatedAt: now, UpdatedAt: now},
		{ID: "cancelled", ConversationID: "conv-1", TargetAgentID: "agent-1", Message: "取消", ScheduleType: domain.ReminderScheduleCron, NextRemindAt: now.Add(-time.Minute), CronExpression: "@daily", TimeZone: domain.ReminderSystemTimeZone, Status: domain.ReminderTaskStatusCancelled, CreatedAt: now, UpdatedAt: now},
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
	now := time.Date(2026, 7, 16, 10, 0, 0, 0, time.UTC)
	task := domain.ReminderTask{
		ID:              "reminder-fail",
		ConversationID:  "conv-1",
		TargetAgentID:   "agent-1",
		Message:         "失败提醒",
		ScheduleType:    domain.ReminderScheduleInterval,
		NextRemindAt:    now.Add(-time.Minute),
		IntervalSeconds: 10,
		RepeatCount:     1,
		Status:          domain.ReminderTaskStatusActive,
		CreatedAt:       now,
		UpdatedAt:       now,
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
