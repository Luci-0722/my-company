package gateway

import (
	"context"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

func TestDeliverAgentMessageStartsIdleAgent(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation := seedGatewayConversation(t, ctx, mem)
	rt := &runtime.Runtime{Store: mem}
	service := &Service{Store: mem, Events: bus, Inbox: runtime.NewMemoryAgentInbox(), Runtime: rt}

	messageID, runID, err := service.DeliverAgentMessage(ctx, conversation.ID, "run-main", domain.AgentConfig{ID: "main", Name: "Main"}, "explorer-1", "探索目录", map[string]any{"need_reply": true})
	if err != nil {
		t.Fatal(err)
	}
	if messageID == "" || runID == "" {
		t.Fatalf("messageID=%s runID=%s", messageID, runID)
	}
	messages, err := mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].AgentID != "explorer-1" || messages[0].Role != domain.RoleUser {
		t.Fatalf("messages = %#v", messages)
	}
	if got := messages[0].Content[0].Text; !strings.HasPrefix(got, "<system message>") || !strings.Contains(got, "need_reply: true") {
		t.Fatalf("message content = %q", got)
	}
	events := bus.Events()
	if len(events) != 1 || events[0].ConversationID != conversation.ID || events[0].Type != domain.EventAgentMessageDelivered {
		t.Fatalf("events = %#v", events)
	}
}

func TestDeliverAgentMessageQueuesRunningAgent(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	inbox := runtime.NewMemoryAgentInbox()
	service := &Service{Store: mem, Inbox: inbox}
	if err := mem.CreateRun(ctx, domain.Run{ID: "run-explorer", ConversationID: conversation.ID, AgentID: "explorer-1", Status: domain.RunRunning}); err != nil {
		t.Fatal(err)
	}

	_, runID, err := service.DeliverAgentMessage(ctx, conversation.ID, "run-main", domain.AgentConfig{ID: "main", Name: "Main"}, "explorer-1", "继续探索", nil)
	if err != nil {
		t.Fatal(err)
	}
	if runID != "" {
		t.Fatalf("running agent should not start another run: %s", runID)
	}
	messages, err := mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 0 {
		t.Fatalf("running agent message should wait in inbox, messages=%#v", messages)
	}
	queued := inbox.Drain(conversation.ID, "explorer-1")
	if len(queued) != 1 || queued[0].Role != domain.RoleUser {
		t.Fatalf("queued = %#v", queued)
	}
}

func seedGatewayConversation(t *testing.T, ctx context.Context, mem *store.MemoryStore) domain.Conversation {
	t.Helper()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:             "conv-1",
		Title:          "测试会话",
		ThreadID:       "thread-1",
		DefaultAgentID: "main",
		Agents: []domain.ConversationAgent{
			{ID: "main", Type: "main", Name: "Main", InvitedAt: now},
			{ID: "explorer-1", Type: "explorer", Name: "Explorer", InvitedAt: now},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	return conversation
}
