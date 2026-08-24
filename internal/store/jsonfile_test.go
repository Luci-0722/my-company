package store

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
)

func TestNormalizeWebSearchDoesNotMigrateLegacyTopLevelAPIKey(t *testing.T) {
	var settings domain.Settings
	if err := json.Unmarshal([]byte(`{"webSearch":{"provider":"tavily","apiKey":"legacy-secret","apiKeyConfigured":true,"maxResults":5,"searchDepth":"advanced"}}`), &settings); err != nil {
		t.Fatal(err)
	}
	normalized := normalizeSettings(settings)
	if normalized.WebSearch.Providers["tavily"].APIKey != "" || normalized.WebSearch.Providers["tavily"].APIKeyConfigured {
		t.Fatalf("旧单 Key 不应迁入新 Provider 配置: %#v", normalized.WebSearch)
	}
	if normalized.WebSearch.Providers["tavily"].SearchDepth != "basic" {
		t.Fatalf("新 Tavily 配置应使用默认深度: %#v", normalized.WebSearch.Providers["tavily"])
	}
}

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

func TestJSONFileStoreMigratesEmployeeRuntimeConfig(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	stateRoot := filepath.Join(dir, "state")
	configPath := filepath.Join(dir, "config.yaml")
	st, err := NewJSONFileStoreWithConfig(stateRoot, configPath)
	if err != nil {
		t.Fatal(err)
	}
	settings := domain.DefaultSettings()
	settings.Agents.Items = []domain.AgentConfig{{
		ID:           "developer",
		Name:         "研发工程师",
		Enabled:      true,
		SystemPrompt: "模板提示词",
		Toolbox:      domain.AgentToolboxConfig{Tools: []string{"read", "write"}},
	}}
	if err := st.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := st.CreateEmployee(ctx, domain.Employee{
		ID:        "0001",
		AgentType: "developer",
		Name:      "沈禾",
		Role:      domain.EmployeeRoleEmployee,
		Status:    domain.EmployeeStatusActive,
		CreatedAt: now,
		UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	reloaded, err := NewJSONFileStoreWithConfig(stateRoot, configPath)
	if err != nil {
		t.Fatal(err)
	}
	employee, err := reloaded.GetEmployee(ctx, "0001")
	if err != nil {
		t.Fatal(err)
	}
	if employee.RuntimeConfig == nil || employee.RuntimeConfig.SystemPrompt != "模板提示词" {
		t.Fatalf("runtime config = %#v", employee.RuntimeConfig)
	}
}

func TestJSONFileStoreMigratesAssistantPersonalityIntoEmployee(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	stateRoot := filepath.Join(dir, "state")
	configPath := filepath.Join(dir, "config.yaml")
	st, err := NewJSONFileStoreWithConfig(stateRoot, configPath)
	if err != nil {
		t.Fatal(err)
	}
	settings := domain.DefaultSettings()
	settings.Company.Assistant.Personality = domain.AssistantPersonality{
		Summary:       "冷静可靠。",
		SpeakingStyle: "先说结论。",
	}
	if err := st.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	runtimeConfig := domain.EmployeeRuntimeConfig{SystemPrompt: "你是董事长助理。", Toolbox: domain.AgentToolboxConfig{}}
	if err := st.CreateEmployee(ctx, domain.Employee{
		ID:            "0001",
		RuntimeConfig: &runtimeConfig,
		Name:          "苏晚",
		Role:          domain.EmployeeRoleExecutiveAssistant,
		Status:        domain.EmployeeStatusActive,
		CreatedAt:     now,
		UpdatedAt:     now,
	}); err != nil {
		t.Fatal(err)
	}

	reloaded, err := NewJSONFileStoreWithConfig(stateRoot, configPath)
	if err != nil {
		t.Fatal(err)
	}
	employee, err := reloaded.GetEmployee(ctx, "0001")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(employee.Personality, "冷静可靠。") || !strings.Contains(employee.Personality, "说话方式：先说结论。") {
		t.Fatalf("秘书性格未迁移到员工档案: %q", employee.Personality)
	}
	reloadedSettings, err := reloaded.GetSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if description := domain.AssistantPersonalityDescription(reloadedSettings.Company.Assistant.Personality); description != "" {
		t.Fatalf("配置文件不应继续保存秘书性格: %q", description)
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

func TestJSONFileStoreReplaceAgentMessagesFromPreservesOtherAgents(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := NewJSONFileStoreWithConfig(filepath.Join(dir, "workspaces"), filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatalf("NewJSONFileStoreWithConfig() error = %v", err)
	}
	conversation := domain.Conversation{ID: "conv-replace", Title: "替换测试", WorkspacePath: dir, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	if err := store.CreateConversation(ctx, conversation); err != nil {
		t.Fatalf("CreateConversation() error = %v", err)
	}
	first := domain.Message{ID: "msg-1", ConversationID: conversation.ID, AgentID: "main", Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "保留"}}, CreatedAt: time.Now().UTC()}
	second := domain.Message{ID: "msg-2", ConversationID: conversation.ID, AgentID: "main", Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "删除"}}, CreatedAt: first.CreatedAt.Add(time.Second)}
	other := domain.Message{ID: "msg-other", ConversationID: conversation.ID, AgentID: "other", Role: domain.RoleAssistant, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "其他员工保留"}}, CreatedAt: first.CreatedAt.Add(1500 * time.Millisecond)}
	third := domain.Message{ID: "msg-3", ConversationID: conversation.ID, AgentID: "main", Role: domain.RoleAssistant, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "也删除"}}, CreatedAt: first.CreatedAt.Add(2 * time.Second)}
	for _, message := range []domain.Message{first, second, other, third} {
		if err := store.AddMessage(ctx, message); err != nil {
			t.Fatalf("AddMessage() error = %v", err)
		}
	}
	replacement := domain.Message{ID: "msg-replacement", AgentID: "main", Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "<system message> 内容存在敏感，已清空本轮对话"}}, CreatedAt: first.CreatedAt.Add(3 * time.Second)}
	if err := store.ReplaceAgentMessagesFrom(ctx, conversation.ID, "main", second.ID, replacement); err != nil {
		t.Fatalf("ReplaceAgentMessagesFrom() error = %v", err)
	}
	messages, err := store.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatalf("ListMessages() error = %v", err)
	}
	if len(messages) != 3 || messages[0].ID != first.ID || messages[1].ID != other.ID || messages[2].ID != replacement.ID {
		t.Fatalf("messages = %#v", messages)
	}
	if messages[2].ConversationID != conversation.ID {
		t.Fatalf("replacement conversation id = %q", messages[2].ConversationID)
	}
}

func TestJSONFileStorePersistsAndDrainsAgentInbox(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	stateRoot := filepath.Join(dir, "workspaces")
	configPath := filepath.Join(dir, "config.yaml")
	store, err := NewJSONFileStoreWithConfig(stateRoot, configPath)
	if err != nil {
		t.Fatalf("NewJSONFileStoreWithConfig() error = %v", err)
	}
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-inbox", Title: "inbox 测试", WorkspacePath: dir, CreatedAt: now, UpdatedAt: now}
	if err := store.CreateConversation(ctx, conversation); err != nil {
		t.Fatalf("CreateConversation() error = %v", err)
	}
	first := domain.AgentInboxMessage{
		ID:             "inbox-1",
		ConversationID: conversation.ID,
		AgentID:        "agent-1",
		EmployeeID:     "0001",
		Role:           domain.RoleUser,
		Content:        "第一条",
		Source:         domain.AgentInboxSourceEmployeeMessage,
		Mode:           domain.AgentInboxModeQueued,
		AvailableAt:    now.Add(-time.Minute),
		CreatedAt:      now.Add(-2 * time.Minute),
		Metadata:       map[string]any{"scope": "team"},
	}
	second := first
	second.ID = "inbox-2"
	second.Content = "第二条"
	second.CreatedAt = now.Add(-time.Minute)
	if err := store.EnqueueAgentInboxMessage(ctx, second); err != nil {
		t.Fatalf("EnqueueAgentInboxMessage(second) error = %v", err)
	}
	if err := store.EnqueueAgentInboxMessage(ctx, first); err != nil {
		t.Fatalf("EnqueueAgentInboxMessage(first) error = %v", err)
	}

	reloaded, err := NewJSONFileStoreWithConfig(stateRoot, configPath)
	if err != nil {
		t.Fatalf("reload store error = %v", err)
	}
	drained := claimAndAckAgentInboxMessages(t, reloaded, ctx, conversation.ID, "agent-1", domain.AgentInboxModeQueued, now)
	if len(drained) != 2 || drained[0].ID != "inbox-1" || drained[1].ID != "inbox-2" {
		t.Fatalf("drained = %#v", drained)
	}
	if got := drained[0].Metadata["scope"]; got != "team" {
		t.Fatalf("metadata scope = %#v", got)
	}
	again, err := NewJSONFileStoreWithConfig(stateRoot, configPath)
	if err != nil {
		t.Fatalf("reload after drain error = %v", err)
	}
	remaining := claimAndAckAgentInboxMessages(t, again, ctx, conversation.ID, "agent-1", domain.AgentInboxModeQueued, now)
	if len(remaining) != 0 {
		t.Fatalf("inbox should be deleted after drain, got %#v", remaining)
	}
}

func TestJSONFileStorePreservesConfiguredBuiltinAgents(t *testing.T) {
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
	if !containsString(assistant.Toolbox.Tools, "send_management_message") || !containsString(assistant.Toolbox.Tools, "list_team_leaders") {
		t.Fatalf("assistant toolbox should preserve configured tools: %#v", assistant.Toolbox.Tools)
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "send_management_message") || !strings.Contains(text, "list_team_leaders") {
		t.Fatalf("config.yaml should preserve configured builtin agent:\n%s", text)
	}
}

func TestNormalizeSettingsKeepsExistingBuiltinAgentsOnly(t *testing.T) {
	settings := domain.DefaultSettings()
	settings.Agents.Items = []domain.AgentConfig{
		{ID: "main", Name: "Custom Main", BuiltIn: true, BuiltInKey: "main", Enabled: true, SystemPrompt: "custom"},
		{ID: "explorer", Name: "Custom Explorer", BuiltIn: true, BuiltInKey: "explorer", Enabled: true, SystemPrompt: "custom explorer"},
	}

	got := normalizeSettings(settings)
	// Existing agents should be preserved, and new built-in agents (001-006) should be appended
	if len(got.Agents.Items) < 3 {
		t.Fatalf("existing agents should be preserved and new builtins appended: %d items", len(got.Agents.Items))
	}
	if got.Agents.Items[0].Name != "Custom Main" || got.Agents.Items[1].Name != "Custom Explorer" {
		t.Fatalf("existing agent configs should not be overwritten: %#v", got.Agents.Items)
	}
	foundNew := false
	for _, a := range got.Agents.Items {
		if a.ID == "006" {
			foundNew = true
			break
		}
	}
	if !foundNew {
		t.Fatalf("new builtin agent 006 should be appended: %#v", got.Agents.Items)
	}
}

func TestNormalizeSettingsPreservesDeletedOrObsoleteBuiltinAgents(t *testing.T) {
	settings := domain.DefaultSettings()
	settings.Agents.Items = []domain.AgentConfig{
		{ID: "explorer", Name: "Explorer", BuiltIn: true, BuiltInKey: "explorer", Enabled: true},
		{ID: "general-purpose", Name: "general-purpose", BuiltIn: true, BuiltInKey: "general-purpose", Enabled: true},
		{ID: "custom-worker", Name: "自定义岗位", BuiltIn: false, Enabled: true},
	}

	got := normalizeSettings(settings)
	// Existing agents should be preserved exactly, new builtins (001-006) should be appended
	if len(got.Agents.Items) < 4 {
		t.Fatalf("existing agents should be preserved and new builtins appended: %d items", len(got.Agents.Items))
	}
	if got.Agents.Items[0].ID != "explorer" || got.Agents.Items[2].ID != "custom-worker" {
		t.Fatalf("configured Agents should be preserved exactly: %#v", got.Agents.Items)
	}
}

func TestNormalizeSettingsAppendsMissingBuiltinTeams(t *testing.T) {
	settings := domain.DefaultSettings()
	settings.Teams.Items = []domain.TeamConfig{
		{ID: "custom", Name: "自定义团队", Enabled: true, LeaderAgentType: "001", AgentTypes: []domain.TeamAgentConfig{{Type: "001", AutoJoin: true}}},
	}

	got := normalizeSettings(settings)
	if len(got.Teams.Items) < 2 {
		t.Fatalf("builtin teams should be appended: %#v", got.Teams.Items)
	}
	if got.Teams.Items[0].ID != "custom" {
		t.Fatalf("custom team should keep original order: %#v", got.Teams.Items)
	}
	foundOffice := false
	for _, team := range got.Teams.Items {
		if team.ID == "company_office" && team.Name == "董事长办公室" {
			foundOffice = true
			break
		}
	}
	if !foundOffice {
		t.Fatalf("company_office team not found: %#v", got.Teams.Items)
	}
}

func TestNormalizeSettingsDefaultsToUserVisibleTeam(t *testing.T) {
	hidden := false
	settings := domain.DefaultSettings()
	settings.Teams.DefaultTeamTemplateID = "company_office"
	settings.Teams.Items = []domain.TeamConfig{
		{ID: "company_office", Name: "董事长办公室", Enabled: true, UserVisible: &hidden, LeaderAgentType: "005", AgentTypes: []domain.TeamAgentConfig{{Type: "005", AutoJoin: true}}},
		{ID: "dev", Name: "内置团队", Enabled: true, LeaderAgentType: "001", AgentTypes: []domain.TeamAgentConfig{{Type: "001", AutoJoin: true}}},
	}

	got := normalizeSettings(settings)
	if got.Teams.DefaultTeamTemplateID != "dev" {
		t.Fatalf("DefaultTeamTemplateID = %q, want dev", got.Teams.DefaultTeamTemplateID)
	}
}

func TestNormalizeSettingsKeepsMissingBuiltinToolbox(t *testing.T) {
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
	if len(main.Toolbox.Tools) != 0 {
		t.Fatalf("main tools should keep configured empty toolbox: %#v", main.Toolbox.Tools)
	}
}

func TestNormalizeSettingsPreservesExistingBuiltinAgentTools(t *testing.T) {
	settings := domain.DefaultSettings()
	settings.Agents.Items = []domain.AgentConfig{
		{
			ID:         "001",
			Name:       "负责人",
			BuiltIn:    true,
			BuiltInKey: "001",
			Enabled:    true,
			Toolbox: domain.AgentToolboxConfig{
				ToolGroups:    []string{"team"},
				Tools:         []string{"send_message"},
				DisabledTools: []string{"recruit_employee"},
			},
		},
	}

	got := normalizeSettings(settings)
	var main domain.AgentConfig
	for _, agent := range got.Agents.Items {
		if agent.ID == "001" {
			main = agent
			break
		}
	}
	if got := strings.Join(main.Toolbox.Tools, ","); got != "send_message" {
		t.Fatalf("builtin tools should preserve saved configuration: %q", got)
	}
	if got := strings.Join(main.Toolbox.ToolGroups, ","); got != "team" {
		t.Fatalf("builtin tool groups should preserve saved configuration: %q", got)
	}
	if got := strings.Join(main.Toolbox.DisabledTools, ","); got != "recruit_employee" {
		t.Fatalf("builtin disabled tools should preserve saved configuration: %q", got)
	}
}

func TestNormalizeSettingsKeepsConfiguredToolNames(t *testing.T) {
	settings := domain.DefaultSettings()
	settings.Agents.Items = []domain.AgentConfig{
		{
			ID:         "plan",
			Name:       "Plan",
			BuiltIn:    true,
			BuiltInKey: "plan",
			Enabled:    true,
			Toolbox: domain.AgentToolboxConfig{
				Tools: []string{"custom_lookup", "read", "bash", "grep"},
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
	if !containsString(plan.Toolbox.Tools, "custom_lookup") || !containsString(plan.Toolbox.Tools, "read") || !containsString(plan.Toolbox.Tools, "bash") {
		t.Fatalf("configured tool names should be preserved: %#v", plan.Toolbox.Tools)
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
		TurnID:         message.ID,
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
