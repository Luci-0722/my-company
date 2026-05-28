package channels

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func TestWeixinSendReply(t *testing.T) {
	var sawRequest bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawRequest = true
		if r.URL.Path != "/ilink/bot/sendmessage" || r.Method != http.MethodPost {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer token-1" {
			t.Fatalf("authorization = %q", got)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		msg := body["msg"].(map[string]any)
		if msg["to_user_id"] != "chat-1" || msg["context_token"] != "ctx-1" {
			t.Fatalf("msg = %#v", msg)
		}
		items := msg["item_list"].([]any)
		textItem := items[0].(map[string]any)["text_item"].(map[string]any)
		if textItem["text"] != "你好" {
			t.Fatalf("text item = %#v", textItem)
		}
		writeTestJSON(w, http.StatusOK, map[string]any{"errcode": 0})
	}))
	defer server.Close()

	client := WeixinClient{BaseURL: server.URL, HTTPClient: server.Client()}
	if err := client.SendReply(t.Context(), "token-1", "chat-1", "ctx-1", "你好"); err != nil {
		t.Fatal(err)
	}
	if !sawRequest {
		t.Fatal("sendmessage was not called")
	}
}

func TestOutboundHookDeliversBoundConversation(t *testing.T) {
	memStore := store.NewMemoryStore()
	settings, err := memStore.GetSettings(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	conversationID := domain.ID("conv-1")
	settings.Channels = ConnectWeixinWithClient(t.Context(), settings.Channels, "token-1", WeixinClient{})
	settings.Channels, _ = BindConversation(settings.Channels, "weixin", "chat-1", conversationID, ".")
	settings.Channels = SaveBindingContextToken(settings.Channels, "weixin", "chat-1", "ctx-1")
	if err := memStore.SaveSettings(t.Context(), settings); err != nil {
		t.Fatal(err)
	}

	var sawRequest bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawRequest = true
		writeTestJSON(w, http.StatusOK, map[string]any{"errcode": 0})
	}))
	defer server.Close()

	hook := NewOutboundHook(memStore, WeixinClient{BaseURL: server.URL, HTTPClient: server.Client()})
	if err := hook.DeliverAssistantMessage(t.Context(), conversationID, "msg-1", "hello"); err != nil {
		t.Fatal(err)
	}
	if !sawRequest {
		t.Fatal("expected outbound delivery")
	}
}
