package extensions

import (
	"context"
	"testing"

	"nocode_go/internal/domain"
	"nocode_go/internal/tools"
)

type testContributor struct {
	id string
}

func (c testContributor) ID() string { return c.id }

func (c testContributor) ContributeContext(context.Context, ContextRequest) ([]ContextContribution, error) {
	return []ContextContribution{{Name: "memory", Text: "  remembered  "}}, nil
}

func (c testContributor) ContributeThreadContext(context.Context, ContextRequest) ([]ContextContribution, error) {
	return []ContextContribution{{Name: "thread-memory", Text: "  remembered once  "}}, nil
}

func (c testContributor) Tools() []tools.Tool { return []tools.Tool{tools.EchoTool{}} }

func (c testContributor) ToolEnabled(context.Context, ToolRequest, string) bool { return true }

func (c testContributor) ProcessAssistantResponse(_ context.Context, request AssistantResponseRequest) (string, error) {
	return request.Text + "-processed", nil
}

func TestRegistryAggregatesContributorCapabilities(t *testing.T) {
	registry := NewRegistry()
	if err := registry.Register(testContributor{id: "test"}); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(testContributor{id: "test"}); err == nil {
		t.Fatal("重复扩展 ID 应被拒绝")
	}

	contextItems, err := registry.ContributeContext(t.Context(), ContextRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(contextItems) != 1 || contextItems[0].Text != "remembered" {
		t.Fatalf("上下文贡献不符合预期: %#v", contextItems)
	}
	threadItems, err := registry.ContributeThreadContext(t.Context(), ContextRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(threadItems) != 1 || threadItems[0].Text != "remembered once" {
		t.Fatalf("线程上下文贡献不符合预期: %#v", threadItems)
	}

	extensionTools, err := registry.Tools()
	if err != nil {
		t.Fatal(err)
	}
	if len(extensionTools) != 1 || extensionTools[0].Spec().Name != "echo" {
		t.Fatalf("扩展工具不符合预期: %#v", extensionTools)
	}
	if !registry.EnabledToolNames(t.Context(), ToolRequest{})["echo"] {
		t.Fatal("扩展系统工具应当启用")
	}

	text, err := registry.ProcessAssistantResponse(t.Context(), AssistantResponseRequest{Text: "answer"})
	if err != nil {
		t.Fatal(err)
	}
	if text != "answer-processed" {
		t.Fatalf("最终文本 = %q", text)
	}
}

var _ Contributor = testContributor{}
var _ ContextContributor = testContributor{}
var _ ThreadContextContributor = testContributor{}
var _ ToolContributor = testContributor{}
var _ AssistantResponseProcessor = testContributor{}
var _ = domain.Settings{}
