package store

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"nocode_go/internal/domain"
)

func TestSQLiteSocialAttachmentsPersistAndBindToMessages(t *testing.T) {
	directory := t.TempDir()
	st, err := NewSQLiteStoreWithConfig(filepath.Join(directory, "state.db"), filepath.Join(directory, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now().UTC()
	attachment := domain.SocialAttachment{
		ID: "attachment-1", AccountUserID: "account", MessageKind: "friend", TargetID: "friend",
		Kind: "file", Name: "方案.zip", MediaType: "application/zip", SizeBytes: 42,
		SHA256: "abc", LocalPath: filepath.Join(directory, "private", "abc"), Status: domain.SocialAttachmentAvailable,
		ExpiresAt: now.Add(time.Hour), CreatedAt: now, UpdatedAt: now,
	}
	if err := st.UpsertSocialAttachments(context.Background(), []domain.SocialAttachment{attachment}); err != nil {
		t.Fatal(err)
	}
	bound, err := st.BindSocialAttachments(context.Background(), "account", "friend", "friend", "message-1", []string{attachment.ID})
	if err != nil || len(bound) != 1 || bound[0].LocalPath != attachment.LocalPath {
		t.Fatalf("绑定附件失败: %#v err=%v", bound, err)
	}
	if err := st.UpsertFriendMessage(context.Background(), domain.FriendMessage{
		ID: "message-1", AccountUserID: "account", FriendUserID: "friend", Direction: domain.FriendMessageOutgoing,
		Status: domain.FriendMessageDelivered, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	messages, err := st.ListFriendMessages(context.Background(), "account", "friend")
	if err != nil || len(messages) != 1 || len(messages[0].Attachments) != 1 {
		t.Fatalf("读取消息附件失败: %#v err=%v", messages, err)
	}
	loaded := messages[0].Attachments[0]
	if loaded.ContentURL == "" || loaded.LocalPath != attachment.LocalPath {
		t.Fatalf("附件内容地址或本机路径丢失: %#v", loaded)
	}
}

func TestSQLitePendingAttachmentsOnlyReturnsRemoteImages(t *testing.T) {
	st, err := NewSQLiteStoreWithConfig(filepath.Join(t.TempDir(), "state.db"), "")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Now().UTC()
	items := []domain.SocialAttachment{
		{ID: "image", AccountUserID: "account", Kind: "image", MessageKind: "group", Status: domain.SocialAttachmentDownloading, ExpiresAt: now.Add(time.Hour), CreatedAt: now, UpdatedAt: now},
		{ID: "file", AccountUserID: "account", Kind: "file", MessageKind: "group", Status: domain.SocialAttachmentRemote, ExpiresAt: now.Add(time.Hour), CreatedAt: now, UpdatedAt: now},
	}
	for index := range items {
		items[index].Name = items[index].ID
		items[index].MediaType = "application/octet-stream"
		items[index].SHA256 = "hash"
	}
	if err := st.UpsertSocialAttachments(context.Background(), items); err != nil {
		t.Fatal(err)
	}
	pending, err := st.ListPendingSocialAttachments(context.Background(), now)
	if err != nil || len(pending) != 1 || pending[0].ID != "image" {
		t.Fatalf("待下载附件范围错误: %#v err=%v", pending, err)
	}
}
