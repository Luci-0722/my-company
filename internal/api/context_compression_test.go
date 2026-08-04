package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"nocode_go/internal/agent"
	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/llm"
	"nocode_go/internal/permissions"
	"nocode_go/internal/runtime"
	"nocode_go/internal/store"
)

func TestCreateContextCompressionPersistsSnapshotAndKeepsRawMessages(t *testing.T) {
	memStore, conversation := setupContextCompressionConversation(t, 12)
	client := &apiScriptedClient{streams: [][]llm.Chunk{{
		{Type: llm.ChunkText, Text: "已有目标与决定的压缩摘要"},
		{Type: llm.ChunkDone},
	}}}
	bus := events.NewMemoryBus()
	rt := &runtime.Runtime{
		LLM: client, Store: memStore, Events: bus, EventLog: memStore,
		DefaultModel: "test-model", ContextWindow: 100000,
	}
	server := NewServer(memStore, bus, rt, permissions.NewInteractiveService())
	response := performJSON(t, server.Routes(), http.MethodPost, "/api/conversations/"+string(conversation.ID)+"/compress", map[string]any{
		"agent_id": "agent-compress", "reasoning_effort": "medium",
	})
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Run struct {
			ID domain.ID `json:"id"`
		} `json:"run"`
	}
	decodeBody(t, response, &body)
	run := waitForContextCompressionRun(t, memStore, body.Run.ID)
	if run.Status != domain.RunCompleted {
		t.Fatalf("run = %#v", run)
	}
	compaction, err := memStore.GetAgentContextCompaction(context.Background(), conversation.ID, "agent-compress")
	if err != nil {
		t.Fatal(err)
	}
	if compaction.Summary != "已有目标与决定的压缩摘要" || compaction.ThroughMessageID == "" || compaction.SummarizedMessageCount == 0 {
		t.Fatalf("compaction = %#v", compaction)
	}
	messages, err := memStore.ListMessages(context.Background(), conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 25 || !messages[len(messages)-1].ContextOnly {
		t.Fatalf("raw messages = %#v, want 24 chat messages plus one context-only system action", messages)
	}
	events, err := memStore.ListRunEvents(context.Background(), run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !hasEventType(events, domain.EventContextCompressionStarted) || !hasEventType(events, domain.EventContextCompressionCompleted) {
		t.Fatalf("events = %#v", events)
	}
	if client.calls != 1 {
		t.Fatalf("LLM calls = %d, want 1", client.calls)
	}
}

func TestCreateContextCompressionWithoutOldHistoryDoesNotCallLLM(t *testing.T) {
	memStore, conversation := setupContextCompressionConversation(t, 10)
	client := &apiScriptedClient{}
	bus := events.NewMemoryBus()
	rt := &runtime.Runtime{LLM: client, Store: memStore, Events: bus, EventLog: memStore, ContextWindow: 100000}
	server := NewServer(memStore, bus, rt, permissions.NewInteractiveService())
	response := performJSON(t, server.Routes(), http.MethodPost, "/api/conversations/"+string(conversation.ID)+"/compress", map[string]any{
		"agent_id": "agent-compress",
	})
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Run struct {
			ID domain.ID `json:"id"`
		} `json:"run"`
	}
	decodeBody(t, response, &body)
	run := waitForContextCompressionRun(t, memStore, body.Run.ID)
	if run.Status != domain.RunCompleted || client.calls != 0 {
		t.Fatalf("run=%#v calls=%d", run, client.calls)
	}
	if _, err := memStore.GetAgentContextCompaction(context.Background(), conversation.ID, "agent-compress"); err != store.ErrNotFound {
		t.Fatalf("compaction error = %v, want not found", err)
	}
	events, err := memStore.ListRunEvents(context.Background(), run.ID)
	if err != nil {
		t.Fatal(err)
	}
	completed := findEvent(events, domain.EventContextCompressionCompleted)
	payload, _ := completed.Payload.(map[string]any)
	if changed, _ := payload["changed"].(bool); changed {
		t.Fatalf("completed payload = %#v", payload)
	}
}

func TestContextCompressionRepairsSeparatedToolResultBeforeLLM(t *testing.T) {
	memStore, conversation := setupContextCompressionConversation(t, 0)
	ctx := context.Background()
	now := time.Now().UTC()
	toolCallID := domain.ID("call-separated")
	brokenSequence := []domain.Message{
		{
			ID: "assistant-tool-call", ConversationID: conversation.ID, AgentID: "agent-compress", Role: domain.RoleAssistant,
			ToolCalls: []domain.ToolCall{{ID: toolCallID, Name: "bash"}}, CreatedAt: now,
		},
		{
			ID: "interleaved-user", ConversationID: conversation.ID, AgentID: "agent-compress", Role: domain.RoleUser,
			Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "插入的后续用户消息"}}, CreatedAt: now.Add(time.Second),
		},
		{
			ID: "separated-cancel-result", ConversationID: conversation.ID, AgentID: "agent-compress", Role: domain.RoleTool,
			ToolResult: &domain.ToolResult{ToolCallID: toolCallID, Name: "bash", Content: "工具调用因上次运行中断没有结果，已自动补齐为取消结果。", IsError: true},
			Content:    []domain.ContentBlock{{Type: domain.ContentText, Text: "自动补齐的取消结果"}}, CreatedAt: now.Add(2 * time.Second),
		},
		{
			ID: "separated-tool-result", ConversationID: conversation.ID, AgentID: "agent-compress", Role: domain.RoleTool,
			ToolResult: &domain.ToolResult{ToolCallID: toolCallID, Name: "bash", Content: "稍后到达的真实工具结果"},
			Content:    []domain.ContentBlock{{Type: domain.ContentText, Text: "稍后到达的真实工具结果"}}, CreatedAt: now.Add(3 * time.Second),
		},
	}
	for _, message := range brokenSequence {
		if err := memStore.AddMessage(ctx, message); err != nil {
			t.Fatal(err)
		}
	}
	appendContextCompressionModelCalls(t, memStore, conversation.ID, now.Add(4*time.Second), 12)

	client := &contextCompressionRecordingClient{streams: [][]llm.Chunk{{
		{Type: llm.ChunkText, Text: "工具消息顺序已修复"},
		{Type: llm.ChunkDone},
	}}}
	bus := events.NewMemoryBus()
	rt := &runtime.Runtime{LLM: client, Store: memStore, Events: bus, EventLog: memStore, ContextWindow: 100000}
	server := NewServer(memStore, bus, rt, permissions.NewInteractiveService())
	runID := startContextCompressionTestRun(t, server.Routes(), conversation.ID)
	if run := waitForContextCompressionRun(t, memStore, runID); run.Status != domain.RunCompleted {
		t.Fatalf("run = %#v", run)
	}
	requests := client.Requests()
	if len(requests) != 1 {
		t.Fatalf("requests = %d, want 1", len(requests))
	}
	messages := requests[0].Messages
	toolCallIndex := messageIndexByID(messages, "assistant-tool-call")
	if toolCallIndex < 0 || toolCallIndex+1 >= len(messages) {
		t.Fatalf("tool call missing from request: %#v", messages)
	}
	result := messages[toolCallIndex+1]
	if result.Role != domain.RoleTool || result.ToolResult == nil || result.ToolResult.ToolCallID != toolCallID {
		t.Fatalf("tool result was not moved next to call: %#v", messages[toolCallIndex:])
	}
	rawMessages, err := memStore.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if messageIndexByID(rawMessages, "interleaved-user") > messageIndexByID(rawMessages, "separated-tool-result") {
		t.Fatalf("raw message order was rewritten: %#v", rawMessages)
	}
}

func TestCreateContextCompressionRejectsGroupAndActiveAgentRun(t *testing.T) {
	memStore, conversation := setupContextCompressionConversation(t, 12)
	bus := events.NewMemoryBus()
	server := NewServer(memStore, bus, &runtime.Runtime{Store: memStore}, permissions.NewInteractiveService())

	group := performJSON(t, server.Routes(), http.MethodPost, "/api/conversations/"+string(conversation.ID)+"/compress", map[string]any{"agent_id": "group"})
	if group.Code != http.StatusBadRequest {
		t.Fatalf("group status = %d", group.Code)
	}
	active := domain.Run{ID: "run-active", ConversationID: conversation.ID, AgentID: "agent-compress", Status: domain.RunRunning, CreatedAt: time.Now().UTC()}
	if err := memStore.CreateRun(context.Background(), active); err != nil {
		t.Fatal(err)
	}
	conflict := performJSON(t, server.Routes(), http.MethodPost, "/api/conversations/"+string(conversation.ID)+"/compress", map[string]any{"agent_id": "agent-compress"})
	if conflict.Code != http.StatusConflict {
		t.Fatalf("conflict status = %d body=%s", conflict.Code, conflict.Body.String())
	}
}

func TestCancelContextCompressionDoesNotPersistSnapshot(t *testing.T) {
	memStore, conversation := setupContextCompressionConversation(t, 12)
	bus := events.NewMemoryBus()
	rt := &runtime.Runtime{LLM: blockingClient{}, Store: memStore, Events: bus, EventLog: memStore, ContextWindow: 100000}
	server := NewServer(memStore, bus, rt, permissions.NewInteractiveService())
	response := performJSON(t, server.Routes(), http.MethodPost, "/api/conversations/"+string(conversation.ID)+"/compress", map[string]any{"agent_id": "agent-compress"})
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Run struct {
			ID domain.ID `json:"id"`
		} `json:"run"`
	}
	decodeBody(t, response, &body)
	waitForContextCompressionStatus(t, memStore, body.Run.ID, domain.RunRunning)
	cancel := performJSON(t, server.Routes(), http.MethodPost, "/api/runs/"+string(body.Run.ID)+"/cancel", nil)
	if cancel.Code != http.StatusOK {
		t.Fatalf("cancel status = %d body=%s", cancel.Code, cancel.Body.String())
	}
	run := waitForContextCompressionRun(t, memStore, body.Run.ID)
	if run.Status != domain.RunCancelled {
		t.Fatalf("run = %#v", run)
	}
	if _, err := memStore.GetAgentContextCompaction(context.Background(), conversation.ID, "agent-compress"); err != store.ErrNotFound {
		t.Fatalf("compaction error = %v, want not found", err)
	}
}

func TestContextCompressionIncrementallyMergesPreviousSummary(t *testing.T) {
	memStore, conversation := setupContextCompressionConversation(t, 12)
	client := &contextCompressionRecordingClient{streams: [][]llm.Chunk{
		{{Type: llm.ChunkText, Text: "第一次摘要"}, {Type: llm.ChunkDone}},
		{{Type: llm.ChunkText, Text: "第二次合并摘要"}, {Type: llm.ChunkDone}},
	}}
	bus := events.NewMemoryBus()
	rt := &runtime.Runtime{LLM: client, Store: memStore, Events: bus, EventLog: memStore, ContextWindow: 100000}
	server := NewServer(memStore, bus, rt, permissions.NewInteractiveService())
	handler := server.Routes()

	firstRunID := startContextCompressionTestRun(t, handler, conversation.ID)
	firstRun := waitForContextCompressionRun(t, memStore, firstRunID)
	if firstRun.Status != domain.RunCompleted {
		t.Fatalf("first run = %#v", firstRun)
	}
	first, err := memStore.GetAgentContextCompaction(context.Background(), conversation.ID, "agent-compress")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Add(time.Minute)
	for index := 12; index < 23; index++ {
		for offset, role := range []domain.Role{domain.RoleUser, domain.RoleAssistant} {
			message := domain.Message{
				ID: domain.ID(fmt.Sprintf("incremental-%02d-%d", index, offset)), ConversationID: conversation.ID,
				AgentID: "agent-compress", Role: role, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: fmt.Sprintf("新增轮次 %d", index)}},
				CreatedAt: now.Add(time.Duration(index*2+offset) * time.Second),
			}
			if err := memStore.AddMessage(context.Background(), message); err != nil {
				t.Fatal(err)
			}
		}
	}
	secondRunID := startContextCompressionTestRun(t, handler, conversation.ID)
	secondRun := waitForContextCompressionRun(t, memStore, secondRunID)
	if secondRun.Status != domain.RunCompleted {
		t.Fatalf("second run = %#v", secondRun)
	}
	second, err := memStore.GetAgentContextCompaction(context.Background(), conversation.ID, "agent-compress")
	if err != nil {
		t.Fatal(err)
	}
	if second.Summary != "第二次合并摘要" || second.SummarizedMessageCount <= first.SummarizedMessageCount {
		t.Fatalf("first=%#v second=%#v", first, second)
	}
	requests := client.Requests()
	if len(requests) != 2 || !requestContainsText(requests[1], "第一次摘要") {
		t.Fatalf("second request did not include previous summary: %#v", requests)
	}
	messages, err := memStore.ListMessages(context.Background(), conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 48 {
		t.Fatalf("raw messages = %d, want 46 chat messages plus two context-only system actions", len(messages))
	}
}

func TestContextCompressionKeepsMessagesArrivingAfterFixedCutoff(t *testing.T) {
	memStore, conversation := setupContextCompressionConversation(t, 12)
	client := &contextCompressionGateClient{started: make(chan struct{}), release: make(chan struct{})}
	bus := events.NewMemoryBus()
	rt := &runtime.Runtime{LLM: client, Store: memStore, Events: bus, EventLog: memStore, ContextWindow: 100000}
	server := NewServer(memStore, bus, rt, permissions.NewInteractiveService())
	runID := startContextCompressionTestRun(t, server.Routes(), conversation.ID)
	select {
	case <-client.started:
	case <-time.After(3 * time.Second):
		t.Fatal("compression did not reach LLM")
	}
	concurrentMessage := domain.Message{
		ID: "msg-arrived-during-compression", ConversationID: conversation.ID, AgentID: "agent-compress", Role: domain.RoleUser,
		Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "压缩开始后到达的新消息"}}, CreatedAt: time.Now().UTC(),
	}
	if err := memStore.AddMessage(context.Background(), concurrentMessage); err != nil {
		t.Fatal(err)
	}
	close(client.release)
	run := waitForContextCompressionRun(t, memStore, runID)
	if run.Status != domain.RunCompleted {
		t.Fatalf("run = %#v", run)
	}
	runAgent, err := rt.SessionManager().GetAgent(context.Background(), conversation.ID, agent.Options{AgentID: "agent-compress"})
	if err != nil {
		t.Fatal(err)
	}
	_, _, messages := runAgent.Snapshot()
	if !messageSliceContainsID(messages, concurrentMessage.ID) {
		t.Fatalf("new message missing from effective context: %#v", messages)
	}
}

func setupContextCompressionConversation(t *testing.T, modelCalls int) (*store.MemoryStore, domain.Conversation) {
	t.Helper()
	ctx := context.Background()
	memStore := store.NewMemoryStore()
	now := time.Now().UTC()
	employee := domain.Employee{
		ID: "employee-compress", ParticipantID: "agent-compress", Name: "压缩员工", Status: domain.EmployeeStatusActive,
		RuntimeConfig: &domain.EmployeeRuntimeConfig{SystemPrompt: "你是测试员工。", ModelName: "test-model"},
		CreatedAt:     now, UpdatedAt: now,
	}
	if err := memStore.CreateEmployee(ctx, employee); err != nil {
		t.Fatal(err)
	}
	conversation := domain.Conversation{
		ID: "conv-context-compress", Title: "上下文压缩", WorkspacePath: t.TempDir(), CreatedAt: now, UpdatedAt: now,
		Participants: []domain.ConversationAgent{{ID: "agent-compress", EmployeeID: string(employee.ID), Name: employee.Name}},
	}
	if err := memStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	appendContextCompressionModelCalls(t, memStore, conversation.ID, now, modelCalls)
	return memStore, conversation
}

func appendContextCompressionModelCalls(t *testing.T, memStore *store.MemoryStore, conversationID domain.ID, now time.Time, modelCalls int) {
	t.Helper()
	for index := 0; index < modelCalls; index++ {
		for _, message := range []domain.Message{
			{ID: domain.ID("user-" + time.Unix(now.Unix()+int64(index), 0).Format("150405")), ConversationID: conversationID, AgentID: "agent-compress", Role: domain.RoleUser, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "用户任务"}}, CreatedAt: now.Add(time.Duration(index*2) * time.Second)},
			{ID: domain.ID("assistant-" + time.Unix(now.Unix()+int64(index), 0).Format("150405")), ConversationID: conversationID, AgentID: "agent-compress", Role: domain.RoleAssistant, Content: []domain.ContentBlock{{Type: domain.ContentText, Text: "员工回复"}}, CreatedAt: now.Add(time.Duration(index*2+1) * time.Second)},
		} {
			if err := memStore.AddMessage(context.Background(), message); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func waitForContextCompressionRun(t *testing.T, store store.Store, runID domain.ID) domain.Run {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		run, err := store.GetRun(context.Background(), runID)
		if err == nil && (run.Status == domain.RunCompleted || run.Status == domain.RunFailed || run.Status == domain.RunCancelled) {
			return run
		}
		time.Sleep(10 * time.Millisecond)
	}
	run, _ := store.GetRun(context.Background(), runID)
	t.Fatalf("run did not finish: %#v", run)
	return domain.Run{}
}

func startContextCompressionTestRun(t *testing.T, handler http.Handler, conversationID domain.ID) domain.ID {
	t.Helper()
	response := performJSON(t, handler, http.MethodPost, "/api/conversations/"+string(conversationID)+"/compress", map[string]any{"agent_id": "agent-compress"})
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", response.Code, response.Body.String())
	}
	var body struct {
		Run struct {
			ID domain.ID `json:"id"`
		} `json:"run"`
	}
	decodeBody(t, response, &body)
	return body.Run.ID
}

func waitForContextCompressionStatus(t *testing.T, store store.Store, runID domain.ID, status domain.RunStatus) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		run, err := store.GetRun(context.Background(), runID)
		if err == nil && run.Status == status {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("run %s did not reach %s", runID, status)
}

func hasEventType(events []domain.Event, eventType domain.EventType) bool {
	return findEvent(events, eventType).ID != ""
}

func findEvent(events []domain.Event, eventType domain.EventType) domain.Event {
	for _, event := range events {
		if event.Type == eventType {
			return event
		}
	}
	return domain.Event{}
}

type contextCompressionRecordingClient struct {
	mu       sync.Mutex
	streams  [][]llm.Chunk
	requests []llm.Request
}

func (c *contextCompressionRecordingClient) Stream(ctx context.Context, request llm.Request) (llm.Stream, error) {
	c.mu.Lock()
	index := len(c.requests)
	c.requests = append(c.requests, request)
	var chunks []llm.Chunk
	if index < len(c.streams) {
		chunks = c.streams[index]
	}
	c.mu.Unlock()
	return llm.FakeClient{Chunks: chunks}.Stream(ctx, request)
}

func (c *contextCompressionRecordingClient) Requests() []llm.Request {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]llm.Request(nil), c.requests...)
}

type contextCompressionGateClient struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (c *contextCompressionGateClient) Stream(ctx context.Context, request llm.Request) (llm.Stream, error) {
	c.once.Do(func() { close(c.started) })
	select {
	case <-c.release:
		return llm.FakeClient{Chunks: []llm.Chunk{{Type: llm.ChunkText, Text: "并发安全摘要"}, {Type: llm.ChunkDone}}}.Stream(ctx, request)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func requestContainsText(request llm.Request, expected string) bool {
	for _, message := range request.Messages {
		for _, block := range message.Content {
			if strings.Contains(block.Text, expected) {
				return true
			}
		}
	}
	return false
}

func messageSliceContainsID(messages []domain.Message, expected domain.ID) bool {
	for _, message := range messages {
		if message.ID == expected {
			return true
		}
	}
	return false
}

func messageIndexByID(messages []domain.Message, expected domain.ID) int {
	for index, message := range messages {
		if message.ID == expected {
			return index
		}
	}
	return -1
}
