package notices

import (
	"context"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/store"
)

func TestRunFinishedCreatesUnreadAgentNotice(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	service := Service{Store: mem}
	conversation := domain.Conversation{
		ID: "conv-1",
		Participants: []domain.ConversationAgent{{
			ID:         "agent-1",
			EmployeeID: "emp-1",
			Name:       "李书铭",
		}},
	}
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatalf("create conversation: %v", err)
	}
	run := domain.Run{
		ID:             "run-1",
		ConversationID: "conv-1",
		AgentID:        "agent-1",
		Status:         domain.RunCompleted,
		FinishedAt:     time.Date(2026, 5, 30, 12, 0, 0, 0, time.UTC),
	}
	if err := mem.CreateRun(ctx, run); err != nil {
		t.Fatalf("create run: %v", err)
	}
	if err := mem.AddMessage(ctx, domain.Message{
		ID:             "msg-1",
		ConversationID: "conv-1",
		AgentID:        "agent-1",
		Role:           domain.RoleAssistant,
		Content:        []domain.ContentBlock{{Type: domain.ContentText, Text: "任务已经完成"}},
		RunID:          "run-1",
		CreatedAt:      run.FinishedAt,
	}); err != nil {
		t.Fatalf("add message: %v", err)
	}

	if err := service.RunFinished(ctx, conversation, run); err != nil {
		t.Fatalf("run finished: %v", err)
	}

	summary, err := service.Summary(ctx)
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if summary.TotalUnread != 1 {
		t.Fatalf("TotalUnread = %d, want 1", summary.TotalUnread)
	}
	if got := summary.ConversationAgentTargetUnread["conv-1"]["agent-1"]; got != 1 {
		t.Fatalf("agent unread = %d, want 1", got)
	}

	updated, err := service.MarkRead(ctx, domain.MessageNoticeFilter{
		ConversationID: "conv-1",
		TargetType:     domain.MessageNoticeTargetAgent,
		TargetID:       "agent-1",
	})
	if err != nil {
		t.Fatalf("mark read: %v", err)
	}
	if updated != 1 {
		t.Fatalf("updated = %d, want 1", updated)
	}
	summary, err = service.Summary(ctx)
	if err != nil {
		t.Fatalf("summary after read: %v", err)
	}
	if summary.TotalUnread != 0 {
		t.Fatalf("TotalUnread after read = %d, want 0", summary.TotalUnread)
	}
}

func TestDeliveredMessagesCreateTargetedUnreadCounts(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	service := Service{Store: mem}
	conversation := domain.Conversation{ID: "conv-1"}
	target := domain.ConversationAgent{ID: "agent-2", EmployeeID: "emp-2", Name: "王小南"}

	if err := service.AgentMessageDelivered(ctx, conversation, "run-1", "msg-1", "李书铭", target, "看一下这个方案"); err != nil {
		t.Fatalf("agent delivered: %v", err)
	}
	if err := service.GroupMessageDelivered(ctx, conversation, "run-2", "msg-2", "李书铭", "大家同步一下"); err != nil {
		t.Fatalf("group delivered: %v", err)
	}
	if err := service.CompanyMessageDelivered(ctx, conversation, "run-3", "msg-3", "董事长助理", target, "公司层消息"); err != nil {
		t.Fatalf("company delivered: %v", err)
	}

	summary, err := service.Summary(ctx)
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if summary.TotalUnread != 3 {
		t.Fatalf("TotalUnread = %d, want 3", summary.TotalUnread)
	}
	if got := summary.ConversationAgentTargetUnread["conv-1"]["agent-2"]; got != 1 {
		t.Fatalf("agent unread = %d, want 1", got)
	}
	if got := summary.ConversationTargetUnread["conv-1"]; got != 1 {
		t.Fatalf("group unread = %d, want 1", got)
	}
	if summary.CompanyCommunicationUnread != 3 {
		t.Fatalf("CompanyCommunicationUnread = %d, want 3", summary.CompanyCommunicationUnread)
	}
}
