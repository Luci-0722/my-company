package store

import (
	"context"
	"testing"
	"time"

	"nocode_go/internal/domain"
)

type conversationTurnPageStore interface {
	Store
	Close() error
}

func TestMemoryStoreListConversationTurnPageKeepsWholeTurns(t *testing.T) {
	ctx := context.Background()
	st := NewMemoryStore()
	seedConversationTurnPage(t, ctx, st)

	assertRecentConversationTurnPage(t, ctx, st)
	assertPreviousConversationTurnPage(t, ctx, st)
}

func TestSQLiteStoreListConversationTurnPageKeepsWholeTurns(t *testing.T) {
	ctx := context.Background()
	st, err := NewSQLiteStoreWithConfig(t.TempDir()+"/state.db", t.TempDir()+"/config.yaml")
	if err != nil {
		t.Fatalf("NewSQLiteStoreWithConfig() error = %v", err)
	}
	defer st.Close()
	seedConversationTurnPage(t, ctx, st)

	assertRecentConversationTurnPage(t, ctx, st)
	assertPreviousConversationTurnPage(t, ctx, st)
}

func TestSelectConversationTurnPageFiltersTurnsByAgent(t *testing.T) {
	base := time.Date(2026, 8, 3, 12, 0, 0, 0, time.UTC)
	messages := []domain.Message{
		{ID: "msg-a-1", AgentID: "agent-a", Role: domain.RoleUser, CreatedAt: base.Add(time.Minute)},
		{ID: "msg-a-reply-1", AgentID: "agent-a", Role: domain.RoleAssistant, RunID: "run-a-1", CreatedAt: base.Add(2 * time.Minute)},
		{ID: "msg-b-1", AgentID: "agent-b", Role: domain.RoleUser, CreatedAt: base.Add(3 * time.Minute)},
		{ID: "msg-b-reply-1", AgentID: "agent-b", Role: domain.RoleAssistant, RunID: "run-b-1", CreatedAt: base.Add(4 * time.Minute)},
		{ID: "msg-a-2", AgentID: "agent-a", Role: domain.RoleUser, CreatedAt: base.Add(5 * time.Minute)},
		{ID: "msg-a-reply-2", AgentID: "agent-a", Role: domain.RoleAssistant, RunID: "run-a-2", CreatedAt: base.Add(6 * time.Minute)},
		{ID: "msg-a-shared", AgentID: "group", Role: domain.RoleUser, CreatedAt: base.Add(7 * time.Minute)},
		{ID: "msg-b-shared-reply", AgentID: "agent-b", Role: domain.RoleAssistant, RunID: "run-b-shared", CreatedAt: base.Add(8 * time.Minute)},
	}
	runs := []domain.Run{
		{ID: "run-a-1", AgentID: "agent-a", UserMessageID: "msg-a-1", Status: domain.RunCompleted, CreatedAt: base.Add(90 * time.Second)},
		{ID: "run-b-1", AgentID: "agent-b", UserMessageID: "msg-b-1", Status: domain.RunCompleted, CreatedAt: base.Add(210 * time.Second)},
		{ID: "run-a-2", AgentID: "agent-a", UserMessageID: "msg-a-2", Status: domain.RunCompleted, CreatedAt: base.Add(330 * time.Second)},
		{ID: "run-b-shared", AgentID: "agent-b", UserMessageID: "msg-a-shared", Status: domain.RunCompleted, CreatedAt: base.Add(450 * time.Second)},
	}

	recent := selectConversationTurnPage(messages, runs, ConversationTurnPageOptions{Limit: 1, AgentID: "agent-a"})
	assertMessageIDs(t, recent.messages, []domain.ID{"msg-a-2", "msg-a-reply-2"})
	assertRunIDs(t, recent.runs, []domain.ID{"run-a-2"})
	if !recent.pageInfo.HasMoreBefore {
		t.Fatalf("agent-a recent page should expose earlier agent-a turns: %#v", recent.pageInfo)
	}

	previous := selectConversationTurnPage(messages, runs, ConversationTurnPageOptions{Limit: 1, Before: recent.pageInfo.OldestCursor, AgentID: "agent-a"})
	assertMessageIDs(t, previous.messages, []domain.ID{"msg-a-1", "msg-a-reply-1"})
	assertRunIDs(t, previous.runs, []domain.ID{"run-a-1"})
	if previous.pageInfo.HasMoreBefore {
		t.Fatalf("agent-a previous page should be the oldest agent-a turn: %#v", previous.pageInfo)
	}

	shared := selectConversationTurnPage(messages, runs, ConversationTurnPageOptions{Limit: 1, AgentID: "agent-b"})
	assertMessageIDs(t, shared.messages, []domain.ID{"msg-b-shared-reply"})
	assertRunIDs(t, shared.runs, []domain.ID{"run-b-shared"})
	if !shared.pageInfo.HasMoreBefore {
		t.Fatalf("agent-b shared run should retain earlier agent-b turns: %#v", shared.pageInfo)
	}
}

func seedConversationTurnPage(t *testing.T, ctx context.Context, st Store) {
	t.Helper()
	base := time.Date(2026, 6, 19, 8, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{
		ID:            "conv-turn-page",
		Title:         "轮次分页",
		WorkspacePath: t.TempDir(),
		CreatedAt:     base,
		UpdatedAt:     base,
	}
	if err := st.CreateConversation(ctx, conversation); err != nil {
		t.Fatalf("CreateConversation() error = %v", err)
	}
	for index := 1; index <= 4; index++ {
		message := domain.Message{
			ID:             domain.ID("msg-user-" + string(rune('0'+index))),
			ConversationID: conversation.ID,
			AgentID:        "agent-main",
			Role:           domain.RoleUser,
			Content:        []domain.ContentBlock{{Type: domain.ContentText, Text: "第" + string(rune('0'+index)) + "轮"}},
			CreatedAt:      base.Add(time.Duration(index) * time.Minute),
		}
		if err := st.AddMessage(ctx, message); err != nil {
			t.Fatalf("AddMessage(%s) error = %v", message.ID, err)
		}
		run := domain.Run{
			ID:             domain.ID("run-" + string(rune('0'+index))),
			ConversationID: conversation.ID,
			AgentID:        "agent-main",
			UserMessageID:  message.ID,
			Status:         domain.RunCompleted,
			CreatedAt:      message.CreatedAt.Add(10 * time.Second),
		}
		if err := st.CreateRun(ctx, run); err != nil {
			t.Fatalf("CreateRun(%s) error = %v", run.ID, err)
		}
		event := domain.Event{
			ID:             domain.ID("event-" + string(rune('0'+index))),
			RunID:          run.ID,
			ConversationID: conversation.ID,
			Type:           domain.EventRunCompleted,
			CreatedAt:      run.CreatedAt.Add(10 * time.Second),
		}
		if err := st.AppendEvent(ctx, event); err != nil {
			t.Fatalf("AppendEvent(%s) error = %v", event.ID, err)
		}
		assistant := domain.Message{
			ID:             domain.ID("msg-assistant-" + string(rune('0'+index))),
			ConversationID: conversation.ID,
			AgentID:        "agent-main",
			Role:           domain.RoleAssistant,
			RunID:          run.ID,
			Content:        []domain.ContentBlock{{Type: domain.ContentText, Text: "第" + string(rune('0'+index)) + "轮回复"}},
			CreatedAt:      event.CreatedAt.Add(10 * time.Second),
		}
		if err := st.AddMessage(ctx, assistant); err != nil {
			t.Fatalf("AddMessage(%s) error = %v", assistant.ID, err)
		}
	}
	secondAgentRun := domain.Run{
		ID:             "run-4b",
		ConversationID: conversation.ID,
		AgentID:        "agent-plan",
		UserMessageID:  "msg-user-4",
		Status:         domain.RunCompleted,
		CreatedAt:      base.Add(4*time.Minute + 20*time.Second),
	}
	if err := st.CreateRun(ctx, secondAgentRun); err != nil {
		t.Fatalf("CreateRun(%s) error = %v", secondAgentRun.ID, err)
	}
	if err := st.AppendEvent(ctx, domain.Event{ID: "event-4b", RunID: secondAgentRun.ID, ConversationID: conversation.ID, Type: domain.EventRunCompleted, CreatedAt: secondAgentRun.CreatedAt.Add(10 * time.Second)}); err != nil {
		t.Fatalf("AppendEvent(event-4b) error = %v", err)
	}
	unattached := domain.Run{
		ID:             "run-unattached",
		ConversationID: conversation.ID,
		AgentID:        "agent-main",
		Status:         domain.RunCompleted,
		CreatedAt:      base.Add(5 * time.Minute),
	}
	if err := st.CreateRun(ctx, unattached); err != nil {
		t.Fatalf("CreateRun(%s) error = %v", unattached.ID, err)
	}
	if err := st.AppendEvent(ctx, domain.Event{ID: "event-unattached", RunID: unattached.ID, ConversationID: conversation.ID, Type: domain.EventRunCompleted, CreatedAt: unattached.CreatedAt.Add(10 * time.Second)}); err != nil {
		t.Fatalf("AppendEvent(event-unattached) error = %v", err)
	}
	oldRunning := domain.Run{
		ID:             "run-old-running",
		ConversationID: conversation.ID,
		AgentID:        "agent-main",
		UserMessageID:  "msg-user-1",
		Status:         domain.RunRunning,
		CreatedAt:      base.Add(90 * time.Second),
	}
	if err := st.CreateRun(ctx, oldRunning); err != nil {
		t.Fatalf("CreateRun(%s) error = %v", oldRunning.ID, err)
	}
	if err := st.AppendEvent(ctx, domain.Event{ID: "event-old-running", RunID: oldRunning.ID, ConversationID: conversation.ID, Type: domain.EventRunStarted, CreatedAt: oldRunning.CreatedAt.Add(time.Second)}); err != nil {
		t.Fatalf("AppendEvent(event-old-running) error = %v", err)
	}
}

func assertRecentConversationTurnPage(t *testing.T, ctx context.Context, st Store) {
	t.Helper()
	page, err := st.ListConversationTurnPage(ctx, "conv-turn-page", ConversationTurnPageOptions{Limit: 2})
	if err != nil {
		t.Fatalf("ListConversationTurnPage() error = %v", err)
	}
	assertMessageIDs(t, page.Messages, []domain.ID{"msg-user-4", "msg-assistant-4"})
	assertRunIDs(t, page.Runs, []domain.ID{"run-4", "run-4b", "run-unattached", "run-old-running"})
	assertRunEventIDs(t, page.RunEvents, map[domain.ID][]domain.ID{
		"run-4":           {"event-4"},
		"run-4b":          {"event-4b"},
		"run-unattached":  {"event-unattached"},
		"run-old-running": {"event-old-running"},
	})
	if !page.PageInfo.HasMoreBefore || page.PageInfo.OldestCursor == "" || page.PageInfo.TurnLimit != 2 {
		t.Fatalf("page info = %#v", page.PageInfo)
	}
}

func assertPreviousConversationTurnPage(t *testing.T, ctx context.Context, st Store) {
	t.Helper()
	recent, err := st.ListConversationTurnPage(ctx, "conv-turn-page", ConversationTurnPageOptions{Limit: 2})
	if err != nil {
		t.Fatalf("recent ListConversationTurnPage() error = %v", err)
	}
	page, err := st.ListConversationTurnPage(ctx, "conv-turn-page", ConversationTurnPageOptions{Limit: 2, Before: recent.PageInfo.OldestCursor})
	if err != nil {
		t.Fatalf("previous ListConversationTurnPage() error = %v", err)
	}
	assertMessageIDs(t, page.Messages, []domain.ID{"msg-user-2", "msg-assistant-2", "msg-user-3", "msg-assistant-3"})
	assertRunIDs(t, page.Runs, []domain.ID{"run-2", "run-3", "run-old-running"})
	assertRunEventIDs(t, page.RunEvents, map[domain.ID][]domain.ID{
		"run-2":           {"event-2"},
		"run-3":           {"event-3"},
		"run-old-running": {"event-old-running"},
	})
	if !page.PageInfo.HasMoreBefore || page.PageInfo.OldestCursor == "" || page.PageInfo.NewestCursor == "" {
		t.Fatalf("page info = %#v", page.PageInfo)
	}
}

func assertMessageIDs(t *testing.T, messages []domain.Message, want []domain.ID) {
	t.Helper()
	got := make([]domain.ID, 0, len(messages))
	for _, message := range messages {
		got = append(got, message.ID)
	}
	assertIDs(t, got, want)
}

func assertRunIDs(t *testing.T, runs []domain.Run, want []domain.ID) {
	t.Helper()
	got := make([]domain.ID, 0, len(runs))
	for _, run := range runs {
		got = append(got, run.ID)
	}
	assertIDs(t, got, want)
}

func assertRunEventIDs(t *testing.T, runEvents map[domain.ID][]domain.Event, want map[domain.ID][]domain.ID) {
	t.Helper()
	for runID, wantIDs := range want {
		gotEvents, ok := runEvents[runID]
		if !ok {
			t.Fatalf("run %s does not expose events for page response", runID)
		}
		got := make([]domain.ID, 0, len(gotEvents))
		for _, event := range gotEvents {
			got = append(got, event.ID)
		}
		assertIDs(t, got, wantIDs)
	}
}

func assertIDs(t *testing.T, got []domain.ID, want []domain.ID) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("ids = %v, want %v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("ids = %v, want %v", got, want)
		}
	}
}
