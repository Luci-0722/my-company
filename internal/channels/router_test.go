package channels

import (
	"context"
	"errors"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/gateway"
	"nocode_go/internal/llm"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

func TestRouterRoutesInboundMessageToConversationAndRun(t *testing.T) {
	memStore := store.NewMemoryStore()
	seedChannelTeam(t, memStore)
	router := newRouterWithRuntime(memStore, testRuntime(memStore))
	message := ChannelMessage{
		Source: ChannelSource{
			ChannelID:         "weixin",
			Label:             "微信机器人",
			ExternalChatID:    "chat-1",
			ExternalMessageID: "msg-external-1",
			SenderID:          "chat-1",
		},
		Text:         "你好",
		ContextToken: "ctx-1",
	}

	result, err := router.RouteMessage(t.Context(), message, ".")
	if err != nil {
		t.Fatal(err)
	}
	if result.Kind != "routed" || result.ConversationID == "" || result.MessageID == "" || result.RunID == "" {
		t.Fatalf("result = %#v", result)
	}

	conversation, err := memStore.GetConversation(t.Context(), result.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	if conversation.Title != "微信机器人 DM" || !conversationHasLeaderType(conversation, "001") || conversation.WorkspacePath == "" {
		t.Fatalf("conversation = %#v", conversation)
	}
	messages, err := memStore.ListMessages(t.Context(), result.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) == 0 || messages[0].Content[0].Text != "你好" {
		t.Fatalf("messages = %#v", messages)
	}
	settings, err := memStore.GetSettings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	binding, ok := GetBinding(settings.Channels, "weixin", "chat-1")
	if !ok || binding.ConversationID != result.ConversationID {
		t.Fatalf("binding = %#v ok=%v", binding, ok)
	}
	if binding.ContextToken != "ctx-1" {
		t.Fatalf("binding context token = %q", binding.ContextToken)
	}
	if len(settings.Channels.SeenMessages) != 1 {
		t.Fatalf("seen messages = %#v", settings.Channels.SeenMessages)
	}

	run := waitForRun(t, memStore, result.RunID)
	if run.ConversationID != result.ConversationID || run.TurnID != domain.ID("turn-"+string(result.MessageID)) {
		t.Fatalf("run = %#v", run)
	}
}

func TestRouterRoutesNewChatToDefaultAssistant(t *testing.T) {
	memStore := store.NewMemoryStore()
	settings, err := memStore.GetSettings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	settings.Agents.Items = []domain.AgentConfig{{ID: "001", Name: "董事长助理", Enabled: true}}
	if err := memStore.SaveSettings(t.Context(), settings); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	assistantConversation := domain.Conversation{
		ID:              "conv-company",
		Kind:            domain.ConversationKindCompany,
		Title:           "董事长办公室",
		ThreadID:        "thread-company",
		WorkspacePath:   "/tmp/company",
		ReasoningEffort: "low",
		Team: domain.ConversationTeam{
			TemplateID:      "company",
			Name:            "公司",
			LeaderAgentType: "001",
		},
		Participants: []domain.ConversationAgent{{
			ID:       "001",
			Type:     "001",
			Name:     "董事长助理",
			Title:    "董事长助理",
			IsLeader: true,
			JoinedAt: now,
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := memStore.CreateConversation(t.Context(), assistantConversation); err != nil {
		t.Fatal(err)
	}
	router := newRouterWithRuntime(memStore, testRuntime(memStore))
	message := ChannelMessage{
		Source: ChannelSource{
			ChannelID:         "weixin",
			Label:             "微信机器人",
			ExternalChatID:    "chat-1",
			ExternalMessageID: "msg-external-1",
			SenderID:          "chat-1",
		},
		Text:         "找助理",
		ContextToken: "ctx-1",
	}

	result, err := router.RouteMessage(t.Context(), message, ".")
	if err != nil {
		t.Fatal(err)
	}
	if result.ConversationID != assistantConversation.ID {
		t.Fatalf("conversation id = %s", result.ConversationID)
	}
	conversations, err := memStore.ListConversations(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(conversations) != 1 {
		t.Fatalf("conversations = %#v", conversations)
	}
	messages, err := memStore.ListMessages(t.Context(), assistantConversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].AgentID != "001" || messages[0].Content[0].Text != "找助理" {
		t.Fatalf("messages = %#v", messages)
	}
	settings, err = memStore.GetSettings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	binding, ok := GetBinding(settings.Channels, "weixin", "chat-1")
	if !ok || binding.ConversationID != assistantConversation.ID || binding.AgentID != "001" {
		t.Fatalf("binding = %#v ok=%v", binding, ok)
	}
	run := waitForRun(t, memStore, result.RunID)
	if run.ConversationID != assistantConversation.ID || run.AgentID != "001" || run.TurnID != domain.ID("turn-"+string(result.MessageID)) {
		t.Fatalf("run = %#v", run)
	}
}

func TestChannelAndMobileDeliveryShareSecretaryReservation(t *testing.T) {
	memStore := store.NewMemoryStore()
	settings, err := memStore.GetSettings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	settings.Agents.Items = []domain.AgentConfig{{ID: "001", Name: "董事长助理", Enabled: true}}
	if err := memStore.SaveSettings(t.Context(), settings); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID: "conv-company-shared", Kind: domain.ConversationKindCompany, Title: "董事长办公室",
		Participants: []domain.ConversationAgent{{ID: "001", Type: "001", Name: "董事长助理", JoinedAt: now}},
		CreatedAt:    now, UpdatedAt: now,
	}
	if err := memStore.CreateConversation(t.Context(), conversation); err != nil {
		t.Fatal(err)
	}
	sharedGateway := newTestMessageGateway(memStore, testRuntime(memStore))
	sharedGateway.StartRun = func(domain.ID, runtime.RunInput) {}
	router := NewRouter(memStore, sharedGateway)
	channelMessage := ChannelMessage{
		Source: ChannelSource{
			ChannelID: "weixin", Label: "微信机器人", ExternalChatID: "chat-shared",
			ExternalMessageID: "external-shared", SenderID: "chat-shared",
		},
		Text: "微信提交",
	}
	if _, err := router.RouteMessage(t.Context(), channelMessage, "."); err != nil {
		t.Fatal(err)
	}

	_, err = sharedGateway.DeliverUserMessageWhenIdle(
		t.Context(), conversation.ID, "001",
		[]domain.ContentBlock{{Type: domain.ContentText, Text: "手机提交"}}, "", "",
	)
	if !errors.Is(err, gateway.ErrAgentBusy) {
		t.Fatalf("mobile err = %v, want ErrAgentBusy", err)
	}
}

func TestRouterSkipsDuplicateInboundMessage(t *testing.T) {
	memStore := store.NewMemoryStore()
	seedChannelTeam(t, memStore)
	router := newRouterWithRuntime(memStore, testRuntime(memStore))
	message := ChannelMessage{
		Source: ChannelSource{
			ChannelID:         "weixin",
			Label:             "微信机器人",
			ExternalChatID:    "chat-1",
			ExternalMessageID: "msg-external-1",
			SenderID:          "chat-1",
		},
		Text:         "你好",
		ContextToken: "ctx-1",
	}
	first, err := router.RouteMessage(t.Context(), message, ".")
	if err != nil {
		t.Fatal(err)
	}
	second, err := router.RouteMessage(t.Context(), message, ".")
	if err != nil {
		t.Fatal(err)
	}
	if second.Kind != "skipped" || second.Reason != "duplicate" {
		t.Fatalf("second = %#v", second)
	}
	messages, err := memStore.ListMessages(t.Context(), first.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 {
		t.Fatalf("messages = %#v", messages)
	}
}

func TestRouterReusesExistingBinding(t *testing.T) {
	memStore := store.NewMemoryStore()
	seedChannelTeam(t, memStore)
	router := newRouterWithRuntime(memStore, testRuntime(memStore))
	first := ChannelMessage{
		Source: ChannelSource{
			ChannelID:         "weixin",
			Label:             "微信机器人",
			ExternalChatID:    "chat-1",
			ExternalMessageID: "msg-external-1",
			SenderID:          "chat-1",
		},
		Text:         "第一条",
		ContextToken: "ctx-1",
	}
	second := first
	second.Source.ExternalMessageID = "msg-external-2"
	second.Text = "第二条"

	firstResult, err := router.RouteMessage(t.Context(), first, ".")
	if err != nil {
		t.Fatal(err)
	}
	secondResult, err := router.RouteMessage(t.Context(), second, ".")
	if err != nil {
		t.Fatal(err)
	}
	if firstResult.ConversationID != secondResult.ConversationID {
		t.Fatalf("conversation ids differ: %s %s", firstResult.ConversationID, secondResult.ConversationID)
	}
	messages := waitForMessageText(t, memStore, firstResult.ConversationID, "第二条")
	if !containsMessageText(messages, "第二条") {
		t.Fatalf("messages = %#v", messages)
	}
}

func TestRouterRebindsMissingConversation(t *testing.T) {
	memStore := store.NewMemoryStore()
	settings := domain.DefaultSettings()
	settings.Agents.Items = []domain.AgentConfig{{ID: "001", Name: "负责人", Enabled: true}}
	settings.Teams.DefaultTeamTemplateID = "team"
	settings.Teams.Items = []domain.TeamConfig{{
		ID:              "team",
		Name:            "测试团队",
		Enabled:         true,
		LeaderAgentType: "001",
		AgentTypes:      []domain.TeamAgentConfig{{Type: "001", AutoJoin: true}},
	}}
	settings.Channels, _ = BindConversation(settings.Channels, "weixin", "chat-1", "conv-missing", "/tmp/missing")
	if err := memStore.SaveSettings(t.Context(), settings); err != nil {
		t.Fatal(err)
	}
	router := newRouterWithRuntime(memStore, testRuntime(memStore))
	message := ChannelMessage{
		Source: ChannelSource{
			ChannelID:         "weixin",
			Label:             "微信机器人",
			ExternalChatID:    "chat-1",
			ExternalMessageID: "msg-external-1",
			SenderID:          "chat-1",
		},
		Text:         "重新绑定",
		ContextToken: "ctx-1",
	}

	result, err := router.RouteMessage(t.Context(), message, ".")
	if err != nil {
		t.Fatal(err)
	}
	if result.ConversationID == "" || result.ConversationID == "conv-missing" {
		t.Fatalf("result = %#v", result)
	}
	if _, err := memStore.GetConversation(t.Context(), result.ConversationID); err != nil {
		t.Fatal(err)
	}
	messages, err := memStore.ListMessages(t.Context(), result.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].Content[0].Text != "重新绑定" {
		t.Fatalf("messages = %#v", messages)
	}
	nextSettings, err := memStore.GetSettings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	binding, ok := GetBinding(nextSettings.Channels, "weixin", "chat-1")
	if !ok || binding.ConversationID != result.ConversationID || binding.ContextToken != "ctx-1" {
		t.Fatalf("binding = %#v ok=%v", binding, ok)
	}
	if !IsSeen(nextSettings.Channels, "weixin", "msg-external-1") {
		t.Fatalf("seen messages = %#v", nextSettings.Channels.SeenMessages)
	}
}

func seedChannelTeam(t *testing.T, st store.Store) {
	t.Helper()
	settings, err := st.GetSettings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	settings.Agents.Items = []domain.AgentConfig{{ID: "001", Name: "负责人", Enabled: true}}
	settings.Teams.DefaultTeamTemplateID = "team"
	settings.Teams.Items = []domain.TeamConfig{{
		ID:              "team",
		Name:            "测试团队",
		Enabled:         true,
		LeaderAgentType: "001",
		AgentTypes:      []domain.TeamAgentConfig{{Type: "001", AutoJoin: true}},
	}}
	if err := st.SaveSettings(t.Context(), settings); err != nil {
		t.Fatal(err)
	}
}

func testRuntime(store store.Store) *runtime.Runtime {
	bus := events.NewMemoryBus()
	return &runtime.Runtime{
		LLM: llm.FakeClient{Chunks: []llm.Chunk{
			{Type: llm.ChunkText, Text: "ok"},
			{Type: llm.ChunkDone},
		}},
		Store:    store,
		Events:   bus,
		EventLog: store,
		Limits:   runtime.Limits{MaxIterations: 2, MaxToolCalls: 2},
	}
}

func newTestMessageGateway(st store.Store, rt *runtime.Runtime) *gateway.Service {
	inbox := runtime.NewMemoryAgentInbox()
	if rt != nil {
		rt.Inbox = inbox
	}
	return &gateway.Service{
		Store: st, Inbox: inbox, Runtime: rt,
	}
}

func newRouterWithRuntime(st store.Store, rt *runtime.Runtime) *Router {
	return NewRouter(st, newTestMessageGateway(st, rt))
}

func waitForRun(t *testing.T, store store.Store, runID domain.ID) domain.Run {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		run, err := store.GetRun(context.Background(), runID)
		if err == nil {
			return run
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("run %s was not created", runID)
	return domain.Run{}
}

func waitForMessageText(t *testing.T, st store.Store, conversationID domain.ID, text string) []domain.Message {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		messages, err := st.ListMessages(context.Background(), conversationID)
		if err != nil {
			t.Fatal(err)
		}
		if containsMessageText(messages, text) {
			return messages
		}
		time.Sleep(10 * time.Millisecond)
	}
	messages, _ := st.ListMessages(context.Background(), conversationID)
	t.Fatalf("messages = %#v, want text %q", messages, text)
	return nil
}

func containsMessageText(messages []domain.Message, text string) bool {
	for _, message := range messages {
		for _, block := range message.Content {
			if block.Text == text {
				return true
			}
		}
	}
	return false
}

func conversationHasLeaderType(conversation domain.Conversation, agentType string) bool {
	for _, participant := range conversation.Participants {
		if participant.Type == agentType && participant.IsLeader {
			return true
		}
	}
	return false
}
