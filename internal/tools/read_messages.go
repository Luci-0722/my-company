package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"nocode_go/internal/domain"
)

const ReadMessagesToolName = "read_messages"

// ReadMessagesTool 读取当前 Agent 有权访问的 Mailbox 消息。
type ReadMessagesTool struct{}

// Spec 返回工具规格。省略 message_ids 时读取全部未读消息。
func (ReadMessagesTool) Spec() Spec {
	return Spec{
		Name:           ReadMessagesToolName,
		Description:    "读取 Mailbox 消息。省略 message_ids 时读取全部未读消息；显式提供 ID 时允许重复读取已读消息。",
		PermissionMode: PermissionNone,
		Parameters: objectSchema(map[string]any{
			"message_ids": map[string]any{
				"type":        "array",
				"description": "要读取的消息 ID。省略表示读取当前 Agent 的全部未读消息；显式传入时数组不能为空。",
				"items":       map[string]any{"type": "string"},
			},
		}, nil),
	}
}

// Execute 领取消息并返回正文。Receipt 会在 Runtime 持久化工具结果后确认已读。
func (ReadMessagesTool) Execute(ctx context.Context, exec Execution) (domain.ToolResult, error) {
	messageIDs, provided, err := readMessageIDs(exec.Call.Arguments)
	if err != nil {
		return domain.ToolResult{}, err
	}
	batch, err := exec.Store.ClaimMailboxMessages(ctx, exec.Conversation.ID, exec.AgentConfig.ID, messageIDs, time.Now().UTC())
	if err != nil {
		return domain.ToolResult{}, err
	}
	response := struct {
		Messages []mailboxToolMessage `json:"messages"`
		Errors   []mailboxToolError   `json:"errors"`
	}{Messages: make([]mailboxToolMessage, 0, len(batch.Messages)), Errors: make([]mailboxToolError, 0)}
	byID := make(map[domain.ID]domain.MailboxMessage, len(batch.Messages))
	for _, message := range batch.Messages {
		byID[message.ID] = message
	}
	transient := make([]domain.ContentBlock, 0)
	appendMessage := func(message domain.MailboxMessage) {
		response.Messages = append(response.Messages, mailboxToolMessage{
			MessageID: message.ID, SourceMessageID: message.SourceMessageID, Scope: message.Scope,
			GroupID: message.GroupID, Sender: message.Sender, Content: message.Content,
			Metadata: message.Metadata, CreatedAt: message.CreatedAt,
		})
		for _, block := range message.Content {
			if block.Type == domain.ContentImageURL && strings.TrimSpace(block.ImageURL) != "" {
				transient = append(transient, block)
			}
		}
	}
	if provided {
		for _, messageID := range messageIDs {
			if message, ok := byID[messageID]; ok {
				appendMessage(message)
				continue
			}
			response.Errors = append(response.Errors, mailboxToolError{MessageID: messageID, Code: "not_found_or_forbidden", Message: "消息不存在或无权读取"})
		}
	} else {
		for _, message := range batch.Messages {
			appendMessage(message)
		}
	}
	encoded, err := json.MarshalIndent(response, "", "  ")
	if err != nil {
		_ = exec.Store.ReleaseMailboxReadClaim(context.Background(), batch.ClaimID)
		return domain.ToolResult{}, err
	}
	return domain.ToolResult{
		ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: string(encoded),
		TransientContentBlocks: transient, MailboxReadClaimID: batch.ClaimID,
	}, nil
}

type mailboxToolMessage struct {
	MessageID       domain.ID             `json:"message_id"`
	SourceMessageID domain.ID             `json:"source_message_id,omitempty"`
	Scope           domain.MailboxScope   `json:"scope"`
	GroupID         domain.ID             `json:"group_id,omitempty"`
	Sender          domain.MailboxSender  `json:"sender"`
	Content         []domain.ContentBlock `json:"content"`
	Metadata        map[string]any        `json:"metadata,omitempty"`
	CreatedAt       time.Time             `json:"created_at"`
}

type mailboxToolError struct {
	MessageID domain.ID `json:"message_id"`
	Code      string    `json:"code"`
	Message   string    `json:"message"`
}

func readMessageIDs(arguments map[string]any) ([]domain.ID, bool, error) {
	value, provided := arguments["message_ids"]
	if !provided {
		return nil, false, nil
	}
	items, ok := value.([]any)
	if !ok {
		if strings, ok := value.([]string); ok {
			items = make([]any, len(strings))
			for index, item := range strings {
				items[index] = item
			}
		} else {
			return nil, true, fmt.Errorf("message_ids 必须是字符串数组")
		}
	}
	if len(items) == 0 {
		return nil, true, fmt.Errorf("message_ids 显式传入时不能为空；读取全部未读消息请省略该参数")
	}
	seen := make(map[domain.ID]bool, len(items))
	messageIDs := make([]domain.ID, 0, len(items))
	for _, item := range items {
		text, ok := item.(string)
		messageID := domain.ID(strings.TrimSpace(text))
		if !ok || messageID == "" {
			return nil, true, fmt.Errorf("message_ids 只能包含非空字符串")
		}
		if seen[messageID] {
			return nil, true, fmt.Errorf("message_ids 不能包含重复 ID")
		}
		seen[messageID] = true
		messageIDs = append(messageIDs, messageID)
	}
	return messageIDs, true, nil
}
