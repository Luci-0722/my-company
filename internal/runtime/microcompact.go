package runtime

import (
	"context"
	"fmt"
	"strings"

	"nocode_go/internal/domain"
)

const (
	defaultMicrocompactContextWindow   = 128000
	defaultMicrocompactTriggerPercent  = 0.60
	defaultMicrocompactKeepRecentTools = 5
	defaultMicrocompactMinReduction    = 0.20
	prunedMaxChars                     = 500
	prunedHeadTailLines                = 2
	prunedHeadTailChars                = 200
)

var defaultCompressibleTools = []string{
	"glob",
	"grep",
	"edit",
	"web_search",
	"web_fetch",
	"delegate_code",
	"read",
	"write",
	"bash",
}

// MicrocompactConfig 配置模型调用前的工具结果裁剪。
type MicrocompactConfig struct {
	Enabled             bool
	ContextWindow       int
	TriggerTokenPercent float64
	KeepRecentTools     int
	MinReductionPercent float64
	CompressibleTools   []string
}

func (c DefaultContextCompressor) microcompactMessages(ctx context.Context, runtime *Runtime, state *domain.AgentState, messages []domain.Message) ([]domain.Message, error) {
	contextWindow := int64(0)
	if state != nil {
		contextWindow = state.ContextWindow
	}
	config := c.microcompactConfig(runtime, contextWindow)
	if !config.Enabled || runtime.microcompactDisabled {
		return messages, nil
	}
	tokens, err := runtime.compactionTokenCount(ctx, state, messages)
	if err != nil {
		return nil, err
	}
	if tokens < int(float64(config.ContextWindow)*config.TriggerTokenPercent) {
		return messages, nil
	}
	ids, err := collectToolIDsToPrune(ctx, messages, config.compressibleToolSet(), config.KeepRecentTools)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		runtime.microcompactDisabled = true
		return messages, nil
	}
	preTokens := tokens
	compressed, err := pruneToolResults(ctx, messages, ids)
	if err != nil {
		return nil, err
	}
	postTokens, err := estimateMessageTokens(ctx, compressed)
	if err != nil {
		return nil, err
	}
	if preTokens > 0 {
		reduction := float64(preTokens-postTokens) / float64(preTokens)
		if reduction < config.MinReductionPercent {
			runtime.microcompactDisabled = true
		}
	}
	return compressed, nil
}

func (c DefaultContextCompressor) microcompactConfig(runtime *Runtime, contextWindow int64) MicrocompactConfig {
	config := runtime.Microcompact
	if !config.Enabled {
		config.Enabled = true
	}
	if config.ContextWindow <= 0 {
		config.ContextWindow = int(contextWindow)
	}
	if config.ContextWindow <= 0 {
		config.ContextWindow = int(runtime.ContextWindow)
	}
	if config.ContextWindow <= 0 {
		config.ContextWindow = defaultMicrocompactContextWindow
	}
	if config.TriggerTokenPercent <= 0 {
		config.TriggerTokenPercent = defaultMicrocompactTriggerPercent
	}
	if config.KeepRecentTools <= 0 {
		config.KeepRecentTools = defaultMicrocompactKeepRecentTools
	}
	if config.MinReductionPercent <= 0 {
		config.MinReductionPercent = defaultMicrocompactMinReduction
	}
	if len(config.CompressibleTools) == 0 {
		config.CompressibleTools = append([]string(nil), defaultCompressibleTools...)
	}
	return config
}

func (c MicrocompactConfig) compressibleToolSet() map[string]bool {
	out := make(map[string]bool, len(c.CompressibleTools))
	for _, name := range c.CompressibleTools {
		name = strings.TrimSpace(name)
		if name != "" {
			out[name] = true
		}
	}
	return out
}

func collectToolIDsToPrune(ctx context.Context, messages []domain.Message, compressible map[string]bool, keepRecent int) (map[domain.ID]bool, error) {
	ids := make([]domain.ID, 0)
	for _, message := range messages {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if message.Role != domain.RoleTool || message.ToolResult == nil {
			continue
		}
		if compressible[message.ToolResult.Name] && message.ToolResult.ToolCallID != "" {
			ids = append(ids, message.ToolResult.ToolCallID)
		}
	}
	if keepRecent >= len(ids) {
		return map[domain.ID]bool{}, nil
	}
	cutoff := len(ids) - keepRecent
	out := make(map[domain.ID]bool, cutoff)
	for _, id := range ids[:cutoff] {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, nil
}

func pruneToolResults(ctx context.Context, messages []domain.Message, ids map[domain.ID]bool) ([]domain.Message, error) {
	out := make([]domain.Message, len(messages))
	copy(out, messages)
	for i, message := range out {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if message.Role != domain.RoleTool || message.ToolResult == nil || !ids[message.ToolResult.ToolCallID] {
			continue
		}
		content := message.ToolResult.Content
		truncated := truncateToolContent(content)
		if truncated == content {
			continue
		}
		next := message
		result := *message.ToolResult
		result.Content = truncated
		next.ToolResult = &result
		next.Content = textContent(truncated)
		out[i] = next
	}
	return out, nil
}

func truncateToolContent(content string) string {
	if len(content) <= prunedMaxChars {
		return content
	}
	totalChars := len(content)
	totalLines := strings.Count(content, "\n") + 1
	marker := fmt.Sprintf("\n...[裁剪 %d 字符, %d 行]...\n", totalChars, totalLines)
	lines := strings.Split(content, "\n")
	if len(lines) > prunedHeadTailLines*2+1 {
		head := strings.Join(lines[:prunedHeadTailLines], "\n")
		tail := strings.Join(lines[len(lines)-prunedHeadTailLines:], "\n")
		return head + marker + tail
	}
	head := content[:prunedHeadTailChars]
	tail := content[len(content)-prunedHeadTailChars:]
	return head + marker + tail
}

func estimateMessageTokens(ctx context.Context, messages []domain.Message) (int, error) {
	chars := 0
	for _, message := range messages {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		for _, block := range message.Content {
			chars += len(block.Text) + len(block.ImageURL)
		}
		if message.ToolResult != nil {
			chars += len(message.ToolResult.Content)
		}
		for _, call := range message.ToolCalls {
			if err := ctx.Err(); err != nil {
				return 0, err
			}
			chars += len(call.Name)
			for key, value := range call.Arguments {
				if err := ctx.Err(); err != nil {
					return 0, err
				}
				chars += len(key) + len(fmt.Sprint(value))
			}
		}
	}
	if chars == 0 {
		return 0, nil
	}
	return chars/4 + 1, nil
}
