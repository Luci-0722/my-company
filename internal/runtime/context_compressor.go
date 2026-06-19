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
	"nocode_go/internal/memory"
)

// ContextCompressor 负责在模型调用前压缩和裁剪上下文消息。
type ContextCompressor interface {
	Compress(ctx context.Context, runtime *Runtime, state *domain.AgentState, messages []domain.Message, config ContextCompressionConfig) ([]domain.Message, error)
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
	CompactConfig memory.CompactConfig
	Window        ModelCallWindow
	PreTokens     int
	TriggerTokens int
}

// CompressionStrategyResult 描述策略执行结果。
type CompressionStrategyResult struct {
	Messages   []domain.Message
	Done       bool
	PostTokens int
}

// ModelCallWindow 是按最近模型调用切出的上下文窗口。
type ModelCallWindow struct {
	Stable []domain.Message
	Older  []domain.Message
	Recent []domain.Message
}

// Compress 返回经过上下文压缩策略处理后的模型消息视图。
func (c DefaultContextCompressor) Compress(ctx context.Context, runtime *Runtime, state *domain.AgentState, messages []domain.Message, config ContextCompressionConfig) ([]domain.Message, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	compactConfig := c.memoryAgentConfig(runtime)
	if !compactConfig.Enabled {
		return messages, nil
	}
	config = normalizeContextCompressionConfig(config, runtime, state)
	triggerTokens := int(float64(config.ContextWindow) * config.TriggerTokenPercent)
	if triggerTokens <= 0 {
		return messages, nil
	}
	current := append([]domain.Message(nil), messages...)
	preTokens, err := estimateMessageTokens(ctx, current)
	if err != nil {
		return nil, err
	}
	if preTokens < triggerTokens {
		return current, nil
	}
	for _, strategy := range c.contextCompressionStrategies() {
		window := splitMessagesBeforeRecentModelCalls(ctx, current, compactConfig.KeepRecentModelCalls)
		input := CompressionStrategyInput{
			Runtime:       runtime,
			State:         state,
			Messages:      current,
			Config:        config,
			CompactConfig: compactConfig,
			Window:        window,
			PreTokens:     preTokens,
			TriggerTokens: triggerTokens,
		}
		result, err := strategy.Compress(ctx, input)
		if err != nil {
			return nil, err
		}
		if len(result.Messages) > 0 {
			current = result.Messages
		}
		if result.PostTokens > 0 {
			preTokens = result.PostTokens
		} else {
			preTokens, err = estimateMessageTokens(ctx, current)
			if err != nil {
				return nil, err
			}
		}
		if result.Done {
			return current, nil
		}
	}
	return current, nil
}

func (c DefaultContextCompressor) contextCompressionStrategies() []ContextCompressionStrategy {
	if len(c.Strategies) > 0 {
		return c.Strategies
	}
	return []ContextCompressionStrategy{
		ToolResultPruneStrategy{},
		MemoryAgentStrategy{},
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
	done := postTokens < input.TriggerTokens && saved >= input.CompactConfig.MicroPruneMinSavingsTokens
	return CompressionStrategyResult{Messages: pruned, Done: done, PostTokens: postTokens}, nil
}

func microPruneCompressibleToolSet() map[string]bool {
	return map[string]bool{
		"read":      true,
		"grep":      true,
		"glob":      true,
		"list":      true,
		"bash":      true,
		"web_fetch": true,
	}
}

// MemoryAgentStrategy 使用 Memory Agent 整理旧上下文。
type MemoryAgentStrategy struct{}

func (MemoryAgentStrategy) Name() string { return "memory_agent" }

func (MemoryAgentStrategy) Compress(ctx context.Context, input CompressionStrategyInput) (CompressionStrategyResult, error) {
	if input.Runtime == nil || input.Runtime.Memory == nil || input.State == nil || len(input.Window.Older) == 0 {
		return CompressionStrategyResult{Messages: input.Messages, PostTokens: input.PreTokens}, nil
	}
	var result memory.OrganizeResult
	var err error
	for attempt := 0; attempt <= input.CompactConfig.MemoryAgentMaxRetries; attempt++ {
		result, err = input.Runtime.Memory.OrganizeMemory(ctx, memory.OrganizeRequest{
			Conversation:  input.State.Conversation,
			AgentConfig:   input.State.AgentConfig,
			Run:           input.State.Run,
			Messages:      input.Window.Older,
			WorkspacePath: input.State.Conversation.WorkspacePath,
		})
		if err == nil && strings.TrimSpace(result.CurrentMind) != "" {
			out := memoryContextMessages(input.State, input.Window, result.CurrentMind)
			postTokens, tokenErr := estimateMessageTokens(ctx, out)
			if tokenErr != nil {
				return CompressionStrategyResult{}, tokenErr
			}
			return CompressionStrategyResult{Messages: out, Done: postTokens < input.TriggerTokens, PostTokens: postTokens}, nil
		}
		if err := ctx.Err(); err != nil {
			return CompressionStrategyResult{}, err
		}
	}
	_ = err
	return CompressionStrategyResult{Messages: input.Messages, PostTokens: input.PreTokens}, nil
}

// LLMSummaryStrategy 使用普通模型总结旧上下文，结果只进入当前模型视图。
type LLMSummaryStrategy struct{}

func (LLMSummaryStrategy) Name() string { return "llm_summary" }

func (LLMSummaryStrategy) Compress(ctx context.Context, input CompressionStrategyInput) (CompressionStrategyResult, error) {
	if input.Runtime == nil || input.Runtime.LLM == nil || input.State == nil || len(input.Window.Older) == 0 {
		return CompressionStrategyResult{Messages: input.Messages, PostTokens: input.PreTokens}, nil
	}
	var summary string
	var err error
	for attempt := 0; attempt <= input.CompactConfig.LLMSummaryMaxRetries; attempt++ {
		summary, err = summarizeOlderContextWithLLM(ctx, input.Runtime, input.State, input.Window.Older)
		if err == nil && strings.TrimSpace(summary) != "" {
			out := summaryContextMessages(input.State, input.Window, summary)
			postTokens, tokenErr := estimateMessageTokens(ctx, out)
			if tokenErr != nil {
				return CompressionStrategyResult{}, tokenErr
			}
			return CompressionStrategyResult{Messages: out, Done: true, PostTokens: postTokens}, nil
		}
		if err := ctx.Err(); err != nil {
			return CompressionStrategyResult{}, err
		}
	}
	_ = err
	return CompressionStrategyResult{Messages: input.Messages, PostTokens: input.PreTokens}, nil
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
		Content:        textContent("<memory>\n早期上下文已省略：记忆整理和兜底总结均失败。请只依据当前可见的最近上下文继续任务。\n</memory>"),
		CreatedAt:      time.Now().UTC(),
	})
	out = append(out, input.Window.Recent...)
	postTokens, err := estimateMessageTokens(ctx, out)
	if err != nil {
		return CompressionStrategyResult{}, err
	}
	return CompressionStrategyResult{Messages: out, Done: true, PostTokens: postTokens}, nil
}

func summarizeOlderContextWithLLM(ctx context.Context, runtime *Runtime, state *domain.AgentState, older []domain.Message) (string, error) {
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
	stream, err := runtime.LLM.Stream(ctx, llm.Request{
		Model:           runtime.modelName(state),
		ReasoningEffort: runtime.reasoningEffort(state),
		Messages:        requestMessages,
	})
	if err != nil {
		return "", err
	}
	defer stream.Close()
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
