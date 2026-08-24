// @ts-nocheck
import { readFileSync } from 'node:fs';
import { diffSyntaxTokens, projectFileHasUnsavedChanges, projectGitReviewItems, renderUnifiedDiff, TEAM_CONTEXT_TOOL_ITEMS, teamAgentAvatarSrc, teamHomeVisibleTabs, teamReviewAgentOptions, teamReviewFileItems } from './TeamHome.helpers';
import type { ProjectStatus, TimelineItem } from '../types/events';

const visibleTeamHomeTabIds: string[] = teamHomeVisibleTabs().map((tab) => tab.id);
const teamHomeSource = readFileSync(new URL('./TeamHome.tsx', import.meta.url), 'utf8');
const teamHomeCss = readFileSync(new URL('../styles/team-home.css', import.meta.url), 'utf8');

if (!projectFileHasUnsavedChanges('原始内容', '修改后的内容', true)
  || projectFileHasUnsavedChanges('原始内容', '原始内容', true)
  || projectFileHasUnsavedChanges('原始内容', '修改后的内容', false)) {
  throw new Error('文件脏状态应基于当前内容与已保存内容比较，撤销回原文后必须恢复为未修改');
}

if (teamHomeSource.includes('window.confirm(')
  || !teamHomeSource.includes('不保存并')
  || !teamHomeSource.includes('保存并')
  || !teamHomeSource.includes('team-file-unsaved-dialog')) {
  throw new Error('文件切换和关闭应使用应用内三选项弹窗，不能调用浏览器确认框');
}

if (!teamHomeSource.includes('team-metric-action') || !teamHomeSource.includes('onOpenApprovalCenter')) {
  throw new Error('团队工作台的待审批指标应能打开全局审批中心');
}

if (!teamHomeSource.includes('activeTab: TeamContextTab')
  || !teamHomeSource.includes("activeTab === 'overview'")
  || !teamHomeSource.includes("activeTab === 'changes'")
  || !teamHomeSource.includes("activeTab === 'files'")
  || !teamHomeSource.includes("activeTab === 'terminal'")) {
  throw new Error('公司通讯团队工作区必须由外部工具栏控制状态、Git、文件和终端内容');
}

if (TEAM_CONTEXT_TOOL_ITEMS.map((item) => item.id).join(',') !== 'board,overview,changes,files,terminal'
  || !TEAM_CONTEXT_TOOL_ITEMS.some((item) => item.id === 'board' && item.label === '看板' && item.icon.endsWith('/team-task-board.png'))
  || !TEAM_CONTEXT_TOOL_ITEMS.some((item) => item.id === 'changes' && item.label === 'Git' && item.icon.endsWith('/team-git.png'))) {
  throw new Error('团队工具栏应提供看板、状态、Git、文件和终端入口，并使用各自的像素图标');
}

if (!teamHomeSource.includes('export function TeamContextPanel') || !teamHomeSource.includes('team-context-member-list')) {
  throw new Error('团队管理应提供可嵌入公司通讯右栏的真实团队上下文组件');
}

if (!teamHomeSource.includes('loadProjectFileReference')
  || !teamHomeSource.includes('highlightedReferenceLineRef')
  || !teamHomeSource.includes('引用对应的文件或行号已不存在。')
  || !teamHomeCss.includes('.team-file-reference-line.highlighted')) {
  throw new Error('文件面板应读取代码引用上下文、定位高亮目标行，并用应用内中文弹窗处理失效引用');
}

if (!teamHomeCss.includes('grid-template-columns: 320px minmax(0, 1fr);')
  || !teamHomeCss.includes('grid-template-rows: minmax(0, 1fr);')
  || !teamHomeCss.includes('@media (max-width: 620px)')
  || !teamHomeCss.includes('grid-template-rows: minmax(220px, 42%) minmax(0, 1fr);')) {
  throw new Error('内嵌文件面板必须在桌面使用左侧目录、右侧内容布局，并在窄屏回到上下布局');
}

if (!teamHomeSource.includes("supportsAgentFilter ? '全部员工' : '不区分员工'")
  || !teamHomeSource.includes('disabled={!supportsAgentFilter}')) {
  throw new Error('Git 变更没有员工归属时，应明确显示不区分员工并禁用筛选');
}

if (!teamHomeSource.includes('switchProjectGitBranch')
  || !teamHomeSource.includes('commitProjectGitChanges')
  || !teamHomeSource.includes('pushProjectGitBranch')
  || !teamHomeSource.includes('切换 Git 分支')
  || !teamHomeSource.includes('提交全部')
  || !teamHomeSource.includes('team-git-history')) {
  throw new Error('Git 工作区必须支持显示和切换分支、提交全部修改、推送当前分支并浏览提交记录');
}

if (!teamHomeSource.includes('team-git-commit-toggle')
  || !teamHomeSource.includes('aria-expanded={commitPanelOpen}')
  || !teamHomeSource.includes('git?.available && commitPanelOpen')) {
  throw new Error('提交入口应位于 Git 工具栏，并且只在用户点击后展开提交说明区域');
}

if (!teamHomeSource.includes('loadProjectGitCommit')
  || !teamHomeSource.includes('正在读取 Git 状态…')
  || !teamHomeSource.includes('正在读取提交 Diff…')
  || !teamHomeCss.includes('.team-git-loading-state')) {
  throw new Error('Git 首屏应展示明确加载态，历史提交 Diff 必须在用户选择后按需读取');
}

if (!teamHomeSource.includes("? 'uncommitted' : `commit:${commit.hash}`")
  || !teamHomeSource.includes('再次点击返回工作区修改')
  || !teamHomeSource.includes('aria-pressed={activeReviewSource')) {
  throw new Error('再次点击右侧已选提交时，应解除选中并返回工作区修改');
}

if (!teamHomeSource.includes('team-file-error-dialog')
  || !teamHomeSource.includes('Git 操作失败')
  || !teamHomeSource.includes('role="alertdialog"')) {
  throw new Error('Git 操作错误必须使用可关闭的中文弹窗展示');
}

if (!teamHomeSource.includes("expanded ? '收起' : 'Diff'")
  || !teamHomeCss.includes('grid-row: 1 / span 2;')
  || !teamHomeCss.includes('white-space: nowrap;')) {
  throw new Error('Diff 操作应固定在文件行右侧并保持单行紧凑显示');
}

const renderedDiff = renderUnifiedDiff([
  'diff --git a/panel.ts b/panel.ts',
  'index 123..456 100644',
  '@@ -3,2 +3,3 @@',
  ' const before = 1;',
  '-const removed = 2;',
  '+const added = 3;',
  '+return added;',
  '@@ -10,1 +11,1 @@',
  ' export default added;',
].join('\n'));
if (renderedDiff.some((row) => row.kind === 'code' && row.content.startsWith('diff --git'))
  || !renderedDiff.some((row) => row.kind === 'gap' && row.count === 2)
  || !renderedDiff.some((row) => row.kind === 'gap' && row.count === 5)
  || !renderedDiff.some((row) => row.kind === 'code' && row.change === 'add' && row.newLineNumber === 4)
  || !renderedDiff.some((row) => row.kind === 'code' && row.change === 'del' && row.oldLineNumber === 4)) {
  throw new Error(`Diff 应隐藏原始补丁头并渲染代码、真实行号和未修改区间，实际 ${JSON.stringify(renderedDiff)}`);
}

const renderedRuntimeDiff = renderUnifiedDiff([
  'diff --git a/internal/model.go b/internal/model.go',
  '--- a/internal/model.go',
  '+++ b/internal/model.go',
  '-type Option struct {',
  '-  ID string',
  '+type Option struct {',
  '+  ID string',
  '+  Enabled bool',
].join('\n'));
if (renderedRuntimeDiff.length !== 5
  || renderedRuntimeDiff[0]?.kind !== 'code'
  || renderedRuntimeDiff[0].change !== 'del'
  || renderedRuntimeDiff[0].oldLineNumber !== 1
  || renderedRuntimeDiff[2]?.kind !== 'code'
  || renderedRuntimeDiff[2].change !== 'add'
  || renderedRuntimeDiff[2].newLineNumber !== 1) {
  throw new Error(`没有 hunk 头的运行时 Diff 也应按相对行号渲染，实际 ${JSON.stringify(renderedRuntimeDiff)}`);
}

if (!teamHomeSource.includes('diff-gap-row')
  || !teamHomeSource.includes('行未修改')
  || !teamHomeSource.includes('没有可渲染的代码差异')
  || !teamHomeSource.includes('team-change-stats')) {
  throw new Error('Git 审查应使用 Codex 风格的结构化代码差异渲染');
}

const renderedSyntaxTokens = diffSyntaxTokens('export const width = 260;', '/workspace/panel.ts');
if (!renderedSyntaxTokens.some((token) => token.kind === 'keyword' && token.text.includes('export'))
  || !renderedSyntaxTokens.some((token) => token.kind === 'number' && token.text === '260')) {
  throw new Error(`TypeScript diff 应渲染关键字和数字语法色，实际 ${JSON.stringify(renderedSyntaxTokens)}`);
}

if (visibleTeamHomeTabIds.includes('chat')) {
  throw new Error('团队工作台不应再展示独立聊天页签，聊天统一进入公司级聊天软件');
}

const normalAvatar = teamAgentAvatarSrc({
  id: 'agent-a',
  type: '001',
  name: '夏予',
  joinedAt: '',
  appearance: 'style-01',
}, 1);

if (normalAvatar !== '/assets/office-sprites/characters/style-01/idle/character-style-01-idle-01.png') {
  throw new Error('聊天任务成员头像应使用已入库的 Q 版 idle 帧，不能引用不存在的旧 walking 单图');
}

const assistantAvatar = teamAgentAvatarSrc({
  id: 'assistant-a',
  type: 'executive_assistant',
  role: 'executive_assistant',
  name: '苏晚',
  joinedAt: '',
  appearance: 'assistant-03',
}, 1);

if (assistantAvatar !== '/assets/office-sprites/characters/assistant-03/idle/character-assistant-03-idle-01.png') {
  throw new Error('聊天任务里的董事长助理头像应使用助理自己的 Q 版 idle 帧');
}

const customAvatar = teamAgentAvatarSrc({
  id: 'agent-custom',
  type: '001',
  name: '叶鑫',
  joinedAt: '',
  appearance: 'style-04',
  customAppearanceImage: 'data:image/png;base64,custom-team-avatar',
}, 1);

if (customAvatar !== 'data:image/png;base64,custom-team-avatar') {
  throw new Error('聊天任务成员上传自定义形象后，头像应优先使用自定义图片');
}

const reviewAgentOptions = teamReviewAgentOptions([
  { id: 'agent-a', type: '001', name: '叶鑫', joinedAt: '' },
  { id: 'agent-b', type: '002', name: '苏眠', joinedAt: '' },
], []);

if (reviewAgentOptions.join(',') !== 'agent-a,agent-b') {
  throw new Error(`没有运行时修改时，员工筛选也应列出全部团队成员，实际 ${reviewAgentOptions.join(',')}`);
}

const reviewEvents: TimelineItem[] = [
  {
    id: 'first-office-scene',
    kind: 'file',
    path: '/Users/lucheng/Projects/nocode_go/web/src/components/pixel-office/officeScene.ts',
    summary: '第一次修改场景文件',
    changeType: 'modify',
    diff: 'diff --git a/officeScene.ts b/officeScene.ts\n-old\n+new',
    agentId: 'agent-a',
  },
  {
    id: 'filesystem-compat',
    kind: 'file',
    path: '/Users/lucheng/Projects/nocode_go/internal/tools/filesystem_compat.go',
    summary: '修改文件工具',
    changeType: 'modify',
    diff: 'diff --git a/filesystem_compat.go b/filesystem_compat.go\n-before\n+after',
    agentId: 'agent-b',
  },
  {
    id: 'latest-office-scene',
    kind: 'file',
    path: '/Users/lucheng/Projects/nocode_go/web/src/components/pixel-office/officeScene.ts',
    summary: '第二次修改场景文件',
    changeType: 'modify',
    diff: 'diff --git a/officeScene.ts b/officeScene.ts\n-before\n+after',
    agentId: 'agent-c',
  },
];

const reviewFiles = teamReviewFileItems(reviewEvents);

if (reviewFiles.length !== 2) {
  throw new Error(`审查页应按文件路径去重展示被修改文件，实际数量 ${reviewFiles.length}`);
}

if (reviewFiles[0]?.path !== '/Users/lucheng/Projects/nocode_go/web/src/components/pixel-office/officeScene.ts') {
  throw new Error('审查页应按最新修改时间优先展示文件');
}

if (reviewFiles[0]?.summary !== '第二次修改场景文件' || !reviewFiles[0]?.diff?.includes('+after')) {
  throw new Error('审查页同一路径应保留最新一次修改摘要和 diff 对比');
}

const projectStatus = {
  workspace: {
    path: '/Users/lucheng/Projects/nocode_go',
    name: 'nocode_go',
  },
  git: {
    available: true,
    branch: 'main',
    head: 'abc1234',
    dirtyFiles: 1,
    uncommittedChanges: [
      {
        id: 'git-uncommitted-web-src-app-tsx',
        source: 'uncommitted',
        path: '/Users/lucheng/Projects/nocode_go/web/src/App.tsx',
        summary: 'Git 未提交修改',
        changeType: 'modify',
        diff: 'diff --git a/web/src/App.tsx b/web/src/App.tsx\n+未提交',
      },
    ],
    commits: [
      {
        hash: 'abc123456789',
        shortHash: 'abc1234',
        title: '支持审查提交',
        authoredAt: '2026-06-17T10:00:00Z',
        changes: [
          {
            id: 'git-commit-abc1234-internal-api-handlers-project-go',
            source: 'commit',
            commitHash: 'abc123456789',
            commitTitle: '支持审查提交',
            path: '/Users/lucheng/Projects/nocode_go/internal/api/handlers_project.go',
            summary: 'abc1234 支持审查提交',
            changeType: 'modify',
            diff: 'diff --git a/internal/api/handlers_project.go b/internal/api/handlers_project.go\n+提交修改',
          },
        ],
      },
    ],
  },
} satisfies ProjectStatus;

const uncommittedReviewItems = projectGitReviewItems(projectStatus, 'uncommitted');
if (uncommittedReviewItems.length !== 1 || uncommittedReviewItems[0]?.source !== 'uncommitted') {
  throw new Error(`审查页应能展示 git 未提交修改，实际 ${JSON.stringify(uncommittedReviewItems)}`);
}

const commitReviewItems = projectGitReviewItems(projectStatus, 'commit:abc123456789');
if (commitReviewItems.length !== 1 || commitReviewItems[0]?.commitTitle !== '支持审查提交') {
  throw new Error(`审查页应能按指定 git 提交展示修改，实际 ${JSON.stringify(commitReviewItems)}`);
}
