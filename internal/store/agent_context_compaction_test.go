package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"nocode_go/internal/domain"
)

func TestAgentContextCompactionStoresUpsertWithoutChangingMessages(t *testing.T) {
	tests := []struct {
		name string
		open func(*testing.T) Store
	}{
		{name: "memory", open: func(t *testing.T) Store { return NewMemoryStore() }},
		{name: "json", open: func(t *testing.T) Store {
			store, err := NewJSONFileStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			return store
		}},
		{name: "sqlite", open: func(t *testing.T) Store {
			store, err := NewSQLiteStoreWithConfig(filepath.Join(t.TempDir(), "state.db"), "")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = store.Close() })
			return store
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			store := test.open(t)
			conversation := domain.Conversation{ID: "conv-compaction", WorkspacePath: t.TempDir(), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
			if err := store.CreateConversation(ctx, conversation); err != nil {
				t.Fatal(err)
			}
			message := domain.Message{ID: "msg-original", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, CreatedAt: time.Now().UTC()}
			if err := store.AddMessage(ctx, message); err != nil {
				t.Fatal(err)
			}
			compaction := domain.AgentContextCompaction{
				ConversationID: conversation.ID, AgentID: "agent-1", Summary: "第一次摘要",
				SummaryMessage:   domain.Message{ID: "msg-summary", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser},
				ThroughMessageID: message.ID, RunID: "run-1", CompactedAt: time.Now().UTC(),
			}
			if err := store.UpsertAgentContextCompaction(ctx, compaction); err != nil {
				t.Fatal(err)
			}
			compaction.Summary = "第二次摘要"
			compaction.RunID = "run-2"
			if err := store.UpsertAgentContextCompaction(ctx, compaction); err != nil {
				t.Fatal(err)
			}
			stored, err := store.GetAgentContextCompaction(ctx, conversation.ID, "agent-1")
			if err != nil {
				t.Fatal(err)
			}
			if stored.Summary != "第二次摘要" || stored.RunID != "run-2" {
				t.Fatalf("stored = %#v", stored)
			}
			messages, err := store.ListMessages(ctx, conversation.ID)
			if err != nil {
				t.Fatal(err)
			}
			if len(messages) != 1 || messages[0].ID != message.ID {
				t.Fatalf("original messages changed: %#v", messages)
			}
		})
	}
}

func TestJSONFileStoreReloadsAgentContextCompaction(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store, err := NewJSONFileStore(root)
	if err != nil {
		t.Fatal(err)
	}
	conversation := domain.Conversation{ID: "conv-json-compaction", WorkspacePath: t.TempDir(), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	if err := store.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	compaction := domain.AgentContextCompaction{
		ConversationID: conversation.ID, AgentID: "agent-1", Summary: "持久摘要",
		SummaryMessage:   domain.Message{ID: "msg-summary", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser},
		ThroughMessageID: "msg-through", CompactedAt: time.Now().UTC(),
	}
	if err := store.UpsertAgentContextCompaction(ctx, compaction); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewJSONFileStore(root)
	if err != nil {
		t.Fatal(err)
	}
	stored, err := reloaded.GetAgentContextCompaction(ctx, conversation.ID, "agent-1")
	if err != nil {
		t.Fatal(err)
	}
	if stored.Summary != compaction.Summary {
		t.Fatalf("summary = %q", stored.Summary)
	}
}
