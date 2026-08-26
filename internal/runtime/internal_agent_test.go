package runtime

import (
	"context"
	"io"
	"strings"
	"testing"

	"nocode_go/internal/domain"
	"nocode_go/internal/extensions"
	"nocode_go/internal/llm"
	"nocode_go/internal/tools"
)

type internalLoopClient struct{ calls int }

func (client *internalLoopClient) Stream(context.Context, llm.Request) (llm.Stream, error) {
	client.calls++
	if client.calls <= 21 {
		return &internalChunks{chunks: []llm.Chunk{{Type: llm.ChunkToolCall, ToolCall: &domain.ToolCall{ID: domain.ID("call"), Name: "noop", Arguments: map[string]any{}}}, {Type: llm.ChunkDone}}}, nil
	}
	return &internalChunks{chunks: []llm.Chunk{{Type: llm.ChunkText, Text: "done"}, {Type: llm.ChunkDone}}}, nil
}

type internalChunks struct {
	chunks []llm.Chunk
	index  int
}

func (stream *internalChunks) Recv() (llm.Chunk, error) {
	if stream.index >= len(stream.chunks) {
		return llm.Chunk{}, io.EOF
	}
	chunk := stream.chunks[stream.index]
	stream.index++
	return chunk, nil
}
func (*internalChunks) Close() error { return nil }

type internalNoopTool struct{}

func (internalNoopTool) Spec() tools.Spec {
	return tools.Spec{Name: "noop", PermissionMode: tools.PermissionReadonly, Parameters: map[string]any{"type": "object"}}
}
func (internalNoopTool) Execute(_ context.Context, exec tools.Execution) (domain.ToolResult, error) {
	return domain.ToolResult{ToolCallID: exec.Call.ID, Name: exec.Call.Name, Content: "ok"}, nil
}

func TestInternalAgentZeroIterationsMeansUnlimited(t *testing.T) {
	client := &internalLoopClient{}
	runtime := &Runtime{LLM: client}
	var events []extensions.InternalAgentEvent
	result, err := runtime.RunInternalAgent(t.Context(), extensions.InternalAgentRequest{
		Purpose: "test", SystemPrompt: "system", Prompt: "work", MaxIterations: 0, MaxModelRetries: -1,
		Tools: []tools.Tool{internalNoopTool{}}, Observe: func(event extensions.InternalAgentEvent) { events = append(events, event) },
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Iterations != 22 || result.Text != "done" {
		t.Fatalf("无限轮次没有越过旧的 20 轮限制: %#v", result)
	}
	if len(events) == 0 || events[0].Type != "agent.started" || events[len(events)-1].Type != "agent.completed" {
		t.Fatalf("内部 Agent 事件链不完整: %#v", events)
	}
	if !containsInternalAgentEvent(events, "tool.started") || !containsInternalAgentEvent(events, "tool.completed") {
		t.Fatalf("内部 Agent 缺少工具事件: %#v", events)
	}
}

func containsInternalAgentEvent(events []extensions.InternalAgentEvent, kind string) bool {
	for _, event := range events {
		if event.Type == kind {
			return true
		}
	}
	return false
}

func TestInternalAgentCompactsOldToolLoop(t *testing.T) {
	runtime := &Runtime{LLM: llm.FakeClient{Chunks: []llm.Chunk{{Type: llm.ChunkText, Text: "保留编辑进度"}, {Type: llm.ChunkDone}}}}
	messages := []domain.Message{
		{ID: "system", Role: domain.RoleSystem, Content: textContent("system")},
		{ID: "input", Role: domain.RoleUser, Content: textContent("read diff")},
	}
	for index := 0; index < 12; index++ {
		messages = append(messages,
			domain.Message{ID: domain.NewID("a"), Role: domain.RoleAssistant, Content: textContent("read file")},
			domain.Message{ID: domain.NewID("t"), Role: domain.RoleTool, ToolResult: &domain.ToolResult{Content: strings.Repeat("evidence", 30)}},
		)
	}
	out, changed := runtime.compactInternalAgentContext(t.Context(), extensions.InternalAgentRequest{}, "model", messages, 2, 100, 0)
	if !changed || len(out) >= len(messages) {
		t.Fatalf("内部上下文没有压缩: before=%d after=%d", len(messages), len(out))
	}
	if !strings.Contains(messagePlainText(out[2]), "保留编辑进度") {
		t.Fatalf("压缩摘要没有安装到后续上下文: %#v", out[2])
	}
}
