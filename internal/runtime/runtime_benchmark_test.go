package runtime

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func BenchmarkJSONFileStoreAppendDeltaEvent(b *testing.B) {
	ctx := context.Background()
	s, err := store.NewJSONFileStore(b.TempDir())
	if err != nil {
		b.Fatal(err)
	}
	conversationID := domain.ID("conv-bench")
	runID := domain.ID("run-bench")
	now := time.Now().UTC()
	if err := s.CreateConversation(ctx, domain.Conversation{
		ID:       conversationID,
		Title:    "benchmark",
		ThreadID: "thread-bench",
		Team: domain.ConversationTeam{
			TemplateID:              "dev",
			Name:            "内置团队",
			LeaderAgentType: "main",
			AgentTypes:      []domain.TeamAgentConfig{{Type: "main"}},
		},
		Participants:  []domain.ConversationAgent{{ID: "main", Type: "main", Name: "Main", JoinedAt: now}},
		WorkspacePath: b.TempDir(),
		CreatedAt:     now,
		UpdatedAt:     now,
	}); err != nil {
		b.Fatal(err)
	}
	if err := s.CreateRun(ctx, domain.Run{
		ID:             runID,
		ConversationID: conversationID,
		AgentID:        "main",
		Status:         domain.RunRunning,
		CreatedAt:      now,
	}); err != nil {
		b.Fatal(err)
	}
	payload := map[string]any{"text": strings.Repeat("x", 80)}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := s.AppendEvent(ctx, domain.Event{
			ID:             domain.NewID("evt"),
			Type:           domain.EventAssistantDelta,
			RunID:          runID,
			ConversationID: conversationID,
			Payload:        payload,
			CreatedAt:      now,
		}); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSQLiteStoreAppendDeltaEvent(b *testing.B) {
	ctx := context.Background()
	dir := b.TempDir()
	s, err := store.NewSQLiteStoreWithConfig(filepath.Join(dir, "state.db"), filepath.Join(dir, "config.yaml"))
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	conversationID := domain.ID("conv-bench")
	runID := domain.ID("run-bench")
	now := time.Now().UTC()
	if err := s.CreateConversation(ctx, domain.Conversation{
		ID:       conversationID,
		Title:    "benchmark",
		ThreadID: "thread-bench",
		Team: domain.ConversationTeam{
			TemplateID:              "dev",
			Name:            "内置团队",
			LeaderAgentType: "main",
			AgentTypes:      []domain.TeamAgentConfig{{Type: "main"}},
		},
		Participants:  []domain.ConversationAgent{{ID: "main", Type: "main", Name: "Main", JoinedAt: now}},
		WorkspacePath: b.TempDir(),
		CreatedAt:     now,
		UpdatedAt:     now,
	}); err != nil {
		b.Fatal(err)
	}
	if err := s.CreateRun(ctx, domain.Run{
		ID:             runID,
		ConversationID: conversationID,
		AgentID:        "main",
		Status:         domain.RunRunning,
		CreatedAt:      now,
	}); err != nil {
		b.Fatal(err)
	}
	payload := map[string]any{"text": strings.Repeat("x", 80)}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := s.AppendEvent(ctx, domain.Event{
			ID:             domain.NewID("evt"),
			Type:           domain.EventAssistantDelta,
			RunID:          runID,
			ConversationID: conversationID,
			Payload:        payload,
			CreatedAt:      now,
		}); err != nil {
			b.Fatal(err)
		}
	}
}
