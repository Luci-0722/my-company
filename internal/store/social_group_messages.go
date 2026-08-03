package store

import (
	"context"

	"nocode_go/internal/domain"
)

// SocialGroupMessageStore 是在线好友群消息的本机存储能力。
type SocialGroupMessageStore interface {
	UpsertSocialGroupMessage(ctx context.Context, message domain.SocialGroupMessage) error
	UpdateSocialGroupMessageStatus(ctx context.Context, messageID string, status domain.FriendMessageStatus) error
	ListSocialGroupMessages(ctx context.Context, accountUserID, groupID string) ([]domain.SocialGroupMessage, error)
	GetSocialGroupMessageForAgent(ctx context.Context, messageID, agentID string) (domain.SocialGroupMessage, error)
}
