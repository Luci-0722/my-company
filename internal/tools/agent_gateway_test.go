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
	if !strings.Contains(inviteResult.Content, "id: explorer") || !strings.Contains(inviteResult.Content, "type: explorer") {
		t.Fatalf("invite result = %q", inviteResult.Content)
	}

	listResult, err := ListAgentsTool{}.Execute(ctx, withCall(exec, "call-list", ListAgentsToolName, map[string]any{}))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"id=main; type=main", "id=explorer; type=explorer"} {
		if !strings.Contains(listResult.Content, want) {
			t.Fatalf("list result missing %q in %q", want, listResult.Content)
		}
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
