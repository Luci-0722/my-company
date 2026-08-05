import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';

import type { TimelineItem } from '../types/events';
import { ChatTimeline, formatMessageTime } from './ChatTimeline';
import { buildTimelineRenderEntries } from './chatTimelineGrouping';
import { TimelineActionLine } from './TimelineActionLine';

const items: TimelineItem[] = [
  { id: 'user', kind: 'message', role: 'user', content: '检查模块 2', createdAt: '2026-08-04T06:13:00.000Z' },
  { id: 'thinking-1', kind: 'message', role: 'assistant', content: '先检查仓库状态。', thinkingContent: '先检查仓库状态。', showingThinking: true, runId: 'run-1' },
  { id: 'command', kind: 'tool', toolCallId: 'command', name: 'bash', status: 'completed', arguments: { command: 'git status --short' }, resultSummary: '工作区干净', runId: 'run-1' },
  { id: 'hidden-read', kind: 'tool', toolCallId: 'hidden-read', name: 'read', status: 'completed', arguments: { path: 'README.md' }, runId: 'run-1' },
  { id: 'external', kind: 'message', role: 'system', content: '模块 2 已经清理。', externalInput: true, sourceLabel: '由苏晚从开发团队群聊发来', runId: 'run-1' },
  { id: 'thinking-2', kind: 'message', role: 'assistant', content: '反馈与本地检查一致。', thinkingContent: '反馈与本地检查一致。', showingThinking: true, runId: 'run-1' },
  { id: 'file-1', kind: 'file', path: 'internal/a.go', summary: '删除旧实现', diff: '-old\n+new', runId: 'run-1' },
  { id: 'file-2', kind: 'file', path: 'web/a.tsx', summary: '更新界面', runId: 'run-1' },
  { id: 'delivery', kind: 'process-message', direction: 'outbound', source: 'direct', title: '已发送员工消息', summary: '已确认清理', content: '已确认清理，谢谢。', targetName: '苏晚', runId: 'run-1' },
  { id: 'hidden-send-tool', kind: 'tool', toolCallId: 'hidden-send-tool', name: 'send_message', status: 'completed', arguments: { content: '已确认清理，谢谢。' }, runId: 'run-1' },
  { id: 'final', kind: 'message', role: 'assistant', content: '模块 2 已清理完成。', responseCompleted: true, runId: 'run-1' },
  { id: 'empty', kind: 'message', role: 'assistant', content: '...', runId: 'run-1' },
];

const entries = buildTimelineRenderEntries(items);
const kinds = entries.map((entry) => entry.kind).join(',');
if (kinds !== 'message,action,message,action,action,message') {
  throw new Error(`扁平时间线顺序不正确：${kinds}`);
}
if (entries.some((entry) => entry.kind === 'action' && entry.action.items.some((item) => item.id === 'hidden-read' || item.id === 'hidden-send-tool'))) {
  throw new Error('成功的读取和 send_message 工具不应占用主时间线');
}
if (entries.some((entry) => entry.kind === 'message' && entry.item.id === 'empty')) {
  throw new Error('空白或省略号 assistant 消息不得生成气泡');
}

const duplicateThinkingEntries = buildTimelineRenderEntries([
  { id: 'thinking-live', kind: 'message', role: 'assistant', content: '只保留一次。', thinkingContent: '只保留一次。', showingThinking: true, runId: 'run-duplicate-thinking', runStatus: 'running' },
  { id: 'thinking-persisted', kind: 'message', role: 'assistant', content: '最终回复', thinkingContent: '只保留一次。', runId: 'run-duplicate-thinking' },
]);
if (duplicateThinkingEntries.filter((entry) => entry.kind === 'thinking').length !== 1) {
  throw new Error('运行中只能展示一条通用思考状态');
}
const duplicateThinkingMarkup = renderToStaticMarkup(<ChatTimeline items={[
  { id: 'thinking-live', kind: 'message', role: 'assistant', content: '内部原始推理', thinkingContent: '内部原始推理', showingThinking: true, runId: 'run-duplicate-thinking', runStatus: 'running' },
]} />);
if (!duplicateThinkingMarkup.includes('正在思考') || duplicateThinkingMarkup.includes('内部原始推理')) {
  throw new Error('聊天时间线只能显示通用思考状态，不得泄露 reasoningContent');
}

const fileAction = entries.find((entry) => entry.kind === 'action' && entry.action.kind === 'file');
if (!fileAction || fileAction.kind !== 'action' || fileAction.action.items.length !== 2) {
  throw new Error('连续文件修改必须合并为一个动作');
}

const fileMarkup = renderToStaticMarkup(<TimelineActionLine action={fileAction.action} />);
if (!fileMarkup.includes('编辑了 2 个文件') || !fileMarkup.includes('internal/a.go') || !fileMarkup.includes('web/a.tsx')) {
  throw new Error('文件动作应显示合并摘要并支持查看详情');
}

const timelineMarkup = renderToStaticMarkup(<ChatTimeline items={items} />);
if (!timelineMarkup.includes('message system external-input') || !timelineMarkup.includes('由苏晚从开发团队群聊发来')) {
  throw new Error('外部消息必须显示为带来源标记的右侧气泡');
}
if (timelineMarkup.includes('timeline-thinking') || timelineMarkup.includes('已完成 3 项操作') || timelineMarkup.includes('process-message-card')) {
  throw new Error('完成后的时间线不得显示 reasoningContent、整块执行卡或过程消息卡');
}
if (!timelineMarkup.includes('给苏晚发送了消息') || timelineMarkup.includes('send_message')) {
  throw new Error('对外通讯只能显示一条语义动作');
}
if (timelineMarkup.includes('>...</') || timelineMarkup.includes('>…</')) {
  throw new Error('不得渲染省略号空气泡');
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
if (webSearchEntries.length !== 1 || webSearchEntries[0]?.kind !== 'action' || webSearchEntries[0].action.kind !== 'tool') {
  throw new Error('web_search 必须显示为独立工具动作，web_fetch 继续保持静默');
}
const webSearchMarkup = renderToStaticMarkup(<TimelineActionLine action={webSearchEntries[0].action} />);
if (!webSearchMarkup.includes('搜索了网页') || !webSearchMarkup.includes('上海天气') || !webSearchMarkup.includes('上海今天小雨转多云')) {
  throw new Error('网页搜索动作必须显示查询词，并可展开查看结果摘要');
}

const permissionEntries = buildTimelineRenderEntries([
  { id: 'permission', kind: 'permission', permissionId: 'perm-1', toolCallId: 'call-1', toolName: 'bash', status: 'approved', runId: 'run-permission' },
]);
const permission = permissionEntries[0];
if (!permission || permission.kind !== 'action' || !renderToStaticMarkup(<TimelineActionLine action={permission.action} />).includes('已获得访问授权')) {
  throw new Error('权限状态必须在原位显示清晰结果');
}

const error = buildTimelineRenderEntries([
  { id: 'failed', kind: 'status', text: '模型服务暂时没有响应，请稍后再试。', tone: 'error', runId: 'run-failed' },
])[0];
if (!error || error.kind !== 'action') {
  throw new Error('失败状态必须保留在时间线');
}
const errorMarkup = renderToStaticMarkup(<TimelineActionLine action={error.action} />);
if (!errorMarkup.includes('open=""') || !errorMarkup.includes('模型服务暂时没有响应')) {
  throw new Error('失败动作必须默认展开并使用可读文案');
}

const messageTime = formatMessageTime('2026-08-03T12:54:00.000Z');
if (!messageTime || !/^\d{2}:\d{2}$/.test(messageTime.label) || !messageTime.fullLabel.includes('2026')) {
  throw new Error('消息时间应格式化为本地 HH:mm，并保留完整日期时间');
}
