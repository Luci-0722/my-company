package observability

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	_ "modernc.org/sqlite"
)

var ErrNotFound = errors.New("诊断记录不存在或已过期")
var ErrCursorExpired = errors.New("诊断游标已过期")
var ErrUnavailable = errors.New("诊断存储暂时不可用")

type writeItem struct {
	fact            *Fact
	measurement     *measurement
	detail          *DetailRecord
	scope           Scope
	traceID, spanID string
	size            int64
	purge           *Scope
	done            chan error
}

// Service 的采集入口只复制有限数据并入队，绝不等待磁盘或远程导出。
type Service struct {
	config           Config
	db               *sql.DB
	queue            chan writeItem
	stop             chan struct{}
	workerDone       chan struct{}
	closed           atomic.Bool
	queuedBytes      atomic.Int64
	dropped          atomic.Int64
	writeFailures    atomic.Int64
	exportFailures   atomic.Int64
	lastCommit       atomic.Int64
	lastExport       atomic.Int64
	healthy          atomic.Bool
	started          time.Time
	mu               sync.RWMutex
	checker          ScopeChecker
	subs             map[chan struct{}]struct{}
	lastError        string
	tracer           trace.Tracer
	tp               *sdktrace.TracerProvider
	mp               *sdkmetric.MeterProvider
	reader           *sdkmetric.ManualReader
	metrics          *telemetryMetrics
	shutdownOnce     sync.Once
	metricDimensions map[string]map[string]struct{}
	gapTraceIDs      map[string]struct{}
	gapAll           bool
	gapGeneration    int64
	gapLastAt        time.Time
	gapPersisted     atomic.Int64
	gapStaged        atomic.Int64
	activeRuns       atomic.Int64
	activeModels     atomic.Int64
	activeTools      atomic.Int64
	activeStreams    atomic.Int64
}

func NewService(config Config) (*Service, error) {
	defaults := DefaultConfig(config.Path)
	if config.DetailRetentionDays <= 0 {
		config.DetailRetentionDays = defaults.DetailRetentionDays
	}
	if config.TraceRetentionDays <= 0 {
		config.TraceRetentionDays = defaults.TraceRetentionDays
	}
	if config.MetricRetentionDays <= 0 {
		config.MetricRetentionDays = defaults.MetricRetentionDays
	}
	if config.MaxStorageMiB <= 0 {
		config.MaxStorageMiB = defaults.MaxStorageMiB
	}
	if config.QueueSize <= 0 {
		config.QueueSize = defaults.QueueSize
	}
	if config.QueueBytes <= 0 {
		config.QueueBytes = defaults.QueueBytes
	}
	s := &Service{config: config, queue: make(chan writeItem, config.QueueSize), stop: make(chan struct{}), workerDone: make(chan struct{}), started: time.Now().UTC(), subs: map[chan struct{}]struct{}{}, metricDimensions: map[string]map[string]struct{}{}, gapTraceIDs: map[string]struct{}{}}
	if !config.Enabled {
		close(s.workerDone)
		return s, nil
	}
	var localErr error
	if err := os.MkdirAll(filepath.Dir(config.Path), 0700); err != nil {
		localErr = err
	} else {
		// 先创建权限受限文件，避免 SQLite 使用宽松的默认文件权限。
		f, err := os.OpenFile(config.Path, os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			localErr = err
		} else {
			f.Close()
			localErr = os.Chmod(config.Path, 0600)
		}
		if localErr == nil {
			s.db, localErr = sql.Open("sqlite", config.Path)
		}
		if localErr == nil {
			s.db.SetMaxOpenConns(3)
			localErr = s.initDB()
		}
	}
	if localErr != nil {
		s.setError("本地诊断存储暂时不可用")
		if s.db != nil {
			s.db.Close()
			s.db = nil
		}
	} else {
		s.healthy.Store(true)
	}
	if err := s.initTelemetry(); err != nil {
		s.setError("远程观测导出未能初始化")
		s.exportFailures.Add(1)
	}
	go s.writeLoop()
	return s, localErr
}

func (s *Service) Config() Config {
	if s == nil {
		return Config{}
	}
	return s.config
}
func (s *Service) SetScopeChecker(check ScopeChecker) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.checker = check
	s.mu.Unlock()
}
func (s *Service) setError(message string) { s.mu.Lock(); s.lastError = message; s.mu.Unlock() }

// Span 将本地记录和 OTel 生命周期关联起来，结束路径可安全重复调用。
type Span struct {
	service        *Service
	mu             sync.Mutex
	record         SpanRecord
	started        time.Time
	span           trace.Span
	ended          bool
	droppedAtStart int64
}

func (s *Service) Start(ctx context.Context, name string, metadata Meta) (outCtx context.Context, handle *Span) {
	if ctx == nil {
		ctx = context.Background()
	}
	outCtx, handle = ctx, &Span{}
	defer s.recoverObservation()
	if s == nil || !s.config.Enabled || s.closed.Load() || s.tracer == nil {
		return ctx, &Span{}
	}
	metadata = inheritMeta(metaFromContext(ctx), metadata)
	parent := trace.SpanContextFromContext(ctx)
	links := append([]Link{}, metadata.Links...)
	opts := []trace.SpanStartOption{}
	if metadata.Kind == "model" {
		opts = append(opts, trace.WithSpanKind(trace.SpanKindClient))
	}
	if metadata.Kind == "http" {
		opts = append(opts, trace.WithSpanKind(trace.SpanKindServer))
	}
	if metadata.Root {
		if parent.IsValid() {
			links = append(links, Link{parent.TraceID().String(), parent.SpanID().String()})
		}
		if origin := OriginFromContext(ctx); origin != "" {
			sc := trace.SpanContextFromContext(ContextWithTraceparent(context.Background(), origin))
			if sc.IsValid() {
				links = append(links, Link{sc.TraceID().String(), sc.SpanID().String()})
			}
		}
		opts = append(opts, trace.WithNewRoot())
	}
	unique := make([]Link, 0, min(len(links), 32))
	seenLinks := make(map[Link]bool)
	for _, l := range links {
		tid, e1 := trace.TraceIDFromHex(l.TraceID)
		sid, e2 := trace.SpanIDFromHex(l.SpanID)
		if e1 == nil && e2 == nil && tid.IsValid() && sid.IsValid() && !seenLinks[l] && len(unique) < 32 {
			seenLinks[l] = true
			unique = append(unique, l)
			opts = append(opts, trace.WithLinks(trace.Link{SpanContext: trace.NewSpanContext(trace.SpanContextConfig{TraceID: tid, SpanID: sid})}))
		}
	}
	links = unique
	if len(name) > 160 || !identifierPattern.MatchString(name) {
		name = "nocode.operation"
	}
	started := time.Now()
	ctx, otelSpan := s.tracer.Start(ctx, name, opts...)
	sc := otelSpan.SpanContext()
	r := SpanRecord{TraceID: sc.TraceID().String(), SpanID: sc.SpanID().String(), Name: name, Kind: metadata.Kind, Purpose: metadata.Purpose, Scope: Scope{metadata.RunID, metadata.TurnID, metadata.ConversationID}, AgentID: metadata.AgentID, JobID: metadata.JobID, Status: "running", Coverage: "recording", StartTime: started.UTC(), Attributes: cleanAttributes(metadata.Attributes), Links: links, Capture: metadata.Capture, DetailExpiresAt: started.UTC().AddDate(0, 0, s.config.DetailRetentionDays)}
	if !metadata.Root && parent.IsValid() && parent.TraceID() == sc.TraceID() {
		r.ParentSpanID = parent.SpanID().String()
	}
	h := &Span{service: s, record: r, started: started, span: otelSpan, droppedAtStart: s.dropped.Load()}
	s.adjustActive(r.Kind, 1)
	ctx = context.WithValue(ctx, metaKey, metadata)
	h.exportAttributes(r.Attributes)
	s.enqueueFact(Fact{FactID: uuid.NewString(), TraceID: r.TraceID, SpanID: r.SpanID, Type: "span.started", OccurredAt: r.StartTime, Span: cloneSpan(r)})
	return ctx, h
}

func cloneSpan(r SpanRecord) *SpanRecord {
	r.Attributes = cleanAttributes(r.Attributes)
	r.Links = append([]Link{}, r.Links...)
	if r.Usage != nil {
		u := *r.Usage
		r.Usage = &u
		copyValue := func(p *int64) *int64 {
			if p == nil {
				return nil
			}
			v := *p
			return &v
		}
		u.InputTokens = copyValue(u.InputTokens)
		u.OutputTokens = copyValue(u.OutputTokens)
		u.CacheReadTokens = copyValue(u.CacheReadTokens)
		u.ReasoningTokens = copyValue(u.ReasoningTokens)
	}
	return &r
}

func (h *Span) SetAttributes(attrs map[string]any) {
	if h == nil || h.service == nil {
		return
	}
	defer h.service.recoverObservation()
	attrs = cleanAttributes(attrs)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ended {
		return
	}
	for k, v := range attrs {
		h.record.Attributes[k] = v
	}
	h.exportAttributes(attrs)
}

func (h *Span) Event(name string, attrs map[string]any) {
	if h == nil || h.service == nil {
		return
	}
	defer h.service.recoverObservation()
	attrs = cleanAttributes(attrs)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ended {
		return
	}
	if len(name) > 160 || !identifierPattern.MatchString(name) {
		name = "nocode.event"
	}
	h.service.enqueueFact(Fact{FactID: uuid.NewString(), TraceID: h.record.TraceID, SpanID: h.record.SpanID, Type: "span.event", OccurredAt: time.Now().UTC(), Name: name, Attributes: attrs, Span: cloneSpan(h.record)})
}

func (h *Span) Detail(kind string, value any) {
	if h == nil || h.service == nil {
		return
	}
	defer h.service.recoverObservation()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ended || h.record.Capture != "detail" {
		return
	}
	if !identifierPattern.MatchString(kind) {
		return
	}
	clean, truncated := redactDetail(value)
	h.service.enqueue(writeItem{detail: &DetailRecord{Kind: kind, Value: clean, Truncated: truncated, ExpiresAt: h.record.DetailExpiresAt}, scope: h.record.Scope, traceID: h.record.TraceID, spanID: h.record.SpanID})
}

func (h *Span) End(outcome Outcome) {
	if h == nil || h.service == nil {
		return
	}
	defer h.service.recoverObservation()
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ended {
		return
	}
	h.ended = true
	h.service.adjustActive(h.record.Kind, -1)
	now := time.Now()
	duration := float64(now.Sub(h.started)) / float64(time.Millisecond)
	h.record.EndTime = timePtr(now.UTC())
	h.record.DurationMS = &duration
	switch outcome.Status {
	case "succeeded", "failed", "cancelled", "interrupted":
		h.record.Status = outcome.Status
	default:
		h.record.Status = "succeeded"
	}
	h.record.Coverage = "complete"
	if h.service.dropped.Load() != h.droppedAtStart {
		h.record.Coverage = "partial"
	}
	h.record.Usage = outcome.Usage
	if outcome.Usage != nil {
		for _, item := range []struct {
			key   string
			value *int64
		}{
			{"gen_ai.usage.input_tokens", outcome.Usage.InputTokens},
			{"gen_ai.usage.output_tokens", outcome.Usage.OutputTokens},
			{"gen_ai.usage.cache_read.input_tokens", outcome.Usage.CacheReadTokens},
			{"gen_ai.usage.reasoning.output_tokens", outcome.Usage.ReasoningTokens},
		} {
			if item.value != nil && *item.value >= 0 {
				h.span.SetAttributes(attribute.Int64(item.key, *item.value))
			}
		}
	}
	if outcome.ErrorType != "" {
		h.record.Attributes["error.type"] = safeErrorType(outcome.ErrorType)
	}
	if h.record.Status == "failed" {
		h.span.SetStatus(codes.Error, safeErrorType(outcome.ErrorType))
	}
	h.exportAttributes(h.record.Attributes)
	h.service.enqueueFact(Fact{FactID: uuid.NewString(), TraceID: h.record.TraceID, SpanID: h.record.SpanID, Type: "span.ended", OccurredAt: now.UTC(), Span: cloneSpan(h.record)})
	h.service.recordMetrics(h.record)
	h.span.End()
}

func safeErrorType(value string) string {
	switch value {
	case "timeout", "cancelled", "permission_denied", "rate_limit", "authentication", "configuration", "network", "provider", "tool", "interrupted", "internal", "stream_closed":
		return value
	default:
		return "other"
	}
}
func timePtr(t time.Time) *time.Time { return &t }

func (h *Span) exportAttributes(attrs map[string]any) {
	// ID 只作为 OTel 自带关联标识传输；不自动附加本地员工、会话或路径。
	list := []attribute.KeyValue{attribute.String("nocode.purpose", boundedPurpose(h.record.Purpose))}
	for k, v := range attrs {
		if !remoteAttributeAllowed(k) {
			continue
		}
		switch val := v.(type) {
		case string:
			list = append(list, attribute.String(k, val))
		case bool:
			list = append(list, attribute.Bool(k, val))
		case int:
			list = append(list, attribute.Int(k, val))
		case int64:
			list = append(list, attribute.Int64(k, val))
		case float64:
			list = append(list, attribute.Float64(k, val))
		case []string:
			list = append(list, attribute.StringSlice(k, val))
		}
	}
	h.span.SetAttributes(list...)
}

func (s *Service) enqueueFact(f Fact) {
	s.enqueue(writeItem{fact: &f, scope: f.Span.Scope, traceID: f.TraceID, spanID: f.SpanID})
}
func (s *Service) enqueue(item writeItem) {
	if s.closed.Load() {
		return
	}
	data, err := json.Marshal(item.fact)
	if item.detail != nil {
		data, err = json.Marshal(item.detail)
	}
	if item.measurement != nil {
		// 独立流连接指标只有固定名称和数值，仍然计入有界队列预算。
		data = make([]byte, 256)
	}
	if err != nil {
		s.noteDropped(item)
		return
	}
	item.size = int64(len(data))
	if s.queuedBytes.Add(item.size) > s.config.QueueBytes {
		s.queuedBytes.Add(-item.size)
		s.noteDropped(item)
		return
	}
	select {
	case s.queue <- item:
	default:
		s.queuedBytes.Add(-item.size)
		s.noteDropped(item)
	}
}

func (s *Service) Subscribe() (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	if s == nil {
		return ch, func() {}
	}
	s.mu.Lock()
	s.subs[ch] = struct{}{}
	s.mu.Unlock()
	return ch, func() { s.mu.Lock(); delete(s.subs, ch); s.mu.Unlock() }
}
func (s *Service) notify() {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for ch := range s.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (s *Service) Flush(ctx context.Context) error {
	if s == nil || !s.config.Enabled {
		return nil
	}
	done := make(chan error, 1)
	select {
	case <-s.workerDone:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case s.queue <- writeItem{done: done}:
	}
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (s *Service) PurgeScope(ctx context.Context, scope Scope) error {
	if s == nil || !s.config.Enabled || s.db == nil {
		return ErrUnavailable
	}
	if scope.Empty() {
		return errors.New("清理范围不能为空")
	}
	done := make(chan error, 1)
	select {
	case <-s.workerDone:
		return ErrUnavailable
	case <-ctx.Done():
		return ctx.Err()
	case s.queue <- writeItem{purge: &scope, done: done}:
	}
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (s *Service) Shutdown(ctx context.Context) error {
	if s == nil {
		return nil
	}
	var result error
	s.shutdownOnce.Do(func() {
		s.closed.Store(true)
		result = s.Flush(ctx)
		if s.config.Enabled {
			close(s.stop)
			select {
			case <-s.workerDone:
			case <-ctx.Done():
				result = ctx.Err()
			}
		}
		if s.mp != nil {
			if err := s.mp.Shutdown(ctx); err != nil {
				result = err
			}
		}
		if s.tp != nil {
			if err := s.tp.Shutdown(ctx); err != nil {
				result = err
			}
		}
		if s.db != nil {
			if err := s.db.Close(); err != nil {
				result = err
			}
		}
	})
	return result
}
func (s *Service) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return s.Shutdown(ctx)
}

func (s *Service) Status() Status {
	if s == nil {
		return Status{}
	}
	s.mu.RLock()
	lastError := s.lastError
	s.mu.RUnlock()
	st := Status{Enabled: s.config.Enabled, RemoteEnabled: s.config.RemoteEnabled, LocalHealthy: s.healthy.Load(), StartedAt: s.started, QueueDepth: len(s.queue), QueueBytes: s.queuedBytes.Load(), DroppedRecords: s.dropped.Load(), WriteFailures: s.writeFailures.Load(), ExportFailures: s.exportFailures.Load(), LastError: lastError, Config: s.config}
	if n := s.lastCommit.Load(); n > 0 {
		st.LastCommitAt = timePtr(time.Unix(0, n).UTC())
	}
	if n := s.lastExport.Load(); n > 0 {
		st.LastExportAt = timePtr(time.Unix(0, n).UTC())
	}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if info, err := os.Stat(s.config.Path + suffix); err == nil {
			st.StorageBytes += info.Size()
		}
	}
	if s.db != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		var n sql.NullInt64
		if s.db.QueryRowContext(ctx, "SELECT MIN(start_ns) FROM obs_traces").Scan(&n) == nil && n.Valid {
			st.EffectiveTraceFrom = timePtr(time.Unix(0, n.Int64).UTC())
		}
		if s.db.QueryRowContext(ctx, "SELECT MIN(bucket_ns) FROM obs_metric_buckets").Scan(&n) == nil && n.Valid {
			st.EffectiveMetricFrom = timePtr(time.Unix(0, n.Int64).UTC())
		}
	}
	return st
}

func (s *Service) visible(ctx context.Context, scopes []Scope) (map[string]bool, error) {
	s.mu.RLock()
	checker := s.checker
	s.mu.RUnlock()
	result := map[string]bool{}
	need := []Scope{}
	seen := map[string]bool{}
	for _, scope := range scopes {
		if scope.Empty() {
			result[scope.Key()] = true
		} else if !seen[scope.Key()] {
			need = append(need, scope)
			seen[scope.Key()] = true
		}
	}
	if len(need) == 0 {
		return result, nil
	}
	if checker == nil {
		return nil, ErrUnavailable
	}
	checked, err := checker(ctx, need)
	if err != nil {
		return nil, ErrUnavailable
	}
	for key, exists := range checked {
		result[key] = exists
	}
	return result, nil
}

func (s *Service) warnWrite(err error) {
	s.writeFailures.Add(1)
	s.healthy.Store(false)
	s.setError("部分诊断数据未能保存")
	if s.writeFailures.Load() == 1 || s.writeFailures.Load()%100 == 0 {
		slog.Warn("部分诊断数据未能保存，业务继续运行", "component", "observability", "failure_count", s.writeFailures.Load())
		_ = fmt.Sprint(err)
	}
}
