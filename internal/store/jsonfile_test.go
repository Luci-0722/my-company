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

func TestJSONFileStorePersistsSettingsToConfigYAML(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	stateRoot := filepath.Join(dir, "workspaces")
	configPath := filepath.Join(dir, "config.yaml")
	store, err := NewJSONFileStoreWithConfig(stateRoot, configPath)
	if err != nil {
		t.Fatalf("NewJSONFileStoreWithConfig() error = %v", err)
	}

	settings := domain.DefaultSettings()
	settings.Model.ProviderName = "deepseek"
	settings.Model.Model = "deepseek-chat"
	settings.Model.DefaultModel = "deepseek/deepseek-chat"
	settings.Model.Providers = []domain.ProviderSettings{{
		Name:             "deepseek",
		BaseURL:          "https://api.deepseek.com/v1",
		APIKey:           "secret",
		APIKeyConfigured: true,
		Enabled:          true,
	}}
	settings.Proxy.HTTP = "http://127.0.0.1:7890"
	if err := store.SaveSettings(ctx, settings); err != nil {
		t.Fatalf("SaveSettings() error = %v", err)
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("ReadFile(config) error = %v", err)
	}
	text := string(data)
	if !strings.Contains(text, "providerName: deepseek") || !strings.Contains(text, "http: http://127.0.0.1:7890") {
		t.Fatalf("config.yaml did not contain saved settings:\n%s", text)
	}
	if _, err := os.Stat(filepath.Join(stateRoot, "state.json")); !os.IsNotExist(err) {
		t.Fatalf("settings save should not create state.json, err = %v", err)
	}

	reloaded, err := NewJSONFileStoreWithConfig(stateRoot, configPath)
	if err != nil {
		t.Fatalf("reload store error = %v", err)
	}
	got, err := reloaded.GetSettings(ctx)
	if err != nil {
		t.Fatalf("GetSettings() error = %v", err)
	}
	if got.Model.DefaultModel != "deepseek/deepseek-chat" || got.Proxy.HTTP != "http://127.0.0.1:7890" {
		t.Fatalf("settings = %#v", got)
	}
}

func TestJSONFileStoreDoesNotCreateDefaultOpenAIProvider(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := NewJSONFileStoreWithConfig(filepath.Join(dir, "workspaces"), filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatalf("NewJSONFileStoreWithConfig() error = %v", err)
	}
	settings, err := store.GetSettings(ctx)
	if err != nil {
		t.Fatalf("GetSettings() error = %v", err)
	}
	if settings.Model.ProviderName != "" || settings.Model.Model != "" || settings.Model.DefaultModel != "" || len(settings.Model.Providers) != 0 {
		t.Fatalf("model settings should start empty, got %#v", settings.Model)
	}
	if settings.Model.MaxOutputTokens != 16384 {
		t.Fatalf("MaxOutputTokens = %d, want 16384", settings.Model.MaxOutputTokens)
	}
}

func TestJSONFileStorePersistsConversationStateByWorkspaceAndConversation(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	stateRoot := filepath.Join(dir, "workspaces")
	configPath := filepath.Join(dir, "config.yaml")
	store, err := NewJSONFileStoreWithConfig(stateRoot, configPath)
	if err != nil {
		t.Fatalf("NewJSONFileStoreWithConfig() error = %v", err)
	}

	conversation := domain.Conversation{
		ID:            "conv-1",
		Title:         "测试会话",
		WorkspacePath: "/tmp/demo-project",
		CreatedAt:     time.Now(),
		UpdatedAt:     time.Now(),
	}
	if err := store.CreateConversation(ctx, conversation); err != nil {
		t.Fatalf("CreateConversation() error = %v", err)
	}
	message := domain.Message{
		ID:             "msg-1",
		ConversationID: conversation.ID,
		Role:           domain.RoleUser,
		Content:        []domain.ContentBlock{{Type: domain.ContentText, Text: "hello"}},
		CreatedAt:      time.Now(),
	}
	if err := store.AddMessage(ctx, message); err != nil {
		t.Fatalf("AddMessage() error = %v", err)
	}
	run := domain.Run{
		ID:             "run-1",
		ConversationID: conversation.ID,
		UserMessageID:  message.ID,
		Status:         domain.RunCompleted,
		CreatedAt:      time.Now(),
	}
	if err := store.CreateRun(ctx, run); err != nil {
		t.Fatalf("CreateRun() error = %v", err)
	}
	event := domain.Event{
		ID:        "event-1",
		Type:      domain.EventRunCompleted,
		RunID:     run.ID,
		CreatedAt: time.Now(),
	}
	if err := store.AppendEvent(ctx, event); err != nil {
		t.Fatalf("AppendEvent() error = %v", err)
	}

	conversationFiles, err := filepath.Glob(filepath.Join(stateRoot, "*", string(conversation.ID), "conversation.json"))
	if err != nil {
		t.Fatalf("Glob() error = %v", err)
	}
	if len(conversationFiles) != 1 {
		t.Fatalf("conversation files = %v", conversationFiles)
	}
	conversationDir := filepath.Dir(conversationFiles[0])
	for _, name := range []string{"messages.json", "runs.json", "events.json"} {
		if _, err := os.Stat(filepath.Join(conversationDir, name)); err != nil {
			t.Fatalf("%s not persisted: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(stateRoot, "state.json")); !os.IsNotExist(err) {
		t.Fatalf("runtime state should not be written to a root state.json, err = %v", err)
	}

	reloaded, err := NewJSONFileStoreWithConfig(stateRoot, configPath)
	if err != nil {
		t.Fatalf("reload store error = %v", err)
	}
	messages, err := reloaded.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatalf("ListMessages() error = %v", err)
	}
	if len(messages) != 1 || messages[0].ID != message.ID {
		t.Fatalf("messages = %#v", messages)
	}
	events, err := reloaded.ListRunEvents(ctx, run.ID)
	if err != nil {
		t.Fatalf("ListRunEvents() error = %v", err)
	}
	if len(events) != 1 || events[0].ID != event.ID {
		t.Fatalf("events = %#v", events)
	}
}
