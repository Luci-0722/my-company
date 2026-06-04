package runtime

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"nocode_go/internal/agent"
	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/store"
	"nocode_go/internal/tools"
)

// MemoryRecallRecord 记录一次 run 内 recall 调用及其返回摘要。
type MemoryRecallRecord struct {
	Query     string
	Result    string
	CreatedAt time.Time
}

// MemoryImpactReviewRequest 是 run 结束后的 recall 影响评价请求。
type MemoryImpactReviewRequest struct {
	Conversation  domain.Conversation
	AgentConfig   domain.AgentConfig
	Run           domain.Run
	RecallRecords []MemoryRecallRecord
	Messages      []domain.Message
}

// ImpactReviewMemoryAgent 是支持 recall 影响评价的 Memory Agent 能力。
type ImpactReviewMemoryAgent interface {
	ReviewRecallImpact(ctx context.Context, request MemoryImpactReviewRequest) error
}

func (r *Runtime) appendMemoryRecallRecord(runID domain.ID, record MemoryRecallRecord) {
	if r == nil || runID == "" {
		return
	}
	if record.CreatedAt.IsZero() {
		record.CreatedAt = time.Now().UTC()
	}
	value, _ := r.runRecallRecords.LoadOrStore(runID, &memoryRecallRecordList{})
	list := value.(*memoryRecallRecordList)
	list.append(record)
}

func (r *Runtime) memoryRecallRecords(runID domain.ID) []MemoryRecallRecord {
	if r == nil || runID == "" {
		return nil
	}
	value, ok := r.runRecallRecords.Load(runID)
	if !ok {
		return nil
	}
	list := value.(*memoryRecallRecordList)
	return list.records()
}

func (r *Runtime) reviewRecallImpact(ctx context.Context, state *domain.AgentState) error {
	if r == nil || r.MemoryAgent == nil || state == nil {
		return nil
	}
	records := r.memoryRecallRecords(state.Run.ID)
	if len(records) == 0 {
		return nil
	}
	reviewer, ok := r.MemoryAgent.(ImpactReviewMemoryAgent)
	if !ok {
		return nil
	}
	return reviewer.ReviewRecallImpact(ctx, MemoryImpactReviewRequest{
		Conversation:  state.Conversation,
		AgentConfig:   state.AgentConfig,
		Run:           state.Run,
		RecallRecords: records,
		Messages:      append([]domain.Message(nil), state.Messages...),
	})
}

type memoryRecallRecordList struct {
	mu    sync.Mutex
	items []MemoryRecallRecord
}

func (l *memoryRecallRecordList) append(record MemoryRecallRecord) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.items = append(l.items, record)
}

func (l *memoryRecallRecordList) records() []MemoryRecallRecord {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]MemoryRecallRecord(nil), l.items...)
}

// ReviewRecallImpact 调用员工配套的记忆管理员 Agent 评价 recall 对本次 run 的影响。
func (a RuntimeBackedMemoryAgent) ReviewRecallImpact(ctx context.Context, request MemoryImpactReviewRequest) error {
	parent := a.Runtime
	if parent == nil || parent.LLM == nil || len(request.RecallRecords) == 0 {
		return nil
	}
	memoryStore := store.NewMemoryStore()
	if parent.Store != nil {
		if settings, err := parent.Store.GetSettings(ctx); err == nil {
			_ = memoryStore.SaveSettings(ctx, settings)
		}
	}
	conversation := request.Conversation
	if conversation.ID == "" {
		conversation.ID = domain.NewID("conv")
	}
	conversation.WorkspacePath = AgentMemoryWorkspacePath(a.MemoryRootPath, conversation.ID, request.AgentConfig.ID)
	if err := ensureMemoryGraph(ctx, conversation.WorkspacePath, time.Now().UTC()); err != nil {
		return err
	}
	if err := memoryStore.CreateConversation(ctx, conversation); err != nil {
		return err
	}
	memoryConfig := a.memoryImpactReviewAgentConfig(request.AgentConfig)
	userMessageID := domain.NewID("msg")
	messages := []domain.Message{{
		ID:             userMessageID,
		ConversationID: conversation.ID,
		AgentID:        memoryConfig.ID,
		Role:           domain.RoleUser,
		Content:        textContent(renderMemoryImpactReviewInput(request)),
		CreatedAt:      time.Now().UTC(),
	}}
	childRuntime := &Runtime{
		LLM:                    parent.LLM,
		Tools:                  memoryImpactReviewToolRegistry(parent.Store, request.Conversation.ID, request.AgentConfig.ID),
		Store:                  memoryStore,
		Events:                 events.NewMemoryBus(),
		EventLog:               memoryStore,
		DefaultModel:           parent.DefaultModel,
		DefaultReasoningEffort: parent.DefaultReasoningEffort,
		ContextWindow:          parent.ContextWindow,
		Limits: Limits{
			MaxIterations: firstPositive(a.MaxIterations, defaultMemoryAgentMaxIterations),
			MaxToolCalls:  firstPositive(a.MaxToolCalls, defaultMemoryAgentMaxToolCalls),
			Timeout:       parent.Limits.Timeout,
		},
	}
	memoryRunnerAgent := agent.New(childRuntime, conversation, memoryConfig, messages)
	run, err := memoryRunnerAgent.Run(ctx, agent.RunInput{
		RunID:              domain.NewID("run"),
		UserMessageID:      userMessageID,
		ToolPermissionMode: ToolPermissionFullAccess,
	})
	if err != nil {
		return err
	}
	_ = appendMemoryHistory(conversation.WorkspacePath, MemoryHistoryEntry{
		Time:    time.Now().UTC(),
		Kind:    "impact_review",
		RunID:   string(request.Run.ID),
		Summary: "Memory Agent 评价 recall 对 run 的影响",
		Details: []string{
			fmt.Sprintf("recall 记录数：%d", len(request.RecallRecords)),
			fmt.Sprintf("review_run_id：%s", run.ID),
		},
		Nodes: []string{"history/" + time.Now().UTC().Format("2006-01") + ".md"},
	})
	report, err := ApplyMemoryGovernance(ctx, filepath.Join(conversation.WorkspacePath, "memory"), MemoryGovernanceConfig{})
	if err != nil {
		return err
	}
	if len(report.Archived) > 0 {
		_ = appendMemoryHistory(conversation.WorkspacePath, MemoryHistoryEntry{
			Time:    time.Now().UTC(),
			Kind:    "governance",
			RunID:   string(request.Run.ID),
			Summary: "Memory Agent 自动归档低活跃记忆",
			Details: []string{
				fmt.Sprintf("归档节点数：%d", len(report.Archived)),
			},
			Nodes: report.Archived,
		})
	}
	return appendMemoryValidationHistory(ctx, conversation.WorkspacePath, request.Run.ID)
}

func memoryImpactReviewToolRegistry(rawStore any, conversationID domain.ID, agentID string) tools.Registry {
	store, _ := rawStore.(rawMemoryMessageStore)
	return tools.NewStaticRegistry(
		tools.ReadTool{},
		tools.WriteTool{},
		tools.EditTool{},
		tools.GrepTool{},
		rawMemoryMessagesTool{store: store, conversationID: conversationID, agentID: agentID},
		rawMemorySearchTool{store: store, conversationID: conversationID, agentID: agentID, scorer: environmentMemorySearchScorer()},
	)
}

func (a RuntimeBackedMemoryAgent) memoryImpactReviewAgentConfig(employee domain.AgentConfig) domain.AgentConfig {
	config := a.memoryAgentConfig(employee)
	config.ID = strings.TrimSpace(employee.ID) + "-memory-reviewer"
	if strings.TrimSpace(employee.ID) == "" {
		config.ID = "agent-memory-reviewer"
	}
	config.Name = firstNonEmpty(employee.Name, employee.ID, "员工") + "的记忆评价员"
	config.Description = "负责评价 recall 对当前 run 的影响并治理记忆图。"
	config.SystemPrompt = markdownMemoryImpactReviewPrompt()
	config.Toolbox = domain.AgentToolboxConfig{Tools: []string{"read", "write", "edit", "grep", "search_raw_messages", "read_raw_messages"}}
	return config
}

func markdownMemoryImpactReviewPrompt() string {
	return strings.Join([]string{
		"你是 Memory Agent 的 recall 影响评价模式。",
		"你的任务是在 run 结束后判断本次 recall 取出的记忆对 run 的影响。",
		"评价类型只能使用：positive、neutral、stale、misleading、conflicted、overbroad、missing_context。",
		"所有 read、write、edit、grep 的文件路径都必须以 memory/ 开头，例如 memory/history/2026-06.md、memory/facts/user-preferences.md。",
		"不要 read 当前记忆工作区根目录，不要把 facts/...、history/... 当成根路径；这些都必须写成 memory/facts/...、memory/history/...。",
		"如果需要治理记忆，可以更新状态、补链接、标记冲突或取代、更新 archive 索引；第一版不要物理删除记忆。",
		"如果需要补充证据，可以用 search_raw_messages 搜索当前员工原始消息归档，再用 read_raw_messages 精读。",
		"active fact 必须有 `[[raw:msg_xxx]]` 证据；active skill 必须链接来源 fact 或 episode，并写出可执行操作规则。",
		"conflicted 记忆必须写 `## 冲突` 说明；superseded 记忆必须写 `## 取代` 说明。",
		"current.md 必须保留当前任务、已确定、待确认、短期工作痕迹和回忆线索。",
		"必须把本次评价写入 memory/history/ 下的当月 Markdown。",
	}, "\n")
}

func renderMemoryImpactReviewInput(request MemoryImpactReviewRequest) string {
	lines := []string{
		fmt.Sprintf("conversation_id: %s", request.Conversation.ID),
		fmt.Sprintf("agent_id: %s", request.AgentConfig.ID),
		fmt.Sprintf("run_id: %s", request.Run.ID),
		"recall_records:",
	}
	for _, record := range request.RecallRecords {
		lines = append(lines,
			fmt.Sprintf("- query=%q", record.Query),
			fmt.Sprintf("  created_at=%s", record.CreatedAt.UTC().Format(time.RFC3339)),
			fmt.Sprintf("  result=%q", compactLine(record.Result, 1200)),
		)
	}
	lines = append(lines, "run_messages:")
	for _, message := range request.Messages {
		text := strings.TrimSpace(messagePlainText(message))
		if text == "" {
			continue
		}
		lines = append(lines, renderMemoryAgentInputMessage(message, text))
	}
	return strings.Join(lines, "\n")
}
