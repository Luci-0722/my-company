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
			"messageId":  "inbox-1",
			"batchId":    "inbox-batch-1",
			"batchIndex": 0,
			"batchSize":  2,
			"source":     "profile_change",
			"title":      "档案更新",
			"summary":    "姓名已更新",
			"content":    "你的姓名已经更改为钟予。",
		},
	})
	payload, ok := event["payload"].(map[string]any)
	if !ok {
		t.Fatalf("payload missing: %#v", event)
	}
	if payload["messageId"] != "inbox-1" || payload["batchId"] != "inbox-batch-1" || payload["batchSize"] != 2 || payload["title"] != "档案更新" || payload["content"] != "你的姓名已经更改为钟予。" {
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

func TestToolEventsIncludeCatalogDisplayMetadata(t *testing.T) {
	for _, eventType := range []domain.EventType{
		domain.EventToolStarted,
		domain.EventToolPermissionRequired,
		domain.EventToolPermissionApproved,
		domain.EventToolPermissionRejected,
		domain.EventToolCompleted,
		domain.EventToolFailed,
		domain.EventToolCancelled,
	} {
		payload := agentEventPayload(domain.Event{
			Type:  eventType,
			RunID: "run-tool",
			Payload: map[string]any{
				"toolCallId": "call-read",
				"name":       "read",
				"content":    "ok",
			},
		})
		if payload["displayName"] != "读取文件" || payload["groupId"] != "workspace_read" {
			t.Fatalf("event %s metadata = %#v", eventType, payload)
		}
	}
}

func TestUnknownToolEventUsesVisibleFallbackMetadata(t *testing.T) {
	payload := agentEventPayload(domain.Event{
		Type: domain.EventToolStarted,
		Payload: map[string]any{
			"toolCallId": "call-mcp",
			"name":       "mcp_custom_lookup",
		},
	})
	if payload["displayName"] != "mcp_custom_lookup" || payload["groupId"] != "other" {
		t.Fatalf("unknown tool metadata = %#v", payload)
	}
}

func TestRunSnapshotUsesSameToolDisplayMetadata(t *testing.T) {
	payload := runSnapshotPayload(domain.Run{ID: "run-snapshot"}, []domain.Event{{
		Type:  domain.EventToolStarted,
		RunID: "run-snapshot",
		Payload: map[string]any{
			"toolCallId": "call-glob",
			"name":       "glob",
		},
	}})
	events, ok := payload["events"].([]map[string]any)
	if !ok || len(events) != 1 {
		t.Fatalf("snapshot events = %#v", payload["events"])
	}
	if events[0]["displayName"] != "查找文件" || events[0]["groupId"] != "workspace_read" {
		t.Fatalf("snapshot tool metadata = %#v", events[0])
	}
}
