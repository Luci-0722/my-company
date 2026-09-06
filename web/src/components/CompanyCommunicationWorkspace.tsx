import { useEffect, useMemo, useRef, useState, type CSSProperties, type KeyboardEvent as ReactKeyboardEvent, type PointerEvent as ReactPointerEvent, type ReactNode } from 'react';
import { listCompanyActiveRunConversationIDs } from '../api/client';
import type { Conversation, MessageNoticeSummary } from '../types/events';
import { teamAgentAvatarSrc } from './TeamHome.helpers';
import { TimelineFileDetail } from './TimelineActionLine';
import type { TimelineFileChangeSelection } from './TimelineFileSummary';
import {
  COMMUNICATION_PROJECT_TEAM_BATCH_SIZE,
  TEAM_WORKSPACE_TABS,
  communicationAgentUnread,
  communicationMemberStatus,
  communicationProjectGroups,
  communicationProjectName,
  communicationSidebarConversationIDs,
  communicationTeamLeader,
  communicationTeamMembers,
  communicationTeamName,
  communicationTeamUnread,
  communicationTeams,
  communicationVisibleProjectTeams,
  reorderCommunicationProjects,
  reorderCommunicationTeams,
  type TeamWorkspaceTab,
} from './CompanyCommunicationWorkspace.helpers';

const GROUP_CHAT_ID = 'group';
const COLLAPSED_PROJECTS_STORAGE_KEY = 'nocode.companyCommunication.collapsedProjects';
const SIDE_PANEL_WIDTH_STORAGE_KEY = 'nocode.companyCommunication.sidePanelWidths';
const SIDE_PANEL_MAIN_MIN_WIDTH = 360;
const SIDE_PANEL_MAX_STORED_WIDTH = 1200;
const SIDE_PANEL_KEYBOARD_STEP = 24;
const ACTIVE_RUN_REFRESH_INTERVAL_MS = 1600;

type SidePanelView = 'members' | 'changes';
type SidePanelWidths = Record<SidePanelView, number | null>;

const SIDE_PANEL_MIN_WIDTHS: Record<SidePanelView, number> = {
  members: 260,
  changes: 444,
};
const SIDE_PANEL_ARIA_DEFAULT_WIDTHS: Record<SidePanelView, number> = {
  members: 286,
  changes: 560,
};

export type CommunicationFileChangeSelection = TimelineFileChangeSelection & {
  conversationId: string;
};

type CommunicationFileChangeRow = {
  path: string;
  added: number;
  removed: number;
};

function communicationDiffStats(diff?: string) {
  if (!diff) return { added: 0, removed: 0 };
  return diff.split('\n').reduce((stats, line) => {
    if (line.startsWith('+') && !line.startsWith('+++')) stats.added += 1;
    if (line.startsWith('-') && !line.startsWith('---')) stats.removed += 1;
    return stats;
  }, { added: 0, removed: 0 });
}

function emptySidePanelWidths(): SidePanelWidths {
  return { members: null, changes: null };
}

function normalizeSidePanelWidth(view: SidePanelView, value: unknown) {
  if (typeof value !== 'number' || !Number.isFinite(value)) return null;
  return Math.min(SIDE_PANEL_MAX_STORED_WIDTH, Math.max(SIDE_PANEL_MIN_WIDTHS[view], Math.round(value)));
}

function readStoredSidePanelWidths(): SidePanelWidths {
  if (typeof window === 'undefined') return emptySidePanelWidths();
  try {
    const stored = JSON.parse(window.localStorage.getItem(SIDE_PANEL_WIDTH_STORAGE_KEY) || '{}');
    return {
      members: normalizeSidePanelWidth('members', stored?.members),
      changes: normalizeSidePanelWidth('changes', stored?.changes),
    };
  } catch {
    return emptySidePanelWidths();
  }
}

function clampSidePanelWidth(width: number, minWidth: number, maxWidth: number) {
  return Math.min(maxWidth, Math.max(minWidth, Math.round(width)));
}

function communicationFileChangeRows(selection: CommunicationFileChangeSelection | null): CommunicationFileChangeRow[] {
  if (!selection) return [];
  const rows: CommunicationFileChangeRow[] = [];
  const rowsByPath = new Map<string, CommunicationFileChangeRow>();
  for (const file of selection.files) {
    const stats = communicationDiffStats(file.diff);
    const existing = rowsByPath.get(file.path);
    if (existing) {
      existing.added += stats.added;
      existing.removed += stats.removed;
      continue;
    }
    const row = { path: file.path, ...stats };
    rowsByPath.set(file.path, row);
    rows.push(row);
  }
  return rows;
}

function mergedCommunicationFileChange(selection: CommunicationFileChangeSelection | null, path: string) {
  const files = selection?.files.filter((file) => file.path === path) || [];
  const latest = files[files.length - 1];
  if (!latest) return null;
  const summaries = [...new Set(files.map((file) => file.summary.trim()).filter(Boolean))];
  const diffs = files.map((file) => file.diff?.trim()).filter((diff): diff is string => Boolean(diff));
  return {
    ...latest,
    id: `${selection?.summaryId || latest.id}-${path}`,
    summary: summaries.join('；'),
    diff: diffs.join('\n'),
  };
}

type PointerReorderState = {
  kind: 'project' | 'team';
  pointerId: number;
  startX: number;
  startY: number;
  active: boolean;
  projectKey: string;
  conversationId?: string;
  targetKey?: string;
};

type Props = {
  conversations: Conversation[];
  archivedConversations: Conversation[];
  activeConversation: Conversation | null;
  selectedAgentId: string;
  activeTab: TeamWorkspaceTab;
  communicationScope: 'internal' | 'external';
  messageNoticeSummary?: MessageNoticeSummary | null;
  externalUnreadCount?: number;
  runningRunByAgent: Record<string, string>;
  pendingPermissionByAgent: Record<string, number>;
  decorationTheme?: string;
  chatPanel?: ReactNode;
  teamToolPanel?: ReactNode;
  externalPanel?: ReactNode;
  employeeDetailPanel?: ReactNode;
  fileChangeSelection?: CommunicationFileChangeSelection | null;
  onClose: () => void;
  onCreateTeam: () => void;
  onActiveTabChange: (tab: TeamWorkspaceTab) => void;
  onCommunicationScopeChange: (scope: 'internal' | 'external') => void;
  onSelectConversationTarget: (conversationId: string, agentId: string) => void;
  onCreateEmployee: () => void;
  onOpenEmployeeDetail: (agentId: string, tab: 'basic' | 'capability') => void;
  onRenameTeam: (conversationId: string, name: string) => Promise<void>;
  onReorderConversations: (conversationIds: string[]) => Promise<void>;
  onArchiveTeam: (conversationId: string) => void;
  archivingTeamId?: string | null;
  onRestoreTeam: (conversationId: string) => Promise<void>;
  restoringTeamId?: string | null;
  onDeleteTeam: (conversationId: string) => void;
  onTeamOperationError: (error: unknown) => void;
};

function NoticeBadge({ count }: { count: number }) {
  if (count <= 0) return null;
  return <span className="communication-unread-badge" aria-label={`${count} 条未读`}>{count > 99 ? '99+' : count}</span>;
}

function RunningIndicator({ label }: { label: string }) {
  return <span className="communication-running-indicator" role="img" aria-label={label} />;
}

function TeamGroupIcon() {
  return (
    <span className="team-group-avatar communication-group-chat-icon" aria-hidden="true">
      <span className="team-group-avatar-board" />
      <span className="team-group-avatar-head one" />
      <span className="team-group-avatar-head two" />
      <span className="team-group-avatar-head three" />
    </span>
  );
}

function MembersPanelIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 20 20">
      <circle cx="7" cy="6" r="3" />
      <path d="M2.5 16c.3-3 1.8-4.6 4.5-4.6s4.2 1.6 4.5 4.6" />
      <circle cx="14.2" cy="7.2" r="2.2" />
      <path d="M12.7 11.9c2.8-.8 4.5.6 4.8 3.4" />
    </svg>
  );
}

function ChangesPanelIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 20 20">
      <path d="M4 2.5h8l4 4V17.5H4z" />
      <path d="M12 2.5v4h4M7 10h6M7 13h6" />
    </svg>
  );
}

export function CompanyCommunicationWorkspace({
  conversations,
  archivedConversations,
  activeConversation,
  selectedAgentId,
  activeTab,
  communicationScope,
  messageNoticeSummary,
  externalUnreadCount = 0,
  runningRunByAgent,
  pendingPermissionByAgent,
  decorationTheme = 'classic',
  chatPanel,
  teamToolPanel,
  externalPanel,
  employeeDetailPanel,
  fileChangeSelection = null,
  onClose,
  onCreateTeam,
  onActiveTabChange,
  onCommunicationScopeChange,
  onSelectConversationTarget,
  onCreateEmployee,
  onOpenEmployeeDetail,
  onRenameTeam,
  onReorderConversations,
  onArchiveTeam,
  archivingTeamId = null,
  onRestoreTeam,
  restoringTeamId = null,
  onDeleteTeam,
  onTeamOperationError,
}: Props) {
  const [navigationOpen, setNavigationOpen] = useState(false);
  const [archiveViewOpen, setArchiveViewOpen] = useState(false);
  const [memberPanelOpen, setMemberPanelOpen] = useState(() => (
    typeof window === 'undefined' || window.innerWidth > 960
  ));
  const [sidePanelView, setSidePanelView] = useState<SidePanelView>('members');
  const [selectedChangePath, setSelectedChangePath] = useState('');
  const [teamMenuId, setTeamMenuId] = useState<string | null>(null);
  const [memberMenuId, setMemberMenuId] = useState<string | null>(null);
  const [renamingTeamId, setRenamingTeamId] = useState<string | null>(null);
  const [renameDraft, setRenameDraft] = useState('');
  const [renameSaving, setRenameSaving] = useState(false);
  const [reorderSaving, setReorderSaving] = useState(false);
  const [pendingSidebarOrder, setPendingSidebarOrder] = useState<string[] | null>(null);
  const [draggedProjectKey, setDraggedProjectKey] = useState<string | null>(null);
  const [draggedTeam, setDraggedTeam] = useState<{ projectKey: string; conversationId: string } | null>(null);
  const [dropTarget, setDropTarget] = useState<string | null>(null);
  const [collapsedProjectKeys, setCollapsedProjectKeys] = useState<Set<string>>(() => {
    if (typeof window === 'undefined') return new Set();
    try {
      const stored = JSON.parse(window.localStorage.getItem(COLLAPSED_PROJECTS_STORAGE_KEY) || '[]');
      return new Set(Array.isArray(stored) ? stored.filter((key): key is string => typeof key === 'string') : []);
    } catch {
      return new Set();
    }
  });
  const [visibleTeamCountByProject, setVisibleTeamCountByProject] = useState<Record<string, number>>({});
  const [activeRunConversationIDs, setActiveRunConversationIDs] = useState<Set<string>>(() => new Set());
  const [sidePanelWidths, setSidePanelWidths] = useState<SidePanelWidths>(readStoredSidePanelWidths);
  const chatLayoutRef = useRef<HTMLDivElement | null>(null);
  const sidePanelRef = useRef<HTMLElement | null>(null);
  const pointerReorderRef = useRef<PointerReorderState | null>(null);
  const suppressedReorderClickRef = useRef<{
    kind: PointerReorderState['kind'];
    targetKey: string;
    expiresAt: number;
  } | null>(null);
  const orderedConversations = useMemo(() => {
    if (!pendingSidebarOrder) return conversations;
    const order = new Map(pendingSidebarOrder.map((conversationId, index) => [conversationId, index]));
    return conversations.map((conversation) => (
      order.has(conversation.id) ? { ...conversation, sidebarOrder: order.get(conversation.id) } : conversation
    ));
  }, [conversations, pendingSidebarOrder]);
  const teams = useMemo(() => communicationTeams(orderedConversations), [orderedConversations]);
  const projectGroups = useMemo(() => communicationProjectGroups(orderedConversations), [orderedConversations]);
  const runningConversationIDs = useMemo(() => {
    const next = new Set(activeRunConversationIDs);
    conversations.forEach((conversation) => {
      if (conversation.participants.some((member) => Boolean(runningRunByAgent[member.id]))) {
        next.add(conversation.id);
      }
    });
    return next;
  }, [activeRunConversationIDs, conversations, runningRunByAgent]);
  const teamConversation = activeConversation;
  const companyOfficeSelected = teamConversation?.kind === 'company';
  const target = communicationScope === 'external'
    ? 'external'
    : 'team';
  const teamMembers = communicationTeamMembers(teamConversation);
  const leader = communicationTeamLeader(teamConversation);
  const groupSelected = selectedAgentId === GROUP_CHAT_ID;
  const selectedMember = groupSelected ? null : teamMembers.find((member) => member.id === selectedAgentId) || leader;
  const activeFileChangeSelection = fileChangeSelection?.conversationId === teamConversation?.id
    ? fileChangeSelection
    : null;
  const fileChangeRows = useMemo(
    () => communicationFileChangeRows(activeFileChangeSelection),
    [activeFileChangeSelection],
  );
  const resolvedChangePath = fileChangeRows.some((row) => row.path === selectedChangePath)
    ? selectedChangePath
    : activeFileChangeSelection?.selectedPath || fileChangeRows[0]?.path || '';
  const selectedFileChange = useMemo(
    () => mergedCommunicationFileChange(activeFileChangeSelection, resolvedChangePath),
    [activeFileChangeSelection, resolvedChangePath],
  );
  const sidePanelWidth = sidePanelWidths[sidePanelView];
  const sidePanelStyle = memberPanelOpen && sidePanelWidth
    ? { '--communication-side-panel-width': `${sidePanelWidth}px` } as CSSProperties
    : undefined;
  const sidePanelAriaWidth = sidePanelWidth || SIDE_PANEL_ARIA_DEFAULT_WIDTHS[sidePanelView];
  const groupUnread = teamConversation
    ? Math.max(0, messageNoticeSummary?.conversationTargetUnread?.[teamConversation.id] || 0)
    : 0;
  useEffect(() => {
    let cancelled = false;
    const refresh = () => {
      listCompanyActiveRunConversationIDs()
        .then((conversationIDs) => {
          if (!cancelled) setActiveRunConversationIDs(new Set(conversationIDs));
        })
        .catch(() => undefined);
    };
    refresh();
    const timer = window.setInterval(refresh, ACTIVE_RUN_REFRESH_INTERVAL_MS);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
  }, []);

  useEffect(() => {
    try {
      window.localStorage.setItem(COLLAPSED_PROJECTS_STORAGE_KEY, JSON.stringify([...collapsedProjectKeys]));
    } catch {
      // 浏览器禁用本地存储时，当前页面内的折叠状态仍然有效。
    }
  }, [collapsedProjectKeys]);

  useEffect(() => {
    try {
      const storedWidths = Object.fromEntries(
        (Object.entries(sidePanelWidths) as [SidePanelView, number | null][])
          .filter(([, width]) => typeof width === 'number' && width > 0),
      );
      window.localStorage.setItem(SIDE_PANEL_WIDTH_STORAGE_KEY, JSON.stringify(storedWidths));
    } catch {
      // 浏览器禁用本地存储时，当前页面内的侧栏宽度仍然有效。
    }
  }, [sidePanelWidths]);

  useEffect(() => {
    setSidePanelView('members');
    setSelectedChangePath('');
  }, [teamConversation?.id]);

  useEffect(() => {
    if (!activeFileChangeSelection) return;
    setSelectedChangePath(activeFileChangeSelection.selectedPath);
    setSidePanelView('changes');
    setMemberPanelOpen(true);
  }, [activeFileChangeSelection]);

  useEffect(() => {
    if (!teamMenuId) return;
    const closeMenu = (event: PointerEvent) => {
      const target = event.target as HTMLElement | null;
      if (!target?.closest(`[data-team-actions="${teamMenuId}"]`)) setTeamMenuId(null);
    };
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setTeamMenuId(null);
    };
    document.addEventListener('pointerdown', closeMenu);
    document.addEventListener('keydown', closeOnEscape);
    return () => {
      document.removeEventListener('pointerdown', closeMenu);
      document.removeEventListener('keydown', closeOnEscape);
    };
  }, [teamMenuId]);

  useEffect(() => {
    if (!memberMenuId) return;
    const closeMenu = (event: PointerEvent) => {
      const target = event.target as HTMLElement | null;
      if (!target?.closest(`[data-member-actions="${memberMenuId}"]`)) setMemberMenuId(null);
    };
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setMemberMenuId(null);
    };
    document.addEventListener('pointerdown', closeMenu);
    document.addEventListener('keydown', closeOnEscape);
    return () => {
      document.removeEventListener('pointerdown', closeMenu);
      document.removeEventListener('keydown', closeOnEscape);
    };
  }, [memberMenuId]);

  function consumeSuppressedReorderClick(kind: PointerReorderState['kind'], targetKey: string) {
    const suppressedClick = suppressedReorderClickRef.current;
    suppressedReorderClickRef.current = null;
    return suppressedClick?.kind === kind
      && suppressedClick.targetKey === targetKey
      && Date.now() <= suppressedClick.expiresAt;
  }

  function selectTeam(conversation: Conversation) {
    if (consumeSuppressedReorderClick('team', conversation.id)) return;
    const nextLeader = communicationTeamLeader(conversation);
    onCommunicationScopeChange('internal');
    onActiveTabChange('chat');
    onSelectConversationTarget(conversation.id, nextLeader?.id || '');
    setNavigationOpen(false);
    setTeamMenuId(null);
  }

  function selectSidePanel(view: SidePanelView) {
    if (memberPanelOpen && sidePanelView === view) {
      setMemberPanelOpen(false);
      return;
    }
    setSidePanelView(view);
    setMemberPanelOpen(true);
  }

  function sidePanelResizeBounds(view: SidePanelView) {
    const minWidth = SIDE_PANEL_MIN_WIDTHS[view];
    const layoutWidth = chatLayoutRef.current?.getBoundingClientRect().width || 0;
    const maxWidth = layoutWidth > 0
      ? Math.max(minWidth, Math.floor(layoutWidth - SIDE_PANEL_MAIN_MIN_WIDTH))
      : SIDE_PANEL_MAX_STORED_WIDTH;
    return { minWidth, maxWidth: Math.min(SIDE_PANEL_MAX_STORED_WIDTH, maxWidth) };
  }

  function setSidePanelViewWidth(view: SidePanelView, width: number, minWidth: number, maxWidth: number) {
    setSidePanelWidths((current) => ({
      ...current,
      [view]: clampSidePanelWidth(width, minWidth, maxWidth),
    }));
  }

  function resizeSidePanelByKeyboard(event: ReactKeyboardEvent<HTMLDivElement>) {
    if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight' && event.key !== 'Home' && event.key !== 'End') return;
    event.preventDefault();
    const { minWidth, maxWidth } = sidePanelResizeBounds(sidePanelView);
    const currentWidth = sidePanelRef.current?.getBoundingClientRect().width
      || sidePanelWidths[sidePanelView]
      || SIDE_PANEL_ARIA_DEFAULT_WIDTHS[sidePanelView];
    if (event.key === 'Home') {
      setSidePanelViewWidth(sidePanelView, minWidth, minWidth, maxWidth);
      return;
    }
    if (event.key === 'End') {
      setSidePanelViewWidth(sidePanelView, maxWidth, minWidth, maxWidth);
      return;
    }
    const step = event.shiftKey ? SIDE_PANEL_KEYBOARD_STEP * 4 : SIDE_PANEL_KEYBOARD_STEP;
    const delta = event.key === 'ArrowLeft' ? step : -step;
    setSidePanelViewWidth(sidePanelView, currentWidth + delta, minWidth, maxWidth);
  }

  function startSidePanelResize(event: ReactPointerEvent<HTMLDivElement>) {
    if (event.button !== 0 || !memberPanelOpen) return;
    event.preventDefault();
    const view = sidePanelView;
    const { minWidth, maxWidth } = sidePanelResizeBounds(view);
    const startX = event.clientX;
    const startWidth = sidePanelRef.current?.getBoundingClientRect().width
      || sidePanelWidths[view]
      || SIDE_PANEL_ARIA_DEFAULT_WIDTHS[view];
    const previousCursor = document.body.style.cursor;
    const previousUserSelect = document.body.style.userSelect;
    document.body.style.cursor = 'col-resize';
    document.body.style.userSelect = 'none';

    const resize = (pointerEvent: PointerEvent) => {
      if (pointerEvent.pointerId !== event.pointerId) return;
      setSidePanelViewWidth(view, startWidth + startX - pointerEvent.clientX, minWidth, maxWidth);
    };
    const stopResize = (pointerEvent: PointerEvent) => {
      if (pointerEvent.pointerId !== event.pointerId) return;
      document.body.style.cursor = previousCursor;
      document.body.style.userSelect = previousUserSelect;
      window.removeEventListener('pointermove', resize);
      window.removeEventListener('pointerup', stopResize);
      window.removeEventListener('pointercancel', stopResize);
    };
    window.addEventListener('pointermove', resize);
    window.addEventListener('pointerup', stopResize);
    window.addEventListener('pointercancel', stopResize);
  }

  function toggleProjectCollapsed(projectKey: string) {
    if (consumeSuppressedReorderClick('project', projectKey)) return;
    setCollapsedProjectKeys((current) => {
      const next = new Set(current);
      if (next.has(projectKey)) next.delete(projectKey);
      else next.add(projectKey);
      return next;
    });
  }

  function expandProjectTeams(projectKey: string, teamCount: number) {
    setVisibleTeamCountByProject((current) => ({
      ...current,
      [projectKey]: Math.min(
        teamCount,
        (current[projectKey] || COMMUNICATION_PROJECT_TEAM_BATCH_SIZE) + COMMUNICATION_PROJECT_TEAM_BATCH_SIZE,
      ),
    }));
  }

  function collapseProjectTeams(projectKey: string) {
    setVisibleTeamCountByProject((current) => ({
      ...current,
      [projectKey]: COMMUNICATION_PROJECT_TEAM_BATCH_SIZE,
    }));
  }

  function clearDragState() {
    setDraggedProjectKey(null);
    setDraggedTeam(null);
    setDropTarget(null);
  }

  async function saveSidebarOrder(conversationIds: string[]) {
    const current = communicationSidebarConversationIDs(projectGroups);
    if (reorderSaving || conversationIds.join(',') === current.join(',')) {
      clearDragState();
      return;
    }
    setPendingSidebarOrder(conversationIds);
    setReorderSaving(true);
    clearDragState();
    try {
      await onReorderConversations(conversationIds);
    } catch (error) {
      onTeamOperationError(error);
    } finally {
      setPendingSidebarOrder(null);
      setReorderSaving(false);
    }
  }

  function startPointerReorder(
    event: ReactPointerEvent<HTMLElement>,
    kind: PointerReorderState['kind'],
    projectKey: string,
    conversationId?: string,
  ) {
    if (reorderSaving || event.button !== 0) return;
    pointerReorderRef.current = {
      kind,
      pointerId: event.pointerId,
      startX: event.clientX,
      startY: event.clientY,
      active: false,
      projectKey,
      conversationId,
    };
    setTeamMenuId(null);
  }

  function updatePointerReorder(event: ReactPointerEvent<HTMLElement>) {
    const drag = pointerReorderRef.current;
    if (!drag || drag.pointerId !== event.pointerId) return;
    if (!drag.active) {
      if (Math.hypot(event.clientX - drag.startX, event.clientY - drag.startY) < 5) return;
      drag.active = true;
      event.currentTarget.setPointerCapture(event.pointerId);
    }
    event.preventDefault();
    if (drag.kind === 'project') {
      setDraggedProjectKey(drag.projectKey);
      setDraggedTeam(null);
      const target = document.elementFromPoint(event.clientX, event.clientY)?.closest<HTMLElement>('[data-project-sort-key]');
      const targetKey = target?.dataset.projectSortKey || '';
      drag.targetKey = targetKey && target?.dataset.projectSortPinned !== 'true' && targetKey !== drag.projectKey
        ? targetKey
        : undefined;
      setDropTarget(drag.targetKey ? `project:${drag.targetKey}` : null);
      return;
    }
    setDraggedProjectKey(null);
    setDraggedTeam({ projectKey: drag.projectKey, conversationId: drag.conversationId || '' });
    const target = document.elementFromPoint(event.clientX, event.clientY)?.closest<HTMLElement>('[data-team-sort-id]');
    const targetID = target?.dataset.teamSortId || '';
    drag.targetKey = targetID
      && target?.dataset.projectSortKey === drag.projectKey
      && target?.dataset.teamSortPinned !== 'true'
      && targetID !== drag.conversationId
      ? targetID
      : undefined;
    setDropTarget(drag.targetKey ? `team:${drag.targetKey}` : null);
  }

  function finishPointerReorder(event: ReactPointerEvent<HTMLElement>) {
    const drag = pointerReorderRef.current;
    if (!drag || drag.pointerId !== event.pointerId) return;
    pointerReorderRef.current = null;
    if (event.currentTarget.hasPointerCapture(event.pointerId)) {
      event.currentTarget.releasePointerCapture(event.pointerId);
    }
    const draggedTargetKey = drag.kind === 'project' ? drag.projectKey : drag.conversationId;
    if (drag.active && draggedTargetKey) {
      // 拖动结束后浏览器仍可能触发 click，短暂拦截它，避免排序后误展开项目或切换会话。
      suppressedReorderClickRef.current = {
        kind: drag.kind,
        targetKey: draggedTargetKey,
        expiresAt: Date.now() + 400,
      };
    }
    if (!drag.active || !drag.targetKey) {
      clearDragState();
      return;
    }
    if (drag.kind === 'project') {
      saveSidebarOrder(reorderCommunicationProjects(projectGroups, drag.projectKey, drag.targetKey));
      return;
    }
    saveSidebarOrder(reorderCommunicationTeams(
      projectGroups,
      drag.projectKey,
      drag.conversationId || '',
      drag.targetKey,
    ));
  }

  function cancelPointerReorder(event: ReactPointerEvent<HTMLElement>) {
    if (pointerReorderRef.current?.pointerId !== event.pointerId) return;
    pointerReorderRef.current = null;
    if (event.currentTarget.hasPointerCapture(event.pointerId)) {
      event.currentTarget.releasePointerCapture(event.pointerId);
    }
    clearDragState();
  }

  function moveProjectWithKeyboard(event: ReactKeyboardEvent<HTMLButtonElement>, projectKey: string) {
    if (event.key !== 'ArrowUp' && event.key !== 'ArrowDown') return;
    event.preventDefault();
    const sourceIndex = projectGroups.findIndex((project) => project.key === projectKey);
    const target = projectGroups[sourceIndex + (event.key === 'ArrowUp' ? -1 : 1)];
    if (!target) return;
    saveSidebarOrder(reorderCommunicationProjects(projectGroups, projectKey, target.key));
  }

  function moveTeamWithKeyboard(event: ReactKeyboardEvent<HTMLButtonElement>, projectKey: string, conversationId: string) {
    if (event.key !== 'ArrowUp' && event.key !== 'ArrowDown') return;
    event.preventDefault();
    const project = projectGroups.find((group) => group.key === projectKey);
    const sourceIndex = project?.teams.findIndex((conversation) => conversation.id === conversationId) ?? -1;
    const target = project?.teams[sourceIndex + (event.key === 'ArrowUp' ? -1 : 1)];
    if (!target || target.kind === 'company') return;
    saveSidebarOrder(reorderCommunicationTeams(projectGroups, projectKey, conversationId, target.id));
  }

  function startRenamingTeam(conversation: Conversation) {
    setTeamMenuId(null);
    setRenamingTeamId(conversation.id);
    setRenameDraft(communicationTeamName(conversation));
  }

  async function submitTeamRename(conversation: Conversation) {
    const name = renameDraft.trim();
    if (!name || renameSaving) return;
    if (name === communicationTeamName(conversation)) {
      setRenamingTeamId(null);
      return;
    }
    setRenameSaving(true);
    try {
      await onRenameTeam(conversation.id, name);
      setRenamingTeamId(null);
    } catch (error) {
      onTeamOperationError(error);
    } finally {
      setRenameSaving(false);
    }
  }

  function selectMember(agentId: string) {
    if (!teamConversation) return;
    setMemberMenuId(null);
    onSelectConversationTarget(teamConversation.id, agentId);
  }

  function openEmployeeDetail(agentId: string, tab: 'basic' | 'capability') {
    setMemberMenuId(null);
    onOpenEmployeeDetail(agentId, tab);
  }

  return (
    <main className="company-communication-page employee-management-page" data-decoration-theme={decorationTheme}>
      <header className="company-communication-header">
        <div className="company-communication-title">
          {communicationScope === 'internal' && (
            <button
              type="button"
              className="communication-navigation-toggle"
              aria-label="打开会话列表"
              aria-expanded={navigationOpen}
              onClick={() => setNavigationOpen((current) => !current)}
            >
              <span aria-hidden="true" />
              <span aria-hidden="true" />
              <span aria-hidden="true" />
            </button>
          )}
          <h1>公司通讯</h1>
          <div className="company-communication-scope" role="group" aria-label="通讯范围">
            <button
              type="button"
              className={communicationScope === 'internal' ? 'active' : ''}
              aria-pressed={communicationScope === 'internal'}
              onClick={() => onCommunicationScopeChange('internal')}
            >
              公司内
            </button>
            <button
              type="button"
              className={communicationScope === 'external' ? 'active' : ''}
              aria-pressed={communicationScope === 'external'}
              onClick={() => {
                onCommunicationScopeChange('external');
                setNavigationOpen(false);
              }}
            >
              公司外
              <NoticeBadge count={externalUnreadCount} />
            </button>
          </div>
        </div>
        <button type="button" className="ghost-button" onClick={onClose}>返回办公室</button>
      </header>

      <div className={`company-communication-layout ${communicationScope === 'external' ? 'external' : ''}`}>
        {navigationOpen && <button type="button" className="communication-navigation-scrim" aria-label="关闭会话列表" onClick={() => setNavigationOpen(false)} />}
        {communicationScope === 'internal' && <aside className={`communication-navigation ${navigationOpen ? 'open' : ''}`} aria-label="公司内会话">
          <div className="communication-team-list-header">
            <strong>{archiveViewOpen ? '归档箱' : '项目与团队'}</strong>
            <div className="communication-team-list-header-actions">
              <button
                type="button"
                className={archiveViewOpen ? 'active' : ''}
                onClick={() => setArchiveViewOpen((current) => !current)}
              >
                {archiveViewOpen ? '返回团队' : `归档箱 ${archivedConversations.length}`}
              </button>
              {!archiveViewOpen && <button type="button" onClick={onCreateTeam}>新建团队</button>}
            </div>
          </div>
          <div
            className="communication-team-list"
            aria-label="项目和团队会话"
            onPointerMove={updatePointerReorder}
            onPointerUp={finishPointerReorder}
            onPointerCancel={cancelPointerReorder}
          >
            {archiveViewOpen ? (
              <div className="communication-archive-list" role="list" aria-label="已归档团队">
                {communicationTeams(archivedConversations).map((conversation) => (
                  <article className="communication-archived-team-row" role="listitem" key={conversation.id}>
                    <div>
                      <strong>{communicationTeamName(conversation)}</strong>
                      <span>{communicationProjectName(conversation)} · {conversation.participants.length} 位成员</span>
                      <time>{conversation.archivedAt ? new Date(conversation.archivedAt).toLocaleDateString('zh-CN') : '已归档'}</time>
                    </div>
                    <button
                      type="button"
                      onClick={() => onRestoreTeam(conversation.id).catch(onTeamOperationError)}
                      disabled={restoringTeamId === conversation.id}
                    >
                      {restoringTeamId === conversation.id ? '恢复中…' : '恢复团队'}
                    </button>
                  </article>
                ))}
                {archivedConversations.length === 0 && (
                  <div className="communication-team-empty">
                    <span>归档箱为空</span>
                    <small>归档团队后，可在这里恢复。</small>
                  </div>
                )}
              </div>
            ) : (
              <>
            {projectGroups.map((project) => {
              const projectPinned = project.teams.some((conversation) => conversation.kind === 'company');
              const projectCollapsed = collapsedProjectKeys.has(project.key);
              const projectRunning = project.teams.some((conversation) => runningConversationIDs.has(conversation.id));
              const visibleTeamCount = visibleTeamCountByProject[project.key] || COMMUNICATION_PROJECT_TEAM_BATCH_SIZE;
              const visibleTeams = communicationVisibleProjectTeams(
                project.teams,
                visibleTeamCount,
                teamConversation?.id || '',
              );
              const hiddenTeamCount = project.teams.length - visibleTeams.length;
              const canCollapseTeams = visibleTeamCount > COMMUNICATION_PROJECT_TEAM_BATCH_SIZE;
              return (
              <section
                className={`communication-project-group${draggedProjectKey === project.key ? ' dragging' : ''}${dropTarget === `project:${project.key}` ? ' drop-target' : ''}`}
                key={project.key}
              >
                <header
                  className={projectPinned ? undefined : 'sortable'}
                  title={project.workspacePath || '未选择项目'}
                  data-project-sort-key={project.key}
                  data-project-sort-pinned={projectPinned}
                  onPointerDown={projectPinned
                    ? undefined
                    : (event) => startPointerReorder(event, 'project', project.key)}
                >
                  <button
                    type="button"
                    className="communication-project-toggle"
                    aria-expanded={!projectCollapsed}
                    aria-controls={`communication-project-teams-${encodeURIComponent(project.key)}`}
                    onClick={() => toggleProjectCollapsed(project.key)}
                    onKeyDown={projectPinned ? undefined : (event) => moveProjectWithKeyboard(event, project.key)}
                    title={projectPinned
                      ? (projectCollapsed ? `展开 ${project.name}` : `收起 ${project.name}`)
                      : '拖动项目行排序，单击展开或收起，或使用上下方向键'}
                  >
                    <span aria-hidden="true">{projectCollapsed ? '▸' : '▾'}</span>
                    <strong>{project.name}</strong>
                  </button>
                  <span className="communication-project-status">
                    <span className="communication-project-count">{project.teams.length} 个团队</span>
                    {projectRunning && <RunningIndicator label={`${project.name} 有员工运行中`} />}
                  </span>
                </header>
                <div
                  id={`communication-project-teams-${encodeURIComponent(project.key)}`}
                  role="list"
                  aria-label={`${project.name}的团队`}
                  hidden={projectCollapsed}
                >
                  {visibleTeams.map((conversation) => (
                    <div
                      role="listitem"
                      key={conversation.id}
                      className={`communication-team-row${conversation.kind !== 'company' ? ' sortable' : ''}${draggedTeam?.conversationId === conversation.id ? ' dragging' : ''}${dropTarget === `team:${conversation.id}` ? ' drop-target' : ''}`}
                      data-project-sort-key={project.key}
                      data-team-sort-id={conversation.id}
                      data-team-sort-pinned={conversation.kind === 'company'}
                    >
                      {renamingTeamId === conversation.id ? (
                        <form className="communication-team-rename" onSubmit={(event) => { event.preventDefault(); submitTeamRename(conversation); }}>
                          <input
                            autoFocus
                            value={renameDraft}
                            onChange={(event) => setRenameDraft(event.target.value)}
                            onKeyDown={(event) => {
                              if (event.key === 'Escape') {
                                event.preventDefault();
                                setRenamingTeamId(null);
                              }
                            }}
                            maxLength={80}
                            aria-label="团队名称"
                            disabled={renameSaving}
                          />
                          <button type="submit" aria-label="保存团队名称" disabled={!renameDraft.trim() || renameSaving}>✓</button>
                          <button type="button" aria-label="取消修改团队名称" onClick={() => setRenamingTeamId(null)} disabled={renameSaving}>×</button>
                        </form>
                      ) : (
                        <>
                          <button
                            type="button"
                            className={target === 'team' && teamConversation?.id === conversation.id ? 'communication-navigation-item team active' : 'communication-navigation-item team'}
                            title={conversation.kind === 'company' ? undefined : '拖动卡片排序，或使用上下方向键'}
                            onPointerDown={conversation.kind === 'company'
                              ? undefined
                              : (event) => startPointerReorder(event, 'team', project.key, conversation.id)}
                            onKeyDown={conversation.kind === 'company'
                              ? undefined
                              : (event) => moveTeamWithKeyboard(event, project.key, conversation.id)}
                            onClick={() => selectTeam(conversation)}
                          >
                            <span className="communication-navigation-copy">
                              <strong>{communicationTeamName(conversation)}</strong>
                              <span>{conversation.participants.length} 位成员</span>
                            </span>
                            <span className="communication-navigation-status">
                              {runningConversationIDs.has(conversation.id) && (
                                <RunningIndicator label={`${communicationTeamName(conversation)} 有员工运行中`} />
                              )}
                              <NoticeBadge count={communicationTeamUnread(messageNoticeSummary, conversation)} />
                            </span>
                          </button>
                          {conversation.kind !== 'company' && (
                            <>
                              <button
                                type="button"
                                className="communication-team-archive-button"
                                aria-label={`归档团队：${communicationTeamName(conversation)}`}
                                title="归档团队"
                                onClick={() => onArchiveTeam(conversation.id)}
                                disabled={archivingTeamId === conversation.id}
                              >
                                <svg aria-hidden="true" viewBox="0 0 20 20">
                                  <path d="M3.5 6.5h13v10h-13zM2.5 3.5h15v3h-15zM8 10h4" />
                                </svg>
                              </button>
                              <div className="communication-team-actions" data-team-actions={conversation.id}>
                              <button
                                type="button"
                                className="communication-team-actions-trigger"
                                aria-label={`更多团队操作：${communicationTeamName(conversation)}`}
                                aria-expanded={teamMenuId === conversation.id}
                                onClick={() => setTeamMenuId((current) => current === conversation.id ? null : conversation.id)}
                              >
                                ⋯
                              </button>
                              {teamMenuId === conversation.id && (
                                <div className="communication-team-actions-menu" role="menu">
                                  <button type="button" role="menuitem" onClick={() => startRenamingTeam(conversation)}>修改团队名称</button>
                                  <button
                                    type="button"
                                    role="menuitem"
                                    className="danger"
                                    onClick={() => {
                                      setTeamMenuId(null);
                                      onDeleteTeam(conversation.id);
                                    }}
                                  >
                                    解散团队
                                  </button>
                                </div>
                              )}
                              </div>
                            </>
                          )}
                        </>
                      )}
                    </div>
                  ))}
                  {project.teams.length > COMMUNICATION_PROJECT_TEAM_BATCH_SIZE && (
                    <div className="communication-project-pagination" role="presentation">
                      {canCollapseTeams && (
                        <button
                          type="button"
                          className="communication-project-collapse-teams"
                          onClick={() => collapseProjectTeams(project.key)}
                        >
                          收起
                        </button>
                      )}
                      {hiddenTeamCount > 0 && (
                        <button
                          type="button"
                          className="communication-project-expand-teams"
                          onClick={() => expandProjectTeams(project.key, project.teams.length)}
                        >
                          展开更多（剩余 {hiddenTeamCount}）
                        </button>
                      )}
                    </div>
                  )}
                </div>
              </section>
              );
            })}
            {teams.length === 0 && (
              <div className="communication-team-empty">
                <span>还没有团队</span>
                <button type="button" onClick={onCreateTeam}>创建团队</button>
              </div>
            )}
              </>
            )}
          </div>
        </aside>}

        <section className="communication-workspace">
          {target === 'external' && (
            <div className="communication-external-content">{externalPanel}</div>
          )}

          {target === 'team' && teamConversation && (
            <>
              <header className="communication-workspace-header">
                <div className="communication-workspace-identity">
                  <strong>{communicationTeamName(teamConversation)}</strong>
                  <span>{communicationProjectName(teamConversation)} · {teamConversation.participants.length} 位成员</span>
                </div>
              </header>
              <nav className="communication-workspace-tabs" aria-label="团队工作区分类">
                {TEAM_WORKSPACE_TABS.map((tab) => (
                  <button
                    type="button"
                    key={tab.id}
                    className={activeTab === tab.id ? 'active' : ''}
                    aria-current={activeTab === tab.id ? 'page' : undefined}
                    onClick={() => onActiveTabChange(tab.id)}
                  >
                    {tab.label}
                  </button>
                ))}
              </nav>

              {activeTab === 'chat' ? (
                <div
                  ref={chatLayoutRef}
                  className={`communication-team-chat ${memberPanelOpen ? `members-open ${sidePanelView === 'changes' ? 'changes-open' : ''}` : 'members-collapsed'}`}
                  style={sidePanelStyle}
                >
                  {selectedMember || groupSelected ? (
                    <>
                      <div className="communication-team-chat-main">
                        <div className="communication-chat-content employee-chat-panel">{chatPanel}</div>
                      </div>
                      <aside ref={sidePanelRef} className="communication-member-panel" aria-label="团队侧栏">
                        {memberPanelOpen && (
                          <div
                            aria-label="调整右侧栏宽度"
                            aria-orientation="vertical"
                            aria-valuemax={sidePanelResizeBounds(sidePanelView).maxWidth}
                            aria-valuemin={SIDE_PANEL_MIN_WIDTHS[sidePanelView]}
                            aria-valuenow={Math.round(sidePanelAriaWidth)}
                            className="communication-side-resize-handle"
                            onKeyDown={resizeSidePanelByKeyboard}
                            onPointerDown={startSidePanelResize}
                            role="separator"
                            tabIndex={0}
                            title="拖动调整右侧栏宽度"
                          />
                        )}
                        <nav className="communication-side-rail" aria-label="右侧面板">
                          <button
                            aria-label={memberPanelOpen && sidePanelView === 'members' ? '收起成员面板' : '打开成员面板'}
                            aria-pressed={memberPanelOpen && sidePanelView === 'members'}
                            className={memberPanelOpen && sidePanelView === 'members' ? 'active' : ''}
                            onClick={() => selectSidePanel('members')}
                            title="成员"
                            type="button"
                          >
                            <MembersPanelIcon />
                          </button>
                          <button
                            aria-label={memberPanelOpen && sidePanelView === 'changes' ? '收起变更面板' : '打开变更面板'}
                            aria-pressed={memberPanelOpen && sidePanelView === 'changes'}
                            className={memberPanelOpen && sidePanelView === 'changes' ? 'active' : ''}
                            onClick={() => selectSidePanel('changes')}
                            title="变更"
                            type="button"
                          >
                            <ChangesPanelIcon />
                          </button>
                        </nav>
                        {memberPanelOpen && (
                          <div className="communication-side-content">
                            <header>
                              <strong>{sidePanelView === 'members' ? '团队成员' : '变更内容'}</strong>
                              <span>{sidePanelView === 'members' ? `${teamMembers.length} 人` : `${fileChangeRows.length} 个文件`}</span>
                              {sidePanelView === 'members' && !companyOfficeSelected && (
                                <button type="button" className="communication-member-add" onClick={onCreateEmployee} aria-label="添加员工" title="添加员工">＋</button>
                              )}
                            </header>
                            {sidePanelView === 'members' ? (
                              <div className="communication-member-menu" role="listbox" aria-label="切换聊天对象">
                                {teamMembers.map((member, index) => (
                                  <div className={selectedAgentId === member.id ? 'communication-member-row active' : 'communication-member-row'} key={member.id} role="presentation">
                                    <button
                                      type="button"
                                      role="option"
                                      aria-selected={selectedAgentId === member.id}
                                      className="communication-member-chat-target"
                                      onClick={() => selectMember(member.id)}
                                    >
                                      <img src={teamAgentAvatarSrc(member, index)} alt="" aria-hidden="true" />
                                      <span>
                                        <strong>{member.name || member.id}{member.id === leader?.id ? companyOfficeSelected ? ' · 董事长助理' : ' · 负责人' : ''}</strong>
                                        <em>{member.title || (companyOfficeSelected ? '董事长助理' : '团队成员')} · {communicationMemberStatus(Boolean(runningRunByAgent[member.id]), pendingPermissionByAgent[member.id] || 0)}</em>
                                      </span>
                                      <NoticeBadge count={communicationAgentUnread(messageNoticeSummary, teamConversation.id, member)} />
                                    </button>
                                    <div className="communication-member-actions" data-member-actions={member.id}>
                                      <button
                                        type="button"
                                        className="communication-team-actions-trigger"
                                        aria-label={`更多员工操作：${member.name || member.id}`}
                                        aria-expanded={memberMenuId === member.id}
                                        onClick={() => setMemberMenuId((current) => current === member.id ? null : member.id)}
                                      >
                                        ⋯
                                      </button>
                                      {memberMenuId === member.id && (
                                        <div className="communication-team-actions-menu" role="menu">
                                          <button type="button" role="menuitem" onClick={() => openEmployeeDetail(member.id, 'basic')}>查看资料</button>
                                          <button type="button" role="menuitem" onClick={() => openEmployeeDetail(member.id, 'capability')}>编辑能力</button>
                                        </div>
                                      )}
                                    </div>
                                  </div>
                                ))}
                                {!companyOfficeSelected && (
                                  <button
                                    type="button"
                                    role="option"
                                    aria-selected={selectedAgentId === GROUP_CHAT_ID}
                                    className={`communication-group-chat-option ${selectedAgentId === GROUP_CHAT_ID ? 'active' : ''}`}
                                    onClick={() => selectMember(GROUP_CHAT_ID)}
                                  >
                                    <TeamGroupIcon />
                                    <span><strong>团队群聊</strong><em>向所有成员同步消息</em></span>
                                    <NoticeBadge count={groupUnread} />
                                  </button>
                                )}
                              </div>
                            ) : (
                              <div className="communication-change-review">
                                {fileChangeRows.length > 0 ? (
                                  <>
                                    <div className="communication-change-files" role="listbox" aria-label="本轮变更文件">
                                      {fileChangeRows.map((row) => (
                                        <button
                                          aria-selected={resolvedChangePath === row.path}
                                          className={resolvedChangePath === row.path ? 'active' : ''}
                                          key={row.path}
                                          onClick={() => setSelectedChangePath(row.path)}
                                          role="option"
                                          type="button"
                                        >
                                          <code>{row.path}</code>
                                          <span><b>+{row.added}</b><i>-{row.removed}</i></span>
                                        </button>
                                      ))}
                                    </div>
                                    <div className="communication-change-diff" aria-live="polite">
                                      {selectedFileChange && <TimelineFileDetail item={selectedFileChange} />}
                                    </div>
                                  </>
                                ) : (
                                  <div className="communication-change-empty">
                                    <strong>还没有选择变更</strong>
                                    <span>点击会话底部“已编辑文件”中的任意文件，在这里查看修改内容。</span>
                                  </div>
                                )}
                              </div>
                            )}
                          </div>
                        )}
                      </aside>
                    </>
                  ) : (
                    <div className="communication-empty-team">
                      <strong>{companyOfficeSelected ? '董事长办公室暂无秘书' : '团队暂无负责人'}</strong>
                      <span>{companyOfficeSelected ? '请先完成董事长助理初始化。' : '请先添加负责人，再开始聊天。'}</span>
                      {!companyOfficeSelected && <button type="button" onClick={onCreateEmployee}>添加负责人</button>}
                    </div>
                  )}
                </div>
              ) : (
                <div className={`communication-tool-content ${activeTab}`}>{teamToolPanel}</div>
              )}
            </>
          )}

          {target === 'team' && !teamConversation && (
            <div className="communication-no-selection">
              <strong>选择一个团队</strong>
              <span>聊天、看板、Git、文件、终端和观测都会显示在这里。</span>
            </div>
          )}
        </section>
      </div>
      {employeeDetailPanel}
    </main>
  );
}
