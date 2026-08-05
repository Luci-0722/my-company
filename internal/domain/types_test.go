package domain

import (
	"testing"
	"time"
)

func TestAgentInboxMessageToMessagePreservesMultimodalBlocks(t *testing.T) {
	createdAt := time.Date(2026, 8, 5, 10, 0, 0, 0, time.UTC)
	inbox := AgentInboxMessage{
		ID: "inbox-1", ConversationID: "conversation-1", AgentID: "secretary-1",
		Role: RoleSystem, Content: "文本兜底不应覆盖结构化内容",
		ContentBlocks: []ContentBlock{
			{Type: ContentText, Text: "第一条群消息"},
			{Type: ContentImageURL, ImageURL: "data:image/png;base64,AAAA"},
		},
		Mode: AgentInboxModeInjectOnly, CreatedAt: createdAt,
	}
	message := inbox.ToMessage()
	if !message.ContextOnly || len(message.Content) != 2 {
		t.Fatalf("inject_only 多模态 Inbox 转换错误：%+v", message)
	}
	if message.Content[0].Text != "第一条群消息" || message.Content[1].ImageURL != "data:image/png;base64,AAAA" {
		t.Fatalf("Inbox 消息块的顺序或边界被改变：%+v", message.Content)
	}
}

func TestAgentInboxMessageToMessageFallsBackToText(t *testing.T) {
	inbox := AgentInboxMessage{Content: "普通文本", Mode: AgentInboxModeInjectOnly}
	message := inbox.ToMessage()
	if len(message.Content) != 1 || message.Content[0].Type != ContentText || message.Content[0].Text != "普通文本" {
		t.Fatalf("旧有文本 Inbox 转换错误：%+v", message.Content)
	}
}
