import type { ConversationAgent, ProjectFileEntry, ProjectFilesPayload, ProjectGitChange, ProjectStatus, TimelineItem } from '../types/events';
import { agentOfficeAppearance } from '../utils/officeAppearance';
import { officeCharacterIdleFramePath } from '../utils/officeSpritePaths';

export type TeamHomeTab = 'overview' | 'changes' | 'terminal' | 'files' | 'positions';

export type TeamContextTab = 'overview' | 'changes' | 'files' | 'terminal';

export const TEAM_CONTEXT_TOOL_ITEMS: ReadonlyArray<{ id: TeamContextTab; label: string; icon: string }> = [
  { id: 'overview', label: '状态', icon: '/assets/ui-icons/pixel-office-actions/team-status.png' },
  { id: 'changes', label: 'Git', icon: '/assets/ui-icons/pixel-office-actions/team-git.png' },
  { id: 'files', label: '文件', icon: '/assets/ui-icons/pixel-office-actions/team-files.png' },
  { id: 'terminal', label: '终端', icon: '/assets/ui-icons/pixel-office-actions/team-terminal.png' },
];

export function teamHomeVisibleTabs(): { id: TeamHomeTab; label: string }[] {
  return [
    { id: 'overview', label: '概览' },
    { id: 'changes', label: '审查' },
    { id: 'terminal', label: '终端' },
    { id: 'files', label: '项目文件' },
    { id: 'positions', label: '岗位' },
  ];
}

export function teamAgentAvatarSrc(agent: ConversationAgent, officeIndex: number) {
  if (agent.customAppearanceImage?.trim()) return agent.customAppearanceImage;
  return officeCharacterIdleFramePath(agentOfficeAppearance(agent, officeIndex));
}

export type TeamReviewFileItem = Extract<TimelineItem, { kind: 'file' }>;
export type TeamReviewGitItem = ProjectGitChange & {
  kind: 'git';
  agentId?: string;
};
export type TeamReviewItem = TeamReviewFileItem | TeamReviewGitItem;

export function teamReviewAgentOptions(agents: ConversationAgent[], items: TeamReviewItem[]): string[] {
  const agentIds = new Set(agents.map((agent) => agent.id));
  for (const item of items) {
    if (item.agentId) agentIds.add(item.agentId);
  }
  return Array.from(agentIds);
}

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

export function projectGitReviewItems(projectStatus: ProjectStatus | null, source: string): TeamReviewGitItem[] {
  const git = projectStatus?.git;
  if (!git?.available) return [];
  if (source === 'uncommitted') {
    return (git.uncommittedChanges || []).map((item) => ({ ...item, kind: 'git' }));
  }
  if (source.startsWith('commit:')) {
    const hash = source.slice('commit:'.length);
    const commit = (git.commits || []).find((item) => item.hash === hash);
    return (commit?.changes || []).map((item) => ({ ...item, kind: 'git' }));
  }
  return [];
}

export type ProjectFileTreeRow = {
  entry: ProjectFileEntry;
  depth: number;
  expanded: boolean;
  loading: boolean;
};

export type ProjectFileIconKind =
  | 'archive'
  | 'code'
  | 'config'
  | 'directory'
  | 'document'
  | 'go'
  | 'image'
  | 'json'
  | 'markdown'
  | 'script'
  | 'style'
  | 'text';

export function projectFileIconKind(entry: Pick<ProjectFileEntry, 'name' | 'type'>): ProjectFileIconKind {
  if (entry.type === 'directory') return 'directory';
  const name = entry.name.toLowerCase();
  const extension = name.includes('.') ? name.split('.').at(-1) || '' : '';

  if (name === 'go.mod' || name === 'go.sum' || extension === 'go') return 'go';
  if (extension === 'md' || extension === 'mdx') return 'markdown';
  if (extension === 'json' || extension === 'jsonl') return 'json';
  if (['js', 'jsx', 'ts', 'tsx', 'mjs', 'cjs'].includes(extension)) return 'code';
  if (['css', 'scss', 'sass', 'less'].includes(extension)) return 'style';
  if (['sh', 'bash', 'zsh', 'fish', 'ps1'].includes(extension)) return 'script';
  if (['png', 'jpg', 'jpeg', 'gif', 'webp', 'svg', 'ico'].includes(extension)) return 'image';
  if (['zip', 'gz', 'tgz', 'rar', '7z'].includes(extension)) return 'archive';
  if (['txt', 'log', 'csv', 'tsv'].includes(extension)) return 'text';
  if (
    name.startsWith('.') ||
    name.includes('config') ||
    ['env', 'toml', 'yaml', 'yml', 'ini', 'lock'].includes(extension)
  ) {
    return 'config';
  }
  return 'document';
}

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
