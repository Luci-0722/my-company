import type { TimelineItem } from '../types/events';

export type TimelineActionItem = Exclude<TimelineItem, { kind: 'message' } | { kind: 'notice' }>;

export type TimelineActionKind =
  | 'command'
  | 'tool'
  | 'file'
  | 'outbound'
  | 'permission'
  | 'review'
  | 'status'
  | 'error';

export type TimelineActionGroup = {
  id: string;
  kind: TimelineActionKind;
  groupKey: string;
  items: TimelineActionItem[];
  runId?: string;
};

export type TimelineRenderEntry =
  | { kind: 'message'; item: Extract<TimelineItem, { kind: 'message' }>; itemIndex: number }
  | { kind: 'thinking'; id: string; runId?: string; itemIndex: number }
  | { kind: 'action'; action: TimelineActionGroup };

const FILE_TOOLS = new Set(['edit', 'write']);
const MESSAGE_TOOLS = new Set(['send_message']);
const COMMAND_TOOLS = new Set(['bash']);

function cleanText(value: string | undefined) {
  const text = value?.trim() || '';
  return text === '...' || text === '…' ? '' : text;
}

function actionKind(item: TimelineActionItem, replacedFileToolCalls: Set<string>, replacedMessageToolCalls: Set<string>): TimelineActionKind | null {
  if (item.kind === 'file') {
    return 'file';
  }
  if (item.kind === 'process-message') {
    return item.direction === 'outbound' ? 'outbound' : null;
  }
  if (item.kind === 'permission') {
    return 'permission';
  }
  if (item.kind === 'self-review') {
    return item.status === 'failed' ? 'error' : 'review';
  }
  if (item.kind === 'context-compression') {
    return item.status === 'failed' ? 'error' : null;
  }
  if (item.kind === 'status') {
    if (item.tone === 'delivery') {
      return null;
    }
    if (item.tone !== 'error' && /(?:正在)?(?:自动)?压缩上下文|上下文压缩/.test(item.text)) {
      return null;
    }
    return item.tone === 'error' ? 'error' : 'status';
  }
  if (item.kind !== 'tool') {
    return null;
  }
  if (item.status === 'failed' || item.status === 'cancelled') {
    return 'error';
  }
  if (item.status === 'completed' && MESSAGE_TOOLS.has(item.name) && replacedMessageToolCalls.has(item.toolCallId)) {
    return null;
  }
  if (item.status === 'completed' && FILE_TOOLS.has(item.name) && replacedFileToolCalls.has(item.toolCallId)) {
    return null;
  }
  return COMMAND_TOOLS.has(item.name) ? 'command' : 'tool';
}

function actionGroupKey(item: TimelineActionItem, kind: TimelineActionKind) {
  if (item.kind === 'tool') {
    return `${kind}:${item.name}`;
  }
  return kind;
}

function appendAction(entries: TimelineRenderEntry[], item: TimelineActionItem, kind: TimelineActionKind) {
  const groupKey = actionGroupKey(item, kind);
  const previous = entries[entries.length - 1];
  if (
    previous?.kind === 'action'
    && previous.action.groupKey === groupKey
    && previous.action.runId === item.runId
  ) {
    previous.action.items.push(item);
    return;
  }
  entries.push({
    kind: 'action',
    action: {
      id: `action-${groupKey}-${item.id}`,
      kind,
      groupKey,
      items: [item],
      runId: item.runId,
    },
  });
}

// buildTimelineRenderEntries 把持久化条目投影成简洁的扁平时间线。
export function buildTimelineRenderEntries(items: TimelineItem[]): TimelineRenderEntry[] {
  const entries: TimelineRenderEntry[] = [];
  const replacedFileToolCalls = new Set(items.flatMap((item) => item.kind === 'file' && item.toolCallId ? [item.toolCallId] : []));
  const replacedMessageToolCalls = new Set(items.flatMap((item) => item.kind === 'process-message' && item.direction === 'outbound' && item.toolCallId ? [item.toolCallId] : []));
  items.forEach((item, itemIndex) => {
    if (item.kind === 'notice') {
      return;
    }
    if (item.kind === 'message') {
      const thinking = cleanText(item.thinkingContent);
      const content = cleanText(item.content);
      if (item.role === 'assistant' && item.showingThinking && item.runStatus === 'running') {
        const previous = entries[entries.length - 1];
        if (previous?.kind !== 'thinking' || previous.runId !== item.runId) {
          entries.push({
            kind: 'thinking',
            id: `${item.id}-thinking`,
            runId: item.runId,
            itemIndex,
          });
        }
      }
      const thinkingOnly = item.role === 'assistant'
        && item.showingThinking
        && (!content || content === thinking);
      if (!thinkingOnly && (content || item.attachments?.length)) {
        entries.push({ kind: 'message', item: { ...item, content }, itemIndex });
      }
      return;
    }
    const kind = actionKind(item, replacedFileToolCalls, replacedMessageToolCalls);
    if (kind) {
      appendAction(entries, item, kind);
    }
  });
  return entries;
}
