import type { AgentEvent, TimelineItem } from './types/events';

export function findToolItemIndex(items: TimelineItem[], toolCallId: string | undefined, name?: string, runId?: string) {
  const matchesScope = (candidate: TimelineItem) => {
    return candidate.kind === 'tool' && (!runId || !candidate.runId || candidate.runId === runId);
  };

  if (toolCallId) {
    const directIndex = items.findIndex(
      (candidate) => candidate.kind === 'tool' && candidate.toolCallId === toolCallId && matchesScope(candidate),
    );
    if (directIndex >= 0) {
      return directIndex;
    }
  }

  for (let index = items.length - 1; index >= 0; index -= 1) {
    const candidate = items[index];
    if (candidate.kind === 'tool' && candidate.status === 'running' && (!name || candidate.name === name) && matchesScope(candidate)) {
      return index;
    }
  }
  return -1;
}

export function applyToolImagePreview(items: TimelineItem[], event: Extract<AgentEvent, { type: 'tool.image' }>): TimelineItem[] {
  const targetIndex = findToolItemIndex(items, event.toolCallId, event.name, event.runId);
  if (targetIndex < 0) {
    return items;
  }
  return items.map((item, index) =>
    index === targetIndex && item.kind === 'tool'
      ? { ...item, previewImageUrl: event.imageUrl }
      : item,
  );
}
