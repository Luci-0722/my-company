package store

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"nocode_go/internal/domain"
)

func TestSQLiteObservabilityDeletionOutboxSurvivesRestart(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "state.db")
	st, err := NewSQLiteStoreWithConfig(path, filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	conversationID, turnID, _ := seedRewriteConversation(t, ctx, st)
	seedRewriteRunArtifacts(t, ctx, st, conversationID, turnID, "run-old")
	scope := ObservabilityScope{RunID: "run-old", TurnID: string(turnID), ConversationID: string(conversationID)}
	visible, err := st.CheckObservabilityScopes(ctx, []ObservabilityScope{scope, {}})
	if err != nil || !visible[scope.Key()] || !visible[(ObservabilityScope{}).Key()] {
		t.Fatalf("visible=%v, err=%v", visible, err)
	}
	if err := st.DeleteConversation(ctx, conversationID); err != nil {
		t.Fatal(err)
	}
	visible, err = st.CheckObservabilityScopes(ctx, []ObservabilityScope{scope})
	if err != nil || visible[scope.Key()] {
		t.Fatalf("deleted scope remains visible: %v, %v", visible, err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	st, err = NewSQLiteStoreWithConfig(path, filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	entries, err := st.ListObservabilityCleanup(ctx, 100)
	if err != nil || len(entries) != 1 || entries[0].Scope.ConversationID != string(conversationID) {
		t.Fatalf("entries=%v, err=%v", entries, err)
	}
	if err := st.AckObservabilityCleanup(ctx, entries[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := st.AckObservabilityCleanup(ctx, entries[0].ID); err != nil {
		t.Fatal(err)
	}
	entries, err = st.ListObservabilityCleanup(ctx, 100)
	if err != nil || len(entries) != 0 {
		t.Fatalf("ack entries=%v, err=%v", entries, err)
	}
}

func TestSQLiteObservabilityOutboxRollsBackWithFailedDeletion(t *testing.T) {
	st := mustNewSQLiteStore(t).(*SQLiteStore)
	defer st.Close()
	if err := st.DeleteConversation(context.Background(), "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("error=%v", err)
	}
	entries, err := st.ListObservabilityCleanup(context.Background(), 100)
	if err != nil || len(entries) != 0 {
		t.Fatalf("failed deletion published cleanup: %v, %v", entries, err)
	}
}

func TestSQLiteObservabilityRewriteCleansOnlyOldTurn(t *testing.T) {
	ctx := context.Background()
	st := mustNewSQLiteStore(t).(*SQLiteStore)
	defer st.Close()
	conversationID, turnID, _ := seedRewriteConversation(t, ctx, st)
	seedRewriteRunArtifacts(t, ctx, st, conversationID, turnID, "run-old")
	now := time.Now().UTC()
	message := domain.Message{ID: "msg-new", Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "新任务"}}, CreatedAt: now}
	turn := domain.ConversationTurn{ID: "turn-new", Status: domain.RunQueued, CreatedAt: now, Diagnostics: domain.Diagnostics{Capture: "detail"}}
	if err := st.RewriteCancelledTurn(ctx, conversationID, turnID, turn, message); err != nil {
		t.Fatal(err)
	}
	entries, err := st.ListObservabilityCleanup(ctx, 100)
	if err != nil || len(entries) != 1 || entries[0].Scope.TurnID != string(turnID) || entries[0].Scope.ConversationID != "" {
		t.Fatalf("entries=%v, err=%v", entries, err)
	}
	oldScope := ObservabilityScope{RunID: "run-old", TurnID: string(turnID), ConversationID: string(conversationID)}
	newScope := ObservabilityScope{TurnID: "turn-new", ConversationID: string(conversationID)}
	visible, err := st.CheckObservabilityScopes(ctx, []ObservabilityScope{oldScope, newScope})
	if err != nil || visible[oldScope.Key()] || !visible[newScope.Key()] {
		t.Fatalf("visible=%v, err=%v", visible, err)
	}
	saved, err := st.GetConversationTurn(ctx, "turn-new")
	if err != nil || saved.Diagnostics.Capture != "detail" {
		t.Fatalf("diagnostics lost: %+v, %v", saved, err)
	}
}

func TestSQLiteObservabilityScopeCheckHonorsCancelledContext(t *testing.T) {
	st := mustNewSQLiteStore(t).(*SQLiteStore)
	defer st.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := st.CheckObservabilityScopes(ctx, []ObservabilityScope{{ConversationID: "anything"}}); !errors.Is(err, context.Canceled) {
		t.Fatalf("error=%v", err)
	}
}
