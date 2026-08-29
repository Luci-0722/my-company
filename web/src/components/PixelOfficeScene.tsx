import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent, type KeyboardEvent, type ReactNode } from 'react';
import { listEmployees, listPluginMentions, transcribeAudio, type ReminderTaskCreateInput } from '../api/client';
import { officeDialogueShortcutAction, officeDockShortcutAction, officeVoiceShortcutAction } from '../utils/keyboardShortcuts';
import { normalizeOfficeBackgroundStyle } from '../utils/officeBackgroundStyles';
import { activePluginMentions, candidateMention, candidateToken, pluginMentionCandidates, pluginMentionTrigger, reconcilePluginMentionBindings, type PluginMentionBinding, type PluginMentionCandidate, type PluginMentionTrigger } from '../utils/pluginMentions';
import { isEmptyVoiceInputError, startAlwaysOnVoiceDetection, startWavVoiceRecording, submitTranscribedVoice, type AlwaysOnVoiceSession, type VoiceRecordingSession } from '../utils/voiceTranscription';
import type { TeamHomeTab } from './TeamHome';
import { TeamTaskBoard } from './TeamTaskBoard';
import { chairmanTodoBoardSummary, chairmanTodoVisibleItems, pixelOfficeNavigatorKeyAction, nextPixelOfficeNavigatorSelection, pixelOfficeActiveDialogueAgentId, pixelOfficeAgentMenuActionLabel, pixelOfficeAgentMenuActions, pixelOfficeAgentMenuPosition, pixelOfficeDockEntries, pixelOfficeNavigatorItems, pixelOfficeShouldShowNearbyDialogueHint, reminderCalendarCron, reminderIntervalSeconds, reminderRepeatCount, reminderRepeatLabel, reminderTaskActionLabels, reminderTaskBoardSummary, reminderTaskScheduleLabel, reminderTaskStatusLabel, shouldShowChairmanTodoBoard, type ChairmanTodoFilters, type PixelOfficeAgentMenuAction, type ReminderIntervalUnit, type ReminderRepeatMode, type ReminderTaskAction } from './PixelOfficeScene.helpers';
import type { Employee, PluginMentionCatalog } from '../types/events';
import {
  COMPANY_OFFICE_AMENITY_LAYOUT,
  FIXED_OFFICE_AMENITY_LAYOUT,
  OfficeScene,
  OFFICE_TIME_PERIOD_LABELS,
  OFFICE_SPEECH_BUBBLE_MAX_AGE_MS,
  agentChatSpriteSrc,
  agentName,
  agentRole,
  buildAgentData,
  buildMailEvents,
  compactText,
  currentTask,
  groupConversationsByProject,
  isTextEditingElement,
  officeAgentsWithAssistantFollower,
  officeSubmitConversationId,
  officeLayoutStorageKey,
  officeProjectName,
  officeRelativeTime,
  officeTeamMeta,
  officeTeamName,
  readOfficeLayout,
  statusLabel,
  workstationState,
  writeOfficeLayout,
  type OfficeLayout,
  type OfficePosition,
  type OfficeTimePeriod,
  type Props,
} from './pixel-office/officeScene';

function officeTimePeriodForDate(date: Date): OfficeTimePeriod {
  const hour = date.getHours();
  if (hour >= 6 && hour < 11) return 'morning';
  if (hour >= 11 && hour < 16) return 'noon';
  if (hour >= 16 && hour < 19) return 'evening';
  return 'night';
}

function officeClockText(date: Date) {
  return new Intl.DateTimeFormat('zh-CN', {
    hour: '2-digit',
    minute: '2-digit',
    hour12: false,
  }).format(date);
}

function officeVoiceUserFacingError(caught: unknown) {
  const raw = caught instanceof Error ? caught.message : String(caught || '');
  const message = raw.replace(/^Error:\s*/i, '').trim();
  if (!message || message.includes('<!doctype') || message.includes('<html')) {
    return '语音发送失败，请稍后再试。';
  }
  if (message === 'Failed to fetch') {
    return '无法连接到本地服务，请确认应用后端正在运行。';
  }
  return message;
}

function isOfficeVoiceSpaceKey(event: Pick<globalThis.KeyboardEvent, 'key'>) {
  return event.key === ' ' || event.key === 'Space' || event.key === 'Spacebar';
}

const OFFICE_VOICE_METER_BARS = [0.42, 0.7, 1, 0.74, 0.48] as const;
type ReminderRuleMode = 'interval' | 'daily' | 'weekly' | 'cron';

function initialReminderDraft() {
  return {
    message: '',
    teamId: '',
    targetEmployeeId: '',
    ruleMode: 'interval' as ReminderRuleMode,
    intervalValue: '30',
    intervalUnit: 'minutes' as ReminderIntervalUnit,
    calendarTime: '09:00',
    weekday: '1',
    cronExpression: '0 0 9 * * *',
    timeZone: 'Local',
    repeatMode: 'once' as ReminderRepeatMode,
    repeatCount: '3',
  };
}

function NoticeBadge({ count, label }: { count: number; label?: string }) {
  if (count <= 0) {
    return null;
  }
  return <span className="notice-badge" aria-label={label || `${count} 条未读`}>{count > 99 ? '99+' : count}</span>;
}

function PixelOfficeEdgeIcon({ kind, count }: { kind: 'todo' | 'reminder'; count: number }) {
  return (
    <span className="pixel-office-handle-icon" aria-hidden="true">
      <img
        src={kind === 'todo'
          ? '/assets/ui-icons/pixel-office-edge/todo.png'
          : '/assets/ui-icons/pixel-office-edge/reminder.png'}
        alt=""
        draggable={false}
      />
      <span className="pixel-office-handle-count">{count > 99 ? '99+' : count}</span>
    </span>
  );
}

export { pixelOfficeAgentMenuActions, pixelOfficeDockEntries } from './PixelOfficeScene.helpers';

export function PixelOfficeScene({
  conversation,
  conversations,
  activeConversationId,
  items,
  agentItemsById,
  agentRunningRunById,
  runningRunByAgent,
  selectedAgentId,
  messageNoticeSummary,
  contextUsage,
  agentContextUsage,
  companyName,
  ownerProfile,
  decorationTheme,
  chairmanOfficeStyle,
  projectOfficeStyle,
  officeSpeechState = 'idle',
  officeSpeechNotice = '',
  voiceInputMode = 'manual',
  chairmanTodos,
  chairmanTodosLoading,
  reminderTasks,
  reminderTasksLoading,
  chatPanel,
  externalCommunicationUnreadCount = 0,
  permissionPendingCount = 0,
  interactionDisabled = false,
  onSelectAgent,
  onCreateConversation,
  onSelectConversation,
  onOpenCompanyChat,
  onDeleteConversation,
  onOpenConsoleTab,
  onOpenCompanyManagement,
  onOpenApprovalCenter,
  onCreateChairmanTodo,
  onUpdateChairmanTodo,
  onArchiveChairmanTodo,
  onPauseReminder,
  onResumeReminder,
  onCancelReminder,
  onArchiveReminder,
  onCreateReminder,
  onRefreshReminders,
  onSubmitToAgent,
}: Props) {
  const hostRef = useRef<HTMLDivElement | null>(null);
  const gameRef = useRef<Phaser.Game | null>(null);
  const sceneRef = useRef<OfficeScene | null>(null);
  const [, setHoveredAgentId] = useState<string | null>(null);
  const [actionMenuAgentId, setActionMenuAgentId] = useState<string | null>(null);
  const [actionMenuCanReturnToDesk, setActionMenuCanReturnToDesk] = useState(false);
  const [taskBoardOpen, setTaskBoardOpen] = useState(false);
  const [deliveryBoardOpen, setDeliveryBoardOpen] = useState(false);
  const [reminderBoardOpen, setReminderBoardOpen] = useState(false);
  const [chairmanTodoFilters, setChairmanTodoFilters] = useState<ChairmanTodoFilters>({ status: 'all', priority: 'all', assigneeEmployeeId: '' });
  const [chairmanTodoSavingId, setChairmanTodoSavingId] = useState<string | null>(null);
  const [reminderTaskSavingId, setReminderTaskSavingId] = useState<string | null>(null);
  const [reminderEditorOpen, setReminderEditorOpen] = useState(false);
  const [reminderSaving, setReminderSaving] = useState(false);
  const [reminderEmployees, setReminderEmployees] = useState<Employee[]>([]);
  const [reminderEmployeesLoading, setReminderEmployeesLoading] = useState(false);
  const [reminderError, setReminderError] = useState('');
  const [reminderFormErrors, setReminderFormErrors] = useState<Record<string, string>>({});
  const [reminderDraft, setReminderDraft] = useState(initialReminderDraft);
  const reminderMessageRef = useRef<HTMLTextAreaElement | null>(null);
  const [chairmanTodoEditingId, setChairmanTodoEditingId] = useState<string | null>(null);
  const [chairmanTodoEditorOpen, setChairmanTodoEditorOpen] = useState(false);
  const [chairmanTodoError, setChairmanTodoError] = useState('');
  const [chairmanTodoDraft, setChairmanTodoDraft] = useState({
    title: '',
    detail: '',
    status: 'pending',
    priority: 'normal',
    assigneeEmployeeId: '',
    dueAt: '',
    tags: '',
  });
  const [teamListOpen, setTeamListOpen] = useState(false);
  const [officeNavigatorOpen, setOfficeNavigatorOpen] = useState(false);
  const [officeNavigatorSelectedId, setOfficeNavigatorSelectedId] = useState<string | null>(null);
  const [chatOpen, setChatOpen] = useState(false);
  const [chatAgentId, setChatAgentId] = useState<string | null>(null);
  const [nearbyDialogueAgentId, setNearbyDialogueAgentId] = useState<string | null>(null);
  const [dialogueInputAgentId, setDialogueInputAgentId] = useState<string | null>(null);
  const [dialogueText, setDialogueText] = useState('');
  const [dialoguePluginMentions, setDialoguePluginMentions] = useState<PluginMentionBinding[]>([]);
  const [dialoguePluginCatalog, setDialoguePluginCatalog] = useState<PluginMentionCatalog>({ plugins: [] });
  const [dialoguePluginPickerOpen, setDialoguePluginPickerOpen] = useState(false);
  const [dialoguePluginQuery, setDialoguePluginQuery] = useState('');
  const [dialoguePluginTrigger, setDialoguePluginTrigger] = useState<PluginMentionTrigger | null>(null);
  const [dialoguePluginIndex, setDialoguePluginIndex] = useState(0);
  const [dialogueSubmitting, setDialogueSubmitting] = useState(false);
  const [dialogueError, setDialogueError] = useState('');
  const [officeVoiceState, setOfficeVoiceState] = useState<'idle' | 'recording' | 'transcribing'>('idle');
  const [officeVoiceSource, setOfficeVoiceSource] = useState<'manual' | 'always_on'>('manual');
  const [officeVoiceLevel, setOfficeVoiceLevel] = useState(0);
  const [officeVoiceError, setOfficeVoiceError] = useState('');
  const [officeVoiceNotice, setOfficeVoiceNotice] = useState('');
  const [sceneReady, setSceneReady] = useState(false);
  const [officeLayout, setOfficeLayout] = useState<OfficeLayout>(() => readOfficeLayout(conversation?.id));
  const [sceneEnteredAt, setSceneEnteredAt] = useState(() => new Date());
  const officeKind = conversation?.kind === 'company' ? 'company' : 'team';
  const officeTimePeriod = officeTimePeriodForDate(sceneEnteredAt);
  const officeTimeText = officeClockText(sceneEnteredAt);
  const speechFreshAfter = useMemo(
    () => new Date(sceneEnteredAt.getTime() - OFFICE_SPEECH_BUBBLE_MAX_AGE_MS).toISOString(),
    [sceneEnteredAt],
  );
  const officeBackgroundStyle = officeKind === 'company'
    ? normalizeOfficeBackgroundStyle(chairmanOfficeStyle)
    : normalizeOfficeBackgroundStyle(projectOfficeStyle);
  const companyOfficeConversation = conversations.find((item) => item.kind === 'company') || null;
  const assistantFollower = companyOfficeConversation?.participants?.[0] || null;
  const teamConversations = useMemo(() => conversations.filter((item) => item.kind !== 'company'), [conversations]);
  const agents = useMemo(
    () => officeAgentsWithAssistantFollower(conversation, ownerProfile, assistantFollower),
    [assistantFollower, conversation, ownerProfile],
  );
  const officeSelectedAgentId = dialogueInputAgentId || actionMenuAgentId || nearbyDialogueAgentId || '';
  const data = useMemo(
    () => buildAgentData(agents, officeKind, items, agentItemsById || {}, agentRunningRunById || {}, runningRunByAgent, officeSelectedAgentId, contextUsage, agentContextUsage, { speechFreshAfter }),
    [agentContextUsage, agentItemsById, agentRunningRunById, agents, contextUsage, items, officeKind, officeSelectedAgentId, runningRunByAgent, speechFreshAfter],
  );
  const mailEvents = useMemo(() => buildMailEvents(items), [items]);
  const actionMenuDatum = data.find((item) => item.agent.id === actionMenuAgentId) || null;
  const chatDatum = data.find((item) => item.agent.id === chatAgentId) || actionMenuDatum;
  const dialogueTargetDatum = data.find((item) => item.agent.id === pixelOfficeActiveDialogueAgentId(dialogueInputAgentId, nearbyDialogueAgentId)) || null;
  const dialoguePluginCandidates = useMemo(
    () => pluginMentionCandidates(dialoguePluginCatalog, dialoguePluginQuery),
    [dialoguePluginCatalog, dialoguePluginQuery],
  );
  const nearbyDialogueDatum = data.find((item) => item.agent.id === nearbyDialogueAgentId) || null;
  const dialogueInputRef = useRef<HTMLTextAreaElement | null>(null);
  const dialoguePluginPickerOpenRef = useRef(false);
  const actionMenuRef = useRef<HTMLElement | null>(null);
  const actionMenuFirstButtonRef = useRef<HTMLButtonElement | null>(null);
  const actionMenuCanReturnToDeskRef = useRef(false);
  const officeVoiceSessionRef = useRef<VoiceRecordingSession | null>(null);
  const officeAutoVoiceSessionRef = useRef<AlwaysOnVoiceSession | null>(null);
  const officeAutoVoiceRecordingRef = useRef(false);
  const officeVoiceStateRef = useRef<'idle' | 'recording' | 'transcribing'>('idle');
  const officeSpeechStateRef = useRef(officeSpeechState);
  const submitOfficeVoiceAudioRef = useRef<((audio: Blob, emptyNotice: string) => Promise<void>) | null>(null);
  const officeVoiceBlockedByOverlayRef = useRef<(() => boolean) | null>(null);
  const officeVoiceSpaceDownRef = useRef(false);
  const officeVoiceStopRequestedRef = useRef(false);
  const officeNavigatorButtonRefs = useRef(new Map<string, HTMLButtonElement>());
  const chatDatumIndex = chatDatum ? Math.max(0, data.findIndex((item) => item.agent.id === chatDatum.agent.id)) : 0;
  const chatAgentSpriteSrc = agentChatSpriteSrc(chatDatum, chatDatumIndex);
  const actionMenuActions = pixelOfficeAgentMenuActions({
    isUser: actionMenuDatum?.isUser ?? true,
    canReturnToDesk: actionMenuCanReturnToDesk,
  });
  const showNearbyDialogueHint = pixelOfficeShouldShowNearbyDialogueHint({
    nearbyDialogueAgentId,
    actionMenuAgentId,
    dialogueInputAgentId,
    chatOpen,
  });
  const task = currentTask(conversation, items);
  const showChairmanTodoDrawer = shouldShowChairmanTodoBoard(officeKind);
  const activeChairmanTodoCount = chairmanTodos.filter((todo) => todo.status !== 'completed' && todo.status !== 'archived').length;
  const urgentChairmanTodoCount = chairmanTodos.filter((todo) => todo.status !== 'archived' && todo.priority === 'urgent').length;
  const activeReminderTaskCount = reminderTasks.filter((task) => task.status === 'active' || task.status === 'paused').length;
  const visibleReminderTaskCount = reminderTasks.length;
  const chairmanTodoHeadline = chairmanTodoBoardSummary(chairmanTodos, activeChairmanTodoCount ? '请选择一条待办' : '暂无待办');
  const reminderTaskHeadline = reminderTaskBoardSummary(reminderTasks, activeReminderTaskCount ? '请选择一条提醒' : '暂无提醒');
  const activeReminderEmployees = useMemo(
    () => reminderEmployees.filter((employee) => employee.status === 'active' && employee.conversationId && employee.participantId),
    [reminderEmployees],
  );
  const reminderTeams = useMemo(() => {
    const seen = new Set<string>();
    return activeReminderEmployees.flatMap((employee) => {
      const id = employee.teamId || employee.conversationId;
      if (!id || seen.has(id)) return [];
      seen.add(id);
      return [{ id, name: employee.teamName || '未命名团队' }];
    });
  }, [activeReminderEmployees]);
  const reminderTeamEmployees = useMemo(
    () => activeReminderEmployees.filter((employee) => (employee.teamId || employee.conversationId) === reminderDraft.teamId),
    [activeReminderEmployees, reminderDraft.teamId],
  );
  const selectedReminderEmployee = activeReminderEmployees.find((employee) => employee.id === reminderDraft.targetEmployeeId) || null;
  const reminderDraftSummary = useMemo(() => {
    const target = selectedReminderEmployee?.name || '未选择成员';
    let schedule = '未设置执行规则';
    if (reminderDraft.ruleMode === 'interval') {
      const unitLabel: Record<ReminderIntervalUnit, string> = { seconds: '秒', minutes: '分钟', hours: '小时', days: '天' };
      schedule = `每隔 ${reminderDraft.intervalValue || '—'} ${unitLabel[reminderDraft.intervalUnit]}`;
    } else if (reminderDraft.ruleMode === 'daily') {
      schedule = `每天 ${reminderDraft.calendarTime}`;
    } else if (reminderDraft.ruleMode === 'weekly') {
      const weekdayLabel: Record<string, string> = { '0': '周日', '1': '周一', '2': '周二', '3': '周三', '4': '周四', '5': '周五', '6': '周六' };
      schedule = `每${weekdayLabel[reminderDraft.weekday]} ${reminderDraft.calendarTime}`;
    } else {
      schedule = `Cron ${reminderDraft.cronExpression.trim() || '未填写'}`;
    }
    return `${schedule} 提醒${target}，${reminderRepeatLabel(reminderDraft.repeatMode, Number(reminderDraft.repeatCount))}`;
  }, [reminderDraft, selectedReminderEmployee]);
  const projectGroups = useMemo(() => groupConversationsByProject(teamConversations), [teamConversations]);
  const officeNavigatorItems = useMemo(() => pixelOfficeNavigatorItems({
    companyOfficeConversation,
    projectGroups,
  }), [companyOfficeConversation, projectGroups]);
  const chatTitle = chatDatum ? `${agentName(chatDatum.agent)} - ${agentRole(chatDatum.agent)}` : '会话聊天';
  const chatName = chatDatum ? agentName(chatDatum.agent) : 'Agent';
  const chatRole = chatDatum ? agentRole(chatDatum.agent) : '成员';
  const chatStatus = chatDatum ? `${statusLabel(chatDatum.status)} · ${chatDatum.mood}` : '等待指令';
  const chatWork = chatDatum?.work || '等待新的任务';
  const chatTokenText = chatDatum?.tokenText || '暂无 token';
  const chatActivityText = String(chatDatum?.activityCount ?? 0);
  const displayCompanyName = companyName?.trim() || '';
  const currentTeamName = conversation ? officeTeamName(conversation) : '暂无团队';
  const currentProjectName = conversation ? officeProjectName(conversation.workspacePath || '') : '暂无项目';
  const officeNameplateTitle = officeKind === 'company' ? displayCompanyName : currentTeamName;
  const officeNameplateSubtitle = officeKind === 'company' ? '董事长办公室' : currentProjectName;

  useEffect(() => {
    setSceneEnteredAt(new Date());
  }, [activeConversationId, officeKind]);

  useEffect(() => {
    if (!reminderEditorOpen) return;
    const timer = window.setTimeout(() => reminderMessageRef.current?.focus({ preventScroll: true }), 0);
    function handleReminderEditorKeyDown(event: globalThis.KeyboardEvent) {
      if (event.key !== 'Escape' || reminderSaving) return;
      event.preventDefault();
      setReminderEditorOpen(false);
      setReminderFormErrors({});
      setReminderDraft(initialReminderDraft());
    }
    window.addEventListener('keydown', handleReminderEditorKeyDown, true);
    return () => {
      window.clearTimeout(timer);
      window.removeEventListener('keydown', handleReminderEditorKeyDown, true);
    };
  }, [reminderEditorOpen, reminderSaving]);

  useEffect(() => {
    if (!officeNavigatorOpen) return;
    const fallbackId = officeNavigatorItems[0]?.id ?? null;
    const activeId = officeNavigatorItems.some((item) => item.id === activeConversationId)
      ? activeConversationId
      : fallbackId;
    setOfficeNavigatorSelectedId(activeId);
  }, [activeConversationId, officeNavigatorItems, officeNavigatorOpen]);

  useEffect(() => {
    if (!officeNavigatorOpen || !officeNavigatorSelectedId) return;
    officeNavigatorButtonRefs.current.get(officeNavigatorSelectedId)?.focus({ preventScroll: true });
  }, [officeNavigatorOpen, officeNavigatorSelectedId]);
  const officeNameplateSrc = officeKind === 'company' ? '/assets/ui/company-nameplate.png' : '/assets/ui/team-nameplate.png';
  const showReturnToOffice = Boolean(companyOfficeConversation && companyOfficeConversation.id !== activeConversationId);
  const companyChatUnread = messageNoticeSummary?.byTarget?.reduce((total, target) => (
    target.targetType === 'agent' || target.targetType === 'group' || target.targetType === 'company_communication'
      ? total + target.count
      : total
  ), 0) || 0;
  const companyCommunicationUnread = companyChatUnread || messageNoticeSummary?.companyCommunicationUnread || 0;
  const activeTeamUnread = conversation?.id ? messageNoticeSummary?.byConversation?.[conversation.id] || 0 : 0;
  const activeAmenityLayout = useMemo(() => {
    const baseLayout = officeKind === 'company' ? COMPANY_OFFICE_AMENITY_LAYOUT : FIXED_OFFICE_AMENITY_LAYOUT;
    return baseLayout.map((amenity) => ({
      ...amenity,
      position: officeLayout[amenity.instanceId] ?? amenity.position,
    }));
  }, [officeKind, officeLayout]);
  const visibleChairmanTodos = useMemo(
    () => chairmanTodoVisibleItems(chairmanTodos, chairmanTodoFilters),
    [chairmanTodos, chairmanTodoFilters],
  );
  const chairmanTodoAssignees = useMemo(() => (
    Array.from(new Set(chairmanTodos.map((todo) => todo.assigneeEmployeeId?.trim()).filter(Boolean) as string[])).sort()
  ), [chairmanTodos]);
  const officeVoiceAssistant = useMemo(() => {
    const companyAssistant = companyOfficeConversation?.participants.find((agent) => agent.role === 'executive_assistant' || agent.type === 'executive_assistant') || assistantFollower;
    if (companyAssistant) {
      return companyAssistant;
    }
    if (conversation?.kind === 'company') {
      return conversation.participants.find((agent) => agent.role === 'executive_assistant' || agent.type === 'executive_assistant') || conversation.participants[0] || null;
    }
    return null;
  }, [assistantFollower, companyOfficeConversation, conversation]);
  const officeVoiceConversationId = companyOfficeConversation?.id || (conversation?.kind === 'company' ? conversation.id : undefined);
  const officeVoiceAssistantId = officeVoiceAssistant?.id || '';

  useEffect(() => {
    officeVoiceStateRef.current = officeVoiceState;
  }, [officeVoiceState]);

  useEffect(() => {
    officeSpeechStateRef.current = officeSpeechState;
  }, [officeSpeechState]);

  useEffect(() => {
    if (!officeVoiceNotice) return;
    const timeoutId = window.setTimeout(() => setOfficeVoiceNotice(''), 2800);
    return () => window.clearTimeout(timeoutId);
  }, [officeVoiceNotice]);

  function renderDockButton(
    key: string,
    tabOrAction: TeamHomeTab | (() => void),
    title: string,
    description: string,
    iconSrc: string,
    noticeCount = 0,
    status?: string,
  ) {
    const onClick = typeof tabOrAction === 'function' ? tabOrAction : () => onOpenConsoleTab(tabOrAction);
    const shortcutHint = key === 'company-communication'
      ? 'C'
      : key === 'company-management'
        ? 'M'
        : '';
    const buttonTitle = shortcutHint ? `${title} (${shortcutHint})` : title;
    return (
      <button type="button" key={key} className={status ? 'has-status' : undefined} onClick={onClick} title={buttonTitle}>
        {shortcutHint && <kbd className="pixel-office-shortcut-key">{shortcutHint}</kbd>}
        <img src={iconSrc} alt="" aria-hidden="true" />
        <span>{title}</span>
        <em>{description}</em>
        {status && <strong>{status}</strong>}
        <NoticeBadge count={noticeCount} />
      </button>
    );
  }
  const handleAgentMove = useCallback((agentId: string, position: OfficePosition) => {
    setOfficeLayout((currentLayout) => {
      const nextLayout = {
        ...currentLayout,
        [agentId]: position,
      };
      writeOfficeLayout(conversation?.id, nextLayout);
      return nextLayout;
    });
  }, [conversation?.id]);
  const handleSceneReady = useCallback(() => setSceneReady(true), []);
  const handleAgentActionMenuChange = useCallback((agentId: string | null) => {
    actionMenuRef.current?.removeAttribute('data-positioned');
    const snapshot = agentId ? sceneRef.current?.getAgentActionMenuSnapshot(agentId) : null;
    const canReturnToDesk = snapshot?.canReturnToDesk ?? false;
    actionMenuCanReturnToDeskRef.current = canReturnToDesk;
    setActionMenuCanReturnToDesk(canReturnToDesk);
    setActionMenuAgentId(snapshot ? agentId : null);
  }, []);
  const handleOpenDialogueInput = useCallback((agentId: string) => {
    setDialogueInputAgentId(agentId);
    setDialogueError('');
  }, []);

  function closeOfficeDialogueInput() {
    setDialogueInputAgentId(null);
    setDialogueError('');
    closeDialoguePluginPicker();
  }

  function closeDialoguePluginPicker() {
    dialoguePluginPickerOpenRef.current = false;
    setDialoguePluginPickerOpen(false);
    setDialoguePluginQuery('');
    setDialoguePluginTrigger(null);
    setDialoguePluginIndex(0);
  }

  async function loadDialoguePluginCatalog() {
    try {
      setDialoguePluginCatalog(await listPluginMentions());
    } catch {
      setDialogueError('插件列表加载失败，请稍后再试。');
    }
  }

  function changeDialogueText(nextText: string, cursor: number) {
    const nextBindings = reconcilePluginMentionBindings(dialogueText, nextText, dialoguePluginMentions);
    setDialogueText(nextText);
    setDialoguePluginMentions(nextBindings);
    const trigger = pluginMentionTrigger(nextText, cursor);
    if (!trigger || nextBindings.some((binding) => binding.start === trigger.start && trigger.end >= binding.end)) {
      closeDialoguePluginPicker();
      return;
    }
    const wasOpen = dialoguePluginPickerOpenRef.current;
    dialoguePluginPickerOpenRef.current = true;
    setDialoguePluginPickerOpen(true);
    setDialoguePluginQuery(trigger.query);
    setDialoguePluginTrigger(trigger);
    setDialoguePluginIndex(0);
    if (!wasOpen) void loadDialoguePluginCatalog();
  }

  function selectDialoguePlugin(candidate: PluginMentionCandidate) {
    if (!dialoguePluginTrigger) return;
    const token = candidateToken(candidate);
    const suffix = dialogueText.slice(dialoguePluginTrigger.end);
    const trailing = suffix && /^\s/.test(suffix) ? '' : ' ';
    const nextText = `${dialogueText.slice(0, dialoguePluginTrigger.start)}${token}${trailing}${suffix}`;
    const nextBindings = reconcilePluginMentionBindings(dialogueText, nextText, dialoguePluginMentions);
    nextBindings.push({
      mention: candidateMention(candidate), token,
      start: dialoguePluginTrigger.start,
      end: dialoguePluginTrigger.start + token.length,
    });
    const cursor = dialoguePluginTrigger.start + token.length + trailing.length;
    setDialogueText(nextText);
    setDialoguePluginMentions(nextBindings);
    closeDialoguePluginPicker();
    requestAnimationFrame(() => {
      dialogueInputRef.current?.focus();
      dialogueInputRef.current?.setSelectionRange(cursor, cursor);
    });
  }

  const focusOfficeChatComposer = useCallback(() => {
    const focusInput = () => {
      const input = document.querySelector<HTMLTextAreaElement>('.pixel-office-chat-overlay #message-composer');
      input?.focus({ preventScroll: true });
    };
    window.requestAnimationFrame(focusInput);
    window.setTimeout(focusInput, 80);
    window.setTimeout(focusInput, 180);
  }, []);

  useEffect(() => {
    if (!dialogueInputAgentId) return;
    const focusInput = () => dialogueInputRef.current?.focus({ preventScroll: true });
    focusInput();
    const frameId = window.requestAnimationFrame(focusInput);
    const timeoutId = window.setTimeout(focusInput, 60);
    const handleKeyDown = (event: globalThis.KeyboardEvent) => {
      if (event.key !== 'Escape') return;
      event.preventDefault();
      closeOfficeDialogueInput();
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => {
      window.cancelAnimationFrame(frameId);
      window.clearTimeout(timeoutId);
      window.removeEventListener('keydown', handleKeyDown);
    };
  }, [dialogueInputAgentId]);

  useEffect(() => {
    if (!dialogueInputAgentId || data.some((item) => item.agent.id === dialogueInputAgentId)) return;
    setDialogueInputAgentId(null);
    setDialogueError('');
  }, [data, dialogueInputAgentId]);

  useEffect(() => {
    setOfficeLayout(readOfficeLayout(conversation?.id));
    setHoveredAgentId(null);
    setActionMenuAgentId(null);
    setActionMenuCanReturnToDesk(false);
    actionMenuCanReturnToDeskRef.current = false;
    setChatAgentId(null);
    setNearbyDialogueAgentId(null);
    setDialogueInputAgentId(null);
    setDialogueText('');
    setDialoguePluginMentions([]);
    closeDialoguePluginPicker();
    setDialogueError('');
    officeVoiceSessionRef.current?.cancel();
    officeVoiceSessionRef.current = null;
    officeVoiceSpaceDownRef.current = false;
    officeVoiceStopRequestedRef.current = false;
    officeVoiceStateRef.current = 'idle';
    setOfficeVoiceState('idle');
    setOfficeVoiceSource('manual');
    setOfficeVoiceLevel(0);
    setOfficeVoiceError('');
    setOfficeVoiceNotice('');
    setChatOpen(false);
    setOfficeNavigatorOpen(false);
    setTaskBoardOpen(false);
    setTeamListOpen(false);
  }, [conversation?.id]);

  const openAgentChat = useCallback((agentId: string) => {
    const targetDatum = data.find((item) => item.agent.id === agentId);
    if (!targetDatum || targetDatum.isUser) return;
    const targetConversationId = officeSubmitConversationId(
      conversation?.id,
      companyOfficeConversation?.id,
      agentId,
      assistantFollower?.id,
    );
    setChatAgentId(agentId);
    handleAgentActionMenuChange(null);
    setChatOpen(true);
    onSelectAgent(agentId, targetConversationId);
    focusOfficeChatComposer();
  }, [assistantFollower?.id, companyOfficeConversation?.id, conversation?.id, data, focusOfficeChatComposer, handleAgentActionMenuChange, onSelectAgent]);

  const openQuickAgentDialogue = useCallback((agentId: string) => {
    const targetDatum = data.find((item) => item.agent.id === agentId);
    if (!targetDatum || targetDatum.isUser) return;
    const targetConversationId = officeSubmitConversationId(
      conversation?.id,
      companyOfficeConversation?.id,
      agentId,
      assistantFollower?.id,
    );
    handleAgentActionMenuChange(null);
    onSelectAgent(agentId, targetConversationId);
    handleOpenDialogueInput(agentId);
  }, [assistantFollower?.id, companyOfficeConversation?.id, conversation?.id, data, handleAgentActionMenuChange, handleOpenDialogueInput, onSelectAgent]);

  useEffect(() => {
    if (!actionMenuAgentId) return;
    const menu = actionMenuRef.current;
    const host = hostRef.current;
    if (!menu || !host) return;
    let frameId = 0;
    let cancelled = false;
    const updatePosition = () => {
      if (cancelled) return;
      const snapshot = sceneRef.current?.getAgentActionMenuSnapshot(actionMenuAgentId);
      if (!snapshot) {
        handleAgentActionMenuChange(null);
        return;
      }
      if (snapshot.canReturnToDesk !== actionMenuCanReturnToDeskRef.current) {
        actionMenuCanReturnToDeskRef.current = snapshot.canReturnToDesk;
        setActionMenuCanReturnToDesk(snapshot.canReturnToDesk);
      }
      const position = pixelOfficeAgentMenuPosition({
        anchorX: snapshot.x,
        anchorWidth: snapshot.width,
        anchorY: snapshot.y,
        stageWidth: host.clientWidth,
        stageHeight: host.clientHeight,
        menuWidth: menu.offsetWidth,
        menuHeight: menu.offsetHeight,
      });
      menu.style.left = `${Math.round(position.left)}px`;
      menu.style.top = `${Math.round(position.top)}px`;
      menu.dataset.side = position.side;
      menu.dataset.positioned = 'true';
      frameId = window.requestAnimationFrame(updatePosition);
    };
    updatePosition();
    const focusFrameId = window.requestAnimationFrame(() => actionMenuFirstButtonRef.current?.focus({ preventScroll: true }));
    return () => {
      cancelled = true;
      window.cancelAnimationFrame(frameId);
      window.cancelAnimationFrame(focusFrameId);
    };
  }, [actionMenuAgentId, handleAgentActionMenuChange]);

  function runAgentMenuAction(action: PixelOfficeAgentMenuAction) {
    if (!actionMenuAgentId) return;
    const agentId = actionMenuAgentId;
    if (action === 'quick-message') {
      openQuickAgentDialogue(agentId);
      return;
    }
    if (action === 'open-chat') {
      openAgentChat(agentId);
      return;
    }
    handleAgentActionMenuChange(null);
    if (action === 'take-break') {
      sceneRef.current?.commandActorTakeBreak(agentId);
      return;
    }
    sceneRef.current?.commandActorReturnToDesk(agentId);
  }

  const openCurrentTeamChat = useCallback(() => {
    if (!activeConversationId) {
      onOpenCompanyChat();
      return;
    }
    setChatOpen(false);
    onOpenCompanyChat(activeConversationId, 'group');
  }, [activeConversationId, onOpenCompanyChat]);

  const updateOfficeVoiceLevel = useCallback((level: number) => {
    setOfficeVoiceLevel((current) => (Math.abs(current - level) < 0.04 ? current : level));
  }, []);

  const submitOfficeVoiceAudio = useCallback(async (audio: Blob, emptyNotice: string) => {
    officeVoiceStateRef.current = 'transcribing';
    setOfficeVoiceState('transcribing');
    setOfficeVoiceLevel(0);
    setOfficeVoiceError('');
    setOfficeVoiceNotice('');
    try {
      const assistant = officeVoiceAssistant;
      if (!assistant) {
        throw new Error('还没有可接收语音的秘书。');
      }
      const submitConversationId = officeSubmitConversationId(
        conversation?.id,
        officeVoiceConversationId,
        assistant.id,
        assistant.id,
      );
      await submitTranscribedVoice(audio, transcribeAudio, async (voiceText) => {
        await onSubmitToAgent(assistant.id, voiceText, [], submitConversationId, { source: 'voice' });
      });
    } catch (caught) {
      if (isEmptyVoiceInputError(caught)) {
        setOfficeVoiceNotice(emptyNotice);
      } else {
        setOfficeVoiceError(officeVoiceUserFacingError(caught));
      }
    } finally {
      officeVoiceStateRef.current = 'idle';
      setOfficeVoiceState('idle');
      setOfficeVoiceSource('manual');
      setOfficeVoiceLevel(0);
      officeVoiceStopRequestedRef.current = false;
      officeVoiceSpaceDownRef.current = false;
    }
  }, [conversation?.id, officeVoiceAssistant, officeVoiceConversationId, onSubmitToAgent]);

  const finishOfficeVoiceRecording = useCallback(async () => {
    const session = officeVoiceSessionRef.current;
    if (!session) {
      return;
    }
    officeVoiceSessionRef.current = null;
    try {
      const audio = await session.stop();
      await submitOfficeVoiceAudio(audio, '可以再按住空格说一次');
    } catch (caught) {
      if (isEmptyVoiceInputError(caught)) {
        setOfficeVoiceNotice('可以再按住空格说一次');
      } else {
        setOfficeVoiceError(officeVoiceUserFacingError(caught));
      }
      officeVoiceStateRef.current = 'idle';
      setOfficeVoiceState('idle');
      setOfficeVoiceSource('manual');
      setOfficeVoiceLevel(0);
      officeVoiceStopRequestedRef.current = false;
      officeVoiceSpaceDownRef.current = false;
    }
  }, [submitOfficeVoiceAudio]);

  const startOfficeVoiceRecording = useCallback(async () => {
    if (officeVoiceStateRef.current !== 'idle') {
      return;
    }
    if (!officeVoiceAssistant) {
      setOfficeVoiceError('还没有可接收语音的秘书。');
      setOfficeVoiceNotice('');
      officeVoiceSpaceDownRef.current = false;
      officeVoiceStopRequestedRef.current = false;
      return;
    }
    officeVoiceStateRef.current = 'recording';
    setOfficeVoiceSource('manual');
    setOfficeVoiceState('recording');
    setOfficeVoiceLevel(0);
    setOfficeVoiceError('');
    setOfficeVoiceNotice('');
    try {
      const session = await startWavVoiceRecording({ onLevel: updateOfficeVoiceLevel });
      officeVoiceSessionRef.current = session;
      if (officeVoiceStopRequestedRef.current) {
        await finishOfficeVoiceRecording();
      }
    } catch (caught) {
      officeVoiceSessionRef.current = null;
      officeVoiceSpaceDownRef.current = false;
      officeVoiceStopRequestedRef.current = false;
      officeVoiceStateRef.current = 'idle';
      setOfficeVoiceState('idle');
      setOfficeVoiceSource('manual');
      setOfficeVoiceLevel(0);
      setOfficeVoiceNotice('');
      setOfficeVoiceError(officeVoiceUserFacingError(caught));
    }
  }, [finishOfficeVoiceRecording, officeVoiceAssistant]);

  const officeVoiceBlockedByOverlay = useCallback(() => (
    Boolean(interactionDisabled || chatOpen || officeNavigatorOpen || taskBoardOpen || deliveryBoardOpen || reminderBoardOpen || teamListOpen || dialogueInputAgentId || actionMenuAgentId)
  ), [actionMenuAgentId, chatOpen, deliveryBoardOpen, dialogueInputAgentId, interactionDisabled, officeNavigatorOpen, reminderBoardOpen, taskBoardOpen, teamListOpen]);

  useEffect(() => {
    if (!chatOpen && !officeNavigatorOpen && !taskBoardOpen && !deliveryBoardOpen && !reminderBoardOpen && !teamListOpen && !dialogueInputAgentId) return;
    handleAgentActionMenuChange(null);
  }, [chatOpen, deliveryBoardOpen, dialogueInputAgentId, handleAgentActionMenuChange, officeNavigatorOpen, reminderBoardOpen, taskBoardOpen, teamListOpen]);

  useEffect(() => {
    officeVoiceBlockedByOverlayRef.current = officeVoiceBlockedByOverlay;
  }, [officeVoiceBlockedByOverlay]);

  useEffect(() => {
    submitOfficeVoiceAudioRef.current = submitOfficeVoiceAudio;
  }, [submitOfficeVoiceAudio]);

  useEffect(() => {
    const handleKeyDown = (event: globalThis.KeyboardEvent) => {
      const action = officeVoiceShortcutAction(event, {
        isTextEditing: isTextEditingElement(document.activeElement),
        blockedByOverlay: officeVoiceBlockedByOverlay(),
      });
      if (action !== 'start') {
        return;
      }
      event.preventDefault();
      event.stopPropagation();
      event.stopImmediatePropagation();
      if (officeVoiceSpaceDownRef.current || officeVoiceStateRef.current !== 'idle') {
        return;
      }
      officeVoiceSpaceDownRef.current = true;
      officeVoiceStopRequestedRef.current = false;
      startOfficeVoiceRecording().catch(() => undefined);
    };
    const handleKeyUp = (event: globalThis.KeyboardEvent) => {
      if (!isOfficeVoiceSpaceKey(event) || !officeVoiceSpaceDownRef.current) {
        return;
      }
      event.preventDefault();
      event.stopPropagation();
      event.stopImmediatePropagation();
      officeVoiceSpaceDownRef.current = false;
      officeVoiceStopRequestedRef.current = true;
      if (officeVoiceSessionRef.current) {
        finishOfficeVoiceRecording().catch(() => undefined);
      }
    };
    window.addEventListener('keydown', handleKeyDown, true);
    window.addEventListener('keyup', handleKeyUp, true);
    return () => {
      window.removeEventListener('keydown', handleKeyDown, true);
      window.removeEventListener('keyup', handleKeyUp, true);
    };
  }, [finishOfficeVoiceRecording, officeVoiceBlockedByOverlay, startOfficeVoiceRecording]);

  useEffect(() => {
    if (voiceInputMode !== 'always_on' || !officeVoiceAssistantId) {
      officeAutoVoiceSessionRef.current?.cancel();
      officeAutoVoiceSessionRef.current = null;
      if (officeAutoVoiceRecordingRef.current) {
        officeVoiceStateRef.current = 'idle';
        setOfficeVoiceState('idle');
        setOfficeVoiceSource('manual');
        setOfficeVoiceLevel(0);
      }
      officeAutoVoiceRecordingRef.current = false;
      return;
    }

    let active = true;
    startAlwaysOnVoiceDetection({
      shouldSuspend: () => (
        Boolean(officeVoiceBlockedByOverlayRef.current?.())
        || officeVoiceSpaceDownRef.current
        || officeSpeechStateRef.current !== 'idle'
        || (officeVoiceStateRef.current !== 'idle' && !officeAutoVoiceRecordingRef.current)
      ),
      onSpeechStart: () => {
        if (!active || officeVoiceStateRef.current !== 'idle') return;
        officeAutoVoiceRecordingRef.current = true;
        officeVoiceStateRef.current = 'recording';
        setOfficeVoiceSource('always_on');
        setOfficeVoiceState('recording');
        setOfficeVoiceLevel(0);
        setOfficeVoiceError('');
        setOfficeVoiceNotice('');
      },
      onSegment: async (audio) => {
        if (!active) return;
        try {
          await submitOfficeVoiceAudioRef.current?.(audio, '可以再说一次');
        } finally {
          officeAutoVoiceRecordingRef.current = false;
        }
      },
      onError: (caught) => {
        if (!active) return;
        officeAutoVoiceRecordingRef.current = false;
        setOfficeVoiceError(officeVoiceUserFacingError(caught));
        officeVoiceStateRef.current = 'idle';
        setOfficeVoiceState('idle');
        setOfficeVoiceSource('manual');
        setOfficeVoiceLevel(0);
      },
      onLevel: updateOfficeVoiceLevel,
    })
      .then((session) => {
        if (!active) {
          session.cancel();
          return;
        }
        officeAutoVoiceSessionRef.current = session;
      })
      .catch((caught) => {
        if (active) setOfficeVoiceError(officeVoiceUserFacingError(caught));
      });

    return () => {
      active = false;
      officeAutoVoiceSessionRef.current?.cancel();
      officeAutoVoiceSessionRef.current = null;
      if (officeAutoVoiceRecordingRef.current) {
        officeVoiceStateRef.current = 'idle';
        setOfficeVoiceState('idle');
        setOfficeVoiceSource('manual');
        setOfficeVoiceLevel(0);
      }
      officeAutoVoiceRecordingRef.current = false;
    };
  }, [officeVoiceAssistantId, updateOfficeVoiceLevel, voiceInputMode]);

  useEffect(() => () => {
    officeVoiceSessionRef.current?.cancel();
    officeVoiceSessionRef.current = null;
    officeAutoVoiceSessionRef.current?.cancel();
    officeAutoVoiceSessionRef.current = null;
  }, []);

  useEffect(() => {
    const handleKeyDown = (event: globalThis.KeyboardEvent) => {
      if (interactionDisabled) return;
      if (event.key === 'Escape' && document.querySelector('.composer[data-voice-active="true"], .composer[data-error-active="true"]')) return;
      const navigatorAction = pixelOfficeNavigatorKeyAction({
        isOpen: officeNavigatorOpen,
        key: event.key,
        selectedId: officeNavigatorSelectedId,
        defaultPrevented: event.defaultPrevented,
      });
      if (navigatorAction?.type === 'move') {
        event.preventDefault();
        setOfficeNavigatorSelectedId((currentId) => nextPixelOfficeNavigatorSelection(
          officeNavigatorItems,
          currentId,
          navigatorAction.direction,
        ));
        return;
      }
      if (navigatorAction?.type === 'select') {
        event.preventDefault();
        event.stopPropagation();
        event.stopImmediatePropagation();
        sceneRef.current?.suppressDialogueEnterForCurrentKeypress();
        onSelectConversation(navigatorAction.conversationId);
        setOfficeNavigatorOpen(false);
        return;
      }
      if (navigatorAction?.type === 'close') {
        event.preventDefault();
        setOfficeNavigatorOpen(false);
        return;
      }
      if (event.defaultPrevented) return;
      if (event.key === 'Escape') {
        if (deliveryBoardOpen) {
          event.preventDefault();
          setDeliveryBoardOpen(false);
          return;
        }
        if (actionMenuAgentId) {
          event.preventDefault();
          handleAgentActionMenuChange(null);
          return;
        }
        if (chatOpen) {
          event.preventDefault();
          setChatOpen(false);
          return;
        }
        if (officeNavigatorOpen) {
          event.preventDefault();
          setOfficeNavigatorOpen(false);
          return;
        }
        if (taskBoardOpen) {
          event.preventDefault();
          setTaskBoardOpen(false);
          return;
        }
        if (reminderBoardOpen) {
          event.preventDefault();
          setReminderBoardOpen(false);
          return;
        }
        if (teamListOpen) {
          event.preventDefault();
          setTeamListOpen(false);
        }
        return;
      }
      if (isTextEditingElement(document.activeElement)) return;
      const dockAction = officeDockShortcutAction(event);
      if (dockAction !== 'none') {
        event.preventDefault();
        if (dockAction === 'team-list') {
          setChatOpen(false);
          setOfficeNavigatorOpen(false);
          setTaskBoardOpen(false);
          setReminderBoardOpen(false);
          setTeamListOpen((current) => !current);
          return;
        }
        setChatOpen(false);
        setOfficeNavigatorOpen(false);
        setTaskBoardOpen(false);
        setReminderBoardOpen(false);
        setTeamListOpen(false);
        if (dockAction === 'return-office') {
          if (companyOfficeConversation) {
            onSelectConversation(companyOfficeConversation.id);
          }
          return;
        }
        if (dockAction === 'company-chat') {
          openCurrentTeamChat();
          return;
        }
        if (dockAction === 'approval-center') {
          onOpenApprovalCenter();
          return;
        }
        onOpenCompanyManagement();
        return;
      }
      if (chatOpen || dialogueInputAgentId) return;
      const action = officeDialogueShortcutAction(event);
      if (action === 'none' || !nearbyDialogueAgentId) return;
      event.preventDefault();
      if (action === 'open-chat') {
        openAgentChat(nearbyDialogueAgentId);
        return;
      }
      openQuickAgentDialogue(nearbyDialogueAgentId);
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [actionMenuAgentId, chatOpen, companyOfficeConversation, deliveryBoardOpen, dialogueInputAgentId, handleAgentActionMenuChange, interactionDisabled, nearbyDialogueAgentId, officeNavigatorItems, officeNavigatorOpen, officeNavigatorSelectedId, onOpenApprovalCenter, onOpenCompanyManagement, onSelectConversation, openAgentChat, openCurrentTeamChat, openQuickAgentDialogue, reminderBoardOpen, taskBoardOpen, teamListOpen]);

  async function submitOfficeDialogue() {
    const agentId = dialogueInputAgentId || nearbyDialogueAgentId;
    const text = dialogueText.trim();
    if (!agentId || !text || dialogueSubmitting) return;
    const submitConversationId = officeSubmitConversationId(
      conversation?.id,
      companyOfficeConversation?.id,
      agentId,
      assistantFollower?.id,
    );
    setDialogueSubmitting(true);
    setDialogueError('');
    try {
      await onSubmitToAgent(agentId, text, [], submitConversationId, {
        source: 'text',
        pluginMentions: activePluginMentions(dialogueText, dialoguePluginMentions),
      });
      setDialogueText('');
      setDialoguePluginMentions([]);
      setDialogueInputAgentId(null);
    } catch {
      setDialogueError('消息没有发送成功，请稍后再试。');
    } finally {
      setDialogueSubmitting(false);
    }
  }

  function chairmanTodoDueAtValue() {
    if (!chairmanTodoDraft.dueAt) return undefined;
    const date = new Date(chairmanTodoDraft.dueAt);
    return Number.isNaN(date.getTime()) ? undefined : date.toISOString();
  }

  function resetChairmanTodoDraft() {
    setChairmanTodoEditingId(null);
    setChairmanTodoDraft({ title: '', detail: '', status: 'pending', priority: 'normal', assigneeEmployeeId: '', dueAt: '', tags: '' });
  }

  function openNewChairmanTodo() {
    resetChairmanTodoDraft();
    setChairmanTodoEditorOpen(true);
  }

  function closeChairmanTodoEditor() {
    setChairmanTodoEditorOpen(false);
    resetChairmanTodoDraft();
  }

  function closeChairmanTodoDrawer() {
    setTaskBoardOpen(false);
    closeChairmanTodoEditor();
  }

  function toggleChairmanTodoDrawer() {
    if (taskBoardOpen) {
      closeChairmanTodoDrawer();
      return;
    }
    setReminderBoardOpen(false);
    setTaskBoardOpen(true);
  }

  function closeReminderDrawer() {
    setReminderBoardOpen(false);
    if (!reminderSaving) {
      setReminderEditorOpen(false);
      setReminderFormErrors({});
      setReminderDraft(initialReminderDraft());
    }
  }

  function toggleReminderDrawer() {
    if (reminderBoardOpen) {
      closeReminderDrawer();
      return;
    }
    closeChairmanTodoDrawer();
    setReminderBoardOpen(true);
    onRefreshReminders().catch(() => setReminderError('提醒任务刷新失败，请稍后再试。'));
  }

  async function openNewReminder() {
    setReminderEditorOpen(true);
    setReminderFormErrors({});
    setReminderDraft(initialReminderDraft());
    setReminderEmployeesLoading(true);
    try {
      const employees = await listEmployees();
      const activeEmployees = employees.filter((employee) => employee.status === 'active' && employee.conversationId && employee.participantId);
      const currentTeamEmployee = activeEmployees.find((employee) => (
        employee.teamId === conversation?.teamId || employee.conversationId === conversation?.id
      ));
      const defaultTeamId = currentTeamEmployee
        ? (currentTeamEmployee.teamId || currentTeamEmployee.conversationId)
        : (activeEmployees[0]?.teamId || activeEmployees[0]?.conversationId || '');
      setReminderEmployees(employees);
      setReminderDraft((current) => ({ ...current, teamId: defaultTeamId, targetEmployeeId: '' }));
    } catch {
      setReminderError('员工列表加载失败，请稍后再试。');
    } finally {
      setReminderEmployeesLoading(false);
    }
  }

  function closeReminderEditor() {
    if (reminderSaving) return;
    setReminderEditorOpen(false);
    setReminderFormErrors({});
    setReminderDraft(initialReminderDraft());
  }

  async function submitReminder(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (reminderSaving) return;
    const errors: Record<string, string> = {};
    const message = reminderDraft.message.trim();
    if (!message) errors.message = '请输入提醒内容。';
    if (!reminderDraft.teamId) errors.team = '请选择所属团队。';
    if (!reminderDraft.targetEmployeeId) errors.target = '请选择提醒成员。';

    let scheduleType: ReminderTaskCreateInput['scheduleType'] = 'interval';
    let intervalSeconds: number | undefined;
    let cronExpression: string | undefined;
    let timeZone: string | undefined;
    if (reminderDraft.ruleMode === 'interval') {
      intervalSeconds = reminderIntervalSeconds(Number(reminderDraft.intervalValue), reminderDraft.intervalUnit);
      if (!intervalSeconds) errors.schedule = '间隔必须是大于 0 的整数。';
    } else if (reminderDraft.ruleMode === 'daily' || reminderDraft.ruleMode === 'weekly') {
      scheduleType = 'cron';
      cronExpression = reminderCalendarCron(reminderDraft.ruleMode, reminderDraft.calendarTime, reminderDraft.weekday);
      timeZone = 'Local';
      if (!cronExpression) errors.schedule = '请选择有效的提醒时间。';
    } else {
      scheduleType = 'cron';
      cronExpression = reminderDraft.cronExpression.trim();
      timeZone = reminderDraft.timeZone.trim() || 'Local';
      if (!cronExpression) errors.schedule = '请输入 Cron 表达式。';
    }
    const repeatCount = reminderRepeatCount(reminderDraft.repeatMode, Number(reminderDraft.repeatCount));
    if (repeatCount < 0) errors.repeat = '固定次数必须是大于 0 的整数。';
    if (Object.keys(errors).length > 0) {
      setReminderFormErrors(errors);
      return;
    }

    setReminderSaving(true);
    setReminderFormErrors({});
    try {
      await onCreateReminder({
        message,
        targetEmployeeId: reminderDraft.targetEmployeeId,
        scheduleType,
        intervalSeconds,
        cronExpression,
        timeZone,
        repeatCount,
      });
      setReminderEditorOpen(false);
      setReminderDraft(initialReminderDraft());
    } catch {
      setReminderError('提醒任务创建失败，请检查执行规则后再试。');
    } finally {
      setReminderSaving(false);
    }
  }

  function editChairmanTodo(todoId: string) {
    const todo = chairmanTodos.find((item) => item.id === todoId);
    if (!todo) return;
    setChairmanTodoEditingId(todo.id);
    setChairmanTodoDraft({
      title: todo.title,
      detail: todo.detail || '',
      status: todo.status === 'archived' ? 'pending' : todo.status || 'pending',
      priority: todo.priority || 'normal',
      assigneeEmployeeId: todo.assigneeEmployeeId || '',
      dueAt: todo.dueAt ? new Date(todo.dueAt).toISOString().slice(0, 16) : '',
      tags: (todo.tags || []).join('，'),
    });
    setChairmanTodoEditorOpen(true);
  }

  async function submitChairmanTodo(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const title = chairmanTodoDraft.title.trim();
    if (!title) {
      setChairmanTodoError('待办标题不能为空。');
      return;
    }
    const savingId = chairmanTodoEditingId || '__new__';
    setChairmanTodoSavingId(savingId);
    setChairmanTodoError('');
    try {
      const input = {
        title,
        detail: chairmanTodoDraft.detail.trim(),
        status: chairmanTodoDraft.status as 'pending' | 'in_progress' | 'blocked' | 'completed',
        priority: chairmanTodoDraft.priority as 'low' | 'normal' | 'high' | 'urgent',
        assigneeEmployeeId: chairmanTodoDraft.assigneeEmployeeId.trim(),
        tags: chairmanTodoDraft.tags.split(/[,，]/).map((tag) => tag.trim()).filter(Boolean),
        dueAt: chairmanTodoDueAtValue(),
      };
      if (chairmanTodoEditingId) {
        await onUpdateChairmanTodo(chairmanTodoEditingId, input);
      } else {
        await onCreateChairmanTodo(input);
      }
      closeChairmanTodoEditor();
    } catch {
      setChairmanTodoError('待办保存失败，请稍后再试。');
    } finally {
      setChairmanTodoSavingId(null);
    }
  }

  async function updateChairmanTodoStatus(todoId: string, status: 'pending' | 'completed') {
    setChairmanTodoSavingId(todoId);
    setChairmanTodoError('');
    try {
      await onUpdateChairmanTodo(todoId, { status });
    } catch {
      setChairmanTodoError('待办状态更新失败，请稍后再试。');
    } finally {
      setChairmanTodoSavingId(null);
    }
  }

  async function archiveChairmanTodo(todoId: string) {
    setChairmanTodoSavingId(todoId);
    setChairmanTodoError('');
    try {
      await onArchiveChairmanTodo(todoId);
    } catch {
      setChairmanTodoError('待办归档失败，请稍后再试。');
    } finally {
      setChairmanTodoSavingId(null);
    }
  }

  async function updateReminderTask(taskId: string, action: ReminderTaskAction) {
    setReminderTaskSavingId(taskId);
    setReminderError('');
    try {
      if (action === 'pause') {
        await onPauseReminder(taskId);
      } else if (action === 'resume') {
        await onResumeReminder(taskId);
      } else if (action === 'archive') {
        await onArchiveReminder(taskId);
      } else {
        await onCancelReminder(taskId);
      }
    } catch {
      setReminderError('提醒任务更新失败，请稍后再试。');
    } finally {
      setReminderTaskSavingId(null);
    }
  }

  function handleDialogueKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    event.stopPropagation();
    if (event.nativeEvent.isComposing) return;
    if (dialoguePluginPickerOpen) {
      if (event.key === 'Escape') {
        event.preventDefault();
        closeDialoguePluginPicker();
        return;
      }
      if (event.key === 'ArrowDown') {
        event.preventDefault();
        setDialoguePluginIndex((current) => Math.min(current + 1, Math.max(dialoguePluginCandidates.length - 1, 0)));
        return;
      }
      if (event.key === 'ArrowUp') {
        event.preventDefault();
        setDialoguePluginIndex((current) => Math.max(current - 1, 0));
        return;
      }
      const candidate = dialoguePluginCandidates[dialoguePluginIndex];
      if ((event.key === 'Enter' || event.key === 'Tab') && candidate) {
        event.preventDefault();
        selectDialoguePlugin(candidate);
        return;
      }
    }
    if (event.key === 'Escape') {
      event.preventDefault();
      closeOfficeDialogueInput();
      return;
    }
    if (event.key !== 'Enter') return;
    if (event.shiftKey || event.altKey || event.metaKey) {
      return;
    }
    event.preventDefault();
    submitOfficeDialogue().catch(() => undefined);
  }

  useEffect(() => {
    const host = hostRef.current;
    if (!host) return;
    setSceneReady(false);
    gameRef.current?.destroy(true);
    host.replaceChildren();
    const scene = new OfficeScene({
      data,
      officeKind,
      officeNavigatorOpen,
      bubbleBaselineKey: `${officeKind}:${activeConversationId || ''}`,
      backgroundStyle: officeBackgroundStyle,
      timePeriod: officeTimePeriod,
      selectedAgentId,
      taskText: task,
      layout: officeLayout,
      amenityLayout: activeAmenityLayout,
      mailEvents,
      onReady: handleSceneReady,
      onAgentActionMenuChange: handleAgentActionMenuChange,
      onHoverAgent: setHoveredAgentId,
      onNearbyDialogueTargetChange: setNearbyDialogueAgentId,
      onOpenDialogueInput: openQuickAgentDialogue,
      onOpenAgentChat: openAgentChat,
      onOpenTaskBoard: () => setDeliveryBoardOpen(true),
      onOpenOfficeNavigator: () => setOfficeNavigatorOpen(true),
      onCloseOfficeNavigator: () => setOfficeNavigatorOpen(false),
      onAgentMove: handleAgentMove,
    });
    sceneRef.current = scene;
    const game = new Phaser.Game({
      type: Phaser.CANVAS,
      parent: host,
      width: host.clientWidth,
      height: host.clientHeight,
      backgroundColor: '#12161d',
      pixelArt: true,
      roundPixels: true,
      input: {
        keyboard: {
          capture: [],
        },
      },
      scale: {
        mode: Phaser.Scale.RESIZE,
        parent: host,
        width: '100%',
        height: '100%',
      },
      scene,
    });
    const canvas = game.canvas || host.querySelector('canvas');
    canvas?.classList.add('pixel-office-canvas');
    gameRef.current = game;
    return () => {
      game.destroy(true);
      gameRef.current = null;
      sceneRef.current = null;
    };
  }, []);

  useEffect(() => {
    if (!gameRef.current) return;
    gameRef.current.input.enabled = !interactionDisabled;
  }, [interactionDisabled]);

  useEffect(() => {
    sceneRef.current?.refresh({
      data,
      officeKind,
      officeNavigatorOpen,
      bubbleBaselineKey: `${officeKind}:${activeConversationId || ''}`,
      backgroundStyle: officeBackgroundStyle,
      timePeriod: officeTimePeriod,
      selectedAgentId,
      taskText: task,
      layout: officeLayout,
      amenityLayout: activeAmenityLayout,
      mailEvents,
      onReady: handleSceneReady,
      onAgentActionMenuChange: handleAgentActionMenuChange,
      onHoverAgent: setHoveredAgentId,
      onNearbyDialogueTargetChange: setNearbyDialogueAgentId,
      onOpenDialogueInput: openQuickAgentDialogue,
      onOpenAgentChat: openAgentChat,
      onOpenTaskBoard: () => setDeliveryBoardOpen(true),
      onOpenOfficeNavigator: () => setOfficeNavigatorOpen(true),
      onCloseOfficeNavigator: () => setOfficeNavigatorOpen(false),
      onAgentMove: handleAgentMove,
    });
  }, [activeAmenityLayout, activeConversationId, data, handleAgentActionMenuChange, handleAgentMove, mailEvents, officeBackgroundStyle, officeKind, officeLayout, officeNavigatorOpen, officeTimePeriod, openAgentChat, openQuickAgentDialogue, selectedAgentId, task]);

  return (
    <main className="pixel-office-page" data-decoration-theme={decorationTheme} aria-label="像素办公室团队场景">
      <div className="pixel-office-stage" ref={hostRef} />
      <section className="pixel-office-time-card" aria-label={`当前时间 ${officeTimeText} ${OFFICE_TIME_PERIOD_LABELS[officeTimePeriod]}`}>
        <img className="pixel-office-time-icon" src="/assets/ui/time-clock-icon.png" alt="" aria-hidden="true" />
        <span className="pixel-office-time-copy">
          <strong>{officeTimeText}</strong>
          <span>{OFFICE_TIME_PERIOD_LABELS[officeTimePeriod]}</span>
        </span>
      </section>
      {officeNameplateTitle && (
        <section className={`pixel-office-company-card company ${officeKind === 'company' ? 'company-mode' : 'team-mode'}`} aria-label={officeKind === 'company' ? '公司名称' : '项目团队'}>
          <img className="pixel-office-company-nameplate" src={officeNameplateSrc} alt="" aria-hidden="true" />
          <span className="pixel-office-company-copy">
            <strong>{officeNameplateTitle}</strong>
            <span>{officeNameplateSubtitle}</span>
          </span>
        </section>
      )}
      <div className={sceneReady ? 'pixel-office-loading ready' : 'pixel-office-loading'} aria-hidden={sceneReady}>
        <div className="pixel-office-loading-window">
          <div className="pixel-office-loading-title">
            <span className="pixel-office-loading-lights"><i /><i /><i /></span>
            正在布置办公室
          </div>
          <div className="pixel-office-loading-room">
            <i className="pixel-office-loading-desk" />
            <i className="pixel-office-loading-desk" />
            <i className="pixel-office-loading-desk" />
            <i className="pixel-office-loading-runner" />
          </div>
          <div className="pixel-office-loading-bar"><span /></div>
          <div className="pixel-office-loading-status">搬进桌椅 / 打开灯光 / 同步团队</div>
        </div>
      </div>
      <nav className="pixel-office-quick-actions" aria-label="办公室辅助入口">
        {showReturnToOffice && companyOfficeConversation && (
          <button type="button" onClick={() => onSelectConversation(companyOfficeConversation.id)} title="回到办公室 (O)">
            <kbd className="pixel-office-shortcut-key">O</kbd>
            <span>回到办公室</span>
          </button>
        )}
        <button type="button" onClick={() => setTeamListOpen(true)} title="团队列表 (G)">
          <kbd className="pixel-office-shortcut-key">G</kbd>
          <img src="/assets/ui-icons/pixel-office-actions/team-list.png" alt="" aria-hidden="true" />
          <span>团队列表</span>
        </button>
        <button className="pixel-office-approval-action" type="button" onClick={onOpenApprovalCenter} title="审批中心 (A)">
          <kbd className="pixel-office-shortcut-key">A</kbd>
          <img src="/assets/ui-icons/pixel-office-actions/project-management.png" alt="" aria-hidden="true" />
          <span>审批中心</span>
          <NoticeBadge count={permissionPendingCount} label={`${permissionPendingCount} 项待审批`} />
        </button>
      </nav>
      <nav className="pixel-office-control-dock" aria-label="办公室功能入口">
        {pixelOfficeDockEntries(officeKind).map((entry) => {
          if (entry.id === 'company-communication') {
            if (officeKind === 'team') {
              const totalCommunicationUnread = activeTeamUnread + externalCommunicationUnreadCount;
              return renderDockButton(entry.id, openCurrentTeamChat, entry.title, entry.description, entry.iconSrc, totalCommunicationUnread, totalCommunicationUnread > 0 ? `${totalCommunicationUnread} 条未读` : undefined);
            }
            return renderDockButton(entry.id, onOpenCompanyChat, entry.title, entry.description, entry.iconSrc, companyCommunicationUnread + externalCommunicationUnreadCount);
          }
          if (entry.id === 'delivery-board') {
            return renderDockButton(entry.id, () => setDeliveryBoardOpen(true), entry.title, entry.description, entry.iconSrc);
          }
          return renderDockButton(entry.id, onOpenCompanyManagement, entry.title, entry.description, entry.iconSrc);
        })}
      </nav>
      {officeVoiceState !== 'idle' && (
        <aside className={`pixel-office-voice-status ${officeVoiceState}`} aria-live="polite">
          <span aria-hidden="true" />
          {officeVoiceState === 'recording' && (
            <div className="pixel-office-voice-meter" aria-hidden="true">
              {OFFICE_VOICE_METER_BARS.map((bar, index) => (
                <i key={index} style={{ transform: `scaleY(${0.18 + officeVoiceLevel * bar})` }} />
              ))}
            </div>
          )}
          <strong>{officeVoiceState === 'recording' ? '正在接收语音' : '正在转写语音'}</strong>
          <em>{officeVoiceState === 'recording' ? (officeVoiceSource === 'always_on' ? '停顿后自动发送给秘书' : '松开空格后发送给秘书') : '识别完成后自动发送给秘书'}</em>
        </aside>
      )}
      {officeVoiceState === 'idle' && officeVoiceNotice && (
        <aside className="pixel-office-voice-status notice" aria-live="polite">
          <span aria-hidden="true" />
          <strong>没有识别到语音内容</strong>
          <em>{officeVoiceNotice}</em>
        </aside>
      )}
      {officeVoiceState === 'idle' && !officeVoiceNotice && officeSpeechNotice && (
        <aside className="pixel-office-voice-status notice" aria-live="polite">
          <span aria-hidden="true" />
          <strong>语音播报失败</strong>
          <em>{officeSpeechNotice}</em>
        </aside>
      )}
      {officeVoiceState === 'idle' && !officeVoiceNotice && !officeSpeechNotice && officeSpeechState !== 'idle' && (
        <aside className={`pixel-office-voice-status ${officeSpeechState}`} aria-live="polite">
          <span aria-hidden="true" />
          <strong>{officeSpeechState === 'loading' ? '正在生成秘书语音' : '秘书正在播报'}</strong>
          <em>{officeSpeechState === 'loading' ? '稍等片刻' : '新的秘书回复已转成语音'}</em>
        </aside>
      )}
      {officeVoiceError && (
        <div className="prompt-editor-backdrop">
          <section className="config-editor-dialog settings-notice-dialog" aria-label="语音功能失败">
            <div className="prompt-editor-header">
              <div>
                <h3>语音功能失败</h3>
                <span>办公室语音</span>
              </div>
              <button className="ghost-button" type="button" onClick={() => setOfficeVoiceError('')}>
                关闭
              </button>
            </div>
            <div className="config-editor-body settings-notice-body">
              <p>{officeVoiceError}</p>
            </div>
            <div className="prompt-editor-actions">
              <button className="primary-button" type="button" onClick={() => setOfficeVoiceError('')}>
                知道了
              </button>
            </div>
          </section>
        </div>
      )}
      {teamListOpen && (
        <aside className="pixel-office-team-panel" aria-label="团队列表">
          <header>
            <strong>团队列表</strong>
            <button type="button" onClick={() => setTeamListOpen(false)} aria-label="关闭团队列表">×</button>
          </header>
          <div className="pixel-office-team-list">
            <button
              className="pixel-office-create-team-button"
              type="button"
              onClick={() => {
                setTeamListOpen(false);
                onCreateConversation();
              }}
            >
              创建团队
            </button>
            {teamConversations.length === 0 && <p>还没有团队。</p>}
            {projectGroups.map((group) => (
              <section className="pixel-office-team-group" key={group.workspacePath || group.projectName}>
                <div className="pixel-office-team-group-title">
                  <strong>{group.projectName}</strong>
                  <span>{group.conversations.length} 个团队</span>
                </div>
                <div className="pixel-office-team-group-items">
                  {group.conversations.map((item) => {
                    const active = item.id === activeConversationId;
                    return (
                      <article className={active ? 'active' : ''} key={item.id}>
                        <button
                          type="button"
                          onClick={() => {
                            onSelectConversation(item.id);
                            setTeamListOpen(false);
                          }}
                        >
                          <strong>{officeTeamName(item)}</strong>
                          <span>{officeRelativeTime(item.updatedAt)}</span>
                          <em>{officeTeamMeta(item)}</em>
                          <NoticeBadge count={messageNoticeSummary?.byConversation?.[item.id] || 0} />
                        </button>
                        <button
                          type="button"
                          className="pixel-office-team-delete"
                          onClick={(event) => {
                            event.stopPropagation();
                            onDeleteConversation(item.id);
                          }}
                          aria-label={`删除团队 ${officeTeamName(item)}`}
                          title="删除团队"
                        >
                          ×
                        </button>
                      </article>
                    );
                  })}
                </div>
              </section>
            ))}
          </div>
        </aside>
      )}
      {officeNavigatorOpen && (
        <aside className="pixel-office-navigator-modal" aria-label="办公室导航">
          <section className="pixel-office-navigator-card">
            <header>
              <strong>门口导航</strong>
              <button type="button" onClick={() => setOfficeNavigatorOpen(false)} aria-label="关闭办公室导航">×</button>
            </header>
            <p className="pixel-office-navigator-hint">离开门口会自动收起。</p>
            <div className="pixel-office-navigator-list">
              {companyOfficeConversation && (
                <button
                  type="button"
                  ref={(node) => {
                    if (node) officeNavigatorButtonRefs.current.set(companyOfficeConversation.id, node);
                    else officeNavigatorButtonRefs.current.delete(companyOfficeConversation.id);
                  }}
                  className={[
                    companyOfficeConversation.id === activeConversationId ? 'active' : '',
                    companyOfficeConversation.id === officeNavigatorSelectedId ? 'selected' : '',
                  ].filter(Boolean).join(' ')}
                  aria-selected={companyOfficeConversation.id === officeNavigatorSelectedId}
                  onFocus={() => setOfficeNavigatorSelectedId(companyOfficeConversation.id)}
                  onClick={() => {
                    onSelectConversation(companyOfficeConversation.id);
                    setOfficeNavigatorOpen(false);
                  }}
                >
                  <strong>董事长办公室</strong>
                  <span>公司中枢 / 通讯 / 管理</span>
                </button>
              )}
              {teamConversations.length === 0 && <p>还没有团队。</p>}
              {projectGroups.map((group) => (
                <section key={group.workspacePath || group.projectName}>
                  <div className="pixel-office-navigator-group">{group.projectName}</div>
                  {group.conversations.map((item) => (
                    <button
                      type="button"
                      ref={(node) => {
                        if (node) officeNavigatorButtonRefs.current.set(item.id, node);
                        else officeNavigatorButtonRefs.current.delete(item.id);
                      }}
                      className={[
                        item.id === activeConversationId ? 'active' : '',
                        item.id === officeNavigatorSelectedId ? 'selected' : '',
                      ].filter(Boolean).join(' ')}
                      key={item.id}
                      aria-selected={item.id === officeNavigatorSelectedId}
                      onFocus={() => setOfficeNavigatorSelectedId(item.id)}
                      onClick={() => {
                        onSelectConversation(item.id);
                        setOfficeNavigatorOpen(false);
                      }}
                    >
                      <strong>{officeTeamName(item)}</strong>
                      <span>{officeTeamMeta(item)}</span>
                      <NoticeBadge count={messageNoticeSummary?.byConversation?.[item.id] || 0} />
                    </button>
                  ))}
                </section>
              ))}
              <button
                type="button"
                className="pixel-office-navigator-create"
                onClick={() => {
                  setOfficeNavigatorOpen(false);
                  onCreateConversation();
                }}
              >
                创建团队
              </button>
            </div>
          </section>
        </aside>
      )}
      {showChairmanTodoDrawer && (
        <aside className={`pixel-office-todo-drawer${taskBoardOpen ? ' open' : ''}`} aria-label="董事长待办边缘列表">
          <button
            type="button"
            className="pixel-office-todo-handle"
            aria-expanded={taskBoardOpen}
            aria-label={taskBoardOpen ? '收起董事长待办' : '展开董事长待办'}
            onClick={toggleChairmanTodoDrawer}
          >
            <PixelOfficeEdgeIcon kind="todo" count={activeChairmanTodoCount} />
            <strong>待办</strong>
          </button>
          {taskBoardOpen && (
            <section className="pixel-office-task-panel">
          <header className="pixel-office-task-header">
            <div>
              <span>董事长待办</span>
              <strong>{activeChairmanTodoCount} 项待处理</strong>
            </div>
            <div className="pixel-office-task-header-actions">
              <button type="button" onClick={openNewChairmanTodo}>新增待办</button>
              <button type="button" aria-label="收起董事长待办" onClick={closeChairmanTodoDrawer}>×</button>
            </div>
          </header>
          <p>
            {chairmanTodosLoading
              ? '正在读取待办...'
              : urgentChairmanTodoCount > 0
                ? `紧急 ${urgentChairmanTodoCount} 项 · 当前：${chairmanTodoHeadline}`
                : chairmanTodoHeadline}
          </p>
          <div className="pixel-office-task-filters">
            <select
              aria-label="筛选待办状态"
              value={chairmanTodoFilters.status}
              onChange={(event) => setChairmanTodoFilters((current) => ({ ...current, status: event.target.value as ChairmanTodoFilters['status'] }))}
            >
              <option value="all">全部状态</option>
              <option value="pending">待处理</option>
              <option value="in_progress">处理中</option>
              <option value="blocked">受阻</option>
              <option value="completed">已完成</option>
            </select>
            <select
              aria-label="筛选待办优先级"
              value={chairmanTodoFilters.priority}
              onChange={(event) => setChairmanTodoFilters((current) => ({ ...current, priority: event.target.value as ChairmanTodoFilters['priority'] }))}
            >
              <option value="all">全部优先级</option>
              <option value="urgent">紧急</option>
              <option value="high">高</option>
              <option value="normal">普通</option>
              <option value="low">低</option>
            </select>
            <select
              aria-label="筛选负责人"
              value={chairmanTodoFilters.assigneeEmployeeId}
              onChange={(event) => setChairmanTodoFilters((current) => ({ ...current, assigneeEmployeeId: event.target.value }))}
            >
              <option value="">全部负责人</option>
              {chairmanTodoAssignees.map((employeeId) => (
                <option key={employeeId} value={employeeId}>{employeeId}</option>
              ))}
            </select>
          </div>
          <ul className="pixel-office-task-list">
            {visibleChairmanTodos.length === 0 && (
              <li className="empty">暂无匹配待办</li>
            )}
            {visibleChairmanTodos.map((todo) => (
              <li key={todo.id} className={`priority-${todo.priority} status-${todo.status}`}>
                <div>
                  <strong>{todo.title}</strong>
                  <span>{todo.detail || '没有补充说明'}</span>
                  <em>
                    {todo.status === 'completed' ? '已完成' : todo.status === 'in_progress' ? '处理中' : todo.status === 'blocked' ? '受阻' : '待处理'}
                    {' · '}
                    {todo.priority === 'urgent' ? '紧急' : todo.priority === 'high' ? '高优先级' : todo.priority === 'low' ? '低优先级' : '普通优先级'}
                    {todo.assigneeEmployeeId ? ` · 负责人 ${todo.assigneeEmployeeId}` : ''}
                    {todo.dueAt ? ` · 截止 ${new Date(todo.dueAt).toLocaleString('zh-CN', { hour12: false })}` : ''}
                  </em>
                </div>
                <div className="pixel-office-task-actions">
                  <button type="button" onClick={() => editChairmanTodo(todo.id)} disabled={chairmanTodoSavingId === todo.id}>编辑</button>
                  {todo.status === 'completed' ? (
                    <button type="button" onClick={() => updateChairmanTodoStatus(todo.id, 'pending')} disabled={chairmanTodoSavingId === todo.id}>重开</button>
                  ) : (
                    <button type="button" onClick={() => updateChairmanTodoStatus(todo.id, 'completed')} disabled={chairmanTodoSavingId === todo.id}>完成</button>
                  )}
                  <button type="button" onClick={() => archiveChairmanTodo(todo.id)} disabled={chairmanTodoSavingId === todo.id}>归档</button>
                </div>
              </li>
            ))}
          </ul>
            </section>
          )}
        </aside>
      )}
      {showChairmanTodoDrawer && (
        <aside className={`pixel-office-todo-drawer pixel-office-reminder-drawer${reminderBoardOpen ? ' open' : ''}`} aria-label="定时提醒边缘列表">
          <button
            type="button"
            className="pixel-office-todo-handle"
            aria-expanded={reminderBoardOpen}
            aria-label={reminderBoardOpen ? '收起定时提醒' : '展开定时提醒'}
            onClick={toggleReminderDrawer}
          >
            <PixelOfficeEdgeIcon kind="reminder" count={visibleReminderTaskCount} />
            <strong>定时</strong>
          </button>
          {reminderBoardOpen && (
            <section className="pixel-office-task-panel">
              <header className="pixel-office-task-header">
                <div>
                  <span>定时提醒</span>
                  <strong>{visibleReminderTaskCount} 项提醒</strong>
                </div>
                <div className="pixel-office-task-header-actions">
                  <button type="button" className="pixel-office-reminder-new-button" onClick={() => openNewReminder().catch(() => undefined)}>
                    ＋ 新建
                  </button>
                  <button type="button" onClick={() => onRefreshReminders().catch(() => setReminderError('提醒任务刷新失败，请稍后再试。'))} disabled={reminderTasksLoading}>
                    {reminderTasksLoading ? '刷新中...' : '刷新'}
                  </button>
                  <button type="button" aria-label="收起定时提醒" onClick={closeReminderDrawer}>×</button>
                </div>
              </header>
              <p>
                {reminderTasksLoading
                  ? '正在读取提醒...'
                  : reminderTaskHeadline}
              </p>
              <ul className="pixel-office-task-list pixel-office-reminder-list">
                {reminderTasks.length === 0 && (
                  <li className="empty pixel-office-reminder-empty">
                    <span>暂无提醒任务</span>
                    <button type="button" onClick={() => openNewReminder().catch(() => undefined)}>＋ 新建第一条提醒</button>
                  </li>
                )}
                {reminderTasks.map((task) => (
                  <li key={task.id} className={`status-${task.status}`}>
                    <div>
                      <strong>{task.message || '未命名提醒'}</strong>
                      <span>
                        {reminderTaskStatusLabel(task.status)}
                        {' · '}
                        {reminderTaskScheduleLabel(task)}
                        {' · '}
                        下次 {task.nextRemindAt ? new Date(task.nextRemindAt).toLocaleString('zh-CN', { hour12: false }) : '未设置'}
                      </span>
                      <em>
                        {task.targetEmployeeId ? `目标员工 ${task.targetEmployeeId}` : `目标 Agent ${task.targetAgentId}`}
                      </em>
                    </div>
                    <div className="pixel-office-task-actions">
                      {reminderTaskActionLabels(task).map((action) => (
                        <button
                          key={action}
                          type="button"
                          onClick={() => updateReminderTask(task.id, action)}
                          disabled={reminderTaskSavingId === task.id}
                        >
                          {action === 'pause' ? '暂停' : action === 'resume' ? '恢复' : action === 'archive' ? '关闭' : '取消'}
                        </button>
                      ))}
                    </div>
                  </li>
                ))}
              </ul>
            </section>
          )}
        </aside>
      )}
      {showChairmanTodoDrawer && reminderBoardOpen && reminderEditorOpen && (
        <div className="pixel-office-task-editor-backdrop pixel-office-reminder-editor-backdrop" role="presentation" onMouseDown={closeReminderEditor}>
          <form
            className="pixel-office-task-form pixel-office-task-editor pixel-office-reminder-editor"
            role="dialog"
            aria-modal="true"
            aria-labelledby="pixel-office-reminder-editor-title"
            onSubmit={submitReminder}
            onMouseDown={(event) => event.stopPropagation()}
          >
            <header>
              <div>
                <span>定时提醒</span>
                <strong id="pixel-office-reminder-editor-title">新建提醒任务</strong>
              </div>
              <button type="button" aria-label="关闭新建提醒" onClick={closeReminderEditor} disabled={reminderSaving}>×</button>
            </header>

            <label className="pixel-office-reminder-field">
              <span>提醒内容</span>
              <textarea
                ref={reminderMessageRef}
                value={reminderDraft.message}
                onChange={(event) => setReminderDraft((current) => ({ ...current, message: event.target.value }))}
                placeholder="例如：检查今日发布进度，并整理风险项"
                aria-invalid={Boolean(reminderFormErrors.message)}
                disabled={reminderSaving}
              />
              {reminderFormErrors.message && <em>{reminderFormErrors.message}</em>}
            </label>

            <section className="pixel-office-reminder-target-grid" aria-label="提醒对象">
              <label className="pixel-office-reminder-field">
                <span>所属团队</span>
                <select
                  value={reminderDraft.teamId}
                  onChange={(event) => setReminderDraft((current) => ({ ...current, teamId: event.target.value, targetEmployeeId: '' }))}
                  aria-invalid={Boolean(reminderFormErrors.team)}
                  disabled={reminderSaving || reminderEmployeesLoading}
                >
                  <option value="">{reminderEmployeesLoading ? '正在读取团队...' : '请选择团队'}</option>
                  {reminderTeams.map((team) => <option key={team.id} value={team.id}>{team.name}</option>)}
                </select>
                {reminderFormErrors.team && <em>{reminderFormErrors.team}</em>}
              </label>
              <label className="pixel-office-reminder-field">
                <span>提醒成员</span>
                <select
                  value={reminderDraft.targetEmployeeId}
                  onChange={(event) => setReminderDraft((current) => ({ ...current, targetEmployeeId: event.target.value }))}
                  aria-invalid={Boolean(reminderFormErrors.target)}
                  disabled={reminderSaving || reminderEmployeesLoading || !reminderDraft.teamId}
                >
                  <option value="">请选择团队成员</option>
                  {reminderTeamEmployees.map((employee) => (
                    <option key={employee.id} value={employee.id}>
                      {employee.name} · {employee.title || '员工'} · {employee.id}
                    </option>
                  ))}
                </select>
                {reminderFormErrors.target && <em>{reminderFormErrors.target}</em>}
              </label>
            </section>

            <fieldset className="pixel-office-reminder-rule">
              <legend>执行规则</legend>
              <div className="pixel-office-reminder-rule-tabs" role="tablist" aria-label="执行规则类型">
                {([
                  ['interval', '固定间隔'],
                  ['daily', '每天'],
                  ['weekly', '每周'],
                  ['cron', '高级 Cron'],
                ] as const).map(([mode, label]) => (
                  <button
                    key={mode}
                    type="button"
                    className={reminderDraft.ruleMode === mode ? 'active' : ''}
                    aria-pressed={reminderDraft.ruleMode === mode}
                    onClick={() => setReminderDraft((current) => ({ ...current, ruleMode: mode }))}
                    disabled={reminderSaving}
                  >
                    {label}
                  </button>
                ))}
              </div>
              {reminderDraft.ruleMode === 'interval' && (
                <div className="pixel-office-reminder-inline-fields">
                  <span>每隔</span>
                  <input
                    type="number"
                    min="1"
                    step="1"
                    value={reminderDraft.intervalValue}
                    onChange={(event) => setReminderDraft((current) => ({ ...current, intervalValue: event.target.value }))}
                    aria-label="提醒间隔数值"
                    aria-invalid={Boolean(reminderFormErrors.schedule)}
                    disabled={reminderSaving}
                  />
                  <select
                    value={reminderDraft.intervalUnit}
                    onChange={(event) => setReminderDraft((current) => ({ ...current, intervalUnit: event.target.value as ReminderIntervalUnit }))}
                    aria-label="提醒间隔单位"
                    disabled={reminderSaving}
                  >
                    <option value="seconds">秒</option>
                    <option value="minutes">分钟</option>
                    <option value="hours">小时</option>
                    <option value="days">天</option>
                  </select>
                  <span>提醒一次</span>
                </div>
              )}
              {(reminderDraft.ruleMode === 'daily' || reminderDraft.ruleMode === 'weekly') && (
                <div className="pixel-office-reminder-inline-fields">
                  {reminderDraft.ruleMode === 'weekly' && (
                    <select
                      value={reminderDraft.weekday}
                      onChange={(event) => setReminderDraft((current) => ({ ...current, weekday: event.target.value }))}
                      aria-label="每周提醒日期"
                      disabled={reminderSaving}
                    >
                      <option value="1">周一</option>
                      <option value="2">周二</option>
                      <option value="3">周三</option>
                      <option value="4">周四</option>
                      <option value="5">周五</option>
                      <option value="6">周六</option>
                      <option value="0">周日</option>
                    </select>
                  )}
                  <input
                    type="time"
                    value={reminderDraft.calendarTime}
                    onChange={(event) => setReminderDraft((current) => ({ ...current, calendarTime: event.target.value }))}
                    aria-label="日历提醒时间"
                    aria-invalid={Boolean(reminderFormErrors.schedule)}
                    disabled={reminderSaving}
                  />
                  <span>系统本地时区</span>
                </div>
              )}
              {reminderDraft.ruleMode === 'cron' && (
                <div className="pixel-office-reminder-cron-fields">
                  <label className="pixel-office-reminder-field">
                    <span>Cron 表达式</span>
                    <input
                      value={reminderDraft.cronExpression}
                      onChange={(event) => setReminderDraft((current) => ({ ...current, cronExpression: event.target.value }))}
                      placeholder="0 0 9 * * *"
                      aria-invalid={Boolean(reminderFormErrors.schedule)}
                      disabled={reminderSaving}
                    />
                  </label>
                  <label className="pixel-office-reminder-field">
                    <span>时区</span>
                    <input
                      value={reminderDraft.timeZone}
                      onChange={(event) => setReminderDraft((current) => ({ ...current, timeZone: event.target.value }))}
                      placeholder="Local 或 Asia/Shanghai"
                      disabled={reminderSaving}
                    />
                  </label>
                </div>
              )}
              {reminderFormErrors.schedule && <em className="pixel-office-reminder-field-error">{reminderFormErrors.schedule}</em>}
            </fieldset>

            <fieldset className="pixel-office-reminder-repeat">
              <legend>重复方式</legend>
              <div>
                {([
                  ['once', '仅 1 次'],
                  ['count', '固定次数'],
                  ['forever', '一直重复'],
                ] as const).map(([mode, label]) => (
                  <label key={mode} className={reminderDraft.repeatMode === mode ? 'active' : ''}>
                    <input
                      type="radio"
                      name="reminder-repeat-mode"
                      value={mode}
                      checked={reminderDraft.repeatMode === mode}
                      onChange={() => setReminderDraft((current) => ({ ...current, repeatMode: mode }))}
                      disabled={reminderSaving}
                    />
                    <span>{label}</span>
                  </label>
                ))}
                {reminderDraft.repeatMode === 'count' && (
                  <input
                    type="number"
                    min="1"
                    step="1"
                    value={reminderDraft.repeatCount}
                    onChange={(event) => setReminderDraft((current) => ({ ...current, repeatCount: event.target.value }))}
                    aria-label="提醒固定次数"
                    aria-invalid={Boolean(reminderFormErrors.repeat)}
                    disabled={reminderSaving}
                  />
                )}
              </div>
              {reminderFormErrors.repeat && <em className="pixel-office-reminder-field-error">{reminderFormErrors.repeat}</em>}
            </fieldset>

            <div className="pixel-office-reminder-summary" aria-live="polite">
              <span>任务预览</span>
              <strong>{reminderDraftSummary}</strong>
            </div>
            <div className="pixel-office-task-editor-actions pixel-office-reminder-editor-actions">
              <button type="button" onClick={closeReminderEditor} disabled={reminderSaving}>取消</button>
              <button type="submit" disabled={reminderSaving || reminderEmployeesLoading}>
                {reminderSaving ? '创建中...' : '创建提醒'}
              </button>
            </div>
          </form>
        </div>
      )}
      {showChairmanTodoDrawer && taskBoardOpen && chairmanTodoEditorOpen && (
        <div className="pixel-office-task-editor-backdrop" role="presentation">
          <form className="pixel-office-task-form pixel-office-task-editor" onSubmit={submitChairmanTodo}>
            <header>
              <div>
                <span>董事长待办</span>
                <strong>{chairmanTodoEditingId ? '编辑待办' : '新增待办'}</strong>
              </div>
              <button type="button" aria-label="关闭待办编辑" onClick={closeChairmanTodoEditor}>×</button>
            </header>
            <input
              value={chairmanTodoDraft.title}
              onChange={(event) => setChairmanTodoDraft((current) => ({ ...current, title: event.target.value }))}
              placeholder="新增待办标题"
              aria-label="新增待办标题"
            />
            <textarea
              value={chairmanTodoDraft.detail}
              onChange={(event) => setChairmanTodoDraft((current) => ({ ...current, detail: event.target.value }))}
              placeholder="补充说明"
              aria-label="待办补充说明"
            />
            <div>
              <select
                value={chairmanTodoDraft.status}
                onChange={(event) => setChairmanTodoDraft((current) => ({ ...current, status: event.target.value }))}
                aria-label="待办状态"
              >
                <option value="pending">待处理</option>
                <option value="in_progress">处理中</option>
                <option value="blocked">受阻</option>
                <option value="completed">已完成</option>
              </select>
              <select
                value={chairmanTodoDraft.priority}
                onChange={(event) => setChairmanTodoDraft((current) => ({ ...current, priority: event.target.value }))}
                aria-label="待办优先级"
              >
                <option value="normal">普通</option>
                <option value="high">高</option>
                <option value="urgent">紧急</option>
                <option value="low">低</option>
              </select>
              <input
                value={chairmanTodoDraft.assigneeEmployeeId}
                onChange={(event) => setChairmanTodoDraft((current) => ({ ...current, assigneeEmployeeId: event.target.value }))}
                placeholder="负责人工号"
                aria-label="待办负责人工号"
              />
            </div>
            <div>
              <input
                type="datetime-local"
                value={chairmanTodoDraft.dueAt}
                onChange={(event) => setChairmanTodoDraft((current) => ({ ...current, dueAt: event.target.value }))}
                aria-label="待办截止时间"
              />
              <input
                value={chairmanTodoDraft.tags}
                onChange={(event) => setChairmanTodoDraft((current) => ({ ...current, tags: event.target.value }))}
                placeholder="标签，用逗号分隔"
                aria-label="待办标签"
              />
            </div>
            <div className="pixel-office-task-editor-actions">
              <button type="submit" disabled={chairmanTodoSavingId === (chairmanTodoEditingId || '__new__')}>
                {chairmanTodoSavingId === (chairmanTodoEditingId || '__new__') ? '保存中...' : chairmanTodoEditingId ? '保存修改' : '新增待办'}
              </button>
              <button type="button" onClick={closeChairmanTodoEditor} disabled={chairmanTodoSavingId === (chairmanTodoEditingId || '__new__')}>
                取消
              </button>
            </div>
          </form>
        </div>
      )}
      {chairmanTodoError && (
        <div className="prompt-editor-backdrop">
          <section className="config-editor-dialog settings-notice-dialog" aria-label="待办操作失败">
            <div className="prompt-editor-header">
              <div>
                <h3>待办操作失败</h3>
                <span>董事长待办</span>
              </div>
              <button className="ghost-button" type="button" onClick={() => setChairmanTodoError('')}>
                关闭
              </button>
            </div>
            <div className="config-editor-body settings-notice-body">
              <p>{chairmanTodoError}</p>
            </div>
            <div className="prompt-editor-actions">
              <button className="primary-button" type="button" onClick={() => setChairmanTodoError('')}>
                知道了
              </button>
            </div>
          </section>
        </div>
      )}
      {reminderError && (
        <div className="prompt-editor-backdrop">
          <section className="config-editor-dialog settings-notice-dialog" role="alertdialog" aria-modal="true" aria-label="提醒任务操作失败">
            <div className="prompt-editor-header">
              <div>
                <h3>提醒任务操作失败</h3>
                <span>定时提醒</span>
              </div>
              <button className="ghost-button" type="button" onClick={() => setReminderError('')}>关闭</button>
            </div>
            <div className="config-editor-body settings-notice-body">
              <p>{reminderError}</p>
            </div>
            <div className="prompt-editor-actions">
              <button className="primary-button" type="button" onClick={() => setReminderError('')}>知道了</button>
            </div>
          </section>
        </div>
      )}
      {actionMenuDatum && actionMenuActions.length > 0 && !dialogueInputAgentId && !chatOpen && (
        <aside
          ref={actionMenuRef}
          className="pixel-office-agent-menu"
          aria-label={`${agentName(actionMenuDatum.agent)} 的操作菜单`}
          onPointerDown={(event) => {
            event.stopPropagation();
            sceneRef.current?.suppressAgentActionMenuForPointer();
          }}
          onKeyDown={(event) => {
            event.stopPropagation();
            if (event.key !== 'Escape') return;
            event.preventDefault();
            handleAgentActionMenuChange(null);
          }}
        >
          <span className="pixel-office-agent-menu-name">{agentName(actionMenuDatum.agent)}</span>
          <div>
            {actionMenuActions.map((action, index) => (
              <button
                key={action}
                ref={index === 0 ? actionMenuFirstButtonRef : undefined}
                type="button"
                onPointerDownCapture={(event) => {
                  event.stopPropagation();
                  if (event.button !== 0 || !event.isPrimary) return;
                  event.preventDefault();
                  sceneRef.current?.suppressAgentActionMenuForPointer();
                  runAgentMenuAction(action);
                }}
                onClick={(event) => {
                  event.stopPropagation();
                  if (event.detail !== 0) return;
                  runAgentMenuAction(action);
                }}
              >
                {pixelOfficeAgentMenuActionLabel(action)}
              </button>
            ))}
          </div>
        </aside>
      )}
      {nearbyDialogueDatum && showNearbyDialogueHint && (
        <aside className="pixel-office-dialogue-hint" aria-live="polite">
          <strong>{agentName(nearbyDialogueDatum.agent)}</strong>
          <span>Enter 快聊 · Cmd/Alt+Enter 发送消息 · X 教育</span>
        </aside>
      )}
      {dialogueInputAgentId && dialogueTargetDatum && !chatOpen && (
        <form
          className="pixel-office-dialogue-input"
          onSubmit={(event) => {
            event.preventDefault();
            submitOfficeDialogue().catch(() => undefined);
          }}
        >
          <label htmlFor="pixel-office-dialogue-text">
            和 {agentName(dialogueTargetDatum.agent)} 说
          </label>
          {dialoguePluginPickerOpen && (
            <div className="pixel-office-plugin-picker" role="listbox" aria-label="插件">
              <strong>插件</strong>
              {dialoguePluginCandidates.length > 0 ? dialoguePluginCandidates.map((candidate, index) => (
                <button
                  className={index === dialoguePluginIndex ? 'active' : ''}
                  key={candidate.kind === 'plugin' ? `plugin-${candidate.plugin.id}` : `skill-${candidate.skill.name}`}
                  onMouseDown={(event) => {
                    event.preventDefault();
                    selectDialoguePlugin(candidate);
                  }}
                  role="option"
                  aria-selected={index === dialoguePluginIndex}
                  type="button"
                >
                  <span>{candidate.plugin.name.trim().slice(0, 1).toUpperCase()}</span>
                  <b>{candidate.label}</b>
                  <small>{candidate.kind === 'plugin' ? '插件' : 'Skill'}</small>
                </button>
              )) : <em>没有匹配的已安装插件</em>}
            </div>
          )}
          <textarea
            id="pixel-office-dialogue-text"
            ref={dialogueInputRef}
            value={dialogueText}
            onChange={(event) => changeDialogueText(event.target.value, event.target.selectionStart)}
            onKeyDown={handleDialogueKeyDown}
            placeholder="输入消息"
            rows={2}
            autoFocus
            disabled={dialogueSubmitting}
          />
          {dialogueError && <p>{dialogueError}</p>}
          <div>
            <button type="button" onClick={closeOfficeDialogueInput} disabled={dialogueSubmitting}>取消</button>
            <button type="submit" disabled={dialogueSubmitting || !dialogueText.trim()}>
              {dialogueSubmitting ? '发送中' : '发送'}
            </button>
          </div>
        </form>
      )}
      {chatOpen && (
        <section className="pixel-office-chat-overlay" aria-label="动画会话聊天界面">
          <header className="pixel-office-chat-header">
            <div>
              <strong>{chatTitle}</strong>
            </div>
            <button type="button" onClick={() => setChatOpen(false)}>返回办公室</button>
          </header>
          <div className="pixel-office-chat-body">
            <aside className="pixel-office-chat-agent-card" aria-label="当前员工">
              <div className="pixel-office-chat-agent-window" />
              <div className="pixel-office-chat-agent-nameplate">
                <strong>{chatName}</strong>
                <span>{chatRole}</span>
                <em>{chatStatus}</em>
              </div>
              <img
                alt={`${chatName} 的形象`}
                className="pixel-office-chat-agent-sprite"
                src={chatAgentSpriteSrc}
              />
              <dl>
                <div>
                  <dt>当前工作</dt>
                  <dd>{chatWork}</dd>
                </div>
                <div>
                  <dt>Agent Token</dt>
                  <dd>{chatTokenText}</dd>
                </div>
                <div>
                  <dt>活动数量</dt>
                  <dd>{chatActivityText}</dd>
                </div>
              </dl>
            </aside>
            <section
              className="pixel-office-chat-panel"
              aria-label="员工聊天记录"
              onClick={(event) => event.stopPropagation()}
              onPointerDown={(event) => event.stopPropagation()}
            >
              {chatPanel}
            </section>
          </div>
        </section>
      )}
      <TeamTaskBoard
        open={deliveryBoardOpen}
        accessScope="company"
        conversation={conversation}
        conversations={conversations}
        onClose={() => setDeliveryBoardOpen(false)}
      />
    </main>
  );
}
