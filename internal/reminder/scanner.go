package reminder

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

// SendMessageFn 发送一条消息到指定会话。
type SendMessageFn func(ctx context.Context, conversationID domain.ID, agentID string, text string) error

// Scanner 定时扫描到期提醒并投递消息。
type Scanner struct {
	Store       store.Store
	SendMessage SendMessageFn
}

// Start 启动后台扫描 goroutine，每秒检查一次到期提醒。
func (s *Scanner) Start(ctx context.Context) {
	go s.loop(ctx)
}

func (s *Scanner) loop(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			slog.Debug("reminder scanner stopped")
			return
		case now := <-ticker.C:
			s.ProcessDue(ctx, now)
		}
	}
}

// ProcessDue 扫描并处理到期的 active 提醒任务。
func (s *Scanner) ProcessDue(ctx context.Context, now time.Time) {
	tasks, err := s.Store.ListDueReminderTasks(ctx, now)
	if err != nil {
		slog.Warn("列出到期提醒任务失败", "error", err)
		return
	}
	for _, task := range tasks {
		msg := fmt.Sprintf("🔔 定时提醒：%s", task.Message)
		if s.SendMessage != nil {
			if err := s.SendMessage(ctx, task.ConversationID, task.TargetAgentID, msg); err != nil {
				slog.Warn("发送提醒任务消息失败", "reminder_task_id", task.ID, "error", err)
				continue
			}
		}
		triggeredAt := now.UTC()
		task.LastTriggeredAt = &triggeredAt
		task.TriggerCount++
		task.UpdatedAt = triggeredAt
		switch task.ScheduleType {
		case domain.ReminderScheduleInterval:
			task.NextRemindAt = nextIntervalReminderTime(task.NextRemindAt, task.IntervalSeconds, triggeredAt)
			task.Status = domain.ReminderTaskStatusActive
		default:
			task.Status = domain.ReminderTaskStatusCompleted
		}
		if err := s.Store.UpdateReminderTask(ctx, task); err != nil {
			slog.Warn("更新提醒任务失败", "reminder_task_id", task.ID, "error", err)
		}
	}
}

func nextIntervalReminderTime(previous time.Time, intervalSeconds int, now time.Time) time.Time {
	if intervalSeconds <= 0 {
		return now
	}
	interval := time.Duration(intervalSeconds) * time.Second
	next := previous
	if next.IsZero() {
		next = now
	}
	for !next.After(now) {
		next = next.Add(interval)
	}
	return next
}
