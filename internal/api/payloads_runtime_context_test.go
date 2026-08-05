package api

import (
	"testing"

	"nocode_go/internal/domain"
)

func TestRuntimeContextInjectedUsesStructuredPayload(t *testing.T) {
	event := agentEventPayload(domain.Event{
		Type:  domain.EventRuntimeContextInjected,
		RunID: "run-context",
		Payload: map[string]any{
			"messageId": "inbox-1",
			"source":    "profile_change",
			"title":     "档案更新",
			"summary":   "姓名已更新",
			"content":   "你的姓名已经更改为钟予。",
		},
	})
	payload, ok := event["payload"].(map[string]any)
	if !ok {
		t.Fatalf("payload missing: %#v", event)
	}
	if payload["messageId"] != "inbox-1" || payload["title"] != "档案更新" || payload["content"] != "你的姓名已经更改为钟予。" {
		t.Fatalf("payload = %#v", payload)
	}
	if _, ok := event["messageId"]; ok {
		t.Fatalf("runtime context payload was flattened: %#v", event)
	}
}

func TestMessagePayloadIncludesContextOnly(t *testing.T) {
	payload := messagePayload(domain.Message{
		ID:             "message-context",
		ConversationID: "conversation-context",
		AgentID:        "agent-context",
		Role:           domain.RoleSystem,
		ContextOnly:    true,
	})
	if payload["contextOnly"] != true {
		t.Fatalf("contextOnly = %#v", payload["contextOnly"])
	}
}
