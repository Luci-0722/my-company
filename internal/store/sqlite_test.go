package store

import (
	"context"
	"errors"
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
	settings.Company.DesktopPetAutoStart = true
	settings.Proxy.HTTP = "http://127.0.0.1:7890"
	if err := store.SaveSettings(ctx, settings); err != nil {
		t.Fatalf("SaveSettings() error = %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "providerName: deepseek") || !strings.Contains(text, "desktopPetAutoStart: true") || !strings.Contains(text, "http: http://127.0.0.1:7890") {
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
	if got.Model.DefaultModel != "deepseek/deepseek-chat" || !got.Company.DesktopPetAutoStart || got.Proxy.HTTP != "http://127.0.0.1:7890" {
		t.Fatalf("settings = %#v", got)
	}
}

func TestSQLiteStoreMigratesEmployeeRuntimeConfigTransactionally(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "state.db")
	configPath := filepath.Join(dir, "config.yaml")
	st, err := NewSQLiteStoreWithConfig(dbPath, configPath)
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
		ModelName:    "template/model",
	}}
	if err := st.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	toolbox := domain.AgentToolboxConfig{Tools: []string{"read", "send_message"}, Skills: []string{"frontend-design"}}
	now := time.Now().UTC()
	if err := st.CreateEmployee(ctx, domain.Employee{
		ID:              "0001",
		AgentType:       "developer",
		Name:            "林舟",
		Role:            domain.EmployeeRoleEmployee,
		Status:          domain.EmployeeStatusActive,
		ModelName:       "employee/model",
		ToolboxOverride: &toolbox,
		CreatedAt:       now,
		UpdatedAt:       now,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`PRAGMA user_version = 0`); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	reloaded, err := NewSQLiteStoreWithConfig(dbPath, configPath)
	if err != nil {
		t.Fatal(err)
	}
	defer reloaded.Close()
	employee, err := reloaded.GetEmployee(ctx, "0001")
	if err != nil {
		t.Fatal(err)
	}
	if employee.RuntimeConfig == nil {
		t.Fatal("员工运行配置未迁移")
	}
	if employee.RuntimeConfig.SystemPrompt != "模板提示词" || employee.RuntimeConfig.ModelName != "employee/model" {
		t.Fatalf("runtime config = %#v", employee.RuntimeConfig)
	}
	if got := strings.Join(employee.RuntimeConfig.Toolbox.Tools, ","); got != "read,send_message" {
		t.Fatalf("tools = %q", got)
	}
	if employee.ModelName != "" || employee.ToolboxOverride != nil {
		t.Fatalf("旧覆盖字段未清理: %#v", employee)
	}
	var version int
	if err := reloaded.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != employeeRuntimeConfigMigrationVersion {
		t.Fatalf("migration version = %d", version)
	}
}

func TestSQLiteStoreMigratesAssistantPersonalityIntoEmployee(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "state.db")
	configPath := filepath.Join(dir, "config.yaml")
	st, err := NewSQLiteStoreWithConfig(dbPath, configPath)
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
	if _, err := st.db.Exec(`PRAGMA user_version = 1`); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	reloaded, err := NewSQLiteStoreWithConfig(dbPath, configPath)
	if err != nil {
		t.Fatal(err)
	}
	defer reloaded.Close()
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

func TestSQLiteStoreEmployeeRuntimeConfigMigrationRollsBack(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "state.db")
	configPath := filepath.Join(dir, "config.yaml")
	st, err := NewSQLiteStoreWithConfig(dbPath, configPath)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := st.CreateEmployee(ctx, domain.Employee{
		ID:        "0001",
		AgentType: "missing-template",
		Name:      "林舟",
		Role:      domain.EmployeeRoleEmployee,
		Status:    domain.EmployeeStatusActive,
		CreatedAt: now,
		UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.db.Exec(`PRAGMA user_version = 0`); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := NewSQLiteStoreWithConfig(dbPath, configPath); err == nil || !strings.Contains(err.Error(), "无法迁移独立运行配置") {
		t.Fatalf("migration error = %v", err)
	}
}

func TestSQLiteStoreListChairmanTodosEmptyReturnsNonNilSlice(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := NewSQLiteStoreWithConfig(filepath.Join(dir, "state.db"), filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatalf("NewSQLiteStoreWithConfig() error = %v", err)
	}
	defer store.Close()

	todos, err := store.ListChairmanTodos(ctx, domain.ChairmanTodoFilter{})
	if err != nil {
		t.Fatalf("ListChairmanTodos() error = %v", err)
	}
	if todos == nil {
		t.Fatalf("ListChairmanTodos() returned nil slice, want empty slice")
	}
	if len(todos) != 0 {
		t.Fatalf("len(todos) = %d, want 0", len(todos))
	}
}

func TestSQLiteStorePersistsChairmanTodos(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "state.db")
	store, err := NewSQLiteStoreWithConfig(dbPath, filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatalf("NewSQLiteStoreWithConfig() error = %v", err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	dueAt := now.Add(24 * time.Hour)
	todo := domain.ChairmanTodo{
		ID:                    "todo-1",
		Title:                 "确认发布计划",
		Detail:                "需要董事长拍板是否今天发布",
		Status:                domain.ChairmanTodoStatusPending,
		Priority:              domain.ChairmanTodoPriorityUrgent,
		AssigneeEmployeeID:    "005",
		RelatedConversationID: "conv-1",
		RelatedEmployeeID:     "003",
		Tags:                  []string{"发布", "决策"},
		Source:                domain.ChairmanTodoSourceTool,
		SourceAgentID:         "agent-005",
		SourceEmployeeID:      "005",
		DueAt:                 &dueAt,
		CreatedAt:             now,
		UpdatedAt:             now,
	}
	if err := store.CreateChairmanTodo(ctx, todo); err != nil {
		t.Fatalf("CreateChairmanTodo() error = %v", err)
	}
	completedAt := now.Add(time.Hour)
	todo.Status = domain.ChairmanTodoStatusCompleted
	todo.CompletedAt = &completedAt
	todo.UpdatedAt = completedAt
	if err := store.UpdateChairmanTodo(ctx, todo); err != nil {
		t.Fatalf("UpdateChairmanTodo() error = %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	reloaded, err := NewSQLiteStoreWithConfig(dbPath, filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatalf("reload NewSQLiteStoreWithConfig() error = %v", err)
	}
	defer reloaded.Close()
	todos, err := reloaded.ListChairmanTodos(ctx, domain.ChairmanTodoFilter{})
	if err != nil {
		t.Fatalf("ListChairmanTodos() error = %v", err)
	}
	if len(todos) != 1 {
		t.Fatalf("len(todos) = %d", len(todos))
	}
	got := todos[0]
	if got.ID != todo.ID || got.Title != todo.Title || got.Status != domain.ChairmanTodoStatusCompleted || got.Priority != domain.ChairmanTodoPriorityUrgent {
		t.Fatalf("todo = %#v", got)
	}
	if len(got.Tags) != 2 || got.Tags[0] != "发布" || got.Tags[1] != "决策" {
		t.Fatalf("tags = %#v", got.Tags)
	}
	if got.DueAt == nil || !got.DueAt.Equal(dueAt) || got.CompletedAt == nil || !got.CompletedAt.Equal(completedAt) {
		t.Fatalf("times due=%v completed=%v", got.DueAt, got.CompletedAt)
	}
}

func TestSQLiteStoreChairmanTodoFilterHidesArchivedByDefault(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := NewSQLiteStoreWithConfig(filepath.Join(dir, "state.db"), filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatalf("NewSQLiteStoreWithConfig() error = %v", err)
	}
	defer store.Close()
	now := time.Now().UTC()
	for _, todo := range []domain.ChairmanTodo{
		{ID: "todo-active", Title: "活跃待办", Status: domain.ChairmanTodoStatusPending, Priority: domain.ChairmanTodoPriorityNormal, Source: domain.ChairmanTodoSourceUser, CreatedAt: now, UpdatedAt: now},
		{ID: "todo-archived", Title: "已归档待办", Status: domain.ChairmanTodoStatusArchived, Priority: domain.ChairmanTodoPriorityNormal, Source: domain.ChairmanTodoSourceUser, CreatedAt: now, UpdatedAt: now},
	} {
		if err := store.CreateChairmanTodo(ctx, todo); err != nil {
			t.Fatalf("CreateChairmanTodo(%s) error = %v", todo.ID, err)
		}
	}
	visible, err := store.ListChairmanTodos(ctx, domain.ChairmanTodoFilter{})
	if err != nil {
		t.Fatalf("ListChairmanTodos() error = %v", err)
	}
	if len(visible) != 1 || visible[0].ID != "todo-active" {
		t.Fatalf("visible = %#v", visible)
	}
	archived, err := store.ListChairmanTodos(ctx, domain.ChairmanTodoFilter{IncludeArchived: true, Status: domain.ChairmanTodoStatusArchived})
	if err != nil {
		t.Fatalf("ListChairmanTodos(archived) error = %v", err)
	}
	if len(archived) != 1 || archived[0].ID != "todo-archived" {
		t.Fatalf("archived = %#v", archived)
	}
}

func TestSQLiteStoreReplaceAgentMessagesFromPreservesOtherAgents(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := NewSQLiteStoreWithConfig(filepath.Join(dir, "state.db"), filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatalf("NewSQLiteStoreWithConfig() error = %v", err)
	}
	defer store.Close()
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
}

func TestSQLiteStoreAgentTurnPageDoesNotDecodeOtherAgentRows(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := NewSQLiteStoreWithConfig(filepath.Join(dir, "state.db"), filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	base := time.Date(2026, 8, 24, 10, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-agent-page-boundary", Title: "员工时间线查询边界", CreatedAt: base, UpdatedAt: base}
	if err := store.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	targetTurn := domain.ConversationTurn{ID: "turn-target", ConversationID: conversation.ID, AgentID: "target", Status: domain.RunCompleted, Source: domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceHuman}, CreatedAt: base}
	targetMessage := domain.Message{ID: "msg-target", ConversationID: conversation.ID, AgentID: "target", Role: domain.RoleUser, TurnID: targetTurn.ID, CreatedAt: base}
	otherTurn := domain.ConversationTurn{ID: "turn-other", ConversationID: conversation.ID, AgentID: "other", Status: domain.RunCompleted, Source: domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceHuman}, CreatedAt: base.Add(time.Second)}
	otherMessage := domain.Message{ID: "msg-other", ConversationID: conversation.ID, AgentID: "other", Role: domain.RoleUser, TurnID: otherTurn.ID, CreatedAt: base.Add(time.Second)}
	for _, pair := range []struct {
		turn    domain.ConversationTurn
		message domain.Message
	}{{targetTurn, targetMessage}, {otherTurn, otherMessage}} {
		if err := store.CreateConversationTurnWithMessage(ctx, pair.turn, pair.message); err != nil {
			t.Fatal(err)
		}
	}
	for _, run := range []domain.Run{
		{ID: "run-target", ConversationID: conversation.ID, AgentID: "target", TurnID: targetTurn.ID, Status: domain.RunCompleted, CreatedAt: base},
		{ID: "run-other", ConversationID: conversation.ID, AgentID: "other", TurnID: otherTurn.ID, Status: domain.RunCompleted, CreatedAt: base.Add(time.Second)},
	} {
		if err := store.CreateRun(ctx, run); err != nil {
			t.Fatal(err)
		}
	}
	for _, statement := range []string{
		`UPDATE conversation_turns SET value_json = '{' WHERE id = 'turn-other'`,
		`UPDATE runs SET value_json = '{' WHERE id = 'run-other'`,
		`UPDATE conversation_items SET value_json = '{' WHERE turn_id = 'turn-other'`,
	} {
		if _, err := store.db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	page, err := store.ListConversationTurnPage(ctx, conversation.ID, ConversationTurnPageOptions{AgentID: "target", Limit: 20})
	if err != nil {
		t.Fatalf("ListConversationTurnPage() 不应解码其他员工数据: %v", err)
	}
	if len(page.Turns) != 1 || page.Turns[0].Turn.ID != targetTurn.ID || len(page.Turns[0].Items) != 1 {
		t.Fatalf("page = %#v", page)
	}
	if page.EventCursor != 2 {
		t.Fatalf("EventCursor = %d, want 2", page.EventCursor)
	}
}

func TestSQLiteStoreRefreshesBuiltinAgentsBackToConfigYAML(t *testing.T) {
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
	store, err := NewSQLiteStoreWithConfig(filepath.Join(dir, "state.db"), configPath)
	if err != nil {
		t.Fatalf("NewSQLiteStoreWithConfig() error = %v", err)
	}
	defer store.Close()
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
	if !containsString(assistant.Toolbox.Tools, "send_management_message") {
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
			TemplateID:      "dev",
			Name:            "内置团队",
			LeaderAgentType: "main",
			AgentTypes:      []domain.TeamAgentConfig{{Type: "main"}},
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
		TurnID:         message.ID,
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

func TestSQLiteStorePersistsAndDrainsAgentInbox(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := NewSQLiteStoreWithConfig(filepath.Join(dir, "state.db"), filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{
		ID:            "conv-inbox",
		Title:         "inbox 测试",
		ThreadID:      "thread-inbox",
		WorkspacePath: dir,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := store.CreateConversation(ctx, conversation); err != nil {
		t.Fatalf("CreateConversation() error = %v", err)
	}
	ready := domain.AgentInboxMessage{
		ID:             "ready",
		ConversationID: conversation.ID,
		AgentID:        "agent-1",
		EmployeeID:     "0001",
		Role:           domain.RoleUser,
		Content:        "立即可用",
		Source:         domain.AgentInboxSourceCompanyMessage,
		Mode:           domain.AgentInboxModeQueued,
		AvailableAt:    now,
		CreatedAt:      now.Add(-time.Minute),
		Metadata:       map[string]any{"scope": "company"},
	}
	future := ready
	future.ID = "future"
	future.Content = "未来可用"
	future.AvailableAt = now.Add(time.Hour)
	future.CreatedAt = now
	other := ready
	other.ID = "other"
	other.AgentID = "agent-2"
	other.Content = "其他员工"
	for _, message := range []domain.AgentInboxMessage{future, other, ready} {
		if err := store.EnqueueAgentInboxMessage(ctx, message); err != nil {
			t.Fatalf("EnqueueAgentInboxMessage(%s) error = %v", message.ID, err)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	reloaded, err := NewSQLiteStoreWithConfig(filepath.Join(dir, "state.db"), filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer reloaded.Close()
	drained := claimAndAckAgentInboxMessages(t, reloaded, ctx, conversation.ID, "agent-1", domain.AgentInboxModeQueued, now)
	if len(drained) != 1 || drained[0].ID != "ready" {
		t.Fatalf("drained = %#v, want only ready", drained)
	}
	if got := drained[0].Metadata["scope"]; got != "company" {
		t.Fatalf("metadata scope = %#v", got)
	}
	again := claimAndAckAgentInboxMessages(t, reloaded, ctx, conversation.ID, "agent-1", domain.AgentInboxModeQueued, now)
	if len(again) != 0 {
		t.Fatalf("ready message should be deleted, got %#v", again)
	}
	later := claimAndAckAgentInboxMessages(t, reloaded, ctx, conversation.ID, "agent-1", domain.AgentInboxModeQueued, now.Add(2*time.Hour))
	if len(later) != 1 || later[0].ID != "future" {
		t.Fatalf("later = %#v, want future", later)
	}
}

func TestSQLiteStoreRejectsConversationEventBeforeRunExists(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := NewSQLiteStoreWithConfig(filepath.Join(dir, "state.db"), filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:        "conv-early-event",
		Title:     "测试会话",
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := store.CreateConversation(ctx, conversation); err != nil {
		t.Fatalf("CreateConversation() error = %v", err)
	}
	event := domain.Event{
		ID:             "event-before-run",
		Type:           domain.EventMessageAdded,
		RunID:          "run-created-later",
		ConversationID: conversation.ID,
		CreatedAt:      now,
	}
	if err := store.AppendEvent(ctx, event); !errors.Is(err, ErrNotFound) {
		t.Fatalf("AppendEvent() error = %v, want ErrNotFound", err)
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
		Title:    "内置团队",
		ThreadID: "thread-1",
		Team: domain.ConversationTeam{
			TemplateID:      "dev",
			Name:            "内置团队",
			LeaderAgentType: "main",
			AgentTypes:      []domain.TeamAgentConfig{{Type: "main"}, {Type: "verification"}},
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
