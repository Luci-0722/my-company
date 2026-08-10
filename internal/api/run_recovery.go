package api

import (
	"context"
	"errors"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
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
	type wakeTarget struct {
		conversationID domain.ID
		agentID        string
	}
	wakeTargets := make(map[wakeTarget]struct{})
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
				changed, syncErr := s.syncRecoveredRunTurn(ctx, run)
				if syncErr == nil && changed {
					wakeTargets[wakeTarget{conversationID: run.ConversationID, agentID: run.AgentID}] = struct{}{}
				}
				continue
			}
			if err := s.cancelAbandonedRun(ctx, run); err == nil {
				wakeTargets[wakeTarget{conversationID: run.ConversationID, agentID: run.AgentID}] = struct{}{}
			}
		}
	}
	if s.gateway == nil {
		return
	}
	for target := range wakeTargets {
		// 旧运行结束后立即领取下一条排队轮次，避免重启期间收到的消息一直等待。
		_, _, _ = s.gateway.StartNextTurn(ctx, target.conversationID, target.agentID)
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
	if _, err := s.syncRecoveredRunTurn(ctx, run); err != nil {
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

// syncRecoveredRunTurn 用运行的最终状态修正对应轮次，保证重启恢复后调度器不会看到幽灵运行。
func (s *Server) syncRecoveredRunTurn(ctx context.Context, run domain.Run) (bool, error) {
	if run.TurnID == "" {
		return false, nil
	}
	turn, err := s.store.GetConversationTurn(ctx, run.TurnID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	if turn.Status == run.Status &&
		turn.StartedAt.Equal(run.StartedAt) &&
		turn.FinishedAt.Equal(run.FinishedAt) &&
		turn.Error == run.Error {
		return false, nil
	}
	turn.Status = run.Status
	turn.StartedAt = run.StartedAt
	turn.FinishedAt = run.FinishedAt
	turn.Error = run.Error
	if err := s.store.UpdateConversationTurn(ctx, turn); err != nil {
		return false, err
	}
	return true, nil
}
