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
			reminders, err := s.Store.ListDueReminders(ctx, now)
			if err != nil {
				slog.Warn("列出到期提醒失败", "error", err)
				continue
			}
			for _, r := range reminders {
				msg := fmt.Sprintf("🔔 定时提醒：%s", r.Message)
				if s.SendMessage != nil {
					if err := s.SendMessage(ctx, r.ConversationID, r.AgentID, msg); err != nil {
						slog.Warn("发送提醒消息失败", "reminder_id", r.ID, "error", err)
						continue
					}
				}
				if err := s.Store.MarkReminderSent(ctx, r.ID); err != nil {
					slog.Warn("标记提醒已发送失败", "reminder_id", r.ID, "error", err)
				}
			}
		}
	}
}
