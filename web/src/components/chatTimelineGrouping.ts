import type { TimelineItem } from '../types/events';

export type TimelineActionItem = Exclude<TimelineItem, { kind: 'message' } | { kind: 'group-message' } | { kind: 'notice' }>;
export type TimelineProcessMessageItem = Extract<TimelineItem, { kind: 'process-message' }>;
export type TimelineFileItem = Extract<TimelineItem, { kind: 'file' }>;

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

export type TimelineActionBatch = {
  id: string;
  actions: TimelineActionGroup[];
  runId?: string;
};

export type TimelineProcessEntry =
  | { kind: 'commentary'; item: Extract<TimelineItem, { kind: 'message' }> }
  | { kind: 'thinking'; id: string }
  | { kind: 'inbox-batch'; id: string; items: TimelineProcessMessageItem[]; size: number }
  | { kind: 'action'; action: TimelineActionGroup };

export type TimelineProcessGroup = {
  id: string;
  runId: string;
  status: 'running' | 'completed' | 'failed' | 'cancelled';
  durationMs?: number;
  /** 进行中 run 的开始时间（毫秒时间戳），用于前端实时计时。 */
  startedAtMs?: number;
  entries: TimelineProcessEntry[];
};

export type TimelineProcessVisibleEntry =
  | Extract<TimelineProcessEntry, { kind: 'commentary' | 'inbox-batch' }>
  | { kind: 'action-batch'; batch: TimelineActionBatch };

export type TimelineFileSummary = {
  id: string;
  runId: string;
  files: TimelineFileItem[];
};

export type TimelineRenderEntry =
  | { kind: 'message'; item: Extract<TimelineItem, { kind: 'message' }>; itemIndex: number }
  | { kind: 'group-message'; item: Extract<TimelineItem, { kind: 'group-message' }> }
  | { kind: 'context-compression'; item: Extract<TimelineItem, { kind: 'context-compression' }> }
  | { kind: 'action'; action: TimelineActionGroup }
  | { kind: 'process'; process: TimelineProcessGroup }
  | { kind: 'file-summary'; summary: TimelineFileSummary };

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

function processStatuses(items: TimelineItem[]) {
  const statuses = new Map<string, TimelineProcessGroup['status']>();
  for (const item of items) {
    if (!item.runId) {
      continue;
    }
    if (item.runStatus) {
      statuses.set(item.runId, item.runStatus);
    }
    if (item.kind === 'message' && item.responseCompleted) {
      const current = statuses.get(item.runId);
      if (current !== 'failed' && current !== 'cancelled') {
        statuses.set(item.runId, 'completed');
      }
    }
  }
  return statuses;
}

function processDurations(items: TimelineItem[]) {
  const starts = new Map<string, number>();
  const finishes = new Map<string, number>();
  for (const item of items) {
    if (!item.runId || !('createdAt' in item) || !item.createdAt) {
      continue;
    }
    const timestamp = Date.parse(item.createdAt);
    if (!Number.isFinite(timestamp)) {
      continue;
    }
    if (item.kind === 'run-boundary') {
      if (item.phase === 'started') {
        starts.set(item.runId, timestamp);
      } else {
        finishes.set(item.runId, timestamp);
      }
      continue;
    }
    if (!starts.has(item.runId)) {
      starts.set(item.runId, timestamp);
    }
    if (item.kind === 'message' && item.responseCompleted && !finishes.has(item.runId)) {
      finishes.set(item.runId, timestamp);
    }
  }
  const durations = new Map<string, number>();
  for (const [runId, startedAt] of starts) {
    const finishedAt = finishes.get(runId);
    if (finishedAt !== undefined && finishedAt >= startedAt) {
      durations.set(runId, finishedAt - startedAt);
    }
  }
  return { durations, starts };
}

function appendProcessEntry(
  entries: TimelineRenderEntry[],
  runId: string,
  status: TimelineProcessGroup['status'],
  durationMs: number | undefined,
  startedAtMs: number | undefined,
  entry: TimelineProcessEntry,
) {
  const previous = entries[entries.length - 1];
  if (previous?.kind === 'process' && previous.process.runId === runId) {
    previous.process.entries.push(entry);
    previous.process.status = status;
    previous.process.durationMs = durationMs;
    previous.process.startedAtMs = startedAtMs;
    return;
  }
  entries.push({
    kind: 'process',
    process: {
      id: `process-${runId}-${entries.length}`,
      runId,
      status,
      durationMs,
      startedAtMs,
      entries: [entry],
    },
  });
}

function appendProcessAction(
  entries: TimelineRenderEntry[],
  item: TimelineActionItem,
  kind: TimelineActionKind,
  status: TimelineProcessGroup['status'],
  durationMs: number | undefined,
  startedAtMs: number | undefined,
) {
  if (!item.runId) {
    appendAction(entries, item, kind);
    return;
  }
  const previous = entries[entries.length - 1];
  const process = previous?.kind === 'process' && previous.process.runId === item.runId
    ? previous.process
    : undefined;
  const groupKey = actionGroupKey(item, kind);
  const previousProcessEntry = process?.entries[process.entries.length - 1];
  if (
    process
    && previousProcessEntry?.kind === 'action'
    && previousProcessEntry.action.groupKey === groupKey
  ) {
    previousProcessEntry.action.items.push(item);
    process.status = status;
    process.durationMs = durationMs;
    process.startedAtMs = startedAtMs;
    return;
  }
  appendProcessEntry(entries, item.runId, status, durationMs, startedAtMs, {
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

function appendProcessInboxMessage(
  entries: TimelineRenderEntry[],
  item: TimelineProcessMessageItem,
  status: TimelineProcessGroup['status'],
  durationMs: number | undefined,
  startedAtMs: number | undefined,
) {
  const previous = entries[entries.length - 1];
  const process = previous?.kind === 'process' && previous.process.runId === item.runId
    ? previous.process
    : undefined;
  const batchId = item.inboxBatch?.id || `inbox-${item.id}`;
  const previousProcessEntry = process?.entries[process.entries.length - 1];
  if (process && previousProcessEntry?.kind === 'inbox-batch' && previousProcessEntry.id === batchId) {
    previousProcessEntry.items.push(item);
    previousProcessEntry.size = Math.max(previousProcessEntry.size, item.inboxBatch?.size || previousProcessEntry.items.length);
    process.status = status;
    process.durationMs = durationMs;
    process.startedAtMs = startedAtMs;
    return;
  }
  appendProcessEntry(entries, item.runId, status, durationMs, startedAtMs, {
    kind: 'inbox-batch',
    id: batchId,
    items: [item],
    size: item.inboxBatch?.size || 1,
  });
}

// buildTimelineProcessVisibleEntries 把处理过程拆成可见说明与连续工具批次。
// 思考条目保留在“正在处理/已处理”详情中，同时作为工具批次边界。
export function buildTimelineProcessVisibleEntries(entries: TimelineProcessEntry[]): TimelineProcessVisibleEntry[] {
  const visibleEntries: TimelineProcessVisibleEntry[] = [];
  let activeBatch: TimelineActionBatch | undefined;
  for (const entry of entries) {
    if (entry.kind === 'thinking') {
      activeBatch = undefined;
      continue;
    }
    if (entry.kind === 'commentary' || entry.kind === 'inbox-batch') {
      visibleEntries.push(entry);
      activeBatch = undefined;
      continue;
    }
    if (activeBatch) {
      activeBatch.actions.push(entry.action);
      continue;
    }
    activeBatch = {
      id: `batch-${entry.action.id}`,
      actions: [entry.action],
      runId: entry.action.runId,
    };
    visibleEntries.push({
      kind: 'action-batch',
      batch: activeBatch,
    });
  }
  return visibleEntries;
}

// buildRunningTimelineProcessVisibleEntries 在任务运行时只暴露一个最新工具动作。
// 活跃工具优先；两个工具调用之间保留上一项的完成状态，直到下一项开始后替换。
export function buildRunningTimelineProcessVisibleEntries(entries: TimelineProcessEntry[]): TimelineProcessVisibleEntry[] {
  const visibleEntries = buildTimelineProcessVisibleEntries(entries);
  let currentAction: TimelineActionGroup | undefined;
  let latestAction: TimelineActionGroup | undefined;
  for (let entryIndex = visibleEntries.length - 1; entryIndex >= 0 && !currentAction; entryIndex -= 1) {
    const entry = visibleEntries[entryIndex];
    if (entry?.kind !== 'action-batch') continue;
    for (let actionIndex = entry.batch.actions.length - 1; actionIndex >= 0 && !currentAction; actionIndex -= 1) {
      const action = entry.batch.actions[actionIndex];
      for (let itemIndex = action.items.length - 1; itemIndex >= 0; itemIndex -= 1) {
        const item = action.items[itemIndex];
        latestAction ??= {
          ...action,
          id: `${action.id}-latest-${item.id}`,
          items: [item],
        };
        const active = item.kind === 'tool'
          ? item.status === 'running'
          : item.kind === 'permission'
            ? item.status === 'waiting'
            : item.kind === 'self-review' && item.status === 'running';
        if (active) {
          currentAction = {
            ...action,
            id: `${action.id}-current-${item.id}`,
            items: [item],
          };
          break;
        }
      }
    }
  }

  const visibleAction = currentAction ?? latestAction;
  const withoutActionBatches: TimelineProcessVisibleEntry[] = visibleEntries.filter((entry) => entry.kind !== 'action-batch');
  if (!visibleAction) return withoutActionBatches;
  withoutActionBatches.push({
    kind: 'action-batch',
    batch: {
      id: `batch-${visibleAction.id}`,
      actions: [visibleAction],
      runId: visibleAction.runId,
    },
  });
  return withoutActionBatches;
}

// buildTimelineRenderEntries 把持久化条目投影成“外部输入 → 处理过程 → 最终回复”。
export function buildTimelineRenderEntries(items: TimelineItem[]): TimelineRenderEntry[] {
  const entries: TimelineRenderEntry[] = [];
  const statuses = processStatuses(items);
  const { durations, starts } = processDurations(items);
  const filesByRun = new Map<string, TimelineFileItem[]>();
  for (const item of items) {
    if (item.kind === 'file' && item.runId) {
      const files = filesByRun.get(item.runId) || [];
      files.push(item);
      filesByRun.set(item.runId, files);
    }
  }
  const emittedFileSummaries = new Set<string>();
  const replacedFileToolCalls = new Set(items.flatMap((item) => item.kind === 'file' && item.toolCallId ? [item.toolCallId] : []));
  const replacedMessageToolCalls = new Set(items.flatMap((item) => item.kind === 'process-message' && item.direction === 'outbound' && item.toolCallId ? [item.toolCallId] : []));
  items.forEach((item, itemIndex) => {
    if (item.kind === 'notice') {
      return;
    }
    if (item.kind === 'context-compression') {
      entries.push({ kind: 'context-compression', item });
      return;
    }
    if (item.kind === 'process-message' && item.direction === 'injected') {
      const status = statuses.get(item.runId) || item.runStatus || 'running';
      appendProcessInboxMessage(entries, item, status, durations.get(item.runId), starts.get(item.runId));
      return;
    }
    if (item.kind === 'group-message') {
      if (cleanText(item.content) || item.attachments?.length) {
        entries.push({ kind: 'group-message', item });
      }
      return;
    }
    if (item.kind === 'message') {
      const thinking = cleanText(item.thinkingContent);
      const content = cleanText(item.content);
      const thinkingOnly = item.role === 'assistant'
        && item.showingThinking
        && (!content || content === thinking);
      if (item.role === 'assistant' && item.runId && !item.responseCompleted) {
        const status = statuses.get(item.runId) || item.runStatus || 'running';
        if (item.showingThinking && status === 'running') {
          const previous = entries[entries.length - 1];
          const lastProcessEntry = previous?.kind === 'process'
            ? previous.process.entries[previous.process.entries.length - 1]
            : undefined;
          if (previous?.kind !== 'process' || previous.process.runId !== item.runId || lastProcessEntry?.kind !== 'thinking') {
            appendProcessEntry(entries, item.runId, status, durations.get(item.runId), starts.get(item.runId), { kind: 'thinking', id: `${item.id}-thinking` });
          }
        }
        if (!thinkingOnly && content) {
          appendProcessEntry(entries, item.runId, status, durations.get(item.runId), starts.get(item.runId), {
            kind: 'commentary',
            item: { ...item, content },
          });
        }
        return;
      }
      if (!thinkingOnly && (content || item.attachments?.length)) {
        entries.push({ kind: 'message', item: { ...item, content }, itemIndex });
        if (item.role === 'assistant' && item.responseCompleted && item.runId && !emittedFileSummaries.has(item.runId)) {
          const files = filesByRun.get(item.runId);
          if (files?.length) {
            entries.push({
              kind: 'file-summary',
              summary: {
                id: `file-summary-${item.runId}`,
                runId: item.runId,
                files,
              },
            });
            emittedFileSummaries.add(item.runId);
          }
        }
      }
      return;
    }
    const kind = actionKind(item, replacedFileToolCalls, replacedMessageToolCalls);
    if (kind) {
      const status = item.runId ? statuses.get(item.runId) || item.runStatus || 'running' : 'running';
      appendProcessAction(entries, item, kind, status, item.runId ? durations.get(item.runId) : undefined, item.runId ? starts.get(item.runId) : undefined);
    }
  });
  return entries;
}
