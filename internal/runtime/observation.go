package runtime

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/observability"
	"nocode_go/internal/tools"
)

type modelOriginKey struct{}
type permissionWaitKey struct{}

// 审批总等待使用区间并集，不把并行工具的等待相加。
type permissionWaitTracker struct {
	mu      sync.Mutex
	active  int
	started time.Time
	elapsed time.Duration
}

func beginObservedPermissionWait(ctx context.Context) func() {
	tracker, _ := ctx.Value(permissionWaitKey{}).(*permissionWaitTracker)
	if tracker == nil {
		return func() {}
	}
	tracker.mu.Lock()
	if tracker.active == 0 {
		tracker.started = time.Now()
	}
	tracker.active++
	tracker.mu.Unlock()
	return func() {
		tracker.mu.Lock()
		defer tracker.mu.Unlock()
		tracker.active--
		if tracker.active == 0 {
			tracker.elapsed += time.Since(tracker.started)
		}
	}
}

func (tracker *permissionWaitTracker) milliseconds() float64 {
	tracker.mu.Lock()
	defer tracker.mu.Unlock()
	elapsed := tracker.elapsed
	if tracker.active > 0 {
		elapsed += time.Since(tracker.started)
	}
	return float64(elapsed.Microseconds()) / 1000
}

func withModelOrigin(ctx context.Context, traceparent string) context.Context {
	return context.WithValue(ctx, modelOriginKey{}, traceparent)
}

func modelOriginLinks(ctx context.Context) []observability.Link {
	origin, _ := ctx.Value(modelOriginKey{}).(string)
	fields := strings.Split(origin, "-")
	if len(fields) != 4 || len(fields[1]) != 32 || len(fields[2]) != 16 {
		return nil
	}
	return []observability.Link{{TraceID: fields[1], SpanID: fields[2]}}
}

// 错误标签只表达稳定分类，不保存原始错误、命令或工作区路径。
func observedOutcome(err error) observability.Outcome {
	if err == nil {
		return observability.Outcome{Status: "succeeded"}
	}
	outcome := observability.Outcome{Status: "failed", ErrorType: "internal"}
	if errors.Is(err, context.Canceled) {
		outcome.Status, outcome.ErrorType = "cancelled", "cancelled"
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, errModelStreamIdleTimeout) {
		outcome.Status, outcome.ErrorType = "cancelled", "timeout"
	}
	return outcome
}

func observedToolOutcome(ctx context.Context, result domain.ToolResult, err error) observability.Outcome {
	if ctx.Err() != nil {
		return observedOutcome(ctx.Err())
	}
	if _, _, required := tools.RequiredPermissions(err); required {
		return observability.Outcome{Status: "failed", ErrorType: "permission_denied"}
	}
	if err != nil {
		return observedOutcome(err)
	}
	if result.IsError {
		return observability.Outcome{Status: "failed", ErrorType: "tool"}
	}
	return observability.Outcome{Status: "succeeded"}
}

func (r *Runtime) executeObservedTool(ctx context.Context, tool tools.Tool, execution tools.Execution, attempt int) (result domain.ToolResult, returnErr error) {
	ctx, span := r.Observer.Start(ctx, "tool.execute", observability.Meta{Kind: "tool_execute", Attributes: map[string]any{
		"nocode.tool_name": execution.Call.Name, "nocode.tool_call_id": string(execution.Call.ID), "nocode.execution_attempt": attempt,
	}})
	defer func() {
		if _, _, required := tools.RequiredPermissions(returnErr); required {
			span.SetAttributes(map[string]any{"nocode.permission_required": true})
		}
		span.End(observedToolOutcome(ctx, result, returnErr))
	}()
	return tool.Execute(ctx, execution)
}

func internalPurpose(value string) string {
	switch value {
	case "longmemory.phase2", "longmemory_phase2", "longmemory-phase2", "memory_consolidation":
		return "memory_consolidation"
	case "self_review", "self-review":
		return "self_review"
	default:
		return "internal_agent"
	}
}
