package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/llm"
	"nocode_go/internal/observability"
)

// ContextCompressor 负责在模型调用前压缩和裁剪上下文消息。
type ContextCompressor interface {
	Compress(ctx context.Context, runtime *Runtime, state *domain.AgentState, messages []domain.Message, config ContextCompressionConfig) (ContextCompressionResult, error)
}

// DefaultContextCompressor 执行默认上下文整理策略。
type DefaultContextCompressor struct {
	Strategies []ContextCompressionStrategy
}

// ContextCompressionStrategy 是一层可插拔的上下文压缩策略。
type ContextCompressionStrategy interface {
	Name() string
	Compress(ctx context.Context, input CompressionStrategyInput) (CompressionStrategyResult, error)
}

// CompressionStrategyInput 描述一次策略执行需要的上下文。
type CompressionStrategyInput struct {
	Runtime       *Runtime
	State         *domain.AgentState
	Messages      []domain.Message
	Config        ContextCompressionConfig
	Window        ModelCallWindow
	PreTokens     int
	TriggerTokens int
}

// CompressionStrategyResult 描述策略执行结果。
type CompressionStrategyResult struct {
	Messages       []domain.Message
	Summary        string
	SummaryMessage domain.Message
	FailureReason  string
	Done           bool
	Changed        bool
	PostTokens     int
}

// ContextCompressionResult 描述压缩前后的完整结果，供自动和手动路径安装、持久化和展示。
type ContextCompressionResult struct {
	Messages               []domain.Message
	Summary                string
	SummaryMessage         domain.Message
	Strategy               string
	PreTokens              int
	PostTokens             int
	ContextWindow          int
	SummarizedMessageCount int
	ThroughMessageID       domain.ID
	Changed                bool
	Persisted              bool
	StrategyFailureReason  string
}

// ModelCallWindow 是按最近模型调用切出的上下文窗口。
type ModelCallWindow struct {
	Stable []domain.Message
	Older  []domain.Message
	Recent []domain.Message
}

// Compress 返回压缩后模型视图和 checkpoint 持久化所需的完整结果。
func (c DefaultContextCompressor) Compress(ctx context.Context, runtime *Runtime, state *domain.AgentState, messages []domain.Message, config ContextCompressionConfig) (finalResult ContextCompressionResult, returnErr error) {
	if err := ctx.Err(); err != nil {
		return ContextCompressionResult{}, err
	}
	config = normalizeContextCompressionConfig(config, runtime, state)
	triggerTokens := int(float64(config.ContextWindow) * config.TriggerTokenPercent)
	current := append([]domain.Message(nil), messages...)
	preTokens, err := estimateMessageTokens(ctx, current)
	if err != nil {
		return ContextCompressionResult{}, err
	}
	overall := ContextCompressionResult{
		Messages:      current,
		PreTokens:     preTokens,
		PostTokens:    preTokens,
		ContextWindow: config.ContextWindow,
	}
	if triggerTokens <= 0 || (!config.Force && preTokens < triggerTokens) {
		return overall, nil
	}
	if config.Force {
		window := splitMessagesBeforeRecentModelCalls(ctx, current, config.KeepRecentModelCalls)
		if len(window.Older) == 0 {
			return overall, nil
		}
	}
	ctx = observability.WithPurpose(ctx, "compaction")
	var observer *observability.Service
	if runtime != nil {
		observer = runtime.Observer
	}
	ctx, span := observer.Start(ctx, "context.compaction", observability.Meta{Kind: "compaction", Purpose: "compaction", Attributes: map[string]any{"nocode.context_tokens_before": preTokens, "nocode.forced": config.Force}})
	defer func() {
		span.SetAttributes(map[string]any{"nocode.context_tokens_after": finalResult.PostTokens, "nocode.compaction_strategy": finalResult.Strategy})
		span.End(observedOutcome(returnErr))
	}()
	for _, strategy := range c.contextCompressionStrategies() {
		window := splitMessagesBeforeRecentModelCalls(ctx, current, config.KeepRecentModelCalls)
		strategyName := strategy.Name()
		input := CompressionStrategyInput{
			Runtime:       runtime,
			State:         state,
			Messages:      current,
			Config:        config,
			Window:        window,
			PreTokens:     preTokens,
			TriggerTokens: triggerTokens,
		}
		strategyResult, err := strategy.Compress(ctx, input)
		if err != nil {
			return ContextCompressionResult{}, err
		}
		if len(strategyResult.Messages) > 0 {
			current = strategyResult.Messages
		}
		if strategyResult.PostTokens > 0 {
			preTokens = strategyResult.PostTokens
		} else {
			preTokens, err = estimateMessageTokens(ctx, current)
			if err != nil {
				return ContextCompressionResult{}, err
			}
		}
		if strategyResult.Changed || strategyResult.FailureReason != "" {
			resultSummary := ContextCompressionResult{
				Messages:              current,
				Summary:               strategyResult.Summary,
				SummaryMessage:        strategyResult.SummaryMessage,
				Strategy:              strategyName,
				PreTokens:             overall.PreTokens,
				PostTokens:            preTokens,
				ContextWindow:         config.ContextWindow,
				Changed:               strategyResult.Changed,
				StrategyFailureReason: strategyResult.FailureReason,
			}
			if strategyResult.Summary != "" && len(window.Older) > 0 {
				resultSummary.SummarizedMessageCount = len(window.Older)
				resultSummary.ThroughMessageID = window.Older[len(window.Older)-1].ID
			}
			overall = resultSummary
		} else {
			overall.Messages = current
			overall.PostTokens = preTokens
		}
		if strategyResult.Done {
			return overall, nil
		}
	}
	overall.Messages = current
	overall.PostTokens = preTokens
	return overall, nil
}

func (c DefaultContextCompressor) contextCompressionStrategies() []ContextCompressionStrategy {
	if len(c.Strategies) > 0 {
		return c.Strategies
	}
	return []ContextCompressionStrategy{
		ToolResultPruneStrategy{},
		LLMSummaryStrategy{},
		DropOldMessagesStrategy{},
	}
}

func normalizeContextCompressionConfig(config ContextCompressionConfig, runtime *Runtime, state *domain.AgentState) ContextCompressionConfig {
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
	if config.KeepRecentModelCalls <= 0 {
		config.KeepRecentModelCalls = defaultKeepRecentModelCalls
	}
	if config.MicroPruneMinSavingsTokens <= 0 {
		config.MicroPruneMinSavingsTokens = defaultMicroPruneMinSavingsTokens
	}
	if config.LLMSummaryMaxRetries < 0 {
		config.LLMSummaryMaxRetries = 0
	}
	if config.LLMSummaryMaxRetries == 0 {
		config.LLMSummaryMaxRetries = defaultLLMSummaryMaxRetries
	}
	return config
}

// ToolResultPruneStrategy 裁剪旧的可恢复工具结果。
type ToolResultPruneStrategy struct{}

func (ToolResultPruneStrategy) Name() string { return "tool_result_prune" }

func (ToolResultPruneStrategy) Compress(ctx context.Context, input CompressionStrategyInput) (CompressionStrategyResult, error) {
	if len(input.Window.Older) == 0 {
		return CompressionStrategyResult{Messages: input.Messages, PostTokens: input.PreTokens}, nil
	}
	ids, err := collectToolIDsToPrune(ctx, input.Window.Older, microPruneCompressibleToolSet(), 0)
	if err != nil {
		return CompressionStrategyResult{}, err
	}
	if len(ids) == 0 {
		return CompressionStrategyResult{Messages: input.Messages, PostTokens: input.PreTokens}, nil
	}
	prunedOlder, err := pruneToolResults(ctx, input.Window.Older, ids)
	if err != nil {
		return CompressionStrategyResult{}, err
	}
	pruned := joinCompressionWindow(input.Window.Stable, prunedOlder, input.Window.Recent)
	postTokens, err := estimateMessageTokens(ctx, pruned)
	if err != nil {
		return CompressionStrategyResult{}, err
	}
	saved := input.PreTokens - postTokens
	done := postTokens < input.TriggerTokens && saved >= input.Config.MicroPruneMinSavingsTokens
	return CompressionStrategyResult{Messages: pruned, Done: done, Changed: true, PostTokens: postTokens}, nil
}

func microPruneCompressibleToolSet() map[string]bool {
	return map[string]bool{
		"read":      true,
		"grep":      true,
		"glob":      true,
		"bash":      true,
		"web_fetch": true,
	}
}

// LLMSummaryStrategy 使用普通模型总结旧上下文，并返回可持久化的摘要和截止点信息。
type LLMSummaryStrategy struct{}

func (LLMSummaryStrategy) Name() string { return "llm_summary" }

func (LLMSummaryStrategy) Compress(ctx context.Context, input CompressionStrategyInput) (CompressionStrategyResult, error) {
	if input.Runtime == nil || input.Runtime.LLM == nil || input.State == nil || len(input.Window.Older) == 0 {
		return CompressionStrategyResult{Messages: input.Messages, PostTokens: input.PreTokens, FailureReason: "缺少可用的摘要模型或旧上下文"}, nil
	}
	var summary string
	var err error
	for attempt := 0; attempt <= input.Config.LLMSummaryMaxRetries; attempt++ {
		summary, err = summarizeOlderContextWithLLM(ctx, input.Runtime, input.State, input.Window.Older)
		if err == nil && strings.TrimSpace(summary) != "" {
			out := summaryContextMessages(input.State, input.Window, summary)
			postTokens, tokenErr := estimateMessageTokens(ctx, out)
			if tokenErr != nil {
				return CompressionStrategyResult{}, tokenErr
			}
			return CompressionStrategyResult{
				Messages: out, Summary: summary, SummaryMessage: out[len(input.Window.Stable)],
				Done: true, Changed: true, PostTokens: postTokens,
			}, nil
		}
		if err := ctx.Err(); err != nil {
			return CompressionStrategyResult{}, err
		}
	}
	reason := "大模型返回了空摘要"
	if err != nil {
		reason = err.Error()
	}
	return CompressionStrategyResult{Messages: input.Messages, PostTokens: input.PreTokens, FailureReason: reason}, nil
}

// DropOldMessagesStrategy 是最后保底策略，只保留最近模型调用窗口。
type DropOldMessagesStrategy struct{}

func (DropOldMessagesStrategy) Name() string { return "drop_old_messages" }

func (DropOldMessagesStrategy) Compress(ctx context.Context, input CompressionStrategyInput) (CompressionStrategyResult, error) {
	if input.State == nil {
		return CompressionStrategyResult{Messages: input.Messages, Done: true, PostTokens: input.PreTokens}, nil
	}
	out := append([]domain.Message(nil), input.Window.Stable...)
	out = append(out, domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: input.State.Conversation.ID,
		AgentID:        input.State.AgentConfig.ID,
		Role:           domain.RoleUser,
		Content:        textContent("<context_summary>\n早期上下文已省略：上下文摘要生成失败。请只依据当前可见的最近上下文继续任务。\n</context_summary>"),
		CreatedAt:      time.Now().UTC(),
	})
	out = append(out, input.Window.Recent...)
	postTokens, err := estimateMessageTokens(ctx, out)
	if err != nil {
		return CompressionStrategyResult{}, err
	}
	return CompressionStrategyResult{Messages: out, Done: true, Changed: true, PostTokens: postTokens}, nil
}

func summarizeOlderContextWithLLM(ctx context.Context, runtime *Runtime, state *domain.AgentState, older []domain.Message) (result string, returnErr error) {
	prompt := domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: state.Conversation.ID,
		AgentID:        state.AgentConfig.ID,
		Role:           domain.RoleUser,
		Content: textContent(`请压缩以上旧上下文，生成给后续模型调用使用的中文摘要。
要求：
- 保留用户目标、关键决定、已完成动作、未完成任务、文件路径、错误和下一步。
- 不要编造未出现的信息。
- 只输出摘要正文。`),
		CreatedAt: time.Now().UTC(),
	}
	requestMessages := append([]domain.Message(nil), older...)
	requestMessages = append(requestMessages, prompt)
	stream, err := runtime.LLM.Stream(observability.WithPurpose(ctx, "compaction"), llm.Request{
		Model:           runtime.modelName(state),
		ReasoningEffort: runtime.reasoningEffort(state),
		Messages:        requestMessages,
	})
	if err != nil {
		return "", err
	}
	defer stream.Close()
	defer func() { llm.FailStream(stream, returnErr) }()
	var builder strings.Builder
	for {
		chunk, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", err
		}
		if chunk.Type == llm.ChunkText {
			builder.WriteString(chunk.Text)
		}
		if chunk.Type == llm.ChunkDone {
			break
		}
	}
	text := strings.TrimSpace(builder.String())
	if text == "" {
		return "", fmt.Errorf("LLM 兜底总结为空")
	}
	return text, nil
}
