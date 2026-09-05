package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/llm"
	"nocode_go/internal/permissions"
	"nocode_go/internal/resources"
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

func TestExplicitPluginMentionsOnlyUseCurrentTriggerAndAvailableCapabilities(t *testing.T) {
	pluginRoot := t.TempDir()
	skillDir := filepath.Join(pluginRoot, "computer-use", "skills", "computer-use")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\nname: computer-use\ndescription: 控制电脑。\n---\n\n先截图，再单步操作。\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	resources.SetPluginSkillRoot(pluginRoot)
	t.Cleanup(func() { resources.SetPluginSkillRoot("") })
	installation := domain.PluginInstallation{
		ID: "computer-use", Name: "Computer Use", Description: "控制本机桌面", Enabled: true,
		Skills: []string{"computer-use:computer-use"}, MCPToolNames: []string{"computer-use__computer__computer", "computer-use__hidden"},
	}
	state := &domain.AgentState{
		Conversation: domain.Conversation{ID: "conv-plugin", WorkspacePath: t.TempDir()},
		AgentConfig: domain.AgentConfig{ID: "main", Toolbox: domain.AgentToolboxConfig{
			Skills: []string{"computer-use:computer-use"}, Tools: []string{"computer-use__computer__computer"},
		}},
		Run: domain.Run{ID: "run-plugin"}, TriggerMessageID: "msg-current",
		Messages: []domain.Message{
			{ID: "msg-old", PluginMentions: []domain.PluginMention{{Kind: domain.PluginMentionPlugin, PluginID: "old-plugin", PluginName: "旧插件"}}},
			{ID: "msg-current", PluginMentions: []domain.PluginMention{{Kind: domain.PluginMentionPlugin, PluginID: "computer-use", PluginName: "Computer Use"}}},
		},
	}
	snapshot := &runSnapshot{
		Settings:  domain.Settings{Plugins: domain.PluginSettings{Installations: []domain.PluginInstallation{installation}}},
		ToolSpecs: []llm.ToolSpec{{Name: "computer-use__computer__computer"}},
	}
	context := renderExplicitPluginMentions(state, snapshot)
	for _, want := range []string{"Computer Use", "computer-use__computer__computer", "computer-use:computer-use", "优先使用"} {
		if !strings.Contains(context, want) {
			t.Fatalf("插件摘要缺少 %q: %s", want, context)
		}
	}
	if strings.Contains(context, "old-plugin") || strings.Contains(context, "computer-use__hidden") {
		t.Fatalf("插件摘要包含历史引用或未授权工具: %s", context)
	}
	if strings.Contains(context, "先截图，再单步操作。") {
		t.Fatalf("选择整个插件时不得加载全部 Skill 正文: %s", context)
	}

	state.Messages[1].PluginMentions = []domain.PluginMention{{Kind: domain.PluginMentionSkill, PluginID: "computer-use", PluginName: "Computer Use", SkillName: "computer-use:computer-use"}}
	skillContext := renderExplicitPluginMentions(state, snapshot)
	if !strings.Contains(skillContext, "先截图，再单步操作。") || !strings.Contains(skillContext, "[skill: computer-use:computer-use]") {
		t.Fatalf("精确 Skill 没有直接注入正文: %s", skillContext)
	}
	state.TriggerMessageID = "msg-missing"
	if got := renderExplicitPluginMentions(state, snapshot); got != "" {
		t.Fatalf("不得扫描历史消息里的插件引用: %s", got)
	}
}

func TestRunUsesLatestCompanyNameInSystemPrompt(t *testing.T) {
	ctx := context.Background()
	memoryStore := store.NewMemoryStore()
	conversation, userMessage := seedConversation(t, ctx, memoryStore)
	settings, err := memoryStore.GetSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings.Company.Name = "旧公司名称"
	if err := memoryStore.SaveSettings(ctx, settings); err != nil {
		t.Fatal(err)
	}
	if _, err := memoryStore.UpdateSettings(ctx, func(settings domain.Settings) (domain.Settings, error) {
		settings.Company.Name = "新公司名称"
		return settings, nil
	}); err != nil {
		t.Fatal(err)
	}
	client := &captureClient{}
	runtime := Runtime{
		LLM:    client,
		Store:  memoryStore,
		Events: events.NewMemoryBus(),
		Limits: Limits{MaxIterations: 3, MaxToolCalls: 4},
	}

	if _, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(client.requests) != 1 {
		t.Fatalf("model requests = %d, want 1", len(client.requests))
	}
	systemPrompt := ""
	for _, message := range client.requests[0].Messages {
		if message.Role == domain.RoleSystem && len(message.Content) > 0 {
			systemPrompt += message.Content[0].Text
		}
	}
	if !strings.Contains(systemPrompt, "- 公司名称：新公司名称") {
		t.Fatalf("system prompt should contain latest company name:\n%s", systemPrompt)
	}
	if strings.Contains(systemPrompt, "旧公司名称") {
		t.Fatalf("system prompt should not contain previous company name:\n%s", systemPrompt)
	}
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

func TestRunOnlyPublishesVisibleAssistantContent(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)

	runtime := Runtime{
		LLM: llm.FakeClient{Chunks: []llm.Chunk{
			{Type: llm.ChunkText, Text: "你"},
			{Type: llm.ChunkText, Text: "好"},
			{Type: llm.ChunkThinking, Text: "思考"},
			{Type: llm.ChunkDone, Metadata: map[string]string{"message_phase": "final_answer"}},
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
	if hasEventType(bus.Events(), domain.EventAssistantThinking) {
		t.Fatalf("reasoning content should not be published to the live bus")
	}
	messages, err := store.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	assistant := messages[len(messages)-1]
	if assistant.ReasoningContent != "思考" || assistant.ProviderMetadata["message_phase"] != "final_answer" {
		t.Fatalf("hidden model context was not preserved: %#v", assistant)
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

func TestRunContentRiskClearsMessagesFromUserTurn(t *testing.T) {
	ctx := context.Background()
	memStore := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, memStore)
	if err := memStore.AddMessage(ctx, domain.Message{
		ID:             "msg-sensitive-followup",
		ConversationID: conversation.ID,
		AgentID:        "main",
		Role:           domain.RoleUser,
		Content:        textContent("后续敏感内容"),
		CreatedAt:      userMessage.CreatedAt.Add(time.Second),
	}); err != nil {
		t.Fatal(err)
	}

	runtime := Runtime{
		LLM:    streamErrorClient{err: fmt.Errorf(`openai request failed: status=400 body={"error":{"message":"Content Exists Risk","type":"invalid_request_error","code":"invalid_request_error"}}`)},
		Store:  memStore,
		Events: bus,
		Limits: Limits{MaxIterations: 3, MaxToolCalls: 4, MaxModelRetries: -1},
	}

	run, err := runtime.Run(ctx, RunInput{
		ConversationID: conversation.ID,
		MessageID:      userMessage.ID,
	})
	if err == nil {
		t.Fatal("Run() expected error")
	}
	if run.Status != domain.RunFailed {
		t.Fatalf("run.Status = %s, want %s", run.Status, domain.RunFailed)
	}
	messages, err := memStore.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatalf("ListMessages() error = %v", err)
	}
	if len(messages) != 1 {
		t.Fatalf("messages = %d, want 1: %#v", len(messages), messages)
	}
	if messages[0].Role != domain.RoleUser || messagePlainText(messages[0]) != sensitiveTurnClearedMessage {
		t.Fatalf("replacement message = %#v", messages[0])
	}
	if !strings.HasPrefix(messagePlainText(messages[0]), "<system message> ") {
		t.Fatalf("replacement should use system message prefix: %#v", messages[0])
	}
	if !strings.Contains(messagePlainText(messages[0]), "内容存在敏感，已清空本轮对话") {
		t.Fatalf("replacement should include frontend notice text: %#v", messages[0])
	}
	if messages[0].RunID != run.ID {
		t.Fatalf("replacement RunID = %q, want %q", messages[0].RunID, run.ID)
	}
	if messageTextExists(messages, "hello") || messageTextExists(messages, "后续敏感内容") {
		t.Fatalf("sensitive turn was not cleared: %#v", messages)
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

func TestDefaultCompressorUsesToolResultPruneBeforeSummary(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	conversation, userMessage := seedConversation(t, ctx, store)
	oldContent := strings.Repeat("old-line\n", 5000)
	recentContent := "recent-line\n"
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
			ContextWindow:              1000000,
			TriggerTokenPercent:        0.01,
			KeepRecentModelCalls:       1,
			MicroPruneMinSavingsTokens: 1,
		}},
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
			if !strings.Contains(message.ToolResult.Content, "已裁剪") {
				t.Fatalf("old tool should be pruned by default compressor")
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

func TestAgentRejectsDisabledTeamTools(t *testing.T) {
	toolbox := domain.AgentToolboxConfig{
		ToolGroups:    []string{"team", "reminder_task"},
		DisabledTools: []string{"send_message", "register_reminder"},
	}
	if agentAllowsCapability(toolbox, "send_message") || agentAllowsCapability(toolbox, "register_reminder") {
		t.Fatalf("disabled tools should not be allowed")
	}
	if !agentAllowsCapability(toolbox, "list_reminders") {
		t.Fatalf("other configured tools should remain allowed")
	}
}

func TestCompanyWideMCPToolDefaultsOnAndSupportsEmployeeDisable(t *testing.T) {
	spec := tools.Spec{Name: "dynamic-tool", CompanyWide: true, CompanyScope: "dynamic-server"}
	if !agentAllowsToolSpec(domain.AgentToolboxConfig{}, spec) {
		t.Fatal("公司启用的 MCP 工具应默认对员工可见")
	}
	toolbox := domain.AgentToolboxConfig{DisabledMCPServers: []string{"dynamic-server"}}
	if agentAllowsToolSpec(toolbox, spec) {
		t.Fatal("员工单独关闭 MCP server 后，其工具不应可见")
	}
	other := tools.Spec{Name: "other-tool", CompanyWide: true, CompanyScope: "other-server"}
	if !agentAllowsToolSpec(toolbox, other) {
		t.Fatal("关闭一个 MCP server 不应影响其他公司级 MCP")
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

func TestTeamBoardContextLimitsSummaryToEightTasks(t *testing.T) {
	ctx := context.Background()
	memory := store.NewMemoryStore()
	conversation := domain.Conversation{ID: "conv-board-context", TeamID: "T8001", Kind: domain.ConversationKindTeam}
	if err := memory.CreateConversation(ctx, conversation); err != nil {
		t.Fatal(err)
	}
	if err := memory.CreateEmployee(ctx, domain.Employee{ID: "emp-leader", ParticipantID: "leader", ConversationID: conversation.ID, TeamID: conversation.TeamID, Role: domain.EmployeeRoleTeamLeader, Status: domain.EmployeeStatusActive}); err != nil {
		t.Fatal(err)
	}
	for index := 0; index < 9; index++ {
		task := domain.TeamTask{ID: domain.ID(fmt.Sprintf("task-%d", index)), TeamID: conversation.TeamID, ConversationID: conversation.ID, Title: fmt.Sprintf("任务%d", index), AcceptanceCriteria: "有证据", Status: domain.TeamTaskStatusUnclaimed, Priority: domain.TeamTaskPriorityNormal, Revision: 1, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
		if err := memory.CreateTeamTask(ctx, task); err != nil {
			t.Fatal(err)
		}
	}
	state := &domain.AgentState{Conversation: conversation, AgentConfig: domain.AgentConfig{ID: "leader", Toolbox: domain.AgentToolboxConfig{ToolGroups: []string{"team_board_work"}}}}
	got := renderTeamBoardContext(ctx, &Runtime{Store: memory}, state)
	if strings.Count(got, "ID=task-") != 8 {
		t.Fatalf("动态摘要应限制为 8 条:\n%s", got)
	}
	for _, want := range []string{"revision=1", "验收标准=有证据", "团队汇总"} {
		if !strings.Contains(got, want) {
			t.Fatalf("动态摘要缺少 %q:\n%s", want, got)
		}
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

func TestRunPassesTransientToolImageToNextModelRequestWithoutPersistingImage(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)
	ch, cancel := bus.SubscribeConversation(conversation.ID)
	defer cancel()
	client := &scriptedClient{
		streams: [][]llm.Chunk{
			{
				{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{
					ID:   "tool-1",
					Name: "capture_screen",
				}},
				{Type: llm.ChunkDone},
			},
			{
				{Type: llm.ChunkText, Text: "我看到了截图"},
				{Type: llm.ChunkDone},
			},
		},
	}
	runtime := Runtime{
		LLM:      client,
		Tools:    tools.NewStaticRegistry(transientImageTool{}),
		Store:    store,
		Events:   bus,
		EventLog: store,
		Limits:   Limits{MaxIterations: 3, MaxToolCalls: 4},
	}

	run, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(client.requests) != 2 {
		t.Fatalf("len(requests) = %d, want 2", len(client.requests))
	}
	if !requestHasImageURL(client.requests[1], "data:image/png;base64,test-image") {
		t.Fatalf("second request should include transient image: %#v", client.requests[1].Messages)
	}

	messages, err := store.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatalf("ListMessages() error = %v", err)
	}
	for _, message := range messages {
		for _, block := range message.Content {
			if block.Type == domain.ContentImageURL || strings.Contains(block.Text, "data:image/png;base64") || strings.Contains(block.ImageURL, "data:image/png;base64") {
				t.Fatalf("persisted message should not contain image data: %#v", message)
			}
		}
		if message.ToolResult != nil && message.ToolResult.TransientImageURL != "" {
			t.Fatalf("persisted tool result should not keep transient image: %#v", message.ToolResult)
		}
	}
	var imageEvent domain.Event
	for imageEvent.Type == "" {
		select {
		case event := <-ch:
			if event.Type == domain.EventToolImage {
				imageEvent = event
			}
		case <-time.After(time.Second):
			t.Fatal("timed out waiting for live tool image event")
		}
	}
	payload, ok := imageEvent.Payload.(map[string]any)
	if !ok {
		t.Fatalf("tool image payload = %#v", imageEvent.Payload)
	}
	if payload["toolCallId"] != domain.ID("tool-1") || payload["name"] != "capture_screen" || payload["imageUrl"] != "data:image/png;base64,test-image" {
		t.Fatalf("tool image payload = %#v", payload)
	}
	for _, event := range bus.Events() {
		if event.Type == domain.EventToolImage {
			t.Fatalf("tool image event should be live-only, events = %#v", bus.Events())
		}
		if event.Type == domain.EventToolCompleted {
			if payload, ok := event.Payload.(map[string]any); ok {
				if _, hasImage := payload["imageUrl"]; hasImage {
					t.Fatalf("tool.completed must not expose imageUrl: %#v", payload)
				}
			}
		}
	}
	persistedEvents, err := store.ListRunEvents(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range persistedEvents {
		if event.Type == domain.EventToolImage {
			t.Fatalf("tool image event should not be persisted: %#v", persistedEvents)
		}
	}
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
	if len(requestMessages) != 5 {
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

func TestRunInjectsContextOnlyInboxMessage(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)
	inbox := NewMemoryAgentInbox()
	if err := inbox.Add(ctx, domain.Message{
		ID:             "msg-pending",
		ConversationID: conversation.ID,
		AgentID:        "main",
		Role:           domain.RoleSystem,
		Content:        textContent("顺便更新标题"),
		ContextOnly:    true,
		CreatedAt:      time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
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
		LLM:      client,
		Tools:    tools.NewStaticRegistry(echoTool{}),
		Store:    store,
		Events:   bus,
		EventLog: store,
		Inbox:    inbox,
		Limits:   Limits{MaxIterations: 3, MaxToolCalls: 4},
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
	if messages[1].Role != domain.RoleSystem || !messages[1].ContextOnly || messages[1].Content[0].Text != "顺便更新标题" {
		t.Fatalf("injected context = %#v", messages[1])
	}
	if len(client.requests) != 2 {
		t.Fatalf("model calls = %d, want 2", len(client.requests))
	}
	secondRequest := client.requests[1].Messages
	if len(secondRequest) < 4 {
		t.Fatalf("second request messages = %#v", secondRequest)
	}
	foundContext := false
	for _, message := range secondRequest {
		if message.Role == domain.RoleSystem && len(message.Content) > 0 && message.Content[0].Text == "顺便更新标题" {
			foundContext = true
		}
	}
	if !foundContext {
		t.Fatalf("second request missing injected context: %#v", secondRequest)
	}
}

func TestRunInjectsHumanSteerAfterToolSafetyPoint(t *testing.T) {
	ctx := context.Background()
	memoryStore := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, memoryStore)
	inbox := NewMemoryAgentInbox()
	now := time.Now().UTC()
	steer := domain.AgentInboxMessage{
		ID: "msg-human-steer", ConversationID: conversation.ID, AgentID: "main",
		Role: domain.RoleUser, Content: "改为先修复安全点，不要继续原方案",
		PluginMentions: []domain.PluginMention{{Kind: domain.PluginMentionPlugin, PluginID: "plugin-steer", PluginName: "测试插件"}},
		Source:         domain.AgentInboxSourceHumanSteer, Mode: domain.AgentInboxModeSteer, ContextOnly: true,
		AvailableAt: now, CreatedAt: now,
	}
	client := &scriptedClient{streams: [][]llm.Chunk{
		{
			{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{ID: "tool-steer", Name: "inject_steer", Arguments: map[string]any{}}},
			{Type: llm.ChunkDone},
		},
		{{Type: llm.ChunkText, Text: "已调整方向"}, {Type: llm.ChunkDone}},
	}}
	runtime := Runtime{
		LLM:   client,
		Tools: tools.NewStaticRegistry(inboxInjectingTool{inbox: inbox, message: steer}),
		Store: memoryStore, Events: bus, EventLog: memoryStore, Inbox: inbox,
		Limits: Limits{MaxIterations: 3, MaxToolCalls: 4},
	}

	run, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID})
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != domain.RunCompleted || len(client.requests) != 2 {
		t.Fatalf("run=%#v model requests=%d", run, len(client.requests))
	}
	foundSteer := false
	for _, message := range client.requests[1].Messages {
		if message.Role != domain.RoleUser || len(message.Content) == 0 || message.Content[0].Text != steer.Content {
			continue
		}
		if len(message.PluginMentions) != 1 || message.PluginMentions[0].PluginID != "plugin-steer" {
			t.Fatalf("方向调整的插件引用丢失：%#v", message.PluginMentions)
		}
		foundSteer = true
	}
	if !foundSteer {
		t.Fatalf("工具安全点后的模型请求未包含方向调整：%#v", client.requests[1].Messages)
	}
	page, err := memoryStore.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Turns) != 1 || page.Turns[0].Turn.ID != "turn-1" {
		t.Fatalf("方向调整不应创建新 Turn：%#v", page.Turns)
	}
}

func TestRunDoesNotPublishMessageAddedForContextOnlyInput(t *testing.T) {
	ctx := context.Background()
	memoryStore := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, memoryStore)
	inbox := NewMemoryAgentInbox()
	if err := inbox.AddInboxMessage(ctx, domain.AgentInboxMessage{
		ID:             "msg-pending-user-event",
		ConversationID: conversation.ID,
		AgentID:        "main",
		Role:           domain.RoleSystem,
		Content:        "<system message> 马上插入运行",
		Source:         domain.AgentInboxSourceSocialGroupMessage,
		Mode:           domain.AgentInboxModeSteer,
		CreatedAt:      time.Now().UTC(),
		Metadata:       map[string]any{"group_name": "开发团队", "senderName": "叶鑫"},
	}); err != nil {
		t.Fatal(err)
	}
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
				{Type: llm.ChunkText, Text: "收到追加"},
				{Type: llm.ChunkDone},
			},
		},
	}
	runtime := Runtime{
		LLM:      client,
		Tools:    tools.NewStaticRegistry(echoTool{}),
		Store:    memoryStore,
		Events:   bus,
		EventLog: memoryStore,
		Inbox:    inbox,
		Limits:   Limits{MaxIterations: 3, MaxToolCalls: 4},
	}

	run, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	runtimeEvents, err := memoryStore.ListRunEvents(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	foundContextEvent := false
	foundStartedTurn := false
	for _, event := range runtimeEvents {
		if event.Type == domain.EventRunStarted {
			payload, _ := event.Payload.(map[string]any)
			if payload["turnId"] == run.TurnID {
				foundStartedTurn = true
			}
		}
		if event.Type == domain.EventRuntimeContextInjected {
			payload, ok := event.Payload.(map[string]any)
			if !ok {
				t.Fatalf("context payload = %#v", event.Payload)
			}
			if payload["messageId"] != domain.ID("msg-pending-user-event") || payload["source"] != domain.AgentInboxSourceSocialGroupMessage {
				t.Fatalf("context identity = %#v", payload)
			}
			if payload["title"] != "群聊消息" || payload["summary"] != "马上插入运行" || payload["content"] != "马上插入运行" {
				t.Fatalf("context display payload = %#v", payload)
			}
			metadata, _ := payload["metadata"].(map[string]any)
			if metadata["group_name"] != "开发团队" || metadata["senderName"] != "叶鑫" {
				t.Fatalf("context metadata = %#v", metadata)
			}
			if event.RunID != run.ID || event.ConversationID != conversation.ID {
				t.Fatalf("context event relation = %#v", event)
			}
			foundContextEvent = true
		}
		if event.Type != domain.EventMessageAdded {
			continue
		}
		payload, ok := event.Payload.(map[string]any)
		if !ok {
			t.Fatalf("payload = %#v", event.Payload)
		}
		message, ok := payload["message"].(domain.Message)
		if ok && message.ID == "msg-pending-user-event" {
			t.Fatal("context_only input must not enter visible message stream")
		}
	}
	if !foundContextEvent {
		t.Fatal("missing runtime.context_injected event")
	}
	if !foundStartedTurn {
		t.Fatal("run.started must include turnId")
	}
	page, err := memoryStore.ListConversationTurnPage(ctx, conversation.ID, store.ConversationTurnPageOptions{Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	foundPersistedItem := false
	for _, turn := range page.Turns {
		for _, item := range turn.Items {
			if item.Event != nil && item.Event.Type == domain.EventRuntimeContextInjected {
				if item.RunID != run.ID || item.TurnID != run.TurnID {
					t.Fatalf("context item relation = %#v", item)
				}
				foundPersistedItem = true
			}
		}
	}
	if !foundPersistedItem {
		t.Fatal("runtime.context_injected must persist as a ConversationItem")
	}
}

func TestRunDrainsSilentInboxAtNaturalTurnStart(t *testing.T) {
	ctx := context.Background()
	memoryStore := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, memoryStore)
	inbox := NewMemoryAgentInbox()
	if err := inbox.AddInboxMessage(ctx, domain.AgentInboxMessage{
		ID: "inbox-passive-group", ConversationID: conversation.ID, AgentID: "main",
		Role: domain.RoleUser, Content: `{"type":"mailbox_hint","delivery_mode":"silent","message_ids":["gmsg-silent"]}`,
		Source: domain.AgentInboxSourceEmployeeMessage, Mode: domain.AgentInboxModeSilent, ContextOnly: true,
		AvailableAt: time.Now().UTC(), CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	client := &scriptedClient{streams: [][]llm.Chunk{{
		{Type: llm.ChunkText, Text: "继续处理当前任务"}, {Type: llm.ChunkDone},
	}}}
	runtime := Runtime{
		LLM: client, Store: memoryStore, Events: bus, EventLog: memoryStore, Inbox: inbox,
		Limits: Limits{MaxIterations: 2, MaxToolCalls: 2},
	}

	run, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(client.requests) != 1 {
		t.Fatalf("model requests = %d", len(client.requests))
	}
	found := false
	for _, message := range client.requests[0].Messages {
		if len(message.Content) > 0 && strings.Contains(message.Content[0].Text, "gmsg-silent") {
			found = true
		}
	}
	if !found {
		t.Fatalf("自然启动时未带入 silent 消息：%#v", client.requests[0].Messages)
	}
	pending, err := inbox.HasPending(ctx, conversation.ID, "main", domain.AgentInboxModeSilent)
	if err != nil || pending {
		t.Fatalf("silent pending=%v err=%v", pending, err)
	}
	runtimeEvents, err := memoryStore.ListRunEvents(ctx, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	foundSilentEvent := false
	for _, event := range runtimeEvents {
		if event.Type != domain.EventRuntimeContextInjected {
			continue
		}
		payload, _ := event.Payload.(map[string]any)
		if payload["messageId"] == domain.ID("inbox-passive-group") && payload["mode"] == domain.AgentInboxModeSilent {
			foundSilentEvent = true
		}
	}
	if !foundSilentEvent {
		t.Fatal("缺少 silent 上下文事件")
	}
}

func TestContextInjectedPayloadPreservesInboxBatchAndPresentation(t *testing.T) {
	createdAt := time.Date(2026, 8, 5, 9, 30, 0, 0, time.UTC)
	entry := domain.AgentInboxMessage{
		ID: "inbox-social-1", Role: domain.RoleSystem,
		Content: "模型内部包装", Source: domain.AgentInboxSourceSocialGroupMessage,
		Mode: domain.AgentInboxModeSteer, CreatedAt: createdAt,
		Metadata: map[string]any{
			"source_message_id": "social-message-1", "source_created_at": createdAt,
			"group_name": "测试群", "sender_name": "好友", "sender_kind": "human",
			"sender_appearance": "chairman-03", "display_content": "第一条真实消息",
		},
	}
	first := contextInjectedPayload(entry, "inbox-batch-1", 0, 2)
	entry.ID = "inbox-social-2"
	entry.Metadata["source_message_id"] = "social-message-2"
	entry.Metadata["display_content"] = "第二条真实消息"
	second := contextInjectedPayload(entry, "inbox-batch-1", 1, 2)
	if first["batchId"] != domain.ID("inbox-batch-1") || second["batchId"] != first["batchId"] {
		t.Fatalf("同一次 drain 必须共享批次：first=%+v second=%+v", first, second)
	}
	if first["batchIndex"] != 0 || second["batchIndex"] != 1 || second["batchSize"] != 2 {
		t.Fatalf("批次顺序错误：first=%+v second=%+v", first, second)
	}
	if first["content"] != "第一条真实消息" || first["senderAppearance"] != "chairman-03" || first["channelName"] != "测试群" {
		t.Fatalf("群消息展示快照不完整：%+v", first)
	}
}

func TestRunOnlyDrainsPendingInputForCurrentAgent(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)
	inbox := NewMemoryAgentInbox()
	if err := inbox.Add(ctx, domain.Message{
		ID:             "msg-other-agent",
		ConversationID: conversation.ID,
		AgentID:        "general-1",
		Role:           domain.RoleUser,
		Content:        textContent("给 general 的消息"),
		CreatedAt:      time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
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

func TestRunDrainsStoreInboxBeforeWakeModelTurn(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)
	now := time.Now().UTC()
	if err := store.EnqueueAgentInboxMessage(ctx, domain.AgentInboxMessage{
		ID:             "inbox-wake",
		ConversationID: conversation.ID,
		AgentID:        "main",
		Role:           domain.RoleSystem,
		Content:        "公司通知：今天 18:00 前同步进展",
		Source:         domain.AgentInboxSourceCompanyMessage,
		Mode:           domain.AgentInboxModeSteer,
		AvailableAt:    now,
		CreatedAt:      now,
	}); err != nil {
		t.Fatal(err)
	}
	client := &scriptedClient{streams: [][]llm.Chunk{{
		{Type: llm.ChunkText, Text: "已收到通知"},
		{Type: llm.ChunkDone},
	}}}
	runtime := Runtime{
		LLM:    client,
		Tools:  tools.NewStaticRegistry(),
		Store:  store,
		Events: bus,
		Inbox:  NewStoreAgentInbox(store),
		Limits: Limits{MaxIterations: 2, MaxToolCalls: 2},
	}

	run, err := runtime.Run(ctx, RunInput{
		ConversationID: conversation.ID,
		AgentID:        "main",
		MessageID:      userMessage.ID,
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if run.Status != domain.RunCompleted {
		t.Fatalf("run.Status = %s, want %s", run.Status, domain.RunCompleted)
	}
	if len(client.requests) != 1 {
		t.Fatalf("model calls = %d, want 1", len(client.requests))
	}
	requestMessages := client.requests[0].Messages
	if len(requestMessages) == 0 || requestMessages[len(requestMessages)-1].Content[0].Text != "公司通知：今天 18:00 前同步进展" {
		t.Fatalf("request messages = %#v", requestMessages)
	}
	hasPending, err := store.HasAgentInboxMessages(ctx, conversation.ID, "main", domain.AgentInboxModeSteer, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if hasPending {
		t.Fatal("store inbox should be drained")
	}
}

func TestRunDrainsInboxBeforePublishingSingleFinalResponse(t *testing.T) {
	ctx := context.Background()
	memoryStore := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, memoryStore)
	inbox := NewMemoryAgentInbox()
	now := time.Now().UTC()
	client := &scriptedClient{
		streams: [][]llm.Chunk{
			{{Type: llm.ChunkText, Text: "先给出候选答复"}, {Type: llm.ChunkDone}},
			{{Type: llm.ChunkText, Text: "结合群消息后的最终答复"}, {Type: llm.ChunkDone}},
		},
		onStream: func(call int) {
			if call != 0 {
				return
			}
			if err := inbox.AddInboxMessage(ctx, domain.AgentInboxMessage{
				ID: "inbox-during-final", ConversationID: conversation.ID, AgentID: "main",
				Role: domain.RoleUser, Content: "运行中到达的群消息", Source: domain.AgentInboxSourceSocialGroupMessage,
				Mode: domain.AgentInboxModeSteer, ContextOnly: true, AvailableAt: now, CreatedAt: now,
			}); err != nil {
				t.Fatalf("AddInboxMessage() error = %v", err)
			}
		},
	}
	runtime := Runtime{
		LLM: client, Tools: tools.NewStaticRegistry(), Store: memoryStore, Events: bus, EventLog: memoryStore,
		Inbox: inbox, Limits: Limits{MaxIterations: 3, MaxToolCalls: 2},
	}

	run, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if run.Status != domain.RunCompleted || len(client.requests) != 2 {
		t.Fatalf("run = %#v, model calls = %d", run, len(client.requests))
	}
	completed := 0
	for _, event := range bus.Events() {
		if event.Type == domain.EventAssistantCompleted {
			completed++
		}
	}
	if completed != 1 {
		t.Fatalf("assistant.completed count = %d, want 1", completed)
	}
	messages, err := memoryStore.ListMessages(ctx, conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !messageTextExists(messages, "先给出候选答复") || !messageTextExists(messages, "结合群消息后的最终答复") {
		t.Fatalf("中间与最终 Content 必须同时保留：%#v", messages)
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
	if len(client.requests[0].Tools) != 5 || client.requests[0].Tools[0].Name != "recruit_employee" || client.requests[0].Tools[1].Name != "list_positions" || client.requests[0].Tools[2].Name != "list_employees" || client.requests[0].Tools[3].Name != "send_message" || client.requests[0].Tools[4].Name != "invoke_skill" {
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
	if systemMessages != 2 || !foundNotice {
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
		if payload["input_tokens"] != int64(100) || payload["output_tokens"] != int64(20) || payload["tokens_left"] != int64(880) || payload["cache_read_input_tokens"] != int64(10) {
			t.Fatalf("usage = %#v", payload)
		}
	}
	if !found {
		t.Fatalf("token usage event not found: %#v", bus.Events())
	}
}

func TestTokenUsagePayloadPreservesCacheAvailability(t *testing.T) {
	runtime := Runtime{ContextWindow: 1000}
	tests := []struct {
		name           string
		usage          map[string]int64
		wantCache      int64
		wantCacheKnown bool
	}{
		{name: "标准字段", usage: map[string]int64{"prompt_tokens": 100, "cache_read_input_tokens": 80}, wantCache: 80, wantCacheKnown: true},
		{name: "DeepSeek 字段", usage: map[string]int64{"prompt_tokens": 100, "prompt_cache_hit_tokens": 70}, wantCache: 70, wantCacheKnown: true},
		{name: "旧别名", usage: map[string]int64{"prompt_tokens": 100, "cached_tokens": 60}, wantCache: 60, wantCacheKnown: true},
		{name: "真实零命中", usage: map[string]int64{"prompt_tokens": 100, "prompt_cache_hit_tokens": 0}, wantCache: 0, wantCacheKnown: true},
		{name: "未返回统计", usage: map[string]int64{"prompt_tokens": 100}, wantCacheKnown: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			payload := runtime.tokenUsagePayload(tt.usage, 1000)
			cache, known := payload["cache_read_input_tokens"]
			if known != tt.wantCacheKnown {
				t.Fatalf("cache known = %t, want %t, payload = %#v", known, tt.wantCacheKnown, payload)
			}
			if known && cache != tt.wantCache {
				t.Fatalf("cache = %#v, want %d", cache, tt.wantCache)
			}
		})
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

func TestRunRetryDelayUsesExponentialBackoffWithJitter(t *testing.T) {
	originalBaseDelay := modelRetryBaseDelay
	originalMaxDelay := modelRetryMaxDelay
	originalJitter := modelRetryJitter
	modelRetryBaseDelay = 4 * time.Millisecond
	modelRetryMaxDelay = 30 * time.Millisecond
	modelRetryJitter = func(minDelay, maxDelay time.Duration) time.Duration {
		return minDelay + (maxDelay-minDelay)/2
	}
	t.Cleanup(func() {
		modelRetryBaseDelay = originalBaseDelay
		modelRetryMaxDelay = originalMaxDelay
		modelRetryJitter = originalJitter
	})

	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	conversation, userMessage := seedConversation(t, ctx, store)
	runtime := Runtime{
		LLM:    streamErrorClient{err: errors.New("temporary overload")},
		Store:  store,
		Events: bus,
		Limits: Limits{MaxIterations: 3, MaxToolCalls: 4, MaxModelRetries: 2},
	}

	_, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID})
	if err == nil {
		t.Fatalf("Run() error = nil, want retry exhaustion")
	}
	got := retryDelays(t, bus.Events())
	want := []int64{3, 6}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("retry delays = %#v, want %#v", got, want)
	}
}

func TestLimitsUseFourModelRetriesByDefault(t *testing.T) {
	runtime := Runtime{}
	if got := runtime.limits().MaxModelRetries; got != 4 {
		t.Fatalf("MaxModelRetries = %d, want 4", got)
	}
}

func TestModelRetryDelayUsesJitteredExponentialRange(t *testing.T) {
	cases := []struct {
		attempt int
		min     time.Duration
		max     time.Duration
	}{
		{attempt: 1, min: 2 * time.Second, max: 4 * time.Second},
		{attempt: 2, min: 4 * time.Second, max: 8 * time.Second},
		{attempt: 3, min: 8 * time.Second, max: 16 * time.Second},
		{attempt: 9, min: 15 * time.Second, max: 30 * time.Second},
	}

	for _, tc := range cases {
		gotMin := modelRetryDelayWithJitter(tc.attempt, func(minDelay, maxDelay time.Duration) time.Duration {
			if minDelay != tc.min || maxDelay != tc.max {
				t.Fatalf("attempt %d jitter range = %s..%s, want %s..%s", tc.attempt, minDelay, maxDelay, tc.min, tc.max)
			}
			return minDelay
		})
		if gotMin != tc.min {
			t.Fatalf("attempt %d min delay = %s, want %s", tc.attempt, gotMin, tc.min)
		}

		gotMax := modelRetryDelayWithJitter(tc.attempt, func(minDelay, maxDelay time.Duration) time.Duration {
			return maxDelay
		})
		if gotMax != tc.max {
			t.Fatalf("attempt %d max delay = %s, want %s", tc.attempt, gotMax, tc.max)
		}
	}
}

func TestRunMarksWaitingPermission(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	service := permissions.NewInteractiveService()
	service.AttachStore(store)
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
		_, err := runtime.Run(ctx, RunInput{
			ConversationID:     conversation.ID,
			MessageID:          userMessage.ID,
			ToolPermissionMode: ToolPermissionDefault,
		})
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
	records, err := store.ListPermissionRecords(ctx, domain.PermissionRecordStatePending)
	if err != nil || len(records) != 1 {
		t.Fatalf("pending permission records error=%v records=%#v", err, records)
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
	if !hasRuntimeEvent(bus.Events(), domain.EventToolCompleted) {
		t.Fatalf("approved tool did not complete: %#v", bus.Events())
	}
}

func TestRunScopedToolPermissionIsReusedOnlyWithinCurrentRun(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	service := permissions.NewInteractiveService()
	service.AttachStore(st)
	conversation, userMessage := seedConversation(t, ctx, st)
	runtime := Runtime{
		LLM: &scriptedClient{streams: [][]llm.Chunk{
			{{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{ID: "tool-run-1", Name: "ask_echo", Arguments: map[string]any{"text": "first"}}}, {Type: llm.ChunkDone}},
			{{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{ID: "tool-run-2", Name: "ask_echo", Arguments: map[string]any{"text": "second"}}}, {Type: llm.ChunkDone}},
			{{Type: llm.ChunkText, Text: "done"}, {Type: llm.ChunkDone}},
		}},
		Tools:       tools.NewStaticRegistry(askEchoTool{}),
		Store:       st,
		Events:      bus,
		Permissions: service,
		Limits:      Limits{MaxIterations: 4, MaxToolCalls: 4},
	}
	done := make(chan error, 1)
	go func() {
		_, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID, ToolPermissionMode: ToolPermissionDefault})
		done <- err
	}()
	waitRuntimePermission(t, service)
	for _, pending := range service.List() {
		service.Resolve(pending.Request.ID, permissions.Decision{Allowed: true, Scope: domain.PermissionGrantRun})
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("Run 权限未复用，pending=%#v", service.List())
	}
	records, err := st.ListPermissionRecords(ctx, domain.PermissionRecordStateHandled)
	if err != nil || len(records) != 1 || records[0].GrantedScope != domain.PermissionGrantRun {
		t.Fatalf("handled records error=%v records=%#v", err, records)
	}
	runs, err := st.ListRunsByConversation(ctx, conversation.ID)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs error=%v runs=%#v", err, runs)
	}
	if grants := runtime.permissionGrantsForRun(runs[0].ID); len(grants) != 0 {
		t.Fatalf("Run 完成后不应保留临时授权: %#v", grants)
	}
}

func TestOnceToolPermissionDoesNotAuthorizeNextCall(t *testing.T) {
	ctx := context.Background()
	st := store.NewMemoryStore()
	service := permissions.NewInteractiveService()
	service.AttachStore(st)
	conversation, userMessage := seedConversation(t, ctx, st)
	runtime := Runtime{
		LLM: &scriptedClient{streams: [][]llm.Chunk{
			{{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{ID: "tool-once-1", Name: "ask_echo"}}, {Type: llm.ChunkDone}},
			{{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{ID: "tool-once-2", Name: "ask_echo"}}, {Type: llm.ChunkDone}},
			{{Type: llm.ChunkText, Text: "done"}, {Type: llm.ChunkDone}},
		}},
		Tools:       tools.NewStaticRegistry(askEchoTool{}),
		Store:       st,
		Events:      events.NewMemoryBus(),
		Permissions: service,
		Limits:      Limits{MaxIterations: 4, MaxToolCalls: 4},
	}
	done := make(chan error, 1)
	go func() {
		_, err := runtime.Run(ctx, RunInput{ConversationID: conversation.ID, MessageID: userMessage.ID, ToolPermissionMode: ToolPermissionDefault})
		done <- err
	}()
	for expected := 1; expected <= 2; expected++ {
		waitRuntimePermission(t, service)
		items := service.List()
		if len(items) != 1 {
			t.Fatalf("approval %d pending=%#v", expected, items)
		}
		service.Resolve(items[0].Request.ID, permissions.Decision{Allowed: true, Scope: domain.PermissionGrantOnce})
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run() error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run() timed out")
	}
	records, err := st.ListPermissionRecords(ctx, domain.PermissionRecordStateHandled)
	if err != nil || len(records) != 2 {
		t.Fatalf("handled records error=%v records=%#v", err, records)
	}
}

func TestRunDefaultSkipsToolPermission(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	service := permissions.NewInteractiveService()
	service.AttachStore(store)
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
		ConversationID: conversation.ID,
		MessageID:      userMessage.ID,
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
	if records, err := store.ListPermissionRecords(ctx, domain.PermissionRecordStatePending); err != nil || len(records) != 0 {
		t.Fatalf("default permission records error=%v records=%#v", err, records)
	}
}

func TestFullAccessSkipsToolPermission(t *testing.T) {
	ctx := context.Background()
	store := store.NewMemoryStore()
	bus := events.NewMemoryBus()
	service := permissions.NewInteractiveService()
	service.AttachStore(store)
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
	if records, err := store.ListPermissionRecords(ctx, domain.PermissionRecordStatePending); err != nil || len(records) != 0 {
		t.Fatalf("full access permission records error=%v records=%#v", err, records)
	}
	for _, event := range bus.Events() {
		if event.Type == domain.EventToolPermissionRequired {
			t.Fatalf("permission event should not be published in full access mode")
		}
	}
}

func TestNormalizeToolPermissionModeKeepsImplicitFullAccessDefault(t *testing.T) {
	for _, value := range []string{"", "unknown"} {
		if got := normalizeToolPermissionMode(value); got != ToolPermissionFullAccess {
			t.Fatalf("normalizeToolPermissionMode(%q) = %q, want %q", value, got, ToolPermissionFullAccess)
		}
	}
	if got := normalizeToolPermissionMode(ToolPermissionDefault); got != ToolPermissionDefault {
		t.Fatalf("explicit default mode = %q", got)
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
			TemplateID:      "dev",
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
	mainConfig := settings.Agents.Items[0]
	runtimeConfig := domain.RuntimeConfigFromAgentConfig(mainConfig)
	conversation.Participants[0].EmployeeID = "emp-main"
	conversation.Participants[0].Role = domain.EmployeeRoleTeamLeader
	conversation.Participants[0].IsLeader = true
	if err := s.CreateEmployee(ctx, domain.Employee{
		ID:             "emp-main",
		AgentType:      "main",
		RuntimeConfig:  &runtimeConfig,
		ParticipantID:  "main",
		ConversationID: conversation.ID,
		Name:           "Main",
		Title:          "负责人",
		Role:           domain.EmployeeRoleTeamLeader,
		Status:         domain.EmployeeStatusActive,
		CreatedAt:      now,
		UpdatedAt:      now,
	}); err != nil {
		t.Fatalf("CreateEmployee() error = %v", err)
	}
	if err := s.UpdateConversation(ctx, conversation); err != nil {
		t.Fatalf("UpdateConversation() error = %v", err)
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
	turn := domain.ConversationTurn{
		ID: "turn-1", ConversationID: conversation.ID, AgentID: "main", TriggerMessageID: message.ID,
		Source: domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceHuman, Channel: "chat", SourceMessageID: message.ID},
		Status: domain.RunQueued, CreatedAt: now,
	}
	if err := s.CreateConversationTurnWithMessage(ctx, turn, message); err != nil {
		t.Fatalf("CreateConversationTurnWithMessage() error = %v", err)
	}
	message.TurnID = turn.ID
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

func retryDelays(t *testing.T, events []domain.Event) []int64 {
	t.Helper()
	var delays []int64
	for _, event := range events {
		if event.Type != domain.EventRunRetrying {
			continue
		}
		payload, ok := event.Payload.(map[string]any)
		if !ok {
			t.Fatalf("retry payload type = %T, want map[string]any", event.Payload)
		}
		delay, ok := payload["delay"].(int64)
		if !ok {
			t.Fatalf("retry delay type = %T, want int64", payload["delay"])
		}
		delays = append(delays, delay)
	}
	return delays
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

func requestHasImageURL(req llm.Request, imageURL string) bool {
	for _, message := range req.Messages {
		for _, block := range message.Content {
			if block.Type == domain.ContentImageURL && block.ImageURL == imageURL {
				return true
			}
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

type inboxInjectingTool struct {
	inbox   AgentInbox
	message domain.AgentInboxMessage
}

func (inboxInjectingTool) Spec() tools.Spec {
	return tools.Spec{Name: "inject_steer", Description: "测试工具安全点注入。", PermissionMode: tools.PermissionNone, Parameters: map[string]any{"type": "object"}}
}

func (tool inboxInjectingTool) Execute(ctx context.Context, exec tools.Execution) (domain.ToolResult, error) {
	if err := tool.inbox.AddInboxMessage(ctx, tool.message); err != nil {
		return domain.ToolResult{}, err
	}
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "ok"}, nil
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

type transientImageTool struct{}

func (transientImageTool) Spec() tools.Spec {
	return tools.Spec{
		Name:           "capture_screen",
		Description:    "测试用截图工具",
		PermissionMode: tools.PermissionReadonly,
		Parameters:     map[string]any{"type": "object"},
	}
}

func (transientImageTool) Execute(ctx context.Context, exec tools.Execution) (domain.ToolResult, error) {
	return domain.ToolResult{
		ToolCallID:        exec.Call.ID,
		Name:              exec.Call.Name,
		Content:           "已截取当前屏幕，尺寸 1x1，图片已交给模型分析。",
		TransientImageURL: "data:image/png;base64,test-image",
	}, nil
}

type scriptedClient struct {
	streams  [][]llm.Chunk
	calls    int
	requests []llm.Request
	onStream func(call int)
}

type captureClient struct {
	requests []llm.Request
}

type streamErrorClient struct {
	err error
}

func (c streamErrorClient) Stream(ctx context.Context, req llm.Request) (llm.Stream, error) {
	return nil, c.err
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

func (c *fixedContextCompressor) Compress(ctx context.Context, runtime *Runtime, state *domain.AgentState, messages []domain.Message, config ContextCompressionConfig) (ContextCompressionResult, error) {
	c.calls++
	return ContextCompressionResult{Messages: []domain.Message{{
		ID:             "compressor-context",
		ConversationID: state.Conversation.ID,
		AgentID:        state.AgentConfig.ID,
		Role:           domain.RoleUser,
		Content:        textContent(c.content),
	}}, Changed: true, PostTokens: 1}, nil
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

func readMemoryEvalFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%s) error = %v", path, err)
	}
	return string(content)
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

func hasRuntimeEvent(items []domain.Event, eventType domain.EventType) bool {
	for _, item := range items {
		if item.Type == eventType {
			return true
		}
	}
	return false
}

func TestInitialReasoningEffortPrefersEmployeeOverride(t *testing.T) {
	runtime := &Runtime{DefaultReasoningEffort: "low"}
	state := &domain.AgentState{
		AgentConfig:  domain.AgentConfig{ReasoningEffort: "high"},
		Conversation: domain.Conversation{ReasoningEffort: "medium"},
	}
	if got := runtime.initialReasoningEffort(t.Context(), state); got != "high" {
		t.Fatalf("employee override = %q, want high", got)
	}
	state.AgentConfig.ReasoningEffort = ""
	if got := runtime.initialReasoningEffort(t.Context(), state); got != "medium" {
		t.Fatalf("conversation override = %q, want medium", got)
	}
	state.Conversation.ReasoningEffort = ""
	if got := runtime.initialReasoningEffort(t.Context(), state); got != "low" {
		t.Fatalf("global default = %q, want low", got)
	}
}

func (c *scriptedClient) Stream(ctx context.Context, req llm.Request) (llm.Stream, error) {
	c.requests = append(c.requests, req)
	if c.onStream != nil {
		c.onStream(c.calls)
	}
	if c.calls >= len(c.streams) {
		return llm.FakeClient{Chunks: []llm.Chunk{{Type: llm.ChunkDone}}}.Stream(ctx, req)
	}
	chunks := c.streams[c.calls]
	c.calls++
	return llm.FakeClient{Chunks: chunks}.Stream(ctx, req)
}
