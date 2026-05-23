package tools

import (
	"context"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func TestInviteAgentAndListConversationAgents(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:             "conv-1",
		Title:          "测试会话",
		ThreadID:       "thread-1",
		DefaultAgentID: "main",
		Agents: []domain.ConversationAgent{{
			ID:        "main",
			Type:      "main",
			Name:      "Main",
			InvitedAt: now,
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	exec := Execution{
		Conversation: conversation,
		AgentConfig:  domain.AgentConfig{ID: "main", Name: "Main"},
		RunID:        "run-1",
		Store:        mem,
	}
	inviteResult, err := InviteAgentTool{}.Execute(ctx, withCall(exec, "call-invite", InviteAgentToolName, map[string]any{"agent_type": "explorer"}))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(inviteResult.Content, "id: explorer-") || !strings.Contains(inviteResult.Content, "type: explorer") {
		t.Fatalf("invite result = %q", inviteResult.Content)
	}
	messages, err := mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].Role != domain.RoleUser || !strings.Contains(messages[0].Content[0].Text, "<system message> 你已被 Agent") {
		t.Fatalf("invite system messages = %#v", messages)
	}

	listResult, err := ListAgentsTool{}.Execute(ctx, withCall(exec, "call-list", ListAgentsToolName, map[string]any{}))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"id=main; type=main", "type=explorer"} {
		if !strings.Contains(listResult.Content, want) {
			t.Fatalf("list result missing %q in %q", want, listResult.Content)
		}
	}
}

func TestInviteAgentAllowsMultipleInstancesOfSameType(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:             "conv-1",
		Title:          "测试会话",
		ThreadID:       "thread-1",
		DefaultAgentID: "main",
		Agents: []domain.ConversationAgent{{
			ID:        "main",
			Type:      "main",
			Name:      "Main",
			InvitedAt: now,
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	exec := Execution{
		Conversation: conversation,
		AgentConfig:  domain.AgentConfig{ID: "main", Name: "Main"},
		RunID:        "run-1",
		Store:        mem,
	}
	first, err := InviteAgentTool{}.Execute(ctx, withCall(exec, "call-invite-1", InviteAgentToolName, map[string]any{"agent_type": "explorer"}))
	if err != nil {
		t.Fatal(err)
	}
	second, err := InviteAgentTool{}.Execute(ctx, withCall(exec, "call-invite-2", InviteAgentToolName, map[string]any{"agent_type": "explorer"}))
	if err != nil {
		t.Fatal(err)
	}
	if first.Content == second.Content || strings.Contains(second.Content, "已在当前讨论组") {
		t.Fatalf("expected two distinct explorer instances, first=%q second=%q", first.Content, second.Content)
	}
}

func TestSendMessageStartsTargetAgentRunAndReadMessageFindsDeliveredContent(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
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
	if err := mem.CreateRun(ctx, domain.Run{ID: "run-1", ConversationID: conversation.ID, AgentID: "main", Status: domain.RunRunning}); err != nil {
		t.Fatal(err)
	}
	var deliveredTarget string
	var deliveredContent string
	deliveredMessageID := domain.ID("msg-delivered")
	exec := Execution{
		Conversation: conversation,
		AgentConfig:  domain.AgentConfig{ID: "main", Name: "Main"},
		RunID:        "run-1",
		Store:        mem,
		DeliverAgentMessage: func(ctx context.Context, targetAgentID string, content string) (domain.ID, domain.ID, error) {
			deliveredTarget = targetAgentID
			deliveredContent = content
			if err := mem.AppendEvent(ctx, domain.Event{
				ID:             domain.NewID("evt"),
				Type:           domain.EventAgentMessageDelivered,
				RunID:          "run-1",
				ConversationID: conversation.ID,
				Payload: map[string]any{
					"messageId":   deliveredMessageID,
					"toAgentId":   targetAgentID,
					"fromAgentId": "main",
					"content":     content,
				},
				CreatedAt: time.Now().UTC(),
			}); err != nil {
				return "", "", err
			}
			return deliveredMessageID, "run-2", nil
		},
	}
	sendResult, err := SendAgentMessageTool{}.Execute(ctx, withCall(exec, "call-send", SendAgentMessageToolName, map[string]any{
		"target_agent_id": "explorer-1",
		"content":         "看一下目录",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if deliveredTarget != "explorer-1" || deliveredContent != "看一下目录" || !strings.Contains(sendResult.Content, "run_id=run-2") {
		t.Fatalf("sendResult=%q deliveredTarget=%s deliveredContent=%s", sendResult.Content, deliveredTarget, deliveredContent)
	}
	readExec := exec
	readExec.AgentConfig = domain.AgentConfig{ID: "explorer-1", Name: "Explorer"}
	readResult, err := ReadAgentMessageTool{}.Execute(ctx, withCall(readExec, "call-read", ReadAgentMessageToolName, map[string]any{
		"message_id":    string(deliveredMessageID),
		"from_agent_id": "main",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if readResult.Content != "看一下目录" {
		t.Fatalf("read result = %q", readResult.Content)
	}
}

func TestSendMessageRequiresInvitedAgent(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:             "conv-1",
		Title:          "测试会话",
		ThreadID:       "thread-1",
		DefaultAgentID: "main",
		Agents: []domain.ConversationAgent{{
			ID:        "main",
			Type:      "main",
			Name:      "Main",
			InvitedAt: now,
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	exec := Execution{
		Conversation: conversation,
		AgentConfig:  domain.AgentConfig{ID: "main", Name: "Main"},
		RunID:        "run-1",
		Store:        mem,
	}
	_, err := SendAgentMessageTool{}.Execute(ctx, withCall(exec, "call-send", SendAgentMessageToolName, map[string]any{
		"target_agent_id": "explorer",
		"content":         "看一下这里",
	}))
	if err == nil || !strings.Contains(err.Error(), "not in the current discussion") {
		t.Fatalf("expected uninvited target error, got %v", err)
	}
}

func withCall(exec Execution, id domain.ID, name string, args map[string]any) Execution {
	exec.Call = domain.ToolCall{ID: id, Name: name, Arguments: args}
	return exec
}
