package store

import (
	"context"
	"fmt"
	"sort"
	"testing"
	"time"

	"nocode_go/internal/domain"
)

func TestListAgentMessagesOnlyReturnsTargetAgent(t *testing.T) {
	tests := []struct {
		name string
		open func(*testing.T) Store
	}{
		{name: "memory", open: func(*testing.T) Store { return NewMemoryStore() }},
		{name: "json", open: func(t *testing.T) Store {
			st, err := NewJSONFileStore(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			return st
		}},
		{name: "sqlite", open: func(t *testing.T) Store {
			st, err := NewSQLiteStoreWithConfig(t.TempDir()+"/state.db", t.TempDir()+"/config.yaml")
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
			base := time.Date(2026, 8, 24, 10, 0, 0, 0, time.UTC)
			conversation := domain.Conversation{ID: "conv-agent-messages", Title: "员工消息查询", CreatedAt: base, UpdatedAt: base}
			if err := st.CreateConversation(ctx, conversation); err != nil {
				t.Fatal(err)
			}
			for _, message := range []domain.Message{
				{ID: "msg-target-1", ConversationID: conversation.ID, AgentID: "target", Role: domain.RoleUser, CreatedAt: base},
				{ID: "msg-other", ConversationID: conversation.ID, AgentID: "other", Role: domain.RoleUser, CreatedAt: base.Add(time.Second)},
				{ID: "msg-target-2", ConversationID: conversation.ID, AgentID: "target", Role: domain.RoleAssistant, CreatedAt: base.Add(2 * time.Second)},
			} {
				if err := st.AddMessage(ctx, message); err != nil {
					t.Fatal(err)
				}
			}
			messages, err := st.ListAgentMessages(ctx, conversation.ID, "target")
			if err != nil {
				t.Fatal(err)
			}
			if len(messages) != 2 || messages[0].ID != "msg-target-1" || messages[1].ID != "msg-target-2" {
				t.Fatalf("messages = %#v", messages)
			}
		})
	}
}

func TestConversationItemsKeepGlobalInterleavingAcrossTurns(t *testing.T) {
	ctx := context.Background()
	st := NewMemoryStore()
	base := time.Date(2026, 8, 4, 11, 39, 0, 0, time.Local)
	conversation := domain.Conversation{ID: "conv-interleaved", Title: "交错恢复", CreatedAt: base, UpdatedAt: base}
	if err := st.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	rootMessage := domain.Message{ID: "msg-root", ConversationID: conversation.ID, AgentID: "agent-main", Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "开始处理"}}, CreatedAt: base}
	rootTurn := domain.ConversationTurn{ID: "turn-root", ConversationID: conversation.ID, AgentID: "agent-main", Status: domain.RunRunning, Source: domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceHuman, Channel: "chat", SourceMessageID: rootMessage.ID}, CreatedAt: base}
	if err := st.CreateConversationTurnWithMessage(ctx, rootTurn, rootMessage); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateRun(ctx, domain.Run{ID: "run-root", ConversationID: conversation.ID, AgentID: "agent-main", TurnID: rootTurn.ID, Status: domain.RunRunning, CreatedAt: base}); err != nil {
		t.Fatal(err)
	}
	for index, minute := range []int{1, 2} {
		message := domain.Message{
			ID: domain.ID(fmt.Sprintf("msg-notice-%d", index+1)), ConversationID: conversation.ID, AgentID: "agent-main", Role: domain.RoleUser,
			Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "模型上下文"}}, Notice: &domain.ConversationNotice{Channel: "group", SenderName: fmt.Sprintf("员工%d", index+1), Title: "在群聊发来一条消息", Summary: "进展同步"}, CreatedAt: base.Add(time.Duration(minute) * time.Minute),
		}
		turn := domain.ConversationTurn{ID: domain.ID(fmt.Sprintf("turn-notice-%d", index+1)), ConversationID: conversation.ID, AgentID: "agent-main", Status: domain.RunQueued, Source: domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceAgent, Channel: "group", SourceMessageID: message.ID}, CreatedAt: message.CreatedAt}
		if err := st.CreateConversationTurnWithMessage(ctx, turn, message); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.AddMessage(ctx, domain.Message{ID: "msg-reply", ConversationID: conversation.ID, AgentID: "agent-main", Role: domain.RoleAssistant, TurnID: rootTurn.ID, RunID: "run-root", Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "11:44 回复"}}, CreatedAt: base.Add(5 * time.Minute)}); err != nil {
		t.Fatal(err)
	}
	page, err := st.ListConversationTurnPage(ctx, conversation.ID, ConversationTurnPageOptions{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	items := make([]domain.ConversationItem, 0)
	for _, snapshot := range page.Turns {
		items = append(items, snapshot.Items...)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Sequence < items[j].Sequence })
	if len(items) != 4 || items[0].Message == nil || items[0].Message.ID != "msg-root" || items[1].Notice == nil || items[1].Notice.SenderName != "员工1" || items[2].Notice == nil || items[2].Notice.SenderName != "员工2" || items[3].Message == nil || items[3].Message.ID != "msg-reply" {
		t.Fatalf("interleaved items = %#v", items)
	}
}

func TestConversationTurnPageUsesExplicitTurnsAndMergesActiveTurns(t *testing.T) {
	tests := []struct {
		name string
		open func(*testing.T) Store
	}{
		{name: "memory", open: func(*testing.T) Store { return NewMemoryStore() }},
		{name: "json", open: func(t *testing.T) Store {
			st, err := NewJSONFileStore(t.TempDir())
			if err != nil {
				t.Fatalf("NewJSONFileStore() error = %v", err)
			}
			return st
		}},
		{name: "sqlite", open: func(t *testing.T) Store {
			st, err := NewSQLiteStoreWithConfig(t.TempDir()+"/state.db", t.TempDir()+"/config.yaml")
			if err != nil {
				t.Fatalf("NewSQLiteStoreWithConfig() error = %v", err)
			}
			t.Cleanup(func() { _ = st.Close() })
			return st
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			st := test.open(t)
			seedExplicitTurnPage(t, ctx, st)

			page, err := st.ListConversationTurnPage(ctx, "conv-turn-page", ConversationTurnPageOptions{Limit: 2})
			if err != nil {
				t.Fatalf("ListConversationTurnPage() error = %v", err)
			}
			if got := snapshotTurnIDs(page.Turns); fmt.Sprint(got) != "[turn-1 turn-4 turn-plan]" {
				t.Fatalf("turns = %v, want active turn plus latest two turns", got)
			}
			if !page.PageInfo.HasMoreBefore || page.PageInfo.TurnLimit != 2 || page.EventCursor == 0 {
				t.Fatalf("page info = %#v, cursor = %d", page.PageInfo, page.EventCursor)
			}
			for _, snapshot := range page.Turns {
				for _, run := range snapshot.Runs {
					if run.TurnID != snapshot.Turn.ID {
						t.Fatalf("run %s references turn %s, nested under %s", run.ID, run.TurnID, snapshot.Turn.ID)
					}
				}
			}
			if len(page.Turns[0].Items) != 62 {
				t.Fatalf("first turn item count = %d, want trigger + 60 assistant messages + event", len(page.Turns[0].Items))
			}

			filtered, err := st.ListConversationTurnPage(ctx, "conv-turn-page", ConversationTurnPageOptions{Limit: 1, AgentID: "agent-plan"})
			if err != nil {
				t.Fatalf("ListConversationTurnPage(agent) error = %v", err)
			}
			if got := snapshotTurnIDs(filtered.Turns); fmt.Sprint(got) != "[turn-plan]" {
				t.Fatalf("filtered turns = %v", got)
			}

			lateMessage := domain.Message{ID: "msg-after-snapshot", ConversationID: "conv-turn-page", AgentID: "agent-main", Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "快照后的消息"}}, CreatedAt: time.Now().UTC()}
			lateTurn := domain.ConversationTurn{ID: "turn-after-snapshot", ConversationID: "conv-turn-page", AgentID: "agent-main", Status: domain.RunQueued, Source: domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceHuman, Channel: "chat", SourceMessageID: lateMessage.ID}, CreatedAt: lateMessage.CreatedAt}
			if err := st.CreateConversationTurnWithMessage(ctx, lateTurn, lateMessage); err != nil {
				t.Fatalf("CreateConversationTurnWithMessage(late) error = %v", err)
			}
			replay, err := st.ListConversationEventsAfter(ctx, "conv-turn-page", page.EventCursor)
			if err != nil {
				t.Fatalf("ListConversationEventsAfter() error = %v", err)
			}
			if len(replay) != 1 || replay[0].Type != domain.EventMessageAdded {
				t.Fatalf("cursor replay = %#v", replay)
			}
			payload, ok := replay[0].Payload.(map[string]any)
			message, messageOK := payload["message"].(domain.Message)
			if !ok || !messageOK || message.ID != lateMessage.ID {
				t.Fatalf("replayed message = %#v", replay[0].Payload)
			}
		})
	}
}

func seedExplicitTurnPage(t *testing.T, ctx context.Context, st Store) {
	t.Helper()
	base := time.Date(2026, 8, 4, 8, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-turn-page", Title: "轮次分页", WorkspacePath: t.TempDir(), CreatedAt: base, UpdatedAt: base}
	if err := st.CreateConversation(ctx, conversation); err != nil {
		t.Fatalf("CreateConversation() error = %v", err)
	}
	for index := 1; index <= 4; index++ {
		turnID := domain.ID(fmt.Sprintf("turn-%d", index))
		messageID := domain.ID(fmt.Sprintf("msg-%d", index))
		status := domain.RunCompleted
		if index == 1 {
			status = domain.RunRunning
		}
		turn := domain.ConversationTurn{
			ID: turnID, ConversationID: conversation.ID, AgentID: "agent-main", Status: status,
			Source:    domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceHuman, Channel: "chat", SourceMessageID: messageID},
			CreatedAt: base.Add(time.Duration(index) * time.Minute),
		}
		message := domain.Message{
			ID: messageID, ConversationID: conversation.ID, AgentID: "agent-main", Role: domain.RoleUser,
			Content: []domain.ContentBlock{{Type: domain.ContentText, Text: fmt.Sprintf("第%d轮", index)}}, CreatedAt: turn.CreatedAt,
		}
		if err := st.CreateConversationTurnWithMessage(ctx, turn, message); err != nil {
			t.Fatalf("CreateConversationTurnWithMessage(%s) error = %v", turnID, err)
		}
		run := domain.Run{ID: domain.ID(fmt.Sprintf("run-%d", index)), ConversationID: conversation.ID, AgentID: "agent-main", TurnID: turnID, Status: status, CreatedAt: turn.CreatedAt.Add(time.Second)}
		if err := st.CreateRun(ctx, run); err != nil {
			t.Fatalf("CreateRun(%s) error = %v", run.ID, err)
		}
		messageCount := 1
		if index == 1 {
			messageCount = 60
		}
		for itemIndex := 0; itemIndex < messageCount; itemIndex++ {
			assistant := domain.Message{
				ID: domain.ID(fmt.Sprintf("assistant-%d-%d", index, itemIndex)), ConversationID: conversation.ID,
				AgentID: "agent-main", Role: domain.RoleAssistant, TurnID: turnID, RunID: run.ID,
				Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "回复"}}, CreatedAt: run.CreatedAt.Add(time.Duration(itemIndex+1) * time.Second),
			}
			if err := st.AddMessage(ctx, assistant); err != nil {
				t.Fatalf("AddMessage(%s) error = %v", assistant.ID, err)
			}
		}
		if err := st.AppendEvent(ctx, domain.Event{ID: domain.ID(fmt.Sprintf("event-%d", index)), RunID: run.ID, ConversationID: conversation.ID, Type: domain.EventRunCompleted, CreatedAt: run.CreatedAt.Add(90 * time.Second)}); err != nil {
			t.Fatalf("AppendEvent(%s) error = %v", run.ID, err)
		}
	}
	planMessage := domain.Message{ID: "msg-plan", ConversationID: conversation.ID, AgentID: "agent-plan", Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "规划"}}, CreatedAt: base.Add(5 * time.Minute)}
	planTurn := domain.ConversationTurn{ID: "turn-plan", ConversationID: conversation.ID, AgentID: "agent-plan", Status: domain.RunCompleted, Source: domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceAgent, Channel: "direct", SourceMessageID: planMessage.ID}, CreatedAt: planMessage.CreatedAt}
	if err := st.CreateConversationTurnWithMessage(ctx, planTurn, planMessage); err != nil {
		t.Fatalf("CreateConversationTurnWithMessage(plan) error = %v", err)
	}
}

func snapshotTurnIDs(snapshots []ConversationTurnSnapshot) []domain.ID {
	ids := make([]domain.ID, 0, len(snapshots))
	for _, snapshot := range snapshots {
		ids = append(ids, snapshot.Turn.ID)
	}
	return ids
}
