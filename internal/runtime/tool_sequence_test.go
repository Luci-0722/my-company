package runtime

import (
	"testing"

	"nocode_go/internal/domain"
)

func TestSanitizeToolMessageSequenceDropsOrphanToolMessages(t *testing.T) {
	messages := []domain.Message{
		{ID: "tool-orphan", Role: domain.RoleTool, ToolResult: &domain.ToolResult{ToolCallID: "call-missing", Name: "grep", Content: "orphan"}},
		{ID: "user-1", Role: domain.RoleUser, Content: textContent("继续")},
	}
	got := sanitizeToolMessageSequence(messages)
	if len(got) != 1 || got[0].ID != "user-1" {
		t.Fatalf("sanitized messages = %#v", got)
	}
}

func TestSanitizeToolMessageSequenceKeepsCompleteToolCallBlock(t *testing.T) {
	messages := []domain.Message{
		{ID: "assistant-1", Role: domain.RoleAssistant, ToolCalls: []domain.ToolCall{{ID: "call-1", Name: "grep"}}},
		{ID: "tool-1", Role: domain.RoleTool, ToolResult: &domain.ToolResult{ToolCallID: "call-1", Name: "grep", Content: "ok"}},
		{ID: "user-1", Role: domain.RoleUser, Content: textContent("继续")},
	}
	got := sanitizeToolMessageSequence(messages)
	if len(got) != 3 || got[0].ID != "assistant-1" || got[1].ID != "tool-1" || got[2].ID != "user-1" {
		t.Fatalf("sanitized messages = %#v", got)
	}
}

func TestSanitizeToolMessageSequenceCompletesIncompleteToolCalls(t *testing.T) {
	messages := []domain.Message{
		{ID: "assistant-1", Role: domain.RoleAssistant, Content: textContent("我需要查一下"), ToolCalls: []domain.ToolCall{{ID: "call-1", Name: "grep"}}},
		{ID: "user-1", Role: domain.RoleUser, Content: textContent("继续")},
	}
	got := sanitizeToolMessageSequence(messages)
	if len(got) != 3 || got[0].ID != "assistant-1" || got[1].Role != domain.RoleTool || got[2].ID != "user-1" {
		t.Fatalf("sanitized messages = %#v", got)
	}
	if got[1].ToolResult == nil || got[1].ToolResult.ToolCallID != "call-1" || !got[1].ToolResult.IsError {
		t.Fatalf("sanitized messages = %#v", got)
	}
}
