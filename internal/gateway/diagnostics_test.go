package gateway

import (
	"context"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/observability"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

func TestDiagnosticsFreezeOnTurnAndDoNotCarryToNextMessage(t *testing.T) {
	mem := store.NewMemoryStore()
	conversation := domain.Conversation{ID: "conv-diagnostics", CreatedAt: time.Now().UTC(), Participants: []domain.ConversationAgent{{ID: "agent-1", Name: "员工一"}}}
	if err := mem.CreateConversation(context.Background(), conversation); err != nil {
		t.Fatal(err)
	}
	var started []runtime.RunInput
	s := &Service{Store: mem, StartRun: func(_ domain.ID, input runtime.RunInput) { started = append(started, input) }}
	origin := "00-11111111111111111111111111111111-2222222222222222-01"
	ctx := observability.ContextWithTraceparent(context.Background(), origin)
	ctx = WithDiagnostics(ctx, domain.Diagnostics{Capture: "detail"})
	first, err := s.DeliverUserMessage(ctx, conversation.ID, "agent-1", []domain.ContentBlock{{Type: domain.ContentText, Text: "本次详细诊断"}}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	turn, err := mem.GetConversationTurn(context.Background(), first.TurnID)
	if err != nil || turn.Diagnostics.Capture != "detail" || turn.TraceOrigin.Traceparent != origin {
		t.Fatalf("turn=%+v, error=%v", turn, err)
	}
	if len(started) != 1 || started[0].Diagnostics.Capture != "detail" || started[0].TraceOrigin.Traceparent != origin {
		t.Fatalf("input=%+v", started)
	}
	run, err := mem.GetRun(context.Background(), first.RunID)
	if err != nil || run.Diagnostics.Capture != "detail" || run.TraceOrigin.Traceparent != origin {
		t.Fatalf("run=%+v, error=%v", run, err)
	}
	second, err := s.DeliverUserMessage(context.Background(), conversation.ID, "agent-1", []domain.ContentBlock{{Type: domain.ContentText, Text: "恢复默认"}}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	turn, err = mem.GetConversationTurn(context.Background(), second.TurnID)
	if err != nil || turn.Diagnostics.Capture != "summary" || turn.TraceOrigin.Traceparent != "" {
		t.Fatalf("single-run capture leaked: %+v, %v", turn, err)
	}
}

func TestInboxDiagnosticsRetainsOnlyTraceparentAndCapture(t *testing.T) {
	origin := "00-11111111111111111111111111111111-2222222222222222-01"
	ctx := WithDiagnostics(observability.ContextWithTraceparent(context.Background(), origin), domain.Diagnostics{Capture: "detail"})
	original := map[string]any{"channel": "direct"}
	metadata := diagnosticsInboxMetadata(ctx, original)
	if len(original) != 1 {
		t.Fatal("mutated caller metadata")
	}
	restored := inboxDiagnosticsContext(context.Background(), domain.AgentInboxBatch{Entries: []domain.AgentInboxMessage{{Metadata: metadata}}})
	if observability.Traceparent(restored) != origin || diagnosticsFromContext(restored).Capture != "detail" {
		t.Fatal("queued diagnostics were lost")
	}
}
