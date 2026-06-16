import { useEffect, useMemo, useRef, useState, type CSSProperties, type FormEvent } from 'react';
import { createProjectFile, deleteProjectFile, loadProjectFiles, loadProjectStatus, runProjectTerminalCommandStream, saveProjectFile } from '../api/client';
import { ChatTimeline } from './ChatTimeline';
import { Composer, type ContextUsage } from './Composer';
import { composerDraftKey } from '../utils/composerDrafts';
import { projectFileIconKind, projectFileTreeRows, teamAgentAvatarSrc, teamReviewFileItems } from './TeamHome.helpers';
import type { Conversation, ConversationAgent, ImageAttachment, MessageNoticeSummary, PendingPermission, ProjectFileEntry, ProjectFilesPayload, ProjectStatus, ProjectTerminalRunPayload, TimelineItem, ToolPermissionMode } from '../types/events';

export type TeamHomeTab = 'overview' | 'chat' | 'changes' | 'terminal' | 'files';
type TeamEmployeeDetailTab = 'basic' | 'capability' | 'memory';
type TeamChatDetailTab = 'basic' | 'chat' | 'capability' | 'memory';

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
  pendingPermissions: PendingPermission[];
  messageNoticeSummary?: MessageNoticeSummary | null;
  toolPermissionMode: ToolPermissionMode;
  activeAgentRunning: boolean;
  workspacePath: string;
  scrollToBottomKey: number;
  activeTab: TeamHomeTab;
  decorationTheme: string;
  onActiveTabChange: (tab: TeamHomeTab) => void;
  onSelectAgent: (agentId: string) => void;
  onOpenEmployeeDetailTab: (tab: TeamEmployeeDetailTab) => void;
  onEnterOffice: () => void;
  onToolPermissionModeChange: (mode: ToolPermissionMode) => void;
  onApprovePermission: (permissionId: string) => void;
  onRejectPermission: (permissionId: string) => void;
  onCancel: () => void;
  onSubmit: (text: string, attachments: ImageAttachment[]) => Promise<void>;
};

const GROUP_CHAT_ID = 'group';

function NoticeBadge({ count }: { count: number }) {
  if (count <= 0) {
    return null;
  }
  return <span className="notice-badge" aria-label={`${count} 条未读`}>{count > 99 ? '99+' : count}</span>;
}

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

function AgentAvatar({ agent, officeIndex }: { agent: ConversationAgent; officeIndex: number }) {
  const src = teamAgentAvatarSrc(agent, officeIndex);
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
          <div className="team-metric"><strong>{runningCount}</strong><span>运行中的员工</span></div>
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
          <strong>员工运行状态</strong>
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
  messageNoticeSummary,
  contextUsage,
  onSelectAgent,
  onOpenEmployeeDetailTab,
  onToolPermissionModeChange,
  onApprovePermission,
  onRejectPermission,
  onCancel,
  onSubmit,
}: Pick<Props, 'conversation' | 'selectedAgentId' | 'scrollToBottomKey' | 'activeAgentRunning' | 'workspacePath' | 'toolPermissionMode' | 'pendingPermissions' | 'messageNoticeSummary' | 'contextUsage' | 'onSelectAgent' | 'onOpenEmployeeDetailTab' | 'onToolPermissionModeChange' | 'onApprovePermission' | 'onRejectPermission' | 'onCancel' | 'onSubmit'> & { visibleItems: TimelineItem[] }) {
  const [detailTab, setDetailTab] = useState<TeamChatDetailTab>('chat');
  const agents = conversation?.participants || [];
  const groupSelected = selectedAgentId === GROUP_CHAT_ID;
  const activeAgent = agents.find((agent) => agent.id === selectedAgentId) || agents[0];
  const canOpenEmployeeDetail = Boolean(activeAgent && !groupSelected);
  const conversationId = conversation?.id || '';
  const groupId = conversation?.groupId || conversation?.teamId || conversation?.team?.templateId || conversationId || '-';
  const teamName = conversation?.team?.name?.trim() || conversation?.team?.templateId || '团队';
  const groupUnread = conversationId ? messageNoticeSummary?.conversationTargetUnread?.[conversationId] || 0 : 0;
  useEffect(() => {
    setDetailTab('chat');
  }, [conversationId, selectedAgentId]);

  function openTeamChatDetail(tab: TeamChatDetailTab) {
    if (groupSelected) {
      setDetailTab(tab);
      return;
    }
    if (tab === 'chat') {
      setDetailTab('chat');
      return;
    }
    onOpenEmployeeDetailTab(tab);
  }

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
          <NoticeBadge count={groupUnread} />
        </button>
        {agents.map((agent, index) => {
          const unread = conversationId ? messageNoticeSummary?.conversationAgentTargetUnread?.[conversationId]?.[agent.id] || 0 : 0;
          return (
            <button
              className={agent.id === selectedAgentId ? 'team-chat-agent active' : 'team-chat-agent'}
              key={agent.id}
              type="button"
              onClick={() => onSelectAgent(agent.id)}
            >
              <AgentAvatar agent={agent} officeIndex={index + 1} />
              <span>
                <strong>{agentLabel(agent)}</strong>
                <em>{agentMeta(agent)}</em>
              </span>
              <NoticeBadge count={unread} />
            </button>
          );
        })}
      </aside>
      <section className="team-chat-main">
        <header className="team-chat-header" aria-label="成员聊天页签">
          <nav className="employee-detail-tabs team-chat-detail-tabs" aria-label="成员详情页签">
            <button type="button" className={groupSelected && detailTab === 'basic' ? 'active' : ''} onClick={() => openTeamChatDetail('basic')} disabled={!groupSelected && !canOpenEmployeeDetail}>基本信息</button>
            <button className={detailTab === 'chat' ? 'active' : ''} type="button" onClick={() => openTeamChatDetail('chat')}>聊天</button>
            <button type="button" className={groupSelected && detailTab === 'capability' ? 'active' : ''} onClick={() => openTeamChatDetail('capability')} disabled={!groupSelected && !canOpenEmployeeDetail}>能力配置</button>
            <button type="button" className={groupSelected && detailTab === 'memory' ? 'active' : ''} onClick={() => openTeamChatDetail('memory')} disabled={!groupSelected && !canOpenEmployeeDetail}>记忆信息</button>
          </nav>
        </header>
        {groupSelected && detailTab === 'basic' && (
          <section className="team-chat-detail-panel" aria-label="群聊基本信息">
            <div className="employee-id-card-copy">
              <strong>群聊</strong>
              <span>{teamName}</span>
              <em>{agents.length} 位成员 / 当前项目</em>
            </div>
            <dl className="employee-basic-grid">
              <div><dt>频道</dt><dd>群聊</dd></div>
              <div><dt>性别</dt><dd>未知</dd></div>
              <div><dt>成员数</dt><dd>{agents.length}</dd></div>
              <div><dt>群ID</dt><dd>{groupId}</dd></div>
              <div><dt>团队</dt><dd>{teamName}</dd></div>
              <div><dt>会话</dt><dd>{conversationId || '-'}</dd></div>
            </dl>
          </section>
        )}
        {groupSelected && detailTab === 'capability' && (
          <section className="team-chat-detail-panel" aria-label="群聊能力配置">
            <section className="employee-capability-summary">
              <article><div><span>能力来源</span><strong>成员聚合</strong></div></article>
              <article><div><span>可响应成员</span><strong>{agents.length}</strong></div></article>
              <article><div><span>模型配置</span><strong>未知</strong></div></article>
              <article><div><span>执行权限</span><strong>按成员</strong></div></article>
            </section>
            <section className="employee-capability-note">
              <strong>群聊能力说明</strong>
              <p>群聊本身不持有模型和工具，具体执行能力取决于被点名或被调度的员工。</p>
            </section>
          </section>
        )}
        {groupSelected && detailTab === 'memory' && (
          <section className="team-chat-detail-panel" aria-label="群聊记忆信息">
            <section className="employee-memory-meta group-memory-meta">
              <strong>目录：group-chat/</strong>
              <span>群聊共识 / 项目纪要 / 决策记录</span>
            </section>
            <div className="group-memory-grid">
              <article className="employee-description-panel">
                <strong>群聊记忆</strong>
                <p>这里展示团队公共讨论沉淀下来的共识，不混用某个员工的私人记忆。</p>
              </article>
              <article className="employee-description-panel">
                <strong>近期共识</strong>
                <p>未知。后续可接入群聊摘要，把任务结论、风险和决策写入团队级记忆。</p>
              </article>
            </div>
          </section>
        )}
        {detailTab === 'chat' && (
          <>
            <ChatTimeline
              agents={agents}
              items={visibleItems}
              selectedAgentId={selectedAgentId}
              scrollToBottomKey={scrollToBottomKey}
            />
            <Composer
              disabled={!conversation}
              running={!groupSelected && activeAgentRunning}
              draftKey={composerDraftKey(conversation?.id, selectedAgentId)}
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
          </>
        )}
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

function ChangesTab({ conversation, items }: { conversation: Conversation | null; items: TimelineItem[] }) {
  const agents = conversation?.participants || [];
  const allFileItems = items.filter((item): item is Extract<TimelineItem, { kind: 'file' }> => item.kind === 'file');
  const fileItems = teamReviewFileItems(items);
  const agentOptions = Array.from(new Set(fileItems.map((item) => item.agentId || '')));
  const [expandedIds, setExpandedIds] = useState<Set<string>>(() => new Set());
  const [agentFilter, setAgentFilter] = useState('all');
  const [kindFilter, setKindFilter] = useState('all');
  const [diffOnly, setDiffOnly] = useState(false);
  const visibleItems = fileItems.filter((item) => {
    const kind = fileChangeKind(item);
    if (agentFilter !== 'all' && (item.agentId || '') !== agentFilter) return false;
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
        <select value={agentFilter} onChange={(event) => setAgentFilter(event.target.value)} aria-label="按员工过滤">
          <option value="all">全部员工</option>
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
          return (
            <article className="team-change-row" key={item.id}>
              <button className={`team-change-kind ${fileChangeClass(kind)}`} type="button" onClick={() => toggle(item.id)}>{kind}</button>
              <button className="team-change-main" type="button" onClick={() => toggle(item.id)}>
                <strong>{item.path}</strong>
                <span>{item.summary}</span>
              </button>
              <div className="team-change-agent">{fileChangeAgentLabel(item.agentId, agents)}</div>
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
        {allFileItems.length === 0 && <div className="team-empty-state">这个团队还没有可审查的文件修改。</div>}
        {allFileItems.length > 0 && visibleItems.length === 0 && <div className="team-empty-state">没有符合当前过滤条件的审查文件。</div>}
      </div>
    </section>
  );
}

function FilesTab({ workspacePath }: { workspacePath: string }) {
  const [selectedPath, setSelectedPath] = useState('');
  const [directoryPayload, setDirectoryPayload] = useState<ProjectFilesPayload | null>(null);
  const [directoryPayloads, setDirectoryPayloads] = useState<Record<string, ProjectFilesPayload>>({});
  const [expandedPaths, setExpandedPaths] = useState<Set<string>>(new Set());
  const [loadingPaths, setLoadingPaths] = useState<Set<string>>(new Set());
  const [createDirectoryPath, setCreateDirectoryPath] = useState('.');
  const [filePayload, setFilePayload] = useState<ProjectFilesPayload | null>(null);
  const [editorValue, setEditorValue] = useState('');
  const [dirty, setDirty] = useState(false);
  const [query, setQuery] = useState('');
  const [createKind, setCreateKind] = useState<'file' | 'directory' | null>(null);
  const [createName, setCreateName] = useState('');
  const [openMenuPath, setOpenMenuPath] = useState('');
  const [pendingDelete, setPendingDelete] = useState<PendingDeleteEntry | null>(null);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    setSelectedPath('');
    setDirectoryPayload(null);
    setDirectoryPayloads({});
    setExpandedPaths(new Set());
    setLoadingPaths(new Set());
    setCreateDirectoryPath('.');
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
    loadProjectFiles(workspacePath, '.')
      .then((payload) => {
        if (cancelled) return;
        setDirectoryPayload(payload);
        setDirectoryPayloads((current) => ({ ...current, [payload.path]: payload }));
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
  }, [workspacePath]);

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
  const treeRows = projectFileTreeRows(entries, directoryPayloads, expandedPaths, loadingPaths, query);
  const canEdit = !!filePayload && filePayload.type === 'file' && !filePayload.binary && !filePayload.truncated;

  function confirmUnsaved() {
    return !dirty || window.confirm('当前文件有未保存修改，确定要离开吗？');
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
    if (!confirmUnsaved()) {
      return;
    }
    setOpenMenuPath('');
    if (entry.type === 'directory') {
      void toggleDirectory(entry);
      return;
    }
    setSelectedPath(entry.path);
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
      return;
    }
    setSaving(true);
    setError('');
    try {
      const payload = await saveProjectFile(workspacePath, selectedPath, editorValue);
      setFilePayload(payload);
      setEditorValue(payload.preview || '');
      setDirty(false);
      const parentDirectory = selectedPath.split('/').slice(0, -1).join('/') || '.';
      await refreshDirectory(parentDirectory);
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

export function TeamHome({
  conversation,
  items,
  runningRunByAgent,
  selectedAgentId,
  contextUsage,
  agentContextUsage,
  pendingPermissions,
  messageNoticeSummary,
  toolPermissionMode,
  activeAgentRunning,
  workspacePath,
  scrollToBottomKey,
  activeTab,
  decorationTheme,
  onActiveTabChange,
  onSelectAgent,
  onOpenEmployeeDetailTab,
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
  const teamName = conversation?.team?.name?.trim() || conversation?.team?.templateId || '暂无团队';
  const conversationUnread = conversation?.id ? messageNoticeSummary?.byConversation?.[conversation.id] || 0 : 0;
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
        <button className={activeTab === 'overview' ? 'active' : ''} type="button" onClick={() => onActiveTabChange('overview')}>概览</button>
        <button className={activeTab === 'chat' ? 'active' : ''} type="button" onClick={() => onActiveTabChange('chat')}>聊天<NoticeBadge count={conversationUnread} /></button>
        <button className={activeTab === 'changes' ? 'active' : ''} type="button" onClick={() => onActiveTabChange('changes')}>审查</button>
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
            messageNoticeSummary={messageNoticeSummary}
            contextUsage={composerContextUsage}
            onSelectAgent={onSelectAgent}
            onOpenEmployeeDetailTab={onOpenEmployeeDetailTab}
            onToolPermissionModeChange={onToolPermissionModeChange}
            onApprovePermission={onApprovePermission}
            onRejectPermission={onRejectPermission}
            onCancel={onCancel}
            onSubmit={onSubmit}
          />
        )}
        {activeTab === 'changes' && <ChangesTab conversation={conversation} items={items} />}
        {activeTab === 'terminal' && <TerminalTab workspacePath={workspacePath} />}
        {activeTab === 'files' && <FilesTab workspacePath={workspacePath} />}
      </div>
    </main>
  );
}
