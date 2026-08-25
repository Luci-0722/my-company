package longmemory

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/extensions"
	"nocode_go/internal/llm"
	"nocode_go/internal/tools"
)

type fakeSource struct {
	settings      domain.Settings
	conversations []domain.Conversation
	messages      map[domain.ID][]domain.Message
	runs          map[domain.ID][]domain.Run
	turns         map[domain.ID]domain.ConversationTurn
}

func (s *fakeSource) ListConversations(context.Context) ([]domain.Conversation, error) {
	return append([]domain.Conversation(nil), s.conversations...), nil
}
func (s *fakeSource) ListMessages(_ context.Context, id domain.ID) ([]domain.Message, error) {
	return append([]domain.Message(nil), s.messages[id]...), nil
}
func (s *fakeSource) ListRunsByConversation(_ context.Context, id domain.ID) ([]domain.Run, error) {
	return append([]domain.Run(nil), s.runs[id]...), nil
}
func (s *fakeSource) GetConversationTurn(_ context.Context, id domain.ID) (domain.ConversationTurn, error) {
	turn, ok := s.turns[id]
	if !ok {
		return domain.ConversationTurn{}, fmt.Errorf("turn not found")
	}
	return turn, nil
}
func (s *fakeSource) GetSettings(context.Context) (domain.Settings, error) { return s.settings, nil }

type memoryModel struct {
	mu    sync.Mutex
	calls int
}

type fixedModel struct {
	text  string
	calls int
}

type queuedModel struct {
	texts    []string
	requests []llm.Request
}

type testInternalAgentRunner struct {
	calls int
	run   func(extensions.InternalAgentRequest) error
}

func (runner *testInternalAgentRunner) RunInternalAgent(_ context.Context, request extensions.InternalAgentRequest) (extensions.InternalAgentResult, error) {
	runner.calls++
	if runner.run != nil {
		if err := runner.run(request); err != nil {
			return extensions.InternalAgentResult{}, err
		}
	}
	return extensions.InternalAgentResult{Text: "done", Iterations: 1}, nil
}

func (m *queuedModel) Stream(_ context.Context, request llm.Request) (llm.Stream, error) {
	m.requests = append(m.requests, request)
	if len(m.texts) == 0 {
		return nil, fmt.Errorf("没有预设模型输出")
	}
	text := m.texts[0]
	m.texts = m.texts[1:]
	return &textStream{text: text}, nil
}

func (m *fixedModel) Stream(context.Context, llm.Request) (llm.Stream, error) {
	m.calls++
	return &textStream{text: m.text}, nil
}

func (m *memoryModel) Stream(_ context.Context, request llm.Request) (llm.Stream, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.calls++
	return &textStream{text: `{"no_memory":false,"raw_memory":"## 项目记忆候选\n- 长期记忆空闲 6 小时后整理。\n\n## 老板偏好候选\n- 老板要求采用新架构。","rollout_summary":"确定长期记忆空闲整理和新架构偏好。","rollout_slug":"long-memory-design","direct_human_message_ids":["msg-user"]}`}, nil
}

type textStream struct {
	text string
	step int
}

func (s *textStream) Recv() (llm.Chunk, error) {
	s.step++
	switch s.step {
	case 1:
		return llm.Chunk{Type: llm.ChunkText, Text: s.text}, nil
	case 2:
		return llm.Chunk{Type: llm.ChunkDone}, nil
	default:
		return llm.Chunk{}, io.EOF
	}
}
func (s *textStream) Close() error { return nil }

func TestManagerExtractsConsolidatesRecallsAndAccountsUsage(t *testing.T) {
	now := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	settings := domain.DefaultSettings()
	settings.Company.LongMemory = domain.LongMemorySettings{Enabled: true, EnabledAt: now.Add(-24 * time.Hour)}
	conversation := domain.Conversation{ID: "conv-a", WorkspacePath: "/workspace/a", UpdatedAt: now.Add(-7 * time.Hour)}
	source := &fakeSource{
		settings: settings, conversations: []domain.Conversation{conversation},
		messages: map[domain.ID][]domain.Message{
			conversation.ID: {
				{ID: "msg-user", ConversationID: conversation.ID, AgentID: "agent-a", Role: domain.RoleUser, TurnID: "turn-human", Content: textBlocks("长期记忆空闲 6 小时后整理，新架构直接做。"), CreatedAt: now.Add(-7 * time.Hour)},
				{ID: "msg-assistant", ConversationID: conversation.ID, AgentID: "agent-a", Role: domain.RoleAssistant, TurnID: "turn-human", Content: textBlocks("已确认。"), CreatedAt: now.Add(-7*time.Hour + time.Minute)},
			},
		},
		runs: map[domain.ID][]domain.Run{},
		turns: map[domain.ID]domain.ConversationTurn{
			"turn-human": {ID: "turn-human", Source: domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceHuman}},
		},
	}
	model := &memoryModel{}
	config := DefaultConfig()
	config.ModelName = "test-model"
	manager, err := NewManager(t.TempDir(), source, model, config, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	manager.now = func() time.Time { return now }
	phase2Runner := &testInternalAgentRunner{run: func(request extensions.InternalAgentRequest) error {
		raw, err := os.ReadFile(filepath.Join(request.WorkspacePath, "raw_memories.md"))
		if err != nil {
			return err
		}
		rolloutID := ""
		for _, line := range strings.Split(string(raw), "\n") {
			if strings.HasPrefix(line, "- rollout_id: ") {
				rolloutID = strings.TrimSpace(strings.TrimPrefix(line, "- rollout_id: "))
				break
			}
		}
		items := []MemoryItem{
			{ID: "memory-project", Scope: ScopeProject, WorkspacePath: "/workspace/a", Content: "# Task Group: 长期记忆\n\n- 会话空闲 6 小时后整理。", SourceRolloutIDs: []string{rolloutID}},
			{ID: "memory-boss", Scope: ScopeBossPreference, Content: "# Task Group: 老板偏好\n\n- 直接采用新架构。", SourceRolloutIDs: []string{rolloutID}, DirectHumanMessageIDs: []string{"msg-user"}},
		}
		if err := os.WriteFile(filepath.Join(request.WorkspacePath, "MEMORY.md"), []byte(renderMemoryArtifact(items)), 0644); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(request.WorkspacePath, "memory_summary.md"), []byte(renderSummaryArtifact(items)), 0644); err != nil {
			return err
		}
		skillDir := filepath.Join(request.WorkspacePath, "skills", "release-check")
		if err := os.MkdirAll(filepath.Join(skillDir, "references"), 0755); err != nil {
			return err
		}
		skill := "---\nname: release-check\ndescription: 发布检查流程\nmemory-scope: project\nmemory-workspace: /workspace/a\nmemory-source-rollout-ids: " + rolloutID + "\nuser-invocable: true\ndisable-model-invocation: false\n---\n\n按清单完成发布检查。\n"
		if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(skill), 0644); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(skillDir, "references", "checklist.md"), []byte("先运行测试。"), 0644)
	}}
	manager.SetInternalAgentRunner(phase2Runner)

	created, err := manager.ScanOnce(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if created != 1 || model.calls != 1 || phase2Runner.calls != 1 {
		t.Fatalf("created=%d model.calls=%d phase2.calls=%d", created, model.calls, phase2Runner.calls)
	}
	if len(source.messages[conversation.ID]) != 2 {
		t.Fatal("提炼不得修改原始 messages")
	}
	rollouts, err := manager.store.ListRollouts(t.Context(), 10, 30*24*time.Hour, now)
	if err != nil || len(rollouts) != 1 {
		t.Fatalf("rollouts=%#v err=%v", rollouts, err)
	}
	if !rollouts[0].HasDirectHuman || !strings.Contains(rollouts[0].RawMemory, "老板偏好候选") {
		t.Fatalf("rollout 未保留 Phase 1 详细输出: %#v", rollouts[0])
	}
	for _, name := range []string{"MEMORY.md", "memory_summary.md", "raw_memories.md"} {
		content, err := manager.workspace.ReadActiveFile(t.Context(), manager.store, name)
		if err != nil || strings.TrimSpace(content) == "" {
			t.Fatalf("%s 未发布: %v", name, err)
		}
	}

	contributions, err := manager.ContributeThreadContext(t.Context(), extensions.ContextRequest{Conversation: conversation, Settings: settings})
	if err != nil || len(contributions) != 1 || !strings.Contains(contributions[0].Text, "长期记忆") || !strings.Contains(contributions[0].Text, "全公司、全项目共享") {
		t.Fatalf("context=%#v err=%v", contributions, err)
	}
	skills, err := manager.ContributeSkills(t.Context(), extensions.SkillRequest{
		Conversation: conversation, Agent: domain.AgentConfig{ID: "agent-a", Toolbox: domain.AgentToolboxConfig{Skills: []string{"memory:release-check"}}}, Settings: settings,
	})
	if err != nil || len(skills) != 1 || skills[0].Name != "memory:release-check" {
		t.Fatalf("memory skills=%#v err=%v", skills, err)
	}
	result, err := (memoryReadTool{manager: manager}).Execute(t.Context(), tools.Execution{
		Call: domain.ToolCall{ID: "call-skill", Name: MemoryReadToolName, Arguments: map[string]any{
			"path": "skills/release-check/references/checklist.md",
		}},
	})
	if err != nil || !strings.Contains(result.Content, "运行测试") {
		t.Fatalf("memory skill read=%#v err=%v", result, err)
	}
	search, err := manager.Search(t.Context(), "空闲 6 小时", 8)
	if err != nil || len(search) == 0 {
		t.Fatalf("search=%#v err=%v", search, err)
	}
	before, _ := manager.store.Rollout(t.Context(), rollouts[0].ID)
	if before.UsageCount != 0 {
		t.Fatalf("搜索不应增加 usage_count: %d", before.UsageCount)
	}
	visible, err := manager.ProcessAssistantResponse(t.Context(), extensions.AssistantResponseRequest{
		Conversation: conversation, Settings: settings, Run: domain.Run{ID: "run-a"},
		Text: "采用 6 小时规则。\n" + memoryCitation("MEMORY.md", 1, 8, []string{rollouts[0].ID}), Final: true,
	})
	if err != nil || visible != "采用 6 小时规则。" {
		t.Fatalf("visible=%q err=%v", visible, err)
	}
	after, _ := manager.store.Rollout(t.Context(), rollouts[0].ID)
	if after.UsageCount != 1 {
		t.Fatalf("usage_count=%d", after.UsageCount)
	}

	created, err = manager.ScanOnce(t.Context())
	if err != nil || created != 0 || model.calls != 1 || phase2Runner.calls != 1 {
		t.Fatalf("同一批次被重复提炼: created=%d calls=%d err=%v", created, model.calls, err)
	}
	if err := manager.Close(); err != nil {
		t.Fatal(err)
	}

	reloaded, err := NewManager(manager.workspace.Root()+"/..", source, model, config, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	defer reloaded.Close()
	reloadedContext, err := reloaded.ContributeThreadContext(t.Context(), extensions.ContextRequest{Conversation: conversation, Settings: settings})
	if err != nil || len(reloadedContext) != 1 || !strings.Contains(reloadedContext[0].Text, "老板偏好") {
		t.Fatalf("重载后未恢复长期记忆: %#v, %v", reloadedContext, err)
	}
}

func TestPhase2RejectsBossPreferenceWithoutDirectHumanSource(t *testing.T) {
	now := time.Now().UTC()
	content := renderMemoryArtifact([]MemoryItem{{
		ID: "memory-boss", Scope: ScopeBossPreference, Content: "# Task Group: 老板偏好\n\n老板偏好某项规则。",
		SourceRolloutIDs: []string{"rollout-agent"}, DirectHumanMessageIDs: []string{"msg-agent"},
	}})
	_, err := parseMemoryArtifact(content, knownRollouts([]Rollout{{ID: "rollout-agent", HasDirectHuman: false}}), now)
	if err == nil {
		t.Fatal("没有真人直接输入的 rollout 不得建立老板偏好")
	}
}

func TestConversationDeleteKeepsMemoryUnlessExplicitlyForgotten(t *testing.T) {
	now := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	settings := domain.DefaultSettings()
	settings.Company.LongMemory.Enabled = true
	source := &fakeSource{settings: settings}
	manager, err := NewManager(t.TempDir(), source, &fixedModel{}, DefaultConfig(), slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	manager.now = func() time.Time { return now }
	defer manager.Close()
	rolloutA := Rollout{
		ID: "rollout-a", ConversationID: "conv-a", AgentID: "agent-a", WorkspacePath: "/workspace/a",
		FromMessageID: "msg-a", ThroughMessageID: "msg-a", ThroughMessageTime: now.Add(-time.Hour),
		RawMemory: "项目 A 的长期知识", RolloutSummary: "项目 A", RolloutSlug: "project-a",
		CreatedAt: now.Add(-time.Hour), SourceUpdatedAt: now.Add(-time.Hour),
	}
	rolloutB := Rollout{
		ID: "rollout-b", ConversationID: "conv-b", AgentID: "agent-b", WorkspacePath: "/workspace/b",
		FromMessageID: "msg-b", ThroughMessageID: "msg-b", ThroughMessageTime: now.Add(-time.Hour),
		RawMemory: "项目 B 的长期知识", RolloutSummary: "项目 B", RolloutSlug: "project-b",
		CreatedAt: now.Add(-time.Hour), SourceUpdatedAt: now.Add(-time.Hour),
	}
	for _, rollout := range []Rollout{rolloutA, rolloutB} {
		saved, err := manager.store.SaveRollout(t.Context(), rollout, 0)
		if err != nil || !saved {
			t.Fatalf("保存 rollout 失败: saved=%v err=%v", saved, err)
		}
	}
	rollouts, err := manager.store.ListAllRollouts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	items := []MemoryItem{
		{ID: "memory-a", Scope: ScopeProject, WorkspacePath: "/workspace/a", Content: "# Task Group: A\n\n项目 A 的长期知识", SourceRolloutIDs: []string{"rollout-a"}},
		{ID: "memory-b", Scope: ScopeProject, WorkspacePath: "/workspace/b", Content: "# Task Group: B\n\n项目 B 的长期知识", SourceRolloutIDs: []string{"rollout-b"}},
	}
	generationID := "memory-generation-initial"
	generationPath, err := manager.workspace.StageGeneration(generationID, rollouts, items, "")
	if err != nil {
		t.Fatal(err)
	}
	skillDir := filepath.Join(generationPath, "skills", "project-a")
	if err := os.MkdirAll(skillDir, 0755); err != nil {
		t.Fatal(err)
	}
	skill := "---\nname: project-a\ndescription: 项目 A 流程\nmemory-scope: project\nmemory-workspace: /workspace/a\nmemory-source-rollout-ids: rollout-a\nuser-invocable: true\ndisable-model-invocation: false\n---\n\n项目 A 流程。\n"
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(skill), 0644); err != nil {
		t.Fatal(err)
	}
	if err := manager.store.PublishGeneration(t.Context(), generationID, rollouts, now); err != nil {
		t.Fatal(err)
	}

	conversationA := domain.Conversation{ID: "conv-a", WorkspacePath: "/workspace/a"}
	if err := manager.PrepareConversationDeletion(t.Context(), extensions.ConversationDeletionRequest{Conversation: conversationA, Settings: settings}); err != nil {
		t.Fatal(err)
	}
	kept, err := manager.store.Rollout(t.Context(), "rollout-a")
	if err != nil || kept.SourceConversationDeletedAt.IsZero() {
		t.Fatalf("普通删除未保留或未标记来源: rollout=%#v err=%v", kept, err)
	}
	search, err := manager.Search(t.Context(), "项目 A", 8)
	if err != nil || len(search) == 0 || !strings.Contains(search[0].Item.Content, "项目 A") {
		t.Fatalf("普通删除后记忆不应消失: search=%#v err=%v", search, err)
	}

	if err := manager.PrepareConversationDeletion(t.Context(), extensions.ConversationDeletionRequest{Conversation: conversationA, Settings: settings, ForgetMemory: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.store.Rollout(t.Context(), "rollout-a"); err != errNotFound {
		t.Fatalf("显式遗忘后 rollout 仍存在: %v", err)
	}
	search, err = manager.Search(t.Context(), "项目 A", 8)
	if err != nil || len(search) != 0 {
		t.Fatalf("显式遗忘后必须立即暂停旧 generation 召回: search=%#v err=%v", search, err)
	}
	search, err = manager.Search(t.Context(), "项目 B", 8)
	if err != nil || len(search) != 0 {
		t.Fatalf("重整发布前应全局暂停，避免混合记忆泄漏: search=%#v err=%v", search, err)
	}
	contextItems, err := manager.ContributeThreadContext(t.Context(), extensions.ContextRequest{Conversation: conversationA, Settings: settings})
	if err != nil || len(contextItems) != 0 {
		t.Fatalf("显式遗忘后旧 summary 不得注入: items=%#v err=%v", contextItems, err)
	}
	skills, err := manager.ContributeSkills(t.Context(), extensions.SkillRequest{Conversation: conversationA, Settings: settings})
	if err != nil || len(skills) != 0 {
		t.Fatalf("显式遗忘后旧 Skill 不得贡献: skills=%#v err=%v", skills, err)
	}
	active, err := manager.store.ActiveGeneration(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(manager.workspace.Root(), "generations", active, "skills", "project-a")); err != nil {
		t.Fatalf("异步清理成功前旧 Skill 文件可保留用于恢复，但不得贡献: %v", err)
	}
}

func TestCitationStreamFilterHidesMarkerAcrossChunks(t *testing.T) {
	filter := &citationStreamFilter{}
	var visible strings.Builder
	for _, chunk := range []string{"依据记忆回答。\n<", "oai-mem-citation><citation_entries>x</citation_entries>", "<rollout_ids>rollout-a\nrollout-b</rollout_ids>", "</oai-mem-citation>", ""} {
		visible.WriteString(filter.Push(chunk))
	}
	visible.WriteString(filter.Finish())
	if visible.String() != "依据记忆回答。\n" {
		t.Fatalf("流式可见文本 = %q", visible.String())
	}
}

func TestPhase1IncrementallyUpdatesStableRollout(t *testing.T) {
	now := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	settings := domain.DefaultSettings()
	settings.Company.LongMemory = domain.LongMemorySettings{Enabled: true}
	conversation := domain.Conversation{ID: "conv-incremental", WorkspacePath: "/workspace/a"}
	source := &fakeSource{
		settings: settings, messages: map[domain.ID][]domain.Message{}, runs: map[domain.ID][]domain.Run{},
		turns: map[domain.ID]domain.ConversationTurn{
			"turn-1": {ID: "turn-1", Source: domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceHuman}},
			"turn-2": {ID: "turn-2", Source: domain.ConversationTurnSource{Kind: domain.ConversationTurnSourceHuman}},
		},
	}
	model := &queuedModel{texts: []string{
		`{"no_memory":false,"raw_memory":"旧决定","rollout_summary":"旧摘要","rollout_slug":"stable-topic","direct_human_message_ids":["msg-1"]}`,
		`{"no_memory":false,"raw_memory":"旧决定已被新决定纠正","rollout_summary":"当前完整摘要","rollout_slug":"stable-topic","direct_human_message_ids":["msg-2"]}`,
	}}
	manager, err := NewManager(t.TempDir(), source, model, DefaultConfig(), slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	first := domain.Message{ID: "msg-1", ConversationID: conversation.ID, AgentID: "agent", Role: domain.RoleUser, TurnID: "turn-1", Content: textBlocks("采用旧决定"), CreatedAt: now}
	second := domain.Message{ID: "msg-2", ConversationID: conversation.ID, AgentID: "agent", Role: domain.RoleUser, TurnID: "turn-2", Content: textBlocks("纠正为新决定"), CreatedAt: now.Add(time.Hour)}
	if created, err := manager.extractStream(t.Context(), settings, conversation, "agent", []domain.Message{first}, now); err != nil || !created {
		t.Fatalf("首次提炼: created=%v err=%v", created, err)
	}
	initial, err := manager.store.RolloutForStream(t.Context(), string(conversation.ID), "agent")
	if err != nil {
		t.Fatal(err)
	}
	if created, err := manager.extractStream(t.Context(), settings, conversation, "agent", []domain.Message{second}, now.Add(time.Hour)); err != nil || !created {
		t.Fatalf("增量提炼: created=%v err=%v", created, err)
	}
	updated, err := manager.store.RolloutForStream(t.Context(), string(conversation.ID), "agent")
	if err != nil {
		t.Fatal(err)
	}
	if updated.ID != initial.ID || updated.SourceRevision != 2 || updated.FromMessageID != "msg-1" || updated.ThroughMessageID != "msg-2" {
		t.Fatalf("稳定 rollout 更新错误: initial=%#v updated=%#v", initial, updated)
	}
	if len(model.requests) != 2 || !strings.Contains(messageText(model.requests[1].Messages[len(model.requests[1].Messages)-1]), `"raw_memory":"旧决定"`) {
		t.Fatalf("第二次提炼没有携带上一版完整结果: %#v", model.requests)
	}
}

func TestManagerDoesNotBackfillMessagesBeforeEnabledAt(t *testing.T) {
	now := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	settings := domain.DefaultSettings()
	settings.Company.LongMemory = domain.LongMemorySettings{Enabled: true, EnabledAt: now.Add(-2 * time.Hour)}
	conversation := domain.Conversation{ID: "conv-old", WorkspacePath: "/workspace/old", UpdatedAt: now.Add(-12 * time.Hour)}
	source := &fakeSource{
		settings: settings, conversations: []domain.Conversation{conversation},
		messages: map[domain.ID][]domain.Message{conversation.ID: {
			{ID: "msg-before-enable", ConversationID: conversation.ID, AgentID: "agent", Role: domain.RoleUser, Content: textBlocks("关闭期间的旧消息"), CreatedAt: now.Add(-12 * time.Hour)},
		}},
		runs: map[domain.ID][]domain.Run{}, turns: map[domain.ID]domain.ConversationTurn{},
	}
	model := &memoryModel{}
	config := DefaultConfig()
	config.ModelName = "test-model"
	manager, err := NewManager(t.TempDir(), source, model, config, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	manager.now = func() time.Time { return now }
	created, err := manager.ScanOnce(t.Context())
	if err != nil || created != 0 || model.calls != 0 {
		t.Fatalf("关闭期间历史不应回填: created=%d calls=%d err=%v", created, model.calls, err)
	}
}

func TestPhase1NoOutputAdvancesCursorWithoutCreatingRollout(t *testing.T) {
	now := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	settings := domain.DefaultSettings()
	settings.Company.LongMemory = domain.LongMemorySettings{Enabled: true, EnabledAt: now.Add(-24 * time.Hour)}
	conversation := domain.Conversation{ID: "conv-no-output", WorkspacePath: "/workspace/a", UpdatedAt: now.Add(-7 * time.Hour)}
	source := &fakeSource{
		settings: settings, conversations: []domain.Conversation{conversation},
		messages: map[domain.ID][]domain.Message{conversation.ID: {
			{ID: "msg-chitchat", ConversationID: conversation.ID, AgentID: "agent", Role: domain.RoleUser, Content: textBlocks("你好"), CreatedAt: now.Add(-7 * time.Hour)},
		}},
		runs: map[domain.ID][]domain.Run{}, turns: map[domain.ID]domain.ConversationTurn{},
	}
	model := &fixedModel{text: `{"no_memory":true,"raw_memory":"","rollout_summary":"","rollout_slug":""}`}
	config := DefaultConfig()
	config.ModelName = "test-model"
	manager, err := NewManager(t.TempDir(), source, model, config, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	manager.now = func() time.Time { return now }
	for attempt := 0; attempt < 2; attempt++ {
		created, err := manager.ScanOnce(t.Context())
		if err != nil || created != 0 {
			t.Fatalf("scan %d created=%d err=%v", attempt, created, err)
		}
	}
	if model.calls != 1 {
		t.Fatalf("no_output 截止点未生效，模型调用=%d", model.calls)
	}
	rollouts, err := manager.store.ListRollouts(t.Context(), 10, 30*24*time.Hour, now)
	if err != nil || len(rollouts) != 0 {
		t.Fatalf("no_output 不应创建 rollout: %#v, %v", rollouts, err)
	}
}

func TestPhase1FreezesOversizedInputAndLeavesTailForNextScan(t *testing.T) {
	now := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	settings := domain.DefaultSettings()
	settings.Company.LongMemory = domain.LongMemorySettings{Enabled: true, EnabledAt: now.Add(-24 * time.Hour)}
	conversation := domain.Conversation{ID: "conv-batched", WorkspacePath: "/workspace/a", UpdatedAt: now.Add(-7 * time.Hour)}
	messages := []domain.Message{
		{ID: "msg-1", ConversationID: conversation.ID, AgentID: "agent", Role: domain.RoleAssistant, Content: textBlocks(strings.Repeat("甲", 5_000)), CreatedAt: now.Add(-9 * time.Hour)},
		{ID: "msg-2", ConversationID: conversation.ID, AgentID: "agent", Role: domain.RoleAssistant, Content: textBlocks(strings.Repeat("乙", 5_000)), CreatedAt: now.Add(-8 * time.Hour)},
		{ID: "msg-3", ConversationID: conversation.ID, AgentID: "agent", Role: domain.RoleAssistant, Content: textBlocks(strings.Repeat("丙", 5_000)), CreatedAt: now.Add(-7 * time.Hour)},
	}
	source := &fakeSource{
		settings: settings, conversations: []domain.Conversation{conversation},
		messages: map[domain.ID][]domain.Message{conversation.ID: messages},
		runs:     map[domain.ID][]domain.Run{}, turns: map[domain.ID]domain.ConversationTurn{},
	}
	model := &queuedModel{texts: []string{
		`{"no_memory":false,"raw_memory":"第一批","rollout_summary":"第一批摘要","rollout_slug":"batched"}`,
		`{"no_memory":false,"raw_memory":"完整结果","rollout_summary":"完整摘要","rollout_slug":"batched"}`,
	}}
	config := DefaultConfig()
	config.ModelName = "test-model"
	config.MaxRolloutsPerScan = 1
	config.Phase1BatchTokens = 2_000
	manager, err := NewManager(t.TempDir(), source, model, config, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	manager.now = func() time.Time { return now }

	if created, err := manager.extractConversation(t.Context(), settings, conversation, now, 1); err != nil || created != 1 {
		t.Fatalf("第一批提炼: created=%d err=%v", created, err)
	}
	first, err := manager.store.RolloutForStream(t.Context(), string(conversation.ID), "agent")
	if err != nil {
		t.Fatal(err)
	}
	if first.ThroughMessageID != "msg-1" {
		t.Fatalf("第一批游标应停在 msg-1，实际=%s", first.ThroughMessageID)
	}
	if created, err := manager.extractConversation(t.Context(), settings, conversation, now, 1); err != nil || created != 1 {
		t.Fatalf("第二批提炼: created=%d err=%v", created, err)
	}
	second, err := manager.store.RolloutForStream(t.Context(), string(conversation.ID), "agent")
	if err != nil {
		t.Fatal(err)
	}
	if second.ID != first.ID || second.ThroughMessageID != "msg-2" {
		t.Fatalf("第二批应保持 rollout 并推进到 msg-2: first=%#v second=%#v", first, second)
	}
	if len(model.requests) != 2 || strings.Contains(messageText(model.requests[0].Messages[len(model.requests[0].Messages)-1]), "msg-2") {
		t.Fatalf("第一批不应越过冻结截止点: %#v", model.requests)
	}
}

func TestManagerSkipsConversationWithActiveRun(t *testing.T) {
	now := time.Now().UTC()
	settings := domain.DefaultSettings()
	settings.Company.LongMemory = domain.LongMemorySettings{Enabled: true, EnabledAt: now.Add(-24 * time.Hour)}
	conversation := domain.Conversation{ID: "conv-running", WorkspacePath: "/workspace/a", UpdatedAt: now.Add(-7 * time.Hour)}
	source := &fakeSource{
		settings: settings, conversations: []domain.Conversation{conversation},
		messages: map[domain.ID][]domain.Message{conversation.ID: {
			{ID: "msg", ConversationID: conversation.ID, AgentID: "agent", Role: domain.RoleUser, Content: textBlocks("一条决定"), CreatedAt: now.Add(-7 * time.Hour)},
		}},
		runs: map[domain.ID][]domain.Run{conversation.ID: {{ID: "run", Status: domain.RunRunning}}}, turns: map[domain.ID]domain.ConversationTurn{},
	}
	model := &fixedModel{text: `{}`}
	config := DefaultConfig()
	config.ModelName = "test-model"
	manager, err := NewManager(t.TempDir(), source, model, config, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	manager.now = func() time.Time { return now }
	created, err := manager.ScanOnce(t.Context())
	if err != nil || created != 0 || model.calls != 0 {
		t.Fatalf("活动 run 不应提炼: created=%d calls=%d err=%v", created, model.calls, err)
	}
}

func TestPhase2FailureKeepsPreviousGenerationActive(t *testing.T) {
	now := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	settings := domain.DefaultSettings()
	settings.Company.LongMemory = domain.LongMemorySettings{Enabled: true, EnabledAt: now.Add(-24 * time.Hour)}
	source := &fakeSource{settings: settings, messages: map[domain.ID][]domain.Message{}, runs: map[domain.ID][]domain.Run{}, turns: map[domain.ID]domain.ConversationTurn{}}
	model := &fixedModel{text: `{}`}
	config := DefaultConfig()
	config.ModelName = "test-model"
	manager, err := NewManager(t.TempDir(), source, model, config, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	defer manager.Close()
	manager.now = func() time.Time { return now }
	manager.SetInternalAgentRunner(&testInternalAgentRunner{run: func(request extensions.InternalAgentRequest) error {
		return os.WriteFile(filepath.Join(request.WorkspacePath, "MEMORY.md"), []byte("invalid"), 0644)
	}})
	rollout := Rollout{
		ID: "rollout-existing", ConversationID: "conv", AgentID: "agent", WorkspacePath: "/workspace/a",
		FromMessageID: "msg-1", ThroughMessageID: "msg-2", ThroughMessageTime: now.Add(-7 * time.Hour),
		RawMemory: "已有详细记忆", RolloutSummary: "已有摘要", RolloutSlug: "existing", HasDirectHuman: true,
		DirectHumanMessageIDs: []string{"msg-1"}, CreatedAt: now.Add(-7 * time.Hour), SourceUpdatedAt: now.Add(-7 * time.Hour),
	}
	if saved, err := manager.store.SaveRollout(t.Context(), rollout, 0); err != nil || !saved {
		t.Fatal(err)
	}
	item := MemoryItem{ID: "memory-existing", Scope: ScopeProject, WorkspacePath: "/workspace/a", Content: "已有有效记忆", SourceRolloutIDs: []string{rollout.ID}, CreatedAt: now, UpdatedAt: now}
	if _, err := manager.workspace.StageGeneration("generation-existing", []Rollout{rollout}, []MemoryItem{item}, "- 已有记忆"); err != nil {
		t.Fatal(err)
	}
	if err := manager.store.PublishGeneration(t.Context(), "generation-existing", []Rollout{rollout}, now); err != nil {
		t.Fatal(err)
	}
	stored, err := manager.store.Rollout(t.Context(), rollout.ID)
	if err != nil {
		t.Fatal(err)
	}
	rollout.RawMemory = "发生变化的详细记忆"
	rollout.SourceUpdatedAt = now
	if saved, err := manager.store.SaveRollout(t.Context(), rollout, stored.SourceRevision); err != nil || !saved {
		t.Fatalf("更新 Phase 2 输入: saved=%v err=%v", saved, err)
	}
	if err := manager.Consolidate(t.Context()); err == nil {
		t.Fatal("无效 Phase 2 输出应失败")
	}
	generation, err := manager.store.ActiveGeneration(t.Context())
	if err != nil || generation != "generation-existing" {
		t.Fatalf("Phase 2 失败改变了生效 generation: %q, %v", generation, err)
	}
}

func textBlocks(text string) []domain.ContentBlock {
	return []domain.ContentBlock{{Type: domain.ContentText, Text: text}}
}

func messageText(message domain.Message) string {
	if len(message.Content) == 0 {
		return ""
	}
	return message.Content[0].Text
}
