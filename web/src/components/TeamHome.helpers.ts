import type { ConversationAgent, ProjectFileEntry, ProjectFilesPayload, TimelineItem } from '../types/events';
import { agentOfficeAppearance } from '../utils/officeAppearance';
import { officeCharacterIdleFramePath } from '../utils/officeSpritePaths';

export function teamAgentAvatarSrc(agent: ConversationAgent, officeIndex: number) {
  if (agent.customAppearanceImage?.trim()) return agent.customAppearanceImage;
  return officeCharacterIdleFramePath(agentOfficeAppearance(agent, officeIndex));
}

export type TeamReviewFileItem = Extract<TimelineItem, { kind: 'file' }>;

export function teamReviewFileItems(items: TimelineItem[]): TeamReviewFileItem[] {
  const seen = new Set<string>();
  const reviewed: TeamReviewFileItem[] = [];

  for (let index = items.length - 1; index >= 0; index -= 1) {
    const item = items[index];
    if (item.kind !== 'file' || seen.has(item.path)) continue;
    seen.add(item.path);
    reviewed.push(item);
  }

  return reviewed;
}

export type ProjectFileTreeRow = {
  entry: ProjectFileEntry;
  depth: number;
  expanded: boolean;
  loading: boolean;
};

export function projectFileTreeRows(
  rootEntries: ProjectFileEntry[],
  directoryPayloads: Record<string, ProjectFilesPayload | undefined>,
  expandedPaths: Set<string>,
  loadingPaths: Set<string>,
  query: string,
): ProjectFileTreeRow[] {
  const normalizedQuery = query.trim().toLowerCase();
  const rows: ProjectFileTreeRow[] = [];

  function matches(entry: ProjectFileEntry) {
    return !normalizedQuery || entry.name.toLowerCase().includes(normalizedQuery) || entry.path.toLowerCase().includes(normalizedQuery);
  }

  function append(entry: ProjectFileEntry, depth: number) {
    const expanded = entry.type === 'directory' && expandedPaths.has(entry.path);
    if (matches(entry)) {
      rows.push({
        entry,
        depth,
        expanded,
        loading: loadingPaths.has(entry.path),
      });
    }
    if (expanded) {
      const children = directoryPayloads[entry.path]?.entries || [];
      children.forEach((child) => append(child, depth + 1));
    }
  }

  rootEntries.forEach((entry) => append(entry, 0));
  return rows;
}
