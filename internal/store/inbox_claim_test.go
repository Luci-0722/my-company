package store

import (
	"context"
	"testing"
	"time"

	"nocode_go/internal/domain"
)

func claimAndAckAgentInboxMessages(t *testing.T, st Store, ctx context.Context, conversationID domain.ID, agentID string, mode domain.AgentInboxMode, now time.Time) []domain.AgentInboxMessage {
	t.Helper()
	batch, err := st.ClaimAgentInboxMessages(ctx, conversationID, agentID, mode, now)
	if err != nil {
		t.Fatalf("ClaimAgentInboxMessages() error = %v", err)
	}
	if batch.ClaimID != "" {
		if err := st.AckAgentInboxClaim(ctx, batch.ClaimID); err != nil {
			t.Fatalf("AckAgentInboxClaim() error = %v", err)
		}
	}
	return batch.Entries
}

func TestAgentInboxClaimReleaseMakesMessageAvailableAgain(t *testing.T) {
	ctx := context.Background()
	st := NewMemoryStore()
	now := time.Now().UTC()
	message := domain.AgentInboxMessage{ID: "inbox-release", ConversationID: "conv-1", AgentID: "agent-1", Mode: domain.AgentInboxModeInject, Content: "提示", CreatedAt: now}
	if err := st.EnqueueAgentInboxMessage(ctx, message); err != nil {
		t.Fatal(err)
	}
	first, err := st.ClaimAgentInboxMessages(ctx, "conv-1", "agent-1", domain.AgentInboxModeInject, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Entries) != 1 {
		t.Fatalf("first claim = %#v", first)
	}
	if err := st.ReleaseAgentInboxClaim(ctx, first.ClaimID); err != nil {
		t.Fatal(err)
	}
	second, err := st.ClaimAgentInboxMessages(ctx, "conv-1", "agent-1", domain.AgentInboxModeInject, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Entries) != 1 || second.Entries[0].ID != message.ID || second.ClaimID == first.ClaimID {
		t.Fatalf("second claim = %#v", second)
	}
}
