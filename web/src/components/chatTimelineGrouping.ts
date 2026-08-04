import type { TimelineItem, TimelineRunStatus } from '../types/events';

type ProcessItem = Exclude<TimelineItem, { kind: 'message' } | { kind: 'notice' }>;

export type TimelineActivity =
  | { id: string; kind: 'thinking'; content: string; sourceItemId: string }
  | { id: string; kind: 'item'; item: ProcessItem };

export type TimelineRenderEntry =
  | { kind: 'item'; item: TimelineItem; itemIndex: number; hideThinking: boolean }
  | {
    kind: 'activity-group';
    runId: string;
    runStatus: TimelineRunStatus;
    responseCompleted: boolean;
    activities: TimelineActivity[];
  }
  | { kind: 'notice-group'; channel: string; notices: Array<Extract<TimelineItem, { kind: 'notice' }>> };

type RunActivities = {
  activities: Array<TimelineActivity & { itemIndex: number }>;
  responseCompleted: boolean;
  statuses: TimelineRunStatus[];
};

function processActivity(item: TimelineItem): TimelineActivity | null {
  if (!item.runId) {
    return null;
  }
  if (item.kind === 'notice') {
    return null;
  }
  if (item.kind === 'message') {
    if (item.role !== 'assistant') {
      return null;
    }
    const content = item.showingThinking
      ? item.thinkingContent || item.content
      : item.thinkingContent;
    if (!content?.trim()) {
      return null;
    }
    return {
      id: `${item.id}-thinking`,
      kind: 'thinking',
      content,
      sourceItemId: item.id,
    };
  }
  if (item.kind === 'status' && item.tone === 'delivery') {
    return null;
  }
  return { id: item.id, kind: 'item', item };
}

function resolvedRunStatus(statuses: TimelineRunStatus[]): TimelineRunStatus {
  if (statuses.includes('failed')) {
    return 'failed';
  }
  if (statuses.includes('cancelled')) {
    return 'cancelled';
  }
  if (statuses.includes('completed')) {
    return 'completed';
  }
  return 'running';
}

export function buildTimelineRenderEntries(items: TimelineItem[]): TimelineRenderEntry[] {
  const runs = new Map<string, RunActivities>();

  items.forEach((item, itemIndex) => {
    if (!item.runId) {
      return;
    }
    const run = runs.get(item.runId) ?? { activities: [], responseCompleted: false, statuses: [] };
    if (item.runStatus) {
      run.statuses.push(item.runStatus);
    }
    if (item.kind === 'message' && item.role === 'assistant' && item.responseCompleted) {
      run.responseCompleted = true;
    }
    const activity = processActivity(item);
    if (activity) {
      run.activities.push({ ...activity, itemIndex });
    }
    runs.set(item.runId, run);
  });

  const groupedRuns = new Map(
    [...runs.entries()].filter(([, run]) => run.activities.length >= 2),
  );
  const firstActivityIndex = new Map<string, number>();
  const groupedItemIndexes = new Set<number>();
  const groupedThinkingRunIds = new Set<string>();

  groupedRuns.forEach((run, runId) => {
    firstActivityIndex.set(runId, run.activities[0].itemIndex);
    run.activities.forEach((activity) => {
      if (activity.kind === 'thinking') {
        groupedThinkingRunIds.add(runId);
        const source = items[activity.itemIndex];
        if (
          source?.kind === 'message'
          && (source.showingThinking || !source.responseCompleted || !source.content.trim())
        ) {
          groupedItemIndexes.add(activity.itemIndex);
        }
        return;
      }
      groupedItemIndexes.add(activity.itemIndex);
    });
  });

  const entries: TimelineRenderEntry[] = [];
  items.forEach((item, itemIndex) => {
    if (item.runId && firstActivityIndex.get(item.runId) === itemIndex) {
      const run = groupedRuns.get(item.runId);
      if (run) {
        entries.push({
          kind: 'activity-group',
          runId: item.runId,
          runStatus: resolvedRunStatus(run.statuses),
          responseCompleted: run.responseCompleted,
          activities: run.activities.map(({ itemIndex: _itemIndex, ...activity }) => activity),
        });
      }
    }
    if (groupedItemIndexes.has(itemIndex)) {
      return;
    }
    entries.push({
      kind: 'item',
      item,
      itemIndex,
      hideThinking: Boolean(item.runId && groupedThinkingRunIds.has(item.runId)),
    });
  });
  const groupedEntries: TimelineRenderEntry[] = [];
  for (const entry of entries) {
    if (entry.kind !== 'item' || entry.item.kind !== 'notice') {
      groupedEntries.push(entry);
      continue;
    }
    const previous = groupedEntries[groupedEntries.length - 1];
    if (previous?.kind === 'notice-group' && previous.channel === entry.item.channel) {
      previous.notices.push(entry.item);
    } else {
      groupedEntries.push({ kind: 'notice-group', channel: entry.item.channel, notices: [entry.item] });
    }
  }
  return groupedEntries;
}

export function timelineActivitySummary(activities: TimelineActivity[]) {
  const counts = {
    tools: 0,
    files: 0,
    thinking: 0,
    reviews: 0,
    compressions: 0,
    statuses: 0,
    failed: 0,
  };
  activities.forEach((activity) => {
    if (activity.kind === 'thinking') {
      counts.thinking += 1;
      return;
    }
    if (activity.item.kind === 'tool') {
      counts.tools += 1;
      if (activity.item.status === 'failed') {
        counts.failed += 1;
      }
      return;
    }
    if (activity.item.kind === 'file') {
      counts.files += 1;
      return;
    }
    if (activity.item.kind === 'self-review') {
      counts.reviews += 1;
      if (activity.item.status === 'failed') {
        counts.failed += 1;
      }
      return;
    }
    if (activity.item.kind === 'context-compression') {
      counts.compressions += 1;
      if (activity.item.status === 'failed') {
        counts.failed += 1;
      }
      return;
    }
    counts.statuses += 1;
    if (activity.item.tone === 'error') {
      counts.failed += 1;
    }
  });

  const details = [
    counts.tools ? `${counts.tools} 个工具` : '',
    counts.files ? `${counts.files} 个文件变更` : '',
    counts.thinking ? `${counts.thinking} 段思考` : '',
    counts.reviews ? `${counts.reviews} 项自检` : '',
    counts.compressions ? `${counts.compressions} 次上下文压缩` : '',
    counts.statuses ? `${counts.statuses} 条状态` : '',
    counts.failed ? `${counts.failed} 项失败` : '',
  ].filter(Boolean);
  return {
    count: activities.length,
    detail: details.join(' · '),
  };
}
