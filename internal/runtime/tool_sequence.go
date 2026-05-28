package runtime

import (
	"time"

	"nocode_go/internal/domain"
)

func sanitizeToolMessageSequence(messages []domain.Message) []domain.Message {
	out := make([]domain.Message, 0, len(messages))
	for index := 0; index < len(messages); index++ {
		message := messages[index]
		if message.Role == domain.RoleTool {
			continue
		}
		if message.Role != domain.RoleAssistant || len(message.ToolCalls) == 0 {
			out = append(out, message)
			continue
		}

		toolMessages, nextIndex := collectToolResults(messages, index)
		toolMessages = appendMissingToolResults(message, toolMessages)
		out = append(out, message)
		out = append(out, toolMessages...)
		index = nextIndex - 1
	}
	return out
}

func collectToolResults(messages []domain.Message, assistantIndex int) ([]domain.Message, int) {
	assistant := messages[assistantIndex]
	pending := make(map[domain.ID]bool, len(assistant.ToolCalls))
	for _, call := range assistant.ToolCalls {
		pending[call.ID] = true
	}
	toolMessages := make([]domain.Message, 0, len(assistant.ToolCalls))
	index := assistantIndex + 1
	for index < len(messages) && messages[index].Role == domain.RoleTool {
		message := messages[index]
		if message.ToolResult != nil && pending[message.ToolResult.ToolCallID] {
			toolMessages = append(toolMessages, message)
			delete(pending, message.ToolResult.ToolCallID)
		}
		index++
	}
	return toolMessages, index
}

func appendMissingToolResults(assistant domain.Message, toolMessages []domain.Message) []domain.Message {
	seen := make(map[domain.ID]bool, len(toolMessages))
	for _, message := range toolMessages {
		if message.ToolResult != nil {
			seen[message.ToolResult.ToolCallID] = true
		}
	}
	for _, call := range assistant.ToolCalls {
		if seen[call.ID] {
			continue
		}
		result := domain.ToolResult{
			ToolCallID: call.ID,
			Name:       call.Name,
			Content:    "工具调用缺少返回结果，已补齐为失败结果。",
			IsError:    true,
		}
		toolMessages = append(toolMessages, domain.Message{
			ID:             domain.NewID("msg"),
			ConversationID: assistant.ConversationID,
			AgentID:        assistant.AgentID,
			Role:           domain.RoleTool,
			Content:        textContent(result.Content),
			ToolResult:     &result,
			RunID:          assistant.RunID,
			CreatedAt:      time.Now().UTC(),
		})
	}
	return toolMessages
}
