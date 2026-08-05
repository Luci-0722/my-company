package domain

import "time"

type SocialAttachmentStatus string

const (
	SocialAttachmentDownloading SocialAttachmentStatus = "downloading"
	SocialAttachmentRemote      SocialAttachmentStatus = "remote"
	SocialAttachmentAvailable   SocialAttachmentStatus = "available"
	SocialAttachmentFailed      SocialAttachmentStatus = "failed"
)

// SocialAttachment 是在线聊天附件在本机的元数据；正文保存在应用私有缓存中。
type SocialAttachment struct {
	ID            string                 `json:"id"`
	AccountUserID string                 `json:"-"`
	MessageID     string                 `json:"-"`
	MessageKind   string                 `json:"-"`
	TargetID      string                 `json:"-"`
	Kind          string                 `json:"kind"`
	Name          string                 `json:"name"`
	MediaType     string                 `json:"media_type"`
	SizeBytes     int64                  `json:"size_bytes"`
	SHA256        string                 `json:"sha256"`
	LocalPath     string                 `json:"-"`
	Status        SocialAttachmentStatus `json:"status"`
	ContentURL    string                 `json:"content_url,omitempty"`
	ExpiresAt     time.Time              `json:"expires_at"`
	CreatedAt     time.Time              `json:"created_at"`
	UpdatedAt     time.Time              `json:"updated_at"`
}
