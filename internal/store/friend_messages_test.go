package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"nocode_go/internal/domain"
)

func TestSQLiteFriendMessagesPersistAndRemainIdempotent(t *testing.T) {
	directory := t.TempDir()
	databasePath := filepath.Join(directory, "state.db")
	configPath := filepath.Join(directory, "config.yaml")
	sqliteStore, err := NewSQLiteStoreWithConfig(databasePath, configPath)
	if err != nil {
		t.Fatalf("创建 SQLite 失败: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	message := domain.FriendMessage{
		ID: "4db0b955-a145-468f-9239-c3747d09e989", AccountUserID: "account-a", FriendUserID: "friend-a",
		Direction: domain.FriendMessageIncoming, Content: "第一次收到", Status: domain.FriendMessageDelivered,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := sqliteStore.UpsertFriendMessage(context.Background(), message); err != nil {
		t.Fatalf("首次保存消息失败: %v", err)
	}
	if err := sqliteStore.UpsertFriendMessage(context.Background(), message); err != nil {
		t.Fatalf("重复事件应幂等: %v", err)
	}
	_ = sqliteStore.Close()

	reloaded, err := NewSQLiteStoreWithConfig(databasePath, configPath)
	if err != nil {
		t.Fatalf("重新打开 SQLite 失败: %v", err)
	}
	defer reloaded.Close()
	messages, err := reloaded.ListFriendMessages(context.Background(), "account-a", "friend-a")
	if err != nil {
		t.Fatalf("读取消息失败: %v", err)
	}
	if len(messages) != 1 || messages[0].Content != message.Content {
		t.Fatalf("重启后消息不正确: %#v", messages)
	}
	otherAccount, err := reloaded.ListFriendMessages(context.Background(), "account-b", "friend-a")
	if err != nil || len(otherAccount) != 0 {
		t.Fatalf("不同账号不应共享历史: %#v, %v", otherAccount, err)
	}
}

func TestSQLiteFriendMessageStatusTransition(t *testing.T) {
	directory := t.TempDir()
	sqliteStore, err := NewSQLiteStoreWithConfig(filepath.Join(directory, "state.db"), filepath.Join(directory, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer sqliteStore.Close()
	now := time.Now().UTC()
	message := domain.FriendMessage{
		ID: "d70d91f1-9734-4afb-b50d-f98ae68f3096", AccountUserID: "account", FriendUserID: "friend",
		Direction: domain.FriendMessageOutgoing, Content: "你好", Status: domain.FriendMessageSending,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := sqliteStore.UpsertFriendMessage(context.Background(), message); err != nil {
		t.Fatal(err)
	}
	if err := sqliteStore.UpdateFriendMessageStatus(context.Background(), message.ID, domain.FriendMessageQueued); err != nil {
		t.Fatal(err)
	}
	messages, err := sqliteStore.ListFriendMessages(context.Background(), "account", "friend")
	if err != nil || len(messages) != 1 || messages[0].Status != domain.FriendMessageQueued {
		t.Fatalf("状态转换失败: %#v, %v", messages, err)
	}
}
