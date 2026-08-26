package runtime

import (
	"context"
	"fmt"
	"strings"

	"nocode_go/internal/domain"
)

const (
	defaultContextWindow = 128000
	prunedMaxChars       = 500
	prunedHeadTailLines  = 2
	prunedHeadTailChars  = 200
)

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
	marker := fmt.Sprintf("\n...[已裁剪 %d 字符, %d 行]...\n", totalChars, totalLines)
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
			chars += len(block.Text) + len(block.ImageURL) + len(block.FilePath) + len(block.FileName)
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

func messagePlainText(message domain.Message) string {
	if message.ToolResult != nil && message.ToolResult.Content != "" {
		return message.ToolResult.Content
	}
	var builder strings.Builder
	for _, block := range message.Content {
		if block.Text == "" {
			continue
		}
		if builder.Len() > 0 {
			builder.WriteString("\n")
		}
		builder.WriteString(block.Text)
	}
	return strings.TrimSpace(builder.String())
}
