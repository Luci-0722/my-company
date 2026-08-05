package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"nocode_go/internal/domain"
)

func (s *SQLiteStore) UpsertSocialAttachments(ctx context.Context, attachments []domain.SocialAttachment) error {
	if len(attachments) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, attachment := range attachments {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO social_attachments (
				id, account_user_id, message_id, message_kind, target_id, kind, name,
				media_type, size_bytes, sha256, local_path, status, expires_at, created_at, updated_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(account_user_id, id) DO UPDATE SET
				message_id = CASE WHEN excluded.message_id <> '' THEN excluded.message_id ELSE social_attachments.message_id END,
				message_kind = excluded.message_kind,
				target_id = excluded.target_id,
				kind = excluded.kind,
				name = excluded.name,
				media_type = excluded.media_type,
				size_bytes = excluded.size_bytes,
				sha256 = excluded.sha256,
				local_path = CASE WHEN excluded.local_path <> '' THEN excluded.local_path ELSE social_attachments.local_path END,
				status = CASE WHEN social_attachments.status = 'available' THEN social_attachments.status ELSE excluded.status END,
				expires_at = excluded.expires_at,
				updated_at = excluded.updated_at
		`, attachment.ID, attachment.AccountUserID, attachment.MessageID, attachment.MessageKind,
			attachment.TargetID, attachment.Kind, attachment.Name, attachment.MediaType,
			attachment.SizeBytes, attachment.SHA256, attachment.LocalPath, attachment.Status,
			timeString(attachment.ExpiresAt), timeString(attachment.CreatedAt), timeString(attachment.UpdatedAt))
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *SQLiteStore) BindSocialAttachments(ctx context.Context, accountUserID, messageKind, targetID, messageID string, attachmentIDs []string) ([]domain.SocialAttachment, error) {
	if len(attachmentIDs) == 0 {
		return []domain.SocialAttachment{}, nil
	}
	if len(attachmentIDs) > 6 {
		return nil, errors.New("一次最多发送 6 个附件")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	out := make([]domain.SocialAttachment, 0, len(attachmentIDs))
	seen := map[string]bool{}
	var total int64
	for _, id := range attachmentIDs {
		if seen[id] {
			return nil, errors.New("附件编号重复")
		}
		seen[id] = true
		attachment, err := scanLocalSocialAttachment(tx.QueryRowContext(ctx, `
			SELECT id, account_user_id, message_id, message_kind, target_id, kind, name,
				media_type, size_bytes, sha256, local_path, status, expires_at, created_at, updated_at
			FROM social_attachments WHERE account_user_id = ? AND id = ?
		`, accountUserID, id))
		if err != nil {
			return nil, errors.New("附件不存在或已经失效")
		}
		if attachment.TargetID != targetID || attachment.MessageKind != messageKind ||
			(attachment.MessageID != "" && attachment.MessageID != messageID) {
			return nil, errors.New("不能使用这个附件")
		}
		total += attachment.SizeBytes
		if total > 100<<20 {
			return nil, errors.New("单条消息附件合计不能超过 100MB")
		}
		if _, err := tx.ExecContext(ctx, `UPDATE social_attachments SET message_id = ?, updated_at = ? WHERE account_user_id = ? AND id = ?`,
			messageID, timeString(time.Now().UTC()), accountUserID, id); err != nil {
			return nil, err
		}
		attachment.MessageID = messageID
		attachment.ContentURL = "/api/social/attachments/" + attachment.ID + "/content"
		out = append(out, attachment)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *SQLiteStore) GetSocialAttachment(ctx context.Context, accountUserID, attachmentID string) (domain.SocialAttachment, error) {
	attachment, err := scanLocalSocialAttachment(s.db.QueryRowContext(ctx, `
		SELECT id, account_user_id, message_id, message_kind, target_id, kind, name,
			media_type, size_bytes, sha256, local_path, status, expires_at, created_at, updated_at
		FROM social_attachments WHERE account_user_id = ? AND id = ?
	`, accountUserID, attachmentID))
	if err == nil {
		attachment.ContentURL = "/api/social/attachments/" + attachment.ID + "/content"
	}
	return attachment, err
}

func (s *SQLiteStore) UpdateSocialAttachmentStatus(ctx context.Context, accountUserID, attachmentID string, status domain.SocialAttachmentStatus) error {
	result, err := s.db.ExecContext(ctx, `UPDATE social_attachments SET status = ?, updated_at = ? WHERE account_user_id = ? AND id = ?`,
		status, timeString(time.Now().UTC()), accountUserID, attachmentID)
	return sqliteRequireAffected(result, err)
}

func (s *SQLiteStore) ListPendingSocialAttachments(ctx context.Context, before time.Time) ([]domain.SocialAttachment, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, account_user_id, message_id, message_kind, target_id, kind, name,
			media_type, size_bytes, sha256, local_path, status, expires_at, created_at, updated_at
		FROM social_attachments WHERE kind = 'image' AND status <> ? AND expires_at > ? ORDER BY created_at, id
	`, domain.SocialAttachmentAvailable, timeString(before))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]domain.SocialAttachment, 0)
	for rows.Next() {
		item, err := scanLocalSocialAttachment(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *SQLiteStore) listSocialAttachmentsForMessage(ctx context.Context, accountUserID, messageKind, messageID string) ([]domain.SocialAttachment, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, account_user_id, message_id, message_kind, target_id, kind, name,
			media_type, size_bytes, sha256, local_path, status, expires_at, created_at, updated_at
		FROM social_attachments
		WHERE account_user_id = ? AND message_kind = ? AND message_id = ?
		ORDER BY created_at, id
	`, accountUserID, messageKind, messageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]domain.SocialAttachment, 0)
	for rows.Next() {
		item, err := scanLocalSocialAttachment(rows)
		if err != nil {
			return nil, err
		}
		item.ContentURL = "/api/social/attachments/" + item.ID + "/content"
		items = append(items, item)
	}
	return items, rows.Err()
}

type localSocialAttachmentScanner interface {
	Scan(dest ...any) error
}

func scanLocalSocialAttachment(scanner localSocialAttachmentScanner) (domain.SocialAttachment, error) {
	var attachment domain.SocialAttachment
	var expiresAt, createdAt, updatedAt string
	err := scanner.Scan(
		&attachment.ID, &attachment.AccountUserID, &attachment.MessageID, &attachment.MessageKind,
		&attachment.TargetID, &attachment.Kind, &attachment.Name, &attachment.MediaType,
		&attachment.SizeBytes, &attachment.SHA256, &attachment.LocalPath, &attachment.Status,
		&expiresAt, &createdAt, &updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.SocialAttachment{}, fmt.Errorf("附件不存在")
	}
	if err != nil {
		return domain.SocialAttachment{}, err
	}
	var parseErr error
	attachment.ExpiresAt, parseErr = time.Parse(time.RFC3339Nano, strings.TrimSpace(expiresAt))
	if parseErr != nil {
		return domain.SocialAttachment{}, parseErr
	}
	attachment.CreatedAt, parseErr = time.Parse(time.RFC3339Nano, strings.TrimSpace(createdAt))
	if parseErr != nil {
		return domain.SocialAttachment{}, parseErr
	}
	attachment.UpdatedAt, parseErr = time.Parse(time.RFC3339Nano, strings.TrimSpace(updatedAt))
	if parseErr != nil {
		return domain.SocialAttachment{}, parseErr
	}
	return attachment, nil
}
