import type { TimelineItem } from './types/events';

// orderTimelineItemsByTurn 保留 turn 首次出现的位置，并把之后到达的 run 事件收回同一 turn 块。
// 这样排队输入会立即可见，实际执行时也不会与自己的处理过程和最终回复分离。
export function orderTimelineItemsByTurn(items: TimelineItem[]): TimelineItem[] {
  const turnByRun = new Map<string, string>();
  for (const item of items) {
    if (item.runId && item.turnId) {
      turnByRun.set(item.runId, item.turnId);
    }
  }

  const resolvedTurnId = (item: TimelineItem) => item.turnId || (item.runId ? turnByRun.get(item.runId) : undefined);
  const itemsByTurn = new Map<string, TimelineItem[]>();
  for (const item of items) {
    const turnId = resolvedTurnId(item);
    if (!turnId) {
      continue;
    }
    const grouped = itemsByTurn.get(turnId) || [];
    grouped.push(item);
    itemsByTurn.set(turnId, grouped);
  }

  const emittedTurns = new Set<string>();
  const ordered: TimelineItem[] = [];
  for (const item of items) {
    const turnId = resolvedTurnId(item);
    if (!turnId) {
      ordered.push(item);
      continue;
    }
    if (emittedTurns.has(turnId)) {
      continue;
    }
    ordered.push(...(itemsByTurn.get(turnId) || []));
    emittedTurns.add(turnId);
  }
  return ordered;
}
