package longmemory

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"nocode_go/internal/domain"
	"nocode_go/internal/extensions"
)

// PrepareConversationDeletion 实现普通删除保留 rollout、显式删除并遗忘的不同语义。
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
	return m.forgetConversation(ctx, request.Conversation, rollouts)
}

func (m *Manager) forgetConversation(ctx context.Context, conversation domain.Conversation, forgottenRollouts []Rollout) error {
	_, err := m.store.ActiveGeneration(ctx)
	if err == errNotFound {
		return m.store.ForgetConversationWithoutGeneration(ctx, string(conversation.ID))
	}
	if err != nil {
		return err
	}
	allRollouts, err := m.store.ListAllRollouts(ctx)
	if err != nil {
		return err
	}
	forgottenIDs := rolloutIDSet(forgottenRollouts)
	remainingRollouts := make([]Rollout, 0, len(allRollouts)-len(forgottenRollouts))
	for _, rollout := range allRollouts {
		if !forgottenIDs[rollout.ID] {
			remainingRollouts = append(remainingRollouts, rollout)
		}
	}
	items, err := m.activeArtifactItems(ctx, "MEMORY.md")
	if err != nil {
		return err
	}
	keptItems := make([]MemoryItem, 0, len(items))
	for _, item := range items {
		if memoryItemReferencesAny(item, forgottenIDs) {
			continue
		}
		keptItems = append(keptItems, item)
	}
	jobID := string(domain.NewID("memory-forget"))
	stagePath, _, err := m.workspace.PreparePhase2Staging(ctx, m.store, jobID, remainingRollouts)
	if err != nil {
		return err
	}
	defer os.RemoveAll(stagePath)
	if err := os.WriteFile(filepath.Join(stagePath, "MEMORY.md"), []byte(renderMemoryArtifact(keptItems)), 0644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(stagePath, "memory_summary.md"), []byte(renderSummaryArtifact(keptItems)), 0644); err != nil {
		return err
	}
	if err := removeForgottenSkills(filepath.Join(stagePath, "skills"), knownRollouts(allRollouts), forgottenIDs); err != nil {
		return err
	}
	validatedItems, _, err := validatePhase2Workspace(stagePath, remainingRollouts, m.now())
	if err != nil {
		return err
	}
	generationID := string(domain.NewID("memory-generation"))
	generationPath, err := m.workspace.PublishStaging(stagePath, generationID)
	if err != nil {
		return err
	}
	if err := m.store.ForgetConversationAndPublish(ctx, string(conversation.ID), generationID, validatedItems, m.now()); err != nil {
		_ = os.RemoveAll(generationPath)
		return err
	}
	if err := m.workspace.MaterializeGeneration(generationID); err != nil {
		m.logger.Warn("遗忘后的长期记忆根目录镜像失败", "generation_id", generationID, "error", err)
	}
	if err := m.workspace.PruneGenerations(generationID); err != nil {
		m.logger.Warn("遗忘后删除含旧材料 generation 失败", "generation_id", generationID, "error", err)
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
			m.logger.Warn("显式遗忘后的长期记忆异步整理失败，继续使用机械过滤 generation", "error", err)
		}
	}()
}

func rolloutIDSet(rollouts []Rollout) map[string]bool {
	result := make(map[string]bool, len(rollouts))
	for _, rollout := range rollouts {
		result[rollout.ID] = true
	}
	return result
}

func memoryItemReferencesAny(item MemoryItem, ids map[string]bool) bool {
	for _, source := range append(append([]string(nil), item.SourceRolloutIDs...), item.SupersededRolloutIDs...) {
		if ids[source] {
			return true
		}
	}
	return false
}

func removeForgottenSkills(root string, known map[string]Rollout, forgotten map[string]bool) error {
	skills, err := validateMemorySkills(root, known)
	if err != nil {
		return err
	}
	for _, skill := range skills {
		for _, source := range skill.SourceRolloutIDs {
			if forgotten[source] {
				if err := os.RemoveAll(skill.Directory); err != nil {
					return fmt.Errorf("删除已遗忘记忆 Skill %s 失败: %w", skill.Name, err)
				}
				break
			}
		}
	}
	return nil
}

var _ extensions.ConversationDeletionContributor = (*Manager)(nil)
