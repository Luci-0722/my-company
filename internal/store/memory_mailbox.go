package store

import (
	"context"
	"time"

	"nocode_go/internal/domain"
)

// CreateMailboxMessage 原子保存一条正文和所有目标 Agent 的 receipt。
func (s *MemoryStore) CreateMailboxMessage(ctx context.Context, message domain.MailboxMessage, recipientAgentIDs []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	message = normalizeMailboxMessage(message)
	recipients := normalizeMailboxRecipients(recipientAgentIDs)
	if message.ConversationID == "" || len(message.Content) == 0 || len(recipients) == 0 {
		return ErrNotFound
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.conversations[message.ConversationID]; !ok {
		return ErrNotFound
	}
	if _, ok := s.mailboxMessages[message.ID]; ok {
		return ErrAlreadyExists
	}
	s.mailboxMessages[message.ID] = message
	for _, agentID := range recipients {
		receipt := domain.MailboxReceipt{MessageID: message.ID, ConversationID: message.ConversationID, AgentID: agentID, State: domain.MailboxReceiptUnread}
		s.mailboxReceipts[mailboxReceiptKey(message.ID, agentID)] = receipt
	}
	return nil
}

// ClaimMailboxMessages 读取显式消息，或领取当前 Agent 的全部未读消息。
func (s *MemoryStore) ClaimMailboxMessages(ctx context.Context, conversationID domain.ID, agentID string, messageIDs []domain.ID, now time.Time) (domain.MailboxReadBatch, error) {
	if err := ctx.Err(); err != nil {
		return domain.MailboxReadBatch{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.conversations[conversationID]; !ok {
		return domain.MailboxReadBatch{}, ErrNotFound
	}
	now = now.UTC()
	claimID := domain.NewID("mail-claim")
	messages := make([]domain.MailboxMessage, 0)
	claimCount := 0
	if len(messageIDs) == 0 {
		for key, receipt := range s.mailboxReceipts {
			if receipt.ConversationID != conversationID || receipt.AgentID != agentID {
				continue
			}
			receipt = recoverStaleMailboxClaim(receipt, now)
			s.mailboxReceipts[key] = receipt
			if receipt.State != domain.MailboxReceiptUnread {
				continue
			}
			message, ok := s.mailboxMessages[receipt.MessageID]
			if !ok {
				continue
			}
			receipt.State = domain.MailboxReceiptClaimed
			receipt.ClaimID = claimID
			receipt.ClaimedAt = &now
			s.mailboxReceipts[key] = receipt
			messages = append(messages, message)
			claimCount++
		}
		sortMailboxMessages(messages)
	} else {
		for _, messageID := range messageIDs {
			key := mailboxReceiptKey(messageID, agentID)
			receipt, ok := s.mailboxReceipts[key]
			if !ok || receipt.ConversationID != conversationID {
				continue
			}
			receipt = recoverStaleMailboxClaim(receipt, now)
			s.mailboxReceipts[key] = receipt
			message, ok := s.mailboxMessages[messageID]
			if !ok {
				continue
			}
			messages = append(messages, message)
			if receipt.State == domain.MailboxReceiptUnread {
				receipt.State = domain.MailboxReceiptClaimed
				receipt.ClaimID = claimID
				receipt.ClaimedAt = &now
				s.mailboxReceipts[key] = receipt
				claimCount++
			}
		}
	}
	if claimCount == 0 {
		claimID = ""
	}
	return domain.MailboxReadBatch{ClaimID: claimID, Messages: messages}, nil
}

// FinalizeMailboxReadClaim 把领取的 receipt 标记为已读。
func (s *MemoryStore) FinalizeMailboxReadClaim(ctx context.Context, claimID domain.ID, readAt time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if claimID == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	readAt = readAt.UTC()
	for key, receipt := range s.mailboxReceipts {
		if receipt.State != domain.MailboxReceiptClaimed || receipt.ClaimID != claimID {
			continue
		}
		receipt.State = domain.MailboxReceiptRead
		receipt.ClaimID = ""
		receipt.ClaimedAt = nil
		receipt.ReadAt = &readAt
		s.mailboxReceipts[key] = receipt
	}
	return nil
}

// ReleaseMailboxReadClaim 把未完成的领取恢复为未读。
func (s *MemoryStore) ReleaseMailboxReadClaim(ctx context.Context, claimID domain.ID) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if claimID == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, receipt := range s.mailboxReceipts {
		if receipt.State != domain.MailboxReceiptClaimed || receipt.ClaimID != claimID {
			continue
		}
		receipt.State = domain.MailboxReceiptUnread
		receipt.ClaimID = ""
		receipt.ClaimedAt = nil
		s.mailboxReceipts[key] = receipt
	}
	return nil
}
