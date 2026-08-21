import { useEffect, useMemo, useRef, useState, type CSSProperties, type FormEvent } from 'react';
import { commitProjectGitChanges, createProjectFile, deleteProjectFile, loadProjectFileReference, loadProjectFiles, loadProjectGitCommit, loadProjectStatus, pushProjectGitBranch, runProjectTerminalCommandStream, saveProjectFile, switchProjectGitBranch, updateConversationTeamInfo, restoreConversationTeam } from '../api/client';
import type { ContextUsage } from './Composer';
import { diffSyntaxTokens, projectFileHasUnsavedChanges, projectFileIconKind, projectFileTreeRows, projectGitReviewItems, renderUnifiedDiff, teamAgentAvatarSrc, teamHomeVisibleTabs, teamReviewAgentOptions, teamReviewFileItems, type TeamContextTab, type TeamHomeTab, type TeamReviewItem } from './TeamHome.helpers';
import type { Conversation, ConversationAgent, ConversationTeam, ProjectFileEntry, ProjectFileReferencePayload, ProjectFilesPayload, ProjectStatus, ProjectTerminalRunPayload, TimelineItem, WorkspaceFileReference } from '../types/events';
import { PositionsTab } from './TeamHome.PositionsTab';

export type { TeamHomeTab } from './TeamHome.helpers';
export type { TeamContextTab } from './TeamHome.helpers';

type TerminalEntry = {
  id: string;
  command: string;
  cwd: string;
  output: string;
  exitCode: number;
  status: 'running' | 'done' | 'error';
};

type PendingDeleteEntry = {
  path: string;
  type: ProjectFileEntry['type'] | 'file';
};

type PendingFileAction =
  | { kind: 'open'; path: string }
  | { kind: 'close' };

type TreeRowStyle = CSSProperties & {
  '--tree-depth': number;
};

type Props = {
  conversation: Conversation | null;
  items: TimelineItem[];
  runningRunByAgent: Record<string, string>;
  selectedAgentId: string;
  contextUsage: ContextUsage | null;
  agentContextUsage: Record<string, ContextUsage>;
  pendingPermissionCount: number;
  workspacePath: string;
  activeTab: TeamHomeTab;
  fileReference: WorkspaceFileReference | null;
  decorationTheme: string;
  onActiveTabChange: (tab: TeamHomeTab) => void;
  onEnterOffice: () => void;
  onCreateEmployee: () => void;
  onOpenApprovalCenter: () => void;
};

type TeamContextPanelProps = Omit<Props, 'activeTab' | 'onActiveTabChange' | 'onEnterOffice'> & {
  activeTab: TeamContextTab;
  showHeader?: boolean;
};

function projectNameFromPath(path: string) {
  const cleaned = path.trim().replace(/[\\/]+$/, '');
  if (!cleaned) return '未选择项目';
  const parts = cleaned.split(/[\\/]+/);
  return parts.at(-1) || cleaned;
}

function agentLabel(agent: ConversationAgent) {
  return agent.name?.trim() || agent.id;
}

function agentRole(agent: ConversationAgent) {
  return agent.title?.trim() || agent.type?.trim() || '员工';
}

function employeeRoleLabel(role?: string) {
  switch (role) {
    case 'team_leader':
      return '团队负责人';
    case 'executive_assistant':
      return '董事长助理';
    case 'chairman':
      return '董事长';
    case 'employee':
      return '普通员工';
    default:
      return '';
  }
}

function agentMeta(agent: ConversationAgent) {
  const role = employeeRoleLabel(agent.role);
  const title = agentRole(agent);
  return role ? `${title} / ${role}` : title;
}

function formatTokenCount(value: number) {
  if (value >= 1_000_000) return `${(value / 1_000_000).toFixed(1)}m`;
  if (value >= 1_000) return `${Math.round(value / 1_000)}k`;
  return String(value);
}

function formatFileSize(value: number) {
  if (value >= 1024 * 1024) return `${(value / 1024 / 1024).toFixed(1)}m`;
  if (value >= 1024) return `${Math.round(value / 1024)}k`;
  return value > 0 ? `${value}b` : '';
}

function joinProjectPath(directoryPath: string, name: string) {
  const trimmedName = name.trim().replace(/^\/+/, '');
  return directoryPath === '.' ? trimmedName : `${directoryPath}/${trimmedName}`;
}

function totalUsage(contextUsage: ContextUsage | null, agentContextUsage: Record<string, ContextUsage>) {
  const values = Object.values(agentContextUsage);
  if (values.length === 0) {
    return contextUsage ? contextUsage.input + contextUsage.output : 0;
  }
  return values.reduce((sum, usage) => sum + usage.input + usage.output, 0);
}

function itemAgentId(item: TimelineItem) {
  return 'agentId' in item ? item.agentId || '' : '';
}

function latestAgentTask(agent: ConversationAgent, items: TimelineItem[]) {
  const matched = [...items].reverse().find((item) => itemAgentId(item) === agent.id);
  if (!matched) {
    return '等待任务';
  }
  if (matched.kind === 'message') {
    return matched.role === 'assistant' ? compactText(matched.content || '正在回复') : compactText(matched.content || '收到输入');
  }
  if (matched.kind === 'tool') {
    return matched.status === 'running' ? `正在调用 ${matched.name}` : `${matched.name} 已结束`;
  }
  if (matched.kind === 'file') {
    return `修改 ${matched.path.split('/').pop() || matched.path}`;
  }
  if (matched.kind === 'self-review') {
    return matched.status === 'running' ? '正在自审' : '自审完成';
  }
  if (matched.kind === 'context-compression') {
    return matched.status === 'running' ? '正在压缩上下文' : '上下文压缩完成';
  }
  if (matched.kind === 'notice') {
    return compactText(matched.summary?.trim() || matched.title);
  }
  if (matched.kind === 'process-message') {
    return compactText(matched.summary || matched.title);
  }
  if (matched.kind === 'group-message') {
    return compactText(matched.content);
  }
  if (matched.kind === 'permission') {
    return matched.status === 'waiting' ? '等待访问授权' : matched.status === 'approved' ? '已获得访问授权' : '访问授权已拒绝';
  }
  if (matched.kind === 'run-boundary') {
    return '';
  }
  return compactText(matched.text);
}

function compactText(value: string, maxLength = 34) {
  const singleLine = value.replace(/\s+/g, ' ').trim();
  return singleLine.length > maxLength ? `${singleLine.slice(0, maxLength)}...` : singleLine;
}

function statusLabel(agent: ConversationAgent, runningRunByAgent: Record<string, string>, selectedAgentId: string) {
  if (runningRunByAgent[agent.id]) return '运行中';
  if (agent.id === selectedAgentId) return '选中';
  return '空闲';
}

function statusClass(label: string) {
  if (label === '运行中') return 'running';
  if (label === '选中') return 'thinking';
  return 'idle';
}

function fileChangeKind(item: TeamReviewItem) {
  const changeType = item.changeType?.toLowerCase() || '';
  if (changeType.includes('delete') || changeType.includes('remove')) return '删除';
  if (changeType.includes('create') || changeType.includes('add')) return '新增';
  const summary = item.summary.toLowerCase();
  if (summary.includes('delete') || summary.includes('删除')) return '删除';
  if (summary.includes('create') || summary.includes('新增') || summary.includes('add')) return '新增';
  return '修改';
}

function fileChangeClass(kind: string) {
  if (kind === '新增') return 'add';
  if (kind === '删除') return 'delete';
  return 'edit';
}

function AgentAvatar({ agent, officeIndex }: { agent: ConversationAgent; officeIndex: number }) {
  const src = teamAgentAvatarSrc(agent, officeIndex);
  return <img alt="" className="team-agent-avatar" src={src} />;
}

function teamTemplateDisplayName(team: ConversationTeam) {
  if (!team.teamTemplateId) return '自由创建';
  if (team.teamTemplateId === 'dev') return '内置团队';
  return team.name || team.teamTemplateId;
}

function OverviewTab({
  conversation,
  items,
  runningRunByAgent,
  selectedAgentId,
  contextUsage,
  agentContextUsage,
  pendingPermissionCount,
  projectStatus,
  onCreateEmployee,
  onOpenApprovalCenter,
}: Pick<Props, 'conversation' | 'items' | 'runningRunByAgent' | 'selectedAgentId' | 'contextUsage' | 'agentContextUsage' | 'pendingPermissionCount' | 'onCreateEmployee' | 'onOpenApprovalCenter'> & { projectStatus: ProjectStatus | null }) {
  const agents = conversation?.participants || [];
  const fileChanges = items.filter((item): item is Extract<TimelineItem, { kind: 'file' }> => item.kind === 'file');
  const runningCount = Object.keys(runningRunByAgent).length;
  const tokenText = formatTokenCount(totalUsage(contextUsage, agentContextUsage));
  const git = projectStatus?.git;
  const gitAvailable = Boolean(git?.available);
  const team = conversation?.team;
  const [editingProtocol, setEditingProtocol] = useState(false);
  const [descriptionDraft, setDescriptionDraft] = useState('');
  const [protocolDraft, setProtocolDraft] = useState('');
  const [savingProtocol, setSavingProtocol] = useState(false);
  const [restoring, setRestoring] = useState(false);

  const handleSaveProtocol = async () => {
    if (!conversation) return;
    setSavingProtocol(true);
    try {
      await updateConversationTeamInfo(conversation.id, { description: descriptionDraft, collaborationProtocol: protocolDraft });
      setEditingProtocol(false);
    } finally {
      setSavingProtocol(false);
    }
  };

  const openProtocolDialog = () => {
    setDescriptionDraft(team?.description || '');
    setProtocolDraft(team?.collaborationProtocol || '');
    setEditingProtocol(true);
  };

  const handleRestore = async () => {
    if (!conversation) return;
    setRestoring(true);
    try {
      await restoreConversationTeam(conversation.id);
    } finally {
      setRestoring(false);
    }
  };

  return (
    <div className="team-overview-grid">
      {team && (
        <section className="team-panel team-info-panel">
          <div className="team-panel-header">
            <strong>团队信息</strong>
            <span className="team-template-badge">{team.teamTemplateId ? `模版：${teamTemplateDisplayName(team)}` : '自由创建'}</span>
          </div>
          <div className="team-info-body">
            <div className="team-info-row">
              <dt>团队名称</dt>
              <dd>{team.name || team.teamTemplateId}</dd>
            </div>
            {team.description && (
              <div className="team-info-row">
                <dt>团队描述</dt>
                <dd>{team.description}</dd>
              </div>
            )}
            <div className="team-info-row">
              <dt>协作协议</dt>
              <dd className="team-info-protocol">
                <span className="team-protocol-text">{team.collaborationProtocol || '未设置'}</span>
                <div className="team-info-view-actions">
                  <button className="team-button" type="button" onClick={openProtocolDialog}>编辑</button>
                  {team.teamTemplateId && (
                    <button className="team-button" type="button" onClick={handleRestore} disabled={restoring}>
                      {restoring ? '恢复中...' : '恢复模版默认'}
                    </button>
                  )}
                </div>
              </dd>
            </div>
          </div>
        </section>
      )}
      <section className="team-panel team-status-panel">
        <div className="team-panel-header">
          <strong>项目状态</strong>
        </div>
        <div className="team-metrics">
          <div className="team-metric"><strong>{runningCount}</strong><span>运行中的员工</span></div>
          <div className="team-metric"><strong>{agents.length}</strong><span>团队成员</span></div>
          <div className="team-metric"><strong>{tokenText}</strong><span>总 token 消耗</span></div>
          <button className="team-metric team-metric-action" type="button" onClick={onOpenApprovalCenter}>
            <strong>{pendingPermissionCount}</strong><span>待审批权限</span>
          </button>
        </div>
      </section>
      <section className="team-panel team-git-panel">
        <div className="team-panel-header">
          <strong>Git 状态</strong>
          <span>{gitAvailable ? '已读取' : '不可用'}</span>
        </div>
        <dl className="team-git-list">
          <div><dt>分支</dt><dd>{gitAvailable ? git?.branch || 'detached' : '非 git 项目'}</dd></div>
          <div><dt>未提交</dt><dd>{gitAvailable ? `${git?.dirtyFiles || 0} files` : `${fileChanges.length} 个运行时改动`}</dd></div>
          <div><dt>最新提交</dt><dd>{gitAvailable ? git?.head || '-' : '-'}</dd></div>
        </dl>
      </section>
      <section className="team-panel team-agent-panel">
        <div className="team-panel-header">
          <strong>员工运行状态</strong>
          {agents.length > 0 && (
            <button className="team-button" type="button" onClick={onCreateEmployee}>添加员工</button>
          )}
        </div>
        <div className="team-agent-rows">
          {agents.map((agent, index) => {
            const state = statusLabel(agent, runningRunByAgent, selectedAgentId);
            const usage = agentContextUsage[agent.id];
            return (
              <article className="team-agent-row" key={agent.id}>
                <AgentAvatar agent={agent} officeIndex={index + 1} />
                <div className="team-agent-name">
                  <strong>{agentLabel(agent)}</strong>
                  <span>{agentMeta(agent)}</span>
                </div>
                <span className={`team-agent-state ${statusClass(state)}`}>{state}</span>
                <div className="team-agent-task">{latestAgentTask(agent, items)}</div>
                <div className="team-agent-token">{usage ? `${formatTokenCount(usage.input + usage.output)} tokens` : '0 tokens'}</div>
              </article>
            );
          })}
          {agents.length === 0 && (
            <div className="team-empty-state team-empty-employee-state">
              <strong>这个团队还没有员工</strong>
              <span>创建第一名员工后，TA 会自动成为主管。</span>
              <button className="team-empty-employee-action" type="button" onClick={onCreateEmployee}>创建第一名员工</button>
            </div>
          )}
        </div>
      </section>
      {team && editingProtocol && (
        <div className="team-info-dialog-backdrop" role="presentation">
          <section className="team-info-dialog" role="dialog" aria-modal="true" aria-labelledby="team-info-dialog-title">
            <div className="team-info-dialog-header">
              <div>
                <h3 id="team-info-dialog-title">团队说明</h3>
                <span>{team.name || teamTemplateDisplayName(team)}</span>
              </div>
              <button className="team-button" type="button" onClick={() => setEditingProtocol(false)} disabled={savingProtocol}>
                关闭
              </button>
            </div>
            <div className="team-info-dialog-body">
              <label>
                <span>描述</span>
                <input value={descriptionDraft} onChange={(event) => setDescriptionDraft(event.target.value)} />
              </label>
              <label className="team-info-dialog-protocol">
                <span>协作协议</span>
                <textarea
                  value={protocolDraft}
                  onChange={(event) => setProtocolDraft(event.target.value)}
                  placeholder="描述团队成员如何分工、如何同步结果、遇到风险时如何协作。"
                />
              </label>
            </div>
            <div className="team-info-dialog-actions">
              <button className="team-button" type="button" onClick={() => setEditingProtocol(false)} disabled={savingProtocol}>取消</button>
              <button className="team-button dark" type="button" onClick={handleSaveProtocol} disabled={savingProtocol}>
                {savingProtocol ? '保存中...' : '保存'}
              </button>
            </div>
          </section>
        </div>
      )}
    </div>
  );
}

function TeamContextOverview({
  conversation,
  items,
  runningRunByAgent,
  selectedAgentId,
  pendingPermissionCount,
  projectStatus,
  onCreateEmployee,
  onOpenApprovalCenter,
}: Pick<Props, 'conversation' | 'items' | 'runningRunByAgent' | 'selectedAgentId' | 'pendingPermissionCount' | 'onCreateEmployee' | 'onOpenApprovalCenter'> & { projectStatus: ProjectStatus | null }) {
  const agents = conversation?.participants || [];
  const runningCount = agents.filter((agent) => Boolean(runningRunByAgent[agent.id])).length;
  const git = projectStatus?.git;
  const teamName = conversation?.team?.name?.trim() || conversation?.team?.teamTemplateId || '当前团队';

  return (
    <div className="team-context-overview">
      <section className="team-context-summary" aria-label="团队摘要">
        <div>
          <strong>{teamName}</strong>
          <span>{projectNameFromPath(conversation?.workspacePath || '')}</span>
        </div>
        <dl>
          <div><dt>运行中</dt><dd>{runningCount}</dd></div>
          <div><dt>成员</dt><dd>{agents.length}</dd></div>
          <div><dt>待审批</dt><dd>{pendingPermissionCount}</dd></div>
        </dl>
        {git?.available && (
          <p>分支 {git.branch || 'detached'} · {git.dirtyFiles || 0} 个未提交文件</p>
        )}
      </section>

      <section className="team-context-members" aria-label="团队成员状态">
        <header>
          <strong>团队成员</strong>
          <button type="button" onClick={onCreateEmployee}>{agents.length > 0 ? '添加员工' : '创建员工'}</button>
        </header>
        <div className="team-context-member-list">
          {agents.map((agent, index) => {
            const state = statusLabel(agent, runningRunByAgent, selectedAgentId);
            return (
              <article className="team-context-member" key={agent.id}>
                <AgentAvatar agent={agent} officeIndex={index + 1} />
                <div className="team-context-member-copy">
                  <strong>{agentLabel(agent)}</strong>
                  <span>{agentMeta(agent)}</span>
                  <p>{latestAgentTask(agent, items) || '等待任务'}</p>
                </div>
                <span className={`team-agent-state ${statusClass(state)}`}>{state}</span>
              </article>
            );
          })}
          {agents.length === 0 && (
            <div className="team-context-empty">
              <strong>这个团队还没有员工</strong>
              <span>创建第一名员工后，TA 会自动成为主管。</span>
            </div>
          )}
        </div>
      </section>

      <section className="team-context-pending" aria-label="待处理事项">
        <header><strong>待处理</strong></header>
        <button type="button" onClick={onOpenApprovalCenter}>
          <span>权限审批</span>
          <strong>{pendingPermissionCount > 0 ? `${pendingPermissionCount} 项等待处理` : '暂无待审批权限'}</strong>
        </button>
      </section>
    </div>
  );
}

function fileChangeAgentLabel(agentId: string | undefined, agents: ConversationAgent[]) {
  const agent = agents.find((item) => item.id === agentId);
  if (!agent) {
    return agentId || '员工';
  }
  return `${agentLabel(agent)} / ${agentRole(agent)}`;
}

function gitChangeSourceLabel(item: TeamReviewItem) {
  if (item.kind !== 'git') return '';
  if (item.source === 'uncommitted') return 'Git 未提交';
  return item.commitTitle || item.commitHash || 'Git 提交';
}

function gitCommitTime(value: string) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '';
  return new Intl.DateTimeFormat('zh-CN', {
    month: 'numeric',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  }).format(date);
}

function normalizedWorkspacePath(value: string) {
  return value.trim().replace(/[\\/]+$/, '');
}

function ChangesTab({
  conversation,
  items,
  projectStatus,
  projectStatusLoading,
  projectStatusUnavailable,
  onProjectStatusChange,
}: {
  conversation: Conversation | null;
  items: TimelineItem[];
  projectStatus: ProjectStatus | null;
  projectStatusLoading: boolean;
  projectStatusUnavailable: boolean;
  onProjectStatusChange: (status: ProjectStatus) => void;
}) {
  const agents = conversation?.participants || [];
  const workspacePath = conversation?.workspacePath || '';
  const [currentStatus, setCurrentStatus] = useState(projectStatus);
  const [reviewSource, setReviewSource] = useState('uncommitted');
  const [commitMessage, setCommitMessage] = useState('');
  const [commitPanelOpen, setCommitPanelOpen] = useState(false);
  const [gitAction, setGitAction] = useState<'refresh' | 'switch' | 'commit' | 'push' | ''>('');
  const [commitLoadingHash, setCommitLoadingHash] = useState('');
  const [gitError, setGitError] = useState('');
  const [gitNotice, setGitNotice] = useState('');
  const statusForWorkspace = currentStatus
    && normalizedWorkspacePath(currentStatus.workspace.path) === normalizedWorkspacePath(workspacePath)
    ? currentStatus
    : null;
  const git = statusForWorkspace?.git;
  const activeReviewSource = git?.available ? reviewSource : 'runtime';
  const fileItems = activeReviewSource === 'runtime' ? teamReviewFileItems(items) : projectGitReviewItems(currentStatus, activeReviewSource);
  const supportsAgentFilter = activeReviewSource === 'runtime';
  const agentOptions = supportsAgentFilter ? teamReviewAgentOptions(agents, fileItems) : [];
  const [expandedIds, setExpandedIds] = useState<Set<string>>(() => new Set());
  const [agentFilter, setAgentFilter] = useState('all');
  const [kindFilter, setKindFilter] = useState('all');
  const [diffOnly, setDiffOnly] = useState(false);
  const sourceOptions = [
    ...(git?.available ? [{ value: 'uncommitted', label: `工作区修改 (${git.dirtyFiles || 0})` }] : []),
    { value: 'runtime', label: '员工运行时修改' },
    ...((git?.commits || []).map((commit) => ({
      value: `commit:${commit.hash}`,
      label: `${commit.shortHash} ${commit.title}`,
    }))),
  ];
  useEffect(() => {
    setCurrentStatus(projectStatus);
  }, [projectStatus]);
  useEffect(() => {
    setAgentFilter('all');
    setKindFilter('all');
    setExpandedIds(new Set());
  }, [reviewSource]);
  const visibleItems = fileItems.filter((item) => {
    const kind = fileChangeKind(item);
    if (supportsAgentFilter && agentFilter !== 'all' && (item.agentId || '') !== agentFilter) return false;
    if (kindFilter !== 'all' && kind !== kindFilter) return false;
    if (diffOnly && !item.diff) return false;
    return true;
  });

  function toggle(id: string) {
    setExpandedIds((current) => {
      const next = new Set(current);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }

  function applyGitStatus(nextGit: NonNullable<ProjectStatus['git']>) {
    const nextStatus: ProjectStatus = {
      workspace: statusForWorkspace?.workspace || {
        path: workspacePath,
        name: projectNameFromPath(workspacePath),
      },
      git: nextGit,
    };
    setCurrentStatus(nextStatus);
    onProjectStatusChange(nextStatus);
  }

  async function selectReviewSource(source: string) {
    setReviewSource(source);
    if (!source.startsWith('commit:') || !git?.available || !workspacePath) return;
    const hash = source.slice('commit:'.length);
    const selectedCommit = git.commits?.find((commit) => commit.hash === hash);
    if (!selectedCommit || selectedCommit.changesLoaded) return;
    setCommitLoadingHash(hash);
    try {
      const commit = await loadProjectGitCommit(workspacePath, hash);
      applyGitStatus({
        ...git,
        commits: (git.commits || []).map((item) => item.hash === hash ? commit : item),
      });
    } catch (caught) {
      setGitError(caught instanceof Error ? caught.message : '暂时无法读取这个提交，请稍后重试。');
    } finally {
      setCommitLoadingHash('');
    }
  }

  async function refreshGitStatus() {
    if (!workspacePath || gitAction) return;
    setGitAction('refresh');
    setGitNotice('');
    try {
      const status = await loadProjectStatus(workspacePath);
      setCurrentStatus(status);
      onProjectStatusChange(status);
    } catch {
      setGitError('暂时无法刷新 Git 状态，请稍后重试。');
    } finally {
      setGitAction('');
    }
  }

  async function switchBranch(branch: string) {
    if (!workspacePath || !branch || branch === git?.branch || gitAction) return;
    setGitAction('switch');
    setGitNotice('');
    try {
      const payload = await switchProjectGitBranch(workspacePath, branch);
      applyGitStatus(payload.git);
      setReviewSource('uncommitted');
      setCommitPanelOpen(false);
      setGitNotice(`已切换到 ${branch}`);
    } catch (caught) {
      setGitError(caught instanceof Error ? caught.message : '分支切换失败，请稍后重试。');
    } finally {
      setGitAction('');
    }
  }

  async function submitCommit(event: FormEvent) {
    event.preventDefault();
    const message = commitMessage.trim();
    if (!workspacePath || !message || gitAction) return;
    setGitAction('commit');
    setGitNotice('');
    try {
      const payload = await commitProjectGitChanges(workspacePath, message);
      applyGitStatus(payload.git);
      setCommitMessage('');
      setCommitPanelOpen(false);
      setReviewSource('uncommitted');
      setGitNotice('修改已提交');
    } catch (caught) {
      setGitError(caught instanceof Error ? caught.message : '提交失败，请稍后重试。');
    } finally {
      setGitAction('');
    }
  }

  async function pushBranch() {
    if (!workspacePath || gitAction) return;
    setGitAction('push');
    setGitNotice('');
    try {
      const payload = await pushProjectGitBranch(workspacePath);
      applyGitStatus(payload.git);
      setGitNotice(`已推送 ${payload.git.branch || '当前分支'}`);
    } catch (caught) {
      setGitError(caught instanceof Error ? caught.message : '推送失败，请稍后重试。');
    } finally {
      setGitAction('');
    }
  }

  const pushDisabled = Boolean(gitAction)
    || !git?.remote
    || Boolean((git.upstream && (git.ahead || 0) === 0) || (git.behind || 0) > 0);

  if (!statusForWorkspace) {
    return (
      <section className="team-panel team-changes-panel git-loading">
        <div className="team-git-loading-state" role="status">
          {!projectStatusUnavailable && <span aria-hidden="true" />}
          <strong>{projectStatusUnavailable ? '暂时无法读取 Git 状态' : '正在读取 Git 状态…'}</strong>
          {projectStatusUnavailable && (
            <button type="button" disabled={projectStatusLoading || gitAction === 'refresh'} onClick={() => void refreshGitStatus()}>
              {gitAction === 'refresh' ? '重试中' : '重新读取'}
            </button>
          )}
        </div>
      </section>
    );
  }

  return (
    <section className={`team-panel team-changes-panel ${git?.available ? 'git-available' : 'git-unavailable'}`}>
      {git?.available && (
        <header className="team-git-toolbar">
          <label className="team-git-branch-select">
            <span>当前分支</span>
            <select
              aria-label="切换 Git 分支"
              value={git.branch || ''}
              disabled={Boolean(gitAction) || (git.dirtyFiles || 0) > 0}
              title={(git.dirtyFiles || 0) > 0 ? '请先提交当前修改，再切换分支' : '切换分支'}
              onChange={(event) => void switchBranch(event.target.value)}
            >
              {!git.branch && <option value="">detached HEAD</option>}
              {(git.branches || []).map((branch) => <option key={branch} value={branch}>{branch}</option>)}
            </select>
          </label>
          <div className="team-git-sync-state">
            <strong>{git.upstream || (git.remote ? `${git.remote} · 未建立跟踪` : '未配置远程仓库')}</strong>
            <span>
              {git.upstream
                ? `领先 ${git.ahead || 0} · 落后 ${git.behind || 0}`
                : `${git.branches?.length || 0} 个本地分支`}
            </span>
          </div>
          {gitNotice && <span className="team-git-notice" role="status">{gitNotice}</span>}
          <button className="team-git-refresh" type="button" disabled={Boolean(gitAction)} onClick={() => void refreshGitStatus()}>
            {gitAction === 'refresh' ? '刷新中' : '刷新'}
          </button>
          <button
            className="team-git-push"
            type="button"
            disabled={pushDisabled}
            title={(git.behind || 0) > 0 ? '请先拉取远程更新' : !git.remote ? '请先配置远程仓库' : '推送当前分支'}
            onClick={() => void pushBranch()}
          >
            {gitAction === 'push' ? '推送中' : (git.ahead || 0) > 0 ? `推送 ${git.ahead}` : '推送'}
          </button>
          <button
            className="team-git-commit-toggle"
            type="button"
            aria-controls="team-git-commit-panel"
            aria-expanded={commitPanelOpen}
            disabled={Boolean(gitAction) || (git.dirtyFiles || 0) === 0}
            title={(git.dirtyFiles || 0) === 0 ? '当前工作区没有修改' : '填写提交说明'}
            onClick={() => setCommitPanelOpen((current) => !current)}
          >
            提交
          </button>
        </header>
      )}
      <div className={git?.available ? 'team-git-layout' : 'team-git-layout without-git'}>
        <div className={`team-git-main ${commitPanelOpen ? 'commit-open' : ''}`}>
          {git?.available && commitPanelOpen && (
            <form className="team-git-commit-form" id="team-git-commit-panel" onSubmit={submitCommit}>
              <label htmlFor="team-git-commit-message">提交说明</label>
              <input
                id="team-git-commit-message"
                autoFocus
                value={commitMessage}
                maxLength={200}
                placeholder={(git.dirtyFiles || 0) > 0 ? '说明这次修改的内容' : '当前工作区没有修改'}
                disabled={Boolean(gitAction) || (git.dirtyFiles || 0) === 0}
                onChange={(event) => setCommitMessage(event.target.value)}
              />
              <button type="submit" disabled={Boolean(gitAction) || (git.dirtyFiles || 0) === 0 || !commitMessage.trim()}>
                {gitAction === 'commit' ? '提交中' : `提交全部 ${git.dirtyFiles || 0} 个文件`}
              </button>
            </form>
          )}
      <div className="team-change-filters">
        <select value={activeReviewSource} onChange={(event) => void selectReviewSource(event.target.value)} aria-label="按修改来源过滤">
          {sourceOptions.map((option) => (
            <option key={option.value} value={option.value}>{option.label}</option>
          ))}
        </select>
        <select
          value={supportsAgentFilter ? agentFilter : 'all'}
          onChange={(event) => setAgentFilter(event.target.value)}
          aria-label="按员工过滤"
          disabled={!supportsAgentFilter}
          title={supportsAgentFilter ? '按员工过滤运行时修改' : 'Git 变更暂不包含员工归属信息'}
        >
          <option value="all">{supportsAgentFilter ? '全部员工' : '不区分员工'}</option>
          {agentOptions.map((agentId) => (
            <option key={agentId || '__unknown__'} value={agentId}>{fileChangeAgentLabel(agentId, agents)}</option>
          ))}
        </select>
        <select value={kindFilter} onChange={(event) => setKindFilter(event.target.value)} aria-label="按修改类型过滤">
          <option value="all">全部类型</option>
          <option value="修改">修改</option>
          <option value="新增">新增</option>
          <option value="删除">删除</option>
        </select>
        <button className={diffOnly ? 'active' : ''} type="button" onClick={() => setDiffOnly((current) => !current)}>只看有 diff</button>
      </div>
      <div className="team-change-list">
        {visibleItems.map((item) => {
          const kind = fileChangeKind(item);
          const expanded = expandedIds.has(item.id);
          const diffId = `team-change-diff-${item.id}`;
          const renderedDiff = renderUnifiedDiff(item.diff);
          const addedLines = renderedDiff.filter((row) => row.kind === 'code' && row.change === 'add').length;
          const deletedLines = renderedDiff.filter((row) => row.kind === 'code' && row.change === 'del').length;
          return (
            <article className="team-change-row" key={item.id}>
              <button className={`team-change-kind ${fileChangeClass(kind)}`} type="button" onClick={() => toggle(item.id)}>{kind}</button>
              <button className="team-change-main" type="button" onClick={() => toggle(item.id)}>
                <strong>{item.path}</strong>
                <span>{item.summary}</span>
              </button>
              <div className="team-change-agent">
                <span className="team-change-source">{item.kind === 'git' ? gitChangeSourceLabel(item) : fileChangeAgentLabel(item.agentId, agents)}</span>
                {item.diff && (
                  <span className="team-change-stats" aria-label={`新增 ${addedLines} 行，删除 ${deletedLines} 行`}>
                    <span className="team-change-stat-add">+{addedLines}</span>
                    <span className="team-change-stat-del">-{deletedLines}</span>
                  </span>
                )}
              </div>
              <button
                className="team-change-open"
                type="button"
                aria-controls={diffId}
                aria-expanded={expanded}
                aria-label={`${expanded ? '收起' : '查看'} ${item.path} 的 diff`}
                title={expanded ? '收起 diff' : '查看 diff'}
                onClick={() => toggle(item.id)}
              >
                <span>{expanded ? '收起' : 'Diff'}</span>
              </button>
              {expanded && (
                <div className="team-change-diff" id={diffId} role="table" aria-label={`${item.path} 代码差异`}>
                  {renderedDiff.map((row, index) => {
                    if (row.kind === 'gap') {
                      return (
                        <div className="diff-gap-row" role="row" key={`${item.id}-gap-${index}`}>
                          <span className="diff-gap-gutter" aria-hidden="true" />
                          <span>{row.count} 行未修改</span>
                        </div>
                      );
                    }
                    const tokens = diffSyntaxTokens(row.content, item.path);
                    const displayLineNumber = row.change === 'del' ? row.oldLineNumber : row.newLineNumber;
                    return (
                      <div
                        className={`diff-row diff-${row.change}`}
                        role="row"
                        aria-label={`${row.change === 'add' ? '新增' : row.change === 'del' ? '删除' : '未修改'}，旧行 ${row.oldLineNumber ?? '无'}，新行 ${row.newLineNumber ?? '无'}`}
                        key={`${item.id}-${index}`}
                      >
                        <span className="diff-line-number" role="cell">{displayLineNumber ?? ''}</span>
                        <code role="cell">
                          {tokens.map((token, tokenIndex) => (
                            <span className={`diff-token diff-token-${token.kind}`} key={`${item.id}-${index}-${tokenIndex}`}>{token.text || ' '}</span>
                          ))}
                        </code>
                      </div>
                    );
                  })}
                  {renderedDiff.length === 0 && <div className="diff-render-empty">没有可渲染的代码差异</div>}
                </div>
              )}
            </article>
          );
        })}
        {fileItems.length === 0 && activeReviewSource === 'runtime' && <div className="team-empty-state">这个团队还没有可审查的运行时修改。</div>}
        {fileItems.length === 0 && activeReviewSource === 'uncommitted' && <div className="team-empty-state">工作区很干净，没有未提交修改。</div>}
        {fileItems.length === 0 && activeReviewSource.startsWith('commit:') && (
          <div className="team-empty-state">
            {commitLoadingHash === activeReviewSource.slice('commit:'.length) ? '正在读取提交 Diff…' : '这个提交没有可审查的文件修改。'}
          </div>
        )}
        {fileItems.length > 0 && visibleItems.length === 0 && <div className="team-empty-state">没有符合当前过滤条件的审查文件。</div>}
      </div>
        </div>
        {git?.available && (
          <aside className="team-git-history" aria-label="Git 提交记录">
            <div className="team-git-history-header">
              <strong>提交记录</strong>
              <span>{git.head || '-'}</span>
            </div>
            <div className="team-git-commit-list">
              {(git.commits || []).map((commit) => (
                <button
                  key={commit.hash}
                  className={activeReviewSource === `commit:${commit.hash}` ? 'active' : ''}
                  type="button"
                  aria-pressed={activeReviewSource === `commit:${commit.hash}`}
                  title={activeReviewSource === `commit:${commit.hash}` ? '再次点击返回工作区修改' : '查看这个提交'}
                  onClick={() => void selectReviewSource(
                    activeReviewSource === `commit:${commit.hash}` ? 'uncommitted' : `commit:${commit.hash}`,
                  )}
                >
                  <strong>{commit.title}</strong>
                  <span><code>{commit.shortHash}</code>{commitLoadingHash === commit.hash ? '读取中…' : gitCommitTime(commit.authoredAt)}</span>
                </button>
              ))}
              {(git.commits || []).length === 0 && <div className="team-empty-state">还没有提交记录。</div>}
            </div>
          </aside>
        )}
      </div>
      {gitError && (
        <div className="team-file-dialog-backdrop" role="presentation">
          <div className="team-file-dialog team-file-error-dialog" role="alertdialog" aria-modal="true" aria-labelledby="team-git-error-title">
            <strong id="team-git-error-title">Git 操作失败</strong>
            <p>{gitError}</p>
            <div><button type="button" onClick={() => setGitError('')}>知道了</button></div>
          </div>
        </div>
      )}
    </section>
  );
}

function projectFileParentPaths(path: string) {
  const parts = path.split('/').filter(Boolean);
  return parts.slice(0, -1).map((_, index) => parts.slice(0, index + 1).join('/'));
}

function FilesTab({ workspacePath, conversationId, fileReference }: { workspacePath: string; conversationId: string; fileReference: WorkspaceFileReference | null }) {
  const [selectedPath, setSelectedPath] = useState('');
  const [directoryPayload, setDirectoryPayload] = useState<ProjectFilesPayload | null>(null);
  const [directoryPayloads, setDirectoryPayloads] = useState<Record<string, ProjectFilesPayload>>({});
  const [expandedPaths, setExpandedPaths] = useState<Set<string>>(new Set());
  const [loadingPaths, setLoadingPaths] = useState<Set<string>>(new Set());
  const [createDirectoryPath, setCreateDirectoryPath] = useState('.');
  const [filePayload, setFilePayload] = useState<ProjectFilesPayload | null>(null);
  const [editorValue, setEditorValue] = useState('');
  const [savedEditorValue, setSavedEditorValue] = useState('');
  const [query, setQuery] = useState('');
  const [createKind, setCreateKind] = useState<'file' | 'directory' | null>(null);
  const [createName, setCreateName] = useState('');
  const [openMenuPath, setOpenMenuPath] = useState('');
  const [pendingFileAction, setPendingFileAction] = useState<PendingFileAction | null>(null);
  const [pendingDelete, setPendingDelete] = useState<PendingDeleteEntry | null>(null);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [referenceTargetPath, setReferenceTargetPath] = useState('');
  const [referencePayload, setReferencePayload] = useState<ProjectFileReferencePayload | null>(null);
  const [referenceLoading, setReferenceLoading] = useState(false);
  const highlightedReferenceLineRef = useRef<HTMLDivElement | null>(null);
  const selectedFileRowRef = useRef<HTMLButtonElement | null>(null);

  useEffect(() => {
    setSelectedPath('');
    setDirectoryPayload(null);
    setDirectoryPayloads({});
    setExpandedPaths(new Set());
    setLoadingPaths(new Set());
    setCreateDirectoryPath('.');
    setFilePayload(null);
    setEditorValue('');
    setSavedEditorValue('');
    setCreateKind(null);
    setCreateName('');
    setOpenMenuPath('');
    setPendingFileAction(null);
    setPendingDelete(null);
    setError('');
    setReferenceTargetPath('');
    setReferencePayload(null);
    setReferenceLoading(false);
  }, [workspacePath]);

  useEffect(() => {
    if (!fileReference || fileReference.conversationId !== conversationId || !workspacePath) {
      return;
    }
    let cancelled = false;
    const parentPaths = projectFileParentPaths(fileReference.path);
    setReferenceTargetPath(fileReference.path);
    setReferencePayload(null);
    setReferenceLoading(true);
    setSelectedPath(fileReference.path);
    setExpandedPaths((current) => new Set([...current, ...parentPaths]));
    Promise.all([
      loadProjectFileReference(fileReference.conversationId, fileReference.path, fileReference.line),
      ...parentPaths.map((path) => loadProjectFiles(workspacePath, path)),
    ])
      .then(([reference, ...directories]) => {
        if (cancelled) return;
        setReferencePayload(reference);
        setDirectoryPayloads((current) => {
          const next = { ...current };
          directories.forEach((payload) => {
            next[payload.path] = payload;
          });
          return next;
        });
      })
      .catch(() => {
        if (cancelled) return;
        setReferenceTargetPath('');
        setReferencePayload(null);
        setSelectedPath('');
        setError('引用对应的文件或行号已不存在。');
      })
      .finally(() => {
        if (!cancelled) setReferenceLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [conversationId, fileReference?.requestId, workspacePath]);

  useEffect(() => {
    highlightedReferenceLineRef.current?.scrollIntoView({ block: 'center' });
    selectedFileRowRef.current?.scrollIntoView({ block: 'nearest' });
  }, [referencePayload]);

  useEffect(() => {
    if (!workspacePath) {
      return;
    }
    let cancelled = false;
    setLoading(true);
    setError('');
    loadProjectFiles(workspacePath, '.')
      .then((payload) => {
        if (cancelled) return;
        setDirectoryPayload(payload);
        setDirectoryPayloads((current) => ({ ...current, [payload.path]: payload }));
        if (payload.entries?.[0]?.type === 'file') {
          setSelectedPath((current) => current || payload.entries?.[0]?.path || '');
        }
      })
      .catch((caught) => {
        if (!cancelled) setError(caught instanceof Error ? caught.message : String(caught));
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [workspacePath]);

  useEffect(() => {
    if (!workspacePath || !selectedPath || selectedPath === referenceTargetPath) {
      setFilePayload(null);
      setEditorValue('');
      setSavedEditorValue('');
      return;
    }
    let cancelled = false;
    loadProjectFiles(workspacePath, selectedPath)
      .then((payload) => {
        if (cancelled) return;
        setFilePayload(payload);
        const nextEditorValue = payload.binary ? '' : payload.preview || '';
        setEditorValue(nextEditorValue);
        setSavedEditorValue(nextEditorValue);
      })
      .catch((caught) => {
        if (!cancelled) setError(caught instanceof Error ? caught.message : String(caught));
      });
    return () => {
      cancelled = true;
    };
  }, [referenceTargetPath, selectedPath, workspacePath]);

  const entries = directoryPayload?.entries || [];
  const treeRows = projectFileTreeRows(entries, directoryPayloads, expandedPaths, loadingPaths, query);
  const canEdit = !!filePayload && filePayload.type === 'file' && !filePayload.binary && !filePayload.truncated;
  const dirty = projectFileHasUnsavedChanges(savedEditorValue, editorValue, canEdit);

  function completeFileAction(action: PendingFileAction) {
    setReferenceTargetPath('');
    setReferencePayload(null);
    setReferenceLoading(false);
    if (action.kind === 'open') {
      setSelectedPath(action.path);
      return;
    }
    setSelectedPath('');
    setFilePayload(null);
    setEditorValue('');
    setSavedEditorValue('');
  }

  function openReferencedFilePreview() {
    setReferenceTargetPath('');
    setReferencePayload(null);
    setReferenceLoading(false);
  }

  function requestFileAction(action: PendingFileAction) {
    setOpenMenuPath('');
    if (dirty) {
      setPendingFileAction(action);
      return;
    }
    completeFileAction(action);
  }

  async function refreshDirectory(path: string) {
    if (!workspacePath) {
      return;
    }
    const payload = await loadProjectFiles(workspacePath, path);
    setDirectoryPayloads((current) => ({ ...current, [payload.path]: payload }));
    if (payload.path === '.') {
      setDirectoryPayload(payload);
    }
  }

  async function toggleDirectory(entry: ProjectFileEntry) {
    setOpenMenuPath('');
    setCreateDirectoryPath(entry.path);
    const willExpand = !expandedPaths.has(entry.path);
    setExpandedPaths((current) => {
      const next = new Set(current);
      if (willExpand) {
        next.add(entry.path);
      } else {
        next.delete(entry.path);
      }
      return next;
    });
    if (!willExpand || directoryPayloads[entry.path] || !workspacePath) {
      return;
    }
    setLoadingPaths((current) => new Set(current).add(entry.path));
    setError('');
    try {
      await refreshDirectory(entry.path);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
      setExpandedPaths((current) => {
        const next = new Set(current);
        next.delete(entry.path);
        return next;
      });
    } finally {
      setLoadingPaths((current) => {
        const next = new Set(current);
        next.delete(entry.path);
        return next;
      });
    }
  }

  function openEntry(entry: ProjectFileEntry) {
    setOpenMenuPath('');
    if (entry.type === 'directory') {
      void toggleDirectory(entry);
      return;
    }
    if (entry.path !== selectedPath) {
      requestFileAction({ kind: 'open', path: entry.path });
    }
  }

  async function submitCreate(event?: FormEvent<HTMLFormElement>) {
    event?.preventDefault();
    const name = createName.trim();
    if (!workspacePath || !name || !createKind || saving) {
      return;
    }
    setSaving(true);
    setError('');
    try {
      const nextPath = joinProjectPath(createDirectoryPath, name);
      const payload = await createProjectFile(workspacePath, nextPath, createKind);
      setCreateName('');
      setCreateKind(null);
      if (createKind === 'directory') {
        setDirectoryPayloads((current) => ({ ...current, [payload.path]: payload }));
      }
      await refreshDirectory(createDirectoryPath);
      if (payload.type === 'file') {
        requestFileAction({ kind: 'open', path: payload.path });
      }
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
    } finally {
      setSaving(false);
    }
  }

  async function copyPath(path: string) {
    setOpenMenuPath('');
    try {
      await navigator.clipboard.writeText(path);
    } catch {
      setError('复制路径失败，请手动复制。');
    }
  }

  function requestDeleteEntry(path: string, type: ProjectFileEntry['type'] | 'file') {
    if (!path || path === '.') {
      return;
    }
    setOpenMenuPath('');
    setPendingDelete({ path, type });
  }

  async function confirmDeleteEntry() {
    if (!pendingDelete) {
      return;
    }
    const { path, type } = pendingDelete;
    if (!workspacePath || saving) {
      return;
    }
    if (path === '.') {
      return;
    }
    setOpenMenuPath('');
    setPendingDelete(null);
    setSaving(true);
    setError('');
    try {
      await deleteProjectFile(workspacePath, path);
      if (selectedPath === path || selectedPath.startsWith(`${path}/`)) {
        setSelectedPath('');
        setFilePayload(null);
        setEditorValue('');
        setSavedEditorValue('');
      }
      setDirectoryPayloads((current) => {
        const next = { ...current };
        delete next[path];
        Object.keys(next).forEach((key) => {
          if (key.startsWith(`${path}/`)) {
            delete next[key];
          }
        });
        return next;
      });
      setExpandedPaths((current) => {
        const next = new Set(current);
        next.delete(path);
        Array.from(next).forEach((item) => {
          if (item.startsWith(`${path}/`)) {
            next.delete(item);
          }
        });
        return next;
      });
      const parentDirectory = path.split('/').slice(0, -1).join('/') || '.';
      await refreshDirectory(parentDirectory);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
    } finally {
      setSaving(false);
    }
  }

  async function saveSelectedFile() {
    if (!workspacePath || !selectedPath || !canEdit || saving) {
      return false;
    }
    setSaving(true);
    setError('');
    try {
      const payload = await saveProjectFile(workspacePath, selectedPath, editorValue);
      setFilePayload(payload);
      const nextEditorValue = payload.preview || '';
      setEditorValue(nextEditorValue);
      setSavedEditorValue(nextEditorValue);
      const parentDirectory = selectedPath.split('/').slice(0, -1).join('/') || '.';
      void refreshDirectory(parentDirectory).catch((caught) => {
        setError(caught instanceof Error ? caught.message : String(caught));
      });
      return true;
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
      return false;
    } finally {
      setSaving(false);
    }
  }

  async function saveAndCompleteFileAction() {
    if (!pendingFileAction) {
      return;
    }
    const action = pendingFileAction;
    if (await saveSelectedFile()) {
      setPendingFileAction(null);
      completeFileAction(action);
    }
  }

  function discardAndCompleteFileAction() {
    if (!pendingFileAction) {
      return;
    }
    const action = pendingFileAction;
    setPendingFileAction(null);
    completeFileAction(action);
  }

  return (
    <div className="team-files-layout">
      <aside className="team-file-tree">
        <div className="team-file-tools">
          <input
            className="team-file-search"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder="搜索当前目录..."
            aria-label="搜索当前目录"
          />
          <div className="team-file-create-actions">
            <button type="button" onClick={() => {
              setCreateDirectoryPath('.');
              setCreateKind('file');
            }} disabled={saving}>新建文件</button>
            <button type="button" onClick={() => {
              setCreateDirectoryPath('.');
              setCreateKind('directory');
            }} disabled={saving}>新建文件夹</button>
          </div>
        </div>
        {treeRows.map(({ entry, depth, expanded, loading: directoryLoading }) => (
          <div className="team-file-row-shell" key={entry.path}>
            <button
              ref={entry.path === selectedPath ? selectedFileRowRef : undefined}
              className={entry.path === selectedPath ? 'team-file-row active' : 'team-file-row'}
              style={{ '--tree-depth': depth } as TreeRowStyle}
              type="button"
              onClick={() => openEntry(entry)}
            >
              <span className="team-file-disclosure" aria-hidden="true">{entry.type === 'directory' ? (expanded ? '▾' : '▸') : ''}</span>
              <span className={`team-file-icon ${projectFileIconKind(entry)}`} aria-hidden="true" />
              <strong>{entry.name}</strong>
              <em>{directoryLoading ? '读取中' : formatFileSize(entry.size)}</em>
            </button>
            <button
              className="team-file-menu-trigger"
              type="button"
              onClick={() => setOpenMenuPath(openMenuPath === entry.path ? '' : entry.path)}
              disabled={saving}
              aria-haspopup="menu"
              aria-expanded={openMenuPath === entry.path}
              aria-label={`${entry.name} 更多操作`}
            >
              ⋯
            </button>
            {openMenuPath === entry.path && (
              <div className="team-file-row-menu" role="menu">
                {entry.type === 'directory' && (
                  <>
                    <button type="button" role="menuitem" onClick={() => {
                      setCreateDirectoryPath(entry.path);
                      setCreateKind('file');
                      setOpenMenuPath('');
                    }}>在此新建文件</button>
                    <button type="button" role="menuitem" onClick={() => {
                      setCreateDirectoryPath(entry.path);
                      setCreateKind('directory');
                      setOpenMenuPath('');
                    }}>在此新建文件夹</button>
                  </>
                )}
                <button type="button" role="menuitem" onClick={() => copyPath(entry.path)}>复制路径</button>
                <button type="button" role="menuitem" onClick={() => requestDeleteEntry(entry.path, entry.type)}>删除</button>
              </div>
            )}
          </div>
        ))}
        {loading && <div className="team-empty-state">正在读取项目文件...</div>}
        {!loading && !error && entries.length === 0 && <div className="team-empty-state">这个目录为空。</div>}
        {!loading && !error && entries.length > 0 && treeRows.length === 0 && <div className="team-empty-state">没有匹配的文件。</div>}
      </aside>
      <section className="team-file-preview">
        <header className="team-file-preview-header">
          <div className="team-file-preview-title">
            <strong>{referencePayload?.path || (referenceLoading ? referenceTargetPath : '') || filePayload?.path || projectNameFromPath(workspacePath)}</strong>
            <span>{referencePayload
              ? `第 ${referencePayload.requestedLine} 行 · 显示 ${referencePayload.startLine}-${referencePayload.endLine} / 共 ${referencePayload.totalLines} 行`
              : referenceLoading
                ? '正在定位代码引用...'
                : filePayload?.binary
                  ? '二进制文件'
                  : filePayload?.truncated
                    ? '文件过大，只能预览'
                    : dirty
                      ? '有未保存修改'
                      : workspacePath || '未选择项目'}</span>
          </div>
          {selectedPath && referenceTargetPath ? (
            <div className="team-file-preview-actions">
              <button type="button" onClick={openReferencedFilePreview} disabled={referenceLoading}>完整文件</button>
              <button type="button" onClick={() => requestFileAction({ kind: 'close' })} disabled={referenceLoading}>关闭</button>
            </div>
          ) : selectedPath && (
            <div className="team-file-preview-actions">
              <button type="button" onClick={saveSelectedFile} disabled={!canEdit || !dirty || saving}>
                {saving ? '保存中' : '保存'}
              </button>
              <button type="button" onClick={() => requestFileAction({ kind: 'close' })} disabled={saving}>关闭</button>
              <button type="button" onClick={() => requestDeleteEntry(selectedPath, 'file')} disabled={saving}>删除</button>
            </div>
          )}
        </header>
        {referenceLoading ? (
          <div className="team-file-reference-loading">正在读取引用附近的代码...</div>
        ) : referencePayload ? (
          <div className="team-file-reference-preview" role="region" aria-label={`${referencePayload.path} 第 ${referencePayload.requestedLine} 行附近代码`}>
            {referencePayload.lines.map((line) => {
              const highlighted = line.number === referencePayload.requestedLine;
              return (
                <div
                  className={`team-file-reference-line${highlighted ? ' highlighted' : ''}`}
                  key={line.number}
                  ref={highlighted ? highlightedReferenceLineRef : undefined}
                >
                  <span aria-hidden="true">{line.number}</span>
                  <code>{line.text || '\u00a0'}</code>
                </div>
              );
            })}
          </div>
        ) : canEdit ? (
          <textarea
            className="team-file-editor"
            value={editorValue}
            onChange={(event) => setEditorValue(event.target.value)}
            spellCheck={false}
            aria-label="编辑文件内容"
          />
        ) : (
          <pre>{filePayload?.binary ? '无法预览二进制文件。' : filePayload?.truncated ? filePayload.preview || '文件过大，无法编辑。' : '选择左侧文件后在这里预览内容。'}</pre>
        )}
      </section>
      {createKind && (
        <div className="team-file-dialog-backdrop" role="presentation">
          <form className="team-file-dialog" onSubmit={submitCreate}>
            <strong>{createKind === 'file' ? '新建文件' : '新建文件夹'}</strong>
            <span>创建位置：{createDirectoryPath === '.' ? projectNameFromPath(workspacePath) : createDirectoryPath}</span>
            <input
              autoFocus
              value={createName}
              onChange={(event) => setCreateName(event.target.value)}
              placeholder={createKind === 'file' ? '输入文件名...' : '输入文件夹名...'}
              aria-label={createKind === 'file' ? '文件名' : '文件夹名'}
            />
            <div>
              <button type="button" onClick={() => {
        setCreateKind(null);
        setCreateName('');
      }}>取消</button>
              <button type="button" onClick={() => submitCreate()} disabled={saving || !createName.trim()}>{saving ? '创建中' : '创建'}</button>
            </div>
          </form>
        </div>
      )}
      {pendingFileAction && (
        <div className="team-file-dialog-backdrop" role="presentation">
          <div className="team-file-dialog team-file-unsaved-dialog" role="dialog" aria-modal="true" aria-labelledby="team-file-unsaved-title" aria-describedby="team-file-unsaved-description">
            <strong id="team-file-unsaved-title">保存对这个文件的修改？</strong>
            <p id="team-file-unsaved-description">
              {filePayload?.path || selectedPath} 的修改尚未保存。不保存的话，这些修改会丢失。
            </p>
            <div>
              <button className="team-file-discard-button" type="button" onClick={discardAndCompleteFileAction} disabled={saving}>
                不保存并{pendingFileAction.kind === 'close' ? '关闭' : '打开'}
              </button>
              <button type="button" onClick={() => setPendingFileAction(null)} disabled={saving} autoFocus>取消</button>
              <button className="team-file-save-button" type="button" onClick={saveAndCompleteFileAction} disabled={saving}>
                {saving ? '保存中' : `保存并${pendingFileAction.kind === 'close' ? '关闭' : '打开'}`}
              </button>
            </div>
          </div>
        </div>
      )}
      {pendingDelete && (
        <div className="team-file-dialog-backdrop" role="presentation">
          <div className="team-file-dialog team-file-delete-dialog" role="dialog" aria-modal="true" aria-labelledby="team-file-delete-title">
            <strong id="team-file-delete-title">确认删除</strong>
            <p>
              确定删除{pendingDelete.type === 'directory' ? '文件夹' : '文件'} {pendingDelete.path}？
              {(selectedPath === pendingDelete.path || selectedPath.startsWith(`${pendingDelete.path}/`)) && dirty
                ? ' 当前文件还有未保存的修改，删除后无法恢复。'
                : ''}
            </p>
            <div>
              <button type="button" onClick={() => setPendingDelete(null)} disabled={saving}>取消</button>
              <button type="button" onClick={confirmDeleteEntry} disabled={saving}>{saving ? '删除中' : '删除'}</button>
            </div>
          </div>
        </div>
      )}
      {error && (
        <div className="team-file-dialog-backdrop" role="presentation">
          <div className="team-file-dialog team-file-error-dialog" role="alertdialog" aria-modal="true" aria-labelledby="team-file-error-title">
            <strong id="team-file-error-title">操作失败</strong>
            <p>{error}</p>
            <div>
              <button type="button" onClick={() => setError('')}>知道了</button>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

function terminalPromptPath(workspacePath: string, cwd: string) {
  const projectName = projectNameFromPath(workspacePath);
  return cwd === '.' || !cwd ? projectName : `${projectName}/${cwd}`;
}

function TerminalTab({ workspacePath }: { workspacePath: string }) {
  const [cwd, setCWD] = useState('.');
  const [command, setCommand] = useState('');
  const [entries, setEntries] = useState<TerminalEntry[]>([]);
  const [running, setRunning] = useState(false);
  const inputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    setCWD('.');
    setCommand('');
    setEntries([]);
    setRunning(false);
  }, [workspacePath]);

  function focusInputSoon() {
    window.setTimeout(() => inputRef.current?.focus(), 0);
  }

  async function submitCommand(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const trimmed = command.trim();
    if (!workspacePath || !trimmed || running) {
      return;
    }
    const id = `${Date.now()}-${entries.length}`;
    const startedCWD = cwd;
    setEntries((current) => [
      ...current,
      { id, command: trimmed, cwd: startedCWD, output: '', exitCode: 0, status: 'running' },
    ]);
    setCommand('');
    setRunning(true);
    focusInputSoon();
    try {
      const result: ProjectTerminalRunPayload = await runProjectTerminalCommandStream(workspacePath, startedCWD, trimmed, (chunk) => {
        setEntries((current) => current.map((entry) => entry.id === id
          ? { ...entry, output: `${entry.output}${chunk}` }
          : entry));
      });
      setCWD(result.cwd || '.');
      setEntries((current) => current.map((entry) => entry.id === id
        ? { ...entry, output: result.output || '', exitCode: result.exitCode, status: 'done' }
        : entry));
    } catch (caught) {
      setEntries((current) => current.map((entry) => entry.id === id
        ? { ...entry, output: caught instanceof Error ? caught.message : String(caught), exitCode: 1, status: 'error' }
        : entry));
    } finally {
      setRunning(false);
      focusInputSoon();
    }
  }

  return (
    <section className="team-terminal-panel">
      <header className="team-terminal-header">
        <strong>终端</strong>
        <span>{workspacePath ? `pwd: ${cwd === '.' ? workspacePath : `${workspacePath}/${cwd}`}` : '未选择工作目录'}</span>
      </header>
      <div className="team-terminal-output" aria-label="终端输出">
        {entries.length === 0 && (
          <div className="team-terminal-empty">默认工作目录为当前项目。输入命令后按 Enter 执行。</div>
        )}
        {entries.map((entry) => (
          <article className="team-terminal-entry" key={entry.id}>
            <div className="team-terminal-command">
              <span>{terminalPromptPath(workspacePath, entry.cwd)} $</span>
              <strong>{entry.command}</strong>
            </div>
            <pre className={entry.exitCode === 0 ? '' : 'error'}>
              {entry.output || (entry.status === 'running' ? '运行中...' : '(无输出)')}
            </pre>
          </article>
        ))}
      </div>
      <form className="team-terminal-input" onSubmit={submitCommand}>
        <span>{terminalPromptPath(workspacePath, cwd)} $</span>
        <input
          ref={inputRef}
          value={command}
          disabled={!workspacePath}
          onChange={(event) => setCommand(event.target.value)}
          placeholder={workspacePath ? '输入命令...' : '先选择项目'}
          aria-label="终端命令"
        />
        <button type="submit" disabled={!workspacePath || running || !command.trim()}>{running ? '执行中' : '执行'}</button>
      </form>
    </section>
  );
}

export function TeamContextPanel({
  conversation,
  items,
  runningRunByAgent,
  selectedAgentId,
  pendingPermissionCount,
  workspacePath,
  decorationTheme,
  activeTab,
  fileReference,
  showHeader = true,
  onCreateEmployee,
  onOpenApprovalCenter,
}: TeamContextPanelProps) {
  const [projectStatus, setProjectStatus] = useState<ProjectStatus | null>(null);
  const [projectStatusLoading, setProjectStatusLoading] = useState(false);
  const [projectStatusUnavailable, setProjectStatusUnavailable] = useState(false);
  const teamName = conversation?.team?.name?.trim() || conversation?.team?.teamTemplateId || '当前团队';
  const projectName = projectNameFromPath(conversation?.workspacePath || workspacePath);

  useEffect(() => {
    if (!conversation?.workspacePath) {
      setProjectStatus(null);
      setProjectStatusLoading(false);
      setProjectStatusUnavailable(false);
      return;
    }
    setProjectStatus(null);
    setProjectStatusLoading(true);
    setProjectStatusUnavailable(false);
    let cancelled = false;
    loadProjectStatus(conversation.workspacePath)
      .then((status) => {
        if (cancelled) return;
        setProjectStatus(status);
        setProjectStatusLoading(false);
        setProjectStatusUnavailable(false);
      })
      .catch(() => {
        if (cancelled) return;
        setProjectStatus(null);
        setProjectStatusLoading(false);
        setProjectStatusUnavailable(true);
      });
    return () => {
      cancelled = true;
    };
  }, [conversation?.workspacePath]);

  return (
    <section className={`team-context-panel ${showHeader ? '' : 'without-header'}`} data-decoration-theme={decorationTheme} aria-label={`${teamName}团队工作区`}>
      {showHeader && <header className="team-context-header">
          <img src="/assets/ui-icons/pixel-office-actions/project-management.png" alt="" aria-hidden="true" />
          <div>
            <strong>{teamName}</strong>
            <span>{projectName}</span>
          </div>
        </header>}
      <div className={`team-context-content ${activeTab}`}>
        {activeTab === 'overview' && (
          <TeamContextOverview
            conversation={conversation}
            items={items}
            runningRunByAgent={runningRunByAgent}
            selectedAgentId={selectedAgentId}
            pendingPermissionCount={pendingPermissionCount}
            projectStatus={projectStatus}
            onCreateEmployee={onCreateEmployee}
            onOpenApprovalCenter={onOpenApprovalCenter}
          />
        )}
        {activeTab === 'overview' && projectStatusUnavailable && (
          <div className="team-context-status-notice">暂时无法读取项目状态，成员运行情况仍可正常查看。</div>
        )}
        {activeTab === 'changes' && (
          <ChangesTab
            conversation={conversation}
            items={items}
            projectStatus={projectStatus}
            projectStatusLoading={projectStatusLoading}
            projectStatusUnavailable={projectStatusUnavailable}
            onProjectStatusChange={(status) => {
              setProjectStatus(status);
              setProjectStatusLoading(false);
              setProjectStatusUnavailable(false);
            }}
          />
        )}
        {activeTab === 'files' && <FilesTab conversationId={conversation?.id || ''} fileReference={fileReference} workspacePath={workspacePath} />}
        {activeTab === 'terminal' && <TerminalTab workspacePath={workspacePath} />}
      </div>
    </section>
  );
}

export function TeamHome({
  conversation,
  items,
  runningRunByAgent,
  selectedAgentId,
  contextUsage,
  agentContextUsage,
  pendingPermissionCount,
  workspacePath,
  activeTab,
  fileReference,
  decorationTheme,
  onActiveTabChange,
  onEnterOffice,
  onCreateEmployee,
  onOpenApprovalCenter,
}: Props) {
  const [projectStatus, setProjectStatus] = useState<ProjectStatus | null>(null);
  const [projectStatusLoading, setProjectStatusLoading] = useState(false);
  const [projectStatusError, setProjectStatusError] = useState('');
  const teamName = conversation?.team?.name?.trim() || conversation?.team?.teamTemplateId || '暂无团队';
  const subtitle = conversation
    ? `项目：${projectNameFromPath(conversation.workspacePath)} · ${conversation.workspacePath || '未设置路径'}`
    : '创建团队后开始协作';

  useEffect(() => {
    if (!conversation?.workspacePath) {
      setProjectStatus(null);
      setProjectStatusLoading(false);
      setProjectStatusError('');
      return;
    }
    setProjectStatus(null);
    setProjectStatusLoading(true);
    setProjectStatusError('');
    let cancelled = false;
    loadProjectStatus(conversation.workspacePath)
      .then((status) => {
        if (cancelled) return;
        setProjectStatus(status);
        setProjectStatusLoading(false);
        setProjectStatusError('');
      })
      .catch((caught) => {
        if (cancelled) return;
        setProjectStatus(null);
        setProjectStatusLoading(false);
        setProjectStatusError(caught instanceof Error ? caught.message : String(caught));
      });
    return () => {
      cancelled = true;
    };
  }, [conversation?.workspacePath]);

  return (
    <main className="team-workspace" data-decoration-theme={decorationTheme}>
      <header className="team-topbar">
        <div className="team-topbar-title">
          <h1>{teamName}</h1>
          <div>{subtitle}</div>
        </div>
        <div className="team-topbar-actions">
          <button className="team-button dark" type="button" onClick={onEnterOffice}>返回办公室</button>
        </div>
      </header>
      <nav className="team-tabs" aria-label="团队主页分类">
        {teamHomeVisibleTabs().map((tab) => (
          <button key={tab.id} className={activeTab === tab.id ? 'active' : ''} type="button" onClick={() => onActiveTabChange(tab.id)}>{tab.label}</button>
        ))}
      </nav>
      <div className={activeTab === 'overview' ? 'team-content team-content-overview' : 'team-content'}>
        {activeTab === 'overview' && (
          <OverviewTab
            conversation={conversation}
            items={items}
            runningRunByAgent={runningRunByAgent}
            selectedAgentId={selectedAgentId}
            contextUsage={contextUsage}
            agentContextUsage={agentContextUsage}
            pendingPermissionCount={pendingPermissionCount}
            projectStatus={projectStatus}
            onCreateEmployee={onCreateEmployee}
            onOpenApprovalCenter={onOpenApprovalCenter}
          />
        )}
        {activeTab === 'overview' && projectStatusError && <div className="team-floating-panel-error">{projectStatusError}</div>}
        {activeTab === 'changes' && (
          <ChangesTab
            conversation={conversation}
            items={items}
            projectStatus={projectStatus}
            projectStatusLoading={projectStatusLoading}
            projectStatusUnavailable={Boolean(projectStatusError)}
            onProjectStatusChange={(status) => {
              setProjectStatus(status);
              setProjectStatusLoading(false);
              setProjectStatusError('');
            }}
          />
        )}
        {activeTab === 'terminal' && <TerminalTab workspacePath={workspacePath} />}
        {activeTab === 'files' && <FilesTab conversationId={conversation?.id || ''} fileReference={fileReference} workspacePath={workspacePath} />}
        {activeTab === 'positions' && <PositionsTab conversation={conversation} />}
      </div>
    </main>
  );
}
