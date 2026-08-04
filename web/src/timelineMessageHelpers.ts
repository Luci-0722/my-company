import type { Message, TimelineItem, TimelineRunStatus } from './types/events';

const GROUP_CHAT_ID = 'group';
const SYSTEM_MESSAGE_PREFIX = '<system message>';

function timeValue(value?: string) {
  if (!value) return 0;
  const parsed = Date.parse(value);
  return Number.isNaN(parsed) ? 0 : parsed;
}

function normalizeMessageForTimeline(role: Message['role'], content: string) {
  const trimmed = content.trimStart();
  if (role === 'system' || role === 'tool') {
    return { role: 'system' as const, content };
  }
  if (role === 'user' && trimmed.startsWith(SYSTEM_MESSAGE_PREFIX)) {
    return { role: 'system' as const, content: trimmed.slice(SYSTEM_MESSAGE_PREFIX.length).trimStart() };
  }
  return { role, content };
}

export function messageToItem(message: Message, runStatus?: TimelineRunStatus): TimelineItem {
  if (message.notice) {
    return {
      id: `notice-${message.id}`,
      kind: 'notice',
      channel: message.notice.channel,
      sourceMessageId: message.notice.sourceMessageId,
      senderAgentId: message.notice.senderAgentId,
      senderName: message.notice.senderName,
      title: message.notice.title,
      summary: message.notice.summary,
      status: message.notice.status,
      sequence: timeValue(message.createdAt),
      createdAt: message.createdAt,
      agentId: message.agentId,
      turnId: message.turnId || undefined,
    };
  }
  const normalized = normalizeMessageForTimeline(message.role, message.content);
  return {
    id: message.id,
    kind: 'message',
    role: normalized.role,
    content: normalized.content,
    attachments: message.attachments,
    agentId: message.agentId,
    runId: message.runId || undefined,
    runStatus,
    thinkingContent: message.role === 'assistant' ? message.reasoningContent || undefined : undefined,
    createdAt: message.createdAt,
    senderKind: message.senderKind,
    senderCompanyName: message.senderCompanyName,
    senderDisplayName: message.senderDisplayName,
    replyAudience: message.replyAudience ? {
      companyName: message.replyAudience.companyName,
      displayName: message.replyAudience.displayName,
    } : undefined,
  };
}

export function appendUniqueMessageItem(items: TimelineItem[], message: Message) {
  if (items.some((item) => item.id === message.id || item.id === `notice-${message.id}` || item.id === `item-${message.id}`)) {
    return items;
  }
  const persistedItem = messageToItem(message);
  if (persistedItem.kind === 'message' && persistedItem.role === 'assistant' && persistedItem.runId) {
    const transientPrefix = `assistant-${persistedItem.runId}`;
    for (let index = items.length - 1; index >= 0; index -= 1) {
      const current = items[index];
      if (
        current.kind === 'message'
        && current.role === 'assistant'
        && current.runId === persistedItem.runId
        && (current.id === transientPrefix || current.id.startsWith(`${transientPrefix}-`))
      ) {
        const replacement: TimelineItem = {
          ...persistedItem,
          thinkingContent: persistedItem.thinkingContent || current.thinkingContent,
          responseCompleted: current.responseCompleted,
          runStatus: current.runStatus,
        };
        return items.map((item, itemIndex) => itemIndex === index ? replacement : item);
      }
    }
  }
  return [...items, persistedItem];
}

export function itemsForAgent(items: TimelineItem[], agentId: string, allowUnscopedRunItems = false) {
  return items.filter((item) => {
    const itemAgentId = 'agentId' in item ? item.agentId : undefined;
    if (agentId === GROUP_CHAT_ID) {
      return itemAgentId === GROUP_CHAT_ID;
    }
    if (itemAgentId) {
      return itemAgentId === agentId;
    }
    if (item.kind === 'message') {
      return allowUnscopedRunItems || item.role === 'user' || item.role === 'system';
    }
    return allowUnscopedRunItems;
  });
}
