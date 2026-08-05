package runtime

import (
	"context"
	"fmt"
	"testing"
	"time"

	"nocode_go/internal/domain"
)

func TestMemoryAgentInboxDrainReturnsAccumulatedMessagesInOrder(t *testing.T) {
	ctx := context.Background()
	inbox := NewMemoryAgentInbox()
	createdAt := time.Date(2026, 8, 5, 10, 0, 0, 0, time.UTC)
	for index := 0; index < 5; index++ {
		message := domain.AgentInboxMessage{
			ID: domain.ID(fmt.Sprintf("group-message-%d", index+1)), ConversationID: "conversation-1", AgentID: "secretary-1",
			Role: domain.RoleSystem, Content: fmt.Sprintf("第 %d 条群消息", index+1),
			Source: domain.AgentInboxSourceSocialGroupMessage, Mode: domain.AgentInboxModeInjectOnly,
			CreatedAt: createdAt.Add(time.Duration(index) * time.Second),
		}
		if err := inbox.AddInboxMessage(ctx, message); err != nil {
			t.Fatalf("写入第 %d 条 Inbox 消息失败：%v", index+1, err)
		}
	}

	drained, err := inbox.Drain(ctx, "conversation-1", "secretary-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(drained) != 5 {
		t.Fatalf("一次唤醒应 drain 全部 5 条消息，实际为 %d 条", len(drained))
	}
	for index, message := range drained {
		want := fmt.Sprintf("第 %d 条群消息", index+1)
		if message.Content != want || message.Mode != domain.AgentInboxModeInjectOnly {
			t.Fatalf("第 %d 条消息的顺序、边界或模式错误：%+v", index+1, message)
		}
	}
	pending, err := inbox.HasPending(ctx, "conversation-1", "secretary-1")
	if err != nil || pending {
		t.Fatalf("一次 drain 后不应残留消息：pending=%v err=%v", pending, err)
	}
}
