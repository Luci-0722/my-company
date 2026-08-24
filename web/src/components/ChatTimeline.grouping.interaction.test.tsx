import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';

import type { TimelineItem } from '../types/events';
import { ChatTimeline, formatMessageTime, scrollTopAfterHistoryPrepend } from './ChatTimeline';
import { buildTimelineRenderEntries, type TimelineRenderEntry } from './chatTimelineGrouping';
import { TimelineActionLine } from './TimelineActionLine';
import { TimelineProcess } from './TimelineProcess';

function timelineActions(entries: TimelineRenderEntry[]) {
  return entries.flatMap((entry) => {
    if (entry.kind === 'action') return [entry];
    if (entry.kind !== 'process') return [];
    return entry.process.entries.filter((processEntry) => processEntry.kind === 'action');
  });
}

const items: TimelineItem[] = [
  { id: 'user', kind: 'message', role: 'user', content: '检查模块 2', createdAt: '2026-08-04T06:13:00.000Z' },
  { id: 'run-started', kind: 'run-boundary', phase: 'started', createdAt: '2026-08-04T06:13:01.000Z', runId: 'run-1', runStatus: 'running' },
  { id: 'commentary-1', kind: 'message', role: 'assistant', content: '我先检查仓库状态。', runId: 'run-1' },
  { id: 'thinking-1', kind: 'message', role: 'assistant', content: '先检查仓库状态。', thinkingContent: '先检查仓库状态。', showingThinking: true, runId: 'run-1' },
  { id: 'command', kind: 'tool', toolCallId: 'command', name: 'bash', status: 'completed', arguments: { command: 'git status --short' }, resultSummary: '工作区干净', runId: 'run-1' },
  { id: 'read', kind: 'tool', toolCallId: 'read', name: 'read', displayName: '读取文件', groupId: 'workspace_read', status: 'completed', arguments: { path: 'README.md' }, runId: 'run-1' },
  { id: 'external', kind: 'process-message', direction: 'injected', source: 'social_group_message', title: '群聊消息', summary: '模块 2 已经清理。', content: '模块 2 已经清理。', senderName: '苏晚', channel: '开发团队', inboxBatch: { id: 'batch-live', index: 0, size: 1 }, runId: 'run-1' },
  { id: 'thinking-2', kind: 'message', role: 'assistant', content: '反馈与本地检查一致。', thinkingContent: '反馈与本地检查一致。', showingThinking: true, runId: 'run-1' },
  { id: 'edit-tool', kind: 'tool', toolCallId: 'edit-1', name: 'edit', displayName: '编辑文件', groupId: 'workspace_write', status: 'completed', arguments: { path: 'internal/a.go' }, runId: 'run-1' },
  {
    id: 'file-1',
    kind: 'file',
    toolCallId: 'edit-1',
    path: 'internal/a.go',
    summary: '删除旧实现',
    diff: 'diff --git a/internal/a.go b/internal/a.go\n--- a/internal/a.go\n+++ b/internal/a.go\n-type Option struct {\n-  ID string\n+type Option struct {\n+  ID string\n+  Enabled bool',
    runId: 'run-1',
  },
  { id: 'file-2', kind: 'file', path: 'web/a.tsx', summary: '更新界面', runId: 'run-1' },
  { id: 'delivery', kind: 'process-message', toolCallId: 'hidden-send-tool', direction: 'outbound', source: 'direct', title: '已发送员工消息', summary: '已确认清理', content: '已确认清理，谢谢。', targetName: '苏晚', runId: 'run-1' },
  { id: 'hidden-send-tool', kind: 'tool', toolCallId: 'hidden-send-tool', name: 'send_message', status: 'completed', arguments: { content: '已确认清理，谢谢。' }, runId: 'run-1' },
  { id: 'final', kind: 'message', role: 'assistant', content: '模块 2 已清理完成。', responseCompleted: true, runId: 'run-1' },
  { id: 'run-completed', kind: 'run-boundary', phase: 'completed', createdAt: '2026-08-04T06:18:11.000Z', runId: 'run-1', runStatus: 'completed' },
  { id: 'empty', kind: 'message', role: 'assistant', content: '...', runId: 'run-1' },
];

const entries = buildTimelineRenderEntries(items);
const kinds = entries.map((entry) => entry.kind).join(',');
if (kinds !== 'message,process,message') {
  throw new Error(`处理过程时间线顺序不正确：${kinds}`);
}
const actions = timelineActions(entries);
if (!actions.some((entry) => entry.action.items.some((item) => item.id === 'read'))) {
  throw new Error('读取工具必须显示为语义动作');
}
if (actions.some((entry) => entry.action.items.some((item) => item.id === 'edit-tool' || item.id === 'hidden-send-tool'))) {
  throw new Error('已有文件变更或投递事件时不得重复显示原始工具调用');
}
if (entries.some((entry) => entry.kind === 'message' && entry.item.id === 'empty')) {
  throw new Error('空白或省略号 assistant 消息不得生成气泡');
}

const queuedTurnMarkup = renderToStaticMarkup(<ChatTimeline items={[
  { id: 'main-input', kind: 'message', role: 'system', content: '执行主任务', turnId: 'turn-main' },
  { id: 'main-start', kind: 'run-boundary', phase: 'started', createdAt: '2026-08-18T01:41:38Z', turnId: 'turn-main', runId: 'run-main' },
  { id: 'board-input', kind: 'message', role: 'system', content: '子任务进入验收节点', turnId: 'turn-board' },
  { id: 'main-final', kind: 'message', role: 'assistant', content: '主任务完成', responseCompleted: true, runId: 'run-main' },
  { id: 'main-finish', kind: 'run-boundary', phase: 'completed', createdAt: '2026-08-18T01:44:46Z', runId: 'run-main' },
  { id: 'board-start', kind: 'run-boundary', phase: 'started', createdAt: '2026-08-18T01:44:53Z', turnId: 'turn-board', runId: 'run-board' },
  { id: 'board-final', kind: 'message', role: 'assistant', content: '没有新的未读消息', responseCompleted: true, runId: 'run-board' },
  { id: 'board-finish', kind: 'run-boundary', phase: 'completed', createdAt: '2026-08-18T01:44:58Z', runId: 'run-board' },
]} />);
const mainFinalIndex = queuedTurnMarkup.indexOf('主任务完成');
const boardInputIndex = queuedTurnMarkup.indexOf('子任务进入验收节点');
const boardFinalIndex = queuedTurnMarkup.indexOf('没有新的未读消息');
if (mainFinalIndex < 0 || boardInputIndex <= mainFinalIndex || boardFinalIndex <= boardInputIndex) {
  throw new Error('排队 turn 的触发输入必须紧跟在上一 turn 完成后，并位于自己的最终回复之前');
}

const runningCompression: TimelineItem = {
  id: 'compression-running',
  kind: 'context-compression',
  summary: '',
  status: 'running',
  keepRecentModelCalls: 10,
  runId: 'run-compression',
  runStatus: 'running',
};
const compressionEntries = buildTimelineRenderEntries([runningCompression]);
if (compressionEntries.length !== 1 || compressionEntries[0]?.kind !== 'context-compression') {
  throw new Error('运行中的上下文压缩必须作为独立卡片保留在时间线');
}
const runningCompressionMarkup = renderToStaticMarkup(<ChatTimeline items={[runningCompression]} />);
if (!runningCompressionMarkup.includes('上下文压缩')
  || !runningCompressionMarkup.includes('正在调用模型整理旧上下文')
  || !runningCompressionMarkup.includes('context-compression-spinner')) {
  throw new Error('上下文压缩运行态必须显示卡片和进度动画');
}

const completedCompressionMarkup = renderToStaticMarkup(<ChatTimeline items={[{
  ...runningCompression,
  id: 'compression-completed',
  status: 'completed',
  runStatus: 'completed',
  changed: true,
  preTokens: 1_084_001,
  postTokens: 3_462,
  summarizedMessageCount: 3_845,
  summary: '保留关键决定和下一步。',
}]} />);
if (!completedCompressionMarkup.includes('已完成')
  || !completedCompressionMarkup.includes('3845 条')
  || !completedCompressionMarkup.includes('1.1m → 3.5k')) {
  throw new Error('上下文压缩完成态必须展示压缩结果');
}

const duplicateThinkingEntries = buildTimelineRenderEntries([
  { id: 'thinking-live', kind: 'message', role: 'assistant', content: '只保留一次。', thinkingContent: '只保留一次。', showingThinking: true, runId: 'run-duplicate-thinking', runStatus: 'running' },
  { id: 'thinking-live-again', kind: 'message', role: 'assistant', content: '只保留一次。', thinkingContent: '只保留一次。', showingThinking: true, runId: 'run-duplicate-thinking', runStatus: 'running' },
]);
const thinkingCount = duplicateThinkingEntries.reduce((count, entry) => (
  entry.kind === 'process'
    ? count + entry.process.entries.filter((processEntry) => processEntry.kind === 'thinking').length
    : count
), 0);
if (thinkingCount !== 1) {
  throw new Error('运行中只能展示一条通用思考状态');
}
const duplicateThinkingMarkup = renderToStaticMarkup(<ChatTimeline items={[
  { id: 'thinking-live', kind: 'message', role: 'assistant', content: '内部原始推理', thinkingContent: '内部原始推理', showingThinking: true, runId: 'run-duplicate-thinking', runStatus: 'running' },
]} />);
if (!duplicateThinkingMarkup.includes('正在思考') || duplicateThinkingMarkup.includes('内部原始推理')) {
  throw new Error('聊天时间线只能显示通用思考状态，不得泄露 reasoningContent');
}

const fileAction = actions.find((entry) => entry.action.kind === 'file');
if (!fileAction || fileAction.action.items.length !== 2) {
  throw new Error('连续文件修改必须合并为一个动作');
}

const fileMarkup = renderToStaticMarkup(<TimelineActionLine action={fileAction.action} />);
if (!fileMarkup.includes('编辑了 2 个文件') || !fileMarkup.includes('internal/a.go') || !fileMarkup.includes('web/a.tsx')) {
  throw new Error('文件动作应显示合并摘要并支持查看详情');
}
if (fileMarkup.includes('diff --git')
  || fileMarkup.includes('--- a/internal/a.go')
  || !fileMarkup.includes('timeline-diff-del')
  || !fileMarkup.includes('timeline-diff-add')
  || !fileMarkup.includes('timeline-diff-old-line')
  || !fileMarkup.includes('timeline-diff-new-line')
  || !fileMarkup.includes('timeline-diff-token-keyword')) {
  throw new Error('会话内文件修改必须隐藏补丁头，并渲染增删行、双侧行号和代码语法色');
}

const timelineMarkup = renderToStaticMarkup(<ChatTimeline items={items} />);
if (!timelineMarkup.includes('timeline-process-inbox') || !timelineMarkup.includes('处理中收到 1 条消息')) {
  throw new Error('运行中 Drain 的外部消息必须显示在处理详情内');
}
if (timelineMarkup.includes('timeline-thinking') || timelineMarkup.includes('process-message-card')) {
  throw new Error('完成后的时间线不得显示 reasoningContent 或旧过程消息卡');
}
if (!timelineMarkup.includes('timeline-process completed') || !timelineMarkup.includes('我先检查仓库状态。')) {
  throw new Error('完成后必须折叠处理过程，并在详情中保留中间 Content');
}
const visibleAssistantMessages = entries.filter((entry) => entry.kind === 'message' && entry.item.role === 'assistant');
if (visibleAssistantMessages.length !== 1 || visibleAssistantMessages[0].kind !== 'message' || visibleAssistantMessages[0].item.id !== 'final') {
  throw new Error('只有最终 Content 可以渲染成 Agent 回复气泡');
}
const completedProcess = entries.find((entry) => entry.kind === 'process' && entry.process.status === 'completed');
if (!completedProcess || completedProcess.kind !== 'process') {
  throw new Error('最终回复出现后必须生成已完成的处理过程');
}
const completedProcessMarkup = renderToStaticMarkup(<TimelineProcess process={completedProcess.process} />);
if (completedProcessMarkup.includes('open=""') || !completedProcessMarkup.includes('已处理 5m 10s')) {
  throw new Error('完成后的处理过程必须显示真实耗时、默认收起并支持查看详情');
}
if (!timelineMarkup.includes('给苏晚发送了消息') || timelineMarkup.includes('send_message')) {
  throw new Error('对外通讯只能显示一条语义动作');
}
if (timelineMarkup.includes('>...</') || timelineMarkup.includes('>…</')) {
  throw new Error('不得渲染省略号空气泡');
}

const publicGroupMessage: TimelineItem = {
  id: 'public-group-message',
  kind: 'group-message',
  content: '群里的修改已经清理完成。',
  senderName: '叶鑫',
  senderAgentId: 'agent-yexin',
  senderAppearance: 'style-03',
  direction: 'incoming',
  createdAt: '2026-08-05T03:40:00.000Z',
  agentId: 'group',
};
const publicGroupEntries = buildTimelineRenderEntries([publicGroupMessage]);
if (publicGroupEntries.length !== 1 || publicGroupEntries[0]?.kind !== 'group-message') {
  throw new Error('群聊公共页面必须保留独立的成员消息');
}
const publicGroupMarkup = renderToStaticMarkup(<ChatTimeline items={[publicGroupMessage]} />);
if (!publicGroupMarkup.includes('timeline-group-message') || !publicGroupMarkup.includes('friend-message-avatar') || !publicGroupMarkup.includes('叶鑫')) {
  throw new Error('群聊公共页面必须显示成员头像、姓名和正文');
}

const trimmedHistoryMarkup = renderToStaticMarkup(<ChatTimeline historyTrimmed hasMoreBefore={false} items={[publicGroupMessage]} />);
if (!trimmedHistoryMarkup.includes('已隐藏更早记录')
  || !trimmedHistoryMarkup.includes('加载更早记录')
  || trimmedHistoryMarkup.includes('disabled=""')) {
  throw new Error('群聊本地历史被裁剪后仍必须允许向上重载');
}
if (scrollTopAfterHistoryPrepend(1200, 8, 1840) !== 648) {
  throw new Error('历史记录前插后必须保持原消息在视口中的位置');
}

const privateGroupInput: TimelineItem = {
  id: 'group-trigger',
  kind: 'message',
  role: 'system',
  content: '群里的修改已经清理完成。',
  externalInput: true,
  sourceLabel: '收到群聊消息',
  sourceDetail: '叶鑫 · 开发团队',
  sourceMessageId: 'group-source-1',
  createdAt: '2026-08-05T03:40:00.000Z',
};
const groupEntries = buildTimelineRenderEntries([privateGroupInput]);
if (groupEntries.length !== 1 || groupEntries[0]?.kind !== 'message') {
  throw new Error('员工私聊中的群聊输入必须投影为右侧外部输入');
}
const groupMarkup = renderToStaticMarkup(<ChatTimeline items={[privateGroupInput]} />);
if (!groupMarkup.includes('external-input') || !groupMarkup.includes('收到群聊消息') || !groupMarkup.includes('叶鑫 · 开发团队')) {
  throw new Error('员工私聊中的群聊输入必须显示为带来源标记的右侧消息');
}
if (groupMarkup.includes('timeline-participant-message') || groupMarkup.includes('friend-message-avatar')) {
  throw new Error('员工私聊不得复用群聊公共页面的头像成员样式');
}

const inboxBatchItems: TimelineItem[] = Array.from({ length: 4 }, (_, index) => ({
  id: `batch-message-${index + 1}`,
  kind: 'process-message' as const,
  direction: 'injected' as const,
  source: 'social_group_message',
  title: '群聊消息',
  summary: `累计消息 ${index + 1}`,
  content: `累计消息 ${index + 1}`,
  senderName: index % 2 === 0 ? '好友甲' : '好友乙',
  channel: '测试群',
  runId: 'run-batch',
  inboxBatch: { id: 'batch-1', index, size: 4 },
}));
const batchEntries = buildTimelineRenderEntries([
  ...inboxBatchItems,
  { id: 'batch-tool', kind: 'tool', toolCallId: 'batch-tool', name: 'read', status: 'completed', arguments: { path: 'README.md' }, runId: 'run-batch' },
  { id: 'batch-final', kind: 'message', role: 'assistant', content: '已处理累计消息。', responseCompleted: true, runId: 'run-batch' },
]);
if (batchEntries.map((entry) => entry.kind).join(',') !== 'process,message') {
  throw new Error(`一次 Inbox 唤醒只能形成一个输入批次和一个处理过程：${batchEntries.map((entry) => entry.kind).join(',')}`);
}
const batchMarkup = renderToStaticMarkup(<ChatTimeline items={[
  ...inboxBatchItems,
  { id: 'batch-tool', kind: 'tool', toolCallId: 'batch-tool', name: 'read', status: 'completed', arguments: { path: 'README.md' }, runId: 'run-batch' },
  { id: 'batch-final', kind: 'message', role: 'assistant', content: '已处理累计消息。', responseCompleted: true, runId: 'run-batch' },
]} />);
if (!batchMarkup.includes('处理中收到 4 条消息') || !batchMarkup.includes('查看全部 4 条') || !batchMarkup.includes('较早 1 条已收起')) {
  throw new Error('超过 3 条的 Inbox 批次必须默认显示摘要和最新 3 条');
}
if (batchMarkup.includes('累计消息 1') || !batchMarkup.includes('累计消息 2') || !batchMarkup.includes('累计消息 4')) {
  throw new Error('折叠批次必须隐藏较早消息并保留最新 3 条');
}

const webSearchEntries = buildTimelineRenderEntries([
  {
    id: 'web-search',
    kind: 'tool',
    toolCallId: 'web-search',
    name: 'web_search',
    status: 'completed',
    arguments: { query: '上海天气' },
    resultSummary: '上海今天小雨转多云。',
    runId: 'run-web-search',
  },
  {
    id: 'web-fetch',
    kind: 'tool',
    toolCallId: 'web-fetch',
    name: 'web_fetch',
    status: 'completed',
    arguments: { url: 'https://example.com/weather' },
    runId: 'run-web-search',
  },
]);
const webSearchActions = timelineActions(webSearchEntries);
if (webSearchActions.length !== 2 || webSearchActions.some((entry) => entry.action.kind !== 'tool')) {
  throw new Error('web_search 和 web_fetch 必须分别显示为语义动作');
}
const webSearchEntry = webSearchActions[0];
const webSearchMarkup = renderToStaticMarkup(<TimelineActionLine action={webSearchEntry.action} />);
if (!webSearchMarkup.includes('搜索了网页') || !webSearchMarkup.includes('上海天气') || !webSearchMarkup.includes('上海今天小雨转多云')) {
  throw new Error('网页搜索动作必须显示查询词，并可展开查看结果摘要');
}
const webFetchEntry = webSearchActions[1];
if (!webFetchEntry || !renderToStaticMarkup(<TimelineActionLine action={webFetchEntry.action} />).includes('读取了网页：example.com/weather')) {
  throw new Error('网页读取动作必须显示可读站点目标');
}

const readEntries = buildTimelineRenderEntries([
  { id: 'read-1', kind: 'tool', toolCallId: 'read-1', name: 'read', displayName: '读取文件', status: 'completed', arguments: { path: 'README.md' }, runId: 'run-read' },
  { id: 'read-2', kind: 'tool', toolCallId: 'read-2', name: 'read', displayName: '读取文件', status: 'completed', arguments: { path: 'go.mod' }, runId: 'run-read' },
  { id: 'glob', kind: 'tool', toolCallId: 'glob', name: 'glob', displayName: '查找文件', status: 'completed', arguments: { pattern: '**/*.go' }, runId: 'run-read' },
  { id: 'grep-1', kind: 'tool', toolCallId: 'grep-1', name: 'grep', displayName: '搜索内容', status: 'completed', arguments: { pattern: 'ConversationTurn' }, runId: 'run-read' },
  { id: 'separator', kind: 'message', role: 'system', content: '外部输入', externalInput: true, runId: 'run-read' },
  { id: 'grep-2', kind: 'tool', toolCallId: 'grep-2', name: 'grep', displayName: '搜索内容', status: 'completed', arguments: { pattern: 'ConversationItem' }, runId: 'run-read' },
]);
const readActions = timelineActions(readEntries);
if (readActions.length !== 4 || readActions[0].action.items.length !== 2) {
  throw new Error('读取类工具必须按名称连续合并，并由类别切换或消息截断');
}
const readMarkup = renderToStaticMarkup(<TimelineActionLine action={readActions[0].action} />);
if (!readMarkup.includes('读取了 2 个文件') || !readMarkup.includes('README.md') || !readMarkup.includes('go.mod')) {
  throw new Error('合并后的读取动作必须保留每次调用详情');
}

const catalogEntries = buildTimelineRenderEntries([
  { id: 'employees', kind: 'tool', toolCallId: 'employees', name: 'list_employees', displayName: '查看员工', groupId: 'team', status: 'completed', arguments: {}, runId: 'run-catalog' },
  { id: 'unknown', kind: 'tool', toolCallId: 'unknown', name: 'mcp_custom_lookup', displayName: 'mcp_custom_lookup', groupId: 'other', status: 'completed', arguments: { query: '资料' }, runId: 'run-catalog' },
]);
const catalogActions = timelineActions(catalogEntries);
if (catalogActions.length !== 2) {
  throw new Error('目录工具和未知工具都必须显示，且不同工具不得错误合并');
}
const catalogMarkup = catalogActions.map((entry) => renderToStaticMarkup(<TimelineActionLine action={entry.action} />)).join('');
if (!catalogMarkup.includes('已查看员工') || !catalogMarkup.includes('已运行 mcp_custom_lookup')) {
  throw new Error('工具动作必须使用目录显示名，未知工具必须使用可见名称兜底');
}

const writeWithoutFileEvent = buildTimelineRenderEntries([
  { id: 'write', kind: 'tool', toolCallId: 'write', name: 'write', displayName: '写入文件', status: 'completed', arguments: { path: 'notes.md' }, runId: 'run-write' },
]);
if (timelineActions(writeWithoutFileEvent).length !== 1) {
  throw new Error('缺少 file.changed 替代事件时，写入工具本身不得消失');
}

const sendWithoutDeliveryEvent = buildTimelineRenderEntries([
  { id: 'send', kind: 'tool', toolCallId: 'send', name: 'send_message', displayName: '发送消息', status: 'completed', arguments: { content: '在线群聊回复' }, runId: 'run-send' },
]);
if (timelineActions(sendWithoutDeliveryEvent).length !== 1) {
  throw new Error('缺少 agent.message_delivered 替代事件时，发送工具本身不得消失');
}

const permissionEntries = buildTimelineRenderEntries([
  { id: 'permission', kind: 'permission', permissionId: 'perm-1', toolCallId: 'call-1', toolName: 'bash', status: 'approved', runId: 'run-permission' },
]);
const permission = timelineActions(permissionEntries)[0];
if (!permission || !renderToStaticMarkup(<TimelineActionLine action={permission.action} />).includes('已获得访问授权')) {
  throw new Error('权限状态必须在原位显示清晰结果');
}

const errorEntries = buildTimelineRenderEntries([
  { id: 'failed', kind: 'status', text: '模型服务暂时没有响应，请稍后再试。', tone: 'error', runId: 'run-failed' },
]);
const error = timelineActions(errorEntries)[0];
if (!error) {
  throw new Error('失败状态必须保留在时间线');
}
const errorMarkup = renderToStaticMarkup(<TimelineActionLine action={error.action} />);
if (!errorMarkup.includes('open=""') || !errorMarkup.includes('模型服务暂时没有响应')) {
  throw new Error('失败动作必须默认展开并使用可读文案');
}

const failedToolEntries = buildTimelineRenderEntries([
  { id: 'failed-read', kind: 'tool', toolCallId: 'failed-read', name: 'read', displayName: '读取文件', groupId: 'workspace_read', status: 'failed', arguments: { path: 'missing.md' }, resultSummary: '文件不存在', runId: 'run-failed-tool' },
]);
const failedTool = timelineActions(failedToolEntries)[0];
if (!failedTool) {
  throw new Error('失败工具必须保留语义动作');
}
const failedToolMarkup = renderToStaticMarkup(<TimelineActionLine action={failedTool.action} />);
if (!failedToolMarkup.includes('open=""') || !failedToolMarkup.includes('读取文件失败') || failedToolMarkup.includes('read失败')) {
  throw new Error('失败工具必须默认展开并使用目录显示名');
}

const messageTime = formatMessageTime('2026-08-03T12:54:00.000Z');
if (!messageTime || !/^\d{2}:\d{2}$/.test(messageTime.label) || !messageTime.fullLabel.includes('2026')) {
  throw new Error('消息时间应格式化为本地 HH:mm，并保留完整日期时间');
}
