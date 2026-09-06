import type { ObservationMetricSeries, ObservationSpan } from '../../types/observability';

export const OBSERVATION_OPEN_EVENT = 'nocode:open-run-trace';
export const OBSERVATION_CAPTURE_EVENT = 'nocode:observation-capture-changed';
const OBSERVATION_CAPTURE_KEY = 'nocode.observability.capture-next-detail';

export function nextRunDetailCaptureEnabled() {
  try { return globalThis.sessionStorage?.getItem(OBSERVATION_CAPTURE_KEY) === '1'; }
  catch { return false; }
}

export function setNextRunDetailCapture(enabled: boolean) {
  try {
    if (enabled) globalThis.sessionStorage?.setItem(OBSERVATION_CAPTURE_KEY, '1');
    else globalThis.sessionStorage?.removeItem(OBSERVATION_CAPTURE_KEY);
  } catch { /* 会话存储不可用时保持默认摘要。 */ }
  globalThis.dispatchEvent?.(new Event(OBSERVATION_CAPTURE_EVENT));
}

// 详情授权只消费一次；后续消息恢复结构化摘要。
export function consumeNextRunDiagnostics(): { capture: 'summary' | 'detail' } {
  const detail = nextRunDetailCaptureEnabled();
  if (detail) setNextRunDetailCapture(false);
  return { capture: detail ? 'detail' : 'summary' };
}
export const observationStatusLabel = (status: string) => ({ running: '进行中', completed: '成功', succeeded: '成功', ok: '成功', failed: '失败', error: '失败', cancelled: '已取消', interrupted: '已中断', unknown: '结果未知' }[status] || status);
export const observationCoverageLabel = (coverage: string) => ({ recording: '记录中', complete: '记录完整', partial: '记录不完整', unavailable: '无记录', expired: '详情已过期' }[coverage] || coverage);
export const observationPurposeLabel = (purpose: string) => ({ chat: '聊天', compaction: '上下文压缩', compression: '上下文压缩', memory_extract: '记忆提取', memory_consolidate: '记忆整理', internal_agent: '内部任务', team_naming: '团队命名', model_test: '连接测试', http: 'HTTP' }[purpose] || purpose || '未分类');
export const observationMetricLabel = (name: string) => ({ 'nocode.run.calls': '运行次数', 'nocode.run.duration': '运行耗时', 'nocode.run.queue.duration': '排队耗时', 'nocode.llm.calls': '模型请求次数', 'nocode.llm.duration': '模型请求耗时', 'nocode.llm.first_output.duration': '首个有效输出耗时', 'nocode.llm.first_text.duration': '首个可见文本耗时', 'nocode.llm.usage_known': '提供完整用量的请求', 'nocode.llm.tokens.input': '输入 token', 'nocode.llm.tokens.output': '输出 token', 'nocode.llm.tokens.cache_read': '其中缓存 token', 'nocode.llm.tokens.reasoning': '其中推理 token', 'nocode.tool.calls': '工具逻辑调用次数', 'nocode.tool.duration': '工具完整耗时', 'nocode.tool.execution.calls': '工具实际执行次数', 'nocode.tool.execution.duration': '工具实际执行耗时', 'nocode.permission.calls': '权限申请次数', 'nocode.permission.duration': '审批等待耗时', 'nocode.compaction.calls': '压缩次数', 'nocode.compaction.duration': '压缩耗时', 'nocode.job.calls': '后台任务次数', 'nocode.job.duration': '后台任务耗时', 'nocode.http.calls': 'HTTP 请求次数', 'nocode.http.duration': 'HTTP 请求耗时' }[name] || name);
export const observationNumber = (value: number | null | undefined) => value == null || !Number.isFinite(value) ? '未提供' : value.toLocaleString('zh-CN', { maximumFractionDigits: 2 });
export function observationDuration(ms: number | undefined) {
  if (ms === undefined || !Number.isFinite(ms)) return '未提供';
  if (ms < 1000) return `${Math.round(ms)} ms`;
  if (ms < 60000) return `${(ms / 1000).toFixed(2)} s`;
  return `${Math.floor(ms / 60000)}分${Math.round(ms % 60000 / 1000)}秒`;
}
export function observationDate(value?: string) {
  return value && Number.isFinite(Date.parse(value)) && !value.startsWith('0001-') ? new Date(value).toLocaleString('zh-CN', { hour12: false }) : '未提供';
}
export function mergeObservationSpans(current: ObservationSpan[], incoming: ObservationSpan[]) {
  const byId = new Map(current.map(span => [span.spanId, span]));
  for (const span of incoming) {
    const previous = byId.get(span.spanId);
    if (!previous || span.lastSequence >= previous.lastSequence) byId.set(span.spanId, span);
  }
  return [...byId.values()];
}

// 不按完成事件顺序排列；真实开始时间决定同级瀑布顺序，分页缺父节点时仍保留记录。
export function observationTree(spans: ObservationSpan[], collapsed: ReadonlySet<string>) {
  const byId = new Map(spans.map(span => [span.spanId, span]));
  const children = new Map<string, ObservationSpan[]>();
  for (const span of spans) {
    const parent = span.parentSpanId && byId.has(span.parentSpanId) && span.parentSpanId !== span.spanId ? span.parentSpanId : '';
    children.set(parent, [...(children.get(parent) || []), span]);
  }
  for (const group of children.values()) group.sort((a, b) => Date.parse(a.startTime) - Date.parse(b.startTime) || a.spanId.localeCompare(b.spanId));
  const rows: { span: ObservationSpan; depth: number; hasChildren: boolean }[] = [];
  const seen = new Set<string>();
  const visit = (span: ObservationSpan, depth: number) => {
    if (seen.has(span.spanId)) return;
    seen.add(span.spanId);
    rows.push({ span, depth, hasChildren: children.has(span.spanId) });
    if (!collapsed.has(span.spanId)) for (const child of children.get(span.spanId) || []) visit(child, depth + 1);
  };
  for (const root of children.get('') || []) visit(root, 0);
  return rows;
}

export function observationBar(span: ObservationSpan, startMs: number, durationMs: number, now: number) {
  const left = Math.max(0, Math.min(100, (Date.parse(span.startTime) - startMs) / durationMs * 100));
  const end = span.endTime ? Date.parse(span.endTime) : span.coverage === 'recording' ? now : Date.parse(span.startTime);
  return { left: `${left}%`, width: `${Math.max(.3, Math.min(100 - left, Math.max(0, end - Date.parse(span.startTime)) / durationMs * 100))}%` };
}

export function metricAlignedData(series: ObservationMetricSeries[], percentile: 'value' | 'p50' | 'p95' = 'value') {
  const times = [...new Set(series.flatMap(item => item.points.map(point => Date.parse(point.time) / 1000)))].sort((a, b) => a - b);
  return [times, ...series.map(item => {
    const values = new Map(item.points.map(point => [Date.parse(point.time) / 1000, point[percentile]]));
    return times.map(time => values.get(time) ?? null);
  })];
}

export function openRunTrace(runId: string) {
  window.dispatchEvent(new CustomEvent(OBSERVATION_OPEN_EVENT, { detail: { runId } }));
}
