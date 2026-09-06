package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"

	"nocode_go/internal/domain"
	"nocode_go/internal/gateway"
	"nocode_go/internal/observability"
	"nocode_go/internal/store"
)

// SetObservability 在开始接收请求前注入诊断服务，并启动可重试的删除清理。
func (s *Server) SetObservability(service *observability.Service) {
	s.StopObservabilityCleanup()
	s.observability = service
	if service == nil {
		return
	}
	service.SetScopeChecker(func(ctx context.Context, scopes []observability.Scope) (map[string]bool, error) {
		checker, ok := s.store.(interface {
			CheckObservabilityScopes(context.Context, []store.ObservabilityScope) (map[string]bool, error)
		})
		if !ok {
			return nil, fmt.Errorf("业务存储不支持诊断作用域检查")
		}
		items := make([]store.ObservabilityScope, len(scopes))
		for i, scope := range scopes {
			items[i] = store.ObservabilityScope{RunID: scope.RunID, TurnID: scope.TurnID, ConversationID: scope.ConversationID}
		}
		visible, err := checker.CheckObservabilityScopes(ctx, items)
		if err != nil {
			return nil, err
		}
		result := make(map[string]bool, len(scopes))
		for i, scope := range scopes {
			result[scope.Key()] = visible[items[i].Key()]
		}
		return result, nil
	})
	if _, ok := s.store.(store.ObservabilityStore); !ok {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.observabilityCleanupCancel = cancel
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			s.drainObservabilityCleanup(ctx, service)
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}

// StopObservabilityCleanup 在关闭业务数据库前停止清理循环。
func (s *Server) StopObservabilityCleanup() {
	if s.observabilityCleanupCancel != nil {
		s.observabilityCleanupCancel()
		s.observabilityCleanupCancel = nil
	}
}

func (s *Server) drainObservabilityCleanup(ctx context.Context, service *observability.Service) {
	st, ok := s.store.(store.ObservabilityStore)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	entries, err := st.ListObservabilityCleanup(ctx, 100)
	if err != nil {
		return
	}
	for _, entry := range entries {
		scope := observability.Scope{RunID: entry.Scope.RunID, TurnID: entry.Scope.TurnID, ConversationID: entry.Scope.ConversationID}
		if err := service.PurgeScope(ctx, scope); err != nil {
			return
		}
		if err := st.AckObservabilityCleanup(ctx, entry.ID); err != nil {
			return
		}
	}
}

func isObservabilityPath(path string) bool {
	return path == "/api/observability" || strings.HasPrefix(path, "/api/observability/") || path == "/api/settings/observability"
}

func loopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// localDiagnosticsRequest 不信任转发头；真实对端、Host 和浏览器 Origin 必须同时符合本机边界。
func localDiagnosticsRequest(r *http.Request) bool {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || net.ParseIP(peer) == nil || !net.ParseIP(peer).IsLoopback() {
		return false
	}
	hostURL, err := url.Parse("http://" + r.Host)
	if err != nil || hostURL.User != nil || !loopbackHost(hostURL.Hostname()) || hostURL.Path != "" || hostURL.RawQuery != "" || hostURL.Fragment != "" {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	parsed, err := url.Parse(origin)
	if err != nil || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Path != "" || !loopbackHost(parsed.Hostname()) {
		return false
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}
	// 本机应用使用服务自身端口，开发界面固定使用 Vite 的 5173 端口。
	return parsed.Host == r.Host || parsed.Port() == "5173"
}

func (s *Server) observabilityRoutes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/observability/traces", s.handleObservabilityTraces)
	mux.HandleFunc("GET /api/observability/traces/{traceId}", s.handleObservabilitySnapshot)
	mux.HandleFunc("GET /api/observability/traces/{traceId}/spans", s.handleObservabilitySpans)
	mux.HandleFunc("GET /api/observability/traces/{traceId}/spans/{spanId}", s.handleObservabilitySpanDetail)
	mux.HandleFunc("GET /api/observability/traces/{traceId}/events", s.handleObservabilityEvents)
	mux.HandleFunc("GET /api/observability/traces/{traceId}/stream", s.handleObservabilityStream)
	mux.HandleFunc("GET /api/observability/metrics", s.handleObservabilityMetrics)
	mux.HandleFunc("GET /api/observability/status", s.handleObservabilityStatus)
	mux.HandleFunc("GET /api/settings/observability", s.handleObservabilitySettings)
	mux.HandleFunc("PUT /api/settings/observability", s.handleObservabilitySettings)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !localDiagnosticsRequest(r) {
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "运行诊断仅支持在本机应用中访问。"})
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
		}
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Last-Event-ID")
		w.Header().Set("Access-Control-Allow-Methods", "GET,PUT,OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if s.observability == nil && r.URL.Path != "/api/settings/observability" {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "运行诊断服务暂不可用，请稍后重试。"})
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func diagnosticsLimit(r *http.Request, fallback, maximum int) (int, error) {
	value := r.URL.Query().Get("limit")
	if value == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > maximum {
		return 0, fmt.Errorf("每页数量须为 1 至 %d", maximum)
	}
	return n, nil
}

func diagnosticsRange(r *http.Request) (time.Time, time.Time, error) {
	now := time.Now().UTC()
	from, to := now.Add(-24*time.Hour), now
	var err error
	if value := r.URL.Query().Get("from"); value != "" {
		from, err = time.Parse(time.RFC3339Nano, value)
		if err != nil {
			return from, to, fmt.Errorf("开始时间格式无效")
		}
	}
	if value := r.URL.Query().Get("to"); value != "" {
		to, err = time.Parse(time.RFC3339Nano, value)
		if err != nil {
			return from, to, fmt.Errorf("结束时间格式无效")
		}
	}
	if !to.After(from) || to.Sub(from) > 366*24*time.Hour {
		return from, to, fmt.Errorf("请选择有效且不超过一年的时间范围")
	}
	return from, to, nil
}

func diagnosticsCursor(r *http.Request) (int64, error) {
	var cursor int64
	for _, value := range []string{r.URL.Query().Get("after"), r.Header.Get("Last-Event-ID")} {
		if value == "" {
			continue
		}
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil || n < 0 {
			return 0, fmt.Errorf("诊断事件游标无效")
		}
		cursor = max(cursor, n)
	}
	return cursor, nil
}

func diagnosticsBadRequest(w http.ResponseWriter, err error) {
	writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
}

func diagnosticsQueryError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, observability.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "这条运行诊断已删除或已超过保留期限。"})
	case errors.Is(err, observability.ErrCursorExpired):
		writeJSON(w, http.StatusGone, map[string]any{"error": "诊断记录已更新，请重新加载。", "resetRequired": true})
	default:
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "读取运行诊断失败，请稍后重试。"})
	}
}

func (s *Server) handleObservabilityTraces(w http.ResponseWriter, r *http.Request) {
	limit, err := diagnosticsLimit(r, 50, 200)
	if err != nil {
		diagnosticsBadRequest(w, err)
		return
	}
	from, to, err := diagnosticsRange(r)
	if err != nil {
		diagnosticsBadRequest(w, err)
		return
	}
	q := r.URL.Query()
	filter := observability.TraceFilter{From: from, To: to, Limit: limit, Status: q.Get("status"), Purpose: q.Get("purpose"), Model: q.Get("model"), AgentID: q.Get("agentId"), RunID: q.Get("runId"), ConversationID: q.Get("conversationId"), Kind: q.Get("kind"), Cursor: q.Get("cursor")}
	page, err := s.observability.QueryTraces(r.Context(), filter)
	if err != nil {
		diagnosticsQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) handleObservabilitySnapshot(w http.ResponseWriter, r *http.Request) {
	page, err := s.observability.Snapshot(r.Context(), r.PathValue("traceId"))
	if err != nil {
		diagnosticsQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) handleObservabilitySpans(w http.ResponseWriter, r *http.Request) {
	limit, err := diagnosticsLimit(r, 200, 500)
	if err != nil {
		diagnosticsBadRequest(w, err)
		return
	}
	page, err := s.observability.QuerySpans(r.Context(), r.PathValue("traceId"), r.URL.Query().Get("after"), limit)
	if err != nil {
		diagnosticsQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) handleObservabilitySpanDetail(w http.ResponseWriter, r *http.Request) {
	page, err := s.observability.SpanDetail(r.Context(), r.PathValue("traceId"), r.PathValue("spanId"))
	if err != nil {
		diagnosticsQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) handleObservabilityEvents(w http.ResponseWriter, r *http.Request) {
	after, err := diagnosticsCursor(r)
	if err != nil {
		diagnosticsBadRequest(w, err)
		return
	}
	limit, err := diagnosticsLimit(r, 200, 1000)
	if err != nil {
		diagnosticsBadRequest(w, err)
		return
	}
	page, err := s.observability.Events(r.Context(), r.PathValue("traceId"), after, limit)
	if err != nil {
		diagnosticsQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) handleObservabilityMetrics(w http.ResponseWriter, r *http.Request) {
	from, to, err := diagnosticsRange(r)
	if err != nil {
		diagnosticsBadRequest(w, err)
		return
	}
	if to.Sub(from) > 91*24*time.Hour {
		diagnosticsBadRequest(w, fmt.Errorf("指标查询时间范围不能超过 91 天"))
		return
	}
	bucket := 60
	if to.Sub(from) > 24*time.Hour {
		bucket = 3600
	}
	if to.Sub(from) > 30*24*time.Hour {
		bucket = 86400
	}
	if value := r.URL.Query().Get("bucketSeconds"); value != "" {
		bucket, err = strconv.Atoi(value)
		if err != nil {
			diagnosticsBadRequest(w, fmt.Errorf("指标时间粒度无效"))
			return
		}
	}
	if (bucket != 60 && bucket != 300 && bucket != 3600 && bucket != 86400) || to.Sub(from)/time.Second/time.Duration(bucket) > 2000 {
		diagnosticsBadRequest(w, fmt.Errorf("请为当前时间范围选择更大的指标时间粒度"))
		return
	}
	group := r.URL.Query().Get("groupBy")
	if group != "" && group != "purpose" && group != "model" && group != "tool" && group != "status" && group != "provider" && group != "route" {
		diagnosticsBadRequest(w, fmt.Errorf("指标分组无效"))
		return
	}
	result, err := s.observability.Metrics(r.Context(), observability.MetricFilter{From: from, To: to, BucketSeconds: bucket, GroupBy: group})
	if err != nil {
		diagnosticsQueryError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleObservabilityStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.observability.Status())
}

func (s *Server) handleObservabilitySettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings(r.Context())
	if err != nil {
		diagnosticsQueryError(w, err)
		return
	}
	if r.Method == http.MethodPut {
		var req domain.ObservabilitySettings
		if err := readJSON(r, &req); err != nil {
			diagnosticsBadRequest(w, fmt.Errorf("诊断设置格式无效"))
			return
		}
		if req.Enabled == nil || req.DetailRetentionDays < 1 || req.DetailRetentionDays > req.TraceRetentionDays || req.TraceRetentionDays > req.MetricRetentionDays || req.MetricRetentionDays > 365 || req.MaxStorageMiB < 64 || req.MaxStorageMiB > 10240 {
			diagnosticsBadRequest(w, fmt.Errorf("请检查诊断保留天数与存储上限，详情保留天数不能超过运行记录或指标保留天数。"))
			return
		}
		settings, err = s.store.UpdateSettings(r.Context(), func(current domain.Settings) (domain.Settings, error) {
			current.Observability = req
			return current, nil
		})
		if err != nil {
			diagnosticsQueryError(w, err)
			return
		}
	}
	configured := domain.NormalizeObservabilitySettings(settings.Observability)
	restart := true
	if s.observability != nil {
		cfg := s.observability.Config()
		effective := domain.ObservabilitySettings{Enabled: &cfg.Enabled, RemoteEnabled: cfg.RemoteEnabled, DetailRetentionDays: cfg.DetailRetentionDays, TraceRetentionDays: cfg.TraceRetentionDays, MetricRetentionDays: cfg.MetricRetentionDays, MaxStorageMiB: cfg.MaxStorageMiB}
		restart = !reflect.DeepEqual(configured, effective)
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": configured, "restartRequired": restart})
}

func writeDiagnosticsStream(w http.ResponseWriter, event string, cursor int64, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if cursor > 0 {
		if _, err := fmt.Fprintf(w, "id: %d\n", cursor); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data)
	return err
}

func (s *Server) handleObservabilityStream(w http.ResponseWriter, r *http.Request) {
	after, err := diagnosticsCursor(r)
	if err != nil {
		diagnosticsBadRequest(w, err)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		diagnosticsQueryError(w, fmt.Errorf("stream unavailable"))
		return
	}
	wake, unsubscribe := s.observability.Subscribe()
	defer unsubscribe()
	page, err := s.observability.Events(r.Context(), r.PathValue("traceId"), after, 500)
	if err != nil {
		diagnosticsQueryError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	_, _ = fmt.Fprint(w, ": connected\n\n")
	flusher.Flush()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		if page.ResetRequired {
			_ = writeDiagnosticsStream(w, "trace.reset", 0, page)
			flusher.Flush()
			return
		}
		if len(page.Events) > 0 {
			if writeDiagnosticsStream(w, "trace.changed", page.LastSequence, page) != nil {
				return
			}
			after = page.LastSequence
			flusher.Flush()
		}
		if !page.HasMore {
			select {
			case <-r.Context().Done():
				return
			case <-wake:
			case <-ticker.C:
				if _, err := fmt.Fprint(w, ": heartbeat\n\n"); err != nil {
					return
				}
				flusher.Flush()
			}
		}
		page, err = s.observability.Events(r.Context(), r.PathValue("traceId"), after, 500)
		if err != nil {
			if errors.Is(err, observability.ErrNotFound) {
				_ = writeDiagnosticsStream(w, "trace.deleted", 0, map[string]any{"deleted": true})
			} else if errors.Is(err, observability.ErrCursorExpired) {
				_ = writeDiagnosticsStream(w, "trace.reset", 0, map[string]any{"resetRequired": true})
			}
			flusher.Flush()
			return
		}
	}
}

func (s *Server) withHTTPObservability(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.observability == nil || isObservabilityPath(r.URL.Path) || r.URL.Path == "/health" || r.Method == http.MethodOptions || (!strings.HasPrefix(r.URL.Path, "/api/") && !strings.HasPrefix(r.URL.Path, "/v1/")) {
			next.ServeHTTP(w, r)
			return
		}
		if isLongLivedHTTPRequest(r) {
			finish := s.observability.TrackStream()
			defer finish()
			next.ServeHTTP(w, r)
			return
		}
		ctx := observability.ContextWithTraceparent(r.Context(), r.Header.Get("traceparent"))
		method := observedHTTPMethod(r.Method)
		ctx, span := s.observability.Start(ctx, "HTTP "+method, observability.Meta{Kind: "http", Purpose: "http", Attributes: map[string]any{"http.request.method": method}})
		request := r.WithContext(ctx)
		recorder := &loggingResponseWriter{ResponseWriter: w}
		defer func() {
			status := recorder.status
			if status == 0 {
				status = http.StatusOK
			}
			route := request.Pattern
			if route == "" {
				route = "unmatched"
			}
			span.SetAttributes(map[string]any{"http.route": route, "http.response.status_code": status})
			outcome := observability.Outcome{Status: "succeeded"}
			if status >= 500 {
				outcome.Status, outcome.ErrorType = "failed", "internal"
			}
			span.End(outcome)
		}()
		next.ServeHTTP(recorder, request)
	})
}

// 流连接使用独立连接计量，不能把 SSE/WS 的存活时长算作普通请求耗时。
func isLongLivedHTTPRequest(r *http.Request) bool {
	return strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/event-stream") ||
		strings.EqualFold(r.Header.Get("Upgrade"), "websocket") ||
		strings.HasSuffix(r.URL.Path, "/stream") ||
		(strings.HasSuffix(r.URL.Path, "/events") && r.URL.Query().Get("stream") != "false")
}

func observedHTTPMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodHead, http.MethodOptions, http.MethodConnect, http.MethodTrace:
		return method
	default:
		return "OTHER"
	}
}

// requestDiagnostics 校验单次详情采集的本机授权，已有运行不会因此被升级。
func requestDiagnostics(w http.ResponseWriter, r *http.Request, diagnostics domain.Diagnostics) (*http.Request, bool) {
	if diagnostics.Capture == "" {
		diagnostics.Capture = domain.DiagnosticCaptureSummary
	}
	if diagnostics.Capture != domain.DiagnosticCaptureSummary && diagnostics.Capture != domain.DiagnosticCaptureDetail {
		diagnosticsBadRequest(w, fmt.Errorf("诊断采集级别无效"))
		return r, false
	}
	if diagnostics.Capture == domain.DiagnosticCaptureDetail && !localDiagnosticsRequest(r) {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "请在本机应用中为本次运行开启详细诊断。"})
		return r, false
	}
	return r.WithContext(gateway.WithDiagnostics(r.Context(), diagnostics)), true
}
