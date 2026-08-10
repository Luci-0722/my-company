package api

import (
	"context"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/gateway"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

func TestCancelAbandonedRunSynchronizesConversationTurn(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	conversation := seedRunRecoveryConversation(t, ctx, memory)
	startedAt := time.Now().UTC().Add(-time.Minute)
	turn := seedRunRecoveryTurn(t, ctx, memory, conversation.ID, "agent-main", "turn-running", domain.RunRunning, startedAt)
	run := domain.Run{
		ID:             "run-running",
		ConversationID: conversation.ID,
		AgentID:        "agent-main",
		TurnID:         turn.ID,
		Status:         domain.RunRunning,
		CreatedAt:      startedAt,
		StartedAt:      startedAt,
	}
	if err := memory.CreateRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	server := &Server{store: memory}

	if err := server.cancelAbandonedRun(ctx, run); err != nil {
		t.Fatal(err)
	}

	recoveredRun, err := memory.GetRun(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	recoveredTurn, err := memory.GetConversationTurn(ctx, turn.ID)
	if err != nil {
		t.Fatal(err)
	}
	if recoveredRun.Status != domain.RunCancelled || recoveredTurn.Status != domain.RunCancelled {
		t.Fatalf("run status = %s, turn status = %s", recoveredRun.Status, recoveredTurn.Status)
	}
	if recoveredRun.Error != abandonedRunMessage || recoveredTurn.Error != abandonedRunMessage {
		t.Fatalf("run error = %q, turn error = %q", recoveredRun.Error, recoveredTurn.Error)
	}
	if recoveredRun.FinishedAt.IsZero() || !recoveredTurn.FinishedAt.Equal(recoveredRun.FinishedAt) {
		t.Fatalf("run finishedAt = %s, turn finishedAt = %s", recoveredRun.FinishedAt, recoveredTurn.FinishedAt)
	}
}

func TestCancelAbandonedRunsRepairsStaleTerminalTurnAndWakesQueue(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	conversation := seedRunRecoveryConversation(t, ctx, memory)
	startedAt := time.Now().UTC().Add(-time.Minute)
	finishedAt := startedAt.Add(30 * time.Second)
	staleTurn := seedRunRecoveryTurn(t, ctx, memory, conversation.ID, "agent-main", "turn-stale", domain.RunRunning, startedAt)
	if err := memory.CreateRun(ctx, domain.Run{
		ID:             "run-cancelled",
		ConversationID: conversation.ID,
		AgentID:        "agent-main",
		TurnID:         staleTurn.ID,
		Status:         domain.RunCancelled,
		Error:          abandonedRunMessage,
		CreatedAt:      startedAt,
		StartedAt:      startedAt,
		FinishedAt:     finishedAt,
	}); err != nil {
		t.Fatal(err)
	}
	queuedTurn := seedRunRecoveryTurn(t, ctx, memory, conversation.ID, "agent-main", "turn-queued", domain.RunQueued, finishedAt.Add(time.Second))
	startedInputs := make(chan runtime.RunInput, 1)
	messageGateway := &gateway.Service{
		Store:   memory,
		Runtime: &runtime.Runtime{Store: memory},
		StartRun: func(_ domain.ID, input runtime.RunInput) {
			startedInputs <- input
		},
	}
	server := &Server{store: memory, gateway: messageGateway}

	server.cancelAbandonedRuns(ctx)

	recoveredTurn, err := memory.GetConversationTurn(ctx, staleTurn.ID)
	if err != nil {
		t.Fatal(err)
	}
	if recoveredTurn.Status != domain.RunCancelled || !recoveredTurn.FinishedAt.Equal(finishedAt) {
		t.Fatalf("recovered turn = %#v", recoveredTurn)
	}
	select {
	case input := <-startedInputs:
		if input.TurnID != queuedTurn.ID || input.AgentID != "agent-main" {
			t.Fatalf("started input = %#v", input)
		}
	default:
		t.Fatal("排队轮次没有在恢复后启动")
	}
	claimedTurn, err := memory.GetConversationTurn(ctx, queuedTurn.ID)
	if err != nil {
		t.Fatal(err)
	}
	if claimedTurn.Status != domain.RunRunning {
		t.Fatalf("queued turn status = %s", claimedTurn.Status)
	}
}

func seedRunRecoveryConversation(t *testing.T, ctx context.Context, memory *store.MemoryStore) domain.Conversation {
	t.Helper()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID: "conv-run-recovery", Kind: domain.ConversationKindTeam, Title: "恢复测试",
		Participants: []domain.ConversationAgent{{ID: "agent-main", Name: "负责人", IsLeader: true, JoinedAt: now}},
		CreatedAt:    now, UpdatedAt: now,
	}
	if err := memory.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	return conversation
}

func seedRunRecoveryTurn(t *testing.T, ctx context.Context, memory *store.MemoryStore, conversationID domain.ID, agentID string, turnID domain.ID, status domain.RunStatus, createdAt time.Time) domain.ConversationTurn {
	t.Helper()
	message := domain.Message{
		ID: domain.ID("msg-" + string(turnID)), ConversationID: conversationID, AgentID: agentID,
		Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "测试消息"}}, CreatedAt: createdAt,
	}
	turn := domain.ConversationTurn{
		ID: turnID, ConversationID: conversationID, AgentID: agentID, TriggerMessageID: message.ID,
		Status: status, Source: domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceHuman, Channel: "chat", SourceMessageID: message.ID},
		CreatedAt: createdAt,
	}
	if status == domain.RunRunning {
		turn.StartedAt = createdAt
	}
	if err := memory.CreateConversationTurnWithMessage(ctx, turn, message); err != nil {
		t.Fatal(err)
	}
	return turn
}
