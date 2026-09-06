// Package observability 提供不影响业务结果的本地诊断与 OpenTelemetry 观测。
package observability

import (
	"context"
	"time"
)

// Config 是进程启动时冻结的非敏感观测配置。导出凭据仅从标准环境变量读取。
type Config struct {
	Path                string `json:"-"`
	Version             string `json:"-"`
	Enabled             bool   `json:"enabled"`
	RemoteEnabled       bool   `json:"remoteEnabled"`
	DetailRetentionDays int    `json:"detailRetentionDays"`
	TraceRetentionDays  int    `json:"traceRetentionDays"`
	MetricRetentionDays int    `json:"metricRetentionDays"`
	MaxStorageMiB       int    `json:"maxStorageMiB"`
	QueueSize           int    `json:"-"`
	QueueBytes          int64  `json:"-"`
}

func DefaultConfig(path string) Config {
	return Config{Path: path, Enabled: true, DetailRetentionDays: 7, TraceRetentionDays: 30, MetricRetentionDays: 90, MaxStorageMiB: 1024, QueueSize: 4096, QueueBytes: 32 << 20}
}

// Scope 指向业务库中仍然存在的对象；空作用域用于独立系统任务。
type Scope struct {
	RunID          string `json:"runId,omitempty"`
	TurnID         string `json:"turnId,omitempty"`
	ConversationID string `json:"conversationId,omitempty"`
}

func (s Scope) Key() string { return s.RunID + "|" + s.TurnID + "|" + s.ConversationID }
func (s Scope) Empty() bool { return s.RunID == "" && s.TurnID == "" && s.ConversationID == "" }

type ScopeChecker func(context.Context, []Scope) (map[string]bool, error)

type Link struct {
	TraceID string `json:"traceId"`
	SpanID  string `json:"spanId"`
}

// Meta 仅承载关联和结构化属性，正文必须走 Detail。
type Meta struct {
	Kind           string
	Purpose        string
	RunID          string
	TurnID         string
	ConversationID string
	AgentID        string
	JobID          string
	Capture        string
	Root           bool
	Attributes     map[string]any
	Links          []Link
}

type Usage struct {
	InputTokens     *int64 `json:"inputTokens"`
	OutputTokens    *int64 `json:"outputTokens"`
	CacheReadTokens *int64 `json:"cacheReadTokens"`
	ReasoningTokens *int64 `json:"reasoningTokens"`
}

type Outcome struct {
	Status    string
	ErrorType string
	Usage     *Usage
}

type SpanRecord struct {
	TraceID      string `json:"traceId"`
	SpanID       string `json:"spanId"`
	ParentSpanID string `json:"parentSpanId,omitempty"`
	Name         string `json:"name"`
	Kind         string `json:"kind"`
	Purpose      string `json:"purpose"`
	Scope
	AgentID         string         `json:"agentId,omitempty"`
	JobID           string         `json:"jobId,omitempty"`
	Status          string         `json:"status"`
	Coverage        string         `json:"coverage"`
	StartTime       time.Time      `json:"startTime"`
	EndTime         *time.Time     `json:"endTime,omitempty"`
	DurationMS      *float64       `json:"durationMs,omitempty"`
	Attributes      map[string]any `json:"attributes"`
	Usage           *Usage         `json:"usage,omitempty"`
	Links           []Link         `json:"links,omitempty"`
	LastSequence    int64          `json:"lastSequence"`
	Capture         string         `json:"capture"`
	DetailExpiresAt time.Time      `json:"detailExpiresAt"`
}

type TraceRecord struct {
	TraceID    string `json:"traceId"`
	RootSpanID string `json:"rootSpanId"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
	Purpose    string `json:"purpose"`
	Scope
	AgentID      string         `json:"agentId,omitempty"`
	JobID        string         `json:"jobId,omitempty"`
	Status       string         `json:"status"`
	Coverage     string         `json:"coverage"`
	StartTime    time.Time      `json:"startTime"`
	EndTime      *time.Time     `json:"endTime,omitempty"`
	DurationMS   *float64       `json:"durationMs,omitempty"`
	Attributes   map[string]any `json:"attributes"`
	Links        []Link         `json:"links,omitempty"`
	LastSequence int64          `json:"lastSequence"`
}

type Fact struct {
	Sequence   int64          `json:"sequence"`
	FactID     string         `json:"factId"`
	TraceID    string         `json:"traceId"`
	SpanID     string         `json:"spanId"`
	Type       string         `json:"type"`
	OccurredAt time.Time      `json:"occurredAt"`
	Span       *SpanRecord    `json:"span,omitempty"`
	Name       string         `json:"name,omitempty"`
	Attributes map[string]any `json:"attributes,omitempty"`
}

type DetailRecord struct {
	Kind      string    `json:"kind"`
	Value     any       `json:"value"`
	Truncated bool      `json:"truncated"`
	ExpiresAt time.Time `json:"expiresAt"`
}
type SpanDetail struct {
	Span         SpanRecord     `json:"span"`
	Details      []DetailRecord `json:"details"`
	DetailStatus string         `json:"detailStatus"`
}

type TraceFilter struct {
	From, To                                                             time.Time
	Status, Purpose, Model, AgentID, RunID, ConversationID, Kind, Cursor string
	Limit                                                                int
}
type TracePage struct {
	Traces     []TraceRecord `json:"traces"`
	NextCursor string        `json:"nextCursor,omitempty"`
}
type SpanPage struct {
	Spans      []SpanRecord `json:"spans"`
	NextCursor string       `json:"nextCursor,omitempty"`
}
type TraceSnapshot struct {
	Trace        TraceRecord  `json:"trace"`
	Spans        []SpanRecord `json:"spans"`
	NextCursor   string       `json:"nextCursor,omitempty"`
	LastSequence int64        `json:"lastSequence"`
}
type EventPage struct {
	Events        []Fact `json:"events"`
	LastSequence  int64  `json:"lastSequence"`
	HasMore       bool   `json:"hasMore"`
	ResetRequired bool   `json:"resetRequired"`
}
type MetricFilter struct {
	From, To      time.Time
	BucketSeconds int
	GroupBy       string
}
type MetricPoint struct {
	Time  time.Time `json:"time"`
	Value float64   `json:"value"`
	Count int64     `json:"count"`
	Sum   float64   `json:"sum"`
	P50   *float64  `json:"p50,omitempty"`
	P95   *float64  `json:"p95,omitempty"`
}
type MetricSeries struct {
	Name       string            `json:"name"`
	Unit       string            `json:"unit"`
	Attributes map[string]string `json:"attributes"`
	Points     []MetricPoint     `json:"points"`
}
type MetricsResult struct {
	From          time.Time      `json:"from"`
	To            time.Time      `json:"to"`
	BucketSeconds int            `json:"bucketSeconds"`
	Series        []MetricSeries `json:"series"`
}

type Status struct {
	Enabled             bool       `json:"enabled"`
	RemoteEnabled       bool       `json:"remoteEnabled"`
	LocalHealthy        bool       `json:"localHealthy"`
	StartedAt           time.Time  `json:"startedAt"`
	QueueDepth          int        `json:"queueDepth"`
	QueueBytes          int64      `json:"queueBytes"`
	DroppedRecords      int64      `json:"droppedRecords"`
	WriteFailures       int64      `json:"writeFailures"`
	ExportFailures      int64      `json:"exportFailures"`
	LastCommitAt        *time.Time `json:"lastCommitAt,omitempty"`
	LastExportAt        *time.Time `json:"lastExportAt,omitempty"`
	LastError           string     `json:"lastError,omitempty"`
	StorageBytes        int64      `json:"storageBytes"`
	EffectiveTraceFrom  *time.Time `json:"effectiveTraceFrom,omitempty"`
	EffectiveMetricFrom *time.Time `json:"effectiveMetricFrom,omitempty"`
	Config              Config     `json:"config"`
}
