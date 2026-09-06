package observability

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func quotaTestService(t *testing.T) *Service {
	t.Helper()
	config := DefaultConfig(filepath.Join(t.TempDir(), "observability.db"))
	config.MaxStorageMiB = 1
	s, err := NewService(config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func seedLargeDetail(t *testing.T, s *Service, traceID, spanID string) {
	t.Helper()
	_, err := s.db.Exec("INSERT INTO obs_details VALUES(?,?,?,?,?)", traceID, spanID, "fixture", time.Now().Add(24*time.Hour).UnixNano(), strings.Repeat("x", 2<<20))
	if err != nil {
		t.Fatal(err)
	}
}

func TestStorageQuotaPreservesActiveTraceAndFailsOpen(t *testing.T) {
	s := quotaTestService(t)
	_, span := s.Start(context.Background(), "run.execute", Meta{Kind: "run", Root: true})
	flushTest(t, s)
	page, err := s.QueryTraces(context.Background(), TraceFilter{})
	if err != nil || len(page.Traces) != 1 {
		t.Fatalf("page=%+v err=%v", page, err)
	}
	traceID := page.Traces[0].TraceID
	seedLargeDetail(t, s, traceID, page.Traces[0].RootSpanID)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := s.ensureStorageCapacity(ctx, 8192); !errors.Is(err, errStorageCapacity) {
		t.Fatalf("活动任务不能被配额清理，err=%v", err)
	}
	span.Event("task.progress", nil)
	flushTest(t, s)
	snapshot, err := s.Snapshot(context.Background(), traceID)
	if err != nil || snapshot.Trace.Status != "running" || snapshot.Trace.Coverage != "partial" {
		t.Fatalf("活动轨迹应保留并标记缺口，snapshot=%+v err=%v", snapshot, err)
	}
	status := s.Status()
	if status.DroppedRecords == 0 || status.WriteFailures == 0 || !strings.Contains(status.LastError, "空间已达上限") {
		t.Fatalf("容量警告不可见：%+v", status)
	}
}

func TestStorageQuotaPrunesTerminalDetailBeforeTrace(t *testing.T) {
	s := quotaTestService(t)
	_, span := s.Start(context.Background(), "run.execute", Meta{Kind: "run", Root: true})
	span.End(Outcome{Status: "succeeded"})
	flushTest(t, s)
	page, err := s.QueryTraces(context.Background(), TraceFilter{})
	if err != nil || len(page.Traces) != 1 {
		t.Fatalf("page=%+v err=%v", page, err)
	}
	trace := page.Traces[0]
	seedLargeDetail(t, s, trace.TraceID, trace.RootSpanID)
	if err := s.ensureStorageCapacity(context.Background(), 8192); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Snapshot(context.Background(), trace.TraceID); err != nil {
		t.Fatalf("应先清理详情而非摘要：%v", err)
	}
	var details int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM obs_details WHERE trace_id=?", trace.TraceID).Scan(&details); err != nil || details != 0 {
		t.Fatalf("details=%d err=%v", details, err)
	}
	used, err := logicalStorageBytes(context.Background(), s.db)
	if err != nil || used > 1<<20 {
		t.Fatalf("used=%d err=%v", used, err)
	}
}

func TestRetentionWindowsKeepActiveTraceAndAnonymousHistory(t *testing.T) {
	s := newTestService(t)
	ctx := context.Background()
	_, active := s.Start(ctx, "run.execute", Meta{Kind: "run", Root: true})
	_, terminal := s.Start(ctx, "run.execute", Meta{Kind: "run", Root: true})
	terminal.End(Outcome{Status: "succeeded"})
	flushTest(t, s)
	_ = active
	old := time.Now().AddDate(0, 0, -31)
	if _, err := s.db.Exec("UPDATE obs_traces SET start_ns=?", old.UnixNano()); err != nil {
		t.Fatal(err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, days := range []int{-60, -91} {
		if err := s.addMetric(ctx, tx, measurement{"nocode.fixture", "{call}", map[string]string{}, 1, false, time.Now().AddDate(0, 0, days)}); err != nil {
			tx.Rollback()
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := s.cleanup(); err != nil {
		t.Fatal(err)
	}
	var running, ended, metrics int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM obs_traces WHERE status='running'").Scan(&running); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow("SELECT COUNT(*) FROM obs_traces WHERE status!='running'").Scan(&ended); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow("SELECT COUNT(*) FROM obs_metric_buckets WHERE name='nocode.fixture'").Scan(&metrics); err != nil {
		t.Fatal(err)
	}
	if running != 1 || ended != 0 || metrics != 1 {
		t.Fatalf("running=%d ended=%d anonymousBuckets=%d", running, ended, metrics)
	}
}

func TestRootEndPreservesDiscoveredModel(t *testing.T) {
	s := newTestService(t)
	ctx, root := s.Start(context.Background(), "run.execute", Meta{Kind: "run", Root: true})
	_, model := s.Start(ctx, "gen_ai.request", Meta{Kind: "model", Attributes: map[string]any{"gen_ai.request.model": "fixture-model"}})
	model.End(Outcome{Status: "succeeded"})
	root.End(Outcome{Status: "succeeded"})
	flushTest(t, s)
	page, err := s.QueryTraces(context.Background(), TraceFilter{Model: "fixture-model"})
	if err != nil || len(page.Traces) != 1 || page.Traces[0].Attributes["gen_ai.request.model"] != "fixture-model" {
		t.Fatalf("模型筛选与摘要必须一致，page=%+v err=%v", page, err)
	}
}

func TestExpiredOrphanGapsAreBoundedWithoutErasingExistingTrace(t *testing.T) {
	s := newTestService(t)
	_, span := s.Start(context.Background(), "run.execute", Meta{Kind: "run", Root: true})
	span.End(Outcome{Status: "succeeded"})
	flushTest(t, s)
	page, err := s.QueryTraces(context.Background(), TraceFilter{})
	if err != nil || len(page.Traces) != 1 {
		t.Fatal(page, err)
	}
	old := time.Now().AddDate(0, 0, -31).UnixNano()
	for key, value := range map[string]string{
		"gap:orphan":                    strconv.FormatInt(old, 10),
		"gap:" + page.Traces[0].TraceID: strconv.FormatInt(old, 10),
		"gap-range:old":                 "[" + strconv.FormatInt(old-1000, 10) + "," + strconv.FormatInt(old, 10) + "]",
	} {
		if _, err := s.db.Exec("INSERT INTO obs_metadata VALUES(?,?)", key, value); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.cleanup(); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM obs_metadata WHERE key LIKE 'gap%'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("应只保留现存轨迹的缺口，count=%d err=%v", count, err)
	}
	snapshot, err := s.Snapshot(context.Background(), page.Traces[0].TraceID)
	if err != nil || snapshot.Trace.Coverage != "partial" {
		t.Fatalf("现存轨迹缺口被错误清理：%+v %v", snapshot, err)
	}
}

func TestStorageWorkerContinuesAfterDiagnosticPanic(t *testing.T) {
	s := newTestService(t)
	s.SetScopeChecker(func(context.Context, []Scope) (map[string]bool, error) { panic("fixture") })
	_, broken := s.Start(context.Background(), "run.execute", Meta{Kind: "run", RunID: "r", Root: true})
	broken.End(Outcome{Status: "succeeded"})
	flushTest(t, s)
	if s.Status().DroppedRecords == 0 {
		t.Fatal("诊断异常必须计入丢失计数")
	}
	_, next := s.Start(context.Background(), "run.execute", Meta{Kind: "run", Root: true})
	next.End(Outcome{Status: "succeeded"})
	flushTest(t, s)
	page, err := s.QueryTraces(context.Background(), TraceFilter{})
	if err != nil || len(page.Traces) != 1 {
		t.Fatalf("诊断后台循环没有从异常中恢复：%+v %v", page, err)
	}
}
