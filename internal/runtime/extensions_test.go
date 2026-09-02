package runtime

import (
	"context"
	"testing"

	"nocode_go/internal/domain"
	"nocode_go/internal/extensions"
	"nocode_go/internal/tools"
)

type runtimeTestExtension struct{}
type runtimeDisabledToolExtension struct{}

type runtimeThreadContextExtension struct {
	calls int
	text  string
}

type changedContextCompressor struct{}

func (runtimeTestExtension) ID() string { return "runtime-test" }

func (runtimeTestExtension) ContributeContext(context.Context, extensions.ContextRequest) ([]extensions.ContextContribution, error) {
	return []extensions.ContextContribution{{Name: "memory_summary", Text: "长期记忆导航"}}, nil
}

func (runtimeTestExtension) Tools() []tools.Tool { return []tools.Tool{tools.EchoTool{}} }

func (runtimeTestExtension) ToolEnabled(context.Context, extensions.ToolRequest, string) bool {
	return true
}

func (runtimeDisabledToolExtension) ID() string { return "runtime-disabled-tool-test" }

func (runtimeDisabledToolExtension) Tools() []tools.Tool { return []tools.Tool{tools.EchoTool{}} }

func (runtimeDisabledToolExtension) ToolEnabled(context.Context, extensions.ToolRequest, string) bool {
	return false
}

func (extension *runtimeThreadContextExtension) ID() string { return "runtime-thread-test" }

func (extension *runtimeThreadContextExtension) ContributeThreadContext(context.Context, extensions.ContextRequest) ([]extensions.ContextContribution, error) {
	extension.calls++
	return []extensions.ContextContribution{{Name: "memory_summary", Text: extension.text}}, nil
}

func (changedContextCompressor) Compress(_ context.Context, _ *Runtime, _ *domain.AgentState, messages []domain.Message, config ContextCompressionConfig) (ContextCompressionResult, error) {
	return ContextCompressionResult{
		Messages:      append([]domain.Message(nil), messages...),
		Changed:       true,
		PreTokens:     100,
		PostTokens:    100,
		ContextWindow: config.ContextWindow,
	}, nil
}

func TestRuntimeExtensionContextAndSystemToolBypassAgentToolboxSnapshot(t *testing.T) {
	registry := extensions.NewRegistry()
	if err := registry.Register(runtimeTestExtension{}); err != nil {
		t.Fatal(err)
	}
	runtime := &Runtime{
		Tools:      tools.NewStaticRegistry(tools.EchoTool{}),
		Extensions: registry,
	}
	state := &domain.AgentState{
		Conversation: domain.Conversation{ID: "conv", WorkspacePath: "/workspace"},
		AgentConfig:  domain.AgentConfig{ID: "agent", Toolbox: domain.AgentToolboxConfig{}},
		Run:          domain.Run{ID: "run"},
	}
	if err := runtime.prepareRunSnapshot(t.Context(), state); err != nil {
		t.Fatal(err)
	}
	defer runtime.runSnapshots.Delete(state.Run.ID)
	if !runtime.agentAllowsTool(state, "echo") {
		t.Fatal("Extension API 系统工具不应要求写入员工工具箱快照")
	}
	if err := (DefaultContextManager{}).PrepareRunContext(t.Context(), runtime, state); err != nil {
		t.Fatal(err)
	}
	if !messageTextExists(state.RunContextSnapshot.Messages, "长期记忆导航") {
		t.Fatalf("扩展上下文未注入: %#v", state.RunContextSnapshot.Messages)
	}
	var foundBlock bool
	for _, block := range state.RunContextSnapshot.Blocks {
		if block.Name == "extension:memory_summary" {
			foundBlock = true
		}
	}
	if !foundBlock {
		t.Fatalf("扩展上下文账本缺失: %#v", state.RunContextSnapshot.Blocks)
	}
}

func TestRuntimeDisabledExtensionToolCannotBeRestoredByAgentToolbox(t *testing.T) {
	registry := extensions.NewRegistry()
	if err := registry.Register(runtimeDisabledToolExtension{}); err != nil {
		t.Fatal(err)
	}
	runtime := &Runtime{
		Tools:      tools.NewStaticRegistry(tools.EchoTool{}),
		Extensions: registry,
	}
	state := &domain.AgentState{
		Conversation: domain.Conversation{ID: "conv", WorkspacePath: "/workspace"},
		AgentConfig: domain.AgentConfig{
			ID: "agent",
			Toolbox: domain.AgentToolboxConfig{
				Tools: []string{"*"},
			},
		},
		Run: domain.Run{ID: "run-disabled-extension"},
	}
	if err := runtime.prepareRunSnapshot(t.Context(), state); err != nil {
		t.Fatal(err)
	}
	defer runtime.runSnapshots.Delete(state.Run.ID)
	if runtime.agentAllowsTool(state, "echo") {
		t.Fatal("关闭的扩展系统工具不能被员工通配工具箱或显式配置重新启用")
	}
}

func TestThreadContextLoadsOnceUntilContextRebuild(t *testing.T) {
	extension := &runtimeThreadContextExtension{text: "长期记忆导航 v1"}
	registry := extensions.NewRegistry()
	if err := registry.Register(extension); err != nil {
		t.Fatal(err)
	}
	runtime := &Runtime{Extensions: registry}
	state := &domain.AgentState{
		Conversation: domain.Conversation{ID: "conv", WorkspacePath: "/workspace"},
		AgentConfig:  domain.AgentConfig{ID: "agent"},
		Run:          domain.Run{ID: "run"},
	}
	if err := runtime.prepareRunSnapshot(t.Context(), state); err != nil {
		t.Fatal(err)
	}
	defer runtime.runSnapshots.Delete(state.Run.ID)
	manager := DefaultContextManager{}
	if err := manager.PrepareRunContext(t.Context(), runtime, state); err != nil {
		t.Fatal(err)
	}
	extension.text = "长期记忆导航 v2"
	if err := manager.PrepareRunContext(t.Context(), runtime, state); err != nil {
		t.Fatal(err)
	}
	if extension.calls != 1 {
		t.Fatalf("同一 Session 重复读取了线程上下文: calls=%d", extension.calls)
	}
	if !messageTextExists(state.RunContextSnapshot.Messages, "长期记忆导航 v1") || messageTextExists(state.RunContextSnapshot.Messages, "长期记忆导航 v2") {
		t.Fatalf("存活 Session 的线程上下文发生变化: %#v", state.RunContextSnapshot.Messages)
	}
	count := 0
	for _, message := range state.RunContextSnapshot.Messages {
		if message.ID == "thread-context-0" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("线程上下文份数 = %d", count)
	}
}

func TestAutomaticCompressionRefreshesThreadContext(t *testing.T) {
	extension := &runtimeThreadContextExtension{text: "长期记忆导航 v1"}
	registry := extensions.NewRegistry()
	if err := registry.Register(extension); err != nil {
		t.Fatal(err)
	}
	runtime := &Runtime{Extensions: registry, ContextWindow: 1}
	state := &domain.AgentState{
		Conversation: domain.Conversation{ID: "conv", WorkspacePath: "/workspace"},
		AgentConfig:  domain.AgentConfig{ID: "agent"},
		Run:          domain.Run{ID: "run"},
		Messages: []domain.Message{{
			ID: "user", Role: domain.RoleUser, Content: textContent("需要压缩的消息"),
		}},
	}
	if err := runtime.prepareRunSnapshot(t.Context(), state); err != nil {
		t.Fatal(err)
	}
	defer runtime.runSnapshots.Delete(state.Run.ID)
	manager := DefaultContextManager{
		Compressor:  changedContextCompressor{},
		Compression: ContextCompressionConfig{ContextWindow: 1, TriggerTokenPercent: 0.01},
	}
	if err := manager.PrepareRunContext(t.Context(), runtime, state); err != nil {
		t.Fatal(err)
	}
	extension.text = "长期记忆导航 v2"
	messages, err := manager.ModelMessages(t.Context(), runtime, state)
	if err != nil {
		t.Fatal(err)
	}
	if extension.calls != 2 || !messageTextExists(messages, "长期记忆导航 v2") || messageTextExists(messages, "长期记忆导航 v1") {
		t.Fatalf("压缩后没有刷新唯一线程上下文: calls=%d messages=%#v", extension.calls, messages)
	}
}

func TestExplicitSkillNamesOnlyUsesTriggerMessageSlashCommand(t *testing.T) {
	state := &domain.AgentState{
		TriggerMessageID: "trigger",
		Messages: []domain.Message{
			{ID: "old", Role: domain.RoleUser, Content: textContent("/memory:old")},
			{ID: "trigger", Role: domain.RoleUser, Content: textContent("/memory:scripted 请按流程执行")},
		},
	}
	names := explicitSkillNames(state)
	if len(names) != 1 || names[0] != "memory:scripted" {
		t.Fatalf("显式 Skill 解析错误: %#v", names)
	}
}

var _ extensions.ContextContributor = runtimeTestExtension{}
var _ extensions.ToolContributor = runtimeTestExtension{}
var _ extensions.ThreadContextContributor = (*runtimeThreadContextExtension)(nil)
