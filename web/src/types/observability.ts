export type DiagnosticsCapture = { capture: 'summary' | 'detail' };
export type ObservationCoverage = 'recording' | 'complete' | 'partial' | 'unavailable' | 'expired';
export type ObservationLink = { traceId: string; spanId: string };
export type ObservationUsage = { inputTokens: number | null; outputTokens: number | null; cacheReadTokens: number | null; reasoningTokens: number | null };
export type ObservationTrace = {
  traceId: string; rootSpanId: string; name: string; kind: string; purpose: string;
  runId?: string; turnId?: string; conversationId?: string; agentId?: string; jobId?: string;
  status: string; coverage: ObservationCoverage; startTime: string; endTime?: string; durationMs?: number;
  attributes: Record<string, unknown>; links?: ObservationLink[]; lastSequence: number;
};
export type ObservationSpan = Omit<ObservationTrace, 'rootSpanId'> & {
  spanId: string; parentSpanId?: string; usage?: ObservationUsage; capture: string; detailExpiresAt: string;
};
export type ObservationDetail = {
  span: ObservationSpan; detailStatus: string;
  details: { kind: string; value: unknown; truncated: boolean; expiresAt: string }[];
};
export type ObservationFact = { sequence: number; factId: string; traceId: string; spanId: string; type: string; occurredAt: string; span?: ObservationSpan; name?: string; attributes?: Record<string, unknown> };
export type ObservationEvents = { events: ObservationFact[]; lastSequence: number; hasMore: boolean; resetRequired: boolean };
export type ObservationSnapshot = { trace: ObservationTrace; spans: ObservationSpan[]; nextCursor?: string; lastSequence: number };
export type ObservationFilters = { from?: string; to?: string; runId?: string; conversationId?: string; kind?: string; status?: string; purpose?: string; model?: string; agentId?: string; cursor?: string; limit?: number };
export type ObservationConfig = { enabled: boolean; remoteEnabled: boolean; detailRetentionDays: number; traceRetentionDays: number; metricRetentionDays: number; maxStorageMiB: number };
export type ObservationStatus = {
  enabled: boolean; remoteEnabled: boolean; localHealthy: boolean; startedAt: string;
  queueDepth: number; queueBytes: number; droppedRecords: number; writeFailures: number; exportFailures: number;
  lastCommitAt?: string; lastExportAt?: string; storageBytes: number; effectiveTraceFrom?: string; effectiveMetricFrom?: string;
  config: ObservationConfig;
};
export type ObservationMetricPoint = { time: string; value: number; count: number; sum: number; p50?: number; p95?: number };
export type ObservationMetricSeries = { name: string; unit: string; attributes: Record<string, string>; points: ObservationMetricPoint[] };
export type ObservationMetrics = { from: string; to: string; bucketSeconds: number; series: ObservationMetricSeries[] };
