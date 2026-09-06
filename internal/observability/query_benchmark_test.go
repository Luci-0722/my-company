package observability

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

const (
	scaleTraceCount = 10_000
	scaleSpanCount  = 100_000
	scaleMetricDays = 90
	scaleModels     = 4
	scalePageSize   = 100
)

// BenchmarkObservabilityScale 只由显式 -bench 运行，普通 go test 不构造规模数据。
// 固定复现命令：
// go test ./internal/observability -run '^$' -bench '^BenchmarkObservabilityScale$' -benchtime=20x -count=1 -cpu=1 -benchmem
//
// 数据只含合成投影：1 万条 Trace、10 万条 Span，以及 90 天每 5 分钟一次活跃的
// 分钟桶（4 个模型、3 个指标，共 311040 行）。不写事件正文、业务库或远程服务。
// 单条大 Trace 有 1000 个 Span，其余为 9009 条各 10 个和 990 条各 9 个。
// 建库、事务种数、种数校验、连接打开/关闭和预热均不计入查询时间；
// 每次查询附带轻量结果校验，其耗时计入，保证性能结果不以漏查数据为代价。
// Reopened 是 SQLite 连接/页缓存重新打开，不驱逐操作系统缓存，不能称为冷磁盘测试；
// Warm 是同一连接池预热后的串行查询。不覆盖并发写入、HTTP/SSE、权限业务库查验或启动恢复。
// p95-ms 是本轮查询耗时的样本百分位；建议固定 20x，不能据此推断生产并发尾延迟。
func BenchmarkObservabilityScale(b *testing.B) {
	fixture := seedObservabilityScale(b)
	operations := []struct {
		name string
		call func(*Service) error
	}{
		{"TraceFirstPage", func(s *Service) error {
			page, err := s.QueryTraces(context.Background(), TraceFilter{Kind: "execution", Limit: scalePageSize})
			if err == nil && (len(page.Traces) != scalePageSize || page.NextCursor == "" || page.Traces[0].TraceID != scaleTraceID(scaleTraceCount-1)) {
				err = fmt.Errorf("Trace 首屏内容不符：%d 条", len(page.Traces))
			}
			return err
		}},
		{"TraceKeysetNextPage", func(s *Service) error {
			page, err := s.QueryTraces(context.Background(), TraceFilter{Kind: "execution", Cursor: fixture.traceCursor, Limit: scalePageSize})
			if err == nil && (len(page.Traces) != scalePageSize || page.NextCursor == "" || page.Traces[0].TraceID != scaleTraceID(scaleTraceCount-scalePageSize-1)) {
				err = fmt.Errorf("Trace 次屏内容不符：%d 条", len(page.Traces))
			}
			return err
		}},
		{"TraceSnapshot100Of1000Spans", func(s *Service) error {
			page, err := s.Snapshot(context.Background(), scaleTraceID(0))
			if err == nil && (page.Trace.TraceID != scaleTraceID(0) || len(page.Spans) != scalePageSize || page.NextCursor == "" || page.LastSequence != 2000) {
				err = fmt.Errorf("Trace 快照内容不符：%d 个 Span", len(page.Spans))
			}
			return err
		}},
		{"SpanFirstPage", func(s *Service) error {
			page, err := s.QuerySpans(context.Background(), scaleTraceID(0), "", scalePageSize)
			if err == nil && (len(page.Spans) != scalePageSize || page.NextCursor == "" || page.Spans[0].SpanID != scaleSpanID(0)) {
				err = fmt.Errorf("Span 首屏内容不符：%d 条", len(page.Spans))
			}
			return err
		}},
		{"SpanKeysetNextPage", func(s *Service) error {
			page, err := s.QuerySpans(context.Background(), scaleTraceID(0), fixture.spanCursor, scalePageSize)
			if err == nil && (len(page.Spans) != scalePageSize || page.NextCursor == "" || page.Spans[0].SpanID != scaleSpanID(scalePageSize)) {
				err = fmt.Errorf("Span 次屏内容不符：%d 条", len(page.Spans))
			}
			return err
		}},
		{"Metrics24HoursByModel", func(s *Service) error {
			return scaleQueryMetrics(s, fixture.to, 1)
		}},
		{"Metrics90DaysByModel", func(s *Service) error {
			return scaleQueryMetrics(s, fixture.to, scaleMetricDays)
		}},
	}
	for _, mode := range []string{"Reopened", "Warm"} {
		b.Run(mode, func(b *testing.B) {
			for _, operation := range operations {
				b.Run(operation.name, func(b *testing.B) {
					benchmarkScaleOperation(b, fixture.path, mode == "Reopened", operation.call)
				})
			}
		})
	}
}

type observabilityScaleFixture struct {
	path                    string
	to                      time.Time
	traceCursor, spanCursor string
}

func scaleTraceID(index int) string { return fmt.Sprintf("%032x", index+1) }
func scaleSpanID(index int) string  { return fmt.Sprintf("%016x", index+1) }

func scaleJSON(b *testing.B, value any) string {
	b.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		b.Fatal(err)
	}
	return string(raw)
}

// 只初始化真实 schema，不启动采集器/维护线程，避免保留期清理固定日期的合成数据。
func openObservabilityScale(b *testing.B, path string) *Service {
	b.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		b.Fatal(err)
	}
	db.SetMaxOpenConns(3)
	if _, err = db.Exec("PRAGMA busy_timeout=1000; PRAGMA synchronous=NORMAL"); err != nil {
		db.Close()
		b.Fatal(err)
	}
	return &Service{db: db, config: DefaultConfig(path)}
}

func seedObservabilityScale(b *testing.B) observabilityScaleFixture {
	b.Helper()
	started := time.Now()
	fixture := observabilityScaleFixture{path: filepath.Join(b.TempDir(), "observability-scale.db"), to: time.Date(2026, 9, 6, 0, 0, 0, 0, time.UTC)}
	s := openObservabilityScale(b, fixture.path)
	defer s.db.Close()
	if err := s.initDB(); err != nil {
		b.Fatal(err)
	}
	tx, err := s.db.Begin()
	if err != nil {
		b.Fatal(err)
	}
	defer tx.Rollback()
	traces, err := tx.Prepare(`INSERT INTO obs_traces(trace_id,start_ns,status,purpose,kind,model,agent_id,run_id,turn_id,conversation_id,value_json) VALUES(?,?,?,?,?,?,?,?,?,?,?)`)
	if err != nil {
		b.Fatal(err)
	}
	defer traces.Close()
	spans, err := tx.Prepare(`INSERT INTO obs_spans(span_id,trace_id,start_ns,status,value_json) VALUES(?,?,?,?,?)`)
	if err != nil {
		b.Fatal(err)
	}
	defer spans.Close()
	spanIndex := 0
	for i := range scaleTraceCount {
		spanCount := 9
		if i == 0 {
			spanCount = 1000
		} else if i <= 9009 {
			spanCount = 10
		}
		start := fixture.to.Add(-30 * 24 * time.Hour).Add(time.Duration(i) * time.Minute)
		end := start.Add(10 * time.Second)
		duration := 10000.0
		model := fmt.Sprintf("fixture-model-%d", i%scaleModels)
		attrs := map[string]any{"gen_ai.provider.name": "fixture-provider", "gen_ai.request.model": model}
		rootID := scaleSpanID(spanIndex)
		r := TraceRecord{TraceID: scaleTraceID(i), RootSpanID: rootID, Name: "nocode.run", Kind: "run", Purpose: "chat", Status: "succeeded", Coverage: "complete", StartTime: start, EndTime: &end, DurationMS: &duration, Attributes: attrs, LastSequence: int64((spanIndex + spanCount) * 2)}
		// 空 Scope 是独立任务的合法作用域，故不伪造业务 ID 或绕过可见性判断。
		if _, err = traces.Exec(r.TraceID, start.UnixNano(), r.Status, r.Purpose, r.Kind, model, "", "", "", "", scaleJSON(b, r)); err != nil {
			b.Fatal(err)
		}
		for j := range spanCount {
			spanStart := start.Add(time.Duration(j) * time.Millisecond)
			spanEnd := spanStart.Add(25 * time.Millisecond)
			spanDuration := 25.0
			span := SpanRecord{TraceID: r.TraceID, SpanID: scaleSpanID(spanIndex), ParentSpanID: rootID, Name: "nocode.model", Kind: "model", Purpose: r.Purpose, Status: r.Status, Coverage: r.Coverage, StartTime: spanStart, EndTime: &spanEnd, DurationMS: &spanDuration, Attributes: attrs, LastSequence: int64((spanIndex + 1) * 2), Capture: "none"}
			if j == 0 {
				span.ParentSpanID, span.Name, span.Kind, span.EndTime, span.DurationMS = "", r.Name, r.Kind, r.EndTime, r.DurationMS
			}
			if _, err = spans.Exec(span.SpanID, span.TraceID, span.StartTime.UnixNano(), span.Status, scaleJSON(b, span)); err != nil {
				b.Fatal(err)
			}
			spanIndex++
		}
	}
	metrics, err := tx.Prepare(`INSERT INTO obs_metric_buckets(bucket_ns,name,unit,dimensions,count,sum,buckets) VALUES(?,?,?,?,?,?,?)`)
	if err != nil {
		b.Fatal(err)
	}
	defer metrics.Close()
	emptyBuckets := scaleJSON(b, make([]uint64, len(DurationBounds)+1))
	durationBuckets := make([]uint64, len(DurationBounds)+1)
	durationBuckets[sort.SearchFloat64s(DurationBounds, .25)] = 2
	instruments := []struct {
		name, unit, buckets string
		sum                 float64
	}{
		{"nocode.llm.calls", "{call}", emptyBuckets, 2},
		{"nocode.llm.duration", "s", scaleJSON(b, durationBuckets), .5},
		{"nocode.llm.tokens.input", "{token}", emptyBuckets, 200},
	}
	dimensions := make([]string, scaleModels)
	for model := range scaleModels {
		dimensions[model] = scaleJSON(b, map[string]string{"purpose": "chat", "status": "succeeded", "provider": "fixture-provider", "model": fmt.Sprintf("fixture-model-%d", model)})
	}
	metricCount := 0
	for at := fixture.to.Add(-scaleMetricDays * 24 * time.Hour); at.Before(fixture.to); at = at.Add(5 * time.Minute) {
		for _, dims := range dimensions {
			for _, instrument := range instruments {
				if _, err = metrics.Exec(at.UnixNano(), instrument.name, instrument.unit, dims, 2, instrument.sum, instrument.buckets); err != nil {
					b.Fatal(err)
				}
				metricCount++
			}
		}
	}
	if err = tx.Commit(); err != nil {
		b.Fatal(err)
	}
	for _, item := range []struct {
		table string
		want  int
	}{{"obs_traces", scaleTraceCount}, {"obs_spans", scaleSpanCount}, {"obs_metric_buckets", 311040}} {
		var count int
		if err = s.db.QueryRow("SELECT COUNT(*) FROM " + item.table).Scan(&count); err != nil || count != item.want {
			b.Fatalf("%s 行数不符：got=%d want=%d err=%v", item.table, count, item.want, err)
		}
	}
	firstPage, err := s.QueryTraces(context.Background(), TraceFilter{Kind: "execution", Limit: scalePageSize})
	if err != nil || len(firstPage.Traces) != scalePageSize || firstPage.NextCursor == "" {
		b.Fatalf("准备 Trace 游标失败：%v", err)
	}
	spanPage, err := s.QuerySpans(context.Background(), scaleTraceID(0), "", scalePageSize)
	if err != nil || len(spanPage.Spans) != scalePageSize || spanPage.NextCursor == "" {
		b.Fatalf("准备 Span 游标失败：%v", err)
	}
	fixture.traceCursor, fixture.spanCursor = firstPage.NextCursor, spanPage.NextCursor
	if _, err = s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		b.Fatal(err)
	}
	info, err := os.Stat(fixture.path)
	if err != nil {
		b.Fatal(err)
	}
	b.Logf("仅合成 fixture，种数及校验耗时（不含查询计时）=%s；traces=%d spans=%d metric_rows=%d；SQLite=%.1f MiB", time.Since(started), scaleTraceCount, spanIndex, metricCount, float64(info.Size())/(1<<20))
	return fixture
}

func scaleQueryMetrics(s *Service, to time.Time, days int) error {
	out, err := s.Metrics(context.Background(), MetricFilter{From: to.Add(-time.Duration(days) * 24 * time.Hour), To: to, BucketSeconds: 60, GroupBy: "model"})
	if err != nil {
		return err
	}
	if len(out.Series) != scaleModels*3 {
		return fmt.Errorf("指标系列数不符：%d", len(out.Series))
	}
	for _, series := range out.Series {
		if len(series.Points) == 0 || len(series.Points) > 1001 {
			return fmt.Errorf("指标点数不符：%s=%d", series.Name, len(series.Points))
		}
		var count int64
		var sum float64
		for _, point := range series.Points {
			count += point.Count
			sum += point.Sum
			if series.Name == "nocode.llm.duration" && (point.P50 == nil || point.P95 == nil) {
				return fmt.Errorf("直方图分位数缺失")
			}
		}
		wantCount := int64(days * 24 * 12 * 2)
		wantSum := float64(wantCount)
		switch series.Name {
		case "nocode.llm.duration":
			wantSum *= .25
		case "nocode.llm.tokens.input":
			wantSum *= 100
		}
		if count != wantCount || sum != wantSum {
			return fmt.Errorf("指标聚合不符：%s count=%d/%d sum=%g/%g", series.Name, count, wantCount, sum, wantSum)
		}
	}
	return nil
}

func benchmarkScaleOperation(b *testing.B, path string, reopened bool, query func(*Service) error) {
	b.Helper()
	b.StopTimer()
	var s *Service
	if !reopened {
		s = openObservabilityScale(b, path)
		defer s.db.Close()
		if err := query(s); err != nil {
			b.Fatal(err)
		}
	}
	durations := make([]time.Duration, b.N)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if reopened {
			s = openObservabilityScale(b, path)
		}
		b.StartTimer()
		started := time.Now()
		err := query(s)
		durations[i] = time.Since(started)
		b.StopTimer()
		if reopened {
			if closeErr := s.db.Close(); closeErr != nil {
				b.Fatal(closeErr)
			}
		}
		if err != nil {
			b.Fatal(err)
		}
	}
	sort.Slice(durations, func(i, j int) bool { return durations[i] < durations[j] })
	b.ReportMetric(float64(durations[int(math.Ceil(float64(len(durations))*.95))-1])/float64(time.Millisecond), "p95-ms")
}
