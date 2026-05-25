package agent

import (
	"time"

	"nocode_go/internal/domain"
)

// RepairIncompleteToolResults 补齐中断 run 遗留的无结果工具调用。
func RepairIncompleteToolResults(conversationID domain.ID, messages []domain.Message) ([]domain.Message, []domain.Message, bool) {
	var repairs []domain.Message
	usedMovedTools := make(map[domain.ID]bool)
	out := make([]domain.Message, 0, len(messages))
	for i := 0; i < len(messages); {
		message := messages[i]
		if message.Role == domain.RoleTool && usedMovedTools[message.ID] {
			i++
			continue
		}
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
			if existing, ok := findExistingToolResult(messages, message, call.ID); ok {
				out = append(out, existing)
				usedMovedTools[existing.ID] = true
				continue
			}
			result := domain.ToolResult{
				ToolCallID: call.ID,
				Name:       call.Name,
				Content:    "工具调用因上次运行中断没有结果，已自动补齐为取消结果。",
				IsError:    true,
			}
			repair := domain.Message{
				ID:             domain.NewID("msg"),
				ConversationID: conversationID,
				AgentID:        message.AgentID,
				Role:           domain.RoleTool,
				Content:        textBlocks(result.Content),
				ToolResult:     &result,
				RunID:          message.RunID,
				CreatedAt:      time.Now().UTC(),
			}
			out = append(out, repair)
			repairs = append(repairs, repair)
		}
	}
	if len(repairs) == 0 && len(usedMovedTools) == 0 {
		return messages, nil, false
	}
	return out, repairs, true
}

func findExistingToolResult(messages []domain.Message, assistant domain.Message, toolCallID domain.ID) (domain.Message, bool) {
	for _, message := range messages {
		if message.Role != domain.RoleTool || message.ToolResult == nil {
			continue
		}
		if message.AgentID != assistant.AgentID || message.RunID != assistant.RunID {
			continue
		}
		if message.ToolResult.ToolCallID == toolCallID {
			return message, true
		}
	}
	return domain.Message{}, false
}
