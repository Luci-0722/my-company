import { useCallback, useEffect, useMemo, useState, type CSSProperties, type DragEvent, type FormEvent, type MouseEvent } from 'react';
import { actOnTeamTask, createTeamTask, getTeamTask, listEmployees, listTeamTasks, openTeamTaskEvents } from '../api/client';
import type { Conversation, Employee, TeamTask, TeamTaskDetail, TeamTaskPlanTodoStatus, TeamTaskPriority, TeamTaskStatus } from '../types/events';
import { officeCharacterPortraitPath } from '../utils/officeSpritePaths';
import { groupTaskBoardTeamsByProject, teamTaskBoardCanAccept, teamTaskBoardUsesCompanyAccess, teamTaskProjectKey, teamTaskProjectName, teamTaskTeamLabel, teamTaskTeamName, type TeamTaskBoardAccessScope } from './TeamTaskBoard.helpers';
import { buildTeamTaskFlowLayout, TASK_FLOW_NODE_HEIGHT, TASK_FLOW_NODE_WIDTH, unresolvedTaskDependencyIDs } from './TeamTaskFlow.helpers';

type Props = {
  open: boolean;
  conversation: Conversation | null;
  conversations: Conversation[];
  onClose?: () => void;
  variant?: 'modal' | 'embedded';
  accessScope?: TeamTaskBoardAccessScope;
};

const BOARD_STATUSES: TeamTaskStatus[] = ['unclaimed', 'in_progress', 'review', 'blocked', 'completed'];
const STATUS_LABELS: Record<TeamTaskStatus, string> = {
  unclaimed: '待认领',
  in_progress: '进行中',
  review: '待验收',
  blocked: '受阻',
  completed: '已完成',
  cancelled: '已取消',
  archived: '已归档',
};
const TODO_STATUS_LABELS: Record<TeamTaskPlanTodoStatus, string> = {
  pending: '待处理',
  in_progress: '进行中',
  completed: '已完成',
  cancelled: '已取消',
};
const PRIORITY_LABELS: Record<TeamTaskPriority, string> = { low: '低', normal: '普通', high: '高', urgent: '紧急' };
const PRIORITY_WEIGHT: Record<TeamTaskPriority, number> = { low: 0, normal: 1, high: 2, urgent: 3 };

function emptyDraft(teamId = '') {
  return { teamId, parentTaskId: '', dependencyTaskIds: [] as string[], title: '', detail: '', acceptanceCriteria: '', priority: 'normal' as TeamTaskPriority, assigneeEmployeeId: '', dueAt: '' };
}

function userFacingBoardError(caught: unknown) {
  const raw = (caught instanceof Error ? caught.message : String(caught || '')).replace(/^Error:\s*/i, '').trim();
  if (!raw || raw.includes('<!doctype') || raw.includes('<html')) return '看板操作失败，请稍后再试。';
  if (raw === 'Failed to fetch') return '无法连接本地服务，请确认应用后端正在运行。';
  return raw;
}

function employeeName(employees: Employee[], id?: string) {
  if (!id) return '待认领';
  return employees.find((employee) => employee.id === id)?.name || id;
}

function dueText(dueAt?: string) {
  if (!dueAt) return '';
  return new Date(dueAt).toLocaleDateString('zh-CN', { month: 'numeric', day: 'numeric' });
}

function boardDateText() {
  const now = new Date();
  const date = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')}`;
  const weekday = new Intl.DateTimeFormat('zh-CN', { weekday: 'long' }).format(now);
  return `今天 ${date} ${weekday}`;
}

function employeeAvatar(employee?: Employee) {
  if (!employee) return '';
  return employee.customAppearanceImage || officeCharacterPortraitPath(employee.appearance || 'style-01');
}

export function TeamTaskBoard({ open, conversation, conversations, onClose, variant = 'modal', accessScope = 'auto' }: Props) {
  const companyMode = conversation?.kind === 'company';
  const companyAccess = teamTaskBoardUsesCompanyAccess(conversation, accessScope);
  const teamConversations = useMemo(() => {
    const byTeam = new Map<string, Conversation>();
    for (const item of conversations) {
      if (item.kind === 'company' || !item.teamId) continue;
      const current = byTeam.get(item.teamId);
      if (!current || new Date(item.updatedAt).getTime() > new Date(current.updatedAt).getTime()) byTeam.set(item.teamId, item);
    }
    return [...byTeam.values()];
  }, [conversations]);
  const [tasks, setTasks] = useState<TeamTask[]>([]);
  const [employees, setEmployees] = useState<Employee[]>([]);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [selectedTaskId, setSelectedTaskId] = useState('');
  const [selectedTaskDetail, setSelectedTaskDetail] = useState<TeamTaskDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const [focusedCompanyTeamId, setFocusedCompanyTeamId] = useState('');
  const [companyProjectFilter, setCompanyProjectFilter] = useState('all');
  const [companyTeamFilter, setCompanyTeamFilter] = useState('all');
  const [teamView, setTeamView] = useState<'flow' | 'board'>('flow');
  const [createOpen, setCreateOpen] = useState(false);
  const [draft, setDraft] = useState(() => emptyDraft());
  const [action, setAction] = useState<{ kind: 'assign' | 'submit' | 'block' | 'reject' | 'resume'; task: TeamTask } | null>(null);
  const [actionDraft, setActionDraft] = useState({ assigneeEmployeeId: '', resultSummary: '', evidence: '', blocker: '', feedback: '' });
  const selectedTask = tasks.find((task) => task.id === selectedTaskId) || null;
  const selectedTaskRevision = selectedTask?.revision;
  const selectedProgress = selectedTaskDetail?.progress || selectedTask?.progress;
  const selectedTaskTeam = selectedTask ? teamConversations.find((team) => team.teamId === selectedTask.teamId) : null;
  const focusedCompanyTeam = teamConversations.find((team) => team.teamId === focusedCompanyTeamId) || null;
  const scopeConversationId = companyAccess ? undefined : conversation?.id;
  const scopedTeamId = companyAccess && !companyMode ? conversation?.teamId : undefined;
  const canAcceptSelectedTask = teamTaskBoardCanAccept(selectedTask, companyAccess);

  const refresh = useCallback(async () => {
    if (!open || !conversation) return;
    setLoading(true);
    try {
      const [nextTasks, nextEmployees] = await Promise.all([
        listTeamTasks(scopeConversationId, scopedTeamId ? { teamId: scopedTeamId } : {}),
        listEmployees(),
      ]);
      setTasks(nextTasks);
      setEmployees(nextEmployees.filter((employee) => employee.status === 'active'));
    } catch (caught) {
      setError(userFacingBoardError(caught));
    } finally {
      setLoading(false);
    }
  }, [conversation, open, scopeConversationId, scopedTeamId]);

  useEffect(() => {
    if (!open) return;
    refresh();
    const source = openTeamTaskEvents();
    const reload = () => refresh();
    source.addEventListener('team_task.changed', reload);
    source.onerror = () => { /* EventSource 会自动重连，列表仍可手动刷新。 */ };
    return () => source.close();
  }, [open, refresh]);

  useEffect(() => {
    if (!open || !selectedTaskId) {
      setSelectedTaskDetail(null);
      return;
    }
    let cancelled = false;
    setDetailLoading(true);
    getTeamTask(selectedTaskId, scopeConversationId)
      .then((detail) => {
        if (!cancelled) setSelectedTaskDetail(detail);
      })
      .catch((caught) => {
        if (!cancelled) setError(userFacingBoardError(caught));
      })
      .finally(() => {
        if (!cancelled) setDetailLoading(false);
      });
    return () => { cancelled = true; };
  }, [open, scopeConversationId, selectedTaskId, selectedTaskRevision]);

  useEffect(() => {
    if (!open || !conversation) return;
    setDraft(emptyDraft(companyMode ? (teamConversations[0]?.teamId || '') : (conversation.teamId || '')));
    setSelectedTaskId('');
    setFocusedCompanyTeamId('');
    setCompanyProjectFilter('all');
    setCompanyTeamFilter('all');
  }, [companyMode, conversation, open, teamConversations]);

  if (!open || !conversation) return null;

  const selectedTeamId = companyAccess ? (draft.teamId || conversation.teamId || '') : (conversation.teamId || '');
  const assignableEmployees = employees.filter((employee) => employee.teamId === (action?.task.teamId || selectedTeamId));
  const creationTeamTasks = tasks.filter((task) => task.teamId === selectedTeamId && task.status !== 'archived' && task.status !== 'cancelled');
  const creationRoots = creationTeamTasks.filter((task) => !task.parentTaskId);
  const dependencyCandidates = draft.parentTaskId
    ? creationTeamTasks.filter((task) => task.parentTaskId === draft.parentTaskId)
    : [];
  const boardTitle = focusedCompanyTeam
    ? `${teamTaskTeamName(focusedCompanyTeam)} · 团队看板`
    : companyMode
      ? '公司作战地图'
      : `${conversation.team?.name || conversation.title} · 团队看板`;
  const boardSubtitle = focusedCompanyTeam
    ? `${teamTaskProjectName(focusedCompanyTeam)} · 从公司总览直接查看`
    : companyMode
      ? '公司任务总览'
      : '团队任务分工与交付';

  function openCompanyTeamBoard(team: Conversation) {
    const teamId = team.teamId;
    if (!teamId) return;
    setFocusedCompanyTeamId(teamId);
    setSelectedTaskId('');
    setDraft((current) => ({ ...current, teamId, assigneeEmployeeId: '' }));
  }

  function closeCompanyTeamBoard() {
    setFocusedCompanyTeamId('');
    setSelectedTaskId('');
  }

  function openCreateDialog() {
    if (focusedCompanyTeamId) {
      setDraft((current) => ({ ...current, teamId: focusedCompanyTeamId, assigneeEmployeeId: '' }));
    }
    setCreateOpen(true);
  }

  async function createTask(event: FormEvent) {
    event.preventDefault();
    if (!draft.title.trim() || !draft.acceptanceCriteria.trim()) {
      setError('请填写任务标题和验收标准。');
      return;
    }
    if (companyMode && !draft.teamId) {
      setError('请选择主责团队。');
      return;
    }
    setSaving(true);
    try {
      const created = await createTeamTask({
        teamId: companyAccess ? (draft.teamId || conversation?.teamId) : undefined,
        parentTaskId: draft.parentTaskId || undefined,
        dependencyTaskIds: draft.dependencyTaskIds,
        title: draft.title.trim(),
        detail: draft.detail.trim(),
        acceptanceCriteria: draft.acceptanceCriteria.trim(),
        priority: draft.priority,
        assigneeEmployeeId: draft.assigneeEmployeeId || undefined,
        dueAt: draft.dueAt ? new Date(`${draft.dueAt}T18:00:00`).toISOString() : undefined,
      }, scopeConversationId);
      setTasks((current) => [created, ...current.filter((task) => task.id !== created.id)]);
      setCreateOpen(false);
      setSelectedTaskId(created.id);
      setDraft(emptyDraft(companyAccess ? (draft.teamId || conversation?.teamId || '') : (conversation?.teamId || '')));
    } catch (caught) {
      setError(userFacingBoardError(caught));
    } finally {
      setSaving(false);
    }
  }

  async function runAction(
    task: TeamTask,
    kind: 'claim' | 'assign' | 'submit' | 'accept' | 'reject' | 'resume' | 'block' | 'archive' | 'retry_dispatch',
    input: Record<string, unknown> = {},
    options: { selectUpdated?: boolean } = {},
  ) {
    setSaving(true);
    try {
      const updated = await actOnTeamTask(task.id, kind, { expectedRevision: task.revision, ...input }, scopeConversationId);
      setTasks((current) => current.map((item) => item.id === updated.id ? updated : item));
      if (options.selectUpdated !== false) {
        setSelectedTaskId(updated.id);
      } else {
        setSelectedTaskId((current) => current === updated.id ? '' : current);
      }
      setAction(null);
    } catch (caught) {
      setError(userFacingBoardError(caught));
      if (String(caught).includes('刷新后重试')) refresh();
    } finally {
      setSaving(false);
    }
  }

  function runCardAction(event: MouseEvent<HTMLButtonElement>, task: TeamTask, kind: 'accept' | 'archive') {
    event.preventDefault();
    event.stopPropagation();
    void runAction(task, kind, {}, { selectUpdated: false });
  }

  function openAction(task: TeamTask, kind: 'assign' | 'submit' | 'block' | 'reject' | 'resume') {
    setAction({ task, kind });
    setActionDraft({ assigneeEmployeeId: task.assigneeEmployeeId || '', resultSummary: task.resultSummary || '', evidence: task.verificationEvidence?.join('\n') || '', blocker: task.blocker || '', feedback: '' });
  }

  function dropTask(event: DragEvent, status: TeamTaskStatus) {
    event.preventDefault();
    const task = tasks.find((item) => item.id === event.dataTransfer.getData('text/team-task-id'));
    if (!task || task.status === status || status === 'unclaimed') return;
    if (status === 'review') {
      if (task.status !== 'in_progress') return setError('只有进行中的任务可以提交待验收。');
      return openAction(task, 'submit');
    }
    if (status === 'blocked') {
      if (task.status !== 'unclaimed' && task.status !== 'in_progress') return setError('只有待认领或进行中的任务可以标记受阻。');
      return openAction(task, 'block');
    }
    if (status === 'completed') {
      if (task.status !== 'review') return setError('只有待验收任务可以进入已完成。');
      if (task.origin === 'chairman' && !companyAccess) return setError('董事长下发的任务只能由董事长验收。');
      if (task.origin === 'team' && companyAccess) return setError('团队内部任务必须由团队负责人验收。');
      void runAction(task, 'accept');
      return;
    }
    if (status === 'in_progress') {
      if (task.status === 'review') return openAction(task, 'reject');
      if (task.status === 'blocked') return openAction(task, 'resume');
      if (task.status === 'completed') return setError('已完成任务不可重开；需要修改时请新建后续任务卡。');
      setError('任务需要先由负责人指派，再由 Agent 认领进入处理中。');
    }
  }

  function renderCard(task: TeamTask, compact = false) {
    const taskMembers = [task.assigneeEmployeeId, ...(task.collaboratorEmployeeIds || [])]
      .map((id) => employees.find((employee) => employee.id === id))
      .filter((employee): employee is Employee => Boolean(employee));
    const progress = task.progress || { completed: 0, total: 0, percent: 0 };
    const unresolvedDependencies = unresolvedTaskDependencyIDs(task, tasks);
    const capacityBlockingTask = task.dispatchStatus === 'pending' && task.assigneeEmployeeId
      ? tasks.find((item) => item.id !== task.id
        && item.assigneeEmployeeId === task.assigneeEmployeeId
        && item.dispatchStatus === 'started'
        && (item.status === 'unclaimed' || item.status === 'in_progress'))
      : undefined;
    const canAcceptFromCard = teamTaskBoardCanAccept(task, companyAccess);
    const quickAction = canAcceptFromCard ? 'accept' : task.status === 'completed' ? 'archive' : null;
    return (
      <article
        key={task.id}
        className={`team-task-card priority-${task.priority}${selectedTaskId === task.id ? ' selected' : ''}${unresolvedDependencies.length ? ' waiting-dependency' : ''}`}
        draggable={task.status !== 'archived'}
        onDragStart={(event) => event.dataTransfer.setData('text/team-task-id', task.id)}
        onClick={() => setSelectedTaskId(task.id)}
      >
        <div className="team-task-card-topline">
          <span className={`team-task-priority ${task.priority}`}>{PRIORITY_LABELS[task.priority]}优先</span>
          <code>{task.id.slice(-6)}</code>
        </div>
        <strong>{task.title}</strong>
        <p>{task.acceptanceCriteria}</p>
        <div className={`team-task-card-progress${progress.total === 0 ? ' unplanned' : ''}`}>
          <span><b>{progress.total === 0 ? '未规划' : `${progress.percent}%`}</b>{progress.total > 0 && <small>{progress.completed}/{progress.total}</small>}</span>
          <span className="team-task-card-progress-track"><i style={{ width: `${progress.percent}%` }} /></span>
        </div>
        <footer>
          <span className="team-task-card-members">
            {taskMembers.slice(0, compact ? 3 : 4).map((employee) => <span className="team-task-card-avatar" key={employee.id} title={`${employee.name} · ${employee.title}`}><img src={employeeAvatar(employee)} alt={employee.name} /></span>)}
            {!taskMembers.length && <em>{employeeName(employees, task.assigneeEmployeeId)}</em>}
            {taskMembers.length > (compact ? 3 : 4) && <b>+{taskMembers.length - (compact ? 3 : 4)}</b>}
          </span>
          <span className="team-task-card-deadline">{task.dueAt ? `${dueText(task.dueAt)} 截止` : `rev.${task.revision}`}</span>
        </footer>
        {(task.status === 'review' || task.status === 'completed') && <div className="team-task-card-action-row">
          <span className={`team-task-card-state ${task.status}`}>{task.status === 'review' ? '结果与证据已提交' : '已通过验收'}</span>
          {quickAction && <button
            type="button"
            className={`team-task-card-quick-action ${quickAction}`}
            disabled={saving}
            draggable={false}
            title={quickAction === 'accept' ? '直接验收通过' : '归档该任务及全部已结束子任务'}
            aria-label={`${quickAction === 'accept' ? '验收通过' : '归档'}：${task.title}`}
            onClick={(event) => runCardAction(event, task, quickAction)}
          >{quickAction === 'accept' ? '验收通过' : '归档'}</button>}
        </div>}
        {unresolvedDependencies.length > 0 && <span className="team-task-card-state dependency">等待 {unresolvedDependencies.length} 张上游卡片</span>}
        {!unresolvedDependencies.length && capacityBlockingTask && <span className="team-task-card-state dependency">等待负责人完成当前卡片</span>}
        {task.needsChairmanDecision && <span className="team-task-card-state decision">需要董事长决策</span>}
        {task.dispatchStatus === 'failed' && <em className="team-task-dispatch-failed">派发失败</em>}
      </article>
    );
  }

  function renderCompanyMatrix() {
    const projectGroups = groupTaskBoardTeamsByProject(teamConversations);
    const projectTeams = companyProjectFilter === 'all'
      ? teamConversations
      : teamConversations.filter((team) => teamTaskProjectKey(team) === companyProjectFilter);
    const visibleTeams = companyTeamFilter === 'all'
      ? projectTeams
      : projectTeams.filter((team) => team.teamId === companyTeamFilter);
    const visibleTeamIds = new Set(visibleTeams.map((team) => team.teamId));
    const visibleTasks = tasks.filter((task) => visibleTeamIds.has(task.teamId));
    const visibleGroups = groupTaskBoardTeamsByProject(visibleTeams);
    return (
      <div className="company-task-matrix-wrap">
        <div className="company-task-filters" aria-label="作战地图筛选">
          <label><span>项目</span><select aria-label="项目筛选" value={companyProjectFilter} onChange={(event) => { setCompanyProjectFilter(event.target.value); setCompanyTeamFilter('all'); }}><option value="all">全部项目</option>{projectGroups.map((group) => <option key={group.key} value={group.key}>{group.name}（{group.teams.length} 个团队）</option>)}</select></label>
          <label><span>团队</span><select aria-label="团队筛选" value={companyTeamFilter} onChange={(event) => setCompanyTeamFilter(event.target.value)}><option value="all">全部团队</option>{projectTeams.map((team) => <option key={team.teamId} value={team.teamId}>{teamTaskTeamLabel(team)}</option>)}</select></label>
          <span className="company-task-filter-summary">当前显示 {visibleGroups.length} 个项目、{visibleTeams.length} 个团队</span>
        </div>
        <div className="company-task-matrix" style={{ '--team-count': visibleTeams.length } as CSSProperties}>
          <div className="company-task-corner">项目 / 团队</div>
          {BOARD_STATUSES.map((status) => <div className={`company-task-status-head status-${status}`} key={status}>{STATUS_LABELS[status]}<small>{visibleTasks.filter((task) => task.status === status).length}</small></div>)}
          {visibleGroups.flatMap((group) => [
            <div className="company-task-project-head" key={`${group.key}-project`} title={group.workspacePath || undefined}>
              <strong>项目：{group.name}</strong><span>{group.teams.length} 个团队</span>
            </div>,
            ...group.teams.flatMap((team) => {
              const teamTasks = tasks.filter((task) => task.teamId === team.teamId);
              const leader = employees.find((employee) => employee.teamId === team.teamId && employee.role === 'team_leader') || employees.find((employee) => employee.teamId === team.teamId);
              const currentDelivery = [...teamTasks]
                .filter((task) => task.status !== 'completed' && task.status !== 'archived')
                .sort((left, right) => PRIORITY_WEIGHT[right.priority] - PRIORITY_WEIGHT[left.priority])[0];
              return [
                <button className="company-task-team-head" type="button" key={`${team.id}-name`} onClick={() => openCompanyTeamBoard(team)} aria-label={`直接查看 ${teamTaskTeamName(team)} 团队看板`}>
                  <img className="company-task-team-icon" src="/assets/ui-icons/pixel-office-actions/team-task-board.png" alt="" aria-hidden="true" />
                  <span className="company-task-team-copy"><strong>{teamTaskTeamName(team)}</strong><span>{team.teamId}</span></span>
                  <span className="company-task-team-project"><b>项目：</b>{teamTaskProjectName(team)}</span>
                  {leader && <span className="company-task-team-leader"><span className="company-task-team-avatar"><img src={employeeAvatar(leader)} alt="" /></span><span>负责人：{leader.name}</span></span>}
                  <span className="company-task-current-delivery"><b>当前交付：</b>{currentDelivery?.title || '暂无进行中的交付'}</span>
                  <span className="company-task-team-action">查看团队看板 →</span>
                </button>,
                ...BOARD_STATUSES.map((status) => {
                  const cellTasks = teamTasks.filter((task) => task.status === status);
                  return <section className={`company-task-cell status-${status}`} key={`${team.id}-${status}`} onDragOver={(event) => event.preventDefault()} onDrop={(event) => dropTask(event, status)}>
                    <div
                      className="company-task-cell-list"
                      tabIndex={cellTasks.length > 1 ? 0 : undefined}
                      aria-label={`${teamTaskTeamName(team)} · ${STATUS_LABELS[status]} · ${cellTasks.length} 个任务`}
                    >
                      {cellTasks.length ? cellTasks.map((task) => renderCard(task, true)) : <span className="team-task-cell-empty">暂无</span>}
                    </div>
                  </section>;
                }),
              ];
            }),
          ])}
        </div>
      </div>
    );
  }

  function renderTeamBoard(teamId?: string) {
    const boardTasks = teamId ? tasks.filter((task) => task.teamId === teamId) : tasks;
    return <div className="team-task-columns">{BOARD_STATUSES.map((status) => {
      const columnTasks = boardTasks.filter((task) => task.status === status);
      return <section className={`team-task-column status-${status}`} key={status} onDragOver={(event) => event.preventDefault()} onDrop={(event) => dropTask(event, status)}>
        <header><strong>{STATUS_LABELS[status]}</strong><span>{columnTasks.length}</span></header>
        <div className="team-task-column-list">{columnTasks.map((task) => renderCard(task))}{!columnTasks.length && <div className="team-task-column-empty">把任务拖到这里</div>}</div>
      </section>;
    })}</div>;
  }

  function renderTeamFlow(teamId?: string) {
    const flowTasks = teamId ? tasks.filter((task) => task.teamId === teamId) : tasks;
    const layout = buildTeamTaskFlowLayout(flowTasks);
    const nodeById = new Map(layout.nodes.map((node) => [node.task.id, node]));
    if (!layout.nodes.length) return <div className="team-task-flow-empty">下发第一张根任务后，任务流会从这里开始。</div>;
    return <div className="team-task-flow-viewport" aria-label="任务依赖流">
      <div className="team-task-flow" style={{ width: layout.width, height: layout.height }}>
        <svg className="team-task-flow-lines" width={layout.width} height={layout.height} aria-hidden="true">
          <defs><marker id="task-flow-arrow" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="7" markerHeight="7" orient="auto-start-reverse"><path d="M 0 0 L 8 4 L 0 8 z" /></marker></defs>
          {layout.edges.map((edge) => {
            const source = nodeById.get(edge.fromTaskId);
            const target = nodeById.get(edge.toTaskId);
            if (!source || !target) return null;
            const startX = source.x + TASK_FLOW_NODE_WIDTH;
            const startY = source.y + TASK_FLOW_NODE_HEIGHT / 2;
            const endX = target.x;
            const endY = target.y + TASK_FLOW_NODE_HEIGHT / 2;
            const bend = Math.max(34, (endX - startX) / 2);
            const done = source.task.status === 'completed' || source.task.status === 'archived';
            return <path
              key={`${edge.kind}-${edge.fromTaskId}-${edge.toTaskId}`}
              className={`team-task-flow-line ${edge.kind}${done ? ' completed' : ''}`}
              d={`M ${startX} ${startY} C ${startX + bend} ${startY}, ${endX - bend} ${endY}, ${endX} ${endY}`}
              markerEnd="url(#task-flow-arrow)"
            />;
          })}
        </svg>
        {layout.nodes.map((node) => <div className="team-task-flow-node" key={node.task.id} style={{ left: node.x, top: node.y, width: TASK_FLOW_NODE_WIDTH, minHeight: TASK_FLOW_NODE_HEIGHT }}>
          {renderCard(node.task)}
        </div>)}
      </div>
    </div>;
  }

  function submitAction(event: FormEvent) {
    event.preventDefault();
    if (!action) return;
    if (action.kind === 'assign') void runAction(action.task, 'assign', { assigneeEmployeeId: actionDraft.assigneeEmployeeId });
    if (action.kind === 'submit') void runAction(action.task, 'submit', { resultSummary: actionDraft.resultSummary, verificationEvidence: actionDraft.evidence.split('\n').map((line) => line.trim()).filter(Boolean) });
    if (action.kind === 'block') void runAction(action.task, 'block', { blocker: actionDraft.blocker });
    if (action.kind === 'reject') void runAction(action.task, 'reject', { feedback: actionDraft.feedback });
    if (action.kind === 'resume') void runAction(action.task, 'resume', { feedback: actionDraft.feedback });
  }

  return (
    <div className={`team-task-board-backdrop ${variant}`}>
      <section className={`team-task-board-shell ${companyMode ? 'company-mode' : 'team-mode'}`} aria-label={companyMode ? '公司作战地图' : '团队任务看板'}>
        <header className="team-task-board-header">
          <div className="team-task-board-title">
            <img src={companyMode && !focusedCompanyTeam ? '/assets/ui-icons/pixel-office-actions/company-war-map.png' : '/assets/ui-icons/pixel-office-actions/team-task-board.png'} alt="" />
            <div><h2>{boardTitle}</h2><p>{boardSubtitle}</p></div>
          </div>
          <div className="team-task-board-header-actions">
            {focusedCompanyTeam && <button type="button" className="board-back" onClick={closeCompanyTeamBoard}>← 公司总览</button>}
            {(!companyMode || focusedCompanyTeam) && <div className="team-task-view-switch" role="group" aria-label="看板展现形式">
              <button type="button" className={teamView === 'flow' ? 'active' : ''} onClick={() => setTeamView('flow')}>任务流</button>
              <button type="button" className={teamView === 'board' ? 'active' : ''} onClick={() => setTeamView('board')}>状态看板</button>
            </div>}
            <time>{boardDateText()}</time>
            <button type="button" onClick={() => refresh()} disabled={loading}>{loading ? '同步中…' : '刷新'}</button>
            <button type="button" className="primary" onClick={openCreateDialog}>＋ 下发任务</button>
            {companyMode && tasks.some((task) => task.needsChairmanDecision) && <button type="button" className="decision">需要董事长决策 {tasks.filter((task) => task.needsChairmanDecision).length}</button>}
            {variant === 'modal' && <button type="button" className="close" onClick={onClose} aria-label="关闭作战地图">×</button>}
          </div>
        </header>
        <div className="team-task-board-canvas">{companyMode && !focusedCompanyTeam
          ? renderCompanyMatrix()
          : teamView === 'flow'
            ? renderTeamFlow(focusedCompanyTeam?.teamId || conversation.teamId)
            : renderTeamBoard(focusedCompanyTeam?.teamId || conversation.teamId)}</div>
        <footer className="team-task-board-legend"><span>{teamView === 'flow' && (!companyMode || focusedCompanyTeam) ? '上游验收后，系统自动解锁并唤醒下游负责人' : '拖动任务卡更新关键状态'}</span><i className="urgent" />紧急<i className="high" />高优先<i className="blocked" />受阻需介入<i className="completed" />已完成</footer>
        {selectedTask && <aside className="team-task-inspector" aria-label="任务详情侧栏">
          <button type="button" className="team-task-inspector-close" onClick={() => setSelectedTaskId('')} aria-label="关闭任务详情">×</button>
          <span>{STATUS_LABELS[selectedTask.status]} · revision {selectedTask.revision}</span>
          <h3>{selectedTask.title}</h3>
          <section className="team-task-inspector-progress" aria-label="任务总进度">
            <header><strong>任务总进度</strong><b>{selectedProgress?.total ? `${selectedProgress.percent}%` : '未规划'}</b></header>
            <span className="team-task-inspector-progress-track"><i style={{ width: `${selectedProgress?.percent || 0}%` }} /></span>
            <small>{selectedProgress?.total ? `${selectedProgress.completed} / ${selectedProgress.total} 个 Todo 已完成` : '参与 Agent 还没有创建 Todo 计划'}</small>
          </section>
          <dl><dt>主责团队</dt><dd>{selectedTaskTeam ? teamTaskTeamLabel(selectedTaskTeam) : selectedTask.teamId}</dd><dt>负责人</dt><dd>{employeeName(employees, selectedTask.assigneeEmployeeId)}</dd><dt>验收标准</dt><dd>{selectedTask.acceptanceCriteria}</dd></dl>
          {!!selectedTask.dependencyTaskIds?.length && <section className="team-task-inspector-dependencies" aria-label="任务依赖">
            <strong>上游依赖</strong>
            <ul>{selectedTask.dependencyTaskIds.map((id) => {
              const dependency = tasks.find((task) => task.id === id);
              const completed = dependency?.status === 'completed' || dependency?.status === 'archived';
              return <li className={completed ? 'completed' : ''} key={id}><span>{completed ? '已解锁' : '等待'}</span><button type="button" onClick={() => setSelectedTaskId(id)}>{dependency?.title || id}</button></li>;
            })}</ul>
          </section>}
          {selectedTask.detail && <p>{selectedTask.detail}</p>}
          <section className="team-task-agent-plans" aria-label="Agent 执行计划">
            <header><strong>Agent 执行计划</strong><span>{selectedTaskDetail?.plans.length || 0} 人</span></header>
            {detailLoading && <p className="team-task-plan-empty">正在读取计划…</p>}
            {!detailLoading && selectedTaskDetail?.plans.map((plan) => {
              const employee = employees.find((item) => item.id === plan.employeeId);
              const activeTodos = plan.todos.filter((todo) => todo.status !== 'cancelled');
              const completedTodos = activeTodos.filter((todo) => todo.status === 'completed').length;
              return <article className="team-task-agent-plan" key={plan.employeeId}>
                <header>
                  {employee && <span className="team-task-plan-avatar"><img src={employeeAvatar(employee)} alt="" /></span>}
                  <span><strong>{employee?.name || plan.employeeId}</strong><small>{employee?.title || '任务协作者'} · plan rev.{plan.revision}</small></span>
                  <b>{activeTodos.length ? `${completedTodos}/${activeTodos.length}` : '无有效项'}</b>
                </header>
                <ul>{[...plan.todos].sort((left, right) => left.order - right.order).map((todo) => <li className={`status-${todo.status}`} key={todo.id}>
                  <span>{TODO_STATUS_LABELS[todo.status]}</span><p>{todo.content}</p>{todo.note && <small>{todo.note}</small>}
                </li>)}</ul>
              </article>;
            })}
            {!detailLoading && !selectedTaskDetail?.plans.length && <p className="team-task-plan-empty">暂无 Agent 计划</p>}
          </section>
          {selectedTask.blocker && <div className="team-task-inspector-alert"><strong>阻塞原因</strong>{selectedTask.blocker}</div>}
          {selectedTask.resultSummary && <div className="team-task-inspector-result"><strong>结果摘要</strong>{selectedTask.resultSummary}{selectedTask.verificationEvidence?.map((item) => <code key={item}>{item}</code>)}</div>}
          {selectedTask.dispatchStatus === 'failed' && <div className="team-task-inspector-alert"><strong>派发失败</strong>{selectedTask.dispatchMessage}</div>}
          <div className="team-task-inspector-actions">
            {selectedTask.status === 'unclaimed' && selectedTask.assigneeEmployeeId && !companyAccess && <button type="button" className="accept" onClick={() => runAction(selectedTask, 'claim')}>确认开始处理</button>}
            {selectedTask.status === 'in_progress' && <button type="button" className="accept" onClick={() => openAction(selectedTask, 'submit')}>提交待验收</button>}
            {canAcceptSelectedTask && <button type="button" className="accept" onClick={() => runAction(selectedTask, 'accept')}>验收通过</button>}
            {selectedTask.status !== 'completed' && selectedTask.status !== 'archived' && <button type="button" onClick={() => openAction(selectedTask, 'assign')}>指派 Agent</button>}
            {selectedTask.dispatchStatus === 'failed' && <button type="button" onClick={() => runAction(selectedTask, 'retry_dispatch')}>重新派发</button>}
            {selectedTask.status === 'review' && <button type="button" onClick={() => openAction(selectedTask, 'reject')}>驳回修改</button>}
            {selectedTask.status === 'blocked' && <button type="button" onClick={() => openAction(selectedTask, 'resume')}>恢复任务</button>}
            {selectedTask.status === 'completed' && <button type="button" onClick={() => runAction(selectedTask, 'archive')}>归档</button>}
          </div>
        </aside>}
      </section>

      {createOpen && <div className="team-task-dialog-layer"><form className="team-task-dialog" onSubmit={createTask}>
        <header><div><span>NEW MISSION</span><h3>下发可验收任务</h3></div><button type="button" onClick={() => setCreateOpen(false)}>×</button></header>
        {companyMode && <label>主责团队<select value={draft.teamId} onChange={(event) => setDraft((current) => ({ ...current, teamId: event.target.value, parentTaskId: '', dependencyTaskIds: [], assigneeEmployeeId: '' }))}>{teamConversations.map((team) => <option value={team.teamId} key={team.id}>{teamTaskTeamLabel(team)} · {team.teamId}</option>)}</select></label>}
        <label>所属任务流<select value={draft.parentTaskId} onChange={(event) => setDraft((current) => ({ ...current, parentTaskId: event.target.value, dependencyTaskIds: [] }))}><option value="">作为新的根任务</option>{creationRoots.map((task) => <option value={task.id} key={task.id}>{task.title}</option>)}</select></label>
        {!!draft.parentTaskId && <fieldset className="team-task-dependency-picker">
          <legend>上游依赖</legend>
          <p>只有勾选的卡片全部验收完成，系统才会派发并唤醒这张任务。</p>
          {dependencyCandidates.length ? dependencyCandidates.map((task) => <label key={task.id}><input type="checkbox" checked={draft.dependencyTaskIds.includes(task.id)} onChange={(event) => setDraft((current) => ({ ...current, dependencyTaskIds: event.target.checked ? [...current.dependencyTaskIds, task.id] : current.dependencyTaskIds.filter((id) => id !== task.id) }))} /><span>{task.title}</span><em>{STATUS_LABELS[task.status]}</em></label>) : <span className="team-task-dependency-empty">该任务流还没有可依赖的子任务。</span>}
        </fieldset>}
        <label>任务标题<input value={draft.title} maxLength={120} onChange={(event) => setDraft((current) => ({ ...current, title: event.target.value }))} autoFocus /></label>
        <label>任务说明<textarea value={draft.detail} rows={3} onChange={(event) => setDraft((current) => ({ ...current, detail: event.target.value }))} /></label>
        <label>验收标准<textarea value={draft.acceptanceCriteria} rows={3} onChange={(event) => setDraft((current) => ({ ...current, acceptanceCriteria: event.target.value }))} placeholder="写清楚可检查、可判断的完成条件" /></label>
        <div className="team-task-dialog-grid"><label>优先级<select value={draft.priority} onChange={(event) => setDraft((current) => ({ ...current, priority: event.target.value as TeamTaskPriority }))}><option value="normal">普通</option><option value="high">高</option><option value="urgent">紧急</option><option value="low">低</option></select></label><label>截止日期<input type="date" value={draft.dueAt} onChange={(event) => setDraft((current) => ({ ...current, dueAt: event.target.value }))} /></label></div>
        <label>负责人<select value={draft.assigneeEmployeeId} onChange={(event) => setDraft((current) => ({ ...current, assigneeEmployeeId: event.target.value }))}><option value="">默认指派团队负责人</option>{employees.filter((employee) => employee.teamId === selectedTeamId).map((employee) => <option value={employee.id} key={employee.id}>{employee.name} · {employee.title}</option>)}</select></label>
        <footer><button type="button" onClick={() => setCreateOpen(false)}>取消</button><button type="submit" className="primary" disabled={saving}>{saving ? '写入任务流…' : draft.dependencyTaskIds.length ? '创建并等待依赖' : '创建并启动 Agent'}</button></footer>
      </form></div>}

      {action && <div className="team-task-dialog-layer"><form className="team-task-dialog compact" onSubmit={submitAction}>
        <header><div><span>{action.task.id}</span><h3>{action.kind === 'assign' ? '指派 Agent' : action.kind === 'submit' ? '提交待验收' : action.kind === 'block' ? '记录阻塞' : action.kind === 'reject' ? '驳回修改' : '恢复任务'}</h3></div><button type="button" onClick={() => setAction(null)}>×</button></header>
        {action.kind === 'assign' && <label>负责人<select required value={actionDraft.assigneeEmployeeId} onChange={(event) => setActionDraft((current) => ({ ...current, assigneeEmployeeId: event.target.value }))}><option value="">请选择</option>{assignableEmployees.map((employee) => <option key={employee.id} value={employee.id}>{employee.name} · {employee.title}</option>)}</select></label>}
        {action.kind === 'submit' && <><label>结果摘要<textarea required rows={3} value={actionDraft.resultSummary} onChange={(event) => setActionDraft((current) => ({ ...current, resultSummary: event.target.value }))} /></label><label>验证证据（每行一条）<textarea required rows={5} value={actionDraft.evidence} onChange={(event) => setActionDraft((current) => ({ ...current, evidence: event.target.value }))} placeholder="测试命令与结果 / 文件 / 提交 / 来源" /></label></>}
        {action.kind === 'block' && <label>阻塞原因与所需帮助<textarea required rows={5} value={actionDraft.blocker} onChange={(event) => setActionDraft((current) => ({ ...current, blocker: event.target.value }))} /></label>}
        {action.kind === 'reject' && <label>修改意见<textarea required rows={5} value={actionDraft.feedback} onChange={(event) => setActionDraft((current) => ({ ...current, feedback: event.target.value }))} /></label>}
        {action.kind === 'resume' && <label>恢复说明<textarea rows={4} value={actionDraft.feedback} onChange={(event) => setActionDraft((current) => ({ ...current, feedback: event.target.value }))} placeholder="可选：说明阻塞如何解除" /></label>}
        <footer><button type="button" onClick={() => setAction(null)}>取消</button><button className="primary" type="submit" disabled={saving}>{saving ? '更新中…' : '确认写回看板'}</button></footer>
      </form></div>}

      {error && <div className="team-task-dialog-layer error-layer"><section className="team-task-error-dialog" role="alertdialog" aria-label="看板操作失败"><header><h3>看板操作失败</h3><button type="button" onClick={() => setError('')}>×</button></header><p>{error}</p><footer><button type="button" onClick={() => setError('')}>知道了</button></footer></section></div>}
    </div>
  );
}
