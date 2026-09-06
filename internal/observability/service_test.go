package observability

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func newTestService(t *testing.T) *Service {
	t.Helper()
	s, err := NewService(DefaultConfig(filepath.Join(t.TempDir(), "observability.db")))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}
func flushTest(t *testing.T, s *Service) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := s.Flush(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestLifecycleOnceUsageAndMetrics(t *testing.T) {
	s := newTestService(t)
	ctx, root := s.Start(context.Background(), "run.execute", Meta{Kind: "run", Purpose: "chat", Root: true})
	_, model := s.Start(ctx, "gen_ai.request", Meta{Kind: "model", Attributes: map[string]any{"gen_ai.provider.name": "test", "gen_ai.request.model": "fixture"}})
	input, output, cache := int64(10), int64(4), int64(2)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			model.End(Outcome{Status: "succeeded", Usage: &Usage{InputTokens: &input, OutputTokens: &output, CacheReadTokens: &cache}})
		})
	}
	wg.Wait()
	root.End(Outcome{Status: "succeeded"})
	flushTest(t, s)
	page, err := s.QueryTraces(context.Background(), TraceFilter{})
	if err != nil || len(page.Traces) != 1 {
		t.Fatalf("traces=%+v err=%v", page, err)
	}
	snapshot, err := s.Snapshot(context.Background(), page.Traces[0].TraceID)
	if err != nil || len(snapshot.Spans) != 2 {
		t.Fatalf("snapshot=%+v err=%v", snapshot, err)
	}
	if snapshot.Trace.Status != "succeeded" || snapshot.Trace.Coverage != "complete" {
		t.Fatalf("trace=%+v", snapshot.Trace)
	}
	if snapshot.Spans[1].ParentSpanID != snapshot.Spans[0].SpanID {
		t.Fatal("模型没有关联运行")
	}
	metrics, err := s.Metrics(context.Background(), MetricFilter{})
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]float64{}
	for _, series := range metrics.Series {
		for _, point := range series.Points {
			values[series.Name] += point.Sum
		}
	}
	if values["nocode.llm.calls"] != 1 || values["nocode.llm.tokens.input"] != 10 || values["nocode.llm.tokens.output"] != 4 || values["nocode.llm.tokens.cache_read"] != 2 {
		t.Fatalf("metrics=%v", values)
	}
}

func TestCommittedFactIdempotencyAndConflict(t *testing.T) {
	s := newTestService(t)
	now := time.Now().UTC()
	duration := 10.0
	f := Fact{FactID: "stable-fact", TraceID: "trace", SpanID: "span", Type: "span.ended", OccurredAt: now, Span: &SpanRecord{TraceID: "trace", SpanID: "span", Name: "gen_ai.request", Kind: "model", Purpose: "chat", Status: "succeeded", Coverage: "complete", StartTime: now.Add(-10 * time.Millisecond), EndTime: &now, DurationMS: &duration, Attributes: map[string]any{}}}
	item := writeItem{fact: &f}
	for range 3 {
		if err := s.commitBatch([]writeItem{item}); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := s.db.QueryRow("SELECT count FROM obs_metric_buckets WHERE name='nocode.llm.calls'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("count=%d err=%v", count, err)
	}
	f.Span.Status = "failed"
	if err := s.commitBatch([]writeItem{item}); err == nil {
		t.Fatal("冲突事实不能被接受")
	}
	snapshot, err := s.Snapshot(context.Background(), "trace")
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Trace.Coverage != "partial" {
		t.Fatal("丢失start必须显示不完整")
	}
}

func TestDetailsRedactedAndNotInJournal(t *testing.T) {
	s := newTestService(t)
	_, span := s.Start(WithCapture(context.Background(), "detail"), "tool.call", Meta{Kind: "tool", Purpose: "chat"})
	span.Detail("tool.input", map[string]any{"authorization": "Bearer SECRET_VALUE", "nested": map[string]any{"api_key": "DO_NOT_STORE"}, "text": "password=hunter2 /Users/alice/private/project.txt /tmp/PRIVATE_FILE /etc/PRIVATE_CONFIG C:\\work\\PRIVATE_WINDOWS https://USERINFO:PRIVATE_URL@localhost/test?q=PRIVATE_QUERY", "reasoning_content": "PRIVATE_THINKING", "bytes": []byte("binary")})
	span.End(Outcome{Status: "succeeded"})
	flushTest(t, s)
	page, _ := s.QueryTraces(context.Background(), TraceFilter{})
	snap, _ := s.Snapshot(context.Background(), page.Traces[0].TraceID)
	detail, err := s.SpanDetail(context.Background(), snap.Trace.TraceID, snap.Spans[0].SpanID)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(detail)
	for _, secret := range []string{"SECRET_VALUE", "DO_NOT_STORE", "hunter2", "alice", "PRIVATE_FILE", "PRIVATE_CONFIG", "PRIVATE_WINDOWS", "PRIVATE_URL", "PRIVATE_QUERY", "USERINFO", "PRIVATE_THINKING", "binary"} {
		if strings.Contains(string(data), secret) {
			t.Fatalf("泄漏 %s: %s", secret, data)
		}
	}
	if len(detail.Details) != 1 {
		t.Fatalf("detail=%+v", detail)
	}
	var journal string
	if err := s.db.QueryRow("SELECT group_concat(value_json) FROM obs_facts").Scan(&journal); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(journal, "tool.input") || strings.Contains(journal, "nested") {
		t.Fatal("正文不得进入长期journal")
	}
	_, summary := s.Start(context.Background(), "tool.call", Meta{Kind: "tool"})
	summary.Detail("input", "never-store-summary-content")
	summary.End(Outcome{})
	flushTest(t, s)
	var count int
	s.db.QueryRow("SELECT COUNT(*) FROM obs_details").Scan(&count)
	if count != 1 {
		t.Fatalf("默认采集正文 count=%d", count)
	}
}

func TestScopeDeletionAndLateFactsCannotResurrect(t *testing.T) {
	s := newTestService(t)
	var exists atomic.Bool
	exists.Store(true)
	s.SetScopeChecker(func(ctx context.Context, scopes []Scope) (map[string]bool, error) {
		result := map[string]bool{}
		for _, scope := range scopes {
			result[scope.Key()] = exists.Load()
		}
		return result, nil
	})
	ctx, root := s.Start(context.Background(), "run.execute", Meta{Kind: "run", RunID: "r", ConversationID: "c", Capture: "detail"})
	_, tool := s.Start(ctx, "tool.call", Meta{Kind: "tool"})
	tool.Detail("input", "local-detail")
	tool.End(Outcome{})
	root.End(Outcome{})
	flushTest(t, s)
	page, _ := s.QueryTraces(context.Background(), TraceFilter{})
	if len(page.Traces) != 1 {
		t.Fatalf("page=%+v", page)
	}
	exists.Store(false)
	if _, err := s.Snapshot(context.Background(), page.Traces[0].TraceID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("删除后仍可见 %v", err)
	}
	if err := s.PurgeScope(context.Background(), Scope{ConversationID: "c"}); err != nil {
		t.Fatal(err)
	}
	_, late := s.Start(ctx, "tool.call", Meta{Kind: "tool"})
	late.End(Outcome{})
	flushTest(t, s)
	var count int
	s.db.QueryRow("SELECT COUNT(*) FROM obs_traces").Scan(&count)
	if count != 0 {
		t.Fatal("迟到记录复活")
	}
	s.db.QueryRow("SELECT COUNT(*) FROM obs_details").Scan(&count)
	if count != 0 {
		t.Fatal("正文没有清理")
	}
	s.db.QueryRow("SELECT COUNT(*) FROM obs_metric_buckets").Scan(&count)
	if count == 0 {
		t.Fatal("匿名指标应保留")
	}
}

func TestRecoveryDoesNotInventEndOrExport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "observability.db")
	s, err := NewService(DefaultConfig(path))
	if err != nil {
		t.Fatal(err)
	}
	_, span := s.Start(context.Background(), "tool.call", Meta{Kind: "tool"})
	_ = span
	flushTest(t, s)
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = NewService(DefaultConfig(path))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	page, _ := s.QueryTraces(context.Background(), TraceFilter{})
	if len(page.Traces) != 1 {
		t.Fatal(page)
	}
	r := page.Traces[0]
	if r.Status != "interrupted" || r.Coverage != "partial" || r.EndTime != nil || r.DurationMS != nil {
		t.Fatalf("恢复伪造终态 %+v", r)
	}
}

func TestVisibilityFailureIsClosedAndRecordingFailsOpen(t *testing.T) {
	s := newTestService(t)
	s.SetScopeChecker(func(context.Context, []Scope) (map[string]bool, error) { return nil, errors.New("unavailable") })
	_, span := s.Start(context.Background(), "run.execute", Meta{Kind: "run", RunID: "r"})
	span.End(Outcome{Status: "succeeded"})
	flushTest(t, s)
	if s.Status().WriteFailures == 0 || s.Status().DroppedRecords == 0 {
		t.Fatal("缺失未被记录")
	}
	// 即便没有业务作用域检查器，采集入口也不返回业务错误。
	var nilService *Service
	_, noOp := nilService.Start(context.Background(), "anything", Meta{})
	noOp.End(Outcome{})
	noOp.Detail("input", nil)
}

func TestQueueSaturationIsBounded(t *testing.T) {
	s := newTestService(t)
	s.config.QueueBytes = 1
	for range 100 {
		_, span := s.Start(context.Background(), "tool.call", Meta{Kind: "tool"})
		span.End(Outcome{})
	}
	if s.queuedBytes.Load() != 0 || s.dropped.Load() != 200 {
		t.Fatalf("bytes=%d dropped=%d", s.queuedBytes.Load(), s.dropped.Load())
	}
}

func TestCursorAndDetailsExpiry(t *testing.T) {
	s := newTestService(t)
	_, span := s.Start(context.Background(), "run.execute", Meta{Kind: "run", Capture: "detail"})
	span.Detail("input", "hello")
	span.End(Outcome{})
	flushTest(t, s)
	page, _ := s.QueryTraces(context.Background(), TraceFilter{})
	snapshot, _ := s.Snapshot(context.Background(), page.Traces[0].TraceID)
	events, err := s.Events(context.Background(), snapshot.Trace.TraceID, 0, 1)
	if err != nil || len(events.Events) != 1 || !events.HasMore {
		t.Fatalf("events=%+v err=%v", events, err)
	}
	more, err := s.Events(context.Background(), snapshot.Trace.TraceID, events.LastSequence, 100)
	if err != nil || len(more.Events) != 1 {
		t.Fatalf("more=%+v err=%v", more, err)
	}
	if more.LastSequence != snapshot.LastSequence {
		t.Fatal("快照不是已提交水位")
	}
	if _, err := s.db.Exec("UPDATE obs_details SET expires_ns=?", time.Now().Add(-time.Hour).UnixNano()); err != nil {
		t.Fatal(err)
	}
	if err = s.cleanup(); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = s.db.QueryRow("SELECT COUNT(*) FROM obs_details").Scan(&count); err != nil || count != 0 {
		t.Fatalf("details count=%d err=%v", count, err)
	}
}

func TestHistogramMergeUsesBucketsNotMeanPercentiles(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []float64{.1, .2, 5, 10} {
		if err = s.addMetric(ctx, tx, measurement{"nocode.llm.duration", "s", map[string]string{"model": "a"}, value, true, time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	result, err := s.Metrics(ctx, MetricFilter{})
	if err != nil || len(result.Series) != 1 {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	p := result.Series[0].Points[0]
	if p.Count != 4 || p.P95 == nil || *p.P95 < 5 {
		t.Fatalf("point=%+v", p)
	}
}

func TestTransactionFailureDoesNotPartiallyCount(t *testing.T) {
	s := newTestService(t)
	if _, err := s.db.Exec("CREATE TRIGGER reject_metrics BEFORE INSERT ON obs_metric_buckets BEGIN SELECT RAISE(ABORT,'test'); END"); err != nil {
		t.Fatal(err)
	}
	_, span := s.Start(context.Background(), "gen_ai.request", Meta{Kind: "model"})
	span.End(Outcome{})
	flushTest(t, s)
	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM obs_facts").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("事务未回滚 %d", count)
	}
}
