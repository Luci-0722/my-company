package store

import (
	"sort"
	"strings"
	"time"

	"nocode_go/internal/domain"
)

const mailboxClaimTimeout = 5 * time.Minute

func normalizeMailboxMessage(message domain.MailboxMessage) domain.MailboxMessage {
	if message.ID == "" {
		message.ID = domain.NewID("mail")
	}
	if message.SourceMessageID == "" {
		message.SourceMessageID = message.ID
	}
	if message.CreatedAt.IsZero() {
		message.CreatedAt = time.Now().UTC()
	} else {
		message.CreatedAt = message.CreatedAt.UTC()
	}
	return message
}

func normalizeMailboxRecipients(agentIDs []string) []string {
	seen := make(map[string]bool, len(agentIDs))
	out := make([]string, 0, len(agentIDs))
	for _, agentID := range agentIDs {
		agentID = strings.TrimSpace(agentID)
		if agentID == "" || seen[agentID] {
			continue
		}
		seen[agentID] = true
		out = append(out, agentID)
	}
	sort.Strings(out)
	return out
}

func mailboxReceiptKey(messageID domain.ID, agentID string) string {
	return string(messageID) + "\x00" + agentID
}

func sortMailboxMessages(messages []domain.MailboxMessage) {
	sort.SliceStable(messages, func(i, j int) bool {
		if messages[i].CreatedAt.Equal(messages[j].CreatedAt) {
			return messages[i].ID < messages[j].ID
		}
		return messages[i].CreatedAt.Before(messages[j].CreatedAt)
	})
}

func recoverStaleMailboxClaim(receipt domain.MailboxReceipt, now time.Time) domain.MailboxReceipt {
	if receipt.State != domain.MailboxReceiptClaimed || receipt.ClaimedAt == nil || receipt.ClaimedAt.Add(mailboxClaimTimeout).After(now) {
		return receipt
	}
	receipt.State = domain.MailboxReceiptUnread
	receipt.ClaimID = ""
	receipt.ClaimedAt = nil
	return receipt
}
