package observability

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	metricpb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	tracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/protobuf/proto"
)

func configureTestOTLP(t *testing.T, endpoint string) {
	t.Helper()
	for _, key := range []string{"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", "OTEL_EXPORTER_OTLP_HEADERS", "OTEL_EXPORTER_OTLP_TRACES_HEADERS", "OTEL_EXPORTER_OTLP_METRICS_HEADERS", "OTEL_EXPORTER_OTLP_PROTOCOL", "OTEL_EXPORTER_OTLP_TRACES_PROTOCOL", "OTEL_EXPORTER_OTLP_METRICS_PROTOCOL", "OTEL_EXPORTER_OTLP_COMPRESSION", "OTEL_EXPORTER_OTLP_TRACES_COMPRESSION", "OTEL_EXPORTER_OTLP_METRICS_COMPRESSION"} {
		t.Setenv(key, "")
	}
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", endpoint)
	t.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", "http/protobuf")
	for _, key := range []string{"OTEL_EXPORTER_OTLP_INSECURE", "OTEL_EXPORTER_OTLP_TRACES_INSECURE", "OTEL_EXPORTER_OTLP_METRICS_INSECURE"} {
		t.Setenv(key, "")
	}
}

func TestOTLPRejectsRemoteHTTPSDowngradeAndImplicitEndpoints(t *testing.T) {
	for _, key := range []string{"OTEL_EXPORTER_OTLP_INSECURE", "OTEL_EXPORTER_OTLP_TRACES_INSECURE", "OTEL_EXPORTER_OTLP_METRICS_INSECURE"} {
		t.Run(key, func(t *testing.T) {
			configureTestOTLP(t, "https://collector.example.test")
			t.Setenv(key, "TRUE")
			if err := validateOTLPEndpoints(); err == nil {
				t.Fatal("INSECURE不能绕过远端HTTPS要求")
			}
			t.Setenv(key, "false")
			if err := validateOTLPEndpoints(); err != nil {
				t.Fatal(err)
			}
		})
	}
	configureTestOTLP(t, "")
	t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", "https://collector.example.test/v1/metrics")
	if err := validateOTLPEndpoints(); err == nil {
		t.Fatal("不应将未配置的Trace发送到SDK默认地址")
	}
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "https://collector.example.test/v1/traces")
	if err := validateOTLPEndpoints(); err != nil {
		t.Fatal(err)
	}
}

func TestOTLPHTTPExportsTraceAndMetricsWithoutLocalContent(t *testing.T) {
	var mu sync.Mutex
	var traces tracepb.ExportTraceServiceRequest
	var metrics metricpb.ExportMetricsServiceRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("Content-Type") != "application/x-protobuf" {
			t.Errorf("content-type=%s", r.Header.Get("Content-Type"))
		}
		switch r.URL.Path {
		case "/v1/traces":
			err = proto.Unmarshal(body, &traces)
		case "/v1/metrics":
			err = proto.Unmarshal(body, &metrics)
		default:
			t.Errorf("unexpected OTLP path: %s", r.URL.Path)
		}
		if err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/x-protobuf")
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	configureTestOTLP(t, server.URL)
	config := DefaultConfig(filepath.Join(t.TempDir(), "observability.db"))
	config.RemoteEnabled = true
	s, err := NewService(config)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	_, span := s.Start(context.Background(), "gen_ai.request", Meta{Kind: "model", Purpose: "chat", Capture: "detail", RunID: "PRIVATE_RUN_ID", Attributes: map[string]any{"gen_ai.request.model": "fixture", "authorization": "PRIVATE_TOKEN"}})
	span.Detail("model.input", map[string]any{"text": "PRIVATE_PROMPT", "password": "PRIVATE_PASSWORD"})
	in, out := int64(11), int64(7)
	span.End(Outcome{Status: "succeeded", Usage: &Usage{InputTokens: &in, OutputTokens: &out}})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := s.tp.ForceFlush(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.mp.ForceFlush(ctx); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	var spanCount int
	for _, resource := range traces.ResourceSpans {
		for _, scope := range resource.ScopeSpans {
			spanCount += len(scope.Spans)
			for _, span := range scope.Spans {
				if len(span.TraceId) != 16 || len(span.SpanId) != 8 || span.Name != "gen_ai.request" {
					t.Fatalf("span=%v", span)
				}
			}
		}
	}
	if spanCount != 1 {
		t.Fatalf("spanCount=%d", spanCount)
	}
	values := map[string]float64{}
	for _, resource := range metrics.ResourceMetrics {
		for _, scope := range resource.ScopeMetrics {
			for _, metric := range scope.Metrics {
				for _, point := range metric.GetSum().GetDataPoints() {
					values[metric.Name] += point.GetAsDouble()
				}
			}
		}
	}
	if values["nocode.llm.calls"] != 1 || values["nocode.llm.tokens.input"] != 11 || values["nocode.llm.tokens.output"] != 7 {
		t.Fatalf("exported=%v", values)
	}
	payload := traces.String() + metrics.String()
	for _, private := range []string{"PRIVATE_RUN_ID", "PRIVATE_TOKEN", "PRIVATE_PROMPT", "PRIVATE_PASSWORD"} {
		if strings.Contains(payload, private) {
			t.Fatalf("OTLP leaked %s", private)
		}
	}
}

func TestRemoteDisabledAndFailureKeepLocalRecording(t *testing.T) {
	var requests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	configureTestOTLP(t, server.URL)
	for _, enabled := range []bool{false, true} {
		config := DefaultConfig(filepath.Join(t.TempDir(), "observability.db"))
		config.RemoteEnabled = enabled
		s, err := NewService(config)
		if err != nil {
			t.Fatal(err)
		}
		_, span := s.Start(context.Background(), "run.execute", Meta{Kind: "run", Root: true})
		span.End(Outcome{Status: "succeeded"})
		flushTest(t, s)
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		err = s.tp.ForceFlush(ctx)
		cancel()
		if enabled && err == nil {
			t.Fatal("失败接收器不应导出成功")
		}
		page, err := s.QueryTraces(context.Background(), TraceFilter{})
		if err != nil || len(page.Traces) != 1 || page.Traces[0].Status != "succeeded" {
			t.Fatalf("remote=%v local=%+v err=%v", enabled, page, err)
		}
		if !enabled && requests.Load() != 0 {
			t.Fatal("默认关闭时不能发送遥测")
		}
		ctx, cancel = context.WithTimeout(context.Background(), 100*time.Millisecond)
		_ = s.Shutdown(ctx)
		cancel()
	}
	if requests.Load() == 0 {
		t.Fatal("没有验证真实 HTTP 导出失败")
	}
}

func TestActivityAndStreamMetricsEndOnce(t *testing.T) {
	s := newTestService(t)
	ctx, run := s.Start(context.Background(), "run.execute", Meta{Kind: "run"})
	_, model := s.Start(ctx, "gen_ai.request", Meta{Kind: "model"})
	_, tool := s.Start(ctx, "tool.execute", Meta{Kind: "tool_execute"})
	stop := s.TrackStream()
	if s.activeRuns.Load() != 1 || s.activeModels.Load() != 1 || s.activeTools.Load() != 1 || s.activeStreams.Load() != 1 {
		t.Fatal("活动计数未增加")
	}
	for range 2 {
		stop()
		tool.End(Outcome{})
		model.End(Outcome{})
		run.End(Outcome{})
	}
	if s.activeRuns.Load()+s.activeModels.Load()+s.activeTools.Load()+s.activeStreams.Load() != 0 {
		t.Fatal("重复结束改变活动计数")
	}
	flushTest(t, s)
	var count int
	if err := s.db.QueryRow("SELECT count FROM obs_metric_buckets WHERE name='nocode.http.stream.duration'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("stream count=%d err=%v", count, err)
	}
	if err := s.db.QueryRow("SELECT COUNT(*) FROM obs_metric_buckets WHERE name='nocode.http.duration'").Scan(&count); err != nil || count != 0 {
		t.Fatalf("流连接污染普通HTTP=%d err=%v", count, err)
	}
}
