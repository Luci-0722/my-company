package runtime

import (
	"context"
	"fmt"
	"strings"
	"time"

	"nocode_go/internal/agent"
	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/store"
	"nocode_go/internal/tools"
)

// MemoryRecallRequest 是主 Agent 发起的一次只读回忆请求。
type MemoryRecallRequest struct {
	Conversation  domain.Conversation
	AgentConfig   domain.AgentConfig
	Query         string
	WorkspacePath string
}

// MemoryRecallResult 是 Memory Agent 返回给主 Agent 的回忆结果。
type MemoryRecallResult struct {
	Content string
}

// RecallMemoryAgent 是支持只读回忆的 Memory Agent 能力。
type RecallMemoryAgent interface {
	RecallMemory(ctx context.Context, request MemoryRecallRequest) (MemoryRecallResult, error)
}

// RecallTool 让主 Agent 按自然语言 query 请求 Memory Agent 回忆相关记忆。
type RecallTool struct {
	Runtime *Runtime
}

func (t RecallTool) Spec() tools.Spec {
	return tools.Spec{
		Name:           "recall",
		Description:    "向该员工的记忆管理员发起只读回忆请求，按 query 找回相关长期记忆、节点和证据。",
		PermissionMode: tools.PermissionReadonly,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": map[string]any{
					"type":        "string",
					"description": "想回忆的问题或线索。",
				},
			},
			"required":             []string{"query"},
			"additionalProperties": false,
		},
	}
}

func (t RecallTool) Execute(ctx context.Context, exec tools.Execution) (domain.ToolResult, error) {
	query := strings.TrimSpace(recallStringArg(exec.Call.Arguments, "query"))
	if query == "" {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "缺少 query。", IsError: true}, nil
	}
	if t.Runtime == nil || t.Runtime.MemoryAgent == nil {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "当前员工没有可用的记忆管理员。", IsError: true}, nil
	}
	recaller, ok := t.Runtime.MemoryAgent.(RecallMemoryAgent)
	if !ok {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "当前记忆管理员不支持 recall。", IsError: true}, nil
	}
	result, err := recaller.RecallMemory(ctx, MemoryRecallRequest{
		Conversation:  exec.Conversation,
		AgentConfig:   exec.AgentConfig,
		Query:         query,
		WorkspacePath: exec.WorkspacePath,
	})
	if err != nil {
		return domain.ToolResult{}, err
	}
	content := strings.TrimSpace(result.Content)
	if content == "" {
		content = "没有回忆到相关记忆。"
	}
	t.Runtime.appendMemoryRecallRecord(exec.RunID, MemoryRecallRecord{
		Query:     query,
		Result:    content,
		CreatedAt: time.Now().UTC(),
	})
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: content}, nil
}

func recallStringArg(arguments map[string]any, key string) string {
	value, ok := arguments[key]
	if !ok || value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return fmt.Sprint(value)
}

// RecallMemory 调用员工配套的记忆管理员 Agent 只读回忆长期记忆。
func (a RuntimeBackedMemoryAgent) RecallMemory(ctx context.Context, request MemoryRecallRequest) (MemoryRecallResult, error) {
	parent := a.Runtime
	if parent == nil || parent.LLM == nil {
		return MemoryRecallResult{}, nil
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
		return MemoryRecallResult{}, err
	}
	if err := memoryStore.CreateConversation(ctx, conversation); err != nil {
		return MemoryRecallResult{}, err
	}
	memoryConfig := a.memoryRecallAgentConfig(request.AgentConfig)
	userMessageID := domain.NewID("msg")
	messages := []domain.Message{{
		ID:             userMessageID,
		ConversationID: conversation.ID,
		AgentID:        memoryConfig.ID,
		Role:           domain.RoleUser,
		Content:        textContent(renderMemoryRecallInput(request)),
		CreatedAt:      time.Now().UTC(),
	}}
	childRuntime := &Runtime{
		LLM:                    parent.LLM,
		Tools:                  memoryRecallToolRegistry(parent.Store, request.Conversation.ID, request.AgentConfig.ID),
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
		return MemoryRecallResult{}, err
	}
	content := strings.TrimSpace(lastAssistantText(ctx, memoryStore, conversation.ID, memoryConfig.ID, run.ID))
	_ = appendMemoryHistory(conversation.WorkspacePath, MemoryHistoryEntry{
		Time:    time.Now().UTC(),
		Kind:    "recall",
		RunID:   string(run.ID),
		Summary: "Memory Agent 执行只读回忆",
		Details: []string{
			"query：" + request.Query,
		},
		Nodes: []string{"current.md", "index.md"},
	})
	return MemoryRecallResult{Content: content}, nil
}

func memoryRecallToolRegistry(rawStore any, conversationID domain.ID, agentID string) tools.Registry {
	store, _ := rawStore.(rawMemoryMessageStore)
	return tools.NewStaticRegistry(
		tools.ReadTool{},
		tools.GrepTool{},
		MemorySearchTool{Scorer: environmentMemorySearchScorer()},
		rawMemoryMessagesTool{store: store, conversationID: conversationID, agentID: agentID},
		rawMemorySearchTool{store: store, conversationID: conversationID, agentID: agentID, scorer: environmentMemorySearchScorer()},
	)
}

func (a RuntimeBackedMemoryAgent) memoryRecallAgentConfig(employee domain.AgentConfig) domain.AgentConfig {
	config := a.memoryAgentConfig(employee)
	config.ID = strings.TrimSpace(employee.ID) + "-memory-recaller"
	if strings.TrimSpace(employee.ID) == "" {
		config.ID = "agent-memory-recaller"
	}
	config.Name = firstNonEmpty(employee.Name, employee.ID, "员工") + "的记忆回忆员"
	config.Description = "负责只读回忆该员工的 Markdown 记忆图。"
	config.SystemPrompt = markdownMemoryRecallPrompt()
	config.Toolbox = domain.AgentToolboxConfig{Tools: []string{"read", "grep", "search_memory", "search_raw_messages", "read_raw_messages"}}
	return config
}

func markdownMemoryRecallPrompt() string {
	return strings.Join([]string{
		"你是 Memory Agent 的只读回忆模式，负责根据 query 从 Markdown 记忆图中找回相关上下文。",
		"你不能修改记忆书，不能调用 write 或 edit。",
		"所有 read 和 grep 的文件路径都必须以 memory/ 开头，例如 memory/current.md、memory/facts/user-preferences.md。",
		"不要 read 当前记忆工作区根目录，不要把 facts/...、history/... 当成根路径；这些都必须写成 memory/facts/...、memory/history/...。",
		"优先 read memory/current.md 和 memory/index.md，再用 search_memory 搜索相关节点，必要时用 grep 补充查找。",
		"如果 Markdown 记忆图缺少线索，可以用 search_raw_messages 搜索当前员工的原始消息归档，再用 read_raw_messages 精读命中的 message_id。",
		"如果需要核验证据，使用 read_raw_messages 并传入 Markdown 中的 [[raw:msg_xxx]] 对应 message_ids。",
		"返回必须是简短 Markdown，并包含以下小标题：",
		"## 回忆结果",
		"## 相关节点",
		"## 证据",
		"## 不确定",
	}, "\n")
}

func renderMemoryRecallInput(request MemoryRecallRequest) string {
	return strings.Join([]string{
		fmt.Sprintf("conversation_id: %s", request.Conversation.ID),
		fmt.Sprintf("agent_id: %s", request.AgentConfig.ID),
		fmt.Sprintf("workspace_path: %s", request.WorkspacePath),
		"recall_query:",
		request.Query,
	}, "\n")
}
