import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useVirtualizer } from '@tanstack/react-virtual';
import { listObservationSpans, loadObservationSpan, loadObservationTrace, observationStreamURL } from '../../api/observability';
import type { ObservationDetail, ObservationEvents, ObservationSnapshot, ObservationSpan, ObservationTrace } from '../../types/observability';
import { mergeObservationSpans, observationBar, observationCoverageLabel, observationDate, observationDuration, observationNumber, observationPurposeLabel, observationStatusLabel, observationTree } from './helpers';

type Props = { traceId: string; onBack: () => void; onOpenTrace: (traceId: string) => void; onError: (message: string) => void };

export function TraceView({ traceId, onBack, onOpenTrace, onError }: Props) {
  const [snapshot, setSnapshot] = useState<ObservationSnapshot | null>(null);
  const [spans, setSpans] = useState<ObservationSpan[]>([]);
  const [cursor, setCursor] = useState('');
  const [selectedId, setSelectedId] = useState('');
  const [detail, setDetail] = useState<ObservationDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const [loadingMore, setLoadingMore] = useState(false);
  const [collapsed, setCollapsed] = useState<Set<string>>(new Set());
  const [follow, setFollow] = useState(true);
  const [connection, setConnection] = useState('正在连接');
  const [deleted, setDeleted] = useState(false);
  const [unavailable, setUnavailable] = useState(false);
  const [now, setNow] = useState(Date.now());
  const sequence = useRef(0);
  const container = useRef<HTMLDivElement>(null);
  const activeTrace = useRef(traceId);
  activeTrace.current = traceId;

  const applySnapshot = useCallback((next: ObservationSnapshot) => {
    setSnapshot(next);
    setSpans(next.spans || []);
    setCursor(next.nextCursor || '');
    sequence.current = next.lastSequence;
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    setSnapshot(null); setSpans([]); setDetail(null); setSelectedId(''); setDeleted(false); setUnavailable(false); setCollapsed(new Set()); sequence.current = 0;
    loadObservationTrace(traceId, controller.signal).then(applySnapshot).catch(error => {
      if (!controller.signal.aborted) { setUnavailable(true); onError(error.message); }
    });
    return () => controller.abort();
  }, [traceId, applySnapshot, onError]);

  useEffect(() => {
    if (!snapshot || deleted) return;
    const controller = new AbortController();
    let refreshing = false;
    let source: EventSource | undefined;
    const refresh = async () => {
      if (refreshing || controller.signal.aborted) return;
      refreshing = true;
      try { applySnapshot(await loadObservationTrace(traceId, controller.signal)); }
      catch { if (!controller.signal.aborted) setConnection('连接暂时中断，正在重试'); }
      finally { refreshing = false; }
    };
    const consume = async (page: ObservationEvents) => {
      if (controller.signal.aborted) return;
      if (page.resetRequired) { await reset(); return; }
      // 暂停只冻结常规增量；保留连接以接收删除通知，恢复时从已应用游标补读。
      if (!follow) return;
      const incoming = (page.events || []).flatMap(event => event.span ? [event.span] : []);
      setSpans(current => mergeObservationSpans(current, incoming));
      setSnapshot(current => {
        if (!current) return current;
        const root = incoming.filter(span => span.spanId === current.trace.rootSpanId && span.lastSequence >= current.trace.lastSequence).sort((a, b) => b.lastSequence - a.lastSequence)[0];
        return { ...current, trace: root ? { ...current.trace, ...root } : current.trace, lastSequence: Math.max(current.lastSequence, page.lastSequence) };
      });
      sequence.current = Math.max(sequence.current, page.lastSequence);
    };
    const reset = async () => {
      source?.close();
      await refresh();
      if (!controller.signal.aborted) connect();
    };
    const connect = () => {
      source = new EventSource(observationStreamURL(traceId, sequence.current));
      source.onopen = () => setConnection('实时更新');
      source.onerror = () => setConnection('连接暂时中断，正在重连');
      source.addEventListener('trace.changed', event => {
        try { void consume(JSON.parse((event as MessageEvent).data)).catch(() => setConnection('增量读取失败，正在重连')); }
        catch { void reset(); }
      });
      source.addEventListener('trace.reset', () => void reset());
      source.addEventListener('trace.deleted', () => {
        setDeleted(true); setSnapshot(null); setSpans([]); setDetail(null); setSelectedId(''); source?.close();
      });
    };
    connect();
    return () => { controller.abort(); source?.close(); };
  // 快照更新不能重复创建 SSE；同一个 trace 只维护一条连接。
  }, [traceId, Boolean(snapshot), follow, deleted, applySnapshot]);

  useEffect(() => {
    if (!snapshot || !follow || snapshot.trace.endTime) return;
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, [follow, snapshot?.trace.endTime, Boolean(snapshot)]);

  useEffect(() => {
    if (!selectedId || deleted) { setDetail(null); return; }
    const controller = new AbortController();
    setDetail(null); setDetailLoading(true);
    loadObservationSpan(traceId, selectedId, controller.signal).then(setDetail).catch(error => {
      if (!controller.signal.aborted) onError(error.message);
    }).finally(() => { if (!controller.signal.aborted) setDetailLoading(false); });
    return () => controller.abort();
  }, [traceId, selectedId, deleted, onError, spans.find(span => span.spanId === selectedId)?.lastSequence]);

  const rows = useMemo(() => observationTree(spans, collapsed), [spans, collapsed]);
  const virtual = useVirtualizer({ count: rows.length, getScrollElement: () => container.current, estimateSize: () => 38, overscan: 12 });
  const trace = snapshot?.trace;
  const start = trace ? Date.parse(trace.startTime) : 0;
  const observedEnds = spans.map(span => span.endTime ? Date.parse(span.endTime) : span.coverage === 'recording' ? now : Date.parse(span.startTime));
  const end = trace?.endTime ? Date.parse(trace.endTime) : trace?.coverage === 'recording' ? now : Math.max(start, ...observedEnds);
  const duration = Math.max(1, end - start, ...observedEnds.map(value => value - start));

  async function loadMore() {
    if (!cursor || loadingMore) return;
    setLoadingMore(true);
    try {
      const next = await listObservationSpans(traceId, cursor);
      if (activeTrace.current !== traceId) return;
      setSpans(current => mergeObservationSpans(current, next.spans || [])); setCursor(next.nextCursor || '');
    } catch (error) { onError(error instanceof Error ? error.message : '加载更多阶段失败，请稍后重试。'); }
    finally { setLoadingMore(false); }
  }

  return <section className="obs-trace-view" aria-label="Trace 详情">
    <div className="obs-toolbar">
      <button type="button" onClick={onBack}>← 运行记录</button>
      <strong>{trace?.name || 'Trace 详情'}</strong>
      <label className="obs-follow"><input type="checkbox" checked={follow} onChange={event => setFollow(event.target.checked)} />自动跟随</label>
      <span role="status">{follow ? connection : '已暂停，恢复后补读增量'}</span>
    </div>
    {deleted ? <p className="obs-empty">对应会话或诊断记录已删除。</p> : !trace ? <p className="obs-empty">{unavailable ? '记录不可用或已清理，请返回运行列表。' : '正在读取运行记录…'}</p> : <>
      <dl className="obs-facts">
        <div><dt>结果</dt><dd>{observationStatusLabel(trace.status)}</dd></div>
        <div><dt>采集</dt><dd>{observationCoverageLabel(trace.coverage)}</dd></div>
        <div><dt>用途</dt><dd>{observationPurposeLabel(trace.purpose)}</dd></div>
        <div><dt>耗时</dt><dd>{observationDuration(trace.durationMs ?? (!trace.endTime && trace.coverage === 'recording' ? end - start : undefined))}</dd></div>
        <div><dt>开始</dt><dd>{observationDate(trace.startTime)}</dd></div>
        <div><dt>Trace ID</dt><dd><code>{trace.traceId}</code></dd></div>
      </dl>
      {trace.coverage === 'partial' && <p className="obs-notice">部分观测记录缺失。耗时与执行结果请结合业务记录判断，缺失不代表没有执行。</p>}
      {trace.status === 'interrupted' && <p className="obs-notice">程序退出前未收到可靠终态，部分工具结果可能未知；这里不会自动重跑工具。</p>}
      <TraceLinks links={trace.links} onOpenTrace={onOpenTrace} />
      <div className="obs-waterfall-head"><span>阶段 · 已加载 {spans.length} 项</span><span>0<span>{observationDuration(duration)}</span></span><span>耗时</span></div>
      <div className="obs-waterfall" ref={container} role="tree" aria-label="执行阶段瀑布图" style={{ height: Math.min(380, Math.max(114, rows.length * 38)), maxHeight: '45vh' }}>
        <div style={{ height: virtual.getTotalSize(), position: 'relative' }}>
          {virtual.getVirtualItems().map(item => {
            const row = rows[item.index];
            const span = row.span;
            return <div key={span.spanId} role="treeitem" aria-level={row.depth + 1} aria-selected={selectedId === span.spanId} aria-expanded={row.hasChildren ? !collapsed.has(span.spanId) : undefined} className={`obs-span-row${selectedId === span.spanId ? ' selected' : ''}`} style={{ position: 'absolute', top: item.start, height: item.size, width: '100%' }}>
              <div className="obs-span-name" style={{ paddingLeft: 8 + Math.min(row.depth, 10) * 14 }}>
                {row.hasChildren ? <button type="button" aria-label={`${collapsed.has(span.spanId) ? '展开' : '折叠'} ${span.name}`} onClick={() => setCollapsed(current => { const next = new Set(current); next.has(span.spanId) ? next.delete(span.spanId) : next.add(span.spanId); return next; })}>{collapsed.has(span.spanId) ? '›' : '⌄'}</button> : <span className="obs-indent" />}
                <button type="button" title={`${span.name} · ${observationStatusLabel(span.status)}`} onClick={() => setSelectedId(span.spanId)}>{span.name}</button>
              </div>
              <button type="button" className="obs-span-track" aria-label={`查看 ${span.name}，${observationStatusLabel(span.status)}`} onClick={() => setSelectedId(span.spanId)}>
                <span className={`obs-span-bar status-${span.status}`} style={observationBar(span, start, duration, now)} />
              </button>
              <span className="obs-span-duration">{observationDuration(span.durationMs ?? (!span.endTime && span.coverage === 'recording' ? now - Date.parse(span.startTime) : undefined))}</span>
            </div>;
          })}
        </div>
      </div>
      {cursor && <button type="button" className="obs-more" onClick={() => void loadMore()} disabled={loadingMore}>{loadingMore ? '正在加载…' : '加载更多阶段'}</button>}
      {selectedId && <section className="obs-span-detail" aria-label="阶段详情">
        <div className="obs-toolbar"><strong>{detail?.span.name || '阶段详情'}</strong><button type="button" onClick={() => setSelectedId('')}>关闭详情</button></div>
        {detailLoading ? <p>正在读取…</p> : detail && <SpanDetails detail={detail} onOpenTrace={onOpenTrace} />}
      </section>}
    </>}
  </section>;
}

function TraceLinks({ links, onOpenTrace }: { links?: ObservationSpan['links']; onOpenTrace: (id: string) => void }) {
  const unique = [...new Map((links || []).map(link => [`${link.traceId}:${link.spanId}`, link])).values()];
  return unique.length ? <div className="obs-links">关联运行：{unique.map(link => <button type="button" key={`${link.traceId}:${link.spanId}`} onClick={() => onOpenTrace(link.traceId)}>{link.traceId.slice(0, 12)}</button>)}</div> : null;
}

function SpanDetails({ detail, onOpenTrace }: { detail: ObservationDetail; onOpenTrace: (id: string) => void }) {
  const { span } = detail;
  return <>
    <dl className="obs-facts">
      <div><dt>结果</dt><dd>{observationStatusLabel(span.status)}</dd></div>
      <div><dt>采集</dt><dd>{observationCoverageLabel(span.coverage)}</dd></div>
      <div><dt>开始</dt><dd>{observationDate(span.startTime)}</dd></div>
      <div><dt>结束</dt><dd>{observationDate(span.endTime)}</dd></div>
      {span.usage && <>
        <div><dt>输入 token</dt><dd>{observationNumber(span.usage.inputTokens)}</dd></div>
        <div><dt>输出 token</dt><dd>{observationNumber(span.usage.outputTokens)}</dd></div>
        <div><dt>其中缓存</dt><dd>{observationNumber(span.usage.cacheReadTokens)}</dd></div>
        <div><dt>其中推理</dt><dd>{observationNumber(span.usage.reasoningTokens)}</dd></div>
      </>}
    </dl>
    <dl className="obs-attributes">{Object.entries(span.attributes || {}).map(([key, value]) => <div key={key}><dt>{key}</dt><dd>{typeof value === 'string' ? value : JSON.stringify(value)}</dd></div>)}</dl>
    <TraceLinks links={span.links} onOpenTrace={onOpenTrace} />
    {detail.detailStatus === 'expired' ? <p>详情已过期；运行摘要仍保留。</p> : span.capture !== 'detail' ? <p>本次未开启正文详情。可在公司管理 → 运行诊断 → 采集设置中，为下一次消息开启。</p> : !detail.details?.length ? <p>尚无可用正文详情，可能仍在采集或记录缺失。</p> : detail.details.map((item, index) => <details className="obs-content" key={`${item.kind}:${index}`}>
      <summary>{item.kind}{item.truncated ? ' · 已截断' : ''} · 保留至 {observationDate(item.expiresAt)}</summary>
      <pre>{typeof item.value === 'string' ? item.value : JSON.stringify(item.value, null, 2)}</pre>
    </details>)}
  </>;
}
