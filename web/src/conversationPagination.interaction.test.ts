import { conversationHistoryLoadRequest, conversationRequestPath, mergeTimelineHistoryPage, trimTimelineWindow } from './conversationPagination';
import type { TimelineItem } from './types/events';

const firstPagePath = conversationRequestPath('conv 1', { turnLimit: 20 });
if (firstPagePath !== '/api/conversations/conv%201?turnLimit=20') {
  throw new Error(`首次加载会话必须显式请求最近一页，got ${firstPagePath}`);
}

const beforePath = conversationRequestPath('conv 1', { turnLimit: 20, before: '2026-06-19T01:00:00Z|message:msg-1' });
if (beforePath !== '/api/conversations/conv%201?turnLimit=20&before=2026-06-19T01%3A00%3A00Z%7Cmessage%3Amsg-1') {
  throw new Error(`加载更早历史必须带 before 游标，got ${beforePath}`);
}

const employeePath = conversationRequestPath('conv 1', { turnLimit: 20, agentId: 'agent 3' });
if (employeePath !== '/api/conversations/conv%201?turnLimit=20&agentId=agent+3') {
  throw new Error(`员工聊天分页必须带 agentId，got ${employeePath}`);
}

const regularHistoryRequest = conversationHistoryLoadRequest({ oldestCursor: 'turn-cursor', hasMoreBefore: true }, false);
if (regularHistoryRequest?.before !== 'turn-cursor') {
  throw new Error(`普通历史加载必须沿用最早游标，got ${JSON.stringify(regularHistoryRequest)}`);
}
const trimmedHistoryRequest = conversationHistoryLoadRequest({ oldestCursor: 'stale-cursor', hasMoreBefore: false }, true);
if (!trimmedHistoryRequest || 'before' in trimmedHistoryRequest) {
  throw new Error(`本地记录被裁剪后必须重载最近一页以重建游标，got ${JSON.stringify(trimmedHistoryRequest)}`);
}
if (conversationHistoryLoadRequest({ oldestCursor: 'last-cursor', hasMoreBefore: false }, false) !== null) {
  throw new Error('没有更早记录且本地未裁剪时不应发起历史请求');
}

const currentItems: TimelineItem[] = [
  { id: 'msg-2', kind: 'message', role: 'user', content: '当前问题' },
  { id: 'assistant-run-2', kind: 'message', role: 'assistant', content: '当前回答', runId: 'run-2' },
];
const historyItems: TimelineItem[] = [
  { id: 'msg-1', kind: 'message', role: 'user', content: '更早问题' },
  { id: 'msg-2', kind: 'message', role: 'user', content: '重复的当前问题' },
];

const merged = mergeTimelineHistoryPage(currentItems, historyItems);
const mergedIds = merged.map((item) => item.id).join(',');
if (mergedIds !== 'msg-1,msg-2,assistant-run-2') {
  throw new Error(`历史页应插入顶部并按 id 去重，got ${mergedIds}`);
}

const trimmed = trimTimelineWindow([
  { id: 'old-1', kind: 'message', role: 'user', content: '旧 1' },
  { id: 'old-2', kind: 'message', role: 'assistant', content: '旧 2' },
  { id: 'new-1', kind: 'message', role: 'user', content: '新 1' },
  { id: 'new-2', kind: 'message', role: 'assistant', content: '新 2' },
], 2);
const trimmedIds = trimmed.items.map((item) => item.id).join(',');
if (trimmedIds !== 'new-1,new-2' || !trimmed.trimmed) {
  throw new Error(`时间线超过窗口上限时应裁掉顶部旧内容，got ${trimmedIds}`);
}
