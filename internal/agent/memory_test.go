package agent

import (
	"testing"
	"time"

	"nocode_go/internal/domain"
)

func TestRepairIncompleteToolResultsReusesSeparatedRepairMessage(t *testing.T) {
	now := time.Now().UTC()
	assistant := domain.Message{
		ID:             "msg-assistant",
		ConversationID: "conv-1",
		AgentID:        "main",
		Role:           domain.RoleAssistant,
		ToolCalls: []domain.ToolCall{
			{ID: "call-1", Name: "send_message"},
		},
		RunID:     "run-1",
		CreatedAt: now,
	}
	interleavedNotice := domain.Message{
		ID:             "msg-notice",
		ConversationID: "conv-1",
		AgentID:        "verification-1",
		Role:           domain.RoleUser,
		Content:        textBlocks("agent message notice"),
		RunID:          "run-2",
		CreatedAt:      now.Add(time.Second),
	}
	separatedRepair := domain.Message{
		ID:             "msg-repair",
		ConversationID: "conv-1",
		AgentID:        "main",
		Role:           domain.RoleTool,
		Content:        textBlocks("工具调用因上次运行中断没有结果，已自动补齐为取消结果。"),
		ToolResult: &domain.ToolResult{
			ToolCallID: "call-1",
			Name:       "send_message",
			Content:    "工具调用因上次运行中断没有结果，已自动补齐为取消结果。",
			IsError:    true,
		},
		RunID:     "run-1",
		CreatedAt: now.Add(2 * time.Second),
	}

	repaired, repairs, changed := RepairIncompleteToolResults("conv-1", []domain.Message{
		assistant,
		interleavedNotice,
		separatedRepair,
	})
	if !changed {
		t.Fatal("expected separated repair to be moved in memory")
	}
	if len(repairs) != 0 {
		t.Fatalf("repairs = %#v, want no new persisted repairs", repairs)
	}
	if len(repaired) != 3 {
		t.Fatalf("len(repaired) = %d, want 3", len(repaired))
	}
	if repaired[1].ID != separatedRepair.ID || repaired[2].ID != interleavedNotice.ID {
		t.Fatalf("message order = %#v", repaired)
	}
}

func TestNormalizeToolMessageSequencePrefersRealResultAndDropsDuplicate(t *testing.T) {
	now := time.Now().UTC()
	assistant := domain.Message{
		ID: "assistant", ConversationID: "conv-1", AgentID: "main", Role: domain.RoleAssistant, RunID: "run-1", CreatedAt: now,
		ToolCalls: []domain.ToolCall{{ID: "call-1", Name: "bash"}},
	}
	user := domain.Message{
		ID: "user", ConversationID: "conv-1", AgentID: "main", Role: domain.RoleUser, RunID: "run-2", CreatedAt: now.Add(time.Second),
	}
	cancelled := domain.Message{
		ID: "cancelled", ConversationID: "conv-1", AgentID: "main", Role: domain.RoleTool, RunID: "run-1", CreatedAt: now.Add(2 * time.Second),
		ToolResult: &domain.ToolResult{ToolCallID: "call-1", Name: "bash", Content: interruptedToolResultContent, IsError: true},
	}
	real := domain.Message{
		ID: "real", ConversationID: "conv-1", AgentID: "main", Role: domain.RoleTool, RunID: "run-1", CreatedAt: now.Add(3 * time.Second),
		ToolResult: &domain.ToolResult{ToolCallID: "call-1", Name: "bash", Content: "真实执行结果"},
	}

	normalized := NormalizeToolMessageSequence([]domain.Message{assistant, user, cancelled, real})
	if len(normalized) != 3 {
		t.Fatalf("len(normalized) = %d, want 3", len(normalized))
	}
	if normalized[0].ID != assistant.ID || normalized[1].ID != real.ID || normalized[2].ID != user.ID {
		t.Fatalf("normalized order = %#v", []domain.ID{normalized[0].ID, normalized[1].ID, normalized[2].ID})
	}
}
