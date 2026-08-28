package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
	"nocode_go/internal/tools"
)

func TestDeliverUserMessageWhenIdleRejectsRunningAgentWithoutSideEffects(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	inbox := runtime.NewMemoryAgentInbox()
	service := &Service{Store: mem, Inbox: inbox, Runtime: &runtime.Runtime{Store: mem}}
	seedRunningGatewayTurn(t, ctx, mem, conversation.ID, "main", "run-main")
	startedNewRun := false
	service.StartRun = func(domain.ID, runtime.RunInput) {
		startedNewRun = true
	}

	result, err := service.DeliverUserMessageWhenIdle(
		ctx,
		conversation.ID,
		"main",
		[]domain.ContentBlock{{Type: domain.ContentText, Text: "继续处理"}},
		"",
		"",
	)

	if !errors.Is(err, ErrAgentBusy) {
		t.Fatalf("err = %v, want ErrAgentBusy", err)
	}
	if result.Message.ID != "" || result.RunID != "" {
		t.Fatalf("result = %#v", result)
	}
	if startedNewRun {
		t.Fatal("unexpected new run start")
	}
	messages, err := mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].ID != "msg-run-main" {
		t.Fatalf("stored messages = %#v", messages)
	}
	queued := drainGatewayInbox(t, ctx, inbox, conversation.ID, "main")
	if len(queued) != 0 {
		t.Fatalf("queued messages = %#v", queued)
	}
}

func TestDeliverUserSteerInputEnqueuesCurrentRunWithoutCreatingTurn(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	inbox := runtime.NewMemoryAgentInbox()
	service := &Service{Store: mem, Inbox: inbox, Runtime: &runtime.Runtime{Store: mem}}
	seedRunningGatewayTurn(t, ctx, mem, conversation.ID, "main", "run-main")

	result, err := service.DeliverUserSteerInputWithPluginMentions(
		ctx,
		conversation.ID,
		"main",
		[]domain.ContentBlock{{Type: domain.ContentText, Text: "先不要改接口，调整实现方向"}},
		[]domain.PluginMention{{PluginID: "plugin-1"}},
		"full_access",
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.RunID != "run-main" || result.TurnID != "" || !result.Message.ContextOnly {
		t.Fatalf("steer result = %#v", result)
	}
	batch, err := inbox.Claim(ctx, conversation.ID, "main", domain.AgentInboxModeSteer)
	if err != nil {
		t.Fatal(err)
	}
	if len(batch.Entries) != 1 {
		t.Fatalf("steer inbox = %#v", batch)
	}
	entry := batch.Entries[0]
	if entry.Source != domain.AgentInboxSourceHumanSteer || entry.Content != "先不要改接口，调整实现方向" || len(entry.PluginMentions) != 1 || entry.PluginMentions[0].PluginID != "plugin-1" {
		t.Fatalf("steer entry = %#v", entry)
	}
	if err := inbox.Ack(ctx, batch.ClaimID); err != nil {
		t.Fatal(err)
	}
	page, err := mem.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Turns) != 1 || page.Turns[0].Turn.ID != "turn-run-main" {
		t.Fatalf("调整方向不能创建独立 Turn：%#v", page.Turns)
	}
}

func TestDeliverUserMessageWhenIdleReservesRunForConcurrentSubmissions(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	inbox := runtime.NewMemoryAgentInbox()
	service := &Service{Store: mem, Inbox: inbox, Runtime: &runtime.Runtime{Store: mem}}
	service.StartRun = func(domain.ID, runtime.RunInput) {}

	start := make(chan struct{})
	results := make([]struct {
		result UserMessageResult
		err    error
	}, 2)
	var wg sync.WaitGroup
	for index := range results {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			<-start
			results[index].result, results[index].err = service.DeliverUserMessageWhenIdle(
				ctx,
				conversation.ID,
				"main",
				[]domain.ContentBlock{{Type: domain.ContentText, Text: "并发提交"}},
				"",
				"",
			)
		}(index)
	}
	close(start)
	wg.Wait()

	successes := 0
	busyErrors := 0
	for _, result := range results {
		if result.err == nil {
			successes++
			if result.result.Message.ID == "" || result.result.RunID == "" {
				t.Fatalf("successful result = %#v", result.result)
			}
		} else if errors.Is(result.err, ErrAgentBusy) {
			busyErrors++
		} else {
			t.Fatalf("unexpected error = %v", result.err)
		}
	}
	if successes != 1 || busyErrors != 1 {
		t.Fatalf("successes = %d, busy errors = %d, results = %#v", successes, busyErrors, results)
	}

	messages, err := mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 {
		t.Fatalf("messages = %#v", messages)
	}
	runs, err := mem.ListRunsByConversation(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].AgentID != "main" || runs[0].TurnID != messages[0].TurnID || runs[0].Status != domain.RunQueued {
		t.Fatalf("runs = %#v", runs)
	}
	if queued := drainGatewayInbox(t, ctx, inbox, conversation.ID, "main"); len(queued) != 0 {
		t.Fatalf("queued messages = %#v", queued)
	}
}

func TestDeliverUserMessageWhenIdleCancelsReservationWhenMessageSaveFails(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	failingStore := &failingAddMessageStore{Store: mem, fail: true, err: errors.New("消息保存失败")}
	inbox := runtime.NewMemoryAgentInbox()
	service := &Service{Store: failingStore, Inbox: inbox, Runtime: &runtime.Runtime{Store: mem}}
	startCalls := 0
	service.StartRun = func(domain.ID, runtime.RunInput) {
		startCalls++
	}

	_, err := service.DeliverUserMessageWhenIdle(
		ctx,
		conversation.ID,
		"main",
		[]domain.ContentBlock{{Type: domain.ContentText, Text: "首次提交"}},
		"",
		"",
	)
	if err == nil {
		t.Fatal("expected message save error")
	}
	if startCalls != 0 {
		t.Fatalf("start calls = %d, want 0", startCalls)
	}
	messages, err := mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 0 {
		t.Fatalf("messages = %#v", messages)
	}
	runs, err := mem.ListRunsByConversation(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 0 {
		t.Fatalf("atomic turn creation must not leave a run: %#v", runs)
	}

	failingStore.fail = false
	result, err := service.DeliverUserMessageWhenIdle(
		ctx,
		conversation.ID,
		"main",
		[]domain.ContentBlock{{Type: domain.ContentText, Text: "再次提交"}},
		"",
		"",
	)
	if err != nil {
		t.Fatalf("second delivery error = %v", err)
	}
	if result.Message.ID == "" || result.RunID == "" {
		t.Fatalf("second result = %#v", result)
	}
	if startCalls != 1 {
		t.Fatalf("start calls = %d, want 1", startCalls)
	}
	messages, err = mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].ID != result.Message.ID {
		t.Fatalf("messages after retry = %#v", messages)
	}
	if queued := drainGatewayInbox(t, ctx, inbox, conversation.ID, "main"); len(queued) != 0 {
		t.Fatalf("queued messages = %#v", queued)
	}
}

func TestDeliverUserMessageReservesRunBeforeStartingAndBlocksMobileDuplicate(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	service := &Service{
		Store:   mem,
		Inbox:   runtime.NewMemoryAgentInbox(),
		Runtime: &runtime.Runtime{Store: mem},
	}
	startSawReservation := false
	service.StartRun = func(runID domain.ID, _ runtime.RunInput) {
		if _, err := mem.GetRun(ctx, runID); err == nil {
			startSawReservation = true
		}
	}

	result, err := service.DeliverUserMessage(
		ctx,
		conversation.ID,
		"main",
		[]domain.ContentBlock{{Type: domain.ContentText, Text: "Mac 端提交"}},
		"",
		"",
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.RunID == "" || !startSawReservation {
		t.Fatalf("result = %#v startSawReservation = %v", result, startSawReservation)
	}

	_, err = service.DeliverUserMessageWhenIdle(
		ctx,
		conversation.ID,
		"main",
		[]domain.ContentBlock{{Type: domain.ContentText, Text: "手机端重复提交"}},
		"",
		"",
	)
	if !errors.Is(err, ErrAgentBusy) {
		t.Fatalf("mobile duplicate err = %v, want ErrAgentBusy", err)
	}
	runs, err := mem.ListRunsByConversation(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].ID != result.RunID {
		t.Fatalf("runs = %#v", runs)
	}
}

func TestDeliverUserMessageWhenIdleFailsClosedWhenRunLookupFails(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	lookupErr := errors.New("run lookup failed")
	service := &Service{
		Store:   &failingListRunsStore{Store: mem, err: lookupErr},
		Inbox:   runtime.NewMemoryAgentInbox(),
		Runtime: &runtime.Runtime{Store: mem},
	}

	_, err := service.DeliverUserMessageWhenIdle(
		ctx,
		conversation.ID,
		"main",
		[]domain.ContentBlock{{Type: domain.ContentText, Text: "不要失败开放"}},
		"",
		"",
	)
	if !errors.Is(err, lookupErr) {
		t.Fatalf("err = %v, want lookup error", err)
	}
	messages, listErr := mem.ListMessages(ctx, conversation.ID)
	if listErr != nil {
		t.Fatal(listErr)
	}
	if len(messages) != 0 {
		t.Fatalf("messages = %#v", messages)
	}
}

func TestDeliverUserMessageCancelsReservationWhenRuntimeIsMissing(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	service := &Service{Store: mem, Inbox: runtime.NewMemoryAgentInbox()}

	_, err := service.DeliverUserMessage(
		ctx,
		conversation.ID,
		"main",
		[]domain.ContentBlock{{Type: domain.ContentText, Text: "无法启动"}},
		"",
		"",
	)
	if err == nil {
		t.Fatal("expected missing runtime error")
	}
	runs, listErr := mem.ListRunsByConversation(ctx, conversation.ID)
	if listErr != nil {
		t.Fatal(listErr)
	}
	if len(runs) != 0 {
		t.Fatalf("missing runtime must not leave an unstarted run: %#v", runs)
	}
}

func TestDeliverUserMessageFallbackMarksEarlyRuntimeFailure(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	service := &Service{
		Store: mem, Inbox: runtime.NewMemoryAgentInbox(), Runtime: &runtime.Runtime{Store: mem},
	}

	result, err := service.DeliverUserMessage(
		ctx,
		conversation.ID,
		"main",
		[]domain.ContentBlock{{Type: domain.ContentText, Text: "触发启动失败"}},
		"",
		"",
	)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		run, getErr := mem.GetRun(ctx, result.RunID)
		if getErr != nil {
			t.Fatal(getErr)
		}
		if run.Status == domain.RunFailed {
			if run.FinishedAt.IsZero() || run.Error == "" {
				t.Fatalf("run = %#v", run)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	run, _ := mem.GetRun(ctx, result.RunID)
	t.Fatalf("run remained %s", run.Status)
}

func TestDeliverUserGroupMessageCancelsEveryUnstartedReservationOnFailure(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	service := &Service{Store: mem, Inbox: runtime.NewMemoryAgentInbox()}

	_, err := service.DeliverUserMessage(
		ctx,
		conversation.ID,
		"group",
		[]domain.ContentBlock{{Type: domain.ContentText, Text: "群发失败"}},
		"",
		"",
	)
	if err == nil {
		t.Fatal("expected missing runtime error")
	}
	runs, listErr := mem.ListRunsByConversation(ctx, conversation.ID)
	if listErr != nil {
		t.Fatal(listErr)
	}
	if len(runs) != 0 {
		t.Fatalf("missing runtime must not leave group runs: %#v", runs)
	}
}

func TestDeliverUserMessageStillQueuesRunningAgent(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	inbox := runtime.NewMemoryAgentInbox()
	service := &Service{Store: mem, Inbox: inbox, Runtime: &runtime.Runtime{Store: mem}}
	seedRunningGatewayTurn(t, ctx, mem, conversation.ID, "main", "run-main")

	result, err := service.DeliverUserMessage(
		ctx,
		conversation.ID,
		"main",
		[]domain.ContentBlock{{Type: domain.ContentText, Text: "继续处理"}},
		"",
		"",
	)
	if err != nil {
		t.Fatal(err)
	}
	if result.Message.ID == "" || result.RunID != "" {
		t.Fatalf("result = %#v", result)
	}
	messages, err := mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 2 || messages[1].ID != result.Message.ID {
		t.Fatalf("each queued input must persist as its own turn: %#v", messages)
	}
	turn, err := mem.GetConversationTurn(ctx, result.TurnID)
	if err != nil || turn.Status != domain.RunQueued {
		t.Fatalf("queued turn = %#v, err = %v", turn, err)
	}
	if queued := drainGatewayInbox(t, ctx, inbox, conversation.ID, "main"); len(queued) != 0 {
		t.Fatalf("trigger input must not enter inbox: %#v", queued)
	}
}

type failingAddMessageStore struct {
	store.Store
	fail bool
	err  error
}

type failingListRunsStore struct {
	store.Store
	err error
}

func (s *failingListRunsStore) ListRunsByConversation(context.Context, domain.ID) ([]domain.Run, error) {
	return nil, s.err
}

func (s *failingAddMessageStore) AddMessage(ctx context.Context, message domain.Message) error {
	if s.fail {
		return s.err
	}
	return s.Store.AddMessage(ctx, message)
}

func (s *failingAddMessageStore) CreateConversationTurnWithMessage(ctx context.Context, turn domain.ConversationTurn, message domain.Message) error {
	if s.fail {
		return s.err
	}
	return s.Store.CreateConversationTurnWithMessage(ctx, turn, message)
}

func TestDeliverAgentMessageStartsIdleAgent(t *testing.T) {
	ctx := tools.WithSourceToolCallID(context.Background(), "call-send")
	mem := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation := seedGatewayConversation(t, ctx, mem)
	conversation.Participants[0].EmployeeID = "emp-main"
	if err := mem.UpdateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	rt := &runtime.Runtime{Store: mem}
	inbox := runtime.NewMemoryAgentInbox()
	service := &Service{Store: mem, Events: bus, Inbox: inbox, Runtime: rt}

	messageID, runID, err := service.DeliverAgentMessage(ctx, conversation.ID, "run-main", domain.AgentConfig{ID: "main", Name: "Main"}, "general-1", "探索目录", map[string]any{"need_reply": true}, domain.MessageUrgencyQueued, "")
	if err != nil {
		t.Fatal(err)
	}
	if messageID == "" || runID == "" {
		t.Fatalf("messageID=%s runID=%s", messageID, runID)
	}
	messages, err := mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].AgentID != "general-1" || messages[0].Role != domain.RoleUser {
		t.Fatalf("messages = %#v", messages)
	}
	var notice map[string]any
	if got := messages[0].Content[0].Text; json.Unmarshal([]byte(got), &notice) != nil || notice["type"] != "mailbox_hint" {
		t.Fatalf("message content = %q", got)
	}
	if notice["delivery_mode"] != "queued" || fmt.Sprint(notice["message_ids"]) == "" || notice["content"] != nil {
		t.Fatalf("运行时提示只能包含消息 ID：%#v", notice)
	}
	mail := readGatewayMailbox(t, ctx, mem, conversation.ID, "general-1", messageID)
	if mail.Content[0].Text != "探索目录" || mail.Metadata["need_reply"] != true {
		t.Fatalf("mailbox message = %#v", mail)
	} else if instruction, ok := mail.Metadata["instruction"].(string); !ok || !containsAll(instruction, "send_message", "target_id=emp-main", "普通文本") {
		t.Fatalf("mailbox instruction = %#v", mail.Metadata["instruction"])
	}
	events := bus.Events()
	deliveredEvent, ok := findGatewayEvent(events, domain.EventAgentMessageDelivered)
	if !ok || deliveredEvent.ConversationID != conversation.ID {
		t.Fatalf("events = %#v", events)
	}
	payload, ok := deliveredEvent.Payload.(map[string]any)
	if !ok || payload["direction"] != "outbound" || payload["noticeContent"] == "" || payload["toAgentId"] != "general-1" || payload["toolCallId"] != domain.ID("call-send") {
		t.Fatalf("event payload = %#v", deliveredEvent.Payload)
	}
	if metadata, ok := payload["metadata"].(map[string]any); !ok || metadata["need_reply"] != true {
		t.Fatalf("event metadata = %#v", payload["metadata"])
	} else if instruction, ok := metadata["instruction"].(string); !ok || !containsAll(instruction, "send_message", "target_id=emp-main", "普通文本") {
		t.Fatalf("event instruction = %#v", metadata["instruction"])
	}
}

func TestDeliverScheduledMessageToAgentUsesScheduleSource(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	inbox := runtime.NewMemoryAgentInbox()
	service := &Service{Store: mem, Inbox: inbox, Runtime: &runtime.Runtime{Store: mem}}
	service.StartRun = func(domain.ID, runtime.RunInput) {}

	runID, err := service.DeliverScheduledMessageToAgent(ctx, conversation.ID, "general-1", "定时提醒：整理日报")
	if err != nil {
		t.Fatal(err)
	}
	if runID == "" {
		t.Fatal("system message should start target run")
	}
	messages, err := mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].AgentID != "general-1" || messages[0].Role != domain.RoleUser {
		t.Fatalf("messages = %#v", messages)
	}
	content := messages[0].Content[0].Text
	if !strings.HasPrefix(content, "<system message> 定时提醒：整理日报") {
		t.Fatalf("content = %q", content)
	}
	if strings.Contains(content, "agent_message_notice") || strings.Contains(content, `来自 ""`) {
		t.Fatalf("system reminder should not use an agent message notice shell: %q", content)
	}
	page, err := mem.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{AgentID: "general-1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Turns) != 1 || page.Turns[0].Turn.Source.Kind != domain.ConversationTurnSourceSchedule || page.Turns[0].Turn.Source.Channel != "schedule" {
		t.Fatalf("schedule turn source = %#v", page.Turns)
	}
}

func TestDeliverBoardMessageToAgentUsesBoardSource(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	service := &Service{Store: mem, Inbox: runtime.NewMemoryAgentInbox(), Runtime: &runtime.Runtime{Store: mem}}
	service.StartRun = func(domain.ID, runtime.RunInput) {}

	if _, err := service.DeliverBoardMessageToAgent(ctx, conversation.ID, "general-1", "看板任务已指派给你"); err != nil {
		t.Fatal(err)
	}
	page, err := mem.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{AgentID: "general-1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Turns) != 1 || page.Turns[0].Turn.Source.Kind != domain.ConversationTurnSourceBoard || page.Turns[0].Turn.Source.Channel != "board" {
		t.Fatalf("board turn source = %#v", page.Turns)
	}
}

func TestDeliverBoardNotificationToAgentDeduplicatesStableEventKey(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	service := &Service{Store: mem, Inbox: runtime.NewMemoryAgentInbox(), Runtime: &runtime.Runtime{Store: mem}}
	service.StartRun = func(domain.ID, runtime.RunInput) {}

	for range 2 {
		if _, err := service.DeliverBoardNotificationToAgent(ctx, conversation.ID, "general-1", "team-task-review:task-1:3", "任务等待验收"); err != nil {
			t.Fatal(err)
		}
	}
	page, err := mem.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{AgentID: "general-1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Turns) != 1 || page.Turns[0].Turn.Source.Kind != domain.ConversationTurnSourceBoard {
		t.Fatalf("同一看板事件只能创建一个轮次：%#v", page.Turns)
	}
}

func TestDeliverAgentMessageQueuesRunningAgent(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	inbox := runtime.NewMemoryAgentInbox()
	service := &Service{Store: mem, Inbox: inbox, Runtime: &runtime.Runtime{Store: mem}}
	seedRunningGatewayTurn(t, ctx, mem, conversation.ID, "general-1", "run-general")

	messageID, runID, err := service.DeliverAgentMessage(ctx, conversation.ID, "run-main", domain.AgentConfig{ID: "main", Name: "Main"}, "general-1", "继续探索", nil, domain.MessageUrgencyQueued, "")
	if err != nil {
		t.Fatal(err)
	}
	if runID != "" {
		t.Fatalf("running agent should not start another run: %s", runID)
	}
	messages, err := mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 {
		t.Fatalf("queued 消息不能写入当前运行的消息流：%#v", messages)
	}
	if queued := drainGatewayInbox(t, ctx, inbox, conversation.ID, "general-1"); len(queued) != 1 || queued[0].Metadata["source_message_id"] != messageID || strings.Contains(queued[0].Content, "继续探索") {
		t.Fatalf("queued 队列只能保存 Mailbox 提示：%#v", queued)
	}
	mail := readGatewayMailbox(t, ctx, mem, conversation.ID, "general-1", messageID)
	if mail.Content[0].Text != "继续探索" {
		t.Fatalf("mailbox message = %#v", mail)
	}
}

func TestDeliverAgentMessageWakesInboxAfterRunFinishes(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	inbox := runtime.NewMemoryAgentInbox()
	service := &Service{Store: mem, Inbox: inbox, Runtime: &runtime.Runtime{Store: mem}}
	activeTurnID := seedRunningGatewayTurn(t, ctx, mem, conversation.ID, "general-1", "run-general")
	started := make(chan runtime.RunInput, 1)
	service.StartRun = func(_ domain.ID, input runtime.RunInput) {
		started <- input
	}

	_, runID, err := service.DeliverAgentMessage(ctx, conversation.ID, "run-main", domain.AgentConfig{ID: "main", Name: "Main"}, "general-1", "继续探索", nil, domain.MessageUrgencyQueued, "")
	if err != nil {
		t.Fatal(err)
	}
	if runID != "" {
		t.Fatalf("running agent should queue message first: %s", runID)
	}
	if err := mem.UpdateRun(ctx, domain.Run{ID: "run-general", ConversationID: conversation.ID, AgentID: "general-1", TurnID: activeTurnID, Status: domain.RunCompleted, FinishedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	activeTurn, err := mem.GetConversationTurn(ctx, activeTurnID)
	if err != nil {
		t.Fatal(err)
	}
	activeTurn.Status, activeTurn.FinishedAt = domain.RunCompleted, time.Now().UTC()
	if err := mem.UpdateConversationTurn(ctx, activeTurn); err != nil {
		t.Fatal(err)
	}
	service.WakeNextTurn(conversation.ID, "general-1")

	select {
	case input := <-started:
		if input.AgentID != "general-1" || input.MessageID == "" || input.TurnID == "" {
			t.Fatalf("started input = %#v", input)
		}
	case <-time.After(time.Second):
		t.Fatal("queued inbox message did not wake idle agent")
	}
	messages, err := mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 2 {
		t.Fatalf("messages = %#v", messages)
	}
	hasPending, err := inbox.HasPending(ctx, conversation.ID, "general-1", domain.AgentInboxModeQueued)
	if err != nil {
		t.Fatal(err)
	}
	if hasPending {
		t.Fatal("queued turn must not use runtime inbox")
	}
}

func TestQueuedTurnsRunIndependentlyInCreatedOrder(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	activeTurnID := seedRunningGatewayTurn(t, ctx, mem, conversation.ID, "main", "run-active")
	service := &Service{Store: mem, Runtime: &runtime.Runtime{Store: mem}}
	started := make(chan runtime.RunInput, 2)
	service.StartRun = func(_ domain.ID, input runtime.RunInput) { started <- input }

	first, err := service.DeliverUserMessage(ctx, conversation.ID, "main", []domain.ContentBlock{{Type: domain.ContentText, Text: "排队一"}}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := service.DeliverUserMessage(ctx, conversation.ID, "main", []domain.ContentBlock{{Type: domain.ContentText, Text: "排队二"}}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if first.RunID != "" || second.RunID != "" || first.TurnID == second.TurnID {
		t.Fatalf("queued results = %#v %#v", first, second)
	}
	completeGatewayTurn(t, ctx, mem, activeTurnID, "run-active")
	service.WakeNextTurn(conversation.ID, "main")
	firstInput := <-started
	if firstInput.MessageID != first.Message.ID || firstInput.TurnID != first.TurnID {
		t.Fatalf("first claimed input = %#v", firstInput)
	}
	completeGatewayTurn(t, ctx, mem, firstInput.TurnID, firstInput.RunID)
	service.WakeNextTurn(conversation.ID, "main")
	secondInput := <-started
	if secondInput.MessageID != second.Message.ID || secondInput.TurnID != second.TurnID {
		t.Fatalf("second claimed input = %#v", secondInput)
	}
}

func TestDeliverAgentMessageWithoutReplyStillStartsIdleAgent(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	inbox := runtime.NewMemoryAgentInbox()
	service := &Service{Store: mem, Inbox: inbox, Runtime: &runtime.Runtime{Store: mem}}
	service.StartRun = func(domain.ID, runtime.RunInput) {}

	messageID, runID, err := service.DeliverAgentMessage(ctx, conversation.ID, "run-general", domain.AgentConfig{ID: "general-1", Name: "通用工程师"}, "main", "已收到", map[string]any{"need_reply": false}, domain.MessageUrgencyQueued, "")
	if err != nil {
		t.Fatal(err)
	}
	if messageID == "" {
		t.Fatal("expected delivered message id")
	}
	if runID == "" {
		t.Fatal("need_reply=false should still start target run")
	}
	messages, err := mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].AgentID != "main" {
		t.Fatalf("messages = %#v", messages)
	}
	var notice map[string]any
	if err := json.Unmarshal([]byte(messages[0].Content[0].Text), &notice); err != nil {
		t.Fatalf("message content is not json: %q", messages[0].Content[0].Text)
	}
	if notice["type"] != "mailbox_hint" || notice["content"] != nil {
		t.Fatalf("notice = %#v", notice)
	}
	mail := readGatewayMailbox(t, ctx, mem, conversation.ID, "main", messageID)
	if mail.Metadata["need_reply"] != false || mail.Content[0].Text != "已收到" {
		t.Fatalf("mailbox message = %#v", mail)
	}
}

func TestDeliverUserMessageToGroupStartsEachParticipant(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	settings, err := mem.GetSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.Company.Owner = domain.OwnerProfile{Name: "路总", Title: "董事长", Locked: true}
	if err := mem.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	conversation := seedGatewayConversation(t, ctx, mem)
	inbox := runtime.NewMemoryAgentInbox()
	service := &Service{Store: mem, Inbox: inbox, Runtime: &runtime.Runtime{Store: mem}}
	service.StartRun = func(domain.ID, runtime.RunInput) {}

	result, err := service.DeliverUserMessage(ctx, conversation.ID, "group", []domain.ContentBlock{{Type: domain.ContentText, Text: "大家同步一下进展"}}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if result.Message.AgentID != "group" || result.RunID == "" {
		t.Fatalf("result = %#v", result)
	}
	messages, err := mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 2 {
		t.Fatalf("messages = %#v", messages)
	}
	seen := map[string]int{}
	for _, message := range messages {
		seen[message.AgentID]++
	}
	if seen["main"] != 1 || seen["general-1"] != 1 {
		t.Fatalf("seen messages = %#v", seen)
	}
	for _, message := range messages {
		if message.Content[0].Text != "大家同步一下进展" {
			t.Fatalf("group trigger = %#v", message)
		}
		turn, turnErr := mem.GetConversationTurn(ctx, message.TurnID)
		if turnErr != nil || turn.Source.Channel != "group" || turn.Source.SourceMessageID != result.Message.ID || turn.Source.SenderName != "我" {
			t.Fatalf("turn = %#v, err = %v", turn, turnErr)
		}
	}
	runs, err := mem.ListRunsByConversation(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 {
		t.Fatalf("runs = %#v", runs)
	}
}

func TestDeliverUserMessageWithPluginMentionsCopiesGroupTriggers(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, memory)
	service := &Service{Store: memory, Runtime: &runtime.Runtime{Store: memory}}
	service.StartRun = func(domain.ID, runtime.RunInput) {}
	mentions := []domain.PluginMention{{Kind: domain.PluginMentionPlugin, PluginID: "computer-use", PluginName: "Computer Use"}}

	result, err := service.DeliverUserMessageWithPluginMentions(ctx, conversation.ID, "group", []domain.ContentBlock{{Type: domain.ContentText, Text: "操作桌面"}}, mentions, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Message.PluginMentions) != 1 || result.Message.PluginMentions[0].PluginID != "computer-use" {
		t.Fatalf("公开群消息缺少插件引用: %#v", result.Message)
	}
	messages, err := memory.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != len(conversation.Participants) {
		t.Fatalf("群聊触发消息数量错误: %#v", messages)
	}
	for _, message := range messages {
		if len(message.PluginMentions) != 1 || message.PluginMentions[0].PluginID != "computer-use" {
			t.Fatalf("员工触发消息没有复制插件引用: %#v", message)
		}
	}
}

func TestDeliverUserGroupMessageMergesIntoRunningParticipantsInbox(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	inbox := runtime.NewMemoryAgentInbox()
	service := &Service{Store: mem, Inbox: inbox, Runtime: &runtime.Runtime{Store: mem}}
	service.StartRun = func(domain.ID, runtime.RunInput) {}
	seedRunningGatewayTurn(t, ctx, mem, conversation.ID, "main", "run-main")
	seedRunningGatewayTurn(t, ctx, mem, conversation.ID, "general-1", "run-general")

	result, err := service.DeliverUserMessage(ctx, conversation.ID, "group", []domain.ContentBlock{{Type: domain.ContentText, Text: "运行中补充群消息"}}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if result.RunID == "" || result.Message.ID == "" {
		t.Fatalf("result = %#v", result)
	}
	runs, err := mem.ListRunsByConversation(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 {
		t.Fatalf("运行中群消息不得创建额外 Run：%#v", runs)
	}
	messages, err := mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 2 {
		t.Fatalf("运行中群消息不得创建顶层触发消息：%#v", messages)
	}
	for _, agentID := range []string{"main", "general-1"} {
		queued := drainGatewayInbox(t, ctx, inbox, conversation.ID, agentID)
		if len(queued) != 1 || queued[0].Mode != domain.AgentInboxModeQueued || !queued[0].ContextOnly {
			t.Fatalf("%s inbox = %#v", agentID, queued)
		}
		if queued[0].Metadata["display_content"] != "运行中补充群消息" || queued[0].Metadata["source_message_id"] != result.Message.ID {
			t.Fatalf("%s inbox metadata = %#v", agentID, queued[0].Metadata)
		}
	}
}

func TestWakeAgentInboxStartsOneHiddenTurnAfterActiveRunFinishes(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	inbox := runtime.NewMemoryAgentInbox()
	service := &Service{Store: mem, Inbox: inbox, Runtime: &runtime.Runtime{Store: mem}}
	turnID := seedRunningGatewayTurn(t, ctx, mem, conversation.ID, "main", "run-main")
	started := make(chan runtime.RunInput, 2)
	service.StartRun = func(_ domain.ID, input runtime.RunInput) { started <- input }
	now := time.Now().UTC()
	if err := inbox.AddInboxMessage(ctx, domain.AgentInboxMessage{
		ID: "inbox-race", ConversationID: conversation.ID, AgentID: "main", Role: domain.RoleUser,
		Content: "最终 Drain 后到达", Source: domain.AgentInboxSourceSocialGroupMessage,
		Mode: domain.AgentInboxModeQueued, ContextOnly: true, AvailableAt: now, CreatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	service.WakeAgentInbox(conversation, "main", "", domain.AgentInboxModeQueued)
	completeGatewayTurn(t, ctx, mem, turnID, "run-main")

	select {
	case input := <-started:
		if input.TurnID == "" || input.RunID == "run-main" {
			t.Fatalf("hidden wake input = %#v", input)
		}
		turn, err := mem.GetConversationTurn(ctx, input.TurnID)
		if err != nil {
			t.Fatal(err)
		}
		messages, err := mem.ListMessages(ctx, conversation.ID)
		if err != nil {
			t.Fatal(err)
		}
		foundVisibleNotice := false
		for _, message := range messages {
			if message.TurnID == turn.ID && !message.ContextOnly && message.Notice != nil && message.Notice.Title == "收到新消息" {
				foundVisibleNotice = true
			}
		}
		if !foundVisibleNotice {
			t.Fatalf("Mailbox 唤醒轮次必须显示不含正文的来源提示：turn=%#v messages=%#v", turn, messages)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Inbox 唤醒守卫没有在当前 Run 完成后创建新轮次")
	}

	select {
	case duplicate := <-started:
		t.Fatalf("同一批 Inbox 不得重复唤醒：%#v", duplicate)
	case <-time.After(350 * time.Millisecond):
	}
	_ = drainGatewayInbox(t, ctx, inbox, conversation.ID, "main")
}

func TestSteerWakeGuardDoesNotWakeSilentMessages(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	inbox := runtime.NewMemoryAgentInbox()
	service := &Service{Store: mem, Inbox: inbox, Runtime: &runtime.Runtime{Store: mem}}
	activeTurnID := seedRunningGatewayTurn(t, ctx, mem, conversation.ID, "main", "run-active")
	started := make(chan runtime.RunInput, 1)
	service.StartRun = func(_ domain.ID, input runtime.RunInput) { started <- input }
	now := time.Now().UTC()
	for _, entry := range []domain.AgentInboxMessage{
		{ID: "silent-message", ConversationID: conversation.ID, AgentID: "main", Role: domain.RoleUser, Content: "静默消息", Mode: domain.AgentInboxModeSilent, ContextOnly: true, AvailableAt: now, CreatedAt: now},
		{ID: "urgent-steer", ConversationID: conversation.ID, AgentID: "main", Role: domain.RoleUser, Content: "紧急消息", Mode: domain.AgentInboxModeSteer, ContextOnly: true, AvailableAt: now, CreatedAt: now},
	} {
		if err := inbox.AddInboxMessage(ctx, entry); err != nil {
			t.Fatal(err)
		}
	}
	service.WakeAgentInbox(conversation, "main", "", domain.AgentInboxModeSteer)
	urgent, err := inbox.Claim(ctx, conversation.ID, "main", domain.AgentInboxModeSteer)
	if err != nil || len(urgent.Entries) != 1 {
		t.Fatalf("steer batch=%#v err=%v", urgent, err)
	}
	if err := inbox.Ack(ctx, urgent.ClaimID); err != nil {
		t.Fatal(err)
	}
	completeGatewayTurn(t, ctx, mem, activeTurnID, "run-active")

	select {
	case input := <-started:
		t.Fatalf("steer 已被当前 Run 消费后，不应带醒 silent：%#v", input)
	case <-time.After(450 * time.Millisecond):
	}
	pending, err := inbox.HasPending(ctx, conversation.ID, "main", domain.AgentInboxModeSilent)
	if err != nil || !pending {
		t.Fatalf("silent pending=%v err=%v", pending, err)
	}
	_ = drainGatewayInbox(t, ctx, inbox, conversation.ID, "main")
}

func TestDeliverUserMessageToCompanyGroupUsesOwnerIdentity(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	settings, err := mem.GetSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.Company.Owner = domain.OwnerProfile{Name: "路总", Title: "董事长", Locked: true}
	if err := mem.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	conversation := seedAssistantConversation(t, ctx, mem)
	inbox := runtime.NewMemoryAgentInbox()
	service := &Service{Store: mem, Inbox: inbox, Runtime: &runtime.Runtime{Store: mem}}
	service.StartRun = func(domain.ID, runtime.RunInput) {}

	_, err = service.DeliverUserMessage(ctx, conversation.ID, "group", []domain.ContentBlock{{Type: domain.ContentText, Text: "同步公司事项"}}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	messages, err := mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 {
		t.Fatalf("messages = %#v", messages)
	}
	turn, turnErr := mem.GetConversationTurn(ctx, messages[0].TurnID)
	if turnErr != nil || turn.Source.Channel != "group" || turn.Source.Kind != domain.ConversationTurnSourceHuman {
		t.Fatalf("turn = %#v, err = %v", turn, turnErr)
	}
}

func TestDeliverGroupMessageBroadcastsToOtherParticipants(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation := seedGatewayConversation(t, ctx, mem)
	conversation.Participants = append(conversation.Participants, domain.ConversationAgent{ID: "plan-1", Type: "plan", Name: "Planner", JoinedAt: time.Now().UTC()})
	if err := mem.UpdateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	rt := &runtime.Runtime{Store: mem}
	inbox := runtime.NewMemoryAgentInbox()
	service := &Service{Store: mem, Events: bus, Inbox: inbox, Runtime: rt}

	groupMessageID, runIDs, err := service.DeliverGroupMessage(ctx, conversation.ID, "run-main", domain.AgentConfig{ID: "main", Name: "Main"}, "大家看一下方案", map[string]any{"need_reply": true}, domain.MessageUrgencyQueued, []domain.MessageRecipient{{Kind: domain.MessageRecipientAll}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if groupMessageID == "" || len(runIDs) != 2 {
		t.Fatalf("groupMessageID=%s runIDs=%#v", groupMessageID, runIDs)
	}
	messages, err := mem.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 2 {
		t.Fatalf("messages = %#v", messages)
	}
	for _, message := range messages {
		if message.AgentID == "main" {
			t.Fatalf("sender should not receive group notice: %#v", messages)
		}
		var notice map[string]any
		if err := json.Unmarshal([]byte(message.Content[0].Text), &notice); err != nil {
			t.Fatalf("message content is not json: %q", message.Content[0].Text)
		}
		if notice["type"] != "mailbox_hint" || notice["delivery_mode"] != "queued" || notice["content"] != nil {
			t.Fatalf("notice = %#v", notice)
		}
		mail := readGatewayMailbox(t, ctx, mem, conversation.ID, message.AgentID, groupMessageID)
		if mail.ID != groupMessageID || mail.Content[0].Text != "大家看一下方案" {
			t.Fatalf("mailbox message = %#v", mail)
		}
	}
	events := bus.Events()
	deliveredEvent, ok := findGatewayEvent(events, domain.EventAgentMessageDelivered)
	if !ok {
		t.Fatalf("events = %#v", events)
	}
	payload, ok := deliveredEvent.Payload.(map[string]any)
	if !ok || payload["direction"] != "outbound" || payload["scope"] != "group" || payload["groupMessageId"] != groupMessageID {
		t.Fatalf("event payload = %#v", deliveredEvent.Payload)
	}
	messageIDs, ok := payload["messageIds"].(map[string]any)
	if !ok || messageIDs["general-1"] == "" || messageIDs["plan-1"] == "" {
		t.Fatalf("message ids = %#v", payload["messageIds"])
	}
}

func TestDeliverGroupMessageWithoutRecipientsSilentlyDeliversToEveryMember(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	inbox := runtime.NewMemoryAgentInbox()
	service := &Service{Store: mem, Inbox: inbox, Runtime: &runtime.Runtime{Store: mem}}
	service.StartRun = func(domain.ID, runtime.RunInput) { t.Fatal("未点名群成员不应主动启动 Run") }
	messageID, runIDs, err := service.DeliverGroupMessage(ctx, conversation.ID, "run-main", domain.AgentConfig{ID: "main", Name: "Main"}, "仅保存", nil, domain.MessageUrgencyQueued, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(runIDs) != 0 {
		t.Fatalf("runIDs = %#v", runIDs)
	}
	batch, err := inbox.Claim(ctx, conversation.ID, "general-1", domain.AgentInboxModeSilent)
	if err != nil || len(batch.Entries) != 1 {
		t.Fatalf("silent inbox=%#v err=%v", batch, err)
	}
	var hint map[string]any
	if err := json.Unmarshal([]byte(batch.Entries[0].Content), &hint); err != nil || hint["delivery_mode"] != "silent" {
		t.Fatalf("hint=%#v err=%v", hint, err)
	}
	mail := readGatewayMailbox(t, ctx, mem, conversation.ID, "general-1", messageID)
	if mail.Content[0].Text != "仅保存" {
		t.Fatalf("mailbox message = %#v", mail)
	}
}

func TestDeliverGroupMessageOnlySteersPriorityRecipients(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	conversation.Participants[1].EmployeeID = "emp-general"
	conversation.Participants = append(conversation.Participants, domain.ConversationAgent{ID: "plan-1", Type: "plan", Name: "Planner", EmployeeID: "emp-plan", JoinedAt: time.Now().UTC()})
	if err := mem.UpdateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	inbox := runtime.NewMemoryAgentInbox()
	service := &Service{Store: mem, Inbox: inbox, Runtime: &runtime.Runtime{Store: mem}}
	seedRunningGatewayTurn(t, ctx, mem, conversation.ID, "general-1", "run-general")
	seedRunningGatewayTurn(t, ctx, mem, conversation.ID, "plan-1", "run-plan")

	_, runIDs, err := service.DeliverGroupMessage(ctx, conversation.ID, "run-main", domain.AgentConfig{ID: "main", Name: "Main"}, "紧急提醒傅舟", nil, domain.MessageUrgencySteer, []domain.MessageRecipient{{Kind: domain.MessageRecipientEmployee, EmployeeID: "emp-general"}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(runIDs) != 0 {
		t.Fatalf("运行中的群成员不应立即创建新 Run：%#v", runIDs)
	}
	priorityBatch, err := inbox.Claim(ctx, conversation.ID, "general-1", domain.AgentInboxModeSteer)
	if err != nil {
		t.Fatal(err)
	}
	priority := priorityBatch.Entries
	if len(priority) != 1 || priority[0].Mode != domain.AgentInboxModeSteer {
		t.Fatalf("重点通知对象 inbox = %#v", priority)
	}
	ordinaryBatch, err := inbox.Claim(ctx, conversation.ID, "plan-1", domain.AgentInboxModeSilent)
	if err != nil {
		t.Fatal(err)
	}
	ordinary := ordinaryBatch.Entries
	if len(ordinary) != 1 || ordinary[0].Mode != domain.AgentInboxModeSilent {
		t.Fatalf("普通群成员 inbox = %#v", ordinary)
	}
}

func TestDeliverAgentGroupMessageMergesIntoRunningRecipientsInbox(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	conversation := seedGatewayConversation(t, ctx, mem)
	conversation.Participants = append(conversation.Participants, domain.ConversationAgent{ID: "plan-1", Type: "plan", Name: "Planner", JoinedAt: time.Now().UTC()})
	if err := mem.UpdateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	inbox := runtime.NewMemoryAgentInbox()
	service := &Service{Store: mem, Events: events.NewMemoryBus(), Inbox: inbox, Runtime: &runtime.Runtime{Store: mem}}
	service.StartRun = func(domain.ID, runtime.RunInput) {}
	seedRunningGatewayTurn(t, ctx, mem, conversation.ID, "general-1", "run-general")
	seedRunningGatewayTurn(t, ctx, mem, conversation.ID, "plan-1", "run-plan")

	groupMessageID, runIDs, err := service.DeliverGroupMessage(ctx, conversation.ID, "run-main", domain.AgentConfig{ID: "main", Name: "Main"}, "运行中补充方案", nil, domain.MessageUrgencyQueued, []domain.MessageRecipient{{Kind: domain.MessageRecipientAll}}, "")
	if err != nil {
		t.Fatal(err)
	}
	if groupMessageID == "" || len(runIDs) != 0 {
		t.Fatalf("groupMessageID=%s runIDs=%#v", groupMessageID, runIDs)
	}
	runs, err := mem.ListRunsByConversation(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 {
		t.Fatalf("Agent 群消息不得为运行中接收者创建额外 Run：%#v", runs)
	}
	for _, agentID := range []string{"general-1", "plan-1"} {
		queued := drainGatewayInbox(t, ctx, inbox, conversation.ID, agentID)
		if len(queued) != 1 || queued[0].Metadata["source_message_id"] != groupMessageID || strings.Contains(queued[0].Content, "运行中补充方案") || !queued[0].ContextOnly {
			t.Fatalf("%s inbox = %#v", agentID, queued)
		}
	}
}

func TestDeliverCompanyMessageToEmployeeRejectsLeaderToLeader(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	source := seedEmployeeRoutedConversation(t, ctx, mem, "conv-a", "dev-a", "开发一组", "main-a", "emp-leader-a", true)
	_ = seedEmployeeRoutedConversation(t, ctx, mem, "conv-b", "dev-b", "开发二组", "main-b", "emp-leader-b", true)
	inbox := runtime.NewMemoryAgentInbox()
	service := &Service{Store: mem, Events: bus, Inbox: inbox, Runtime: &runtime.Runtime{Store: mem}}

	_, _, err := service.DeliverCompanyMessageToEmployee(ctx, source.ID, "run-main-a", domain.AgentConfig{ID: "main-a", Name: "一组负责人"}, "emp-leader-b", "团队负责人", "同步一下接口风险", map[string]any{"need_reply": true}, domain.MessageUrgencyQueued, "")
	if err == nil {
		t.Fatal("expected error for leader-to-leader cross-team message, got nil")
	}
}

func TestDeliverCompanyMessageToEmployeeIncludesContentDirectly(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	source := seedEmployeeRoutedConversation(t, ctx, mem, "conv-company", "company", "董事长办公室", "assistant-1", "emp-assistant", false)
	target := seedEmployeeRoutedConversation(t, ctx, mem, "conv-dev", "dev", "开发团队", "main-dev", "emp-leader", true)
	assistant, err := mem.GetEmployee(ctx, "emp-assistant")
	if err != nil {
		t.Fatal(err)
	}
	assistant.Role = domain.EmployeeRoleExecutiveAssistant
	assistant.Title = "董事长助理"
	if err := mem.UpdateEmployee(ctx, assistant); err != nil {
		t.Fatal(err)
	}
	service := &Service{Store: mem, Events: bus, Inbox: runtime.NewMemoryAgentInbox(), Runtime: &runtime.Runtime{Store: mem}}
	service.StartRun = func(domain.ID, runtime.RunInput) {}

	messageID, runID, err := service.DeliverCompanyMessageToEmployee(ctx, source.ID, "run-assistant", domain.AgentConfig{ID: "assistant-1", Name: "董事长助理"}, "emp-leader", "团队负责人", "请汇报本周风险", map[string]any{"need_reply": true}, domain.MessageUrgencyQueued, "")
	if err != nil {
		t.Fatal(err)
	}
	if messageID == "" || runID == "" {
		t.Fatalf("messageID=%s runID=%s", messageID, runID)
	}
	messages, err := mem.ListMessages(ctx, target.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 {
		t.Fatalf("messages = %#v", messages)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(messages[0].Content[0].Text), &payload); err != nil {
		t.Fatalf("company message is not JSON: %q", messages[0].Content[0].Text)
	}
	if payload["type"] != "mailbox_hint" || payload["content"] != nil {
		t.Fatalf("company runtime hint = %#v", payload)
	}
	mail := readGatewayMailbox(t, ctx, mem, target.ID, "main-dev", messageID)
	if mail.Content[0].Text != "请汇报本周风险" || mail.Metadata["need_reply"] != true {
		t.Fatalf("company mailbox message = %#v", mail)
	}
	if instruction, ok := mail.Metadata["instruction"].(string); !ok || !containsAll(instruction, "send_message", "target_id=emp-assistant") {
		t.Fatalf("reply instruction = %#v", mail.Metadata["instruction"])
	}
	deliveredEvent, ok := findGatewayEvent(bus.Events(), domain.EventAgentMessageDelivered)
	if !ok || deliveredEvent.ConversationID != source.ID || deliveredEvent.RunID != "run-assistant" {
		t.Fatalf("company delivery event must belong to source run: %#v", deliveredEvent)
	}
	eventPayload, ok := deliveredEvent.Payload.(map[string]any)
	if !ok || eventPayload["direction"] != "outbound" || eventPayload["scope"] != "company" {
		t.Fatalf("company delivery payload = %#v", deliveredEvent.Payload)
	}
}

func findGatewayEvent(events []domain.Event, eventType domain.EventType) (domain.Event, bool) {
	for _, event := range events {
		if event.Type == eventType {
			return event, true
		}
	}
	return domain.Event{}, false
}

func containsAll(text string, values ...string) bool {
	for _, value := range values {
		if !strings.Contains(text, value) {
			return false
		}
	}
	return true
}

func TestDeliverCompanyMessageToEmployeeBlocksEmployeeCrossTeam(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	source := seedEmployeeRoutedConversation(t, ctx, mem, "conv-a", "dev-a", "开发一组", "worker-a", "emp-worker-a", false)
	seedEmployeeRoutedConversation(t, ctx, mem, "conv-b", "dev-b", "开发二组", "main-b", "emp-leader-b", true)
	service := &Service{Store: mem, Inbox: runtime.NewMemoryAgentInbox(), Runtime: &runtime.Runtime{Store: mem}}

	_, _, err := service.DeliverCompanyMessageToEmployee(ctx, source.ID, "run-worker-a", domain.AgentConfig{ID: "worker-a", Name: "一组员工"}, "emp-leader-b", "团队负责人", "我想直接找你", nil, domain.MessageUrgencyQueued, "")
	if err == nil {
		t.Fatal("expected cross-team permission error")
	}
}

func TestDeliverCompanyMessageToEmployeeRejectsMismatchedName(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemoryStore()
	source := seedEmployeeRoutedConversation(t, ctx, mem, "conv-a", "dev-a", "开发一组", "main-a", "emp-leader-a", true)
	seedEmployeeRoutedConversation(t, ctx, mem, "conv-b", "dev-b", "开发二组", "main-b", "emp-leader-b", true)
	service := &Service{Store: mem, Inbox: runtime.NewMemoryAgentInbox(), Runtime: &runtime.Runtime{Store: mem}}

	_, _, err := service.DeliverCompanyMessageToEmployee(ctx, source.ID, "run-main-a", domain.AgentConfig{ID: "main-a", Name: "一组负责人"}, "emp-leader-b", "张三", "同步一下接口风险", nil, domain.MessageUrgencyQueued, "")
	if err == nil {
		t.Fatal("expected employee name mismatch error")
	}
}

func seedGatewayConversation(t *testing.T, ctx context.Context, mem *store.MemoryStore) domain.Conversation {
	t.Helper()
	return seedGatewayConversationInStore(t, ctx, mem)
}

func seedRunningGatewayTurn(t *testing.T, ctx context.Context, mem *store.MemoryStore, conversationID domain.ID, agentID string, runID domain.ID) domain.ID {
	t.Helper()
	now := time.Now().UTC()
	turnID := domain.ID("turn-" + string(runID))
	message := domain.Message{ID: domain.ID("msg-" + string(runID)), ConversationID: conversationID, AgentID: agentID, Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "运行中任务"}}, CreatedAt: now}
	turn := domain.ConversationTurn{ID: turnID, ConversationID: conversationID, AgentID: agentID, Status: domain.RunRunning, Source: domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceHuman, Channel: "chat", SourceMessageID: message.ID}, CreatedAt: now, StartedAt: now}
	if err := mem.CreateConversationTurnWithMessage(ctx, turn, message); err != nil {
		t.Fatal(err)
	}
	if err := mem.CreateRun(ctx, domain.Run{ID: runID, ConversationID: conversationID, AgentID: agentID, TurnID: turnID, Status: domain.RunRunning, CreatedAt: now, StartedAt: now}); err != nil {
		t.Fatal(err)
	}
	return turnID
}

func completeGatewayTurn(t *testing.T, ctx context.Context, mem *store.MemoryStore, turnID, runID domain.ID) {
	t.Helper()
	finishedAt := time.Now().UTC()
	run, err := mem.GetRun(ctx, runID)
	if err != nil {
		t.Fatal(err)
	}
	run.Status, run.FinishedAt = domain.RunCompleted, finishedAt
	if err := mem.UpdateRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	turn, err := mem.GetConversationTurn(ctx, turnID)
	if err != nil {
		t.Fatal(err)
	}
	turn.Status, turn.FinishedAt = domain.RunCompleted, finishedAt
	if err := mem.UpdateConversationTurn(ctx, turn); err != nil {
		t.Fatal(err)
	}
}

func seedEmployeeRoutedConversation(t *testing.T, ctx context.Context, mem *store.MemoryStore, conversationID domain.ID, teamID string, teamName string, participantID string, employeeID domain.ID, leader bool) domain.Conversation {
	t.Helper()
	now := time.Now().UTC()
	role := domain.EmployeeRoleEmployee
	title := "员工"
	if leader {
		role = domain.EmployeeRoleTeamLeader
		title = "团队负责人"
	}
	conversation := domain.Conversation{
		ID:       conversationID,
		Kind:     domain.ConversationKindTeam,
		Title:    teamName,
		ThreadID: domain.ID("thread-" + string(conversationID)),
		Team: domain.ConversationTeam{
			TemplateID:      teamID,
			Name:            teamName,
			LeaderAgentType: "main",
			AgentTypes:      []domain.TeamAgentConfig{{Type: "main"}},
		},
		Participants: []domain.ConversationAgent{{
			ID:         participantID,
			EmployeeID: string(employeeID),
			Type:       "main",
			Name:       title,
			IsLeader:   leader,
			JoinedAt:   now,
		}},
		WorkspacePath: "/tmp/" + teamID,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := mem.CreateEmployee(ctx, domain.Employee{
		ID:             employeeID,
		AgentType:      "main",
		ParticipantID:  participantID,
		ConversationID: conversation.ID,
		WorkspacePath:  conversation.WorkspacePath,
		TeamID:         teamID,
		TeamName:       teamName,
		Name:           title,
		Title:          title,
		Role:           role,
		Status:         domain.EmployeeStatusActive,
		CreatedAt:      now,
		UpdatedAt:      now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	return conversation
}

func seedGatewayConversationInStore(t *testing.T, ctx context.Context, conversationStore store.Store) domain.Conversation {
	t.Helper()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:       "conv-1",
		Kind:     domain.ConversationKindTeam,
		Title:    "测试会话",
		ThreadID: "thread-1",
		Team: domain.ConversationTeam{
			TemplateID:      "dev",
			Name:            "内置团队",
			LeaderAgentType: "main",
			AgentTypes:      []domain.TeamAgentConfig{{Type: "main"}, {Type: "general"}},
		},
		Participants: []domain.ConversationAgent{
			{ID: "main", Type: "main", Name: "Main", IsLeader: true, JoinedAt: now},
			{ID: "general-1", Type: "general", Name: "通用工程师", JoinedAt: now},
		},
		WorkspacePath: "/tmp/project",
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := conversationStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	return conversation
}

func seedAssistantConversation(t *testing.T, ctx context.Context, mem *store.MemoryStore) domain.Conversation {
	t.Helper()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:       "conv-company",
		Kind:     domain.ConversationKindCompany,
		Title:    "董事长办公室",
		ThreadID: "thread-company",
		Participants: []domain.ConversationAgent{
			{ID: "assistant-1", Type: "executive_assistant", Name: "林知夏", JoinedAt: now},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := mem.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	return conversation
}

func drainGatewayInbox(t *testing.T, ctx context.Context, inbox *runtime.MemoryAgentInbox, conversationID domain.ID, agentID string) []domain.AgentInboxMessage {
	t.Helper()
	batch, err := inbox.Claim(ctx, conversationID, agentID, domain.AgentInboxModeQueued)
	if err != nil {
		t.Fatal(err)
	}
	if batch.ClaimID != "" {
		if err := inbox.Ack(ctx, batch.ClaimID); err != nil {
			t.Fatal(err)
		}
	}
	return batch.Entries
}

func readGatewayMailbox(t *testing.T, ctx context.Context, st store.Store, conversationID domain.ID, agentID string, messageID domain.ID) domain.MailboxMessage {
	t.Helper()
	batch, err := st.ClaimMailboxMessages(ctx, conversationID, agentID, []domain.ID{messageID}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	defer st.ReleaseMailboxReadClaim(context.Background(), batch.ClaimID)
	if len(batch.Messages) != 1 {
		t.Fatalf("mailbox messages = %#v", batch.Messages)
	}
	return batch.Messages[0]
}
