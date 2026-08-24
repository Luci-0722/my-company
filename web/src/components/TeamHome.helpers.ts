import type { ConversationAgent, ProjectFileEntry, ProjectFilesPayload, ProjectGitChange, ProjectStatus, TimelineItem } from '../types/events';
import { agentOfficeAppearance } from '../utils/officeAppearance';
import { officeCharacterIdleFramePath } from '../utils/officeSpritePaths';

export type TeamHomeTab = 'overview' | 'changes' | 'terminal' | 'files' | 'positions';

export type TeamContextTab = 'board' | 'overview' | 'changes' | 'files' | 'terminal';

export const TEAM_CONTEXT_TOOL_ITEMS: ReadonlyArray<{ id: TeamContextTab; label: string; icon: string }> = [
  { id: 'board', label: '看板', icon: '/assets/ui-icons/pixel-office-actions/team-task-board.png' },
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

export function projectFileHasUnsavedChanges(savedValue: string, editorValue: string, canEdit: boolean) {
  return canEdit && savedValue !== editorValue;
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

export type RenderedDiffRow =
  | { kind: 'gap'; count: number }
  | {
      kind: 'code';
      change: 'context' | 'add' | 'del';
      content: string;
      oldLineNumber: number | null;
      newLineNumber: number | null;
    };

export function renderUnifiedDiff(diff?: string): RenderedDiffRow[] {
  if (!diff) return [];

  const lines = diff.split('\n');
  const hasHunkHeader = lines.some((line) => line.startsWith('@@'));
  const rows: RenderedDiffRow[] = [];
  let oldLineNumber: number | null = null;
  let newLineNumber: number | null = null;
  let previousNewLineNumber: number | null = null;

  // 运行时文件事件只保存工具参数里的新旧片段，没有完整文件行号和 hunk 头。
  // 这类预览仍按各自片段的相对行号渲染，避免把原始补丁头直接展示给用户。
  if (!hasHunkHeader) {
    oldLineNumber = 1;
    newLineNumber = 1;
  }

  for (const line of lines) {
    const hunk = line.match(/^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,\d+)? @@/);
    if (hunk) {
      const oldStart = Number(hunk[1]);
      const newStart = Number(hunk[2]);
      const unmodifiedCount = previousNewLineNumber === null
        ? Math.max(0, newStart - 1)
        : Math.max(0, newStart - previousNewLineNumber);
      if (unmodifiedCount > 0) rows.push({ kind: 'gap', count: unmodifiedCount });
      oldLineNumber = oldStart;
      newLineNumber = newStart;
      previousNewLineNumber = newStart;
      continue;
    }

    if (oldLineNumber === null || newLineNumber === null || line.startsWith('\\ No newline')) continue;

    if (line.startsWith('+') && !line.startsWith('+++')) {
      rows.push({
        kind: 'code',
        change: 'add',
        content: line.slice(1),
        oldLineNumber: null,
        newLineNumber,
      });
      newLineNumber += 1;
      previousNewLineNumber = newLineNumber;
      continue;
    }
    if (line.startsWith('-') && !line.startsWith('---')) {
      rows.push({
        kind: 'code',
        change: 'del',
        content: line.slice(1),
        oldLineNumber,
        newLineNumber: null,
      });
      oldLineNumber += 1;
      continue;
    }
    if (!line.startsWith(' ')) continue;

    rows.push({
      kind: 'code',
      change: 'context',
      content: line.slice(1),
      oldLineNumber,
      newLineNumber,
    });
    oldLineNumber += 1;
    newLineNumber += 1;
    previousNewLineNumber = newLineNumber;
  }

  return rows;
}

export type DiffSyntaxTokenKind = 'plain' | 'comment' | 'keyword' | 'string' | 'number' | 'function' | 'type' | 'operator';

export type DiffSyntaxToken = {
  kind: DiffSyntaxTokenKind;
  text: string;
};

type DiffSyntaxLanguage = 'plain' | 'typescript' | 'go' | 'css' | 'json' | 'shell' | 'python' | 'markup' | 'markdown';

const DIFF_SYNTAX_KEYWORDS: Partial<Record<DiffSyntaxLanguage, Set<string>>> = {
  typescript: new Set(['as', 'async', 'await', 'break', 'case', 'catch', 'class', 'const', 'continue', 'default', 'delete', 'do', 'else', 'enum', 'export', 'extends', 'false', 'finally', 'for', 'from', 'function', 'get', 'if', 'implements', 'import', 'in', 'instanceof', 'interface', 'let', 'new', 'null', 'of', 'private', 'protected', 'public', 'readonly', 'return', 'set', 'static', 'super', 'switch', 'this', 'throw', 'true', 'try', 'type', 'typeof', 'undefined', 'var', 'void', 'while', 'with', 'yield']),
  go: new Set(['break', 'case', 'chan', 'const', 'continue', 'default', 'defer', 'else', 'fallthrough', 'false', 'for', 'func', 'go', 'goto', 'if', 'import', 'interface', 'map', 'nil', 'package', 'range', 'return', 'select', 'struct', 'switch', 'true', 'type', 'var']),
  css: new Set(['and', 'important', 'not', 'only', 'or']),
  json: new Set(['false', 'null', 'true']),
  shell: new Set(['case', 'do', 'done', 'elif', 'else', 'esac', 'export', 'fi', 'for', 'function', 'if', 'in', 'local', 'readonly', 'select', 'then', 'until', 'while']),
  python: new Set(['and', 'as', 'assert', 'async', 'await', 'break', 'class', 'continue', 'def', 'del', 'elif', 'else', 'except', 'False', 'finally', 'for', 'from', 'global', 'if', 'import', 'in', 'is', 'lambda', 'None', 'nonlocal', 'not', 'or', 'pass', 'raise', 'return', 'True', 'try', 'while', 'with', 'yield']),
  markup: new Set([]),
  markdown: new Set([]),
};

function diffSyntaxLanguage(path: string): DiffSyntaxLanguage {
  const extension = path.toLowerCase().split('.').at(-1) || '';
  if (['ts', 'tsx', 'js', 'jsx', 'mjs', 'cjs'].includes(extension)) return 'typescript';
  if (extension === 'go') return 'go';
  if (['css', 'scss', 'sass', 'less'].includes(extension)) return 'css';
  if (['json', 'jsonl'].includes(extension)) return 'json';
  if (['sh', 'bash', 'zsh', 'fish'].includes(extension)) return 'shell';
  if (extension === 'py') return 'python';
  if (['html', 'htm', 'xml', 'svg', 'vue', 'svelte'].includes(extension)) return 'markup';
  if (['md', 'mdx'].includes(extension)) return 'markdown';
  return 'plain';
}

export function diffSyntaxTokens(code: string, path: string): DiffSyntaxToken[] {
  const language = diffSyntaxLanguage(path);
  if (language === 'plain' || !code) return [{ kind: 'plain', text: code }];

  const tokens: DiffSyntaxToken[] = [];
  const keywords = DIFF_SYNTAX_KEYWORDS[language] || new Set<string>();
  const push = (kind: DiffSyntaxTokenKind, text: string) => {
    if (!text) return;
    const previous = tokens.at(-1);
    if (previous?.kind === kind) previous.text += text;
    else tokens.push({ kind, text });
  };
  let cursor = 0;

  while (cursor < code.length) {
    if (code.startsWith('//', cursor) || code.startsWith('/*', cursor) || (language === 'markup' && code.startsWith('<!--', cursor))) {
      push('comment', code.slice(cursor));
      break;
    }
    if ((language === 'shell' || language === 'python') && code[cursor] === '#') {
      push('comment', code.slice(cursor));
      break;
    }

    const character = code[cursor];
    if (character === '"' || character === "'" || character === '`') {
      const quote = character;
      let end = cursor + 1;
      while (end < code.length) {
        if (code[end] === '\\') end += 2;
        else if (code[end] === quote) {
          end += 1;
          break;
        } else end += 1;
      }
      push('string', code.slice(cursor, end));
      cursor = end;
      continue;
    }

    if (/\d/.test(character)) {
      const number = code.slice(cursor).match(/^(?:0[xob][\da-f]+|\d+(?:\.\d+)?)/i)?.[0] || character;
      push('number', number);
      cursor += number.length;
      continue;
    }

    if (/[A-Za-z_$]/.test(character)) {
      const identifier = code.slice(cursor).match(/^[A-Za-z_$][\w$]*/)?.[0] || character;
      const nextCharacter = code.slice(cursor + identifier.length).match(/^\s*(.)/)?.[1];
      let kind: DiffSyntaxTokenKind = 'plain';
      if (keywords.has(identifier)) kind = 'keyword';
      else if (nextCharacter === '(') kind = 'function';
      else if (/^[A-Z]/.test(identifier)) kind = 'type';
      push(kind, identifier);
      cursor += identifier.length;
      continue;
    }

    if (/[=+\-*/%<>!&|?:.,;{}()[\]]/.test(character)) push('operator', character);
    else push('plain', character);
    cursor += 1;
  }

  return tokens;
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
