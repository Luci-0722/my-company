package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"strings"
	"sync"
	"time"

	"nocode_go/internal/agent"
	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/extensions"
	"nocode_go/internal/httpclient"
	"nocode_go/internal/llm"
	"nocode_go/internal/logging"
	"nocode_go/internal/modelcatalog"
	"nocode_go/internal/observability"
	"nocode_go/internal/permissions"
	"nocode_go/internal/resources"
	"nocode_go/internal/session"
	"nocode_go/internal/store"
	"nocode_go/internal/teamtask"
	"nocode_go/internal/toolcatalog"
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

const defaultMaxModelRetries = 4

const sensitiveTurnClearedMessage = "<system message> 内容存在敏感，已清空本轮对话"

// RunInput 标识一次 run 使用的用户消息和模型设置。
type RunInput struct {
	Diagnostics domain.Diagnostics `json:"diagnostics"`
	TraceOrigin domain.TraceOrigin `json:"traceOrigin"`
	// RunID 是本次 run 的外部可见 ID；为空时 runtime 自动生成。
	RunID domain.ID `json:"runId"`
	// ConversationID 标识正在执行的会话。
	ConversationID domain.ID `json:"conversationId"`
	// AgentID 标识本次运行的目标平级 Agent。
	AgentID domain.ID `json:"agentId"`
	// MessageID 标识启动本次 run 的用户消息。
	MessageID domain.ID `json:"messageId"`
	// TurnID 标识本次执行所属的持久化会话轮次。
	TurnID domain.ID `json:"turnId"`
	// ReasoningEffort 承载供应商相关的推理强度偏好。
	ReasoningEffort string `json:"reasoningEffort"`
	// ToolPermissionMode 控制本次 run 的工具授权策略。
	ToolPermissionMode string `json:"toolPermissionMode"`
}

// Runtime 协调 agent loop 及其适配器依赖。
type Runtime struct {
	// Observer 采集执行边界，失败不得影响业务。
	Observer *observability.Service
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
	// DefaultReasoningEffort 是 Agent 和会话未指定时使用的推理强度。
	DefaultReasoningEffort string
	// ContextWindow 是 token 使用量事件中的上下文窗口大小。
	ContextWindow int64
	// Permissions 决定高风险工具调用是否允许执行。
	Permissions permissions.Service
	// Outbound 在 assistant 完成后把消息投递到外部通道。
	Outbound AssistantOutbound
	// Inbox 保存运行中追加、等待安全点插入的用户输入。
	Inbox AgentInbox
	// Notices 记录运行完成后的前端未读提醒。
	Notices RunNoticeSink
	// TeamTaskChanged 通知看板前端任务已变更。
	TeamTaskChanged func(context.Context, domain.TeamTask)
	// DispatchTeamTask 把任务派发给目标 Agent 并启动其工作。
	DispatchTeamTask func(context.Context, domain.TeamTask, teamtask.DispatchRequest) (domain.TeamTask, error)
	// NotifyTeamTaskAssignee 向任务当前负责人投递看板变更消息。
	NotifyTeamTaskAssignee func(context.Context, domain.TeamTask, domain.ID, string) error
	// Sessions 管理会话级对象和主 agent。
	Sessions *session.SessionManager
	// ContextManager 负责 run 上下文组装和模型调用前上下文治理。
	ContextManager ContextManager
	// Extensions 保存长期记忆等内部同进程扩展点。
	Extensions          *extensions.Registry
	runConversationIDs  sync.Map
	runSnapshots        sync.Map
	runPermissionGrants sync.Map
}

// AssistantOutbound 接收最终 assistant 消息的外部投递通知。
type AssistantOutbound interface {
	DeliverAssistantMessage(ctx context.Context, conversationID domain.ID, messageID domain.ID, text string) error
}

// RunNoticeSink 接收 run 终态提醒。
type RunNoticeSink interface {
	RunFinished(ctx context.Context, conversation domain.Conversation, run domain.Run) error
}

type modelTurn struct {
	ModelTraceparent string
	Text             string
	Thinking         string
	ToolCalls        []domain.ToolCall
	ProviderMetadata map[string]string
}

type toolExecutionResult struct {
	Call   domain.ToolCall
	Result domain.ToolResult
}

type toolRunCoordinator struct {
	mu                 sync.Mutex
	pendingPermissions int
}

type runSnapshot struct {
	Settings     domain.Settings
	EnabledTools map[string]bool
	ToolSpecs    []llm.ToolSpec
	SkillEntries []resources.SkillEntry
	SkillListing string
	TokenLedger  tokenLedger
}

type tokenLedger struct {
	InputTokens     int64
	OutputTokens    int64
	CacheReadTokens int64
	CacheReadKnown  bool
	ContextWindow   int64
	Estimated       bool
	Known           bool
}

const (
	// ToolPermissionDefault 表示高风险工具需要人工审批。
	ToolPermissionDefault = tools.ToolPermissionDefault
	// ToolPermissionFullAccess 表示本次 run 自动允许高风险工具。
	ToolPermissionFullAccess = tools.ToolPermissionFullAccess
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
	if input.Diagnostics.Capture != "" {
		ctx = observability.WithCapture(ctx, input.Diagnostics.Capture)
	}
	if input.TraceOrigin.Traceparent != "" {
		ctx = observability.WithOrigin(ctx, input.TraceOrigin.Traceparent)
	}
	if input.TurnID == "" && input.MessageID != "" && r != nil && r.Store != nil {
		messages, err := r.Store.ListMessages(durableContext(ctx), input.ConversationID)
		if err != nil {
			return domain.Run{}, err
		}
		for _, message := range messages {
			if message.ID == input.MessageID {
				input.TurnID = message.TurnID
				break
			}
		}
	}
	runAgent, err := r.SessionManager().GetAgent(durableContext(ctx), input.ConversationID, agent.Options{
		AgentID:         string(input.AgentID),
		ReasoningEffort: input.ReasoningEffort,
	})
	if err != nil {
		return domain.Run{}, err
	}
	return runAgent.Run(ctx, agent.RunInput{
		RunID:              input.RunID,
		TurnID:             input.TurnID,
		TriggerMessageID:   input.MessageID,
		ToolPermissionMode: input.ToolPermissionMode,
	})
}

// RunAgent 执行指定 agent 的 loop。Agent.Run 是业务门面，实际执行由这里负责。
func (r *Runtime) RunAgent(ctx context.Context, runAgent *agent.Agent, input agent.RunInput) (finalRun domain.Run, returnErr error) {
	if r == nil || r.Store == nil || r.LLM == nil || runAgent == nil {
		return domain.Run{}, ErrMissingDependency
	}
	conversation, agentConfig, messages, threadContext, threadContextInitialized, finishAgentRun := runAgent.BeginRun()
	var state *domain.AgentState
	defer func() {
		if finishAgentRun != nil {
			if state != nil {
				finishAgentRun(state.Messages, state.ThreadContextMessages, state.ThreadContextInitialized)
			} else {
				finishAgentRun(messages, threadContext, threadContextInitialized)
			}
		}
	}()

	limits := r.limits()
	if limits.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, limits.Timeout)
		defer cancel()
	}

	run := domain.Run{
		ID:             input.RunID,
		ConversationID: conversation.ID,
		AgentID:        agentConfig.ID,
		TurnID:         input.TurnID,
		Status:         domain.RunQueued,
		CreatedAt:      time.Now().UTC(),
	}
	if run.ID == "" {
		run.ID = domain.NewID("run")
	}
	purpose := observability.PurposeFromContext(ctx)
	if purpose == "" {
		purpose = "chat"
	}
	meta := observability.Meta{Kind: "run", Purpose: purpose, Root: true, RunID: string(run.ID), TurnID: string(run.TurnID), ConversationID: string(run.ConversationID), AgentID: string(run.AgentID), Attributes: map[string]any{}}
	if turn, err := r.Store.GetConversationTurn(durableContext(ctx), run.TurnID); err == nil {
		if observability.CaptureFromContext(ctx) == "" {
			ctx = observability.WithCapture(ctx, turn.Diagnostics.Capture)
		}
		if observability.OriginFromContext(ctx) == "" {
			ctx = observability.WithOrigin(ctx, turn.TraceOrigin.Traceparent)
		}
		meta.Attributes["nocode.queue_wait_ms"] = float64(max(time.Since(turn.CreatedAt).Microseconds(), 0)) / 1000
	}
	r.runConversationIDs.Store(run.ID, conversation.ID)
	defer r.runConversationIDs.Delete(run.ID)
	defer r.runSnapshots.Delete(run.ID)
	defer r.runPermissionGrants.Delete(run.ID)
	if existingRun, err := r.Store.GetRun(durableContext(ctx), run.ID); err == nil {
		run = existingRun
	} else if errors.Is(err, store.ErrNotFound) {
		if err := r.Store.CreateRun(durableContext(ctx), run); err != nil {
			return run, err
		}
	} else {
		return run, err
	}
	// 先确保业务对象存在，再入队诊断事实，避免可见性检查把创建中的运行当作已删除。
	ctx, runSpan := r.Observer.Start(ctx, "run.execute", meta)
	waits := &permissionWaitTracker{}
	ctx = context.WithValue(ctx, permissionWaitKey{}, waits)
	defer func() {
		runSpan.SetAttributes(map[string]any{"nocode.permission_wait_ms": waits.milliseconds()})
		runSpan.End(observedOutcome(returnErr))
	}()
	state = &domain.AgentState{
		Conversation:             conversation,
		AgentConfig:              agentConfig,
		Run:                      run,
		TriggerMessageID:         input.TriggerMessageID,
		Messages:                 append([]domain.Message(nil), messages...),
		ThreadContextMessages:    append([]domain.Message(nil), threadContext...),
		ThreadContextInitialized: threadContextInitialized,
		ToolPermissionMode:       normalizeToolPermissionMode(input.ToolPermissionMode),
	}
	runLogger(ctx, state).Info("Agent run 已创建",
		"operation", "run_create",
		"initial_messages", len(messages),
		"tool_permission_mode", state.ToolPermissionMode,
	)
	if err := ctx.Err(); err != nil {
		return state.Run, r.cancelRun(durableContext(ctx), state, err)
	}
	if err := r.prepareRunSnapshot(ctx, state); err != nil {
		runLogger(ctx, state).Error("准备 run 快照失败", "operation", "run_prepare", logging.ErrorAttr(err))
		return state.Run, err
	}
	r.freezeRunModel(ctx, state)
	if err := r.prepareRunContext(ctx, state); err != nil {
		runLogger(ctx, state).Error("组装 run 上下文失败", "operation", "run_context", logging.ErrorAttr(err))
		return state.Run, err
	}
	if err := r.startRun(durableContext(ctx), state); err != nil {
		return state.Run, err
	}
	if input.TurnID == "" {
		return state.Run, r.failRun(ctx, state, errors.New("运行缺少会话轮次"))
	}
	if _, err := r.drainInitialInboxMessages(ctx, state); err != nil {
		messages = state.Messages
		return state.Run, r.failRun(ctx, state, err)
	}

	runCtx := ctx
	var iterationSpan *observability.Span
	defer func() { iterationSpan.End(observedOutcome(returnErr)) }()
	for state.Iteration = 0; limits.MaxIterations <= 0 || state.Iteration < limits.MaxIterations; state.Iteration++ {
		iterationSpan.End(observability.Outcome{Status: "succeeded"})
		ctx, iterationSpan = r.Observer.Start(runCtx, "agent.iteration", observability.Meta{Kind: "iteration", Attributes: map[string]any{"nocode.iteration": state.Iteration}})
		turn, err := r.runModelTurn(ctx, state)
		if err != nil {
			messages = state.Messages
			if isContextCancelled(err) {
				return state.Run, r.cancelRun(durableContext(ctx), state, err)
			}
			if isModelContentRejectedError(err.Error()) {
				if scrubErr := r.clearSensitiveUserTurn(ctx, state); scrubErr != nil {
					return state.Run, r.failRun(ctx, state, scrubErr)
				}
				messages = state.Messages
				err = errors.New("内容已被清空，请重新输入")
			}
			return state.Run, r.failRun(ctx, state, err)
		}
		if len(turn.ToolCalls) == 0 {
			if appended, err := r.drainInboxMessages(ctx, state); err != nil {
				messages = state.Messages
				return state.Run, r.failRun(ctx, state, err)
			} else if appended > 0 {
				if strings.TrimSpace(turn.Text) != "" || strings.TrimSpace(turn.Thinking) != "" {
					if err := r.persistAssistantTurn(ctx, state, turn); err != nil {
						messages = state.Messages
						return state.Run, r.failRun(ctx, state, err)
					}
				}
				continue
			}
			if err := r.persistCompletedAssistantTurn(ctx, state, turn); err != nil {
				messages = state.Messages
				return state.Run, err
			}
			if err := r.finishRun(ctx, state); err != nil {
				messages = state.Messages
				return state.Run, err
			}
			messages = state.Messages
			return state.Run, nil
		}
		if err := r.persistAssistantTurn(ctx, state, turn); err != nil {
			messages = state.Messages
			return state.Run, r.failRun(ctx, state, err)
		}
		if err := r.runTools(withModelOrigin(ctx, turn.ModelTraceparent), state, turn.ToolCalls); err != nil {
			messages = state.Messages
			if isContextCancelled(err) {
				return state.Run, r.cancelRun(durableContext(ctx), state, err)
			}
			return state.Run, r.failRun(ctx, state, err)
		}
		if _, err := r.drainInboxMessages(ctx, state); err != nil {
			messages = state.Messages
			return state.Run, r.failRun(ctx, state, err)
		}
	}

	messages = state.Messages
	return state.Run, r.failRun(ctx, state, ErrMaxIterations)
}

// SessionManager 返回 runtime 持有的会话管理器。
func (r *Runtime) SessionManager() *session.SessionManager {
	if r.Sessions == nil {
		r.Sessions = session.NewSessionManager(r.Store, r)
	}
	return r.Sessions
}

// DeleteSession 从会话管理器中移除内存会话对象。
func (r *Runtime) DeleteSession(conversationID domain.ID) {
	if r.Sessions != nil {
		r.Sessions.DeleteSession(conversationID)
	}
}

func (r *Runtime) startRun(ctx context.Context, state *domain.AgentState) error {
	now := time.Now().UTC()
	state.Run.Status = domain.RunRunning
	state.Run.StartedAt = now
	if err := r.Store.UpdateRun(ctx, state.Run); err != nil {
		return err
	}
	if err := r.syncTurnState(ctx, state.Run); err != nil {
		return err
	}
	runLogger(ctx, state).Info("Agent run 开始", "operation", "run_start")
	if err := r.publish(ctx, domain.EventRunStarted, state.Run.ID, map[string]any{
		"runId":   state.Run.ID,
		"turnId":  state.Run.TurnID,
		"agentId": state.AgentConfig.ID,
	}); err != nil {
		return err
	}
	return nil
}

func (r *Runtime) runModelTurn(ctx context.Context, state *domain.AgentState) (result modelTurn, returnErr error) {
	ctx, span := r.Observer.Start(ctx, "model.turn", observability.Meta{Kind: "model_turn", Attributes: map[string]any{"nocode.logical_call_id": string(domain.NewID("model")), "nocode.iteration": state.Iteration}})
	defer func() { span.End(observedOutcome(returnErr)) }()
	maxRetries := r.limits().MaxModelRetries
	var lastErr error
	for attempt := 1; attempt <= maxRetries+1; attempt++ {
		start := time.Now()
		logger := runLogger(ctx, state).With(
			"operation", "model_turn",
			"iteration", state.Iteration,
			"attempt", attempt,
			"model", r.modelName(state),
			"reasoning_effort", r.reasoningEffort(state),
		)
		logger.Debug("模型轮次开始")
		attemptCtx, attemptSpan := r.Observer.Start(ctx, "model.attempt", observability.Meta{Kind: "model_attempt", Attributes: map[string]any{"nocode.attempt": attempt}})
		turn, err := r.runModelTurnOnce(attemptCtx, state)
		turn.ModelTraceparent = observability.Traceparent(ctx)
		attemptSpan.End(observedOutcome(err))
		if err == nil || isContextCancelled(err) || attempt > maxRetries {
			if err == nil {
				logger.Info("模型轮次完成",
					logging.DurationMS(start),
					"assistant_chars", len(turn.Text),
					"thinking_chars", len(turn.Thinking),
					"tool_calls", len(turn.ToolCalls),
				)
			} else if isContextCancelled(err) {
				logger.Warn("模型轮次已取消", logging.DurationMS(start), logging.ErrorAttr(err))
			} else {
				logger.Error("模型轮次失败", logging.DurationMS(start), logging.ErrorAttr(err))
			}
			return turn, err
		}
		if isModelContentRejectedError(err.Error()) {
			logger.Error("模型轮次触发内容风险", logging.DurationMS(start), logging.ErrorAttr(err))
			return turn, err
		}
		lastErr = err
		delay := modelRetryDelay(attempt)
		logger.Warn("模型轮次失败，准备重试",
			logging.DurationMS(start),
			logging.ErrorAttr(err),
			"max_retries", maxRetries,
			"retry_delay_ms", delay.Milliseconds(),
		)
		if publishErr := r.publish(ctx, domain.EventRunRetrying, state.Run.ID, map[string]any{
			"message":    err.Error(),
			"attempt":    attempt,
			"maxRetries": maxRetries,
			"delay":      delay.Milliseconds(),
		}); publishErr != nil {
			return modelTurn{}, publishErr
		}
		timer := time.NewTimer(delay)
		_, retrySpan := r.Observer.Start(ctx, "retry.wait", observability.Meta{Kind: "retry", Attributes: map[string]any{"nocode.attempt": attempt, "nocode.retry_delay_ms": delay.Milliseconds()}})
		select {
		case <-ctx.Done():
			timer.Stop()
			retrySpan.End(observedOutcome(ctx.Err()))
			return modelTurn{}, ctx.Err()
		case <-timer.C:
			retrySpan.End(observability.Outcome{Status: "succeeded"})
		}
	}
	return modelTurn{}, lastErr
}

var streamChunkIdleTimeout = 45 * time.Second
var finalUsageWait = 500 * time.Millisecond
var modelRetryBaseDelay = 4 * time.Second
var modelRetryMaxDelay = 30 * time.Second
var modelRetryJitter = randomModelRetryJitter

var errModelStreamIdleTimeout = errors.New("模型流式响应超时，请稍后重试或检查模型服务")

func modelRetryDelay(attempt int) time.Duration {
	return modelRetryDelayWithJitter(attempt, modelRetryJitter)
}

func modelRetryDelayWithJitter(attempt int, jitter func(time.Duration, time.Duration) time.Duration) time.Duration {
	maxDelay := modelRetryBaseDelay
	for i := 1; i < attempt; i++ {
		maxDelay *= 2
		if maxDelay >= modelRetryMaxDelay {
			maxDelay = modelRetryMaxDelay
			break
		}
	}
	minDelay := maxDelay / 2
	if minDelay <= 0 {
		minDelay = maxDelay
	}
	return jitter(minDelay, maxDelay)
}

func randomModelRetryJitter(minDelay, maxDelay time.Duration) time.Duration {
	if maxDelay <= minDelay {
		return minDelay
	}
	return minDelay + time.Duration(rand.Int64N(int64(maxDelay-minDelay)+1))
}

func (r *Runtime) runModelTurnOnce(ctx context.Context, state *domain.AgentState) (result modelTurn, returnErr error) {
	contextCtx, contextSpan := r.Observer.Start(ctx, "context.prepare", observability.Meta{Kind: "context"})
	messages, err := r.modelMessages(contextCtx, state)
	contextSpan.End(observedOutcome(err))
	if err != nil {
		return modelTurn{}, err
	}
	stream, err := r.LLM.Stream(ctx, llm.Request{
		Model:           r.modelName(state),
		ReasoningEffort: r.reasoningEffort(state),
		Messages:        messages,
		Tools:           r.toolSpecs(state),
	})
	if err != nil {
		return modelTurn{}, err
	}
	defer stream.Close()
	defer func() { llm.FailStream(stream, returnErr) }()
	var streamFilter extensions.AssistantStreamFilter
	if r.Extensions != nil {
		settings := domain.DefaultSettings()
		if snapshot := r.snapshot(state); snapshot != nil {
			settings = snapshot.Settings
		}
		streamFilter = r.Extensions.NewAssistantStreamFilter(extensions.AssistantStreamRequest{
			Conversation: state.Conversation,
			Agent:        state.AgentConfig,
			Run:          state.Run,
			Settings:     settings,
		})
	}
	publishVisibleText := func(text string) error {
		if streamFilter != nil {
			text = streamFilter.Push(text)
		}
		if text == "" {
			return nil
		}
		return r.publish(ctx, domain.EventAssistantDelta, state.Run.ID, map[string]any{"text": text})
	}
	finishVisibleText := func() error {
		if streamFilter == nil {
			return nil
		}
		text := streamFilter.Finish()
		if text == "" {
			return nil
		}
		return r.publish(ctx, domain.EventAssistantDelta, state.Run.ID, map[string]any{"text": text})
	}

	var text strings.Builder
	var thinking strings.Builder
	var toolCalls []domain.ToolCall
	providerMetadata := map[string]string{}
	for {
		chunk, err := recvModelChunk(ctx, stream, streamChunkIdleTimeout)
		if errors.Is(err, io.EOF) {
			if flushErr := finishVisibleText(); flushErr != nil {
				return modelTurn{}, flushErr
			}
			break
		}
		if err != nil {
			return modelTurn{}, err
		}
		if len(chunk.Usage) > 0 {
			r.updateTokenLedgerFromUsage(state, chunk.Usage)
			if err := r.publish(ctx, domain.EventRuntimeTokenUsage, state.Run.ID, r.tokenUsagePayload(chunk.Usage, state.ContextWindow)); err != nil {
				return modelTurn{}, err
			}
		}
		for key, value := range chunk.Metadata {
			providerMetadata[key] = value
		}
		switch chunk.Type {
		case llm.ChunkText:
			if chunk.Text == "" {
				continue
			}
			text.WriteString(chunk.Text)
			if err := publishVisibleText(chunk.Text); err != nil {
				return modelTurn{}, err
			}
		case llm.ChunkThinking:
			if chunk.Text == "" {
				continue
			}
			thinking.WriteString(chunk.Text)
		case llm.ChunkToolCall:
			if chunk.ToolCall != nil {
				toolCalls = append(toolCalls, *chunk.ToolCall)
			}
		case llm.ChunkDone:
			if len(chunk.Usage) == 0 {
				usage, err := recvOptionalFinalUsage(ctx, stream, finalUsageWait)
				if err != nil {
					return modelTurn{}, err
				}
				if len(usage) > 0 {
					r.updateTokenLedgerFromUsage(state, usage)
					if err := r.publish(ctx, domain.EventRuntimeTokenUsage, state.Run.ID, r.tokenUsagePayload(usage, state.ContextWindow)); err != nil {
						return modelTurn{}, err
					}
				}
			}
			if err := finishVisibleText(); err != nil {
				return modelTurn{}, err
			}
			return modelTurn{Text: text.String(), Thinking: thinking.String(), ToolCalls: toolCalls, ProviderMetadata: providerMetadata}, nil
		}
	}
	return modelTurn{Text: text.String(), Thinking: thinking.String(), ToolCalls: toolCalls, ProviderMetadata: providerMetadata}, nil
}

func recvModelChunk(ctx context.Context, stream llm.Stream, timeout time.Duration) (llm.Chunk, error) {
	if timeout <= 0 {
		return stream.Recv()
	}
	chunk, ok, err := recvStreamChunk(ctx, stream, timeout)
	if !ok && err == nil {
		return llm.Chunk{}, errModelStreamIdleTimeout
	}
	return chunk, err
}

func recvOptionalFinalUsage(ctx context.Context, stream llm.Stream, timeout time.Duration) (map[string]int64, error) {
	chunk, ok, err := recvStreamChunk(ctx, stream, timeout)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, nil
	}
	return chunk.Usage, nil
}

func recvStreamChunk(ctx context.Context, stream llm.Stream, timeout time.Duration) (llm.Chunk, bool, error) {
	type result struct {
		chunk llm.Chunk
		err   error
	}
	done := make(chan result, 1)
	go func() {
		chunk, err := stream.Recv()
		done <- result{chunk: chunk, err: err}
	}()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		llm.FailStream(stream, ctx.Err())
		_ = stream.Close()
		return llm.Chunk{}, false, ctx.Err()
	case res := <-done:
		if errors.Is(res.err, io.EOF) {
			return llm.Chunk{}, false, nil
		}
		if res.err != nil {
			return llm.Chunk{}, false, res.err
		}
		return res.chunk, true, nil
	case <-timer.C:
		llm.FailStream(stream, errModelStreamIdleTimeout)
		_ = stream.Close()
		return llm.Chunk{}, false, nil
	}
}

func (r *Runtime) tokenUsagePayload(usage map[string]int64, contextWindow int64) map[string]any {
	input := firstUsageValue(usage, "input_tokens", "prompt_tokens")
	output := firstUsageValue(usage, "output_tokens", "completion_tokens")
	cacheRead, cacheReadKnown := firstUsageValueOK(usage, "cache_read_input_tokens", "prompt_cache_hit_tokens", "cached_tokens")
	if contextWindow <= 0 {
		contextWindow = r.ContextWindow
	}
	if contextWindow <= 0 {
		contextWindow = defaultContextWindow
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
	payload := map[string]any{
		"type":                "token_usage",
		"input_tokens":        input,
		"output_tokens":       output,
		"context_window":      contextWindow,
		"tokens_left":         tokensLeft,
		"tokens_left_percent": percent,
	}
	if cacheReadKnown {
		payload["cache_read_input_tokens"] = cacheRead
	}
	return payload
}

func (r *Runtime) updateTokenLedgerFromUsage(state *domain.AgentState, usage map[string]int64) {
	if len(usage) == 0 {
		return
	}
	snapshot := r.snapshot(state)
	if snapshot == nil {
		return
	}
	cacheRead, cacheReadKnown := firstUsageValueOK(usage, "cache_read_input_tokens", "prompt_cache_hit_tokens", "cached_tokens")
	snapshot.TokenLedger = tokenLedger{
		InputTokens:     firstUsageValue(usage, "input_tokens", "prompt_tokens"),
		OutputTokens:    firstUsageValue(usage, "output_tokens", "completion_tokens"),
		CacheReadTokens: cacheRead,
		CacheReadKnown:  cacheReadKnown,
		ContextWindow:   state.ContextWindow,
		Known:           true,
	}
}

func (r *Runtime) addMessageToTokenLedger(ctx context.Context, state *domain.AgentState, message domain.Message) {
	if message.Role != domain.RoleTool && message.Role != domain.RoleUser {
		return
	}
	snapshot := r.snapshot(state)
	if snapshot == nil || !snapshot.TokenLedger.Known {
		return
	}
	tokens, err := estimateMessageTokens(ctx, []domain.Message{message})
	if err != nil {
		return
	}
	snapshot.TokenLedger.InputTokens += int64(tokens)
	snapshot.TokenLedger.Estimated = true
}

func (r *Runtime) compactionTokenCount(ctx context.Context, state *domain.AgentState, messages []domain.Message) (int, error) {
	if snapshot := r.snapshot(state); snapshot != nil && snapshot.TokenLedger.Known {
		used := snapshot.TokenLedger.InputTokens + snapshot.TokenLedger.OutputTokens
		if used > 0 {
			if used > int64(^uint(0)>>1) {
				return int(^uint(0) >> 1), nil
			}
			return int(used), nil
		}
	}
	tokens, err := estimateMessageTokens(ctx, messages)
	if err != nil {
		return 0, err
	}
	if snapshot := r.snapshot(state); snapshot != nil {
		snapshot.TokenLedger.InputTokens = int64(tokens)
		snapshot.TokenLedger.ContextWindow = state.ContextWindow
		snapshot.TokenLedger.Estimated = true
		snapshot.TokenLedger.Known = true
	}
	return tokens, nil
}

func firstUsageValue(usage map[string]int64, keys ...string) int64 {
	value, _ := firstUsageValueOK(usage, keys...)
	return value
}

func firstUsageValueOK(usage map[string]int64, keys ...string) (int64, bool) {
	for _, key := range keys {
		if value, ok := usage[key]; ok {
			return value, true
		}
	}
	return 0, false
}

func (r *Runtime) modelMessages(ctx context.Context, state *domain.AgentState) ([]domain.Message, error) {
	return r.contextManager().ModelMessages(ctx, r, state)
}

func (r *Runtime) prepareRunContext(ctx context.Context, state *domain.AgentState) (returnErr error) {
	ctx, span := r.Observer.Start(ctx, "context.prepare", observability.Meta{Kind: "context"})
	defer func() { span.End(observedOutcome(returnErr)) }()
	return r.contextManager().PrepareRunContext(ctx, r, state)
}

func (r *Runtime) finishRunContext(ctx context.Context, state *domain.AgentState) {
	if err := r.contextManager().FinishRunContext(durableContext(ctx), r, state); err != nil {
		runLogger(ctx, state).Error("结束 run 上下文治理失败", "operation", "run_context_finish", logging.ErrorAttr(err))
	}
}

func (r *Runtime) contextManager() ContextManager {
	if r != nil && r.ContextManager != nil {
		return r.ContextManager
	}
	return DefaultContextManager{}
}

func (r *Runtime) systemPrompt(state *domain.AgentState) string {
	company := domain.CompanySettings{}
	if snapshot := r.snapshot(state); snapshot != nil {
		company = snapshot.Settings.Company
	}
	systemText := buildAgentSystemPrompt(state.Conversation, state.AgentConfig, company)
	if listing := r.skillListing(state); listing != "" {
		if systemText != "" {
			systemText += "\n\n"
		}
		systemText += listing
	}
	return systemText
}

func (r *Runtime) skillListing(state *domain.AgentState) string {
	if snapshot := r.snapshot(state); snapshot != nil {
		return snapshot.SkillListing
	}
	return skillListing(state.Conversation.WorkspacePath, state.AgentConfig)
}

func skillListing(workspacePath string, config domain.AgentConfig) string {
	entries, err := resources.DiscoverSkillEntries(workspacePath)
	if err != nil {
		return ""
	}
	return skillListingFromEntries(entries, config)
}

func skillListingFromEntries(entries []resources.SkillEntry, config domain.AgentConfig) string {
	skills := resources.ToolSkills(entries)
	if len(skills) == 0 {
		return ""
	}
	const maxDescriptionChars = 250
	const budgetChars = 128000 / 100 * 3
	lines := make([]string, 0, len(skills))
	total := 0
	for _, skill := range skills {
		if !agentAllowsNamedCapability(config.Toolbox.Skills, skill.Name) {
			continue
		}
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
	return "The following skills are enabled for this Agent. When a user uses /<skill-name> or when you judge a skill is relevant, use the invoke_skill tool to load and apply it.\n\n" + strings.Join(lines, "\n")
}

func (r *Runtime) completeRun(ctx context.Context, state *domain.AgentState, turn modelTurn) error {
	if err := r.persistCompletedAssistantTurn(ctx, state, turn); err != nil {
		return err
	}
	return r.finishRun(ctx, state)
}

func (r *Runtime) persistCompletedAssistantTurn(ctx context.Context, state *domain.AgentState, turn modelTurn) error {
	if r.Extensions != nil {
		settings := domain.DefaultSettings()
		if snapshot := r.snapshot(state); snapshot != nil {
			settings = snapshot.Settings
		}
		text, err := r.Extensions.ProcessAssistantResponse(ctx, extensions.AssistantResponseRequest{
			Conversation: state.Conversation,
			Agent:        state.AgentConfig,
			Run:          state.Run,
			Settings:     settings,
			Text:         turn.Text,
			Final:        true,
		})
		if err != nil {
			return r.failRun(ctx, state, err)
		}
		turn.Text = text
	}
	message := domain.Message{
		ID:               domain.NewID("msg"),
		ConversationID:   state.Conversation.ID,
		AgentID:          state.AgentConfig.ID,
		Role:             domain.RoleAssistant,
		Content:          textContent(turn.Text),
		ReasoningContent: turn.Thinking,
		ProviderMetadata: turn.ProviderMetadata,
		RunID:            state.Run.ID,
		TurnID:           state.Run.TurnID,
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
	if err := r.syncTurnState(ctx, state.Run); err != nil {
		return err
	}
	r.createRunNotice(ctx, state)
	runLogger(ctx, state).Info("Agent run 完成",
		"operation", "run_finish",
		"iterations", state.Iteration+1,
		"tool_calls", state.ToolCalls,
		"duration_ms", runDurationMilliseconds(state.Run),
	)
	if err := r.publish(ctx, domain.EventRunCompleted, state.Run.ID, map[string]any{
		"runId": state.Run.ID,
	}); err != nil {
		return err
	}
	r.finishRunContext(ctx, state)
	return nil
}

func (r *Runtime) drainInboxMessages(ctx context.Context, state *domain.AgentState) (int, error) {
	return r.drainInboxMode(ctx, state, domain.AgentInboxModeSteer)
}

// drainInitialInboxMessages 在新轮次开始时领取所有可用消息。
// 运行过程中仍只领取 steer，queued 留给后续轮次，silent 不主动唤醒。
func (r *Runtime) drainInitialInboxMessages(ctx context.Context, state *domain.AgentState) (int, error) {
	total := 0
	for _, mode := range []domain.AgentInboxMode{domain.AgentInboxModeSteer, domain.AgentInboxModeQueued, domain.AgentInboxModeSilent} {
		count, err := r.drainInboxMode(ctx, state, mode)
		if err != nil {
			return total, err
		}
		total += count
	}
	return total, nil
}

func (r *Runtime) drainInboxMode(ctx context.Context, state *domain.AgentState, mode domain.AgentInboxMode) (int, error) {
	if r.Inbox == nil {
		return 0, nil
	}
	batch, err := r.Inbox.Claim(ctx, state.Conversation.ID, state.AgentConfig.ID, mode)
	if err != nil {
		return 0, err
	}
	if len(batch.Entries) == 0 {
		return 0, nil
	}
	acknowledged := false
	defer func() {
		if !acknowledged {
			_ = r.Inbox.Release(context.Background(), batch.ClaimID)
		}
	}()
	batchID := domain.NewID("inbox-batch")
	for index, entry := range batch.Entries {
		message := entry.ToMessage()
		message.RunID = state.Run.ID
		message.TurnID = state.Run.TurnID
		if err := r.Store.AddMessage(ctx, message); err != nil && !errors.Is(err, store.ErrAlreadyExists) {
			return 0, err
		}
		state.Messages = append(state.Messages, message)
		r.addMessageToTokenLedger(ctx, state, message)
		if err := r.publish(ctx, domain.EventRuntimeContextInjected, state.Run.ID, contextInjectedPayload(entry, batchID, index, len(batch.Entries))); err != nil {
			return 0, err
		}
		if !message.ContextOnly {
			if err := r.publish(ctx, domain.EventMessageAdded, state.Run.ID, map[string]any{"message": message}); err != nil {
				return 0, err
			}
		}
	}
	if err := r.Inbox.Ack(ctx, batch.ClaimID); err != nil {
		return 0, err
	}
	acknowledged = true
	return len(batch.Entries), nil
}

func contextInjectedPayload(message domain.AgentInboxMessage, batchID domain.ID, batchIndex, batchSize int) map[string]any {
	content := metadataString(message.Metadata, "display_content", "displayContent")
	if content == "" {
		content = cleanInjectedContext(message.Content)
	}
	payload := map[string]any{
		"messageId":        message.ID,
		"batchId":          batchID,
		"batchIndex":       batchIndex,
		"batchSize":        batchSize,
		"source":           message.Source,
		"role":             message.Role,
		"mode":             message.Mode,
		"title":            injectedContextTitle(message.Source),
		"summary":          injectedContextSummary(content),
		"content":          content,
		"sourceMessageId":  metadataString(message.Metadata, "source_message_id", "sourceMessageId", "message_id", "messageId"),
		"sourceCreatedAt":  metadataValue(message.Metadata, "source_created_at", "sourceCreatedAt"),
		"channel":          metadataString(message.Metadata, "channel"),
		"channelName":      metadataString(message.Metadata, "group_name", "groupName", "channel_name", "channelName"),
		"senderKind":       metadataString(message.Metadata, "sender_kind", "senderKind"),
		"senderId":         metadataString(message.Metadata, "sender_id", "senderId"),
		"senderName":       metadataString(message.Metadata, "sender_name", "senderName", "from_agent_name", "fromAgentName"),
		"senderAppearance": metadataString(message.Metadata, "sender_appearance", "senderAppearance"),
		"contentBlocks":    message.ContentBlocks,
	}
	if payload["sourceMessageId"] == "" {
		payload["sourceMessageId"] = message.ID
	}
	if payload["sourceCreatedAt"] == nil {
		payload["sourceCreatedAt"] = message.CreatedAt
	}
	if attachments := metadataValue(message.Metadata, "attachments"); attachments != nil {
		payload["attachments"] = attachments
	}
	if len(message.Metadata) > 0 {
		payload["metadata"] = message.Metadata
	}
	return payload
}

func metadataString(metadata map[string]any, keys ...string) string {
	value := metadataValue(metadata, keys...)
	text, _ := value.(string)
	return strings.TrimSpace(text)
}

func metadataValue(metadata map[string]any, keys ...string) any {
	for _, key := range keys {
		if value, ok := metadata[key]; ok {
			return value
		}
	}
	return nil
}

func cleanInjectedContext(content string) string {
	content = strings.TrimSpace(content)
	content = strings.TrimSpace(strings.TrimPrefix(content, "<system message>"))
	return content
}

func injectedContextSummary(content string) string {
	const maxRunes = 120
	line := strings.TrimSpace(strings.SplitN(content, "\n", 2)[0])
	runes := []rune(line)
	if len(runes) <= maxRunes {
		return line
	}
	return strings.TrimSpace(string(runes[:maxRunes])) + "…"
}

func injectedContextTitle(source domain.AgentInboxSource) string {
	switch source {
	case domain.AgentInboxSourceEmployeeMessage:
		return "员工消息"
	case domain.AgentInboxSourceCompanyMessage:
		return "跨公司消息"
	case domain.AgentInboxSourceProfileChange:
		return "档案更新"
	case domain.AgentInboxSourceSocialGroupMembers:
		return "群成员快照"
	case domain.AgentInboxSourceSocialGroupMessage:
		return "群聊消息"
	case domain.AgentInboxSourceSchedule:
		return "定时上下文"
	case domain.AgentInboxSourceHumanSteer:
		return "方向调整"
	default:
		return "系统上下文"
	}
}

func isAgentMessageNotice(message domain.Message) bool {
	if len(message.Content) == 0 {
		return false
	}
	var payload struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal([]byte(message.Content[0].Text), &payload); err != nil {
		return false
	}
	return payload.Type == "agent_message_notice"
}

func (r *Runtime) persistAssistantTurn(ctx context.Context, state *domain.AgentState, turn modelTurn) error {
	if r.Extensions != nil {
		settings := domain.DefaultSettings()
		if snapshot := r.snapshot(state); snapshot != nil {
			settings = snapshot.Settings
		}
		text, err := r.Extensions.ProcessAssistantResponse(ctx, extensions.AssistantResponseRequest{
			Conversation: state.Conversation,
			Agent:        state.AgentConfig,
			Run:          state.Run,
			Settings:     settings,
			Text:         turn.Text,
			Final:        false,
		})
		if err != nil {
			return err
		}
		turn.Text = text
	}
	message := domain.Message{
		ID:               domain.NewID("msg"),
		ConversationID:   state.Conversation.ID,
		AgentID:          state.AgentConfig.ID,
		Role:             domain.RoleAssistant,
		Content:          textContent(turn.Text),
		ReasoningContent: turn.Thinking,
		ProviderMetadata: turn.ProviderMetadata,
		ToolCalls:        turn.ToolCalls,
		RunID:            state.Run.ID,
		TurnID:           state.Run.TurnID,
		CreatedAt:        time.Now().UTC(),
	}
	if err := r.Store.AddMessage(ctx, message); err != nil {
		return err
	}
	state.Messages = append(state.Messages, message)
	return nil
}

func (r *Runtime) runTools(ctx context.Context, state *domain.AgentState, calls []domain.ToolCall) (returnErr error) {
	if len(calls) == 0 {
		return nil
	}
	ctx, batchSpan := r.Observer.Start(ctx, "tool.batch", observability.Meta{Kind: "tool_batch", Links: modelOriginLinks(ctx), Attributes: map[string]any{"nocode.tool_count": len(calls)}})
	defer func() { batchSpan.End(observedOutcome(returnErr)) }()
	runLogger(ctx, state).Info("开始执行工具批次", "operation", "tool_batch", "tool_calls", len(calls))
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
				start := time.Now()
				toolCtx, toolSpan := r.Observer.Start(ctx, "tool.call", observability.Meta{Kind: "tool", Links: modelOriginLinks(ctx), Attributes: map[string]any{"nocode.tool_name": call.Name, "nocode.tool_call_id": string(call.ID)}})
				toolSpan.Detail("tool.arguments", call.Arguments)
				results[index] = toolExecutionResult{
					Call:   call,
					Result: r.executeTool(toolCtx, state, coordinator, call),
				}
				result := results[index].Result
				toolSpan.Detail("tool.result", map[string]any{"text": result.Content})
				toolSpan.End(observedToolOutcome(toolCtx, result, nil))
				logger := runLogger(toolCtx, state).With(
					"operation", "tool_call",
					"tool_call_id", call.ID,
					"tool_name", call.Name,
					"result_chars", len(result.Content),
					"is_error", result.IsError,
				)
				if result.IsError {
					logger.Warn("工具调用失败", logging.DurationMS(start), "error_summary", logging.Summary(result.Content, 240))
				} else {
					logger.Info("工具调用完成", logging.DurationMS(start))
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
		persistedResult := result
		persistedResult.TransientImageURL = ""
		persistedResult.TransientContentBlocks = nil
		persistedResult.MailboxReadClaimID = ""
		message := domain.Message{
			ID:             domain.NewID("msg"),
			ConversationID: state.Conversation.ID,
			AgentID:        state.AgentConfig.ID,
			Role:           domain.RoleTool,
			Content:        textContent(persistedResult.Content),
			ToolResult:     &persistedResult,
			RunID:          state.Run.ID,
			TurnID:         state.Run.TurnID,
			CreatedAt:      time.Now().UTC(),
		}
		if err := r.Store.AddMessage(durableContext(ctx), message); err != nil {
			if result.MailboxReadClaimID != "" {
				_ = r.Store.ReleaseMailboxReadClaim(context.Background(), result.MailboxReadClaimID)
			}
			return err
		}
		if result.MailboxReadClaimID != "" {
			if err := r.Store.FinalizeMailboxReadClaim(durableContext(ctx), result.MailboxReadClaimID, time.Now().UTC()); err != nil {
				return err
			}
		}
		state.Messages = append(state.Messages, message)
		if transient := transientImageMessage(state, item.Call, result); transient.ID != "" {
			state.Messages = append(state.Messages, transient)
		}
		r.addMessageToTokenLedger(ctx, state, message)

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
		if err := r.publishToolImagePreview(durableContext(ctx), state, item.Call, result); err != nil {
			return err
		}
		if !result.IsError && (item.Call.Name == "write" || item.Call.Name == "edit") {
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

func transientImageMessage(state *domain.AgentState, call domain.ToolCall, result domain.ToolResult) domain.Message {
	if result.IsError {
		return domain.Message{}
	}
	blocks := append([]domain.ContentBlock(nil), result.TransientContentBlocks...)
	if imageURL := strings.TrimSpace(result.TransientImageURL); imageURL != "" {
		blocks = append(blocks, domain.ContentBlock{Type: domain.ContentImageURL, ImageURL: imageURL})
	}
	if len(blocks) == 0 {
		return domain.Message{}
	}
	toolName := result.Name
	if toolName == "" {
		toolName = call.Name
	}
	return domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: state.Conversation.ID,
		AgentID:        state.AgentConfig.ID,
		Role:           domain.RoleUser,
		Content: append([]domain.ContentBlock{{
			Type: domain.ContentText,
			Text: fmt.Sprintf("工具 %s 刚返回了需要结合分析的图片，请基于这些图片继续处理；如果当前模型不支持图片输入，请明确说明。", toolName),
		}}, blocks...),
		RunID:     state.Run.ID,
		CreatedAt: time.Now().UTC(),
	}
}

func durableContext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	if ctx.Err() == nil {
		return ctx
	}
	return context.WithoutCancel(ctx)
}

func (r *Runtime) executeTool(ctx context.Context, state *domain.AgentState, coordinator *toolRunCoordinator, call domain.ToolCall) domain.ToolResult {
	if r.Tools == nil {
		return toolError(call, "没有可用的工具注册表")
	}
	tool, ok := r.Tools.Get(call.Name)
	if !ok {
		return toolError(call, fmt.Sprintf("工具 %q 未注册", call.Name))
	}
	if !r.agentAllowsTool(state, call.Name) {
		return toolError(call, fmt.Sprintf("Agent %s 未启用工具 %q", state.AgentConfig.ID, call.Name))
	}
	spec := tool.Spec()
	if spec.PermissionMode == tools.PermissionAsk && state.ToolPermissionMode != ToolPermissionFullAccess && !r.hasRunToolGrant(state.Run.ID, call.Name) {
		resources := []domain.PermissionResource{{Kind: domain.PermissionResourceTool, Tool: call.Name}}
		decision, err := r.decideTool(ctx, state, coordinator, call, spec, resources, spec.Description)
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
		if decision.Scope == domain.PermissionGrantRun {
			r.addRunPermissionGrants(state.Run.ID, resources)
		}
	}
	exec, err := r.toolExecution(ctx, state, call)
	if err != nil {
		return toolError(call, err.Error())
	}
	result, err := r.executeObservedTool(ctx, tool, exec, 1)
	if resources, justification, required := tools.RequiredPermissions(err); required && state.ToolPermissionMode != ToolPermissionFullAccess {
		decision, decisionErr := r.decideTool(ctx, state, coordinator, call, spec, resources, justification)
		if decisionErr != nil {
			return toolError(call, decisionErr.Error())
		}
		if !decision.Allowed {
			reason := decision.Reason
			if reason == "" {
				reason = "资源访问未被授权"
			}
			return toolError(call, reason)
		}
		if decision.Scope == domain.PermissionGrantRun {
			r.addRunPermissionGrants(state.Run.ID, resources)
		}
		exec.PermissionGrants = mergePermissionResources(exec.PermissionGrants, resources)
		result, err = r.executeObservedTool(ctx, tool, exec, 2)
	}
	if err != nil {
		return toolError(call, err.Error())
	}
	return result
}

func (r *Runtime) toolExecution(ctx context.Context, state *domain.AgentState, call domain.ToolCall) (tools.Execution, error) {
	settings := domain.DefaultSettings()
	var skillEntries []resources.SkillEntry
	if snapshot := r.snapshot(state); snapshot != nil {
		settings = snapshot.Settings
		skillEntries = append([]resources.SkillEntry(nil), snapshot.SkillEntries...)
	} else if r.Store != nil {
		loaded, err := r.Store.GetSettings(ctx)
		if err != nil {
			return tools.Execution{}, fmt.Errorf("读取设置失败: %w", err)
		}
		settings = loaded
	}
	return tools.Execution{
		Call:                   call,
		Conversation:           state.Conversation,
		AgentConfig:            state.AgentConfig,
		WorkspacePath:          state.Conversation.WorkspacePath,
		WorkspaceRoots:         append([]string(nil), state.Conversation.WorkspaceRoots...),
		SkillEntries:           skillEntries,
		ExplicitSkillNames:     explicitSkillNames(state),
		ToolPermissionMode:     state.ToolPermissionMode,
		PermissionGrants:       r.permissionGrantsForRun(state.Run.ID),
		RunID:                  state.Run.ID,
		Proxy:                  settings.Proxy,
		Store:                  r.Store,
		PublishEvent:           r.publish,
		DeleteSession:          r.DeleteSession,
		TeamTaskChanged:        r.TeamTaskChanged,
		DispatchTeamTask:       r.DispatchTeamTask,
		NotifyTeamTaskAssignee: r.NotifyTeamTaskAssignee,
	}, nil
}

func explicitSkillNames(state *domain.AgentState) []string {
	if state == nil || state.TriggerMessageID == "" {
		return nil
	}
	for _, message := range state.Messages {
		if message.ID != state.TriggerMessageID || message.Role != domain.RoleUser {
			continue
		}
		fields := strings.Fields(messageText(message))
		if len(fields) == 0 || !strings.HasPrefix(fields[0], "/") {
			return nil
		}
		name := strings.TrimSpace(strings.TrimPrefix(fields[0], "/"))
		name = strings.TrimRight(name, ":：,，。.!！?？")
		if name != "" {
			return []string{name}
		}
		return nil
	}
	return nil
}

func normalizeToolPermissionMode(mode string) string {
	switch strings.TrimSpace(mode) {
	case ToolPermissionDefault:
		return ToolPermissionDefault
	case ToolPermissionFullAccess:
		return ToolPermissionFullAccess
	default:
		return ToolPermissionFullAccess
	}
}

func (r *Runtime) decideTool(ctx context.Context, state *domain.AgentState, coordinator *toolRunCoordinator, call domain.ToolCall, spec tools.Spec, resources []domain.PermissionResource, justification string) (permissions.Decision, error) {
	request := permissions.Request{
		ID:             domain.NewID("perm"),
		RunID:          state.Run.ID,
		ConversationID: state.Conversation.ID,
		AgentID:        state.AgentConfig.ID,
		ToolCall:       call,
		ToolSpec:       permissionToolSpec(spec),
		Resources:      append([]domain.PermissionResource(nil), resources...),
		Justification:  strings.TrimSpace(justification),
		WorkspacePath:  state.Conversation.WorkspacePath,
		CreatedAt:      time.Now().UTC(),
	}
	if err := r.publish(ctx, domain.EventToolPermissionRequired, state.Run.ID, map[string]any{
		"permissionId":  request.ID,
		"toolCallId":    call.ID,
		"name":          call.Name,
		"arguments":     call.Arguments,
		"toolSpec":      spec,
		"resources":     resources,
		"justification": strings.TrimSpace(justification),
	}); err != nil {
		return permissions.Decision{}, err
	}
	if r.Permissions == nil {
		return permissions.Decision{Allowed: false, Reason: "缺少权限服务"}, nil
	}
	if err := r.enterPermissionWait(ctx, state, coordinator); err != nil {
		return permissions.Decision{}, err
	}
	permissionCtx, permissionSpan := r.Observer.Start(ctx, "permission.wait", observability.Meta{Kind: "permission", Attributes: map[string]any{"nocode.tool_name": call.Name, "nocode.tool_call_id": string(call.ID)}})
	finishWait := beginObservedPermissionWait(ctx)
	decision, err := r.Permissions.Decide(permissionCtx, request)
	finishWait()
	permissionOutcome := observedOutcome(err)
	if err == nil && !decision.Allowed {
		permissionOutcome.Status, permissionOutcome.ErrorType = "failed", "permission_denied"
	}
	permissionSpan.SetAttributes(map[string]any{"nocode.permission_allowed": decision.Allowed, "nocode.permission_scope": string(decision.Scope)})
	permissionSpan.End(permissionOutcome)
	if restoreErr := r.leavePermissionWait(ctx, state, coordinator); restoreErr != nil && err == nil {
		err = restoreErr
	}
	if err == nil {
		if decision.Allowed && decision.Scope == "" {
			decision.Scope = domain.PermissionGrantOnce
		}
		eventType := domain.EventToolPermissionRejected
		if decision.Allowed {
			eventType = domain.EventToolPermissionApproved
		}
		if publishErr := r.publish(ctx, eventType, state.Run.ID, map[string]any{
			"permissionId": request.ID,
			"toolCallId":   call.ID,
			"name":         call.Name,
			"reason":       decision.Reason,
			"scope":        decision.Scope,
		}); publishErr != nil {
			return permissions.Decision{}, publishErr
		}
	}
	return decision, err
}

func permissionToolSpec(spec tools.Spec) permissions.ToolSpec {
	return permissions.ToolSpec{
		Name:           spec.Name,
		Description:    spec.Description,
		Parameters:     spec.Parameters,
		PermissionMode: string(spec.PermissionMode),
	}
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
	if err := r.Store.UpdateRun(ctx, state.Run); err != nil {
		return err
	}
	return r.syncTurnState(ctx, state.Run)
}

func (r *Runtime) syncTurnState(ctx context.Context, run domain.Run) error {
	if run.TurnID == "" {
		return errors.New("运行缺少会话轮次")
	}
	turn, err := r.Store.GetConversationTurn(ctx, run.TurnID)
	if err != nil {
		return err
	}
	turn.Status = run.Status
	turn.StartedAt = run.StartedAt
	turn.FinishedAt = run.FinishedAt
	turn.Error = run.Error
	return r.Store.UpdateConversationTurn(ctx, turn)
}

func (r *Runtime) clearSensitiveUserTurn(ctx context.Context, state *domain.AgentState) error {
	if r == nil || r.Store == nil || state == nil || state.Run.TurnID == "" {
		return nil
	}
	turn, err := r.Store.GetConversationTurn(ctx, state.Run.TurnID)
	if err != nil || turn.TriggerMessageID == "" {
		return err
	}
	replacement := domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: state.Conversation.ID,
		AgentID:        state.AgentConfig.ID,
		Role:           domain.RoleUser,
		Content:        textContent(sensitiveTurnClearedMessage),
		RunID:          state.Run.ID,
		TurnID:         state.Run.TurnID,
		CreatedAt:      time.Now().UTC(),
	}
	replacement.TurnID = state.Run.TurnID
	if err := r.Store.ReplaceAgentMessagesFrom(ctx, state.Conversation.ID, state.AgentConfig.ID, turn.TriggerMessageID, replacement); err != nil {
		return err
	}
	messages, err := r.Store.ListAgentMessages(ctx, state.Conversation.ID, state.AgentConfig.ID)
	if err != nil {
		return err
	}
	state.Messages = messages
	state.RunContextSnapshot.Messages = messages
	state.RunContextSnapshot.SourceMessageCount = len(messages)
	if err := r.publish(ctx, domain.EventMessageAdded, state.Run.ID, map[string]any{"message": replacement}); err != nil {
		return err
	}
	return nil
}

func isModelContentRejectedError(text string) bool {
	lowered := strings.ToLower(text)
	return strings.Contains(lowered, "content exists risk") ||
		strings.Contains(lowered, "content existsrisk") ||
		strings.Contains(lowered, "content_filter") ||
		strings.Contains(lowered, "content filter") ||
		strings.Contains(lowered, "moderation") ||
		strings.Contains(lowered, "safety")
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
		if err := r.syncTurnState(ctx, state.Run); err != nil {
			return err
		}
	}
	r.createRunNotice(ctx, state)
	runLogger(ctx, state).Error("Agent run 失败",
		"operation", "run_fail",
		"iterations", state.Iteration+1,
		"tool_calls", state.ToolCalls,
		"duration_ms", runDurationMilliseconds(state.Run),
		logging.ErrorAttr(cause),
	)
	if err := r.publish(ctx, domain.EventRunFailed, state.Run.ID, map[string]any{
		"error": cause.Error(),
	}); err != nil {
		return err
	}
	r.finishRunContext(ctx, state)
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
		if err := r.syncTurnState(ctx, state.Run); err != nil {
			return err
		}
	}
	r.createRunNotice(ctx, state)
	runLogger(ctx, state).Warn("Agent run 已取消",
		"operation", "run_cancel",
		"duration_ms", runDurationMilliseconds(state.Run),
		logging.ErrorAttr(cause),
	)
	if err := r.publish(ctx, domain.EventRunCancelled, state.Run.ID, map[string]any{
		"error": cause.Error(),
	}); err != nil {
		return err
	}
	r.finishRunContext(ctx, state)
	return cause
}

func (r *Runtime) createRunNotice(ctx context.Context, state *domain.AgentState) {
	if r.Notices == nil {
		return
	}
	_ = r.Notices.RunFinished(durableContext(ctx), state.Conversation, state.Run)
}

func runLogger(ctx context.Context, state *domain.AgentState) *slog.Logger {
	logger := logging.Component("runtime")
	if ctx != nil {
		fields := strings.Split(observability.Traceparent(ctx), "-")
		if len(fields) == 4 {
			logger = logger.With("trace_id", fields[1], "span_id", fields[2])
		}
	}
	if state == nil {
		return logger
	}
	return logger.With(
		"run_id", state.Run.ID,
		"conversation_id", state.Conversation.ID,
		"agent_id", state.AgentConfig.ID,
	)
}

func runDurationMilliseconds(run domain.Run) int64 {
	start := run.StartedAt
	if start.IsZero() {
		start = run.CreatedAt
	}
	if start.IsZero() || run.FinishedAt.IsZero() {
		return 0
	}
	return run.FinishedAt.Sub(start).Milliseconds()
}

func (r *Runtime) publish(ctx context.Context, eventType domain.EventType, runID domain.ID, payload any) error {
	conversationID := domain.ID("")
	if value, ok := r.runConversationIDs.Load(runID); ok {
		if id, ok := value.(domain.ID); ok {
			conversationID = id
		}
	}
	event := domain.Event{
		ID:             domain.NewID("evt"),
		Type:           eventType,
		RunID:          runID,
		ConversationID: conversationID,
		Payload:        payload,
		CreatedAt:      time.Now().UTC(),
	}
	if r.EventLog != nil && persistEvent(eventType) {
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

func (r *Runtime) publishToolImagePreview(ctx context.Context, state *domain.AgentState, call domain.ToolCall, result domain.ToolResult) error {
	if result.IsError || r.Events == nil {
		return nil
	}
	images := make([]string, 0, len(result.TransientContentBlocks)+1)
	if imageURL := strings.TrimSpace(result.TransientImageURL); imageURL != "" {
		images = append(images, imageURL)
	}
	for _, block := range result.TransientContentBlocks {
		if block.Type == domain.ContentImageURL && strings.TrimSpace(block.ImageURL) != "" {
			images = append(images, strings.TrimSpace(block.ImageURL))
		}
	}
	if len(images) == 0 {
		return nil
	}
	publisher, ok := r.Events.(events.LivePublisher)
	if !ok {
		return nil
	}
	toolName := result.Name
	if toolName == "" {
		toolName = call.Name
	}
	for index, imageURL := range images {
		if err := publisher.PublishLive(ctx, domain.Event{
			ID:             domain.NewID("evt"),
			Type:           domain.EventToolImage,
			RunID:          state.Run.ID,
			ConversationID: state.Conversation.ID,
			Payload: map[string]any{
				"toolCallId": result.ToolCallID,
				"name":       toolName,
				"imageUrl":   imageURL,
				"imageIndex": index,
				"imageCount": len(images),
				"agentId":    state.AgentConfig.ID,
			},
			CreatedAt: time.Now().UTC(),
		}); err != nil {
			return err
		}
	}
	return nil
}

func persistEvent(eventType domain.EventType) bool {
	switch eventType {
	case domain.EventAssistantDelta, domain.EventAssistantThinking, domain.EventToolImage:
		return false
	default:
		return true
	}
}

func (r *Runtime) toolSpecs(state *domain.AgentState) []llm.ToolSpec {
	if snapshot := r.snapshot(state); snapshot != nil {
		return append([]llm.ToolSpec(nil), snapshot.ToolSpecs...)
	}
	var specs []tools.Spec
	if r.Tools != nil {
		for _, spec := range r.Tools.List() {
			if agentAllowsToolSpec(state.AgentConfig.Toolbox, spec) {
				specs = append(specs, spec)
			}
		}
	}
	return llmToolSpecs(specs)
}

func agentAllowsCapability(toolbox domain.AgentToolboxConfig, name string) bool {
	if strings.TrimSpace(name) == "" {
		return false
	}
	if toolboxDisables(toolbox, name) {
		return false
	}
	if toolboxHasWildcard(toolbox) {
		return true
	}
	set := normalizeToolSet(expandAgentToolbox(toolbox))
	return set[name]
}

func agentAllowsToolSpec(toolbox domain.AgentToolboxConfig, spec tools.Spec) bool {
	if spec.CompanyWide {
		for _, disabled := range toolbox.DisabledMCPServers {
			if strings.TrimSpace(disabled) == strings.TrimSpace(spec.CompanyScope) {
				return false
			}
		}
		return true
	}
	return agentAllowsCapability(toolbox, spec.Name)
}

func agentAllowsNamedCapability(enabled []string, name string) bool {
	if strings.TrimSpace(name) == "" {
		return false
	}
	set := normalizeToolSet(enabled)
	return set["*"] || set[name]
}

func (r *Runtime) agentAllowsTool(state *domain.AgentState, name string) bool {
	if strings.TrimSpace(name) == "" {
		return false
	}
	if snapshot := r.snapshot(state); snapshot != nil {
		return snapshot.EnabledTools["*"] || snapshot.EnabledTools[name]
	}
	if r.Tools != nil {
		if tool, ok := r.Tools.Get(name); ok {
			return agentAllowsToolSpec(state.AgentConfig.Toolbox, tool.Spec())
		}
	}
	return agentAllowsCapability(state.AgentConfig.Toolbox, name)
}

func normalizeToolSet(names []string) map[string]bool {
	set := make(map[string]bool, len(names))
	for _, raw := range names {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		set[name] = true
	}
	return set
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

func (r *Runtime) prepareRunSnapshot(ctx context.Context, state *domain.AgentState) error {
	settings := domain.DefaultSettings()
	if r.Store != nil {
		loaded, err := r.Store.GetSettings(ctx)
		if err != nil {
			return fmt.Errorf("读取设置失败: %w", err)
		}
		settings = loaded
	}
	enabledTools := map[string]bool{}
	extensionTools := map[string]bool{}
	extensionToolNames := map[string]bool{}
	if r.Extensions != nil {
		registeredExtensionTools, err := r.Extensions.Tools()
		if err != nil {
			return err
		}
		for _, tool := range registeredExtensionTools {
			if tool == nil {
				continue
			}
			if name := strings.TrimSpace(tool.Spec().Name); name != "" {
				extensionToolNames[name] = true
			}
		}
		extensionTools = r.Extensions.EnabledToolNames(ctx, extensions.ToolRequest{
			Conversation: state.Conversation,
			Agent:        state.AgentConfig,
			Settings:     settings,
		})
	}
	var specs []tools.Spec
	if r.Tools != nil {
		for _, spec := range r.Tools.List() {
			allowed := agentAllowsToolSpec(state.AgentConfig.Toolbox, spec)
			if extensionToolNames[spec.Name] {
				// 扩展工具只能由扩展自己的功能开关启停，员工工具箱不能覆盖。
				allowed = extensionTools[spec.Name]
			}
			if allowed {
				enabledTools[spec.Name] = true
				specs = append(specs, spec)
			}
		}
	}
	skillEntries, err := resources.DiscoverSkillEntries(state.Conversation.WorkspacePath)
	if err != nil {
		skillEntries = nil
	}
	if r.Extensions != nil {
		extensionSkills, extensionErr := r.Extensions.ContributeSkills(ctx, extensions.SkillRequest{
			Conversation: state.Conversation,
			Agent:        state.AgentConfig,
			Settings:     settings,
		})
		if extensionErr != nil {
			return extensionErr
		}
		skillEntries = append(skillEntries, extensionSkills...)
	}
	r.runSnapshots.Store(state.Run.ID, &runSnapshot{
		Settings:     settings,
		EnabledTools: enabledTools,
		ToolSpecs:    llmToolSpecs(specs),
		SkillEntries: append([]resources.SkillEntry(nil), skillEntries...),
		SkillListing: skillListingFromEntries(skillEntries, state.AgentConfig),
		TokenLedger:  tokenLedger{ContextWindow: state.ContextWindow},
	})
	return nil
}

func expandAgentToolbox(toolbox domain.AgentToolboxConfig) []string {
	return toolcatalog.ExpandTools(toolcatalog.Toolbox{
		ToolGroups:    toolbox.ToolGroups,
		Tools:         toolbox.Tools,
		DisabledTools: toolbox.DisabledTools,
	})
}

func toolboxHasWildcard(toolbox domain.AgentToolboxConfig) bool {
	for _, name := range toolbox.Tools {
		if strings.TrimSpace(name) == "*" {
			return true
		}
	}
	return false
}

func toolboxDisables(toolbox domain.AgentToolboxConfig, name string) bool {
	for _, disabled := range toolbox.DisabledTools {
		if strings.TrimSpace(disabled) == name {
			return true
		}
	}
	return false
}

func (r *Runtime) snapshot(state *domain.AgentState) *runSnapshot {
	if state == nil || state.Run.ID == "" {
		return nil
	}
	value, ok := r.runSnapshots.Load(state.Run.ID)
	if !ok {
		return nil
	}
	snapshot, _ := value.(*runSnapshot)
	return snapshot
}

func (r *Runtime) freezeRunModel(ctx context.Context, state *domain.AgentState) {
	state.ModelName = r.initialModelName(ctx, state)
	state.ContextWindow = r.initialContextWindow(ctx, state, state.ModelName)
	state.ReasoningEffort = r.initialReasoningEffort(ctx, state)
	if snapshot := r.snapshot(state); snapshot != nil {
		snapshot.TokenLedger.ContextWindow = state.ContextWindow
	}
}

func (r *Runtime) initialContextWindow(ctx context.Context, state *domain.AgentState, modelName string) int64 {
	if r.ContextWindow > 0 {
		return r.ContextWindow
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	proxy := domain.ProxySettings{}
	if snapshot := r.snapshot(state); snapshot != nil {
		proxy = snapshot.Settings.Proxy
	}
	if contextWindow, ok, err := modelcatalog.LookupContextWindow(lookupCtx, httpclient.New(proxy, 3*time.Second), modelName); err == nil && ok {
		return contextWindow
	}
	return 0
}

func (r *Runtime) initialModelName(ctx context.Context, state *domain.AgentState) string {
	if state.AgentConfig.ModelName != "" {
		return state.AgentConfig.ModelName
	}
	if r.DefaultModel != "" {
		return r.DefaultModel
	}
	if snapshot := r.snapshot(state); snapshot != nil {
		return snapshot.Settings.Model.DefaultModel
	}
	return ""
}

func (r *Runtime) initialReasoningEffort(ctx context.Context, state *domain.AgentState) string {
	if state.AgentConfig.ReasoningEffort != "" {
		return state.AgentConfig.ReasoningEffort
	}
	if state.Conversation.ReasoningEffort != "" {
		return state.Conversation.ReasoningEffort
	}
	if r.DefaultReasoningEffort != "" {
		return r.DefaultReasoningEffort
	}
	if snapshot := r.snapshot(state); snapshot != nil {
		return snapshot.Settings.Model.DefaultReasoningEffort
	}
	return ""
}

func (r *Runtime) modelName(state *domain.AgentState) string {
	if state.ModelName != "" {
		return state.ModelName
	}
	if state.AgentConfig.ModelName != "" {
		return state.AgentConfig.ModelName
	}
	if r.DefaultModel != "" {
		return r.DefaultModel
	}
	return ""
}

func (r *Runtime) reasoningEffort(state *domain.AgentState) string {
	if state.ReasoningEffort != "" {
		return state.ReasoningEffort
	}
	if state.AgentConfig.ReasoningEffort != "" {
		return state.AgentConfig.ReasoningEffort
	}
	if state.Conversation.ReasoningEffort != "" {
		return state.Conversation.ReasoningEffort
	}
	return r.DefaultReasoningEffort
}

func (r *Runtime) limits() Limits {
	limits := r.Limits
	if limits.MaxModelRetries < 0 {
		limits.MaxModelRetries = 0
	} else if limits.MaxModelRetries == 0 {
		limits.MaxModelRetries = defaultMaxModelRetries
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
