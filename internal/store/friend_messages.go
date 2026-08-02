package store

import (
	"context"

	"nocode_go/internal/domain"
)

// FriendMessageStore 是好友消息的本机存储能力。
type FriendMessageStore interface {
	UpsertFriendMessage(ctx context.Context, message domain.FriendMessage) error
	UpdateFriendMessageStatus(ctx context.Context, messageID string, status domain.FriendMessageStatus) error
	ListFriendMessages(ctx context.Context, accountUserID, friendUserID string) ([]domain.FriendMessage, error)
}
