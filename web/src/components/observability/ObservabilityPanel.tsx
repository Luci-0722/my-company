import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import type uPlot from 'uplot';
import { listObservationTraces, loadObservationMetrics, loadObservationSettings, loadObservationStatus, saveObservationSettings } from '../../api/observability';
import type { ObservationConfig, ObservationFilters, ObservationMetricSeries, ObservationMetrics, ObservationStatus, ObservationTrace } from '../../types/observability';
import { metricAlignedData, nextRunDetailCaptureEnabled, OBSERVATION_CAPTURE_EVENT, OBSERVATION_OPEN_EVENT, observationCoverageLabel, observationDate, observationDuration, observationMetricLabel, observationNumber, observationPurposeLabel, observationStatusLabel, setNextRunDetailCapture } from './helpers';
import { TraceView } from './TraceView';

export type TeamObservationScope = {
  conversationId: string;
  teamName: string;
  agents: ReadonlyArray<{ id: string; name: string; title?: string }>;
};
type Props = { runId?: string; teamScope?: TeamObservationScope };
type TimeRange = { from: string; to: string };
const presetRange = (days: number): TimeRange => ({ from: new Date(Date.now() - days * 86400000).toISOString(), to: new Date().toISOString() });
const errorText = (error: unknown) => error instanceof Error && error.message.startsWith('运行诊断仅') ? error.message : '运行诊断暂时不可用，请稍后重试。';
const defaultTraceFilters = () => ({ kind: 'execution', status: '', purpose: '', model: '', agentId: '' });

export function ObservabilityPanel({ runId, teamScope }: Props) {
  const [focusedRunId, setFocusedRunId] = useState(runId);
  const [tab, setTab] = useState<'traces' | 'metrics' | 'settings'>('traces');
  const [range, setRange] = useState<TimeRange>(() => presetRange(1));
  const [rangePreset, setRangePreset] = useState('1');
  const [filters, setFilters] = useState(defaultTraceFilters);
  const [traces, setTraces] = useState<ObservationTrace[]>([]);
  const [cursor, setCursor] = useState('');
  const [traceId, setTraceId] = useState('');
  const [status, setStatus] = useState<ObservationStatus | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [revision, setRevision] = useState(0);
  const onError = useCallback((message: string) => setError(message), []);
  const query = useMemo<ObservationFilters>(() => ({
    ...filters,
    ...(focusedRunId ? { runId: focusedRunId, ...presetRange(365) } : range),
    ...(teamScope?.conversationId ? { conversationId: teamScope.conversationId } : {}),
    limit: 50,
  }), [filters, range, focusedRunId, teamScope?.conversationId]);
  const agentNames = useMemo(() => new Map(teamScope?.agents.map(agent => [agent.id, agent.name]) || []), [teamScope?.agents]);
  const queryVersion = useRef(query);
  queryVersion.current = query;

  useEffect(() => {
    const controller = new AbortController();
    const update = (reportError = false) => loadObservationStatus(controller.signal).then(setStatus).catch(error => { if (!controller.signal.aborted && reportError) setError(errorText(error)); });
    void update(true);
    const timer = window.setInterval(() => void update(), 15000);
    return () => { controller.abort(); window.clearInterval(timer); };
  }, [revision]);

  useEffect(() => {
    const controller = new AbortController();
    setLoading(true); setCursor(''); setTraces([]);
    listObservationTraces(query, controller.signal).then(page => {
      setTraces(page.traces || []); setCursor(page.nextCursor || '');
      if (focusedRunId && page.traces?.length === 1) setTraceId(page.traces[0].traceId);
    }).catch(error => { if (!controller.signal.aborted) setError(errorText(error)); }).finally(() => { if (!controller.signal.aborted) setLoading(false); });
    return () => controller.abort();
  }, [query, revision, focusedRunId]);

  async function loadMore() {
    setLoading(true);
    try {
      const page = await listObservationTraces({ ...query, cursor });
      if (queryVersion.current !== query) return;
      setTraces(current => [...current, ...(page.traces || []).filter(trace => !current.some(item => item.traceId === trace.traceId))]); setCursor(page.nextCursor || '');
    } catch (error) { setError(errorText(error)); }
    finally { setLoading(false); }
  }

  function selectRange(next: TimeRange) { setFocusedRunId(undefined); setRange(next); setRangePreset('custom'); setTraceId(''); setTab('traces'); }
  const teamFiltersChanged = filters.kind !== 'execution' || Boolean(filters.status || filters.purpose || filters.model || filters.agentId);

  return <div className={`obs-panel ${teamScope ? 'obs-team-panel' : ''}`} data-autosave-scope="ignore" data-observation-conversation={teamScope?.conversationId}>
    <div className="obs-heading">
      <div>
        <h3>{teamScope ? '团队运行记录' : '运行诊断'}</h3>
        {teamScope && <p>{teamScope.teamName} · 仅显示当前团队的观测数据</p>}
      </div>
      <div className="obs-heading-actions">
        {teamScope && !focusedRunId && <>
          <label className="obs-heading-range">时间<select value={rangePreset} onChange={event => { setRangePreset(event.target.value); if (event.target.value !== 'custom') setRange(presetRange(Number(event.target.value))); }}><option value="0.0416667">最近 1 小时</option><option value="1">最近 24 小时</option><option value="7">最近 7 天</option><option value="30">最近 30 天</option><option value="90">最近 90 天</option>{rangePreset === 'custom' && <option value="custom">图表选区</option>}</select></label>
          <span className="obs-heading-dates">{observationDate(range.from)} — {observationDate(range.to)}</span>
        </>}
        <button type="button" onClick={() => { if (rangePreset !== 'custom') setRange(presetRange(Number(rangePreset))); setRevision(value => value + 1); }}>刷新</button>
      </div>
    </div>
    {!teamScope && <div className="obs-tabs" role="tablist" aria-label="运行诊断视图">
      <button type="button" role="tab" aria-selected={tab === 'traces'} onClick={() => setTab('traces')}>运行记录</button>
      <button type="button" role="tab" aria-selected={tab === 'metrics'} onClick={() => setTab('metrics')}>Metrics</button>
      <button type="button" role="tab" aria-selected={tab === 'settings'} onClick={() => setTab('settings')}>采集设置</button>
    </div>}
    {!teamScope && (tab === 'metrics' || tab === 'traces' && !traceId && !focusedRunId) && <div className="obs-toolbar obs-range">
      <label>时间<select value={rangePreset} onChange={event => { setRangePreset(event.target.value); if (event.target.value !== 'custom') setRange(presetRange(Number(event.target.value))); }}><option value="0.0416667">最近 1 小时</option><option value="1">最近 24 小时</option><option value="7">最近 7 天</option><option value="30">最近 30 天</option><option value="90">最近 90 天</option>{rangePreset === 'custom' && <option value="custom">图表选区</option>}</select></label>
      <span>{observationDate(range.from)} — {observationDate(range.to)}</span>
    </div>}
    {tab === 'traces' && (traceId ? <TraceView key={traceId} traceId={traceId} onBack={() => setTraceId('')} onOpenTrace={setTraceId} onError={onError} /> : <>
      {focusedRunId && <p className="obs-notice">当前运行：<code>{focusedRunId}</code></p>}
      <section className={teamScope ? 'obs-team-filter-section' : undefined} aria-label={teamScope ? '筛选团队运行记录' : undefined}>
        {teamScope && <div className="obs-filter-heading"><strong>筛选记录</strong><button type="button" disabled={!teamFiltersChanged} onClick={() => setFilters(defaultTraceFilters())}>清除筛选</button></div>}
        <div className={`obs-filters ${teamScope ? 'obs-team-filters' : ''}`}>
          {teamScope && <label>员工<select aria-label="观测员工" value={filters.agentId} onChange={event => setFilters(current => ({ ...current, agentId: event.target.value }))}><option value="">全部员工</option>{teamScope.agents.map(agent => <option key={agent.id} value={agent.id}>{agent.name}{agent.title ? ` · ${agent.title}` : ''}</option>)}</select></label>}
          <label>类型<select value={filters.kind} onChange={event => setFilters(current => ({ ...current, kind: event.target.value }))}><option value="execution">后端执行</option><option value="http">HTTP 请求</option><option value="">全部</option></select></label>
          <label>结果<select value={filters.status} onChange={event => setFilters(current => ({ ...current, status: event.target.value }))}><option value="">全部</option>{['running', 'succeeded', 'failed', 'cancelled', 'interrupted'].map(value => <option key={value} value={value}>{observationStatusLabel(value)}</option>)}</select></label>
          <label>用途<input placeholder="如 chat、compaction" value={filters.purpose} onChange={event => setFilters(current => ({ ...current, purpose: event.target.value }))} /></label>
          <label>模型<input placeholder="实际模型名" value={filters.model} onChange={event => setFilters(current => ({ ...current, model: event.target.value }))} /></label>
          {!teamScope && <label>员工<input placeholder="员工 ID" value={filters.agentId} onChange={event => setFilters(current => ({ ...current, agentId: event.target.value }))} /></label>}
        </div>
      </section>
      {teamScope && <div className="obs-list-heading"><strong>运行记录</strong><span>{loading ? '正在读取…' : `${traces.length} 条`}</span></div>}
      <div className="obs-table-scroll"><table className="obs-table"><thead><tr><th>开始时间</th>{teamScope && <th>员工</th>}<th>运行 / 用途</th><th>结果</th><th>耗时</th><th>采集情况</th></tr></thead><tbody>
        {traces.map(trace => <tr key={trace.traceId}>
          <td>{observationDate(trace.startTime)}</td>
          {teamScope && <td><strong className="obs-agent-name">{trace.agentId ? agentNames.get(trace.agentId) || '未知员工' : '系统'}</strong>{trace.agentId && !agentNames.has(trace.agentId) && <div className="obs-muted">{trace.agentId}</div>}</td>}
          <td><button type="button" onClick={() => setTraceId(trace.traceId)}>{trace.name}</button><div className="obs-muted">{observationPurposeLabel(trace.purpose)}{!teamScope && trace.agentId ? ` · ${trace.agentId}` : ''}</div></td>
          <td>{observationStatusLabel(trace.status)}</td><td>{observationDuration(trace.durationMs)}</td><td>{observationCoverageLabel(trace.coverage)}</td>
        </tr>)}
      </tbody></table></div>
      {!traces.length && <p className="obs-empty">{loading ? '正在读取运行记录…' : status?.enabled === false ? '本地观测已关闭，可在公司管理的观测设置中开启。' : focusedRunId ? '本次运行没有可用 Trace，可能发生在采集开启之前，或记录已清理。' : teamScope ? '当前团队在此时间范围内没有运行记录。' : '此时间范围没有运行记录。'}</p>}
      {cursor && <button type="button" className="obs-more" disabled={loading} onClick={() => void loadMore()}>{loading ? '正在加载…' : '加载更多运行'}</button>}
    </>)}
    {tab === 'metrics' && <MetricsView range={range} revision={revision} onSelectRange={selectRange} onError={onError} />}
    {tab === 'settings' && <ObservationSettings status={status} onError={onError} />}
    {status && tab !== 'settings' && <div className="obs-health" role="status">本地：{status.enabled ? status.localHealthy ? '正常' : '写入异常，业务仍会继续' : '关闭'} · 远程：{status.remoteEnabled ? status.exportFailures ? '有导出失败' : '已开启' : '关闭'} · 待写 {status.queueDepth} · 丢弃 {status.droppedRecords} · 最近落盘 {observationDate(status.lastCommitAt)}</div>}
    {error && <ObservationError message={error} onClose={() => setError('')} />}
  </div>;
}

function MetricsView({ range, revision, onSelectRange, onError }: { range: TimeRange; revision: number; onSelectRange: (range: TimeRange) => void; onError: (message: string) => void }) {
  const [metrics, setMetrics] = useState<ObservationMetrics | null>(null);
  const [summary, setSummary] = useState<ObservationMetrics | null>(null);
  const [groupBy, setGroupBy] = useState('purpose');
  const [metricName, setMetricName] = useState('');
  const [percentile, setPercentile] = useState<'value' | 'p50' | 'p95'>('value');
  const [loading, setLoading] = useState(false);
  useEffect(() => {
    const controller = new AbortController();
    setLoading(true); setMetrics(null); setSummary(null);
    const minutes = (Date.parse(range.to) - Date.parse(range.from)) / 60000;
    const bucketSeconds = minutes > 30 * 1440 ? 86400 : minutes > 1440 ? 3600 : minutes > 60 ? 300 : 60;
    const requested = loadObservationMetrics({ ...range, groupBy, bucketSeconds }, controller.signal);
    Promise.all([requested, groupBy === 'status' ? requested : loadObservationMetrics({ ...range, groupBy: 'status', bucketSeconds }, controller.signal)]).then(([next, overview]) => {
      setMetrics(next); setSummary(overview); setMetricName(current => next.series?.some(series => series.name === current) ? current : next.series?.[0]?.name || '');
    }).catch(error => { if (!controller.signal.aborted) onError(errorText(error)); }).finally(() => { if (!controller.signal.aborted) setLoading(false); });
    return () => controller.abort();
  }, [range, revision, groupBy, onError]);
  const names = [...new Set(metrics?.series?.map(series => series.name) || [])];
  const series = useMemo(() => metrics?.series?.filter(series => series.name === metricName) || [], [metrics, metricName]);
  const histogram = series.some(item => item.points.some(point => point.p50 !== undefined));
  const sum = (name: string, status?: string) => summary?.series?.filter(item => item.name === name && (!status || item.attributes.status === status)).reduce((total, item) => total + item.points.reduce((total, point) => total + point.sum, 0), 0) ?? 0;
  const runSuccess = sum('nocode.run.calls', 'succeeded');
  const runFailure = sum('nocode.run.calls', 'failed');
  const llmCalls = sum('nocode.llm.calls');
  return <section className="obs-metrics" aria-label="Metrics">
    {summary?.series?.length ? <dl className="obs-facts">
      <div><dt>结束运行</dt><dd>{observationNumber(sum('nocode.run.calls'))}</dd></div>
      <div><dt>运行成功率</dt><dd>{runSuccess + runFailure > 0 ? `${(runSuccess / (runSuccess + runFailure) * 100).toFixed(1)}%` : '未提供'}</dd></div>
      <div><dt>取消运行</dt><dd>{observationNumber(sum('nocode.run.calls', 'cancelled'))}</dd></div>
      <div><dt>模型请求</dt><dd>{observationNumber(llmCalls)}</dd></div>
      <div><dt>usage 覆盖率</dt><dd>{llmCalls > 0 ? `${(sum('nocode.llm.usage_known') / llmCalls * 100).toFixed(1)}%` : '未提供'}</dd></div>
      <div><dt>工具调用</dt><dd>{observationNumber(sum('nocode.tool.calls'))}</dd></div>
    </dl> : null}
    <div className="obs-toolbar">
      <label>指标<select value={metricName} onChange={event => { setMetricName(event.target.value); setPercentile('value'); }}>{names.map(name => <option key={name} value={name}>{observationMetricLabel(name)}</option>)}</select></label>
      <label>分组<select value={groupBy} onChange={event => setGroupBy(event.target.value)}><option value="">不分组</option><option value="purpose">用途</option><option value="model">模型</option><option value="tool">工具</option><option value="status">结果</option></select></label>
      {histogram && <label>数值<select value={percentile} onChange={event => setPercentile(event.target.value as typeof percentile)}><option value="value">均值</option><option value="p50">p50</option><option value="p95">p95</option></select></label>}
    </div>
    {loading ? <p className="obs-empty">正在读取聚合指标…</p> : !series.length ? <p className="obs-empty">此时间范围尚无指标，不会用零值代替未采集的数据。</p> : <>
      <MetricChart series={series} percentile={histogram ? percentile : 'value'} onSelectRange={onSelectRange} onError={onError} />
      <p className="obs-muted">拖动图表选择时间范围，可查看对应运行。{histogram ? '百分位来自合并的直方图桶，为近似值。' : ''}空缺表示未采集，不等于零。</p>
      <div className="obs-table-scroll"><table className="obs-table"><thead><tr><th>分组</th><th>数据点</th><th>最近数值{series[0]?.unit ? `（${series[0].unit}）` : ''}</th><th>最近时间</th></tr></thead><tbody>{series.map((item, index) => {
        const last = item.points.at(-1);
        return <tr key={index}><td>{Object.entries(item.attributes || {}).map(([key, value]) => `${key}=${value}`).join(' · ') || '全部'}</td><td>{item.points.length}</td><td>{observationNumber(last?.[histogram ? percentile : 'value'])}</td><td>{observationDate(last?.time)}</td></tr>;
      })}</tbody></table></div>
    </>}
    <p className="obs-muted">匿名聚合包含已删除会话的历史消耗。缓存及推理 token 为输入/输出的子集；未提供 usage 的请求不按零消耗处理。</p>
  </section>;
}

function MetricChart({ series, percentile, onSelectRange, onError }: { series: ObservationMetricSeries[]; percentile: 'value' | 'p50' | 'p95'; onSelectRange: (range: TimeRange) => void; onError: (message: string) => void }) {
  const element = useRef<HTMLDivElement>(null);
  const selectRef = useRef(onSelectRange);
  selectRef.current = onSelectRange;
  useEffect(() => {
    const target = element.current;
    if (!target) return;
    let cancelled = false;
    let chart: uPlot | undefined;
    let resize: ResizeObserver | undefined;
    void import('uplot').then(({ default: Plot }) => {
      if (cancelled) return;
      const colors = ['#b94a3f', '#4f7a5b', '#75658d', '#a8683f', '#3f7f8c', '#68635b'];
      chart = new Plot({
        width: Math.max(300, target.clientWidth), height: 280,
        series: [{}, ...series.map((item, index) => ({ label: Object.values(item.attributes || {}).join(' / ') || item.name, stroke: colors[index % colors.length], width: 1.5, spanGaps: false, value: (_: uPlot, value: number | null) => value === null ? '未提供' : `${observationNumber(value)} ${item.unit}` }))],
        axes: [{ stroke: '#68635b', grid: { show: false } }, { stroke: '#68635b', grid: { stroke: '#e8e3d9', width: 1 } }],
        cursor: { drag: { x: true, y: false, setScale: false } },
        hooks: { setSelect: [(plot: uPlot) => {
          if (plot.select.width < 3) return;
          const from = plot.posToVal(plot.select.left, 'x');
          const to = plot.posToVal(plot.select.left + plot.select.width, 'x');
          if (Number.isFinite(from) && Number.isFinite(to) && to > from) selectRef.current({ from: new Date(from * 1000).toISOString(), to: new Date(to * 1000).toISOString() });
        }] },
      }, metricAlignedData(series, percentile) as uPlot.AlignedData, target);
      resize = new ResizeObserver(() => chart?.setSize({ width: Math.max(300, target.clientWidth), height: 280 })); resize.observe(target);
    }).catch(() => { if (!cancelled) onError('指标图表加载失败，请刷新后重试。'); });
    return () => { cancelled = true; resize?.disconnect(); chart?.destroy(); };
  }, [series, percentile, onError]);
  return <div className="obs-chart" ref={element} aria-label="指标时间图，拖动选择时间范围" />;
}

export function ObservationSettings({ status, onError }: { status: ObservationStatus | null; onError: (message: string) => void }) {
  const [settings, setSettings] = useState<ObservationConfig | null>(null);
  const [saving, setSaving] = useState(false);
  const [restart, setRestart] = useState(false);
  const [captureNext, setCaptureNext] = useState(nextRunDetailCaptureEnabled);
  useEffect(() => { let active = true; loadObservationSettings().then(result => { if (active) { setSettings(result.settings); setRestart(result.restartRequired); } }).catch(error => { if (active) onError(errorText(error)); }); return () => { active = false; }; }, [onError]);
  useEffect(() => {
    const update = () => setCaptureNext(nextRunDetailCaptureEnabled());
    window.addEventListener(OBSERVATION_CAPTURE_EVENT, update);
    return () => window.removeEventListener(OBSERVATION_CAPTURE_EVENT, update);
  }, []);
  async function save() {
    if (!settings) return;
    setSaving(true);
    try { const result = await saveObservationSettings(settings); setSettings(result.settings); setRestart(result.restartRequired); }
    catch { onError('保存采集设置失败，请检查输入后重试。'); }
    finally { setSaving(false); }
  }
  return <section className="obs-settings" aria-label="采集设置">
    <div className="obs-capture-once">
      <label className="obs-checkbox"><input type="checkbox" checked={captureNext} onChange={event => setNextRunDetailCapture(event.target.checked)} />下一次消息记录诊断详情</label>
      <p className="obs-muted">仅对下一次发送产生的运行生效，发送后自动关闭。会额外保存脱敏后的模型输入输出和工具详情，默认保留 {settings?.detailRetentionDays ?? status?.config.detailRetentionDays ?? 7} 天。</p>
      <p className="obs-muted">脱敏不能保证识别所有敏感内容；不排查问题时请保持关闭。</p>
    </div>
    {!settings ? <p>正在读取采集设置…</p> : <>
      <label className="obs-checkbox"><input type="checkbox" checked={settings.enabled} onChange={event => setSettings({ ...settings, enabled: event.target.checked })} />启用本地观测</label>
      <label className="obs-checkbox"><input type="checkbox" checked={settings.remoteEnabled} onChange={event => setSettings({ ...settings, remoteEnabled: event.target.checked })} />允许导出元数据到配置的 OTLP 服务</label>
      <p className="obs-muted">导出默认关闭。OTLP 地址和凭据由启动环境配置；不会上传模型正文、工具参数或本地文件内容。</p>
      <div className="obs-settings-fields">{([['detailRetentionDays', '详情保留天数'], ['traceRetentionDays', 'Trace 保留天数'], ['metricRetentionDays', '指标保留天数'], ['maxStorageMiB', '本地逻辑配额（MiB）']] as const).map(([key, label]) => <label key={key}>{label}<input type="number" min={1} step={1} value={settings[key]} onChange={event => setSettings({ ...settings, [key]: Number(event.target.value) })} /></label>)}</div>
      <button type="button" disabled={saving || [settings.detailRetentionDays, settings.traceRetentionDays, settings.metricRetentionDays, settings.maxStorageMiB].some(value => !Number.isInteger(value) || value < 1) || settings.detailRetentionDays > settings.traceRetentionDays || settings.traceRetentionDays > settings.metricRetentionDays || settings.metricRetentionDays > 365 || settings.maxStorageMiB < 64 || settings.maxStorageMiB > 10240} onClick={() => void save()}>{saving ? '正在保存…' : '保存设置'}</button>
      <p className="obs-muted">详情保留天数 ≤ Trace 保留天数 ≤ 指标保留天数（最多 365 天）；配额为 64–10240 MiB。</p>
      {restart && <p role="status">设置已保存，下次启动应用生效。</p>}
      <p className="obs-muted">默认仅保存结构化摘要；磁盘配额不足时可能提前清理。此数据库没有额外加密。</p>
    </>}
    {status && <dl className="obs-facts">
      <div><dt>文件大小</dt><dd>{observationNumber(status.storageBytes / 1048576)} MiB</dd></div><div><dt>排队字节</dt><dd>{observationNumber(status.queueBytes)}</dd></div>
      <div><dt>写入失败</dt><dd>{status.writeFailures}</dd></div><div><dt>导出失败</dt><dd>{status.exportFailures}</dd></div>
      <div><dt>本次进程启动</dt><dd>{observationDate(status.startedAt)}</dd></div><div><dt>最近成功导出</dt><dd>{observationDate(status.lastExportAt)}</dd></div>
      <div><dt>Trace 历史起点</dt><dd>{observationDate(status.effectiveTraceFrom)}</dd></div><div><dt>Metrics 历史起点</dt><dd>{observationDate(status.effectiveMetricFrom)}</dd></div>
    </dl>}
  </section>;
}

function ObservationError({ message, onClose }: { message: string; onClose: () => void }) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => { ref.current?.showModal(); }, []);
  return createPortal(<dialog className="obs-error-dialog" ref={ref} onCancel={onClose} onKeyDown={event => { if (event.key === 'Escape') event.stopPropagation(); }} aria-labelledby="obs-error-title"><h3 id="obs-error-title">运行诊断暂时不可用</h3><p>{message}</p><button type="button" onClick={onClose}>知道了</button></dialog>, document.body);
}

// 通过独立弹窗打开 Trace，不切换公司管理页，也不卸载聊天和它的滚动容器。
export function ObservationDialogHost() {
  const [runId, setRunId] = useState('');
  const dialog = useRef<HTMLDialogElement>(null);
  const opener = useRef<HTMLElement | null>(null);
  useEffect(() => {
    const open = (event: Event) => {
      const value = (event as CustomEvent<{ runId: string }>).detail?.runId;
      if (value) { opener.current = document.activeElement as HTMLElement | null; setRunId(value); }
    };
    window.addEventListener(OBSERVATION_OPEN_EVENT, open);
    return () => window.removeEventListener(OBSERVATION_OPEN_EVENT, open);
  }, []);
  useEffect(() => { if (runId) dialog.current?.showModal(); }, [runId]);
  const close = () => { dialog.current?.close(); setRunId(''); opener.current?.focus({ preventScroll: true }); };
  return runId ? createPortal(<dialog className="obs-dialog" ref={dialog} onCancel={event => { event.preventDefault(); close(); }} onKeyDown={event => { if (event.key === 'Escape') event.stopPropagation(); }} aria-label="运行诊断"><div className="obs-dialog-top"><span>运行诊断</span><button type="button" onClick={close} aria-label="关闭运行诊断">×</button></div><ObservabilityPanel key={runId} runId={runId} /></dialog>, document.body) : null;
}
