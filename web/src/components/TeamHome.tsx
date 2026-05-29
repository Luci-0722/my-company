import { useEffect, useMemo, useState, type FormEvent } from 'react';
import { createProjectFile, deleteProjectFile, listEmployees, loadProjectFiles, loadProjectStatus, runProjectTerminalCommand, saveProjectFile } from '../api/client';
import { ChatTimeline } from './ChatTimeline';
import { Composer, type ContextUsage } from './Composer';
import { agentOfficeAppearance } from '../utils/officeAppearance';
import type { Conversation, ConversationAgent, Employee, ImageAttachment, PendingPermission, ProjectFileEntry, ProjectFilesPayload, ProjectStatus, ProjectTerminalRunPayload, TimelineItem, ToolPermissionMode } from '../types/events';

export type TeamHomeTab = 'overview' | 'employees' | 'chat' | 'changes' | 'terminal' | 'files';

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

type Props = {
  conversation: Conversation | null;
  items: TimelineItem[];
  runningRunByAgent: Record<string, string>;
  selectedAgentId: string;
  contextUsage: ContextUsage | null;
  agentContextUsage: Record<string, ContextUsage>;
  pendingPermissions: PendingPermission[];
  toolPermissionMode: ToolPermissionMode;
  activeAgentRunning: boolean;
  workspacePath: string;
  scrollToBottomKey: number;
  activeTab: TeamHomeTab;
  onActiveTabChange: (tab: TeamHomeTab) => void;
  onSelectAgent: (agentId: string) => void;
  onEnterOffice: () => void;
  onToolPermissionModeChange: (mode: ToolPermissionMode) => void;
  onApprovePermission: (permissionId: string) => void;
  onRejectPermission: (permissionId: string) => void;
  onCancel: () => void;
  onSubmit: (text: string, attachments: ImageAttachment[]) => Promise<void>;
};

const GROUP_CHAT_ID = 'group';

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
  return agent.type?.trim() || 'agent';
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

function employeeRoleLabel(role: string) {
  switch (role) {
    case 'chairman':
      return '董事长';
    case 'executive_assistant':
      return '董事长助理';
    case 'team_leader':
      return '团队负责人';
    case 'employee':
      return '普通员工';
    default:
      return role || '-';
  }
}

function employeeStatusLabel(status: string) {
  return status === 'active' ? '在职' : status || '-';
}

function fileChangeKind(item: Extract<TimelineItem, { kind: 'file' }>) {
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

function diffLineClass(line: string) {
  if (line.startsWith('+') && !line.startsWith('+++')) return 'diff-add';
  if (line.startsWith('-') && !line.startsWith('---')) return 'diff-del';
  if (line.startsWith('@@')) return 'diff-hunk';
  if (line.startsWith('diff --git') || line.startsWith('index ') || line.startsWith('---') || line.startsWith('+++')) return 'diff-meta';
  return 'diff-context';
}

function EmployeesTab() {
  const [employees, setEmployees] = useState<Employee[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [query, setQuery] = useState('');
  const [refreshKey, setRefreshKey] = useState(0);

  useEffect(() => {
    let cancelled = false;
    setLoading(true);
    setError('');
    listEmployees()
      .then((items) => {
        if (cancelled) return;
        setEmployees(items || []);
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
  }, [refreshKey]);

  const visibleEmployees = employees.filter((employee) => {
    const needle = query.trim().toLowerCase();
    if (!needle) return true;
    return [
      employee.name,
      employee.id,
      employee.title,
      employee.role,
      employee.teamName,
      employee.status,
    ].some((value) => value?.toLowerCase().includes(needle));
  });

  return (
    <section className="team-panel team-employees-panel">
      <div className="team-panel-header">
        <strong>员工管理</strong>
        <span>{employees.length} 名员工</span>
      </div>
      <div className="team-employee-toolbar">
        <input
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          placeholder="搜索姓名、工号、岗位或团队"
          aria-label="搜索员工"
        />
        <button type="button" onClick={() => setRefreshKey((value) => value + 1)} disabled={loading}>
          {loading ? '刷新中' : '刷新'}
        </button>
      </div>
      <div className="team-employee-table-wrap">
        <table className="team-employee-table">
          <thead>
            <tr>
              <th>姓名</th>
              <th>工号</th>
              <th>岗位</th>
              <th>Role</th>
              <th>团队</th>
              <th>状态</th>
            </tr>
          </thead>
          <tbody>
            {visibleEmployees.map((employee) => (
              <tr key={employee.id}>
                <td>
                  <strong>{employee.name || '-'}</strong>
                  <span>{employee.description || employee.participantId}</span>
                </td>
                <td><code>{employee.id}</code></td>
                <td>{employee.title || employee.agentType || '-'}</td>
                <td>{employeeRoleLabel(employee.role)}</td>
                <td>
                  <strong>{employee.teamName || '-'}</strong>
                  <span>{employee.teamId || '-'}</span>
                </td>
                <td><span className={`team-employee-status ${employee.status === 'active' ? 'active' : ''}`}>{employeeStatusLabel(employee.status)}</span></td>
              </tr>
            ))}
          </tbody>
        </table>
        {loading && <div className="team-empty-state">正在读取员工目录...</div>}
        {!loading && error && <div className="team-empty-state">读取员工目录失败：{error}</div>}
        {!loading && !error && employees.length === 0 && <div className="team-empty-state">公司员工目录还没有员工。</div>}
        {!loading && !error && employees.length > 0 && visibleEmployees.length === 0 && <div className="team-empty-state">没有符合条件的员工。</div>}
      </div>
    </section>
  );
}

function AgentAvatar({ agent, officeIndex }: { agent: ConversationAgent; officeIndex: number }) {
  const src = `/assets/office-sprites/character-${agentOfficeAppearance(agent, officeIndex)}-walking.png`;
  return <img alt="" className="team-agent-avatar" src={src} />;
}

function GroupChatIcon() {
  return (
    <span className="team-group-avatar" aria-hidden="true">
      <span className="team-group-avatar-board" />
      <span className="team-group-avatar-head one" />
      <span className="team-group-avatar-head two" />
      <span className="team-group-avatar-head three" />
    </span>
  );
}

function OverviewTab({
  conversation,
  items,
  runningRunByAgent,
  selectedAgentId,
  contextUsage,
  agentContextUsage,
  pendingPermissions,
  projectStatus,
}: Pick<Props, 'conversation' | 'items' | 'runningRunByAgent' | 'selectedAgentId' | 'contextUsage' | 'agentContextUsage' | 'pendingPermissions'> & { projectStatus: ProjectStatus | null }) {
  const agents = conversation?.participants || [];
  const fileChanges = items.filter((item): item is Extract<TimelineItem, { kind: 'file' }> => item.kind === 'file');
  const runningCount = Object.keys(runningRunByAgent).length;
  const tokenText = formatTokenCount(totalUsage(contextUsage, agentContextUsage));
  const git = projectStatus?.git;
  const gitAvailable = Boolean(git?.available);

  return (
    <div className="team-overview-grid">
      <section className="team-panel team-status-panel">
        <div className="team-panel-header">
          <strong>项目状态</strong>
        </div>
        <div className="team-metrics">
          <div className="team-metric"><strong>{runningCount}</strong><span>运行中的 agent</span></div>
          <div className="team-metric"><strong>{agents.length}</strong><span>团队成员</span></div>
          <div className="team-metric"><strong>{tokenText}</strong><span>总 token 消耗</span></div>
          <div className="team-metric"><strong>{pendingPermissions.length}</strong><span>待审批权限</span></div>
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
          <strong>Agent 运行状态</strong>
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
                  <span>{agentRole(agent)}</span>
                </div>
                <span className={`team-agent-state ${statusClass(state)}`}>{state}</span>
                <div className="team-agent-task">{latestAgentTask(agent, items)}</div>
                <div className="team-agent-token">{usage ? `${formatTokenCount(usage.input + usage.output)} tokens` : '0 tokens'}</div>
              </article>
            );
          })}
          {agents.length === 0 && <div className="team-empty-state">这个团队还没有员工。</div>}
        </div>
      </section>
    </div>
  );
}

function ChatTab({
  conversation,
  selectedAgentId,
  visibleItems,
  scrollToBottomKey,
  activeAgentRunning,
  workspacePath,
  toolPermissionMode,
  pendingPermissions,
  contextUsage,
  onSelectAgent,
  onToolPermissionModeChange,
  onApprovePermission,
  onRejectPermission,
  onCancel,
  onSubmit,
}: Pick<Props, 'conversation' | 'selectedAgentId' | 'scrollToBottomKey' | 'activeAgentRunning' | 'workspacePath' | 'toolPermissionMode' | 'pendingPermissions' | 'contextUsage' | 'onSelectAgent' | 'onToolPermissionModeChange' | 'onApprovePermission' | 'onRejectPermission' | 'onCancel' | 'onSubmit'> & { visibleItems: TimelineItem[] }) {
  const agents = conversation?.participants || [];
  const groupSelected = selectedAgentId === GROUP_CHAT_ID;
  const activeAgent = agents.find((agent) => agent.id === selectedAgentId) || agents[0];
  return (
    <div className="team-chat-layout">
      <aside className="team-chat-agents" aria-label="员工列表">
        <button
          className={groupSelected ? 'team-chat-agent team-chat-group active' : 'team-chat-agent team-chat-group'}
          type="button"
          onClick={() => onSelectAgent(GROUP_CHAT_ID)}
        >
          <GroupChatIcon />
          <span>
            <strong>群聊</strong>
            <em>{agents.length} 位成员</em>
          </span>
        </button>
        {agents.map((agent, index) => (
          <button
            className={agent.id === selectedAgentId ? 'team-chat-agent active' : 'team-chat-agent'}
            key={agent.id}
            type="button"
            onClick={() => onSelectAgent(agent.id)}
          >
            <AgentAvatar agent={agent} officeIndex={index + 1} />
            <span>
              <strong>{agentLabel(agent)}</strong>
              <em>{agentRole(agent)}</em>
            </span>
          </button>
        ))}
      </aside>
      <section className="team-chat-main">
        <header className="team-chat-header">
          <strong>{groupSelected ? '团队群聊' : activeAgent ? `与 ${agentLabel(activeAgent)} 沟通` : '团队聊天'}</strong>
          <span>{groupSelected ? `${agents.length} 位成员` : activeAgent ? agentRole(activeAgent) : '未选择员工'}</span>
        </header>
        <ChatTimeline
          agents={agents}
          items={visibleItems}
          selectedAgentId={selectedAgentId}
          scrollToBottomKey={scrollToBottomKey}
        />
        <Composer
          disabled={!conversation}
          running={!groupSelected && activeAgentRunning}
          workspacePath={workspacePath}
          toolPermissionMode={toolPermissionMode}
          pendingPermissions={pendingPermissions}
          contextUsage={contextUsage}
          onToolPermissionModeChange={onToolPermissionModeChange}
          onApprovePermission={onApprovePermission}
          onRejectPermission={onRejectPermission}
          onCancel={onCancel}
          onSubmit={onSubmit}
        />
      </section>
    </div>
  );
}

function ChangesTab({ items }: { items: TimelineItem[] }) {
  const fileItems = items.filter((item): item is Extract<TimelineItem, { kind: 'file' }> => item.kind === 'file');
  const agentOptions = Array.from(new Set(fileItems.map((item) => item.agentId || 'agent')));
  const [expandedIds, setExpandedIds] = useState<Set<string>>(() => new Set());
  const [agentFilter, setAgentFilter] = useState('all');
  const [kindFilter, setKindFilter] = useState('all');
  const [diffOnly, setDiffOnly] = useState(false);
  const visibleItems = fileItems.filter((item) => {
    const kind = fileChangeKind(item);
    if (agentFilter !== 'all' && (item.agentId || 'agent') !== agentFilter) return false;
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

  return (
    <section className="team-panel team-changes-panel">
      <div className="team-change-filters">
        <select value={agentFilter} onChange={(event) => setAgentFilter(event.target.value)} aria-label="按 agent 过滤">
          <option value="all">全部 agent</option>
          {agentOptions.map((agentId) => (
            <option key={agentId} value={agentId}>{agentId}</option>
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
          return (
            <article className="team-change-row" key={item.id}>
              <button className={`team-change-kind ${fileChangeClass(kind)}`} type="button" onClick={() => toggle(item.id)}>{kind}</button>
              <button className="team-change-main" type="button" onClick={() => toggle(item.id)}>
                <strong>{item.path}</strong>
                <span>{item.summary}</span>
              </button>
              <div className="team-change-agent">{item.agentId || 'agent'}</div>
              <button className="team-change-open" type="button" onClick={() => toggle(item.id)}>{expanded ? '收起' : '查看 diff'}</button>
              {expanded && (
                <div className="team-change-diff">
                  {(item.diff?.split('\n') || ['暂无 diff 内容']).map((line, index) => (
                    <div className={`diff-row ${diffLineClass(line)}`} role="row" key={`${item.id}-${index}`}>
                      <span className="diff-line-number" role="cell">{index + 1}</span>
                      <code role="cell">{line || ' '}</code>
                    </div>
                  ))}
                </div>
              )}
            </article>
          );
        })}
        {fileItems.length === 0 && <div className="team-empty-state">这个团队还没有文件修改记录。</div>}
        {fileItems.length > 0 && visibleItems.length === 0 && <div className="team-empty-state">没有符合当前过滤条件的文件修改。</div>}
      </div>
    </section>
  );
}

function FilesTab({ workspacePath }: { workspacePath: string }) {
  const [currentPath, setCurrentPath] = useState('.');
  const [selectedPath, setSelectedPath] = useState('');
  const [directoryPayload, setDirectoryPayload] = useState<ProjectFilesPayload | null>(null);
  const [filePayload, setFilePayload] = useState<ProjectFilesPayload | null>(null);
  const [editorValue, setEditorValue] = useState('');
  const [dirty, setDirty] = useState(false);
  const [query, setQuery] = useState('');
  const [createKind, setCreateKind] = useState<'file' | 'directory' | null>(null);
  const [createName, setCreateName] = useState('');
  const [openMenuPath, setOpenMenuPath] = useState('');
  const [pendingDelete, setPendingDelete] = useState<PendingDeleteEntry | null>(null);
  const [refreshKey, setRefreshKey] = useState(0);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    setCurrentPath('.');
    setSelectedPath('');
    setDirectoryPayload(null);
    setFilePayload(null);
    setEditorValue('');
    setDirty(false);
    setCreateKind(null);
    setCreateName('');
    setOpenMenuPath('');
    setPendingDelete(null);
    setError('');
  }, [workspacePath]);

  useEffect(() => {
    if (!workspacePath) {
      return;
    }
    let cancelled = false;
    setLoading(true);
    setError('');
    loadProjectFiles(workspacePath, currentPath)
      .then((payload) => {
        if (cancelled) return;
        setDirectoryPayload(payload);
        if (!selectedPath && payload.entries?.[0]?.type === 'file') {
          setSelectedPath(payload.entries[0].path);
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
  }, [currentPath, refreshKey, selectedPath, workspacePath]);

  useEffect(() => {
    if (!workspacePath || !selectedPath) {
      setFilePayload(null);
      setEditorValue('');
      setDirty(false);
      return;
    }
    let cancelled = false;
    loadProjectFiles(workspacePath, selectedPath)
      .then((payload) => {
        if (cancelled) return;
        setFilePayload(payload);
        setEditorValue(payload.binary ? '' : payload.preview || '');
        setDirty(false);
      })
      .catch((caught) => {
        if (!cancelled) setError(caught instanceof Error ? caught.message : String(caught));
      });
    return () => {
      cancelled = true;
    };
  }, [selectedPath, workspacePath]);

  const entries = directoryPayload?.entries || [];
  const visibleEntries = entries.filter((entry) => {
    const normalized = query.trim().toLowerCase();
    return !normalized || entry.name.toLowerCase().includes(normalized) || entry.path.toLowerCase().includes(normalized);
  });
  const parentPath = currentPath === '.' ? '' : currentPath.split('/').slice(0, -1).join('/') || '.';
  const canEdit = !!filePayload && filePayload.type === 'file' && !filePayload.binary && !filePayload.truncated;

  function confirmUnsaved() {
    return !dirty || window.confirm('当前文件有未保存修改，确定要离开吗？');
  }

  function openEntry(entry: ProjectFileEntry) {
    if (!confirmUnsaved()) {
      return;
    }
    setOpenMenuPath('');
    if (entry.type === 'directory') {
      setCurrentPath(entry.path);
      setSelectedPath('');
      return;
    }
    setSelectedPath(entry.path);
  }

  function openParent() {
    if (!confirmUnsaved()) {
      return;
    }
    setCurrentPath(parentPath);
    setSelectedPath('');
    setOpenMenuPath('');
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
      const nextPath = joinProjectPath(currentPath, name);
      const payload = await createProjectFile(workspacePath, nextPath, createKind);
      setCreateName('');
      setCreateKind(null);
      setRefreshKey((value) => value + 1);
      if (payload.type === 'file') {
        if (confirmUnsaved()) {
          setSelectedPath(payload.path);
        }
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
        setDirty(false);
      }
      setRefreshKey((value) => value + 1);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
    } finally {
      setSaving(false);
    }
  }

  async function saveSelectedFile() {
    if (!workspacePath || !selectedPath || !canEdit || saving) {
      return;
    }
    setSaving(true);
    setError('');
    try {
      const payload = await saveProjectFile(workspacePath, selectedPath, editorValue);
      setFilePayload(payload);
      setEditorValue(payload.preview || '');
      setDirty(false);
      setRefreshKey((value) => value + 1);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
    } finally {
      setSaving(false);
    }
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
            <button type="button" onClick={() => setCreateKind('file')} disabled={saving}>新建文件</button>
            <button type="button" onClick={() => setCreateKind('directory')} disabled={saving}>新建文件夹</button>
          </div>
        </div>
        {currentPath !== '.' && (
          <button className="team-file-row" type="button" onClick={openParent}>
            <span>↰</span>
            <strong>..</strong>
            <em />
          </button>
        )}
        {visibleEntries.map((entry) => (
          <div className="team-file-row-shell" key={entry.path}>
            <button
              className={entry.path === selectedPath ? 'team-file-row active' : 'team-file-row'}
              type="button"
              onClick={() => openEntry(entry)}
            >
              <span>{entry.type === 'directory' ? '▸' : '◆'}</span>
              <strong>{entry.name}</strong>
              <em>{formatFileSize(entry.size)}</em>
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
                <button type="button" role="menuitem" onClick={() => copyPath(entry.path)}>复制路径</button>
                <button type="button" role="menuitem" onClick={() => requestDeleteEntry(entry.path, entry.type)}>删除</button>
              </div>
            )}
          </div>
        ))}
        {loading && <div className="team-empty-state">正在读取项目文件...</div>}
        {!loading && !error && entries.length === 0 && <div className="team-empty-state">这个目录为空。</div>}
        {!loading && !error && entries.length > 0 && visibleEntries.length === 0 && <div className="team-empty-state">没有匹配的文件。</div>}
      </aside>
      <section className="team-file-preview">
        <header className="team-file-preview-header">
          <div>
            <strong>{filePayload?.path || projectNameFromPath(workspacePath)}</strong>
            <span>{filePayload?.binary ? '二进制文件' : filePayload?.truncated ? '文件过大，只能预览' : dirty ? '有未保存修改' : workspacePath || '未选择项目'}</span>
          </div>
          {selectedPath && (
            <div className="team-file-preview-actions">
              <button type="button" onClick={saveSelectedFile} disabled={!canEdit || !dirty || saving}>
                {saving ? '保存中' : '保存'}
              </button>
              <button type="button" onClick={() => requestDeleteEntry(selectedPath, 'file')} disabled={saving}>删除</button>
            </div>
          )}
        </header>
        {canEdit ? (
          <textarea
            className="team-file-editor"
            value={editorValue}
            onChange={(event) => {
              setEditorValue(event.target.value);
              setDirty(true);
            }}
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
            <span>创建位置：{currentPath === '.' ? projectNameFromPath(workspacePath) : currentPath}</span>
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
      {pendingDelete && (
        <div className="team-file-dialog-backdrop" role="presentation">
          <div className="team-file-dialog team-file-delete-dialog" role="dialog" aria-modal="true" aria-labelledby="team-file-delete-title">
            <strong id="team-file-delete-title">确认删除</strong>
            <p>确定删除{pendingDelete.type === 'directory' ? '文件夹' : '文件'} {pendingDelete.path}？</p>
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

  useEffect(() => {
    setCWD('.');
    setCommand('');
    setEntries([]);
    setRunning(false);
  }, [workspacePath]);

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
    try {
      const result: ProjectTerminalRunPayload = await runProjectTerminalCommand(workspacePath, startedCWD, trimmed);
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
              {entry.status === 'running' ? '运行中...' : entry.output || '(无输出)'}
            </pre>
          </article>
        ))}
      </div>
      <form className="team-terminal-input" onSubmit={submitCommand}>
        <span>{terminalPromptPath(workspacePath, cwd)} $</span>
        <input
          value={command}
          disabled={!workspacePath || running}
          onChange={(event) => setCommand(event.target.value)}
          placeholder={workspacePath ? '输入命令...' : '先选择项目'}
          aria-label="终端命令"
        />
        <button type="submit" disabled={!workspacePath || running || !command.trim()}>{running ? '执行中' : '执行'}</button>
      </form>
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
  pendingPermissions,
  toolPermissionMode,
  activeAgentRunning,
  workspacePath,
  scrollToBottomKey,
  activeTab,
  onActiveTabChange,
  onSelectAgent,
  onEnterOffice,
  onToolPermissionModeChange,
  onApprovePermission,
  onRejectPermission,
  onCancel,
  onSubmit,
}: Props) {
  const [projectStatus, setProjectStatus] = useState<ProjectStatus | null>(null);
  const [projectStatusError, setProjectStatusError] = useState('');
  const visibleItems = useMemo(
    () => items.filter((item) => {
      if (selectedAgentId === GROUP_CHAT_ID) {
        return 'agentId' in item && item.agentId === GROUP_CHAT_ID;
      }
      return !('agentId' in item) || !item.agentId || item.agentId === selectedAgentId;
    }),
    [items, selectedAgentId],
  );
  const composerContextUsage = selectedAgentId === GROUP_CHAT_ID
    ? null
    : agentContextUsage[selectedAgentId] ?? ((conversation?.participants?.length || 0) <= 1 ? contextUsage : null);
  const teamName = conversation?.team?.name?.trim() || conversation?.team?.id || '暂无团队';
  const subtitle = conversation
    ? `项目：${projectNameFromPath(conversation.workspacePath)} · ${conversation.workspacePath || '未设置路径'}`
    : '创建团队后开始协作';

  useEffect(() => {
    if (!conversation?.workspacePath) {
      setProjectStatus(null);
      setProjectStatusError('');
      return;
    }
    let cancelled = false;
    loadProjectStatus(conversation.workspacePath)
      .then((status) => {
        if (cancelled) return;
        setProjectStatus(status);
        setProjectStatusError('');
      })
      .catch((caught) => {
        if (cancelled) return;
        setProjectStatus(null);
        setProjectStatusError(caught instanceof Error ? caught.message : String(caught));
      });
    return () => {
      cancelled = true;
    };
  }, [conversation?.workspacePath]);

  return (
    <main className="team-workspace">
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
        <button className={activeTab === 'overview' ? 'active' : ''} type="button" onClick={() => onActiveTabChange('overview')}>概览</button>
        <button className={activeTab === 'employees' ? 'active' : ''} type="button" onClick={() => onActiveTabChange('employees')}>员工</button>
        <button className={activeTab === 'chat' ? 'active' : ''} type="button" onClick={() => onActiveTabChange('chat')}>聊天</button>
        <button className={activeTab === 'changes' ? 'active' : ''} type="button" onClick={() => onActiveTabChange('changes')}>文件修改</button>
        <button className={activeTab === 'terminal' ? 'active' : ''} type="button" onClick={() => onActiveTabChange('terminal')}>终端</button>
        <button className={activeTab === 'files' ? 'active' : ''} type="button" onClick={() => onActiveTabChange('files')}>项目文件</button>
      </nav>
      <div className="team-content">
        {activeTab === 'overview' && (
          <OverviewTab
            conversation={conversation}
            items={items}
            runningRunByAgent={runningRunByAgent}
            selectedAgentId={selectedAgentId}
            contextUsage={contextUsage}
            agentContextUsage={agentContextUsage}
            pendingPermissions={pendingPermissions}
            projectStatus={projectStatus}
          />
        )}
        {activeTab === 'overview' && projectStatusError && <div className="team-floating-panel-error">{projectStatusError}</div>}
        {activeTab === 'employees' && <EmployeesTab />}
        {activeTab === 'chat' && (
          <ChatTab
            conversation={conversation}
            selectedAgentId={selectedAgentId}
            visibleItems={visibleItems}
            scrollToBottomKey={scrollToBottomKey}
            activeAgentRunning={activeAgentRunning}
            workspacePath={workspacePath}
            toolPermissionMode={toolPermissionMode}
            pendingPermissions={pendingPermissions}
            contextUsage={composerContextUsage}
            onSelectAgent={onSelectAgent}
            onToolPermissionModeChange={onToolPermissionModeChange}
            onApprovePermission={onApprovePermission}
            onRejectPermission={onRejectPermission}
            onCancel={onCancel}
            onSubmit={onSubmit}
          />
        )}
        {activeTab === 'changes' && <ChangesTab items={items} />}
        {activeTab === 'terminal' && <TerminalTab workspacePath={workspacePath} />}
        {activeTab === 'files' && <FilesTab workspacePath={workspacePath} />}
      </div>
    </main>
  );
}
