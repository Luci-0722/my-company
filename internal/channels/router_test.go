package channels

import (
	"context"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/llm"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

func TestRouterRoutesInboundMessageToConversationAndRun(t *testing.T) {
	memStore := store.NewMemoryStore()
	router := NewRouter(memStore, testRuntime(memStore))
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
	if conversation.Title != "微信机器人 DM" || len(conversation.Participants) != 1 || conversation.Participants[0].Type != "main" || !conversation.Participants[0].IsLeader || conversation.WorkspacePath == "" {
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
	if run.ConversationID != result.ConversationID || run.UserMessageID != result.MessageID {
		t.Fatalf("run = %#v", run)
	}
}

func TestRouterSkipsDuplicateInboundMessage(t *testing.T) {
	memStore := store.NewMemoryStore()
	router := NewRouter(memStore, testRuntime(memStore))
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
	router := NewRouter(memStore, testRuntime(memStore))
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
	messages, err := memStore.ListMessages(t.Context(), firstResult.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 2 || messages[1].Content[0].Text != "第二条" {
		t.Fatalf("messages = %#v", messages)
	}
}

func TestRouterRebindsMissingConversation(t *testing.T) {
	memStore := store.NewMemoryStore()
	settings := domain.DefaultSettings()
	settings.Channels, _ = BindConversation(settings.Channels, "weixin", "chat-1", "conv-missing", "/tmp/missing")
	if err := memStore.SaveSettings(t.Context(), settings); err != nil {
		t.Fatal(err)
	}
	router := NewRouter(memStore, testRuntime(memStore))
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
