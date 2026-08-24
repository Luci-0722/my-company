package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"nocode_go/internal/domain"
)

func newRewriteStore(t *testing.T, name string) Store {
	t.Helper()
	switch name {
	case "memory":
		return NewMemoryStore()
	case "jsonfile":
		return mustNewJSONStore(t)
	case "sqlite":
		return mustNewSQLiteStore(t)
	default:
		t.Fatalf("unknown store %q", name)
		return nil
	}
}

func mustNewJSONStore(t *testing.T) Store {
	t.Helper()
	dir := t.TempDir()
	st, err := NewJSONFileStoreWithConfig(filepath.Join(dir, "workspaces"), filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatalf("NewJSONFileStoreWithConfig: %v", err)
	}
	return st
}

func mustNewSQLiteStore(t *testing.T) Store {
	t.Helper()
	dir := t.TempDir()
	st, err := NewSQLiteStoreWithConfig(filepath.Join(dir, "state.db"), filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatalf("NewSQLiteStoreWithConfig: %v", err)
	}
	return st
}

func seedRewriteConversation(t *testing.T, ctx context.Context, st Store) (domain.ID, domain.ID, domain.ID) {
	t.Helper()
	conversation := domain.Conversation{
		ID: "conv-rewrite", Title: "重写测试会话", CreatedAt: time.Now().UTC(),
		Participants: []domain.ConversationAgent{{ID: "agent-1", Name: "员工一"}},
	}
	if err := st.CreateConversation(ctx, conversation); err != nil {
		t.Fatalf("CreateConversation: %v", err)
	}
	now := time.Now().UTC()
	trigger := domain.Message{ID: "msg-old", Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "旧消息"}}, CreatedAt: now}
	turn := domain.ConversationTurn{
		ID: "turn-old", ConversationID: conversation.ID, AgentID: "agent-1",
		Source: domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceHuman, Channel: "chat", SourceMessageID: trigger.ID},
		Status: domain.RunCancelled, CreatedAt: now,
	}
	if err := st.CreateConversationTurnWithMessage(ctx, turn, trigger); err != nil {
		t.Fatalf("CreateConversationTurnWithMessage: %v", err)
	}
	return conversation.ID, turn.ID, trigger.ID
}

func seedRewriteRunArtifacts(t *testing.T, ctx context.Context, st Store, conversationID, turnID domain.ID, runID domain.ID) {
	t.Helper()
	run := domain.Run{ID: runID, ConversationID: conversationID, AgentID: "agent-1", TurnID: turnID, Status: domain.RunCancelled, CreatedAt: time.Now().UTC()}
	if err := st.CreateRun(ctx, run); err != nil {
		t.Fatalf("CreateRun: %v", err)
	}
	if err := st.AppendEvent(ctx, domain.Event{ID: "evt-old", Type: domain.EventRunCancelled, RunID: runID, ConversationID: conversationID, CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatalf("AppendEvent: %v", err)
	}
	if err := st.CreatePermissionRecord(ctx, domain.PermissionRecord{
		Request: domain.PermissionRequest{ID: "perm-old", RunID: runID, ConversationID: conversationID, AgentID: "agent-1", CreatedAt: time.Now().UTC()},
		Status:  domain.PermissionRecordCancelled,
	}); err != nil {
		t.Fatalf("CreatePermissionRecord: %v", err)
	}
	if err := st.UpsertAgentContextCompaction(ctx, domain.AgentContextCompaction{
		ConversationID: conversationID, AgentID: "agent-1", Summary: "旧摘要", CompactedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatalf("UpsertAgentContextCompaction: %v", err)
	}
}

func TestRewriteCancelledTurnSuccess(t *testing.T) {
	for _, name := range []string{"memory", "jsonfile", "sqlite"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			st := newRewriteStore(t, name)
			conversationID, turnID, _ := seedRewriteConversation(t, ctx, st)
			seedRewriteRunArtifacts(t, ctx, st, conversationID, turnID, "run-old")

			newMessage := domain.Message{ID: "msg-new", Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "新消息"}}, CreatedAt: time.Now().UTC()}
			newTurn := domain.ConversationTurn{ID: "turn-new", Status: domain.RunQueued, CreatedAt: time.Now().UTC()}
			if err := st.RewriteCancelledTurn(ctx, conversationID, turnID, newTurn, newMessage); err != nil {
				t.Fatalf("RewriteCancelledTurn: %v", err)
			}

			// 旧 turn 已删除，新 turn 存在。
			if _, err := st.GetConversationTurn(ctx, turnID); !errors.Is(err, ErrNotFound) {
				t.Fatalf("旧 turn 应被删除，got err=%v", err)
			}
			if _, err := st.GetConversationTurn(ctx, "turn-new"); err != nil {
				t.Fatalf("新 turn 应存在: %v", err)
			}
			// 旧 run 已删除。
			if _, err := st.GetRun(ctx, "run-old"); !errors.Is(err, ErrNotFound) {
				t.Fatalf("旧 run 应被删除，got err=%v", err)
			}
			// 旧 event 已删除。
			if events, _ := st.ListRunEvents(ctx, "run-old"); len(events) != 0 {
				t.Fatalf("旧 run 的 events 应被删除，got %d", len(events))
			}
			// 旧 permission 已删除。
			if _, err := st.GetPermissionRecord(ctx, "perm-old"); !errors.Is(err, ErrNotFound) {
				t.Fatalf("旧 permission 应被删除，got err=%v", err)
			}
			// compaction 已清理。
			if _, err := st.GetAgentContextCompaction(ctx, conversationID, "agent-1"); !errors.Is(err, ErrNotFound) {
				t.Fatalf("compaction 应被清理，got err=%v", err)
			}
			// 旧消息已删除，新消息存在。
			messages, _ := st.ListMessages(ctx, conversationID)
			foundOld, foundNew := false, false
			for _, m := range messages {
				if m.ID == "msg-old" {
					foundOld = true
				}
				if m.ID == "msg-new" {
					foundNew = true
				}
			}
			if foundOld {
				t.Fatalf("旧消息应被删除")
			}
			if !foundNew {
				t.Fatalf("新消息应存在")
			}
		})
	}
}

func TestRewriteCancelledTurnRejections(t *testing.T) {
	for _, name := range []string{"memory", "jsonfile", "sqlite"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			st := newRewriteStore(t, name)
			conversationID, turnID, triggerID := seedRewriteConversation(t, ctx, st)

			newMessage := domain.Message{ID: "msg-new", Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "新"}}, CreatedAt: time.Now().UTC()}
			newTurn := domain.ConversationTurn{ID: "turn-new", Status: domain.RunQueued, CreatedAt: time.Now().UTC()}

			// 非 cancelled。
			notCancelled := domain.ConversationTurn{ID: turnID, ConversationID: conversationID, AgentID: "agent-1",
				Source: domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceHuman, Channel: "chat", SourceMessageID: triggerID},
				Status: domain.RunFailed, CreatedAt: time.Now().UTC()}
			if err := st.UpdateConversationTurn(ctx, notCancelled); err != nil {
				t.Fatalf("UpdateConversationTurn: %v", err)
			}
			if err := st.RewriteCancelledTurn(ctx, conversationID, turnID, newTurn, newMessage); !errors.Is(err, ErrRewriteNotCancelled) {
				t.Fatalf("非 cancelled 应返回 ErrRewriteNotCancelled，got %v", err)
			}
			// 恢复为 cancelled，测试非 human。
			cancelled := notCancelled
			cancelled.Status = domain.RunCancelled
			cancelled.Source.Kind = domain.ConversationTurnSourceAgent
			if err := st.UpdateConversationTurn(ctx, cancelled); err != nil {
				t.Fatalf("UpdateConversationTurn: %v", err)
			}
			if err := st.RewriteCancelledTurn(ctx, conversationID, turnID, newTurn, newMessage); !errors.Is(err, ErrRewriteNotHuman) {
				t.Fatalf("非 human 应返回 ErrRewriteNotHuman，got %v", err)
			}
			// 恢复为 human chat，测试 group channel 拒绝。
			group := cancelled
			group.Source.Kind = domain.ConversationTurnSourceHuman
			group.Source.Channel = "group"
			if err := st.UpdateConversationTurn(ctx, group); err != nil {
				t.Fatalf("UpdateConversationTurn: %v", err)
			}
			if err := st.RewriteCancelledTurn(ctx, conversationID, turnID, newTurn, newMessage); !errors.Is(err, ErrRewriteNotHuman) {
				t.Fatalf("group channel 应返回 ErrRewriteNotHuman，got %v", err)
			}
		})
	}
}

func TestRewriteCancelledTurnRejectsNotLatest(t *testing.T) {
	for _, name := range []string{"memory", "jsonfile", "sqlite"} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			st := newRewriteStore(t, name)
			conversationID, turnID, _ := seedRewriteConversation(t, ctx, st)

			// 再创建一个更新的 turn，使旧 turn 不再是 latest。
			now := time.Now().UTC()
			newer := domain.ConversationTurn{
				ID: "turn-newer", ConversationID: conversationID, AgentID: "agent-1",
				Source: domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceHuman, Channel: "chat", SourceMessageID: "msg-newer"},
				Status: domain.RunCancelled, CreatedAt: now.Add(time.Hour),
			}
			if err := st.CreateConversationTurnWithMessage(ctx, newer, domain.Message{ID: "msg-newer", Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "更新"}}, CreatedAt: now.Add(time.Hour)}); err != nil {
				t.Fatalf("CreateConversationTurnWithMessage: %v", err)
			}

			newMessage := domain.Message{ID: "msg-new", Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "新"}}, CreatedAt: time.Now().UTC()}
			newTurn := domain.ConversationTurn{ID: "turn-new", Status: domain.RunQueued, CreatedAt: time.Now().UTC()}
			if err := st.RewriteCancelledTurn(ctx, conversationID, turnID, newTurn, newMessage); !errors.Is(err, ErrRewriteNotLatest) {
				t.Fatalf("非 latest 应返回 ErrRewriteNotLatest，got %v", err)
			}
		})
	}
}
