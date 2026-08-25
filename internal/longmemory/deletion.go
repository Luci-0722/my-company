package longmemory

import (
	"context"

	"nocode_go/internal/extensions"
)

// PrepareConversationDeletion 区分普通删除与显式遗忘。
// 显式遗忘立即移除 Phase 1 状态，Markdown 清理由可恢复的 Phase 2 异步完成。
func (m *Manager) PrepareConversationDeletion(ctx context.Context, request extensions.ConversationDeletionRequest) error {
	rollouts, err := m.store.RolloutsForConversation(ctx, string(request.Conversation.ID))
	if err != nil {
		return err
	}
	if len(rollouts) == 0 {
		return nil
	}
	if !request.ForgetMemory {
		return m.store.MarkConversationDeleted(ctx, string(request.Conversation.ID), m.now())
	}
	if err := m.store.ForgetConversationWithoutGeneration(ctx, string(request.Conversation.ID), m.now()); err != nil {
		return err
	}
	if err := m.store.ResetPhase2Retry(ctx, m.now()); err != nil {
		return err
	}
	m.queueConsolidation()
	return nil
}

func (m *Manager) queueConsolidation() {
	m.mu.Lock()
	if m.closing {
		m.mu.Unlock()
		return
	}
	m.jobs.Add(1)
	m.mu.Unlock()
	go func() {
		defer m.jobs.Done()
		if err := m.Consolidate(context.Background()); err != nil {
			m.logger.Warn("显式遗忘后的长期记忆异步整理失败，旧 generation 将保留到重试成功", "error", err)
			return
		}
		generation, err := m.store.ActiveGeneration(context.Background())
		if err == nil {
			if err := m.workspace.PruneGenerations(generation); err != nil {
				m.logger.Warn("遗忘成功后清理旧 generation 失败", "generation_id", generation, "error", err)
			}
		}
	}()
}

var _ extensions.ConversationDeletionContributor = (*Manager)(nil)
