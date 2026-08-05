package domain

import "time"

// SocialGroupMessage 是仅保存在本机的在线好友群消息。
type SocialGroupMessage struct {
	ID                string                 `json:"id"`
	AccountUserID     string                 `json:"-"`
	GroupID           string                 `json:"group_id"`
	SenderKind        string                 `json:"sender_kind"`
	SenderID          string                 `json:"sender_id"`
	SenderOwnerUserID string                 `json:"sender_owner_user_id,omitempty"`
	SenderName        string                 `json:"sender_name"`
	TargetAgentID     string                 `json:"-"`
	Direction         FriendMessageDirection `json:"direction"`
	Content           string                 `json:"content"`
	Attachments       []SocialAttachment     `json:"attachments"`
	Status            FriendMessageStatus    `json:"status"`
	CreatedAt         time.Time              `json:"created_at"`
	UpdatedAt         time.Time              `json:"updated_at"`
}
