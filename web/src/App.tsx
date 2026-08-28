import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  cancelRun,
  archiveChairmanTodo,
  archiveConversation,
  archiveReminderTask,
  cancelReminderTask,
  createReminderTask,
  createChairmanTodo,
  createConversation,
  createMessage,
  createPendingInput,
  createContextCompressionRun,
  createSelfReviewRun,
  deleteConversation,
  generateAssistantProfile,
  approvePermission,
  listConversations,
  listArchivedConversations,
  listChairmanTodos,
  listEmployees,
  listReminderTasks,
  listAllModelOptions,
  loadCompanySettings,
  loadTextToSpeechSettings,
  loadAgentSettings,
  loadModelSettings,
  loadMessageNoticeSummary,
  loadPermissionSummary,
  loadTeamSettings,
  listPermissions,
  listWorkspaceOptions,
  loadConversation,
  markMessageNoticesRead,
  openConversationEvents,
  pickWorkspaceDirectory,
  pauseReminderTask,
  rejectPermission,
  renameConversation,
  restoreArchivedConversation,
  resumeReminderTask,
  rewriteTurn,
  saveCompanySettings,
  saveTextToSpeechSettings,
  updateChairmanTodo,
  updateEmployeeModelConfig,
  updateConversationSidebarOrder,
  type ConversationCreationMode,
  type ReminderTaskCreateInput,
} from './api/client';
import { ChatTimeline } from './components/ChatTimeline';
import { Composer, type ContextUsage } from './components/Composer';
import { BackgroundMusic, type BackgroundMusicScene } from './components/BackgroundMusic';
import { OfficeSpeechToggle } from './components/OfficeSpeechToggle';
import { EmployeeManagementPanel } from './components/EmployeeManagementPanel';
import { CompanyCommunicationWorkspace, type CommunicationFileChangeSelection } from './components/CompanyCommunicationWorkspace';
import {
  communicationPreferredConversation,
  communicationTeamLeader,
  type TeamWorkspaceTab,
} from './components/CompanyCommunicationWorkspace.helpers';
import { CreateEmployeeDialog } from './components/CreateEmployeeDialog';
import { InterfaceSoundEffects } from './components/InterfaceSoundEffects';
import type { EmployeeDetailTab } from './components/EmployeeManagementPanel';
import { NewConversationDialog } from './components/NewConversationDialog';
import { OnboardingModelDialog } from './components/OnboardingModelDialog';
import { PixelOfficeScene } from './components/PixelOfficeScene';
import { ApprovalCenter } from './components/ApprovalCenter';
import { SettingsPanel, normalizeCompanyDecorationTheme } from './components/SettingsPanel';
import { FriendsPanel } from './components/FriendsPanel';
import { socialSession, type SocialProfile } from './api/socialClient';
import type { SettingsTab } from './components/SettingsPanel';
import { chairmanAppearanceLabel } from './components/settings/companyInfo';
import { teamUserVisible } from './components/settings/settingsHelpers';
import { TeamContextPanel, TeamHome } from './components/TeamHome';
import { TeamTaskBoard } from './components/TeamTaskBoard';
import { TeamEmployeeEmptyState } from './components/TeamEmployeeEmptyState';
import type { TeamHomeTab } from './components/TeamHome';
import { conversationHistoryLoadRequest, DEFAULT_CONVERSATION_TURN_LIMIT, mergeTimelineHistoryPage, trimTimelineWindow } from './conversationPagination';
import { applyToolImagePreview, findToolItemIndex } from './timelineToolPreview';
import type { AgentEvent, ChairmanTodo, CompanySettings, Conversation, ConversationAgent, ConversationPageInfo, ConversationTurnSnapshot, Employee, Message, MessageAttachment, MessageNoticeSummary, MessageNoticeTargetType, MessageSubmitOptions, ModelOption, ModelSettings, PermissionRecord, PluginMention, ReminderTask, RunSnapshot, TeamConfig, TextToSpeechSettings, TimelineItem, TimelineRunStatus, TokenUsagePayload, ToolPermissionMode, WorkspaceFileReference, WorkspaceOption } from './types/events';
import type { ChairmanTodoFormInput } from './components/pixel-office/officeScene';
import {
  agentSelectValueForConversation,
  clearFriendUnread,
  composerModelName,
  conversationHistoryAgentId,
  conversationsWithEmployeeProfile,
  incrementFriendUnread,
  normalizeFriendUnreadCounts,
  nextDefaultTeamName,
  officeSpeechFailureNotice,
  permissionRecordsForTarget,
  shouldCountIncomingFriendMessage,
  toolEventRefreshesCompanyDirectory,
  totalFriendUnread,
  type FriendUnreadCounts,
} from './App.helpers';
import { composerDraftKey } from './utils/composerDrafts';
import {
  createComposerQueuedMessage,
  enqueueComposerMessage,
  findQueuedMessage,
  markQueuedMessageFailed,
  markQueuedMessageSending,
  moveQueuedMessage,
  queuedMessageErrorText,
  queuedMessagesForTarget,
  queuedMessagesReadyForFlush,
  removeQueuedMessage,
  type ComposerQueuedMessage,
  type ComposerQueueState,
} from './composerQueue';
import { appendUniqueMessageItem, completeAssistantResponse, itemsForAgent, messageToItem } from './timelineMessageHelpers';
import { findEditableMessage } from './timelineEditHelpers';
import { externalInputLabel, messageItemsForTurn, publicGroupMessageItem } from './turnTimelineItems';
import { ASSISTANT_APPEARANCES, CHAIRMAN_APPEARANCES, DEFAULT_CHAIRMAN_APPEARANCE, EXECUTIVE_ASSISTANT_APPEARANCE } from './utils/officeAppearance';
import { normalizeOfficeBackgroundStyle } from './utils/officeBackgroundStyles';
import { officeCharacterPortraitPath } from './utils/officeSpritePaths';
import { shouldInterruptVoiceSubmission } from './utils/officeSpeechSettings';
import { parseContextCompressionCommand } from './utils/contextCompressionCommand';
import { isEmptyTeamConversation, teamComposerSuggestions } from './utils/teamEmployeeUx';
import { base64PcmToArrayBuffer, createStreamingPcmPlayer, normalizeOfficeSpeechPlaybackMode, type StreamingPcmPlayer } from './utils/voicePlayback';
import { DOUBLE_ESCAPE_STOP_INTERVAL_MS, doubleEscapeStopShortcutAction } from './utils/keyboardShortcuts';

const TOOL_PERMISSION_MODE_KEY = 'nocode-tool-permission-mode';
const CONTEXT_USAGE_CACHE_PREFIX = 'nocode-context-usage:';
const AGENT_CONTEXT_USAGE_CACHE_PREFIX = 'nocode-agent-context-usage:';
const GROUP_CHAT_ID = 'group';
const COMPANY_COMMUNICATION_NOTICE_TARGET_ID = 'company';
const TEAM_MANAGEMENT_NOTICE_TARGET_ID = 'team';
const MESSAGE_NOTICE_REFRESH_DELAY_MS = 180;
const FRIEND_UNREAD_STORAGE_PREFIX = 'nocode-friend-unread:';
const FIRST_TEAM_CREATION_DEFERRED_KEY = 'nocode-first-team-creation-deferred';

type OfficeChatTarget = {
  conversationId: string;
  agentId: string;
};

type OfficeSpeechState = 'idle' | 'loading' | 'playing';

type PushedSpeechBuffer = {
  messageId: string;
  sampleRate: number;
  chunks: ArrayBuffer[];
  done: boolean;
  waiters: Array<() => void>;
};

type SpeechAudioEvent = Extract<AgentEvent, { type: 'speech.audio.start' | 'speech.audio.chunk' | 'speech.audio.done' | 'speech.audio.error' }>;

function isSpeechAudioEvent(event: AgentEvent): event is SpeechAudioEvent {
  return event.type === 'speech.audio.start'
    || event.type === 'speech.audio.chunk'
    || event.type === 'speech.audio.done'
    || event.type === 'speech.audio.error';
}

function readInitialChatFontSize() {
  const stored = Number(localStorage.getItem('nocode-chat-font-size'));
  return Number.isFinite(stored) ? Math.min(Math.max(stored, 13), 20) : 16;
}

function readInitialToolPermissionMode(): ToolPermissionMode {
  return localStorage.getItem(TOOL_PERMISSION_MODE_KEY) === 'default' ? 'default' : 'full_access';
}

function normalizeContextUsage(payload: unknown): ContextUsage | null {
  const raw = payload && typeof payload === 'object' && 'payload' in payload
    ? (payload as { payload?: unknown }).payload
    : payload;
  if (!raw || typeof raw !== 'object') {
    return null;
  }
  const value = raw as Partial<TokenUsagePayload & ContextUsage & {
    preTokens: number;
    postTokens: number;
    summarizedMessageCount: number;
  }>;
  const hasCacheRead = Object.prototype.hasOwnProperty.call(value, 'cache_read_input_tokens');
  const cacheRead = Number(value.cache_read_input_tokens);
  const isCompressionUsage = value.usageKind === 'context_compression'
    || Object.prototype.hasOwnProperty.call(value, 'postTokens');
  return {
    input: isCompressionUsage ? 0 : Number(value.input_tokens ?? value.input) || 0,
    output: isCompressionUsage ? 0 : Number(value.output_tokens ?? value.output) || 0,
    ...(!isCompressionUsage && hasCacheRead && Number.isFinite(cacheRead) ? { cacheRead: Math.max(0, cacheRead) } : {}),
    contextWindow: Number(value.context_window ?? value.contextWindow) || 0,
    tokensLeft: Number(value.tokens_left ?? value.tokensLeft) || 0,
    tokensLeftPercent: Number(value.tokens_left_percent ?? value.tokensLeftPercent) || 0,
    usageKind: isCompressionUsage ? 'context_compression' : 'model_turn',
    ...(isCompressionUsage ? {
      preTokens: Math.max(0, Number(value.preTokens) || 0),
      postTokens: Math.max(0, Number(value.postTokens) || 0),
      summarizedMessageCount: Math.max(0, Number(value.summarizedMessageCount) || 0),
    } : {}),
  };
}

function cachedContextUsagePayload(usage: ContextUsage) {
  return {
    input_tokens: usage.input,
    output_tokens: usage.output,
    ...(usage.cacheRead !== undefined ? { cache_read_input_tokens: usage.cacheRead } : {}),
    context_window: usage.contextWindow,
    tokens_left: usage.tokensLeft,
    tokens_left_percent: usage.tokensLeftPercent,
    usageKind: usage.usageKind,
    ...(usage.usageKind === 'context_compression' ? {
      preTokens: usage.preTokens,
      postTokens: usage.postTokens,
      summarizedMessageCount: usage.summarizedMessageCount,
    } : {}),
  };
}

function contextUsageCacheKey(conversationId: string) {
  return `${CONTEXT_USAGE_CACHE_PREFIX}${conversationId}`;
}

function agentContextUsageCacheKey(conversationId: string, agentId: string) {
  return `${AGENT_CONTEXT_USAGE_CACHE_PREFIX}${conversationId}:${agentId}`;
}

function readCachedContextUsage(conversationId: string): ContextUsage | null {
  try {
    const cached = localStorage.getItem(contextUsageCacheKey(conversationId));
    return cached ? normalizeContextUsage(JSON.parse(cached)) : null;
  } catch {
    return null;
  }
}

function writeCachedContextUsage(conversationId: string, usage: ContextUsage) {
  if (!conversationId || usage.contextWindow <= 0) {
    return;
  }
  localStorage.setItem(contextUsageCacheKey(conversationId), JSON.stringify(cachedContextUsagePayload(usage)));
}

function readCachedAgentContextUsage(conversationId: string, agents: ConversationAgent[]): Record<string, ContextUsage> {
  const cachedUsage: Record<string, ContextUsage> = {};
  for (const agent of agents) {
    try {
      const cached = localStorage.getItem(agentContextUsageCacheKey(conversationId, agent.id));
      const usage = cached ? normalizeContextUsage(JSON.parse(cached)) : null;
      if (usage) {
        cachedUsage[agent.id] = usage;
      }
    } catch {
      // 忽略损坏缓存，等待下一次运行重新写入。
    }
  }
  return cachedUsage;
}

function writeCachedAgentContextUsage(conversationId: string, agentId: string, usage: ContextUsage) {
  if (!conversationId || !agentId || usage.contextWindow <= 0) {
    return;
  }
  localStorage.setItem(agentContextUsageCacheKey(conversationId, agentId), JSON.stringify(cachedContextUsagePayload(usage)));
}

function removeCachedContextUsage(conversationId: string) {
  localStorage.removeItem(contextUsageCacheKey(conversationId));
  const agentPrefix = `${AGENT_CONTEXT_USAGE_CACHE_PREFIX}${conversationId}:`;
  for (let index = localStorage.length - 1; index >= 0; index -= 1) {
    const key = localStorage.key(index);
    if (key?.startsWith(agentPrefix)) {
      localStorage.removeItem(key);
    }
  }
}

function hasConfiguredModel(settings: ModelSettings) {
  if (settings.defaultModel?.trim()) {
    return true;
  }
  return settings.providers.some((provider) => (
    provider.enabled
    && provider.apiKeyConfigured
    && (provider.models.length > 0 || settings.model.trim() !== '')
  ));
}

function appTeamName(conversation: Conversation | null | undefined) {
  return conversation?.team?.name?.trim() || conversation?.team?.teamTemplateId || conversation?.title?.trim() || '这个团队';
}

function selectConversationAgent(agents: ConversationAgent[], preferredId: string) {
  if (preferredId === GROUP_CHAT_ID) {
    return GROUP_CHAT_ID;
  }
  if (agents.some((agent) => agent.id === preferredId)) {
    return preferredId;
  }
  return agents[0]?.id || preferredId;
}

const OWNER_APPEARANCE_OPTIONS = CHAIRMAN_APPEARANCES.map((appearance, index) => ({
  value: appearance,
  label: chairmanAppearanceLabel(appearance),
  src: officeCharacterPortraitPath(appearance),
}));
const ASSISTANT_APPEARANCE_OPTIONS = ASSISTANT_APPEARANCES.map((appearance, index) => ({
  value: appearance,
  label: `形象${index + 1}`,
  src: officeCharacterPortraitPath(appearance),
}));

function normalizeOwnerAppearance(value: string | undefined) {
  const candidate = value?.trim() || '';
  return CHAIRMAN_APPEARANCES.includes(candidate as (typeof CHAIRMAN_APPEARANCES)[number]) ? candidate : DEFAULT_CHAIRMAN_APPEARANCE;
}

function normalizeAssistantAppearance(value: string | undefined) {
  const candidate = value?.trim() || '';
  return ASSISTANT_APPEARANCES.includes(candidate as (typeof ASSISTANT_APPEARANCES)[number]) ? candidate : EXECUTIVE_ASSISTANT_APPEARANCE;
}

function backgroundMusicScene({
  showOwnerSetup,
  page,
  sessionView,
  officeConversationKind,
  teamHomeTab,
}: {
  showOwnerSetup: boolean;
  page: 'chat' | 'settings' | 'employees' | 'social';
  sessionView: 'office' | 'workspace';
  officeConversationKind?: Conversation['kind'];
  teamHomeTab: TeamHomeTab;
}): BackgroundMusicScene {
  if (showOwnerSetup) return 'onboarding';
  if (page === 'settings') return 'settings';
  if (page === 'employees') return 'employees';
  if (sessionView === 'office') {
    return officeConversationKind === 'company' ? 'company-office' : 'team-office';
  }
  switch (teamHomeTab) {
    case 'changes':
      return 'code-review';
    case 'terminal':
      return 'terminal';
    case 'files':
      return 'files';
    case 'overview':
    default:
      return 'team-overview';
  }
}

function groupDeliveryItems(event: Extract<AgentEvent, { type: 'agent.message_delivered' }>): TimelineItem[] {
  if (event.scope !== GROUP_CHAT_ID || event.direction !== 'outbound') {
    return [];
  }
  const groupMessageId = event.groupMessageId || event.messageId;
  const out: TimelineItem[] = [];
  if (event.fromAgentId !== 'user') {
    out.push({
      id: `group-message-${groupMessageId}`,
      kind: 'group-message',
      content: event.content,
      senderName: event.fromAgentName,
      senderAgentId: event.fromAgentId,
      direction: 'incoming',
      agentId: GROUP_CHAT_ID,
      createdAt: event.createdAt,
    });
  }
  return out;
}

function shortProcessMessage(content: string) {
  const text = content.trim().split('\n')[0]?.trim() || '';
  return [...text].length > 120 ? `${[...text].slice(0, 120).join('')}…` : text;
}

function metadataText(metadata: Record<string, unknown> | undefined, ...keys: string[]) {
  for (const key of keys) {
    const value = metadata?.[key];
    if (typeof value === 'string' && value.trim()) {
      return value.trim();
    }
  }
  return '';
}

function injectedSourceLabel(event: Extract<AgentEvent, { type: 'runtime.context_injected' }>) {
  return event.payload.channelName?.trim()
    || event.payload.channel?.trim()
    || event.payload.title?.trim()
    || '运行上下文';
}

function injectedMessageAttachments(event: Extract<AgentEvent, { type: 'runtime.context_injected' }>): MessageAttachment[] | undefined {
  const attachments: MessageAttachment[] = [];
  (event.payload.contentBlocks || []).forEach((block, index) => {
    if (block.type === 'image_url' && block.imageUrl) {
      const mimeType = /^data:([^;,]+)/.exec(block.imageUrl)?.[1] || 'image/*';
      attachments.push({ id: `${event.payload.messageId}-image-${index}`, type: 'image', mimeType, dataUrl: block.imageUrl });
      return;
    }
    if (block.type === 'local_file_path' && block.filePath) {
      attachments.push({
        id: `${event.payload.messageId}-file-${index}`,
        type: 'local_file',
        path: block.filePath,
        name: block.fileName || block.filePath.split(/[\\/]/).pop() || '本地文件',
        sizeBytes: block.fileSizeBytes || 0,
      });
    }
  });
  return attachments.length > 0 ? attachments : undefined;
}

function contextInjectedItem(event: Extract<AgentEvent, { type: 'runtime.context_injected' }>, agentId?: string): TimelineItem {
  const inboxBatch = {
    id: event.payload.batchId,
    index: event.payload.batchIndex,
    size: event.payload.batchSize,
  };
  return {
    id: event.payload.messageId,
    kind: 'process-message',
    direction: 'injected',
    source: event.payload.source,
    title: event.payload.title || '运行上下文',
    summary: event.payload.summary,
    content: event.payload.content || event.payload.summary,
    attachments: event.payload.source === 'social_group_message' ? undefined : injectedMessageAttachments(event),
    socialAttachments: event.payload.source === 'social_group_message' ? event.payload.attachments : undefined,
    createdAt: event.payload.sourceCreatedAt || event.createdAt,
    channel: injectedSourceLabel(event),
    senderName: event.payload.senderName || metadataText(event.payload.metadata, 'senderName', 'sender_name', 'fromAgentName', 'from_agent_name'),
    status: 'delivered',
    metadata: event.payload.metadata,
    inboxBatch,
    agentId,
    runId: event.runId,
    runStatus: 'running',
  };
}

function deliveryProcessItem(event: Extract<AgentEvent, { type: 'agent.message_delivered' }>, agentId?: string): TimelineItem | null {
  if (event.direction !== 'outbound' || event.fromAgentId === 'user') {
    return null;
  }
  const channel = event.scope || 'direct';
  const targetName = event.scope === 'group'
    ? '群聊'
    : event.scope === 'company'
      ? event.toAgentName || '跨公司员工'
      : event.toAgentName || '员工';
  const title = event.scope === 'group'
    ? '已发送群聊消息'
    : event.scope === 'company'
      ? '已发送跨公司消息'
      : '已发送员工消息';
  return {
    id: `${event.runId}-delivery-${event.groupMessageId || event.messageId}`,
    kind: 'process-message',
    toolCallId: event.toolCallId,
    direction: 'outbound',
    source: channel,
    title,
    summary: shortProcessMessage(event.content),
    content: event.content,
    channel: channel === 'group' ? '群聊' : channel === 'company' ? '跨公司通讯' : '员工私聊',
    senderName: event.fromAgentName,
    targetName,
    status: 'delivered',
    createdAt: event.createdAt,
    metadata: event.metadata,
    agentId,
    runId: event.runId,
    runStatus: 'running',
  };
}

function permissionItem(event: Extract<AgentEvent, { type: 'tool.permission_required' }>, agentId?: string): TimelineItem {
  return {
    id: `permission-${event.permissionId}`,
    kind: 'permission',
    permissionId: event.permissionId,
    toolCallId: event.toolCallId,
    toolName: event.name,
    toolDisplayName: event.displayName,
    status: 'waiting',
    agentId,
    runId: event.runId,
    runStatus: 'running',
  };
}

function settlePermissionItem(
  items: TimelineItem[],
  event: Extract<AgentEvent, { type: 'tool.permission_approved' | 'tool.permission_rejected' }>,
): TimelineItem[] {
  return items.map((item) => item.kind === 'permission' && item.permissionId === event.permissionId
    ? {
      ...item,
      status: event.type === 'tool.permission_approved' ? 'approved' : 'rejected',
      toolDisplayName: event.displayName || item.toolDisplayName,
      reason: event.reason,
    }
    : item);
}

function appendUniqueItems(items: TimelineItem[], nextItems: TimelineItem[]) {
  const itemKey = (item: TimelineItem) => {
    const sourceMessageId = 'sourceMessageId' in item ? item.sourceMessageId : undefined;
    const agentId = 'agentId' in item ? item.agentId || '' : '';
    return sourceMessageId ? `${agentId}:source:${sourceMessageId}` : `id:${item.id}`;
  };
  const seen = new Set(items.map(itemKey));
  const out = [...items];
  for (const item of nextItems) {
    const key = itemKey(item);
    if (seen.has(key)) {
      continue;
    }
    seen.add(key);
    out.push(item);
  }
  return out;
}

function assistantMessageId(runId: string) {
  return `assistant-${runId}`;
}

function nextAssistantMessageId(items: TimelineItem[], runId: string) {
  const baseId = assistantMessageId(runId);
  const usedIds = new Set(items.map((item) => item.id));
  if (!usedIds.has(baseId)) {
    return baseId;
  }
  let index = 2;
  while (usedIds.has(`${baseId}-${index}`)) {
    index += 1;
  }
  return `${baseId}-${index}`;
}

function reusableAssistantMessageId(items: TimelineItem[], runId: string) {
  const baseId = assistantMessageId(runId);
  for (let index = items.length - 1; index >= 0; index -= 1) {
    const item = items[index];
    if (
      item.kind === 'message' &&
      item.role === 'assistant' &&
      !item.showingThinking &&
      (item.id === baseId || item.id.startsWith(`${baseId}-`))
    ) {
      return item.id;
    }
    if (item.kind === 'message' && item.role !== 'assistant') {
      return null;
    }
    if (item.kind === 'notice' || item.kind === 'tool' || item.kind === 'file' || item.kind === 'status' || item.kind === 'context-compression' || item.kind === 'permission' || item.kind === 'process-message') {
      return null;
    }
  }
  return null;
}

function assistantTargetMessageId(items: TimelineItem[], runId: string) {
  return reusableAssistantMessageId(items, runId) ?? nextAssistantMessageId(items, runId);
}

function assistantThinkingTargetMessageId(items: TimelineItem[], runId: string) {
  return nextAssistantMessageId(items, runId);
}

function selfReviewItemId(runId: string) {
  return `self-review-${runId}`;
}

function contextCompressionItemId(runId: string) {
  return `context-compression-${runId}`;
}

function startContextCompression(items: TimelineItem[], runId: string, agentId?: string, keepRecentModelCalls = 10): TimelineItem[] {
  const id = contextCompressionItemId(runId);
  if (items.some((item) => item.id === id && item.kind === 'context-compression')) {
    return items;
  }
  return [...items, {
    id,
    kind: 'context-compression',
    summary: '',
    status: 'running',
    keepRecentModelCalls,
    agentId,
    runId,
    runStatus: 'running',
  }];
}

function completeContextCompression(
  items: TimelineItem[],
  runId: string,
  payload: Extract<AgentEvent, { type: 'context_compression.completed' }>['payload'],
  agentId?: string,
): TimelineItem[] {
  const id = contextCompressionItemId(runId);
  const completed: Extract<TimelineItem, { kind: 'context-compression' }> = {
    id,
    kind: 'context-compression',
    summary: payload.summary || '',
    status: 'completed',
    changed: payload.changed,
    preTokens: payload.preTokens,
    postTokens: payload.postTokens,
    summarizedMessageCount: payload.summarizedMessageCount,
    keepRecentModelCalls: payload.keepRecentModelCalls || 10,
    agentId,
    runId,
    runStatus: 'running',
  };
  if (!items.some((item) => item.id === id && item.kind === 'context-compression')) {
    return [...items, completed];
  }
  return items.map((item) => item.id === id && item.kind === 'context-compression' ? completed : item);
}

function appendSelfReviewText(items: TimelineItem[], runId: string, text: string, agentId?: string): TimelineItem[] {
  const id = selfReviewItemId(runId);
  if (!items.some((item) => item.id === id && item.kind === 'self-review')) {
    return [...items, { id, kind: 'self-review', content: text, status: 'running', agentId, runId, runStatus: 'running' }];
  }
  return items.map((item) =>
    item.id === id && item.kind === 'self-review'
      ? { ...item, content: item.content + text, status: 'running' }
      : item,
  );
}

function completeSelfReview(items: TimelineItem[], runId: string, text: string, path?: string, agentId?: string): TimelineItem[] {
  const id = selfReviewItemId(runId);
  if (!items.some((item) => item.id === id && item.kind === 'self-review')) {
    return [...items, { id, kind: 'self-review', content: text, status: 'completed', path, agentId, runId, runStatus: 'running' }];
  }
  return items.map((item) =>
    item.id === id && item.kind === 'self-review'
      ? { ...item, content: text || item.content, status: 'completed', path: path || item.path }
      : item,
  );
}

function appendThinkingToAssistant(items: TimelineItem[], targetId: string, runId: string, text: string, agentId?: string, createdAt?: string): string {
  const existing = items.find((item) => item.id === targetId && item.kind === 'message');
  if (existing && existing.kind === 'message') {
    existing.createdAt = existing.createdAt || createdAt;
    existing.thinkingContent = `${existing.thinkingContent || ''}${text}`;
    if (existing.showingThinking || !existing.content) {
      existing.content = existing.thinkingContent;
      existing.showingThinking = true;
    }
  } else {
    items.push({ id: targetId, kind: 'message', role: 'assistant', content: text, thinkingContent: text, showingThinking: true, agentId, runId, runStatus: 'running', createdAt });
  }
  return targetId;
}

function removeTransientAssistantMessagesForRun(items: TimelineItem[], runId: string): TimelineItem[] {
  const baseId = assistantMessageId(runId);
  return items.filter((item) => {
    if (item.kind !== 'message' || item.role !== 'assistant') {
      return true;
    }
    if (item.runId === runId) {
      return false;
    }
    return item.id !== baseId && !item.id.startsWith(`${baseId}-`);
  });
}

function extractStructuredErrorMessage(message: string): string {
  const bodyStart = message.indexOf('body=');
  if (bodyStart < 0) {
    return '';
  }
  const bodyText = message.slice(bodyStart + 'body='.length).trim();
  try {
    const body = JSON.parse(bodyText) as { error?: { message?: unknown } };
    return typeof body.error?.message === 'string' ? body.error.message.trim() : '';
  } catch {
    const match = bodyText.match(/"message"\s*:\s*"([^"]+)"/);
    return match?.[1]?.trim() || '';
  }
}

function userVisibleRetryReason(message: string): string {
  const structuredMessage = extractStructuredErrorMessage(message);
  if (message.includes('status=429') || structuredMessage.includes('访问量过大')) {
    return structuredMessage || '模型当前访问量过大，请稍后再试。';
  }
  if (structuredMessage) {
    return structuredMessage;
  }
  return '模型服务暂时没有响应，请稍后再试。';
}

export function appendRunRetryingStatus(
  items: TimelineItem[],
  event: Extract<AgentEvent, { type: 'run.retrying' }>,
  agentId?: string,
): TimelineItem[] {
  const retryItem: TimelineItem = {
    id: `${event.runId}-retry-${event.attempt}`,
    kind: 'status',
    text: `正在重试：${userVisibleRetryReason(event.message)}`,
    tone: 'muted',
    agentId,
    runId: event.runId,
    runStatus: 'running',
  };
  const withoutTransient = removeTransientAssistantMessagesForRun(items, event.runId);
  const next: TimelineItem[] = [];
  let inserted = false;
  for (const item of withoutTransient) {
    if (item.id === retryItem.id && item.kind === 'status') {
      if (!inserted) {
        next.push(retryItem);
        inserted = true;
      }
      continue;
    }
    next.push(item);
  }
  if (!inserted) {
    next.push(retryItem);
  }
  return next;
}

function settleRunningToolsForRun(items: TimelineItem[], runId: string, status: 'completed' | 'failed' | 'cancelled', resultSummary: string) {
  return items.map((item) =>
    item.kind === 'tool' && item.status === 'running' && item.runId === runId
      ? { ...item, status, resultSummary: item.resultSummary || resultSummary }
      : item,
  );
}

function settleTimelineRun(items: TimelineItem[], runId: string, runStatus: Exclude<TimelineRunStatus, 'running'>): TimelineItem[] {
  return items.map((item) =>
    item.runId === runId
      ? { ...item, runStatus }
      : item,
  );
}

function upsertRunBoundary(
  items: TimelineItem[],
  runId: string,
  phase: 'started' | 'completed' | 'failed' | 'cancelled',
  createdAt: string | undefined,
  agentId?: string,
  turnId?: string,
) {
  const terminal = phase !== 'started';
  const id = `${runId}-boundary-${terminal ? 'finished' : 'started'}`;
  const boundary: TimelineItem = {
    id,
    kind: 'run-boundary',
    phase,
    createdAt: createdAt || new Date().toISOString(),
    agentId,
    turnId,
    runId,
    runStatus: phase === 'started' ? 'running' : phase,
  };
  if (items.some((item) => item.id === id)) {
    return items.map((item) => item.id === id ? boundary : item);
  }
  return [...items, boundary];
}

function timelineRunStatus(status: string): TimelineRunStatus {
  if (status === 'completed' || status === 'failed' || status === 'cancelled') {
    return status;
  }
  return 'running';
}

function settleSelfReviewForRun(items: TimelineItem[], runId: string, status: 'interrupted' | 'failed'): TimelineItem[] {
  const targetId = selfReviewItemId(runId);
  return items.map((item) =>
    item.id === targetId && item.kind === 'self-review' && item.status === 'running'
      ? { ...item, status }
      : item,
  );
}

function settleContextCompressionForRun(items: TimelineItem[], runId: string, status: 'interrupted' | 'failed'): TimelineItem[] {
  const targetId = contextCompressionItemId(runId);
  return items.map((item) =>
    item.id === targetId && item.kind === 'context-compression' && item.status === 'running'
      ? { ...item, status }
      : item,
  );
}

const RUN_EVENT_NAMES = [
  'run.started',
  'assistant.thinking',
  'assistant.delta',
  'assistant.completed',
  'tool.started',
  'tool.permission_required',
  'tool.permission_approved',
  'tool.permission_rejected',
  'tool.completed',
  'tool.image',
  'tool.cancelled',
  'file.changed',
  'agent.message_delivered',
  'message.added',
  'conversation.updated',
  'runtime.auto_compact_start',
  'runtime.auto_compact_done',
  'runtime.auto_compact_failed',
  'runtime.token_usage',
  'runtime.context_injected',
  'run.retrying',
  'speech.audio.start',
  'speech.audio.chunk',
  'speech.audio.done',
  'speech.audio.error',
  'self_review.started',
  'self_review.delta',
  'self_review.completed',
  'context_compression.started',
  'context_compression.completed',
  'run.completed',
  'run.cancelled',
  'run.failed',
] as const;

const TERMINAL_RUN_STATUSES = new Set(['completed', 'failed', 'cancelled']);

function toolStatusFromResult(result: string | undefined, isError = false): 'completed' | 'failed' {
  return isError || (result || '').trim().startsWith('错误') ? 'failed' : 'completed';
}

function timeValue(value?: string) {
  if (!value) {
    return Number.POSITIVE_INFINITY;
  }
  const parsed = Date.parse(value);
  return Number.isNaN(parsed) ? Number.POSITIVE_INFINITY : parsed;
}

function stableSortByCreatedAt<T extends { createdAt?: string }>(values: T[]) {
  return values
    .map((value, index) => ({ value, index }))
    .sort((left, right) => {
      const delta = timeValue(left.value.createdAt) - timeValue(right.value.createdAt);
      return delta !== 0 ? delta : left.index - right.index;
    })
    .map(({ value }) => value);
}

function replayConversation(
  turns: ConversationTurnSnapshot[],
): { items: TimelineItem[]; contextUsage: ContextUsage | null; agentContextUsage: Record<string, ContextUsage> } {
  const items: TimelineItem[] = [];
  const sortedTurns = stableSortByCreatedAt(turns);
  const runs = sortedTurns.flatMap((turn) => turn.runs);
  const sortedRuns = stableSortByCreatedAt(runs);
  const runsById = new Map(sortedRuns.map((run) => [run.id, run]));
  const replayedMessageIds = new Set<string>();
  const orderedEntries = sortedTurns
    .flatMap((turn) => turn.items.map((item) => ({ item, turn })))
    .sort((left, right) => left.item.sequence - right.item.sequence);
  const injectedMessageIds = new Set(orderedEntries.flatMap(({ item }) => (
    item.kind === 'event' && item.event?.type === 'runtime.context_injected'
      ? [item.event.payload.messageId]
      : []
  )));
  let assistantId: string | null = null;
  let thinkingId: string | null = null;

  let replayContextUsage: ContextUsage | null = null;
  const replayAgentContextUsage: Record<string, ContextUsage> = {};

  function resetMessageCursors() {
    assistantId = null;
    thinkingId = null;
  }

  function apply(event: AgentEvent, agentId?: string, turnId?: string) {
    if (event.type === 'run.started') {
      resetMessageCursors();
      items.splice(0, items.length, ...upsertRunBoundary(items, event.runId, 'started', event.createdAt, agentId, turnId));
      return;
    }
    if (event.type === 'assistant.delta') {
      thinkingId = null;
      const targetId = assistantId ?? assistantTargetMessageId(items, event.runId);
      assistantId = targetId;
      const existing = items.find((item) => item.id === targetId && item.kind === 'message');
      if (existing && existing.kind === 'message') {
        existing.content = (existing.showingThinking ? '' : existing.content) + event.text;
        existing.showingThinking = false;
      } else {
        items.push({ id: targetId, kind: 'message', role: 'assistant', content: event.text, agentId, runId: event.runId, runStatus: 'running', createdAt: event.createdAt });
      }
      return;
    }
    if (event.type === 'assistant.thinking') {
      assistantId = null;
      const targetId = thinkingId ?? assistantThinkingTargetMessageId(items, event.runId);
      thinkingId = appendThinkingToAssistant(items, targetId, event.runId, event.text, agentId, event.createdAt);
      return;
    }
    if (event.type === 'assistant.completed') {
      const next = completeAssistantResponse(items, event.runId, event.messageId);
      items.splice(0, items.length, ...next);
      resetMessageCursors();
      return;
    }
    if (event.type === 'tool.started') {
      resetMessageCursors();
      const toolCallId = event.toolCallId || `${event.runId}-${items.length}`;
      items.push({ id: toolCallId, kind: 'tool', runId: event.runId, runStatus: 'running', toolCallId, name: event.name, displayName: event.displayName, groupId: event.groupId, status: 'running', arguments: event.arguments, agentId });
      return;
    }
    if (event.type === 'tool.permission_required') {
      resetMessageCursors();
      if (!items.some((item) => item.kind === 'permission' && item.permissionId === event.permissionId)) {
        items.push(permissionItem(event, agentId));
      }
      return;
    }
    if (event.type === 'tool.permission_approved' || event.type === 'tool.permission_rejected') {
      resetMessageCursors();
      items.splice(0, items.length, ...settlePermissionItem(items, event));
      return;
    }
    if (event.type === 'tool.completed' || event.type === 'tool.cancelled') {
      assistantId = null;
      const item = items[findToolItemIndex(items, event.toolCallId, event.name, event.runId)];
      if (item && item.kind === 'tool') {
        item.status = event.type === 'tool.cancelled' ? 'cancelled' : toolStatusFromResult(event.resultSummary, 'isError' in event && event.isError);
        item.resultSummary = event.resultSummary;
        item.displayName = event.displayName || item.displayName;
        item.groupId = event.groupId || item.groupId;
      }
      return;
    }
    if (event.type === 'tool.image') {
      assistantId = null;
      const nextItems = applyToolImagePreview(items, event);
      if (nextItems !== items) {
        items.splice(0, items.length, ...nextItems);
      }
      return;
    }
    if (event.type === 'file.changed') {
      assistantId = null;
      items.push({ id: `${event.toolCallId}-file-${items.length}`, kind: 'file', toolCallId: event.toolCallId, path: event.path, summary: event.summary, changeType: event.changeType, diff: event.diff, agentId, runId: event.runId, runStatus: 'running' });
      return;
    }
    if (event.type === 'agent.message_delivered') {
      resetMessageCursors();
      if (event.scope === GROUP_CHAT_ID) {
        items.splice(0, items.length, ...appendUniqueItems(items, groupDeliveryItems(event)));
      }
      const item = deliveryProcessItem(event, agentId);
      if (item && !items.some((current) => current.id === item.id)) {
        items.push(item);
      }
      return;
    }
    if (event.type === 'runtime.context_injected') {
      resetMessageCursors();
      const item = contextInjectedItem(event, agentId);
      if (item && !items.some((current) => current.id === item.id)) {
        items.push(item);
      }
      return;
    }
    if (event.type === 'message.added') {
      return;
    }
    if (event.type === 'run.retrying') {
      resetMessageCursors();
      const next = appendRunRetryingStatus(items, event, agentId);
      items.splice(0, items.length, ...next);
      return;
    }
    if (event.type === 'run.failed') {
      resetMessageCursors();
      const next = settleTimelineRun(settleContextCompressionForRun(settleSelfReviewForRun(settleRunningToolsForRun(items, event.runId, 'failed', event.error), event.runId, 'failed'), event.runId, 'failed'), event.runId, 'failed');
      items.splice(0, items.length, ...upsertRunBoundary(next, event.runId, 'failed', event.createdAt, agentId, turnId));
      items.push({ id: `${event.runId}-failed`, kind: 'status', text: userVisibleRetryReason(event.error), tone: 'error', agentId, runId: event.runId, runStatus: 'failed' });
      return;
    }
    if (event.type === 'run.cancelled') {
      resetMessageCursors();
      const next = settleTimelineRun(settleContextCompressionForRun(settleSelfReviewForRun(settleRunningToolsForRun(items, event.runId, 'cancelled', '已中断'), event.runId, 'interrupted'), event.runId, 'interrupted'), event.runId, 'cancelled');
      items.splice(0, items.length, ...upsertRunBoundary(next, event.runId, 'cancelled', event.createdAt, agentId, turnId));
      return;
    }
    if (event.type === 'run.completed') {
      resetMessageCursors();
      const next = settleTimelineRun(settleRunningToolsForRun(items, event.runId, 'completed', '运行已结束'), event.runId, 'completed');
      items.splice(0, items.length, ...upsertRunBoundary(next, event.runId, 'completed', event.createdAt, agentId, turnId));
      return;
    }
    if (event.type === 'runtime.token_usage') {
      const usage = normalizeContextUsage((event as { type: 'runtime.token_usage'; runId: string; payload: unknown }).payload);
      if (usage) {
        replayContextUsage = usage;
        if (agentId) {
          replayAgentContextUsage[agentId] = usage;
        }
      }
    }
    if (event.type === 'self_review.started') {
      resetMessageCursors();
      if (!items.some((item) => item.id === selfReviewItemId(event.runId))) {
        items.push({ id: selfReviewItemId(event.runId), kind: 'self-review', content: '', status: 'running', agentId, runId: event.runId, runStatus: 'running' });
      }
      return;
    }
    if (event.type === 'self_review.delta') {
      resetMessageCursors();
      const next = appendSelfReviewText(items, event.runId, event.text, agentId);
      items.splice(0, items.length, ...next);
      return;
    }
    if (event.type === 'self_review.completed') {
      resetMessageCursors();
      const next = completeSelfReview(items, event.runId, event.text, event.path, agentId);
      items.splice(0, items.length, ...next);
      return;
    }
    if (event.type === 'context_compression.started') {
      resetMessageCursors();
      const next = startContextCompression(items, event.runId, agentId, Number(event.payload.keepRecentModelCalls) || 10);
      items.splice(0, items.length, ...next);
      return;
    }
    if (event.type === 'context_compression.completed') {
      resetMessageCursors();
      const next = completeContextCompression(items, event.runId, event.payload, agentId);
      items.splice(0, items.length, ...next);
      const usage = normalizeContextUsage(event.payload);
      if (usage) {
        replayContextUsage = usage;
        if (agentId) {
          replayAgentContextUsage[agentId] = usage;
        }
      }
      return;
    }
  }

  function shouldReplaySavedAssistantMessage(message: Message) {
    if (!message.content.trim() && !message.reasoningContent?.trim()) {
      return false;
    }
    if (!message.runId) {
      return true;
    }
    const run = runsById.get(message.runId);
    if (!run) {
      return true;
    }
    return !run.events.some((event) => event.type === 'assistant.delta');
  }

  function replaySavedAssistantMessage(message: Message) {
    if (!shouldReplaySavedAssistantMessage(message)) {
      return;
    }
    const runStatus = message.runId ? timelineRunStatus(runsById.get(message.runId)?.status || '') : undefined;
    const item = messageToItem(message, runStatus);
    if (item) {
      items.push(item);
      replayedMessageIds.add(message.id);
      resetMessageCursors();
    }
  }

  const seenNotices = new Set<string>();
  for (const entry of orderedEntries) {
    const { item, turn } = entry;
    if (item.kind === 'event' && item.event) {
      apply(item.event, item.agentId || turn.agentId, turn.id);
      continue;
    }
    if (item.kind === 'notice' && item.notice) {
      const dedupeKey = `${turn.agentId}:${item.notice.channel}:${item.notice.sourceMessageId || item.id}:${item.notice.senderAgentId || item.notice.senderName || ''}`;
      if (seenNotices.has(dedupeKey)) {
        continue;
      }
      seenNotices.add(dedupeKey);
      items.push({
        id: item.id,
        kind: 'message',
        role: 'system',
        content: item.notice.summary?.trim() || item.notice.title,
        socialAttachments: item.notice.attachments,
        createdAt: item.createdAt,
        agentId: item.agentId || turn.agentId,
        turnId: turn.id,
        externalInput: true,
        sourceLabel: externalInputLabel({ ...turn.source, senderName: item.notice.senderName || turn.source.senderName }),
        sourceDetail: turn.source.channel === 'group' || turn.source.channel === 'social_group'
          ? [item.notice.senderName || turn.source.senderName, turn.source.channelName].filter(Boolean).join(' · ')
          : undefined,
      });
      resetMessageCursors();
      continue;
    }
    const message = item.message;
    if (!message) {
      continue;
    }
    if (message.contextOnly || injectedMessageIds.has(message.id)) {
      continue;
    }
    if (message.role === 'assistant') {
      if (!replayedMessageIds.has(message.id) && shouldReplaySavedAssistantMessage(message)) {
        replaySavedAssistantMessage(message);
      }
      continue;
    }
    items.splice(0, items.length, ...appendUniqueItems(items, messageItemsForTurn(message, turn.source, item.agentId || turn.agentId, turn.id)));
    resetMessageCursors();
  }
  const settled = items.map((item) => {
    if (!item.runId) {
      return item;
    }
    const run = runsById.get(item.runId);
    return run ? { ...item, runStatus: timelineRunStatus(run.status) } : item;
  });
  items.splice(0, items.length, ...settled);
  return { items, contextUsage: replayContextUsage, agentContextUsage: replayAgentContextUsage };
}

function conversationRuns(turns: ConversationTurnSnapshot[]) {
  return turns.flatMap((turn) => turn.runs);
}

function workspaceOptionsFromConversations(conversations: Conversation[]): WorkspaceOption[] {
  const seen = new Set<string>();
  const options: WorkspaceOption[] = [];
  for (const conversation of conversations) {
    const path = conversation.workspacePath.trim();
    if (!path || seen.has(path)) {
      continue;
    }
    seen.add(path);
    options.push({ path, label: path });
  }
  return options;
}

function isNotFoundError(caught: unknown) {
  const message = caught instanceof Error ? caught.message : String(caught);
  return message.trim() === 'not found' || message.includes('not found');
}

function errorMessage(caught: unknown) {
  return caught instanceof Error ? caught.message : String(caught);
}

function applyTimelineWindow(items: TimelineItem[], onTrimmed: () => void) {
  const trimmed = trimTimelineWindow(items);
  if (trimmed.trimmed) {
    onTrimmed();
  }
  return trimmed.items;
}

function readStoredFriendUnread(accountUserId: string): FriendUnreadCounts {
  if (!accountUserId) {
    return {};
  }
  try {
    return normalizeFriendUnreadCounts(JSON.parse(localStorage.getItem(`${FRIEND_UNREAD_STORAGE_PREFIX}${accountUserId}`) || '{}'));
  } catch {
    return {};
  }
}

function App() {
  const [conversations, setConversations] = useState<Conversation[]>([]);
  const [archivedConversations, setArchivedConversations] = useState<Conversation[]>([]);
  const [workspaceOptions, setWorkspaceOptions] = useState<WorkspaceOption[]>([]);
  const [defaultWorkspacePath, setDefaultWorkspacePath] = useState('');
  const [activeId, setActiveId] = useState<string | null>(() => localStorage.getItem('activeConversationId'));
  const [items, setItems] = useState<TimelineItem[]>([]);
  const [editableTurnMessage, setEditableTurnMessage] = useState<Message | null>(null);
  const [officeChatEditableTurnMessage, setOfficeChatEditableTurnMessage] = useState<Message | null>(null);
  const [conversationPageInfo, setConversationPageInfo] = useState<ConversationPageInfo | null>(null);
  const [loadingConversationHistory, setLoadingConversationHistory] = useState(false);
  const [conversationHistoryError, setConversationHistoryError] = useState<string | null>(null);
  const [conversationHistoryTrimmed, setConversationHistoryTrimmed] = useState(false);
  const retainConversationHistoryRef = useRef(false);
  const [runningRunByAgent, setRunningRunByAgent] = useState<Record<string, string>>({});
  const [cancellingRunIds, setCancellingRunIds] = useState<Record<string, boolean>>({});
  const [escapeStopHintVisible, setEscapeStopHintVisible] = useState(false);
  const lastEscapeAtRef = useRef(0);
  const escapeStopHintTimerRef = useRef<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [page, setPage] = useState<'chat' | 'settings' | 'employees'>('chat');
  const [friendUnreadState, setFriendUnreadState] = useState<{ accountUserId: string; counts: FriendUnreadCounts }>({ accountUserId: '', counts: {} });
  const [settingsTab, setSettingsTab] = useState<SettingsTab>('companyInfo');
  const [sessionView, setSessionView] = useState<'office' | 'workspace'>('office');
  const [teamHomeTab, setTeamHomeTab] = useState<TeamHomeTab>('overview');
  const [chatFontSize, setChatFontSize] = useState(() => readInitialChatFontSize());
  const [sessionReasoningEffort, setSessionReasoningEffort] = useState('');
  const [toolPermissionMode, setToolPermissionMode] = useState<ToolPermissionMode>(() => readInitialToolPermissionMode());
  const [pendingPermissions, setPendingPermissions] = useState<PermissionRecord[]>([]);
  const [handledPermissions, setHandledPermissions] = useState<PermissionRecord[]>([]);
  const [permissionPendingCount, setPermissionPendingCount] = useState(0);
  const [approvalCenterOpen, setApprovalCenterOpen] = useState(false);
  const [permissionsLoading, setPermissionsLoading] = useState(false);
  const [newConversationOpen, setNewConversationOpen] = useState(false);
  const [firstTeamCreationDeferred, setFirstTeamCreationDeferred] = useState(
    () => localStorage.getItem(FIRST_TEAM_CREATION_DEFERRED_KEY) === 'true',
  );
  const [createEmployeeOpen, setCreateEmployeeOpen] = useState(false);
  const [defaultTeamTemplateId, setDefaultTeamTemplateId] = useState('');
  const [teamOptions, setTeamOptions] = useState<TeamConfig[]>([]);
  const [modelConfigured, setModelConfigured] = useState(false);
  const [modelSettings, setModelSettings] = useState<ModelSettings | null>(null);
  const [modelCatalogOptions, setModelCatalogOptions] = useState<ModelOption[]>([]);
  const [companyEmployees, setCompanyEmployees] = useState<Employee[]>([]);
  const [companySettings, setCompanySettings] = useState<CompanySettings | null>(null);
  const [chairmanTodos, setChairmanTodos] = useState<ChairmanTodo[]>([]);
  const [chairmanTodosLoading, setChairmanTodosLoading] = useState(false);
  const [reminderTasks, setReminderTasks] = useState<ReminderTask[]>([]);
  const [reminderTasksLoading, setReminderTasksLoading] = useState(false);
  const [companyDraftName, setCompanyDraftName] = useState('');
  const [ownerDraftName, setOwnerDraftName] = useState('');
  const [ownerDraftAppearance, setOwnerDraftAppearance] = useState<string>(DEFAULT_CHAIRMAN_APPEARANCE);
  const [assistantDraftAppearance, setAssistantDraftAppearance] = useState<string>(EXECUTIVE_ASSISTANT_APPEARANCE);
  const [ownerSaving, setOwnerSaving] = useState(false);
  const [assistantGenerating, setAssistantGenerating] = useState(false);
  const [modelSetupDialogOpen, setModelSetupDialogOpen] = useState(false);
  const [officeWorkspaceDialogOpen, setOfficeWorkspaceDialogOpen] = useState(false);
  const [officeWorkspaceConfirmed, setOfficeWorkspaceConfirmed] = useState(false);
  const [officeWorkspacePath, setOfficeWorkspacePath] = useState('');
  const [officeChatTarget, setOfficeChatTarget] = useState<OfficeChatTarget | null>(null);
  const [officeChatConversation, setOfficeChatConversation] = useState<Conversation | null>(null);
  const [officeChatItems, setOfficeChatItems] = useState<TimelineItem[]>([]);
  const [officeChatPageInfo, setOfficeChatPageInfo] = useState<ConversationPageInfo | null>(null);
  const [officeChatLoadingHistory, setOfficeChatLoadingHistory] = useState(false);
  const [officeChatHistoryError, setOfficeChatHistoryError] = useState<string | null>(null);
  const [officeChatHistoryTrimmed, setOfficeChatHistoryTrimmed] = useState(false);
  const retainOfficeChatHistoryRef = useRef(false);
  const [officeChatContextUsage, setOfficeChatContextUsage] = useState<ContextUsage | null>(null);
  const [officeChatAgentContextUsage, setOfficeChatAgentContextUsage] = useState<Record<string, ContextUsage>>({});
  const [officeChatRunningRunByAgent, setOfficeChatRunningRunByAgent] = useState<Record<string, string>>({});
  const [officeChatReloadTick, setOfficeChatReloadTick] = useState(0);
  const [officeAssistantItems, setOfficeAssistantItems] = useState<TimelineItem[]>([]);
  const [officeAssistantRunningRunByAgent, setOfficeAssistantRunningRunByAgent] = useState<Record<string, string>>({});
  const [officeAssistantReloadTick, setOfficeAssistantReloadTick] = useState(0);
  const [officeSpeechState, setOfficeSpeechState] = useState<OfficeSpeechState>('idle');
  const [officeSpeechNotice, setOfficeSpeechNotice] = useState('');
  const [officeSpeechSettings, setOfficeSpeechSettings] = useState<TextToSpeechSettings | null>(null);
  const [employeePanelInitialTab, setEmployeePanelInitialTab] = useState<EmployeeDetailTab>('basic');
  const [employeePanelMode, setEmployeePanelMode] = useState<'management' | 'communication'>('management');
  const [employeeDirectoryRefreshVersion, setEmployeeDirectoryRefreshVersion] = useState(0);
  const [communicationScope, setCommunicationScope] = useState<'internal' | 'external'>('internal');
  const [communicationWorkspaceTab, setCommunicationWorkspaceTab] = useState<TeamWorkspaceTab>('chat');
  const [workspaceFileReference, setWorkspaceFileReference] = useState<WorkspaceFileReference | null>(null);
  const [communicationFileChangeSelection, setCommunicationFileChangeSelection] = useState<CommunicationFileChangeSelection | null>(null);
  const [communicationEmployeeDetail, setCommunicationEmployeeDetail] = useState<{ agentId: string; tab: EmployeeDetailTab } | null>(null);
  const [employeePanelReturnTarget, setEmployeePanelReturnTarget] = useState<{ conversationId: string; agentId: string } | null>(null);
  const [activeAgentId, setActiveAgentId] = useState<string>('');
  const [messageNoticeSummary, setMessageNoticeSummary] = useState<MessageNoticeSummary | null>(null);
  const [scrollToBottomKey, setScrollToBottomKey] = useState(0);
  const [compressing, setCompressing] = useState(false);
  const [contextUsage, setContextUsage] = useState<ContextUsage | null>(null);
  const [agentContextUsage, setAgentContextUsage] = useState<Record<string, ContextUsage>>({});
  const [composerQueue, setComposerQueue] = useState<ComposerQueueState>({});
  const [deleteTeamConfirmationId, setDeleteTeamConfirmationId] = useState<string | null>(null);
  const [deletingTeamId, setDeletingTeamId] = useState<string | null>(null);
  const [archiveTeamConfirmationId, setArchiveTeamConfirmationId] = useState<string | null>(null);
  const [archivingTeamId, setArchivingTeamId] = useState<string | null>(null);
  const [restoringTeamId, setRestoringTeamId] = useState<string | null>(null);
  const assistantItemIds = useRef<Map<string, string>>(new Map());
  const assistantThinkingItemIds = useRef<Map<string, string>>(new Map());
  const runAgentIds = useRef<Map<string, string>>(new Map());
  const completedAssistantRunIds = useRef<Set<string>>(new Set());
  const terminalRunIds = useRef<Set<string>>(new Set());
  const eventSource = useRef<EventSource | null>(null);
  const eventSourceConversationId = useRef<string | null>(null);
  const officeChatEventSource = useRef<EventSource | null>(null);
  const officeChatEventSourceConversationId = useRef<string | null>(null);
  const sessionViewRef = useRef<'office' | 'workspace'>(sessionView);
  const activeIdRef = useRef<string | null>(null);
  const activeAgentIdRef = useRef<string>('');
  const activeFriendUserIdRef = useRef('');
  const officeSpeechBuffersRef = useRef(new Map<string, PushedSpeechBuffer>());
  const officeSpeechQueueRef = useRef<string[]>([]);
  const officeSpeechActiveRef = useRef('');
  const officeSpeechPlayedRef = useRef(new Set<string>());
  const officeSpeechPlayerRef = useRef<StreamingPcmPlayer | null>(null);
  const officeSpeechStopVersionRef = useRef(0);
  const workspaceFileReferenceRequestIdRef = useRef(0);

  const handleFriendAccountChange = useCallback((accountUserId: string) => {
    setFriendUnreadState((current) => {
      if (current.accountUserId === accountUserId) {
        return current;
      }
      return { accountUserId, counts: readStoredFriendUnread(accountUserId) };
    });
  }, []);

  const handleActiveFriendChange = useCallback((friendUserId: string) => {
    activeFriendUserIdRef.current = friendUserId;
  }, []);

  const markFriendConversationRead = useCallback((friendUserId: string) => {
    setFriendUnreadState((current) => {
      const counts = clearFriendUnread(current.counts, friendUserId);
      return counts === current.counts ? current : { ...current, counts };
    });
  }, []);

  const loadOfficeSpeechSettings = useCallback(async () => {
    const settings = await loadTextToSpeechSettings();
    setOfficeSpeechSettings(settings);
    return settings;
  }, []);

  const saveOfficeSpeechSettings = useCallback(async (settings: TextToSpeechSettings) => {
    const saved = await saveTextToSpeechSettings(settings);
    setOfficeSpeechSettings(saved);
    return saved;
  }, []);

  useEffect(() => {
    let active = true;
    loadTextToSpeechSettings()
      .then((settings) => {
        if (active) setOfficeSpeechSettings(settings);
      })
      .catch(() => undefined);
    return () => {
      active = false;
    };
  }, []);

  useEffect(() => {
    if (!officeSpeechNotice) return;
    const timeoutId = window.setTimeout(() => setOfficeSpeechNotice(''), 3600);
    return () => window.clearTimeout(timeoutId);
  }, [officeSpeechNotice]);
  const composerQueueRef = useRef<ComposerQueueState>({});
  const sendingComposerQueueIds = useRef<Set<string>>(new Set());
  const flushWaitingRunByTarget = useRef<Map<string, string>>(new Map());
  const pendingAgentSelection = useRef<string | null>(null);
  const conversationWorkspaceOptions = useMemo(() => workspaceOptionsFromConversations(conversations), [conversations]);
  const activeConversation = useMemo(
    () => conversations.find((conversation) => conversation.id === activeId) ?? null,
    [activeId, conversations],
  );
  const defaultConversationWorkspacePath = activeConversation?.workspacePath || conversationWorkspaceOptions[0]?.path || defaultWorkspacePath;

  function updateComposerQueue(updater: (current: ComposerQueueState) => ComposerQueueState) {
    const next = updater(composerQueueRef.current);
    composerQueueRef.current = next;
    setComposerQueue(next);
  }

  useEffect(() => {
    if (officeWorkspacePath || !defaultConversationWorkspacePath) {
      return;
    }
    setOfficeWorkspacePath(defaultConversationWorkspacePath);
  }, [defaultConversationWorkspacePath, officeWorkspacePath]);

  useEffect(() => {
    if (!companySettings?.owner?.locked || companySettings.assistant?.generated || officeWorkspaceConfirmed) {
      return;
    }
    setOfficeWorkspacePath((current) => current || defaultConversationWorkspacePath || defaultWorkspacePath);
    setOfficeWorkspaceDialogOpen(true);
  }, [
    companySettings?.owner?.locked,
    companySettings?.assistant?.generated,
    defaultConversationWorkspacePath,
    defaultWorkspacePath,
    officeWorkspaceConfirmed,
  ]);

  function rememberRunningRun(runId: string, agentId: string) {
    if (!runId || !agentId) {
      return;
    }
    runAgentIds.current.set(runId, agentId);
    setRunningRunByAgent((current) => ({ ...current, [agentId]: runId }));
  }

  function forgetRunningRun(runId: string) {
    const agentId = runAgentIds.current.get(runId);
    if (agentId) {
      setRunningRunByAgent((current) => {
        if (current[agentId] !== runId) {
          return current;
        }
        const next = { ...current };
        delete next[agentId];
        return next;
      });
    } else {
      setRunningRunByAgent((current) => {
        const next = { ...current };
        for (const [candidateAgentId, candidateRunId] of Object.entries(next)) {
          if (candidateRunId === runId) {
            delete next[candidateAgentId];
          }
        }
        return next;
      });
    }
    setCancellingRunIds((current) => {
      if (!current[runId]) {
        return current;
      }
      const next = { ...current };
      delete next[runId];
      return next;
    });
  }

  function rememberOfficeChatRunningRun(runId: string, agentId: string) {
    if (!runId || !agentId) {
      return;
    }
    runAgentIds.current.set(runId, agentId);
    setOfficeChatRunningRunByAgent((current) => ({ ...current, [agentId]: runId }));
  }

  function forgetOfficeChatRunningRun(runId: string) {
    const agentId = runAgentIds.current.get(runId);
    setOfficeChatRunningRunByAgent((current) => {
      const next = { ...current };
      if (agentId && next[agentId] === runId) {
        delete next[agentId];
        return next;
      }
      for (const [candidateAgentId, candidateRunId] of Object.entries(next)) {
        if (candidateRunId === runId) {
          delete next[candidateAgentId];
        }
      }
      return next;
    });
    setCancellingRunIds((current) => {
      if (!current[runId]) {
        return current;
      }
      const next = { ...current };
      delete next[runId];
      return next;
    });
  }

  function clearAssistantItemId(runId: string) {
    assistantItemIds.current.delete(runId);
    assistantThinkingItemIds.current.delete(runId);
  }

  function clearAssistantItemIds() {
    assistantItemIds.current.clear();
    assistantThinkingItemIds.current.clear();
  }

  async function refreshConversations(nextActiveId?: string, options: { selectFallback?: boolean } = {}) {
    const [next, archived] = await Promise.all([
      listConversations(),
      listArchivedConversations(),
    ]);
    setConversations(next);
    setArchivedConversations(archived);
    if (nextActiveId) {
      activeIdRef.current = nextActiveId;
      setActiveId(nextActiveId);
    } else {
      const currentId = activeIdRef.current;
      const stillExists = currentId && next.some((c) => c.id === currentId);
      if (!stillExists && (options.selectFallback ?? true) && next[0]) {
        activeIdRef.current = next[0].id;
        setActiveId(next[0].id);
      } else if (!stillExists) {
        activeIdRef.current = null;
        setActiveId(null);
        setItems([]);
        setEditableTurnMessage(null);
        setContextUsage(null);
        setAgentContextUsage({});
        setRunningRunByAgent({});
        setCancellingRunIds({});
        clearAssistantItemIds();
        setError(null);
      }
    }
  }

  function refreshCompanyDirectory() {
    Promise.all([
      refreshConversations(),
      listEmployees().then(setCompanyEmployees),
    ])
      .catch(() => undefined)
      .finally(() => setEmployeeDirectoryRefreshVersion((current) => current + 1));
  }

  async function refreshWorkspaceOptions() {
    const workspaces = await listWorkspaceOptions();
    setWorkspaceOptions(workspaces);
    if (workspaces.length > 0) {
      setDefaultWorkspacePath((current) => current || workspaces[0].path);
    }
  }

  async function refreshChairmanTodos() {
    setChairmanTodosLoading(true);
    try {
      setChairmanTodos(await listChairmanTodos());
    } finally {
      setChairmanTodosLoading(false);
    }
  }

  async function refreshReminderTasks() {
    setReminderTasksLoading(true);
    try {
      setReminderTasks(await listReminderTasks());
    } finally {
      setReminderTasksLoading(false);
    }
  }

  async function addChairmanTodo(input: ChairmanTodoFormInput) {
    const todo = await createChairmanTodo(input);
    setChairmanTodos((current) => [...current.filter((item) => item.id !== todo.id), todo]);
  }

  async function saveChairmanTodo(id: string, input: Partial<ChairmanTodoFormInput>) {
    const todo = await updateChairmanTodo(id, input);
    setChairmanTodos((current) => current.map((item) => (item.id === todo.id ? todo : item)));
  }

  async function removeChairmanTodo(id: string) {
    const todo = await archiveChairmanTodo(id);
    setChairmanTodos((current) => current.filter((item) => item.id !== todo.id));
  }

  async function pauseReminder(id: string) {
    const task = await pauseReminderTask(id);
    setReminderTasks((current) => current.map((item) => (item.id === task.id ? task : item)));
  }

  async function addReminder(input: ReminderTaskCreateInput) {
    const task = await createReminderTask(input);
    setReminderTasks((current) => [task, ...current.filter((item) => item.id !== task.id)]);
  }

  async function resumeReminder(id: string) {
    const task = await resumeReminderTask(id);
    setReminderTasks((current) => current.map((item) => (item.id === task.id ? task : item)));
  }

  async function cancelReminder(id: string) {
    const task = await cancelReminderTask(id);
    setReminderTasks((current) => current.map((item) => (item.id === task.id ? task : item)));
  }

  async function archiveReminder(id: string) {
    const task = await archiveReminderTask(id);
    setReminderTasks((current) => current.filter((item) => item.id !== task.id));
  }

  function handleEmployeeUpdated(employee: Employee) {
    const appearance = employee.appearance?.trim();
    const customAppearanceImage = employee.customAppearanceImage?.trim() || '';
    setCompanyEmployees((current) => current.some((item) => item.id === employee.id)
      ? current.map((item) => item.id === employee.id ? employee : item)
      : [...current, employee]);
    setConversations((current) => conversationsWithEmployeeProfile(current, employee));
    setCompanySettings((current) => {
      if (!current) {
        return current;
      }
      if (appearance && employee.role === 'chairman' && current.owner.appearance !== appearance) {
        return {
          ...current,
          owner: { ...current.owner, appearance },
        };
      }
      if (appearance && employee.role === 'executive_assistant' && current.assistant.appearance !== appearance) {
        return {
          ...current,
          assistant: { ...current.assistant, appearance },
        };
      }
      return current;
    });
  }

  async function refreshMessageNotices() {
    const summary = await loadMessageNoticeSummary();
    setMessageNoticeSummary(summary);
  }

  async function markNoticeTargetRead(filter: {
    conversationId?: string;
    targetType?: MessageNoticeTargetType;
    targetId?: string;
    agentId?: string;
  }) {
    const updated = await markMessageNoticesRead(filter);
    if (updated > 0) {
      await refreshMessageNotices();
    }
  }

  async function clearUnreadMessageNotices() {
    const updated = await markMessageNoticesRead({ status: 'unread' });
    if (updated > 0) {
      await refreshMessageNotices();
    }
  }

  function markConversationTargetRead(conversationId: string, targetId: string) {
    if (!conversationId || !targetId) {
      return;
    }
    if (targetId === GROUP_CHAT_ID) {
      markNoticeTargetRead({
        conversationId,
        targetType: 'group',
        targetId: GROUP_CHAT_ID,
      }).catch(() => undefined);
      return;
    }
    markNoticeTargetRead({
      conversationId,
      targetType: 'agent',
      targetId,
      agentId: targetId,
    }).catch(() => undefined);
  }

  function markTargetReadIfOpenSoon(conversationId: string, targetType: MessageNoticeTargetType, targetId: string) {
    if (!conversationId || !targetId) {
      window.setTimeout(() => refreshMessageNotices().catch(() => undefined), MESSAGE_NOTICE_REFRESH_DELAY_MS);
      return;
    }
    window.setTimeout(() => {
      const selectedTargetId = activeAgentIdRef.current;
      const targetOpen = targetType === 'group'
        ? selectedTargetId === GROUP_CHAT_ID
        : selectedTargetId === targetId;
      if (activeIdRef.current === conversationId && targetOpen) {
        markNoticeTargetRead({ conversationId, targetType, targetId }).catch(() => undefined);
      } else {
        refreshMessageNotices().catch(() => undefined);
      }
    }, MESSAGE_NOTICE_REFRESH_DELAY_MS);
  }

  useEffect(() => {
    const { accountUserId, counts } = friendUnreadState;
    if (!accountUserId) {
      return;
    }
    localStorage.setItem(`${FRIEND_UNREAD_STORAGE_PREFIX}${accountUserId}`, JSON.stringify(counts));
  }, [friendUnreadState]);

  useEffect(() => {
    socialSession()
      .then((session) => handleFriendAccountChange(session.loggedIn ? session.profile?.user_id || '' : ''))
      .catch(() => handleFriendAccountChange(''));
  }, [handleFriendAccountChange]);

  useEffect(() => {
    if (!friendUnreadState.accountUserId) {
      return;
    }
    const source = new EventSource('/api/social/events');
    source.addEventListener('update', (event) => {
      try {
        const update = JSON.parse((event as MessageEvent<string>).data) as {
          type?: string;
          data?: { sender?: SocialProfile };
        };
        if (update.type !== 'friend_message.incoming') {
          return;
        }
        const senderUserId = update.data?.sender?.user_id || '';
        if (!shouldCountIncomingFriendMessage(activeFriendUserIdRef.current, senderUserId)) {
          return;
        }
        setFriendUnreadState((current) => ({
          ...current,
          counts: incrementFriendUnread(current.counts, senderUserId),
        }));
      } catch {
        // 忽略单条无效事件，保持好友消息监听继续运行。
      }
    });
    return () => source.close();
  }, [friendUnreadState.accountUserId]);

  useEffect(() => {
    refreshConversations().catch((caught) => setError(errorMessage(caught)));
    refreshWorkspaceOptions().catch((caught) => setError(errorMessage(caught)));
    refreshChairmanTodos().catch((caught) => setError(errorMessage(caught)));
    refreshReminderTasks().catch((caught) => setError(errorMessage(caught)));
    refreshMessageNotices().catch(() => undefined);
    loadAgentSettings()
      .then((settings) => {
        setActiveAgentId(settings.items[0]?.id || '');
      })
      .catch((caught) => setError(errorMessage(caught)));
    loadTeamSettings()
      .then((settings) => {
        const visibleTeams = settings.items.filter((team) => team.enabled && teamUserVisible(team));
        setTeamOptions(visibleTeams);
        setDefaultTeamTemplateId(visibleTeams.some((team) => team.id === settings.defaultTeamTemplateId) ? settings.defaultTeamTemplateId : visibleTeams[0]?.id || '');
      })
      .catch((caught) => setError(errorMessage(caught)));
    loadCompanySettings()
      .then(setCompanySettings)
      .catch((caught) => setError(errorMessage(caught)));
    listEmployees()
      .then(setCompanyEmployees)
      .catch((caught) => setError(errorMessage(caught)));
    listAllModelOptions()
      .then(setModelCatalogOptions)
      .catch((caught) => setError(errorMessage(caught)));
    loadModelSettings()
      .then((settings) => {
        setSessionReasoningEffort((current) => current || settings.defaultReasoningEffort || '');
        setModelConfigured(hasConfiguredModel(settings));
        setModelSettings(settings);
      })
      .catch((caught) => setError(errorMessage(caught)));
    return () => eventSource.current?.close();
  }, []);

  useEffect(() => {
    let stopped = false;
    const refreshVisibleNotices = () => {
      if (stopped || document.visibilityState === 'hidden') {
        return;
      }
      refreshMessageNotices().catch(() => undefined);
    };
    const timer = window.setInterval(refreshVisibleNotices, 3000);
    window.addEventListener('focus', refreshVisibleNotices);
    document.addEventListener('visibilitychange', refreshVisibleNotices);
    return () => {
      stopped = true;
      window.clearInterval(timer);
      window.removeEventListener('focus', refreshVisibleNotices);
      document.removeEventListener('visibilitychange', refreshVisibleNotices);
    };
  }, []);

  useEffect(() => {
    document.documentElement.style.setProperty('--chat-font-size', `${chatFontSize}px`);
    localStorage.setItem('nocode-chat-font-size', String(chatFontSize));
  }, [chatFontSize]);

  useEffect(() => {
    localStorage.setItem(TOOL_PERMISSION_MODE_KEY, toolPermissionMode);
  }, [toolPermissionMode]);

  useEffect(() => {
    if (!companySettings || companySettings.owner.locked) {
      return;
    }
    setCompanyDraftName(companySettings.name || '');
    setOwnerDraftName(companySettings.owner.name || '');
    setOwnerDraftAppearance(normalizeOwnerAppearance(companySettings.owner.appearance));
    setAssistantDraftAppearance(normalizeAssistantAppearance(companySettings.assistant.appearance));
  }, [companySettings]);

  const refreshPermissionSummary = useCallback(async () => {
    const [summary, pending] = await Promise.all([
      loadPermissionSummary(),
      listPermissions('pending'),
    ]);
    setPermissionPendingCount(summary.pendingCount);
    setPendingPermissions(pending);
  }, []);

  const refreshApprovalCenter = useCallback(async () => {
    setPermissionsLoading(true);
    try {
      const [pending, handled, summary] = await Promise.all([
        listPermissions('pending'),
        listPermissions('handled'),
        loadPermissionSummary(),
      ]);
      setPendingPermissions(pending);
      setHandledPermissions(handled);
      setPermissionPendingCount(summary.pendingCount);
    } finally {
      setPermissionsLoading(false);
    }
  }, []);

  const openApprovalCenter = useCallback(() => {
    setApprovalCenterOpen(true);
    refreshApprovalCenter().catch(() => setError('审批记录读取失败，请稍后重试。'));
  }, [refreshApprovalCenter]);

  useEffect(() => {
    let stopped = false;
    const refreshVisiblePermissions = () => {
      if (stopped || document.visibilityState === 'hidden') return;
      refreshPermissionSummary().catch(() => undefined);
      if (approvalCenterOpen) {
        refreshApprovalCenter().catch(() => undefined);
      }
    };
    refreshVisiblePermissions();
    const timer = window.setInterval(refreshVisiblePermissions, 5000);
    document.addEventListener('visibilitychange', refreshVisiblePermissions);
    return () => {
      stopped = true;
      window.clearInterval(timer);
      document.removeEventListener('visibilitychange', refreshVisiblePermissions);
    };
  }, [approvalCenterOpen, refreshApprovalCenter, refreshPermissionSummary]);

  useEffect(() => {
    activeIdRef.current = activeId;
    if (activeId) {
      localStorage.setItem('activeConversationId', activeId);
    } else {
      localStorage.removeItem('activeConversationId');
    }
  }, [activeId]);

  useEffect(() => {
    sessionViewRef.current = sessionView;
    if (sessionView !== 'office') {
      stopPushedOfficeSpeech();
    }
  }, [sessionView]);

  useEffect(() => {
    activeAgentIdRef.current = activeAgentId;
  }, [activeAgentId]);

  useEffect(() => {
    if (!activeId) {
      return;
    }
    let cancelled = false;
    const conversationId = activeId;
    const requestedAgentId = pendingAgentSelection.current || activeAgentId;
    retainConversationHistoryRef.current = false;
    setConversationPageInfo(null);
    setConversationHistoryError(null);
    setConversationHistoryTrimmed(false);
    loadConversation(conversationId, {
      turnLimit: DEFAULT_CONVERSATION_TURN_LIMIT,
      agentId: conversationHistoryAgentId(requestedAgentId),
    })
      .then((payload) => {
        if (cancelled || activeIdRef.current !== conversationId) {
          return;
        }
        const replayed = replayConversation(payload.turns);
        const payloadRuns = conversationRuns(payload.turns);
        setItems(replayed.items);
        setEditableTurnMessage(findEditableMessage(payload.turns, requestedAgentId || activeAgentId));
        setConversationPageInfo(payload.pageInfo ?? null);
        setConversationHistoryError(null);
        setConversationHistoryTrimmed(false);
        const nextContextUsage = replayed.contextUsage ?? readCachedContextUsage(conversationId);
        const nextAgentContextUsage = {
          ...readCachedAgentContextUsage(conversationId, payload.conversation.participants || []),
          ...replayed.agentContextUsage,
        };
        setContextUsage(nextContextUsage);
        setAgentContextUsage(nextAgentContextUsage);
        if (replayed.contextUsage) {
          writeCachedContextUsage(conversationId, replayed.contextUsage);
        }
        for (const [agentId, usage] of Object.entries(replayed.agentContextUsage)) {
          writeCachedAgentContextUsage(conversationId, agentId, usage);
        }
        setConversations((current) => current.map((conversation) => conversation.id === payload.conversation.id ? payload.conversation : conversation));
        const pendingAgentId = pendingAgentSelection.current;
        pendingAgentSelection.current = null;
        setActiveAgentId(selectConversationAgent(payload.conversation.participants || [], requestedAgentId || pendingAgentId || payload.conversation.participants?.[0]?.id || ''));
        setSessionReasoningEffort(payload.conversation.reasoningEffort || '');
        for (const run of payloadRuns) {
          runAgentIds.current.set(run.id, run.agentId);
        }
        clearAssistantItemIds();
        const nextRunningRunByAgent: Record<string, string> = {};
        for (const run of payloadRuns) {
          if (!TERMINAL_RUN_STATUSES.has(run.status)) {
            nextRunningRunByAgent[run.agentId] = run.id;
          }
        }
        setRunningRunByAgent(nextRunningRunByAgent);
        setCancellingRunIds({});
        connectConversationEvents(conversationId, payload.eventCursor);
      })
      .catch((caught) => {
        if (!cancelled && activeIdRef.current === conversationId) {
          if (isNotFoundError(caught)) {
            activeIdRef.current = null;
            setActiveId(null);
            setItems([]);
            setConversationPageInfo(null);
            setConversationHistoryError(null);
            setConversationHistoryTrimmed(false);
            setContextUsage(null);
            setAgentContextUsage({});
            setRunningRunByAgent({});
            setCancellingRunIds({});
            clearAssistantItemIds();
            setError(null);
            return;
          }
          setError(errorMessage(caught));
        }
      });
    return () => {
      cancelled = true;
    };
  }, [activeAgentId, activeId]);

  useEffect(() => {
    if (!officeChatTarget || officeChatTarget.conversationId === activeId) {
      retainOfficeChatHistoryRef.current = false;
      closeOfficeChatEvents();
      setOfficeChatConversation(null);
      setOfficeChatItems([]);
      setOfficeChatEditableTurnMessage(null);
      setOfficeChatPageInfo(null);
      setOfficeChatHistoryError(null);
      setOfficeChatHistoryTrimmed(false);
      setOfficeChatContextUsage(null);
      setOfficeChatAgentContextUsage({});
      setOfficeChatRunningRunByAgent({});
      return;
    }
    let cancelled = false;
    const target = officeChatTarget;
    retainOfficeChatHistoryRef.current = false;
    setOfficeChatPageInfo(null);
    setOfficeChatHistoryError(null);
    setOfficeChatHistoryTrimmed(false);
    loadConversation(target.conversationId, {
      turnLimit: DEFAULT_CONVERSATION_TURN_LIMIT,
      agentId: conversationHistoryAgentId(target.agentId),
    })
      .then((payload) => {
        if (cancelled) {
          return;
        }
        const replayed = replayConversation(payload.turns);
        const payloadRuns = conversationRuns(payload.turns);
        const nextRunningRunByAgent: Record<string, string> = {};
        for (const run of payloadRuns) {
          if (!TERMINAL_RUN_STATUSES.has(run.status)) {
            nextRunningRunByAgent[run.agentId] = run.id;
          }
        }
        setOfficeChatConversation(payload.conversation);
        setOfficeChatItems(replayed.items);
        setOfficeChatEditableTurnMessage(findEditableMessage(payload.turns, target.agentId));
        setOfficeChatPageInfo(payload.pageInfo ?? null);
        setOfficeChatHistoryError(null);
        setOfficeChatHistoryTrimmed(false);
        setOfficeChatContextUsage(replayed.contextUsage ?? readCachedContextUsage(target.conversationId));
        setOfficeChatAgentContextUsage({
          ...readCachedAgentContextUsage(target.conversationId, payload.conversation.participants || []),
          ...replayed.agentContextUsage,
        });
        setOfficeChatRunningRunByAgent(nextRunningRunByAgent);
        for (const run of payloadRuns) {
          runAgentIds.current.set(run.id, run.agentId);
        }
        connectOfficeChatEvents(target.conversationId, payload.eventCursor);
      })
      .catch((caught) => {
        if (!cancelled) {
          closeOfficeChatEvents();
          setOfficeChatConversation(null);
          setOfficeChatItems([]);
          setOfficeChatPageInfo(null);
          setOfficeChatHistoryError(null);
          setOfficeChatHistoryTrimmed(false);
          setOfficeChatContextUsage(null);
          setOfficeChatAgentContextUsage({});
          setOfficeChatRunningRunByAgent({});
          setError(errorMessage(caught));
        }
      });
    return () => {
      cancelled = true;
    };
  }, [activeId, officeChatReloadTick, officeChatTarget]);

  useEffect(() => {
    const companyConversation = conversations.find((conversation) => conversation.kind === 'company') || null;
    const shouldLoadAssistantItems = sessionView === 'office'
      && Boolean(activeId)
      && Boolean(companyConversation)
      && companyConversation?.id !== activeId;
    if (!shouldLoadAssistantItems || !companyConversation) {
      setOfficeAssistantItems([]);
      setOfficeAssistantRunningRunByAgent({});
      return;
    }
    let cancelled = false;
    const refreshAssistantItems = () => {
      loadConversation(companyConversation.id)
        .then((payload) => {
          if (cancelled) {
            return;
          }
          const nextRunningRunByAgent: Record<string, string> = {};
          for (const run of conversationRuns(payload.turns)) {
            if (!TERMINAL_RUN_STATUSES.has(run.status)) {
              nextRunningRunByAgent[run.agentId] = run.id;
            }
          }
          setOfficeAssistantItems(replayConversation(payload.turns).items);
          setOfficeAssistantRunningRunByAgent(nextRunningRunByAgent);
          const companyAgentIds = new Set((payload.conversation.participants || []).map((agent) => agent.id));
          setRunningRunByAgent((current) => {
            const next = { ...current };
            companyAgentIds.forEach((agentId) => {
              if (nextRunningRunByAgent[agentId]) {
                next[agentId] = nextRunningRunByAgent[agentId];
              } else {
                delete next[agentId];
              }
            });
            return next;
          });
        })
        .catch(() => {
          if (!cancelled) {
            setOfficeAssistantItems([]);
            setOfficeAssistantRunningRunByAgent({});
          }
        });
    };
    refreshAssistantItems();
    const timer = window.setInterval(refreshAssistantItems, 1800);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
  }, [activeId, conversations, officeAssistantReloadTick, sessionView]);

  async function startConversation(workspacePath: string, creationMode: ConversationCreationMode, teamTemplateId: string, title: string) {
    const conversation = await createConversation(workspacePath, creationMode, teamTemplateId, title);
    await refreshConversations(conversation.id);
    setCompanyEmployees(await listEmployees());
    await refreshWorkspaceOptions();
    setEmployeeDirectoryRefreshVersion((current) => current + 1);
    setItems([]);
    setContextUsage(null);
    setAgentContextUsage({});
    setActiveAgentId(selectConversationAgent(conversation.participants || [], conversation.participants?.[0]?.id || ''));
    setScrollToBottomKey((current) => current + 1);
    clearAssistantItemIds();
    setNewConversationOpen(false);
  }

  function openCreateEmployee() {
    if (!activeConversation || activeConversation.kind === 'company') {
      setError('请先选择一个团队。');
      return;
    }
    setCreateEmployeeOpen(true);
  }

  function handleEmployeeCreated(result: { employee: Employee; participant: ConversationAgent; conversation: Conversation }) {
    setCompanyEmployees((current) => [...current.filter((item) => item.id !== result.employee.id), result.employee]);
    setConversations((current) => current.some((conversation) => conversation.id === result.conversation.id)
      ? current.map((conversation) => conversation.id === result.conversation.id ? result.conversation : conversation)
      : [result.conversation, ...current]);
    setActiveAgentId(result.participant.id);
    setScrollToBottomKey((current) => current + 1);
    setCreateEmployeeOpen(false);
  }

  async function activateAssistant() {
    if (assistantGenerating) {
      return;
    }
    const workspacePath = officeWorkspacePath.trim();
    if (!workspacePath) {
      setOfficeWorkspaceDialogOpen(true);
      setError('请先选择董事长办公室的工作路径。');
      return;
    }
    setOfficeWorkspaceConfirmed(true);
    setAssistantGenerating(true);
    setError(null);
    try {
      const result = await generateAssistantProfile(workspacePath);
      setCompanySettings(result.settings);
      await refreshConversations(result.conversation.id, { selectFallback: false });
      setCompanyEmployees(await listEmployees());
      setActiveAgentId(selectConversationAgent(result.conversation.participants || [], result.conversation.participants?.[0]?.id || ''));
      setSessionView('office');
    } catch (caught) {
      setError(errorMessage(caught));
    } finally {
      setAssistantGenerating(false);
    }
  }

  async function saveOwnerProfile() {
    if (!companySettings || ownerSaving) {
      return;
    }
    const nextCompanyName = companyDraftName.trim();
    const nextName = ownerDraftName.trim();
    if (!nextCompanyName) {
      setError('请先填写公司名称。');
      return;
    }
    if (!nextName) {
      setError('请先填写董事长称呼。');
      return;
    }
    setOwnerSaving(true);
    setError(null);
    try {
      const nextSettings = await saveCompanySettings({
        ...companySettings,
        name: nextCompanyName,
        owner: {
          ...companySettings.owner,
          name: nextName,
          title: '董事长',
          appearance: normalizeOwnerAppearance(ownerDraftAppearance),
          locked: true,
        },
        assistant: {
          ...companySettings.assistant,
          title: '董事长助理',
          appearance: normalizeAssistantAppearance(assistantDraftAppearance),
        },
      });
      setCompanySettings(nextSettings);
      setOfficeWorkspacePath((current) => current || defaultConversationWorkspacePath || defaultWorkspacePath);
      setOfficeWorkspaceConfirmed(false);
      setOfficeWorkspaceDialogOpen(true);
    } catch (caught) {
      setError(errorMessage(caught));
    } finally {
      setOwnerSaving(false);
    }
  }

  function selectConversation(conversationId: string, preferredAgentId = '') {
    if (conversationId === activeId) {
      if (preferredAgentId) {
        setActiveAgentId(preferredAgentId);
        markConversationTargetRead(conversationId, preferredAgentId);
      }
      return;
    }
    pendingAgentSelection.current = preferredAgentId || null;
    if (preferredAgentId) {
      setActiveAgentId(preferredAgentId);
    }
    activeIdRef.current = conversationId;
    eventSource.current?.close();
    eventSource.current = null;
    eventSourceConversationId.current = null;
    setActiveId(conversationId);
    setItems([]);
    setContextUsage(null);
    setAgentContextUsage({});
    setRunningRunByAgent({});
    setCancellingRunIds({});
    clearAssistantItemIds();
    setScrollToBottomKey((current) => current + 1);
  }

  async function handleRewriteTurn(input: { conversationId: string; turnId: string; content: string; pluginMentions: PluginMention[]; attachments: MessageAttachment[] }) {
    try {
      await rewriteTurn(input.conversationId, input.turnId, input.content, input.pluginMentions, input.attachments);
      // 成功后强制重新加载快照，避免旧 run 事件残留；并按会话分流刷新
      if (input.conversationId === activeIdRef.current) {
        const payload = await loadConversation(input.conversationId, {
          turnLimit: DEFAULT_CONVERSATION_TURN_LIMIT,
          agentId: conversationHistoryAgentId(activeAgentIdRef.current),
        });
        if (activeIdRef.current !== input.conversationId) {
          return null;
        }
        const replayed = replayConversation(payload.turns);
        const payloadRuns = conversationRuns(payload.turns);
        const nextRunningRunByAgent: Record<string, string> = {};
        for (const run of payloadRuns) {
          if (!TERMINAL_RUN_STATUSES.has(run.status)) {
            nextRunningRunByAgent[run.agentId] = run.id;
          }
        }
        setItems(replayed.items);
        setEditableTurnMessage(findEditableMessage(payload.turns, activeAgentIdRef.current));
        setRunningRunByAgent(nextRunningRunByAgent);
        for (const run of payloadRuns) {
          runAgentIds.current.set(run.id, run.agentId);
        }
        setScrollToBottomKey((current) => current + 1);
      } else if (officeChatTarget?.conversationId === input.conversationId) {
        // 外部 officeChat 会话：依赖 officeChatReloadTick 触发重新加载
        setOfficeChatReloadTick((current) => current + 1);
        setOfficeChatEditableTurnMessage(null);
      }
      return null;
    } catch (caught) {
      return caught instanceof Error ? caught.message : '编辑失败，请稍后重试';
    }
  }

  async function deleteConversationById(conversationId: string) {
    if (deletingTeamId) {
      return;
    }
    setDeletingTeamId(conversationId);
    setError(null);
    try {
      await deleteConversation(conversationId);
      removeCachedContextUsage(conversationId);
      if (conversationId === activeId) {
        eventSource.current?.close();
        eventSource.current = null;
        eventSourceConversationId.current = null;
        setRunningRunByAgent({});
        setCancellingRunIds({});
        clearAssistantItemIds();
      }
      setConversations((current) => {
        const next = current.filter((conversation) => conversation.id !== conversationId);
        if (conversationId === activeId) {
          const nextActive = next[0]?.id ?? null;
          setActiveId(nextActive);
          if (!nextActive) {
            setItems([]);
            setContextUsage(null);
            setAgentContextUsage({});
            setActiveAgentId('');
            clearAssistantItemIds();
          }
        }
        return next;
      });
      setDeleteTeamConfirmationId(null);
      refreshMessageNotices().catch(() => undefined);
    } finally {
      setDeletingTeamId(null);
    }
  }

  async function archiveConversationById(conversationId: string) {
    if (archivingTeamId) return;
    setArchivingTeamId(conversationId);
    setError(null);
    try {
      const archived = await archiveConversation(conversationId);
      setArchivedConversations((current) => [archived, ...current.filter((conversation) => conversation.id !== conversationId)]);
      setConversations((current) => {
        const next = current.filter((conversation) => conversation.id !== conversationId);
        if (conversationId === activeId) {
          eventSource.current?.close();
          eventSource.current = null;
          eventSourceConversationId.current = null;
          setRunningRunByAgent({});
          setCancellingRunIds({});
          clearAssistantItemIds();
          const fallback = next.find((conversation) => conversation.kind === 'company') || next[0] || null;
          setActiveId(fallback?.id || null);
          if (!fallback) {
            setItems([]);
            setContextUsage(null);
            setAgentContextUsage({});
            setActiveAgentId('');
          }
        }
        return next;
      });
      setArchiveTeamConfirmationId(null);
      refreshMessageNotices().catch(() => undefined);
    } finally {
      setArchivingTeamId(null);
    }
  }

  async function restoreConversationById(conversationId: string) {
    if (restoringTeamId) return;
    setRestoringTeamId(conversationId);
    setError(null);
    try {
      const restored = await restoreArchivedConversation(conversationId);
      setArchivedConversations((current) => current.filter((conversation) => conversation.id !== conversationId));
      setConversations((current) => [restored, ...current.filter((conversation) => conversation.id !== conversationId)]);
    } finally {
      setRestoringTeamId(null);
    }
  }

  async function renameConversationById(conversationId: string, title: string) {
    const updated = await renameConversation(conversationId, title);
    setConversations((current) =>
      current.map((conversation) =>
        conversation.id === conversationId ? updated : conversation,
      ),
    );
  }

  async function reorderConversationSidebar(conversationIds: string[]) {
    const updated = await updateConversationSidebarOrder(conversationIds);
    const updatedByID = new Map(updated.map((conversation) => [conversation.id, conversation]));
    setConversations((current) => current.map((conversation) => updatedByID.get(conversation.id) || conversation));
  }

  const setItemsWithWindow: typeof setItems = (value) => {
    setItems((current) => {
      const next = typeof value === 'function'
        ? (value as (previous: TimelineItem[]) => TimelineItem[])(current)
        : value;
      if (retainConversationHistoryRef.current) {
        return next;
      }
      return applyTimelineWindow(next, () => setConversationHistoryTrimmed(true));
    });
  };

  const setOfficeChatItemsWithWindow: typeof setOfficeChatItems = (value) => {
    setOfficeChatItems((current) => {
      const next = typeof value === 'function'
        ? (value as (previous: TimelineItem[]) => TimelineItem[])(current)
        : value;
      if (retainOfficeChatHistoryRef.current) {
        return next;
      }
      return applyTimelineWindow(next, () => setOfficeChatHistoryTrimmed(true));
    });
  };

  function wakePushedSpeech(buffer: PushedSpeechBuffer) {
    const waiters = buffer.waiters.splice(0);
    waiters.forEach((wake) => wake());
  }

  function waitForPushedSpeech(buffer: PushedSpeechBuffer) {
    return new Promise<void>((resolve) => buffer.waiters.push(resolve));
  }

  function stopPushedOfficeSpeech() {
    officeSpeechStopVersionRef.current += 1;
    officeSpeechBuffersRef.current.forEach((buffer) => {
      buffer.done = true;
      wakePushedSpeech(buffer);
    });
    officeSpeechBuffersRef.current.clear();
    officeSpeechQueueRef.current = [];
    officeSpeechActiveRef.current = '';
    if (officeSpeechPlayerRef.current) {
      void officeSpeechPlayerRef.current.stop();
      officeSpeechPlayerRef.current = null;
    }
    setOfficeSpeechState('idle');
  }

  async function drainPushedOfficeSpeechQueue() {
    if (officeSpeechActiveRef.current) {
      return;
    }
    const messageId = officeSpeechQueueRef.current.shift();
    if (!messageId) {
      setOfficeSpeechState('idle');
      return;
    }
    const buffer = officeSpeechBuffersRef.current.get(messageId);
    if (!buffer || officeSpeechPlayedRef.current.has(messageId)) {
      void drainPushedOfficeSpeechQueue();
      return;
    }
    officeSpeechActiveRef.current = messageId;
    const stopVersion = officeSpeechStopVersionRef.current;
    try {
      setOfficeSpeechState('loading');
      const player = await createStreamingPcmPlayer(buffer.sampleRate);
      if (officeSpeechStopVersionRef.current !== stopVersion || sessionViewRef.current !== 'office') {
        await player.stop();
        return;
      }
      officeSpeechPlayerRef.current = player;
      setOfficeSpeechState('playing');
      for (;;) {
        if (officeSpeechStopVersionRef.current !== stopVersion) {
          break;
        }
        while (buffer.chunks.length > 0) {
          const chunk = buffer.chunks.shift();
          if (chunk) {
            await player.push(chunk);
          }
        }
        if (buffer.done) {
          break;
        }
        await waitForPushedSpeech(buffer);
      }
      if (officeSpeechStopVersionRef.current === stopVersion) {
        await player.waitUntilIdle();
      }
      await player.stop();
      if (officeSpeechPlayerRef.current === player) {
        officeSpeechPlayerRef.current = null;
      }
      officeSpeechPlayedRef.current.add(messageId);
    } catch (caught) {
      setOfficeSpeechNotice(officeSpeechFailureNotice(caught, '秘书语音播放失败，请稍后再试。'));
    } finally {
      officeSpeechBuffersRef.current.delete(messageId);
      officeSpeechActiveRef.current = '';
      if (officeSpeechQueueRef.current.length > 0) {
        void drainPushedOfficeSpeechQueue();
      } else {
        setOfficeSpeechState('idle');
      }
    }
  }

  function handlePushedSpeechEvent(event: AgentEvent) {
    if (!isSpeechAudioEvent(event) || sessionViewRef.current !== 'office') {
      return false;
    }
    if (event.type === 'speech.audio.start') {
      setOfficeSpeechNotice('');
      const playbackMode = normalizeOfficeSpeechPlaybackMode(event.playbackMode);
      if (playbackMode === 'interrupt') {
        stopPushedOfficeSpeech();
      }
      if (officeSpeechPlayedRef.current.has(event.messageId) || officeSpeechBuffersRef.current.has(event.messageId)) {
        return true;
      }
      officeSpeechBuffersRef.current.set(event.messageId, {
        messageId: event.messageId,
        sampleRate: Number(event.sampleRate || 24000) || 24000,
        chunks: [],
        done: false,
        waiters: [],
      });
      officeSpeechQueueRef.current.push(event.messageId);
      setOfficeSpeechState((current) => (current === 'idle' ? 'loading' : current));
      void drainPushedOfficeSpeechQueue();
      return true;
    }
    if (event.type === 'speech.audio.error') {
      const buffer = officeSpeechBuffersRef.current.get(event.messageId);
      if (buffer) {
        buffer.done = true;
        wakePushedSpeech(buffer);
      }
      setOfficeSpeechNotice(officeSpeechFailureNotice(event.error, '文字转语音失败，请稍后重试。'));
      return true;
    }
    const buffer = officeSpeechBuffersRef.current.get(event.messageId);
    if (!buffer) {
      return true;
    }
    if (event.type === 'speech.audio.chunk') {
      buffer.chunks.push(base64PcmToArrayBuffer(event.audio));
      wakePushedSpeech(buffer);
      return true;
    }
    if (event.type === 'speech.audio.done') {
      buffer.done = true;
      wakePushedSpeech(buffer);
      return true;
    }
    return true;
  }

  function applyConversationEventToTimeline(
    event: AgentEvent,
    conversationId: string | null,
    target: {
      setTimelineItems: typeof setItems;
      rememberRun: (runId: string, agentId: string) => void;
      forgetRun: (runId: string) => void;
      setUsage: typeof setContextUsage;
      setAgentUsage: typeof setAgentContextUsage;
      setCompactRunning?: typeof setCompressing;
      markRead: boolean;
    },
  ) {
    const eventAgentId = ('agentId' in event ? event.agentId : undefined) || runAgentIds.current.get(event.runId);
    if (event.type === 'run.started') {
      terminalRunIds.current.delete(event.runId);
      completedAssistantRunIds.current.delete(event.runId);
      if (event.agentId) {
        target.rememberRun(event.runId, event.agentId);
      }
      clearAssistantItemId(event.runId);
      target.setTimelineItems((current) => upsertRunBoundary(current, event.runId, 'started', event.createdAt, event.agentId, event.turnId));
      return;
    }

    if (event.type === 'assistant.delta') {
      if (completedAssistantRunIds.current.has(event.runId)) {
        return;
      }
      assistantThinkingItemIds.current.delete(event.runId);
      target.setTimelineItems((current) => {
        const targetId = assistantItemIds.current.get(event.runId) ?? assistantTargetMessageId(current, event.runId);
        assistantItemIds.current.set(event.runId, targetId);
        if (!current.some((item) => item.id === targetId)) {
          return [...current, { id: targetId, kind: 'message', role: 'assistant', content: event.text, agentId: eventAgentId, runId: event.runId, runStatus: 'running', createdAt: event.createdAt || new Date().toISOString() }];
        }
        return current.map((item) =>
          item.id === targetId && item.kind === 'message'
            ? { ...item, content: (item.showingThinking ? '' : item.content) + event.text, showingThinking: false }
            : item,
        );
      });
      return;
    }
    if (event.type === 'assistant.thinking') {
      assistantItemIds.current.delete(event.runId);
      target.setTimelineItems((current) => {
        const targetId = assistantThinkingItemIds.current.get(event.runId) ?? assistantThinkingTargetMessageId(current, event.runId);
        assistantThinkingItemIds.current.set(event.runId, targetId);
        if (!current.some((item) => item.id === targetId && item.kind === 'message')) {
          return [...current, { id: targetId, kind: 'message', role: 'assistant', content: event.text, thinkingContent: event.text, showingThinking: true, agentId: eventAgentId, runId: event.runId, runStatus: 'running', createdAt: event.createdAt || new Date().toISOString() }];
        }
        return current.map((item) => {
          if (item.id !== targetId || item.kind !== 'message') {
            return item;
          }
          const thinkingContent = `${item.thinkingContent || ''}${event.text}`;
          return {
            ...item,
            thinkingContent,
            content: item.showingThinking || !item.content ? thinkingContent : item.content,
            showingThinking: item.showingThinking || !item.content,
          };
        });
      });
      return;
    }

    if (event.type === 'assistant.completed') {
      completedAssistantRunIds.current.add(event.runId);
      target.setTimelineItems((current) => completeAssistantResponse(current, event.runId, event.messageId));
      clearAssistantItemId(event.runId);
      return;
    }

    if (event.type === 'tool.started') {
      clearAssistantItemId(event.runId);
      target.setTimelineItems((current) => {
        const toolCallId = event.toolCallId || `${event.runId}-${current.length}`;
        return [
          ...current,
          {
            id: toolCallId,
            kind: 'tool',
            runId: event.runId,
            runStatus: 'running',
            toolCallId,
            name: event.name,
            displayName: event.displayName,
            groupId: event.groupId,
            status: 'running',
            arguments: event.arguments,
            agentId: eventAgentId,
          },
        ];
      });
      return;
    }

    if (event.type === 'tool.permission_required') {
      clearAssistantItemId(event.runId);
      target.setTimelineItems((current) => current.some((item) => item.kind === 'permission' && item.permissionId === event.permissionId)
        ? current
        : [...current, permissionItem(event, eventAgentId)]);
      return;
    }

    if (event.type === 'tool.permission_approved' || event.type === 'tool.permission_rejected') {
      clearAssistantItemId(event.runId);
      target.setTimelineItems((current) => settlePermissionItem(current, event));
      return;
    }

    if (event.type === 'tool.completed' || event.type === 'tool.cancelled') {
      clearAssistantItemId(event.runId);
      target.setTimelineItems((current) => {
        const targetIndex = findToolItemIndex(current, event.toolCallId, event.name, event.runId);
        if (targetIndex < 0) {
          return current;
        }
        return current.map((item, index) =>
          index === targetIndex && item.kind === 'tool'
            ? { ...item, displayName: event.displayName || item.displayName, groupId: event.groupId || item.groupId, status: event.type === 'tool.cancelled' ? 'cancelled' : toolStatusFromResult(event.resultSummary, 'isError' in event && event.isError), resultSummary: event.resultSummary }
          : item,
        );
      });
      if (toolEventRefreshesCompanyDirectory(event)) {
        refreshCompanyDirectory();
      }
      return;
    }

    if (event.type === 'tool.image') {
      clearAssistantItemId(event.runId);
      target.setTimelineItems((current) => applyToolImagePreview(current, event));
      return;
    }

    if (event.type === 'file.changed') {
      clearAssistantItemId(event.runId);
      target.setTimelineItems((current) => [
        ...current,
        { id: `${event.toolCallId}-file-${current.length}`, kind: 'file', toolCallId: event.toolCallId, path: event.path, summary: event.summary, changeType: event.changeType, diff: event.diff, agentId: eventAgentId, runId: event.runId, runStatus: 'running' },
      ]);
      return;
    }

    if (event.type === 'agent.message_delivered') {
      clearAssistantItemId(event.runId);
      if (event.scope === GROUP_CHAT_ID) {
        if (target.markRead && conversationId && activeIdRef.current === conversationId) {
          markTargetReadIfOpenSoon(conversationId, 'group', GROUP_CHAT_ID);
        } else {
          window.setTimeout(() => refreshMessageNotices().catch(() => undefined), MESSAGE_NOTICE_REFRESH_DELAY_MS);
        }
        target.setTimelineItems((current) => {
          const delivery = deliveryProcessItem(event, eventAgentId);
          return appendUniqueItems(
            appendUniqueItems(current, groupDeliveryItems(event)),
            delivery ? [delivery] : [],
          );
        });
        return;
      }
      if (event.scope === 'company') {
        window.setTimeout(() => refreshMessageNotices().catch(() => undefined), MESSAGE_NOTICE_REFRESH_DELAY_MS);
        target.setTimelineItems((current) => {
          const item = deliveryProcessItem(event, eventAgentId);
          if (!item || current.some((currentItem) => currentItem.id === item.id)) {
            return current;
          }
          return [
            ...current,
            item,
          ];
        });
        return;
      }
      if (target.markRead && conversationId && activeIdRef.current === conversationId && event.toAgentId) {
        markTargetReadIfOpenSoon(conversationId, 'agent', event.toAgentId);
      } else {
        window.setTimeout(() => refreshMessageNotices().catch(() => undefined), MESSAGE_NOTICE_REFRESH_DELAY_MS);
      }
      target.setTimelineItems((current) => {
        const item = deliveryProcessItem(event, eventAgentId);
        if (!item || current.some((currentItem) => currentItem.id === item.id)) {
          return current;
        }
        return [
          ...current,
          item,
        ];
      });
      return;
    }

    if (event.type === 'runtime.context_injected') {
      clearAssistantItemId(event.runId);
      target.setTimelineItems((current) => {
        const item = contextInjectedItem(event, eventAgentId);
        return item ? appendUniqueItems(current, [item]) : current;
      });
      return;
    }

    if (event.type === 'message.added') {
      if (event.message.contextOnly) {
        return;
      }
      target.setTimelineItems((current) => {
        for (const item of current) {
          if (item.runId) {
            clearAssistantItemId(item.runId);
          }
        }
        if (event.turn?.source) {
          return appendUniqueItems(current, messageItemsForTurn(event.message, event.turn.source, event.turn.agentId, event.turn.id));
        }
        return appendUniqueMessageItem(current, event.message);
      });
      return;
    }

    if (event.type === 'runtime.auto_compact_start') {
      target.setCompactRunning?.(true);
      target.setTimelineItems((current) => [...current, { id: `${event.runId}-compact-start`, kind: 'status', text: '正在压缩上下文...', tone: 'muted', agentId: eventAgentId }]);
      return;
    }

    if (event.type === 'runtime.token_usage') {
      const nextContextUsage = normalizeContextUsage(event.payload);
      if (nextContextUsage) {
        target.setUsage(nextContextUsage);
        if (eventAgentId) {
          target.setAgentUsage((current) => ({ ...current, [eventAgentId]: nextContextUsage }));
          if (conversationId) {
            writeCachedAgentContextUsage(conversationId, eventAgentId, nextContextUsage);
          }
        }
        if (conversationId) {
          writeCachedContextUsage(conversationId, nextContextUsage);
        }
      }
      return;
    }

    if (event.type === 'runtime.auto_compact_done' || event.type === 'runtime.auto_compact_failed') {
      target.setCompactRunning?.(false);
      target.setTimelineItems((current) => [
        ...current,
        {
          id: `${event.runId}-compact-end-${current.length}`,
          kind: 'status',
          text: event.type === 'runtime.auto_compact_done' ? '上下文压缩完成' : '上下文压缩失败',
          tone: event.type === 'runtime.auto_compact_done' ? 'muted' : 'error',
          agentId: eventAgentId,
        },
      ]);
      return;
    }

    if (event.type === 'run.retrying') {
      clearAssistantItemId(event.runId);
      target.setTimelineItems((current) => appendRunRetryingStatus(current, event, eventAgentId));
      return;
    }

    if (event.type === 'self_review.started') {
      clearAssistantItemId(event.runId);
      target.setTimelineItems((current) =>
        current.some((item) => item.id === selfReviewItemId(event.runId))
          ? current
          : [...current, { id: selfReviewItemId(event.runId), kind: 'self-review', content: '', status: 'running', agentId: eventAgentId, runId: event.runId, runStatus: 'running' }],
      );
      return;
    }

    if (event.type === 'self_review.delta') {
      clearAssistantItemId(event.runId);
      target.setTimelineItems((current) => appendSelfReviewText(current, event.runId, event.text, eventAgentId));
      return;
    }

    if (event.type === 'self_review.completed') {
      clearAssistantItemId(event.runId);
      target.setTimelineItems((current) => completeSelfReview(current, event.runId, event.text, event.path, eventAgentId));
      return;
    }

    if (event.type === 'context_compression.started') {
      clearAssistantItemId(event.runId);
      const compressionAgentId = event.payload.agentId || eventAgentId;
      target.setTimelineItems((current) => startContextCompression(current, event.runId, compressionAgentId, Number(event.payload.keepRecentModelCalls) || 10));
      return;
    }

    if (event.type === 'context_compression.completed') {
      clearAssistantItemId(event.runId);
      const compressionAgentId = event.payload.agentId || eventAgentId;
      target.setTimelineItems((current) => completeContextCompression(current, event.runId, event.payload, compressionAgentId));
      const nextContextUsage = normalizeContextUsage(event.payload);
      if (nextContextUsage) {
        target.setUsage(nextContextUsage);
        if (compressionAgentId) {
          target.setAgentUsage((current) => ({ ...current, [compressionAgentId]: nextContextUsage }));
          if (conversationId) {
            writeCachedAgentContextUsage(conversationId, compressionAgentId, nextContextUsage);
          }
        }
        if (conversationId) {
          writeCachedContextUsage(conversationId, nextContextUsage);
        }
      }
      return;
    }

    if (event.type === 'run.failed') {
      terminalRunIds.current.add(event.runId);
      clearAssistantItemId(event.runId);
      target.forgetRun(event.runId);
      flushQueuedMessagesForTarget(conversationId, eventAgentId, event.runId);
      refreshChairmanTodos().catch(() => undefined);
      refreshReminderTasks().catch(() => undefined);
      target.setTimelineItems((current) => {
        const settled = settleTimelineRun(settleContextCompressionForRun(settleSelfReviewForRun(settleRunningToolsForRun(current, event.runId, 'failed', event.error), event.runId, 'failed'), event.runId, 'failed'), event.runId, 'failed');
        return [
          ...upsertRunBoundary(settled, event.runId, 'failed', event.createdAt, eventAgentId),
          { id: `${event.runId}-failed`, kind: 'status', text: userVisibleRetryReason(event.error), tone: 'error', agentId: eventAgentId, runId: event.runId, runStatus: 'failed' },
        ];
      });
      if (target.markRead && conversationId && activeIdRef.current === conversationId) {
        markTargetReadIfOpenSoon(conversationId, 'agent', eventAgentId || '');
      } else {
        window.setTimeout(() => refreshMessageNotices().catch(() => undefined), 0);
      }
      return;
    }

    if (event.type === 'run.completed' || event.type === 'run.cancelled') {
      terminalRunIds.current.add(event.runId);
      clearAssistantItemId(event.runId);
      target.forgetRun(event.runId);
      flushQueuedMessagesForTarget(conversationId, eventAgentId, event.runId);
      if (event.type === 'run.cancelled') {
        target.setTimelineItems((current) => {
          const settled = settleTimelineRun(settleContextCompressionForRun(settleSelfReviewForRun(settleRunningToolsForRun(current, event.runId, 'cancelled', '已中断'), event.runId, 'interrupted'), event.runId, 'interrupted'), event.runId, 'cancelled');
          return upsertRunBoundary(settled, event.runId, 'cancelled', event.createdAt, eventAgentId);
        });
      }
      if (event.type === 'run.completed') {
        target.setTimelineItems((current) => {
          const settled = settleTimelineRun(settleRunningToolsForRun(current, event.runId, 'completed', '运行已结束'), event.runId, 'completed');
          return upsertRunBoundary(settled, event.runId, 'completed', event.createdAt, eventAgentId);
        });
      }
      refreshConversations().catch(() => undefined);
      refreshChairmanTodos().catch(() => undefined);
      refreshReminderTasks().catch(() => undefined);
      if (target.markRead && conversationId && activeIdRef.current === conversationId) {
        markTargetReadIfOpenSoon(conversationId, 'agent', eventAgentId || '');
      } else {
        window.setTimeout(() => refreshMessageNotices().catch(() => undefined), 0);
      }
    }
  }

  async function refreshEditableMessageAfterCancellation(conversationId: string, agentId: string, target: 'active' | 'office') {
    if (!conversationId || !agentId) {
      return;
    }
    try {
      const payload = await loadConversation(conversationId, {
        turnLimit: DEFAULT_CONVERSATION_TURN_LIMIT,
        agentId: conversationHistoryAgentId(agentId),
      });
      if (target === 'active') {
        if (activeIdRef.current === conversationId) {
          setEditableTurnMessage(findEditableMessage(payload.turns, agentId));
        }
        return;
      }
      if (officeChatEventSourceConversationId.current === conversationId) {
        setOfficeChatEditableTurnMessage(findEditableMessage(payload.turns, agentId));
      }
    } catch {
      // 中断后的编辑入口刷新失败不影响现有时间线；下一次会话加载时会重新计算。
    }
  }

  function applyEvent(event: AgentEvent, conversationId: string | null = eventSourceConversationId.current) {
    if (handlePushedSpeechEvent(event)) {
      return;
    }
    if (event.type === 'conversation.updated') {
      setConversations((current) => current.map((conversation) => conversation.id === event.conversation.id ? event.conversation : conversation));
      return;
    }
    if (conversationId !== activeIdRef.current) {
      return;
    }
    applyConversationEventToTimeline(event, conversationId, {
      setTimelineItems: setItemsWithWindow,
      rememberRun: rememberRunningRun,
      forgetRun: forgetRunningRun,
      setUsage: setContextUsage,
      setAgentUsage: setAgentContextUsage,
      setCompactRunning: setCompressing,
      markRead: true,
    });
    if (event.type === 'run.cancelled' && conversationId) {
      const agentId = runAgentIds.current.get(event.runId) || activeAgentIdRef.current;
      void refreshEditableMessageAfterCancellation(conversationId, agentId, 'active');
    }
  }

  function applyOfficeChatEvent(event: AgentEvent, conversationId: string | null = officeChatEventSourceConversationId.current) {
    if (handlePushedSpeechEvent(event)) {
      return;
    }
    if (event.type === 'conversation.updated') {
      setConversations((current) => current.map((conversation) => conversation.id === event.conversation.id ? event.conversation : conversation));
      return;
    }
    if (conversationId !== officeChatEventSourceConversationId.current) {
      return;
    }
    applyConversationEventToTimeline(event, conversationId, {
      setTimelineItems: setOfficeChatItemsWithWindow,
      rememberRun: rememberOfficeChatRunningRun,
      forgetRun: forgetOfficeChatRunningRun,
      setUsage: setOfficeChatContextUsage,
      setAgentUsage: setOfficeChatAgentContextUsage,
      markRead: false,
    });
    if (event.type === 'run.cancelled' && conversationId) {
      const agentId = runAgentIds.current.get(event.runId) || officeChatTarget?.agentId || '';
      void refreshEditableMessageAfterCancellation(conversationId, agentId, 'office');
    }
  }

  function connectConversationEvents(conversationId: string, after = 0) {
    if (eventSource.current && eventSourceConversationId.current === conversationId) {
      return;
    }

    eventSource.current?.close();
    const source = openConversationEvents(conversationId, after);
    eventSource.current = source;
    eventSourceConversationId.current = conversationId;

    RUN_EVENT_NAMES.forEach((name) => {
      source.addEventListener(name, (messageEvent) => applyEvent(JSON.parse((messageEvent as MessageEvent).data) as AgentEvent, conversationId));
    });

    source.onerror = () => {
      if (eventSource.current !== source) {
        source.close();
      }
    };
  }

  function closeOfficeChatEvents() {
    officeChatEventSource.current?.close();
    officeChatEventSource.current = null;
    officeChatEventSourceConversationId.current = null;
  }

  function connectOfficeChatEvents(conversationId: string, after = 0) {
    if (officeChatEventSource.current && officeChatEventSourceConversationId.current === conversationId) {
      return;
    }

    closeOfficeChatEvents();
    const source = openConversationEvents(conversationId, after);
    officeChatEventSource.current = source;
    officeChatEventSourceConversationId.current = conversationId;

    RUN_EVENT_NAMES.forEach((name) => {
      source.addEventListener(name, (messageEvent) => applyOfficeChatEvent(JSON.parse((messageEvent as MessageEvent).data) as AgentEvent, conversationId));
    });

    source.onerror = () => {
      if (officeChatEventSource.current !== source) {
        source.close();
      }
    };
  }

  async function loadEarlierConversationHistory() {
    const conversationId = activeIdRef.current;
    const historyRequest = conversationHistoryLoadRequest(conversationPageInfo, conversationHistoryTrimmed);
    if (!conversationId || !historyRequest || loadingConversationHistory) {
      return;
    }
    // 用户主动查看历史后保留已展开内容，避免实时事件再次裁掉刚加载的消息。
    retainConversationHistoryRef.current = true;
    setLoadingConversationHistory(true);
    setConversationHistoryError(null);
    try {
      const payload = await loadConversation(conversationId, {
        turnLimit: DEFAULT_CONVERSATION_TURN_LIMIT,
        ...historyRequest,
        agentId: conversationHistoryAgentId(agentSelectValue),
      });
      if (activeIdRef.current !== conversationId) {
        return;
      }
      const replayed = replayConversation(payload.turns);
      setItems((current) => mergeTimelineHistoryPage(current, replayed.items));
      setConversationPageInfo(payload.pageInfo ?? null);
      setConversationHistoryTrimmed(false);
      for (const run of conversationRuns(payload.turns)) {
        runAgentIds.current.set(run.id, run.agentId);
      }
    } catch {
      if (activeIdRef.current === conversationId) {
        setConversationHistoryError('加载更早记录失败，请重试');
      }
    } finally {
      if (activeIdRef.current === conversationId) {
        setLoadingConversationHistory(false);
      }
    }
  }

  async function loadEarlierOfficeChatHistory() {
    const target = officeChatTarget;
    const historyRequest = conversationHistoryLoadRequest(officeChatPageInfo, officeChatHistoryTrimmed);
    if (!target || target.conversationId === activeId || !historyRequest || officeChatLoadingHistory) {
      return;
    }
    retainOfficeChatHistoryRef.current = true;
    setOfficeChatLoadingHistory(true);
    setOfficeChatHistoryError(null);
    try {
      const payload = await loadConversation(target.conversationId, {
        turnLimit: DEFAULT_CONVERSATION_TURN_LIMIT,
        ...historyRequest,
        agentId: conversationHistoryAgentId(target.agentId),
      });
      if (officeChatTarget?.conversationId !== target.conversationId) {
        return;
      }
      const replayed = replayConversation(payload.turns);
      setOfficeChatItems((current) => mergeTimelineHistoryPage(current, replayed.items));
      setOfficeChatPageInfo(payload.pageInfo ?? null);
      setOfficeChatHistoryTrimmed(false);
      for (const run of conversationRuns(payload.turns)) {
        runAgentIds.current.set(run.id, run.agentId);
      }
    } catch {
      if (officeChatTarget?.conversationId === target.conversationId) {
        setOfficeChatHistoryError('加载更早记录失败，请重试');
      }
    } finally {
      if (officeChatTarget?.conversationId === target.conversationId) {
        setOfficeChatLoadingHistory(false);
      }
    }
  }

  async function sendQueuedMessageNow(messageId: string) {
    const queued = findQueuedMessage(composerQueueRef.current, messageId);
    if (!queued || queued.status === 'sending' || sendingComposerQueueIds.current.has(messageId)) {
      return;
    }
    sendingComposerQueueIds.current.add(messageId);
    updateComposerQueue((current) => markQueuedMessageSending(current, messageId));
    try {
      const message = await createPendingInput(queued.conversationId, queued.agentId, queued.text, queued.attachments, sessionReasoningEffort.trim(), toolPermissionMode, queued.pluginMentions);
      const isExternalOfficeChat = queued.conversationId !== activeIdRef.current && officeChatTarget?.conversationId === queued.conversationId;
      if (queued.conversationId === activeIdRef.current) {
        setItemsWithWindow((current) => appendUniqueMessageItem(current, message));
        connectConversationEvents(queued.conversationId);
      } else if (isExternalOfficeChat) {
        setOfficeChatItemsWithWindow((current) => appendUniqueMessageItem(current, message));
        connectOfficeChatEvents(queued.conversationId);
      } else {
        await refreshConversations();
      }
      updateComposerQueue((current) => removeQueuedMessage(current, messageId));
    } catch (caught) {
      updateComposerQueue((current) => markQueuedMessageFailed(current, messageId, queuedMessageErrorText(caught)));
    } finally {
      sendingComposerQueueIds.current.delete(messageId);
    }
  }

  function removeQueuedComposerMessage(messageId: string) {
    updateComposerQueue((current) => removeQueuedMessage(current, messageId));
  }

  function moveQueuedComposerMessage(messageId: string, offset: -1 | 1) {
    updateComposerQueue((current) => moveQueuedMessage(current, messageId, offset));
  }

  async function sendQueuedMessageAfterRun(queued: ComposerQueuedMessage): Promise<string | null> {
    if (sendingComposerQueueIds.current.has(queued.id)) {
      return null;
    }
    sendingComposerQueueIds.current.add(queued.id);
    updateComposerQueue((current) => markQueuedMessageSending(current, queued.id));
    try {
      const selectedEffort = sessionReasoningEffort.trim();
      const delivery = await createMessage(queued.conversationId, queued.agentId, queued.text, queued.attachments, selectedEffort, toolPermissionMode, queued.pluginMentions);
      const isExternalOfficeChat = queued.conversationId !== activeIdRef.current && officeChatTarget?.conversationId === queued.conversationId;
      updateComposerQueue((current) => removeQueuedMessage(current, queued.id));
      if (queued.conversationId === activeIdRef.current) {
        setItemsWithWindow((current) => appendUniqueMessageItem(current, delivery.message));
        connectConversationEvents(queued.conversationId);
      } else if (isExternalOfficeChat) {
        setOfficeChatItemsWithWindow((current) => appendUniqueMessageItem(current, delivery.message));
        connectOfficeChatEvents(queued.conversationId);
      }
      let startedRunId: string | null = null;
      if (delivery.run && delivery.run.agentId !== GROUP_CHAT_ID) {
        startedRunId = delivery.run.id;
        if (isExternalOfficeChat) {
          rememberOfficeChatRunningRun(delivery.run.id, delivery.run.agentId);
        } else {
          rememberRunningRun(delivery.run.id, delivery.run.agentId);
        }
      }
      setConversations((current) =>
        current.map((conversation) =>
          conversation.id === queued.conversationId
            ? { ...conversation, reasoningEffort: selectedEffort }
            : conversation,
        ),
      );
      if (queued.conversationId !== activeIdRef.current) {
        await refreshConversations();
        if (!isExternalOfficeChat) {
          setOfficeAssistantReloadTick((current) => current + 1);
        }
      }
      return startedRunId;
    } catch (caught) {
      updateComposerQueue((current) => markQueuedMessageFailed(current, queued.id, queuedMessageErrorText(caught)));
      return null;
    } finally {
      sendingComposerQueueIds.current.delete(queued.id);
    }
  }

  function flushQueuedMessagesForTarget(conversationId: string | null | undefined, agentId: string | null | undefined, finishedRunId?: string) {
    const queueKey = `${conversationId ?? ''}:${agentId ?? ''}`;
    const waitingRunId = flushWaitingRunByTarget.current.get(queueKey);
    // 有队列消息启动的 run 还在运行时，只有该 run 自己的终态事件才能推进下一条，
    // 避免其他 run 终态或重复事件导致多条队列消息一次性挤进同一轮上下文。
    if (waitingRunId && waitingRunId !== finishedRunId) {
      return;
    }
    if (waitingRunId && waitingRunId === finishedRunId) {
      flushWaitingRunByTarget.current.delete(queueKey);
    }
    const queuedItems = queuedMessagesReadyForFlush(
      composerQueueRef.current,
      conversationId,
      agentId,
      sendingComposerQueueIds.current,
    );
    if (queuedItems.length === 0) {
      return;
    }
    void (async () => {
      const startedRunId = await sendQueuedMessageAfterRun(queuedItems[0]);
      if (startedRunId) {
        // 等这条消息启动的 run 结束后，由终态事件触发下一条，保证一队一 run。
        flushWaitingRunByTarget.current.set(queueKey, startedRunId);
      } else if (queuedMessagesReadyForFlush(composerQueueRef.current, conversationId, agentId, sendingComposerQueueIds.current).length > 0) {
        // 未启动 run（发送失败已标记，或后端未返回 run）：继续排空剩余队列。
        flushQueuedMessagesForTarget(conversationId, agentId);
      }
    })();
  }

  async function sendMessageToTarget(text: string, attachments: MessageAttachment[], explicitAgentId?: string, explicitConversationId?: string, options: MessageSubmitOptions = {}) {
    setError(null);
    const command = text.trim().toLowerCase();
    const requestedAgentId = explicitAgentId || agentSelectValue;
    const targetConversationId = explicitConversationId || activeId;
    const isExternalOfficeChat = Boolean(explicitConversationId && explicitConversationId !== activeId);
    const activeRunId = requestedAgentId === GROUP_CHAT_ID
      ? ''
      : (isExternalOfficeChat ? officeChatRunningRunByAgent[requestedAgentId] : runningRunByAgent[requestedAgentId]) || '';
    const compressionCommand = parseContextCompressionCommand(text);
    if (compressionCommand !== 'none') {
      if (compressionCommand === 'invalid') {
        setError('/compress 不支持参数，请直接输入 /compress');
        return;
      }
      if (attachments.length > 0) {
        setError('/compress 不支持附件，请移除附件后重试');
        return;
      }
      if (requestedAgentId === GROUP_CHAT_ID) {
        setError('群聊不能直接压缩上下文，请先选择一名员工');
        return;
      }
      if (!targetConversationId) {
        setError('请先选择或创建一个会话');
        return;
      }
      if (activeRunId) {
        setError('该员工正在工作，请稍后再试');
        return;
      }
      try {
        const selectedEffort = sessionReasoningEffort.trim();
        const run = await createContextCompressionRun(targetConversationId, requestedAgentId, selectedEffort);
        runAgentIds.current.set(run.id, run.agentId || requestedAgentId);
        if (!terminalRunIds.current.has(run.id)) {
          if (isExternalOfficeChat) {
            rememberOfficeChatRunningRun(run.id, run.agentId || requestedAgentId);
          } else {
            rememberRunningRun(run.id, run.agentId || requestedAgentId);
          }
        }
        if (isExternalOfficeChat) {
          connectOfficeChatEvents(targetConversationId);
        } else {
          connectConversationEvents(targetConversationId);
        }
      } catch (caught) {
        setError(errorMessage(caught));
      }
      return;
    }
    if (attachments.length === 0 && command.startsWith('/self-review')) {
      if (activeRunId) {
        setError('请等待当前员工完成后再自审');
        return;
      }
      if (!activeId) {
        setError('请先选择或创建一个会话');
        return;
      }
      const selectedEffort = sessionReasoningEffort.trim();
      // 提取 /self-review 后面的文字作为自审提示词
      const prompt = text.trim().length > '/self-review'.length ? text.trim().slice('/self-review'.length).trim() : '';
      const run = await createSelfReviewRun(activeId, requestedAgentId, selectedEffort, prompt);
      runAgentIds.current.set(run.id, run.agentId || requestedAgentId);
      setConversations((current) =>
        current.map((conversation) =>
          conversation.id === activeId
            ? { ...conversation, reasoningEffort: selectedEffort }
            : conversation,
        ),
      );
      rememberRunningRun(run.id, run.agentId || requestedAgentId);
      connectConversationEvents(activeId);
      return;
    }
    let conversationId = targetConversationId;
    let targetAgentId = requestedAgentId;
    if (!conversationId) {
      setNewConversationOpen(true);
      throw new Error('请先创建团队后再发送消息。');
    }
    const isActiveConversation = conversationId === activeId;
    if (explicitAgentId && explicitAgentId !== agentSelectValue && isActiveConversation) {
      setActiveAgentId(explicitAgentId);
    }
    const selectedEffort = sessionReasoningEffort.trim();
    if (activeRunId) {
      const queuedMessage = createComposerQueuedMessage({
        conversationId,
        agentId: targetAgentId,
        text,
        attachments,
        pluginMentions: options.pluginMentions,
      });
      updateComposerQueue((current) => enqueueComposerMessage(current, queuedMessage));
      if (shouldInterruptVoiceSubmission(activeRunId, options.source, officeSpeechSettings?.voiceSendMode || 'queue')) {
        try {
          await requestRunCancellation(activeRunId, isExternalOfficeChat);
        } catch (caught) {
          setError(errorMessage(caught));
        }
      }
      return;
    }
    const delivery = await createMessage(conversationId, targetAgentId, text, attachments, selectedEffort, toolPermissionMode, options.pluginMentions);
    const message = delivery.message;
    if (isActiveConversation) {
      setItemsWithWindow((current) => targetAgentId === GROUP_CHAT_ID
        ? appendUniqueItems(current, [publicGroupMessageItem(message)])
        : appendUniqueMessageItem(current, message));
    } else if (isExternalOfficeChat) {
      setOfficeChatItemsWithWindow((current) => appendUniqueMessageItem(current, message));
    }
    setConversations((current) =>
      current.map((conversation) =>
        conversation.id === conversationId
          ? { ...conversation, reasoningEffort: selectedEffort }
          : conversation,
        ),
    );
    if (delivery.run && delivery.run.agentId !== GROUP_CHAT_ID) {
      if (isExternalOfficeChat) {
        rememberOfficeChatRunningRun(delivery.run.id, delivery.run.agentId);
      } else {
        rememberRunningRun(delivery.run.id, delivery.run.agentId);
      }
    }
    if (isActiveConversation) {
      connectConversationEvents(conversationId);
    } else {
      if (isExternalOfficeChat) {
        connectOfficeChatEvents(conversationId);
      }
      await refreshConversations();
      setOfficeAssistantReloadTick((current) => current + 1);
    }
  }

  async function sendMessage(text: string, attachments: MessageAttachment[], options?: MessageSubmitOptions) {
    await sendMessageToTarget(text, attachments, undefined, undefined, options);
  }

  async function sendOfficeMessageToAgent(agentId: string, text: string, attachments: MessageAttachment[], conversationId?: string, options?: MessageSubmitOptions) {
    await sendMessageToTarget(text, attachments, agentId, conversationId, options);
  }

  async function requestRunCancellation(runId: string, refreshExternalOfficeChat = false) {
    if (!runId || cancellingRunIds[runId]) {
      return;
    }
    setCancellingRunIds((current) => ({ ...current, [runId]: true }));
    try {
      await cancelRun(runId);
      if (refreshExternalOfficeChat) {
        setOfficeChatReloadTick((current) => current + 1);
      }
    } catch (caught) {
      setCancellingRunIds((current) => {
        const next = { ...current };
        delete next[runId];
        return next;
      });
      throw caught;
    }
  }

  async function interruptRun() {
    const runId = runningRunByAgent[agentSelectValue] || '';
    setError(null);
    try {
      await requestRunCancellation(runId);
    } catch (caught) {
      setError(errorMessage(caught));
    }
  }

  async function interruptOfficeChatRun() {
    if (!officeChatUsesExternalConversation) {
      await interruptRun();
      return;
    }
    const runId = officeChatRunningRunByAgent[officeChatSelectedAgentId] || '';
    setError(null);
    try {
      await requestRunCancellation(runId, true);
    } catch (caught) {
      setError(errorMessage(caught));
    }
  }

  const clearEscapeStopShortcut = useCallback(() => {
    lastEscapeAtRef.current = 0;
    setEscapeStopHintVisible(false);
    if (escapeStopHintTimerRef.current !== null) {
      window.clearTimeout(escapeStopHintTimerRef.current);
      escapeStopHintTimerRef.current = null;
    }
  }, []);

  useEffect(() => () => {
    if (escapeStopHintTimerRef.current !== null) {
      window.clearTimeout(escapeStopHintTimerRef.current);
    }
  }, []);

  async function approveToolPermission(permissionId: string) {
    try {
      await approvePermission(permissionId);
      await refreshApprovalCenter();
    } catch {
      setError('权限审批失败，请稍后重试。');
      await refreshApprovalCenter().catch(() => undefined);
    }
  }

  async function rejectToolPermission(permissionId: string) {
    try {
      await rejectPermission(permissionId);
      await refreshApprovalCenter();
    } catch {
      setError('权限审批失败，请稍后重试。');
      await refreshApprovalCenter().catch(() => undefined);
    }
  }

  const conversationAgents = activeConversation?.participants || [];
  const agentSelectValue = agentSelectValueForConversation(activeAgentId, activeConversation, pendingAgentSelection.current);
  useEffect(() => {
    if (activeConversation && agentSelectValue !== activeAgentId) {
      setActiveAgentId(agentSelectValue);
    }
  }, [activeAgentId, activeConversation, agentSelectValue]);
  useEffect(() => {
    if (!activeId || !agentSelectValue) {
      return;
    }
    markConversationTargetRead(activeId, agentSelectValue);
  }, [activeId, agentSelectValue]);
  const visibleItems = useMemo(
    () => itemsForAgent(items, agentSelectValue, conversationAgents.length <= 1),
    [agentSelectValue, conversationAgents.length, items],
  );
  const composerContextUsage = agentSelectValue === GROUP_CHAT_ID ? null : agentContextUsage[agentSelectValue] ?? (conversationAgents.length <= 1 ? contextUsage : null);
  const activeAgentRunning = agentSelectValue === GROUP_CHAT_ID ? false : Boolean(runningRunByAgent[agentSelectValue] || '');
  const ownerLocked = Boolean(companySettings?.owner?.locked);
  const showOwnerSetup = Boolean(companySettings && !ownerLocked);
  const assistantGenerated = Boolean(companySettings?.assistant?.generated);
  const assistantName = companySettings?.assistant?.name?.trim() || '董事长助理';
  const assistantSummary = companySettings?.assistant?.personality?.summary?.trim() || '模型配置完成后会随机生成一位董事长助理。';
  const assistantConversation = conversations.find((conversation) => conversation.kind === 'company') || null;
  const showAssistantActivation = Boolean(companySettings) && !showOwnerSetup && (!assistantGenerated || !assistantConversation);
  const hasTeamConversation = conversations.some((conversation) => conversation.kind !== 'company');
  const showFirstTeamCreation = Boolean(companySettings)
    && !showOwnerSetup
    && assistantGenerated
    && Boolean(assistantConversation)
    && !hasTeamConversation
    && !firstTeamCreationDeferred;
  const companySetupConversation = useMemo<Conversation>(() => {
    const now = new Date(0).toISOString();
    return {
      id: '__company_setup__',
      kind: 'company',
      title: '董事长办公室',
      threadId: '__company_setup_thread__',
      team: {
        teamTemplateId: '',
        name: '',
        leaderAgentType: '',
        agentTypes: [],
      },
      participants: [],
      workspacePath: '',
      reasoningEffort: '',
      createdAt: now,
      updatedAt: now,
    };
  }, []);
  const officeConversation = showOwnerSetup || showAssistantActivation
    ? (assistantConversation || companySetupConversation)
    : activeConversation;
  const officeCompanyConversation = conversations.find((conversation) => conversation.kind === 'company') || null;
  const officeAssistantAgentId = officeCompanyConversation?.participants?.[0]?.id || '';
  const officeAgentItemsById = officeAssistantAgentId && officeCompanyConversation?.id !== activeId
    ? { [officeAssistantAgentId]: officeAssistantItems }
    : {};
  const officeAgentRunningRunById = officeAssistantAgentId && officeCompanyConversation?.id !== activeId
    ? { [officeAssistantAgentId]: officeAssistantRunningRunByAgent[officeAssistantAgentId] || '' }
    : {};
  const deleteTeamConfirmation = conversations.find((conversation) => conversation.id === deleteTeamConfirmationId) || null;
  const archiveTeamConfirmation = conversations.find((conversation) => conversation.id === archiveTeamConfirmationId) || null;

  function conversationAgentLabel(agent: ConversationAgent) {
    const name = agent.name?.trim() || agent.id;
    const role = agent.type?.trim() || '员工';
    return `${name} - ${role}`;
  }

  function selectOfficeAgent(agentId: string, conversationId?: string) {
    if (conversationId) {
      setOfficeChatTarget({ conversationId, agentId });
      markNoticeTargetRead({
        conversationId,
        targetType: 'company_communication',
        targetId: COMPANY_COMMUNICATION_NOTICE_TARGET_ID,
      }).catch(() => undefined);
      if (conversationId === activeId) {
        setActiveAgentId(agentId);
        markConversationTargetRead(conversationId, agentId);
      }
      return;
    }
    setOfficeChatTarget(null);
    setActiveAgentId(agentId);
    if (activeId) {
      markConversationTargetRead(activeId, agentId);
    }
  }

  function selectCompanyMemberChat(conversationId: string, agentId: string) {
    setOfficeChatTarget(null);
    markNoticeTargetRead({
      conversationId,
      targetType: 'company_communication',
      targetId: COMPANY_COMMUNICATION_NOTICE_TARGET_ID,
    }).catch(() => undefined);
    selectConversation(conversationId, agentId);
  }

  function openSettings(tab: SettingsTab = 'companyInfo') {
    setSettingsTab(tab);
    setPage('settings');
  }

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.key !== 'Escape' || page === 'settings') return;
      if (archiveTeamConfirmationId) {
        event.preventDefault();
        clearEscapeStopShortcut();
        setArchiveTeamConfirmationId(null);
        return;
      }
      if (deleteTeamConfirmationId) {
        event.preventDefault();
        clearEscapeStopShortcut();
        setDeleteTeamConfirmationId(null);
        return;
      }
      if (error) {
        event.preventDefault();
        clearEscapeStopShortcut();
        setError(null);
        return;
      }
      if (modelSetupDialogOpen) {
        event.preventDefault();
        clearEscapeStopShortcut();
        setModelSetupDialogOpen(false);
        return;
      }
      if (createEmployeeOpen) {
        event.preventDefault();
        clearEscapeStopShortcut();
        setCreateEmployeeOpen(false);
        return;
      }
      if (newConversationOpen) {
        event.preventDefault();
        clearEscapeStopShortcut();
        setNewConversationOpen(false);
        return;
      }
      if (officeWorkspaceDialogOpen) {
        event.preventDefault();
        clearEscapeStopShortcut();
        setOfficeWorkspaceDialogOpen(false);
        return;
      }
      if (communicationEmployeeDetail) {
        event.preventDefault();
        clearEscapeStopShortcut();
        setCommunicationEmployeeDetail(null);
        return;
      }
      const usesOfficeChatTarget = page === 'employees' || sessionView === 'office';
      const selectedRunAgentId = usesOfficeChatTarget ? officeChatTarget?.agentId || agentSelectValue : agentSelectValue;
      const usesExternalOfficeConversation = usesOfficeChatTarget
        && Boolean(officeChatTarget && officeChatTarget.conversationId !== activeId);
      const currentRunId = usesExternalOfficeConversation
        ? officeChatRunningRunByAgent[selectedRunAgentId] || ''
        : runningRunByAgent[selectedRunAgentId] || '';
      if (currentRunId && !cancellingRunIds[currentRunId]) {
        const shortcut = doubleEscapeStopShortcutAction(event, lastEscapeAtRef.current, Date.now());
        if (shortcut.action !== 'none') {
          event.preventDefault();
          lastEscapeAtRef.current = shortcut.lastEscapeAt;
          if (escapeStopHintTimerRef.current !== null) {
            window.clearTimeout(escapeStopHintTimerRef.current);
            escapeStopHintTimerRef.current = null;
          }
          if (shortcut.action === 'arm') {
            setEscapeStopHintVisible(true);
            escapeStopHintTimerRef.current = window.setTimeout(
              clearEscapeStopShortcut,
              DOUBLE_ESCAPE_STOP_INTERVAL_MS,
            );
            return;
          }
          setEscapeStopHintVisible(false);
          requestRunCancellation(currentRunId, usesExternalOfficeConversation).catch((caught) => {
            setError(errorMessage(caught));
          });
          return;
        }
      }
      if (page === 'employees') {
        event.preventDefault();
        clearEscapeStopShortcut();
        const target = employeePanelReturnTarget;
        setPage('chat');
        setSessionView('office');
        setEmployeePanelReturnTarget(null);
        if (target?.conversationId) {
          selectConversation(target.conversationId, target.agentId);
        }
        return;
      }
      if (sessionView === 'workspace') {
        event.preventDefault();
        clearEscapeStopShortcut();
        setSessionView('office');
      }
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [activeId, agentSelectValue, archiveTeamConfirmationId, cancellingRunIds, clearEscapeStopShortcut, communicationEmployeeDetail, createEmployeeOpen, deleteTeamConfirmationId, employeePanelReturnTarget, error, modelSetupDialogOpen, newConversationOpen, officeChatRunningRunByAgent, officeChatTarget, officeWorkspaceDialogOpen, page, runningRunByAgent, sessionView]);

  function openConsoleTab(tab: TeamHomeTab) {
    setTeamHomeTab(tab);
    setPage('chat');
    setSessionView('workspace');
    if (activeId) {
      markNoticeTargetRead({
        conversationId: activeId,
        targetType: 'team_management',
        targetId: TEAM_MANAGEMENT_NOTICE_TARGET_ID,
      }).catch(() => undefined);
    }
  }

  function openEmployeeManagement() {
    setEmployeePanelReturnTarget(activeId ? { conversationId: activeId, agentId: agentSelectValue } : null);
    setOfficeChatTarget(null);
    setCommunicationEmployeeDetail(null);
    setEmployeePanelMode('management');
    setEmployeePanelInitialTab('basic');
    setPage('employees');
    markNoticeTargetRead({
      targetType: 'team_management',
      targetId: TEAM_MANAGEMENT_NOTICE_TARGET_ID,
    }).catch(() => undefined);
  }

  function openCompanyMembersChat(conversationId = activeId || '', agentId = agentSelectValue) {
    setOfficeChatTarget(null);
    setEmployeePanelReturnTarget(activeId ? { conversationId: activeId, agentId: agentSelectValue } : null);
    setEmployeePanelMode('communication');
    setCommunicationScope('internal');
    setCommunicationWorkspaceTab('chat');
    setCommunicationEmployeeDetail(null);
    setEmployeePanelInitialTab('chat');
    const targetConversation = communicationPreferredConversation(conversations, conversationId);
    if (targetConversation) {
      const defaultTargetAgentId = communicationTeamLeader(targetConversation)?.id
        || (targetConversation.id === conversationId ? agentId : '');
      selectConversation(targetConversation.id, defaultTargetAgentId);
    }
    setPage('employees');
    markNoticeTargetRead({
      targetType: 'company_communication',
      targetId: COMPANY_COMMUNICATION_NOTICE_TARGET_ID,
    }).catch(() => undefined);
  }

  const officeChatUsesExternalConversation = Boolean(officeChatTarget && officeChatTarget.conversationId !== activeId);
  const officeChatSelectedAgentId = officeChatTarget ? officeChatTarget.agentId : agentSelectValue;
  const officeChatAgents = officeChatUsesExternalConversation ? officeChatConversation?.participants || [] : conversationAgents;
  const officeChatCurrentModel = composerModelName(
    officeChatAgents,
    officeChatSelectedAgentId,
    companyEmployees,
    modelSettings?.defaultModel || '',
  ) || '未配置模型';
  const officeChatParticipant = officeChatAgents.find((agent) => agent.id === officeChatSelectedAgentId);
  const officeChatEmployee = officeChatParticipant?.employeeId
    ? companyEmployees.find((employee) => employee.id === officeChatParticipant.employeeId)
    : undefined;
  async function updateOfficeChatModelConfig(modelName: string, reasoningEffort: string) {
    if (!officeChatEmployee) return;
    try {
      const updated = await updateEmployeeModelConfig(officeChatEmployee.id, modelName, reasoningEffort);
      handleEmployeeUpdated(updated);
    } catch (caught) {
      setError(errorMessage(caught));
    }
  }
  const officeChatVisibleItems = officeChatUsesExternalConversation
    ? itemsForAgent(officeChatItems, officeChatSelectedAgentId, officeChatAgents.length <= 1)
    : officeChatTarget
      ? itemsForAgent(items, officeChatSelectedAgentId, officeChatAgents.length <= 1)
      : visibleItems;
  const officeChatRunning = officeChatUsesExternalConversation
    ? Boolean(officeChatRunningRunByAgent[officeChatSelectedAgentId] || '')
    : officeChatTarget
      ? Boolean(runningRunByAgent[officeChatSelectedAgentId] || '')
      : activeAgentRunning;
  const officeChatComposerContextUsage = officeChatUsesExternalConversation
    ? officeChatAgentContextUsage[officeChatSelectedAgentId] ?? ((officeChatConversation?.participants?.length || 0) <= 1 ? officeChatContextUsage : null)
    : officeChatTarget
      ? agentContextUsage[officeChatSelectedAgentId] ?? (officeChatAgents.length <= 1 ? contextUsage : null)
      : composerContextUsage;
  const officeChatWorkspacePath = officeChatUsesExternalConversation
    ? officeChatConversation?.workspacePath || defaultConversationWorkspacePath
    : defaultConversationWorkspacePath;
  const officeChatComposerDraftKey = composerDraftKey(
    officeChatTarget?.conversationId || activeId,
    officeChatSelectedAgentId,
  );
  const officeChatQueueConversationId = officeChatTarget?.conversationId || activeId;
  const officeChatQueuedMessages = queuedMessagesForTarget(composerQueue, officeChatQueueConversationId, officeChatSelectedAgentId);
  const officeChatPendingPermissions = permissionRecordsForTarget(
    pendingPermissions,
    officeChatQueueConversationId || '',
    officeChatSelectedAgentId,
  );
  const officeChatTimelinePageInfo = officeChatUsesExternalConversation ? officeChatPageInfo : conversationPageInfo;
  const officeChatTimelineLoadingHistory = officeChatUsesExternalConversation ? officeChatLoadingHistory : loadingConversationHistory;
  const officeChatTimelineHistoryError = officeChatUsesExternalConversation ? officeChatHistoryError : conversationHistoryError;
  const officeChatTimelineHistoryTrimmed = officeChatUsesExternalConversation ? officeChatHistoryTrimmed : conversationHistoryTrimmed;
  const loadEarlierOfficeChatTimeline = officeChatUsesExternalConversation ? loadEarlierOfficeChatHistory : loadEarlierConversationHistory;
  const officeChatSuggestionConversation = officeChatUsesExternalConversation ? officeChatConversation : activeConversation;
  const officeChatSuggestions = officeChatSuggestionConversation?.kind === 'company'
    ? []
    : teamComposerSuggestions(officeChatAgents, officeChatSelectedAgentId);
  async function submitOfficeChat(text: string, attachments: MessageAttachment[], options?: MessageSubmitOptions) {
    if (officeChatTarget) {
      await sendOfficeMessageToAgent(officeChatTarget.agentId, text, attachments, officeChatTarget.conversationId, options);
      if (officeChatUsesExternalConversation) {
        setOfficeChatReloadTick((current) => current + 1);
      }
      return;
    }
    await sendMessage(text, attachments, options);
  }
  const officeChatReady = !officeChatUsesExternalConversation || Boolean(officeChatConversation);
  function openWorkspaceFileReference(reference: { path: string; line: number }) {
    if (!officeChatQueueConversationId || !officeChatWorkspacePath) {
      return;
    }
    workspaceFileReferenceRequestIdRef.current += 1;
    setWorkspaceFileReference({
      conversationId: officeChatQueueConversationId,
      path: reference.path,
      line: reference.line,
      requestId: workspaceFileReferenceRequestIdRef.current,
    });
    if (
      page === 'employees'
      && employeePanelMode === 'communication'
      && communicationScope === 'internal'
    ) {
      setCommunicationWorkspaceTab('files');
      return;
    }
    if (officeChatQueueConversationId !== activeId) {
      selectConversation(officeChatQueueConversationId, officeChatSelectedAgentId);
    }
    setPage('chat');
    setSessionView('workspace');
    setTeamHomeTab('files');
  }
  const companyMemberChatPanel = officeChatReady ? (
    <>
      <ChatTimeline
        key={officeChatComposerDraftKey}
        agents={officeChatAgents}
        chairmanAppearance={companySettings?.owner?.appearance || DEFAULT_CHAIRMAN_APPEARANCE}
        conversationId={officeChatQueueConversationId ?? undefined}
        editableMessage={officeChatUsesExternalConversation ? officeChatEditableTurnMessage : editableTurnMessage}
        items={officeChatVisibleItems}
        onEditError={(message) => setError(message)}
        onRewriteTurn={handleRewriteTurn}
        selectedAgentId={officeChatSelectedAgentId}
        scrollToBottomKey={scrollToBottomKey}
        hasMoreBefore={Boolean(officeChatTimelinePageInfo?.hasMoreBefore)}
        loadingBefore={officeChatTimelineLoadingHistory}
        loadBeforeError={officeChatTimelineHistoryError}
        historyTrimmed={officeChatTimelineHistoryTrimmed}
        loadBeforeKey={officeChatTimelinePageInfo?.oldestCursor}
        onLoadBefore={loadEarlierOfficeChatTimeline}
        onOpenWorkspaceFileReference={officeChatQueueConversationId && officeChatWorkspacePath ? openWorkspaceFileReference : undefined}
        onOpenFileChange={(selection) => {
          if (!officeChatQueueConversationId) return;
          setCommunicationFileChangeSelection({
            ...selection,
            conversationId: officeChatQueueConversationId,
          });
        }}
      />
      <Composer
        disabled={false}
        running={officeChatRunning}
        showSlashCommands={officeChatSelectedAgentId !== GROUP_CHAT_ID}
        draftKey={officeChatComposerDraftKey}
        workspacePath={officeChatWorkspacePath}
        toolPermissionMode={toolPermissionMode}
        pendingPermissionCount={officeChatPendingPermissions.length}
        pendingPermissions={officeChatPendingPermissions}
        queuedMessages={officeChatQueuedMessages}
        contextUsage={officeChatComposerContextUsage}
        currentModel={officeChatCurrentModel}
        configuredModel={officeChatEmployee?.modelName || ''}
        reasoningEffort={officeChatEmployee?.reasoningEffort || ''}
        defaultModel={modelSettings?.defaultModel || ''}
        defaultReasoningEffort={modelSettings?.defaultReasoningEffort || ''}
        modelOptions={modelCatalogOptions}
        modelConfigurationDisabled={officeChatRunning || !officeChatEmployee}
        onModelConfigChange={officeChatEmployee ? updateOfficeChatModelConfig : undefined}
        onToolPermissionModeChange={setToolPermissionMode}
        onApprovePermission={approveToolPermission}
        onRejectPermission={rejectToolPermission}
        onSendQueuedNow={sendQueuedMessageNow}
        onRemoveQueuedMessage={removeQueuedComposerMessage}
        onMoveQueuedMessage={moveQueuedComposerMessage}
        speechControl={(
          <OfficeSpeechToggle
            settings={officeSpeechSettings}
            loadSettings={loadOfficeSpeechSettings}
            saveSettings={saveOfficeSpeechSettings}
            onDisabled={stopPushedOfficeSpeech}
            onError={setError}
            variant="toolbar"
            labelText="员工会话播报"
            enabledCopy="自动播放员工会话"
          />
        )}
        suggestions={officeChatSuggestions}
        onCancel={interruptOfficeChatRun}
        onSubmit={submitOfficeChat}
      />
    </>
  ) : (
    <div className="team-empty-state">正在打开对话...</div>
  );

  const settingsPanel = page === 'settings' && (
    <SettingsPanel
      chatFontSize={chatFontSize}
      onChatFontSizeChange={setChatFontSize}
      onClose={() => setPage('chat')}
      initialTab={settingsTab}
      onSaved={(settings) => {
        setSessionReasoningEffort((current) => current || settings.defaultReasoningEffort || '');
        setModelConfigured(hasConfiguredModel(settings));
        setModelSettings(settings);
        listAllModelOptions().then(setModelCatalogOptions).catch(() => undefined);
        loadCompanySettings().then(setCompanySettings).catch(() => undefined);
      }}
      onCompanySaved={setCompanySettings}
      onAgentsSaved={(settings) => {
        setActiveAgentId((current) => conversationAgents.some((agent) => agent.id === current) ? current : conversationAgents[0]?.id || settings.items[0]?.id || '');
      }}
      onTeamsSaved={(settings) => {
        const visibleTeams = settings.items.filter((team) => team.enabled && teamUserVisible(team));
        setTeamOptions(visibleTeams);
        setDefaultTeamTemplateId(visibleTeams.some((team) => team.id === settings.defaultTeamTemplateId) ? settings.defaultTeamTemplateId : visibleTeams[0]?.id || '');
      }}
      onTextToSpeechSaved={setOfficeSpeechSettings}
      workspacePath={defaultConversationWorkspacePath}
    />
  );

  const externalCommunicationPanel = ({ onOpenOwnSecretaryChat }: { onOpenOwnSecretaryChat: () => void }) => (
    <FriendsPanel
      chairmanAppearance={companySettings?.owner?.appearance || DEFAULT_CHAIRMAN_APPEARANCE}
      secretaryAppearance={normalizeAssistantAppearance(companySettings?.assistant?.appearance)}
      secretaryName={assistantName}
      secretaryAvailable={Boolean(assistantGenerated && assistantConversation)}
      decorationTheme={normalizeCompanyDecorationTheme(companySettings?.decorationTheme)}
      unreadByFriend={friendUnreadState.counts}
      onAccountChange={handleFriendAccountChange}
      onActiveFriendChange={handleActiveFriendChange}
      onConversationRead={markFriendConversationRead}
      onOpenOwnSecretaryChat={onOpenOwnSecretaryChat}
      onError={setError}
    />
  );

  const closeEmployeePanel = () => {
    const target = employeePanelReturnTarget;
    setCommunicationEmployeeDetail(null);
    setPage('chat');
    setSessionView('office');
    setEmployeePanelReturnTarget(null);
    if (target?.conversationId) {
      selectConversation(target.conversationId, target.agentId);
    }
  };

  const communicationPendingPermissionByAgent = pendingPermissions.reduce<Record<string, number>>((counts, permission) => {
    const conversationId = permission.request.conversationId || permission.context.conversationId || '';
    const agentId = permission.request.agentId || permission.context.agentId || '';
    if (permission.status === 'pending' && activeConversation?.id === conversationId && agentId) {
      counts[agentId] = (counts[agentId] || 0) + 1;
    }
    return counts;
  }, {});

  const communicationToolPanel = activeConversation && communicationWorkspaceTab !== 'chat'
    ? communicationWorkspaceTab === 'board'
      ? (
        <TeamTaskBoard
          open
          variant="embedded"
          accessScope="auto"
          conversation={activeConversation}
          conversations={conversations}
        />
      )
      : (
        <TeamContextPanel
          conversation={activeConversation}
          items={items}
          runningRunByAgent={runningRunByAgent}
          selectedAgentId={agentSelectValue}
          contextUsage={contextUsage}
          agentContextUsage={agentContextUsage}
          pendingPermissionCount={permissionRecordsForTarget(pendingPermissions, activeConversation.id, GROUP_CHAT_ID).length}
          workspacePath={activeConversation.workspacePath || defaultConversationWorkspacePath}
          decorationTheme={normalizeCompanyDecorationTheme(companySettings?.decorationTheme)}
          activeTab={communicationWorkspaceTab === 'git' ? 'changes' : communicationWorkspaceTab}
          fileReference={workspaceFileReference}
          showHeader={false}
          onCreateEmployee={openCreateEmployee}
          onOpenApprovalCenter={openApprovalCenter}
        />
      )
    : undefined;

  const communicationEmployeeDetailPanel = communicationEmployeeDetail && activeConversation ? (
    <EmployeeManagementPanel
      key={`${communicationEmployeeDetail.agentId}:${communicationEmployeeDetail.tab}`}
      onClose={() => setCommunicationEmployeeDetail(null)}
      onCreateTeam={() => setNewConversationOpen(true)}
      onCreateEmployee={openCreateEmployee}
      initialTab={communicationEmployeeDetail.tab}
      detailOnly
      scopeConversationId={activeConversation.id}
      scopeTitle={appTeamName(activeConversation)}
      decorationTheme={normalizeCompanyDecorationTheme(companySettings?.decorationTheme)}
      communicationConversations={conversations}
      directoryRefreshVersion={employeeDirectoryRefreshVersion}
      selectedConversationId={activeConversation.id}
      selectedAgentId={communicationEmployeeDetail.agentId}
      messageNoticeSummary={messageNoticeSummary}
      onEmployeeUpdated={handleEmployeeUpdated}
    />
  ) : undefined;

  const employeeManagementPanel = page === 'employees' && (
    employeePanelMode === 'communication' ? (
      <CompanyCommunicationWorkspace
        conversations={conversations}
        archivedConversations={archivedConversations}
        activeConversation={activeConversation}
        selectedAgentId={agentSelectValue}
        activeTab={communicationWorkspaceTab}
        communicationScope={communicationScope}
        messageNoticeSummary={messageNoticeSummary}
        externalUnreadCount={totalFriendUnread(friendUnreadState.counts)}
        runningRunByAgent={runningRunByAgent}
        pendingPermissionByAgent={communicationPendingPermissionByAgent}
        decorationTheme={normalizeCompanyDecorationTheme(companySettings?.decorationTheme)}
        chatPanel={companyMemberChatPanel}
        teamToolPanel={communicationToolPanel}
        externalPanel={externalCommunicationPanel({
          onOpenOwnSecretaryChat: () => {
            const assistantAgent = assistantConversation?.participants.find((participant) => participant.role === 'executive_assistant')
              || assistantConversation?.participants[0];
            if (!assistantConversation || !assistantAgent) return;
            setCommunicationScope('internal');
            selectCompanyMemberChat(assistantConversation.id, assistantAgent.id);
          },
        })}
        employeeDetailPanel={communicationEmployeeDetailPanel}
        fileChangeSelection={communicationFileChangeSelection}
        onClose={closeEmployeePanel}
        onCreateTeam={() => setNewConversationOpen(true)}
        onActiveTabChange={setCommunicationWorkspaceTab}
        onCommunicationScopeChange={setCommunicationScope}
        onSelectConversationTarget={selectCompanyMemberChat}
        onCreateEmployee={openCreateEmployee}
        onOpenEmployeeDetail={(agentId, tab) => setCommunicationEmployeeDetail({ agentId, tab })}
        onRenameTeam={renameConversationById}
        onReorderConversations={reorderConversationSidebar}
        onArchiveTeam={(conversationId) => setArchiveTeamConfirmationId(conversationId)}
        onRestoreTeam={restoreConversationById}
        restoringTeamId={restoringTeamId}
        onDeleteTeam={(conversationId) => {
          setDeleteTeamConfirmationId(conversationId);
        }}
        onTeamOperationError={(caught) => setError(errorMessage(caught))}
      />
    ) : (
      <EmployeeManagementPanel
        onClose={closeEmployeePanel}
        onCreateTeam={() => setNewConversationOpen(true)}
        initialTab={employeePanelInitialTab}
        decorationTheme={normalizeCompanyDecorationTheme(companySettings?.decorationTheme)}
        communicationConversations={conversations}
        directoryRefreshVersion={employeeDirectoryRefreshVersion}
        selectedConversationId={activeId || ''}
        selectedAgentId={agentSelectValue}
        messageNoticeSummary={messageNoticeSummary}
        onEmployeeUpdated={handleEmployeeUpdated}
        onSelectEmployeeChat={(employee) => selectCompanyMemberChat(employee.conversationId, employee.participantId || employee.id)}
        onSelectGroupChat={(conversationId) => selectCompanyMemberChat(conversationId, GROUP_CHAT_ID)}
        onClearMessageNotices={() => clearUnreadMessageNotices().catch(() => undefined)}
      />
    )
  );

  const ownerSetupPanel = showOwnerSetup && (
    <section className="assistant-activation-panel owner-setup-panel" aria-label="董事长身份确认">
      <form
        className="assistant-activation-card owner-setup-card"
        onSubmit={(event) => {
          event.preventDefault();
          saveOwnerProfile();
        }}
      >
        <div className="assistant-activation-main owner-setup-main">
          <strong>创建公司身份</strong>
          <p>公司名称、董事长身份和秘书形象保存后会进入董事长办公室。</p>
          <div className="owner-setup-fields">
            <label>
              <span>公司名称</span>
              <input
                value={companyDraftName}
                onChange={(event) => setCompanyDraftName(event.target.value)}
                maxLength={36}
                placeholder="例如：星河软件"
                autoComplete="organization"
              />
            </label>
            <label>
              <span>董事长称呼</span>
              <input
                value={ownerDraftName}
                onChange={(event) => setOwnerDraftName(event.target.value)}
                maxLength={24}
                placeholder="例如：陆总"
                autoComplete="off"
              />
            </label>
          </div>
          <div className="owner-appearance-group">
            <span>董事长形象</span>
            <div className="owner-appearance-picker" aria-label="选择董事长形象">
              {OWNER_APPEARANCE_OPTIONS.map((option) => {
                const selected = ownerDraftAppearance === option.value;
                return (
                  <button
                    aria-pressed={selected}
                    className={`owner-appearance-option${selected ? ' active' : ''}`}
                    key={option.value}
                    onClick={() => setOwnerDraftAppearance(option.value)}
                    type="button"
                  >
                    <span className="owner-appearance-preview">
                      <img alt="" src={option.src} />
                    </span>
                    <strong>{option.label}</strong>
                  </button>
                );
              })}
            </div>
          </div>
          <div className="owner-appearance-group">
            <span>秘书形象</span>
            <div className="owner-appearance-picker assistant-appearance-picker" aria-label="选择秘书形象">
              {ASSISTANT_APPEARANCE_OPTIONS.map((option) => {
                const selected = assistantDraftAppearance === option.value;
                return (
                  <button
                    aria-pressed={selected}
                    className={`owner-appearance-option${selected ? ' active' : ''}`}
                    key={option.value}
                    onClick={() => setAssistantDraftAppearance(option.value)}
                    type="button"
                  >
                    <span className="owner-appearance-preview">
                      <img alt="" src={option.src} />
                    </span>
                    <strong>{option.label}</strong>
                  </button>
                );
              })}
            </div>
          </div>
        </div>
        <div className="assistant-activation-actions">
          <button type="submit" disabled={ownerSaving}>
            {ownerSaving ? '保存中...' : '创建公司'}
          </button>
        </div>
      </form>
    </section>
  );

  const officeWorkspaceDialog = officeWorkspaceDialogOpen && showAssistantActivation && (
    <div className="modal-backdrop office-workspace-backdrop" role="presentation">
      <section className="office-workspace-dialog" role="dialog" aria-modal="true" aria-labelledby="office-workspace-title">
        <div className="dialog-header">
          <h2 id="office-workspace-title">设置董事长办公室路径</h2>
        </div>
        <div className="dialog-body office-workspace-dialog-body">
          <strong>助理将在这里进行工作</strong>
          <p>请选择一个项目或公司工作区目录。之后董事长助理读取项目说明、调用工具和执行命令时，会以这个目录作为办公室工作路径。</p>
          <label>
            <span>工作路径</span>
            <div className="office-workspace-input">
              <input
                value={officeWorkspacePath}
                onChange={(event) => setOfficeWorkspacePath(event.target.value)}
                placeholder="/Users/xxx/projects/company-office"
                autoComplete="off"
              />
              <button
                className="secondary-button"
                type="button"
                onClick={async () => {
                  const path = await pickWorkspaceDirectory(officeWorkspacePath || defaultConversationWorkspacePath || undefined);
                  if (path) setOfficeWorkspacePath(path);
                }}
              >
                选择
              </button>
            </div>
          </label>
        </div>
        <div className="dialog-actions">
          <button
            className="secondary-button"
            type="button"
            onClick={() => setOfficeWorkspacePath(defaultConversationWorkspacePath || defaultWorkspacePath)}
          >
            使用默认
          </button>
          <button
            className="primary-button"
            type="button"
            onClick={() => {
              if (!officeWorkspacePath.trim()) {
                setError('请先选择董事长办公室的工作路径。');
                return;
              }
              setOfficeWorkspaceConfirmed(true);
              setOfficeWorkspaceDialogOpen(false);
            }}
          >
            确认路径
          </button>
        </div>
      </section>
    </div>
  );

  const musicScene = backgroundMusicScene({
    showOwnerSetup,
    page,
    sessionView,
    officeConversationKind: officeConversation?.kind,
    teamHomeTab,
  });
  const showFloatingContextCompression = compressing && sessionView === 'workspace';

  const appOverlays = (
    <>
      <InterfaceSoundEffects />
      <OfficeSpeechToggle
        settings={officeSpeechSettings}
        loadSettings={loadOfficeSpeechSettings}
        saveSettings={saveOfficeSpeechSettings}
        onDisabled={stopPushedOfficeSpeech}
        onError={setError}
      />
      <BackgroundMusic scene={musicScene} />
      <ApprovalCenter
        open={approvalCenterOpen}
        pendingCount={permissionPendingCount}
        pending={pendingPermissions}
        handled={handledPermissions}
        loading={permissionsLoading}
        onClose={() => setApprovalCenterOpen(false)}
        onRefresh={async () => {
          try {
            await refreshApprovalCenter();
          } catch {
            setError('审批记录读取失败，请稍后重试。');
          }
        }}
        onApprove={approveToolPermission}
        onReject={rejectToolPermission}
      />
      <NewConversationDialog
        open={newConversationOpen}
        workspaceOptions={conversationWorkspaceOptions}
        defaultWorkspacePath={defaultConversationWorkspacePath}
        suggestedTeamName={nextDefaultTeamName(conversations)}
        teams={teamOptions}
        defaultTeamTemplateId={defaultTeamTemplateId}
        onCancel={() => setNewConversationOpen(false)}
        onCreate={(workspacePath, creationMode, teamTemplateId, title) => startConversation(workspacePath, creationMode, teamTemplateId, title).catch((caught) => setError(errorMessage(caught)))}
        onPickDirectory={pickWorkspaceDirectory}
      />
      <CreateEmployeeDialog
        open={createEmployeeOpen}
        conversation={activeConversation?.kind === 'company' ? null : activeConversation}
        onCancel={() => setCreateEmployeeOpen(false)}
        onCreated={handleEmployeeCreated}
      />
      {page === 'chat' && sessionView === 'office' && isEmptyTeamConversation(activeConversation) && !newConversationOpen && !createEmployeeOpen && (
        <TeamEmployeeEmptyState onCreateEmployee={openCreateEmployee} />
      )}
      <OnboardingModelDialog
        open={modelSetupDialogOpen}
        onCancel={() => setModelSetupDialogOpen(false)}
        onSaved={(settings) => {
          setSessionReasoningEffort((current) => current || settings.defaultReasoningEffort || '');
          setModelConfigured(hasConfiguredModel(settings));
          setModelSettings(settings);
          listAllModelOptions().then(setModelCatalogOptions).catch(() => undefined);
          setModelSetupDialogOpen(false);
          loadCompanySettings().then(setCompanySettings).catch(() => undefined);
        }}
      />
      {showAssistantActivation && (
        <section className="assistant-activation-panel" aria-label="董事长助理激活">
          <div className="assistant-activation-card">
            <div className="assistant-activation-main">
              <strong>{modelConfigured ? '激活董事长助理' : '先配置默认模型'}</strong>
              <p>
                {modelConfigured
                  ? '默认模型会生成一位随机性格的董事长助理，并创建董事长办公室会话。'
                  : '董事长助理需要在默认模型可用后生成。'}
              </p>
              {officeWorkspaceConfirmed && officeWorkspacePath.trim() && <span>办公室路径：{officeWorkspacePath.trim()}</span>}
              {assistantGenerated && <span>{assistantName}：{assistantSummary}</span>}
            </div>
            <div className="assistant-activation-actions">
              {!modelConfigured ? (
                <button type="button" onClick={() => setModelSetupDialogOpen(true)}>配置模型</button>
              ) : (
                <button type="button" onClick={officeWorkspaceConfirmed ? activateAssistant : () => setOfficeWorkspaceDialogOpen(true)} disabled={assistantGenerating}>
                  {assistantGenerating ? '生成中...' : '生成助理'}
                </button>
              )}
            </div>
          </div>
        </section>
      )}
      {showFirstTeamCreation && (
        <section className="assistant-activation-panel first-team-panel" aria-label="创建第一个团队">
          <div className="assistant-activation-card">
            <div className="assistant-activation-main">
              <strong>创建第一个团队</strong>
              <p>董事长办公室已经就绪。现在创建第一个团队，每个团队将专门负责一个项目。</p>
            </div>
            <div className="assistant-activation-actions">
              <button type="button" onClick={() => setNewConversationOpen(true)}>创建团队</button>
              <button
                className="first-team-defer-button"
                type="button"
                onClick={() => {
                  localStorage.setItem(FIRST_TEAM_CREATION_DEFERRED_KEY, 'true');
                  setFirstTeamCreationDeferred(true);
                }}
              >
                稍后创建
              </button>
            </div>
          </div>
        </section>
      )}
      {officeWorkspaceDialog}
      {archiveTeamConfirmation && (
        <div
          className="modal-backdrop team-delete-backdrop"
          role="presentation"
          onMouseDown={(event) => {
            if (event.target === event.currentTarget && !archivingTeamId) {
              setArchiveTeamConfirmationId(null);
            }
          }}
        >
          <section className="team-delete-dialog team-archive-dialog" role="alertdialog" aria-modal="true" aria-labelledby="team-archive-title">
            <div className="dialog-header">
              <h2 id="team-archive-title">归档团队</h2>
              <button
                className="dialog-close"
                type="button"
                onClick={() => setArchiveTeamConfirmationId(null)}
                aria-label="关闭"
                disabled={Boolean(archivingTeamId)}
              >
                ×
              </button>
            </div>
            <div className="dialog-body team-delete-dialog-body">
              <strong>归档“{appTeamName(archiveTeamConfirmation)}”？</strong>
              <p>团队会从办公室和普通团队列表中隐藏，聊天记录、看板、文件及成员资料都会保留，可在归档箱恢复。</p>
            </div>
            <div className="dialog-actions">
              <button
                className="secondary-button"
                type="button"
                onClick={() => setArchiveTeamConfirmationId(null)}
                disabled={Boolean(archivingTeamId)}
              >
                取消
              </button>
              <button
                className="primary-button"
                type="button"
                onClick={() => archiveConversationById(archiveTeamConfirmation.id).catch((caught) => setError(errorMessage(caught)))}
                disabled={Boolean(archivingTeamId)}
              >
                {archivingTeamId ? '归档中…' : '确认归档'}
              </button>
            </div>
          </section>
        </div>
      )}
      {deleteTeamConfirmation && (
        <div
          className="modal-backdrop team-delete-backdrop"
          role="presentation"
          onMouseDown={(event) => {
            if (event.target === event.currentTarget && !deletingTeamId) {
              setDeleteTeamConfirmationId(null);
            }
          }}
        >
          <section className="team-delete-dialog" role="alertdialog" aria-modal="true" aria-labelledby="team-delete-title">
            <div className="dialog-header">
              <h2 id="team-delete-title">解散团队</h2>
              <button
                className="dialog-close"
                type="button"
                onClick={() => setDeleteTeamConfirmationId(null)}
                aria-label="关闭"
                disabled={Boolean(deletingTeamId)}
              >
                ×
              </button>
            </div>
            <div className="dialog-body team-delete-dialog-body">
              <strong>确定解散这个团队吗？</strong>
              <p>“{appTeamName(deleteTeamConfirmation)}”会从团队列表中移除，相关聊天记录也会删除。</p>
            </div>
            <div className="dialog-actions">
              <button
                className="secondary-button"
                type="button"
                onClick={() => setDeleteTeamConfirmationId(null)}
                disabled={Boolean(deletingTeamId)}
              >
                取消
              </button>
              <button
                className="danger-button"
                type="button"
                onClick={() => deleteConversationById(deleteTeamConfirmation.id).catch((caught) => setError(errorMessage(caught)))}
                disabled={Boolean(deletingTeamId)}
              >
                {deletingTeamId ? '解散中...' : '解散团队'}
              </button>
            </div>
          </section>
        </div>
      )}
      {error && (
        <div
          className="modal-backdrop team-error-backdrop"
          role="presentation"
          onMouseDown={(event) => {
            if (event.target === event.currentTarget) {
              setError(null);
            }
          }}
        >
          <section className="team-error-dialog" role="alertdialog" aria-modal="true" aria-labelledby="team-error-title">
            <div className="dialog-header">
              <h2 id="team-error-title">操作失败</h2>
              <button className="dialog-close" type="button" onClick={() => setError(null)} aria-label="关闭">
                ×
              </button>
            </div>
            <div className="dialog-body team-error-dialog-body">
              <p>{error}</p>
            </div>
            <div className="dialog-actions">
              <button className="team-error-confirm-button" type="button" onClick={() => setError(null)}>知道了</button>
            </div>
          </section>
        </div>
      )}
      {showFloatingContextCompression && <div className="team-floating-compact"><span /> 正在压缩上下文</div>}
      {escapeStopHintVisible && (
        <div className="escape-stop-hint" role="status" aria-live="polite">
          再按一次 <kbd>Esc</kbd> 停止当前会话
        </div>
      )}
      {settingsPanel}
      {employeeManagementPanel}
    </>
  );

  if (showOwnerSetup) {
    return (
      <main className="owner-setup-screen">
        {ownerSetupPanel}
        {appOverlays}
      </main>
    );
  }

  if (sessionView === 'office') {
    return (
      <>
        <PixelOfficeScene
          conversation={officeConversation}
          conversations={conversations}
          activeConversationId={activeId}
          items={items}
          agentItemsById={officeAgentItemsById}
          agentRunningRunById={officeAgentRunningRunById}
          runningRunByAgent={runningRunByAgent}
          selectedAgentId={agentSelectValue}
          messageNoticeSummary={messageNoticeSummary}
          contextUsage={contextUsage}
          agentContextUsage={agentContextUsage}
          companyName={companySettings?.name}
          ownerProfile={companySettings?.owner}
          decorationTheme={normalizeCompanyDecorationTheme(companySettings?.decorationTheme)}
          chairmanOfficeStyle={normalizeOfficeBackgroundStyle(companySettings?.chairmanOfficeStyle)}
          projectOfficeStyle={normalizeOfficeBackgroundStyle(companySettings?.projectOfficeStyle)}
          officeSpeechState={officeSpeechState}
          officeSpeechNotice={officeSpeechNotice}
          voiceInputMode={officeSpeechSettings?.voiceInputMode || 'manual'}
          chairmanTodos={chairmanTodos}
          chairmanTodosLoading={chairmanTodosLoading}
          reminderTasks={reminderTasks}
          reminderTasksLoading={reminderTasksLoading}
          chatPanel={companyMemberChatPanel}
          externalCommunicationUnreadCount={totalFriendUnread(friendUnreadState.counts)}
          permissionPendingCount={permissionPendingCount}
          interactionDisabled={page !== 'chat'}
          onSelectAgent={selectOfficeAgent}
          onCreateConversation={() => setNewConversationOpen(true)}
          onSelectConversation={selectConversation}
          onOpenCompanyChat={openCompanyMembersChat}
          onDeleteConversation={(conversationId) => {
            setDeleteTeamConfirmationId(conversationId);
          }}
          onOpenConsoleTab={openConsoleTab}
          onOpenCompanyManagement={() => openSettings('companyInfo')}
          onOpenApprovalCenter={openApprovalCenter}
          onCreateChairmanTodo={addChairmanTodo}
          onUpdateChairmanTodo={saveChairmanTodo}
          onArchiveChairmanTodo={removeChairmanTodo}
          onPauseReminder={pauseReminder}
          onResumeReminder={resumeReminder}
          onCancelReminder={cancelReminder}
          onArchiveReminder={archiveReminder}
          onCreateReminder={addReminder}
          onRefreshReminders={refreshReminderTasks}
          onSubmitToAgent={sendOfficeMessageToAgent}
        />
        {appOverlays}
      </>
    );
  }

  return (
    <>
      <TeamHome
        conversation={activeConversation}
        items={items}
        runningRunByAgent={runningRunByAgent}
        selectedAgentId={agentSelectValue}
        contextUsage={contextUsage}
        agentContextUsage={agentContextUsage}
        pendingPermissionCount={permissionPendingCount}
        workspacePath={defaultConversationWorkspacePath}
        activeTab={teamHomeTab}
        decorationTheme={normalizeCompanyDecorationTheme(companySettings?.decorationTheme)}
        onActiveTabChange={setTeamHomeTab}
        fileReference={workspaceFileReference}
        onEnterOffice={() => setSessionView('office')}
        onCreateEmployee={openCreateEmployee}
        onOpenApprovalCenter={openApprovalCenter}
      />
      {appOverlays}
    </>
  );
}

export default App;
