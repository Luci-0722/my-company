import { renderToStaticMarkup } from 'react-dom/server';
import { ObservabilityPanel, ObservationSettings } from './ObservabilityPanel';
import { TraceView } from './TraceView';
import { TimelineProcess } from '../TimelineProcess';
import { ChatTimeline } from '../ChatTimeline';
import { createComposerQueuedMessage } from '../../composerQueue';
import { observationQuery } from '../../api/observability';
import { observationRequest } from '../../api/observability';
import { createContextCompressionRun, createMessage, createPendingInput, createSelfReviewRun } from '../../api/client';
import { consumeNextRunDiagnostics, mergeObservationSpans, metricAlignedData, nextRunDetailCaptureEnabled, observationBar, observationCoverageLabel, observationDuration, observationNumber, observationTree, setNextRunDetailCapture } from './helpers';
import type { ObservationSpan } from '../../types/observability';

function assert(condition: unknown, message: string): asserts condition { if (!condition) throw new Error(message); }
const span = (id: string, start: number, duration: number, parentSpanId = ''): ObservationSpan => ({
  traceId: 'trace-1', spanId: id, parentSpanId, name: id, kind: 'tool', purpose: 'chat', status: 'succeeded', coverage: 'complete',
  startTime: new Date(start).toISOString(), endTime: new Date(start + duration).toISOString(), durationMs: duration,
  attributes: {}, lastSequence: 1, capture: 'summary', detailExpiresAt: new Date(start + 86400000).toISOString(),
});
const root = span('root', 0, 1000);
const slow = span('slow', 100, 800, 'root');
const fast = span('fast', 200, 100, 'root');
const rows = observationTree([fast, root, slow], new Set());
assert(rows.map(row => row.span.spanId).join(',') === 'root,slow,fast', '瀑布应按真实开始时间排序，不得使用完成事件顺序');
assert(rows[1].depth === 1 && rows[2].depth === 1, '并行工具必须保留同级层次');
assert(observationTree([fast, root, slow], new Set(['root'])).length === 1, '折叠父节点应隐藏子树');
assert(observationTree([fast], new Set())[0]?.span.spanId === 'fast', '分页暂缺父节点时仍应展示阶段');
const newer = { ...fast, lastSequence: 3, status: 'failed' };
assert(mergeObservationSpans([newer], [fast])[0].status === 'failed', '重复或乱序增量不能覆盖较新终态');
assert(mergeObservationSpans([fast], [newer, newer]).length === 1, '重复事件不能重复显示 span');
assert(observationNumber(null) === '未提供' && observationNumber(undefined) === '未提供', '未知 token 不得显示为零');
assert(observationNumber(0) === '0', '可信零值必须正常显示');
assert(observationDuration(undefined) === '未提供', '不可靠耗时不得伪造');
assert(observationCoverageLabel('recording') === '记录中'
  && observationCoverageLabel('complete') === '记录完整'
  && observationCoverageLabel('partial') === '记录不完整'
  && observationCoverageLabel('unavailable') === '无记录'
  && observationCoverageLabel('expired') === '详情已过期', '记录完整性必须使用用户可理解的状态文案');
assert(observationBar(fast, 0, 1000, 2000).left === '20%', '瀑布起点应使用真实开始时间');
assert(observationBar({ ...fast, coverage: 'partial', endTime: undefined, durationMs: undefined }, 0, 1000, 900000).width === '0.3%', '中断后未知结束时间不能画成持续执行到当前时间');
const aligned = metricAlignedData([
  { name: 'usage', unit: '{token}', attributes: {}, points: [{ time: new Date(1000).toISOString(), value: 0, count: 1, sum: 0 }] },
  { name: 'usage', unit: '{token}', attributes: {}, points: [{ time: new Date(2000).toISOString(), value: 4, count: 1, sum: 4 }] },
]);
assert(JSON.stringify(aligned) === '[[1,2],[0,null],[null,4]]', '图表必须对齐真实时间，缺失点保留 null 而不是补零');
const missingP95 = metricAlignedData([{ name: 'duration', unit: 's', attributes: {}, points: [{ time: new Date(1000).toISOString(), value: 1, count: 1, sum: 1 }] }], 'p95');
assert(missingP95[1][0] === null, '未提供百分位不能使用均值冒充');
assert(observationQuery({ model: 'a/b', cursor: 'x+y', status: '', limit: 50 }) === 'model=a%2Fb&cursor=x%2By&limit=50', '查询参数必须编码且忽略空过滤条件');
assert(observationQuery({ conversationId: 'team/a+b', agentId: 'employee/1' }) === 'conversationId=team%2Fa%2Bb&agentId=employee%2F1', '团队和员工观测过滤条件必须独立编码');
const queued = createComposerQueuedMessage({ conversationId: 'conv', agentId: 'agent', text: '问候', attachments: [], diagnostics: { capture: 'detail' } });
assert(queued.diagnostics?.capture === 'detail', '排队消息必须保留本次详情选择');
assert(createComposerQueuedMessage({ conversationId: 'conv', agentId: 'agent', text: '下一条', attachments: [] }).diagnostics?.capture === 'summary', '后续消息不能继承详情选择');
const captureMemory = new Map<string, string>();
Object.defineProperty(globalThis, 'sessionStorage', { configurable: true, value: { getItem: (key: string) => captureMemory.get(key) ?? null, setItem: (key: string, value: string) => captureMemory.set(key, value), removeItem: (key: string) => captureMemory.delete(key) } });
setNextRunDetailCapture(true);
assert(nextRunDetailCaptureEnabled(), '公司管理应能开启下一次详情采集');
assert(consumeNextRunDiagnostics().capture === 'detail' && !nextRunDetailCaptureEnabled(), '详情授权必须只消费一次并自动关闭');
assert(consumeNextRunDiagnostics().capture === 'summary', '下一条消息必须恢复结构化摘要');
const markup = renderToStaticMarkup(<ObservabilityPanel />);
assert(markup.includes('运行记录') && markup.includes('Metrics') && markup.includes('采集设置'), '公司诊断页必须提供记录、指标和设置');
assert(markup.includes('data-autosave-scope="ignore"'), '诊断过滤器不能触发公司设置自动保存');
assert(renderToStaticMarkup(<ObservationSettings status={null} onError={() => {}} />).includes('下一次消息记录诊断详情'), '详情采集入口必须位于公司管理的运行诊断设置中');
assert(!markup.includes('<canvas'), '没有指标时不得构造装饰性图表');
const teamMarkup = renderToStaticMarkup(<ObservabilityPanel teamScope={{ conversationId: 'conversation-1', teamName: '产品团队', agents: [{ id: 'agent-1', name: '苏晚', title: '团队负责人' }, { id: 'agent-2', name: '小林' }] }} />);
assert(teamMarkup.includes('团队运行记录') && teamMarkup.includes('产品团队 · 仅显示当前团队的观测数据'), '团队工作区应明确展示当前团队的运行记录范围');
assert(teamMarkup.includes('全部员工') && teamMarkup.includes('苏晚 · 团队负责人') && teamMarkup.includes('小林'), '团队观测页必须能按成员姓名筛选');
assert(teamMarkup.includes('data-observation-conversation="conversation-1"'), '团队观测页必须绑定当前会话作用域');
assert(teamMarkup.indexOf('时间') < teamMarkup.indexOf('筛选记录') && teamMarkup.includes('清除筛选'), '团队观测的时间与刷新应位于标题操作区，筛选区应具有独立层级');
assert(!teamMarkup.includes('可查询的 Trace 从'), '团队观测页不应展示内部数据保留起点提示');
assert(!teamMarkup.includes('Metrics') && !teamMarkup.includes('采集设置'), '团队页不得把公司级匿名 Metrics 或采集设置伪装成团队数据');
const traceMarkup = renderToStaticMarkup(<TraceView traceId="trace-1" onBack={() => {}} onOpenTrace={() => {}} onError={() => {}} />);
assert(traceMarkup.includes('自动更新') && traceMarkup.includes('连接中') && !traceMarkup.includes('自动跟随'), 'Trace 增量开关和连接状态必须使用用户能区分的文案');
const timeline = renderToStaticMarkup(<TimelineProcess process={{ id: 'process', runId: 'run-1', status: 'completed', entries: [] }} />);
assert(timeline.includes('>观测</button>') && timeline.includes('timeline-trace-link'), '聊天处理详情必须具有按钮形态的观测入口');
const plainReply = renderToStaticMarkup(<ChatTimeline items={[{ kind: 'message', id: 'reply', role: 'assistant', content: '已完成', runId: 'run-plain', responseCompleted: true }]} />);
assert(plainReply.includes('>观测</button>') && plainReply.includes('message-copy-button idle message-trace-link') && !plainReply.includes('查看 Trace'), '纯文本回复的“观测”入口必须复用“复制”按钮样式');

async function requestContracts() {
  const originalFetch = globalThis.fetch;
  const bodies: { diagnostics?: { capture: string } }[] = [];
  globalThis.fetch = async (_input, init) => {
    bodies.push(JSON.parse(String(init?.body || '{}')));
    return new Response(JSON.stringify({ message: { id: 'message-1' }, run: { id: 'run-1' } }), { status: 200 });
  };
  try {
    await createMessage('conv', 'agent', '本次', [], '', 'full_access', [], { capture: 'detail' });
    await createMessage('conv', 'agent', '后续');
    await createPendingInput('conv', 'agent', '排队', [], '', 'full_access', [], { capture: 'detail' });
    await createContextCompressionRun('conv', 'agent', '', { capture: 'detail' });
    await createSelfReviewRun('conv', 'agent', '', '', { capture: 'detail' });
    assert(bodies.map(body => body.diagnostics?.capture).join(',') === 'detail,summary,detail,detail,detail', '普通、排队、压缩、自审请求应传递本次诊断选项，后续默认恢复摘要');
    globalThis.fetch = async () => new Response('Error: secret at /private/credentials', { status: 500 });
    let message = '';
    try { await observationRequest('/api/observability/status'); } catch (error) { message = (error as Error).message; }
    assert(message.includes('请稍后重试') && !message.includes('secret') && !message.includes('/private'), '诊断全局错误不得回显后端内部文本');
  } finally { globalThis.fetch = originalFetch; }
}
void requestContracts();
