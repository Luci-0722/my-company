package runtime

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/events"
	"nocode_go/internal/extensions"
	"nocode_go/internal/llm"
	"nocode_go/internal/observability"
	"nocode_go/internal/permissions"
	"nocode_go/internal/store"
	"nocode_go/internal/tools"
)

func newRuntimeObserver(t *testing.T) *observability.Service {
	t.Helper()
	observer, err := observability.NewService(observability.DefaultConfig(filepath.Join(t.TempDir(), "observability.db")))
	if err != nil {
		t.Fatal(err)
	}
	// 测试夹具的业务对象全部保留；生产环境由 API 注入实际业务库可见性检查。
	observer.SetScopeChecker(func(_ context.Context, scopes []observability.Scope) (map[string]bool, error) {
		visible := map[string]bool{}
		for _, scope := range scopes {
			visible[scope.Key()] = true
		}
		return visible, nil
	})
	t.Cleanup(func() { _ = observer.Close() })
	return observer
}

func TestRunObservationHasOneRootAndIterationLifecycle(t *testing.T) {
	observer := newRuntimeObserver(t)
	memory := store.NewMemoryStore()
	conversation, message := seedConversation(t, t.Context(), memory)
	runtime := &Runtime{Observer: observer, Store: memory, Events: events.NewMemoryBus(), LLM: llm.FakeClient{Chunks: []llm.Chunk{{Type: llm.ChunkText, Text: "done"}, {Type: llm.ChunkDone}}}}
	run, err := runtime.Run(t.Context(), RunInput{ConversationID: conversation.ID, MessageID: message.ID, Diagnostics: domain.Diagnostics{Capture: "detail"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := observer.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	page, err := observer.QueryTraces(t.Context(), observability.TraceFilter{RunID: string(run.ID)})
	if err != nil || len(page.Traces) != 1 {
		t.Fatalf("root traces: %#v %v", page, err)
	}
	root := page.Traces[0]
	if root.Status != "succeeded" || root.Name != "run.execute" || root.Purpose != "chat" {
		t.Fatalf("root: %#v", root)
	}
	snapshot, err := observer.Snapshot(t.Context(), root.TraceID)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, span := range snapshot.Spans {
		counts[span.Name]++
		if span.Status != "succeeded" || span.EndTime == nil {
			t.Fatalf("span not ended: %#v", span)
		}
		if span.Capture != "detail" {
			t.Fatalf("capture not inherited: %#v", span)
		}
	}
	for _, name := range []string{"run.execute", "agent.iteration", "model.turn", "model.attempt"} {
		if counts[name] != 1 {
			t.Fatalf("%s count = %d", name, counts[name])
		}
	}
}

func TestInternalAgentObservationDoesNotRequireConversation(t *testing.T) {
	observer := newRuntimeObserver(t)
	runtime := &Runtime{Observer: observer, LLM: llm.FakeClient{Chunks: []llm.Chunk{{Type: llm.ChunkText, Text: "done"}, {Type: llm.ChunkDone}}}}
	_, err := runtime.RunInternalAgent(t.Context(), extensions.InternalAgentRequest{Purpose: "test", Model: "fake", MaxIterations: 1, MaxModelRetries: -1})
	if err != nil {
		t.Fatal(err)
	}
	if err := observer.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	page, err := observer.QueryTraces(t.Context(), observability.TraceFilter{Purpose: "internal_agent"})
	if err != nil || len(page.Traces) != 1 {
		t.Fatalf("internal traces: %#v %v", page, err)
	}
	if !page.Traces[0].Scope.Empty() {
		t.Fatal("内部任务不应伪造业务会话")
	}
}

func TestDurableContextPreservesTraceWithoutCancellation(t *testing.T) {
	ctx := observability.ContextWithTraceparent(t.Context(), "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01")
	ctx, cancel := context.WithCancel(ctx)
	cancel()
	durable := durableContext(ctx)
	if durable.Err() != nil || observability.Traceparent(durable) == "" {
		t.Fatal("取消收尾应保留追踪值并解除取消")
	}
	if got := observedOutcome(context.Canceled); got.Status != "cancelled" {
		t.Fatalf("cancelled = %#v", got)
	}
	if got := observedOutcome(errors.New("private error")); got.ErrorType != "internal" {
		t.Fatalf("error leaked: %#v", got)
	}
}

func TestDisabledObservationDoesNotChangeRun(t *testing.T) {
	config := observability.DefaultConfig(filepath.Join(t.TempDir(), "unused.db"))
	config.Enabled = false
	observer, err := observability.NewService(config)
	if err != nil {
		t.Fatal(err)
	}
	defer observer.Close()
	memory := store.NewMemoryStore()
	conversation, message := seedConversation(t, t.Context(), memory)
	runtime := &Runtime{Observer: observer, Store: memory, Events: events.NewMemoryBus(), LLM: llm.FakeClient{Chunks: []llm.Chunk{{Type: llm.ChunkText, Text: "done"}, {Type: llm.ChunkDone}}}, Limits: Limits{Timeout: time.Second}}
	run, err := runtime.Run(t.Context(), RunInput{ConversationID: conversation.ID, MessageID: message.ID})
	if err != nil || run.Status != domain.RunCompleted {
		t.Fatalf("disabled observation changed result: %#v %v", run, err)
	}
}

type observedDelayTool struct{ fastDone chan struct{} }

func (tool observedDelayTool) Spec() tools.Spec {
	return tools.Spec{Name: "observed_delay", PermissionMode: tools.PermissionReadonly}
}
func (tool observedDelayTool) Execute(ctx context.Context, execution tools.Execution) (domain.ToolResult, error) {
	if execution.Call.ID == "slow" {
		select {
		case <-tool.fastDone:
		case <-ctx.Done():
			return domain.ToolResult{}, ctx.Err()
		}
		time.Sleep(20 * time.Millisecond)
	} else {
		close(tool.fastDone)
	}
	return domain.ToolResult{ToolCallID: execution.Call.ID, Name: execution.Call.Name, Content: "ok"}, nil
}

func TestToolObservationUsesRealCompletionWithoutChangingPersistenceOrder(t *testing.T) {
	observer := newRuntimeObserver(t)
	memory := store.NewMemoryStore()
	conversation, message := seedConversation(t, t.Context(), memory)
	calls := []domain.ToolCall{{ID: "slow", Name: "observed_delay"}, {ID: "fast", Name: "observed_delay"}}
	client := &scriptedClient{streams: [][]llm.Chunk{
		{{Type: llm.ChunkToolCall, ToolCall: &calls[0]}, {Type: llm.ChunkToolCall, ToolCall: &calls[1]}, {Type: llm.ChunkDone}},
		{{Type: llm.ChunkText, Text: "done"}, {Type: llm.ChunkDone}},
	}}
	runtime := &Runtime{Observer: observer, Store: memory, Events: events.NewMemoryBus(), LLM: client, Tools: tools.NewStaticRegistry(observedDelayTool{fastDone: make(chan struct{})})}
	run, err := runtime.Run(t.Context(), RunInput{ConversationID: conversation.ID, MessageID: message.ID})
	if err != nil {
		t.Fatal(err)
	}
	if err := observer.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	page, err := observer.QueryTraces(t.Context(), observability.TraceFilter{RunID: string(run.ID)})
	if err != nil || len(page.Traces) != 1 {
		t.Fatalf("traces: %#v %v", page, err)
	}
	snapshot, err := observer.Snapshot(t.Context(), page.Traces[0].TraceID)
	if err != nil {
		t.Fatal(err)
	}
	ends := map[string]time.Time{}
	for _, span := range snapshot.Spans {
		if span.Kind == "tool" {
			id, _ := span.Attributes["nocode.tool_call_id"].(string)
			if span.EndTime != nil {
				ends[id] = *span.EndTime
			}
			if len(span.Links) != 1 {
				t.Fatalf("tool missing model link: %#v", span)
			}
		}
	}
	if len(ends) != 2 || !ends["fast"].Before(ends["slow"]) {
		t.Fatalf("real completion order missing: %#v", ends)
	}
	messages, err := memory.ListMessages(t.Context(), conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	var persisted []domain.ID
	for _, item := range messages {
		if item.ToolResult != nil {
			persisted = append(persisted, item.ToolResult.ToolCallID)
		}
	}
	if len(persisted) != 2 || persisted[0] != "slow" || persisted[1] != "fast" {
		t.Fatalf("business persistence changed: %#v", persisted)
	}
}

type observedResourceTool struct{ attempts int }

func (*observedResourceTool) Spec() tools.Spec {
	return tools.Spec{Name: "observed_resource", PermissionMode: tools.PermissionReadonly}
}
func (tool *observedResourceTool) Execute(_ context.Context, execution tools.Execution) (domain.ToolResult, error) {
	tool.attempts++
	if len(execution.PermissionGrants) == 0 {
		return domain.ToolResult{}, &tools.PermissionRequiredError{Resources: []domain.PermissionResource{{Kind: domain.PermissionResourceNetwork, Domain: "example.com"}}}
	}
	return domain.ToolResult{ToolCallID: execution.Call.ID, Name: execution.Call.Name, Content: "ok"}, nil
}

func TestPermissionObservationSeparatesLogicalCallAndExecutionAttempts(t *testing.T) {
	observer := newRuntimeObserver(t)
	memory := store.NewMemoryStore()
	conversation, message := seedConversation(t, t.Context(), memory)
	call := domain.ToolCall{ID: "resource", Name: "observed_resource"}
	client := &scriptedClient{streams: [][]llm.Chunk{
		{{Type: llm.ChunkToolCall, ToolCall: &call}, {Type: llm.ChunkDone}},
		{{Type: llm.ChunkText, Text: "done"}, {Type: llm.ChunkDone}},
	}}
	tool := &observedResourceTool{}
	runtime := &Runtime{Observer: observer, Store: memory, Events: events.NewMemoryBus(), LLM: client, Tools: tools.NewStaticRegistry(tool), Permissions: permissions.AllowAll{}}
	run, err := runtime.Run(t.Context(), RunInput{ConversationID: conversation.ID, MessageID: message.ID, ToolPermissionMode: ToolPermissionDefault})
	if err != nil {
		t.Fatal(err)
	}
	if tool.attempts != 2 {
		t.Fatalf("actual attempts = %d", tool.attempts)
	}
	if err := observer.Flush(t.Context()); err != nil {
		t.Fatal(err)
	}
	page, err := observer.QueryTraces(t.Context(), observability.TraceFilter{RunID: string(run.ID)})
	if err != nil || len(page.Traces) != 1 {
		t.Fatalf("traces: %#v %v", page, err)
	}
	snapshot, err := observer.Snapshot(t.Context(), page.Traces[0].TraceID)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, span := range snapshot.Spans {
		counts[span.Kind]++
		if span.Kind == "tool" && span.Status != "succeeded" {
			t.Fatalf("logical tool failed despite approved retry: %#v", span)
		}
	}
	if counts["tool"] != 1 || counts["tool_execute"] != 2 || counts["permission"] != 1 {
		t.Fatalf("incorrect execution boundaries: %#v", counts)
	}
}

func TestPermissionWaitDurationUsesUnion(t *testing.T) {
	tracker := &permissionWaitTracker{}
	ctx := context.WithValue(t.Context(), permissionWaitKey{}, tracker)
	endFirst := beginObservedPermissionWait(ctx)
	tracker.started = time.Now().Add(-20 * time.Millisecond)
	endSecond := beginObservedPermissionWait(ctx)
	endFirst()
	if tracker.active != 1 || tracker.elapsed != 0 {
		t.Fatal("嵌套等待不应提前累计")
	}
	endSecond()
	if value := tracker.milliseconds(); value < 20 || value >= 100 {
		t.Fatalf("union wait = %v ms", value)
	}
}
