package api

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nocode_go/internal/cloudnode"
	"nocode_go/internal/domain"
	"nocode_go/internal/observability"
	"nocode_go/internal/store"
)

func TestObservabilityRequestBoundary(t *testing.T) {
	for _, test := range []struct {
		name, peer, host, origin string
		allowed                  bool
	}{
		{"本机同源", "127.0.0.1:4000", "127.0.0.1:8765", "http://127.0.0.1:8765", true},
		{"开发代理", "127.0.0.1:4000", "127.0.0.1:8765", "http://127.0.0.1:5173", true},
		{"IPv6 本机命令行", "[::1]:4000", "[::1]:8765", "", true},
		{"远程对端", "192.168.1.10:4000", "127.0.0.1:8765", "", false},
		{"恶意网页", "127.0.0.1:4000", "127.0.0.1:8765", "https://evil.example", false},
		{"DNS 重绑定", "127.0.0.1:4000", "evil.example:8765", "", false},
		{"文件空来源", "127.0.0.1:4000", "127.0.0.1:8765", "null", false},
		{"其他本机网页", "127.0.0.1:4000", "127.0.0.1:8765", "http://127.0.0.1:8080", false},
		{"伪造用户名", "127.0.0.1:4000", "evil@localhost:8765", "", false},
		{"伪造片段", "127.0.0.1:4000", "localhost:8765#evil", "", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8765/api/observability/status", nil)
			r.RemoteAddr, r.Host = test.peer, test.host
			r.Header.Set("Origin", test.origin)
			r.Header.Set("X-Forwarded-For", "127.0.0.1")
			if got := localDiagnosticsRequest(r); got != test.allowed {
				t.Fatalf("allowed=%v, want=%v", got, test.allowed)
			}
		})
	}
}

func TestObservabilityRoutesNeverInheritWildcardCORS(t *testing.T) {
	s := &Server{store: store.NewMemoryStore()}
	for _, method := range []string{http.MethodGet, http.MethodOptions} {
		r := httptest.NewRequest(method, "http://127.0.0.1:8765/api/settings/observability", nil)
		r.RemoteAddr = "127.0.0.1:4000"
		r.Header.Set("Origin", "https://evil.example")
		w := httptest.NewRecorder()
		s.Routes().ServeHTTP(w, r)
		if w.Code != http.StatusForbidden || w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatalf("unsafe response: %d %v", w.Code, w.Header())
		}
	}
	r := httptest.NewRequest(http.MethodOptions, "http://127.0.0.1:8765/api/settings/observability", nil)
	r.RemoteAddr = "127.0.0.1:4000"
	r.Header.Set("Origin", "http://127.0.0.1:5173")
	w := httptest.NewRecorder()
	s.Routes().ServeHTTP(w, r)
	if w.Code != http.StatusNoContent || w.Header().Get("Access-Control-Allow-Origin") != "http://127.0.0.1:5173" {
		t.Fatalf("preflight: %d %v", w.Code, w.Header())
	}
}

func newObservabilityAPIServer(t *testing.T) (*Server, *observability.Service) {
	t.Helper()
	service, err := observability.NewService(observability.DefaultConfig(filepath.Join(t.TempDir(), "observability.db")))
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{store: store.NewMemoryStore()}
	s.SetObservability(service)
	t.Cleanup(func() { s.StopObservabilityCleanup(); _ = service.Close() })
	return s, service
}

func localObservabilityRequest(t *testing.T, s *Server, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, "http://127.0.0.1:8765"+path, strings.NewReader(body))
	r.RemoteAddr = "127.0.0.1:4000"
	w := httptest.NewRecorder()
	s.Routes().ServeHTTP(w, r)
	return w
}

func TestObservabilitySettingsRequireRestartWithoutLeakingConfig(t *testing.T) {
	s, service := newObservabilityAPIServer(t)
	response := localObservabilityRequest(t, s, http.MethodGet, "/api/settings/observability", "")
	if response.Code != http.StatusOK || strings.Contains(response.Body.String(), "restartRequired\":true") {
		t.Fatalf("settings: %d %s", response.Code, response.Body)
	}
	response = localObservabilityRequest(t, s, http.MethodPut, "/api/settings/observability", `{"enabled":false,"remoteEnabled":false,"detailRetentionDays":7,"traceRetentionDays":30,"metricRetentionDays":90,"maxStorageMiB":1024}`)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "restartRequired\":true") || !service.Config().Enabled {
		t.Fatalf("settings changed running service: %d %s", response.Code, response.Body)
	}
	response = localObservabilityRequest(t, s, http.MethodPut, "/api/settings/observability", `{"enabled":true,"remoteEnabled":false,"detailRetentionDays":31,"traceRetentionDays":30,"metricRetentionDays":90,"maxStorageMiB":1024}`)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("invalid retention accepted: %d", response.Code)
	}
	response = localObservabilityRequest(t, s, http.MethodGet, "/api/observability/status", "")
	if strings.Contains(response.Body.String(), "observability.db") || strings.Contains(response.Body.String(), service.Config().Path) {
		t.Fatalf("status leaked path: %s", response.Body)
	}
}

func TestObservabilityRelayCannotReadDiagnostics(t *testing.T) {
	s, _ := newObservabilityAPIServer(t)
	for _, path := range []string{"/api/observability/traces", "/api/settings/observability"} {
		response := s.HandleCloudNodeRequest(context.Background(), cloudnode.RelayRequest{Method: http.MethodGet, Path: path})
		if response.Status != http.StatusNotFound {
			t.Fatalf("relay exposed %s: %d", path, response.Status)
		}
	}
}

func TestObservabilityScopeDeletionHidesTraceBeforePurge(t *testing.T) {
	s, service := newObservabilityAPIServer(t)
	ctx := context.Background()
	if err := s.store.CreateConversation(ctx, domain.Conversation{ID: "conv-diag", CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	_, span := service.Start(ctx, "run.execute", observability.Meta{Kind: "run", ConversationID: "conv-diag", Root: true})
	span.End(observability.Outcome{Status: "succeeded"})
	if err := service.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	page, err := service.QueryTraces(ctx, observability.TraceFilter{Limit: 10})
	if err != nil || len(page.Traces) != 1 {
		t.Fatalf("page=%+v, err=%v", page, err)
	}
	id := page.Traces[0].TraceID
	if err := s.store.DeleteConversation(ctx, "conv-diag"); err != nil {
		t.Fatal(err)
	}
	response := localObservabilityRequest(t, s, http.MethodGet, "/api/observability/traces/"+id, "")
	if response.Code != http.StatusNotFound {
		t.Fatalf("deleted trace visible: %d %s", response.Code, response.Body)
	}
}

func TestObservabilityStreamResumesWithCommittedCursor(t *testing.T) {
	s, service := newObservabilityAPIServer(t)
	ctx := context.Background()
	_, span := service.Start(ctx, "run.execute", observability.Meta{Kind: "run", Root: true})
	if err := service.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	page, err := service.QueryTraces(ctx, observability.TraceFilter{Limit: 10})
	if err != nil || len(page.Traces) != 1 {
		t.Fatalf("page=%+v, err=%v", page, err)
	}
	snapshot, err := service.Snapshot(ctx, page.Traces[0].TraceID)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(s.Routes())
	defer server.Close()
	request, _ := http.NewRequest(http.MethodGet, server.URL+"/api/observability/traces/"+page.Traces[0].TraceID+"/stream", nil)
	request.Header.Set("Last-Event-ID", strings.TrimSpace(jsonNumber(snapshot.LastSequence)))
	client := &http.Client{Timeout: 5 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status=%d", response.StatusCode)
	}
	span.Event("test.tick", map[string]any{"iteration": 1})
	span.End(observability.Outcome{Status: "succeeded"})
	if err := service.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(response.Body)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var events observability.EventPage
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &events); err != nil {
			t.Fatal(err)
		}
		if len(events.Events) == 0 {
			continue
		}
		for _, event := range events.Events {
			if event.Sequence <= snapshot.LastSequence {
				t.Fatalf("replayed acknowledged event: %+v", event)
			}
		}
		return
	}
	t.Fatalf("missing incremental events: %v", scanner.Err())
}

func jsonNumber(value int64) string { data, _ := json.Marshal(value); return string(data) }

func TestObservabilityQueryValidation(t *testing.T) {
	s, _ := newObservabilityAPIServer(t)
	for _, query := range []string{"/traces?limit=100000", "/traces?from=invalid", "/traces/anything/events?after=-1", "/metrics?bucketSeconds=0", "/metrics?groupBy=conversationId"} {
		response := localObservabilityRequest(t, s, http.MethodGet, "/api/observability"+query, "")
		if response.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", query, response.Code, response.Body)
		}
	}
}

func TestObservabilityCleanupOutboxPurgesAndRejectsLateRecords(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	st, err := store.NewSQLiteStoreWithConfig(filepath.Join(dir, "state.db"), filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	service, err := observability.NewService(observability.DefaultConfig(filepath.Join(dir, "observability.db")))
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	s := &Server{store: st}
	s.SetObservability(service)
	s.StopObservabilityCleanup()
	if err := st.CreateConversation(ctx, domain.Conversation{ID: "conv-purge", CreatedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	_, span := service.Start(ctx, "run.execute", observability.Meta{Kind: "run", ConversationID: "conv-purge", Root: true, Capture: "detail"})
	span.Detail("input", map[string]any{"content": "单次诊断正文"})
	if err := service.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	page, err := service.QueryTraces(ctx, observability.TraceFilter{Limit: 10})
	if err != nil || len(page.Traces) != 1 {
		t.Fatalf("trace=%+v, %v", page, err)
	}
	id := page.Traces[0].TraceID
	if err := st.DeleteConversation(ctx, "conv-purge"); err != nil {
		t.Fatal(err)
	}
	span.Event("late.before_purge", nil)
	s.drainObservabilityCleanup(ctx, service)
	span.End(observability.Outcome{Status: "succeeded"})
	if err := service.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	entries, err := st.ListObservabilityCleanup(ctx, 100)
	if err != nil || len(entries) != 0 {
		t.Fatalf("cleanup not acknowledged: %v %v", entries, err)
	}
	db, err := sql.Open("sqlite", service.Config().Path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, table := range []string{"obs_traces", "obs_spans", "obs_facts", "obs_details"} {
		var count int
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table+" WHERE trace_id=?", id).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("%s resurrected deleted trace: %d", table, count)
		}
	}
}

func TestHTTPObservabilityPropagatesOnlyTraceparentAndRouteTemplate(t *testing.T) {
	s, service := newObservabilityAPIServer(t)
	origin := "00-11111111111111111111111111111111-2222222222222222-01"
	var current string
	handler := s.withHTTPObservability(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current = observability.Traceparent(r.Context())
		r.Pattern = "POST /api/test/{itemId}"
		w.WriteHeader(http.StatusAccepted)
	}))
	r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8765/api/test/private-identifier?api_key=secret-value", strings.NewReader("private-request-body"))
	r.Header.Set("traceparent", origin)
	r.Header.Set("baggage", "secret=private-baggage")
	handler.ServeHTTP(httptest.NewRecorder(), r)
	if current == origin || !strings.HasPrefix(current, "00-11111111111111111111111111111111-") {
		t.Fatalf("missing HTTP child span: %s", current)
	}
	if err := service.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	page, err := service.QueryTraces(context.Background(), observability.TraceFilter{Limit: 10})
	if err != nil || len(page.Traces) != 1 {
		t.Fatalf("traces=%+v, %v", page, err)
	}
	snapshot, err := service.Snapshot(context.Background(), page.Traces[0].TraceID)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(snapshot)
	for _, secret := range []string{"private-identifier", "secret-value", "private-request-body", "private-baggage"} {
		if strings.Contains(string(data), secret) {
			t.Fatalf("HTTP trace leaked %s", secret)
		}
	}
	if len(snapshot.Spans) != 1 || snapshot.Spans[0].ParentSpanID != "2222222222222222" || snapshot.Spans[0].Attributes["http.route"] != "POST /api/test/{itemId}" {
		t.Fatalf("HTTP span=%+v", snapshot.Spans)
	}
}

func TestHTTPStreamsUseIndependentMetricsWithoutRequestTraces(t *testing.T) {
	s, service := newObservabilityAPIServer(t)
	for _, test := range []struct{ path, accept, upgrade string }{
		{"/api/conversations/c/events", "", ""},
		{"/api/project-terminal/stream", "", ""},
		{"/api/custom", "text/event-stream", ""},
		{"/api/custom", "", "websocket"},
	} {
		r := httptest.NewRequest(http.MethodGet, test.path, nil)
		r.Header.Set("Accept", test.accept)
		r.Header.Set("Upgrade", test.upgrade)
		s.withHTTPObservability(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if observability.Traceparent(r.Context()) != "" {
				t.Fatal("流连接不应建立普通请求 span")
			}
			w.WriteHeader(http.StatusOK)
		})).ServeHTTP(httptest.NewRecorder(), r)
	}
	if isLongLivedHTTPRequest(httptest.NewRequest(http.MethodGet, "/v1/runs/r/events?stream=false", nil)) {
		t.Fatal("非流事件查询应计入普通请求")
	}
	if err := service.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	traces, err := service.QueryTraces(context.Background(), observability.TraceFilter{})
	if err != nil || len(traces.Traces) != 0 {
		t.Fatalf("流连接污染普通请求 traces=%+v err=%v", traces, err)
	}
	metrics, err := service.Metrics(context.Background(), observability.MetricFilter{})
	if err != nil {
		t.Fatal(err)
	}
	var count int64
	for _, series := range metrics.Series {
		if series.Name == "nocode.http.stream.duration" {
			for _, point := range series.Points {
				count += point.Count
			}
		}
		if series.Name == "nocode.http.duration" {
			t.Fatal("流连接污染普通请求分位数")
		}
	}
	if count != 4 {
		t.Fatalf("独立流连接指标 count=%d", count)
	}
}
