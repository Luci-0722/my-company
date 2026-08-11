package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"nocode_go/internal/domain"
)

func TestMailboxReadStateIsPerAgentAndExplicitReadsCanRepeat(t *testing.T) {
	tests := []struct {
		name string
		open func(t *testing.T) Store
	}{
		{name: "memory", open: func(t *testing.T) Store { return NewMemoryStore() }},
		{name: "json", open: func(t *testing.T) Store {
			st, err := NewJSONFileStore(filepath.Join(t.TempDir(), "state"))
			if err != nil {
				t.Fatal(err)
			}
			return st
		}},
		{name: "sqlite", open: func(t *testing.T) Store {
			st, err := NewSQLiteStoreWithConfig(filepath.Join(t.TempDir(), "state.db"), "")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = st.Close() })
			return st
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			st := test.open(t)
			now := time.Now().UTC()
			conversation := domain.Conversation{ID: "conv-mailbox", CreatedAt: now, UpdatedAt: now}
			if err := st.CreateConversation(ctx, conversation); err != nil {
				t.Fatal(err)
			}
			message := domain.MailboxMessage{
				ID: "mail-1", ConversationID: conversation.ID, Scope: domain.MailboxScopeGroup,
				Sender:  domain.MailboxSender{Kind: "employee", AgentID: "sender", Name: "发送者"},
				Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "正文"}}, CreatedAt: now,
			}
			if err := st.CreateMailboxMessage(ctx, message, []string{"agent-a", "agent-b", "agent-a"}); err != nil {
				t.Fatal(err)
			}
			batch, err := st.ClaimMailboxMessages(ctx, conversation.ID, "agent-a", nil, now)
			if err != nil || len(batch.Messages) != 1 || batch.ClaimID == "" {
				t.Fatalf("agent-a unread batch = %#v err=%v", batch, err)
			}
			if err := st.FinalizeMailboxReadClaim(ctx, batch.ClaimID, now.Add(time.Second)); err != nil {
				t.Fatal(err)
			}
			unread, err := st.ClaimMailboxMessages(ctx, conversation.ID, "agent-a", nil, now.Add(2*time.Second))
			if err != nil || len(unread.Messages) != 0 {
				t.Fatalf("agent-a unread after finalize = %#v err=%v", unread, err)
			}
			repeated, err := st.ClaimMailboxMessages(ctx, conversation.ID, "agent-a", []domain.ID{"mail-1"}, now.Add(2*time.Second))
			if err != nil || len(repeated.Messages) != 1 || repeated.ClaimID != "" {
				t.Fatalf("agent-a explicit repeat = %#v err=%v", repeated, err)
			}
			other, err := st.ClaimMailboxMessages(ctx, conversation.ID, "agent-b", nil, now.Add(2*time.Second))
			if err != nil || len(other.Messages) != 1 {
				t.Fatalf("agent-b unread batch = %#v err=%v", other, err)
			}
			forbidden, err := st.ClaimMailboxMessages(ctx, conversation.ID, "agent-c", []domain.ID{"mail-1"}, now)
			if err != nil || len(forbidden.Messages) != 0 {
				t.Fatalf("agent-c batch = %#v err=%v", forbidden, err)
			}
		})
	}
}

func TestMailboxReadClaimCanBeReleased(t *testing.T) {
	ctx := context.Background()
	st := NewMemoryStore()
	now := time.Now().UTC()
	conversation := domain.Conversation{ID: "conv-release", CreatedAt: now, UpdatedAt: now}
	if err := st.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateMailboxMessage(ctx, domain.MailboxMessage{
		ID: "mail-release", ConversationID: conversation.ID, Scope: domain.MailboxScopeEmployee,
		Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "不能丢"}}, CreatedAt: now,
	}, []string{"agent-a"}); err != nil {
		t.Fatal(err)
	}
	batch, err := st.ClaimMailboxMessages(ctx, conversation.ID, "agent-a", nil, now)
	if err != nil || batch.ClaimID == "" {
		t.Fatalf("claim = %#v err=%v", batch, err)
	}
	if err := st.ReleaseMailboxReadClaim(ctx, batch.ClaimID); err != nil {
		t.Fatal(err)
	}
	again, err := st.ClaimMailboxMessages(ctx, conversation.ID, "agent-a", nil, now.Add(time.Second))
	if err != nil || len(again.Messages) != 1 {
		t.Fatalf("claim after release = %#v err=%v", again, err)
	}
}
