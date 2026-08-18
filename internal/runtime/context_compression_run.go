package runtime

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"nocode_go/internal/agent"
	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

const manualContextCompressionKeepRecentModelCalls = 10

// CompressAgentContext 使用现有 LLM 摘要策略压缩并持久化指定员工的模型上下文。
// 调用方需要先创建 queued 状态的 run，本方法负责后续完整生命周期。
func (r *Runtime) CompressAgentContext(ctx context.Context, run domain.Run, reasoningEffort string) (ContextCompressionResult, error) {
	if r == nil || r.Store == nil || r.LLM == nil {
		return ContextCompressionResult{}, ErrMissingDependency
	}
	r.runConversationIDs.Store(run.ID, run.ConversationID)
	defer r.runConversationIDs.Delete(run.ID)

	now := time.Now().UTC()
	run.Status = domain.RunRunning
	run.StartedAt = now
	if err := r.Store.UpdateRun(ctx, run); err != nil {
		return ContextCompressionResult{}, err
	}
	if err := r.syncTurnState(ctx, run); err != nil {
		return ContextCompressionResult{}, err
	}
	if err := r.publish(ctx, domain.EventRunStarted, run.ID, map[string]any{"agentId": run.AgentID}); err != nil {
		return ContextCompressionResult{}, r.finishContextCompressionRun(ctx, run, ContextCompressionResult{}, err)
	}
	if err := r.publish(ctx, domain.EventContextCompressionStarted, run.ID, map[string]any{
		"agentId":              run.AgentID,
		"keepRecentModelCalls": manualContextCompressionKeepRecentModelCalls,
	}); err != nil {
		return ContextCompressionResult{}, r.finishContextCompressionRun(ctx, run, ContextCompressionResult{}, err)
	}

	runAgent, err := r.SessionManager().GetAgent(ctx, run.ConversationID, agent.Options{
		AgentID:         run.AgentID,
		ReasoningEffort: reasoningEffort,
	})
	if err != nil {
		return ContextCompressionResult{}, r.finishContextCompressionRun(ctx, run, ContextCompressionResult{}, err)
	}
	conversation, config, messages := runAgent.Snapshot()
	state := &domain.AgentState{
		Conversation: conversation,
		AgentConfig:  config,
		Run:          run,
		Messages:     messages,
	}
	r.freezeRunModel(ctx, state)
	if strings.TrimSpace(reasoningEffort) != "" {
		state.ReasoningEffort = strings.TrimSpace(reasoningEffort)
	}
	compressionConfig := normalizeContextCompressionConfig(ContextCompressionConfig{
		ContextWindow:        int(state.ContextWindow),
		KeepRecentModelCalls: manualContextCompressionKeepRecentModelCalls,
		Force:                true,
	}, r, state)
	compressor := DefaultContextCompressor{Strategies: []ContextCompressionStrategy{LLMSummaryStrategy{}}}
	result, err := compressor.Compress(ctx, r, state, messages, compressionConfig)
	if err != nil {
		return result, r.finishContextCompressionRun(ctx, run, result, err)
	}
	if result.StrategyFailureReason != "" {
		err = fmt.Errorf("上下文摘要策略失败: %s", result.StrategyFailureReason)
		return result, r.finishContextCompressionRun(ctx, run, result, err)
	}
	if result.Changed {
		compaction, err := r.persistContextCompaction(ctx, state, result, manualContextCompressionKeepRecentModelCalls)
		if err != nil {
			return result, r.finishContextCompressionRun(ctx, run, result, err)
		}
		r.DeleteSession(run.ConversationID)
		result.SummarizedMessageCount = compaction.SummarizedMessageCount
		result.ThroughMessageID = compaction.ThroughMessageID
		result.Persisted = true
	}
	return result, r.finishContextCompressionRun(ctx, run, result, nil)
}

// persistContextCompaction 为手动和自动压缩写入同一种持久 checkpoint。
func (r *Runtime) persistContextCompaction(ctx context.Context, state *domain.AgentState, result ContextCompressionResult, retainedModelCalls int) (domain.AgentContextCompaction, error) {
	if r == nil || r.Store == nil || state == nil {
		return domain.AgentContextCompaction{}, ErrMissingDependency
	}
	if strings.TrimSpace(result.Summary) == "" || result.SummaryMessage.ID == "" || result.ThroughMessageID == "" {
		return domain.AgentContextCompaction{}, fmt.Errorf("上下文压缩结果缺少可持久的摘要或截止点")
	}
	summarizedMessageCount, throughMessageID, err := r.resolveCompactedRawMessages(ctx, state, result.ThroughMessageID)
	if err != nil {
		return domain.AgentContextCompaction{}, err
	}
	compaction := domain.AgentContextCompaction{
		ConversationID:         state.Conversation.ID,
		AgentID:                state.AgentConfig.ID,
		Summary:                result.Summary,
		SummaryMessage:         result.SummaryMessage,
		ThroughMessageID:       throughMessageID,
		SummarizedMessageCount: summarizedMessageCount,
		RetainedModelCalls:     retainedModelCalls,
		PreTokens:              result.PreTokens,
		PostTokens:             result.PostTokens,
		ContextWindow:          result.ContextWindow,
		ModelName:              state.ModelName,
		RunID:                  state.Run.ID,
		CompactedAt:            time.Now().UTC(),
	}
	if err := r.Store.UpsertAgentContextCompaction(ctx, compaction); err != nil {
		return domain.AgentContextCompaction{}, err
	}
	return compaction, nil
}

func (r *Runtime) resolveCompactedRawMessages(ctx context.Context, state *domain.AgentState, throughMessageID domain.ID) (int, domain.ID, error) {
	messages, err := r.Store.ListMessages(ctx, state.Conversation.ID)
	if err != nil {
		return 0, "", err
	}
	count := 0
	rawCounts := make(map[domain.ID]int, len(messages))
	for _, message := range messages {
		if message.AgentID != state.AgentConfig.ID {
			continue
		}
		count++
		rawCounts[message.ID] = count
		if message.ID == throughMessageID {
			return count, throughMessageID, nil
		}
	}
	existing, existingErr := r.Store.GetAgentContextCompaction(ctx, state.Conversation.ID, state.AgentConfig.ID)
	if existingErr != nil && !errors.Is(existingErr, store.ErrNotFound) {
		return 0, "", existingErr
	}
	existingSummaryCount := 0
	if existingErr == nil {
		existingSummaryCount = rawCounts[existing.ThroughMessageID]
		if existing.SummaryMessage.ID == throughMessageID && existingSummaryCount > 0 {
			return existingSummaryCount, existing.ThroughMessageID, nil
		}
	}
	throughIndex := -1
	for index, message := range state.Messages {
		if message.ID == throughMessageID {
			throughIndex = index
			break
		}
	}
	for index := throughIndex - 1; index >= 0; index-- {
		if rawCount, ok := rawCounts[state.Messages[index].ID]; ok {
			return rawCount, state.Messages[index].ID, nil
		}
		if existingSummaryCount > 0 && state.Messages[index].ID == existing.SummaryMessage.ID {
			return existingSummaryCount, existing.ThroughMessageID, nil
		}
	}
	return 0, "", fmt.Errorf("上下文压缩截止消息不存在: %s", throughMessageID)
}

func (r *Runtime) finishContextCompressionRun(ctx context.Context, run domain.Run, result ContextCompressionResult, runErr error) error {
	terminalCtx := context.WithoutCancel(ctx)
	now := time.Now().UTC()
	if runErr != nil {
		eventType := domain.EventRunFailed
		run.Status = domain.RunFailed
		run.Error = "上下文压缩失败，请稍后重试"
		if errors.Is(runErr, context.Canceled) || errors.Is(runErr, context.DeadlineExceeded) {
			eventType = domain.EventRunCancelled
			run.Status = domain.RunCancelled
			run.Error = "上下文压缩已取消"
		}
		run.FinishedAt = now
		if err := r.Store.UpdateRun(terminalCtx, run); err != nil {
			return err
		}
		if err := r.syncTurnState(terminalCtx, run); err != nil {
			return err
		}
		if err := r.publish(terminalCtx, eventType, run.ID, map[string]any{
			"agentId": run.AgentID,
			"error":   run.Error,
		}); err != nil {
			return err
		}
		return runErr
	}

	payload := contextCompressionEventPayload(run.AgentID, result, manualContextCompressionKeepRecentModelCalls)
	if err := r.publish(terminalCtx, domain.EventContextCompressionCompleted, run.ID, payload); err != nil {
		return err
	}
	run.Status = domain.RunCompleted
	run.FinishedAt = now
	if err := r.Store.UpdateRun(terminalCtx, run); err != nil {
		return err
	}
	if err := r.syncTurnState(terminalCtx, run); err != nil {
		return err
	}
	return r.publish(terminalCtx, domain.EventRunCompleted, run.ID, payload)
}

func contextCompressionEventPayload(agentID string, result ContextCompressionResult, retainedModelCalls int) map[string]any {
	contextWindow := result.ContextWindow
	percent := 0.0
	if contextWindow > 0 {
		percent = float64(result.PostTokens) / float64(contextWindow) * 100
	}
	return map[string]any{
		"agentId":                agentID,
		"changed":                result.Changed,
		"summary":                result.Summary,
		"strategy":               result.Strategy,
		"preTokens":              result.PreTokens,
		"postTokens":             result.PostTokens,
		"summarizedMessageCount": result.SummarizedMessageCount,
		"throughMessageId":       result.ThroughMessageID,
		"keepRecentModelCalls":   retainedModelCalls,
		"persisted":              result.Persisted,
		"context_window":         contextWindow,
		"tokens_left":            max(contextWindow-result.PostTokens, 0),
		"tokens_left_percent":    max(100-percent, 0),
	}
}
