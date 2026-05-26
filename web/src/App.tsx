import { useEffect, useMemo, useRef, useState, type CSSProperties, type PointerEvent as ReactPointerEvent } from 'react';
import {
  cancelRun,
  createConversation,
  createMessage,
  createPendingInput,
  createSelfReviewRun,
  deleteConversation,
  approvePermission,
  listConversations,
  loadAgentSettings,
  loadModelSettings,
  loadTeamSettings,
  listPermissions,
  listWorkspaceOptions,
  loadConversation,
  openConversationEvents,
  pickWorkspaceDirectory,
  rejectPermission,
  renameConversation,
} from './api/client';
import { ChatTimeline } from './components/ChatTimeline';
import { Composer, type ContextUsage } from './components/Composer';
import { ConversationList } from './components/ConversationList';
import { NewConversationDialog } from './components/NewConversationDialog';
import { PixelOfficeScene } from './components/PixelOfficeScene';
import { SettingsPanel } from './components/SettingsPanel';
import type { AgentEvent, Conversation, ConversationAgent, ImageAttachment, Message, PendingPermission, RunSnapshot, TeamConfig, TimelineItem, TokenUsagePayload, ToolPermissionMode, WorkspaceOption } from './types/events';
import packageInfo from '../package.json';

const SIDEBAR_WIDTH_KEY = 'nocode-sidebar-width';
const SIDEBAR_COLLAPSED_KEY = 'nocode-sidebar-collapsed';
const TOOL_PERMISSION_MODE_KEY = 'nocode-tool-permission-mode';
const CONTEXT_USAGE_CACHE_PREFIX = 'nocode-context-usage:';
const AGENT_CONTEXT_USAGE_CACHE_PREFIX = 'nocode-agent-context-usage:';
const SIDEBAR_MIN_WIDTH = 240;
const SIDEBAR_DEFAULT_WIDTH = 320;
const SIDEBAR_MAX_WIDTH = 520;

function readInitialChatFontSize() {
  const stored = Number(localStorage.getItem('nocode-chat-font-size'));
  return Number.isFinite(stored) ? Math.min(Math.max(stored, 13), 20) : 16;
}

function readInitialSidebarWidth() {
  const stored = Number(localStorage.getItem(SIDEBAR_WIDTH_KEY));
  return Number.isFinite(stored) ? Math.min(Math.max(stored, SIDEBAR_MIN_WIDTH), SIDEBAR_MAX_WIDTH) : SIDEBAR_DEFAULT_WIDTH;
}

function readInitialSidebarCollapsed() {
  return localStorage.getItem(SIDEBAR_COLLAPSED_KEY) === 'true';
}

function readInitialToolPermissionMode(): ToolPermissionMode {
  return localStorage.getItem(TOOL_PERMISSION_MODE_KEY) === 'full_access' ? 'full_access' : 'default';
}

function normalizeContextUsage(payload: unknown): ContextUsage | null {
  const raw = payload && typeof payload === 'object' && 'payload' in payload
    ? (payload as { payload?: unknown }).payload
    : payload;
  if (!raw || typeof raw !== 'object') {
    return null;
  }
  const value = raw as Partial<TokenUsagePayload>;
  return {
    input: Number(value.input_tokens) || 0,
    output: Number(value.output_tokens) || 0,
    cacheRead: Number(value.cache_read_input_tokens) || 0,
    contextWindow: Number(value.context_window) || 0,
    tokensLeft: Number(value.tokens_left) || 0,
    tokensLeftPercent: Number(value.tokens_left_percent) || 0,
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
  localStorage.setItem(contextUsageCacheKey(conversationId), JSON.stringify(usage));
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
  localStorage.setItem(agentContextUsageCacheKey(conversationId, agentId), JSON.stringify(usage));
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

function selectConversationAgent(agents: ConversationAgent[], preferredId: string) {
  if (agents.some((agent) => agent.id === preferredId)) {
    return preferredId;
  }
  return agents[0]?.id || preferredId;
}

const SYSTEM_MESSAGE_PREFIX = '<system message>';
const AGENT_MESSAGE_NOTICE_TYPE = 'agent_message_notice';

function isAgentMessageNotice(content: string) {
  try {
    const parsed = JSON.parse(content);
    return Boolean(parsed && typeof parsed === 'object' && (parsed as { type?: unknown }).type === AGENT_MESSAGE_NOTICE_TYPE);
  } catch {
    return false;
  }
}

function normalizeMessageForTimeline(role: Message['role'], content: string) {
  const trimmed = content.trimStart();
  if (role === 'user' && isAgentMessageNotice(trimmed)) {
    return null;
  }
  if (role === 'system') {
    return { role: 'system' as const, content };
  }
  if (role === 'user' && trimmed.startsWith(SYSTEM_MESSAGE_PREFIX)) {
    return {
      role: 'system' as const,
      content: trimmed.slice(SYSTEM_MESSAGE_PREFIX.length).trimStart(),
    };
  }
  return { role, content };
}

function messageToItem(message: Message): TimelineItem | null {
  const normalized = normalizeMessageForTimeline(message.role, message.content);
  if (!normalized) {
    return null;
  }
  const thinkingContent = message.role === 'assistant' ? message.reasoningContent || undefined : undefined;
  return {
    id: message.id,
    kind: 'message',
    role: normalized.role,
    content: normalized.content,
    attachments: message.attachments,
    agentId: message.agentId,
    thinkingContent,
  };
}

function appendMessageItem(items: TimelineItem[], message: Message) {
  const item = messageToItem(message);
  return item ? [...items, item] : items;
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
      (item.id === baseId || item.id.startsWith(`${baseId}-`))
    ) {
      return item.id;
    }
    if (item.kind === 'message' && item.role === 'user') {
      return null;
    }
    if (item.kind === 'tool' || item.kind === 'file' || item.kind === 'status') {
      return null;
    }
  }
  return null;
}

function assistantTargetMessageId(items: TimelineItem[], runId: string) {
  return reusableAssistantMessageId(items, runId) ?? nextAssistantMessageId(items, runId);
}

function selfReviewItemId(runId: string) {
  return `self-review-${runId}`;
}

function appendSelfReviewText(items: TimelineItem[], runId: string, text: string, agentId?: string): TimelineItem[] {
  const id = selfReviewItemId(runId);
  if (!items.some((item) => item.id === id && item.kind === 'self-review')) {
    return [...items, { id, kind: 'self-review', content: text, status: 'running', agentId }];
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
    return [...items, { id, kind: 'self-review', content: text, status: 'completed', path, agentId }];
  }
  return items.map((item) =>
    item.id === id && item.kind === 'self-review'
      ? { ...item, content: text || item.content, status: 'completed', path: path || item.path }
      : item,
  );
}

function appendThinkingToAssistant(items: TimelineItem[], targetId: string, text: string, agentId?: string): string {
  const existing = items.find((item) => item.id === targetId && item.kind === 'message');
  if (existing && existing.kind === 'message') {
    existing.thinkingContent = `${existing.thinkingContent || ''}${text}`;
    if (existing.showingThinking || !existing.content) {
      existing.content = existing.thinkingContent;
      existing.showingThinking = true;
    }
  } else {
    items.push({ id: targetId, kind: 'message', role: 'assistant', content: text, thinkingContent: text, showingThinking: true, agentId });
  }
  return targetId;
}

function findToolItemIndex(items: TimelineItem[], toolCallId: string | undefined, name?: string, runId?: string) {
  const matchesScope = (candidate: TimelineItem) => {
    return candidate.kind === 'tool' && (!runId || !candidate.runId || candidate.runId === runId);
  };

  if (toolCallId) {
    const directIndex = items.findIndex(
      (candidate) => candidate.kind === 'tool' && candidate.toolCallId === toolCallId && matchesScope(candidate),
    );
    if (directIndex >= 0) {
      return directIndex;
    }
  }

  for (let index = items.length - 1; index >= 0; index -= 1) {
    const candidate = items[index];
    if (candidate.kind === 'tool' && candidate.status === 'running' && (!name || candidate.name === name) && matchesScope(candidate)) {
      return index;
    }
  }
  return -1;
}

function settleRunningToolsForRun(items: TimelineItem[], runId: string, status: 'completed' | 'failed' | 'cancelled', resultSummary: string) {
  return items.map((item) =>
    item.kind === 'tool' && item.status === 'running' && item.runId === runId
      ? { ...item, status, resultSummary: item.resultSummary || resultSummary }
      : item,
  );
}

function settleSelfReviewForRun(items: TimelineItem[], runId: string, status: 'interrupted' | 'failed'): TimelineItem[] {
  const targetId = selfReviewItemId(runId);
  return items.map((item) =>
    item.id === targetId && item.kind === 'self-review' && item.status === 'running'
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
  'tool.completed',
  'tool.cancelled',
  'file.changed',
  'agent.message_delivered',
  'runtime.auto_compact_start',
  'runtime.auto_compact_done',
  'runtime.auto_compact_failed',
  'runtime.token_usage',
  'run.retrying',
  'self_review.started',
  'self_review.delta',
  'self_review.completed',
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

function replayConversation(
  messages: Message[],
  runs: RunSnapshot[],
): { items: TimelineItem[]; contextUsage: ContextUsage | null; agentContextUsage: Record<string, ContextUsage> } {
  const items: TimelineItem[] = [];
  const runsById = new Map(runs.map((run) => [run.id, run]));
  const runsByUserMessage = new Map<string, RunSnapshot[]>();
  const assistantMessagesByRun = new Map<string, Message[]>();
  const replayedMessageIds = new Set<string>();
  const unattachedRuns: RunSnapshot[] = [];
  for (const message of messages) {
    if (message.role !== 'assistant' || !message.runId) {
      continue;
    }
    const runMessages = assistantMessagesByRun.get(message.runId) ?? [];
    runMessages.push(message);
    assistantMessagesByRun.set(message.runId, runMessages);
  }
  for (const run of runs) {
    if (!run.userMessageId) {
      unattachedRuns.push(run);
      continue;
    }
    const userRuns = runsByUserMessage.get(run.userMessageId) ?? [];
    userRuns.push(run);
    runsByUserMessage.set(run.userMessageId, userRuns);
  }
  unattachedRuns.sort((left, right) => timeValue(left.createdAt) - timeValue(right.createdAt));
  let unattachedRunIndex = 0;
  let assistantId: string | null = null;

  let replayContextUsage: ContextUsage | null = null;
  const replayAgentContextUsage: Record<string, ContextUsage> = {};

  function resetMessageCursors() {
    assistantId = null;
  }

  function apply(event: AgentEvent, agentId?: string) {
    if (event.type === 'run.started') {
      resetMessageCursors();
      return;
    }
    if (event.type === 'assistant.delta') {
      const targetId = assistantId ?? assistantTargetMessageId(items, event.runId);
      assistantId = targetId;
      const existing = items.find((item) => item.id === targetId && item.kind === 'message');
      if (existing && existing.kind === 'message') {
        existing.content = (existing.showingThinking ? '' : existing.content) + event.text;
        existing.showingThinking = false;
      } else {
        items.push({ id: targetId, kind: 'message', role: 'assistant', content: event.text, agentId });
      }
      return;
    }
    if (event.type === 'assistant.thinking') {
      const targetId = assistantId ?? assistantTargetMessageId(items, event.runId);
      assistantId = appendThinkingToAssistant(items, targetId, event.text, agentId);
      return;
    }
    if (event.type === 'tool.started') {
      assistantId = null;
      const toolCallId = event.toolCallId || `${event.runId}-${items.length}`;
      items.push({ id: toolCallId, kind: 'tool', runId: event.runId, toolCallId, name: event.name, status: 'running', arguments: event.arguments, agentId });
      return;
    }
    if (event.type === 'tool.completed' || event.type === 'tool.cancelled') {
      assistantId = null;
      const item = items[findToolItemIndex(items, event.toolCallId, event.name, event.runId)];
      if (item && item.kind === 'tool') {
        item.status = event.type === 'tool.cancelled' ? 'cancelled' : toolStatusFromResult(event.resultSummary, 'isError' in event && event.isError);
        item.resultSummary = event.resultSummary;
      }
      return;
    }
    if (event.type === 'file.changed') {
      assistantId = null;
      items.push({ id: `${event.toolCallId}-file`, kind: 'file', path: event.path, summary: event.summary, diff: event.diff, agentId });
      return;
    }
    if (event.type === 'agent.message_delivered') {
      assistantId = null;
      items.push({ id: `${event.runId}-${event.messageId}`, kind: 'status', text: `${event.fromAgentName} 已向 ${event.toAgentName} 发送消息`, tone: 'delivery', agentId });
      return;
    }
    if (event.type === 'run.failed') {
      resetMessageCursors();
      const next = settleSelfReviewForRun(settleRunningToolsForRun(items, event.runId, 'failed', event.error), event.runId, 'failed');
      items.splice(0, items.length, ...next);
      items.push({ id: `${event.runId}-failed`, kind: 'status', text: event.error, tone: 'error', agentId });
      return;
    }
    if (event.type === 'run.cancelled') {
      resetMessageCursors();
      const next = settleSelfReviewForRun(settleRunningToolsForRun(items, event.runId, 'cancelled', '已中断'), event.runId, 'interrupted');
      items.splice(0, items.length, ...next);
      return;
    }
    if (event.type === 'run.completed') {
      resetMessageCursors();
      const next = settleRunningToolsForRun(items, event.runId, 'completed', '运行已结束');
      items.splice(0, items.length, ...next);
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
        items.push({ id: selfReviewItemId(event.runId), kind: 'self-review', content: '', status: 'running', agentId });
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
  }

  function applyUnattachedRunsBefore(timestamp: string) {
    const before = timeValue(timestamp);
    while (unattachedRunIndex < unattachedRuns.length && timeValue(unattachedRuns[unattachedRunIndex].createdAt) <= before) {
      const run = unattachedRuns[unattachedRunIndex];
      resetMessageCursors();
      replayRun(run);
      unattachedRunIndex += 1;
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
    const item = messageToItem(message);
    if (item) {
      items.push(item);
      replayedMessageIds.add(message.id);
      resetMessageCursors();
    }
  }

  function replayRun(run: RunSnapshot) {
    const runMessages = assistantMessagesByRun.get(run.id) ?? [];
    const entries = [
      ...run.events.map((event, index) => ({ kind: 'event' as const, event, index, createdAt: event.createdAt })),
      ...runMessages.map((message, index) => ({ kind: 'message' as const, message, index, createdAt: message.createdAt })),
    ];
    entries.sort((left, right) => {
      const delta = timeValue(left.createdAt) - timeValue(right.createdAt);
      if (delta !== 0) {
        return delta;
      }
      if (left.kind === right.kind) {
        return left.index - right.index;
      }
      return left.kind === 'message' ? -1 : 1;
    });
    for (const entry of entries) {
      if (entry.kind === 'event') {
        apply(entry.event, run.agentId);
      } else {
        replaySavedAssistantMessage(entry.message);
      }
    }
  }

  for (const message of messages) {
    applyUnattachedRunsBefore(message.createdAt);
    if (message.role === 'user' || message.role === 'system') {
      resetMessageCursors();
      const item = messageToItem(message);
      if (item) {
        items.push(item);
      }
      const messageRuns = runsByUserMessage.get(message.id) ?? [];
      for (const run of messageRuns) {
        resetMessageCursors();
        replayRun(run);
      }
      continue;
    }
    if (message.role === 'assistant') {
      if (!replayedMessageIds.has(message.id) && shouldReplaySavedAssistantMessage(message)) {
        replaySavedAssistantMessage(message);
      }
    } else if (!message.runId || !runsById.has(message.runId)) {
      const item = messageToItem(message);
      if (item) {
        items.push(item);
      }
    }
  }
  for (const run of unattachedRuns.slice(unattachedRunIndex)) {
    resetMessageCursors();
    replayRun(run);
  }
  return { items, contextUsage: replayContextUsage, agentContextUsage: replayAgentContextUsage };
}

function conversationEventCount(runs: RunSnapshot[]) {
  return runs.reduce((total, run) => total + run.events.length, 0);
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

function App() {
  const [conversations, setConversations] = useState<Conversation[]>([]);
  const [workspaceOptions, setWorkspaceOptions] = useState<WorkspaceOption[]>([]);
  const [defaultWorkspacePath, setDefaultWorkspacePath] = useState('');
  const [activeId, setActiveId] = useState<string | null>(() => localStorage.getItem('activeConversationId'));
  const [items, setItems] = useState<TimelineItem[]>([]);
  const [runningRunByAgent, setRunningRunByAgent] = useState<Record<string, string>>({});
  const [cancellingRunIds, setCancellingRunIds] = useState<Record<string, boolean>>({});
  const [error, setError] = useState<string | null>(null);
  const [page, setPage] = useState<'chat' | 'settings'>('chat');
  const [sessionView, setSessionView] = useState<'chat' | 'office'>('chat');
  const [chatFontSize, setChatFontSize] = useState(() => readInitialChatFontSize());
  const [sidebarWidth, setSidebarWidth] = useState(() => readInitialSidebarWidth());
  const [sidebarCollapsed, setSidebarCollapsed] = useState(() => readInitialSidebarCollapsed());
  const [sessionReasoningEffort, setSessionReasoningEffort] = useState('');
  const [toolPermissionMode, setToolPermissionMode] = useState<ToolPermissionMode>(() => readInitialToolPermissionMode());
  const [pendingPermissions, setPendingPermissions] = useState<PendingPermission[]>([]);
  const [newConversationOpen, setNewConversationOpen] = useState(false);
  const [defaultTeamId, setDefaultTeamId] = useState('dev');
  const [teamOptions, setTeamOptions] = useState<TeamConfig[]>([]);
  const [activeAgentId, setActiveAgentId] = useState<string>('main');
  const [scrollToBottomKey, setScrollToBottomKey] = useState(0);
  const [compressing, setCompressing] = useState(false);
  const [contextUsage, setContextUsage] = useState<ContextUsage | null>(null);
  const [agentContextUsage, setAgentContextUsage] = useState<Record<string, ContextUsage>>({});
  const assistantItemId = useRef<string | null>(null);
  const runAgentIds = useRef<Map<string, string>>(new Map());
  const eventSource = useRef<EventSource | null>(null);
  const eventSourceConversationId = useRef<string | null>(null);
  const activeIdRef = useRef<string | null>(null);
  const conversationWorkspaceOptions = useMemo(() => workspaceOptionsFromConversations(conversations), [conversations]);
  const activeConversation = useMemo(
    () => conversations.find((conversation) => conversation.id === activeId) ?? null,
    [activeId, conversations],
  );
  const defaultConversationWorkspacePath = activeConversation?.workspacePath || conversationWorkspaceOptions[0]?.path || defaultWorkspacePath;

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

  async function refreshConversations(nextActiveId?: string, options: { selectFallback?: boolean } = {}) {
    const next = await listConversations();
    setConversations(next);
    if (nextActiveId) {
      activeIdRef.current = nextActiveId;
      setActiveId(nextActiveId);
    } else {
      const currentId = activeIdRef.current;
      const stillExists = currentId && next.some((c) => c.id === currentId);
      if (!stillExists && (options.selectFallback ?? true) && next[0]) {
        activeIdRef.current = next[0].id;
        setActiveId(next[0].id);
      }
    }
  }

  async function refreshWorkspaceOptions() {
    const workspaces = await listWorkspaceOptions();
    setWorkspaceOptions(workspaces);
    if (workspaces.length > 0) {
      setDefaultWorkspacePath((current) => current || workspaces[0].path);
    }
  }

  useEffect(() => {
    refreshConversations().catch((caught) => setError(String(caught)));
    refreshWorkspaceOptions().catch((caught) => setError(String(caught)));
    loadAgentSettings()
      .then((settings) => {
        setActiveAgentId(settings.items[0]?.id || 'main');
      })
      .catch((caught) => setError(String(caught)));
    loadTeamSettings()
      .then((settings) => {
        setTeamOptions(settings.items.filter((team) => team.enabled));
        setDefaultTeamId(settings.defaultTeamId || settings.items[0]?.id || 'dev');
      })
      .catch((caught) => setError(String(caught)));
    loadModelSettings()
      .then((settings) => setSessionReasoningEffort((current) => current || settings.defaultReasoningEffort || ''))
      .catch((caught) => setError(String(caught)));
    return () => eventSource.current?.close();
  }, []);

  useEffect(() => {
    document.documentElement.style.setProperty('--chat-font-size', `${chatFontSize}px`);
    localStorage.setItem('nocode-chat-font-size', String(chatFontSize));
  }, [chatFontSize]);

  useEffect(() => {
    localStorage.setItem(SIDEBAR_WIDTH_KEY, String(sidebarWidth));
  }, [sidebarWidth]);

  useEffect(() => {
    localStorage.setItem(SIDEBAR_COLLAPSED_KEY, String(sidebarCollapsed));
  }, [sidebarCollapsed]);

  useEffect(() => {
    localStorage.setItem(TOOL_PERMISSION_MODE_KEY, toolPermissionMode);
  }, [toolPermissionMode]);

  useEffect(() => {
    const hasRunningRuns = Object.keys(runningRunByAgent).length > 0;
    if (!hasRunningRuns) {
      setPendingPermissions([]);
      return;
    }
    let cancelled = false;
    async function refreshPermissions() {
      try {
        const permissions = await listPermissions();
        if (!cancelled) {
          setPendingPermissions(permissions);
        }
      } catch {
        if (!cancelled) {
          setPendingPermissions([]);
        }
      }
    }
    refreshPermissions();
    const timer = window.setInterval(refreshPermissions, 900);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
  }, [runningRunByAgent]);

  useEffect(() => {
    activeIdRef.current = activeId;
    if (activeId) {
      localStorage.setItem('activeConversationId', activeId);
    } else {
      localStorage.removeItem('activeConversationId');
    }
  }, [activeId]);

  useEffect(() => {
    if (!activeId) {
      return;
    }
    const conversationId = activeId;
    loadConversation(conversationId)
      .then((payload) => {
        if (activeIdRef.current !== conversationId) {
          return;
        }
        const replayed = replayConversation(payload.messages, payload.runs);
        setItems(replayed.items);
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
        setActiveAgentId(selectConversationAgent(payload.conversation.participants || [], payload.conversation.participants?.[0]?.id || 'main'));
        setSessionReasoningEffort(payload.conversation.reasoningEffort || '');
        for (const run of payload.runs) {
          runAgentIds.current.set(run.id, run.agentId);
        }
        assistantItemId.current = null;
        const nextRunningRunByAgent: Record<string, string> = {};
        for (const run of payload.runs) {
          if (!TERMINAL_RUN_STATUSES.has(run.status)) {
            nextRunningRunByAgent[run.agentId] = run.id;
          }
        }
        setRunningRunByAgent(nextRunningRunByAgent);
        setCancellingRunIds({});
        connectConversationEvents(conversationId, conversationEventCount(payload.runs));
      })
      .catch((caught) => {
        if (activeIdRef.current === conversationId) {
          setError(String(caught));
        }
      });
  }, [activeId]);

  async function startConversation(workspacePath: string, teamId = defaultTeamId) {
    const conversation = await createConversation(workspacePath, teamId);
    await refreshConversations(conversation.id);
    await refreshWorkspaceOptions();
    setItems([]);
    setContextUsage(null);
    setAgentContextUsage({});
    setActiveAgentId(selectConversationAgent(conversation.participants || [], conversation.participants?.[0]?.id || 'main'));
    setScrollToBottomKey((current) => current + 1);
    assistantItemId.current = null;
    setNewConversationOpen(false);
  }

  function selectConversation(conversationId: string) {
    if (conversationId === activeId) {
      return;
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
    assistantItemId.current = null;
    setScrollToBottomKey((current) => current + 1);
  }

  async function deleteConversationById(conversationId: string) {
    if (!window.confirm('确定删除这个会话吗？')) {
      return;
    }
    setError(null);
    await deleteConversation(conversationId);
    removeCachedContextUsage(conversationId);
    if (conversationId === activeId) {
      eventSource.current?.close();
      eventSource.current = null;
      eventSourceConversationId.current = null;
      setRunningRunByAgent({});
      setCancellingRunIds({});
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
          setActiveAgentId('main');
          assistantItemId.current = null;
        }
      }
      return next;
    });
  }

  async function renameConversationById(conversationId: string, title: string) {
    const updated = await renameConversation(conversationId, title);
    setConversations((current) =>
      current.map((conversation) =>
        conversation.id === conversationId ? { ...conversation, title: updated.title } : conversation,
      ),
    );
  }

  function applyEvent(event: AgentEvent, conversationId: string | null = eventSourceConversationId.current) {
    if (conversationId !== activeIdRef.current) {
      return;
    }
    const eventAgentId = ('agentId' in event ? event.agentId : undefined) || runAgentIds.current.get(event.runId);
    if (event.type === 'run.started') {
      if (event.agentId) {
        rememberRunningRun(event.runId, event.agentId);
      }
      assistantItemId.current = null;
      return;
    }

    if (event.type === 'assistant.delta') {
      setItems((current) => {
        const targetId = assistantItemId.current ?? assistantTargetMessageId(current, event.runId);
        assistantItemId.current = targetId;
        if (!current.some((item) => item.id === targetId)) {
          return [...current, { id: targetId, kind: 'message', role: 'assistant', content: event.text, agentId: eventAgentId }];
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
      setItems((current) => {
        const targetId = assistantItemId.current ?? assistantTargetMessageId(current, event.runId);
        assistantItemId.current = targetId;
        if (!current.some((item) => item.id === targetId && item.kind === 'message')) {
          return [...current, { id: targetId, kind: 'message', role: 'assistant', content: event.text, thinkingContent: event.text, showingThinking: true, agentId: eventAgentId }];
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
      assistantItemId.current = null;
      return;
    }

    if (event.type === 'tool.started') {
      assistantItemId.current = null;
      setItems((current) => {
        const toolCallId = event.toolCallId || `${event.runId}-${current.length}`;
        return [
          ...current,
          {
            id: toolCallId,
            kind: 'tool',
            runId: event.runId,
            toolCallId,
            name: event.name,
            status: 'running',
            arguments: event.arguments,
            agentId: eventAgentId,
          },
        ];
      });
      return;
    }

    if (event.type === 'tool.completed' || event.type === 'tool.cancelled') {
      assistantItemId.current = null;
      setItems((current) => {
        const targetIndex = findToolItemIndex(current, event.toolCallId, event.name, event.runId);
        if (targetIndex < 0) {
          return current;
        }
        return current.map((item, index) =>
          index === targetIndex && item.kind === 'tool'
            ? { ...item, status: event.type === 'tool.cancelled' ? 'cancelled' : toolStatusFromResult(event.resultSummary, 'isError' in event && event.isError), resultSummary: event.resultSummary }
            : item,
        );
      });
      if (event.type === 'tool.completed' && event.name === 'invite_agent' && conversationId) {
        loadConversation(conversationId)
          .then((payload) => {
            setConversations((current) => current.map((conversation) => conversation.id === payload.conversation.id ? payload.conversation : conversation));
          })
          .catch(() => undefined);
      }
      return;
    }

    if (event.type === 'file.changed') {
      assistantItemId.current = null;
      setItems((current) => [
        ...current,
        { id: `${event.toolCallId}-file`, kind: 'file', path: event.path, summary: event.summary, diff: event.diff, agentId: eventAgentId },
      ]);
      return;
    }

    if (event.type === 'agent.message_delivered') {
      assistantItemId.current = null;
      setItems((current) => {
        if (current.some((item) => item.id === `${event.runId}-${event.messageId}`)) {
          return current;
        }
        return [
          ...current,
          { id: `${event.runId}-${event.messageId}`, kind: 'status', text: `${event.fromAgentName} 已向 ${event.toAgentName} 发送消息`, tone: 'delivery', agentId: eventAgentId },
        ];
      });
      return;
    }

    if (event.type === 'runtime.auto_compact_start') {
      setCompressing(true);
      setItems((current) => [...current, { id: `${event.runId}-compact-start`, kind: 'status', text: '正在压缩上下文...', tone: 'muted', agentId: eventAgentId }]);
      return;
    }

    if (event.type === 'runtime.token_usage') {
      const nextContextUsage = normalizeContextUsage(event.payload);
      if (nextContextUsage) {
        setContextUsage(nextContextUsage);
        if (eventAgentId) {
          setAgentContextUsage((current) => ({ ...current, [eventAgentId]: nextContextUsage }));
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
      setCompressing(false);
      setItems((current) => [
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
      assistantItemId.current = null;
      setItems((current) => [
        ...current,
        { id: `${event.runId}-retry-${event.attempt}`, kind: 'status', text: `正在重试：${event.message}`, tone: 'muted', agentId: eventAgentId },
      ]);
      return;
    }

    if (event.type === 'self_review.started') {
      assistantItemId.current = null;
      setItems((current) =>
        current.some((item) => item.id === selfReviewItemId(event.runId))
          ? current
          : [...current, { id: selfReviewItemId(event.runId), kind: 'self-review', content: '', status: 'running', agentId: eventAgentId }],
      );
      return;
    }

    if (event.type === 'self_review.delta') {
      assistantItemId.current = null;
      setItems((current) => appendSelfReviewText(current, event.runId, event.text, eventAgentId));
      return;
    }

    if (event.type === 'self_review.completed') {
      assistantItemId.current = null;
      setItems((current) => completeSelfReview(current, event.runId, event.text, event.path, eventAgentId));
      return;
    }

    if (event.type === 'run.failed') {
      assistantItemId.current = null;
      forgetRunningRun(event.runId);
      setItems((current) => [
        ...settleSelfReviewForRun(settleRunningToolsForRun(current, event.runId, 'failed', event.error), event.runId, 'failed'),
        { id: `${event.runId}-failed`, kind: 'status', text: event.error, tone: 'error', agentId: eventAgentId },
      ]);
      return;
    }

    if (event.type === 'run.completed' || event.type === 'run.cancelled') {
      assistantItemId.current = null;
      forgetRunningRun(event.runId);
      if (event.type === 'run.cancelled') {
        setItems((current) => settleSelfReviewForRun(settleRunningToolsForRun(current, event.runId, 'cancelled', '已中断'), event.runId, 'interrupted'));
      }
      if (event.type === 'run.completed') {
        setItems((current) => settleRunningToolsForRun(current, event.runId, 'completed', '运行已结束'));
      }
      refreshConversations().catch(() => undefined);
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

  async function sendMessage(text: string, attachments: ImageAttachment[]) {
    setError(null);
    const command = text.trim().toLowerCase();
    const activeRunId = runningRunByAgent[agentSelectValue] || '';
    if (attachments.length === 0 && command.startsWith('/self-review')) {
      if (activeRunId) {
        setError('Wait for this agent to finish before starting self review');
        return;
      }
      if (!activeId) {
        setError('请先选择或创建一个会话');
        return;
      }
      assistantItemId.current = null;
      const selectedEffort = sessionReasoningEffort.trim();
      // 提取 /self-review 后面的文字作为自审提示词
      const prompt = text.trim().length > '/self-review'.length ? text.trim().slice('/self-review'.length).trim() : '';
      const run = await createSelfReviewRun(activeId, agentSelectValue, selectedEffort, prompt);
      runAgentIds.current.set(run.id, run.agentId || agentSelectValue);
      setConversations((current) =>
        current.map((conversation) =>
          conversation.id === activeId
            ? { ...conversation, reasoningEffort: selectedEffort }
            : conversation,
        ),
      );
      rememberRunningRun(run.id, run.agentId || agentSelectValue);
      connectConversationEvents(activeId);
      return;
    }
    const isNewConversation = !activeId;
    let conversationId = activeId;
    let targetAgentId = agentSelectValue;
    if (!conversationId) {
      const conversation = await createConversation(defaultConversationWorkspacePath, defaultTeamId);
      conversationId = conversation.id;
      await refreshConversations(undefined, { selectFallback: false });
      await refreshWorkspaceOptions();
      targetAgentId = selectConversationAgent(conversation.participants || [], conversation.participants?.[0]?.id || 'main');
      setActiveAgentId(targetAgentId);
    }
    assistantItemId.current = null;
    const selectedEffort = sessionReasoningEffort.trim();
    if (activeRunId) {
      const message = await createPendingInput(conversationId, targetAgentId, text, attachments);
      setItems((current) => appendMessageItem(current, message));
      connectConversationEvents(conversationId);
      return;
    }
    const delivery = await createMessage(conversationId, targetAgentId, text, attachments, selectedEffort, toolPermissionMode);
    const message = delivery.message;
    setItems((current) => appendMessageItem(current, message));
    if (isNewConversation) {
      const autoTitle = text.length > 40 ? text.slice(0, 40) + '…' : text;
      renameConversationById(conversationId, autoTitle).catch(() => {});
    }
    setConversations((current) =>
      current.map((conversation) =>
        conversation.id === conversationId
          ? { ...conversation, reasoningEffort: selectedEffort }
          : conversation,
        ),
    );
    if (delivery.run) {
      rememberRunningRun(delivery.run.id, delivery.run.agentId);
    }
    if (isNewConversation) {
      activeIdRef.current = conversationId;
      setActiveId(conversationId);
    }
    connectConversationEvents(conversationId);
  }

  async function interruptRun() {
    const runId = runningRunByAgent[agentSelectValue] || '';
    if (!runId || cancellingRunIds[runId]) {
      return;
    }
    setError(null);
    setCancellingRunIds((current) => ({ ...current, [runId]: true }));
    try {
      await cancelRun(runId);
    } catch (caught) {
      setCancellingRunIds((current) => {
        const next = { ...current };
        delete next[runId];
        return next;
      });
      setError(caught instanceof Error ? caught.message : String(caught));
    }
  }

  async function approveToolPermission(permissionId: string) {
    try {
      await approvePermission(permissionId);
      setPendingPermissions((current) => current.filter((item) => item.request.id !== permissionId));
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
    }
  }

  async function rejectToolPermission(permissionId: string) {
    try {
      await rejectPermission(permissionId);
      setPendingPermissions((current) => current.filter((item) => item.request.id !== permissionId));
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
    }
  }

  const activeTeamName = activeConversation?.team?.name?.trim() || activeConversation?.team?.id || '';
  const conversationAgents = activeConversation?.participants || [];
  const agentSelectValue = conversationAgents.some((agent) => agent.id === activeAgentId) ? activeAgentId : conversationAgents[0]?.id || activeAgentId;
  useEffect(() => {
    if (activeConversation && agentSelectValue !== activeAgentId) {
      setActiveAgentId(agentSelectValue);
    }
  }, [activeAgentId, activeConversation, agentSelectValue]);
  const visibleItems = useMemo(
    () => items.filter((item) => !('agentId' in item) || !item.agentId || item.agentId === agentSelectValue),
    [agentSelectValue, items],
  );
  const composerContextUsage = agentContextUsage[agentSelectValue] ?? (conversationAgents.length <= 1 ? contextUsage : null);
  const activeAgentRunning = Boolean(runningRunByAgent[agentSelectValue] || '');

  function conversationAgentLabel(agent: ConversationAgent) {
    const name = agent.name?.trim() || agent.id;
    const role = agent.type?.trim() || 'agent';
    return `${name} - ${role}`;
  }

  function selectOfficeAgent(agentId: string) {
    setActiveAgentId(agentId);
  }

  function startSidebarResize(event: ReactPointerEvent<HTMLDivElement>) {
    event.preventDefault();
    if (sidebarCollapsed) {
      return;
    }
    const startX = event.clientX;
    const startWidth = sidebarWidth;
    document.body.classList.add('resizing-sidebar');

    function moveSidebar(pointerEvent: PointerEvent) {
      const rawWidth = startWidth + pointerEvent.clientX - startX;
      if (rawWidth <= SIDEBAR_MIN_WIDTH) {
        setSidebarCollapsed(true);
        setSidebarWidth(SIDEBAR_MIN_WIDTH);
        return;
      }
      const nextWidth = Math.min(rawWidth, SIDEBAR_MAX_WIDTH);
      setSidebarWidth(nextWidth);
    }

    function stopSidebarResize() {
      document.body.classList.remove('resizing-sidebar');
      window.removeEventListener('pointermove', moveSidebar);
      window.removeEventListener('pointerup', stopSidebarResize);
      window.removeEventListener('pointercancel', stopSidebarResize);
    }

    window.addEventListener('pointermove', moveSidebar);
    window.addEventListener('pointerup', stopSidebarResize);
    window.addEventListener('pointercancel', stopSidebarResize);
  }

  function expandSidebar() {
    setSidebarCollapsed(false);
    setSidebarWidth((current) => (current <= SIDEBAR_MIN_WIDTH ? SIDEBAR_DEFAULT_WIDTH : current));
  }

  const settingsPanel = page === 'settings' && (
    <SettingsPanel
      chatFontSize={chatFontSize}
      onChatFontSizeChange={setChatFontSize}
      onClose={() => setPage('chat')}
      onSaved={(settings) => {
        setSessionReasoningEffort((current) => current || settings.defaultReasoningEffort || '');
      }}
      onAgentsSaved={(settings) => {
        setActiveAgentId((current) => conversationAgents.some((agent) => agent.id === current) ? current : conversationAgents[0]?.id || settings.items[0]?.id || 'main');
      }}
      onTeamsSaved={(settings) => {
        setTeamOptions(settings.items.filter((team) => team.enabled));
        setDefaultTeamId(settings.defaultTeamId || settings.items[0]?.id || 'dev');
      }}
    />
  );

  if (sessionView === 'office') {
    return (
      <PixelOfficeScene
        conversation={activeConversation}
        items={items}
        runningRunByAgent={runningRunByAgent}
        selectedAgentId={agentSelectValue}
        contextUsage={contextUsage}
        agentContextUsage={agentContextUsage}
        chatPanel={(
          <>
            <ChatTimeline items={visibleItems} scrollToBottomKey={scrollToBottomKey} />
            <Composer
              disabled={false}
              running={activeAgentRunning}
              workspacePath={defaultConversationWorkspacePath}
              toolPermissionMode={toolPermissionMode}
              pendingPermissions={pendingPermissions}
              contextUsage={composerContextUsage}
              onToolPermissionModeChange={setToolPermissionMode}
              onApprovePermission={approveToolPermission}
              onRejectPermission={rejectToolPermission}
              onCancel={interruptRun}
              onSubmit={sendMessage}
            />
          </>
        )}
        onSelectAgent={selectOfficeAgent}
        onExit={() => setSessionView('chat')}
      />
    );
  }

  return (
    <div className={sidebarCollapsed ? 'app-shell sidebar-collapsed' : 'app-shell'} style={{ '--sidebar-width': `${sidebarWidth}px` } as CSSProperties}>
      {!sidebarCollapsed && (
        <ConversationList
          conversations={conversations}
          activeId={activeId}
          onCreate={() => setNewConversationOpen(true)}
          onSelect={selectConversation}
          onDelete={(conversationId) => deleteConversationById(conversationId).catch((caught) => setError(String(caught)))}
          onOpenSettings={() => setPage('settings')}
          appVersion={packageInfo.version}
        />
      )}
      {!sidebarCollapsed && (
        <div
          className="sidebar-resizer"
          role="separator"
          aria-label="调整侧边栏宽度"
          aria-orientation="vertical"
          onPointerDown={startSidebarResize}
        />
      )}
      {sidebarCollapsed && (
        <button className="sidebar-expand-button" type="button" onClick={expandSidebar} title="展开侧边栏" aria-label="展开侧边栏">
          <span />
        </button>
      )}
      <NewConversationDialog
        open={newConversationOpen}
        workspaceOptions={conversationWorkspaceOptions}
        defaultWorkspacePath={defaultConversationWorkspacePath}
        teams={teamOptions}
        defaultTeamId={defaultTeamId}
        onCancel={() => setNewConversationOpen(false)}
        onCreate={(workspacePath, teamId) => startConversation(workspacePath, teamId).catch((caught) => setError(String(caught)))}
        onPickDirectory={pickWorkspaceDirectory}
      />
      <main className="workspace">
        <header className="topbar">
          <div className="topbar-title-area">
            <h1
              className="topbar-title"
              title={activeConversation?.title ?? '暂无对话'}
              contentEditable={!!activeConversation}
              suppressContentEditableWarning
              onBlur={(event) => {
                const newTitle = event.currentTarget.textContent?.trim();
                if (activeConversation && newTitle && newTitle !== activeConversation.title) {
                  renameConversationById(activeConversation.id, newTitle).catch((caught) => setError(String(caught)));
                }
              }}
              onKeyDown={(event) => {
                if (event.key === 'Enter') {
                  event.preventDefault();
                  event.currentTarget.blur();
                }
              }}
            >{activeConversation?.title ?? '暂无对话'}</h1>
            {activeTeamName && <div className="topbar-subtitle">团队：{activeTeamName}</div>}
          </div>
          <div className="topbar-actions">
            <div className="view-toggle" role="group" aria-label="会话视图">
              <button
                className={sessionView === 'chat' ? 'active' : ''}
                type="button"
                onClick={() => setSessionView('chat')}
              >
                电脑桌面
              </button>
              <button
                className=""
                type="button"
                onClick={() => setSessionView('office')}
              >
                进入办公室
              </button>
            </div>
            <div className="agent-switcher">
              <button className="agent-list-button" type="button">员工列表</button>
              <select id="agent-view" value={agentSelectValue} onChange={(event) => setActiveAgentId(event.target.value)} disabled={conversationAgents.length === 0}>
                {conversationAgents.map((agent) => (
                  <option key={agent.id} value={agent.id}>
                    {conversationAgentLabel(agent)}
                  </option>
                ))}
              </select>
            </div>
          </div>
        </header>
        {error && <div className="error-banner">{error}</div>}
        {compressing && <div className="compact-banner"><span /> 正在压缩上下文</div>}
        <ChatTimeline items={visibleItems} scrollToBottomKey={scrollToBottomKey} />
        <Composer
          disabled={false}
          running={activeAgentRunning}
          workspacePath={defaultConversationWorkspacePath}
          toolPermissionMode={toolPermissionMode}
          pendingPermissions={pendingPermissions}
          contextUsage={composerContextUsage}
          onToolPermissionModeChange={setToolPermissionMode}
          onApprovePermission={approveToolPermission}
          onRejectPermission={rejectToolPermission}
          onCancel={interruptRun}
          onSubmit={sendMessage}
        />
	      </main>
      {settingsPanel}
    </div>
  );
}

export default App;
