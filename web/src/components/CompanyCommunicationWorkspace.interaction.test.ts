// @ts-nocheck
import { readFileSync } from 'node:fs';
import {
  COMMUNICATION_PROJECT_TEAM_BATCH_SIZE,
  TEAM_WORKSPACE_TABS,
  communicationAgentUnread,
  communicationMemberStatus,
  communicationProjectGroups,
  communicationProjectName,
  communicationPreferredConversation,
  communicationSidebarConversationIDs,
  communicationTeamLeader,
  communicationTeamMembers,
  communicationTeamUnread,
  communicationTeams,
  communicationVisibleProjectTeams,
  reorderCommunicationProjects,
  reorderCommunicationTeams,
} from './CompanyCommunicationWorkspace.helpers';

const workspaceSource = readFileSync(new URL('./CompanyCommunicationWorkspace.tsx', import.meta.url), 'utf8');
const appSource = readFileSync(new URL('../App.tsx', import.meta.url), 'utf8');
const apiSource = readFileSync(new URL('../api/client.ts', import.meta.url), 'utf8');
const stylesSource = readFileSync(new URL('../styles/team-home.css', import.meta.url), 'utf8');
const pointerStartSource = workspaceSource.slice(
  workspaceSource.indexOf('function startPointerReorder'),
  workspaceSource.indexOf('function updatePointerReorder'),
);
const pointerUpdateSource = workspaceSource.slice(
  workspaceSource.indexOf('function updatePointerReorder'),
  workspaceSource.indexOf('function finishPointerReorder'),
);

const base = {
  threadId: 'thread',
  team: { teamTemplateId: 'dev', name: '', leaderAgentType: '', agentTypes: [] },
  workspacePath: '/workspace/project',
  reasoningEffort: '',
  createdAt: '2026-08-20T00:00:00Z',
};

const leaderByRole = { id: 'leader-role', type: 'lead', name: '负责人', role: 'team_leader', joinedAt: '' };
const leaderByFlag = { id: 'leader-flag', type: 'lead', name: '主管', role: 'employee', isLeader: true, joinedAt: '' };
const worker = { id: 'worker', employeeId: 'employee-worker', type: 'worker', name: '成员', role: 'employee', joinedAt: '' };
const assistant = { id: 'assistant', employeeId: 'employee-assistant', type: 'assistant', name: '苏晚', role: 'executive_assistant', joinedAt: '' };
const older = {
  ...base,
  id: 'older',
  kind: 'team',
  title: '旧团队',
  teamId: 'T1',
  team: { ...base.team, name: '旧团队' },
  participants: [leaderByRole, worker],
  updatedAt: '2026-08-20T01:00:00Z',
};
const newer = {
  ...base,
  id: 'newer',
  kind: 'team',
  title: '新团队',
  teamId: 'T2',
  team: { ...base.team, name: '新团队' },
  workspacePath: '/workspace/nocode_go/',
  participants: [worker, leaderByRole],
  updatedAt: '2026-08-20T02:00:00Z',
};
const company = {
  ...older,
  id: 'company',
  kind: 'company',
  title: '董事长办公室',
  team: { ...older.team, name: '董事长办公室' },
  workspacePath: '/workspace/nocode_agent',
  participants: [assistant],
  updatedAt: '2026-08-20T03:00:00Z',
};

if (TEAM_WORKSPACE_TABS.map((tab) => tab.id).join(',') !== 'chat,board,git,files,terminal,observability') {
  throw new Error('团队工作区一级页签必须固定为聊天、看板、Git、文件、终端和观测');
}

if (communicationTeams([older, company, newer]).map((item) => item.id).join(',') !== 'company,newer,older') {
  throw new Error('左栏必须始终置顶董事长办公室，其余团队按最近活动排序');
}

if (communicationTeams([
  { ...older, sidebarOrder: 0 },
  { ...newer, sidebarOrder: 1 },
  { ...company, sidebarOrder: 99, updatedAt: '2026-08-19T00:00:00Z' },
]).map((item) => item.id).join(',') !== 'company,older,newer') {
  throw new Error('手工排序必须覆盖普通团队活跃时间，但不能移动董事长办公室');
}

if (communicationPreferredConversation([older, company, newer], older.id)?.id !== older.id) {
  throw new Error('公司通讯必须继续使用仍然有效的当前或上次会话');
}

if (communicationPreferredConversation([older, company, newer], 'missing')?.id !== company.id
  || communicationPreferredConversation([older, company, newer], '')?.id !== company.id) {
  throw new Error('当前会话失效或为空时，公司通讯必须选择侧栏排序第一项');
}

if (communicationPreferredConversation([], 'missing') !== null) {
  throw new Error('没有任何会话时，公司通讯必须保留未选择状态');
}

if (communicationProjectName(newer) !== 'nocode_go') {
  throw new Error('团队副标题应使用工作路径的项目目录名');
}

const sameProject = {
  ...older,
  id: 'same-project',
  title: '同项目团队',
  team: { ...older.team, name: '同项目团队' },
  workspacePath: newer.workspacePath,
  updatedAt: '2026-08-20T01:30:00Z',
};
const projectGroups = communicationProjectGroups([older, sameProject, company, newer]);
if (projectGroups.length !== 3
  || projectGroups[0]?.name !== 'nocode_agent'
  || projectGroups[0]?.teams[0]?.id !== 'company'
  || projectGroups[1]?.name !== 'nocode_go'
  || projectGroups[1]?.teams.map((item) => item.id).join(',') !== 'newer,same-project'
  || projectGroups[2]?.teams[0]?.id !== 'older') {
  throw new Error('左栏必须把董事长办公室和普通团队按完整项目路径分组，并保持最近活动顺序');
}

if (reorderCommunicationProjects(projectGroups, projectGroups[2].key, projectGroups[1].key).join(',') !== 'company,older,newer,same-project'
  || reorderCommunicationProjects(projectGroups, projectGroups[0].key, projectGroups[1].key).join(',') !== communicationSidebarConversationIDs(projectGroups).join(',')) {
  throw new Error('普通项目必须支持调整顺序，董事长办公室所在项目必须固定置顶');
}

if (reorderCommunicationTeams(projectGroups, projectGroups[1].key, 'same-project', 'newer').join(',') !== 'company,same-project,newer,older'
  || reorderCommunicationTeams(projectGroups, projectGroups[0].key, 'company', 'company').join(',') !== communicationSidebarConversationIDs(projectGroups).join(',')) {
  throw new Error('同项目普通团队必须支持调整顺序，董事长办公室本身必须固定置顶');
}

const batchedTeams = Array.from({ length: 12 }, (_, index) => ({
  ...older,
  id: `batch-team-${index + 1}`,
}));
if (COMMUNICATION_PROJECT_TEAM_BATCH_SIZE !== 5
  || communicationVisibleProjectTeams(batchedTeams, 5, '').map((item) => item.id).join(',')
    !== batchedTeams.slice(0, 5).map((item) => item.id).join(',')
  || communicationVisibleProjectTeams(batchedTeams, 10, '').map((item) => item.id).join(',')
    !== batchedTeams.slice(0, 10).map((item) => item.id).join(',')
  || communicationVisibleProjectTeams(batchedTeams, 5, 'batch-team-12').map((item) => item.id).join(',')
    !== [...batchedTeams.slice(0, 5), batchedTeams[11]].map((item) => item.id).join(',')) {
  throw new Error('项目团队列表必须每批显示 5 个，并在首批之外额外保留当前团队');
}

if (communicationTeamLeader(company)?.id !== assistant.id) {
  throw new Error('董事长办公室必须默认选择 executive_assistant 秘书');
}

if (communicationTeamLeader({ ...newer, participants: [leaderByRole, leaderByFlag] })?.id !== leaderByFlag.id) {
  throw new Error('负责人选择必须优先使用 isLeader 标记');
}

if (communicationTeamLeader({ ...newer, participants: [worker, leaderByRole] })?.id !== leaderByRole.id
  || communicationTeamLeader({ ...newer, participants: [worker] })?.id !== worker.id
  || communicationTeamLeader({ ...newer, participants: [] }) !== null) {
  throw new Error('负责人选择必须按角色、首位成员和空团队依次回退');
}

if (communicationTeamMembers({ ...newer, participants: [worker, leaderByRole] })[0]?.id !== leaderByRole.id) {
  throw new Error('聊天对象列表必须把负责人置顶');
}

const summary = {
  totalUnread: 6,
  byConversation: {},
  byTarget: [],
  companyCommunicationUnread: 6,
  teamManagementUnread: 0,
  conversationTargetUnread: { newer: 2 },
  conversationAgentTargetUnread: { newer: { 'leader-role': 1, 'employee-worker': 3 } },
};

if (communicationAgentUnread(summary, newer.id, worker) !== 3 || communicationTeamUnread(summary, newer) !== 6) {
  throw new Error('团队未读数必须汇总群聊和每名员工会话');
}

if (communicationMemberStatus(false, 1) !== '待审批'
  || communicationMemberStatus(true, 0) !== '处理中'
  || communicationMemberStatus(false, 0) !== '空闲') {
  throw new Error('成员状态必须优先显示待审批，其次显示运行状态');
}

if (!workspaceSource.includes('listCompanyActiveRunConversationIDs')
  || !workspaceSource.includes('ACTIVE_RUN_REFRESH_INTERVAL_MS')
  || !workspaceSource.includes('runningConversationIDs.has(conversation.id)')
  || !workspaceSource.includes('project.teams.some((conversation) => runningConversationIDs.has(conversation.id))')
  || !workspaceSource.includes('communication-running-indicator')
  || !stylesSource.includes('@keyframes communication-running-spin')
  || !stylesSource.includes('@media (prefers-reduced-motion: reduce)')) {
  throw new Error('公司通讯必须轮询全公司运行快照，并在运行中的项目和团队行展示可访问的转圈提示');
}

if (!workspaceSource.includes('aria-label="通讯范围"')
  || !workspaceSource.includes('公司内')
  || !workspaceSource.includes('公司外')
  || !workspaceSource.includes('communicationProjectGroups(orderedConversations)')
  || !workspaceSource.includes('communication-project-group')
  || workspaceSource.includes('communication-fixed-list')
  || workspaceSource.includes("target === 'assistant'")
  || workspaceSource.includes('communication-navigation-avatar')
  || !workspaceSource.includes('TEAM_WORKSPACE_TABS.map')
  || !workspaceSource.includes('communicationTeamLeader(conversation)')
  || !workspaceSource.includes('communication-team-actions-trigger')
  || !workspaceSource.includes('修改团队名称')
  || !workspaceSource.includes('解散团队')
  || !workspaceSource.includes('communication-team-rename')
  || workspaceSource.includes('communication-navigation-footer')
  || workspaceSource.includes('暂无未读提醒')
  || !stylesSource.includes('grid-template-rows: auto minmax(0, 1fr)')) {
  throw new Error('通讯工作区必须统一董事长办公室与普通团队目录、五个页签和默认成员选择');
}

if (!workspaceSource.includes('communication-team-archive-button')
  || !workspaceSource.includes('aria-label={`归档团队：${communicationTeamName(conversation)}`}')
  || workspaceSource.indexOf('communication-team-archive-button') > workspaceSource.indexOf('communication-team-actions-trigger')
  || !workspaceSource.includes("archiveViewOpen ? '归档箱' : '项目与团队'")
  || !workspaceSource.includes("restoringTeamId === conversation.id ? '恢复中…' : '恢复团队'")
  || !workspaceSource.includes('disabled={archivingTeamId === conversation.id}')
  || appSource.includes('setArchiveTeamConfirmationId')
  || appSource.includes('team-archive-title')
  || !appSource.includes('archiveConversationById(conversationId).catch')
  || !apiSource.includes("'/api/conversations?archived=only'")
  || !apiSource.includes('`/api/conversations/${conversationId}/archive`')
  || !apiSource.includes('`/api/conversations/${conversationId}/restore`')
  || !workspaceSource.includes('<svg aria-hidden="true" viewBox="0 0 20 20">')
  || !workspaceSource.includes('title="归档团队"')
  || !stylesSource.includes('grid-template-columns: minmax(0, 1fr) 28px 26px')
  || !stylesSource.includes('.communication-team-row:hover .communication-team-archive-button')
  || !stylesSource.includes('.communication-archived-team-row')) {
  throw new Error('团队行必须在更多操作左侧提供快捷归档，并支持确认、归档箱展示与恢复');
}

if (!workspaceSource.includes('startPointerReorder')
  || !workspaceSource.includes('updatePointerReorder')
  || !workspaceSource.includes('onPointerCancel={cancelPointerReorder}')
  || !workspaceSource.includes('reorderCommunicationProjects')
  || !workspaceSource.includes('reorderCommunicationTeams')
  || !workspaceSource.includes("className={projectPinned ? undefined : 'sortable'}")
  || !workspaceSource.includes("(event) => startPointerReorder(event, 'project', project.key)")
  || !workspaceSource.includes("conversation.kind !== 'company' ? ' sortable' : ''")
  || !workspaceSource.includes("(event) => startPointerReorder(event, 'team', project.key, conversation.id)")
  || workspaceSource.includes('communication-sort-handle')
  || workspaceSource.includes('communication-sort-spacer')
  || pointerStartSource.includes('setPointerCapture')
  || !pointerUpdateSource.includes('event.currentTarget.setPointerCapture(event.pointerId)')
  || !appSource.includes('onReorderConversations={reorderConversationSidebar}')
  || stylesSource.includes('.communication-sort-handle')
  || !stylesSource.includes('.communication-project-group > header.sortable')
  || !stylesSource.includes('.communication-team-row.sortable > .communication-navigation-item.team')
  || !stylesSource.includes('.communication-team-row.sortable.dragging > .communication-navigation-item.team')
  || !stylesSource.includes('.communication-project-group.drop-target > header')) {
  throw new Error('普通项目和团队必须整行拖动，单击不能被指针捕获吞掉，并保持董事长办公室固定置顶');
}

if (!workspaceSource.includes('COLLAPSED_PROJECTS_STORAGE_KEY')
  || !workspaceSource.includes('collapsedProjectKeys.has(project.key)')
  || !workspaceSource.includes('toggleProjectCollapsed(project.key)')
  || !workspaceSource.includes('aria-expanded={!projectCollapsed}')
  || !workspaceSource.includes('hidden={projectCollapsed}')
  || !stylesSource.includes('.communication-project-toggle')) {
  throw new Error('每个项目必须支持展开和收起团队列表，并在浏览器本地记住折叠状态');
}

if (!workspaceSource.includes('visibleTeamCountByProject')
  || !workspaceSource.includes('communicationVisibleProjectTeams(')
  || !workspaceSource.includes('expandProjectTeams(project.key, project.teams.length)')
  || !workspaceSource.includes('collapseProjectTeams(project.key)')
  || !workspaceSource.includes('展开更多（剩余 {hiddenTeamCount}）')
  || !workspaceSource.includes('收起')
  || !stylesSource.includes('.communication-project-pagination')) {
  throw new Error('项目下团队过多时必须按每批 5 个逐步展开，并支持收起和保留当前团队');
}

if (!workspaceSource.includes("conversation.kind !== 'company' && (")
  || !workspaceSource.includes("const companyOfficeSelected = teamConversation?.kind === 'company'")
  || !workspaceSource.includes('!companyOfficeSelected && (')
  || !workspaceSource.includes('!companyOfficeSelected && <button')
  || !workspaceSource.includes("companyOfficeSelected ? ' · 董事长助理'")) {
  throw new Error('董事长办公室必须隐藏团队管理和群聊入口，并在成员栏明确显示董事长助理');
}

if (!workspaceSource.includes('memberPanelOpen')
  || !workspaceSource.includes('communication-member-panel')
  || !workspaceSource.includes('communication-side-rail')
  || !workspaceSource.includes("selectSidePanel('members')")
  || !workspaceSource.includes("selectSidePanel('changes')")
  || !workspaceSource.includes('MembersPanelIcon')
  || !workspaceSource.includes('ChangesPanelIcon')
  || !workspaceSource.includes('收起成员面板')
  || !workspaceSource.includes('收起变更面板')
  || !workspaceSource.includes('communication-change-files')
  || !workspaceSource.includes('TimelineFileDetail')
  || !workspaceSource.includes('SIDE_PANEL_WIDTH_STORAGE_KEY')
  || !workspaceSource.includes('startSidePanelResize')
  || !workspaceSource.includes('resizeSidePanelByKeyboard')
  || !workspaceSource.includes('aria-label="调整右侧栏宽度"')
  || !stylesSource.includes('.communication-side-resize-handle')
  || !stylesSource.includes('--communication-side-panel-width')
  || !workspaceSource.includes('setMemberPanelOpen(true)')
  || !workspaceSource.includes('team-group-avatar-board')
  || !workspaceSource.includes('team-group-avatar-head three')
  || workspaceSource.includes('communication-chat-target')
  || workspaceSource.includes('communication-member-panel-collapsed-label')
  || !workspaceSource.includes('团队群聊')
  || workspaceSource.includes('onOpenTeamSettings')
  || workspaceSource.includes('团队设置</button>')
  || !workspaceSource.includes('查看资料')
  || !workspaceSource.includes('编辑能力')
  || !workspaceSource.includes('memberMenuId')
  || !workspaceSource.includes('data-member-actions={member.id}')
  || !workspaceSource.includes('更多员工操作：')
  || !workspaceSource.includes('onOpenEmployeeDetail')
  || !appSource.includes('detailOnly')
  || !appSource.includes('scopeConversationId={activeConversation.id}')
  || !appSource.includes('communicationPreferredConversation(conversations, conversationId)')
  || !appSource.includes('onOpenFileChange={(selection) =>')
  || !appSource.includes('fileChangeSelection={communicationFileChangeSelection}')
  || !appSource.includes('selectConversation(targetConversation.id, defaultTargetAgentId)')
  || !appSource.includes("|| (targetConversation.id === conversationId ? agentId : '')")
  || !appSource.includes('accessScope="auto"')) {
  throw new Error('默认负责人、右侧成员资料和能力编辑、次级群聊及团队作用域看板必须完成接线');
}

if (!appSource.includes("const communicationToolPanel = activeConversation && communicationWorkspaceTab !== 'chat'")
  || !appSource.includes('communicationEmployeeDetail && activeConversation ?')
  || !appSource.includes("communicationWorkspaceTab === 'observability'")
  || !appSource.includes('conversationId: activeConversation.id')
  || !appSource.includes('agents: communicationTeamMembers(activeConversation).map')
  || !appSource.includes("&& communicationScope === 'internal'\n    ) {\n      setCommunicationWorkspaceTab('files');")
  || appSource.includes("&& activeConversation?.kind !== 'company'\n    ) {\n      setCommunicationWorkspaceTab('files');")) {
  throw new Error('公司会话必须在通讯页内复用工具面板、秘书资料和代码引用文件页签');
}

if (!stylesSource.includes('grid-template-columns: 248px minmax(0, 1fr)')
  || !stylesSource.includes('.communication-navigation.open')
  || !stylesSource.includes('.communication-project-group > header')
  || !stylesSource.includes('grid-template-columns: minmax(0, 1fr) 286px')
  || !stylesSource.includes('.communication-team-chat.members-collapsed')
  || !stylesSource.includes('.communication-side-rail')
  || !stylesSource.includes('grid-template-columns: minmax(0, 1fr) 44px')
  || !stylesSource.includes('grid-template-columns: minmax(0, 1fr) 44px')
  || !stylesSource.includes('flex-direction: column')
  || !stylesSource.includes('grid-column: 2')
  || !stylesSource.includes('grid-column: 1')
  || !stylesSource.includes('.communication-team-chat.changes-open')
  || !stylesSource.includes('overflow-x: auto')) {
  throw new Error('通讯工作区必须使用项目侧栏、右侧竖向成员/变更栏、窄屏会话抽屉和可横向滚动页签');
}
