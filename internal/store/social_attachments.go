package store

import (
	"context"
	"time"

	"nocode_go/internal/domain"
)

// SocialAttachmentStore 保存在线聊天附件元数据，附件正文由应用私有缓存管理。
type SocialAttachmentStore interface {
	UpsertSocialAttachments(ctx context.Context, attachments []domain.SocialAttachment) error
	BindSocialAttachments(ctx context.Context, accountUserID, messageKind, targetID, messageID string, attachmentIDs []string) ([]domain.SocialAttachment, error)
	GetSocialAttachment(ctx context.Context, accountUserID, attachmentID string) (domain.SocialAttachment, error)
	UpdateSocialAttachmentStatus(ctx context.Context, accountUserID, attachmentID string, status domain.SocialAttachmentStatus) error
	ListPendingSocialAttachments(ctx context.Context, before time.Time) ([]domain.SocialAttachment, error)
}
