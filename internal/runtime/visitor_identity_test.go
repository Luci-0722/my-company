package runtime

import (
	"strings"
	"testing"

	"nocode_go/internal/domain"
)

func TestTrustedExternalSenderContextDoesNotMutateStoredBody(t *testing.T) {
	original := domain.Message{
		ID: "message-1", Role: domain.RoleUser,
		Content:           []domain.ContentBlock{{Type: domain.ContentText, Text: "请检查本周进度"}},
		SenderKind:        domain.MessageSenderExternalChairman,
		SenderCompanyName: "星海科技",
		SenderDisplayName: "张三",
	}
	modelMessages := injectTrustedSenderContext([]domain.Message{original})
	if original.Content[0].Text != "请检查本周进度" {
		t.Fatalf("持久化正文被修改: %q", original.Content[0].Text)
	}
	if !strings.Contains(modelMessages[0].Content[0].Text, "来自「星海科技」董事长 张三") ||
		!strings.HasSuffix(modelMessages[0].Content[0].Text, "请检查本周进度") {
		t.Fatalf("模型可信来源说明错误: %q", modelMessages[0].Content[0].Text)
	}
}

func TestAssistantReplyInheritsExternalAudience(t *testing.T) {
	state := &domain.AgentState{
		Run: domain.Run{UserMessageID: "external-message"},
		Messages: []domain.Message{{
			ID: "external-message", SenderKind: domain.MessageSenderExternalChairman,
			SenderUserID: "visitor-1", SenderCompanyID: "company-b",
			SenderCompanyName: "星海科技", SenderDisplayName: "张三",
			SenderAppearance: "chairman-02",
		}},
	}
	reply := domain.Message{ID: "reply-1", Role: domain.RoleAssistant}
	applyReplyAudience(state, &reply)
	if reply.SenderKind != domain.MessageSenderEmployee || reply.ReplyToMessageID != "external-message" || reply.ReplyAudience == nil {
		t.Fatalf("员工回复未继承外部受众: %#v", reply)
	}
	if reply.ReplyAudience.UserID != "visitor-1" || reply.ReplyAudience.CompanyName != "星海科技" {
		t.Fatalf("回复受众错误: %#v", reply.ReplyAudience)
	}
}
