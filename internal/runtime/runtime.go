package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/llm"
	"nocode_go/internal/permissions"
	"nocode_go/internal/resources"
	"nocode_go/internal/store"
	"nocode_go/internal/tools"
)

// Limits 约束一次 agent run。数值为 0 时表示不限制。
type Limits struct {
	// MaxIterations 是一次 run 中允许的最大 LLM 轮次；0 表示不限制。
	MaxIterations int
	// MaxToolCalls 是一次 run 中允许的最大工具执行次数；0 表示不限制。
	MaxToolCalls int
	// Timeout 是一次 run 的总墙钟时间预算；0 表示不限制。
	Timeout time.Duration
	// MaxModelRetries 是单次模型调用失败后的最大重试次数。
	MaxModelRetries int
}

// RunInput 标识一次 run 使用的用户消息和模型设置。
type RunInput struct {
	// RunID 是本次 run 的外部可见 ID；为空时 runtime 自动生成。
	RunID domain.ID `json:"runId"`
	// ConversationID 标识正在执行的会话。
	ConversationID domain.ID `json:"conversationId"`
	// MessageID 标识启动本次 run 的用户消息。
	MessageID domain.ID `json:"messageId"`
	// ModelName 覆盖或确认本次 run 使用的模型。
	ModelName string `json:"modelName"`
	// ReasoningEffort 承载供应商相关的推理强度偏好。
	ReasoningEffort string `json:"reasoningEffort"`
	// ToolPermissionMode 控制本次 run 的工具授权策略。
	ToolPermissionMode string `json:"toolPermissionMode"`
}

// Runtime 协调 agent loop 及其适配器依赖。
type Runtime struct {
	// LLM 负责流式输出模型结果。
	LLM llm.Client
	// Tools 负责解析并执行 runtime 工具。
	Tools tools.Registry
	// Store 持久化会话、消息和 run。
	Store store.Store
	// Events 发布实时运行时事件。
	Events events.Publisher
	// EventLog 持久化并回放 run 事件。
	EventLog events.ReplayStore
	// Limits 配置 loop 终止条件和安全边界。
	Limits Limits
	// DefaultModel 是会话未指定模型时使用的模型。
	DefaultModel string
	// ContextWindow 是 token 使用量事件中的上下文窗口大小。
	ContextWindow int64
	// Permissions 决定高风险工具调用是否允许执行。
	Permissions permissions.Service
	// Outbound 在 assistant 完成后把消息投递到外部通道。
	Outbound AssistantOutbound
	// UserInputs 保存运行中追加、等待安全点插入的用户输入。
	UserInputs UserInputBuffer
	// Microcompact 配置模型调用前的工具结果裁剪。
	Microcompact         MicrocompactConfig
	microcompactDisabled bool
	// AutoCompact 配置模型调用前的自动摘要压缩。
	AutoCompact         AutoCompactConfig
	autoCompactFailures int
}

// AssistantOutbound 接收最终 assistant 消息的外部投递通知。
type AssistantOutbound interface {
	DeliverAssistantMessage(ctx context.Context, conversationID domain.ID, messageID domain.ID, text string) error
}

type modelTurn struct {
	Text      string
	Thinking  string
	ToolCalls []domain.ToolCall
}

type toolExecutionResult struct {
	Call   domain.ToolCall
	Result domain.ToolResult
}

type toolRunCoordinator struct {
	mu                 sync.Mutex
	pendingPermissions int
}

type messageReplacer interface {
	ReplaceMessages(ctx context.Context, conversationID domain.ID, messages []domain.Message) error
}

const delegateToolName = "delegate_agent"

const (
	// ToolPermissionDefault 表示高风险工具需要人工审批。
	ToolPermissionDefault = "default"
	// ToolPermissionFullAccess 表示本次 run 自动允许高风险工具。
	ToolPermissionFullAccess = "full_access"
)

var (
	// ErrMissingDependency 表示 runtime 缺少必要适配器。
	ErrMissingDependency = errors.New("missing runtime dependency")
	// ErrMaxIterations 表示 agent loop 达到最大轮次限制。
	ErrMaxIterations = errors.New("max iterations reached")
	// ErrMaxToolCalls 表示 agent loop 达到最大工具调用限制。
	ErrMaxToolCalls = errors.New("max tool calls reached")
)

// Run 从一条用户消息开始执行一次 agent run，直到进入终态。
func (r *Runtime) Run(ctx context.Context, input RunInput) (domain.Run, error) {
	limits := r.limits()
	if limits.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, limits.Timeout)
		defer cancel()
	}

	state, err := r.loadState(ctx, input)
	if err != nil {
		return domain.Run{}, err
	}
	if err := r.startRun(ctx, state); err != nil {
		return state.Run, err
	}

	for state.Iteration = 0; limits.MaxIterations <= 0 || state.Iteration < limits.MaxIterations; state.Iteration++ {
		turn, err := r.runModelTurn(ctx, state)
		if err != nil {
			if isContextCancelled(err) {
				return state.Run, r.cancelRun(context.Background(), state, err)
			}
			return state.Run, r.failRun(ctx, state, err)
		}
		if len(turn.ToolCalls) == 0 {
			if err := r.persistCompletedAssistantTurn(ctx, state, turn); err != nil {
				return state.Run, err
			}
			if appended, err := r.appendPendingUserInputs(ctx, state); err != nil {
				return state.Run, r.failRun(ctx, state, err)
			} else if appended > 0 {
				continue
			}
			if err := r.finishRun(ctx, state); err != nil {
				return state.Run, err
			}
			return state.Run, nil
		}
		if err := r.persistAssistantTurn(ctx, state, turn); err != nil {
			return state.Run, r.failRun(ctx, state, err)
		}
		if err := r.runTools(ctx, state, turn.ToolCalls); err != nil {
			if isContextCancelled(err) {
				return state.Run, r.cancelRun(context.Background(), state, err)
			}
			return state.Run, r.failRun(ctx, state, err)
		}
		if _, err := r.appendPendingUserInputs(ctx, state); err != nil {
			return state.Run, r.failRun(ctx, state, err)
		}
	}

	return state.Run, r.failRun(ctx, state, ErrMaxIterations)
}

func (r *Runtime) loadState(ctx context.Context, input RunInput) (*domain.AgentState, error) {
	if r.Store == nil || r.LLM == nil {
		return nil, ErrMissingDependency
	}
	conversation, err := r.Store.GetConversation(ctx, input.ConversationID)
	if err != nil {
		return nil, err
	}
	if input.ModelName != "" {
		conversation.ModelName = input.ModelName
	}
	if input.ReasoningEffort != "" {
		conversation.ReasoningEffort = input.ReasoningEffort
	}
	messages, err := r.Store.ListMessages(ctx, input.ConversationID)
	if err != nil {
		return nil, err
	}
	if repairedMessages, repaired := repairIncompleteToolResults(conversation.ID, messages); repaired {
		messages = repairedMessages
		if replacer, ok := r.Store.(messageReplacer); ok {
			if err := replacer.ReplaceMessages(ctx, conversation.ID, messages); err != nil {
				return nil, err
			}
		}
	}
	run := domain.Run{
		ID:             input.RunID,
		ConversationID: input.ConversationID,
		UserMessageID:  input.MessageID,
		Status:         domain.RunQueued,
		CreatedAt:      time.Now().UTC(),
	}
	if run.ID == "" {
		run.ID = domain.NewID("run")
	}
	if err := r.Store.CreateRun(ctx, run); err != nil {
		return nil, err
	}
	return &domain.AgentState{
		Conversation:       conversation,
		Run:                run,
		Messages:           messages,
		ToolPermissionMode: normalizeToolPermissionMode(input.ToolPermissionMode),
	}, nil
}

func (r *Runtime) startRun(ctx context.Context, state *domain.AgentState) error {
	now := time.Now().UTC()
	state.Run.Status = domain.RunRunning
	state.Run.StartedAt = now
	if err := r.Store.UpdateRun(ctx, state.Run); err != nil {
		return err
	}
	return r.publish(ctx, domain.EventRunStarted, state.Run.ID, map[string]any{
		"runId": state.Run.ID,
	})
}

func (r *Runtime) runModelTurn(ctx context.Context, state *domain.AgentState) (modelTurn, error) {
	maxRetries := r.limits().MaxModelRetries
	var lastErr error
	for attempt := 1; attempt <= maxRetries+1; attempt++ {
		turn, err := r.runModelTurnOnce(ctx, state)
		if err == nil || isContextCancelled(err) || attempt > maxRetries {
			return turn, err
		}
		lastErr = err
		delay := time.Duration(attempt) * 250 * time.Millisecond
		if publishErr := r.publish(ctx, domain.EventRunRetrying, state.Run.ID, map[string]any{
			"message":    err.Error(),
			"attempt":    attempt,
			"maxRetries": maxRetries,
			"delay":      delay.Milliseconds(),
		}); publishErr != nil {
			return modelTurn{}, publishErr
		}
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return modelTurn{}, ctx.Err()
		case <-timer.C:
		}
	}
	return modelTurn{}, lastErr
}

func (r *Runtime) runModelTurnOnce(ctx context.Context, state *domain.AgentState) (modelTurn, error) {
	messages, err := r.modelMessages(ctx, state)
	if err != nil {
		return modelTurn{}, err
	}
	stream, err := r.LLM.Stream(ctx, llm.Request{
		Model:    r.modelName(state),
		Messages: messages,
		Tools:    r.toolSpecs(),
	})
	if err != nil {
		return modelTurn{}, err
	}
	defer stream.Close()

	var text strings.Builder
	var thinking strings.Builder
	var toolCalls []domain.ToolCall
	for {
		chunk, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return modelTurn{}, err
		}
		if len(chunk.Usage) > 0 {
			if err := r.publish(ctx, domain.EventRuntimeTokenUsage, state.Run.ID, map[string]any{
				"payload": r.tokenUsagePayload(chunk.Usage),
			}); err != nil {
				return modelTurn{}, err
			}
		}
		switch chunk.Type {
		case llm.ChunkText:
			if chunk.Text == "" {
				continue
			}
			text.WriteString(chunk.Text)
			if err := r.publish(ctx, domain.EventAssistantDelta, state.Run.ID, map[string]any{
				"text": chunk.Text,
			}); err != nil {
				return modelTurn{}, err
			}
		case llm.ChunkThinking:
			if chunk.Text == "" {
				continue
			}
			thinking.WriteString(chunk.Text)
			if err := r.publish(ctx, domain.EventAssistantThinking, state.Run.ID, map[string]any{
				"text": chunk.Text,
			}); err != nil {
				return modelTurn{}, err
			}
		case llm.ChunkToolCall:
			if chunk.ToolCall != nil {
				toolCalls = append(toolCalls, *chunk.ToolCall)
			}
		case llm.ChunkDone:
			return modelTurn{Text: text.String(), Thinking: thinking.String(), ToolCalls: toolCalls}, nil
		}
	}
	return modelTurn{Text: text.String(), Thinking: thinking.String(), ToolCalls: toolCalls}, nil
}

func (r *Runtime) tokenUsagePayload(usage map[string]int64) map[string]any {
	input := firstUsageValue(usage, "input_tokens", "prompt_tokens")
	output := firstUsageValue(usage, "output_tokens", "completion_tokens")
	cacheRead := firstUsageValue(usage, "cache_read_input_tokens", "cached_tokens")
	contextWindow := r.ContextWindow
	if contextWindow <= 0 {
		contextWindow = 128000
	}
	used := input + output
	tokensLeft := contextWindow - used
	if tokensLeft < 0 {
		tokensLeft = 0
	}
	percent := int64(0)
	if contextWindow > 0 {
		percent = tokensLeft * 100 / contextWindow
	}
	return map[string]any{
		"type":                    "token_usage",
		"input_tokens":            input,
		"output_tokens":           output,
		"cache_read_input_tokens": cacheRead,
		"context_window":          contextWindow,
		"tokens_left":             tokensLeft,
		"tokens_left_percent":     percent,
	}
}

func firstUsageValue(usage map[string]int64, keys ...string) int64 {
	for _, key := range keys {
		if value, ok := usage[key]; ok {
			return value
		}
	}
	return 0
}

func (r *Runtime) modelMessages(ctx context.Context, state *domain.AgentState) ([]domain.Message, error) {
	baseMessages, err := r.autoCompactMessages(ctx, state, state.Messages)
	if err != nil {
		return nil, err
	}
	baseMessages = r.microcompactMessages(baseMessages)
	systemText := rootAgentPrompt(state.Conversation)
	if listing := agentListing(state.Conversation.WorkspacePath); listing != "" {
		if systemText != "" {
			systemText += "\n\n"
		}
		systemText += listing
	}
	if listing := skillListing(state.Conversation.WorkspacePath); listing != "" {
		if systemText != "" {
			systemText += "\n\n"
		}
		systemText += listing
	}
	if systemText == "" {
		return baseMessages, nil
	}
	messages := make([]domain.Message, 0, len(baseMessages)+1)
	messages = append(messages, domain.Message{
		ID:             "system-skills",
		ConversationID: state.Conversation.ID,
		Role:           domain.RoleSystem,
		Content:        textContent(systemText),
		CreatedAt:      time.Now().UTC(),
	})
	messages = append(messages, baseMessages...)
	return messages, nil
}

func repairIncompleteToolResults(conversationID domain.ID, messages []domain.Message) ([]domain.Message, bool) {
	repaired := false
	out := make([]domain.Message, 0, len(messages))
	for i := 0; i < len(messages); {
		message := messages[i]
		out = append(out, message)
		i++
		if message.Role != domain.RoleAssistant || len(message.ToolCalls) == 0 {
			continue
		}

		expected := make(map[domain.ID]domain.ToolCall, len(message.ToolCalls))
		seen := make(map[domain.ID]bool, len(message.ToolCalls))
		for _, call := range message.ToolCalls {
			expected[call.ID] = call
		}
		for i < len(messages) && messages[i].Role == domain.RoleTool {
			toolMessage := messages[i]
			out = append(out, toolMessage)
			i++
			if toolMessage.ToolResult == nil {
				continue
			}
			if _, ok := expected[toolMessage.ToolResult.ToolCallID]; ok {
				seen[toolMessage.ToolResult.ToolCallID] = true
			}
		}
		for _, call := range message.ToolCalls {
			if seen[call.ID] {
				continue
			}
			repaired = true
			result := domain.ToolResult{
				ToolCallID: call.ID,
				Name:       call.Name,
				Content:    "工具调用因上次运行中断没有结果，已自动补齐为取消结果。",
				IsError:    true,
			}
			out = append(out, domain.Message{
				ID:             domain.NewID("msg"),
				ConversationID: conversationID,
				Role:           domain.RoleTool,
				Content:        textContent(result.Content),
				ToolResult:     &result,
				RunID:          message.RunID,
				CreatedAt:      time.Now().UTC(),
			})
		}
	}
	if !repaired {
		return messages, false
	}
	return out, true
}

func rootAgentPrompt(conversation domain.Conversation) string {
	if conversation.AgentType == "" || conversation.AgentType == "main" {
		return buildMainSystemPrompt(conversation.WorkspacePath)
	}
	definition, ok := resources.FindAgentDefinition(conversation.WorkspacePath, conversation.AgentType)
	if !ok {
		return ""
	}
	return strings.TrimSpace(definition.Prompt)
}

func agentListing(workspacePath string) string {
	definitions, err := resources.DiscoverAgentDefinitions(workspacePath)
	if err != nil || len(definitions) == 0 {
		return ""
	}
	lines := make([]string, 0, len(definitions))
	total := 0
	for _, definition := range definitions {
		description := strings.TrimSpace(definition.Description)
		if description == "" {
			description = definition.ID
		}
		line := "- " + definition.ID + ": " + description
		lines = append(lines, line)
		total += len(line)
	}
	if len(lines) == 0 {
		return ""
	}
	return "The following subagents are available. When delegating with delegate_agent, choose an exact agent_type from this list and provide a concrete task.\n\n" + strings.Join(lines, "\n")
}

func skillListing(workspacePath string) string {
	entries, err := resources.DiscoverSkillEntries(workspacePath)
	if err != nil {
		return ""
	}
	skills := resources.ToolSkills(entries)
	if len(skills) == 0 {
		return ""
	}
	const maxDescriptionChars = 250
	const budgetChars = 128000 / 100 * 3
	lines := make([]string, 0, len(skills))
	total := 0
	for _, skill := range skills {
		description := skill.Description
		if description == "" {
			description = skill.Name
		}
		if len(description) > maxDescriptionChars {
			description = description[:maxDescriptionChars] + "..."
		}
		line := "- " + skill.Name + ": " + description
		if skill.WhenToUse != "" {
			when := skill.WhenToUse
			if len(when) > 100 {
				when = when[:100]
			}
			line += " — " + when
		}
		if total+len(line) > budgetChars {
			break
		}
		lines = append(lines, line)
		total += len(line)
	}
	if len(lines) == 0 {
		return ""
	}
	return "The following skills are available. When a user uses /<skill-name> or when you judge a skill is relevant, use the invoke_skill tool to load and apply it.\n\n" + strings.Join(lines, "\n")
}

func (r *Runtime) completeRun(ctx context.Context, state *domain.AgentState, turn modelTurn) error {
	if err := r.persistCompletedAssistantTurn(ctx, state, turn); err != nil {
		return err
	}
	return r.finishRun(ctx, state)
}

func (r *Runtime) persistCompletedAssistantTurn(ctx context.Context, state *domain.AgentState, turn modelTurn) error {
	message := domain.Message{
		ID:               domain.NewID("msg"),
		ConversationID:   state.Conversation.ID,
		Role:             domain.RoleAssistant,
		Content:          textContent(turn.Text),
		ReasoningContent: turn.Thinking,
		RunID:            state.Run.ID,
		CreatedAt:        time.Now().UTC(),
	}
	if err := r.Store.AddMessage(ctx, message); err != nil {
		return r.failRun(ctx, state, err)
	}
	state.Messages = append(state.Messages, message)
	if err := r.publish(ctx, domain.EventAssistantCompleted, state.Run.ID, map[string]any{
		"messageId": message.ID,
	}); err != nil {
		return r.failRun(ctx, state, err)
	}
	if r.Outbound != nil && strings.TrimSpace(turn.Text) != "" {
		_ = r.Outbound.DeliverAssistantMessage(ctx, state.Conversation.ID, message.ID, turn.Text)
	}
	return nil
}

func (r *Runtime) finishRun(ctx context.Context, state *domain.AgentState) error {
	now := time.Now().UTC()
	state.Run.Status = domain.RunCompleted
	state.Run.FinishedAt = now
	if err := r.Store.UpdateRun(ctx, state.Run); err != nil {
		return err
	}
	return r.publish(ctx, domain.EventRunCompleted, state.Run.ID, map[string]any{
		"runId": state.Run.ID,
	})
}

func (r *Runtime) appendPendingUserInputs(ctx context.Context, state *domain.AgentState) (int, error) {
	if r.UserInputs == nil {
		return 0, nil
	}
	messages := r.UserInputs.Drain(state.Conversation.ID)
	for _, message := range messages {
		if err := r.Store.AddMessage(ctx, message); err != nil {
			return 0, err
		}
		state.Messages = append(state.Messages, message)
	}
	return len(messages), nil
}

func (r *Runtime) persistAssistantTurn(ctx context.Context, state *domain.AgentState, turn modelTurn) error {
	message := domain.Message{
		ID:               domain.NewID("msg"),
		ConversationID:   state.Conversation.ID,
		Role:             domain.RoleAssistant,
		Content:          textContent(turn.Text),
		ReasoningContent: turn.Thinking,
		ToolCalls:        turn.ToolCalls,
		RunID:            state.Run.ID,
		CreatedAt:        time.Now().UTC(),
	}
	if err := r.Store.AddMessage(ctx, message); err != nil {
		return err
	}
	state.Messages = append(state.Messages, message)
	return nil
}

func (r *Runtime) runTools(ctx context.Context, state *domain.AgentState, calls []domain.ToolCall) error {
	if len(calls) == 0 {
		return nil
	}
	if maxToolCalls := r.limits().MaxToolCalls; maxToolCalls > 0 && state.ToolCalls+len(calls) > maxToolCalls {
		return ErrMaxToolCalls
	}
	state.ToolCalls += len(calls)
	for _, call := range calls {
		if err := r.publish(durableContext(ctx), domain.EventToolStarted, state.Run.ID, map[string]any{
			"toolCallId": call.ID,
			"name":       call.Name,
			"arguments":  call.Arguments,
		}); err != nil {
			return err
		}
	}

	results := make([]toolExecutionResult, len(calls))
	if err := ctx.Err(); err != nil {
		for index, call := range calls {
			results[index] = toolExecutionResult{
				Call:   call,
				Result: toolError(call, err.Error()),
			}
		}
	} else {
		var wg sync.WaitGroup
		coordinator := &toolRunCoordinator{}
		for index, call := range calls {
			wg.Add(1)
			go func(index int, call domain.ToolCall) {
				defer wg.Done()
				results[index] = toolExecutionResult{
					Call:   call,
					Result: r.executeTool(ctx, state, coordinator, call),
				}
			}(index, call)
		}
		wg.Wait()
	}
	cancelErr := ctx.Err()

	for _, item := range results {
		result := item.Result
		if result.ToolCallID == "" {
			result = toolError(item.Call, "工具调用未返回结果")
		}
		message := domain.Message{
			ID:             domain.NewID("msg"),
			ConversationID: state.Conversation.ID,
			Role:           domain.RoleTool,
			Content:        textContent(result.Content),
			ToolResult:     &result,
			RunID:          state.Run.ID,
			CreatedAt:      time.Now().UTC(),
		}
		if err := r.Store.AddMessage(durableContext(ctx), message); err != nil {
			return err
		}
		state.Messages = append(state.Messages, message)

		eventType := domain.EventToolCompleted
		if result.IsError {
			eventType = domain.EventToolFailed
			if isContextCancelled(cancelErr) {
				eventType = domain.EventToolCancelled
			}
		}
		if err := r.publish(durableContext(ctx), eventType, state.Run.ID, map[string]any{
			"toolCallId": result.ToolCallID,
			"name":       result.Name,
			"content":    result.Content,
			"isError":    result.IsError,
		}); err != nil {
			return err
		}
		if !result.IsError && item.Call.Name == "write_file" {
			if err := r.publish(durableContext(ctx), domain.EventFileChanged, state.Run.ID, fileChangePayload(state.Run.ID, item.Call, result)); err != nil {
				return err
			}
		}
	}
	if cancelErr != nil {
		return cancelErr
	}
	return nil
}

func durableContext(ctx context.Context) context.Context {
	if ctx != nil && ctx.Err() == nil {
		return ctx
	}
	return context.Background()
}

func (r *Runtime) executeTool(ctx context.Context, state *domain.AgentState, coordinator *toolRunCoordinator, call domain.ToolCall) domain.ToolResult {
	if call.Name == delegateToolName {
		return r.executeDelegateAgent(ctx, state, call)
	}
	if r.Tools == nil {
		return toolError(call, "没有可用的工具注册表")
	}
	tool, ok := r.Tools.Get(call.Name)
	if !ok {
		return toolError(call, fmt.Sprintf("工具 %q 未注册", call.Name))
	}
	spec := tool.Spec()
	if spec.PermissionMode == tools.PermissionAsk && state.ToolPermissionMode != ToolPermissionFullAccess {
		decision, err := r.decideTool(ctx, state, coordinator, call, spec)
		if err != nil {
			return toolError(call, err.Error())
		}
		if !decision.Allowed {
			reason := decision.Reason
			if reason == "" {
				reason = "工具调用未被授权"
			}
			return toolError(call, reason)
		}
	}
	exec, err := r.toolExecution(ctx, state, call)
	if err != nil {
		return toolError(call, err.Error())
	}
	result, err := tool.Execute(ctx, exec)
	if err != nil {
		return toolError(call, err.Error())
	}
	return result
}

func (r *Runtime) toolExecution(ctx context.Context, state *domain.AgentState, call domain.ToolCall) (tools.Execution, error) {
	settings := domain.DefaultSettings()
	if r.Store != nil {
		loaded, err := r.Store.GetSettings(ctx)
		if err != nil {
			return tools.Execution{}, fmt.Errorf("读取设置失败: %w", err)
		}
		settings = loaded
	}
	return tools.Execution{
		Call:          call,
		WorkspacePath: state.Conversation.WorkspacePath,
		RunID:         state.Run.ID,
		Proxy:         settings.Proxy,
	}, nil
}

func normalizeToolPermissionMode(mode string) string {
	switch strings.TrimSpace(mode) {
	case ToolPermissionFullAccess:
		return ToolPermissionFullAccess
	default:
		return ToolPermissionDefault
	}
}

func (r *Runtime) executeDelegateAgent(ctx context.Context, state *domain.AgentState, call domain.ToolCall) domain.ToolResult {
	agentType := strings.TrimSpace(stringMapArg(call.Arguments, "agent_type", "agentType", "type"))
	task := strings.TrimSpace(stringMapArg(call.Arguments, "task", "prompt", "input"))
	if agentType == "" {
		return toolError(call, "agent_type is required")
	}
	if task == "" {
		return toolError(call, "task is required")
	}
	definition, ok := resources.FindAgentDefinition(state.Conversation.WorkspacePath, agentType)
	if !ok {
		return toolError(call, fmt.Sprintf("unknown agent type: %s", agentType))
	}
	subagentID := string(call.ID)
	if subagentID == "" {
		subagentID = string(domain.NewID("subagent"))
	}
	basePayload := map[string]any{
		"parent_tool_call_id": call.ID,
		"subagent_id":         subagentID,
		"subagent_type":       agentType,
		"thread_id":           subagentID,
	}
	startPayload := clonePayload(basePayload)
	startPayload["task"] = task
	if err := r.publish(ctx, domain.EventSubagentStarted, state.Run.ID, map[string]any{"payload": startPayload}); err != nil {
		return toolError(call, err.Error())
	}
	summary, err := r.runSubagentLoop(ctx, state, basePayload, definition, task)
	if err != nil {
		cancelPayload := clonePayload(basePayload)
		cancelPayload["summary"] = err.Error()
		_ = r.publish(ctx, domain.EventSubagentCancelled, state.Run.ID, map[string]any{"payload": cancelPayload})
		return toolError(call, err.Error())
	}
	donePayload := clonePayload(basePayload)
	donePayload["summary"] = summary
	if err := r.publish(ctx, domain.EventSubagentCompleted, state.Run.ID, map[string]any{"payload": donePayload}); err != nil {
		return toolError(call, err.Error())
	}
	return domain.ToolResult{
		ToolCallID: call.ID,
		Name:       call.Name,
		Content:    summary,
	}
}

func (r *Runtime) runSubagentLoop(ctx context.Context, state *domain.AgentState, basePayload map[string]any, definition resources.AgentDefinition, task string) (string, error) {
	messages := []domain.Message{
		{
			ID:             "subagent-system",
			ConversationID: state.Conversation.ID,
			Role:           domain.RoleSystem,
			Content:        textContent(definition.Prompt),
			CreatedAt:      time.Now().UTC(),
		},
		{
			ID:             "subagent-task",
			ConversationID: state.Conversation.ID,
			Role:           domain.RoleUser,
			Content:        textContent(task),
			CreatedAt:      time.Now().UTC(),
		},
	}
	var summary strings.Builder
	limits := r.limits()
	for iteration := 0; limits.MaxIterations <= 0 || iteration < limits.MaxIterations; iteration++ {
		turn, err := r.runSubagentModelTurn(ctx, state, basePayload, definition, messages)
		if err != nil {
			return "", err
		}
		if turn.Text != "" {
			summary.WriteString(turn.Text)
		}
		assistantMessage := domain.Message{
			ID:               domain.NewID("msg"),
			ConversationID:   state.Conversation.ID,
			Role:             domain.RoleAssistant,
			Content:          textContent(turn.Text),
			ReasoningContent: turn.Thinking,
			ToolCalls:        turn.ToolCalls,
			RunID:            state.Run.ID,
			CreatedAt:        time.Now().UTC(),
		}
		messages = append(messages, assistantMessage)
		if len(turn.ToolCalls) == 0 {
			return summary.String(), nil
		}
		for _, subCall := range turn.ToolCalls {
			result, err := r.runSubagentTool(ctx, state, basePayload, definition, subCall)
			if err != nil {
				return "", err
			}
			messages = append(messages, domain.Message{
				ID:             domain.NewID("msg"),
				ConversationID: state.Conversation.ID,
				Role:           domain.RoleTool,
				Content:        textContent(result.Content),
				ToolResult:     &result,
				RunID:          state.Run.ID,
				CreatedAt:      time.Now().UTC(),
			})
		}
	}
	return "", ErrMaxIterations
}

func (r *Runtime) runSubagentModelTurn(ctx context.Context, state *domain.AgentState, basePayload map[string]any, definition resources.AgentDefinition, messages []domain.Message) (modelTurn, error) {
	stream, err := r.LLM.Stream(ctx, llm.Request{
		Model:    r.modelName(state),
		Messages: messages,
		Tools:    r.subagentToolSpecs(definition),
	})
	if err != nil {
		return modelTurn{}, err
	}
	defer stream.Close()

	var output strings.Builder
	var thinking strings.Builder
	var toolCalls []domain.ToolCall
	for {
		chunk, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return modelTurn{}, err
		}
		switch chunk.Type {
		case llm.ChunkText:
			if chunk.Text == "" {
				continue
			}
			output.WriteString(chunk.Text)
			payload := clonePayload(basePayload)
			payload["text"] = chunk.Text
			if err := r.publish(ctx, domain.EventSubagentDelta, state.Run.ID, map[string]any{"payload": payload}); err != nil {
				return modelTurn{}, err
			}
		case llm.ChunkThinking:
			if chunk.Text == "" {
				continue
			}
			thinking.WriteString(chunk.Text)
			payload := clonePayload(basePayload)
			payload["text"] = chunk.Text
			if err := r.publish(ctx, domain.EventSubagentThinking, state.Run.ID, map[string]any{"payload": payload}); err != nil {
				return modelTurn{}, err
			}
		case llm.ChunkToolCall:
			if chunk.ToolCall != nil {
				toolCalls = append(toolCalls, *chunk.ToolCall)
			}
		case llm.ChunkDone:
			return modelTurn{Text: output.String(), Thinking: thinking.String(), ToolCalls: toolCalls}, nil
		}
	}
	return modelTurn{Text: output.String(), Thinking: thinking.String(), ToolCalls: toolCalls}, nil
}

func (r *Runtime) runSubagentTool(ctx context.Context, state *domain.AgentState, basePayload map[string]any, definition resources.AgentDefinition, call domain.ToolCall) (domain.ToolResult, error) {
	payload := clonePayload(basePayload)
	payload["tool_call_id"] = call.ID
	payload["name"] = call.Name
	payload["args"] = call.Arguments
	if err := r.publish(ctx, domain.EventSubagentToolStarted, state.Run.ID, map[string]any{"payload": payload}); err != nil {
		return domain.ToolResult{}, err
	}
	result := r.executeSubagentTool(ctx, state, definition, call)
	donePayload := clonePayload(basePayload)
	donePayload["tool_call_id"] = result.ToolCallID
	donePayload["name"] = result.Name
	donePayload["output"] = result.Content
	eventType := domain.EventSubagentToolCompleted
	if result.IsError {
		donePayload["is_error"] = true
	}
	if err := r.publish(ctx, eventType, state.Run.ID, map[string]any{"payload": donePayload}); err != nil {
		return domain.ToolResult{}, err
	}
	return result, nil
}

func (r *Runtime) executeSubagentTool(ctx context.Context, state *domain.AgentState, definition resources.AgentDefinition, call domain.ToolCall) domain.ToolResult {
	if r.Tools == nil {
		return toolError(call, "没有可用的工具注册表")
	}
	tool, ok := r.Tools.Get(call.Name)
	if !ok {
		return toolError(call, fmt.Sprintf("工具 %q 未注册", call.Name))
	}
	spec := tool.Spec()
	if !subagentAllowsTool(definition, spec.Name) {
		return toolError(call, fmt.Sprintf("子代理 %s 不能执行工具 %q", definition.ID, call.Name))
	}
	if spec.PermissionMode != tools.PermissionReadonly && spec.PermissionMode != tools.PermissionNone {
		return toolError(call, fmt.Sprintf("子代理不能执行需要授权的工具 %q", call.Name))
	}
	exec, err := r.toolExecution(ctx, state, call)
	if err != nil {
		return toolError(call, err.Error())
	}
	result, err := tool.Execute(ctx, exec)
	if err != nil {
		return toolError(call, err.Error())
	}
	return result
}

func (r *Runtime) decideTool(ctx context.Context, state *domain.AgentState, coordinator *toolRunCoordinator, call domain.ToolCall, spec tools.Spec) (permissions.Decision, error) {
	request := permissions.Request{
		ID:            domain.NewID("perm"),
		RunID:         state.Run.ID,
		ToolCall:      call,
		ToolSpec:      spec,
		WorkspacePath: state.Conversation.WorkspacePath,
		CreatedAt:     time.Now().UTC(),
	}
	if err := r.publish(ctx, domain.EventToolPermissionRequired, state.Run.ID, map[string]any{
		"permissionId": request.ID,
		"toolCallId":   call.ID,
		"name":         call.Name,
		"arguments":    call.Arguments,
		"toolSpec":     spec,
	}); err != nil {
		return permissions.Decision{}, err
	}
	if r.Permissions == nil {
		return permissions.Decision{Allowed: false, Reason: "缺少权限服务"}, nil
	}
	if err := r.enterPermissionWait(ctx, state, coordinator); err != nil {
		return permissions.Decision{}, err
	}
	decision, err := r.Permissions.Decide(ctx, request)
	if restoreErr := r.leavePermissionWait(ctx, state, coordinator); restoreErr != nil && err == nil {
		err = restoreErr
	}
	return decision, err
}

func (r *Runtime) enterPermissionWait(ctx context.Context, state *domain.AgentState, coordinator *toolRunCoordinator) error {
	if coordinator == nil {
		return r.setRunStatus(ctx, state, domain.RunWaitingPermission)
	}
	coordinator.mu.Lock()
	defer coordinator.mu.Unlock()
	coordinator.pendingPermissions++
	if coordinator.pendingPermissions == 1 {
		return r.setRunStatus(ctx, state, domain.RunWaitingPermission)
	}
	return nil
}

func (r *Runtime) leavePermissionWait(ctx context.Context, state *domain.AgentState, coordinator *toolRunCoordinator) error {
	if coordinator == nil {
		return r.setRunStatus(ctx, state, domain.RunRunning)
	}
	coordinator.mu.Lock()
	defer coordinator.mu.Unlock()
	if coordinator.pendingPermissions > 0 {
		coordinator.pendingPermissions--
	}
	if coordinator.pendingPermissions == 0 {
		return r.setRunStatus(ctx, state, domain.RunRunning)
	}
	return nil
}

func (r *Runtime) setRunStatus(ctx context.Context, state *domain.AgentState, status domain.RunStatus) error {
	state.Run.Status = status
	return r.Store.UpdateRun(ctx, state.Run)
}

func (r *Runtime) failRun(ctx context.Context, state *domain.AgentState, cause error) error {
	now := time.Now().UTC()
	state.Run.Status = domain.RunFailed
	state.Run.FinishedAt = now
	state.Run.Error = cause.Error()
	if r.Store != nil {
		if err := r.Store.UpdateRun(ctx, state.Run); err != nil {
			return err
		}
	}
	if err := r.publish(ctx, domain.EventRunFailed, state.Run.ID, map[string]any{
		"error": cause.Error(),
	}); err != nil {
		return err
	}
	return cause
}

func (r *Runtime) cancelRun(ctx context.Context, state *domain.AgentState, cause error) error {
	now := time.Now().UTC()
	state.Run.Status = domain.RunCancelled
	state.Run.FinishedAt = now
	state.Run.Error = cause.Error()
	if r.Store != nil {
		if err := r.Store.UpdateRun(ctx, state.Run); err != nil {
			return err
		}
	}
	if err := r.publish(ctx, domain.EventRunCancelled, state.Run.ID, map[string]any{
		"error": cause.Error(),
	}); err != nil {
		return err
	}
	return cause
}

func (r *Runtime) publish(ctx context.Context, eventType domain.EventType, runID domain.ID, payload any) error {
	event := domain.Event{
		ID:        domain.NewID("evt"),
		Type:      eventType,
		RunID:     runID,
		Payload:   payload,
		CreatedAt: time.Now().UTC(),
	}
	if r.EventLog != nil {
		if err := r.EventLog.AppendEvent(ctx, event); err != nil {
			return err
		}
	}
	if r.Events != nil {
		if err := r.Events.Publish(ctx, event); err != nil {
			return err
		}
	}
	return nil
}

func (r *Runtime) toolSpecs() []llm.ToolSpec {
	specs := []tools.Spec{delegateToolSpec()}
	if r.Tools != nil {
		specs = append(specs, r.Tools.List()...)
	}
	return llmToolSpecs(specs)
}

func (r *Runtime) subagentToolSpecs(definition resources.AgentDefinition) []llm.ToolSpec {
	if r.Tools == nil {
		return nil
	}
	specs := []tools.Spec{}
	for _, spec := range r.Tools.List() {
		if spec.Name == delegateToolName {
			continue
		}
		if !subagentAllowsTool(definition, spec.Name) {
			continue
		}
		if spec.PermissionMode == tools.PermissionReadonly || spec.PermissionMode == tools.PermissionNone {
			specs = append(specs, spec)
		}
	}
	return llmToolSpecs(specs)
}

func subagentAllowsTool(definition resources.AgentDefinition, name string) bool {
	if strings.TrimSpace(name) == "" || name == delegateToolName {
		return false
	}
	allowed := normalizeToolSet(definition.AllowedTools)
	if len(allowed) > 0 && !allowed["*"] && !allowed[name] {
		return false
	}
	disallowed := normalizeToolSet(definition.DisallowedTools)
	return !disallowed[name]
}

func normalizeToolSet(names []string) map[string]bool {
	set := make(map[string]bool, len(names))
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		set[name] = true
		for _, alias := range disallowedToolAliases(name) {
			set[alias] = true
		}
	}
	return set
}

func disallowedToolAliases(name string) []string {
	switch name {
	case "write":
		return []string{"write_file"}
	case "write_file":
		return []string{"write"}
	case "edit":
		return []string{"edit"}
	case "delegate_code", "delegate_agent":
		return []string{delegateToolName}
	default:
		return nil
	}
}

func llmToolSpecs(specs []tools.Spec) []llm.ToolSpec {
	out := make([]llm.ToolSpec, 0, len(specs))
	for _, spec := range specs {
		out = append(out, llm.ToolSpec{
			Name:        spec.Name,
			Description: spec.Description,
			Parameters:  spec.Parameters,
		})
	}
	return out
}

func delegateToolSpec() tools.Spec {
	return tools.Spec{
		Name:           delegateToolName,
		Description:    "把一个明确的子任务委派给指定 agent_type 的子代理，并返回该子代理的总结。",
		PermissionMode: tools.PermissionNone,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"agent_type": map[string]any{"type": "string", "description": "要委派的 agent 类型。必须使用系统提示中可用 subagent 列表里的精确 agent_type。"},
				"task":       map[string]any{"type": "string", "description": "需要子代理完成的具体任务。"},
			},
			"required": []string{"agent_type", "task"},
		},
	}
}

func (r *Runtime) modelName(state *domain.AgentState) string {
	if state.Conversation.ModelName != "" {
		return state.Conversation.ModelName
	}
	if r.DefaultModel != "" {
		return r.DefaultModel
	}
	return ""
}

func (r *Runtime) limits() Limits {
	limits := r.Limits
	if limits.MaxModelRetries < 0 {
		limits.MaxModelRetries = 0
	}
	return limits
}

func textContent(text string) []domain.ContentBlock {
	if text == "" {
		return nil
	}
	return []domain.ContentBlock{
		{Type: domain.ContentText, Text: text},
	}
}

func toolError(call domain.ToolCall, message string) domain.ToolResult {
	return domain.ToolResult{
		ToolCallID: call.ID,
		Name:       call.Name,
		Content:    message,
		IsError:    true,
	}
}

func stringMapArg(values map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := values[key]; ok {
			if text, ok := value.(string); ok {
				return text
			}
		}
	}
	return ""
}

func clonePayload(payload map[string]any) map[string]any {
	out := make(map[string]any, len(payload))
	for key, value := range payload {
		out[key] = value
	}
	return out
}

func isContextCancelled(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}
