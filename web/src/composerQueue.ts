import type { MessageAttachment, PluginMention } from './types/events';

export type ComposerQueuedMessageStatus = 'queued' | 'sending' | 'sent' | 'failed';

export type ComposerQueuedMessage = {
  id: string;
  conversationId: string;
  agentId: string;
  text: string;
  attachments: MessageAttachment[];
  pluginMentions: PluginMention[];
  diagnostics?: { capture: 'summary' | 'detail' };
  status: ComposerQueuedMessageStatus;
  createdAt: string;
  error?: string;
};

export type ComposerQueueState = Record<string, ComposerQueuedMessage[]>;

function nextComposerQueueId() {
  return globalThis.crypto?.randomUUID?.() ?? `queued-${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

export function createComposerQueuedMessage(
  input: Pick<ComposerQueuedMessage, 'conversationId' | 'agentId' | 'text' | 'attachments'> & Partial<Pick<ComposerQueuedMessage, 'pluginMentions' | 'diagnostics'>>,
): ComposerQueuedMessage {
  return {
    ...input,
    pluginMentions: input.pluginMentions ? input.pluginMentions.map((item) => ({ ...item })) : [],
    diagnostics: { capture: input.diagnostics?.capture === 'detail' ? 'detail' : 'summary' },
    id: nextComposerQueueId(),
    status: 'queued',
    createdAt: new Date().toISOString(),
  };
}

function composerQueueKey(conversationId: string, agentId: string) {
  return `${conversationId}:${agentId}`;
}

function updateQueuedMessage(state: ComposerQueueState, messageId: string, update: (message: ComposerQueuedMessage) => ComposerQueuedMessage): ComposerQueueState {
  let changed = false;
  const next: ComposerQueueState = {};
  for (const [key, messages] of Object.entries(state)) {
    next[key] = messages.map((message) => {
      if (message.id !== messageId) {
        return message;
      }
      changed = true;
      return update(message);
    });
  }
  return changed ? next : state;
}

export function enqueueComposerMessage(state: ComposerQueueState, message: ComposerQueuedMessage): ComposerQueueState {
  const key = composerQueueKey(message.conversationId, message.agentId);
  return { ...state, [key]: [...(state[key] ?? []), message] };
}

export function queuedMessagesForTarget(state: ComposerQueueState, conversationId: string | null | undefined, agentId: string | null | undefined): ComposerQueuedMessage[] {
  if (!conversationId || !agentId) {
    return [];
  }
  return state[composerQueueKey(conversationId, agentId)] ?? [];
}

export function markQueuedMessageSending(state: ComposerQueueState, messageId: string): ComposerQueueState {
  return updateQueuedMessage(state, messageId, (message) => ({ ...message, status: 'sending', error: undefined }));
}

export function markQueuedMessageFailed(state: ComposerQueueState, messageId: string, error: string): ComposerQueueState {
  return updateQueuedMessage(state, messageId, (message) => ({ ...message, status: 'failed', error }));
}

export function removeQueuedMessage(state: ComposerQueueState, messageId: string): ComposerQueueState {
  let changed = false;
  const next: ComposerQueueState = {};
  for (const [key, messages] of Object.entries(state)) {
    const filtered = messages.filter((message) => message.id !== messageId);
    if (filtered.length !== messages.length) {
      changed = true;
    }
    if (filtered.length > 0) {
      next[key] = filtered;
    }
  }
  return changed ? next : state;
}

export function findQueuedMessage(state: ComposerQueueState, messageId: string): ComposerQueuedMessage | null {
  for (const messages of Object.values(state)) {
    const match = messages.find((message) => message.id === messageId);
    if (match) {
      return match;
    }
  }
  return null;
}

export function queuedMessagesReadyForFlush(
  state: ComposerQueueState,
  conversationId: string | null | undefined,
  agentId: string | null | undefined,
  sendingIds: ReadonlySet<string>,
): ComposerQueuedMessage[] {
  if (!conversationId || !agentId) {
    return [];
  }
  // 队列数组顺序就是发送顺序：默认为入队顺序，手动排序后以用户调整的顺序为准。
  return queuedMessagesForTarget(state, conversationId, agentId)
    .filter((item) => item.status === 'queued' && !sendingIds.has(item.id));
}

export function moveQueuedMessage(state: ComposerQueueState, messageId: string, offset: -1 | 1): ComposerQueueState {
  if (offset !== -1 && offset !== 1) {
    return state;
  }
  for (const [key, messages] of Object.entries(state)) {
    const index = messages.findIndex((message) => message.id === messageId);
    if (index < 0) {
      continue;
    }
    const target = index + offset;
    if (target < 0 || target >= messages.length) {
      return state;
    }
    const next = [...messages];
    [next[index], next[target]] = [next[target], next[index]];
    return { ...state, [key]: next };
  }
  return state;
}

export function queuedMessageErrorText(caught: unknown) {
  if (caught instanceof Error && caught.message.trim()) {
    return '发送失败，请稍后重试';
  }
  return '发送失败，请稍后重试';
}
