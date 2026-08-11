package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"nocode_go/internal/domain"
)

func isSQLiteConstraintError(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "constraint")
}

// CreateMailboxMessage 原子保存一条正文和所有目标 Agent 的 receipt。
func (s *SQLiteStore) CreateMailboxMessage(ctx context.Context, message domain.MailboxMessage, recipientAgentIDs []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	message = normalizeMailboxMessage(message)
	recipients := normalizeMailboxRecipients(recipientAgentIDs)
	if message.ConversationID == "" || len(message.Content) == 0 || len(recipients) == 0 {
		return ErrNotFound
	}
	if _, err := s.GetConversation(ctx, message.ConversationID); err != nil {
		return err
	}
	value, err := json.Marshal(message)
	if err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO mailbox_messages(id, source_message_id, conversation_id, group_id, scope, value_json, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		message.ID, message.SourceMessageID, message.ConversationID, message.GroupID, message.Scope, value, timeString(message.CreatedAt)); err != nil {
		if isSQLiteConstraintError(err) {
			return ErrAlreadyExists
		}
		return err
	}
	for _, agentID := range recipients {
		if _, err := tx.ExecContext(ctx, `INSERT INTO mailbox_receipts(message_id, conversation_id, agent_id, state, claim_id, claimed_at, read_at) VALUES (?, ?, ?, ?, '', '', '')`,
			message.ID, message.ConversationID, agentID, domain.MailboxReceiptUnread); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ClaimMailboxMessages 读取显式消息，或领取当前 Agent 的全部未读消息。
func (s *SQLiteStore) ClaimMailboxMessages(ctx context.Context, conversationID domain.ID, agentID string, messageIDs []domain.ID, now time.Time) (domain.MailboxReadBatch, error) {
	if err := ctx.Err(); err != nil {
		return domain.MailboxReadBatch{}, err
	}
	if _, err := s.GetConversation(ctx, conversationID); err != nil {
		return domain.MailboxReadBatch{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return domain.MailboxReadBatch{}, err
	}
	defer tx.Rollback()
	now = now.UTC()
	cutoff := now.Add(-mailboxClaimTimeout)
	if _, err := tx.ExecContext(ctx, `UPDATE mailbox_receipts SET state = ?, claim_id = '', claimed_at = '' WHERE conversation_id = ? AND agent_id = ? AND state = ? AND claimed_at <> '' AND claimed_at <= ?`,
		domain.MailboxReceiptUnread, conversationID, agentID, domain.MailboxReceiptClaimed, timeString(cutoff)); err != nil {
		return domain.MailboxReadBatch{}, err
	}
	claimID := domain.NewID("mail-claim")
	messages := make([]domain.MailboxMessage, 0)
	claimed := 0
	if len(messageIDs) == 0 {
		rows, err := tx.QueryContext(ctx, `SELECT m.id, m.value_json FROM mailbox_receipts r JOIN mailbox_messages m ON m.id = r.message_id WHERE r.conversation_id = ? AND r.agent_id = ? AND r.state = ? ORDER BY m.created_at, m.id`,
			conversationID, agentID, domain.MailboxReceiptUnread)
		if err != nil {
			return domain.MailboxReadBatch{}, err
		}
		ids := make([]domain.ID, 0)
		for rows.Next() {
			var id domain.ID
			var value string
			if err := rows.Scan(&id, &value); err != nil {
				rows.Close()
				return domain.MailboxReadBatch{}, err
			}
			var message domain.MailboxMessage
			if err := json.Unmarshal([]byte(value), &message); err != nil {
				rows.Close()
				return domain.MailboxReadBatch{}, err
			}
			ids = append(ids, id)
			messages = append(messages, message)
		}
		if err := rows.Close(); err != nil {
			return domain.MailboxReadBatch{}, err
		}
		for _, id := range ids {
			result, err := tx.ExecContext(ctx, `UPDATE mailbox_receipts SET state = ?, claim_id = ?, claimed_at = ? WHERE message_id = ? AND agent_id = ? AND state = ?`,
				domain.MailboxReceiptClaimed, claimID, timeString(now), id, agentID, domain.MailboxReceiptUnread)
			if err != nil {
				return domain.MailboxReadBatch{}, err
			}
			count, _ := result.RowsAffected()
			claimed += int(count)
		}
	} else {
		for _, messageID := range messageIDs {
			var state domain.MailboxReceiptState
			var value string
			err := tx.QueryRowContext(ctx, `SELECT r.state, m.value_json FROM mailbox_receipts r JOIN mailbox_messages m ON m.id = r.message_id WHERE r.message_id = ? AND r.conversation_id = ? AND r.agent_id = ?`,
				messageID, conversationID, agentID).Scan(&state, &value)
			if err != nil {
				if err == sql.ErrNoRows {
					continue
				}
				return domain.MailboxReadBatch{}, err
			}
			var message domain.MailboxMessage
			if err := json.Unmarshal([]byte(value), &message); err != nil {
				return domain.MailboxReadBatch{}, err
			}
			messages = append(messages, message)
			if state == domain.MailboxReceiptUnread {
				result, err := tx.ExecContext(ctx, `UPDATE mailbox_receipts SET state = ?, claim_id = ?, claimed_at = ? WHERE message_id = ? AND agent_id = ? AND state = ?`,
					domain.MailboxReceiptClaimed, claimID, timeString(now), messageID, agentID, domain.MailboxReceiptUnread)
				if err != nil {
					return domain.MailboxReadBatch{}, err
				}
				count, _ := result.RowsAffected()
				claimed += int(count)
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return domain.MailboxReadBatch{}, err
	}
	if claimed == 0 {
		claimID = ""
	}
	return domain.MailboxReadBatch{ClaimID: claimID, Messages: messages}, nil
}

// FinalizeMailboxReadClaim 把领取的 receipt 标记为已读。
func (s *SQLiteStore) FinalizeMailboxReadClaim(ctx context.Context, claimID domain.ID, readAt time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if claimID == "" {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `UPDATE mailbox_receipts SET state = ?, claim_id = '', claimed_at = '', read_at = ? WHERE state = ? AND claim_id = ?`,
		domain.MailboxReceiptRead, timeString(readAt.UTC()), domain.MailboxReceiptClaimed, claimID)
	return err
}

// ReleaseMailboxReadClaim 把未完成的领取恢复为未读。
func (s *SQLiteStore) ReleaseMailboxReadClaim(ctx context.Context, claimID domain.ID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if claimID == "" {
		return nil
	}
	_, err := s.db.ExecContext(ctx, `UPDATE mailbox_receipts SET state = ?, claim_id = '', claimed_at = '' WHERE state = ? AND claim_id = ?`,
		domain.MailboxReceiptUnread, domain.MailboxReceiptClaimed, claimID)
	return err
}
