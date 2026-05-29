package gateway

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

func TestDeliverAgentMessageStartsIdleAgent(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation := seedGatewayConversation(t, ctx, mem)
	rt := &runtime.Runtime{Store: mem}
	service := &Service{Store: mem, Events: bus, Inbox: runtime.NewMemoryAgentInbox(), Runtime: rt}

	messageID, runID, err := service.DeliverAgentMessage(ctx, conversation.ID, "run-main", domain.AgentConfig{ID: "main", Name: "Main"}, "explorer-1", "探索目录", map[string]any{"need_reply": true}, "")
	if err != nil {
		t.Fatal(err)
	}
	if messageID == "" || runID == "" {
		t.Fatalf("messageID=%s runID=%s", messageID, runID)
	}
	messages, err := mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].AgentID != "explorer-1" || messages[0].Role != domain.RoleUser {
		t.Fatalf("messages = %#v", messages)
	}
	var notice map[string]any
	if got := messages[0].Content[0].Text; json.Unmarshal([]byte(got), &notice) != nil || notice["type"] != "agent_message_notice" {
		t.Fatalf("message content = %q", got)
	}
	if metadata, ok := notice["metadata"].(map[string]any); !ok || metadata["need_reply"] != true {
		t.Fatalf("notice metadata = %#v", notice["metadata"])
	}
	events := bus.Events()
	if len(events) != 1 || events[0].ConversationID != conversation.ID || events[0].Type != domain.EventAgentMessageDelivered {
		t.Fatalf("events = %#v", events)
	}
	payload, ok := events[0].Payload.(map[string]any)
	if !ok || payload["noticeContent"] == "" || payload["toAgentId"] != "explorer-1" {
		t.Fatalf("event payload = %#v", events[0].Payload)
	}
	if metadata, ok := payload["metadata"].(map[string]any); !ok || metadata["need_reply"] != true {
		t.Fatalf("event metadata = %#v", payload["metadata"])
	}
}

func TestDeliverAgentMessageQueuesRunningAgent(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	inbox := runtime.NewMemoryAgentInbox()
	service := &Service{Store: mem, Inbox: inbox}
	if err := mem.CreateRun(ctx, domain.Run{ID: "run-explorer", ConversationID: conversation.ID, AgentID: "explorer-1", Status: domain.RunRunning}); err != nil {
		t.Fatal(err)
	}

	_, runID, err := service.DeliverAgentMessage(ctx, conversation.ID, "run-main", domain.AgentConfig{ID: "main", Name: "Main"}, "explorer-1", "继续探索", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if runID != "" {
		t.Fatalf("running agent should not start another run: %s", runID)
	}
	messages, err := mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 0 {
		t.Fatalf("running agent message should wait in inbox, messages=%#v", messages)
	}
	queued := inbox.Drain(conversation.ID, "explorer-1")
	if len(queued) != 1 || queued[0].Role != domain.RoleUser {
		t.Fatalf("queued = %#v", queued)
	}
}

func TestDeliverAgentMessageWithoutReplyStillStartsIdleAgent(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	service := &Service{Store: mem, Inbox: runtime.NewMemoryAgentInbox(), Runtime: &runtime.Runtime{Store: mem}}
	service.StartRun = func(runID domain.ID, input runtime.RunInput) {
		if err := mem.CreateRun(ctx, domain.Run{ID: runID, ConversationID: input.ConversationID, AgentID: string(input.AgentID), Status: domain.RunQueued}); err != nil {
			t.Fatal(err)
		}
	}

	messageID, runID, err := service.DeliverAgentMessage(ctx, conversation.ID, "run-explorer", domain.AgentConfig{ID: "explorer-1", Name: "Explorer"}, "main", "已收到", map[string]any{"need_reply": false}, "")
	if err != nil {
		t.Fatal(err)
	}
	if messageID == "" {
		t.Fatal("expected delivered message id")
	}
	if runID == "" {
		t.Fatal("need_reply=false should still start target run")
	}
	messages, err := mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].AgentID != "main" {
		t.Fatalf("messages = %#v", messages)
	}
	var notice map[string]any
	if err := json.Unmarshal([]byte(messages[0].Content[0].Text), &notice); err != nil {
		t.Fatalf("message content is not json: %q", messages[0].Content[0].Text)
	}
	if metadata, ok := notice["metadata"].(map[string]any); !ok || metadata["need_reply"] != false {
		t.Fatalf("notice metadata = %#v", notice["metadata"])
	}
}

func TestDeliverUserMessageToGroupStartsEachParticipant(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	conversation.Team.UserIdentity = domain.UserIdentitySettings{Name: "陆总", Role: "产品负责人"}
	if err := mem.UpdateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	service := &Service{Store: mem, Inbox: runtime.NewMemoryAgentInbox(), Runtime: &runtime.Runtime{Store: mem}}
	service.StartRun = func(runID domain.ID, input runtime.RunInput) {
		if err := mem.CreateRun(ctx, domain.Run{ID: runID, ConversationID: input.ConversationID, AgentID: string(input.AgentID), Status: domain.RunQueued}); err != nil {
			t.Fatal(err)
		}
	}

	result, err := service.DeliverUserMessage(ctx, conversation.ID, "group", []domain.ContentBlock{{Type: domain.ContentText, Text: "大家同步一下进展"}}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if result.Message.AgentID != "group" || result.RunID == "" {
		t.Fatalf("result = %#v", result)
	}
	messages, err := mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 3 {
		t.Fatalf("messages = %#v", messages)
	}
	seen := map[string]int{}
	for _, message := range messages {
		seen[message.AgentID]++
	}
	if seen["group"] != 1 || seen["main"] != 1 || seen["explorer-1"] != 1 {
		t.Fatalf("seen messages = %#v", seen)
	}
	for _, message := range messages {
		if message.AgentID == "group" {
			continue
		}
		var notice map[string]any
		if err := json.Unmarshal([]byte(message.Content[0].Text), &notice); err != nil {
			t.Fatalf("notice is not json: %q", message.Content[0].Text)
		}
		if notice["scope"] != "group" || notice["from_agent_id"] != "user" || notice["from_agent_role"] != "产品负责人" || notice["read_tool"] != "read_message" {
			t.Fatalf("notice = %#v", notice)
		}
	}
	runs, err := mem.ListRunsByConversation(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 {
		t.Fatalf("runs = %#v", runs)
	}
	for _, run := range runs {
		events, err := mem.ListRunEvents(ctx, run.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(events) != 1 || events[0].Type != domain.EventAgentMessageDelivered {
			t.Fatalf("events for %s = %#v", run.ID, events)
		}
		payload, ok := events[0].Payload.(map[string]any)
		if !ok || payload["scope"] != "group" || payload["fromAgentId"] != "user" || payload["fromAgentName"] != "陆总" || payload["fromAgentRole"] != "产品负责人" {
			t.Fatalf("payload = %#v", events[0].Payload)
		}
	}
}

func TestDeliverGroupMessageBroadcastsToOtherParticipants(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation := seedGatewayConversation(t, ctx, mem)
	conversation.Participants = append(conversation.Participants, domain.ConversationAgent{ID: "plan-1", Type: "plan", Name: "Planner", JoinedAt: time.Now().UTC()})
	if err := mem.UpdateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	rt := &runtime.Runtime{Store: mem}
	service := &Service{Store: mem, Events: bus, Inbox: runtime.NewMemoryAgentInbox(), Runtime: rt}

	groupMessageID, runIDs, err := service.DeliverGroupMessage(ctx, conversation.ID, "run-main", domain.AgentConfig{ID: "main", Name: "Main"}, "大家看一下方案", map[string]any{"need_reply": true}, "")
	if err != nil {
		t.Fatal(err)
	}
	if groupMessageID == "" || len(runIDs) != 2 {
		t.Fatalf("groupMessageID=%s runIDs=%#v", groupMessageID, runIDs)
	}
	messages, err := mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 2 {
		t.Fatalf("messages = %#v", messages)
	}
	for _, message := range messages {
		if message.AgentID == "main" {
			t.Fatalf("sender should not receive group notice: %#v", messages)
		}
		var notice map[string]any
		if err := json.Unmarshal([]byte(message.Content[0].Text), &notice); err != nil {
			t.Fatalf("message content is not json: %q", message.Content[0].Text)
		}
		if notice["scope"] != "group" || notice["group_message_id"] != string(groupMessageID) || notice["read_tool"] != "read_message" {
			t.Fatalf("notice = %#v", notice)
		}
	}
	events := bus.Events()
	if len(events) != 1 || events[0].Type != domain.EventAgentMessageDelivered {
		t.Fatalf("events = %#v", events)
	}
	payload, ok := events[0].Payload.(map[string]any)
	if !ok || payload["scope"] != "group" || payload["groupMessageId"] != groupMessageID {
		t.Fatalf("event payload = %#v", events[0].Payload)
	}
	messageIDs, ok := payload["messageIds"].(map[string]any)
	if !ok || messageIDs["explorer-1"] == "" || messageIDs["plan-1"] == "" {
		t.Fatalf("message ids = %#v", payload["messageIds"])
	}
}

func TestDeliverManagementMessageToLeaderCrossesConversation(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation := seedGatewayConversation(t, ctx, mem)
	service := &Service{Store: mem, Events: bus, Inbox: runtime.NewMemoryAgentInbox(), Runtime: &runtime.Runtime{Store: mem}}

	messageID, runID, err := service.DeliverManagementMessageToLeader(ctx, "conv-company", "run-assistant", domain.AgentConfig{ID: "executive_assistant", Name: "林知夏"}, "/tmp/project", "开发团队", "请评估需求风险", map[string]any{"need_reply": true}, "")
	if err != nil {
		t.Fatal(err)
	}
	if messageID == "" || runID == "" {
		t.Fatalf("messageID=%s runID=%s", messageID, runID)
	}
	messages, err := mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].AgentID != "main" {
		t.Fatalf("messages = %#v", messages)
	}
	var notice map[string]any
	if err := json.Unmarshal([]byte(messages[0].Content[0].Text), &notice); err != nil {
		t.Fatalf("notice is not json: %q", messages[0].Content[0].Text)
	}
	metadata, ok := notice["metadata"].(map[string]any)
	if !ok || metadata["management_channel"] != true || metadata["source_conversation_id"] != "conv-company" {
		t.Fatalf("notice metadata = %#v", notice["metadata"])
	}
	events := bus.Events()
	if len(events) != 1 || events[0].ConversationID != conversation.ID {
		t.Fatalf("events = %#v", events)
	}
	payload, ok := events[0].Payload.(map[string]any)
	if !ok || payload["scope"] != "management" || payload["toAgentId"] != "main" {
		t.Fatalf("payload = %#v", events[0].Payload)
	}
}

func TestDeliverManagementMessageToLeaderAcceptsProjectDirectoryName(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation := seedGatewayConversation(t, ctx, mem)
	service := &Service{Store: mem, Events: bus, Inbox: runtime.NewMemoryAgentInbox(), Runtime: &runtime.Runtime{Store: mem}}

	messageID, runID, err := service.DeliverManagementMessageToLeader(ctx, "conv-company", "run-assistant", domain.AgentConfig{ID: "executive_assistant", Name: "林知夏"}, "project", "dev", "同步一下进度", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if messageID == "" || runID == "" {
		t.Fatalf("messageID=%s runID=%s", messageID, runID)
	}
	messages, err := mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].AgentID != "main" {
		t.Fatalf("messages = %#v", messages)
	}
}

func TestDeliverManagementMessageToLeaderPrecreatesRunForSQLiteEvents(t *testing.T) {
	ctx := context.Background()
	sqliteStore, err := store.NewSQLiteStoreWithConfig(filepath.Join(t.TempDir(), "state.db"), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = sqliteStore.Close()
	})
	bus := events.NewMemoryBus()
	conversation := seedGatewayConversationInStore(t, ctx, sqliteStore)
	service := &Service{Store: sqliteStore, Events: bus, Inbox: runtime.NewMemoryAgentInbox(), Runtime: &runtime.Runtime{Store: sqliteStore}}

	messageID, runID, err := service.DeliverManagementMessageToLeader(ctx, "conv-company", "run-assistant", domain.AgentConfig{ID: "executive_assistant", Name: "林知夏"}, "/tmp/project", "开发团队", "请汇报团队人员组成", map[string]any{"need_reply": true}, "")
	if err != nil {
		t.Fatal(err)
	}
	if messageID == "" || runID == "" {
		t.Fatalf("messageID=%s runID=%s", messageID, runID)
	}
	run, err := sqliteStore.GetRun(ctx, runID)
	if err != nil {
		t.Fatal(err)
	}
	if run.ConversationID != conversation.ID || run.AgentID != "main" || run.UserMessageID != messageID {
		t.Fatalf("run = %#v", run)
	}
	events, err := sqliteStore.ListRunEvents(ctx, runID)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Type != domain.EventAgentMessageDelivered {
		t.Fatalf("events = %#v", events)
	}
}

func TestDeliverManagementMessageToAssistantCrossesConversation(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	seedGatewayConversation(t, ctx, mem)
	company := seedAssistantConversation(t, ctx, mem)
	service := &Service{Store: mem, Events: bus, Inbox: runtime.NewMemoryAgentInbox(), Runtime: &runtime.Runtime{Store: mem}}

	messageID, runID, err := service.DeliverManagementMessageToAssistant(ctx, "conv-1", "run-main", domain.AgentConfig{ID: "main", Name: "Main"}, "需要董事长确认方案", map[string]any{"need_reply": true}, "")
	if err != nil {
		t.Fatal(err)
	}
	if messageID == "" || runID == "" {
		t.Fatalf("messageID=%s runID=%s", messageID, runID)
	}
	messages, err := mem.ListMessages(ctx, company.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].AgentID != "assistant-1" {
		t.Fatalf("messages = %#v", messages)
	}
	events := bus.Events()
	if len(events) != 1 || events[0].ConversationID != company.ID {
		t.Fatalf("events = %#v", events)
	}
	payload, ok := events[0].Payload.(map[string]any)
	if !ok || payload["scope"] != "management" || payload["toAgentId"] != "assistant-1" {
		t.Fatalf("payload = %#v", events[0].Payload)
	}
}

func TestDeliverCompanyMessageToEmployeeAllowsLeaderToLeader(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	source := seedEmployeeRoutedConversation(t, ctx, mem, "conv-a", "dev-a", "开发一组", "main-a", "emp-leader-a", true)
	target := seedEmployeeRoutedConversation(t, ctx, mem, "conv-b", "dev-b", "开发二组", "main-b", "emp-leader-b", true)
	service := &Service{Store: mem, Events: bus, Inbox: runtime.NewMemoryAgentInbox(), Runtime: &runtime.Runtime{Store: mem}}

	messageID, runID, err := service.DeliverCompanyMessageToEmployee(ctx, source.ID, "run-main-a", domain.AgentConfig{ID: "main-a", Name: "一组负责人"}, "emp-leader-b", "团队负责人", "同步一下接口风险", map[string]any{"need_reply": true}, "")
	if err != nil {
		t.Fatal(err)
	}
	if messageID == "" || runID == "" {
		t.Fatalf("messageID=%s runID=%s", messageID, runID)
	}
	messages, err := mem.ListMessages(ctx, target.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].AgentID != "main-b" {
		t.Fatalf("messages = %#v", messages)
	}
	events := bus.Events()
	if len(events) != 1 {
		t.Fatalf("events = %#v", events)
	}
	payload, ok := events[0].Payload.(map[string]any)
	if !ok || payload["scope"] != "management" || payload["toAgentId"] != "main-b" {
		t.Fatalf("payload = %#v", events[0].Payload)
	}
	metadata, ok := payload["metadata"].(map[string]any)
	if !ok || metadata["company_channel"] != true || metadata["source_employee_id"] != "emp-leader-a" || metadata["target_employee_id"] != "emp-leader-b" {
		t.Fatalf("metadata = %#v", payload["metadata"])
	}
}

func TestDeliverCompanyMessageToEmployeeBlocksEmployeeCrossTeam(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	source := seedEmployeeRoutedConversation(t, ctx, mem, "conv-a", "dev-a", "开发一组", "worker-a", "emp-worker-a", false)
	seedEmployeeRoutedConversation(t, ctx, mem, "conv-b", "dev-b", "开发二组", "main-b", "emp-leader-b", true)
	service := &Service{Store: mem, Inbox: runtime.NewMemoryAgentInbox(), Runtime: &runtime.Runtime{Store: mem}}

	_, _, err := service.DeliverCompanyMessageToEmployee(ctx, source.ID, "run-worker-a", domain.AgentConfig{ID: "worker-a", Name: "一组员工"}, "emp-leader-b", "团队负责人", "我想直接找你", nil, "")
	if err == nil {
		t.Fatal("expected cross-team permission error")
	}
}

func TestDeliverCompanyMessageToEmployeeRejectsMismatchedName(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	source := seedEmployeeRoutedConversation(t, ctx, mem, "conv-a", "dev-a", "开发一组", "main-a", "emp-leader-a", true)
	seedEmployeeRoutedConversation(t, ctx, mem, "conv-b", "dev-b", "开发二组", "main-b", "emp-leader-b", true)
	service := &Service{Store: mem, Inbox: runtime.NewMemoryAgentInbox(), Runtime: &runtime.Runtime{Store: mem}}

	_, _, err := service.DeliverCompanyMessageToEmployee(ctx, source.ID, "run-main-a", domain.AgentConfig{ID: "main-a", Name: "一组负责人"}, "emp-leader-b", "张三", "同步一下接口风险", nil, "")
	if err == nil {
		t.Fatal("expected employee name mismatch error")
	}
}

func seedGatewayConversation(t *testing.T, ctx context.Context, mem *store.MemoryStore) domain.Conversation {
	t.Helper()
	return seedGatewayConversationInStore(t, ctx, mem)
}

func seedEmployeeRoutedConversation(t *testing.T, ctx context.Context, mem *store.MemoryStore, conversationID domain.ID, teamID string, teamName string, participantID string, employeeID domain.ID, leader bool) domain.Conversation {
	t.Helper()
	now := time.Now().UTC()
	role := domain.EmployeeRoleEmployee
	title := "员工"
	if leader {
		role = domain.EmployeeRoleTeamLeader
		title = "团队负责人"
	}
	conversation := domain.Conversation{
		ID:       conversationID,
		Kind:     domain.ConversationKindTeam,
		Title:    teamName,
		ThreadID: domain.ID("thread-" + string(conversationID)),
		Team: domain.ConversationTeam{
			ID:               teamID,
			Name:             teamName,
			DefaultAgentType: "main",
			AgentTypes:       []domain.TeamAgentConfig{{Type: "main"}},
		},
		Participants: []domain.ConversationAgent{{
			ID:         participantID,
			EmployeeID: string(employeeID),
			Type:       "main",
			Name:       title,
			IsLeader:   leader,
			JoinedAt:   now,
		}},
		WorkspacePath: "/tmp/" + teamID,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := mem.CreateEmployee(ctx, domain.Employee{
		ID:             employeeID,
		AgentType:      "main",
		ParticipantID:  participantID,
		ConversationID: conversation.ID,
		WorkspacePath:  conversation.WorkspacePath,
		TeamID:         teamID,
		TeamName:       teamName,
		Name:           title,
		Title:          title,
		Role:           role,
		Status:         domain.EmployeeStatusActive,
		CreatedAt:      now,
		UpdatedAt:      now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	return conversation
}

func seedGatewayConversationInStore(t *testing.T, ctx context.Context, conversationStore store.Store) domain.Conversation {
	t.Helper()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:       "conv-1",
		Kind:     domain.ConversationKindTeam,
		Title:    "测试会话",
		ThreadID: "thread-1",
		Team: domain.ConversationTeam{
			ID:               "dev",
			Name:             "开发团队",
			DefaultAgentType: "main",
			AgentTypes:       []domain.TeamAgentConfig{{Type: "main"}, {Type: "explorer"}},
		},
		Participants: []domain.ConversationAgent{
			{ID: "main", Type: "main", Name: "Main", IsLeader: true, JoinedAt: now},
			{ID: "explorer-1", Type: "explorer", Name: "Explorer", JoinedAt: now},
		},
		WorkspacePath: "/tmp/project",
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := conversationStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	return conversation
}

func seedAssistantConversation(t *testing.T, ctx context.Context, mem *store.MemoryStore) domain.Conversation {
	t.Helper()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:       "conv-company",
		Kind:     domain.ConversationKindCompany,
		Title:    "董事长办公室",
		ThreadID: "thread-company",
		Participants: []domain.ConversationAgent{
			{ID: "assistant-1", Type: "executive_assistant", Name: "林知夏", JoinedAt: now},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	return conversation
}
