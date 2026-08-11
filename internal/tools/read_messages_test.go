package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func TestReadMessagesWithoutIDsReadsAllUnreadWithoutLimit(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := domain.Conversation{ID: "conv-read-all", CreatedAt: now, UpdatedAt: now}
	if err := st.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for index := 0; index < 25; index++ {
		messageID := domain.ID(fmt.Sprintf("mail-%02d", index))
		if err := st.CreateMailboxMessage(ctx, domain.MailboxMessage{
			ID: messageID, ConversationID: conversation.ID, Scope: domain.MailboxScopeEmployee,
			Content:   []domain.ContentBlock{{Type: domain.ContentText, Text: fmt.Sprintf("正文 %d", index)}},
			CreatedAt: now.Add(time.Duration(index) * time.Second),
		}, []string{"agent-a"}); err != nil {
			t.Fatal(err)
		}
	}
	exec := Execution{
		Call:         domain.ToolCall{ID: "call-read", Name: ReadMessagesToolName, Arguments: map[string]any{}},
		Conversation: conversation, AgentConfig: domain.AgentConfig{ID: "agent-a"}, Store: st,
	}
	result, err := (ReadMessagesTool{}).Execute(ctx, exec)
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Messages []json.RawMessage `json:"messages"`
		Errors   []json.RawMessage `json:"errors"`
	}
	if err := json.Unmarshal([]byte(result.Content), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Messages) != 25 || len(payload.Errors) != 0 || result.MailboxReadClaimID == "" {
		t.Fatalf("result = messages:%d errors:%d claim:%q", len(payload.Messages), len(payload.Errors), result.MailboxReadClaimID)
	}
}

func TestReadMessagesExplicitIDsAllowsPartialAndRepeatedRead(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemoryStore()
	now := time.Now().UTC()
	conversation := domain.Conversation{ID: "conv-read-explicit", CreatedAt: now, UpdatedAt: now}
	if err := st.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateMailboxMessage(ctx, domain.MailboxMessage{
		ID: "mail-ok", ConversationID: conversation.ID, Scope: domain.MailboxScopeEmployee,
		Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "正文"}}, CreatedAt: now,
	}, []string{"agent-a"}); err != nil {
		t.Fatal(err)
	}
	exec := Execution{
		Call:         domain.ToolCall{ID: "call-read", Name: ReadMessagesToolName, Arguments: map[string]any{"message_ids": []any{"mail-ok", "mail-secret"}}},
		Conversation: conversation, AgentConfig: domain.AgentConfig{ID: "agent-a"}, Store: st,
	}
	result, err := (ReadMessagesTool{}).Execute(ctx, exec)
	if err != nil {
		t.Fatal(err)
	}
	if result.MailboxReadClaimID == "" {
		t.Fatal("首次读取未读消息应产生 claim")
	}
	if err := st.FinalizeMailboxReadClaim(ctx, result.MailboxReadClaimID, now); err != nil {
		t.Fatal(err)
	}
	repeated, err := (ReadMessagesTool{}).Execute(ctx, exec)
	if err != nil {
		t.Fatal(err)
	}
	if repeated.MailboxReadClaimID != "" {
		t.Fatalf("重复读取已读消息不应产生 claim: %#v", repeated)
	}
	var payload struct {
		Messages []json.RawMessage `json:"messages"`
		Errors   []json.RawMessage `json:"errors"`
	}
	if err := json.Unmarshal([]byte(repeated.Content), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Messages) != 1 || len(payload.Errors) != 1 {
		t.Fatalf("partial result = messages:%d errors:%d", len(payload.Messages), len(payload.Errors))
	}
}

func TestReadMessagesRejectsExplicitEmptyOrDuplicateIDs(t *testing.T) {
	for name, arguments := range map[string]map[string]any{
		"empty":     {"message_ids": []any{}},
		"duplicate": {"message_ids": []any{"mail-1", "mail-1"}},
	} {
		t.Run(name, func(t *testing.T) {
			_, _, err := readMessageIDs(arguments)
			if err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}
