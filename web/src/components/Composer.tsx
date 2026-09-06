import { ChangeEvent, ClipboardEvent, FormEvent, Fragment, KeyboardEvent, useCallback, useEffect, useId, useMemo, useRef, useState, type CSSProperties, type MouseEvent as ReactMouseEvent, type PointerEvent as ReactPointerEvent, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { listPluginMentions, listSkills, readDesktopClipboardFiles, streamingTranscriptionSocketURL } from '../api/client';
import type { ImageAttachment, LocalFileAttachment, MessageAttachment, MessageSubmitOptions, ModelOption, PermissionGrantScope, PermissionRecord, PermissionResource, PluginMentionCatalog, SkillOption, ToolPermissionMode } from '../types/events';
import { employeeModelOptionValue, employeeModelSupportsReasoningEffort, employeeReasoningEffortLabel } from './EmployeeManagementPanel.helpers';
import { readComposerDraft, writeComposerDraft, type ComposerDraft } from '../utils/composerDrafts';
import { composerVoiceShortcutAction } from '../utils/keyboardShortcuts';
import { SLASH_COMMANDS, slashCommandsForPicker } from '../utils/composerSlashCommands';
import { activePluginMentions, candidateMention, candidateToken, pluginMentionCandidates, pluginMentionTrigger, reconcilePluginMentionBindings, type PluginMentionCandidate, type PluginMentionTrigger } from '../utils/pluginMentions';
import { isEmptyVoiceInputError, isVoiceStartAbortError, startStreamingVoiceTranscription, type StreamingVoiceSession } from '../utils/voiceTranscription';

type Props = {
  disabled: boolean;
  running: boolean;
  showSlashCommands?: boolean;
  draftKey?: string;
  workspacePath?: string;
  toolPermissionMode: ToolPermissionMode;
  pendingPermissionCount: number;
  pendingPermissions: PermissionRecord[];
  queuedMessages?: ComposerQueueItem[];
  contextUsage: ContextUsage | null;
  currentModel?: string;
  configuredModel?: string;
  reasoningEffort?: string;
  defaultModel?: string;
  defaultReasoningEffort?: string;
  modelOptions?: ModelOption[];
  modelConfigurationDisabled?: boolean;
  onModelConfigChange?: (modelName: string, reasoningEffort: string) => Promise<void>;
  onToolPermissionModeChange: (mode: ToolPermissionMode) => void;
  onApprovePermission: (permissionId: string, scope: PermissionGrantScope) => Promise<void>;
  onRejectPermission: (permissionId: string) => Promise<void>;
  onSendQueuedNow?: (messageId: string) => void;
  onRemoveQueuedMessage?: (messageId: string) => void;
  onMoveQueuedMessage?: (messageId: string, offset: -1 | 1) => void;
  speechControl?: ReactNode;
  suggestions?: string[];
  onCancel: () => void;
  onSubmit: (text: string, attachments: MessageAttachment[], options?: MessageSubmitOptions) => Promise<void>;
};

export function composerSuggestionText(current: string, suggestion: string) {
  const text = current.trimEnd();
  return text ? `${text}\n${suggestion}` : suggestion;
}

export function appendVoiceTranscript(current: string, transcript: string) {
  const next = transcript.trim();
  if (!next) return current;
  if (!current.trim()) return next;
  return `${current.trimEnd()}\n${next}`;
}

export function composerVoiceErrorMessage(caught: unknown) {
  if (isEmptyVoiceInputError(caught)) return '';
  return caught instanceof Error ? caught.message : String(caught || '实时语音识别失败，请稍后重试');
}

export function composerPrimaryAction(running: boolean, hasDraftContent: boolean): 'stop' | 'send' {
  return running && !hasDraftContent ? 'stop' : 'send';
}

export function composerSuggestionsKey(suggestions: string[]) {
  return suggestions.join('\u0000');
}

export function formatComposerAttachmentSize(bytes: number) {
  if (!Number.isFinite(bytes) || bytes <= 0) return '0 B';
  if (bytes < 1024) return `${Math.round(bytes)} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(bytes < 10 * 1024 ? 1 : 0)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(bytes < 10 * 1024 * 1024 ? 1 : 0)} MB`;
}

export function permissionArgumentsText(record?: PermissionRecord) {
  const args = record?.request.toolCall.arguments || {};
  return Object.keys(args).length > 0 ? JSON.stringify(args, null, 2) : '无参数';
}

export function permissionArgumentsPreview(record?: PermissionRecord) {
  const args = record?.request.toolCall.arguments || {};
  const text = Object.entries(args).map(([key, value]) => {
    const rendered = typeof value === 'string' ? value : JSON.stringify(value);
    return `${key}: ${rendered}`;
  }).join(' · ');
  if (!text) return '无参数';
  return [...text].length > 140 ? `${[...text].slice(0, 140).join('')}…` : text;
}

export function permissionResourceText(resource: PermissionResource) {
  if (resource.kind === 'filesystem') {
    const operation = resource.access === 'write' ? '写入' : '读取';
    return `${operation}${resource.recursive ? '目录' : '路径'}：${resource.path || '未知路径'}`;
  }
  if (resource.kind === 'network') return `访问网络：${resource.domain || '未知域名'}`;
  return `执行工具：${resource.tool || '未知工具'}`;
}

export type ComposerQueueItem = {
  id: string;
  text: string;
  attachments: MessageAttachment[];
  status: 'queued' | 'sending' | 'sent' | 'failed';
  error?: string;
};

export type ContextUsage = {
  input: number;
  output: number;
  cacheRead?: number;
  contextWindow: number;
  tokensLeft: number;
  tokensLeftPercent: number;
  usageKind?: 'model_turn' | 'context_compression';
  preTokens?: number;
  postTokens?: number;
  summarizedMessageCount?: number;
};

const SUPPORTED_IMAGE_TYPES = new Set(['image/png', 'image/jpeg', 'image/webp', 'image/gif']);
const MAX_IMAGE_FILE_BYTES = 9 * 1024 * 1024;
const CONTEXT_USAGE_POPOVER_WIDTH = 236;
const CONTEXT_USAGE_POPOVER_GAP = 10;
const CONTEXT_USAGE_VIEWPORT_MARGIN = 12;
const CONTEXT_USAGE_MIN_HEIGHT = 96;

function nextAttachmentId() {
  return globalThis.crypto?.randomUUID?.() ?? `attachment-${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

function readImageFile(file: File): Promise<ImageAttachment> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => {
      const dataUrl = typeof reader.result === 'string' ? reader.result : '';
      if (!dataUrl) {
        reject(new Error('图片读取失败'));
        return;
      }
      resolve({
        id: nextAttachmentId(),
        type: 'image',
        mimeType: file.type,
        dataUrl,
        name: file.name,
        sizeBytes: file.size,
      });
    };
    reader.onerror = () => reject(new Error('图片读取失败'));
    reader.readAsDataURL(file);
  });
}

export function localFileParentPath(path: string) {
  const normalized = path.replace(/[\\/]+$/, '');
  const separator = Math.max(normalized.lastIndexOf('/'), normalized.lastIndexOf('\\'));
  return separator > 0 ? normalized.slice(0, separator) : normalized;
}

export function clipboardHasFileCandidates(data: DataTransfer) {
  const types = Array.from(data.types || []).map((type) => type.toLowerCase());
  return data.files.length > 0
    || Array.from(data.items || []).some((item) => item.kind === 'file')
    || types.includes('files')
    || types.includes('text/uri-list');
}

function localFilePathKey(path: string) {
  return /^[a-z]:[\\/]|^\\\\/.test(path) ? path.toLocaleLowerCase() : path;
}

function queuedAttachmentSummary(attachments: MessageAttachment[]) {
  const images = attachments.filter((attachment) => attachment.type === 'image').length;
  const files = attachments.length - images;
  if (images > 0 && files > 0) return `${images} 张图片 · ${files} 个文件`;
  if (files > 0) return `${files} 个文件`;
  return `${images} 张图片`;
}

function matchesSkill(skill: SkillOption, query: string) {
  const normalized = query.trim().toLowerCase();
  if (!normalized) {
    return true;
  }
  return [skill.name, skill.label, skill.description].some((value) => value.toLowerCase().includes(normalized));
}

const TOOL_PERMISSION_OPTIONS: Array<{ value: ToolPermissionMode; label: string; detail: string; icon: string }> = [
  { value: 'full_access', label: '完全访问权限', detail: '文件和命令不受工作区沙箱限制', icon: 'shield' },
  { value: 'default', label: '请求审批', detail: '工作区内直接执行，越界文件和网络需要批准', icon: 'hand' },
];

type PickerItem =
  | { kind: 'command'; command: (typeof SLASH_COMMANDS)[number] }
  | { kind: 'skill'; skill: SkillOption };

function formatTokenCount(value: number) {
  if (value >= 1_000_000) {
    return `${(value / 1_000_000).toFixed(1)}m`;
  }
  if (value >= 1_000) {
    return `${(value / 1_000).toFixed(value >= 10_000 ? 0 : 1)}k`;
  }
  return String(value);
}

function queueStatusLabel(status: ComposerQueueItem['status']) {
  if (status === 'sending') return '发送中';
  if (status === 'sent') return '已加入运行中';
  if (status === 'failed') return '发送失败';
  return '排队中';
}

export function formatContextPercent(value: number) {
  const percent = Math.max(0, Math.min(100, Number.isFinite(value) ? value : 0));
  if (percent > 0 && percent < 0.1) {
    return '<0.1';
  }
  return new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 1 }).format(percent);
}

function usageFromContext(contextUsage: ContextUsage) {
  const usedPercent = Math.max(0, Math.min(100, 100 - contextUsage.tokensLeftPercent));
  const usedTokens = Math.max(0, contextUsage.contextWindow - contextUsage.tokensLeft);
  const totalTokens = Math.max(0, contextUsage.input + contextUsage.output);
  const circumference = 2 * Math.PI * 9;
  const dashOffset = circumference * (1 - usedPercent / 100);
  return { circumference, dashOffset, usedPercent, usedTokens, totalTokens };
}

export function cacheUsageFromContext(contextUsage: ContextUsage) {
  if (contextUsage.cacheRead === undefined
    || !Number.isFinite(contextUsage.cacheRead)
    || !Number.isFinite(contextUsage.input)
    || contextUsage.input <= 0) {
    return null;
  }
  const tokens = Math.max(0, contextUsage.cacheRead);
  const exactRate = Math.max(0, Math.min(100, tokens / contextUsage.input * 100));
  const rate = exactRate < 100
    ? Math.min(99.9, Math.round(exactRate * 10) / 10)
    : 100;
  return { rate, tokens };
}

function clamp(value: number, min: number, max: number) {
  return Math.min(Math.max(value, min), max);
}

function contextUsagePopoverStyle(trigger: HTMLElement, popover: HTMLElement | null): CSSProperties {
  const rect = trigger.getBoundingClientRect();
  const viewportWidth = window.innerWidth;
  const viewportHeight = window.innerHeight;
  const width = Math.min(
    CONTEXT_USAGE_POPOVER_WIDTH,
    Math.max(CONTEXT_USAGE_MIN_HEIGHT, viewportWidth - CONTEXT_USAGE_VIEWPORT_MARGIN * 2),
  );
  const measuredHeight = popover?.scrollHeight ?? 220;
  const availableAbove = rect.top - CONTEXT_USAGE_VIEWPORT_MARGIN - CONTEXT_USAGE_POPOVER_GAP;
  const availableBelow = viewportHeight - rect.bottom - CONTEXT_USAGE_VIEWPORT_MARGIN - CONTEXT_USAGE_POPOVER_GAP;
  const placeBelow = availableAbove < measuredHeight && availableBelow > availableAbove;
  const availableHeight = Math.max(CONTEXT_USAGE_MIN_HEIGHT, placeBelow ? availableBelow : availableAbove);
  const maxHeight = Math.min(
    measuredHeight,
    Math.max(CONTEXT_USAGE_MIN_HEIGHT, viewportHeight - CONTEXT_USAGE_VIEWPORT_MARGIN * 2),
    availableHeight,
  );
  const left = clamp(
    rect.left + rect.width / 2 - width / 2,
    CONTEXT_USAGE_VIEWPORT_MARGIN,
    Math.max(CONTEXT_USAGE_VIEWPORT_MARGIN, viewportWidth - CONTEXT_USAGE_VIEWPORT_MARGIN - width),
  );
  const idealTop = placeBelow
    ? rect.bottom + CONTEXT_USAGE_POPOVER_GAP
    : rect.top - CONTEXT_USAGE_POPOVER_GAP - maxHeight;
  const top = clamp(
    idealTop,
    CONTEXT_USAGE_VIEWPORT_MARGIN,
    Math.max(CONTEXT_USAGE_VIEWPORT_MARGIN, viewportHeight - CONTEXT_USAGE_VIEWPORT_MARGIN - maxHeight),
  );

  return { left, maxHeight, top, width };
}

export function Composer({
  disabled,
  running,
  showSlashCommands = true,
  draftKey,
  workspacePath,
  toolPermissionMode,
  pendingPermissionCount,
  pendingPermissions,
  queuedMessages = [],
  contextUsage,
  currentModel,
  configuredModel = '',
  reasoningEffort = '',
  defaultModel = '',
  defaultReasoningEffort = '',
  modelOptions = [],
  modelConfigurationDisabled = false,
  onModelConfigChange,
  onToolPermissionModeChange,
  onApprovePermission,
  onRejectPermission,
  onSendQueuedNow,
  onRemoveQueuedMessage,
  onMoveQueuedMessage,
  speechControl,
  suggestions = [],
  onCancel,
  onSubmit,
}: Props) {
  const [draft, setDraftState] = useState<ComposerDraft>(() => readComposerDraft(draftKey));
  const [error, setError] = useState('');
  const [captureDetails, setCaptureDetails] = useState(false);
  const captureDetailsRef = useRef(false);
  captureDetailsRef.current = captureDetails;
  const [skills, setSkills] = useState<SkillOption[]>([]);
  const [skillPickerOpen, setSkillPickerOpen] = useState(false);
  const [skillQuery, setSkillQuery] = useState('');
  const [skillTriggerStart, setSkillTriggerStart] = useState<number | null>(null);
  const [activeSkillIndex, setActiveSkillIndex] = useState(0);
  const [pluginCatalog, setPluginCatalog] = useState<PluginMentionCatalog>({ plugins: [] });
  const [pluginPickerOpen, setPluginPickerOpen] = useState(false);
  const [pluginQuery, setPluginQuery] = useState('');
  const [pluginTrigger, setPluginTrigger] = useState<PluginMentionTrigger | null>(null);
  const [activePluginIndex, setActivePluginIndex] = useState(0);
  const [permissionPickerOpen, setPermissionPickerOpen] = useState(false);
  const [modelMenuOpen, setModelMenuOpen] = useState(false);
  const [modelConfigBusy, setModelConfigBusy] = useState(false);
  const [resolvingPermissionId, setResolvingPermissionId] = useState('');
  const [expandedPermissionId, setExpandedPermissionId] = useState('');
  const [previewAttachment, setPreviewAttachment] = useState<ImageAttachment | null>(null);
  const [contextUsagePopoverOpen, setContextUsagePopoverOpen] = useState(false);
  const [contextUsagePopoverPosition, setContextUsagePopoverPosition] = useState<CSSProperties | null>(null);
  const [voiceState, setVoiceState] = useState<'idle' | 'recording' | 'transcribing'>('idle');
  const [voicePreview, setVoicePreview] = useState('');
  const [voiceLevels, setVoiceLevels] = useState<number[]>(() => Array(44).fill(0));
  const [dismissedSuggestionsKey, setDismissedSuggestionsKey] = useState<string | null>(null);
  const activeDraftKeyRef = useRef(draftKey);
  const draftRef = useRef(draft);
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const contextUsageTriggerRef = useRef<HTMLDivElement | null>(null);
  const contextUsagePopoverRef = useRef<HTMLDivElement | null>(null);
  const modelControlRef = useRef<HTMLDivElement | null>(null);
  const textareaRef = useRef<HTMLTextAreaElement | null>(null);
  const pluginPickerOpenRef = useRef(false);
  const voiceSessionRef = useRef<StreamingVoiceSession | null>(null);
  const voiceStartAbortRef = useRef<AbortController | null>(null);
  const voiceStateRef = useRef<'idle' | 'recording' | 'transcribing'>('idle');
  const voiceModeRef = useRef<'shortcut' | 'button' | null>(null);
  const voiceSpaceDownRef = useRef(false);
  const voiceStopRequestedRef = useRef(false);
  const voiceStartTimerRef = useRef<number | null>(null);
  const contextUsagePopoverId = useId();
  const text = draft.text;
  // 正文采集仅属于下一次提交，不写进持久草稿，也不跨会话继承。
  useEffect(() => { setCaptureDetails(false); }, [draftKey]);
  const attachments = draft.attachments;
  const hasDraftContent = Boolean(text.trim() || attachments.length > 0);
  const primaryAction = composerPrimaryAction(running, hasDraftContent);
  const pluginMentionBindings = draft.pluginMentions;
  const voiceBusy = voiceState !== 'idle';
  const suggestionsKey = composerSuggestionsKey(suggestions);
  const suggestionsVisible = suggestions.length > 0 && dismissedSuggestionsKey !== suggestionsKey;
  const pendingPermission = pendingPermissions[0];
  const pendingPermissionApplicant = pendingPermission?.context.agentName || '未知员工';
  const permissionExpanded = Boolean(pendingPermission && expandedPermissionId === pendingPermission.request.id);
  const permissionDetailsId = useId();
  const selectableModels = useMemo(() => {
    const values = modelOptions.map(employeeModelOptionValue).filter(Boolean);
    if (configuredModel && !values.includes(configuredModel)) values.push(configuredModel);
    return [...new Set(values)];
  }, [configuredModel, modelOptions]);
  const currentModelOption = modelOptions.find((option) => employeeModelOptionValue(option) === currentModel);
  const currentModelLabel = currentModelOption?.display_name?.trim()
    || currentModel?.split('/').pop()?.trim()
    || currentModel;
  const reasoningEffortSupported = employeeModelSupportsReasoningEffort(modelOptions, currentModel || '');
  const effectiveReasoningEffort = reasoningEffort || defaultReasoningEffort;
  const reasoningEffortLabel = effectiveReasoningEffort
    ? employeeReasoningEffortLabel(effectiveReasoningEffort)
    : '默认';
  const modelControlUnavailable = modelConfigurationDisabled || !onModelConfigChange;
  const modelControlDisabled = modelControlUnavailable || modelConfigBusy;

  const filteredSkills = useMemo(
    () => skills.filter((skill) => matchesSkill(skill, skillQuery)),
    [skillQuery, skills],
  );
  const filteredCommands = useMemo(
    () => slashCommandsForPicker(showSlashCommands, skillQuery),
    [showSlashCommands, skillQuery],
  );
  const pickerItems = useMemo<PickerItem[]>(
    () => [
      ...filteredCommands.map((command) => ({ kind: 'command' as const, command })),
      ...filteredSkills.map((skill) => ({ kind: 'skill' as const, skill })),
    ],
    [filteredCommands, filteredSkills],
  );
  const mentionCandidates = useMemo(
    () => pluginMentionCandidates(pluginCatalog, pluginQuery),
    [pluginCatalog, pluginQuery],
  );
  const activePermission = TOOL_PERMISSION_OPTIONS.find((option) => option.value === toolPermissionMode) ?? TOOL_PERMISSION_OPTIONS[0];
  const contextUsageDetails = useMemo(() => {
    if (!contextUsage || contextUsage.contextWindow <= 0) {
      return null;
    }
    return usageFromContext(contextUsage);
  }, [contextUsage]);
  const cacheUsageDetails = useMemo(() => contextUsage ? cacheUsageFromContext(contextUsage) : null, [contextUsage]);

  const updateContextUsagePopoverPosition = useCallback(() => {
    if (!contextUsagePopoverOpen || !contextUsageTriggerRef.current) {
      return;
    }
    setContextUsagePopoverPosition(
      contextUsagePopoverStyle(contextUsageTriggerRef.current, contextUsagePopoverRef.current),
    );
  }, [contextUsagePopoverOpen]);

  function currentVoiceStatus(): 'idle' | 'recording' | 'transcribing' {
    return voiceStateRef.current;
  }

  function setVoiceStatus(next: 'idle' | 'recording' | 'transcribing') {
    voiceStateRef.current = next;
    setVoiceState(next);
  }

  function setDraft(next: ComposerDraft | ((current: ComposerDraft) => ComposerDraft)) {
    setDraftState((current) => {
      const resolved = typeof next === 'function' ? next(current) : next;
      draftRef.current = resolved;
      writeComposerDraft(activeDraftKeyRef.current, resolved);
      return resolved;
    });
  }

  useEffect(() => {
    if (activeDraftKeyRef.current === draftKey) {
      return;
    }
    writeComposerDraft(activeDraftKeyRef.current, draftRef.current);
    voiceSessionRef.current?.cancel();
    voiceSessionRef.current = null;
    voiceStartAbortRef.current?.abort();
    voiceStartAbortRef.current = null;
    if (voiceStartTimerRef.current !== null) {
      window.clearTimeout(voiceStartTimerRef.current);
      voiceStartTimerRef.current = null;
    }
    voiceSpaceDownRef.current = false;
    voiceStopRequestedRef.current = false;
    voiceModeRef.current = null;
    setVoiceStatus('idle');
    setVoicePreview('');
    setVoiceLevels(Array(44).fill(0));
    activeDraftKeyRef.current = draftKey;
    const nextDraft = readComposerDraft(draftKey);
    draftRef.current = nextDraft;
    setDraftState(nextDraft);
    setError('');
    closeSkillPicker();
    closePluginPicker();
  }, [draftKey]);

  useEffect(() => {
    if (!previewAttachment) {
      return;
    }
    const handleKeyDown = (event: globalThis.KeyboardEvent) => {
      if (event.key === 'Escape') {
        setPreviewAttachment(null);
      }
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [previewAttachment]);

  useEffect(() => () => {
    if (voiceStartTimerRef.current !== null) {
      window.clearTimeout(voiceStartTimerRef.current);
      voiceStartTimerRef.current = null;
    }
    voiceSessionRef.current?.cancel();
    voiceSessionRef.current = null;
    voiceStartAbortRef.current?.abort();
    voiceStartAbortRef.current = null;
  }, []);

  useEffect(() => {
    setActiveSkillIndex((current) => Math.min(current, Math.max(pickerItems.length - 1, 0)));
  }, [pickerItems.length]);

  useEffect(() => {
    setActivePluginIndex((current) => Math.min(current, Math.max(mentionCandidates.length - 1, 0)));
  }, [mentionCandidates.length]);

  useEffect(() => {
    updateContextUsagePopoverPosition();
  }, [contextUsageDetails, updateContextUsagePopoverPosition]);

  useEffect(() => {
    if (!contextUsagePopoverOpen) {
      setContextUsagePopoverPosition(null);
      return;
    }

    updateContextUsagePopoverPosition();
    window.addEventListener('resize', updateContextUsagePopoverPosition);
    window.addEventListener('scroll', updateContextUsagePopoverPosition, true);
    return () => {
      window.removeEventListener('resize', updateContextUsagePopoverPosition);
      window.removeEventListener('scroll', updateContextUsagePopoverPosition, true);
    };
  }, [contextUsagePopoverOpen, updateContextUsagePopoverPosition]);

  useEffect(() => {
    if (!modelMenuOpen) return;
    const closeModelMenu = (event: PointerEvent) => {
      if (!modelControlRef.current?.contains(event.target as Node)) {
        setModelMenuOpen(false);
      }
    };
    const closeModelMenuOnEscape = (event: globalThis.KeyboardEvent) => {
      if (event.key === 'Escape') setModelMenuOpen(false);
    };
    document.addEventListener('pointerdown', closeModelMenu);
    window.addEventListener('keydown', closeModelMenuOnEscape);
    return () => {
      document.removeEventListener('pointerdown', closeModelMenu);
      window.removeEventListener('keydown', closeModelMenuOnEscape);
    };
  }, [modelMenuOpen]);

  useEffect(() => {
    const handleKeyDown = (event: globalThis.KeyboardEvent) => {
      if (event.key === 'Escape' && error) {
        event.preventDefault();
        event.stopPropagation();
        event.stopImmediatePropagation();
        setError('');
        return;
      }
      if (event.key === 'Escape' && voiceStateRef.current !== 'idle') {
        event.preventDefault();
        event.stopPropagation();
        event.stopImmediatePropagation();
        cancelVoiceRecording();
        return;
      }
      const activeElement = document.activeElement as HTMLElement | null;
      const editingOtherControl = Boolean(activeElement
        && (activeElement.matches('input, textarea, select, button, a[href], [role="button"]') || activeElement.isContentEditable));
      const action = composerVoiceShortcutAction(event, {
        hasDraftContent: Boolean(text.trim() || attachments.length > 0),
        blocked: disabled || voiceStateRef.current !== 'idle' || skillPickerOpen || pluginPickerOpen || Boolean(error),
        editingOtherControl,
      });
      if (action !== 'start') return;
      event.preventDefault();
      event.stopPropagation();
      event.stopImmediatePropagation();
      if (voiceSpaceDownRef.current) return;
      voiceSpaceDownRef.current = true;
      voiceStopRequestedRef.current = false;
      voiceStartTimerRef.current = window.setTimeout(() => {
        voiceStartTimerRef.current = null;
        if (!voiceSpaceDownRef.current || voiceStateRef.current !== 'idle') return;
        startVoiceRecording('shortcut').catch(handleVoiceRuntimeError);
      }, 180);
    };
    const handleKeyUp = (event: globalThis.KeyboardEvent) => {
      const isSpace = event.key === ' ' || event.key === 'Space' || event.key === 'Spacebar';
      if (!isSpace || !voiceSpaceDownRef.current) return;
      event.preventDefault();
      event.stopPropagation();
      event.stopImmediatePropagation();
      if (voiceStartTimerRef.current !== null) {
        window.clearTimeout(voiceStartTimerRef.current);
        voiceStartTimerRef.current = null;
      }
      voiceSpaceDownRef.current = false;
      if (voiceStateRef.current === 'idle') {
        voiceStopRequestedRef.current = false;
        return;
      }
      voiceStopRequestedRef.current = true;
      finishVoiceRecording().catch(handleVoiceRuntimeError);
    };
    window.addEventListener('keydown', handleKeyDown, true);
    window.addEventListener('keyup', handleKeyUp, true);
    return () => {
      window.removeEventListener('keydown', handleKeyDown, true);
      window.removeEventListener('keyup', handleKeyUp, true);
    };
  }, [attachments.length, disabled, error, pluginPickerOpen, skillPickerOpen, text]);

  useEffect(() => {
    if (!contextUsageDetails) {
      setContextUsagePopoverOpen(false);
      setContextUsagePopoverPosition(null);
    }
  }, [contextUsageDetails]);

  async function loadSkillOptions() {
    try {
      const nextSkills = await listSkills(workspacePath);
      setSkills(nextSkills);
      return nextSkills;
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
      return [];
    }
  }

  async function openSkillPicker(query: string, triggerStart: number) {
    setSkillPickerOpen(true);
    setSkillQuery(query);
    setSkillTriggerStart(triggerStart);
    setActiveSkillIndex(0);
    await loadSkillOptions();
  }

  function closeSkillPicker() {
    setSkillPickerOpen(false);
    setSkillQuery('');
    setSkillTriggerStart(null);
    setActiveSkillIndex(0);
  }

  async function loadPluginMentionOptions() {
    try {
      const catalog = await listPluginMentions();
      setPluginCatalog(catalog);
      return catalog;
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
      return { plugins: [] };
    }
  }

  function closePluginPicker() {
    pluginPickerOpenRef.current = false;
    setPluginPickerOpen(false);
    setPluginQuery('');
    setPluginTrigger(null);
    setActivePluginIndex(0);
  }

  function updatePluginPicker(nextText: string, cursor: number) {
    const trigger = pluginMentionTrigger(nextText, cursor);
    if (!trigger) {
      closePluginPicker();
      return;
    }
    if (pluginMentionBindings.some((binding) => binding.start === trigger.start && trigger.end >= binding.end)) {
      closePluginPicker();
      return;
    }
    const wasOpen = pluginPickerOpenRef.current;
    pluginPickerOpenRef.current = true;
    closeSkillPicker();
    setPluginPickerOpen(true);
    setPluginQuery(trigger.query);
    setPluginTrigger(trigger);
    setActivePluginIndex(0);
    if (!wasOpen) void loadPluginMentionOptions();
  }

  function insertPluginMention(candidate: PluginMentionCandidate) {
    const textarea = textareaRef.current;
    const trigger = pluginTrigger;
    if (!trigger) return;
    const token = candidateToken(candidate);
    const suffix = text.slice(trigger.end);
    const trailing = suffix && /^\s/.test(suffix) ? '' : ' ';
    const nextText = `${text.slice(0, trigger.start)}${token}${trailing}${suffix}`;
    const nextBindings = reconcilePluginMentionBindings(text, nextText, pluginMentionBindings);
    nextBindings.push({
      mention: candidateMention(candidate), token,
      start: trigger.start, end: trigger.start + token.length,
    });
    setDraft((current) => ({ ...current, text: nextText, pluginMentions: nextBindings }));
    closePluginPicker();
    requestAnimationFrame(() => {
      if (!textarea) return;
      const nextCursor = trigger.start + token.length + trailing.length;
      textarea.focus();
      textarea.selectionStart = nextCursor;
      textarea.selectionEnd = nextCursor;
    });
  }

  function selectToolPermissionMode(mode: ToolPermissionMode) {
    onToolPermissionModeChange(mode);
    setPermissionPickerOpen(false);
  }

  async function selectComposerModel(modelName: string) {
    if (!onModelConfigChange || modelConfigBusy) return;
    const effectiveModel = modelName || defaultModel;
    const nextReasoningEffort = employeeModelSupportsReasoningEffort(modelOptions, effectiveModel)
      ? reasoningEffort
      : '';
    setModelConfigBusy(true);
    try {
      await onModelConfigChange(modelName, nextReasoningEffort);
    } finally {
      setModelConfigBusy(false);
    }
  }

  async function selectComposerReasoningEffort(nextReasoningEffort: string) {
    if (!onModelConfigChange || modelConfigBusy || !reasoningEffortSupported) return;
    setModelConfigBusy(true);
    try {
      await onModelConfigChange(configuredModel, nextReasoningEffort);
    } finally {
      setModelConfigBusy(false);
    }
  }

  async function resolvePendingPermission(action: 'approve' | 'reject', scope: PermissionGrantScope = 'once') {
    if (!pendingPermission || resolvingPermissionId) return;
    setResolvingPermissionId(pendingPermission.request.id);
    try {
      if (action === 'approve') {
        await onApprovePermission(pendingPermission.request.id, scope);
      } else {
        await onRejectPermission(pendingPermission.request.id);
      }
    } finally {
      setResolvingPermissionId('');
    }
  }

  function updateSkillPicker(nextText: string, cursor: number) {
    const beforeCursor = nextText.slice(0, cursor);
    const slashIndex = beforeCursor.lastIndexOf('/');
    if (slashIndex < 0) {
      closeSkillPicker();
      return;
    }
    const token = beforeCursor.slice(slashIndex + 1);
    if (/\s/.test(token)) {
      closeSkillPicker();
      return;
    }
    setSkillPickerOpen(true);
    closePluginPicker();
    setSkillTriggerStart(slashIndex);
    setSkillQuery(token);
    setActiveSkillIndex(0);
  }

  function insertSkill(skill: SkillOption) {
    const textarea = textareaRef.current;
    const cursor = textarea?.selectionStart ?? text.length;
    const start = skillTriggerStart ?? cursor;
    const end = cursor;
    const prefix = text.slice(0, start).replace(/[ \t]*$/, '');
    const suffix = text.slice(end);
    const insertion = `${prefix ? ' ' : ''}使用skill /${skill.name}`;
    const needsTrailingSpace = suffix.length > 0 && !/^\s/.test(suffix);
    const nextText = `${prefix}${insertion}${needsTrailingSpace ? ' ' : ''}${suffix}`;
    const nextCursor = prefix.length + insertion.length + (needsTrailingSpace ? 1 : 0);
    setDraft((current) => ({ ...current, text: nextText }));
    closeSkillPicker();
    requestAnimationFrame(() => {
      if (!textarea) {
        return;
      }
      textarea.focus();
      textarea.selectionStart = nextCursor;
      textarea.selectionEnd = nextCursor;
    });
  }

  function insertSlashCommand(command: (typeof SLASH_COMMANDS)[number]) {
    const textarea = textareaRef.current;
    const cursor = textarea?.selectionStart ?? text.length;
    const start = skillTriggerStart ?? cursor;
    const end = cursor;
    const prefix = text.slice(0, start).replace(/[ \t]*$/, '');
    const suffix = text.slice(end);
    const insertion = `${prefix ? ' ' : ''}/${command.name}`;
    const needsTrailingSpace = suffix.length > 0 && !/^\s/.test(suffix);
    const nextText = `${prefix}${insertion}${needsTrailingSpace ? ' ' : ''}${suffix}`;
    const nextCursor = prefix.length + insertion.length + (needsTrailingSpace ? 1 : 0);
    setDraft((current) => ({ ...current, text: nextText }));
    closeSkillPicker();
    requestAnimationFrame(() => {
      if (!textarea) {
        return;
      }
      textarea.focus();
      textarea.selectionStart = nextCursor;
      textarea.selectionEnd = nextCursor;
    });
  }

  async function addImageFiles(files: Iterable<File>) {
    setError('');
    const selectedFiles = Array.from(files);
    const unsupportedFiles = selectedFiles.filter((file) => !SUPPORTED_IMAGE_TYPES.has(file.type));
    if (unsupportedFiles.length > 0) {
      setError('仅支持 PNG、JPEG、WebP、GIF 图片');
      return;
    }
    const oversizedFiles = selectedFiles.filter((file) => file.size > MAX_IMAGE_FILE_BYTES);
    if (oversizedFiles.length > 0) {
      setError('单张图片不能超过 9MB');
      return;
    }
    const imageFiles = selectedFiles.filter((file) => SUPPORTED_IMAGE_TYPES.has(file.type));
    if (imageFiles.length === 0) {
      return;
    }
    if (draftRef.current.attachments.length + imageFiles.length > 6) {
      setError('一次最多添加 6 个图片或文件附件');
      return;
    }
    try {
      const next = await Promise.all(imageFiles.map(readImageFile));
      if (draftRef.current.attachments.length + next.length > 6) {
        setError('一次最多添加 6 个图片或文件附件');
        return;
      }
      setDraft((current) => ({ ...current, attachments: [...current.attachments, ...next] }));
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
    }
  }

  function addLocalFiles(files: LocalFileAttachment[]) {
    setError('');
    const current = draftRef.current.attachments;
    const existingPaths = new Set(current.flatMap((attachment) => (
      attachment.type === 'local_file' ? [localFilePathKey(attachment.path)] : []
    )));
    const next: LocalFileAttachment[] = [];
    for (const file of files) {
      const key = localFilePathKey(file.path);
      if (!file.path || existingPaths.has(key)) continue;
      existingPaths.add(key);
      next.push({ ...file, id: nextAttachmentId(), type: 'local_file' });
    }
    if (current.length + next.length > 6) {
      setError('一次最多添加 6 个图片或文件附件');
      return;
    }
    if (next.length > 0) {
      setDraft((draft) => ({ ...draft, attachments: [...draft.attachments, ...next] }));
    }
  }

  async function submit(event: FormEvent) {
    event.preventDefault();
    const value = text.trim();
    if ((!value && attachments.length === 0) || disabled || voiceBusy) {
      return;
    }
    const submittedText = value;
    const submittedAttachments = attachments;
    const submittedBindings = pluginMentionBindings;
    const submittedMentions = activePluginMentions(text, submittedBindings);
    const diagnostics = { capture: captureDetailsRef.current ? 'detail' as const : 'summary' as const };
    setCaptureDetails(false);
    setDraft({ text: '', attachments: [], pluginMentions: [] });
    setError('');
    closeSkillPicker();
    closePluginPicker();
    try {
      await onSubmit(submittedText, submittedAttachments, { source: 'text', pluginMentions: submittedMentions, diagnostics });
    } catch (caught) {
      setDraft({ text: submittedText, attachments: submittedAttachments, pluginMentions: submittedBindings });
      setError(caught instanceof Error ? caught.message : String(caught));
    }
  }

  function resetVoiceInteraction() {
    voiceStartAbortRef.current?.abort();
    voiceStartAbortRef.current = null;
    voiceSessionRef.current = null;
    if (voiceStartTimerRef.current !== null) {
      window.clearTimeout(voiceStartTimerRef.current);
      voiceStartTimerRef.current = null;
    }
    voiceSpaceDownRef.current = false;
    voiceStopRequestedRef.current = false;
    voiceModeRef.current = null;
    setVoiceStatus('idle');
    setVoicePreview('');
    setVoiceLevels(Array(44).fill(0));
  }

  function handleVoiceRuntimeError(caught: unknown) {
    voiceSessionRef.current?.cancel();
    resetVoiceInteraction();
    setError(composerVoiceErrorMessage(caught));
  }

  async function finishVoiceRecording() {
    const session = voiceSessionRef.current;
    if (!session) {
      resetVoiceInteraction();
      window.setTimeout(() => textareaRef.current?.focus(), 0);
      return;
    }
    const mode = voiceModeRef.current ?? 'button';
    setVoiceStatus('transcribing');
    setError('');
    let recognizedText = '';
    try {
      recognizedText = (await session.stop()).trim();
      if (!recognizedText) throw new Error('没有识别到语音内容');
      setVoicePreview(recognizedText);
      if (mode === 'button') {
        setDraft((current) => ({ ...current, text: appendVoiceTranscript(current.text, recognizedText) }));
        window.setTimeout(() => textareaRef.current?.focus(), 0);
      } else {
        const diagnostics = { capture: captureDetailsRef.current ? 'detail' as const : 'summary' as const };
        setCaptureDetails(false);
        await onSubmit(recognizedText, [], { source: 'voice', diagnostics });
      }
    } catch (caught) {
      const message = composerVoiceErrorMessage(caught);
      if (message === '语音输入已取消') return;
      if (recognizedText && mode === 'shortcut') {
        setDraft((current) => current.text.trim() ? current : { ...current, text: recognizedText });
      }
      setError(message);
    } finally {
      resetVoiceInteraction();
    }
  }

  function cancelVoiceRecording() {
    voiceSessionRef.current?.cancel();
    resetVoiceInteraction();
    setError('');
    window.setTimeout(() => textareaRef.current?.focus(), 0);
  }

  async function startVoiceRecording(mode: 'shortcut' | 'button') {
    if (disabled || voiceStateRef.current !== 'idle') return;
    setError('');
    setVoicePreview('');
    setVoiceLevels(Array(44).fill(0));
    voiceModeRef.current = mode;
    closeSkillPicker();
    closePluginPicker();
    setVoiceStatus('recording');
    const startAbort = new AbortController();
    voiceStartAbortRef.current = startAbort;
    try {
      const session = await startStreamingVoiceTranscription(streamingTranscriptionSocketURL(), {
        onText: (nextText) => setVoicePreview(nextText),
        onLevel: (level) => setVoiceLevels((current) => [...current.slice(1), level]),
        onError: handleVoiceRuntimeError,
        signal: startAbort.signal,
      });
      if (voiceStartAbortRef.current === startAbort) {
        voiceStartAbortRef.current = null;
      }
      if (currentVoiceStatus() !== 'recording') {
        session.cancel();
        return;
      }
      voiceSessionRef.current = session;
      if (voiceStopRequestedRef.current) {
        await finishVoiceRecording();
      }
    } catch (caught) {
      if (isVoiceStartAbortError(caught)) return;
      handleVoiceRuntimeError(caught);
    }
  }

  function handleVoiceButtonPointerDown(event: ReactPointerEvent<HTMLButtonElement>) {
    if (event.button !== 0) return;
    event.preventDefault();
    event.stopPropagation();
    toggleVoiceRecording().catch(handleVoiceRuntimeError);
  }

  function handleVoiceButtonClick(event: ReactMouseEvent<HTMLButtonElement>) {
    if (event.detail !== 0) return;
    toggleVoiceRecording().catch(handleVoiceRuntimeError);
  }

  async function toggleVoiceRecording() {
    if (disabled || voiceStateRef.current === 'transcribing') return;
    if (voiceStateRef.current === 'recording') {
      voiceStopRequestedRef.current = true;
      await finishVoiceRecording();
      return;
    }
    voiceSpaceDownRef.current = false;
    voiceStopRequestedRef.current = false;
    await startVoiceRecording('button');
  }

  function keyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (event.nativeEvent.isComposing) return;
    if (pluginPickerOpen) {
      if (event.key === 'Escape') {
        event.preventDefault();
        closePluginPicker();
        return;
      }
      if (event.key === 'ArrowDown') {
        event.preventDefault();
        setActivePluginIndex((current) => Math.min(current + 1, Math.max(mentionCandidates.length - 1, 0)));
        return;
      }
      if (event.key === 'ArrowUp') {
        event.preventDefault();
        setActivePluginIndex((current) => Math.max(current - 1, 0));
        return;
      }
      const activeCandidate = mentionCandidates[activePluginIndex];
      if ((event.key === 'Enter' || event.key === 'Tab') && activeCandidate) {
        event.preventDefault();
        insertPluginMention(activeCandidate);
        return;
      }
    }
    if (skillPickerOpen) {
      if (event.key === 'Escape') {
        event.preventDefault();
        closeSkillPicker();
        return;
      }
      if (event.key === 'ArrowDown') {
        event.preventDefault();
        setActiveSkillIndex((current) => Math.min(current + 1, Math.max(pickerItems.length - 1, 0)));
        return;
      }
      if (event.key === 'ArrowUp') {
        event.preventDefault();
        setActiveSkillIndex((current) => Math.max(current - 1, 0));
        return;
      }
      const activeItem = pickerItems[activeSkillIndex];
      if ((event.key === 'Enter' || event.key === 'Tab') && activeItem) {
        event.preventDefault();
        if (activeItem.kind === 'command') {
          insertSlashCommand(activeItem.command);
        } else {
          insertSkill(activeItem.skill);
        }
        return;
      }
    }

    if (event.key === '/') {
      const target = event.currentTarget;
      const triggerStart = target.selectionStart;
      openSkillPicker('', triggerStart).catch((caught) => setError(String(caught)));
      return;
    }

    if (event.key !== 'Enter') {
      return;
    }
    if (event.metaKey || event.altKey || event.shiftKey) {
      event.preventDefault();
      const target = event.currentTarget;
      const start = target.selectionStart;
      const end = target.selectionEnd;
      const nextText = `${text.slice(0, start)}\n${text.slice(end)}`;
      setDraft((current) => ({ ...current, text: nextText }));
      requestAnimationFrame(() => {
        target.selectionStart = start + 1;
        target.selectionEnd = start + 1;
      });
      return;
    }
    event.preventDefault();
    event.currentTarget.form?.requestSubmit();
  }

  function changeText(value: string, cursor: number) {
    setDraft((current) => ({
      ...current,
      text: value,
      pluginMentions: reconcilePluginMentionBindings(current.text, value, current.pluginMentions),
    }));
    if (skillPickerOpen) {
      updateSkillPicker(value, cursor);
    }
    updatePluginPicker(value, cursor);
  }

  function selectFiles(event: ChangeEvent<HTMLInputElement>) {
    const files = event.target.files;
    if (files) {
      addImageFiles(files).catch((caught) => setError(String(caught)));
    }
    event.target.value = '';
  }

  function paste(event: ClipboardEvent<HTMLTextAreaElement>) {
    const clipboard = event.clipboardData;
    if (!clipboardHasFileCandidates(clipboard)) {
      return;
    }
    event.preventDefault();
    const clipboardFiles = Array.from(clipboard.files);
    void (async () => {
      try {
        const localFiles = await readDesktopClipboardFiles();
        if (localFiles.files.length > 0) {
          addLocalFiles(localFiles.files);
          return;
        }
      } catch (caught) {
        const imageFiles = clipboardFiles.filter((file) => SUPPORTED_IMAGE_TYPES.has(file.type));
        if (imageFiles.length === 0) {
          setError(caught instanceof Error ? caught.message : '无法读取系统剪贴板中的文件路径');
          return;
        }
      }
      const imageFiles = clipboardFiles.filter((file) => SUPPORTED_IMAGE_TYPES.has(file.type));
      if (imageFiles.length > 0) {
        await addImageFiles(imageFiles);
        return;
      }
      setError('无法读取文件原始路径，请在桌面客户端中重试');
    })().catch((caught) => setError(caught instanceof Error ? caught.message : String(caught)));
  }

  const contextUsagePopover = contextUsage && contextUsageDetails && contextUsagePopoverOpen && typeof document !== 'undefined'
    ? createPortal(
      <div
        className="context-usage-popover open"
        id={contextUsagePopoverId}
        ref={contextUsagePopoverRef}
        role="tooltip"
        style={contextUsagePopoverPosition ?? { visibility: 'hidden' }}
      >
        <div className="context-usage-popover-title">背景信息窗口</div>
        <div className="context-usage-popover-main">
          {formatContextPercent(contextUsageDetails.usedPercent)}% 已用，剩余 {formatContextPercent(contextUsage.tokensLeftPercent)}%
        </div>
        <div className="context-usage-popover-row">
          <span>{contextUsage.usageKind === 'context_compression' ? '压缩后上下文' : '已用'}</span>
          <strong>{formatTokenCount(contextUsageDetails.usedTokens)} token</strong>
        </div>
        <div className="context-usage-popover-row">
          <span>窗口</span>
          <strong>{formatTokenCount(contextUsage.contextWindow)} token</strong>
        </div>
        {contextUsage.usageKind === 'context_compression' ? (
          <>
            <div className="context-usage-popover-row">
              <span>压缩前上下文</span>
              <strong>{formatTokenCount(contextUsage.preTokens || 0)} token</strong>
            </div>
            <div className="context-usage-popover-row">
              <span>覆盖消息</span>
              <strong>{Math.max(0, contextUsage.summarizedMessageCount || 0).toLocaleString('zh-CN')} 条</strong>
            </div>
          </>
        ) : (
          <>
            <div className="context-usage-popover-row">
              <span>输入+输出</span>
              <strong>{formatTokenCount(contextUsageDetails.totalTokens)} token</strong>
            </div>
            <div className="context-usage-popover-row">
              <span>本轮输入</span>
              <strong>{formatTokenCount(contextUsage.input)} token</strong>
            </div>
            <div className="context-usage-popover-row">
              <span>本轮输出</span>
              <strong>{formatTokenCount(contextUsage.output)} token</strong>
            </div>
            {cacheUsageDetails && (
              <>
                <div className="context-usage-popover-row">
                  <span>缓存命中率</span>
                  <strong>{cacheUsageDetails.rate}%</strong>
                </div>
                <div className="context-usage-popover-row">
                  <span>缓存命中</span>
                  <strong>{formatTokenCount(cacheUsageDetails.tokens)} token</strong>
                </div>
              </>
            )}
          </>
        )}
        <div className="context-usage-popover-note">NoCode 会在接近上限时自动压缩背景信息。</div>
      </div>,
      document.body,
    )
    : null;

  return (
    <>
      {suggestionsVisible && (
        <div className="composer-suggestions" aria-label="可以这样说">
          <div className="composer-suggestion-list">
            {suggestions.map((suggestion) => (
              <button
                className="composer-suggestion"
                key={suggestion}
                type="button"
                onClick={() => {
                  setDraft((current) => ({ ...current, text: composerSuggestionText(current.text, suggestion) }));
                  window.setTimeout(() => textareaRef.current?.focus(), 0);
                }}
              >
                {suggestion}
              </button>
            ))}
          </div>
          <button
            className="composer-suggestions-close"
            type="button"
            aria-label="关闭快捷建议"
            title="关闭快捷建议"
            onClick={() => setDismissedSuggestionsKey(suggestionsKey)}
          >
            <span aria-hidden="true">×</span>
          </button>
        </div>
      )}
      {pendingPermissionCount > 0 && (
        <div className={`composer-permission-queue ${permissionExpanded ? 'expanded' : ''}`} aria-live="polite">
          <div className="composer-permission-header">
            <button
              type="button"
              className="composer-permission-request"
              aria-controls={permissionExpanded ? permissionDetailsId : undefined}
              aria-expanded={permissionExpanded}
              onClick={() => {
                if (!pendingPermission) return;
                setExpandedPermissionId((current) => current === pendingPermission.request.id ? '' : pendingPermission.request.id);
              }}
            >
              <span className="composer-permission-chevron" aria-hidden="true">›</span>
              <span className="permission-glyph hand" aria-hidden="true" />
              <span className="composer-permission-request-copy">
                <strong>
                  <span>权限申请</span>
                  <b>{pendingPermission?.request.toolCall.name || `${pendingPermissionCount} 项待审批`}</b>
                </strong>
                {pendingPermission && (
                  <span>{pendingPermissionApplicant} · {pendingPermission.request.toolSpec.description || '此工具需要批准后才能执行'}</span>
                )}
                <code>{permissionArgumentsPreview(pendingPermission)}</code>
              </span>
              {pendingPermissionCount > 1 && <span className="composer-permission-count">+{pendingPermissionCount - 1}</span>}
            </button>
            {pendingPermission && (
              <div className="composer-permission-actions">
              <button
                type="button"
                className="composer-permission-reject"
                disabled={Boolean(resolvingPermissionId)}
                onClick={() => resolvePendingPermission('reject')}
              >
                拒绝
              </button>
              <button
                type="button"
                className="composer-permission-approve"
                disabled={Boolean(resolvingPermissionId)}
                onClick={() => resolvePendingPermission('approve', 'once')}
              >
                {resolvingPermissionId ? '处理中' : '仅本次'}
              </button>
              <button
                type="button"
                className="composer-permission-approve composer-permission-approve-run"
                disabled={Boolean(resolvingPermissionId)}
                onClick={() => resolvePendingPermission('approve', 'run')}
              >
                当前 Run
              </button>
              </div>
            )}
          </div>
          {pendingPermission && permissionExpanded && (
            <section className="composer-permission-detail" id={permissionDetailsId} aria-label="权限申请详情">
              <dl>
                <div><dt>申请人</dt><dd>{pendingPermissionApplicant}</dd></div>
                <div><dt>工具用途</dt><dd>{pendingPermission.request.toolSpec.description || '此工具需要批准后才能执行。'}</dd></div>
                {pendingPermission.request.justification && <div><dt>申请说明</dt><dd>{pendingPermission.request.justification}</dd></div>}
                {Boolean(pendingPermission.request.resources?.length) && (
                  <div>
                    <dt>申请权限</dt>
                    <dd>
                      <ul className="composer-permission-resources">
                        {pendingPermission.request.resources?.map((resource, index) => (
                          <li key={`${resource.kind}-${index}`}>{permissionResourceText(resource)}</li>
                        ))}
                      </ul>
                    </dd>
                  </div>
                )}
              </dl>
              <div className="composer-permission-arguments">
                <span>调用参数</span>
                <pre>{permissionArgumentsText(pendingPermission)}</pre>
              </div>
            </section>
          )}
        </div>
      )}
      <form className="composer" data-error-active={error ? 'true' : undefined} data-voice-active={voiceBusy ? 'true' : undefined} onSubmit={submit}>
      <div className="composer-input">
        {pluginPickerOpen && (
          <div className="plugin-mention-picker" role="listbox" aria-label="插件">
            <div className="plugin-mention-picker-title">插件</div>
            {mentionCandidates.length > 0 ? mentionCandidates.map((candidate, index) => (
              <Fragment key={candidate.kind === 'plugin' ? `plugin-${candidate.plugin.id}` : `skill-${candidate.skill.name}`}>
                {candidate.kind === 'plugin_skill' && mentionCandidates[index - 1]?.kind !== 'plugin_skill' && (
                  <div className="plugin-mention-picker-title plugin-mention-skill-title">插件内 Skill</div>
                )}
                <button
                  className={index === activePluginIndex ? 'plugin-mention-item active' : 'plugin-mention-item'}
                  onMouseDown={(event) => {
                    event.preventDefault();
                    insertPluginMention(candidate);
                  }}
                  role="option"
                  aria-selected={index === activePluginIndex}
                  type="button"
                >
                  <span className="plugin-mention-icon" aria-hidden="true">{candidate.plugin.name.trim().slice(0, 1).toUpperCase()}</span>
                  <span className="plugin-mention-copy">
                    <strong>{candidate.label}</strong>
                    <small>{candidate.description || '暂无说明'}</small>
                  </span>
                  <span className="plugin-mention-kind">{candidate.kind === 'plugin' ? '插件' : 'Skill'}</span>
                </button>
              </Fragment>
            )) : (
              <div className="plugin-mention-empty">没有匹配的已安装插件</div>
            )}
          </div>
        )}
        {skillPickerOpen && (
          <div className="skill-picker">
            <div className="skill-picker-title">命令和技能</div>
            {filteredCommands.map((command, index) => (
              <button
                className={index === activeSkillIndex ? 'skill-picker-item active' : 'skill-picker-item'}
                key={command.name}
                onMouseDown={(event) => {
                  event.preventDefault();
                  insertSlashCommand(command);
                }}
                type="button"
              >
                <span className="skill-picker-icon">/</span>
                <span className="skill-picker-name">{command.label}</span>
                <span className="skill-picker-description">
                  <strong>/{command.name}</strong>
                  {' · '}
                  {command.description}
                </span>
                <span className="skill-picker-source skill-picker-source-command">命令</span>
              </button>
            ))}
            {filteredSkills.length > 0 ? (
              filteredSkills.map((skill, index) => (
                <button
                  className={filteredCommands.length + index === activeSkillIndex ? 'skill-picker-item active' : 'skill-picker-item'}
                  key={`${skill.source}-${skill.name}`}
                  onMouseDown={(event) => {
                    event.preventDefault();
                    insertSkill(skill);
                  }}
                  type="button"
                >
                  <span className="skill-picker-icon">◇</span>
                  <span className="skill-picker-name">{skill.label}</span>
                  <span className="skill-picker-description">{skill.description}</span>
                  <span className={`skill-picker-source skill-picker-source-${skill.source}`}>{skill.sourceLabel}</span>
                </button>
              ))
            ) : filteredCommands.length === 0 ? (
              <div className="skill-picker-empty">没有匹配的命令或技能</div>
            ) : null}
          </div>
        )}
        {attachments.length > 0 && (
          <div className="composer-attachments">
            {attachments.map((attachment) => (
              <div className={`composer-attachment ${attachment.type === 'local_file' ? 'local-file' : 'image'}`} key={attachment.id || (attachment.type === 'local_file' ? attachment.path : attachment.dataUrl)}>
                {attachment.type === 'image' ? (
                  <button
                    aria-label={`预览${attachment.name || '待发送图片'}`}
                    className="composer-attachment-preview"
                    onClick={() => setPreviewAttachment(attachment)}
                    type="button"
                  >
                    <img alt={attachment.name || '待发送图片'} src={attachment.dataUrl} />
                  </button>
                ) : (
                  <span className="composer-file-icon" aria-hidden="true" />
                )}
                <span className="composer-attachment-copy">
                  <strong title={attachment.type === 'local_file' ? attachment.path : attachment.name || '图片'}>{attachment.name || '图片'}</strong>
                  <small title={attachment.type === 'local_file' ? localFileParentPath(attachment.path) : undefined}>
                    {formatComposerAttachmentSize(attachment.sizeBytes || 0)}
                    {attachment.type === 'local_file' ? ` · ${localFileParentPath(attachment.path)}` : ''}
                  </small>
                </span>
                <button
                  aria-label={attachment.type === 'local_file' ? '移除文件' : '移除图片'}
                  className="composer-remove-image"
                  disabled={disabled}
                  onClick={() => setDraft((current) => ({ ...current, attachments: current.attachments.filter((item) => item.id !== attachment.id) }))}
                  type="button"
                >
                  ×
                </button>
              </div>
            ))}
          </div>
        )}
        {queuedMessages.length > 0 && (
          <div className="composer-message-queue" aria-live="polite">
            {queuedMessages.map((item, index) => {
              const canSend = item.status === 'queued' || item.status === 'failed';
              const canMove = item.status !== 'sending';
              return (
                <div className={`composer-message-queue-item status-${item.status}`} key={item.id}>
                  <div className="composer-message-queue-copy">
                    <strong>{queueStatusLabel(item.status)}</strong>
                    <span>{item.text || (item.attachments.length > 0 ? '附件消息' : '空消息')}</span>
                    {item.attachments.length > 0 && <em>{queuedAttachmentSummary(item.attachments)}</em>}
                    {item.error && <em>{item.error}</em>}
                    {item.attachments.some((attachment) => attachment.type === 'local_file') && (
                      <div className="composer-message-queue-files">
                        {item.attachments.map((attachment) => attachment.type === 'local_file' ? (
                          <span className="composer-message-queue-file" key={attachment.id || attachment.path} title={attachment.path}>
                            <span aria-hidden="true" className="composer-file-icon" />
                            <span>
                              <strong>{attachment.name}</strong>
                              <small>{formatComposerAttachmentSize(attachment.sizeBytes)} · {localFileParentPath(attachment.path)}</small>
                            </span>
                          </span>
                        ) : null)}
                      </div>
                    )}
                  </div>
                  {canMove && (
                    <div className="composer-message-queue-move" aria-label="调整发送顺序">
                      <button
                        type="button"
                        onClick={() => onMoveQueuedMessage?.(item.id, -1)}
                        disabled={disabled || index === 0}
                        title="上移"
                        aria-label="上移队列消息"
                      >
                        ↑
                      </button>
                      <button
                        type="button"
                        onClick={() => onMoveQueuedMessage?.(item.id, 1)}
                        disabled={disabled || index === queuedMessages.length - 1}
                        title="下移"
                        aria-label="下移队列消息"
                      >
                        ↓
                      </button>
                    </div>
                  )}
                  {canSend && (
                    <button type="button" onClick={() => onSendQueuedNow?.(item.id)} disabled={disabled}>
                      {item.status === 'failed' ? '重试' : '调整方向'}
                    </button>
                  )}
                  {item.status !== 'sending' && (
                    <button type="button" onClick={() => onRemoveQueuedMessage?.(item.id)} disabled={disabled}>
                      移除
                    </button>
                  )}
                </div>
              );
            })}
          </div>
        )}
        <textarea
          className={voiceBusy ? `voice-${voiceState}` : undefined}
          id="message-composer"
          name="message"
          value={text}
          onBlur={() => setTimeout(() => { closeSkillPicker(); closePluginPicker(); }, 100)}
          onChange={(event) => changeText(event.target.value, event.target.selectionStart)}
          onKeyDown={keyDown}
          onPaste={paste}
          placeholder={voiceState === 'recording'
            ? voiceModeRef.current === 'shortcut' ? '正在听，松开空格后发送…' : '正在听，停止后会补充到输入框…'
            : voiceState === 'transcribing' ? '正在转写，请稍候…' : '要求后续变更'}
          ref={textareaRef}
          rows={3}
          disabled={disabled || voiceBusy}
        />
        <div className={voiceBusy ? 'composer-toolbar voice-active' : 'composer-toolbar'} aria-label="当前会话配置">
          {voiceBusy ? (
            <div className={`composer-voice-capture ${voiceState}`} aria-live="polite">
              <button
                className="composer-voice-cancel"
                type="button"
                onPointerDown={(event) => {
                  event.preventDefault();
                  event.stopPropagation();
                  cancelVoiceRecording();
                }}
                onClick={(event) => {
                  if (event.detail === 0) cancelVoiceRecording();
                }}
                aria-label="取消本次语音"
                title="取消本次语音"
              >
                ×
              </button>
              {voiceState === 'recording' ? (
                <div className="composer-voice-wave-wrap">
                  <div className="composer-voice-wave" aria-hidden="true">
                    {voiceLevels.map((level, index) => (
                      <i key={index} style={{ height: `${Math.max(3, Math.round(3 + level * 30))}px` }} />
                    ))}
                  </div>
                  <small>{voicePreview || '正在听…'}</small>
                </div>
              ) : (
                <div className="composer-voice-transcribing">
                  <span aria-hidden="true" />
                  <strong>正在转写</strong>
                  <small>{voiceModeRef.current === 'shortcut' ? '完成后会自动发送' : '完成后会补充到输入框'}</small>
                </div>
              )}
            </div>
          ) : (
            <>
          <button className="composer-add-image" disabled={disabled || running} onClick={() => fileInputRef.current?.click()} type="button" title="添加图片" aria-label="添加图片">
            +
          </button>
          {speechControl}
          <label className="composer-diagnostics" title="只记录本次运行的脱敏模型输入输出及工具详情；默认保留7天。脱敏无法保证识别所有敏感内容，发送后自动关闭。">
            <input type="checkbox" checked={captureDetails} disabled={disabled} onChange={(event) => setCaptureDetails(event.target.checked)} />
            记录本次详情
          </label>
          <div className="composer-permission-control">
            <button
              className={`composer-permission-trigger permission-${activePermission.value}`}
              aria-label="工具权限模式"
              aria-expanded={permissionPickerOpen}
              disabled={running}
              onBlur={() => setTimeout(() => setPermissionPickerOpen(false), 120)}
              onClick={() => setPermissionPickerOpen((current) => !current)}
              title={activePermission.detail}
              type="button"
            >
              <span className={`permission-glyph ${activePermission.icon}`} aria-hidden="true" />
              <span>{activePermission.label}</span>
              <span className="composer-permission-caret">⌄</span>
            </button>
            {permissionPickerOpen && (
              <div className="composer-permission-menu" role="menu">
                {TOOL_PERMISSION_OPTIONS.map((option) => (
                  <button
                    className={option.value === toolPermissionMode ? 'composer-permission-option active' : 'composer-permission-option'}
                    key={option.value}
                    onMouseDown={(event) => {
                      event.preventDefault();
                      selectToolPermissionMode(option.value);
                    }}
                    role="menuitemradio"
                    aria-checked={option.value === toolPermissionMode}
                    type="button"
                  >
                    <span className={`permission-glyph ${option.icon}`} aria-hidden="true" />
                    <span className="permission-option-copy">
                      <strong>{option.label}</strong>
                      <small>{option.detail}</small>
                    </span>
                    <span className="permission-check" aria-hidden="true" />
                  </button>
                ))}
              </div>
            )}
          </div>
          {contextUsageDetails && (
            <div className="context-usage" aria-label="上下文占用量">
              <div
                aria-describedby={contextUsagePopoverOpen ? contextUsagePopoverId : undefined}
                className="context-usage-trigger"
                onBlur={() => setContextUsagePopoverOpen(false)}
                onFocus={() => setContextUsagePopoverOpen(true)}
                onMouseEnter={() => setContextUsagePopoverOpen(true)}
                onMouseLeave={() => setContextUsagePopoverOpen(false)}
                ref={contextUsageTriggerRef}
                tabIndex={0}
              >
                <svg className="context-usage-ring" viewBox="0 0 24 24" aria-hidden="true">
                  <circle className="context-usage-track" cx="12" cy="12" r="9" />
                  <circle
                    className="context-usage-value"
                    cx="12"
                    cy="12"
                    r="9"
                    strokeDasharray={contextUsageDetails.circumference}
                    strokeDashoffset={contextUsageDetails.dashOffset}
                  />
                </svg>
                <span>{formatContextPercent(contextUsageDetails.usedPercent)}%</span>
              </div>
              {contextUsagePopover}
            </div>
          )}
          {currentModel && (
            <div className="composer-model-control" ref={modelControlRef}>
              <button
                className="composer-model-trigger"
                type="button"
                aria-label={`当前模型 ${currentModel}${reasoningEffortSupported ? `，思考强度${reasoningEffortLabel}` : ''}`}
                aria-expanded={modelMenuOpen}
                disabled={modelControlDisabled}
                onClick={() => {
                  setPermissionPickerOpen(false);
                  setModelMenuOpen((current) => !current);
                }}
                title={modelControlDisabled ? currentModel : `切换模型和思考强度（当前：${currentModel}）`}
              >
                <strong>{modelConfigBusy ? '切换中…' : currentModelLabel}</strong>
                {reasoningEffortSupported && <span>{reasoningEffortLabel}</span>}
                {!modelControlDisabled && <span className="composer-model-caret" aria-hidden="true" />}
              </button>
              {modelMenuOpen && !modelControlUnavailable && (
                <div className="composer-model-menu" role="dialog" aria-label="切换模型和思考强度">
                  <div className="composer-model-menu-title">模型</div>
                  <div className="composer-model-options" role="listbox" aria-label="可用模型">
                    <button
                      className={!configuredModel ? 'active' : ''}
                      type="button"
                      role="option"
                      aria-selected={!configuredModel}
                      disabled={modelConfigBusy}
                      onClick={() => void selectComposerModel('')}
                    >
                      <strong>公司默认</strong>
                      <span>{defaultModel || '未配置'}</span>
                    </button>
                    {selectableModels.map((modelName) => (
                      <button
                        className={configuredModel === modelName ? 'active' : ''}
                        key={modelName}
                        type="button"
                        role="option"
                        aria-selected={configuredModel === modelName}
                        disabled={modelConfigBusy}
                        onClick={() => void selectComposerModel(modelName)}
                      >
                        {modelName}
                      </button>
                    ))}
                  </div>
                  <div className="composer-reasoning-section">
                    <div className="composer-model-menu-title">思考强度</div>
                    {reasoningEffortSupported ? (
                      <div className="composer-reasoning-options" role="group" aria-label="思考强度">
                        {[
                          { value: '', label: defaultReasoningEffort ? `默认（${employeeReasoningEffortLabel(defaultReasoningEffort)}）` : '默认' },
                          { value: 'low', label: '低' },
                          { value: 'medium', label: '中' },
                          { value: 'high', label: '高' },
                          { value: 'xhigh', label: '很高' },
                        ].map((option) => (
                          <button
                            className={reasoningEffort === option.value ? 'active' : ''}
                            key={option.value || 'default'}
                            type="button"
                            aria-pressed={reasoningEffort === option.value}
                            disabled={modelConfigBusy}
                            onClick={() => void selectComposerReasoningEffort(option.value)}
                          >
                            {option.label}
                          </button>
                        ))}
                      </div>
                    ) : (
                      <span className="composer-reasoning-unsupported">当前模型不支持思考强度</span>
                    )}
                  </div>
                </div>
              )}
            </div>
          )}
            </>
          )}
          <div className="composer-spacer" />
          <button
            className={`composer-voice composer-voice-primary ${voiceState}`}
            disabled={disabled || voiceState === 'transcribing'}
            onPointerDown={handleVoiceButtonPointerDown}
            onClick={handleVoiceButtonClick}
            type="button"
            title={voiceState === 'recording' ? '停止录音并转写' : voiceState === 'transcribing' ? '正在转写语音' : '语音输入（也可长按空格说话）'}
            aria-label={voiceState === 'recording' ? '停止录音并转写' : voiceState === 'transcribing' ? '正在转写语音' : '语音输入，支持长按空格说话'}
          >
            <span />
          </button>
          {primaryAction === 'stop' ? (
            <button
              className="composer-stop"
              type="button"
              disabled={disabled || voiceBusy}
              onClick={onCancel}
              title="停止运行"
              aria-label="停止运行"
            >
              <span />
            </button>
          ) : (
            <button
              className="composer-send"
              type="submit"
              disabled={disabled || voiceBusy || !hasDraftContent}
              title={running ? '加入发送队列' : '发送'}
              aria-label={running ? '加入发送队列' : '发送'}
            >
              <span />
            </button>
          )}
        </div>
      </div>
      <input
        accept="image/png,image/jpeg,image/webp,image/gif"
        className="composer-file-input"
        onChange={selectFiles}
        ref={fileInputRef}
        type="file"
        multiple
      />
      {error && (
        <div className="modal-backdrop composer-error-backdrop" role="presentation" onMouseDown={() => setError('')}>
          <section className="team-error-dialog composer-error-dialog" role="alertdialog" aria-modal="true" aria-labelledby="composer-error-title" onMouseDown={(event) => event.stopPropagation()}>
            <div className="dialog-header">
              <h2 id="composer-error-title">语音或消息操作没有完成</h2>
              <button className="dialog-close" type="button" onClick={() => setError('')} aria-label="关闭">×</button>
            </div>
            <div className="dialog-body team-error-dialog-body"><p>{error}</p></div>
            <div className="dialog-actions"><button className="team-error-confirm-button" type="button" onClick={() => setError('')}>知道了</button></div>
          </section>
        </div>
      )}
      {previewAttachment && (
        <div className="image-preview-backdrop" onClick={() => setPreviewAttachment(null)} role="presentation">
          <section
            aria-label="图片预览"
            className="image-preview-dialog"
            onClick={(event) => event.stopPropagation()}
          >
            <button aria-label="关闭图片预览" className="image-preview-close" onClick={() => setPreviewAttachment(null)} type="button">
              ×
            </button>
            <img alt={previewAttachment.name || '图片预览'} className="image-preview-full" src={previewAttachment.dataUrl} />
          </section>
        </div>
      )}
      </form>
    </>
  );
}
