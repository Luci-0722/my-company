package longmemory

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"nocode_go/internal/domain"
)

// Consolidate 使用“已有记忆 + 当前保留的 Phase 1 原料”生成一代新的语义记忆。
func (m *Manager) Consolidate(ctx context.Context) (returnErr error) {
	now := m.now()
	acquired, err := m.store.AcquireLease(ctx, "phase2", "global", m.owner, now, m.config.LeaseDuration)
	if err != nil || !acquired {
		return err
	}
	defer m.store.ReleaseLease(context.Background(), "phase2", "global", m.owner)
	jobID := string(domain.NewID("memory-job"))
	if err := m.store.StartJob(ctx, jobID, "phase2", "global", now); err != nil {
		return err
	}
	jobStatus := "failed"
	defer func() {
		if returnErr == nil && jobStatus == "failed" {
			jobStatus = "completed"
		}
		if err := m.store.FinishJob(context.Background(), jobID, jobStatus, returnErr, m.now()); err != nil {
			m.logger.Warn("长期记忆 Phase 2 任务状态保存失败", "job_id", jobID, "error", err)
		}
	}()
	settings, err := m.source.GetSettings(ctx)
	if err != nil {
		return err
	}
	if !settings.Company.LongMemory.Enabled {
		jobStatus = "no_output"
		return nil
	}
	rollouts, err := m.store.ListRollouts(ctx, m.config.MaxRawMemories, m.config.UnusedRetention, now)
	if err != nil {
		return err
	}
	if len(rollouts) == 0 {
		jobStatus = "no_output"
		return nil
	}
	var existing []MemoryItem
	if current, readErr := m.workspace.ReadActiveFile(ctx, m.store, "MEMORY.md"); readErr == nil {
		existing, err = parseMemoryArtifact(current, knownRollouts(rollouts), now)
		if err != nil {
			return err
		}
	}
	input := struct {
		Existing []MemoryItem `json:"existing_memory_items"`
		Rollouts []Rollout    `json:"raw_memory_rollouts"`
	}{Existing: existing, Rollouts: rollouts}
	data, _ := json.Marshal(input)
	callCtx, cancel := context.WithTimeout(ctx, m.config.ConsolidateTimeout)
	defer cancel()
	text, err := complete(callCtx, m.llm, m.modelName(settings), m.config.ReasoningEffort, phase2SystemPrompt, string(data))
	if err != nil {
		return err
	}
	var output Phase2Output
	if err := decodeJSONObject(text, &output); err != nil {
		return err
	}
	items, err := validatePhase2Output(output, existing, rollouts, now)
	if err != nil {
		return err
	}
	generationID := string(domain.NewID("memory-generation"))
	if _, err := m.workspace.StageGeneration(generationID, rollouts, items, output.MemorySummary); err != nil {
		return err
	}
	if err := m.store.PublishGeneration(ctx, generationID, rollouts, items, now); err != nil {
		return err
	}
	if err := m.workspace.MaterializeGeneration(generationID); err != nil {
		m.logger.Warn("长期记忆正式文件镜像失败，runtime 仍使用已生效 generation", "generation_id", generationID, "error", err)
	}
	jobStatus = "completed"
	return nil
}

const phase2SystemPrompt = `你是 NoCode 长期记忆 Phase 2 整理 Agent。输入包含上一版当前有效 memory items 和若干 Phase 1 raw_memory rollouts。

你的工作是重新合并整套知识，而不是把新内容直接追加到旧内容：
1. 合并语义重复项；新证据可以补充旧记忆的条件和细节。
2. 冲突时，真实老板的最新直接表达高于 Agent 总结和工具输出；明确纠正覆盖旧决定。
3. boss_preference 只能由直接真人消息支撑；必须填写支撑结论的 direct_human_message_ids，不能把员工推测提升为老板偏好。
4. project 记忆必须保留 workspace_path，绝不跨项目合并同名事物。
5. 每条当前有效记忆必须列出 active source_rollout_ids；被覆盖的旧证据放入 superseded_rollout_ids。
6. 已有 item 语义未变化时保留其 id；新 item 的 id 可以为空，由宿主生成。
7. memory_summary 是小型中文 Markdown 导航，只列老板偏好和各项目主题，不复制全部细节。
8. 不得包含密钥、口令、访问令牌或原始推理文本。

只返回 JSON：
{"items":[{"id":"memory-...","scope":"project|boss_preference","workspace_path":"...","content":"...","source_rollout_ids":["rollout-..."],"superseded_rollout_ids":[],"direct_human_message_ids":[]}],"memory_summary":"..."}

不要输出 MEMORY.md；宿主会根据结构化 items 确定性生成 Markdown 并保存来源关系。`

func validatePhase2Output(output Phase2Output, existing []MemoryItem, rollouts []Rollout, now time.Time) ([]MemoryItem, error) {
	knownRollouts := map[string]Rollout{}
	for _, rollout := range rollouts {
		knownRollouts[rollout.ID] = rollout
	}
	existingByID := map[string]MemoryItem{}
	for _, item := range existing {
		existingByID[item.ID] = item
	}
	seenIDs := map[string]bool{}
	result := make([]MemoryItem, 0, len(output.Items))
	for _, candidate := range output.Items {
		candidate.Content = strings.TrimSpace(candidate.Content)
		candidate.WorkspacePath = strings.TrimSpace(candidate.WorkspacePath)
		candidate.SourceRolloutIDs = uniqueStrings(candidate.SourceRolloutIDs)
		candidate.SupersededRolloutIDs = uniqueStrings(candidate.SupersededRolloutIDs)
		candidate.DirectHumanMessageIDs = uniqueStrings(candidate.DirectHumanMessageIDs)
		if candidate.Content == "" || len(candidate.SourceRolloutIDs) == 0 {
			return nil, fmt.Errorf("Phase 2 记忆缺少内容或 active source")
		}
		if candidate.Scope != ScopeProject && candidate.Scope != ScopeBossPreference {
			return nil, fmt.Errorf("Phase 2 返回未知 scope %q", candidate.Scope)
		}
		if candidate.Scope == ScopeProject && candidate.WorkspacePath == "" {
			return nil, fmt.Errorf("项目记忆缺少 workspace_path")
		}
		if candidate.Scope == ScopeBossPreference {
			candidate.WorkspacePath = ""
		}
		for _, sourceID := range append(append([]string(nil), candidate.SourceRolloutIDs...), candidate.SupersededRolloutIDs...) {
			if _, ok := knownRollouts[sourceID]; !ok {
				return nil, fmt.Errorf("Phase 2 引用了未知 rollout %q", sourceID)
			}
		}
		if candidate.Scope == ScopeBossPreference {
			allowedHumanIDs := map[string]bool{}
			for _, sourceID := range candidate.SourceRolloutIDs {
				if !knownRollouts[sourceID].HasDirectHuman {
					return nil, fmt.Errorf("老板偏好引用了没有真人输入的 rollout %q", sourceID)
				}
				for _, messageID := range knownRollouts[sourceID].DirectHumanMessageIDs {
					allowedHumanIDs[messageID] = true
				}
			}
			if len(candidate.DirectHumanMessageIDs) == 0 {
				return nil, fmt.Errorf("老板偏好缺少直接真人 message ID")
			}
			for _, messageID := range candidate.DirectHumanMessageIDs {
				if !allowedHumanIDs[messageID] {
					return nil, fmt.Errorf("老板偏好引用了未知真人消息 %q", messageID)
				}
			}
		}
		id := strings.TrimSpace(candidate.ID)
		if id == "" {
			id = string(domain.NewID("memory"))
		}
		if seenIDs[id] {
			return nil, fmt.Errorf("Phase 2 返回重复 memory item ID %q", id)
		}
		seenIDs[id] = true
		createdAt := now
		if old, ok := existingByID[id]; ok {
			createdAt = old.CreatedAt
		}
		result = append(result, MemoryItem{
			ID: id, Scope: candidate.Scope, WorkspacePath: candidate.WorkspacePath, Content: candidate.Content,
			SourceRolloutIDs: candidate.SourceRolloutIDs, SupersededRolloutIDs: candidate.SupersededRolloutIDs,
			DirectHumanMessageIDs: candidate.DirectHumanMessageIDs,
			CreatedAt:             createdAt, UpdatedAt: now,
		})
	}
	if len(existing) > 0 && len(result) == 0 {
		return nil, fmt.Errorf("Phase 2 不允许无证据地清空全部已有记忆")
	}
	return result, nil
}
