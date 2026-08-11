package store

import (
	"context"
	"testing"
	"time"

	"nocode_go/internal/domain"
)

func TestMemoryStoreClaimsAndAcknowledgesAgentInboxMessages(t *testing.T) {
	ctx := context.Background()
	st := NewMemoryStore()
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	first := domain.AgentInboxMessage{
		ID:             "inbox-1",
		ConversationID: "conv-1",
		AgentID:        "agent-1",
		EmployeeID:     "0001",
		Role:           domain.RoleUser,
		Content:        "第一条",
		Source:         domain.AgentInboxSourceEmployeeMessage,
		Mode:           domain.AgentInboxModeQueued,
		AvailableAt:    now.Add(-time.Minute),
		CreatedAt:      now.Add(-2 * time.Minute),
	}
	second := first
	second.ID = "inbox-2"
	second.Content = "第二条"
	second.CreatedAt = now.Add(-time.Minute)
	if err := st.EnqueueAgentInboxMessage(ctx, first); err != nil {
		t.Fatalf("enqueue first: %v", err)
	}
	if err := st.EnqueueAgentInboxMessage(ctx, second); err != nil {
		t.Fatalf("enqueue second: %v", err)
	}

	drained := claimAndAckAgentInboxMessages(t, st, ctx, "conv-1", "agent-1", domain.AgentInboxModeQueued, now)
	if len(drained) != 2 || drained[0].ID != "inbox-1" || drained[1].ID != "inbox-2" {
		t.Fatalf("drained order = %#v", drained)
	}
	again := claimAndAckAgentInboxMessages(t, st, ctx, "conv-1", "agent-1", domain.AgentInboxModeQueued, now)
	if len(again) != 0 {
		t.Fatalf("drain should delete messages, got %#v", again)
	}
}

func TestMemoryStoreDrainAgentInboxMessagesSkipsFutureAndOtherAgents(t *testing.T) {
	ctx := context.Background()
	st := NewMemoryStore()
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	ready := domain.AgentInboxMessage{ID: "ready", ConversationID: "conv-1", AgentID: "agent-1", Role: domain.RoleUser, Content: "可用", Mode: domain.AgentInboxModeQueued, AvailableAt: now, CreatedAt: now}
	future := domain.AgentInboxMessage{ID: "future", ConversationID: "conv-1", AgentID: "agent-1", Role: domain.RoleUser, Content: "未来", Mode: domain.AgentInboxModeQueued, AvailableAt: now.Add(time.Hour), CreatedAt: now}
	other := domain.AgentInboxMessage{ID: "other", ConversationID: "conv-1", AgentID: "agent-2", Role: domain.RoleUser, Content: "其他员工", Mode: domain.AgentInboxModeQueued, AvailableAt: now, CreatedAt: now}
	for _, message := range []domain.AgentInboxMessage{future, other, ready} {
		if err := st.EnqueueAgentInboxMessage(ctx, message); err != nil {
			t.Fatalf("enqueue %s: %v", message.ID, err)
		}
	}

	drained := claimAndAckAgentInboxMessages(t, st, ctx, "conv-1", "agent-1", domain.AgentInboxModeQueued, now)
	if len(drained) != 1 || drained[0].ID != "ready" {
		t.Fatalf("drained = %#v, want only ready", drained)
	}
}
