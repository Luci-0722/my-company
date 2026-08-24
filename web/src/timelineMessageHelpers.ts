import type { Message, TimelineItem, TimelineRunStatus } from './types/events';

const GROUP_CHAT_ID = 'group';
const SYSTEM_MESSAGE_PREFIX = '<system message>';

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
      id: message.id,
      kind: 'message',
      role: 'system',
      content: message.notice.summary?.trim() || message.notice.title,
      createdAt: message.createdAt,
      agentId: message.agentId,
      runId: message.runId || undefined,
      runStatus,
      externalInput: true,
      sourceLabel: [message.notice.senderName, channelLabel(message.notice.channel)].filter(Boolean).join(' · ') || '外部输入',
      socialAttachments: message.notice.attachments,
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
    turnId: message.turnId || undefined,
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
    externalInput: normalized.role === 'system',
    sourceLabel: normalized.role === 'system' ? '系统输入' : undefined,
  };
}

function channelLabel(channel: string) {
  if (channel === 'group') return '群聊消息';
  if (channel === 'direct') return '员工消息';
  if (channel === 'company') return '跨公司消息';
  if (channel === 'social_group') return '在线群聊消息';
  if (channel === 'schedule') return '定时任务';
  return channel?.trim() || '';
}

export function appendUniqueMessageItem(items: TimelineItem[], message: Message) {
  if (items.some((item) => item.id === message.id || item.id === `notice-${message.id}` || item.id === `item-${message.id}`)) {
    return items;
  }
  const persistedItem = messageToItem(message);
  if (persistedItem.kind === 'message' && persistedItem.role === 'assistant' && persistedItem.runId) {
    const transientPrefix = `assistant-${persistedItem.runId}`;
    const allTransientIndexes: number[] = [];
    for (let index = 0; index < items.length; index += 1) {
      const current = items[index];
      if (
        current.kind === 'message'
        && current.role === 'assistant'
        && current.runId === persistedItem.runId
        && (current.id === transientPrefix || current.id.startsWith(`${transientPrefix}-`))
      ) {
        allTransientIndexes.push(index);
      }
    }
    const normalizedPersistedContent = persistedItem.content.trim();
    const matchingTransientIndex = [...allTransientIndexes].reverse().find((index) => {
      const current = items[index];
      return current.kind === 'message'
        && (current.content.trim() === normalizedPersistedContent
          || current.thinkingContent?.trim() === normalizedPersistedContent);
    });
    const transientIndexSet = new Set(allTransientIndexes);
    const trailingTransientIndexes: number[] = [];
    for (let index = items.length - 1; index >= 0; index -= 1) {
      if (!transientIndexSet.has(index)) break;
      trailingTransientIndexes.unshift(index);
    }
    const transientIndexes = matchingTransientIndex === undefined ? trailingTransientIndexes : [matchingTransientIndex];
    if (transientIndexes.length > 0) {
      const selectedTransientIndexSet = new Set(transientIndexes);
      const transientItems = transientIndexes.map((index) => items[index]).filter((item) => item.kind === 'message');
      const replacement: TimelineItem = {
        ...persistedItem,
        thinkingContent: persistedItem.thinkingContent
          || transientItems.find((item) => item.kind === 'message' && item.thinkingContent)?.thinkingContent,
        responseCompleted: transientItems.some((item) => item.kind === 'message' && item.responseCompleted) || undefined,
        runStatus: [...transientItems].reverse().find((item) => item.runStatus)?.runStatus,
      };
      const targetIndex = transientIndexes[0];
      return items.flatMap((item, itemIndex) => {
        if (!selectedTransientIndexSet.has(itemIndex)) {
          return [item];
        }
        return itemIndex === targetIndex ? [replacement] : [];
      });
    }
  }
  return [...items, persistedItem];
}

// completeAssistantResponse 只收敛最后一轮的流式占位和持久化回复。
// 工具调用前的 assistant Content 属于处理过程，必须保留以便完成后查看详情。
export function completeAssistantResponse(items: TimelineItem[], runId: string, messageId: string): TimelineItem[] {
  let lastProcessBoundary = -1;
  items.forEach((item, index) => {
    if (item.runId === runId && item.kind !== 'message') {
      lastProcessBoundary = index;
    }
  });
  const responseIndexes = items.flatMap((item, index) => (
    index > lastProcessBoundary
      && item.kind === 'message'
      && item.role === 'assistant'
      && item.runId === runId
      && !item.showingThinking
      ? [index]
      : []
  ));
  if (responseIndexes.length === 0) {
    return items;
  }
  const responseIndexSet = new Set(responseIndexes);
  const persistedIndex = responseIndexes.find((index) => items[index]?.id === messageId);
  const targetIndex = persistedIndex ?? responseIndexes[responseIndexes.length - 1];
  return items.flatMap((item, index) => {
    if (!responseIndexSet.has(index)) {
      return [item];
    }
    if (index !== targetIndex || item.kind !== 'message') {
      return [];
    }
    return [{ ...item, id: messageId || item.id, responseCompleted: true }];
  });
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
