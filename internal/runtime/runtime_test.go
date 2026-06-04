package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/llm"
	"nocode_go/internal/permissions"
	"nocode_go/internal/store"
	"nocode_go/internal/tools"
)

func TestRunCompletesTextResponse(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)

	runtime := Runtime{
		LLM: llm.FakeClient{Chunks: []llm.Chunk{
			{Type: llm.ChunkText, Text: "你好"},
			{Type: llm.ChunkText, Text: "，世界"},
			{Type: llm.ChunkDone},
		}},
		Store:  store,
		Events: bus,
		Limits: Limits{MaxIterations: 3, MaxToolCalls: 4},
	}

	run, err := runtime.Run(ctx, RunInput{
		ConversationID: conversation.ID,
		MessageID:      userMessage.ID,
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if run.Status != domain.RunCompleted {
		t.Fatalf("run.Status = %s, want %s", run.Status, domain.RunCompleted)
	}

	messages, err := store.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatalf("ListMessages() error = %v", err)
	}
	if len(messages) != 2 {
		t.Fatalf("len(messages) = %d, want 2", len(messages))
	}
	if got := messages[1].Content[0].Text; got != "你好，世界" {
		t.Fatalf("assistant text = %q", got)
	}

	wantEvents := []domain.EventType{
		domain.EventRunStarted,
		domain.EventAssistantDelta,
		domain.EventAssistantDelta,
		domain.EventAssistantCompleted,
		domain.EventRunCompleted,
	}
	assertEventTypes(t, bus.Events(), wantEvents)
}

func TestRunDeliversAssistantOutbound(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)
	hook := &recordingOutbound{}

	runtime := Runtime{
		LLM: llm.FakeClient{Chunks: []llm.Chunk{
			{Type: llm.ChunkText, Text: "你好"},
			{Type: llm.ChunkDone},
		}},
		Store:    store,
		Events:   bus,
		Limits:   Limits{MaxIterations: 3, MaxToolCalls: 4},
		Outbound: hook,
	}
	if _, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if hook.conversationID != conversation.ID || hook.text != "你好" || hook.messageID == "" {
		t.Fatalf("outbound hook = %#v", hook)
	}
}

func TestRunDoesNotPersistStreamingDeltaEvents(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)

	runtime := Runtime{
		LLM: llm.FakeClient{Chunks: []llm.Chunk{
			{Type: llm.ChunkText, Text: "你"},
			{Type: llm.ChunkText, Text: "好"},
			{Type: llm.ChunkThinking, Text: "思考"},
			{Type: llm.ChunkDone},
		}},
		Store:    store,
		Events:   bus,
		EventLog: store,
		Limits:   Limits{MaxIterations: 3, MaxToolCalls: 4},
	}
	run, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if hasEventType(bus.Events(), domain.EventAssistantDelta) == false {
		t.Fatalf("streaming delta should still be published to live bus")
	}
	persisted, err := store.ListRunEvents(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range persisted {
		if event.Type == domain.EventAssistantDelta || event.Type == domain.EventAssistantThinking {
			t.Fatalf("streaming event should not be persisted: %#v", event)
		}
	}
}

func hasEventType(events []domain.Event, eventType domain.EventType) bool {
	for _, event := range events {
		if event.Type == eventType {
			return true
		}
	}
	return false
}

func TestRunIgnoresOutboundError(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)

	runtime := Runtime{
		LLM: llm.FakeClient{Chunks: []llm.Chunk{
			{Type: llm.ChunkText, Text: "你好"},
			{Type: llm.ChunkDone},
		}},
		Store:    store,
		Events:   bus,
		Limits:   Limits{MaxIterations: 3, MaxToolCalls: 4},
		Outbound: failingOutbound{},
	}
	run, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if run.Status != domain.RunCompleted {
		t.Fatalf("run.Status = %s", run.Status)
	}
}

func TestDefaultCompressorSkipsMicrocompactStage(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	conversation, userMessage := seedConversation(t, ctx, store)
	oldContent := strings.Repeat("old-line\n", 120)
	recentContent := strings.Repeat("recent-line\n", 120)
	addAssistantToolCall(t, ctx, store, conversation.ID, "old-tool", "read")
	addToolMessage(t, ctx, store, conversation.ID, "old-tool", "read", oldContent)
	addAssistantToolCall(t, ctx, store, conversation.ID, "recent-tool", "read")
	addToolMessage(t, ctx, store, conversation.ID, "recent-tool", "read", recentContent)
	client := &captureClient{}
	runtime := Runtime{
		LLM:    client,
		Store:  store,
		Limits: Limits{MaxIterations: 1, MaxToolCalls: 1},
		ContextManager: DefaultContextManager{Compression: ContextCompressionConfig{
			ContextWindow:       100,
			TriggerTokenPercent: 0.01,
		}},
		Microcompact: MicrocompactConfig{
			Enabled:             true,
			ContextWindow:       100,
			TriggerTokenPercent: 0.01,
			KeepRecentTools:     1,
			MinReductionPercent: 0.01,
			CompressibleTools:   []string{"read"},
		},
	}
	if _, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(client.requests) == 0 {
		t.Fatal("model was not called")
	}
	var oldSeen, recentSeen bool
	for _, message := range client.requests[0].Messages {
		if message.Role != domain.RoleTool || message.ToolResult == nil {
			continue
		}
		switch message.ToolResult.ToolCallID {
		case "old-tool":
			oldSeen = true
			if message.ToolResult.Content != oldContent {
				t.Fatalf("old tool should not be pruned by default compressor")
			}
		case "recent-tool":
			recentSeen = true
			if message.ToolResult.Content != recentContent {
				t.Fatalf("recent tool changed")
			}
		}
	}
	if !oldSeen || !recentSeen {
		t.Fatalf("oldSeen=%v recentSeen=%v messages=%#v", oldSeen, recentSeen, client.requests[0].Messages)
	}
}

func TestMicrocompactUsesRunContextWindow(t *testing.T) {
	messages := []domain.Message{
		{
			ID:             domain.NewID("msg"),
			ConversationID: "conv-1",
			AgentID:        "main",
			Role:           domain.RoleTool,
			ToolResult:     &domain.ToolResult{ToolCallID: "old-tool", Name: "read", Content: strings.Repeat("old-line\n", 120)},
			Content:        textContent(strings.Repeat("old-line\n", 120)),
		},
		{
			ID:             domain.NewID("msg"),
			ConversationID: "conv-1",
			AgentID:        "main",
			Role:           domain.RoleTool,
			ToolResult:     &domain.ToolResult{ToolCallID: "recent-tool", Name: "read", Content: strings.Repeat("recent-line\n", 120)},
			Content:        textContent(strings.Repeat("recent-line\n", 120)),
		},
	}
	runtime := Runtime{
		Microcompact: MicrocompactConfig{
			Enabled:             true,
			TriggerTokenPercent: 0.5,
			KeepRecentTools:     1,
			MinReductionPercent: 0.01,
			CompressibleTools:   []string{"read"},
		},
	}
	state := &domain.AgentState{ContextWindow: 100}
	compressed, err := (DefaultContextCompressor{}).microcompactMessages(context.Background(), &runtime, state, messages)
	if err != nil {
		t.Fatal(err)
	}
	if compressed[0].ToolResult == nil || !strings.Contains(compressed[0].ToolResult.Content, "...[裁剪") {
		t.Fatalf("old tool was not pruned with run context window: %#v", compressed[0].ToolResult)
	}
	if compressed[1].ToolResult == nil || strings.Contains(compressed[1].ToolResult.Content, "...[裁剪") {
		t.Fatalf("recent tool should not be pruned: %#v", compressed[1].ToolResult)
	}
}

func TestMicrocompactPrefersTokenLedgerUsage(t *testing.T) {
	messages := make([]domain.Message, 0, 10)
	for i := 0; i < 10; i++ {
		content := strings.Repeat("old-line\n", 200)
		messages = append(messages, domain.Message{
			ID:             domain.NewID("msg"),
			ConversationID: "conv-1",
			AgentID:        "main",
			Role:           domain.RoleTool,
			ToolResult:     &domain.ToolResult{ToolCallID: domain.ID(fmt.Sprintf("tool-%d", i)), Name: "read", Content: content},
			Content:        textContent(content),
		})
	}
	runtime := Runtime{
		Microcompact: MicrocompactConfig{
			Enabled:             true,
			TriggerTokenPercent: 0.5,
			KeepRecentTools:     1,
			MinReductionPercent: 0.01,
			CompressibleTools:   []string{"read"},
		},
	}
	state := &domain.AgentState{Run: domain.Run{ID: "run-ledger"}, ContextWindow: 100}
	runtime.runSnapshots.Store(state.Run.ID, &runSnapshot{
		TokenLedger: tokenLedger{InputTokens: 1, ContextWindow: 100, Known: true},
	})
	compressed, err := (DefaultContextCompressor{}).microcompactMessages(context.Background(), &runtime, state, messages)
	if err != nil {
		t.Fatal(err)
	}
	if compressed[0].ToolResult == nil || compressed[0].ToolResult.Content != messages[0].ToolResult.Content {
		t.Fatalf("ledger below threshold should avoid full-estimate compaction")
	}
}

func TestMemoryAgentOrganizesOlderContextBeforeRecentTools(t *testing.T) {
	ctx := context.Background()
	messages := make([]domain.Message, 0, 6)
	for i := 0; i < 4; i++ {
		content := strings.Repeat(fmt.Sprintf("tool-%d-output ", i), 80)
		messages = append(messages, domain.Message{
			ID:             domain.NewID("msg"),
			ConversationID: "conv-1",
			AgentID:        "main",
			Role:           domain.RoleTool,
			ToolResult:     &domain.ToolResult{ToolCallID: domain.ID(fmt.Sprintf("tool-%d", i)), Name: "read", Content: content},
			Content:        textContent(content),
		})
	}
	messages = append(messages, domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: "conv-1",
		AgentID:        "main",
		Role:           domain.RoleUser,
		Content:        textContent("继续当前任务"),
	})
	agent := &fixedMemoryAgent{summary: "当前头脑：已经整理旧工具输出。"}
	runtime := Runtime{
		MemoryAgent: agent,
		MemoryAgentCompact: MemoryAgentCompactConfig{
			Enabled:         true,
			KeepRecentTools: 2,
		},
	}
	state := &domain.AgentState{
		Conversation:  domain.Conversation{ID: "conv-1", WorkspacePath: "/workspace"},
		AgentConfig:   domain.AgentConfig{ID: "main"},
		Run:           domain.Run{ID: "run-1"},
		ContextWindow: 100,
	}
	compacted, err := (DefaultContextCompressor{}).memoryAgentMessages(ctx, &runtime, state, messages)
	if err != nil {
		t.Fatal(err)
	}
	if agent.calls != 1 {
		t.Fatalf("memory agent calls = %d, want 1", agent.calls)
	}
	if len(agent.last.Messages) != 2 {
		t.Fatalf("memory agent received %d messages, want older 2", len(agent.last.Messages))
	}
	if len(compacted) != 4 {
		t.Fatalf("compacted messages = %d, want memory message + recent 3", len(compacted))
	}
	if compacted[0].Role != domain.RoleUser || !strings.Contains(compacted[0].Content[0].Text, "<memory>") || !strings.Contains(compacted[0].Content[0].Text, "</memory>") {
		t.Fatalf("memory agent context message = %#v", compacted[0])
	}
	if compacted[1].ToolResult == nil || compacted[1].ToolResult.ToolCallID != "tool-2" {
		t.Fatalf("recent tool boundary not preserved: %#v", compacted[1])
	}
}

func TestRuntimeBackedMemoryAgentRunsEmployeeMemoryManager(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	memoryHome := t.TempDir()
	rawStore, err := store.NewSQLiteStoreWithConfig(filepath.Join(t.TempDir(), "state.db"), filepath.Join(t.TempDir(), "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer rawStore.Close()
	rawConversation := domain.Conversation{ID: "conv-1", WorkspacePath: workspace, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	if err := rawStore.CreateConversation(ctx, rawConversation); err != nil {
		t.Fatalf("CreateConversation() error = %v", err)
	}
	if err := rawStore.AddMessage(ctx, domain.Message{
		ID:             "msg-raw-old",
		ConversationID: rawConversation.ID,
		AgentID:        "main",
		Role:           domain.RoleUser,
		Content:        textContent("原始归档里说用户喜欢橙子"),
		CreatedAt:      time.Now().UTC(),
	}); err != nil {
		t.Fatalf("AddMessage(raw) error = %v", err)
	}
	client := &scriptedClient{streams: [][]llm.Chunk{
		{
			{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
				ID:        "call-raw",
				Name:      "read_raw_messages",
				Arguments: map[string]any{"message_ids": []any{"msg-raw-old"}},
			}},
			{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
				ID:   "call-write",
				Name: "write",
				Arguments: map[string]any{
					"file_path": "memory/index.md",
					"content":   "# 记忆索引\n\n- 已整理旧上下文\n",
				},
			}},
			{Type: llm.ChunkDone},
		},
		{
			{Type: llm.ChunkText, Text: "## 当前头脑\n- 已整理旧上下文。"},
			{Type: llm.ChunkDone},
		},
	}}
	parent := &Runtime{
		LLM:                    client,
		Store:                  rawStore,
		DefaultModel:           "memory-model",
		DefaultReasoningEffort: "low",
	}
	agent := RuntimeBackedMemoryAgent{Runtime: parent, MemoryRootPath: memoryHome}
	result, err := agent.OrganizeMemory(ctx, MemoryAgentRequest{
		Conversation:  domain.Conversation{ID: "conv-1", WorkspacePath: workspace},
		AgentConfig:   domain.AgentConfig{ID: "main", Name: "负责人", ModelName: "memory-model"},
		Run:           domain.Run{ID: "run-1"},
		WorkspacePath: workspace,
		Messages: []domain.Message{{
			ID:      "msg-user",
			Role:    domain.RoleUser,
			Content: textContent("我们要把记忆写成 Markdown 书。"),
		}},
	})
	if err != nil {
		t.Fatalf("OrganizeMemory() error = %v", err)
	}
	if strings.TrimSpace(result.CurrentMind) != "## 当前头脑\n- 已整理旧上下文。" {
		t.Fatalf("CurrentMind = %q", result.CurrentMind)
	}
	written, err := os.ReadFile(filepath.Join(memoryHome, "conversations", "conv-1", "agents", "main", "memory", "index.md"))
	if err != nil {
		t.Fatalf("memory index not written through runtime tool: %v", err)
	}
	if !strings.Contains(string(written), "已整理旧上下文") {
		t.Fatalf("memory index content = %q", string(written))
	}
	if _, err := os.Stat(filepath.Join(workspace, "memory", "index.md")); !os.IsNotExist(err) {
		t.Fatalf("memory should not be written into project workspace, stat error = %v", err)
	}
	if len(client.requests) != 2 {
		t.Fatalf("memory llm requests = %d, want 2", len(client.requests))
	}
	req := client.requests[0]
	if req.Model != "memory-model" {
		t.Fatalf("model = %q", req.Model)
	}
	toolNames := make([]string, 0, len(req.Tools))
	for _, tool := range req.Tools {
		toolNames = append(toolNames, tool.Name)
	}
	if strings.Join(toolNames, ",") != "read,write,edit,read_raw_messages,search_raw_messages" {
		t.Fatalf("tools = %#v", toolNames)
	}
	if !toolResultTextExists(client.requests[1].Messages, "原始归档里说用户喜欢橙子") {
		t.Fatalf("second request does not include raw memory result: %#v", client.requests[1].Messages)
	}
	prompt := req.Messages[0].Content[0].Text
	if !strings.Contains(prompt, "Markdown 记忆书") ||
		!strings.Contains(prompt, "修改任何页面前，必须先 read") ||
		!strings.Contains(prompt, "read_raw_messages") ||
		!strings.Contains(prompt, "所有 read、write、edit、grep 的文件路径都必须以 memory/ 开头") {
		t.Fatalf("memory agent prompt = %q", prompt)
	}
	if !strings.Contains(req.Messages[1].Content[0].Text, "agent_id: main") || !strings.Contains(req.Messages[1].Content[0].Text, "message_id=msg-user") {
		t.Fatalf("memory agent input = %q", req.Messages[1].Content[0].Text)
	}
}

func TestMemoryAgentInputIncludesMessageIDsAndToolMetadata(t *testing.T) {
	now := time.Date(2026, 6, 4, 10, 0, 0, 0, time.UTC)
	input := renderMemoryAgentInput(MemoryAgentRequest{
		Conversation:  domain.Conversation{ID: "conv-1", WorkspacePath: "/tmp/work"},
		AgentConfig:   domain.AgentConfig{ID: "agent-1"},
		Run:           domain.Run{ID: "run-1"},
		WorkspacePath: "/tmp/work",
		Messages: []domain.Message{
			{
				ID:        "msg-user",
				Role:      domain.RoleUser,
				CreatedAt: now,
				Content:   textContent("用户说要图结构"),
			},
			{
				ID:        "msg-tool",
				Role:      domain.RoleTool,
				CreatedAt: now,
				Content:   textContent("工具结果"),
				ToolResult: &domain.ToolResult{
					ToolCallID: "call-read",
					Name:       "read",
					Content:    "工具结果",
				},
			},
		},
	})
	for _, want := range []string{"message_id=msg-user", "role=user", "message_id=msg-tool", "role=tool", "tool_name=read", "tool_call_id=call-read"} {
		if !strings.Contains(input, want) {
			t.Fatalf("memory input missing %q:\n%s", want, input)
		}
	}
}

func TestReadRawMessagesToolReadsExactIDsInEmployeeScope(t *testing.T) {
	ctx := context.Background()
	rawStore, err := store.NewSQLiteStoreWithConfig(filepath.Join(t.TempDir(), "state.db"), filepath.Join(t.TempDir(), "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer rawStore.Close()
	now := time.Date(2026, 6, 4, 10, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-raw", CreatedAt: now, UpdatedAt: now}
	if err := rawStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, message := range []domain.Message{
		{ID: "msg-a", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("要保留证据"), CreatedAt: now},
		{ID: "msg-b", ConversationID: conversation.ID, AgentID: "agent-2", Role: domain.RoleUser, Content: textContent("其他员工消息"), CreatedAt: now},
	} {
		if err := rawStore.AddMessage(ctx, message); err != nil {
			t.Fatal(err)
		}
	}
	tool := rawMemoryMessagesTool{store: rawStore, conversationID: conversation.ID, agentID: "agent-1"}
	result, err := tool.Execute(ctx, tools.Execution{Call: domain.ToolCall{
		ID:        "call-raw",
		Name:      "read_raw_messages",
		Arguments: map[string]any{"message_ids": []any{"msg-a", "msg-b"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "message_id: msg-a") || !strings.Contains(result.Content, "要保留证据") {
		t.Fatalf("missing scoped message: %s", result.Content)
	}
	if strings.Contains(result.Content, "其他员工消息") {
		t.Fatalf("tool leaked other employee message: %s", result.Content)
	}
	if !strings.Contains(result.Content, "msg-b") || !strings.Contains(result.Content, "未找到或不属于当前员工") {
		t.Fatalf("missing scoped miss report: %s", result.Content)
	}
}

func TestSearchRawMessagesToolSearchesEmployeeScope(t *testing.T) {
	ctx := context.Background()
	rawStore := store.NewMemoryStore()
	now := time.Date(2026, 6, 4, 10, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-raw-search", CreatedAt: now, UpdatedAt: now}
	if err := rawStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, message := range []domain.Message{
		{ID: "msg-graph", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("用户希望回忆像图一样，从模糊印象逐层找到细节证据。"), CreatedAt: now},
		{ID: "msg-orange", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("用户喜欢吃橙子。"), CreatedAt: now.Add(time.Second)},
		{ID: "msg-other", ConversationID: conversation.ID, AgentID: "agent-2", Role: domain.RoleUser, Content: textContent("其他员工的图搜索噪声。"), CreatedAt: now.Add(2 * time.Second)},
	} {
		if err := rawStore.AddMessage(ctx, message); err != nil {
			t.Fatal(err)
		}
	}
	registry := memoryRecallToolRegistry(rawStore, conversation.ID, "agent-1")
	tool, ok := registry.Get("search_raw_messages")
	if !ok {
		t.Fatalf("recall registry missing search_raw_messages")
	}
	result, err := tool.Execute(ctx, tools.Execution{Call: domain.ToolCall{
		ID:        "call-search-raw",
		Name:      "search_raw_messages",
		Arguments: map[string]any{"query": "图式回忆细节证据", "limit": 5},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "msg-graph") || !strings.Contains(result.Content, "模糊印象") {
		t.Fatalf("missing scoped raw search hit: %s", result.Content)
	}
	if strings.Contains(result.Content, "msg-other") || strings.Contains(result.Content, "其他员工") {
		t.Fatalf("raw search leaked other employee message: %s", result.Content)
	}
}

func TestSearchRawMessagesToolUsesExternalScorer(t *testing.T) {
	ctx := context.Background()
	rawStore := store.NewMemoryStore()
	now := time.Date(2026, 6, 4, 10, 0, 0, 0, time.UTC)
	conversation := domain.Conversation{ID: "conv-raw-vector", CreatedAt: now, UpdatedAt: now}
	if err := rawStore.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	for _, message := range []domain.Message{
		{ID: "msg-low", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("普通上下文。"), CreatedAt: now},
		{ID: "msg-high", ConversationID: conversation.ID, AgentID: "agent-1", Role: domain.RoleUser, Content: textContent("语义相关但没有关键词。"), CreatedAt: now.Add(time.Second)},
	} {
		if err := rawStore.AddMessage(ctx, message); err != nil {
			t.Fatal(err)
		}
	}
	result, err := (rawMemorySearchTool{
		store:          rawStore,
		conversationID: conversation.ID,
		agentID:        "agent-1",
		scorer: fixedMemorySearchScorer{scores: map[string]float64{
			"msg-high": 100,
			"msg-low":  1,
		}},
	}).Execute(ctx, tools.Execution{Call: domain.ToolCall{
		ID:        "call-search-raw-vector",
		Name:      "search_raw_messages",
		Arguments: map[string]any{"query": "完全不在正文里的查询", "limit": 2},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Index(result.Content, "msg-high") > strings.Index(result.Content, "msg-low") {
		t.Fatalf("external scorer should rank msg-high first: %s", result.Content)
	}
}

func TestRuntimeBackedMemoryAgentBootstrapsMemoryGraph(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	memoryHome := t.TempDir()
	client := &scriptedClient{streams: [][]llm.Chunk{{
		{Type: llm.ChunkText, Text: "## 当前头脑\n已整理。"},
		{Type: llm.ChunkDone},
	}}}
	parent := &Runtime{LLM: client, Store: store.NewMemoryStore()}
	agent := RuntimeBackedMemoryAgent{Runtime: parent, MemoryRootPath: memoryHome}
	_, err := agent.OrganizeMemory(ctx, MemoryAgentRequest{
		Conversation: domain.Conversation{ID: "conv-graph", WorkspacePath: workspace},
		AgentConfig:  domain.AgentConfig{ID: "agent-graph", Name: "员工"},
		Run:          domain.Run{ID: "run-graph"},
		Messages:     []domain.Message{{ID: "msg-graph", Role: domain.RoleUser, Content: textContent("测试记忆图初始化")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(memoryHome, "conversations", "conv-graph", "agents", "agent-graph", "memory")
	for _, path := range []string{
		"index.md",
		"current.md",
		"topics",
		"episodes",
		"facts",
		"skills",
		"history",
		"archive",
		"archive/dormant.md",
		"archive/superseded.md",
	} {
		if _, err := os.Stat(filepath.Join(root, path)); err != nil {
			t.Fatalf("missing %s: %v", path, err)
		}
	}
	index, err := os.ReadFile(filepath.Join(root, "index.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(index), "[[current.md]]") || !strings.Contains(string(index), "[[topics/work.md]]") {
		t.Fatalf("index content = %q", string(index))
	}
}

func TestRuntimeBackedMemoryAgentReviewRunsGovernance(t *testing.T) {
	ctx := context.Background()
	memoryHome := t.TempDir()
	client := &scriptedClient{streams: [][]llm.Chunk{{
		{Type: llm.ChunkText, Text: "已评价 recall。"},
		{Type: llm.ChunkDone},
	}}}
	parent := &Runtime{LLM: client, Store: store.NewMemoryStore()}
	agent := RuntimeBackedMemoryAgent{Runtime: parent, MemoryRootPath: memoryHome, MaxIterations: 1, MaxToolCalls: 1}
	conversation := domain.Conversation{ID: "conv-governance", WorkspacePath: t.TempDir()}
	employee := domain.AgentConfig{ID: "agent-governance", Name: "员工"}
	root := filepath.Join(memoryHome, "conversations", "conv-governance", "agents", "agent-governance", "memory")
	oldPath := filepath.Join(root, "facts", "old.md")
	writeRuntimeTestFile(t, oldPath, "# 旧记忆\n\n状态：active\n中性反馈：3\n最后回忆：2025-01-01T00:00:00Z\n\n低价值旧记忆。\n")
	if err := agent.ReviewRecallImpact(ctx, MemoryImpactReviewRequest{
		Conversation: conversation,
		AgentConfig:  employee,
		Run:          domain.Run{ID: "run-governance"},
		RecallRecords: []MemoryRecallRecord{{
			Query:  "旧记忆是否有用",
			Result: "没有帮助。",
		}},
		Messages: []domain.Message{{ID: "msg-governance", Role: domain.RoleAssistant, Content: textContent("完成")}},
	}); err != nil {
		t.Fatal(err)
	}
	content := readMemoryEvalFile(t, oldPath)
	if !strings.Contains(content, "状态：dormant") {
		t.Fatalf("old memory was not archived:\n%s", content)
	}
	archive := readMemoryEvalFile(t, filepath.Join(root, "archive", "dormant.md"))
	if !strings.Contains(archive, "[[facts/old.md]]") {
		t.Fatalf("archive missing old memory:\n%s", archive)
	}
	history := readMemoryEvalFile(t, filepath.Join(root, "history", time.Now().UTC().Format("2006-01")+".md"))
	if !strings.Contains(history, "governance") || !strings.Contains(history, "归档节点数：1") {
		t.Fatalf("history missing governance entry:\n%s", history)
	}
}

func TestRecallToolRunsReadonlyMemoryAgent(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	memoryHome := t.TempDir()
	client := &scriptedClient{streams: [][]llm.Chunk{{
		{Type: llm.ChunkText, Text: "## 回忆结果\n用户喜欢 Markdown 记忆图。"},
		{Type: llm.ChunkDone},
	}}}
	parent := &Runtime{
		LLM:   client,
		Store: store.NewMemoryStore(),
	}
	parent.MemoryAgent = RuntimeBackedMemoryAgent{Runtime: parent, MemoryRootPath: memoryHome}
	tool := RecallTool{Runtime: parent}
	result, err := tool.Execute(ctx, tools.Execution{
		RunID: "run-recall",
		Call: domain.ToolCall{
			ID:        "call-recall",
			Name:      "recall",
			Arguments: map[string]any{"query": "用户对长期记忆系统的偏好是什么？"},
		},
		Conversation: domain.Conversation{ID: "conv-recall", WorkspacePath: workspace},
		AgentConfig:  domain.AgentConfig{ID: "agent-recall", Name: "员工"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "Markdown 记忆图") {
		t.Fatalf("recall result = %q", result.Content)
	}
	if len(client.requests) != 1 {
		t.Fatalf("llm requests = %d, want 1", len(client.requests))
	}
	req := client.requests[0]
	toolNames := make([]string, 0, len(req.Tools))
	for _, spec := range req.Tools {
		toolNames = append(toolNames, spec.Name)
	}
	if strings.Join(toolNames, ",") != "read,grep,search_memory,read_raw_messages,search_raw_messages" {
		t.Fatalf("recall tools = %#v", toolNames)
	}
	if strings.Contains(strings.Join(toolNames, ","), "write") || strings.Contains(strings.Join(toolNames, ","), "edit") {
		t.Fatalf("recall should be readonly tools: %#v", toolNames)
	}
	if !strings.Contains(req.Messages[1].Content[0].Text, "用户对长期记忆系统的偏好是什么？") {
		t.Fatalf("recall input = %q", req.Messages[1].Content[0].Text)
	}
	records := parent.memoryRecallRecords("run-recall")
	if len(records) != 1 {
		t.Fatalf("recall records = %d, want 1", len(records))
	}
	if records[0].Query != "用户对长期记忆系统的偏好是什么？" || !strings.Contains(records[0].Result, "Markdown 记忆图") {
		t.Fatalf("recall record = %#v", records[0])
	}
}

func TestMemorySearchToolRanksMarkdownFiles(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	writeRuntimeTestFile(t, filepath.Join(workspace, "memory", "facts", "user-preferences.md"), "# 用户偏好\n\n用户喜欢吃橙子。\n证据：[[raw:msg-pref]]\n")
	writeRuntimeTestFile(t, filepath.Join(workspace, "memory", "topics", "project-rules.md"), "# 项目规则\n\n注释和文档使用中文。\n")
	result, err := (MemorySearchTool{}).Execute(ctx, tools.Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:        "search-1",
			Name:      "search_memory",
			Arguments: map[string]any{"query": "用户喜欢吃什么水果", "limit": 2},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "facts/user-preferences.md") || !strings.Contains(result.Content, "橙子") {
		t.Fatalf("search result = %q", result.Content)
	}
	if strings.Index(result.Content, "facts/user-preferences.md") > strings.Index(result.Content, "topics/project-rules.md") && strings.Contains(result.Content, "topics/project-rules.md") {
		t.Fatalf("preference file should rank before project rules: %s", result.Content)
	}
}

func TestMemorySearchBM25PrefersRareSpecificTerm(t *testing.T) {
	ctx := context.Background()
	workspace := t.TempDir()
	writeRuntimeTestFile(t, filepath.Join(workspace, "memory", "topics", "general.md"), "# 泛化偏好\n\n用户 用户 用户 喜欢 喜欢 喜欢 记录 记录。\n")
	writeRuntimeTestFile(t, filepath.Join(workspace, "memory", "facts", "orange.md"), "# 橙子偏好\n\n用户喜欢吃橙子，证据：[[raw:msg-orange]]。\n")
	result, err := (MemorySearchTool{}).Execute(ctx, tools.Execution{
		WorkspacePath: workspace,
		Call: domain.ToolCall{
			ID:        "search-bm25",
			Name:      "search_memory",
			Arguments: map[string]any{"query": "用户喜欢橙子", "limit": 2},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Content, "facts/orange.md") {
		t.Fatalf("search result missing rare term document: %s", result.Content)
	}
	if strings.Contains(result.Content, "topics/general.md") && strings.Index(result.Content, "facts/orange.md") > strings.Index(result.Content, "topics/general.md") {
		t.Fatalf("rare term document should rank first: %s", result.Content)
	}
}

func TestMicrocompactStopsWhenContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	runtime := Runtime{Microcompact: MicrocompactConfig{
		Enabled:             true,
		ContextWindow:       100,
		TriggerTokenPercent: 0.01,
	}}
	_, err := (DefaultContextCompressor{}).microcompactMessages(ctx, &runtime, &domain.AgentState{ContextWindow: 100}, []domain.Message{{
		ID:             domain.NewID("msg"),
		ConversationID: "conv-1",
		AgentID:        "main",
		Role:           domain.RoleUser,
		Content:        textContent(strings.Repeat("large ", 1000)),
	}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context canceled", err)
	}
}

func TestDefaultCompressorSkipsAutoCompactStage(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)
	for i := 0; i < 8; i++ {
		message := domain.Message{
			ID:             domain.NewID("msg"),
			ConversationID: conversation.ID,
			AgentID:        "main",
			Role:           domain.RoleUser,
			Content:        textContent(strings.Repeat(fmt.Sprintf("old message %d ", i), 80)),
			CreatedAt:      time.Now().UTC(),
		}
		if err := store.AddMessage(ctx, message); err != nil {
			t.Fatalf("AddMessage() error = %v", err)
		}
	}
	client := &captureClient{}
	runtime := Runtime{
		LLM:    client,
		Store:  store,
		Events: bus,
		Limits: Limits{MaxIterations: 1, MaxToolCalls: 1},
		ContextManager: DefaultContextManager{Compression: ContextCompressionConfig{
			ContextWindow:       100,
			TriggerTokenPercent: 0.01,
		}},
		AutoCompact: AutoCompactConfig{
			Enabled:              true,
			ContextWindow:        100,
			TriggerPercent:       0.01,
			ReservedOutputTokens: 1,
			BufferTokens:         1,
			KeepRecentMessages:   2,
			MaxSummaryChars:      2000,
		},
	}
	if _, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(client.requests) == 0 {
		t.Fatal("model was not called")
	}
	requestMessages := client.requests[0].Messages
	if len(requestMessages) < 10 {
		t.Fatalf("messages should not be auto compacted by default compressor: %d", len(requestMessages))
	}
	if messageTextExists(requestMessages, "压缩摘要") {
		t.Fatalf("request messages should not include auto compact summary: %#v", requestMessages)
	}
	for _, event := range bus.Events() {
		if event.Type == domain.EventRuntimeAutoCompactStart || event.Type == domain.EventRuntimeAutoCompactDone {
			t.Fatalf("auto compact event should not be published by default compressor: %#v", event)
		}
	}
}

func TestAutoCompactUsesRunContextWindow(t *testing.T) {
	ctx := context.Background()
	conversation := domain.Conversation{ID: "conv-1"}
	messages := []domain.Message{}
	for i := 0; i < 10; i++ {
		messages = append(messages, domain.Message{
			ID:             domain.NewID("msg"),
			ConversationID: conversation.ID,
			AgentID:        "main",
			Role:           domain.RoleUser,
			Content:        textContent(strings.Repeat(fmt.Sprintf("old message %d ", i), 80)),
			CreatedAt:      time.Now().UTC(),
		})
	}
	runtime := Runtime{AutoCompact: AutoCompactConfig{
		Enabled:              true,
		TriggerPercent:       0.01,
		ReservedOutputTokens: 1,
		BufferTokens:         1,
		KeepRecentMessages:   2,
	}}
	state := &domain.AgentState{
		Conversation:  conversation,
		Run:           domain.Run{ID: "run-1"},
		ContextWindow: 100,
	}
	compacted, err := (DefaultContextCompressor{}).autoCompactMessages(ctx, &runtime, state, messages)
	if err != nil {
		t.Fatal(err)
	}
	if len(compacted) >= len(messages) {
		t.Fatalf("messages were not compacted with run context window: %d >= %d", len(compacted), len(messages))
	}
}

func TestContextManagerPreparesOncePerRun(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	conversation, userMessage := seedConversation(t, ctx, store)
	manager := &countingContextManager{}
	runtime := Runtime{
		ContextManager: manager,
		LLM: &scriptedClient{
			streams: [][]llm.Chunk{
				{
					{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
						ID:        "tool-1",
						Name:      "echo",
						Arguments: map[string]any{"text": "ok"},
					}},
					{Type: llm.ChunkDone},
				},
				{
					{Type: llm.ChunkText, Text: "done"},
					{Type: llm.ChunkDone},
				},
			},
		},
		Tools:  tools.NewStaticRegistry(echoTool{}),
		Store:  store,
		Limits: Limits{MaxIterations: 3, MaxToolCalls: 4},
	}
	if _, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if manager.prepareCalls != 1 {
		t.Fatalf("prepare calls = %d, want 1", manager.prepareCalls)
	}
	if manager.modelCalls != 2 {
		t.Fatalf("model calls = %d, want 2", manager.modelCalls)
	}
}

func TestContextManagerFinishesOncePerRun(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	conversation, userMessage := seedConversation(t, ctx, store)
	manager := &countingContextManager{}
	runtime := Runtime{
		ContextManager: manager,
		LLM: &llm.FakeClient{Chunks: []llm.Chunk{
			{Type: llm.ChunkText, Text: "done"},
			{Type: llm.ChunkDone},
		}},
		Store:  store,
		Limits: Limits{MaxIterations: 1, MaxToolCalls: 1},
	}
	if _, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if manager.finishCalls != 1 {
		t.Fatalf("finish calls = %d, want 1", manager.finishCalls)
	}
}

func TestContextManagerFinishErrorDoesNotFailCompletedRun(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	conversation, userMessage := seedConversation(t, ctx, store)
	manager := &failingFinishContextManager{}
	runtime := Runtime{
		ContextManager: manager,
		LLM: &llm.FakeClient{Chunks: []llm.Chunk{
			{Type: llm.ChunkText, Text: "done"},
			{Type: llm.ChunkDone},
		}},
		Store:  store,
		Limits: Limits{MaxIterations: 1, MaxToolCalls: 1},
	}
	run, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if run.Status != domain.RunCompleted {
		t.Fatalf("run status = %s, want %s", run.Status, domain.RunCompleted)
	}
	if manager.finishCalls != 1 {
		t.Fatalf("finish calls = %d, want 1", manager.finishCalls)
	}
}

func TestRunUsesContextManager(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	conversation, userMessage := seedConversation(t, ctx, store)
	client := &captureClient{}
	manager := &fixedContextManager{content: "manager 提供的上下文"}
	runtime := Runtime{
		LLM:            client,
		Store:          store,
		Limits:         Limits{MaxIterations: 1, MaxToolCalls: 1},
		ContextManager: manager,
	}
	if _, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if manager.prepareCalls != 1 {
		t.Fatalf("prepare calls = %d, want 1", manager.prepareCalls)
	}
	if manager.modelCalls != 1 {
		t.Fatalf("model calls = %d, want 1", manager.modelCalls)
	}
	if len(client.requests) != 1 || len(client.requests[0].Messages) != 1 {
		t.Fatalf("requests = %#v", client.requests)
	}
	if got := client.requests[0].Messages[0].Content[0].Text; got != "manager 提供的上下文" {
		t.Fatalf("request message = %q", got)
	}
}

func TestDefaultContextManagerUsesContextCompressor(t *testing.T) {
	ctx := context.Background()
	compressor := &fixedContextCompressor{content: "compressor 提供的上下文"}
	manager := DefaultContextManager{
		Compressor:  compressor,
		Compression: ContextCompressionConfig{ContextWindow: 100, TriggerTokenPercent: 0.01},
	}
	runtime := Runtime{}
	state := &domain.AgentState{
		Conversation: domain.Conversation{ID: "conv-1"},
		AgentConfig:  domain.AgentConfig{ID: "main"},
		Messages: []domain.Message{{
			ID:             "msg-original",
			ConversationID: "conv-1",
			AgentID:        "main",
			Role:           domain.RoleUser,
			Content:        textContent("原始上下文"),
		}},
	}
	if err := manager.PrepareRunContext(ctx, &runtime, state); err != nil {
		t.Fatalf("PrepareRunContext() error = %v", err)
	}
	messages, err := manager.ModelMessages(ctx, &runtime, state)
	if err != nil {
		t.Fatalf("ModelMessages() error = %v", err)
	}
	if compressor.calls != 1 {
		t.Fatalf("compressor calls = %d, want 1", compressor.calls)
	}
	if len(messages) != 1 || messages[0].Content[0].Text != "compressor 提供的上下文" {
		t.Fatalf("messages = %#v", messages)
	}
}

func TestDefaultContextManagerSkipsCompressorBelowThreshold(t *testing.T) {
	ctx := context.Background()
	compressor := &fixedContextCompressor{content: "compressor 提供的上下文"}
	manager := DefaultContextManager{
		Compressor:  compressor,
		Compression: ContextCompressionConfig{ContextWindow: 10000, TriggerTokenPercent: 0.90},
	}
	runtime := Runtime{}
	state := &domain.AgentState{
		Conversation: domain.Conversation{ID: "conv-1"},
		AgentConfig:  domain.AgentConfig{ID: "main"},
		Messages: []domain.Message{{
			ID:             "msg-original",
			ConversationID: "conv-1",
			AgentID:        "main",
			Role:           domain.RoleUser,
			Content:        textContent("原始上下文"),
		}},
	}
	if err := manager.PrepareRunContext(ctx, &runtime, state); err != nil {
		t.Fatalf("PrepareRunContext() error = %v", err)
	}
	messages, err := manager.ModelMessages(ctx, &runtime, state)
	if err != nil {
		t.Fatalf("ModelMessages() error = %v", err)
	}
	if compressor.calls != 0 {
		t.Fatalf("compressor calls = %d, want 0", compressor.calls)
	}
	if !messageTextExists(messages, "原始上下文") || messageTextExists(messages, "compressor 提供的上下文") {
		t.Fatalf("messages = %#v", messages)
	}
}

func TestDefaultContextManagerPreparesRunContextSnapshot(t *testing.T) {
	ctx := context.Background()
	manager := DefaultContextManager{}
	runtime := Runtime{}
	state := &domain.AgentState{
		Conversation: domain.Conversation{ID: "conv-1"},
		AgentConfig:  domain.AgentConfig{ID: "main"},
		Run:          domain.Run{ID: "run-1"},
		Messages: []domain.Message{{
			ID:             "msg-original",
			ConversationID: "conv-1",
			AgentID:        "main",
			Role:           domain.RoleUser,
			Content:        textContent("原始上下文"),
		}},
	}
	if err := manager.PrepareRunContext(ctx, &runtime, state); err != nil {
		t.Fatalf("PrepareRunContext() error = %v", err)
	}
	if state.RunContextSnapshot.RunID != state.Run.ID {
		t.Fatalf("snapshot run id = %q, want %q", state.RunContextSnapshot.RunID, state.Run.ID)
	}
	if len(state.RunContextSnapshot.Messages) != 2 {
		t.Fatalf("snapshot messages = %d, want 2", len(state.RunContextSnapshot.Messages))
	}
	if len(state.RunContextSnapshot.Blocks) != 2 {
		t.Fatalf("snapshot blocks = %d, want 2", len(state.RunContextSnapshot.Blocks))
	}
	stableBlock := state.RunContextSnapshot.Blocks[0]
	if stableBlock.Name != "system_prompt" || stableBlock.Role != domain.ContextBlockStable || stableBlock.MessageCount != 1 {
		t.Fatalf("stable block = %#v", stableBlock)
	}
	conversationBlock := state.RunContextSnapshot.Blocks[1]
	if conversationBlock.Name != "conversation_messages" || conversationBlock.Role != domain.ContextBlockConversation || conversationBlock.MessageCount != 1 {
		t.Fatalf("conversation block = %#v", conversationBlock)
	}
}

func TestDefaultContextManagerReviewsRecallImpact(t *testing.T) {
	ctx := context.Background()
	reviewer := &reviewMemoryAgent{}
	runtime := Runtime{MemoryAgent: reviewer}
	state := &domain.AgentState{
		Conversation: domain.Conversation{ID: "conv-review"},
		AgentConfig:  domain.AgentConfig{ID: "agent-review", Name: "员工"},
		Run:          domain.Run{ID: "run-review"},
		Messages: []domain.Message{{
			ID:             "msg-review",
			ConversationID: "conv-review",
			AgentID:        "agent-review",
			Role:           domain.RoleAssistant,
			Content:        textContent("基于 recall 完成了回答"),
		}},
	}
	runtime.appendMemoryRecallRecord(state.Run.ID, MemoryRecallRecord{
		Query:  "用户对长期记忆系统的偏好是什么？",
		Result: "## 回忆结果\n用户喜欢图结构。",
	})
	if err := (DefaultContextManager{}).FinishRunContext(ctx, &runtime, state); err != nil {
		t.Fatal(err)
	}
	if reviewer.calls != 1 {
		t.Fatalf("review calls = %d, want 1", reviewer.calls)
	}
	if len(reviewer.last.RecallRecords) != 1 || reviewer.last.RecallRecords[0].Query != "用户对长期记忆系统的偏好是什么？" {
		t.Fatalf("review request recall records = %#v", reviewer.last.RecallRecords)
	}
	if len(reviewer.last.Messages) != 1 || reviewer.last.Messages[0].ID != "msg-review" {
		t.Fatalf("review request messages = %#v", reviewer.last.Messages)
	}
}

func TestDefaultContextManagerSkipsRecallImpactWithoutRecords(t *testing.T) {
	ctx := context.Background()
	reviewer := &reviewMemoryAgent{}
	runtime := Runtime{MemoryAgent: reviewer}
	state := &domain.AgentState{
		Conversation: domain.Conversation{ID: "conv-review"},
		AgentConfig:  domain.AgentConfig{ID: "agent-review", Name: "员工"},
		Run:          domain.Run{ID: "run-review"},
	}
	if err := (DefaultContextManager{}).FinishRunContext(ctx, &runtime, state); err != nil {
		t.Fatal(err)
	}
	if reviewer.calls != 0 {
		t.Fatalf("review calls = %d, want 0", reviewer.calls)
	}
}

func TestRunExecutesToolAndContinues(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)

	runtime := Runtime{
		LLM: &scriptedClient{
			streams: [][]llm.Chunk{
				{
					{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
						ID:        "tool-1",
						Name:      "echo",
						Arguments: map[string]any{"text": "ok"},
					}},
					{Type: llm.ChunkDone},
				},
				{
					{Type: llm.ChunkText, Text: "工具返回 ok"},
					{Type: llm.ChunkDone},
				},
			},
		},
		Tools:  tools.NewStaticRegistry(echoTool{}),
		Store:  store,
		Events: bus,
		Limits: Limits{MaxIterations: 3, MaxToolCalls: 4},
	}

	run, err := runtime.Run(ctx, RunInput{
		ConversationID: conversation.ID,
		MessageID:      userMessage.ID,
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if run.Status != domain.RunCompleted {
		t.Fatalf("run.Status = %s, want %s", run.Status, domain.RunCompleted)
	}

	messages, err := store.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatalf("ListMessages() error = %v", err)
	}
	if len(messages) != 4 {
		t.Fatalf("len(messages) = %d, want 4", len(messages))
	}
	if messages[2].Role != domain.RoleTool {
		t.Fatalf("messages[2].Role = %s, want %s", messages[2].Role, domain.RoleTool)
	}
	if got := messages[3].Content[0].Text; got != "工具返回 ok" {
		t.Fatalf("final assistant text = %q", got)
	}

	wantEvents := []domain.EventType{
		domain.EventRunStarted,
		domain.EventToolStarted,
		domain.EventToolCompleted,
		domain.EventAssistantDelta,
		domain.EventAssistantCompleted,
		domain.EventRunCompleted,
	}
	assertEventTypes(t, bus.Events(), wantEvents)
}

func TestRunKeepsInitialModelAcrossToolIterations(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	conversation, userMessage := seedConversation(t, ctx, store)
	settings, err := store.GetSettings(ctx)
	if err != nil {
		t.Fatalf("GetSettings() error = %v", err)
	}
	for index := range settings.Agents.Items {
		if settings.Agents.Items[index].ID == "main" {
			settings.Agents.Items[index].BuiltIn = false
			settings.Agents.Items[index].ModelName = ""
		}
	}
	if err := store.SaveSettings(ctx, settings); err != nil {
		t.Fatalf("SaveSettings() error = %v", err)
	}

	client := &scriptedClient{
		streams: [][]llm.Chunk{
			{
				{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
					ID:        "tool-1",
					Name:      "switch_model",
					Arguments: map[string]any{"text": "ok"},
				}},
				{Type: llm.ChunkDone},
			},
			{
				{Type: llm.ChunkText, Text: "done"},
				{Type: llm.ChunkDone},
			},
		},
	}
	runtime := Runtime{
		LLM:          client,
		Store:        store,
		DefaultModel: "first-model",
		Limits:       Limits{MaxIterations: 3, MaxToolCalls: 4},
	}
	runtime.Tools = tools.NewStaticRegistry(switchModelTool{runtime: &runtime})

	if _, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(client.requests) != 2 {
		t.Fatalf("model calls = %d, want 2", len(client.requests))
	}
	for index, req := range client.requests {
		if req.Model != "first-model" {
			t.Fatalf("request %d model = %q, want first-model", index, req.Model)
		}
	}
	if runtime.DefaultModel != "second-model" {
		t.Fatalf("DefaultModel = %q, want second-model", runtime.DefaultModel)
	}
}

func TestRunPersistsToolResultWhenCancelledAfterToolExecution(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, context.Background(), store)

	runtime := Runtime{
		LLM: &scriptedClient{
			streams: [][]llm.Chunk{
				{
					{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
						ID:        "tool-1",
						Name:      "cancel_after_echo",
						Arguments: map[string]any{"text": "ok"},
					}},
					{Type: llm.ChunkDone},
				},
				{
					{Type: llm.ChunkText, Text: "不应继续调用模型"},
					{Type: llm.ChunkDone},
				},
			},
		},
		Tools:  tools.NewStaticRegistry(cancelAfterExecuteTool{cancel: cancel}),
		Store:  store,
		Events: bus,
		Limits: Limits{MaxIterations: 3, MaxToolCalls: 4},
	}

	run, err := runtime.Run(ctx, RunInput{
		ConversationID: conversation.ID,
		MessageID:      userMessage.ID,
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Run() error = %v, want context.Canceled", err)
	}
	if run.Status != domain.RunCancelled {
		t.Fatalf("run.Status = %s, want %s", run.Status, domain.RunCancelled)
	}

	messages, err := store.ListMessages(context.Background(), conversation.ID)
	if err != nil {
		t.Fatalf("ListMessages() error = %v", err)
	}
	if len(messages) != 3 {
		t.Fatalf("len(messages) = %d, want 3", len(messages))
	}
	if len(messages[1].ToolCalls) != 1 || messages[1].ToolCalls[0].ID != "tool-1" {
		t.Fatalf("assistant tool calls = %#v", messages[1].ToolCalls)
	}
	if messages[2].Role != domain.RoleTool || messages[2].ToolResult == nil {
		t.Fatalf("messages[2] = %#v, want tool result", messages[2])
	}
	if got := messages[2].ToolResult.ToolCallID; got != "tool-1" {
		t.Fatalf("tool result id = %s, want tool-1", got)
	}
	if got := messages[2].ToolResult.Content; got != "ok" {
		t.Fatalf("tool result content = %q, want ok", got)
	}
}

func TestRunRepairsIncompleteToolResultsBeforeModelRequest(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)
	assistant := domain.Message{
		ID:             "msg-assistant-tools",
		ConversationID: conversation.ID,
		AgentID:        "main",
		Role:           domain.RoleAssistant,
		ToolCalls: []domain.ToolCall{
			{ID: "tool-1", Name: "echo", Arguments: map[string]any{"text": "ok"}},
		},
		RunID:     "run-old",
		CreatedAt: time.Now().UTC(),
	}
	if err := store.AddMessage(ctx, assistant); err != nil {
		t.Fatalf("AddMessage() error = %v", err)
	}
	client := &captureClient{}
	runtime := Runtime{
		LLM:    client,
		Store:  store,
		Events: bus,
		Limits: Limits{MaxIterations: 1, MaxToolCalls: 4},
	}

	run, err := runtime.Run(ctx, RunInput{
		ConversationID: conversation.ID,
		MessageID:      userMessage.ID,
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if run.Status != domain.RunCompleted {
		t.Fatalf("run.Status = %s, want %s", run.Status, domain.RunCompleted)
	}
	if len(client.requests) != 1 {
		t.Fatalf("requests length = %d, want 1", len(client.requests))
	}
	requestMessages := client.requests[0].Messages
	if len(requestMessages) != 4 {
		t.Fatalf("request messages = %#v", requestMessages)
	}
	repairedMessage := requestMessages[len(requestMessages)-1]
	if repairedMessage.Role != domain.RoleTool || repairedMessage.ToolResult == nil {
		t.Fatalf("repaired request message = %#v", repairedMessage)
	}
	if got := repairedMessage.ToolResult.ToolCallID; got != "tool-1" {
		t.Fatalf("repaired tool id = %s, want tool-1", got)
	}

	messages, err := store.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatalf("ListMessages() error = %v", err)
	}
	if len(messages) != 4 {
		t.Fatalf("len(messages) = %d, want 4", len(messages))
	}
	if messages[2].Role != domain.RoleTool || messages[2].ToolResult == nil {
		t.Fatalf("persisted repaired message = %#v", messages[2])
	}
}

func TestRunAppendsPendingUserInputAfterTools(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)
	inbox := NewMemoryAgentInbox()
	inbox.Add(domain.Message{
		ID:             "msg-pending",
		ConversationID: conversation.ID,
		AgentID:        "main",
		Role:           domain.RoleUser,
		Content:        textContent("顺便更新标题"),
		CreatedAt:      time.Now().UTC(),
	})
	client := &scriptedClient{
		streams: [][]llm.Chunk{
			{
				{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
					ID:        "tool-1",
					Name:      "echo",
					Arguments: map[string]any{"text": "ok"},
				}},
				{Type: llm.ChunkDone},
			},
			{
				{Type: llm.ChunkText, Text: "已按追加要求更新"},
				{Type: llm.ChunkDone},
			},
		},
	}

	runtime := Runtime{
		LLM:    client,
		Tools:  tools.NewStaticRegistry(echoTool{}),
		Store:  store,
		Events: bus,
		Inbox:  inbox,
		Limits: Limits{MaxIterations: 3, MaxToolCalls: 4},
	}

	run, err := runtime.Run(ctx, RunInput{
		ConversationID: conversation.ID,
		MessageID:      userMessage.ID,
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if run.Status != domain.RunCompleted {
		t.Fatalf("run.Status = %s, want %s", run.Status, domain.RunCompleted)
	}

	messages, err := store.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatalf("ListMessages() error = %v", err)
	}
	if len(messages) != 5 {
		t.Fatalf("len(messages) = %d, want 5", len(messages))
	}
	if messages[2].Role != domain.RoleTool || messages[3].Role != domain.RoleUser {
		t.Fatalf("message order = %s, %s; want tool, user", messages[2].Role, messages[3].Role)
	}
	if got := messages[3].Content[0].Text; got != "顺便更新标题" {
		t.Fatalf("pending user input = %q", got)
	}
	if len(client.requests) != 2 {
		t.Fatalf("model calls = %d, want 2", len(client.requests))
	}
	secondRequest := client.requests[1].Messages
	if len(secondRequest) < 4 || secondRequest[len(secondRequest)-1].Role != domain.RoleUser {
		t.Fatalf("second request messages = %#v", secondRequest)
	}
	if got := secondRequest[len(secondRequest)-1].Content[0].Text; got != "顺便更新标题" {
		t.Fatalf("second request last message = %q", got)
	}
}

func TestRunOnlyDrainsPendingInputForCurrentAgent(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)
	inbox := NewMemoryAgentInbox()
	inbox.Add(domain.Message{
		ID:             "msg-other-agent",
		ConversationID: conversation.ID,
		AgentID:        "general-1",
		Role:           domain.RoleUser,
		Content:        textContent("给 general 的消息"),
		CreatedAt:      time.Now().UTC(),
	})
	client := &scriptedClient{
		streams: [][]llm.Chunk{
			{
				{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
					ID:        "tool-1",
					Name:      "echo",
					Arguments: map[string]any{"text": "ok"},
				}},
				{Type: llm.ChunkDone},
			},
			{
				{Type: llm.ChunkText, Text: "main 完成"},
				{Type: llm.ChunkDone},
			},
		},
	}
	runtime := Runtime{
		LLM:    client,
		Tools:  tools.NewStaticRegistry(echoTool{}),
		Store:  store,
		Events: bus,
		Inbox:  inbox,
		Limits: Limits{MaxIterations: 3, MaxToolCalls: 4},
	}

	run, err := runtime.Run(ctx, RunInput{
		ConversationID: conversation.ID,
		MessageID:      userMessage.ID,
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if run.Status != domain.RunCompleted {
		t.Fatalf("run.Status = %s, want %s", run.Status, domain.RunCompleted)
	}
	messages, err := store.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatalf("ListMessages() error = %v", err)
	}
	for _, message := range messages {
		if message.ID == "msg-other-agent" {
			t.Fatalf("other agent pending input was appended to main run")
		}
	}
}

func TestRunInjectsSkillListing(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)
	workspace := t.TempDir()
	conversation.WorkspacePath = workspace
	if err := store.UpdateConversation(ctx, conversation); err != nil {
		t.Fatalf("UpdateConversation() error = %v", err)
	}
	writeRuntimeTestFile(t, filepath.Join(workspace, ".nocode", "skills", "design", "SKILL.md"), `---
name: design
description: 设计技能
---
# Design Skill
`)
	client := &captureClient{}

	runtime := Runtime{
		LLM: client,
		Tools: tools.NewStaticRegistry(
			tools.RecruitEmployeeTool{},
			tools.ListPositionsTool{},
			tools.ListEmployeesTool{},
			tools.SendMessageTool{},
			tools.ReadMessageTool{},
			tools.InvokeSkillTool{},
		),
		Store:  store,
		Events: bus,
		Limits: Limits{MaxIterations: 3, MaxToolCalls: 4},
	}

	if _, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(client.requests) != 1 {
		t.Fatalf("requests length = %d", len(client.requests))
	}
	if len(client.requests[0].Messages) == 0 || client.requests[0].Messages[0].Role != domain.RoleSystem {
		t.Fatalf("first message = %#v", client.requests[0].Messages)
	}
	if got := client.requests[0].Messages[0].Content[0].Text; !strings.Contains(got, "- design: 设计技能") {
		t.Fatalf("skill listing = %q", got)
	}
	if len(client.requests[0].Tools) != 6 || client.requests[0].Tools[0].Name != "recruit_employee" || client.requests[0].Tools[1].Name != "list_positions" || client.requests[0].Tools[2].Name != "list_employees" || client.requests[0].Tools[3].Name != "send_message" || client.requests[0].Tools[4].Name != "read_message" || client.requests[0].Tools[5].Name != "invoke_skill" {
		t.Fatalf("tools = %#v", client.requests[0].Tools)
	}
}

func TestRunInjectsDefaultAgentPromptAndInstructions(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)
	workspace := t.TempDir()
	conversation.WorkspacePath = workspace
	if err := store.UpdateConversation(ctx, conversation); err != nil {
		t.Fatalf("UpdateConversation() error = %v", err)
	}
	writeRuntimeTestFile(t, filepath.Join(workspace, "AGENTS.md"), `# 项目指令

注释和文档使用中文。
`)
	client := &captureClient{}

	runtime := Runtime{
		LLM:    client,
		Store:  store,
		Events: bus,
		Limits: Limits{MaxIterations: 3, MaxToolCalls: 4},
	}

	if _, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(client.requests) != 1 {
		t.Fatalf("requests length = %d", len(client.requests))
	}
	if len(client.requests[0].Messages) == 0 || client.requests[0].Messages[0].Role != domain.RoleSystem {
		t.Fatalf("first message = %#v", client.requests[0].Messages)
	}
	systemText := client.requests[0].Messages[0].Content[0].Text
	for _, want := range []string{
		"你是 nocode 的主负责人员工",
		"# 会话系统消息",
		"`<system message>`",
		"# 环境上下文",
		"# Claude instructions",
		"注释和文档使用中文。",
	} {
		if !strings.Contains(systemText, want) {
			t.Fatalf("default agent prompt missing %q in %q", want, systemText)
		}
	}
}

func TestRunKeepsConversationSystemNoticeAsUserMessage(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)
	notice := domain.Message{
		ID:             "msg-notice",
		ConversationID: conversation.ID,
		AgentID:        "main",
		Role:           domain.RoleUser,
		Content:        textContent("<system message> 你已被 Agent \"Main\" 拉入当前团队。"),
		CreatedAt:      time.Now().UTC(),
	}
	if err := store.AddMessage(ctx, notice); err != nil {
		t.Fatalf("AddMessage() error = %v", err)
	}
	client := &captureClient{}

	runtime := Runtime{
		LLM:    client,
		Store:  store,
		Events: bus,
		Limits: Limits{MaxIterations: 3, MaxToolCalls: 4},
	}

	if _, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(client.requests) != 1 {
		t.Fatalf("requests length = %d", len(client.requests))
	}
	systemMessages := 0
	foundNotice := false
	for _, message := range client.requests[0].Messages {
		if message.Role == domain.RoleSystem {
			systemMessages++
		}
		if message.ID == notice.ID {
			foundNotice = true
			if message.Role != domain.RoleUser {
				t.Fatalf("notice role = %s, want %s", message.Role, domain.RoleUser)
			}
		}
	}
	if systemMessages != 1 || !foundNotice {
		t.Fatalf("request messages = %#v", client.requests[0].Messages)
	}
}

func TestRunInjectsRootAgentPrompt(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)
	workspace := t.TempDir()
	conversation.WorkspacePath = workspace
	conversation.Team.CollaborationProtocol = "团队协议：Plan 先给方案，Main 负责执行。"
	conversation.Team.LeaderAgentType = "plan"
	conversation.Team.AgentTypes = []domain.TeamAgentConfig{{Type: "plan"}}
	conversation.Participants = []domain.ConversationAgent{{ID: "plan", Type: "plan", Name: "Plan", JoinedAt: time.Now().UTC()}}
	if err := store.UpdateConversation(ctx, conversation); err != nil {
		t.Fatalf("UpdateConversation() error = %v", err)
	}
	settings, err := store.GetSettings(ctx)
	if err != nil {
		t.Fatalf("GetSettings() error = %v", err)
	}
	for index := range settings.Agents.Items {
		if settings.Agents.Items[index].ID == "plan" {
			settings.Agents.Items[index].BuiltIn = false
			settings.Agents.Items[index].Description = "规划型 Agent"
			settings.Agents.Items[index].Enabled = true
			settings.Agents.Items[index].SystemPrompt = "你是规划型 Agent，只做方案设计。"
		}
	}
	if err := store.SaveSettings(ctx, settings); err != nil {
		t.Fatalf("SaveSettings() error = %v", err)
	}
	client := &captureClient{}

	runtime := Runtime{
		LLM:    client,
		Store:  store,
		Events: bus,
		Limits: Limits{MaxIterations: 3, MaxToolCalls: 4},
	}

	if _, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(client.requests) != 1 {
		t.Fatalf("requests length = %d", len(client.requests))
	}
	if got := client.requests[0].Messages[0].Content[0].Text; !strings.Contains(got, "你是规划型 Agent") || !strings.Contains(got, "团队协议：Plan 先给方案") {
		t.Fatalf("root agent prompt = %q", got)
	}
}

func TestWriteFilePublishesDiff(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)
	conversation.WorkspacePath = t.TempDir()
	if err := store.UpdateConversation(ctx, conversation); err != nil {
		t.Fatalf("UpdateConversation() error = %v", err)
	}
	runtime := Runtime{
		LLM: &scriptedClient{streams: [][]llm.Chunk{
			{
				{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
					ID:        "write-1",
					Name:      "write",
					Arguments: map[string]any{"file_path": "notes.txt", "content": "hello\nworld"},
				}},
				{Type: llm.ChunkDone},
			},
			{{Type: llm.ChunkText, Text: "done"}, {Type: llm.ChunkDone}},
		}},
		Tools:       tools.NewStaticRegistry(tools.WriteTool{}),
		Store:       store,
		Events:      bus,
		Permissions: permissions.AllowAll{},
		Limits:      Limits{MaxIterations: 3, MaxToolCalls: 4},
	}
	if _, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	var payload map[string]any
	for _, event := range bus.Events() {
		if event.Type == domain.EventFileChanged {
			payload, _ = event.Payload.(map[string]any)
		}
	}
	if payload == nil {
		t.Fatalf("file changed event not found: %#v", bus.Events())
	}
	if payload["toolCallId"] != domain.ID("write-1") || payload["changeType"] != "created_or_modified" {
		t.Fatalf("payload = %#v", payload)
	}
	if diff, _ := payload["diff"].(string); !strings.Contains(diff, "+hello") || !strings.Contains(diff, "diff --git") {
		t.Fatalf("diff = %q", diff)
	}
}

func TestRunExecutesToolCallsInParallel(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)
	started := make(chan string, 2)
	release := make(chan struct{})
	runtime := Runtime{
		LLM: &scriptedClient{streams: [][]llm.Chunk{
			{
				{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
					ID:        "tool-a",
					Name:      "block_a",
					Arguments: map[string]any{},
				}},
				{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
					ID:        "tool-b",
					Name:      "block_b",
					Arguments: map[string]any{},
				}},
				{Type: llm.ChunkDone},
			},
			{{Type: llm.ChunkText, Text: "done"}, {Type: llm.ChunkDone}},
		}},
		Tools: tools.NewStaticRegistry(
			blockingTool{name: "block_a", started: started, release: release},
			blockingTool{name: "block_b", started: started, release: release},
		),
		Store:  store,
		Events: bus,
		Limits: Limits{MaxIterations: 3, MaxToolCalls: 4},
	}

	done := make(chan error, 1)
	go func() {
		_, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID})
		done <- err
	}()

	seen := map[string]bool{}
	for len(seen) < 2 {
		select {
		case name := <-started:
			seen[name] = true
		case <-time.After(time.Second):
			t.Fatalf("tools did not start in parallel; seen=%#v", seen)
		}
	}
	close(release)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Run() timed out")
	}

	messages, err := store.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	var toolResults []domain.ID
	for _, message := range messages {
		if message.Role == domain.RoleTool && message.ToolResult != nil {
			toolResults = append(toolResults, message.ToolResult.ToolCallID)
		}
	}
	if got, want := fmt.Sprint(toolResults), "[tool-a tool-b]"; got != want {
		t.Fatalf("tool result order = %s, want %s", got, want)
	}
}

func TestRunPublishesTokenUsage(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)

	runtime := Runtime{
		LLM: llm.FakeClient{Chunks: []llm.Chunk{
			{Type: llm.ChunkText, Text: "ok"},
			{Type: llm.ChunkDone, Usage: map[string]int64{"prompt_tokens": 100, "completion_tokens": 20, "cached_tokens": 10}},
		}},
		Store:         store,
		Events:        bus,
		ContextWindow: 1000,
		Limits:        Limits{MaxIterations: 3, MaxToolCalls: 4},
	}

	if _, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	found := false
	for _, event := range bus.Events() {
		if event.Type != domain.EventRuntimeTokenUsage {
			continue
		}
		found = true
		payload, ok := event.Payload.(map[string]any)
		if !ok {
			t.Fatalf("payload = %#v", event.Payload)
		}
		if payload["input_tokens"] != int64(100) || payload["output_tokens"] != int64(20) || payload["tokens_left"] != int64(880) {
			t.Fatalf("usage = %#v", payload)
		}
	}
	if !found {
		t.Fatalf("token usage event not found: %#v", bus.Events())
	}
}

func TestRunPublishesTokenUsageAfterDoneChunk(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)

	runtime := Runtime{
		LLM: llm.FakeClient{Chunks: []llm.Chunk{
			{Type: llm.ChunkText, Text: "ok"},
			{Type: llm.ChunkDone},
			{Type: llm.ChunkDone, Usage: map[string]int64{"prompt_tokens": 100, "completion_tokens": 20}},
		}},
		Store:         store,
		Events:        bus,
		ContextWindow: 1000,
		Limits:        Limits{MaxIterations: 3, MaxToolCalls: 4},
	}

	if _, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	for _, event := range bus.Events() {
		if event.Type == domain.EventRuntimeTokenUsage {
			return
		}
	}
	t.Fatalf("token usage event not found after done chunk: %#v", bus.Events())
}

func TestRunCompletesWhenFinalUsageChunkDoesNotArrive(t *testing.T) {
	originalWait := finalUsageWait
	finalUsageWait = 10 * time.Millisecond
	t.Cleanup(func() {
		finalUsageWait = originalWait
	})

	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)

	runtime := Runtime{
		LLM: chunkThenHangingClient{chunks: []llm.Chunk{
			{Type: llm.ChunkText, Text: "ok"},
			{Type: llm.ChunkDone},
		}},
		Store:  store,
		Events: bus,
		Limits: Limits{MaxIterations: 3, MaxToolCalls: 4},
	}

	run, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if run.Status != domain.RunCompleted {
		t.Fatalf("run.Status = %s, want %s", run.Status, domain.RunCompleted)
	}
	if !hasEventType(bus.Events(), domain.EventRunCompleted) {
		t.Fatalf("run.completed event not found: %#v", bus.Events())
	}
}

func TestRunRetriesWhenProviderHangsAfterFirstDelta(t *testing.T) {
	originalTimeout := streamChunkIdleTimeout
	streamChunkIdleTimeout = 10 * time.Millisecond
	t.Cleanup(func() {
		streamChunkIdleTimeout = originalTimeout
	})

	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)
	client := &hangingThenSuccessClient{}

	runtime := Runtime{
		LLM:    client,
		Store:  store,
		Events: bus,
		Limits: Limits{MaxIterations: 3, MaxToolCalls: 4, MaxModelRetries: 1},
	}

	run, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if run.Status != domain.RunCompleted {
		t.Fatalf("run.Status = %s, want %s", run.Status, domain.RunCompleted)
	}
	if client.calls != 2 {
		t.Fatalf("client.calls = %d, want 2", client.calls)
	}
	want := []domain.EventType{
		domain.EventRunStarted,
		domain.EventAssistantDelta,
		domain.EventRunRetrying,
		domain.EventAssistantDelta,
		domain.EventAssistantCompleted,
		domain.EventRunCompleted,
	}
	assertEventTypes(t, bus.Events(), want)
}

func TestRunFailsAfterModelStreamIdleRetriesExhausted(t *testing.T) {
	originalTimeout := streamChunkIdleTimeout
	streamChunkIdleTimeout = 10 * time.Millisecond
	t.Cleanup(func() {
		streamChunkIdleTimeout = originalTimeout
	})

	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)
	client := &alwaysHangingAfterChunkClient{}

	runtime := Runtime{
		LLM:    client,
		Store:  store,
		Events: bus,
		Limits: Limits{MaxIterations: 3, MaxToolCalls: 4, MaxModelRetries: 1},
	}

	_, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID})
	if !errors.Is(err, errModelStreamIdleTimeout) {
		t.Fatalf("Run() error = %v, want %v", err, errModelStreamIdleTimeout)
	}
	if client.calls != 2 {
		t.Fatalf("client.calls = %d, want 2", client.calls)
	}
	runs, err := store.ListRunsByConversation(ctx, conversation.ID)
	if err != nil {
		t.Fatalf("ListRunsByConversation() error = %v", err)
	}
	if runs[len(runs)-1].Status != domain.RunFailed {
		t.Fatalf("run.Status = %s, want %s", runs[len(runs)-1].Status, domain.RunFailed)
	}
}

func TestRunRetriesModelTurn(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)
	client := &failingThenSuccessClient{}
	runtime := Runtime{
		LLM:    client,
		Store:  store,
		Events: bus,
		Limits: Limits{MaxIterations: 3, MaxToolCalls: 4, MaxModelRetries: 1},
	}
	run, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if run.Status != domain.RunCompleted {
		t.Fatalf("run.Status = %s", run.Status)
	}
	if client.calls != 2 {
		t.Fatalf("client calls = %d", client.calls)
	}
	want := []domain.EventType{
		domain.EventRunStarted,
		domain.EventRunRetrying,
		domain.EventAssistantDelta,
		domain.EventAssistantCompleted,
		domain.EventRunCompleted,
	}
	assertEventTypes(t, bus.Events(), want)
}

func TestRunMarksWaitingPermission(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	service := permissions.NewInteractiveService()
	conversation, userMessage := seedConversation(t, ctx, store)
	runtime := Runtime{
		LLM: llm.FakeClient{Chunks: []llm.Chunk{
			{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
				ID:        "tool-1",
				Name:      "ask_echo",
				Arguments: map[string]any{"text": "ok"},
			}},
			{Type: llm.ChunkDone},
		}},
		Tools:       tools.NewStaticRegistry(askEchoTool{}),
		Store:       store,
		Events:      bus,
		Permissions: service,
		Limits:      Limits{MaxIterations: 1, MaxToolCalls: 4},
	}

	done := make(chan error, 1)
	go func() {
		_, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID})
		done <- err
	}()
	waitRuntimePermission(t, service)
	runs, err := store.ListRunsByConversation(ctx, conversation.ID)
	if err != nil || len(runs) == 0 {
		t.Fatalf("ListRunsByConversation() error=%v runs=%#v", err, runs)
	}
	if runs[0].Status != domain.RunWaitingPermission {
		t.Fatalf("run.Status = %s, want %s", runs[0].Status, domain.RunWaitingPermission)
	}
	for _, pending := range service.List() {
		service.Resolve(pending.Request.ID, permissions.Decision{Allowed: true})
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatalf("Run() expected max iteration error after approved tool")
		}
	case <-time.After(time.Second):
		t.Fatalf("Run() timed out")
	}
}

func TestFullAccessSkipsToolPermission(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	service := permissions.NewInteractiveService()
	conversation, userMessage := seedConversation(t, ctx, store)
	runtime := Runtime{
		LLM: &scriptedClient{streams: [][]llm.Chunk{
			{
				{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
					ID:        "tool-1",
					Name:      "ask_echo",
					Arguments: map[string]any{"text": "ok"},
				}},
				{Type: llm.ChunkDone},
			},
			{{Type: llm.ChunkText, Text: "done"}, {Type: llm.ChunkDone}},
		}},
		Tools:       tools.NewStaticRegistry(askEchoTool{}),
		Store:       store,
		Events:      bus,
		Permissions: service,
		Limits:      Limits{MaxIterations: 3, MaxToolCalls: 4},
	}

	run, err := runtime.Run(ctx, RunInput{
		ConversationID:     conversation.ID,
		MessageID:          userMessage.ID,
		ToolPermissionMode: ToolPermissionFullAccess,
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if run.Status != domain.RunCompleted {
		t.Fatalf("run.Status = %s", run.Status)
	}
	if pending := service.List(); len(pending) != 0 {
		t.Fatalf("pending permissions = %#v", pending)
	}
	for _, event := range bus.Events() {
		if event.Type == domain.EventToolPermissionRequired {
			t.Fatalf("permission event should not be published in full access mode")
		}
	}
}

func seedConversation(t *testing.T, ctx context.Context, s *store.MemoryStore) (domain.Conversation, domain.Message) {
	t.Helper()
	now := time.Now().UTC()
	conversation := domain.Conversation{
		ID:       "conv-1",
		Title:    "测试会话",
		ThreadID: "thread-1",
		Team: domain.ConversationTeam{
			ID:              "dev",
			Name:            "内置团队",
			LeaderAgentType: "main",
			AgentTypes:      []domain.TeamAgentConfig{{Type: "main"}},
		},
		Participants:  []domain.ConversationAgent{{ID: "main", Type: "main", Name: "Main", JoinedAt: now}},
		WorkspacePath: "/tmp",
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := s.CreateConversation(ctx, conversation); err != nil {
		t.Fatalf("CreateConversation() error = %v", err)
	}
	settings, err := s.GetSettings(ctx)
	if err != nil {
		t.Fatalf("GetSettings() error = %v", err)
	}
	settings.Agents.Items = []domain.AgentConfig{
		{
			ID:           "main",
			Name:         "Main",
			Enabled:      true,
			ModelName:    "fake-model",
			SystemPrompt: "你是 nocode 的主负责人员工。",
			Toolbox: domain.AgentToolboxConfig{
				Tools:  []string{"*"},
				Skills: []string{"*"},
			},
		},
		{
			ID:           "plan",
			Name:         "Plan",
			Enabled:      true,
			SystemPrompt: "你是规划型 Agent，只做方案设计。",
			Toolbox: domain.AgentToolboxConfig{
				Tools:  []string{"*"},
				Skills: []string{"*"},
			},
		},
	}
	for index := range settings.Agents.Items {
		if settings.Agents.Items[index].ID == "main" {
			settings.Agents.Items[index].BuiltIn = false
			settings.Agents.Items[index].ModelName = "fake-model"
			settings.Agents.Items[index].Toolbox.Tools = []string{"*"}
			settings.Agents.Items[index].Toolbox.Skills = []string{"*"}
		}
	}
	if err := s.SaveSettings(ctx, settings); err != nil {
		t.Fatalf("SaveSettings() error = %v", err)
	}
	message := domain.Message{
		ID:             "msg-1",
		ConversationID: conversation.ID,
		AgentID:        "main",
		Role:           domain.RoleUser,
		Content: []domain.ContentBlock{
			{Type: domain.ContentText, Text: "hello"},
		},
		CreatedAt: now,
	}
	if err := s.AddMessage(ctx, message); err != nil {
		t.Fatalf("AddMessage() error = %v", err)
	}
	return conversation, message
}

func addToolMessage(t *testing.T, ctx context.Context, s *store.MemoryStore, conversationID domain.ID, toolCallID domain.ID, name string, content string) {
	t.Helper()
	message := domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: conversationID,
		AgentID:        "main",
		Role:           domain.RoleTool,
		Content:        textContent(content),
		ToolResult: &domain.ToolResult{
			ToolCallID: toolCallID,
			Name:       name,
			Content:    content,
		},
		CreatedAt: time.Now().UTC(),
	}
	if err := s.AddMessage(ctx, message); err != nil {
		t.Fatalf("AddMessage() error = %v", err)
	}
}

func addAssistantToolCall(t *testing.T, ctx context.Context, s *store.MemoryStore, conversationID domain.ID, toolCallID domain.ID, name string) {
	t.Helper()
	message := domain.Message{
		ID:             domain.NewID("msg"),
		ConversationID: conversationID,
		AgentID:        "main",
		Role:           domain.RoleAssistant,
		ToolCalls: []domain.ToolCall{{
			ID:        toolCallID,
			Name:      name,
			Arguments: map[string]any{},
		}},
		CreatedAt: time.Now().UTC(),
	}
	if err := s.AddMessage(ctx, message); err != nil {
		t.Fatalf("AddMessage() error = %v", err)
	}
}

func assertEventTypes(t *testing.T, events []domain.Event, want []domain.EventType) {
	t.Helper()
	if len(events) != len(want) {
		t.Fatalf("len(events) = %d, want %d; events = %#v", len(events), len(want), events)
	}
	for i := range want {
		if events[i].Type != want[i] {
			t.Fatalf("events[%d].Type = %s, want %s", i, events[i].Type, want[i])
		}
	}
}

func findEvent(t *testing.T, events []domain.Event, eventType domain.EventType) domain.Event {
	t.Helper()
	for _, event := range events {
		if event.Type == eventType {
			return event
		}
	}
	t.Fatalf("event %s not found in %#v", eventType, events)
	return domain.Event{}
}

func firstNonSystemMessage(t *testing.T, messages []domain.Message) domain.Message {
	t.Helper()
	for _, message := range messages {
		if message.Role != domain.RoleSystem {
			return message
		}
	}
	t.Fatalf("no non-system message in %#v", messages)
	return domain.Message{}
}

func messageTextExists(messages []domain.Message, text string) bool {
	for _, message := range messages {
		if messagePlainText(message) == text {
			return true
		}
	}
	return false
}

func toolResultTextExists(messages []domain.Message, text string) bool {
	for _, message := range messages {
		if message.Role == domain.RoleTool && message.ToolResult != nil && strings.Contains(message.ToolResult.Content, text) {
			return true
		}
	}
	return false
}

func nestedPayload(t *testing.T, event domain.Event) map[string]any {
	t.Helper()
	outer, ok := event.Payload.(map[string]any)
	if !ok {
		t.Fatalf("event payload is %T", event.Payload)
	}
	payload, ok := outer["payload"].(map[string]any)
	if !ok {
		t.Fatalf("nested payload is %T in %#v", outer["payload"], outer)
	}
	return payload
}

type echoTool struct{}

func (echoTool) Spec() tools.Spec {
	return tools.Spec{
		Name:           "echo",
		Description:    "返回 text 参数。",
		PermissionMode: tools.PermissionNone,
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"text": map[string]any{"type": "string"},
			},
		},
	}
}

func (echoTool) Execute(ctx context.Context, exec tools.Execution) (domain.ToolResult, error) {
	text, _ := exec.Call.Arguments["text"].(string)
	return domain.ToolResult{
		ToolCallID: exec.Call.ID,
		Name:       exec.Call.Name,
		Content:    text,
	}, nil
}

type askEchoTool struct{}

func (askEchoTool) Spec() tools.Spec {
	spec := echoTool{}.Spec()
	spec.Name = "ask_echo"
	spec.PermissionMode = tools.PermissionAsk
	return spec
}

func (askEchoTool) Execute(ctx context.Context, exec tools.Execution) (domain.ToolResult, error) {
	return echoTool{}.Execute(ctx, exec)
}

type switchModelTool struct {
	runtime *Runtime
}

func (switchModelTool) Spec() tools.Spec {
	spec := echoTool{}.Spec()
	spec.Name = "switch_model"
	return spec
}

func (t switchModelTool) Execute(ctx context.Context, exec tools.Execution) (domain.ToolResult, error) {
	if t.runtime != nil {
		t.runtime.DefaultModel = "second-model"
	}
	return echoTool{}.Execute(ctx, exec)
}

type cancelAfterExecuteTool struct {
	cancel context.CancelFunc
}

func (cancelAfterExecuteTool) Spec() tools.Spec {
	spec := echoTool{}.Spec()
	spec.Name = "cancel_after_echo"
	return spec
}

func (t cancelAfterExecuteTool) Execute(ctx context.Context, exec tools.Execution) (domain.ToolResult, error) {
	result, err := echoTool{}.Execute(ctx, exec)
	if t.cancel != nil {
		t.cancel()
	}
	return result, err
}

type blockingTool struct {
	name    string
	started chan<- string
	release <-chan struct{}
}

func (t blockingTool) Spec() tools.Spec {
	spec := echoTool{}.Spec()
	spec.Name = t.name
	return spec
}

func (t blockingTool) Execute(ctx context.Context, exec tools.Execution) (domain.ToolResult, error) {
	select {
	case t.started <- t.name:
	case <-ctx.Done():
		return domain.ToolResult{}, ctx.Err()
	}
	select {
	case <-t.release:
	case <-ctx.Done():
		return domain.ToolResult{}, ctx.Err()
	}
	return domain.ToolResult{
		ToolCallID: exec.Call.ID,
		Name:       exec.Call.Name,
		Content:    t.name + " done",
	}, nil
}

type scriptedClient struct {
	streams  [][]llm.Chunk
	calls    int
	requests []llm.Request
}

type captureClient struct {
	requests []llm.Request
}

func (c *captureClient) Stream(ctx context.Context, req llm.Request) (llm.Stream, error) {
	c.requests = append(c.requests, req)
	return captureStream{sent: false}, nil
}

type captureStream struct {
	sent bool
}

func (s captureStream) Close() error {
	return nil
}

func (s captureStream) Recv() (llm.Chunk, error) {
	if s.sent {
		return llm.Chunk{}, io.EOF
	}
	s.sent = true
	return llm.Chunk{Type: llm.ChunkDone}, nil
}

type fixedContextManager struct {
	content      string
	prepareCalls int
	modelCalls   int
	finishCalls  int
}

func (m *fixedContextManager) PrepareRunContext(ctx context.Context, runtime *Runtime, state *domain.AgentState) error {
	m.prepareCalls++
	return nil
}

func (m *fixedContextManager) ModelMessages(ctx context.Context, runtime *Runtime, state *domain.AgentState) ([]domain.Message, error) {
	m.modelCalls++
	return []domain.Message{{
		ID:             "manager-context",
		ConversationID: state.Conversation.ID,
		AgentID:        state.AgentConfig.ID,
		Role:           domain.RoleUser,
		Content:        textContent(m.content),
	}}, nil
}

func (m *fixedContextManager) FinishRunContext(ctx context.Context, runtime *Runtime, state *domain.AgentState) error {
	m.finishCalls++
	return nil
}

type fixedContextCompressor struct {
	content string
	calls   int
}

func (c *fixedContextCompressor) Compress(ctx context.Context, runtime *Runtime, state *domain.AgentState, messages []domain.Message) ([]domain.Message, error) {
	c.calls++
	return []domain.Message{{
		ID:             "compressor-context",
		ConversationID: state.Conversation.ID,
		AgentID:        state.AgentConfig.ID,
		Role:           domain.RoleUser,
		Content:        textContent(c.content),
	}}, nil
}

type fixedMemoryAgent struct {
	summary string
	calls   int
	last    MemoryAgentRequest
}

func (a *fixedMemoryAgent) OrganizeMemory(ctx context.Context, request MemoryAgentRequest) (MemoryAgentResult, error) {
	a.calls++
	a.last = request
	return MemoryAgentResult{CurrentMind: a.summary}, nil
}

type reviewMemoryAgent struct {
	calls int
	last  MemoryImpactReviewRequest
}

func (a *reviewMemoryAgent) OrganizeMemory(ctx context.Context, request MemoryAgentRequest) (MemoryAgentResult, error) {
	return MemoryAgentResult{}, nil
}

func (a *reviewMemoryAgent) ReviewRecallImpact(ctx context.Context, request MemoryImpactReviewRequest) error {
	a.calls++
	a.last = request
	return nil
}

type countingContextManager struct {
	inner        DefaultContextManager
	prepareCalls int
	modelCalls   int
	finishCalls  int
}

func (m *countingContextManager) PrepareRunContext(ctx context.Context, runtime *Runtime, state *domain.AgentState) error {
	m.prepareCalls++
	return m.inner.PrepareRunContext(ctx, runtime, state)
}

func (m *countingContextManager) ModelMessages(ctx context.Context, runtime *Runtime, state *domain.AgentState) ([]domain.Message, error) {
	m.modelCalls++
	return m.inner.ModelMessages(ctx, runtime, state)
}

func (m *countingContextManager) FinishRunContext(ctx context.Context, runtime *Runtime, state *domain.AgentState) error {
	m.finishCalls++
	return m.inner.FinishRunContext(ctx, runtime, state)
}

type failingFinishContextManager struct {
	inner       DefaultContextManager
	finishCalls int
}

func (m *failingFinishContextManager) PrepareRunContext(ctx context.Context, runtime *Runtime, state *domain.AgentState) error {
	return m.inner.PrepareRunContext(ctx, runtime, state)
}

func (m *failingFinishContextManager) ModelMessages(ctx context.Context, runtime *Runtime, state *domain.AgentState) ([]domain.Message, error) {
	return m.inner.ModelMessages(ctx, runtime, state)
}

func (m *failingFinishContextManager) FinishRunContext(ctx context.Context, runtime *Runtime, state *domain.AgentState) error {
	m.finishCalls++
	return errors.New("finish context failed")
}

type failingThenSuccessClient struct {
	calls int
}

type hangingThenSuccessClient struct {
	calls int
}

func (c *hangingThenSuccessClient) Stream(ctx context.Context, req llm.Request) (llm.Stream, error) {
	c.calls++
	if c.calls == 1 {
		return chunkThenHangingClient{chunks: []llm.Chunk{{Type: llm.ChunkText, Text: "温"}}}.Stream(ctx, req)
	}
	return llm.FakeClient{Chunks: []llm.Chunk{
		{Type: llm.ChunkText, Text: "完成"},
		{Type: llm.ChunkDone},
	}}.Stream(ctx, req)
}

type alwaysHangingAfterChunkClient struct {
	calls int
}

func (c *alwaysHangingAfterChunkClient) Stream(ctx context.Context, req llm.Request) (llm.Stream, error) {
	c.calls++
	return chunkThenHangingClient{chunks: []llm.Chunk{{Type: llm.ChunkText, Text: "温"}}}.Stream(ctx, req)
}

type chunkThenHangingClient struct {
	chunks []llm.Chunk
}

func (c chunkThenHangingClient) Stream(ctx context.Context, req llm.Request) (llm.Stream, error) {
	return &chunkThenHangingStream{
		ctx:    ctx,
		chunks: append([]llm.Chunk(nil), c.chunks...),
		closed: make(chan struct{}),
	}, nil
}

type chunkThenHangingStream struct {
	ctx    context.Context
	chunks []llm.Chunk
	index  int
	closed chan struct{}
}

func (s *chunkThenHangingStream) Recv() (llm.Chunk, error) {
	if s.index < len(s.chunks) {
		chunk := s.chunks[s.index]
		s.index++
		return chunk, nil
	}
	select {
	case <-s.ctx.Done():
		return llm.Chunk{}, s.ctx.Err()
	case <-s.closed:
		return llm.Chunk{}, io.EOF
	}
}

func (s *chunkThenHangingStream) Close() error {
	select {
	case <-s.closed:
	default:
		close(s.closed)
	}
	return nil
}

type recordingOutbound struct {
	conversationID domain.ID
	messageID      domain.ID
	text           string
}

func (h *recordingOutbound) DeliverAssistantMessage(ctx context.Context, conversationID domain.ID, messageID domain.ID, text string) error {
	h.conversationID = conversationID
	h.messageID = messageID
	h.text = text
	return nil
}

type failingOutbound struct{}

func (failingOutbound) DeliverAssistantMessage(ctx context.Context, conversationID domain.ID, messageID domain.ID, text string) error {
	return fmt.Errorf("delivery failed")
}

func (c *failingThenSuccessClient) Stream(ctx context.Context, req llm.Request) (llm.Stream, error) {
	c.calls++
	if c.calls == 1 {
		return nil, errors.New("temporary model error")
	}
	return llm.FakeClient{Chunks: []llm.Chunk{
		{Type: llm.ChunkText, Text: "ok"},
		{Type: llm.ChunkDone},
	}}.Stream(ctx, req)
}

func writeRuntimeTestFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
}

func waitRuntimePermission(t *testing.T, service *permissions.InteractiveService) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if len(service.List()) > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("permission was not created")
}

func (c *scriptedClient) Stream(ctx context.Context, req llm.Request) (llm.Stream, error) {
	c.requests = append(c.requests, req)
	if c.calls >= len(c.streams) {
		return llm.FakeClient{Chunks: []llm.Chunk{{Type: llm.ChunkDone}}}.Stream(ctx, req)
	}
	chunks := c.streams[c.calls]
	c.calls++
	return llm.FakeClient{Chunks: chunks}.Stream(ctx, req)
}
