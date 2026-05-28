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
			{ID: "call-1", Name: "send_message_to_agent"},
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
			Name:       "send_message_to_agent",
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
