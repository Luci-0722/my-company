package runtime

import (
	"context"
	"fmt"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/extensions"
)

const defaultContextCompressionTriggerPercent = 0.50

// ContextManager 负责运行时上下文生命周期：run 开始组装，model turn 前生成可见消息，run 结束后沉淀。
type ContextManager interface {
	PrepareRunContext(ctx context.Context, runtime *Runtime, state *domain.AgentState) error
	ModelMessages(ctx context.Context, runtime *Runtime, state *domain.AgentState) ([]domain.Message, error)
	FinishRunContext(ctx context.Context, runtime *Runtime, state *domain.AgentState) error
}

// ContextCompressionConfig 配置模型调用前是否触发上下文压缩。
type ContextCompressionConfig struct {
	ContextWindow              int
	TriggerTokenPercent        float64
	KeepRecentModelCalls       int
	MicroPruneMinSavingsTokens int
	LLMSummaryMaxRetries       int
	Force                      bool
}

// DefaultContextManager 负责默认上下文组装，并委托压缩器处理模型调用前上下文治理。
type DefaultContextManager struct {
	Compressor  ContextCompressor
	Compression ContextCompressionConfig
}

// PrepareRunContext 在 run 开始时组装并冻结基础上下文。
func (m DefaultContextManager) PrepareRunContext(ctx context.Context, runtime *Runtime, state *domain.AgentState) error {
	messages, blocks := m.assembleRunContext(ctx, runtime, state)
	state.RunContextSnapshot = domain.RunContextSnapshot{
		RunID:              state.Run.ID,
		Blocks:             blocks,
		Messages:           messages,
		SourceMessageCount: len(state.Messages),
		CreatedAt:          time.Now().UTC(),
	}
	return nil
}

// ModelMessages 在每次模型调用前从冻结上下文和 run 内新增消息生成模型可见消息。
func (m DefaultContextManager) ModelMessages(ctx context.Context, runtime *Runtime, state *domain.AgentState) ([]domain.Message, error) {
	baseMessages := runContextMessages(state)
	config := m.contextCompressionConfig(runtime, state)
	shouldCompress, err := m.shouldCompress(ctx, runtime, state, baseMessages, config)
	if err != nil {
		return nil, err
	}
	if !shouldCompress {
		return sanitizeToolMessageSequence(baseMessages), nil
	}
	if runtime != nil {
		if err := runtime.publish(ctx, domain.EventRuntimeAutoCompactStart, state.Run.ID, map[string]any{
			"agentId":              state.AgentConfig.ID,
			"keepRecentModelCalls": config.KeepRecentModelCalls,
		}); err != nil {
			return nil, err
		}
	}
	result, err := m.contextCompressor().Compress(ctx, runtime, state, baseMessages, config)
	if err != nil {
		m.publishAutoCompactFailed(ctx, runtime, state, err)
		return nil, err
	}
	result.Messages = sanitizeToolMessageSequence(result.Messages)
	if result.Changed {
		m.refreshThreadContext(ctx, runtime, state, &result)
		result.PostTokens, err = estimateMessageTokens(ctx, result.Messages)
		if err != nil {
			m.publishAutoCompactFailed(ctx, runtime, state, err)
			return nil, err
		}
		if resultHasPersistentSummary(result) {
			if runtime == nil {
				return nil, ErrMissingDependency
			}
			compaction, persistErr := runtime.persistContextCompaction(ctx, state, result, config.KeepRecentModelCalls)
			if persistErr != nil {
				m.publishAutoCompactFailed(ctx, runtime, state, persistErr)
				return nil, persistErr
			}
			result.SummarizedMessageCount = compaction.SummarizedMessageCount
			result.ThroughMessageID = compaction.ThroughMessageID
			result.Persisted = true
		}
		installCompressedRunContext(runtime, state, result)
	}
	if runtime != nil {
		if err := runtime.publish(ctx, domain.EventRuntimeAutoCompactDone, state.Run.ID, contextCompressionEventPayload(state.AgentConfig.ID, result, config.KeepRecentModelCalls)); err != nil {
			return nil, err
		}
	}
	return result.Messages, nil
}

// FinishRunContext 完成当前 run 的上下文生命周期。
func (m DefaultContextManager) FinishRunContext(ctx context.Context, runtime *Runtime, state *domain.AgentState) error {
	return nil
}

func (m DefaultContextManager) contextCompressor() ContextCompressor {
	if m.Compressor != nil {
		return m.Compressor
	}
	return DefaultContextCompressor{}
}

func (m DefaultContextManager) publishAutoCompactFailed(ctx context.Context, runtime *Runtime, state *domain.AgentState, cause error) {
	if runtime == nil || state == nil {
		return
	}
	_ = runtime.publish(ctx, domain.EventRuntimeAutoCompactFailed, state.Run.ID, map[string]any{
		"agentId": state.AgentConfig.ID,
		"error":   cause.Error(),
	})
}

func resultHasPersistentSummary(result ContextCompressionResult) bool {
	return strings.TrimSpace(result.Summary) != "" && result.SummaryMessage.ID != "" && result.ThroughMessageID != ""
}

// installCompressedRunContext 立即替换当前 run 的冻结视图，避免工具循环或模型重试恢复旧上下文。
func installCompressedRunContext(runtime *Runtime, state *domain.AgentState, result ContextCompressionResult) {
	if state == nil {
		return
	}
	state.RunContextSnapshot.Messages = append([]domain.Message(nil), result.Messages...)
	state.RunContextSnapshot.SourceMessageCount = len(state.Messages)
	if runtime == nil {
		return
	}
	if snapshot := runtime.snapshot(state); snapshot != nil {
		contextWindow := int64(result.ContextWindow)
		if contextWindow <= 0 {
			contextWindow = state.ContextWindow
		}
		snapshot.TokenLedger = tokenLedger{
			InputTokens:   int64(result.PostTokens),
			ContextWindow: contextWindow,
			Estimated:     true,
			Known:         true,
		}
	}
}

func (m DefaultContextManager) shouldCompress(ctx context.Context, runtime *Runtime, state *domain.AgentState, messages []domain.Message, config ContextCompressionConfig) (bool, error) {
	tokens, err := contextCompressionTokenCount(ctx, runtime, state, messages)
	if err != nil {
		return false, err
	}
	return tokens >= int(float64(config.ContextWindow)*config.TriggerTokenPercent), nil
}

func (m DefaultContextManager) contextCompressionConfig(runtime *Runtime, state *domain.AgentState) ContextCompressionConfig {
	config := m.Compression
	if config.ContextWindow <= 0 && state != nil {
		config.ContextWindow = int(state.ContextWindow)
	}
	if config.ContextWindow <= 0 && runtime != nil {
		config.ContextWindow = int(runtime.ContextWindow)
	}
	if config.ContextWindow <= 0 {
		config.ContextWindow = defaultContextWindow
	}
	if config.TriggerTokenPercent <= 0 {
		config.TriggerTokenPercent = defaultContextCompressionTriggerPercent
	}
	config = normalizeContextCompressionConfig(config, runtime, state)
	return config
}

func contextCompressionTokenCount(ctx context.Context, runtime *Runtime, state *domain.AgentState, messages []domain.Message) (int, error) {
	if runtime != nil {
		return runtime.compactionTokenCount(ctx, state, messages)
	}
	return estimateMessageTokens(ctx, messages)
}

func (m DefaultContextManager) assembleRunContext(ctx context.Context, runtime *Runtime, state *domain.AgentState) ([]domain.Message, []domain.ContextBlock) {
	baseMessages := append([]domain.Message(nil), state.Messages...)
	messages := make([]domain.Message, 0, len(baseMessages)+2)
	blocks := make([]domain.ContextBlock, 0, 3)
	if runtime == nil {
		return baseMessages, nil
	}
	systemText := runtime.systemPrompt(state)
	if systemText != "" {
		messages = append(messages, domain.Message{
			ID:             "system-stable-context",
			ConversationID: state.Conversation.ID,
			AgentID:        state.AgentConfig.ID,
			Role:           domain.RoleSystem,
			Content:        textContent(systemText),
		})
		blocks = append(blocks, domain.ContextBlock{
			Name:         "system_prompt",
			Role:         domain.ContextBlockStable,
			MessageCount: 1,
		})
	}
	if runtime.Extensions != nil {
		settings := domain.DefaultSettings()
		if snapshot := runtime.snapshot(state); snapshot != nil {
			settings = snapshot.Settings
		}
		contributions, err := runtime.Extensions.ContributeContext(ctx, extensions.ContextRequest{
			Conversation: state.Conversation,
			Agent:        state.AgentConfig,
			Settings:     settings,
		})
		if err != nil {
			runLogger(ctx, state).Warn("扩展上下文组装失败，本次 run 跳过该扩展", "operation", "extension_context", "error", err)
		} else {
			for index, contribution := range contributions {
				messages = append(messages, domain.Message{
					ID:             domain.ID(fmt.Sprintf("extension-context-%d", index)),
					ConversationID: state.Conversation.ID,
					AgentID:        state.AgentConfig.ID,
					Role:           domain.RoleSystem,
					Content:        textContent(contribution.Text),
				})
				blocks = append(blocks, domain.ContextBlock{
					Name:         "extension:" + contribution.Name,
					Role:         domain.ContextBlockConversation,
					MessageCount: 1,
				})
			}
		}
	}
	if !state.ThreadContextInitialized {
		threadContext, err := loadThreadContext(ctx, runtime, state)
		if err != nil {
			runLogger(ctx, state).Warn("扩展线程上下文组装失败，本 Session 暂不注入", "operation", "extension_thread_context", "error", err)
		} else {
			state.ThreadContextMessages = threadContext
			state.ThreadContextInitialized = true
		}
	}
	if len(state.ThreadContextMessages) > 0 {
		messages = append(messages, append([]domain.Message(nil), state.ThreadContextMessages...)...)
		blocks = append(blocks, domain.ContextBlock{
			Name:         "thread_context",
			Role:         domain.ContextBlockConversation,
			MessageCount: len(state.ThreadContextMessages),
		})
	}
	if boardContext := renderTeamBoardContext(ctx, runtime, state); boardContext != "" {
		messages = append(messages, domain.Message{
			ID: "team-board-context", ConversationID: state.Conversation.ID, AgentID: state.AgentConfig.ID,
			Role: domain.RoleSystem, Content: textContent(boardContext),
		})
		blocks = append(blocks, domain.ContextBlock{Name: "team_board_context", Role: domain.ContextBlockConversation, MessageCount: 1})
	}
	if pluginContext := renderExplicitPluginMentions(state, runtime.snapshot(state)); pluginContext != "" {
		messages = append(messages, domain.Message{
			ID: "explicit-plugin-mentions", ConversationID: state.Conversation.ID, AgentID: state.AgentConfig.ID,
			Role: domain.RoleSystem, Content: textContent(pluginContext),
		})
		blocks = append(blocks, domain.ContextBlock{Name: "explicit_plugin_mentions", Role: domain.ContextBlockConversation, MessageCount: 1})
	}
	if len(baseMessages) > 0 {
		messages = append(messages, baseMessages...)
		blocks = append(blocks, domain.ContextBlock{
			Name:         "conversation_messages",
			Role:         domain.ContextBlockConversation,
			MessageCount: len(baseMessages),
		})
	}
	return messages, blocks
}

func loadThreadContext(ctx context.Context, runtime *Runtime, state *domain.AgentState) ([]domain.Message, error) {
	if runtime == nil || runtime.Extensions == nil || state == nil {
		return nil, nil
	}
	settings := domain.DefaultSettings()
	if snapshot := runtime.snapshot(state); snapshot != nil {
		settings = snapshot.Settings
	}
	contributions, err := runtime.Extensions.ContributeThreadContext(ctx, extensions.ContextRequest{
		Conversation: state.Conversation,
		Agent:        state.AgentConfig,
		Settings:     settings,
	})
	if err != nil {
		return nil, err
	}
	messages := make([]domain.Message, 0, len(contributions))
	for index, contribution := range contributions {
		messages = append(messages, domain.Message{
			ID:             domain.ID(fmt.Sprintf("thread-context-%d", index)),
			ConversationID: state.Conversation.ID,
			AgentID:        state.AgentConfig.ID,
			Role:           domain.RoleSystem,
			Content:        textContent(contribution.Text),
			ContextOnly:    true,
		})
	}
	return messages, nil
}

// refreshThreadContext 在完整上下文被压缩重建后读取当前 generation，仍只保留一份线程上下文。
func (m DefaultContextManager) refreshThreadContext(ctx context.Context, runtime *Runtime, state *domain.AgentState, result *ContextCompressionResult) {
	if state == nil || result == nil {
		return
	}
	threadContext, err := loadThreadContext(ctx, runtime, state)
	if err != nil {
		runLogger(ctx, state).Warn("上下文压缩后刷新线程上下文失败，继续使用原快照", "operation", "extension_thread_context_refresh", "error", err)
		threadContext = append([]domain.Message(nil), state.ThreadContextMessages...)
	}
	state.ThreadContextMessages = append([]domain.Message(nil), threadContext...)
	state.ThreadContextInitialized = true
	result.Messages = replaceThreadContextMessages(result.Messages, threadContext)
}

func replaceThreadContextMessages(messages, threadContext []domain.Message) []domain.Message {
	filtered := make([]domain.Message, 0, len(messages)+len(threadContext))
	for _, message := range messages {
		if strings.HasPrefix(string(message.ID), "thread-context-") {
			continue
		}
		filtered = append(filtered, message)
	}
	stableEnd := 0
	for stableEnd < len(filtered) && filtered[stableEnd].Role == domain.RoleSystem {
		stableEnd++
	}
	result := make([]domain.Message, 0, len(filtered)+len(threadContext))
	result = append(result, filtered[:stableEnd]...)
	result = append(result, threadContext...)
	result = append(result, filtered[stableEnd:]...)
	return result
}

func renderTeamBoardContext(ctx context.Context, runtime *Runtime, state *domain.AgentState) string {
	if runtime == nil || runtime.Store == nil || state == nil || renderTeamBoardProtocol(state.AgentConfig.Toolbox) == "" {
		return ""
	}
	employees, err := runtime.Store.ListEmployees(ctx)
	if err != nil {
		return ""
	}
	var actor domain.Employee
	for _, employee := range employees {
		if employee.Status == domain.EmployeeStatusActive && employee.ParticipantID == state.AgentConfig.ID {
			actor = employee
			break
		}
	}
	if actor.ID == "" {
		return ""
	}
	filter := domain.TeamTaskFilter{}
	if actor.Role != domain.EmployeeRoleExecutiveAssistant {
		filter.TeamID = actor.TeamID
	}
	tasks, err := runtime.Store.ListTeamTasks(ctx, filter)
	if err != nil {
		return ""
	}
	visible := make([]domain.TeamTask, 0, len(tasks))
	counts := map[domain.TeamTaskStatus]int{}
	for _, task := range tasks {
		counts[task.Status]++
		switch actor.Role {
		case domain.EmployeeRoleExecutiveAssistant:
			if task.Status == domain.TeamTaskStatusBlocked || (task.Status == domain.TeamTaskStatusReview && task.Origin == domain.TeamTaskOriginChairman) || task.DispatchStatus == domain.TeamTaskDispatchFailed {
				visible = append(visible, task)
			}
		case domain.EmployeeRoleTeamLeader:
			visible = append(visible, task)
		default:
			if task.AssigneeEmployeeID == "" || task.AssigneeEmployeeID == actor.ID || containsTaskEmployee(task.CollaboratorEmployeeIDs, actor.ID) {
				visible = append(visible, task)
			}
		}
	}
	if len(visible) > 8 {
		visible = visible[:8]
	}
	lines := []string{"# team_board_context（动态摘要）", "以下最多 8 条，完整内容必须调用看板工具读取。"}
	if actor.Role == domain.EmployeeRoleTeamLeader {
		lines = append(lines, fmt.Sprintf("团队汇总：待认领 %d，进行中 %d，待验收 %d，受阻 %d。", counts[domain.TeamTaskStatusUnclaimed], counts[domain.TeamTaskStatusInProgress], counts[domain.TeamTaskStatusReview], counts[domain.TeamTaskStatusBlocked]))
	}
	if len(visible) == 0 {
		return strings.Join(append(lines, "- 当前没有需要关注的看板任务。"), "\n")
	}
	for _, task := range visible {
		assignee := "待认领"
		if task.AssigneeEmployeeID != "" {
			assignee = string(task.AssigneeEmployeeID)
		}
		due := "未设置"
		if task.DueAt != nil {
			due = task.DueAt.Format(time.RFC3339)
		}
		line := fmt.Sprintf("- ID=%s | 状态=%s | 负责人=%s | 验收标准=%s | 截止=%s | revision=%d", task.ID, task.Status, assignee, task.AcceptanceCriteria, due, task.Revision)
		if task.DispatchStatus == domain.TeamTaskDispatchFailed {
			line += " | 派发失败=" + task.DispatchMessage
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func containsTaskEmployee(values []domain.ID, id domain.ID) bool {
	for _, value := range values {
		if value == id {
			return true
		}
	}
	return false
}

func runContextMessages(state *domain.AgentState) []domain.Message {
	if state == nil {
		return nil
	}
	if len(state.RunContextSnapshot.Messages) == 0 {
		return append([]domain.Message(nil), state.Messages...)
	}
	messages := append([]domain.Message(nil), state.RunContextSnapshot.Messages...)
	offset := state.RunContextSnapshot.SourceMessageCount
	if offset < 0 || offset > len(state.Messages) {
		offset = len(state.Messages)
	}
	if len(state.Messages) > offset {
		messages = append(messages, state.Messages[offset:]...)
	}
	return messages
}
