package runtime

import (
	"context"
	"testing"

	"nocode_go/internal/domain"
	"nocode_go/internal/extensions"
	"nocode_go/internal/tools"
)

type runtimeTestExtension struct{}

func (runtimeTestExtension) ID() string { return "runtime-test" }

func (runtimeTestExtension) ContributeContext(context.Context, extensions.ContextRequest) ([]extensions.ContextContribution, error) {
	return []extensions.ContextContribution{{Name: "memory_summary", Text: "长期记忆导航"}}, nil
}

func (runtimeTestExtension) Tools() []tools.Tool { return []tools.Tool{tools.EchoTool{}} }

func (runtimeTestExtension) ToolEnabled(context.Context, extensions.ToolRequest, string) bool {
	return true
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

var _ extensions.ContextContributor = runtimeTestExtension{}
var _ extensions.ToolContributor = runtimeTestExtension{}
