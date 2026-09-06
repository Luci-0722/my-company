package observability

import (
	"context"
	"testing"

	"go.opentelemetry.io/otel/trace"
)

type panickingTracer struct{ trace.Tracer }

func (panickingTracer) Start(context.Context, string, ...trace.SpanStartOption) (context.Context, trace.Span) {
	panic("测试观测内部异常")
}

func TestObserverPanicDoesNotReplaceBusinessContext(t *testing.T) {
	s := newTestService(t)
	s.tracer = panickingTracer{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	observed, span := s.Start(ctx, "run.execute", Meta{Kind: "run"})
	if observed != ctx || span == nil {
		t.Fatal("观测异常不能改变业务 context")
	}
	span.SetAttributes(map[string]any{})
	span.Detail("tool.input", nil)
	span.Event("test", nil)
	span.End(Outcome{})
	if s.Status().DroppedRecords != 1 {
		t.Fatal("观测异常需要暴露丢数")
	}
}

func TestTraceLinksAreUniqueAndValid(t *testing.T) {
	s := newTestService(t)
	parentCtx, parent := s.Start(context.Background(), "http.request", Meta{Kind: "http"})
	link := Link{TraceID: parent.record.TraceID, SpanID: parent.record.SpanID}
	ctx := WithOrigin(parentCtx, Traceparent(parentCtx))
	_, run := s.Start(ctx, "run.execute", Meta{Kind: "run", Root: true, Links: []Link{link, link, {TraceID: "invalid", SpanID: "invalid"}}})
	if len(run.record.Links) != 1 || run.record.Links[0] != link || run.record.TraceID == parent.record.TraceID {
		t.Fatalf("links=%v", run.record.Links)
	}
	run.End(Outcome{})
	parent.End(Outcome{})
}
