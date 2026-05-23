package agent

import (
	"time"

	"nocode_go/internal/domain"
)

// RepairIncompleteToolResults 补齐中断 run 遗留的无结果工具调用。
func RepairIncompleteToolResults(conversationID domain.ID, messages []domain.Message) ([]domain.Message, bool) {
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
				AgentID:        message.AgentID,
				Role:           domain.RoleTool,
				Content:        textBlocks(result.Content),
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
