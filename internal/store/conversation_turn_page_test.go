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

func TestJSONFileStoreListConversationTurnPageKeepsWholeTurns(t *testing.T) {
	ctx := context.Background()
	st, err := NewJSONFileStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewJSONFileStore() error = %v", err)
	}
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
	assertMessageIDs(t, shared.messages, []domain.ID{"msg-a-shared", "msg-b-shared-reply"})
	assertRunIDs(t, shared.runs, []domain.ID{"run-b-shared"})
	assertRunUserMessagesIncluded(t, shared.messages, shared.runs)
	if !shared.pageInfo.HasMoreBefore {
		t.Fatalf("agent-b shared run should retain earlier agent-b turns: %#v", shared.pageInfo)
	}
}

func TestSelectConversationTurnPageCountsOnlyUserMessagesAsTurns(t *testing.T) {
	base := time.Date(2026, 8, 4, 9, 0, 0, 0, time.UTC)
	messages := []domain.Message{
		{ID: "msg-user-1", AgentID: "agent-main", Role: domain.RoleUser, CreatedAt: base},
	}
	for index := 0; index < 25; index++ {
		role := domain.RoleTool
		if index%2 == 0 {
			role = domain.RoleAssistant
		}
		messages = append(messages, domain.Message{
			ID:        domain.ID("msg-generated-" + string(rune('a'+index))),
			AgentID:   "agent-main",
			Role:      role,
			RunID:     "run-1",
			CreatedAt: base.Add(time.Duration(index+1) * time.Second),
		})
	}
	messages = append(messages,
		domain.Message{ID: "msg-system-1", AgentID: "agent-main", Role: domain.RoleSystem, RunID: "run-1", CreatedAt: base.Add(30 * time.Second)},
		domain.Message{ID: "msg-user-2", AgentID: "agent-main", Role: domain.RoleUser, CreatedAt: base.Add(time.Minute)},
		domain.Message{ID: "msg-assistant-2", AgentID: "agent-main", Role: domain.RoleAssistant, RunID: "run-2", CreatedAt: base.Add(70 * time.Second)},
	)
	runs := []domain.Run{
		{ID: "run-1", AgentID: "agent-main", UserMessageID: "msg-user-1", Status: domain.RunCompleted, CreatedAt: base.Add(time.Second)},
		{ID: "run-2", AgentID: "agent-main", UserMessageID: "msg-user-2", Status: domain.RunCompleted, CreatedAt: base.Add(65 * time.Second)},
		{ID: "run-without-user-message", AgentID: "agent-main", UserMessageID: "msg-missing", Status: domain.RunRunning, CreatedAt: base.Add(80 * time.Second)},
	}

	recent := selectConversationTurnPage(messages, runs, ConversationTurnPageOptions{Limit: 1})
	assertMessageIDs(t, recent.messages, []domain.ID{"msg-user-2", "msg-assistant-2"})
	assertRunIDs(t, recent.runs, []domain.ID{"run-2"})
	assertRunUserMessagesIncluded(t, recent.messages, recent.runs)
	if !recent.pageInfo.HasMoreBefore {
		t.Fatalf("recent page should expose the earlier user message: %#v", recent.pageInfo)
	}

	previous := selectConversationTurnPage(messages, runs, ConversationTurnPageOptions{Limit: 1, Before: recent.pageInfo.OldestCursor})
	if len(previous.messages) != 15 {
		t.Fatalf("previous page should return one user turn and its 13 assistant/system messages, got %d messages", len(previous.messages))
	}
	if previous.messages[0].ID != "msg-user-1" || previous.messages[len(previous.messages)-1].ID != "msg-system-1" {
		t.Fatalf("previous messages = %v", messageIDs(previous.messages))
	}
	assertRunIDs(t, previous.runs, []domain.ID{"run-1"})
	assertRunUserMessagesIncluded(t, previous.messages, previous.runs)
	if previous.pageInfo.HasMoreBefore {
		t.Fatalf("previous page should contain the oldest user turn: %#v", previous.pageInfo)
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
	assertMessageIDs(t, page.Messages, []domain.ID{"msg-user-1", "msg-assistant-1", "msg-user-3", "msg-assistant-3", "msg-user-4", "msg-assistant-4"})
	assertRunIDs(t, page.Runs, []domain.ID{"run-1", "run-old-running", "run-3", "run-4", "run-4b"})
	assertRunEventIDs(t, page.RunEvents, map[domain.ID][]domain.ID{
		"run-1":           {"event-1"},
		"run-3":           {"event-3"},
		"run-4":           {"event-4"},
		"run-4b":          {"event-4b"},
		"run-old-running": {"event-old-running"},
	})
	assertRunUserMessagesIncluded(t, page.Messages, page.Runs)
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
	assertMessageIDs(t, page.Messages, []domain.ID{"msg-user-1", "msg-assistant-1", "msg-user-2", "msg-assistant-2"})
	assertRunIDs(t, page.Runs, []domain.ID{"run-1", "run-old-running", "run-2"})
	assertRunEventIDs(t, page.RunEvents, map[domain.ID][]domain.ID{
		"run-1":           {"event-1"},
		"run-2":           {"event-2"},
		"run-old-running": {"event-old-running"},
	})
	assertRunUserMessagesIncluded(t, page.Messages, page.Runs)
	if page.PageInfo.HasMoreBefore || page.PageInfo.OldestCursor == "" || page.PageInfo.NewestCursor == "" {
		t.Fatalf("page info = %#v", page.PageInfo)
	}
}

func assertMessageIDs(t *testing.T, messages []domain.Message, want []domain.ID) {
	t.Helper()
	assertIDs(t, messageIDs(messages), want)
}

func messageIDs(messages []domain.Message) []domain.ID {
	ids := make([]domain.ID, 0, len(messages))
	for _, message := range messages {
		ids = append(ids, message.ID)
	}
	return ids
}

func assertRunUserMessagesIncluded(t *testing.T, messages []domain.Message, runs []domain.Run) {
	t.Helper()
	userMessageIDs := make(map[domain.ID]bool)
	for _, message := range messages {
		if message.Role == domain.RoleUser {
			userMessageIDs[message.ID] = true
		}
	}
	for _, run := range runs {
		if !userMessageIDs[run.UserMessageID] {
			t.Fatalf("run %s references missing user message %s", run.ID, run.UserMessageID)
		}
	}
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
