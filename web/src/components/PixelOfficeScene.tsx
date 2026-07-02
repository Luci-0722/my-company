import { useCallback, useEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from 'react';
import { loadTextToSpeechSettings, streamSpeech, synthesizeSpeech, transcribeAudio } from '../api/client';
import { officeDialogueShortcutAction, officeDockShortcutAction, officeVoiceShortcutAction } from '../utils/keyboardShortcuts';
import { normalizeOfficeBackgroundStyle } from '../utils/officeBackgroundStyles';
import { createStreamingPcmPlayer, readPcmStream, splitSpeechTextForRealtime, type StreamingPcmPlayer } from '../utils/voicePlayback';
import { startWavVoiceRecording, submitTranscribedVoice, type VoiceRecordingSession } from '../utils/voiceTranscription';
import type { TeamHomeTab } from './TeamHome';
import { pixelOfficeNavigatorKeyAction, nextPixelOfficeNavigatorSelection, pixelOfficeDetailActionLabels, pixelOfficeDockEntries, pixelOfficeNavigatorItems } from './PixelOfficeScene.helpers';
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
  buildMailEvents,
  compactText,
  currentTask,
  groupConversationsByProject,
  isTextEditingElement,
  latestAgentSpeechEvent,
  officeAgentsWithAssistantFollower,
  officeSubmitConversationId,
  officeDisplayRole,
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

function officeTTSLog(stage: string, values: Record<string, unknown> = {}) {
  console.info('[office-tts]', stage, values);
}

function NoticeBadge({ count }: { count: number }) {
  if (count <= 0) {
    return null;
  }
  return <span className="notice-badge" aria-label={`${count} 条未读`}>{count > 99 ? '99+' : count}</span>;
}

export { pixelOfficeDetailActionLabels, pixelOfficeDockEntries } from './PixelOfficeScene.helpers';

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
  onOpenCompanyChat,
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
  const [officeNavigatorSelectedId, setOfficeNavigatorSelectedId] = useState<string | null>(null);
  const [chatOpen, setChatOpen] = useState(false);
  const [chatAgentId, setChatAgentId] = useState<string | null>(null);
  const [dialogueTargetAgentId, setDialogueTargetAgentId] = useState<string | null>(null);
  const [dialogueInputAgentId, setDialogueInputAgentId] = useState<string | null>(null);
  const [dialogueText, setDialogueText] = useState('');
  const [dialogueSubmitting, setDialogueSubmitting] = useState(false);
  const [dialogueError, setDialogueError] = useState('');
  const [officeVoiceState, setOfficeVoiceState] = useState<'idle' | 'recording' | 'transcribing'>('idle');
  const [officeSpeechState, setOfficeSpeechState] = useState<'idle' | 'loading' | 'playing'>('idle');
  const [officeSpeechEnabled, setOfficeSpeechEnabled] = useState(true);
  const [officeVoiceError, setOfficeVoiceError] = useState('');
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
  const officeVoiceSessionRef = useRef<VoiceRecordingSession | null>(null);
  const officeSpeechPlayedKeysRef = useRef(new Set<string>());
  const officeSpeechAudioRef = useRef<HTMLAudioElement | null>(null);
  const officeSpeechPlayerRef = useRef<StreamingPcmPlayer | null>(null);
  const officeSpeechObjectUrlRef = useRef('');
  const officeVoiceStateRef = useRef<'idle' | 'recording' | 'transcribing'>('idle');
  const officeVoiceSpaceDownRef = useRef(false);
  const officeVoiceStopRequestedRef = useRef(false);
  const officeNavigatorButtonRefs = useRef(new Map<string, HTMLButtonElement>());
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
  const teamManagementUnread = activeTeamUnread || messageNoticeSummary?.teamManagementUnread || 0;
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
  const officeVoiceAssistantId = officeVoiceAssistant?.id || '';
  const officeSpeechEvent = useMemo(() => {
    if (!officeVoiceAssistantId) {
      return { key: '', text: '' };
    }
    return latestAgentSpeechEvent(items, officeVoiceAssistantId);
  }, [items, officeVoiceAssistantId]);
  const officeSpeechKey = officeSpeechEvent.key;
  const officeSpeechText = officeSpeechEvent.text;
  const officeVoiceConversationId = companyOfficeConversation?.id || (conversation?.kind === 'company' ? conversation.id : undefined);

  useEffect(() => {
    officeVoiceStateRef.current = officeVoiceState;
  }, [officeVoiceState]);

  useEffect(() => {
    let cancelled = false;
    loadTextToSpeechSettings()
      .then((settings) => {
        if (!cancelled) {
          setOfficeSpeechEnabled(settings.enabled);
        }
      })
      .catch(() => {
        if (!cancelled) {
          setOfficeSpeechEnabled(true);
        }
      });
    return () => {
      cancelled = true;
    };
  }, []);

  const stopOfficeSpeechAudio = useCallback(() => {
    officeSpeechAudioRef.current?.pause();
    officeSpeechAudioRef.current = null;
    if (officeSpeechPlayerRef.current) {
      void officeSpeechPlayerRef.current.stop();
      officeSpeechPlayerRef.current = null;
    }
    if (officeSpeechObjectUrlRef.current) {
      URL.revokeObjectURL(officeSpeechObjectUrlRef.current);
      officeSpeechObjectUrlRef.current = '';
    }
    setOfficeSpeechState('idle');
  }, []);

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
    const shortcutHint = key === 'team-chat' || key === 'company-communication'
      ? 'C'
      : key === 'team-management' || key === 'company-management'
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
    officeVoiceSessionRef.current?.cancel();
    officeVoiceSessionRef.current = null;
    officeVoiceSpaceDownRef.current = false;
    officeVoiceStopRequestedRef.current = false;
    officeVoiceStateRef.current = 'idle';
    setOfficeVoiceState('idle');
    stopOfficeSpeechAudio();
    officeSpeechPlayedKeysRef.current = new Set();
    if (officeVoiceAssistant?.id) {
      const existingSpeech = latestAgentSpeechEvent(items, officeVoiceAssistant.id);
      if (existingSpeech.key) {
        officeSpeechPlayedKeysRef.current.add(existingSpeech.key);
      }
    }
    setOfficeVoiceError('');
    setChatOpen(false);
    setOfficeNavigatorOpen(false);
    setTaskBoardOpen(false);
    setTeamListOpen(false);
  }, [conversation?.id, officeVoiceAssistant?.id, stopOfficeSpeechAudio]);

  useEffect(() => {
    if (!officeSpeechEnabled) return;
    if (!officeVoiceAssistantId) return;
    if (!officeSpeechKey || !officeSpeechText || officeSpeechPlayedKeysRef.current.has(officeSpeechKey)) {
      return;
    }
    officeSpeechPlayedKeysRef.current.add(officeSpeechKey);
    let cancelled = false;
    setOfficeSpeechState('loading');
    let streamStarted = false;
    const startedAt = performance.now();
    officeTTSLog('start', {
      messageKey: officeSpeechKey,
      textChars: officeSpeechText.length,
      assistantId: officeVoiceAssistantId,
    });
    const elapsed = () => Math.round(performance.now() - startedAt);
    const playFallbackBlob = async () => {
      officeTTSLog('fallback.request', { elapsedMs: elapsed() });
      const blob = await synthesizeSpeech(splitSpeechTextForRealtime(officeSpeechText, 120).join(' '), officeVoiceAssistantId);
      if (cancelled) return;
      stopOfficeSpeechAudio();
      const objectUrl = URL.createObjectURL(blob);
      const audio = new Audio(objectUrl);
      officeSpeechObjectUrlRef.current = objectUrl;
      officeSpeechAudioRef.current = audio;
      audio.onended = () => {
        if (officeSpeechAudioRef.current === audio) {
          stopOfficeSpeechAudio();
        }
      };
      audio.onerror = () => {
        if (officeSpeechAudioRef.current === audio) {
          stopOfficeSpeechAudio();
          setOfficeVoiceError('秘书语音播放失败，请稍后再试。');
        }
      };
      setOfficeSpeechState('playing');
      officeTTSLog('fallback.play', { elapsedMs: elapsed(), blobBytes: blob.size });
      await audio.play();
    };
    (async () => {
      try {
        stopOfficeSpeechAudio();
        setOfficeSpeechState('loading');
        const speechParts = splitSpeechTextForRealtime(officeSpeechText);
        officeTTSLog('split', {
          elapsedMs: elapsed(),
          parts: speechParts.length,
          firstPartChars: speechParts[0]?.length || 0,
        });
        if (speechParts.length === 0) {
          stopOfficeSpeechAudio();
          return;
        }
        officeTTSLog('stream.request.first', { elapsedMs: elapsed() });
        const firstStream = await streamSpeech(speechParts[0], officeVoiceAssistantId);
        officeTTSLog('stream.response.first', {
          elapsedMs: elapsed(),
          sampleRate: firstStream.sampleRate,
        });
        if (cancelled) return;
        officeTTSLog('player.create.start', { elapsedMs: elapsed() });
        const player = await createStreamingPcmPlayer(firstStream.sampleRate);
        officeTTSLog('player.create.done', { elapsedMs: elapsed() });
        if (cancelled) {
          await player.stop();
          return;
        }
        officeSpeechPlayerRef.current = player;
        let chunkCount = 0;
        let byteCount = 0;
        const playPart = async (stream: ReadableStream<Uint8Array>) => {
          await readPcmStream(stream, async (chunk) => {
            if (cancelled) return;
            chunkCount += 1;
            byteCount += chunk.byteLength;
            streamStarted = true;
            setOfficeSpeechState('playing');
            if (chunkCount === 1) {
              officeTTSLog('stream.firstChunk', {
                elapsedMs: elapsed(),
                chunkBytes: chunk.byteLength,
              });
            }
            await player.push(chunk);
          });
        };
        await playPart(firstStream.stream);
        for (const [index, part] of speechParts.slice(1).entries()) {
          if (cancelled) return;
          officeTTSLog('stream.request.next', {
            elapsedMs: elapsed(),
            partIndex: index + 2,
            partChars: part.length,
          });
          const nextStream = await streamSpeech(part, officeVoiceAssistantId);
          await playPart(nextStream.stream);
        }
        officeTTSLog('stream.done', {
          elapsedMs: elapsed(),
          chunks: chunkCount,
          bytes: byteCount,
        });
        await player.waitUntilIdle();
        if (!cancelled && officeSpeechPlayerRef.current === player) {
          officeTTSLog('playback.done', { elapsedMs: elapsed() });
          stopOfficeSpeechAudio();
        }
      } catch (caught) {
        if (cancelled) return;
        officeTTSLog('error', {
          elapsedMs: elapsed(),
          streamStarted,
          message: caught instanceof Error ? caught.message : String(caught || ''),
        });
        if (!streamStarted) {
          try {
            await playFallbackBlob();
            return;
          } catch (fallbackCaught) {
            if (cancelled) return;
            stopOfficeSpeechAudio();
            setOfficeVoiceError(officeVoiceUserFacingError(fallbackCaught));
            return;
          }
        }
        stopOfficeSpeechAudio();
        setOfficeVoiceError(officeVoiceUserFacingError(caught));
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [officeSpeechEnabled, officeSpeechKey, officeSpeechText, officeVoiceAssistantId, stopOfficeSpeechAudio]);

  useEffect(() => stopOfficeSpeechAudio, [stopOfficeSpeechAudio]);

  const openAgentChat = useCallback((agentId: string) => {
    const targetDatum = data.find((item) => item.agent.id === agentId);
    if (targetDatum?.isUser) return;
    const targetConversationId = officeSubmitConversationId(
      conversation?.id,
      companyOfficeConversation?.id,
      agentId,
      assistantFollower?.id,
    );
    setChatAgentId(agentId);
    setInspectedAgentId(agentId);
    setChatOpen(true);
    onSelectAgent(agentId, targetConversationId);
    focusOfficeChatComposer();
  }, [assistantFollower?.id, companyOfficeConversation?.id, conversation?.id, data, focusOfficeChatComposer, onSelectAgent]);

  const openCurrentTeamChat = useCallback(() => {
    if (!activeConversationId) {
      onOpenCompanyChat();
      return;
    }
    setChatOpen(false);
    onOpenCompanyChat(activeConversationId, 'group');
  }, [activeConversationId, onOpenCompanyChat]);

  const finishOfficeVoiceRecording = useCallback(async () => {
    const session = officeVoiceSessionRef.current;
    if (!session) {
      return;
    }
    officeVoiceSessionRef.current = null;
    officeVoiceStateRef.current = 'transcribing';
    setOfficeVoiceState('transcribing');
    setOfficeVoiceError('');
    try {
      const assistant = officeVoiceAssistant;
      if (!assistant) {
        throw new Error('还没有可接收语音的秘书。');
      }
      const audio = await session.stop();
      const submitConversationId = officeSubmitConversationId(
        conversation?.id,
        officeVoiceConversationId,
        assistant.id,
        assistant.id,
      );
      await submitTranscribedVoice(audio, transcribeAudio, async (voiceText) => {
        await onSubmitToAgent(assistant.id, voiceText, [], submitConversationId);
      });
    } catch (caught) {
      setOfficeVoiceError(officeVoiceUserFacingError(caught));
    } finally {
      officeVoiceStateRef.current = 'idle';
      setOfficeVoiceState('idle');
      officeVoiceStopRequestedRef.current = false;
      officeVoiceSpaceDownRef.current = false;
    }
  }, [conversation?.id, officeVoiceAssistant, officeVoiceConversationId, onSubmitToAgent]);

  const startOfficeVoiceRecording = useCallback(async () => {
    if (officeVoiceStateRef.current !== 'idle') {
      return;
    }
    if (!officeVoiceAssistant) {
      setOfficeVoiceError('还没有可接收语音的秘书。');
      officeVoiceSpaceDownRef.current = false;
      officeVoiceStopRequestedRef.current = false;
      return;
    }
    officeVoiceStateRef.current = 'recording';
    setOfficeVoiceState('recording');
    setOfficeVoiceError('');
    try {
      const session = await startWavVoiceRecording();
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
      setOfficeVoiceError(officeVoiceUserFacingError(caught));
    }
  }, [finishOfficeVoiceRecording, officeVoiceAssistant]);

  useEffect(() => {
    const voiceShortcutBlocked = () => Boolean(chatOpen || officeNavigatorOpen || taskBoardOpen || teamListOpen || dialogueInputAgentId);
    const handleKeyDown = (event: globalThis.KeyboardEvent) => {
      const action = officeVoiceShortcutAction(event, {
        isTextEditing: isTextEditingElement(document.activeElement),
        blockedByOverlay: voiceShortcutBlocked(),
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
  }, [chatOpen, dialogueInputAgentId, finishOfficeVoiceRecording, officeNavigatorOpen, startOfficeVoiceRecording, taskBoardOpen, teamListOpen]);

  useEffect(() => () => {
    officeVoiceSessionRef.current?.cancel();
    officeVoiceSessionRef.current = null;
  }, []);

  useEffect(() => {
    const handleKeyDown = (event: globalThis.KeyboardEvent) => {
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
          setTeamListOpen((current) => !current);
          return;
        }
        setChatOpen(false);
        setOfficeNavigatorOpen(false);
        setTaskBoardOpen(false);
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
        onOpenCompanyManagement();
        return;
      }
      if (chatOpen || dialogueInputAgentId) return;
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
  }, [chatOpen, companyOfficeConversation, dialogueInputAgentId, dialogueTargetAgentId, handleOpenDialogueInput, officeNavigatorItems, officeNavigatorOpen, officeNavigatorSelectedId, onOpenCompanyManagement, onSelectConversation, openAgentChat, openCurrentTeamChat, taskBoardOpen, teamListOpen]);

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
  }, [activeAmenityLayout, activeConversationId, data, handleAgentMove, handleOpenDialogueInput, mailEvents, officeBackgroundStyle, officeKind, officeLayout, officeNavigatorOpen, officeTimePeriod, onSelectAgent, openAgentChat, selectedAgentId, task]);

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
      </nav>
      <nav className="pixel-office-control-dock" aria-label="办公室功能入口">
        {pixelOfficeDockEntries(officeKind).map((entry) => {
          if (entry.id === 'team-chat') {
            return renderDockButton(entry.id, openCurrentTeamChat, entry.title, entry.description, entry.iconSrc, activeTeamUnread, activeTeamUnread > 0 ? `${activeTeamUnread} 条未读` : undefined);
          }
          if (entry.id === 'company-communication') {
            return renderDockButton(entry.id, onOpenCompanyChat, entry.title, entry.description, entry.iconSrc, companyCommunicationUnread);
          }
          if (entry.id === 'company-management') {
            return renderDockButton(entry.id, onOpenCompanyManagement, entry.title, entry.description, entry.iconSrc);
          }
          return renderDockButton(entry.id, 'overview', entry.title, entry.description, entry.iconSrc, teamManagementUnread);
        })}
      </nav>
      {officeVoiceState !== 'idle' && (
        <aside className={`pixel-office-voice-status ${officeVoiceState}`} aria-live="polite">
          <span aria-hidden="true" />
          <strong>{officeVoiceState === 'recording' ? '正在接收语音' : '正在转写语音'}</strong>
          <em>{officeVoiceState === 'recording' ? '松开空格后发送给秘书' : '识别完成后自动发送给秘书'}</em>
        </aside>
      )}
      {officeVoiceState === 'idle' && officeSpeechState !== 'idle' && (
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
      {dialogueTargetDatum && !dialogueInputAgentId && !chatOpen && (
        <aside className="pixel-office-dialogue-hint" aria-live="polite">
          <strong>{agentName(dialogueTargetDatum.agent)}</strong>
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
                <dt>员工 ID</dt>
                <dd>{detailDatum.agent.employeeId || '未分配'}</dd>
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
    </main>
  );
}
