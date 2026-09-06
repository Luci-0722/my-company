package observability

import (
	"context"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

type contextKey uint8

const (
	metaKey contextKey = iota
	originKey
)

func metaFromContext(ctx context.Context) Meta { m, _ := ctx.Value(metaKey).(Meta); return m }
func WithPurpose(ctx context.Context, purpose string) context.Context {
	m := metaFromContext(ctx)
	m.Purpose = purpose
	return context.WithValue(ctx, metaKey, m)
}
func WithCapture(ctx context.Context, capture string) context.Context {
	m := metaFromContext(ctx)
	m.Capture = capture
	return context.WithValue(ctx, metaKey, m)
}
func PurposeFromContext(ctx context.Context) string { return metaFromContext(ctx).Purpose }
func CaptureFromContext(ctx context.Context) string { return metaFromContext(ctx).Capture }
func WithOrigin(ctx context.Context, origin string) context.Context {
	return context.WithValue(ctx, originKey, origin)
}
func OriginFromContext(ctx context.Context) string {
	value, _ := ctx.Value(originKey).(string)
	return value
}

// Traceparent 只提取 W3C 追踪标识，不传递 baggage 或用户属性。
func Traceparent(ctx context.Context) string {
	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)
	return carrier.Get("traceparent")
}
func ContextWithTraceparent(ctx context.Context, value string) context.Context {
	if len(value) > 256 {
		return ctx
	}
	extracted := propagation.TraceContext{}.Extract(ctx, propagation.MapCarrier{"traceparent": value})
	if !trace.SpanContextFromContext(extracted).IsValid() {
		return ctx
	}
	return WithOrigin(extracted, value)
}

func inheritMeta(parent, child Meta) Meta {
	if child.Kind == "" {
		child.Kind = parent.Kind
	}
	if child.Purpose == "" {
		child.Purpose = parent.Purpose
	}
	if child.Capture == "" {
		child.Capture = parent.Capture
	}
	if child.RunID == "" {
		child.RunID = parent.RunID
	}
	if child.TurnID == "" {
		child.TurnID = parent.TurnID
	}
	if child.ConversationID == "" {
		child.ConversationID = parent.ConversationID
	}
	if child.AgentID == "" {
		child.AgentID = parent.AgentID
	}
	if child.JobID == "" {
		child.JobID = parent.JobID
	}
	if child.Kind == "" {
		child.Kind = "job"
	}
	if child.Purpose == "" {
		child.Purpose = "other"
	}
	if child.Capture != "detail" {
		child.Capture = "summary"
	}
	return child
}
