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

func TestAgentKeepsThreadContextSeparateAcrossRuns(t *testing.T) {
	conversation := domain.Conversation{ID: "conv-thread"}
	config := domain.AgentConfig{ID: "agent-thread"}
	runAgent := New(nil, conversation, config, []domain.Message{{ID: "user", Role: domain.RoleUser}})
	_, _, messages, threadContext, initialized, done := runAgent.BeginRun()
	if initialized || len(threadContext) != 0 {
		t.Fatalf("新 Session 不应预置线程上下文: initialized=%v messages=%#v", initialized, threadContext)
	}
	done(messages, []domain.Message{{ID: "thread-context-0", Role: domain.RoleSystem, ContextOnly: true}}, true)

	// SessionManager 每次 run 会同步数据库聊天消息；同步不能清掉内存线程上下文。
	runAgent.Sync(conversation, config, []domain.Message{{ID: "user", Role: domain.RoleUser}, {ID: "assistant", Role: domain.RoleAssistant}})
	_, _, nextMessages, nextThreadContext, nextInitialized, nextDone := runAgent.BeginRun()
	defer nextDone(nextMessages, nextThreadContext, nextInitialized)
	if !nextInitialized || len(nextThreadContext) != 1 || nextThreadContext[0].ID != "thread-context-0" {
		t.Fatalf("后续 run 没有复用唯一线程上下文: initialized=%v messages=%#v", nextInitialized, nextThreadContext)
	}
	if len(nextMessages) != 2 {
		t.Fatalf("线程上下文不应混入聊天消息: %#v", nextMessages)
	}
}
