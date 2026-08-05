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
  items: TimelineActionItem[];
  runId?: string;
};

export type TimelineRenderEntry =
  | { kind: 'message'; item: Extract<TimelineItem, { kind: 'message' }>; itemIndex: number }
  | { kind: 'thinking'; id: string; runId?: string; itemIndex: number }
  | { kind: 'action'; action: TimelineActionGroup };

const HIDDEN_SUCCESS_TOOLS = new Set([
  'glob',
  'grep',
  'list',
  'list_files',
  'read',
  'read_file',
  'read_message',
  'search',
  'web_fetch',
  'web_search',
]);

const FILE_TOOLS = new Set(['edit', 'patch', 'write', 'write_file']);
const MESSAGE_TOOLS = new Set(['send_message']);
const COMMAND_TOOLS = new Set(['bash', 'exec', 'exec_command', 'shell']);

function cleanText(value: string | undefined) {
  const text = value?.trim() || '';
  return text === '...' || text === '…' ? '' : text;
}

function actionKind(item: TimelineActionItem): TimelineActionKind | null {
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
  if (MESSAGE_TOOLS.has(item.name) || FILE_TOOLS.has(item.name) || HIDDEN_SUCCESS_TOOLS.has(item.name)) {
    return null;
  }
  return COMMAND_TOOLS.has(item.name) ? 'command' : 'tool';
}

function appendAction(entries: TimelineRenderEntry[], item: TimelineActionItem, kind: TimelineActionKind) {
  const previous = entries[entries.length - 1];
  if (
    previous?.kind === 'action'
    && previous.action.kind === kind
    && previous.action.runId === item.runId
  ) {
    previous.action.items.push(item);
    return;
  }
  entries.push({
    kind: 'action',
    action: {
      id: `action-${kind}-${item.id}`,
      kind,
      items: [item],
      runId: item.runId,
    },
  });
}

// buildTimelineRenderEntries 把持久化条目投影成简洁的扁平时间线。
export function buildTimelineRenderEntries(items: TimelineItem[]): TimelineRenderEntry[] {
  const entries: TimelineRenderEntry[] = [];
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
    const kind = actionKind(item);
    if (kind) {
      appendAction(entries, item, kind);
    }
  });
  return entries;
}
