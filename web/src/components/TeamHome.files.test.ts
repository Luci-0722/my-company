import { projectFileIconKind, projectFileTreeRows } from './TeamHome.helpers';
import type { ProjectFileEntry, ProjectFilesPayload } from '../types/events';

function entry(path: string, type: ProjectFileEntry['type'], size = 0): ProjectFileEntry {
  return {
    name: path.split('/').at(-1) || path,
    path,
    type,
    size,
    modifiedAt: '2026-06-16T00:00:00Z',
  };
}

const rootEntries = [
  entry('cmd', 'directory'),
  entry('AGENTS.md', 'file', 8192),
];

const payloads: Record<string, ProjectFilesPayload> = {
  '.': {
    path: '.',
    type: 'directory',
    entries: rootEntries,
  },
  cmd: {
    path: 'cmd',
    type: 'directory',
    entries: [
      entry('cmd/nocode', 'directory'),
      entry('cmd/README.md', 'file', 128),
    ],
  },
  'cmd/nocode': {
    path: 'cmd/nocode',
    type: 'directory',
    entries: [
      entry('cmd/nocode/main.go', 'file', 256),
    ],
  },
};

const expandedRows = projectFileTreeRows(
  rootEntries,
  payloads,
  new Set(['cmd', 'cmd/nocode']),
  new Set(),
  '',
);

const expandedPaths = expandedRows.map((row) => `${row.depth}:${row.entry.path}`);

if (expandedPaths.join('|') !== '0:cmd|1:cmd/nocode|2:cmd/nocode/main.go|1:cmd/README.md|0:AGENTS.md') {
  throw new Error(`项目文件应按展开目录直接树状展示，实际顺序：${expandedPaths.join('|')}`);
}

const loadingRows = projectFileTreeRows(rootEntries, payloads, new Set(['cmd']), new Set(['cmd']), '');

if (!loadingRows.find((row) => row.entry.path === 'cmd')?.loading) {
  throw new Error('正在读取的目录行应标记 loading，方便界面提示读取中');
}

const filteredRows = projectFileTreeRows(rootEntries, payloads, new Set(['cmd']), new Set(), 'readme');

if (filteredRows.length !== 1 || filteredRows[0]?.entry.path !== 'cmd/README.md') {
  throw new Error('项目文件树搜索应在已展开路径里匹配文件名和路径');
}

if (projectFileIconKind(entry('docs/readme.md', 'file')) !== 'markdown') {
  throw new Error('Markdown 文件应使用 markdown 图标');
}

if (projectFileIconKind(entry('cmd/main.go', 'file')) !== 'go') {
  throw new Error('Go 文件应使用 go 图标');
}

if (projectFileIconKind(entry('.gitignore', 'file')) !== 'config') {
  throw new Error('点开头配置文件应使用 config 图标');
}

if (projectFileIconKind(entry('web/logo.png', 'file')) !== 'image') {
  throw new Error('图片文件应使用 image 图标');
}
