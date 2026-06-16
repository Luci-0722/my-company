package channels

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"nocode_go/internal/domain"
)

func TestWeixinFetchUpdatesParsesTextMessages(t *testing.T) {
	var sawRequest bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawRequest = true
		if r.Method != http.MethodPost || r.URL.Path != "/ilink/bot/getupdates" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer token-1" {
			t.Fatalf("authorization = %q", got)
		}
		if got := r.Header.Get("AuthorizationType"); got != "ilink_bot_token" {
			t.Fatalf("authorization type = %q", got)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		if got := body["get_updates_buf"]; got != "cursor-1" {
			t.Fatalf("get_updates_buf = %#v", got)
		}
		writeTestJSON(w, http.StatusOK, map[string]any{
			"errcode":         0,
			"get_updates_buf": "cursor-2",
			"msgs": []map[string]any{
				{
					"from_user_id":  "user-1",
					"context_token": "ctx-1",
					"message_id":    "msg-1",
					"item_list": []map[string]any{{
						"type":      1,
						"text_item": map[string]any{"text": "  hello  "},
					}},
				},
				{
					"message_type":  2,
					"from_user_id":  "bot",
					"context_token": "ctx-bot",
					"item_list": []map[string]any{{
						"type":      1,
						"text_item": map[string]any{"text": "skip"},
					}},
				},
			},
		})
	}))
	defer server.Close()

	client := WeixinClient{BaseURL: server.URL, HTTPClient: server.Client()}
	updates, err := client.FetchUpdates(t.Context(), "token-1", "cursor-1")
	if err != nil {
		t.Fatal(err)
	}
	if !sawRequest {
		t.Fatal("server did not receive getupdates request")
	}
	if updates.SessionExpired || updates.Cursor != "cursor-2" {
		t.Fatalf("updates = %#v", updates)
	}
	if len(updates.Messages) != 1 {
		t.Fatalf("messages = %#v", updates.Messages)
	}
	message := updates.Messages[0]
	if message.Text != "hello" || message.ContextToken != "ctx-1" {
		t.Fatalf("message = %#v", message)
	}
	if message.Source.ChannelID != "weixin" || message.Source.ExternalChatID != "user-1" || message.Source.ExternalMessageID != "msg-1" {
		t.Fatalf("source = %#v", message.Source)
	}
}

func TestWeixinFetchUpdatesDetectsSessionExpired(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeTestJSON(w, http.StatusOK, map[string]any{"errcode": -14, "errmsg": "expired"})
	}))
	defer server.Close()

	client := WeixinClient{BaseURL: server.URL, HTTPClient: server.Client()}
	updates, err := client.FetchUpdates(t.Context(), "token-1", "cursor-1")
	if err != nil {
		t.Fatal(err)
	}
	if !updates.SessionExpired || updates.Cursor != "cursor-1" || len(updates.Messages) != 0 {
		t.Fatalf("updates = %#v", updates)
	}
}

func TestWeixinPollQRCodeStatusAcceptsScaned(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/ilink/bot/get_qrcode_status" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		writeTestJSON(w, http.StatusOK, map[string]any{"errcode": 0, "status": "scaned"})
	}))
	defer server.Close()

	client := WeixinClient{BaseURL: server.URL, HTTPClient: server.Client()}
	status := client.PollQRCodeStatus(t.Context(), "qr-payload")
	if status.Status != "scanned" {
		t.Fatalf("status = %#v", status)
	}
}

func TestConnectWeixinDoesNotReplaceConnectedTokenWithQRCode(t *testing.T) {
	var qrRequests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		qrRequests++
		writeTestJSON(w, http.StatusOK, map[string]any{
			"errcode":            0,
			"qrcode_img_content": "data:image/png;base64,AA==",
			"qrcode":             "qr-payload",
		})
	}))
	defer server.Close()

	settings := ConnectWeixinWithClient(t.Context(), domain.DefaultSettings().Channels, "token-1", WeixinClient{})
	next := ConnectWeixinWithClient(t.Context(), settings, "", WeixinClient{BaseURL: server.URL, HTTPClient: server.Client()})

	if qrRequests != 0 {
		t.Fatalf("qr requests = %d", qrRequests)
	}
	if token := WeixinBotToken(next); token != "token-1" {
		t.Fatalf("token = %q", token)
	}
	connection := PublicConnections(next)[0]
	if connection.Status != "connected" {
		t.Fatalf("connection = %#v", connection)
	}
}

func TestPollWeixinLoginKeepsConnectionWhenRequestCancelled(t *testing.T) {
	settings := domain.DefaultSettings().Channels
	settings = upsertConnection(settings, domain.ChannelConnection{
		ID:     weixinID,
		Status: "pending",
		Detail: "等待扫码确认。",
		Session: map[string]any{
			"qr_payload": "qr-payload",
		},
	})

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	next, status := PollWeixinLoginWithClient(ctx, settings, WeixinClient{})
	connection := PublicConnections(next)[0]
	if status["status"] != "cancelled" {
		t.Fatalf("status = %#v", status)
	}
	if connection.Status != "pending" || connection.Detail != "等待扫码确认。" {
		t.Fatalf("connection = %#v", connection)
	}
}

func TestParseWeixinUpdateMessagesFallbackMessageID(t *testing.T) {
	messages := ParseWeixinUpdateMessages(map[string]any{
		"msgs": []any{map[string]any{
			"from_user_id":   "user-1",
			"context_token":  "ctx-1",
			"create_time_ms": "123",
			"item_list": []any{map[string]any{
				"text_item": map[string]any{"text": "hi"},
			}},
		}},
	})
	if len(messages) != 1 {
		t.Fatalf("messages = %#v", messages)
	}
	if got := messages[0].Source.ExternalMessageID; got != "weixin-user-1-123" {
		t.Fatalf("external message id = %q", got)
	}
}

func TestSaveAndExpireWeixinUpdateCursor(t *testing.T) {
	settings := ConnectWeixinWithClient(t.Context(), domain.DefaultSettings().Channels, "token-1", WeixinClient{})
	settings = SaveWeixinUpdateCursor(settings, "cursor-2")
	if got := WeixinUpdateCursor(settings); got != "cursor-2" {
		t.Fatalf("cursor = %q", got)
	}
	if token := WeixinBotToken(settings); token != "token-1" {
		t.Fatalf("token = %q", token)
	}
	settings = ExpireWeixinSession(settings)
	connection := PublicConnections(settings)[0]
	if connection.Status != "disconnected" || !strings.Contains(connection.Detail, "失效") {
		t.Fatalf("connection = %#v", connection)
	}
}

func writeTestJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
