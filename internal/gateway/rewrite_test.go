package gateway

import (
	"context"
	"errors"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

func seedCancelledRewriteTurn(t *testing.T, ctx context.Context, mem *store.MemoryStore, conversationID domain.ID, agentID string) domain.ID {
	t.Helper()
	now := time.Now().UTC()
	message := domain.Message{ID: "msg-cancelled", ConversationID: conversationID, AgentID: agentID, Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "待重写"}}, CreatedAt: now}
	turn := domain.ConversationTurn{
		ID: "turn-cancelled", ConversationID: conversationID, AgentID: agentID,
		Source: domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceHuman, Channel: "chat", SourceMessageID: message.ID},
		Status: domain.RunCancelled, CreatedAt: now, FinishedAt: now,
	}
	if err := mem.CreateConversationTurnWithMessage(ctx, turn, message); err != nil {
		t.Fatal(err)
	}
	return turn.ID
}

func TestRewriteTurnSuccess(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	turnID := seedCancelledRewriteTurn(t, ctx, mem, conversation.ID, "main")
	// 已终态的旧 run。
	if err := mem.CreateRun(ctx, domain.Run{ID: "run-cancelled", ConversationID: conversation.ID, AgentID: "main", TurnID: turnID, Status: domain.RunCancelled, CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}

	service := &Service{Store: mem, Inbox: runtime.NewMemoryAgentInbox(), Runtime: &runtime.Runtime{Store: mem}}
	var startedRunID domain.ID
	service.StartRun = func(runID domain.ID, _ runtime.RunInput) {
		startedRunID = runID
	}

	result, err := service.RewriteTurn(ctx, conversation.ID, turnID, []domain.ContentBlock{{Type: domain.ContentText, Text: "重写后"}}, nil)
	if err != nil {
		t.Fatalf("RewriteTurn: %v", err)
	}
	if result.Message.ID == "" || result.TurnID == "" || result.TurnID == turnID {
		t.Fatalf("result = %#v", result)
	}
	if startedRunID == "" {
		t.Fatal("应启动新 run")
	}
	// 旧 turn 已删除。
	if _, err := mem.GetConversationTurn(ctx, turnID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("旧 turn 应被删除，got err=%v", err)
	}
	// 新 turn 已写入。
	if _, err := mem.GetConversationTurn(ctx, result.TurnID); err != nil {
		t.Fatalf("新 turn 应存在: %v", err)
	}
}

func TestRewriteTurnRejectsActiveRun(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	turnID := seedCancelledRewriteTurn(t, ctx, mem, conversation.ID, "main")
	// 未终态的旧 run。
	if err := mem.CreateRun(ctx, domain.Run{ID: "run-active", ConversationID: conversation.ID, AgentID: "main", TurnID: turnID, Status: domain.RunRunning, CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}

	service := &Service{Store: mem, Inbox: runtime.NewMemoryAgentInbox(), Runtime: &runtime.Runtime{Store: mem}}
	started := false
	service.StartRun = func(domain.ID, runtime.RunInput) { started = true }

	_, err := service.RewriteTurn(ctx, conversation.ID, turnID, []domain.ContentBlock{{Type: domain.ContentText, Text: "重写后"}}, nil)
	if !errors.Is(err, ErrTurnRunActive) {
		t.Fatalf("err = %v, want ErrTurnRunActive", err)
	}
	if started {
		t.Fatal("不应启动新 run")
	}
	// 旧 turn 保留。
	if _, err := mem.GetConversationTurn(ctx, turnID); err != nil {
		t.Fatalf("拒绝时旧 turn 应保留: %v", err)
	}
}
