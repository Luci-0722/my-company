package domain

const (
	DiagnosticCaptureSummary = "summary"
	DiagnosticCaptureDetail  = "detail"
)

// Diagnostics 记录用户在提交这一次任务前选择的诊断采集级别。
type Diagnostics struct {
	Capture string `json:"capture" yaml:"capture"`
}

// Normalized 返回单次采集的明确级别；未选择详情时始终为摘要。
func (d Diagnostics) Normalized() Diagnostics {
	if d.Capture != DiagnosticCaptureDetail {
		d.Capture = DiagnosticCaptureSummary
	}
	return d
}

// TraceOrigin 只持久化触发链路的 traceparent，不携带 baggage 或请求凭据。
type TraceOrigin struct {
	Traceparent string `json:"traceparent,omitempty" yaml:"traceparent,omitempty"`
}

// ObservabilitySettings 保存本地诊断及可选远程导出设置，导出凭据仅通过环境变量提供。
type ObservabilitySettings struct {
	Enabled             *bool `json:"enabled" yaml:"enabled"`
	RemoteEnabled       bool  `json:"remoteEnabled" yaml:"remoteEnabled"`
	DetailRetentionDays int   `json:"detailRetentionDays" yaml:"detailRetentionDays"`
	TraceRetentionDays  int   `json:"traceRetentionDays" yaml:"traceRetentionDays"`
	MetricRetentionDays int   `json:"metricRetentionDays" yaml:"metricRetentionDays"`
	MaxStorageMiB       int   `json:"maxStorageMiB" yaml:"maxStorageMiB"`
}

// DefaultObservabilitySettings 返回本地优先、默认只保存摘要的诊断设置。
func DefaultObservabilitySettings() ObservabilitySettings {
	enabled := true
	return ObservabilitySettings{Enabled: &enabled, DetailRetentionDays: 7, TraceRetentionDays: 30, MetricRetentionDays: 90, MaxStorageMiB: 1024}
}

// NormalizeObservabilitySettings 为未配置的独立诊断设置填入默认值。
func NormalizeObservabilitySettings(settings ObservabilitySettings) ObservabilitySettings {
	defaults := DefaultObservabilitySettings()
	if settings.Enabled == nil {
		settings.Enabled = defaults.Enabled
	}
	if settings.DetailRetentionDays == 0 {
		settings.DetailRetentionDays = defaults.DetailRetentionDays
	}
	if settings.TraceRetentionDays == 0 {
		settings.TraceRetentionDays = defaults.TraceRetentionDays
	}
	if settings.MetricRetentionDays == 0 {
		settings.MetricRetentionDays = defaults.MetricRetentionDays
	}
	if settings.MaxStorageMiB == 0 {
		settings.MaxStorageMiB = defaults.MaxStorageMiB
	}
	return settings
}
