package observability

import (
	"context"
	"errors"
	"net"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

type telemetryMetrics struct {
	mu         sync.Mutex
	meter      metric.Meter
	counters   map[string]metric.Float64Counter
	histograms map[string]metric.Float64Histogram
	gauges     map[string]metric.Float64Gauge
}

func remoteAttributeAllowed(key string) bool {
	switch key {
	case "gen_ai.provider.name", "gen_ai.operation.name", "gen_ai.request.model", "gen_ai.response.model", "gen_ai.request.reasoning.level", "gen_ai.response.finish_reasons", "error.type", "http.route", "http.request.method", "http.response.status_code",
		"nocode.iteration", "nocode.attempt", "nocode.execution_attempt", "nocode.tool_name", "nocode.permission_allowed", "nocode.first_output_ms", "nocode.first_text_ms", "nocode.headers_ms", "nocode.request_duration_ms", "nocode.usage_available", "nocode.queue_wait_ms", "nocode.retry_delay_ms", "nocode.message_count", "nocode.tool_count", "nocode.context_tokens_before", "nocode.context_tokens_after":
		return true
	default:
		return false
	}
}

func validateOTLPEndpoints() error {
	found := false
	hasRemote := false
	for _, key := range []string{"OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "OTEL_EXPORTER_OTLP_METRICS_ENDPOINT"} {
		value := os.Getenv(key)
		if value == "" {
			continue
		}
		found = true
		u, err := url.Parse(value)
		if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return errors.New("OTLP 地址无效")
		}
		ip := net.ParseIP(u.Hostname())
		loopback := u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())
		if !loopback {
			hasRemote = true
		}
		if u.Scheme == "https" {
			continue
		}
		if u.Scheme != "http" || !loopback {
			return errors.New("远程 OTLP 必须使用 HTTPS")
		}
	}
	if !found {
		return errors.New("远程导出需要显式配置 OTLP 地址")
	}
	if os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" && (os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") == "" || os.Getenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT") == "") {
		return errors.New("Trace 和 Metrics 均需要显式配置 OTLP 地址")
	}
	// SDK 会在 URL 解析后应用 INSECURE 环境变量，必须阻止遗留配置将 HTTPS 降为明文。
	if hasRemote {
		for _, key := range []string{"OTEL_EXPORTER_OTLP_INSECURE", "OTEL_EXPORTER_OTLP_TRACES_INSECURE", "OTEL_EXPORTER_OTLP_METRICS_INSECURE"} {
			if insecure, _ := strconv.ParseBool(os.Getenv(key)); insecure {
				return errors.New("远程 OTLP 不允许 INSECURE 覆盖 HTTPS")
			}
		}
	}
	for _, key := range []string{"OTEL_EXPORTER_OTLP_PROTOCOL", "OTEL_EXPORTER_OTLP_TRACES_PROTOCOL", "OTEL_EXPORTER_OTLP_METRICS_PROTOCOL"} {
		if v := os.Getenv(key); v != "" && v != "http/protobuf" {
			return errors.New("仅支持 OTLP HTTP protobuf")
		}
	}
	return nil
}

func (s *Service) initTelemetry() error {
	r := resource.NewSchemaless(attribute.String("service.name", "nocode"), attribute.String("service.version", s.config.Version), attribute.String("service.instance.id", uuid.NewString()), attribute.String("os.type", runtime.GOOS), attribute.String("host.arch", runtime.GOARCH))
	tpOpts := []sdktrace.TracerProviderOption{sdktrace.WithResource(r), sdktrace.WithSampler(sdktrace.AlwaysSample()), sdktrace.WithRawSpanLimits(sdktrace.SpanLimits{AttributeValueLengthLimit: 256, AttributeCountLimit: 64, EventCountLimit: 64, LinkCountLimit: 32, AttributePerEventCountLimit: 16, AttributePerLinkCountLimit: 8})}
	s.reader = sdkmetric.NewManualReader()
	mpOpts := []sdkmetric.Option{sdkmetric.WithResource(r), sdkmetric.WithReader(s.reader), sdkmetric.WithCardinalityLimit(1000)}
	var exportErr error
	if s.config.RemoteEnabled {
		exportErr = validateOTLPEndpoints()
		if exportErr == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			traceExporter, err := otlptracehttp.New(ctx, otlptracehttp.WithTimeout(3*time.Second), otlptracehttp.WithRetry(otlptracehttp.RetryConfig{Enabled: true, InitialInterval: time.Second, MaxInterval: time.Second, MaxElapsedTime: 3 * time.Second}))
			if err != nil {
				exportErr = err
			} else {
				tpOpts = append(tpOpts, sdktrace.WithBatcher(&statusTraceExporter{SpanExporter: traceExporter, service: s}, sdktrace.WithMaxQueueSize(2048), sdktrace.WithMaxExportBatchSize(256), sdktrace.WithBatchTimeout(time.Second), sdktrace.WithExportTimeout(3*time.Second)))
			}
			metricExporter, err := otlpmetrichttp.New(ctx, otlpmetrichttp.WithTimeout(3*time.Second), otlpmetrichttp.WithRetry(otlpmetrichttp.RetryConfig{Enabled: true, InitialInterval: time.Second, MaxInterval: time.Second, MaxElapsedTime: 3 * time.Second}))
			if err != nil {
				exportErr = err
			} else {
				mpOpts = append(mpOpts, sdkmetric.WithReader(sdkmetric.NewPeriodicReader(&statusMetricExporter{Exporter: metricExporter, service: s}, sdkmetric.WithInterval(15*time.Second), sdkmetric.WithTimeout(3*time.Second))))
			}
		}
	}
	s.tp = sdktrace.NewTracerProvider(tpOpts...)
	s.tracer = s.tp.Tracer("nocode/observability")
	s.mp = sdkmetric.NewMeterProvider(mpOpts...)
	s.metrics = &telemetryMetrics{meter: s.mp.Meter("nocode/observability"), counters: map[string]metric.Float64Counter{}, histograms: map[string]metric.Float64Histogram{}, gauges: map[string]metric.Float64Gauge{}}
	return exportErr
}

type statusTraceExporter struct {
	sdktrace.SpanExporter
	service *Service
}

func (e *statusTraceExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	err := e.SpanExporter.ExportSpans(ctx, spans)
	e.service.exportResult(err)
	return err
}

type statusMetricExporter struct {
	sdkmetric.Exporter
	service *Service
}

func (e *statusMetricExporter) Export(ctx context.Context, data *metricdata.ResourceMetrics) error {
	err := e.Exporter.Export(ctx, data)
	e.service.exportResult(err)
	return err
}
func (s *Service) exportResult(err error) {
	if err != nil {
		s.exportFailures.Add(1)
		s.setError("远程观测暂时不可用，本地记录不受影响")
	} else {
		s.lastExport.Store(time.Now().UnixNano())
	}
}

func (s *Service) recordMetrics(r SpanRecord) {
	for _, m := range measurements(r) {
		s.recordMeasurement(m)
	}
}

func (s *Service) recordMeasurement(m measurement) {
	if s.metrics == nil {
		return
	}
	dims := s.boundedDimensions(m.name, m.dimensions)
	attrs := []attribute.KeyValue{}
	for key, value := range dims {
		attrs = append(attrs, attribute.String(key, value))
	}
	metrics := s.metrics
	metrics.mu.Lock()
	if m.histogram {
		instrument := metrics.histograms[m.name]
		if instrument == nil {
			instrument, _ = metrics.meter.Float64Histogram(m.name, metric.WithUnit(m.unit), metric.WithExplicitBucketBoundaries(DurationBounds...))
			metrics.histograms[m.name] = instrument
		}
		metrics.mu.Unlock()
		if instrument != nil {
			instrument.Record(context.Background(), m.value, metric.WithAttributes(attrs...))
		}
	} else {
		instrument := metrics.counters[m.name]
		if instrument == nil {
			instrument, _ = metrics.meter.Float64Counter(m.name, metric.WithUnit(m.unit))
			metrics.counters[m.name] = instrument
		}
		metrics.mu.Unlock()
		if instrument != nil {
			instrument.Add(context.Background(), m.value, metric.WithAttributes(attrs...))
		}
	}
}

func (s *Service) collectSystem() {
	if s.metrics == nil {
		return
	}
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	values := []struct {
		name, unit string
		value      float64
	}{
		{"nocode.system.heap", "By", float64(stats.HeapAlloc)},
		{"nocode.system.goroutines", "{goroutine}", float64(runtime.NumGoroutine())},
		{"nocode.system.gc.cycles", "{cycle}", float64(stats.NumGC)},
		{"nocode.system.gc.pause", "s", float64(stats.PauseTotalNs) / float64(time.Second)},
		{"nocode.observability.queue", "{record}", float64(len(s.queue))},
		{"nocode.observability.dropped", "{record}", float64(s.dropped.Load())},
		{"nocode.observability.write_failures", "{error}", float64(s.writeFailures.Load())},
		{"nocode.observability.export_failures", "{error}", float64(s.exportFailures.Load())},
		{"nocode.run.active", "{run}", float64(s.activeRuns.Load())},
		{"nocode.llm.active", "{call}", float64(s.activeModels.Load())},
		{"nocode.tool.active", "{execution}", float64(s.activeTools.Load())},
		{"nocode.http.stream.active", "{connection}", float64(s.activeStreams.Load())},
	}
	for _, v := range values {
		s.metrics.mu.Lock()
		gauge := s.metrics.gauges[v.name]
		if gauge == nil {
			gauge, _ = s.metrics.meter.Float64Gauge(v.name, metric.WithUnit(v.unit))
			s.metrics.gauges[v.name] = gauge
		}
		s.metrics.mu.Unlock()
		if gauge != nil {
			gauge.Record(context.Background(), v.value)
		}
	}
	// ManualReader 只用于系统采样；业务历史只能从已提交事实聚合，不能二次计数。
	var data metricdata.ResourceMetrics
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := s.reader.Collect(ctx, &data); err != nil {
		return
	}
	if s.db == nil {
		return
	}
	if err := s.ensureStorageCapacity(ctx, 32<<10); err != nil {
		s.warnWrite(err)
		return
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		s.warnWrite(err)
		return
	}
	defer tx.Rollback()
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			if !strings.HasPrefix(m.Name, "nocode.system.") && !strings.HasPrefix(m.Name, "nocode.observability.") && !strings.HasSuffix(m.Name, ".active") {
				continue
			}
			if gauge, ok := m.Data.(metricdata.Gauge[float64]); ok {
				for _, point := range gauge.DataPoints {
					if err = s.addMetric(ctx, tx, measurement{m.Name, m.Unit, map[string]string{}, point.Value, false, point.Time}); err != nil {
						s.warnWrite(err)
						return
					}
				}
			}
		}
	}
	used, err := logicalStorageBytes(ctx, tx)
	if err != nil || used > int64(s.config.MaxStorageMiB)<<20 {
		if err == nil {
			err = errStorageCapacity
		}
		s.warnWrite(err)
		return
	}
	if err = tx.Commit(); err != nil {
		s.warnWrite(err)
	}
}
