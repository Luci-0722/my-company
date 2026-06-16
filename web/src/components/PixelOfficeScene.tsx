import { useCallback, useEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from 'react';
import { officeDialogueShortcutAction } from '../utils/keyboardShortcuts';
import { normalizeOfficeBackgroundStyle } from '../utils/officeBackgroundStyles';
import type { TeamHomeTab } from './TeamHome';
import {
  COMPANY_OFFICE_AMENITY_LAYOUT,
  FIXED_OFFICE_AMENITY_LAYOUT,
  OfficeScene,
  OFFICE_TIME_PERIOD_LABELS,
  OFFICE_SPEECH_BUBBLE_MAX_AGE_MS,
  actorUsesSeatedWorkstation,
  agentChatSpriteSrc,
  agentName,
  agentRole,
  buildAgentData,
  buildCompanyDirectoryGroups,
  buildMailEvents,
  compactText,
  companyContactSpriteSrc,
  companyDirectoryGroupCount,
  companyDirectoryTotal,
  contactActivityCount,
  contactTokenText,
  currentTask,
  findCompanyDirectoryContact,
  findCompanyDirectoryContactByKey,
  firstCompanyDirectoryContact,
  groupConversationsByProject,
  isTextEditingElement,
  officeAgentsWithAssistantFollower,
  officeSubmitConversationId,
  officeDisplayRole,
  officeLayoutStorageKey,
  officeProjectName,
  officeRelativeTime,
  officeShouldShowTeamListEntry,
  officeTeamMeta,
  officeTeamName,
  readOfficeLayout,
  statusLabel,
  workstationState,
  writeOfficeLayout,
  type CompanyDirectoryContact,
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

function NoticeBadge({ count }: { count: number }) {
  if (count <= 0) {
    return null;
  }
  return <span className="notice-badge" aria-label={`${count} 条未读`}>{count > 99 ? '99+' : count}</span>;
}

type PixelOfficeDetailActionLabel = '回到座位' | '休息一下' | '发送消息';

export function pixelOfficeDetailActionLabels({
  isUser,
  usesSeatedWorkstation,
}: {
  isUser: boolean;
  usesSeatedWorkstation: boolean;
}): PixelOfficeDetailActionLabel[] {
  if (isUser) return [];
  return usesSeatedWorkstation ? ['回到座位', '休息一下', '发送消息'] : ['休息一下', '发送消息'];
}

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
  chatPanel,
  onSelectAgent,
  onCreateConversation,
  onSelectConversation,
  onSelectCompanyContact,
  companyChatOpen,
  onCompanyChatOpenChange,
  onOpenCompanyDirectory,
  onDeleteConversation,
  onOpenConsoleTab,
  onOpenCompanyManagement,
  onSubmitToAgent,
}: Props) {
  const hostRef = useRef<HTMLDivElement | null>(null);
  const gameRef = useRef<Phaser.Game | null>(null);
  const sceneRef = useRef<OfficeScene | null>(null);
  const [, setHoveredAgentId] = useState<string | null>(null);
  const [inspectedAgentId, setInspectedAgentId] = useState<string | null>(null);
  const [taskBoardOpen, setTaskBoardOpen] = useState(false);
  const [teamListOpen, setTeamListOpen] = useState(false);
  const [officeNavigatorOpen, setOfficeNavigatorOpen] = useState(false);
  const [chatOpen, setChatOpen] = useState(false);
  const [chatAgentId, setChatAgentId] = useState<string | null>(null);
  const [dialogueTargetAgentId, setDialogueTargetAgentId] = useState<string | null>(null);
  const [dialogueInputAgentId, setDialogueInputAgentId] = useState<string | null>(null);
  const [dialogueText, setDialogueText] = useState('');
  const [dialogueSubmitting, setDialogueSubmitting] = useState(false);
  const [dialogueError, setDialogueError] = useState('');
  const [expandedCompanyDirectoryKeys, setExpandedCompanyDirectoryKeys] = useState<Set<string>>(() => new Set());
  const [selectedCompanyContactKey, setSelectedCompanyContactKey] = useState<string | null>(null);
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
  const officeSelectedAgentId = inspectedAgentId || dialogueInputAgentId || dialogueTargetAgentId || '';
  const data = useMemo(
    () => buildAgentData(agents, officeKind, items, agentItemsById || {}, agentRunningRunById || {}, runningRunByAgent, officeSelectedAgentId, contextUsage, agentContextUsage, { speechFreshAfter }),
    [agentContextUsage, agentItemsById, agentRunningRunById, agents, contextUsage, items, officeKind, officeSelectedAgentId, runningRunByAgent, speechFreshAfter],
  );
  const mailEvents = useMemo(() => buildMailEvents(items), [items]);
  const inspectedDatum = data.find((item) => item.agent.id === inspectedAgentId) || null;
  const chatDatum = data.find((item) => item.agent.id === chatAgentId) || inspectedDatum;
  const dialogueTargetDatum = data.find((item) => item.agent.id === (dialogueInputAgentId || dialogueTargetAgentId)) || null;
  const dialogueInputRef = useRef<HTMLTextAreaElement | null>(null);
  const chatDatumIndex = chatDatum ? Math.max(0, data.findIndex((item) => item.agent.id === chatDatum.agent.id)) : 0;
  const chatAgentSpriteSrc = agentChatSpriteSrc(chatDatum, chatDatumIndex);
  const detailDatum = dialogueTargetDatum || inspectedDatum;
  const detailActionLabels = detailDatum
    ? pixelOfficeDetailActionLabels({
      isUser: detailDatum.isUser,
      usesSeatedWorkstation: actorUsesSeatedWorkstation(detailDatum),
    })
    : [];
  const task = currentTask(conversation, items);
  const projectGroups = useMemo(() => groupConversationsByProject(teamConversations), [teamConversations]);
  const companyDirectoryGroups = useMemo(() => buildCompanyDirectoryGroups(conversations), [conversations]);
  const assistantDirectoryGroup = companyDirectoryGroups.find((group) => group.key === '__assistant__') || null;
  const projectDirectoryGroups = companyDirectoryGroups.filter((group) => group.key !== '__assistant__');
  const fallbackCompanyContact = firstCompanyDirectoryContact(companyDirectoryGroups);
  const selectedCompanyContact = useMemo(() => {
    return findCompanyDirectoryContactByKey(companyDirectoryGroups, selectedCompanyContactKey)
      || findCompanyDirectoryContact(companyDirectoryGroups, activeConversationId, selectedAgentId)
      || fallbackCompanyContact;
  }, [activeConversationId, companyDirectoryGroups, fallbackCompanyContact, selectedAgentId, selectedCompanyContactKey]);
  const activeChatContact = companyChatOpen ? selectedCompanyContact : null;
  const chatTitle = activeChatContact
    ? `${agentName(activeChatContact.agent)} - ${activeChatContact.isGroup ? activeChatContact.teamName : activeChatContact.isAssistant ? '董事长助理' : agentRole(activeChatContact.agent)}`
    : chatDatum ? `${agentName(chatDatum.agent)} - ${agentRole(chatDatum.agent)}` : '会话聊天';
  const chatSpriteSrc = activeChatContact ? companyContactSpriteSrc(activeChatContact) : chatAgentSpriteSrc;
  const chatName = activeChatContact ? agentName(activeChatContact.agent) : chatDatum ? agentName(chatDatum.agent) : 'Agent';
  const chatRole = activeChatContact
    ? activeChatContact.isGroup ? `${activeChatContact.projectName} · ${activeChatContact.teamName}` : activeChatContact.isAssistant ? '董事长助理' : `${activeChatContact.teamName} · ${agentRole(activeChatContact.agent)}`
    : chatDatum ? agentRole(chatDatum.agent) : '成员';
  const chatStatus = activeChatContact
    ? activeChatContact.isGroup ? '团队群聊' : activeChatContact.isLeader ? '团队 leader' : activeChatContact.isAssistant ? '公司中枢' : '团队成员'
    : chatDatum ? `${statusLabel(chatDatum.status)} · ${chatDatum.mood}` : '等待指令';
  const chatWork = activeChatContact
    ? activeChatContact.isGroup ? `${activeChatContact.teamName} 的公开讨论频道` : activeChatContact.isAssistant ? '董事长助理' : `${activeChatContact.projectName} / ${activeChatContact.teamName}`
    : chatDatum?.work || '等待新的任务';
  const chatTokenText = activeChatContact
    ? activeChatContact.isGroup ? '群聊不统计个人 token' : contactTokenText(activeChatContact.agent, contextUsage, agentContextUsage)
    : chatDatum?.tokenText || '暂无 token';
  const chatActivityText = activeChatContact
    ? String(contactActivityCount(activeChatContact.agent, items))
    : String(chatDatum?.activityCount ?? 0);
  const displayCompanyName = companyName?.trim() || '';
  const currentTeamName = conversation ? officeTeamName(conversation) : '暂无团队';
  const currentProjectName = conversation ? officeProjectName(conversation.workspacePath || '') : '暂无项目';
  const officeNameplateTitle = officeKind === 'company' ? displayCompanyName : currentTeamName;
  const officeNameplateSubtitle = officeKind === 'company' ? '董事长办公室' : currentProjectName;

  useEffect(() => {
    setSceneEnteredAt(new Date());
  }, [activeConversationId, officeKind]);
  const officeNameplateSrc = officeKind === 'company' ? '/assets/ui/company-nameplate.png' : '/assets/ui/team-nameplate.png';
  const showReturnToOffice = Boolean(companyOfficeConversation && companyOfficeConversation.id !== activeConversationId);
  const companyDirectoryUnread = messageNoticeSummary?.byTarget?.reduce((total, target) => (
    target.targetType === 'agent' || target.targetType === 'group' || target.targetType === 'company_communication'
      ? total + target.count
      : total
  ), 0) || 0;
  const companyCommunicationUnread = companyDirectoryUnread || messageNoticeSummary?.companyCommunicationUnread || 0;
  const activeTeamUnread = conversation?.id ? messageNoticeSummary?.byConversation?.[conversation.id] || 0 : 0;
  const teamManagementUnread = activeTeamUnread || messageNoticeSummary?.teamManagementUnread || 0;
  const showTeamListEntry = officeShouldShowTeamListEntry(officeKind);
  const activeAmenityLayout = useMemo(() => {
    const baseLayout = officeKind === 'company' ? COMPANY_OFFICE_AMENITY_LAYOUT : FIXED_OFFICE_AMENITY_LAYOUT;
    return baseLayout.map((amenity) => ({
      ...amenity,
      position: officeLayout[amenity.instanceId] ?? amenity.position,
    }));
  }, [officeKind, officeLayout]);
  const taskItems = items
    .flatMap((item) => (item.kind === 'message' && item.role === 'user' ? [compactText(item.content, 34)] : []))
    .slice(-4);
  const activeAgentCount = data.filter((item) => item.status === 'running' || item.status === 'working').length;

  function openTeamChat() {
    onOpenConsoleTab('chat');
  }

  function renderDockButton(
    tabOrAction: TeamHomeTab | (() => void),
    title: string,
    description: string,
    status: string,
    iconSrc: string,
    noticeCount = 0,
  ) {
    const onClick = typeof tabOrAction === 'function' ? tabOrAction : () => onOpenConsoleTab(tabOrAction);
    return (
      <button type="button" onClick={onClick}>
        <img src={iconSrc} alt="" aria-hidden="true" />
        <span>{title}</span>
        <em>{description}</em>
        <strong>{status}</strong>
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
  const handleOpenDialogueInput = useCallback((agentId: string) => {
    setDialogueInputAgentId(agentId);
    setDialogueError('');
  }, []);

  function closeOfficeDialogueInput() {
    setDialogueInputAgentId(null);
    setDialogueError('');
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
    if (dialogueTargetAgentId !== dialogueInputAgentId) {
      closeOfficeDialogueInput();
      return;
    }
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
  }, [dialogueInputAgentId, dialogueTargetAgentId]);

  useEffect(() => {
    setOfficeLayout(readOfficeLayout(conversation?.id));
    setHoveredAgentId(null);
    setInspectedAgentId(null);
    setChatAgentId(null);
    setDialogueTargetAgentId(null);
    setDialogueInputAgentId(null);
    setDialogueText('');
    setDialogueError('');
    setChatOpen(false);
    setOfficeNavigatorOpen(false);
    setTaskBoardOpen(false);
    setTeamListOpen(false);
  }, [conversation?.id]);

  const openAgentChat = useCallback((agentId: string) => {
    const targetDatum = data.find((item) => item.agent.id === agentId);
    if (targetDatum?.isUser) return;
    const targetConversationId = officeSubmitConversationId(
      conversation?.id,
      companyOfficeConversation?.id,
      agentId,
      assistantFollower?.id,
    );
    onCompanyChatOpenChange(false);
    setChatAgentId(agentId);
    setInspectedAgentId(agentId);
    setChatOpen(true);
    focusOfficeChatComposer();
    window.setTimeout(() => onSelectAgent(agentId, targetConversationId), 0);
  }, [assistantFollower?.id, companyOfficeConversation?.id, conversation?.id, data, focusOfficeChatComposer, onCompanyChatOpenChange, onSelectAgent]);

  function openCompanyChat() {
    setChatOpen(false);
    onCompanyChatOpenChange(true);
    if (selectedCompanyContact) {
      setSelectedCompanyContactKey(selectedCompanyContact.key);
      onSelectCompanyContact(selectedCompanyContact.conversationId, selectedCompanyContact.agent.id);
    } else if (fallbackCompanyContact) {
      setSelectedCompanyContactKey(fallbackCompanyContact.key);
      onSelectCompanyContact(fallbackCompanyContact.conversationId, fallbackCompanyContact.agent.id);
    }
  }

  function closeCompanyChat() {
    onCompanyChatOpenChange(false);
    setSelectedCompanyContactKey(null);
    if (companyOfficeConversation) {
      onSelectConversation(companyOfficeConversation.id);
    }
  }

  useEffect(() => {
    const handleKeyDown = (event: globalThis.KeyboardEvent) => {
      if (event.defaultPrevented) return;
      if (event.key === 'Escape') {
        if (chatOpen) {
          event.preventDefault();
          setChatOpen(false);
          return;
        }
        if (companyChatOpen) {
          event.preventDefault();
          closeCompanyChat();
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
        if (teamListOpen) {
          event.preventDefault();
          setTeamListOpen(false);
        }
        return;
      }
      if (chatOpen || companyChatOpen || dialogueInputAgentId || isTextEditingElement(document.activeElement)) return;
      const action = officeDialogueShortcutAction(event);
      if (action === 'none' || !dialogueTargetAgentId) return;
      event.preventDefault();
      if (action === 'open-chat') {
        openAgentChat(dialogueTargetAgentId);
        return;
      }
      onSelectAgent(dialogueTargetAgentId);
      handleOpenDialogueInput(dialogueTargetAgentId);
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [chatOpen, companyChatOpen, dialogueInputAgentId, dialogueTargetAgentId, handleOpenDialogueInput, officeNavigatorOpen, openAgentChat, taskBoardOpen, teamListOpen]);

  async function submitOfficeDialogue() {
    const agentId = dialogueInputAgentId || dialogueTargetAgentId;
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
      await onSubmitToAgent(agentId, text, [], submitConversationId);
      setDialogueText('');
      setDialogueInputAgentId(null);
    } catch {
      setDialogueError('消息没有发送成功，请稍后再试。');
    } finally {
      setDialogueSubmitting(false);
    }
  }

  function handleDialogueKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    event.stopPropagation();
    if (event.key === 'Escape') {
      event.preventDefault();
      closeOfficeDialogueInput();
      return;
    }
    if (event.key !== 'Enter' || event.nativeEvent.isComposing) return;
    if (event.shiftKey || event.altKey || event.metaKey) {
      return;
    }
    event.preventDefault();
    submitOfficeDialogue().catch(() => undefined);
  }

  function toggleCompanyDirectoryKey(key: string) {
    setExpandedCompanyDirectoryKeys((current) => {
      const next = new Set(current);
      if (next.has(key)) {
        next.delete(key);
      } else {
        next.add(key);
      }
      return next;
    });
  }

  function renderCompanyContactButton(contact: CompanyDirectoryContact) {
    const active = selectedCompanyContact?.key === contact.key;
    const unread = noticeCountForTarget(contact.conversationId, contact.isGroup ? 'group' : 'agent', contact.agent.id);
    const contactKind = contact.isGroup ? 'group' : contact.isAssistant ? 'assistant' : 'person';
    return (
      <button
        type="button"
        className={[
          active ? 'active' : '',
          `company-contact-${contactKind}`,
        ].filter(Boolean).join(' ')}
        key={contact.key}
        onClick={() => {
          setSelectedCompanyContactKey(contact.key);
          onCompanyChatOpenChange(true);
          onSelectCompanyContact(contact.conversationId, contact.agent.id);
        }}
      >
        <img
          alt=""
          aria-hidden="true"
          className="pixel-office-company-contact-avatar"
          src={companyContactSpriteSrc(contact)}
        />
        <span className="pixel-office-company-contact-text">
          <strong>{agentName(contact.agent)}</strong>
          <span>{contact.isGroup ? contact.teamName : contact.isAssistant ? '董事长助理' : contact.teamName}</span>
        </span>
        <em>{contact.isGroup ? 'group' : contact.isLeader ? 'leader' : contact.isAssistant ? 'assistant' : agentRole(contact.agent)}</em>
        <NoticeBadge count={unread} />
      </button>
    );
  }

  function noticeCountForTarget(conversationId: string, targetType: 'agent' | 'group', targetId: string) {
    if (targetType === 'group') {
      return messageNoticeSummary?.conversationTargetUnread?.[conversationId] || 0;
    }
    return messageNoticeSummary?.conversationAgentTargetUnread?.[conversationId]?.[targetId] || 0;
  }

  function noticeCountForDirectoryTeam(team: { contacts: CompanyDirectoryContact[] }) {
    return team.contacts.reduce((total, contact) => (
      total + noticeCountForTarget(contact.conversationId, contact.isGroup ? 'group' : 'agent', contact.agent.id)
    ), 0);
  }

  function noticeCountForDirectoryGroup(group: { teams: { contacts: CompanyDirectoryContact[] }[] }) {
    return group.teams.reduce((total, team) => total + noticeCountForDirectoryTeam(team), 0);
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
      bubbleBaselineKey: `${officeKind}:${activeConversationId || ''}`,
      backgroundStyle: officeBackgroundStyle,
      timePeriod: officeTimePeriod,
      selectedAgentId,
      taskText: task,
      layout: officeLayout,
      amenityLayout: activeAmenityLayout,
      mailEvents,
      onReady: handleSceneReady,
      onSelectAgent,
      onInspectAgent: setInspectedAgentId,
      onHoverAgent: setHoveredAgentId,
      onDialogueTargetChange: setDialogueTargetAgentId,
      onOpenDialogueInput: handleOpenDialogueInput,
      onOpenAgentChat: openAgentChat,
      onOpenTaskBoard: () => setTaskBoardOpen(true),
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
    sceneRef.current?.refresh({
      data,
      officeKind,
      bubbleBaselineKey: `${officeKind}:${activeConversationId || ''}`,
      backgroundStyle: officeBackgroundStyle,
      timePeriod: officeTimePeriod,
      selectedAgentId,
      taskText: task,
      layout: officeLayout,
      amenityLayout: activeAmenityLayout,
      mailEvents,
      onReady: handleSceneReady,
      onSelectAgent,
      onInspectAgent: setInspectedAgentId,
      onHoverAgent: setHoveredAgentId,
      onDialogueTargetChange: setDialogueTargetAgentId,
      onOpenDialogueInput: handleOpenDialogueInput,
      onOpenAgentChat: openAgentChat,
      onOpenTaskBoard: () => setTaskBoardOpen(true),
      onOpenOfficeNavigator: () => setOfficeNavigatorOpen(true),
      onCloseOfficeNavigator: () => setOfficeNavigatorOpen(false),
      onAgentMove: handleAgentMove,
    });
  }, [activeAmenityLayout, activeConversationId, data, handleAgentMove, handleOpenDialogueInput, mailEvents, officeBackgroundStyle, officeKind, officeLayout, officeTimePeriod, onSelectAgent, openAgentChat, selectedAgentId, task]);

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
      {(showReturnToOffice && companyOfficeConversation) || showTeamListEntry ? (
        <nav className="pixel-office-quick-actions" aria-label="办公室辅助入口">
          {showReturnToOffice && companyOfficeConversation && (
            <button type="button" onClick={() => onSelectConversation(companyOfficeConversation.id)}>回到办公室</button>
          )}
          {showTeamListEntry && (
            <button type="button" onClick={() => setTeamListOpen(true)}>
              <img src="/assets/ui-icons/pixel-office-actions/team-list.png" alt="" aria-hidden="true" />
              <span>团队列表</span>
            </button>
          )}
        </nav>
      ) : null}
      <nav className="pixel-office-control-dock" aria-label="办公室功能入口">
        {officeKind !== 'company' && (
          <>
            {renderDockButton('overview', '项目管理', '状态 / 文件 / 终端', `${activeAgentCount} 人活跃`, '/assets/ui-icons/pixel-office-actions/project-management.png', teamManagementUnread)}
            {renderDockButton('chat', '聊天', '群聊 / 私聊', activeTeamUnread > 0 ? `${activeTeamUnread} 条未读` : '同步讨论', '/assets/ui-icons/pixel-office-actions/chat.png')}
          </>
        )}
        {officeKind === 'company' && (
          <>
            {renderDockButton(onOpenCompanyDirectory, '公司通讯', '助理 / 项目组 / 员工', `${companyDirectoryTotal(companyDirectoryGroups)} 个联系人`, '/assets/ui-icons/pixel-office-actions/company-communication.png', companyCommunicationUnread)}
            {renderDockButton(onOpenCompanyManagement, '公司管理', '模型 / 岗位 / 模版', '配置中心', '/assets/ui-icons/pixel-office-actions/company-management.png')}
          </>
        )}
      </nav>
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
                  className={companyOfficeConversation.id === activeConversationId ? 'active' : ''}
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
                      className={item.id === activeConversationId ? 'active' : ''}
                      key={item.id}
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
      {taskBoardOpen && (
        <aside className="pixel-office-task-panel">
          <button type="button" aria-label="关闭任务板" onClick={() => setTaskBoardOpen(false)}>×</button>
          <strong>当前任务</strong>
          <p>{task}</p>
          <ul>
            {(taskItems.length > 0 ? taskItems : ['等待新的任务']).map((item, index) => (
              <li key={`${item}-${index}`}>{item}</li>
            ))}
          </ul>
        </aside>
      )}
      {dialogueTargetDatum && !dialogueInputAgentId && !chatOpen && !companyChatOpen && (
        <aside className="pixel-office-dialogue-hint" aria-live="polite">
          <strong>{agentName(dialogueTargetDatum.agent)}</strong>
          <span>Enter 快聊 · Cmd/Alt+Enter 发送消息 · X 教育</span>
        </aside>
      )}
      {dialogueInputAgentId && dialogueTargetDatum && !chatOpen && !companyChatOpen && (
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
          <textarea
            id="pixel-office-dialogue-text"
            ref={dialogueInputRef}
            value={dialogueText}
            onChange={(event) => setDialogueText(event.target.value)}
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
      {detailDatum && (
        <aside className="pixel-office-detail" onPointerDown={(event) => event.stopPropagation()}>
          <strong>{agentName(detailDatum.agent)} - {officeDisplayRole(detailDatum)}</strong>
          {!detailDatum.isUser && <span>{statusLabel(detailDatum.status)} · {detailDatum.mood}</span>}
          <p>{detailDatum.work}</p>
          {!detailDatum.isUser && (
            <div className="pixel-office-menu-actions">
              {detailActionLabels.includes('回到座位') && (
                <button type="button" onClick={() => sceneRef.current?.commandActorReturnToDesk(detailDatum.agent.id)}>回到座位</button>
              )}
              {detailActionLabels.includes('休息一下') && (
                <button type="button" onClick={() => sceneRef.current?.commandActorTakeBreak(detailDatum.agent.id)}>休息一下</button>
              )}
              {detailActionLabels.includes('发送消息') && (
                <button
                  type="button"
                  onMouseDown={(event) => {
                    event.preventDefault();
                    event.stopPropagation();
                    openAgentChat(detailDatum.agent.id);
                  }}
                  onPointerDown={(event) => {
                    event.preventDefault();
                    event.stopPropagation();
                    openAgentChat(detailDatum.agent.id);
                  }}
                  onClick={(event) => {
                    event.preventDefault();
                    event.stopPropagation();
                    openAgentChat(detailDatum.agent.id);
                  }}
                >
                  发送消息
                </button>
              )}
            </div>
          )}
          {!detailDatum.isUser && (
            <dl>
              <div>
                <dt>Agent ID</dt>
                <dd>{detailDatum.agent.id}</dd>
              </div>
              <div>
                <dt>活动数量</dt>
                <dd>{detailDatum.activityCount}</dd>
              </div>
              <div>
                <dt>Agent Token</dt>
                <dd>{detailDatum.tokenText}</dd>
              </div>
            </dl>
          )}
        </aside>
      )}
      {(chatOpen || companyChatOpen) && (
        <section className={companyChatOpen ? 'pixel-office-chat-overlay company-directory-mode' : 'pixel-office-chat-overlay'} aria-label={companyChatOpen ? '公司通讯录' : '动画会话聊天界面'}>
          <header className="pixel-office-chat-header">
            <div>
              <strong>{companyChatOpen ? '公司通讯录' : chatTitle}</strong>
              {companyChatOpen && <span>{chatTitle}</span>}
            </div>
            <button type="button" onClick={() => (companyChatOpen ? closeCompanyChat() : setChatOpen(false))}>返回办公室</button>
          </header>
          <div className="pixel-office-chat-body">
            {companyChatOpen && (
              <aside className="pixel-office-company-directory" aria-label="公司成员">
                <header>
                  <strong>公司成员</strong>
                  <span>{companyDirectoryTotal(companyDirectoryGroups)} 个联系人</span>
                </header>
                {assistantDirectoryGroup && (
                  <div className="pixel-office-company-directory-pinned">
                    {assistantDirectoryGroup.teams.flatMap((team) => team.contacts).map((contact) => renderCompanyContactButton(contact))}
                  </div>
                )}
                <div className="pixel-office-company-directory-list">
                  {projectDirectoryGroups.map((group) => {
                    const projectExpanded = expandedCompanyDirectoryKeys.has(group.key);
                    const projectUnread = noticeCountForDirectoryGroup(group);
                    return (
                      <section key={group.key}>
                        <button
                          type="button"
                          className="pixel-office-company-directory-toggle project-toggle"
                          onClick={() => toggleCompanyDirectoryKey(group.key)}
                          aria-expanded={projectExpanded}
                        >
                          <strong>{group.label}</strong>
                          <span>{companyDirectoryGroupCount(group)}</span>
                          <NoticeBadge count={projectUnread} />
                        </button>
                        {projectExpanded && group.teams.map((team) => {
                          const teamExpanded = expandedCompanyDirectoryKeys.has(team.key);
                          const teamUnread = noticeCountForDirectoryTeam(team);
                          return (
                            <section key={team.key}>
                              <button
                                type="button"
                                className="pixel-office-company-directory-toggle team-toggle"
                                onClick={() => toggleCompanyDirectoryKey(team.key)}
                                aria-expanded={teamExpanded}
                              >
                                <strong>{team.label}</strong>
                                <span>{team.contacts.length}</span>
                                <NoticeBadge count={teamUnread} />
                              </button>
                              {teamExpanded && team.contacts.map((contact) => renderCompanyContactButton(contact))}
                            </section>
                          );
                        })}
                      </section>
                    );
                  })}
                </div>
              </aside>
            )}
            {!companyChatOpen && (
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
                  src={chatSpriteSrc}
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
            )}
            <section className="pixel-office-chat-panel" aria-label="员工聊天记录">
              {chatPanel}
            </section>
          </div>
        </section>
      )}
    </main>
  );
}
