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

func TestCloudNodeRelayExecutesCompanyDirectoryChatAndConfiguration(t *testing.T) {
	server := newTestServer()
	ctx := context.Background()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:            "conv-mobile-team",
		TeamID:        "team-mobile",
		GroupID:       "group-mobile",
		Kind:          domain.ConversationKindTeam,
		Title:         "移动端团队",
		WorkspacePath: "/workspace/mobile-project",
		Team:          domain.ConversationTeam{Name: "移动端团队"},
		Participants: []domain.ConversationAgent{{
			ID: "agent-mobile", EmployeeID: "employee-mobile", Type: "001", Name: "梁子", Title: "负责人", Appearance: "style-01",
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := server.store.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	if err := server.store.CreateEmployee(ctx, domain.Employee{
		ID: "employee-mobile", AgentType: "001", RuntimeConfig: testEmployeeRuntimeConfig(t, server.store, "001"), ParticipantID: "agent-mobile", ConversationID: conversation.ID,
		WorkspacePath: conversation.WorkspacePath, TeamID: conversation.TeamID, TeamName: conversation.Team.Name,
		Name: "梁子", Title: "负责人", Role: domain.EmployeeRoleTeamLeader, Status: domain.EmployeeStatusActive,
		Appearance: "style-01", CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	server.SetStaticFiles(fstest.MapFS{
		"assets/office-sprites/characters/style-01/standing/character-style-01-standing.png": {Data: []byte("employee-avatar")},
	})
	if err := server.store.AddMessage(ctx, domain.Message{
		ID: "message-mobile", ConversationID: conversation.ID, AgentID: "agent-mobile", Role: domain.RoleAssistant,
		Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "移动端私聊消息"}}, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	directory := server.HandleCloudNodeRequest(ctx, cloudnode.RelayRequest{
		RequestID: "request-directory", Method: http.MethodGet, Path: "/api/mobile/directory",
	})
	if directory.Status != http.StatusOK || !strings.Contains(string(directory.Body), `"name":"梁子"`) || !strings.Contains(string(directory.Body), `"projectName":"mobile-project"`) || !strings.Contains(string(directory.Body), `"avatarUrl":"/api/mobile/employees/employee-mobile/avatar"`) {
		t.Fatalf("directory = %#v body=%s", directory, directory.Body)
	}

	avatar := server.HandleCloudNodeRequest(ctx, cloudnode.RelayRequest{
		RequestID: "request-employee-avatar", Method: http.MethodGet,
		Path: "/api/mobile/employees/employee-mobile/avatar",
	})
	if avatar.Status != http.StatusOK || !strings.HasPrefix(avatar.ContentType, "image/png") || string(avatar.Body) != "employee-avatar" {
		t.Fatalf("avatar = %#v", avatar)
	}

	chat := server.HandleCloudNodeRequest(ctx, cloudnode.RelayRequest{
		RequestID: "request-chat", Method: http.MethodGet, Path: "/api/mobile/conversations/conv-mobile-team/targets/agent-mobile",
	})
	if chat.Status != http.StatusOK || !strings.Contains(string(chat.Body), `"content":"移动端私聊消息"`) {
		t.Fatalf("chat = %#v body=%s", chat, chat.Body)
	}

	var started runtime.RunInput
	server.gateway.StartRun = func(_ domain.ID, input runtime.RunInput) { started = input }
	message := server.HandleCloudNodeRequest(ctx, cloudnode.RelayRequest{
		RequestID: "request-chat-message", Method: http.MethodPost,
		Path: "/api/mobile/conversations/conv-mobile-team/targets/agent-mobile/messages",
		Body: []byte(`{"content":"请汇报进展"}`),
	})
	if message.Status != http.StatusAccepted || started.ConversationID != conversation.ID || started.AgentID != "agent-mobile" {
		t.Fatalf("message = %#v started=%#v body=%s", message, started, message.Body)
	}

	configuration := server.HandleCloudNodeRequest(ctx, cloudnode.RelayRequest{
		RequestID: "request-configuration", Method: http.MethodGet,
		Path: "/api/mobile/employees/employee-mobile/configuration",
	})
	if configuration.Status != http.StatusOK || !strings.Contains(string(configuration.Body), `"usesDefaultToolbox":false`) {
		t.Fatalf("configuration = %#v body=%s", configuration, configuration.Body)
	}

	updated := server.HandleCloudNodeRequest(ctx, cloudnode.RelayRequest{
		RequestID: "request-update-configuration", Method: http.MethodPatch,
		Path: "/api/mobile/employees/employee-mobile/configuration",
		Body: []byte(`{"model_name":"openai/gpt-mobile","use_default_toolbox":false,"toolbox_override":{"tools":["read_file"],"skills":[],"mcpServers":[]}}`),
	})
	if updated.Status != http.StatusOK || !strings.Contains(string(updated.Body), `"modelName":"openai/gpt-mobile"`) || !strings.Contains(string(updated.Body), `"usesDefaultToolbox":false`) {
		t.Fatalf("updated = %#v body=%s", updated, updated.Body)
	}
}
