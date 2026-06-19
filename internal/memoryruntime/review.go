package memoryruntime

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"nocode_go/internal/agent"
	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/memory"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
	"nocode_go/internal/tools"
)

// ReviewRecallImpact 调用员工配套的记忆管理员 Agent 评价 recall 对本次 run 的影响。
func (a RuntimeBackedMemoryAgent) ReviewRecallImpact(ctx context.Context, request memory.ImpactReviewRequest) error {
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
	conversation.WorkspacePath = memory.AgentWorkspacePath(a.MemoryRootPath, conversation.ID, request.AgentConfig.ID)
	if err := memory.EnsureGraph(ctx, conversation.WorkspacePath, time.Now().UTC()); err != nil {
		return err
	}
	if err := prepareMemoryGitRepo(ctx, conversation.WorkspacePath); err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = rollbackMemoryGitRepo(context.Background(), conversation.WorkspacePath)
		}
	}()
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
	childRuntime := &runtime.Runtime{
		LLM:                    parent.LLM,
		Tools:                  memoryImpactReviewToolRegistry(parent.Store, request.Conversation.ID, request.AgentConfig.ID, conversation.WorkspacePath),
		Store:                  memoryStore,
		Events:                 events.NewMemoryBus(),
		EventLog:               memoryStore,
		DefaultModel:           parent.DefaultModel,
		DefaultReasoningEffort: parent.DefaultReasoningEffort,
		ContextWindow:          parent.ContextWindow,
		Limits: runtime.Limits{
			MaxIterations: firstPositive(a.MaxIterations, memory.DefaultAgentMaxIterations),
			MaxToolCalls:  firstPositive(a.MaxToolCalls, memory.DefaultAgentMaxToolCalls),
			Timeout:       parent.Limits.Timeout,
		},
	}
	memoryRunnerAgent := agent.New(childRuntime, conversation, memoryConfig, messages)
	run, err := memoryRunnerAgent.Run(ctx, agent.RunInput{
		RunID:              domain.NewID("run"),
		UserMessageID:      userMessageID,
		ToolPermissionMode: runtime.ToolPermissionFullAccess,
	})
	if err != nil {
		return err
	}
	_ = memory.AppendHistory(conversation.WorkspacePath, memory.MemoryHistoryEntry{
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
	report, err := memory.ApplyMemoryGovernance(ctx, filepath.Join(conversation.WorkspacePath, "memory"), memory.MemoryGovernanceConfig{})
	if err != nil {
		return err
	}
	if len(report.Archived) > 0 {
		_ = memory.AppendHistory(conversation.WorkspacePath, memory.MemoryHistoryEntry{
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
	if err := memory.AppendValidationHistory(ctx, conversation.WorkspacePath, request.Run.ID); err != nil {
		return err
	}
	if err := fallbackCommitMemoryChanges(ctx, conversation.WorkspacePath, "兜底提交记忆评价结果"); err != nil {
		return err
	}
	committed = true
	return nil
}

func memoryImpactReviewToolRegistry(rawStore any, conversationID domain.ID, agentID string, workspacePath string) tools.Registry {
	store, _ := rawStore.(rawMemoryMessageStore)
	return tools.NewStaticRegistry(
		tools.ReadTool{},
		tools.WriteTool{},
		tools.EditTool{},
		tools.GrepTool{},
		commitMemoryChangesTool{workspacePath: workspacePath},
		rawMemoryMessagesTool{store: store, conversationID: conversationID, agentID: agentID},
		rawMemorySearchTool{store: store, conversationID: conversationID, agentID: agentID, scorer: memoryRuntimeSearchScorer(rawStore, conversationID, agentID, memory.MemoryEmbeddingSourceRawMessage)},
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
	config.Toolbox = domain.AgentToolboxConfig{Tools: []string{"read", "write", "edit", "grep", "commit_memory_changes", "search_raw_messages", "read_raw_messages"}}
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
		"active fact 必须有 raw 证据链接；active skill 必须链接来源 fact 或 episode，并写出可执行操作规则。",
		"raw 证据链接格式是 `[[raw:<message_id原文>]]`，message_id 必须逐字复制，不能把连字符改成下划线，不能改大小写，不能省略前缀。",
		"conflicted 记忆必须写 `## 冲突` 说明；superseded 记忆必须写 `## 取代` 说明。",
		"current.md 必须保留当前任务、已确定、待确认、短期工作痕迹和回忆线索。",
		"必须把本次评价写入 memory/history/ 下的当月 Markdown。",
		"只要修改了任何 memory/ 下的文件，完成写入后必须调用 commit_memory_changes，并用中文 message 简要说明本次评价和治理内容。",
	}, "\n")
}

func renderMemoryImpactReviewInput(request memory.ImpactReviewRequest) string {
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
