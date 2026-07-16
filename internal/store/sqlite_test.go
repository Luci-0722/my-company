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

func TestSQLiteStoreCachesMemoryEmbeddingsByHashModelAndDimensions(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := NewSQLiteStoreWithConfig(filepath.Join(dir, "state.db"), filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatalf("NewSQLiteStoreWithConfig() error = %v", err)
	}
	defer store.Close()
	if err := store.PutMemoryEmbedding(ctx, "conv-1", "agent-1", "markdown", "facts/a.md", "hash-a", "model-a", 2, []float64{0.25, 0.75}); err != nil {
		t.Fatal(err)
	}
	got, ok, err := store.GetMemoryEmbedding(ctx, "conv-1", "agent-1", "markdown", "facts/a.md", "hash-a", "model-a", 2)
	if err != nil {
		t.Fatal(err)
	}
	if !ok || len(got) != 2 || got[0] != 0.25 || got[1] != 0.75 {
		t.Fatalf("cached vector = %#v ok=%v", got, ok)
	}
	if _, ok, err := store.GetMemoryEmbedding(ctx, "conv-1", "agent-1", "markdown", "facts/a.md", "hash-b", "model-a", 2); err != nil || ok {
		t.Fatalf("changed hash should miss, ok=%v err=%v", ok, err)
	}
	if _, ok, err := store.GetMemoryEmbedding(ctx, "conv-1", "agent-1", "markdown", "facts/a.md", "hash-a", "model-b", 2); err != nil || ok {
		t.Fatalf("changed model should miss, ok=%v err=%v", ok, err)
	}
	if _, ok, err := store.GetMemoryEmbedding(ctx, "conv-1", "agent-1", "markdown", "facts/a.md", "hash-a", "model-a", 3); err != nil || ok {
		t.Fatalf("changed dimensions should miss, ok=%v err=%v", ok, err)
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

func TestSQLiteStoreReplaceMessagesFromClearsRawArchive(t *testing.T) {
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
	third := domain.Message{ID: "msg-3", ConversationID: conversation.ID, AgentID: "main", Role: domain.RoleAssistant, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "也删除"}}, CreatedAt: first.CreatedAt.Add(2 * time.Second)}
	for _, message := range []domain.Message{first, second, third} {
		if err := store.AddMessage(ctx, message); err != nil {
			t.Fatalf("AddMessage() error = %v", err)
		}
	}
	replacement := domain.Message{ID: "msg-replacement", AgentID: "main", Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "<system message> 内容存在敏感，已清空本轮对话"}}, CreatedAt: first.CreatedAt.Add(3 * time.Second)}
	if err := store.ReplaceMessagesFrom(ctx, conversation.ID, second.ID, replacement); err != nil {
		t.Fatalf("ReplaceMessagesFrom() error = %v", err)
	}
	messages, err := store.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatalf("ListMessages() error = %v", err)
	}
	if len(messages) != 2 || messages[0].ID != first.ID || messages[1].ID != replacement.ID {
		t.Fatalf("messages = %#v", messages)
	}
	rawMessages, err := store.ListRawMemoryMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatalf("ListRawMemoryMessages() error = %v", err)
	}
	if len(rawMessages) != 2 || rawMessages[0].ID != first.ID || rawMessages[1].ID != replacement.ID {
		t.Fatalf("raw messages = %#v", rawMessages)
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
		Mode:           domain.AgentInboxModeTrigger,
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
	drained, err := reloaded.DrainAgentInboxMessages(ctx, conversation.ID, "agent-1", now)
	if err != nil {
		t.Fatalf("DrainAgentInboxMessages() error = %v", err)
	}
	if len(drained) != 1 || drained[0].ID != "ready" {
		t.Fatalf("drained = %#v, want only ready", drained)
	}
	if got := drained[0].Metadata["scope"]; got != "company" {
		t.Fatalf("metadata scope = %#v", got)
	}
	again, err := reloaded.DrainAgentInboxMessages(ctx, conversation.ID, "agent-1", now)
	if err != nil {
		t.Fatalf("DrainAgentInboxMessages(again) error = %v", err)
	}
	if len(again) != 0 {
		t.Fatalf("ready message should be deleted, got %#v", again)
	}
	later, err := reloaded.DrainAgentInboxMessages(ctx, conversation.ID, "agent-1", now.Add(2*time.Hour))
	if err != nil {
		t.Fatalf("DrainAgentInboxMessages(later) error = %v", err)
	}
	if len(later) != 1 || later[0].ID != "future" {
		t.Fatalf("later = %#v, want future", later)
	}
}

func TestSQLiteStoreArchivesRawMessagesImmutably(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := NewSQLiteStoreWithConfig(filepath.Join(dir, "state.db"), filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:            "conv-raw",
		Title:         "Raw Archive",
		WorkspacePath: "/tmp/raw-archive",
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := store.CreateConversation(ctx, conversation); err != nil {
		t.Fatalf("CreateConversation() error = %v", err)
	}
	original := domain.Message{
		ID:             "msg-raw",
		ConversationID: conversation.ID,
		AgentID:        "main",
		Role:           domain.RoleUser,
		Content:        []domain.ContentBlock{{Type: domain.ContentText, Text: "原始消息内容"}},
		CreatedAt:      now,
	}
	if err := store.AddMessage(ctx, original); err != nil {
		t.Fatalf("AddMessage(original) error = %v", err)
	}
	archive, err := store.ListRawMemoryMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatalf("ListRawMemoryMessages() error = %v", err)
	}
	if len(archive) != 1 || archive[0].Content[0].Text != "原始消息内容" {
		t.Fatalf("archive after original = %#v", archive)
	}
	if _, err := store.db.ExecContext(ctx, `DELETE FROM messages WHERE id = ?`, original.ID); err != nil {
		t.Fatalf("delete live message: %v", err)
	}
	overwritten := original
	overwritten.Content = []domain.ContentBlock{{Type: domain.ContentText, Text: "覆盖后的内容"}}
	if err := store.AddMessage(ctx, overwritten); err != nil {
		t.Fatalf("AddMessage(overwritten) error = %v", err)
	}
	archive, err = store.ListRawMemoryMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatalf("ListRawMemoryMessages() error = %v", err)
	}
	if len(archive) != 1 || archive[0].Content[0].Text != "原始消息内容" {
		t.Fatalf("raw archive should keep first content, got %#v", archive)
	}
}

func TestSQLiteStoreReadsRawMessagesByIDAndAgent(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	store, err := NewSQLiteStoreWithConfig(filepath.Join(dir, "state.db"), filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:            "conv-raw-read",
		Title:         "Raw Read",
		WorkspacePath: "/tmp/raw-read",
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := store.CreateConversation(ctx, conversation); err != nil {
		t.Fatalf("CreateConversation() error = %v", err)
	}
	messages := []domain.Message{
		{ID: "msg-first", ConversationID: conversation.ID, AgentID: "agent-a", Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "第一条证据"}}, CreatedAt: now.Add(2 * time.Second)},
		{ID: "msg-second", ConversationID: conversation.ID, AgentID: "agent-a", Role: domain.RoleAssistant, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "第二条证据"}}, CreatedAt: now.Add(time.Second)},
		{ID: "msg-other-agent", ConversationID: conversation.ID, AgentID: "agent-b", Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "其他员工证据"}}, CreatedAt: now},
	}
	for _, message := range messages {
		if err := store.AddMessage(ctx, message); err != nil {
			t.Fatalf("AddMessage(%s) error = %v", message.ID, err)
		}
	}
	archive, err := store.ReadRawMemoryMessages(ctx, conversation.ID, "agent-a", []domain.ID{"msg-second", "msg-other-agent", "msg-first", "msg-second"})
	if err != nil {
		t.Fatalf("ReadRawMemoryMessages() error = %v", err)
	}
	if len(archive) != 2 {
		t.Fatalf("expected 2 scoped messages, got %#v", archive)
	}
	if archive[0].ID != "msg-second" || archive[1].ID != "msg-first" {
		t.Fatalf("messages should follow requested id order, got %#v", archive)
	}
	for _, message := range archive {
		if message.AgentID != "agent-a" {
			t.Fatalf("leaked other agent message: %#v", archive)
		}
	}
}

func TestSQLiteStoreAppendsConversationEventBeforeRunExists(t *testing.T) {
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
	if err := store.AppendEvent(ctx, event); err != nil {
		t.Fatalf("AppendEvent() error = %v", err)
	}
	if err := store.CreateRun(ctx, domain.Run{
		ID:             event.RunID,
		ConversationID: conversation.ID,
		AgentID:        "main",
		Status:         domain.RunQueued,
		CreatedAt:      now,
	}); err != nil {
		t.Fatalf("CreateRun() error = %v", err)
	}
	events, err := store.ListRunEvents(ctx, event.RunID)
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
