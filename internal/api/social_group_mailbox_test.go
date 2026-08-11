package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/cloudnode"
	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/permissions"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

func TestIncomingSocialGroupMessagePersistsUIAndMailboxBeforeCloudAck(t *testing.T) {
	ctx := context.Background()
	directory := t.TempDir()
	stateStore, err := store.NewSQLiteStoreWithConfig(filepath.Join(directory, "state.db"), filepath.Join(directory, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer stateStore.Close()
	bus := events.NewMemoryBus()
	server := NewServer(stateStore, bus, &runtime.Runtime{Store: stateStore, Events: bus}, permissions.NewInteractiveService())
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID: "conv-company", Kind: domain.ConversationKindCompany, Title: "董事长办公室",
		Participants: []domain.ConversationAgent{{
			ID: "assistant", EmployeeID: "emp-assistant", Name: "苏晚", Role: domain.EmployeeRoleExecutiveAssistant,
		}},
		CreatedAt: now, UpdatedAt: now,
	}
	if err := server.store.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	ackObserved := false
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/auth/register":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"user":{"id":"user-1"},"profile":{"display_name":"本公司董事长"},"tokens":{"access_token":"access","refresh_token":"refresh"}}}`))
		case "/v1/social-group-messages/message-1/ack":
			messageStore := server.store.(store.SocialGroupMessageStore)
			messages, err := messageStore.ListSocialGroupMessages(ctx, "user-1", "group-1")
			if err != nil || len(messages) != 1 {
				t.Errorf("ACK 前 UI 消息未落库：messages=%#v err=%v", messages, err)
			}
			batch, err := server.store.ClaimMailboxMessages(ctx, conversation.ID, "assistant", []domain.ID{"message-1"}, time.Now().UTC())
			if err != nil || len(batch.Messages) != 1 || batch.Messages[0].Content[0].Text != "离线群消息" {
				t.Errorf("ACK 前 Mailbox 未落库：batch=%#v err=%v", batch, err)
			}
			_ = server.store.ReleaseMailboxReadClaim(ctx, batch.ClaimID)
			ackObserved = true
			w.WriteHeader(http.StatusNoContent)
		case "/v1/social-groups/group-1":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"group":{"id":"group-1","name":"测试群","members":[{"profile":{"user_id":"user-1","display_name":"本公司董事长"}},{"profile":{"user_id":"user-2","display_name":"好友"}}],"secretaries":[{"owner_user_id":"user-1","secretary_id":"assistant","display_name":"苏晚","name":"苏晚","receive_messages":true,"wake_mode":"mention"}]}}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer remote.Close()
	manager := cloudnode.NewManager(filepath.Join(t.TempDir(), "cloud-node.json"), remote.URL)
	if _, err := manager.RegisterAccount(ctx, []byte(`{"email":"owner@example.com","password":"password"}`)); err != nil {
		t.Fatal(err)
	}
	server.SetCloudNodeManager(manager)
	event := []byte(`{"type":"social_group.message_incoming","data":{
		"id":"message-1","group_id":"group-1","group_name":"测试群","content":"离线群消息",
		"sender":{"kind":"human","user_id":"user-2","display_name":"好友"},
		"secretary_delivery":{"secretary_id":"assistant","receive":true,"wake":false,"delivery_mode":"queued"},
		"attachments":[],"created_at":"2026-08-11T10:00:00Z"
	}}`)
	if err := server.handleRemoteFriendEvent(event); err != nil {
		t.Fatal(err)
	}
	if !ackObserved {
		t.Fatal("本地持久化后没有 ACK 云端群消息")
	}
	batch, err := server.store.ClaimMailboxMessages(ctx, conversation.ID, "assistant", []domain.ID{"message-1"}, time.Now().UTC())
	if err != nil || len(batch.Messages) != 1 {
		t.Fatalf("mailbox batch=%#v err=%v", batch, err)
	}
	if batch.Messages[0].Scope != domain.MailboxScopeSocialGroup || batch.Messages[0].Sender.UserID != "user-2" || !strings.Contains(batch.Messages[0].Metadata["instruction"].(string), "social-group:group-1") {
		t.Fatalf("mailbox message = %#v", batch.Messages[0])
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		pending, err := server.inbox.HasPending(ctx, conversation.ID, "assistant", domain.AgentInboxModeQueued)
		if err != nil {
			t.Fatal(err)
		}
		if pending {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("未被点名的在线群消息没有进入被动 queued Inbox")
		}
		time.Sleep(10 * time.Millisecond)
	}
	runs, err := server.store.ListRunsByConversation(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 0 {
		t.Fatalf("未被点名的在线群消息不应启动 Run：%#v", runs)
	}
}
