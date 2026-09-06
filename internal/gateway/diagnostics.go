package gateway

import (
	"context"

	"nocode_go/internal/domain"
	"nocode_go/internal/observability"
)

type diagnosticsContextKey struct{}

// WithDiagnostics 仅为本次提交冻结采集级别，不改变会话或后续运行的默认值。
func WithDiagnostics(ctx context.Context, diagnostics domain.Diagnostics) context.Context {
	if diagnostics.Capture != domain.DiagnosticCaptureDetail {
		diagnostics.Capture = domain.DiagnosticCaptureSummary
	}
	return context.WithValue(ctx, diagnosticsContextKey{}, diagnostics)
}

func diagnosticsFromContext(ctx context.Context) domain.Diagnostics {
	if diagnostics, ok := ctx.Value(diagnosticsContextKey{}).(domain.Diagnostics); ok {
		return diagnostics
	}
	return domain.Diagnostics{Capture: domain.DiagnosticCaptureSummary}
}

func traceOriginFromContext(ctx context.Context) domain.TraceOrigin {
	return domain.TraceOrigin{Traceparent: observability.Traceparent(ctx)}
}

func diagnosticsInboxMetadata(ctx context.Context, metadata map[string]any) map[string]any {
	result := make(map[string]any, len(metadata)+2)
	for key, value := range metadata {
		result[key] = value
	}
	result["traceparent"] = observability.Traceparent(ctx)
	result["diagnostics_capture"] = diagnosticsFromContext(ctx).Capture
	return result
}

func inboxDiagnosticsContext(ctx context.Context, batch domain.AgentInboxBatch) context.Context {
	if len(batch.Entries) == 0 {
		return ctx
	}
	metadata := batch.Entries[0].Metadata
	ctx = observability.ContextWithTraceparent(ctx, inboxMetadataString(metadata, "traceparent"))
	return WithDiagnostics(ctx, domain.Diagnostics{Capture: inboxMetadataString(metadata, "diagnostics_capture")})
}
