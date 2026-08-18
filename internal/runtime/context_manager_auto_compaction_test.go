package runtime

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/agent"
	"nocode_go/internal/domain"
	"nocode_go/internal/llm"
	"nocode_go/internal/store"
)

func TestAutomaticContextCompressionPersistsAndReusesCurrentRunCheckpoint(t *testing.T) {
	client := &scriptedClient{streams: [][]llm.Chunk{{
		{Type: llm.ChunkText, Text: "自动压缩摘要"},
		{Type: llm.ChunkDone},
	}}}
	manager, runtime, state, memoryStore, rawMessages := automaticCompressionFixture(t, client)

	first, err := manager.ModelMessages(context.Background(), runtime, state)
	if err != nil {
		t.Fatal(err)
	}
	if client.calls != 1 {
		t.Fatalf("摘要模型调用次数 = %d, want 1", client.calls)
	}
	if !messageTextContains(first, "自动压缩摘要") || messageTextContains(first, "very-old-context") {
		t.Fatalf("首次压缩后上下文不正确: %#v", idsOfMessages(first))
	}
	compaction, err := memoryStore.GetAgentContextCompaction(context.Background(), state.Conversation.ID, state.AgentConfig.ID)
	if err != nil {
		t.Fatal(err)
	}
	if compaction.Summary != "自动压缩摘要" || compaction.ThroughMessageID == "" || compaction.RetainedModelCalls != 10 {
		t.Fatalf("checkpoint = %#v", compaction)
	}
	storedMessages, err := memoryStore.ListMessages(context.Background(), state.Conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(storedMessages) != len(rawMessages) || !messageIDExists(storedMessages, compaction.ThroughMessageID) {
		t.Fatalf("原始消息被改写: stored=%d raw=%d through=%s", len(storedMessages), len(rawMessages), compaction.ThroughMessageID)
	}

	second, err := manager.ModelMessages(context.Background(), runtime, state)
	if err != nil {
		t.Fatal(err)
	}
	if client.calls != 1 {
		t.Fatalf("同一 run 重复生成摘要, calls=%d", client.calls)
	}
	if !messageTextContains(second, "自动压缩摘要") || messageTextContains(second, "very-old-context") {
		t.Fatalf("后续模型调用恢复了旧上下文: %#v", idsOfMessages(second))
	}
	if state.RunContextSnapshot.SourceMessageCount != len(state.Messages) {
		t.Fatalf("source message count = %d, want %d", state.RunContextSnapshot.SourceMessageCount, len(state.Messages))
	}
	events, err := memoryStore.ListRunEvents(context.Background(), state.Run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !hasRuntimeEvent(events, domain.EventRuntimeAutoCompactStart) || !hasRuntimeEvent(events, domain.EventRuntimeAutoCompactDone) {
		t.Fatalf("自动压缩事件不完整: %#v", events)
	}
	done := findRuntimeEvent(events, domain.EventRuntimeAutoCompactDone)
	payload, _ := done.Payload.(map[string]any)
	if persisted, _ := payload["persisted"].(bool); !persisted {
		t.Fatalf("完成事件未标记持久化: %#v", payload)
	}

	reloadedRuntime := &Runtime{
		LLM: client, Store: memoryStore, EventLog: memoryStore,
		DefaultModel: "test-model", ContextWindow: 2_000,
	}
	reloadedAgent, err := reloadedRuntime.SessionManager().GetAgent(context.Background(), state.Conversation.ID, agent.Options{AgentID: state.AgentConfig.ID})
	if err != nil {
		t.Fatal(err)
	}
	_, _, reloadedMessages := reloadedAgent.Snapshot()
	if !messageTextContains(reloadedMessages, "自动压缩摘要") || messageTextContains(reloadedMessages, "very-old-context") {
		t.Fatalf("新 Runtime 未从 checkpoint 恢复: %#v", idsOfMessages(reloadedMessages))
	}
}

func TestAutomaticContextCompressionKeepsMessageArrivingDuringSummary(t *testing.T) {
	client := &automaticCompressionGateClient{started: make(chan struct{}, 1), release: make(chan struct{})}
	manager, runtime, state, memoryStore, _ := automaticCompressionFixture(t, client)
	type compressionOutcome struct {
		messages []domain.Message
		err      error
	}
	outcomes := make(chan compressionOutcome, 1)
	go func() {
		messages, err := manager.ModelMessages(context.Background(), runtime, state)
		outcomes <- compressionOutcome{messages: messages, err: err}
	}()
	select {
	case <-client.started:
	case <-time.After(3 * time.Second):
		t.Fatal("自动压缩未进入摘要模型")
	}
	concurrentMessage := domain.Message{
		ID: "auto-message-during-summary", ConversationID: state.Conversation.ID, AgentID: state.AgentConfig.ID,
		Role: domain.RoleUser, Content: textContent("自动压缩期间新到的消息"), CreatedAt: time.Now().UTC(),
	}
	if err := memoryStore.AddMessage(context.Background(), concurrentMessage); err != nil {
		t.Fatal(err)
	}
	close(client.release)
	outcome := <-outcomes
	if outcome.err != nil {
		t.Fatal(outcome.err)
	}
	if !messageTextContains(outcome.messages, "并发消息摘要") {
		t.Fatalf("自动压缩结果缺少摘要: %#v", idsOfMessages(outcome.messages))
	}

	reloadedRuntime := &Runtime{LLM: client, Store: memoryStore, EventLog: memoryStore, DefaultModel: "test-model", ContextWindow: 2_000}
	reloadedAgent, err := reloadedRuntime.SessionManager().GetAgent(context.Background(), state.Conversation.ID, agent.Options{AgentID: state.AgentConfig.ID})
	if err != nil {
		t.Fatal(err)
	}
	_, _, reloadedMessages := reloadedAgent.Snapshot()
	if !messageIDExists(reloadedMessages, concurrentMessage.ID) {
		t.Fatalf("压缩期间新消息未被 checkpoint 之后的视图保留: %#v", idsOfMessages(reloadedMessages))
	}
}

func TestAutomaticContextCompressionRetryUsesInstalledCheckpoint(t *testing.T) {
	client := &automaticCompressionRetryClient{}
	_, runtime, state, _, _ := automaticCompressionFixture(t, client)
	runtime.Limits.MaxModelRetries = 1

	originalBaseDelay := modelRetryBaseDelay
	originalMaxDelay := modelRetryMaxDelay
	originalJitter := modelRetryJitter
	modelRetryBaseDelay = time.Millisecond
	modelRetryMaxDelay = time.Millisecond
	modelRetryJitter = func(minDelay, maxDelay time.Duration) time.Duration { return minDelay }
	t.Cleanup(func() {
		modelRetryBaseDelay = originalBaseDelay
		modelRetryMaxDelay = originalMaxDelay
		modelRetryJitter = originalJitter
	})

	turn, err := runtime.runModelTurn(context.Background(), state)
	if err != nil {
		t.Fatal(err)
	}
	if turn.Text != "重试成功" {
		t.Fatalf("模型返回 = %q", turn.Text)
	}
	if client.calls != 3 {
		t.Fatalf("调用次数 = %d, want 3（一次摘要、一次失败、一次重试）", client.calls)
	}
	if len(client.requests) != 3 {
		t.Fatalf("requests = %d, want 3", len(client.requests))
	}
	for index, request := range client.requests[1:] {
		if !messageTextContains(request.Messages, "自动重试摘要") || messageTextContains(request.Messages, "very-old-context") {
			t.Fatalf("第 %d 次主模型请求未复用 checkpoint: %#v", index+1, idsOfMessages(request.Messages))
		}
	}
}

func TestAutomaticContextCompressionFallbackOnlyUpdatesCurrentRun(t *testing.T) {
	client := &countingStreamErrorClient{err: errors.New("summary unavailable")}
	manager, runtime, state, memoryStore, _ := automaticCompressionFixture(t, client)

	messages, err := manager.ModelMessages(context.Background(), runtime, state)
	if err != nil {
		t.Fatal(err)
	}
	if !messageTextContains(messages, "早期上下文已省略") || messageTextContains(messages, "very-old-context") {
		t.Fatalf("摘要失败后未安装当前 run 兜底视图: %#v", idsOfMessages(messages))
	}
	if _, err := memoryStore.GetAgentContextCompaction(context.Background(), state.Conversation.ID, state.AgentConfig.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("失败占位符不应持久化: %v", err)
	}
	if client.calls != 3 {
		t.Fatalf("摘要重试次数 = %d, want 3", client.calls)
	}
	if !messageTextContains(state.RunContextSnapshot.Messages, "早期上下文已省略") {
		t.Fatalf("当前 run 冻结视图未更新: %#v", state.RunContextSnapshot.Messages)
	}
}

func TestAutomaticContextCompressionToolPruneOnlyUpdatesCurrentRun(t *testing.T) {
	ctx := context.Background()
	memoryStore := store.NewMemoryStore()
	conversation := domain.Conversation{ID: "conv-auto-prune", WorkspacePath: t.TempDir(), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	if err := memoryStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	messages := make([]domain.Message, 0, 25)
	for index := 0; index < 12; index++ {
		assistantMessage := domain.Message{
			ID: domain.ID(fmt.Sprintf("prune-assistant-%02d", index)), ConversationID: conversation.ID, AgentID: "agent-prune",
			Role: domain.RoleAssistant, Content: textContent(fmt.Sprintf("助手回答 %02d", index)), CreatedAt: time.Now().UTC(),
		}
		if index == 0 {
			assistantMessage.ToolCalls = []domain.ToolCall{{ID: "prune-call", Name: "read"}}
		}
		messages = append(messages, assistantMessage)
		if index == 0 {
			oldOutput := strings.Repeat("old-tool-output ", 16_000)
			messages = append(messages, domain.Message{
				ID: "prune-tool-result", ConversationID: conversation.ID, AgentID: "agent-prune", Role: domain.RoleTool,
				ToolResult: &domain.ToolResult{ToolCallID: "prune-call", Name: "read", Content: oldOutput}, Content: textContent(oldOutput), CreatedAt: time.Now().UTC(),
			})
		}
		messages = append(messages, domain.Message{
			ID: domain.ID(fmt.Sprintf("prune-user-%02d", index)), ConversationID: conversation.ID, AgentID: "agent-prune",
			Role: domain.RoleUser, Content: textContent(fmt.Sprintf("用户消息 %02d", index)), CreatedAt: time.Now().UTC(),
		})
	}
	for _, message := range messages {
		if err := memoryStore.AddMessage(ctx, message); err != nil {
			t.Fatal(err)
		}
	}
	client := &scriptedClient{}
	state := &domain.AgentState{
		Conversation: conversation, AgentConfig: domain.AgentConfig{ID: "agent-prune", SystemPrompt: "你是裁剪测试员。"},
		Run:      domain.Run{ID: "run-auto-prune", ConversationID: conversation.ID, AgentID: "agent-prune"},
		Messages: append([]domain.Message(nil), messages...), ModelName: "test-model", ContextWindow: 30_000,
	}
	runtime := &Runtime{LLM: client, Store: memoryStore, EventLog: memoryStore, DefaultModel: "test-model", ContextWindow: 30_000}
	runtime.runSnapshots.Store(state.Run.ID, &runSnapshot{TokenLedger: tokenLedger{ContextWindow: state.ContextWindow}})
	t.Cleanup(func() { runtime.runSnapshots.Delete(state.Run.ID) })
	manager := DefaultContextManager{Compression: ContextCompressionConfig{
		ContextWindow: 30_000, TriggerTokenPercent: 0.50, KeepRecentModelCalls: 10,
		MicroPruneMinSavingsTokens: 3_000, LLMSummaryMaxRetries: 2,
	}}
	if err := manager.PrepareRunContext(ctx, runtime, state); err != nil {
		t.Fatal(err)
	}
	first, err := manager.ModelMessages(ctx, runtime, state)
	if err != nil {
		t.Fatal(err)
	}
	if client.calls != 0 || !strings.Contains(findToolResult(first, "prune-call"), "已裁剪") {
		t.Fatalf("工具结果未在本 run 裁剪: calls=%d result=%q", client.calls, findToolResult(first, "prune-call"))
	}
	if _, err := memoryStore.GetAgentContextCompaction(ctx, conversation.ID, state.AgentConfig.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("工具裁剪不应持久化 checkpoint: %v", err)
	}
	second, err := manager.ModelMessages(ctx, runtime, state)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(findToolResult(second, "prune-call"), "已裁剪") {
		t.Fatalf("同一 run 后续调用未复用裁剪视图: %q", findToolResult(second, "prune-call"))
	}
}

func automaticCompressionFixture(t *testing.T, client llm.Client) (*DefaultContextManager, *Runtime, *domain.AgentState, *store.MemoryStore, []domain.Message) {
	t.Helper()
	ctx := context.Background()
	memoryStore := store.NewMemoryStore()
	conversation := domain.Conversation{
		ID: "conv-auto-compress", WorkspacePath: t.TempDir(),
		Participants: []domain.ConversationAgent{{ID: "agent-auto", Name: "自动压缩员工", EmployeeID: "employee-auto", JoinedAt: time.Now().UTC()}},
		CreatedAt:    time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if err := memoryStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	employee := domain.Employee{
		ID: "employee-auto", ParticipantID: "agent-auto", Name: "自动压缩员工", Status: domain.EmployeeStatusActive,
		RuntimeConfig:  &domain.EmployeeRuntimeConfig{SystemPrompt: "你是自动压缩测试员。", ModelName: "test-model"},
		ConversationID: conversation.ID, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if err := memoryStore.CreateEmployee(ctx, employee); err != nil {
		t.Fatal(err)
	}
	rawMessages := make([]domain.Message, 0, 24)
	for index := 0; index < 12; index++ {
		userText := fmt.Sprintf("用户消息 %02d", index)
		if index < 2 {
			userText += " very-old-context " + strings.Repeat("需要压缩的旧上下文 ", 400)
		}
		rawMessages = append(rawMessages,
			domain.Message{ID: domain.ID(fmt.Sprintf("auto-user-%02d", index)), ConversationID: conversation.ID, AgentID: "agent-auto", Role: domain.RoleUser, Content: textContent(userText), CreatedAt: time.Now().UTC()},
			domain.Message{ID: domain.ID(fmt.Sprintf("auto-assistant-%02d", index)), ConversationID: conversation.ID, AgentID: "agent-auto", Role: domain.RoleAssistant, Content: textContent(fmt.Sprintf("助手回答 %02d", index)), CreatedAt: time.Now().UTC()},
		)
	}
	for _, message := range rawMessages {
		if err := memoryStore.AddMessage(ctx, message); err != nil {
			t.Fatal(err)
		}
	}
	state := &domain.AgentState{
		Conversation:  conversation,
		AgentConfig:   domain.AgentConfig{ID: "agent-auto", SystemPrompt: "你是自动压缩测试员。"},
		Run:           domain.Run{ID: "run-auto-compress", ConversationID: conversation.ID, AgentID: "agent-auto"},
		Messages:      append([]domain.Message(nil), rawMessages...),
		ModelName:     "test-model",
		ContextWindow: 2_000,
	}
	runtime := &Runtime{
		LLM: client, Store: memoryStore, EventLog: memoryStore,
		DefaultModel: "test-model", ContextWindow: 2_000,
	}
	runtime.runSnapshots.Store(state.Run.ID, &runSnapshot{TokenLedger: tokenLedger{ContextWindow: state.ContextWindow}})
	t.Cleanup(func() { runtime.runSnapshots.Delete(state.Run.ID) })
	manager := &DefaultContextManager{Compression: ContextCompressionConfig{
		ContextWindow: 2_000, TriggerTokenPercent: 0.50, KeepRecentModelCalls: 10,
		MicroPruneMinSavingsTokens: 3_000, LLMSummaryMaxRetries: 2,
	}}
	if err := manager.PrepareRunContext(ctx, runtime, state); err != nil {
		t.Fatal(err)
	}
	return manager, runtime, state, memoryStore, rawMessages
}

type automaticCompressionRetryClient struct {
	calls    int
	requests []llm.Request
}

func (c *automaticCompressionRetryClient) Stream(ctx context.Context, request llm.Request) (llm.Stream, error) {
	c.requests = append(c.requests, request)
	c.calls++
	switch c.calls {
	case 1:
		return llm.FakeClient{Chunks: []llm.Chunk{{Type: llm.ChunkText, Text: "自动重试摘要"}, {Type: llm.ChunkDone}}}.Stream(ctx, request)
	case 2:
		return nil, errors.New("临时模型错误")
	default:
		return llm.FakeClient{Chunks: []llm.Chunk{{Type: llm.ChunkText, Text: "重试成功"}, {Type: llm.ChunkDone}}}.Stream(ctx, request)
	}
}

type countingStreamErrorClient struct {
	calls int
	err   error
}

type automaticCompressionGateClient struct {
	started chan struct{}
	release chan struct{}
}

func (c *automaticCompressionGateClient) Stream(ctx context.Context, request llm.Request) (llm.Stream, error) {
	c.started <- struct{}{}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.release:
		return llm.FakeClient{Chunks: []llm.Chunk{{Type: llm.ChunkText, Text: "并发消息摘要"}, {Type: llm.ChunkDone}}}.Stream(ctx, request)
	}
}

func (c *countingStreamErrorClient) Stream(ctx context.Context, request llm.Request) (llm.Stream, error) {
	c.calls++
	return nil, c.err
}

func messageIDExists(messages []domain.Message, id domain.ID) bool {
	for _, message := range messages {
		if message.ID == id {
			return true
		}
	}
	return false
}

func findRuntimeEvent(events []domain.Event, eventType domain.EventType) domain.Event {
	for _, event := range events {
		if event.Type == eventType {
			return event
		}
	}
	return domain.Event{}
}
