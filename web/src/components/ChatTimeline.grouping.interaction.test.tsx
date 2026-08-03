import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';

import type { TimelineItem } from '../types/events';
import { ChatTimeline, RunActivityGroup, formatMessageTime } from './ChatTimeline';
import { ContextCompressionCard } from './ContextCompressionCard';
import { buildTimelineRenderEntries, timelineActivitySummary } from './chatTimelineGrouping';

const completedItems: TimelineItem[] = [
  {
    id: 'thinking-before-tools',
    kind: 'message',
    role: 'assistant',
    content: '',
    thinkingContent: '先检查目录，再并行读取文件。',
    runId: 'run-completed',
    runStatus: 'completed',
  },
  { id: 'tool-ls', kind: 'tool', toolCallId: 'call-ls', name: 'bash', status: 'completed', arguments: { command: 'ls' }, runId: 'run-completed', runStatus: 'completed' },
  { id: 'tool-read', kind: 'tool', toolCallId: 'call-read', name: 'read', status: 'completed', arguments: { path: 'README.md' }, runId: 'run-completed', runStatus: 'completed' },
  { id: 'file-readme', kind: 'file', path: 'README.md', summary: '更新说明', runId: 'run-completed', runStatus: 'completed' },
  { id: 'review', kind: 'self-review', content: '检查通过', status: 'completed', runId: 'run-completed', runStatus: 'completed' },
  {
    id: 'final-answer',
    kind: 'message',
    role: 'assistant',
    content: '修改已经完成。',
    thinkingContent: '确认构建和测试结果。',
    responseCompleted: true,
    runId: 'run-completed',
    runStatus: 'completed',
  },
];

const completedEntries = buildTimelineRenderEntries(completedItems);
const completedGroup = completedEntries.find((entry) => entry.kind === 'activity-group');
if (!completedGroup || completedGroup.kind !== 'activity-group') {
  throw new Error('同一轮的多个过程项应合并为执行过程');
}
if (completedGroup.activities.length !== 6) {
  throw new Error(`思考、工具、文件和自检必须完整进入执行过程，got ${completedGroup.activities.length}`);
}
const finalEntry = completedEntries.find((entry) => entry.kind === 'item' && entry.item.id === 'final-answer');
if (!finalEntry || finalEntry.kind !== 'item' || !finalEntry.hideThinking) {
  throw new Error('最终回复应保留在执行过程外，且已归组的思考不能重复展示');
}
if (completedEntries.some((entry) => entry.kind === 'item' && entry.item.id === 'thinking-before-tools')) {
  throw new Error('独立的思考消息归组后不应继续占用时间线位置');
}

const summary = timelineActivitySummary(completedGroup.activities);
if (summary.count !== 6 || !summary.detail.includes('2 个工具') || !summary.detail.includes('1 个文件变更') || !summary.detail.includes('2 段思考')) {
  throw new Error(`执行过程摘要统计不正确：${summary.detail}`);
}

const completedMarkup = renderToStaticMarkup(
  <RunActivityGroup
    activities={completedGroup.activities}
    responseCompleted
    runId="run-completed"
    runStatus="completed"
  />,
);
if (!completedMarkup.includes('aria-expanded="false"') || completedMarkup.includes('timeline-activity-items')) {
  throw new Error('已有最终回复的成功轮次首次渲染时必须默认折叠');
}
if (!completedMarkup.includes('已完成 6 项操作')) {
  throw new Error('折叠标题应显示完成状态和操作数量');
}

const failedMarkup = renderToStaticMarkup(
  <RunActivityGroup
    activities={completedGroup.activities}
    responseCompleted={false}
    runId="run-failed"
    runStatus="failed"
  />,
);
if (!failedMarkup.includes('aria-expanded="true"') || !failedMarkup.includes('timeline-activity-items')) {
  throw new Error('失败轮次首次渲染时必须默认展开');
}

const messageTime = formatMessageTime('2026-08-03T12:54:00.000Z');
if (!messageTime || !/^\d{2}:\d{2}$/.test(messageTime.label) || !messageTime.fullLabel.includes('2026')) {
  throw new Error('消息时间应格式化为本地 HH:mm，并保留完整日期时间');
}
if (formatMessageTime('invalid-date') !== null || formatMessageTime(undefined) !== null) {
  throw new Error('无效或缺失的消息时间不应渲染');
}

const timelineMarkup = renderToStaticMarkup(
  <ChatTimeline
    items={[
      { id: 'assistant-with-time', kind: 'message', role: 'assistant', content: '哈哈哈', createdAt: '2026-08-03T12:54:00.000Z' },
      { id: 'user-without-time', kind: 'message', role: 'user', content: '没有时间' },
    ]}
  />,
);
if (!timelineMarkup.includes('class="message assistant has-time"') || !timelineMarkup.includes('class="message-time"')) {
  throw new Error('带 createdAt 的消息气泡下方应渲染时间');
}
if (!timelineMarkup.includes('dateTime="2026-08-03T12:54:00.000Z"') || !timelineMarkup.includes('aria-label="发送时间 ')) {
  throw new Error('消息时间应保留机器可读时间和完整的无障碍标签');
}
if (timelineMarkup.includes('class="message user has-time"')) {
  throw new Error('缺少 createdAt 的消息不应留下空时间占位');
}

const singleToolItems: TimelineItem[] = [
  { id: 'single-tool', kind: 'tool', toolCallId: 'single-call', name: 'read', status: 'completed', arguments: {}, runId: 'run-single', runStatus: 'completed' },
  { id: 'single-final', kind: 'message', role: 'assistant', content: '读取完成。', responseCompleted: true, runId: 'run-single', runStatus: 'completed' },
];
if (buildTimelineRenderEntries(singleToolItems).some((entry) => entry.kind === 'activity-group')) {
  throw new Error('只有一个过程项时不应增加执行过程容器');
}

const compressionMarkup = renderToStaticMarkup(
  <ContextCompressionCard item={{
    id: 'compression-card',
    kind: 'context-compression',
    summary: '保留关键决定和下一步。',
    status: 'completed',
    changed: true,
    preTokens: 24000,
    postTokens: 8000,
    summarizedMessageCount: 18,
    keepRecentModelCalls: 10,
  }} />,
);
if (!compressionMarkup.includes('覆盖消息') || !compressionMarkup.includes('18 条') || !compressionMarkup.includes('保留最近') || !compressionMarkup.includes('10 轮')) {
  throw new Error('压缩卡必须展示覆盖消息数和保留轮数');
}
if (!compressionMarkup.includes('<details class="context-compression-summary">') || compressionMarkup.includes('<details open')) {
  throw new Error('压缩摘要必须默认折叠');
}

const unchangedCompressionMarkup = renderToStaticMarkup(
  <ContextCompressionCard item={{ id: 'compression-empty', kind: 'context-compression', summary: '', status: 'completed', changed: false }} />,
);
if (!unchangedCompressionMarkup.includes('当前没有需要压缩的旧上下文')) {
  throw new Error('无旧上下文时必须显示明确结果');
}

const separateRuns: TimelineItem[] = [
  { id: 'a-1', kind: 'tool', toolCallId: 'a-1', name: 'read', status: 'running', arguments: {}, runId: 'run-a', runStatus: 'running' },
  { id: 'b-1', kind: 'tool', toolCallId: 'b-1', name: 'read', status: 'running', arguments: {}, runId: 'run-b', runStatus: 'running' },
  { id: 'a-2', kind: 'tool', toolCallId: 'a-2', name: 'glob', status: 'running', arguments: {}, runId: 'run-a', runStatus: 'running' },
  { id: 'b-2', kind: 'tool', toolCallId: 'b-2', name: 'glob', status: 'running', arguments: {}, runId: 'run-b', runStatus: 'running' },
];
const separateGroups = buildTimelineRenderEntries(separateRuns).filter((entry) => entry.kind === 'activity-group');
if (separateGroups.length !== 2 || separateGroups.some((entry) => entry.activities.length !== 2)) {
  throw new Error('不同 runId 的并行过程不能互相合并');
}
