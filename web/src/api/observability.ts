import type { ObservationConfig, ObservationDetail, ObservationEvents, ObservationFilters, ObservationMetrics, ObservationSnapshot, ObservationSpan, ObservationStatus, ObservationTrace } from '../types/observability';

const API_BASE = import.meta.env?.VITE_NOCODE_API_BASE ?? '';

// 诊断接口的错误不展示服务端原文，避免路径、内部错误或凭据进入全局提示。
export async function observationRequest<T>(path: string, options?: RequestInit): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, options);
  if (!response.ok) throw new Error(response.status === 403 ? '运行诊断仅能从本机应用访问。' : response.status === 404 ? '诊断记录不存在或已清理，请刷新列表。' : '暂时无法读取运行诊断，请稍后重试。');
  return response.json() as Promise<T>;
}

export function observationQuery(values: Record<string, string | number | undefined>) {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(values)) if (value !== undefined && value !== '') params.set(key, String(value));
  return params.toString();
}

export const listObservationTraces = (filters: ObservationFilters, signal?: AbortSignal) => observationRequest<{ traces: ObservationTrace[]; nextCursor?: string }>(`/api/observability/traces?${observationQuery(filters)}`, { signal });
export const loadObservationTrace = (id: string, signal?: AbortSignal) => observationRequest<ObservationSnapshot>(`/api/observability/traces/${encodeURIComponent(id)}`, { signal });
export const listObservationSpans = (id: string, after: string, signal?: AbortSignal) => observationRequest<{ spans: ObservationSpan[]; nextCursor?: string }>(`/api/observability/traces/${encodeURIComponent(id)}/spans?${observationQuery({ after, limit: 500 })}`, { signal });
export const loadObservationSpan = (id: string, spanId: string, signal?: AbortSignal) => observationRequest<ObservationDetail>(`/api/observability/traces/${encodeURIComponent(id)}/spans/${encodeURIComponent(spanId)}`, { signal });
export const loadObservationEvents = (id: string, after: number, signal?: AbortSignal) => observationRequest<ObservationEvents>(`/api/observability/traces/${encodeURIComponent(id)}/events?${observationQuery({ after, limit: 500 })}`, { signal });
export const loadObservationStatus = (signal?: AbortSignal) => observationRequest<ObservationStatus>('/api/observability/status', { signal });
export const loadObservationMetrics = (filters: { from: string; to: string; groupBy?: string; bucketSeconds?: number }, signal?: AbortSignal) => observationRequest<ObservationMetrics>(`/api/observability/metrics?${observationQuery(filters)}`, { signal });
export const loadObservationSettings = () => observationRequest<{ settings: ObservationConfig; restartRequired: boolean }>('/api/settings/observability');
export const saveObservationSettings = (settings: ObservationConfig) => observationRequest<{ settings: ObservationConfig; restartRequired: boolean }>('/api/settings/observability', { method: 'PUT', headers: { 'content-type': 'application/json' }, body: JSON.stringify(settings) });
export const observationStreamURL = (id: string, after: number) => `${API_BASE}/api/observability/traces/${encodeURIComponent(id)}/stream?after=${after}`;
