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

func TestJSONFileStoreRefreshesBuiltinAgentsBackToConfigYAML(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(`agents:
  items:
    - id: executive_assistant
      name: 董事长助理
      builtIn: true
      builtInKey: executive_assistant
      enabled: true
      systemPrompt: "使用 send_management_message"
      toolbox:
        tools:
          - list_team_leaders
          - send_management_message
`), 0600); err != nil {
		t.Fatal(err)
	}
	store, err := NewJSONFileStoreWithConfig(filepath.Join(dir, "workspaces"), configPath)
	if err != nil {
		t.Fatalf("NewJSONFileStoreWithConfig() error = %v", err)
	}
	settings, err := store.GetSettings(ctx)
	if err != nil {
		t.Fatalf("GetSettings() error = %v", err)
	}
	var assistant domain.AgentConfig
	for _, agent := range settings.Agents.Items {
		if agent.ID == "executive_assistant" {
			assistant = agent
			break
		}
	}
	if containsString(assistant.Toolbox.Tools, "send_management_message") || !containsString(assistant.Toolbox.Tools, "send_message") {
		t.Fatalf("assistant toolbox was not refreshed: %#v", assistant.Toolbox.Tools)
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Contains(text, "send_management_message") || strings.Contains(text, "list_team_leaders") {
		t.Fatalf("config.yaml should be overwritten with current bundled agent config:\n%s", text)
	}
	if !strings.Contains(text, "send_message") || !strings.Contains(text, "list_employees") {
		t.Fatalf("config.yaml missing refreshed tools:\n%s", text)
	}
}

func TestNormalizeSettingsAddsMissingBuiltinAgents(t *testing.T) {
	settings := domain.DefaultSettings()
	settings.Agents.Items = []domain.AgentConfig{
		{ID: "main", Name: "Custom Main", BuiltIn: true, BuiltInKey: "main", Enabled: true, SystemPrompt: "custom"},
		{ID: "explorer", Name: "Custom Explorer", BuiltIn: true, BuiltInKey: "explorer", Enabled: true, SystemPrompt: "custom explorer"},
	}

	got := normalizeSettings(settings)
	wantIDs := map[string]bool{
		"main":                false,
		"plan":                false,
		"verification":        false,
		"general":             false,
		"executive_assistant": false,
	}
	removedIDs := map[string]bool{
		"explorer":        true,
		"general-purpose": true,
	}
	for _, agent := range got.Agents.Items {
		if _, ok := wantIDs[agent.ID]; ok {
			wantIDs[agent.ID] = true
		}
		if removedIDs[agent.ID] {
			t.Fatalf("obsolete built-in Agent %q should be removed: %#v", agent.ID, got.Agents.Items)
		}
	}
	for id, found := range wantIDs {
		if !found {
			t.Fatalf("expected normalized settings to contain Agent %q: %#v", id, got.Agents.Items)
		}
	}
	if got.Agents.Items[0].Name == "Custom Main" {
		t.Fatalf("builtin Agent configs should be refreshed from bundled metadata: %#v", got.Agents.Items)
	}
}

func TestNormalizeSettingsDropsObsoleteBuiltinAgent(t *testing.T) {
	settings := domain.DefaultSettings()
	settings.Agents.Items = []domain.AgentConfig{
		{ID: "explorer", Name: "Explorer", BuiltIn: true, BuiltInKey: "explorer", Enabled: true},
		{ID: "general-purpose", Name: "general-purpose", BuiltIn: true, BuiltInKey: "general-purpose", Enabled: true},
		{ID: "custom-worker", Name: "自定义岗位", BuiltIn: false, Enabled: true},
	}

	got := normalizeSettings(settings)
	for _, agent := range got.Agents.Items {
		if agent.ID == "explorer" || agent.ID == "general-purpose" {
			t.Fatalf("obsolete built-in Agent should be dropped: %#v", got.Agents.Items)
		}
	}
	var foundCustom bool
	for _, agent := range got.Agents.Items {
		if agent.ID == "custom-worker" {
			foundCustom = true
			break
		}
	}
	if !foundCustom {
		t.Fatalf("custom Agent should be preserved: %#v", got.Agents.Items)
	}
}

func TestNormalizeSettingsPreservesBuiltinTeamUserIdentity(t *testing.T) {
	settings := domain.DefaultSettings()
	settings.Teams.Items = []domain.TeamConfig{
		{
			ID:         "dev",
			Name:       "旧内置团队",
			BuiltIn:    true,
			BuiltInKey: "dev",
			Enabled:    true,
			UserIdentity: domain.UserIdentitySettings{
				Name:        "陆总",
				Role:        "技术负责人",
				Description: "负责架构决策。",
			},
		},
	}

	got := normalizeSettings(settings)
	var dev domain.TeamConfig
	for _, team := range got.Teams.Items {
		if team.ID == "dev" {
			dev = team
			break
		}
	}
	if dev.Name == "旧内置团队" {
		t.Fatalf("内置团队基础配置应该从 bundled metadata 刷新: %#v", dev)
	}
	if dev.UserIdentity.Name != "陆总" || dev.UserIdentity.Role != "技术负责人" || dev.UserIdentity.Description != "负责架构决策。" {
		t.Fatalf("内置团队用户身份应该保留: %#v", dev.UserIdentity)
	}
}

func TestNormalizeSettingsFillsMissingBuiltinToolbox(t *testing.T) {
	settings := domain.DefaultSettings()
	settings.Agents.Items = []domain.AgentConfig{
		{ID: "main", Name: "负责人", BuiltIn: true, BuiltInKey: "main", Enabled: true},
	}

	got := normalizeSettings(settings)
	var main domain.AgentConfig
	for _, agent := range got.Agents.Items {
		if agent.ID == "main" {
			main = agent
			break
		}
	}
	if len(main.Toolbox.Tools) == 0 {
		t.Fatalf("main tools should be filled from bundled metadata: %#v", main)
	}
	if !containsString(main.Toolbox.Tools, "write") {
		t.Fatalf("main should keep write from bundled metadata: %#v", main.Toolbox.Tools)
	}
	if !containsString(main.Toolbox.Tools, "read") {
		t.Fatalf("main should keep read from bundled metadata: %#v", main.Toolbox.Tools)
	}
}

func TestNormalizeSettingsRemovesLegacyToolAliases(t *testing.T) {
	settings := domain.DefaultSettings()
	settings.Agents.Items = []domain.AgentConfig{
		{
			ID:         "plan",
			Name:       "Plan",
			BuiltIn:    true,
			BuiltInKey: "plan",
			Enabled:    true,
			Toolbox: domain.AgentToolboxConfig{
				Tools: []string{"list_agents", "read_file", "shell", "grep"},
			},
		},
	}

	got := normalizeSettings(settings)
	var plan domain.AgentConfig
	for _, agent := range got.Agents.Items {
		if agent.ID == "plan" {
			plan = agent
			break
		}
	}
	if containsString(plan.Toolbox.Tools, "list_agents") || containsString(plan.Toolbox.Tools, "read_file") || containsString(plan.Toolbox.Tools, "shell") {
		t.Fatalf("legacy aliases should be removed: %#v", plan.Toolbox.Tools)
	}
	if !containsString(plan.Toolbox.Tools, "recruit_employee") || !containsString(plan.Toolbox.Tools, "list_employees") || !containsString(plan.Toolbox.Tools, "read") || !containsString(plan.Toolbox.Tools, "bash") {
		t.Fatalf("builtin defaults should fill current tool names: %#v", plan.Toolbox.Tools)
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

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
