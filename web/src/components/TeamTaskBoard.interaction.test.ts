// @ts-nocheck
import { readFileSync } from 'node:fs';
import { groupTaskBoardTeamsByProject, teamTaskBoardCanAccept, teamTaskBoardUsesCompanyAccess, teamTaskProjectName, teamTaskTeamLabel } from './TeamTaskBoard.helpers.ts';
import { buildTeamTaskFlowLayout, unresolvedTaskDependencyIDs } from './TeamTaskFlow.helpers.ts';

const boardSource = readFileSync(new URL('./TeamTaskBoard.tsx', import.meta.url), 'utf8');
const boardStyles = readFileSync(new URL('../styles/pixel-office.css', import.meta.url), 'utf8');
const appSource = readFileSync(new URL('../App.tsx', import.meta.url), 'utf8');
const pixelOfficeSource = readFileSync(new URL('./PixelOfficeScene.tsx', import.meta.url), 'utf8');

function team(id: string, name: string, workspacePath: string) {
  return {
    id,
    teamId: id,
    kind: 'team',
    title: name,
    threadId: id,
    team: { name },
    participants: [],
    workspacePath,
    reasoningEffort: '',
    createdAt: '',
    updatedAt: '',
  };
}

const conversations = [
  team('team-a', '开发团队', '/workspace/alpha'),
  team('team-b', '测试团队', '/workspace/alpha/'),
  team('team-c', '开发团队', 'C:\\workspace\\beta'),
  team('team-d', '运营团队', ''),
];

if (!teamTaskBoardUsesCompanyAccess({ kind: 'team' }, 'company')
  || teamTaskBoardUsesCompanyAccess({ kind: 'team' })
  || !teamTaskBoardUsesCompanyAccess({ kind: 'company' })) {
  throw new Error('右侧团队看板应能保持团队展示，同时显式使用公司操作作用域');
}

if (!teamTaskBoardCanAccept({ status: 'review', origin: 'chairman' }, true)
  || teamTaskBoardCanAccept({ status: 'review', origin: 'chairman' }, false)
  || !teamTaskBoardCanAccept({ status: 'review', origin: 'team' }, false)
  || teamTaskBoardCanAccept({ status: 'review', origin: 'team' }, true)
  || teamTaskBoardCanAccept({ status: 'completed', origin: 'chairman' }, true)) {
  throw new Error('验收按钮必须同时遵守任务来源、待验收状态和公司/团队权限边界');
}

const groups = groupTaskBoardTeamsByProject(conversations);
if (groups.length !== 3 || groups[0].name !== 'alpha' || groups[0].teams.length !== 2 || groups[1].name !== 'beta') {
  throw new Error(`作战地图应按完整工作目录分类项目，实际 ${JSON.stringify(groups)}`);
}

if (teamTaskProjectName(conversations[3]) !== '未设置项目') {
  throw new Error('没有工作目录的团队应进入“未设置项目”分类');
}

if (teamTaskTeamLabel(conversations[0]) !== '开发团队 · alpha' || teamTaskTeamLabel(conversations[2]) !== '开发团队 · beta') {
  throw new Error('同名团队的选择项必须带项目名称以便区分');
}

if (!boardSource.includes('aria-label="项目筛选"')
  || !boardSource.includes('company-task-project-head')
  || !boardSource.includes('teamTaskTeamLabel(team)')
  || !boardStyles.includes('.company-task-project-head')) {
  throw new Error('作战地图必须接入项目筛选、项目分组行和带项目名的团队标签');
}

if (!boardSource.includes('openCompanyTeamBoard(team)')
  || !boardSource.includes('renderTeamBoard(focusedCompanyTeam?.teamId || conversation.teamId)')
  || !boardSource.includes('← 公司总览')
  || boardSource.includes('onSelectConversation(team.id)')) {
  throw new Error('公司作战地图必须原地打开团队看板，并提供返回公司总览的入口');
}

if (!boardSource.includes('cellTasks.map((task) => renderCard(task, true))')
  || !boardSource.includes('className="company-task-cell-list"')
  || boardSource.includes('className="team-task-more"')
  || !boardStyles.includes('.company-task-cell-list')
  || !boardStyles.includes('overflow-y: auto')) {
  throw new Error('状态格必须直接展示全部任务卡并支持格内滚动，不能再折叠成 +N');
}

if (!boardStyles.includes('place-items: center')
  || /\.team-task-board-shell\s*\{[^}]*transform:\s*translateY\(/s.test(boardStyles)) {
  throw new Error('作战地图外壳必须保持视口居中，不能添加纵向偏移');
}

if (!/\.team-task-board-backdrop\.modal\s*\{[^}]*padding:\s*0/s.test(boardStyles)
  || !/\.team-task-board-backdrop\.modal \.team-task-board-shell\s*\{[^}]*width:\s*100vw[^}]*height:\s*100dvh[^}]*border:\s*0/s.test(boardStyles)) {
  throw new Error('弹窗版团队看板必须铺满整个浏览器视口，不能保留外层留白或边框');
}

if (!boardSource.includes("variant?: 'modal' | 'embedded'")
  || !boardSource.includes('team-task-board-backdrop ${variant}')
  || !boardStyles.includes('.team-task-board-backdrop.embedded')
  || !boardStyles.includes('min-width: 1090px')) {
  throw new Error('团队看板应支持嵌入公司通讯右侧工作区，并允许五列内容横向滚动查看');
}

if (!boardSource.includes('listTeamTasks(scopeConversationId, scopedTeamId ? { teamId: scopedTeamId } : {})')
  || !appSource.includes('accessScope="company"')
  || !pixelOfficeSource.includes('accessScope="company"')) {
  throw new Error('右侧通讯看板和团队办公室全屏看板必须按当前团队过滤任务，并显式使用公司操作作用域');
}

if (!boardSource.includes('team-task-card-quick-action')
  || !boardSource.includes("runCardAction(event, task, quickAction)")
  || !boardSource.includes("quickAction === 'accept' ? '验收通过' : '归档'")
  || !boardSource.includes("{ selectUpdated: false }")
  || !boardStyles.includes('.team-task-card-quick-action.accept')
  || !boardStyles.includes('.team-task-card-quick-action.archive')) {
  throw new Error('待验收和已完成卡片必须直接提供验收通过与归档快捷操作，且不能顺带打开详情');
}

if (!boardSource.includes('aria-label="任务详情侧栏"')
  || !boardSource.includes('team-task-agent-plans')
  || !boardSource.includes('team-task-card-progress')
  || !boardSource.includes('getTeamTask(selectedTaskId, scopeConversationId)')
  || !boardStyles.includes('right: 0')
  || !boardStyles.includes('.team-task-agent-plan')) {
  throw new Error('点击任务卡后必须在右侧详情栏展示总进度和按 Agent 分组的 Todo 计划');
}

const flowTasks = [
  { id: 'root', title: '根任务', status: 'in_progress', createdAt: '2026-08-13T00:00:00Z' },
  { id: 'upstream', parentTaskId: 'root', title: '上游实现', status: 'in_progress', createdAt: '2026-08-13T00:01:00Z' },
  { id: 'upstream-parallel', parentTaskId: 'root', title: '并行上游', status: 'in_progress', createdAt: '2026-08-13T00:01:30Z' },
  { id: 'downstream', parentTaskId: 'root', dependencyTaskIds: ['upstream'], title: '下游集成', status: 'unclaimed', createdAt: '2026-08-13T00:02:00Z' },
];
const flow = buildTeamTaskFlowLayout(flowTasks);
const flowNodes = new Map(flow.nodes.map((node) => [node.task.id, node]));
if (flowNodes.get('root')?.level !== 0 || flowNodes.get('root')?.y !== 24 || flowNodes.get('upstream')?.level !== 1 || flowNodes.get('downstream')?.level !== 2
  || flow.edges.some((edge) => edge.toTaskId === 'downstream' && edge.fromTaskId !== 'upstream')) {
  throw new Error(`任务流应按根任务、上游、下游依赖从左到右排布，实际 ${JSON.stringify(flow)}`);
}
if (unresolvedTaskDependencyIDs(flowTasks.find((task) => task.id === 'downstream'), flowTasks).join(',') !== 'upstream') {
  throw new Error('上游未验收时，下游卡片必须显示等待依赖');
}
if (!boardSource.includes("const [teamView, setTeamView] = useState<'flow' | 'board'>('flow')")
  || !boardSource.includes('aria-label="任务依赖流"')
  || !boardSource.includes('上游验收后，系统自动解锁并唤醒下游负责人')
  || !boardSource.includes('dependencyTaskIds: draft.dependencyTaskIds')
  || !boardStyles.includes('.team-task-flow-line.completed')) {
  throw new Error('团队看板必须提供任务流视图、依赖连线、创建依赖入口和自动接力说明');
}

const acceptActionIndex = boardSource.indexOf('{canAcceptSelectedTask && <button type="button" className="accept" onClick={() => runAction(selectedTask, \'accept\')}>验收通过</button>}');
const assignActionIndex = boardSource.indexOf('{selectedTask.status !== \'completed\' && selectedTask.status !== \'archived\' && <button type="button" onClick={() => openAction(selectedTask, \'assign\')}>指派 Agent</button>}');
const rejectActionIndex = boardSource.indexOf('{selectedTask.status === \'review\' && <button type="button" onClick={() => openAction(selectedTask, \'reject\')}>驳回修改</button>}');
const resumeActionIndex = boardSource.indexOf('{selectedTask.status === \'blocked\' && <button type="button" onClick={() => openAction(selectedTask, \'resume\')}>恢复任务</button>}');
if (acceptActionIndex < 0 || assignActionIndex < 0 || rejectActionIndex < 0 || resumeActionIndex < 0
  || !(acceptActionIndex < assignActionIndex && assignActionIndex < rejectActionIndex && rejectActionIndex < resumeActionIndex)
  || boardSource.includes("openAction(selectedTask, 'reopen')")) {
  throw new Error('任务详情必须区分“驳回修改”和“恢复任务”，已完成任务不能被泛化重开');
}
