package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"nocode_go/internal/cloudnode"
	"nocode_go/internal/domain"
	"nocode_go/internal/runtime"
)

func TestCloudNodeRelayExecutesOnlySecretarySurface(t *testing.T) {
	server := newTestServer()
	ctx := context.Background()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:    "conv-cloud-secretary",
		Kind:  domain.ConversationKindCompany,
		Title: "董事长办公室",
		Participants: []domain.ConversationAgent{{
			ID: "assistant-cloud", Name: "苏晚", Title: "董事长秘书", Appearance: "assistant-01", Role: domain.EmployeeRoleExecutiveAssistant,
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := server.store.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	if err := server.store.AddMessage(ctx, domain.Message{
		ID: "message-cloud", ConversationID: conversation.ID, AgentID: "assistant-cloud",
		Role: domain.RoleAssistant, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "公网消息"}}, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	server.SetStaticFiles(fstest.MapFS{
		"assets/office-sprites/characters/assistant-01/standing/character-assistant-01-standing.png": {Data: []byte("png-data")},
	})

	snapshot := server.HandleCloudNodeRequest(ctx, cloudnode.RelayRequest{
		RequestID: "request-snapshot", Method: http.MethodGet, Path: "/api/mobile/secretary",
	})
	if snapshot.Status != http.StatusOK || !strings.Contains(string(snapshot.Body), `"conversationId":"conv-cloud-secretary"`) {
		t.Fatalf("snapshot = %#v body=%s", snapshot, snapshot.Body)
	}

	var started runtime.RunInput
	server.gateway.StartRun = func(_ domain.ID, input runtime.RunInput) { started = input }
	message := server.HandleCloudNodeRequest(ctx, cloudnode.RelayRequest{
		RequestID: "request-message", Method: http.MethodPost, Path: "/api/mobile/secretary/messages", Body: []byte(`{"content":"请整理待办"}`),
	})
	if message.Status != http.StatusAccepted || started.ConversationID != conversation.ID || started.AgentID != "assistant-cloud" {
		t.Fatalf("message = %#v started = %#v", message, started)
	}

	avatar := server.HandleCloudNodeRequest(ctx, cloudnode.RelayRequest{
		RequestID: "request-avatar", Method: http.MethodGet, Path: "/api/mobile/secretary/avatar",
	})
	if avatar.Status != http.StatusOK || !strings.HasPrefix(avatar.ContentType, "image/png") || string(avatar.Body) != "png-data" {
		t.Fatalf("avatar = %#v", avatar)
	}

	terminal := server.HandleCloudNodeRequest(ctx, cloudnode.RelayRequest{
		RequestID: "request-terminal", Method: http.MethodPost, Path: "/api/project-terminal/run", Body: []byte(`{"command":"pwd"}`),
	})
	if terminal.Status != http.StatusNotFound {
		t.Fatalf("terminal = %#v", terminal)
	}
}
