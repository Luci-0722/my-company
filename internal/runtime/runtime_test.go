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

func TestMicrocompactPrunesOldLargeToolResults(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	conversation, userMessage := seedConversation(t, ctx, store)
	oldContent := strings.Repeat("old-line\n", 120)
	recentContent := strings.Repeat("recent-line\n", 120)
	addToolMessage(t, ctx, store, conversation.ID, "old-tool", "read_file", oldContent)
	addToolMessage(t, ctx, store, conversation.ID, "recent-tool", "read_file", recentContent)
	client := &captureClient{}
	runtime := Runtime{
		LLM:    client,
		Store:  store,
		Limits: Limits{MaxIterations: 1, MaxToolCalls: 1},
		Microcompact: MicrocompactConfig{
			Enabled:             true,
			ContextWindow:       100,
			TriggerTokenPercent: 0.01,
			KeepRecentTools:     1,
			MinReductionPercent: 0.01,
			CompressibleTools:   []string{"read_file"},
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
			if !strings.Contains(message.ToolResult.Content, "...[裁剪") {
				t.Fatalf("old tool was not pruned: %q", message.ToolResult.Content)
			}
			if len(message.ToolResult.Content) >= len(oldContent) {
				t.Fatalf("old tool content length = %d, want < %d", len(message.ToolResult.Content), len(oldContent))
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

func TestAutoCompactPublishesEventsAndSummarizesOldMessages(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)
	for i := 0; i < 8; i++ {
		message := domain.Message{
			ID:             domain.NewID("msg"),
			ConversationID: conversation.ID,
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
	if len(requestMessages) >= 10 {
		t.Fatalf("messages were not compacted: %d", len(requestMessages))
	}
	firstConversationMessage := firstNonSystemMessage(t, requestMessages)
	if got := firstConversationMessage.Content[0].Text; !strings.Contains(got, "压缩摘要") {
		t.Fatalf("first compacted message = %q", got)
	}
	wantEvents := []domain.EventType{
		domain.EventRunStarted,
		domain.EventRuntimeAutoCompactStart,
		domain.EventRuntimeAutoCompactDone,
		domain.EventAssistantCompleted,
		domain.EventRunCompleted,
	}
	assertEventTypes(t, bus.Events(), wantEvents)
	donePayload, ok := bus.Events()[2].Payload.(map[string]any)
	if !ok || donePayload["strategy"] != "heuristic_summary" {
		t.Fatalf("done payload = %#v", bus.Events()[2].Payload)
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
	pendingInputs := NewPendingUserInputs()
	pendingInputs.Add(domain.Message{
		ID:             "msg-pending",
		ConversationID: conversation.ID,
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
		LLM:        client,
		Tools:      tools.NewStaticRegistry(echoTool{}),
		Store:      store,
		Events:     bus,
		UserInputs: pendingInputs,
		Limits:     Limits{MaxIterations: 3, MaxToolCalls: 4},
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
		LLM:    client,
		Tools:  tools.NewStaticRegistry(tools.InvokeSkillTool{}),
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
	if len(client.requests[0].Tools) != 2 || client.requests[0].Tools[0].Name != "delegate_agent" || client.requests[0].Tools[1].Name != "invoke_skill" {
		t.Fatalf("tools = %#v", client.requests[0].Tools)
	}
}

func TestRunInjectsAgentListing(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	conversation, userMessage := seedConversation(t, ctx, store)
	workspace := t.TempDir()
	conversation.WorkspacePath = workspace
	if err := store.UpdateConversation(ctx, conversation); err != nil {
		t.Fatalf("UpdateConversation() error = %v", err)
	}
	writeRuntimeTestFile(t, filepath.Join(workspace, ".nocode", "agents", "reviewer.md"), `---
name: Reviewer
description: 审查代码变更，寻找回归风险和遗漏测试。
when_not_to_use: 还没有实现可审查时不要使用。
---
你是代码审查子代理。
`)
	client := &captureClient{}

	runtime := Runtime{
		LLM:    client,
		Store:  store,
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
		"The following subagents are available",
		"- Reviewer: 审查代码变更",
		"- verification: 验证子代理",
	} {
		if !strings.Contains(systemText, want) {
			t.Fatalf("system prompt missing %q in %q", want, systemText)
		}
	}
	if len(client.requests[0].Tools) != 1 || client.requests[0].Tools[0].Name != "delegate_agent" {
		t.Fatalf("tools = %#v", client.requests[0].Tools)
	}
	if strings.Contains(client.requests[0].Tools[0].Parameters["properties"].(map[string]any)["agent_type"].(map[string]any)["description"].(string), "Explore、Plan") {
		t.Fatalf("delegate schema still contains static agent examples: %#v", client.requests[0].Tools[0])
	}
}

func TestRunInjectsMainSystemPromptAndInstructions(t *testing.T) {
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
		"你是 nocode_agent",
		"# 环境上下文",
		"# Claude instructions",
		"注释和文档使用中文。",
	} {
		if !strings.Contains(systemText, want) {
			t.Fatalf("main system prompt missing %q in %q", want, systemText)
		}
	}
}

func TestRunInjectsRootAgentPrompt(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)
	workspace := t.TempDir()
	conversation.WorkspacePath = workspace
	conversation.AgentType = "Plan"
	if err := store.UpdateConversation(ctx, conversation); err != nil {
		t.Fatalf("UpdateConversation() error = %v", err)
	}
	writeRuntimeTestFile(t, filepath.Join(workspace, ".nocode", "agents", "plan.md"), `---
name: Plan
description: 规划型 Agent
---
你是规划型 Agent，只做方案设计。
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
	if got := client.requests[0].Messages[0].Content[0].Text; !strings.Contains(got, "你是规划型 Agent") {
		t.Fatalf("root agent prompt = %q", got)
	}
}

func TestRunDelegatesToSubagent(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)
	workspace := t.TempDir()
	conversation.WorkspacePath = workspace
	if err := store.UpdateConversation(ctx, conversation); err != nil {
		t.Fatalf("UpdateConversation() error = %v", err)
	}
	writeRuntimeTestFile(t, filepath.Join(workspace, ".nocode", "agents", "explore.md"), `---
name: Explore
description: 只读探索 Agent
---
你是探索 Agent。
`)
	runtime := Runtime{
		LLM: &scriptedClient{
			streams: [][]llm.Chunk{
				{
					{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
						ID:        "delegate-1",
						Name:      "delegate_agent",
						Arguments: map[string]any{"agent_type": "Explore", "task": "看一下结构"},
					}},
					{Type: llm.ChunkDone},
				},
				{
					{Type: llm.ChunkText, Text: "结构清晰"},
					{Type: llm.ChunkDone},
				},
				{
					{Type: llm.ChunkText, Text: "已委派"},
					{Type: llm.ChunkDone},
				},
			},
		},
		Store:  store,
		Events: bus,
		Limits: Limits{MaxIterations: 3, MaxToolCalls: 4},
	}

	run, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if run.Status != domain.RunCompleted {
		t.Fatalf("run.Status = %s", run.Status)
	}
	want := []domain.EventType{
		domain.EventRunStarted,
		domain.EventToolStarted,
		domain.EventSubagentStarted,
		domain.EventSubagentDelta,
		domain.EventSubagentCompleted,
		domain.EventToolCompleted,
		domain.EventAssistantDelta,
		domain.EventAssistantCompleted,
		domain.EventRunCompleted,
	}
	assertEventTypes(t, bus.Events(), want)
}

func TestSubagentPublishesToolEvents(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)
	workspace := t.TempDir()
	conversation.WorkspacePath = workspace
	if err := store.UpdateConversation(ctx, conversation); err != nil {
		t.Fatalf("UpdateConversation() error = %v", err)
	}
	writeRuntimeTestFile(t, filepath.Join(workspace, ".nocode", "agents", "explore.md"), `---
name: Explore
description: 只读探索 Agent
---
你是探索 Agent。
`)
	writeRuntimeTestFile(t, filepath.Join(workspace, "README.md"), "hello from workspace\n")
	runtime := Runtime{
		LLM: &scriptedClient{
			streams: [][]llm.Chunk{
				{
					{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
						ID:        "delegate-1",
						Name:      "delegate_agent",
						Arguments: map[string]any{"agent_type": "Explore", "task": "读取 README"},
					}},
					{Type: llm.ChunkDone},
				},
				{
					{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
						ID:        "sub-read-1",
						Name:      "read_file",
						Arguments: map[string]any{"path": "README.md"},
					}},
					{Type: llm.ChunkDone},
				},
				{
					{Type: llm.ChunkText, Text: "README 写着 hello from workspace"},
					{Type: llm.ChunkDone},
				},
				{
					{Type: llm.ChunkText, Text: "主流程收到总结"},
					{Type: llm.ChunkDone},
				},
			},
		},
		Tools:  tools.NewStaticRegistry(tools.Builtins()...),
		Store:  store,
		Events: bus,
		Limits: Limits{MaxIterations: 4, MaxToolCalls: 4},
	}

	run, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if run.Status != domain.RunCompleted {
		t.Fatalf("run.Status = %s", run.Status)
	}
	want := []domain.EventType{
		domain.EventRunStarted,
		domain.EventToolStarted,
		domain.EventSubagentStarted,
		domain.EventSubagentToolStarted,
		domain.EventSubagentToolCompleted,
		domain.EventSubagentDelta,
		domain.EventSubagentCompleted,
		domain.EventToolCompleted,
		domain.EventAssistantDelta,
		domain.EventAssistantCompleted,
		domain.EventRunCompleted,
	}
	assertEventTypes(t, bus.Events(), want)
	toolEvent := findEvent(t, bus.Events(), domain.EventSubagentToolCompleted)
	payload := nestedPayload(t, toolEvent)
	if fmt.Sprint(payload["tool_call_id"]) != "sub-read-1" || payload["name"] != "read_file" {
		t.Fatalf("subagent tool payload = %#v", payload)
	}
	if output, _ := payload["output"].(string); !strings.Contains(output, "hello from workspace") {
		t.Fatalf("subagent tool output = %q", output)
	}
}

func TestSubagentRejectsAskPermissionTool(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)
	workspace := t.TempDir()
	conversation.WorkspacePath = workspace
	if err := store.UpdateConversation(ctx, conversation); err != nil {
		t.Fatalf("UpdateConversation() error = %v", err)
	}
	writeRuntimeTestFile(t, filepath.Join(workspace, ".nocode", "agents", "worker.md"), `---
name: Worker
description: 执行 Agent
---
你是执行 Agent。
`)
	client := &scriptedClient{
		streams: [][]llm.Chunk{
			{
				{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
					ID:        "delegate-1",
					Name:      "delegate_agent",
					Arguments: map[string]any{"agent_type": "Worker", "task": "尝试执行需要授权的工具"},
				}},
				{Type: llm.ChunkDone},
			},
			{
				{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
					ID:        "sub-ask-1",
					Name:      "ask_echo",
					Arguments: map[string]any{"text": "ok"},
				}},
				{Type: llm.ChunkDone},
			},
			{
				{Type: llm.ChunkText, Text: "子代理收到拒绝"},
				{Type: llm.ChunkDone},
			},
			{
				{Type: llm.ChunkText, Text: "主流程收到总结"},
				{Type: llm.ChunkDone},
			},
		},
	}
	runtime := Runtime{
		LLM:    client,
		Tools:  tools.NewStaticRegistry(askEchoTool{}),
		Store:  store,
		Events: bus,
		Limits: Limits{MaxIterations: 4, MaxToolCalls: 4},
	}

	run, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if run.Status != domain.RunCompleted {
		t.Fatalf("run.Status = %s", run.Status)
	}
	if len(client.requests) < 2 {
		t.Fatalf("model calls = %d, want at least 2", len(client.requests))
	}
	for _, spec := range client.requests[1].Tools {
		if spec.Name == "ask_echo" {
			t.Fatalf("subagent exposed ask tool: %#v", client.requests[1].Tools)
		}
	}
	toolEvent := findEvent(t, bus.Events(), domain.EventSubagentToolCompleted)
	payload := nestedPayload(t, toolEvent)
	output := fmt.Sprint(payload["output"])
	if fmt.Sprint(payload["tool_call_id"]) != "sub-ask-1" || !strings.Contains(output, "需要授权") {
		t.Fatalf("subagent tool payload = %#v", payload)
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
					Name:      "write_file",
					Arguments: map[string]any{"path": "notes.txt", "content": "hello\nworld"},
				}},
				{Type: llm.ChunkDone},
			},
			{{Type: llm.ChunkText, Text: "done"}, {Type: llm.ChunkDone}},
		}},
		Tools:       tools.NewStaticRegistry(tools.WriteFileTool{}),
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
		usage, ok := payload["payload"].(map[string]any)
		if !ok {
			t.Fatalf("usage payload = %#v", payload["payload"])
		}
		if usage["input_tokens"] != int64(100) || usage["output_tokens"] != int64(20) || usage["tokens_left"] != int64(880) {
			t.Fatalf("usage = %#v", usage)
		}
	}
	if !found {
		t.Fatalf("token usage event not found: %#v", bus.Events())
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
		ID:            "conv-1",
		Title:         "测试会话",
		ThreadID:      "thread-1",
		AgentType:     "main",
		WorkspacePath: "/tmp",
		ModelName:     "fake-model",
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := s.CreateConversation(ctx, conversation); err != nil {
		t.Fatalf("CreateConversation() error = %v", err)
	}
	message := domain.Message{
		ID:             "msg-1",
		ConversationID: conversation.ID,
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

type failingThenSuccessClient struct {
	calls int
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
