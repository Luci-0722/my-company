import type { TimelineItem } from './types/events';

export const DEFAULT_CONVERSATION_TURN_LIMIT = 50;
export const MAX_VISIBLE_TIMELINE_ITEMS = 240;

export type LoadConversationOptions = {
  turnLimit?: number;
  before?: string;
  agentId?: string;
};

type ConversationHistoryPageInfo = {
  oldestCursor?: string;
  hasMoreBefore?: boolean;
};

// 本地时间线被裁剪后先重载最近一页，重新建立可继续向前翻页的游标链路。
export function conversationHistoryLoadRequest(
  pageInfo: ConversationHistoryPageInfo | null,
  historyTrimmed: boolean,
): Pick<LoadConversationOptions, 'before'> | null {
  if (historyTrimmed) {
    return {};
  }
  const before = pageInfo?.hasMoreBefore ? pageInfo.oldestCursor?.trim() : '';
  return before ? { before } : null;
}

export function conversationRequestPath(conversationId: string, options: LoadConversationOptions = {}) {
  const params = new URLSearchParams();
  if (options.turnLimit && options.turnLimit > 0) {
    params.set('turnLimit', String(options.turnLimit));
  }
  if (options.before) {
    params.set('before', options.before);
  }
  if (options.agentId) {
    params.set('agentId', options.agentId);
  }
  const query = params.toString();
  return `/api/conversations/${encodeURIComponent(conversationId)}${query ? `?${query}` : ''}`;
}

export function mergeTimelineHistoryPage(currentItems: TimelineItem[], historyItems: TimelineItem[]) {
  const currentIds = new Set(currentItems.map((item) => item.id));
  const uniqueHistory = historyItems.filter((item) => !currentIds.has(item.id));
  return [...uniqueHistory, ...currentItems];
}

export function trimTimelineWindow(items: TimelineItem[], maxItems = MAX_VISIBLE_TIMELINE_ITEMS): { items: TimelineItem[]; trimmed: boolean } {
  if (maxItems <= 0 || items.length <= maxItems) {
    return { items, trimmed: false };
  }
  return {
    items: items.slice(items.length - maxItems),
    trimmed: true,
  };
}
