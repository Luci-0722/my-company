package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"nocode_go/internal/domain"
)

func TestSQLiteSocialGroupMessagesPersistAndRestrictAgentRead(t *testing.T) {
	directory := t.TempDir()
	st, err := NewSQLiteStoreWithConfig(filepath.Join(directory, "state.db"), filepath.Join(directory, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now().UTC()
	message := domain.SocialGroupMessage{
		ID: "message-1", AccountUserID: "user-1", GroupID: "group-1",
		SenderKind: "human", SenderID: "user-2", SenderName: "许清禾", TargetAgentID: "secretary-1",
		Direction: domain.FriendMessageIncoming, Content: "大家好", Status: domain.FriendMessageDelivered,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := st.UpsertSocialGroupMessage(context.Background(), message); err != nil {
		t.Fatal(err)
	}
	items, err := st.ListSocialGroupMessages(context.Background(), "user-1", "group-1")
	if err != nil || len(items) != 1 || items[0].Content != "大家好" {
		t.Fatalf("群消息读取结果不正确: items=%+v err=%v", items, err)
	}
	if _, err := st.GetSocialGroupMessageForAgent(context.Background(), "message-1", "secretary-2"); err == nil {
		t.Fatal("其他 Agent 不应读取这条群消息")
	}
	if got, err := st.GetSocialGroupMessageForAgent(context.Background(), "message-1", "secretary-1"); err != nil || got.SenderName != "许清禾" {
		t.Fatalf("目标秘书应能读取群消息: got=%+v err=%v", got, err)
	}
	message.TargetAgentID = ""
	message.Status = domain.FriendMessageFailed
	if err := st.UpsertSocialGroupMessage(context.Background(), message); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetSocialGroupMessageForAgent(context.Background(), "message-1", "secretary-1"); err != nil {
		t.Fatalf("重复接收消息不应清除已绑定的秘书：%v", err)
	}
}
