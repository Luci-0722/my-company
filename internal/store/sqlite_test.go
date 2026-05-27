package store

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
)

func TestSQLiteStorePersistsSettingsToConfigYAML(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := NewSQLiteStoreWithConfig(filepath.Join(dir, "state.db"), filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatalf("NewSQLiteStoreWithConfig() error = %v", err)
	}
	defer store.Close()

	settings := domain.DefaultSettings()
	settings.Model.ProviderName = "deepseek"
	settings.Model.DefaultModel = "deepseek/deepseek-chat"
	settings.Proxy.HTTP = "http://127.0.0.1:7890"
	if err := store.SaveSettings(ctx, settings); err != nil {
		t.Fatalf("SaveSettings() error = %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "providerName: deepseek") || !strings.Contains(text, "http: http://127.0.0.1:7890") {
		t.Fatalf("config.yaml did not contain saved settings:\n%s", text)
	}

	reloaded, err := NewSQLiteStoreWithConfig(filepath.Join(dir, "state.db"), filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer reloaded.Close()
	got, err := reloaded.GetSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.Model.DefaultModel != "deepseek/deepseek-chat" || got.Proxy.HTTP != "http://127.0.0.1:7890" {
		t.Fatalf("settings = %#v", got)
	}
}

func TestSQLiteStorePersistsConversationState(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := NewSQLiteStoreWithConfig(filepath.Join(dir, "state.db"), filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:       "conv-1",
		Title:    "测试会话",
		ThreadID: "thread-1",
		Team: domain.ConversationTeam{
			ID:               "dev",
			Name:             "开发团队",
			DefaultAgentType: "main",
			AgentTypes:       []domain.TeamAgentConfig{{Type: "main"}},
		},
		Participants:  []domain.ConversationAgent{{ID: "main", Type: "main", Name: "Main", JoinedAt: now}},
		WorkspacePath: "/tmp/demo-project",
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := store.CreateConversation(ctx, conversation); err != nil {
		t.Fatalf("CreateConversation() error = %v", err)
	}
	message := domain.Message{
		ID:             "msg-1",
		ConversationID: conversation.ID,
		AgentID:        "main",
		Role:           domain.RoleUser,
		Content:        []domain.ContentBlock{{Type: domain.ContentText, Text: "hello"}},
		CreatedAt:      now,
	}
	if err := store.AddMessage(ctx, message); err != nil {
		t.Fatalf("AddMessage() error = %v", err)
	}
	run := domain.Run{
		ID:             "run-1",
		ConversationID: conversation.ID,
		AgentID:        "main",
		UserMessageID:  message.ID,
		Status:         domain.RunCompleted,
		CreatedAt:      now,
	}
	if err := store.CreateRun(ctx, run); err != nil {
		t.Fatalf("CreateRun() error = %v", err)
	}
	event := domain.Event{
		ID:        "event-1",
		Type:      domain.EventRunCompleted,
		RunID:     run.ID,
		CreatedAt: now,
	}
	if err := store.AppendEvent(ctx, event); err != nil {
		t.Fatalf("AppendEvent() error = %v", err)
	}

	reloaded, err := NewSQLiteStoreWithConfig(filepath.Join(dir, "state.db"), filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer reloaded.Close()
	messages, err := reloaded.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].ID != message.ID {
		t.Fatalf("messages = %#v", messages)
	}
	events, err := reloaded.ListRunEvents(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].ID != event.ID || events[0].ConversationID != conversation.ID {
		t.Fatalf("events = %#v", events)
	}
}

func TestSQLiteStoreUpdateConversationParticipants(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := NewSQLiteStoreWithConfig(filepath.Join(dir, "state.db"), filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:       "conv-1",
		Title:    "开发团队",
		ThreadID: "thread-1",
		Team: domain.ConversationTeam{
			ID:               "dev",
			Name:             "开发团队",
			DefaultAgentType: "main",
			AgentTypes:       []domain.TeamAgentConfig{{Type: "main"}, {Type: "verification"}},
		},
		Participants:  []domain.ConversationAgent{{ID: "main", Type: "main", Name: "Main", JoinedAt: now}},
		WorkspacePath: "/tmp/demo-project",
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := store.CreateConversation(ctx, conversation); err != nil {
		t.Fatalf("CreateConversation() error = %v", err)
	}

	err = store.UpdateConversationParticipants(ctx, conversation.ID, func(current domain.Conversation) (domain.Conversation, error) {
		current.Participants = append(current.Participants, domain.ConversationAgent{
			ID:       "verification-1",
			Type:     "verification",
			Name:     "Verification",
			JoinedAt: now,
		})
		current.UpdatedAt = now.Add(time.Second)
		return current, nil
	})
	if err != nil {
		t.Fatalf("UpdateConversationParticipants() error = %v", err)
	}
	updated, err := store.GetConversation(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(updated.Participants) != 2 || updated.Participants[1].Type != "verification" {
		t.Fatalf("participants = %#v", updated.Participants)
	}
}
