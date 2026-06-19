import type { TimelineItem } from './types/events';

export const DEFAULT_CONVERSATION_TURN_LIMIT = 20;

export type LoadConversationOptions = {
  turnLimit?: number;
  before?: string;
};

export function conversationRequestPath(conversationId: string, options: LoadConversationOptions = {}) {
  const params = new URLSearchParams();
  if (options.turnLimit && options.turnLimit > 0) {
    params.set('turnLimit', String(options.turnLimit));
  }
  if (options.before) {
    params.set('before', options.before);
  }
  const query = params.toString();
  return `/api/conversations/${encodeURIComponent(conversationId)}${query ? `?${query}` : ''}`;
}

export function mergeTimelineHistoryPage(currentItems: TimelineItem[], historyItems: TimelineItem[]) {
  const currentIds = new Set(currentItems.map((item) => item.id));
  const uniqueHistory = historyItems.filter((item) => !currentIds.has(item.id));
  return [...uniqueHistory, ...currentItems];
}
