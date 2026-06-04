package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"nocode_go/internal/agent"
	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/store"
	"nocode_go/internal/tools"
)

const defaultMemoryAgentKeepRecentTools = 10

// MemoryAgent 负责把旧上下文整理进员工当前头脑和 Markdown 记忆书。
type MemoryAgent interface {
	OrganizeMemory(ctx context.Context, request MemoryAgentRequest) (MemoryAgentResult, error)
}

// MemoryAgentRequest 是一次记忆整理请求。
type MemoryAgentRequest struct {
	Conversation  domain.Conversation
	AgentConfig   domain.AgentConfig
	Run           domain.Run
	Messages      []domain.Message
	WorkspacePath string
}

// MemoryAgentResult 是 Memory Agent 整理后的结果。
type MemoryAgentResult struct {
	CurrentMind string
}

// RuntimeBackedMemoryAgent 复用现有 Runtime 为员工派生一个记忆管理员 Agent。
type RuntimeBackedMemoryAgent struct {
	Runtime         *Runtime
	MemoryRootPath  string
	Model           string
	ReasoningEffort string
	MaxIterations   int
	MaxToolCalls    int
}

// MemoryAgentCompactConfig 配置模型调用前的 Memory Agent 整理。
type MemoryAgentCompactConfig struct {
	Enabled         bool
	KeepRecentTools int
}

func (c DefaultContextCompressor) memoryAgentMessages(ctx context.Context, runtime *Runtime, state *domain.AgentState, messages []domain.Message) ([]domain.Message, error) {
	if runtime == nil || runtime.MemoryAgent == nil || state == nil {
		return messages, nil
	}
	config := c.memoryAgentConfig(runtime)
	if !config.Enabled {
		return messages, nil
	}
	older, recent := splitMessagesBeforeRecentTools(ctx, messages, config.KeepRecentTools)
	if len(older) == 0 {
		return messages, nil
	}
	result, err := runtime.MemoryAgent.OrganizeMemory(ctx, MemoryAgentRequest{
		Conversation:  state.Conversation,
		AgentConfig:   state.AgentConfig,
		Run:           state.Run,
		Messages:      older,
		WorkspacePath: state.Conversation.WorkspacePath,
	})
	if err != nil {
		return nil, err
	}
	currentMind := strings.TrimSpace(result.CurrentMind)
	if currentMind == "" {
		return messages, nil
	}
	out := make([]domain.Message, 0, len(recent)+1)
	out = append(out, domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: state.Conversation.ID,
		AgentID:        state.AgentConfig.ID,
		Role:           domain.RoleUser,
		Content:        textContent("<memory>\n当前记忆：\n" + currentMind + "\n</memory>"),
		CreatedAt:      time.Now().UTC(),
	})
	out = append(out, recent...)
	return out, nil
}

// OrganizeMemory 调用员工配套的记忆管理员 Agent 整理旧上下文。
func (a RuntimeBackedMemoryAgent) OrganizeMemory(ctx context.Context, request MemoryAgentRequest) (MemoryAgentResult, error) {
	parent := a.Runtime
	if parent == nil || parent.LLM == nil {
		return MemoryAgentResult{}, nil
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
	conversation.WorkspacePath = a.memoryWorkspacePath(request)
	if err := memoryStore.CreateConversation(ctx, conversation); err != nil {
		return MemoryAgentResult{}, err
	}
	memoryConfig := a.memoryAgentConfig(request.AgentConfig)
	userMessageID := domain.NewID("msg")
	messages := []domain.Message{
		{
			ID:             userMessageID,
			ConversationID: conversation.ID,
			AgentID:        memoryConfig.ID,
			Role:           domain.RoleUser,
			Content:        textContent(renderMemoryAgentInput(request)),
			CreatedAt:      time.Now().UTC(),
		},
	}
	childRuntime := &Runtime{
		LLM:                    parent.LLM,
		Tools:                  memoryAgentToolRegistry(parent.Store, request.Conversation.ID),
		Store:                  memoryStore,
		Events:                 events.NewMemoryBus(),
		EventLog:               memoryStore,
		DefaultModel:           parent.DefaultModel,
		DefaultReasoningEffort: parent.DefaultReasoningEffort,
		ContextWindow:          parent.ContextWindow,
		Limits: Limits{
			MaxIterations: firstPositive(a.MaxIterations, 3),
			MaxToolCalls:  firstPositive(a.MaxToolCalls, 8),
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
		return MemoryAgentResult{}, err
	}
	return MemoryAgentResult{CurrentMind: strings.TrimSpace(lastAssistantText(ctx, memoryStore, conversation.ID, memoryConfig.ID, run.ID))}, nil
}

type rawMemoryMessageStore interface {
	ListRawMemoryMessages(ctx context.Context, conversationID domain.ID) ([]domain.Message, error)
}

func memoryAgentToolRegistry(rawStore any, conversationID domain.ID) tools.Registry {
	store, _ := rawStore.(rawMemoryMessageStore)
	return tools.NewStaticRegistry(
		tools.ReadTool{},
		tools.WriteTool{},
		tools.EditTool{},
		rawMemoryMessagesTool{store: store, conversationID: conversationID},
	)
}

type rawMemoryMessagesTool struct {
	store          rawMemoryMessageStore
	conversationID domain.ID
}

func (t rawMemoryMessagesTool) Spec() tools.Spec {
	return tools.Spec{
		Name:           "read_raw_messages",
		Description:    "查询当前会话 SQLite 原始消息归档，用来查证 Memory Agent 整理记忆所需的证据。",
		PermissionMode: tools.PermissionReadonly,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"agent_id": map[string]any{
					"type":        "string",
					"description": "可选，只返回指定员工 agent_id 的原始消息。",
				},
				"limit": map[string]any{
					"type":        "integer",
					"description": "可选，最多返回多少条最近消息，默认 50，最大 200。",
					"default":     50,
				},
			},
		},
	}
}

func (t rawMemoryMessagesTool) Execute(ctx context.Context, exec tools.Execution) (domain.ToolResult, error) {
	if t.store == nil {
		return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "当前 store 不支持查询原始消息归档", IsError: true}, nil
	}
	messages, err := t.store.ListRawMemoryMessages(ctx, t.conversationID)
	if err != nil {
		return domain.ToolResult{}, err
	}
	agentID := strings.TrimSpace(memoryToolStringArg(exec.Call.Arguments, "agent_id"))
	limit := memoryToolIntArg(exec.Call.Arguments, "limit", 50)
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	filtered := make([]domain.Message, 0, len(messages))
	for _, message := range messages {
		if agentID != "" && message.AgentID != agentID {
			continue
		}
		filtered = append(filtered, message)
	}
	if len(filtered) > limit {
		filtered = filtered[len(filtered)-limit:]
	}
	return domain.ToolResult{
		ToolCallID: exec.Call.ID,
		Name:       exec.Call.Name,
		Content:    renderRawMemoryMessages(filtered),
	}, nil
}

func renderRawMemoryMessages(messages []domain.Message) string {
	if len(messages) == 0 {
		return "未找到匹配的原始消息。"
	}
	lines := []string{fmt.Sprintf("原始消息归档：%d 条", len(messages))}
	for _, message := range messages {
		lines = append(lines, fmt.Sprintf("- id=%s agent_id=%s role=%s created_at=%s text=%q",
			message.ID,
			message.AgentID,
			message.Role,
			message.CreatedAt.Format(time.RFC3339),
			compactLine(messagePlainText(message), 1000),
		))
	}
	return strings.Join(lines, "\n")
}

func memoryToolStringArg(arguments map[string]any, key string) string {
	value, ok := arguments[key]
	if !ok || value == nil {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return fmt.Sprint(value)
}

func memoryToolIntArg(arguments map[string]any, key string, fallback int) int {
	value, ok := arguments[key]
	if !ok || value == nil {
		return fallback
	}
	switch typed := value.(type) {
	case int:
		return typed
	case int64:
		return int(typed)
	case float64:
		return int(typed)
	case json.Number:
		parsed, err := typed.Int64()
		if err == nil {
			return int(parsed)
		}
	case string:
		var parsed int
		if _, err := fmt.Sscanf(typed, "%d", &parsed); err == nil {
			return parsed
		}
	}
	return fallback
}

func (a RuntimeBackedMemoryAgent) memoryWorkspacePath(request MemoryAgentRequest) string {
	return AgentMemoryWorkspacePath(a.MemoryRootPath, request.Conversation.ID, request.AgentConfig.ID)
}

// AgentMemoryWorkspacePath 返回员工记忆管理员使用的会话级工作区路径。
func AgentMemoryWorkspacePath(rootPath string, conversationID domain.ID, agentID string) string {
	root := strings.TrimSpace(rootPath)
	if root == "" {
		root = defaultNocodeHomePath()
	}
	safeConversationID := safeMemoryPathSegment(string(conversationID), "conversation")
	safeAgentID := safeMemoryPathSegment(agentID, "agent")
	return filepath.Join(root, "conversations", safeConversationID, "agents", safeAgentID)
}

func defaultNocodeHomePath() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ".nocode"
	}
	return filepath.Join(home, ".nocode")
}

var unsafeMemoryPathChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func safeMemoryPathSegment(value string, fallback string) string {
	segment := unsafeMemoryPathChars.ReplaceAllString(strings.TrimSpace(value), "_")
	segment = strings.Trim(segment, "._-")
	if segment == "" {
		return fallback
	}
	return segment
}

func (c DefaultContextCompressor) memoryAgentConfig(runtime *Runtime) MemoryAgentCompactConfig {
	config := runtime.MemoryAgentCompact
	if config.KeepRecentTools <= 0 {
		config.KeepRecentTools = defaultMemoryAgentKeepRecentTools
	}
	return config
}

func (a RuntimeBackedMemoryAgent) memoryAgentConfig(employee domain.AgentConfig) domain.AgentConfig {
	agentID := strings.TrimSpace(employee.ID)
	if agentID == "" {
		agentID = "agent"
	}
	name := strings.TrimSpace(employee.Name)
	if name == "" {
		name = agentID
	}
	return domain.AgentConfig{
		ID:              agentID + "-memory-manager",
		Name:            name + "的记忆管理员",
		Description:     "负责整理该员工的 Markdown 记忆书。",
		Enabled:         true,
		SystemPrompt:    markdownMemoryAgentPrompt(),
		Toolbox:         domain.AgentToolboxConfig{Tools: []string{"read", "write", "edit", "read_raw_messages"}},
		ModelName:       firstNonEmpty(a.Model, employee.ModelName),
		ReasoningEffort: firstNonEmpty(a.ReasoningEffort, employee.ReasoningEffort),
	}
}

func lastAssistantText(ctx context.Context, store store.Store, conversationID domain.ID, agentID string, runID domain.ID) string {
	if store == nil {
		return ""
	}
	messages, err := store.ListMessages(ctx, conversationID)
	if err != nil {
		return ""
	}
	for index := len(messages) - 1; index >= 0; index-- {
		message := messages[index]
		if message.Role != domain.RoleAssistant || message.AgentID != agentID || message.RunID != runID {
			continue
		}
		return messagePlainText(message)
	}
	return ""
}

func firstPositive(values ...int) int {
	for _, value := range values {
		if value > 0 {
			return value
		}
	}
	return 0
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func splitMessagesBeforeRecentTools(ctx context.Context, messages []domain.Message, keepRecentTools int) ([]domain.Message, []domain.Message) {
	if keepRecentTools <= 0 {
		return messages, nil
	}
	toolIndexes := make([]int, 0)
	for index, message := range messages {
		if err := ctx.Err(); err != nil {
			return nil, messages
		}
		if message.Role == domain.RoleTool && message.ToolResult != nil {
			toolIndexes = append(toolIndexes, index)
		}
	}
	if len(toolIndexes) <= keepRecentTools {
		return nil, messages
	}
	cutoff := toolIndexes[len(toolIndexes)-keepRecentTools]
	return append([]domain.Message(nil), messages[:cutoff]...), append([]domain.Message(nil), messages[cutoff:]...)
}

func markdownMemoryAgentPrompt() string {
	return strings.Join([]string{
		"你是 Memory Agent，负责维护一本 Markdown 记忆书。",
		"你的职责不是聊天，也不是完成用户任务，而是整理、压缩、合并、校正和归档记忆。",
		"你只能根据输入上下文和已读取的记忆页修改记忆。没有证据的内容不能写成事实，只能写成“印象”或“不确定线索”。",
		"",
		"记忆分层：",
		"1. working：当前正在做的事情，保持最新、简短、可直接进入主 agent 上下文。",
		"2. impression：对人、项目、主题的模糊印象，是上层索引。",
		"3. topic：某类记忆的主题页，用来组织下层事实和事件。",
		"4. episode：曾经发生过的一段事情，保留时间、参与者、转折和结果。",
		"5. fact：经过理解沉淀后的事实、偏好、规则或经验。",
		"6. evidence：原始消息、工具结果或文件变更摘要。",
		"",
		"维护原则：",
		"- 上层页可以概括，但必须能链接到下层页。",
		"- 下层证据不能被上层总结替代。",
		"- 如果新信息反驳旧记忆，不要直接删除旧记忆；先标记 superseded/conflicted，并写明新证据。",
		"- 如果多条记忆属于同一范围，创建或更新更高层 topic。",
		"- 如果记忆长期无用或低重要性，先标记 dormant/archive，不要物理删除。",
		"- 每次修改必须保持 Markdown 可读、结构清晰、标题稳定。",
		"- 不要为了整洁而丢失重要证据链。",
		"",
		"工具使用规则：",
		"- Markdown 记忆书固定存放在当前记忆工作区的 memory/ 目录下。",
		"- 修改任何页面前，必须先 read 对应页面。",
		"- 如果不知道该改哪页，先 read memory/index.md。",
		"- 如果需要查证更早或更完整的原始对话证据，使用 read_raw_messages。",
		"- 如果需要新建页面，先确认 index 或相关 topic 页里没有已有合适页面。",
		"- write 用于新页面或完整重写。",
		"- edit 用于小范围修改。",
		"",
		"完成整理后，返回一段可放入员工当前头脑的 Markdown 摘要，保持简短、具体、可执行。",
	}, "\n")
}

func renderMemoryAgentInput(request MemoryAgentRequest) string {
	lines := []string{
		fmt.Sprintf("conversation_id: %s", request.Conversation.ID),
		fmt.Sprintf("agent_id: %s", request.AgentConfig.ID),
		fmt.Sprintf("run_id: %s", request.Run.ID),
		fmt.Sprintf("workspace_path: %s", request.WorkspacePath),
		"需要整理的旧上下文：",
	}
	for _, message := range request.Messages {
		text := messagePlainText(message)
		if strings.TrimSpace(text) == "" {
			continue
		}
		lines = append(lines, fmt.Sprintf("- role=%s id=%s text=%q", message.Role, message.ID, compactLine(text, 1000)))
	}
	return strings.Join(lines, "\n")
}
