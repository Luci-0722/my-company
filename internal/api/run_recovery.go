package api

import (
	"context"
	"time"

	"nocode_go/internal/domain"
)

const abandonedRunMessage = "上次运行因程序关闭已中断，请重新发送消息。"

func isTerminalRunStatus(status domain.RunStatus) bool {
	switch status {
	case domain.RunCompleted, domain.RunCancelled, domain.RunFailed:
		return true
	default:
		return false
	}
}

func (s *Server) cancelAbandonedRuns(ctx context.Context) {
	if s == nil || s.store == nil {
		return
	}
	conversations, err := s.store.ListConversations(ctx)
	if err != nil {
		return
	}
	for _, conversation := range conversations {
		runs, err := s.store.ListRunsByConversation(ctx, conversation.ID)
		if err != nil {
			continue
		}
		for _, run := range runs {
			if isTerminalRunStatus(run.Status) {
				continue
			}
			_ = s.cancelAbandonedRun(ctx, run)
		}
	}
}

func (s *Server) cancelAbandonedRun(ctx context.Context, run domain.Run) error {
	if s == nil || s.store == nil || isTerminalRunStatus(run.Status) {
		return nil
	}
	now := time.Now().UTC()
	run.Status = domain.RunCancelled
	run.FinishedAt = now
	run.Error = abandonedRunMessage
	if err := s.store.UpdateRun(ctx, run); err != nil {
		return err
	}
	return s.store.AppendEvent(ctx, domain.Event{
		ID:             domain.NewID("evt"),
		Type:           domain.EventRunCancelled,
		RunID:          run.ID,
		ConversationID: run.ConversationID,
		Payload: map[string]any{
			"error": abandonedRunMessage,
		},
		CreatedAt: now,
	})
}
