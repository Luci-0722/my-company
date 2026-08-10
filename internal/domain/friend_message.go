package domain

import "time"

type FriendMessageDirection string
type FriendMessageStatus string

const (
	FriendMessageOutgoing FriendMessageDirection = "outgoing"
	FriendMessageIncoming FriendMessageDirection = "incoming"

	FriendMessageSending   FriendMessageStatus = "sending"
	FriendMessageQueued    FriendMessageStatus = "queued"
	FriendMessageDelivered FriendMessageStatus = "delivered"
	FriendMessageFailed    FriendMessageStatus = "failed"
)

// FriendMessage 是仅保存在本机的好友聊天记录。
type FriendMessage struct {
	ID            string                 `json:"id"`
	AccountUserID string                 `json:"-"`
	FriendUserID  string                 `json:"friend_user_id"`
	Direction     FriendMessageDirection `json:"direction"`
	Content       string                 `json:"content"`
	Attachments   []SocialAttachment     `json:"attachments"`
	Status        FriendMessageStatus    `json:"status"`
	CreatedAt     time.Time              `json:"created_at"`
	UpdatedAt     time.Time              `json:"updated_at"`
}
