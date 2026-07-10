package channels

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/llm"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

func TestPollerFetchOnceRoutesMessagesAndSavesCursor(t *testing.T) {
	memStore := store.NewMemoryStore()
	settings, err := memStore.GetSettings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	settings.Channels = ConnectWeixinWithClient(t.Context(), settings.Channels, "token-1", WeixinClient{})
	settings.Channels = SaveWeixinUpdateCursor(settings.Channels, "cursor-1")
	settings.Agents.Items = []domain.AgentConfig{{ID: "001", Name: "负责人", Enabled: true}}
	settings.Teams.DefaultTeamTemplateID = "team"
	settings.Teams.Items = []domain.TeamConfig{{
		ID:              "team",
		Name:            "测试团队",
		Enabled:         true,
		LeaderAgentType: "001",
		AgentTypes:      []domain.TeamAgentConfig{{Type: "001", AutoJoin: true}},
	}}
	if err := memStore.SaveSettings(t.Context(), settings); err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/ilink/bot/getupdates" {
			t.Fatalf("path = %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer token-1" {
			t.Fatalf("authorization = %q", got)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if got := body["get_updates_buf"]; got != "cursor-1" {
			t.Fatalf("cursor body = %#v", got)
		}
		writeTestJSON(w, http.StatusOK, map[string]any{
			"errcode":         0,
			"get_updates_buf": "cursor-2",
			"msgs": []map[string]any{{
				"from_user_id":  "chat-1",
				"context_token": "ctx-1",
				"message_id":    "external-1",
				"item_list": []map[string]any{{
					"type":      1,
					"text_item": map[string]any{"text": "hello"},
				}},
			}},
		})
	}))
	defer server.Close()

	router := newRouterWithRuntime(memStore, pollerTestRuntime(memStore))
	poller := NewWeixinPoller(memStore, router, WeixinClient{BaseURL: server.URL, HTTPClient: server.Client()})
	count, expired, err := poller.FetchOnce(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if expired || count != 1 {
		t.Fatalf("count=%d expired=%v", count, expired)
	}
	settings, err = memStore.GetSettings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got := WeixinUpdateCursor(settings.Channels); got != "cursor-2" {
		t.Fatalf("cursor = %q", got)
	}
	binding, ok := GetBinding(settings.Channels, "weixin", "chat-1")
	if !ok {
		t.Fatal("missing channel binding")
	}
	messages, err := memStore.ListMessages(t.Context(), binding.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].Content[0].Text != "hello" {
		t.Fatalf("messages = %#v", messages)
	}
}

func TestPollerCursorSaveDoesNotOverwriteConcurrentSettings(t *testing.T) {
	memStore := store.NewMemoryStore()
	settings, err := memStore.GetSettings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	settings.Channels = ConnectWeixinWithClient(t.Context(), settings.Channels, "token-1", WeixinClient{})
	settings.Agents.Items = []domain.AgentConfig{{ID: "001", Name: "负责人", Enabled: true}}
	settings.Teams.DefaultTeamTemplateID = "team"
	settings.Teams.Items = []domain.TeamConfig{{
		ID:              "team",
		Name:            "测试团队",
		Enabled:         true,
		LeaderAgentType: "001",
		AgentTypes:      []domain.TeamAgentConfig{{Type: "001", AutoJoin: true}},
	}}
	if err := memStore.SaveSettings(t.Context(), settings); err != nil {
		t.Fatal(err)
	}

	requestStarted := make(chan struct{})
	allowResponse := make(chan struct{})
	var once sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		once.Do(func() { close(requestStarted) })
		<-allowResponse
		writeTestJSON(w, http.StatusOK, map[string]any{"errcode": 0, "get_updates_buf": "cursor-2"})
	}))
	defer server.Close()

	poller := NewWeixinPoller(memStore, NewRouter(memStore, nil), WeixinClient{BaseURL: server.URL, HTTPClient: server.Client()})
	done := make(chan error, 1)
	go func() {
		_, _, err := poller.FetchOnce(t.Context())
		done <- err
	}()
	<-requestStarted
	settings, err = memStore.GetSettings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	settings.Teams.DefaultTeamTemplateID = "team"
	if err := memStore.SaveSettings(t.Context(), settings); err != nil {
		t.Fatal(err)
	}
	close(allowResponse)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	settings, err = memStore.GetSettings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if settings.Teams.DefaultTeamTemplateID != "team" {
		t.Fatalf("default team overwritten = %q", settings.Teams.DefaultTeamTemplateID)
	}
	if got := WeixinUpdateCursor(settings.Channels); got != "cursor-2" {
		t.Fatalf("cursor = %q", got)
	}
}

func TestPollerFetchOnceExpiresSession(t *testing.T) {
	memStore := store.NewMemoryStore()
	settings, err := memStore.GetSettings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	settings.Channels = ConnectWeixinWithClient(t.Context(), settings.Channels, "token-1", WeixinClient{})
	if err := memStore.SaveSettings(t.Context(), settings); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeTestJSON(w, http.StatusOK, map[string]any{"errcode": -14})
	}))
	defer server.Close()

	poller := NewWeixinPoller(memStore, NewRouter(memStore, nil), WeixinClient{BaseURL: server.URL, HTTPClient: server.Client()})
	count, expired, err := poller.FetchOnce(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 || !expired {
		t.Fatalf("count=%d expired=%v", count, expired)
	}
	settings, err = memStore.GetSettings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	connection := PublicConnections(settings.Channels)[0]
	if connection.Status != "disconnected" || !strings.Contains(connection.Detail, "失效") {
		t.Fatalf("connection = %#v", connection)
	}
}

func TestPollerStartStop(t *testing.T) {
	memStore := store.NewMemoryStore()
	settings, err := memStore.GetSettings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	settings.Channels = ConnectWeixinWithClient(t.Context(), settings.Channels, "token-1", WeixinClient{})
	if err := memStore.SaveSettings(t.Context(), settings); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeTestJSON(w, http.StatusOK, map[string]any{"errcode": 0, "get_updates_buf": "cursor"})
	}))
	defer server.Close()

	poller := NewWeixinPoller(
		memStore,
		NewRouter(memStore, nil),
		WeixinClient{BaseURL: server.URL, HTTPClient: server.Client()},
		WithPollerDelays(10*time.Millisecond, 10*time.Millisecond, 10*time.Millisecond),
	)
	if !poller.Start(t.Context()) {
		t.Fatal("poller did not start")
	}
	if !poller.Running() {
		t.Fatal("poller should be running")
	}
	poller.Stop()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if !poller.Running() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("poller did not stop")
}

func pollerTestRuntime(store store.Store) *runtime.Runtime {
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
