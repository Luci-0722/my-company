import { useEffect, useMemo, useRef, useState, type CSSProperties, type PointerEvent as ReactPointerEvent } from 'react';
import {
  cancelRun,
  createConversation,
  createMessage,
  createPendingInput,
  createRun,
  deleteConversation,
  approvePermission,
  listConversations,
  listAllModelOptions,
  listPermissions,
  listWorkspaceOptions,
  loadModelSettings,
  loadConversation,
  openRunEvents,
  pickWorkspaceDirectory,
  rejectPermission,
  renameConversation,
} from './api/client';
import { ChatTimeline } from './components/ChatTimeline';
import { Composer, type ContextUsage } from './components/Composer';
import { ConversationList } from './components/ConversationList';
import { NewConversationDialog } from './components/NewConversationDialog';
import { SettingsPanel } from './components/SettingsPanel';
import type { AgentEvent, Conversation, ImageAttachment, Message, ModelSettings, PendingPermission, RunSnapshot, SubagentView, TimelineItem, TokenUsagePayload, ToolPermissionMode, WorkspaceOption } from './types/events';
import packageInfo from '../package.json';

type ThemeMode = 'light' | 'light-plus' | 'dark' | 'dark-plus' | 'github-dark' | 'monokai' | 'one-dark-pro' | 'solarized-dark';

const THEME_MODES = new Set<ThemeMode>(['light', 'light-plus', 'dark', 'dark-plus', 'github-dark', 'monokai', 'one-dark-pro', 'solarized-dark']);
const SIDEBAR_WIDTH_KEY = 'nocode-sidebar-width';
const SIDEBAR_COLLAPSED_KEY = 'nocode-sidebar-collapsed';
const TOOL_PERMISSION_MODE_KEY = 'nocode-tool-permission-mode';
const SIDEBAR_MIN_WIDTH = 240;
const SIDEBAR_DEFAULT_WIDTH = 320;
const SIDEBAR_MAX_WIDTH = 520;

function readInitialTheme(): ThemeMode {
  const stored = localStorage.getItem('nocode-theme') as ThemeMode | null;
  return stored && THEME_MODES.has(stored) ? stored : 'light';
}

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

function defaultSessionModel(settings: ModelSettings | null) {
  return settings?.defaultModel || (settings?.providerName && settings?.model ? `${settings.providerName}/${settings.model}` : '');
}

function savedSessionModels(settings: ModelSettings | null) {
  if (!settings) {
    return [];
  }
  const options = new Set<string>();
  for (const provider of settings.providers) {
    for (const model of provider.models || []) {
      const trimmed = model.trim();
      if (!trimmed) {
        continue;
      }
      options.add(trimmed.includes('/') ? trimmed : `${provider.name}/${trimmed}`);
    }
  }
  return [...options];
}

function messageToItem(message: Message): TimelineItem {
  return {
    id: message.id,
    kind: 'message',
    role: message.role,
    content: message.content,
    attachments: message.attachments,
  };
}

function assistantMessageId(runId: string, subagentId?: string) {
  return subagentId ? `assistant-${runId}-${subagentId}` : `assistant-${runId}`;
}

function nextAssistantMessageId(items: TimelineItem[], runId: string, subagentId?: string) {
  const baseId = assistantMessageId(runId, subagentId);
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

function reusableAssistantMessageId(items: TimelineItem[], runId: string, subagentId?: string) {
  const baseId = assistantMessageId(runId, subagentId);
  for (let index = items.length - 1; index >= 0; index -= 1) {
    const item = items[index];
    if (
      item.kind === 'message' &&
      item.role === 'assistant' &&
      item.subagentId === subagentId &&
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

function assistantTargetMessageId(items: TimelineItem[], runId: string, subagentId?: string) {
  return reusableAssistantMessageId(items, runId, subagentId) ?? nextAssistantMessageId(items, runId, subagentId);
}

function appendThinkingToAssistant(items: TimelineItem[], targetId: string, text: string, subagentId?: string): string {
  const existing = items.find((item) => item.id === targetId && item.kind === 'message');
  if (existing && existing.kind === 'message') {
    existing.thinkingContent = `${existing.thinkingContent || ''}${text}`;
    if (existing.showingThinking || !existing.content) {
      existing.content = existing.thinkingContent;
      existing.showingThinking = true;
    }
  } else {
    items.push({ id: targetId, kind: 'message', role: 'assistant', content: text, thinkingContent: text, showingThinking: true, subagentId });
  }
  return targetId;
}

type ToolScope = 'main' | { subagentId: string } | 'any';

function findToolItemIndex(items: TimelineItem[], toolCallId: string | undefined, name?: string, scope: ToolScope = 'main') {
  const matchesScope = (candidate: TimelineItem) => {
    if (candidate.kind !== 'tool') {
      return false;
    }
    if (scope === 'any') {
      return true;
    }
    if (scope === 'main') {
      return !candidate.subagentId;
    }
    return candidate.subagentId === scope.subagentId;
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

function subagentId(event: AgentEvent): string | undefined {
  if (
    event.type === 'subagent.started' ||
    event.type === 'subagent.thinking' ||
    event.type === 'subagent.delta' ||
    event.type === 'subagent.tool_started' ||
    event.type === 'subagent.tool_completed' ||
    event.type === 'subagent.tool_cancelled' ||
    event.type === 'subagent.completed' ||
    event.type === 'subagent.cancelled'
  ) {
    return event.payload.subagent_id || event.payload.thread_id;
  }
  return undefined;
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
  'subagent.started',
  'subagent.thinking',
  'subagent.delta',
  'subagent.tool_started',
  'subagent.tool_completed',
  'subagent.tool_cancelled',
  'subagent.completed',
  'subagent.cancelled',
  'runtime.auto_compact_start',
  'runtime.auto_compact_done',
  'runtime.auto_compact_failed',
  'runtime.token_usage',
  'run.retrying',
  'run.completed',
  'run.cancelled',
  'run.failed',
] as const;

const TERMINAL_RUN_STATUSES = new Set(['completed', 'failed', 'cancelled']);

function toolStatusFromResult(result: string | undefined, isError = false): 'completed' | 'failed' {
  return isError || (result || '').trim().startsWith('错误') ? 'failed' : 'completed';
}

function replayConversation(
  messages: Message[],
  runs: RunSnapshot[],
): { items: TimelineItem[]; subagents: SubagentView[]; contextUsage: ContextUsage | null } {
  const items: TimelineItem[] = [];
  const subagents: SubagentView[] = [];
  const runsByUserMessage = new Map<string, RunSnapshot[]>();
  for (const run of runs) {
    const userRuns = runsByUserMessage.get(run.userMessageId) ?? [];
    userRuns.push(run);
    runsByUserMessage.set(run.userMessageId, userRuns);
  }
  let assistantId: string | null = null;
  const subagentAssistantIds = new Map<string, string>();
  const subagentAssistantSeen = new Set<string>();

  function addSubagent(id: string, label: string) {
    if (!subagents.some((item) => item.id === id)) {
      subagents.push({ id, label });
    }
  }

  let replayContextUsage: ContextUsage | null = null;

  function resetMessageCursors() {
    assistantId = null;
    subagentAssistantIds.clear();
    subagentAssistantSeen.clear();
  }

  function apply(event: AgentEvent) {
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
        items.push({ id: targetId, kind: 'message', role: 'assistant', content: event.text });
      }
      return;
    }
    if (event.type === 'assistant.thinking') {
      const targetId = assistantId ?? assistantTargetMessageId(items, event.runId);
      assistantId = appendThinkingToAssistant(items, targetId, event.text);
      return;
    }
    if (event.type === 'tool.started') {
      assistantId = null;
      const toolCallId = event.toolCallId || `${event.runId}-${items.length}`;
      items.push({ id: toolCallId, kind: 'tool', toolCallId, name: event.name, status: 'running', arguments: event.arguments });
      return;
    }
    if (event.type === 'tool.completed' || event.type === 'tool.cancelled') {
      assistantId = null;
      const item = items[findToolItemIndex(items, event.toolCallId, event.name)];
      if (item && item.kind === 'tool') {
        item.status = event.type === 'tool.cancelled' ? 'cancelled' : toolStatusFromResult(event.resultSummary, 'isError' in event && event.isError);
        item.resultSummary = event.resultSummary;
      }
      return;
    }
    if (event.type === 'file.changed') {
      assistantId = null;
      items.push({ id: `${event.toolCallId}-file`, kind: 'file', path: event.path, summary: event.summary, diff: event.diff });
      return;
    }
    if (event.type === 'subagent.started') {
      assistantId = null;
      const id = subagentId(event);
      if (id) {
        addSubagent(id, event.payload.subagent_type || id);
        if (event.payload.task) {
          items.push({ id: `${event.runId}-${id}-task`, kind: 'message', role: 'user', content: event.payload.task, subagentId: id });
        }
        items.push({ id: `${event.runId}-${id}-start`, kind: 'status', text: `Subagent 启动：${event.payload.subagent_type || id}`, subagentId: id });
      }
      return;
    }
    if (event.type === 'subagent.thinking') {
      assistantId = null;
      const id = subagentId(event);
      const text = event.payload.text || '';
      if (!id || !text) {
        return;
      }
      addSubagent(id, event.payload.subagent_type || id);
      const key = `${event.runId}:${id}`;
      const targetId = subagentAssistantIds.get(key) ?? assistantTargetMessageId(items, event.runId, id);
      subagentAssistantIds.set(key, appendThinkingToAssistant(items, targetId, text, id));
      subagentAssistantSeen.add(key);
      return;
    }
    if (event.type === 'subagent.delta') {
      assistantId = null;
      const id = subagentId(event);
      const text = event.payload.text || '';
      if (!id || !text) {
        return;
      }
      addSubagent(id, event.payload.subagent_type || id);
      const key = `${event.runId}:${id}`;
      const targetId = subagentAssistantIds.get(key) ?? assistantTargetMessageId(items, event.runId, id);
      subagentAssistantIds.set(key, targetId);
      subagentAssistantSeen.add(key);
      const existing = items.find((item) => item.id === targetId && item.kind === 'message');
      if (existing && existing.kind === 'message') {
        existing.content = (existing.showingThinking ? '' : existing.content) + text;
        existing.showingThinking = false;
      } else {
        items.push({ id: targetId, kind: 'message', role: 'assistant', content: text, subagentId: id });
      }
      return;
    }
    if (event.type === 'subagent.tool_started') {
      assistantId = null;
      const id = subagentId(event);
      if (id) {
        subagentAssistantIds.delete(`${event.runId}:${id}`);
      }
      items.push({
        id: event.payload.tool_call_id || `${event.runId}-${items.length}`,
        kind: 'tool',
        toolCallId: event.payload.tool_call_id || `${event.runId}-${items.length}`,
        name: event.payload.name || 'tool',
        status: 'running',
        arguments: event.payload.args || {},
        subagentId: id,
      });
      return;
    }
    if (event.type === 'subagent.tool_completed' || event.type === 'subagent.tool_cancelled') {
      assistantId = null;
      const id = subagentId(event);
      if (id) {
        subagentAssistantIds.delete(`${event.runId}:${id}`);
      }
      const item = id ? items[findToolItemIndex(items, event.payload.tool_call_id, event.payload.name, { subagentId: id })] : undefined;
      if (item && item.kind === 'tool') {
        item.status = event.type === 'subagent.tool_cancelled' ? 'cancelled' : toolStatusFromResult(event.payload.output);
        item.resultSummary = event.payload.output;
        item.subagentId = id;
      }
      return;
    }
    if (event.type === 'subagent.completed' || event.type === 'subagent.cancelled') {
      assistantId = null;
      const id = subagentId(event);
      if (id && event.payload.summary) {
        const key = `${event.runId}:${id}`;
        if (!subagentAssistantSeen.has(key)) {
          items.push({ id: `assistant-${event.runId}-${id}-summary`, kind: 'message', role: 'assistant', content: event.payload.summary, subagentId: id });
        }
      }
      items.push({
        id: `${event.runId}-${id}-${event.type === 'subagent.cancelled' ? 'cancelled' : 'done'}`,
        kind: 'status',
        text: event.type === 'subagent.cancelled' ? 'Subagent 已中断' : 'Subagent 已完成',
        tone: event.type === 'subagent.cancelled' ? 'error' : undefined,
        subagentId: id,
      });
    }
    if (event.type === 'runtime.token_usage') {
      const p = (event as { type: 'runtime.token_usage'; runId: string; payload: TokenUsagePayload }).payload;
      replayContextUsage = {
        input: p.input_tokens || 0,
        output: p.output_tokens || 0,
        cacheRead: p.cache_read_input_tokens || 0,
        contextWindow: p.context_window || 0,
        tokensLeft: p.tokens_left || 0,
        tokensLeftPercent: p.tokens_left_percent || 0,
      };
    }
  }

  for (const message of messages) {
    if (message.role === 'user') {
      resetMessageCursors();
      items.push(messageToItem(message));
      const messageRuns = runsByUserMessage.get(message.id) ?? [];
      for (const run of messageRuns) {
        resetMessageCursors();
        run.events.forEach(apply);
      }
      continue;
    }
    if (!message.runId || !runs.some((run) => run.id === message.runId)) {
      items.push(messageToItem(message));
    }
  }
  return { items, subagents, contextUsage: replayContextUsage };
}

function App() {
  const [conversations, setConversations] = useState<Conversation[]>([]);
  const [workspaceOptions, setWorkspaceOptions] = useState<WorkspaceOption[]>([]);
  const [defaultWorkspacePath, setDefaultWorkspacePath] = useState('');
  const [activeId, setActiveId] = useState<string | null>(null);
  const [items, setItems] = useState<TimelineItem[]>([]);
  const [running, setRunning] = useState(false);
  const [cancelling, setCancelling] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [theme, setTheme] = useState<ThemeMode>(() => readInitialTheme());
  const [chatFontSize, setChatFontSize] = useState(() => readInitialChatFontSize());
  const [sidebarWidth, setSidebarWidth] = useState(() => readInitialSidebarWidth());
  const [sidebarCollapsed, setSidebarCollapsed] = useState(() => readInitialSidebarCollapsed());
  const [modelSettings, setModelSettings] = useState<ModelSettings | null>(null);
  const [sessionModelName, setSessionModelName] = useState('');
  const [sessionReasoningEffort, setSessionReasoningEffort] = useState('');
  const [toolPermissionMode, setToolPermissionMode] = useState<ToolPermissionMode>(() => readInitialToolPermissionMode());
  const [pendingPermissions, setPendingPermissions] = useState<PendingPermission[]>([]);
  const [fetchedModelOptions, setFetchedModelOptions] = useState<string[]>([]);
  const [modelOptionsLoading, setModelOptionsLoading] = useState(false);
  const [newConversationOpen, setNewConversationOpen] = useState(false);
  const [subagents, setSubagents] = useState<SubagentView[]>([]);
  const [activeSubagentId, setActiveSubagentId] = useState<string>('main');
  const [scrollToBottomKey, setScrollToBottomKey] = useState(0);
  const [compressing, setCompressing] = useState(false);
  const [contextUsage, setContextUsage] = useState<ContextUsage | null>(null);
  const assistantItemId = useRef<string | null>(null);
  const subagentAssistantItemIds = useRef<Map<string, string>>(new Map());
  const subagentAssistantItemSeen = useRef<Set<string>>(new Set());
  const eventSource = useRef<EventSource | null>(null);
  const eventSourceRunId = useRef<string | null>(null);
  const eventSourceConversationId = useRef<string | null>(null);
  const activeIdRef = useRef<string | null>(null);

  async function refreshConversations(nextActiveId?: string) {
    const next = await listConversations();
    setConversations(next);
    if (nextActiveId) {
      setActiveId(nextActiveId);
    } else if (!activeId && next[0]) {
      setActiveId(next[0].id);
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
    loadModelSettings()
      .then((settings) => {
        setModelSettings(settings);
        setSessionModelName((current) => current || defaultSessionModel(settings));
      })
      .catch((caught) => setError(String(caught)));
    return () => eventSource.current?.close();
  }, []);

  useEffect(() => {
    document.documentElement.dataset.theme = theme;
    localStorage.setItem('nocode-theme', theme);
  }, [theme]);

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
    if (!running) {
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
  }, [running]);

  useEffect(() => {
    activeIdRef.current = activeId;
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
        setSubagents(replayed.subagents);
        setContextUsage(replayed.contextUsage);
        setActiveSubagentId('main');
        setSessionModelName(payload.conversation.modelName || defaultSessionModel(modelSettings));
        setSessionReasoningEffort(payload.conversation.reasoningEffort || '');
        assistantItemId.current = null;
        subagentAssistantItemIds.current.clear();
        subagentAssistantItemSeen.current.clear();
        const runningRun = [...payload.runs].reverse().find((run) => !TERMINAL_RUN_STATUSES.has(run.status));
        if (runningRun) {
          setRunning(true);
          setCancelling(false);
          connectRunEvents(runningRun.id, conversationId, runningRun.events.length);
        } else {
          eventSource.current?.close();
          eventSource.current = null;
          eventSourceRunId.current = null;
          eventSourceConversationId.current = null;
          setRunning(false);
          setCancelling(false);
        }
      })
      .catch((caught) => {
        if (activeIdRef.current === conversationId) {
          setError(String(caught));
        }
      });
  }, [activeId, modelSettings]);

  async function startConversation(workspacePath: string) {
    const conversation = await createConversation('main', workspacePath);
    await refreshConversations(conversation.id);
    await refreshWorkspaceOptions();
    setItems([]);
    setSubagents([]);
    setActiveSubagentId('main');
    setScrollToBottomKey((current) => current + 1);
    assistantItemId.current = null;
    subagentAssistantItemIds.current.clear();
    subagentAssistantItemSeen.current.clear();
    setNewConversationOpen(false);
  }

  function selectConversation(conversationId: string) {
    setActiveId(conversationId);
    setScrollToBottomKey((current) => current + 1);
  }

  async function deleteConversationById(conversationId: string) {
    if (!window.confirm('确定删除这个会话吗？')) {
      return;
    }
    setError(null);
    await deleteConversation(conversationId);
    if (conversationId === activeId) {
      eventSource.current?.close();
      eventSource.current = null;
      eventSourceRunId.current = null;
      eventSourceConversationId.current = null;
      setRunning(false);
      setCancelling(false);
    }
    setConversations((current) => {
      const next = current.filter((conversation) => conversation.id !== conversationId);
      if (conversationId === activeId) {
        const nextActive = next[0]?.id ?? null;
        setActiveId(nextActive);
        if (!nextActive) {
          setItems([]);
          setSubagents([]);
          setActiveSubagentId('main');
          assistantItemId.current = null;
          subagentAssistantItemIds.current.clear();
          subagentAssistantItemSeen.current.clear();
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
    if (event.type === 'run.started') {
      assistantItemId.current = null;
      subagentAssistantItemIds.current.clear();
      subagentAssistantItemSeen.current.clear();
      return;
    }

    if (event.type === 'assistant.delta') {
      setItems((current) => {
        const targetId = assistantItemId.current ?? assistantTargetMessageId(current, event.runId);
        assistantItemId.current = targetId;
        if (!current.some((item) => item.id === targetId)) {
          return [...current, { id: targetId, kind: 'message', role: 'assistant', content: event.text }];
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
          return [...current, { id: targetId, kind: 'message', role: 'assistant', content: event.text, thinkingContent: event.text, showingThinking: true }];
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
      setItems((current) => [
        ...current,
        {
          id: event.toolCallId || `${event.runId}-${current.length}`,
          kind: 'tool',
          toolCallId: event.toolCallId || `${event.runId}-${current.length}`,
          name: event.name,
          status: 'running',
          arguments: event.arguments,
        },
      ]);
      return;
    }

    if (event.type === 'tool.completed' || event.type === 'tool.cancelled') {
      assistantItemId.current = null;
      setItems((current) => {
        const targetIndex = findToolItemIndex(current, event.toolCallId, event.name);
        if (targetIndex < 0) {
          return current;
        }
        return current.map((item, index) =>
          index === targetIndex && item.kind === 'tool'
            ? { ...item, status: event.type === 'tool.cancelled' ? 'cancelled' : toolStatusFromResult(event.resultSummary, 'isError' in event && event.isError), resultSummary: event.resultSummary }
            : item,
        );
      });
      return;
    }

    if (event.type === 'file.changed') {
      assistantItemId.current = null;
      setItems((current) => [
        ...current,
        { id: `${event.toolCallId}-file`, kind: 'file', path: event.path, summary: event.summary, diff: event.diff },
      ]);
      return;
    }

    if (event.type === 'subagent.started') {
      assistantItemId.current = null;
      const id = subagentId(event);
      if (id) {
        setSubagents((current) =>
          current.some((item) => item.id === id)
            ? current
            : [...current, { id, label: event.payload.subagent_type || id }],
        );
        setItems((current) => [
          ...current,
          ...(event.payload.task
            ? [{ id: `${event.runId}-${id}-task`, kind: 'message' as const, role: 'user' as const, content: event.payload.task, subagentId: id }]
            : []),
          { id: `${event.runId}-${id}-start`, kind: 'status' as const, text: `Subagent 启动：${event.payload.subagent_type || id}`, subagentId: id },
        ]);
      }
      return;
    }

    if (event.type === 'subagent.thinking') {
      assistantItemId.current = null;
      const id = subagentId(event);
      const text = event.payload.text || '';
      if (!id || !text) {
        return;
      }
      setSubagents((current) =>
        current.some((item) => item.id === id)
          ? current
          : [...current, { id, label: event.payload.subagent_type || id }],
      );
      setItems((current) => {
        const key = `${event.runId}:${id}`;
        const targetId = subagentAssistantItemIds.current.get(key) ?? assistantTargetMessageId(current, event.runId, id);
        subagentAssistantItemIds.current.set(key, targetId);
        subagentAssistantItemSeen.current.add(key);
        if (!current.some((item) => item.id === targetId && item.kind === 'message')) {
          return [...current, { id: targetId, kind: 'message', role: 'assistant', content: text, thinkingContent: text, showingThinking: true, subagentId: id }];
        }
        return current.map((item) => {
          if (item.id !== targetId || item.kind !== 'message') {
            return item;
          }
          const thinkingContent = `${item.thinkingContent || ''}${text}`;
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

    if (event.type === 'subagent.delta') {
      assistantItemId.current = null;
      const id = subagentId(event);
      const text = event.payload.text || '';
      if (!id || !text) {
        return;
      }
      setSubagents((current) =>
        current.some((item) => item.id === id)
          ? current
          : [...current, { id, label: event.payload.subagent_type || id }],
      );
      setItems((current) => {
        const key = `${event.runId}:${id}`;
        const targetId = subagentAssistantItemIds.current.get(key) ?? assistantTargetMessageId(current, event.runId, id);
        subagentAssistantItemIds.current.set(key, targetId);
        subagentAssistantItemSeen.current.add(key);
        if (!current.some((item) => item.id === targetId)) {
          return [...current, { id: targetId, kind: 'message', role: 'assistant', content: text, subagentId: id }];
        }
        return current.map((item) =>
          item.id === targetId && item.kind === 'message'
            ? { ...item, content: (item.showingThinking ? '' : item.content) + text, showingThinking: false }
            : item,
        );
      });
      return;
    }

    if (event.type === 'subagent.tool_started') {
      assistantItemId.current = null;
      const id = subagentId(event);
      if (id) {
        subagentAssistantItemIds.current.delete(`${event.runId}:${id}`);
      }
      setItems((current) => [
        ...current,
        {
          id: event.payload.tool_call_id || `${event.runId}-${current.length}`,
          kind: 'tool',
          toolCallId: event.payload.tool_call_id || `${event.runId}-${current.length}`,
          name: event.payload.name || 'tool',
          status: 'running',
          arguments: event.payload.args || {},
          subagentId: id,
        },
      ]);
      return;
    }

    if (event.type === 'subagent.tool_completed' || event.type === 'subagent.tool_cancelled') {
      assistantItemId.current = null;
      const id = subagentId(event);
      if (!id) {
        return;
      }
      subagentAssistantItemIds.current.delete(`${event.runId}:${id}`);
      setItems((current) => {
        const targetIndex = findToolItemIndex(current, event.payload.tool_call_id, event.payload.name, { subagentId: id });
        if (targetIndex < 0) {
          return current;
        }
        return current.map((item, index) =>
          index === targetIndex && item.kind === 'tool'
            ? { ...item, status: event.type === 'subagent.tool_cancelled' ? 'cancelled' : toolStatusFromResult(event.payload.output), resultSummary: event.payload.output, subagentId: id }
            : item,
        );
      });
      return;
    }

    if (event.type === 'subagent.completed' || event.type === 'subagent.cancelled') {
      assistantItemId.current = null;
      const id = subagentId(event);
      const summary = event.payload.summary || '';
      const hadSubagentAssistant = id ? subagentAssistantItemSeen.current.has(`${event.runId}:${id}`) : false;
      if (id) {
        subagentAssistantItemIds.current.delete(`${event.runId}:${id}`);
        subagentAssistantItemSeen.current.delete(`${event.runId}:${id}`);
      }
      setItems((current) => [
        ...current,
        ...(id && summary && !hadSubagentAssistant
          ? [{ id: `assistant-${event.runId}-${id}-summary`, kind: 'message' as const, role: 'assistant' as const, content: summary, subagentId: id }]
          : []),
        {
          id: `${event.runId}-${id}-${event.type === 'subagent.cancelled' ? 'cancelled' : 'done'}`,
          kind: 'status',
          text: event.type === 'subagent.cancelled' ? 'Subagent 已中断' : 'Subagent 已完成',
          tone: event.type === 'subagent.cancelled' ? 'error' : undefined,
          subagentId: id,
        },
      ]);
      return;
    }

    if (event.type === 'runtime.auto_compact_start') {
      setCompressing(true);
      setItems((current) => [...current, { id: `${event.runId}-compact-start`, kind: 'status', text: '正在压缩上下文...', tone: 'muted' }]);
      return;
    }

    if (event.type === 'runtime.token_usage') {
      const p = event.payload as TokenUsagePayload;
      setContextUsage({
        input: p.input_tokens || 0,
        output: p.output_tokens || 0,
        cacheRead: p.cache_read_input_tokens || 0,
        contextWindow: p.context_window || 0,
        tokensLeft: p.tokens_left || 0,
        tokensLeftPercent: p.tokens_left_percent || 0,
      });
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
        },
      ]);
      return;
    }

    if (event.type === 'run.retrying') {
      assistantItemId.current = null;
      setItems((current) => [
        ...current,
        { id: `${event.runId}-retry-${event.attempt}`, kind: 'status', text: `正在重试：${event.message}`, tone: 'muted' },
      ]);
      return;
    }

    if (event.type === 'run.failed') {
      assistantItemId.current = null;
      setRunning(false);
      setCancelling(false);
      eventSource.current?.close();
      eventSource.current = null;
      eventSourceRunId.current = null;
      eventSourceConversationId.current = null;
      setItems((current) => [...current, { id: `${event.runId}-failed`, kind: 'status', text: event.error, tone: 'error' }]);
      return;
    }

    if (event.type === 'run.completed' || event.type === 'run.cancelled') {
      assistantItemId.current = null;
      setRunning(false);
      setCancelling(false);
      eventSource.current?.close();
      eventSource.current = null;
      eventSourceRunId.current = null;
      eventSourceConversationId.current = null;
      if (event.type === 'run.cancelled') {
        setItems((current) =>
          current.map((item) =>
            item.kind === 'tool' && item.status === 'running'
              ? { ...item, status: 'cancelled', resultSummary: item.resultSummary || '已中断' }
              : item,
          ),
        );
      }
      refreshConversations().catch(() => undefined);
    }
  }

  function connectRunEvents(runId: string, conversationId: string, after = 0) {
    if (eventSource.current && eventSourceRunId.current === runId && eventSourceConversationId.current === conversationId) {
      return;
    }

    eventSource.current?.close();
    const source = openRunEvents(runId, after);
    eventSource.current = source;
    eventSourceRunId.current = runId;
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
    let conversationId = activeId;
    if (!conversationId) {
      const conversation = await createConversation('main', defaultWorkspacePath);
      conversationId = conversation.id;
      await refreshConversations(conversation.id);
      await refreshWorkspaceOptions();
    }
    const message = running
      ? await createPendingInput(conversationId, text, attachments)
      : await createMessage(conversationId, text, attachments);
    setItems((current) => [...current, messageToItem(message)]);
    if (running) {
      return;
    }
    assistantItemId.current = null;
    subagentAssistantItemIds.current.clear();
    subagentAssistantItemSeen.current.clear();
    const selectedModel = sessionModelName.trim();
    const selectedEffort = sessionReasoningEffort.trim();
    const run = await createRun(conversationId, message.id, selectedModel, selectedEffort, toolPermissionMode);
    setConversations((current) =>
      current.map((conversation) =>
        conversation.id === conversationId
          ? { ...conversation, modelName: selectedModel, reasoningEffort: selectedEffort }
          : conversation,
      ),
    );
    setRunning(true);
    setCancelling(false);
    connectRunEvents(run.id, conversationId);
  }

  async function interruptRun() {
    const runId = eventSourceRunId.current;
    if (!runId || cancelling) {
      return;
    }
    setError(null);
    setCancelling(true);
    try {
      await cancelRun(runId);
    } catch (caught) {
      setCancelling(false);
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

  async function loadAllModels() {
    if (modelOptionsLoading) {
      return;
    }
    setModelOptionsLoading(true);
    try {
      const models = await listAllModelOptions();
      setFetchedModelOptions(models.map((model) => model.id).filter(Boolean));
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : String(caught));
    } finally {
      setModelOptionsLoading(false);
    }
  }

  const activeConversation = useMemo(
    () => conversations.find((conversation) => conversation.id === activeId) ?? null,
    [activeId, conversations],
  );
  const modelOptions = useMemo(() => {
    const options = new Set<string>();
    const defaultModel = defaultSessionModel(modelSettings);
    if (defaultModel) {
      options.add(defaultModel);
    }
    if (sessionModelName) {
      options.add(sessionModelName);
    }
    for (const option of fetchedModelOptions) {
      options.add(option);
    }
    for (const option of savedSessionModels(modelSettings)) {
      options.add(option);
    }
    for (const conversation of conversations) {
      if (conversation.modelName) {
        options.add(conversation.modelName);
      }
    }
    return [...options];
  }, [conversations, fetchedModelOptions, modelSettings, sessionModelName]);
  const visibleItems = useMemo(
    () =>
      activeSubagentId === 'main'
        ? items.filter((item) => !('subagentId' in item) || !item.subagentId)
        : items.filter((item) => 'subagentId' in item && item.subagentId === activeSubagentId),
    [activeSubagentId, items],
  );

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

  return (
    <div className={sidebarCollapsed ? 'app-shell sidebar-collapsed' : 'app-shell'} style={{ '--sidebar-width': `${sidebarWidth}px` } as CSSProperties}>
      {!sidebarCollapsed && (
        <ConversationList
          conversations={conversations}
          workspaceOptions={workspaceOptions}
          activeId={activeId}
          onCreate={() => setNewConversationOpen(true)}
          onSelect={selectConversation}
          onDelete={(conversationId) => deleteConversationById(conversationId).catch((caught) => setError(String(caught)))}
          onOpenSettings={() => setSettingsOpen(true)}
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
        workspaceOptions={workspaceOptions}
        defaultWorkspacePath={defaultWorkspacePath}
        onCancel={() => setNewConversationOpen(false)}
        onCreate={(workspacePath) => startConversation(workspacePath).catch((caught) => setError(String(caught)))}
        onPickDirectory={pickWorkspaceDirectory}
      />
      <main className="workspace">
        <header className="topbar">
          <div className="topbar-title-area">
            <h1
              className="topbar-title"
              title={activeConversation?.title ?? '暂无对话'}
              contentEditable={!running && !!activeConversation}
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
          </div>
          <div className="topbar-actions">
            <span className="app-version" aria-label={`当前版本 ${packageInfo.version}`}>v{packageInfo.version}</span>
            <div className="subagent-switcher">
              <select id="subagent-view" value={activeSubagentId} onChange={(event) => setActiveSubagentId(event.target.value)}>
                <option value="main">主会话</option>
                {subagents.map((subagent) => (
                  <option key={subagent.id} value={subagent.id}>
                    {subagent.label} · {subagent.id}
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
          running={running}
          workspacePath={activeConversation?.workspacePath ?? defaultWorkspacePath}
          modelName={sessionModelName}
          reasoningEffort={sessionReasoningEffort}
          toolPermissionMode={toolPermissionMode}
          pendingPermissions={pendingPermissions}
          contextUsage={contextUsage}
          modelOptions={modelOptions}
          modelOptionsLoading={modelOptionsLoading}
          onModelChange={setSessionModelName}
          onLoadModelOptions={loadAllModels}
          onReasoningEffortChange={setSessionReasoningEffort}
          onToolPermissionModeChange={setToolPermissionMode}
          onApprovePermission={approveToolPermission}
          onRejectPermission={rejectToolPermission}
          onCancel={interruptRun}
          onSubmit={sendMessage}
        />
      </main>
      <SettingsPanel
        open={settingsOpen}
        theme={theme}
        chatFontSize={chatFontSize}
        onThemeChange={setTheme}
        onChatFontSizeChange={setChatFontSize}
        onClose={() => setSettingsOpen(false)}
        onSaved={(settings) => {
          setModelSettings(settings);
          setSessionModelName((current) => current || defaultSessionModel(settings));
        }}
      />
    </div>
  );
}

export default App;
