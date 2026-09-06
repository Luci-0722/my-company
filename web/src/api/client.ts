import { DEFAULT_CONVERSATION_TURN_LIMIT, conversationRequestPath, type LoadConversationOptions } from '../conversationPagination';
import type { AgentSettings, AgentToolboxConfig, ChairmanTodo, ChairmanTodoPriority, ChairmanTodoStatus, ChannelConnection, CompanySettings, Conversation, ConversationAgent, Employee, EmployeeRuntimeConfig, LoadConversationPayload, LocalFileAttachment, McpSettings, McpServerSettings, Message, MessageAttachment, MessageNoticeScope, MessageNoticeStatus, MessageNoticeSummary, MessageNoticeTargetType, ModelOption, ModelSettings, OpenAICodexLogin, OpenAICodexModel, OpenAICodexStatus, PermissionRecord, PermissionSummary, PluginCenterPayload, PluginInstallation, PluginMention, PluginMentionCatalog, ProjectFileReferencePayload, ProjectFilesPayload, ProjectGitActionPayload, ProjectGitCommit, ProjectStatus, ProjectTerminalRunPayload, ProviderSettings, ProxySettings, ReminderTask, ReminderTaskStatus, SkillMarketItem, SkillOption, TeamAgentConfig, TeamSettings, TeamTask, TeamTaskDetail, TeamTaskPriority, TeamTaskStatus, TextToSpeechSettings, ToolOption, ToolPermissionMode, TranscriptionSettings, WebSearchSettings, WorkspaceOption } from '../types/events';

const API_BASE = import.meta.env?.VITE_NOCODE_API_BASE ?? '';

async function request<T>(path: string, options?: RequestInit): Promise<T> {
  const headers = new Headers(options?.headers ?? {});
  if (!(options?.body instanceof FormData) && !headers.has('content-type')) {
    headers.set('content-type', 'application/json');
  }
  const response = await fetch(`${API_BASE}${path}`, {
    ...options,
    headers,
  });
  if (!response.ok) {
    const text = await response.text();
    let message = text || `Request failed: ${response.status}`;
    try {
      const payload = JSON.parse(text) as { error?: string };
      message = payload.error || message;
    } catch {
      // 后端有些错误不是 JSON，保留原始响应文本。
    }
    throw new Error(message);
  }
  return response.json() as Promise<T>;
}

export async function listConversations(): Promise<Conversation[]> {
  const payload = await request<{ conversations: Conversation[] }>('/api/conversations');
  return payload.conversations;
}

export async function listArchivedConversations(): Promise<Conversation[]> {
  const payload = await request<{ conversations: Conversation[] }>('/api/conversations?archived=only');
  return payload.conversations;
}

export async function listCompanyActiveRunConversationIDs(): Promise<string[]> {
  const payload = await request<{ conversationIds: string[] }>('/api/company/active-runs');
  return payload.conversationIds;
}

export async function loadAgentSettings(): Promise<AgentSettings> {
  const payload = await request<{ settings: AgentSettings }>('/api/settings/agents');
  return payload.settings;
}

export async function loadDefaultAgentSettings(): Promise<AgentSettings> {
  const payload = await request<{ settings: AgentSettings }>('/api/settings/agents/defaults');
  return payload.settings;
}

export async function saveAgentSettings(settings: AgentSettings): Promise<AgentSettings> {
  const payload = await request<{ settings: AgentSettings }>('/api/settings/agents', {
    method: 'PUT',
    body: JSON.stringify(settings),
  });
  return payload.settings;
}

export async function loadTeamSettings(): Promise<TeamSettings> {
  const payload = await request<{ settings: TeamSettings }>('/api/settings/teams');
  return payload.settings;
}

export async function loadDefaultTeamSettings(): Promise<TeamSettings> {
  const payload = await request<{ settings: TeamSettings }>('/api/settings/teams/defaults');
  return payload.settings;
}

export async function saveTeamSettings(settings: TeamSettings): Promise<TeamSettings> {
  const payload = await request<{ settings: TeamSettings }>('/api/settings/teams', {
    method: 'PUT',
    body: JSON.stringify(settings),
  });
  return payload.settings;
}

export async function loadCompanySettings(): Promise<CompanySettings> {
  const payload = await request<{ settings: CompanySettings }>('/api/settings/company');
  return payload.settings;
}

export async function saveCompanySettings(settings: CompanySettings): Promise<CompanySettings> {
  const payload = await request<{ settings: CompanySettings }>('/api/settings/company', {
    method: 'PUT',
    body: JSON.stringify(settings),
  });
  return payload.settings;
}

export type LongMemoryOverview = {
  enabled: boolean;
  extractionRunning: boolean;
  activeGeneration?: string;
  lastPublishedAt?: string;
  phase2Status: string;
  lastError?: string;
  retryAfter?: string;
  attemptCount: number;
  rolloutCount: number;
  projectCount: number;
  summaryTokens: number;
  summaryBudget: number;
};

export type LongMemoryFile = {
  path: string;
  bytes: number;
};

export type LongMemoryPayload = {
  overview: LongMemoryOverview;
  files: LongMemoryFile[] | null;
};

export type LongMemorySearchMatch = {
  path: string;
  lineStart: number;
  lineEnd: number;
  snippet: string;
  sourceRolloutIds?: string[];
};

export type LongMemoryAgentSessionEvent = {
  sequence: number;
  type: string;
  iteration?: number;
  text?: string;
  toolCallId?: string;
  toolName?: string;
  arguments?: Record<string, unknown>;
  isError?: boolean;
  createdAt: string;
};

export type LongMemoryAgentSession = {
  id: string;
  status: string;
  model: string;
  startedAt: string;
  finishedAt?: string;
  iterations: number;
  toolCalls: number;
  compactions: number;
  error?: string;
  events: LongMemoryAgentSessionEvent[] | null;
};

export async function loadLongMemoryOverview(): Promise<LongMemoryPayload> {
  return request<LongMemoryPayload>('/api/company/long-memory');
}

export async function startLongMemoryExtraction(): Promise<{ started: boolean; running: boolean }> {
  return request<{ started: boolean; running: boolean }>('/api/company/long-memory/extract', { method: 'POST' });
}

export type LongMemoryModelSettings = {
  enabled: boolean;
  extractModelName: string;
  consolidationModelName: string;
};

export async function saveLongMemoryModels(settings: Partial<Pick<LongMemoryModelSettings, 'extractModelName' | 'consolidationModelName'>>): Promise<LongMemoryModelSettings> {
  const payload = await request<{ settings: LongMemoryModelSettings }>('/api/company/long-memory/settings', {
    method: 'PATCH',
    body: JSON.stringify(settings),
  });
  return payload.settings;
}

export async function loadLongMemoryAgentSession(): Promise<LongMemoryAgentSession | null> {
  const payload = await request<{ session: LongMemoryAgentSession | null }>('/api/company/long-memory/agent-session');
  return payload.session;
}

export async function readLongMemoryFile(path: string): Promise<string> {
  const query = new URLSearchParams({ path });
  const payload = await request<{ path: string; content: string }>(`/api/company/long-memory/file?${query.toString()}`);
  return payload.content;
}

export async function searchLongMemory(queryText: string, path = '', limit = 12): Promise<LongMemorySearchMatch[]> {
  const query = new URLSearchParams({ q: queryText, limit: String(limit) });
  if (path) query.set('path', path);
  const payload = await request<{ matches: LongMemorySearchMatch[] | null }>(`/api/company/long-memory/search?${query.toString()}`);
  return payload.matches || [];
}

export async function updateCompanyName(name: string): Promise<CompanySettings> {
  const payload = await request<{ settings: CompanySettings }>('/api/settings/company/name', {
    method: 'PATCH',
    body: JSON.stringify({ name }),
  });
  return payload.settings;
}

export async function updateCompanyOwnerAppearance(appearance: string): Promise<CompanySettings> {
  const payload = await request<{ settings: CompanySettings }>('/api/settings/company/owner/appearance', {
    method: 'PATCH',
    body: JSON.stringify({ appearance }),
  });
  return payload.settings;
}

export async function generateAssistantProfile(workspacePath: string): Promise<{ settings: CompanySettings; conversation: Conversation }> {
  return request<{ settings: CompanySettings; conversation: Conversation }>('/api/settings/company/assistant/generate', {
    method: 'POST',
    body: JSON.stringify({ workspace_path: workspacePath }),
  });
}

export type ChairmanTodoInput = {
  title: string;
  detail?: string;
  status?: ChairmanTodoStatus;
  priority?: ChairmanTodoPriority;
  assigneeEmployeeId?: string;
  relatedConversationId?: string;
  relatedEmployeeId?: string;
  tags?: string[];
  dueAt?: string;
};

export type ChairmanTodoUpdate = Partial<ChairmanTodoInput>;

export function chairmanTodoListFromPayload(payload: { todos?: ChairmanTodo[] | null }): ChairmanTodo[] {
  return Array.isArray(payload.todos) ? payload.todos : [];
}

export async function listChairmanTodos(params: { status?: ChairmanTodoStatus | 'all'; priority?: ChairmanTodoPriority | 'all'; assigneeEmployeeId?: string; includeArchived?: boolean } = {}): Promise<ChairmanTodo[]> {
  const query = new URLSearchParams();
  if (params.status && params.status !== 'all') query.set('status', params.status);
  if (params.priority && params.priority !== 'all') query.set('priority', params.priority);
  if (params.assigneeEmployeeId?.trim()) query.set('assigneeEmployeeId', params.assigneeEmployeeId.trim());
  if (params.includeArchived) query.set('includeArchived', 'true');
  const suffix = query.toString() ? `?${query.toString()}` : '';
  const payload = await request<{ todos: ChairmanTodo[] | null }>(`/api/chairman-todos${suffix}`);
  return chairmanTodoListFromPayload(payload);
}

export async function createChairmanTodo(input: ChairmanTodoInput): Promise<ChairmanTodo> {
  const payload = await request<{ todo: ChairmanTodo }>('/api/chairman-todos', {
    method: 'POST',
    body: JSON.stringify(input),
  });
  return payload.todo;
}

export async function updateChairmanTodo(id: string, input: ChairmanTodoUpdate): Promise<ChairmanTodo> {
  const payload = await request<{ todo: ChairmanTodo }>(`/api/chairman-todos/${encodeURIComponent(id)}`, {
    method: 'PATCH',
    body: JSON.stringify(input),
  });
  return payload.todo;
}

export async function archiveChairmanTodo(id: string): Promise<ChairmanTodo> {
  const payload = await request<{ todo: ChairmanTodo }>(`/api/chairman-todos/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  });
  return payload.todo;
}

export type TeamTaskCreateInput = {
  teamId?: string;
  parentTaskId?: string;
  dependencyTaskIds?: string[];
  title: string;
  detail?: string;
  acceptanceCriteria: string;
  priority?: TeamTaskPriority;
  assigneeEmployeeId?: string;
  collaboratorEmployeeIds?: string[];
  dueAt?: string;
};

export type TeamTaskActionInput = {
  expectedRevision: number;
  assigneeEmployeeId?: string;
  resultSummary?: string;
  verificationEvidence?: string[];
  blocker?: string;
  feedback?: string;
};

function teamTaskBasePath(conversationId?: string) {
  return conversationId
    ? `/api/conversations/${encodeURIComponent(conversationId)}/team-tasks`
    : '/api/company/team-tasks';
}

export async function listTeamTasks(conversationId?: string, params: { status?: TeamTaskStatus; teamId?: string; includeArchived?: boolean } = {}): Promise<TeamTask[]> {
  const query = new URLSearchParams();
  if (params.status) query.set('status', params.status);
  if (params.teamId) query.set('teamId', params.teamId);
  if (params.includeArchived) query.set('includeArchived', 'true');
  const suffix = query.toString() ? `?${query.toString()}` : '';
  const payload = await request<{ tasks?: TeamTask[] | null }>(`${teamTaskBasePath(conversationId)}${suffix}`);
  return Array.isArray(payload.tasks) ? payload.tasks : [];
}

export async function getTeamTask(id: string, conversationId?: string): Promise<TeamTaskDetail> {
  const payload = await request<{ task: TeamTaskDetail }>(`${teamTaskBasePath(conversationId)}/${encodeURIComponent(id)}`);
  return { ...payload.task, plans: Array.isArray(payload.task.plans) ? payload.task.plans : [] };
}

export async function createTeamTask(input: TeamTaskCreateInput, conversationId?: string): Promise<TeamTask> {
  const payload = await request<{ task: TeamTask }>(teamTaskBasePath(conversationId), { method: 'POST', body: JSON.stringify(input) });
  return payload.task;
}

export async function updateTeamTask(id: string, input: Partial<TeamTaskCreateInput> & { expectedRevision: number }, conversationId?: string): Promise<TeamTask> {
  const payload = await request<{ task: TeamTask }>(`${teamTaskBasePath(conversationId)}/${encodeURIComponent(id)}`, { method: 'PATCH', body: JSON.stringify(input) });
  return payload.task;
}

export async function actOnTeamTask(id: string, action: 'claim' | 'assign' | 'submit' | 'accept' | 'reject' | 'resume' | 'block' | 'cancel' | 'archive' | 'retry_dispatch', input: TeamTaskActionInput, conversationId?: string): Promise<TeamTask> {
  const payload = await request<{ task: TeamTask }>(`${teamTaskBasePath(conversationId)}/${encodeURIComponent(id)}/${action}`, { method: 'POST', body: JSON.stringify(input) });
  return payload.task;
}

export function openTeamTaskEvents(): EventSource {
  return new EventSource(`${API_BASE}/api/team-tasks/events`);
}

export function reminderTaskListFromPayload(payload: { reminders?: ReminderTask[] | null }): ReminderTask[] {
  return Array.isArray(payload.reminders) ? payload.reminders : [];
}

export type ReminderTaskCreateInput = {
  message: string;
  targetEmployeeId: string;
  scheduleType: 'interval' | 'cron';
  intervalSeconds?: number;
  cronExpression?: string;
  timeZone?: string;
  repeatCount: number;
};

export async function createReminderTask(input: ReminderTaskCreateInput): Promise<ReminderTask> {
  const payload = await request<{ reminder: ReminderTask }>('/api/reminders', {
    method: 'POST',
    body: JSON.stringify(input),
  });
  return payload.reminder;
}

export async function listReminderTasks(params: { status?: ReminderTaskStatus | 'all'; conversationId?: string; targetAgentId?: string; targetEmployeeId?: string; includeArchived?: boolean } = {}): Promise<ReminderTask[]> {
  const query = new URLSearchParams();
  if (params.status && params.status !== 'all') query.set('status', params.status);
  if (params.conversationId?.trim()) query.set('conversationId', params.conversationId.trim());
  if (params.targetAgentId?.trim()) query.set('targetAgentId', params.targetAgentId.trim());
  if (params.targetEmployeeId?.trim()) query.set('targetEmployeeId', params.targetEmployeeId.trim());
  if (params.includeArchived) query.set('includeArchived', 'true');
  const suffix = query.toString() ? `?${query.toString()}` : '';
  const payload = await request<{ reminders: ReminderTask[] | null }>(`/api/reminders${suffix}`);
  return reminderTaskListFromPayload(payload);
}

async function updateReminderTaskAction(id: string, action: 'cancel' | 'pause' | 'resume' | 'archive'): Promise<ReminderTask> {
  const payload = await request<{ reminder: ReminderTask }>(`/api/reminders/${encodeURIComponent(id)}/${action}`, {
    method: 'POST',
  });
  return payload.reminder;
}

export function cancelReminderTask(id: string): Promise<ReminderTask> {
  return updateReminderTaskAction(id, 'cancel');
}

export function pauseReminderTask(id: string): Promise<ReminderTask> {
  return updateReminderTaskAction(id, 'pause');
}

export function resumeReminderTask(id: string): Promise<ReminderTask> {
  return updateReminderTaskAction(id, 'resume');
}

export function archiveReminderTask(id: string): Promise<ReminderTask> {
  return updateReminderTaskAction(id, 'archive');
}

export async function updateCompanyOfficeWorkspace(conversationId: string, workspacePath: string): Promise<Conversation> {
  const payload = await request<{ conversation: Conversation }>(`/api/conversations/${encodeURIComponent(conversationId)}/workspace`, {
    method: 'PATCH',
    body: JSON.stringify({ workspace_path: workspacePath }),
  });
  return payload.conversation;
}

export async function updateConversationTeam(conversationId: string, agentTypes: TeamAgentConfig[]): Promise<Conversation> {
  const payload = await request<{ conversation: Conversation }>(`/api/conversations/${encodeURIComponent(conversationId)}/team`, {
    method: 'PATCH',
    body: JSON.stringify({ agentTypes }),
  });
  return payload.conversation;
}

export async function updateConversationTeamInfo(conversationId: string, info: { description?: string; collaborationProtocol?: string }): Promise<Conversation> {
  const payload = await request<{ conversation: Conversation }>(`/api/conversations/${encodeURIComponent(conversationId)}/team`, {
    method: 'PATCH',
    body: JSON.stringify(info),
  });
  return payload.conversation;
}

export async function restoreConversationTeam(conversationId: string): Promise<Conversation> {
  const payload = await request<{ conversation: Conversation }>(`/api/conversations/${encodeURIComponent(conversationId)}/team`, {
    method: 'PATCH',
    body: JSON.stringify({ restoreDefaults: true }),
  });
  return payload.conversation;
}

export async function openDesktopPet(): Promise<{ started: boolean; message: string }> {
  return request<{ started: boolean; message: string }>('/api/desktop-pet/open', {
    method: 'POST',
    body: JSON.stringify({}),
  });
}

export async function listToolOptions(): Promise<ToolOption[]> {
  const payload = await request<{ tools: ToolOption[] }>('/api/tools');
  return payload.tools;
}

export async function listEmployees(): Promise<Employee[]> {
  const payload = await request<{ employees: Employee[] }>('/api/employees');
  return payload.employees;
}

export async function updateEmployeeModelConfig(employeeId: string, modelName: string, reasoningEffort: string): Promise<Employee> {
  const payload = await request<{ employee: Employee }>(`/api/employees/${encodeURIComponent(employeeId)}`, {
    method: 'PATCH',
    body: JSON.stringify({ model_name: modelName, reasoning_effort: reasoningEffort }),
  });
  return payload.employee;
}

export async function updateEmployeeName(employeeId: string, name: string): Promise<Employee> {
  const payload = await request<{ employee: Employee }>(`/api/employees/${encodeURIComponent(employeeId)}`, {
    method: 'PATCH',
    body: JSON.stringify({ name }),
  });
  return payload.employee;
}

export async function updateEmployeeAppearance(employeeId: string, appearance: string): Promise<Employee> {
  const payload = await request<{ employee: Employee }>(`/api/employees/${encodeURIComponent(employeeId)}`, {
    method: 'PATCH',
    body: JSON.stringify({ appearance, custom_appearance_image: '' }),
  });
  return payload.employee;
}

export async function updateEmployeeCustomAppearanceImage(employeeId: string, customAppearanceImage: string): Promise<Employee> {
  const payload = await request<{ employee: Employee }>(`/api/employees/${encodeURIComponent(employeeId)}`, {
    method: 'PATCH',
    body: JSON.stringify({ custom_appearance_image: customAppearanceImage }),
  });
  return payload.employee;
}

export async function updateEmployeeGender(employeeId: string, gender: string): Promise<Employee> {
  const payload = await request<{ employee: Employee }>(`/api/employees/${encodeURIComponent(employeeId)}`, {
    method: 'PATCH',
    body: JSON.stringify({ gender }),
  });
  return payload.employee;
}

export async function updateEmployeePersonality(employeeId: string, personality: string): Promise<Employee> {
  const payload = await request<{ employee: Employee }>(`/api/employees/${encodeURIComponent(employeeId)}`, {
    method: 'PATCH',
    body: JSON.stringify({ personality }),
  });
  return payload.employee;
}

export async function updateEmployeeToolbox(employeeId: string, toolboxOverride: AgentToolboxConfig | null): Promise<Employee> {
  const body = toolboxOverride
    ? { toolbox_override: toolboxOverride }
    : { use_default_toolbox: true };
  const payload = await request<{ employee: Employee }>(`/api/employees/${encodeURIComponent(employeeId)}`, {
    method: 'PATCH',
    body: JSON.stringify(body),
  });
  return payload.employee;
}

export async function fireEmployee(employeeId: string): Promise<Employee> {
  const payload = await request<{ employee: Employee }>(`/api/employees/${encodeURIComponent(employeeId)}`, {
    method: 'DELETE',
  });
  return payload.employee;
}

export async function listWorkspaceOptions(): Promise<WorkspaceOption[]> {
  const payload = await request<{ workspaces: WorkspaceOption[] }>('/api/workspace-options');
  return payload.workspaces;
}

export async function loadProjectStatus(workspacePath: string): Promise<ProjectStatus> {
  return request<ProjectStatus>(`/api/project-status?workspace_path=${encodeURIComponent(workspacePath)}`);
}

export async function loadProjectGitCommit(workspacePath: string, hash: string): Promise<ProjectGitCommit> {
  const query = new URLSearchParams({ workspace_path: workspacePath, hash });
  const payload = await request<{ commit: ProjectGitCommit }>(`/api/project-git/commit?${query.toString()}`);
  return payload.commit;
}

export async function switchProjectGitBranch(workspacePath: string, branch: string): Promise<ProjectGitActionPayload> {
  return request<ProjectGitActionPayload>('/api/project-git/switch', {
    method: 'POST',
    body: JSON.stringify({ workspace_path: workspacePath, branch }),
  });
}

export async function commitProjectGitChanges(workspacePath: string, message: string): Promise<ProjectGitActionPayload> {
  return request<ProjectGitActionPayload>('/api/project-git/commit', {
    method: 'POST',
    body: JSON.stringify({ workspace_path: workspacePath, message }),
  });
}

export async function pushProjectGitBranch(workspacePath: string): Promise<ProjectGitActionPayload> {
  return request<ProjectGitActionPayload>('/api/project-git/push', {
    method: 'POST',
    body: JSON.stringify({ workspace_path: workspacePath }),
  });
}

export async function loadProjectFiles(workspacePath: string, path = '.'): Promise<ProjectFilesPayload> {
  const query = new URLSearchParams({ workspace_path: workspacePath, path });
  return request<ProjectFilesPayload>(`/api/project-files?${query.toString()}`);
}

export async function loadProjectFileReference(conversationId: string, path: string, line: number): Promise<ProjectFileReferencePayload> {
  const query = new URLSearchParams({ path, line: String(line) });
  return request<ProjectFileReferencePayload>(`/api/conversations/${encodeURIComponent(conversationId)}/file-reference?${query.toString()}`);
}

export async function createProjectFile(workspacePath: string, path: string, type: 'directory' | 'file', content = ''): Promise<ProjectFilesPayload> {
  return request<ProjectFilesPayload>('/api/project-files', {
    method: 'POST',
    body: JSON.stringify({
      workspace_path: workspacePath,
      path,
      type,
      content,
    }),
  });
}

export async function saveProjectFile(workspacePath: string, path: string, content: string): Promise<ProjectFilesPayload> {
  return request<ProjectFilesPayload>('/api/project-files', {
    method: 'PUT',
    body: JSON.stringify({
      workspace_path: workspacePath,
      path,
      content,
    }),
  });
}

export async function deleteProjectFile(workspacePath: string, path: string): Promise<void> {
  await request<{ deleted: boolean }>('/api/project-files', {
    method: 'DELETE',
    body: JSON.stringify({
      workspace_path: workspacePath,
      path,
    }),
  });
}

export async function runProjectTerminalCommand(workspacePath: string, cwd: string, command: string): Promise<ProjectTerminalRunPayload> {
  return request<ProjectTerminalRunPayload>('/api/project-terminal/run', {
    method: 'POST',
    body: JSON.stringify({
      workspace_path: workspacePath,
      cwd,
      command,
    }),
  });
}

type ProjectTerminalStreamEvent = {
  type?: 'output' | 'done' | 'error';
  output?: string;
  workspacePath?: string;
  cwd?: string;
  absoluteCwd?: string;
  command?: string;
  exitCode?: number;
};

export async function runProjectTerminalCommandStream(
  workspacePath: string,
  cwd: string,
  command: string,
  onOutput: (chunk: string) => void,
): Promise<ProjectTerminalRunPayload> {
  const response = await fetch(`${API_BASE}/api/project-terminal/stream`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({
      workspace_path: workspacePath,
      cwd,
      command,
    }),
  });
  if (!response.ok) {
    const text = await response.text();
    let message = text || `Request failed: ${response.status}`;
    try {
      const payload = JSON.parse(text) as { error?: string };
      message = payload.error || message;
    } catch {
      // 后端有些错误不是 JSON，保留原始响应文本。
    }
    throw new Error(message);
  }
  if (!response.body) {
    throw new Error('当前浏览器不支持终端流式输出');
  }
  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = '';
  let finalPayload: ProjectTerminalRunPayload | null = null;
  while (true) {
    const { value, done } = await reader.read();
    if (value) {
      buffer += decoder.decode(value, { stream: !done });
      const lines = buffer.split('\n');
      buffer = lines.pop() || '';
      for (const line of lines) {
        if (!line.trim()) continue;
        const event = JSON.parse(line) as ProjectTerminalStreamEvent;
        if (event.type === 'output') {
          onOutput(event.output || '');
        } else if (event.type === 'done') {
          finalPayload = {
            workspacePath: event.workspacePath || workspacePath,
            cwd: event.cwd || cwd,
            absoluteCwd: event.absoluteCwd || '',
            command: event.command || command,
            output: event.output || '',
            exitCode: Number(event.exitCode) || 0,
          };
        } else if (event.type === 'error') {
          throw new Error(event.output || '终端执行失败');
        }
      }
    }
    if (done) break;
  }
  buffer += decoder.decode();
  if (buffer.trim()) {
    const event = JSON.parse(buffer) as ProjectTerminalStreamEvent;
    if (event.type === 'done') {
      finalPayload = {
        workspacePath: event.workspacePath || workspacePath,
        cwd: event.cwd || cwd,
        absoluteCwd: event.absoluteCwd || '',
        command: event.command || command,
        output: event.output || '',
        exitCode: Number(event.exitCode) || 0,
      };
    }
  }
  if (!finalPayload) {
    throw new Error('终端执行没有返回结果');
  }
  return finalPayload;
}

export type ChannelSettings = {
  defaultWorkspacePath: string;
  defaultConversationId?: string;
  defaultAgentId?: string;
};

export type CloudNodeBindingStatus = {
  status: 'disconnected' | 'pending' | 'connected' | 'expired';
  online: boolean;
  serverUrl?: string;
  pairingPayload?: string;
  qrUrl?: string;
  expiresAt?: string;
  pollInterval?: number;
  company?: { id: string; name: string };
  node?: { id: string; companyId: string; displayName: string; platform: string; appVersion: string; status: string };
  message: string;
};

export async function loadChannelSettings(): Promise<ChannelSettings> {
  return await request<ChannelSettings>('/api/channels/settings');
}

export async function saveChannelSettings(settings: ChannelSettings): Promise<ChannelSettings> {
  return await request<ChannelSettings>('/api/channels/settings', {
    method: 'PUT',
    body: JSON.stringify(settings),
  });
}

export async function listChannels(): Promise<ChannelConnection[]> {
  const payload = await request<{ channels: ChannelConnection[] }>('/api/channels');
  return payload.channels;
}

export async function connectWeixin(botToken = ''): Promise<ChannelConnection> {
  const payload = await request<{ channel: ChannelConnection }>('/api/channels/weixin/connect', {
    method: 'POST',
    body: JSON.stringify({ bot_token: botToken }),
  });
  return payload.channel;
}

export async function disconnectWeixin(): Promise<ChannelConnection> {
  const payload = await request<{ channel: ChannelConnection }>('/api/channels/weixin/disconnect', {
    method: 'POST',
  });
  return payload.channel;
}

export async function pollWeixinLogin(): Promise<ChannelConnection> {
  const payload = await request<{ channel: ChannelConnection; status: { status: string; message?: string } }>('/api/channels/weixin/poll-login', {
    method: 'POST',
  });
  return payload.channel;
}

export async function loadCloudNodeBinding(): Promise<CloudNodeBindingStatus> {
  return await request<CloudNodeBindingStatus>('/api/cloud/node-binding');
}

export async function startCloudNodeBinding(companyName: string): Promise<CloudNodeBindingStatus> {
  return await request<CloudNodeBindingStatus>('/api/cloud/node-binding', {
    method: 'POST',
    body: JSON.stringify({ companyName }),
  });
}

export async function startCloudNodeDeviceReconnect(): Promise<CloudNodeBindingStatus> {
  return await request<CloudNodeBindingStatus>('/api/cloud/node-binding/device-reconnect', {
    method: 'POST',
  });
}

export async function pollCloudNodeBinding(): Promise<CloudNodeBindingStatus> {
  return await request<CloudNodeBindingStatus>('/api/cloud/node-binding/poll', {
    method: 'POST',
  });
}

export async function listSkills(workspacePath?: string): Promise<SkillOption[]> {
  const query = workspacePath ? `?workspace_path=${encodeURIComponent(workspacePath)}` : '';
  const payload = await request<{ skills: SkillOption[] }>(`/api/skills${query}`);
  return payload.skills;
}

export async function listSkillMarket(query = ''): Promise<SkillMarketItem[]> {
  const params = query.trim() ? `?query=${encodeURIComponent(query.trim())}` : '';
  const payload = await request<{ skills: SkillMarketItem[] }>(`/api/skill-market${params}`);
  return payload.skills;
}

export async function purchaseSkill(slug: string, scope: 'project' | 'company', workspacePath?: string): Promise<{ installed: boolean; path: string; skills: SkillOption[] }> {
  return request<{ installed: boolean; path: string; skills: SkillOption[] }>('/api/skill-market/purchase', {
    method: 'POST',
    body: JSON.stringify({
      slug,
      scope,
      workspace_path: workspacePath || '',
    }),
  });
}

export async function importSkillZip(file: File, scope: 'project' | 'company', workspacePath?: string): Promise<{ imported: boolean; name: string; path: string; skills: SkillOption[] }> {
  const formData = new FormData();
  formData.set('file', file);
  formData.set('scope', scope);
  formData.set('workspace_path', workspacePath || '');
  return request<{ imported: boolean; name: string; path: string; skills: SkillOption[] }>('/api/skills/import', {
    method: 'POST',
    body: formData,
  });
}

export async function deleteSkill(name: string, source: 'project' | 'user', workspacePath?: string): Promise<{ deleted: boolean; skills: SkillOption[] }> {
  return request<{ deleted: boolean; skills: SkillOption[] }>('/api/skills', {
    method: 'DELETE',
    body: JSON.stringify({
      name,
      source,
      workspace_path: workspacePath || '',
    }),
  });
}

export async function pickWorkspaceDirectory(initialPath?: string): Promise<string | null> {
  const payload = await request<{ path: string | null }>('/api/workspace-options/pick-directory', {
    method: 'POST',
    body: JSON.stringify({ initial_path: initialPath }),
  });
  return payload.path;
}

export type ConversationCreationMode = 'empty' | 'template';

export async function createConversation(workspacePath: string | undefined, creationMode: ConversationCreationMode, teamTemplateId?: string, title?: string, workspaceRoots?: string[]): Promise<Conversation> {
  const payload = await request<{ conversation: Conversation }>('/api/conversations', {
    method: 'POST',
    body: JSON.stringify({ creation_mode: creationMode, team_template_id: teamTemplateId, workspace_path: workspacePath, workspace_roots: workspaceRoots, title }),
  });
  return payload.conversation;
}

export type EmployeeDraft = {
  name: string;
  gender: 'male' | 'female';
  appearance: string;
  title: string;
  description: string;
  personality: string;
  role: 'team_leader' | 'employee';
  runtimeConfig: EmployeeRuntimeConfig;
};

export async function loadConversationEmployeeDraft(conversationId: string, templateId = ''): Promise<EmployeeDraft> {
  const query = templateId ? `?template_id=${encodeURIComponent(templateId)}` : '';
  const payload = await request<{ draft: EmployeeDraft }>(`/api/conversations/${encodeURIComponent(conversationId)}/employees/draft${query}`);
  return payload.draft;
}

export type CreateConversationEmployeeInput = {
  source: 'template' | 'custom';
  templateId?: string;
  name: string;
  gender: 'male' | 'female';
  appearance: string;
  title: string;
  description: string;
  personality: string;
  runtimeConfig?: EmployeeRuntimeConfig;
};

export async function createConversationEmployee(conversationId: string, input: CreateConversationEmployeeInput): Promise<{ employee: Employee; participant: ConversationAgent; conversation: Conversation }> {
  return request<{ employee: Employee; participant: ConversationAgent; conversation: Conversation }>(`/api/conversations/${encodeURIComponent(conversationId)}/employees`, {
    method: 'POST',
    body: JSON.stringify({
      source: input.source,
      template_id: input.templateId,
      name: input.name,
      gender: input.gender,
      appearance: input.appearance,
      title: input.title,
      description: input.description,
      personality: input.personality,
      runtime_config: input.runtimeConfig,
    }),
  });
}

export async function archiveConversation(conversationId: string): Promise<Conversation> {
  const payload = await request<{ conversation: Conversation }>(`/api/conversations/${conversationId}/archive`, {
    method: 'POST',
  });
  return payload.conversation;
}

export async function restoreArchivedConversation(conversationId: string): Promise<Conversation> {
  const payload = await request<{ conversation: Conversation }>(`/api/conversations/${conversationId}/restore`, {
    method: 'POST',
  });
  return payload.conversation;
}

export async function deleteConversation(conversationId: string): Promise<void> {
	await request<{ status: string }>(`/api/conversations/${conversationId}`, {
    method: 'DELETE',
  });
}

export async function loadMessageNoticeSummary(): Promise<MessageNoticeSummary> {
  const payload = await request<{ summary: MessageNoticeSummary }>('/api/message-notices/summary');
  return payload.summary;
}

export async function markMessageNoticesRead(filter: {
  ids?: string[];
  status?: MessageNoticeStatus;
  scope?: MessageNoticeScope;
  conversationId?: string;
  runId?: string;
  agentId?: string;
  employeeId?: string;
  targetType?: MessageNoticeTargetType;
  targetId?: string;
}): Promise<number> {
  const payload = await request<{ updated: number }>('/api/message-notices/read', {
    method: 'POST',
    body: JSON.stringify({
      ids: filter.ids || [],
      status: filter.status || '',
      scope: filter.scope || '',
      conversation_id: filter.conversationId || '',
      run_id: filter.runId || '',
      agent_id: filter.agentId || '',
      employee_id: filter.employeeId || '',
      target_type: filter.targetType || '',
      target_id: filter.targetId || '',
    }),
  });
  return payload.updated;
}

export async function renameConversation(conversationId: string, title: string): Promise<Conversation> {
  const payload = await request<{ conversation: Conversation }>(`/api/conversations/${conversationId}`, {
    method: 'PATCH',
    body: JSON.stringify({ title }),
  });
  return payload.conversation;
}

export async function updateConversationSidebarOrder(conversationIds: string[]): Promise<Conversation[]> {
  const payload = await request<{ conversations: Conversation[] }>('/api/conversations/sidebar-order', {
    method: 'PUT',
    body: JSON.stringify({ conversationIds }),
  });
  return payload.conversations;
}

export async function loadConversation(conversationId: string, options: LoadConversationOptions = { turnLimit: DEFAULT_CONVERSATION_TURN_LIMIT }): Promise<LoadConversationPayload> {
  const turnLimit = options.turnLimit ?? DEFAULT_CONVERSATION_TURN_LIMIT;
  return request(conversationRequestPath(conversationId, { ...options, turnLimit }));
}

export async function createMessage(
  conversationId: string,
  agentId: string,
  content: string,
  attachments: MessageAttachment[] = [],
  reasoningEffort = '',
  toolPermissionMode: ToolPermissionMode = 'full_access',
  pluginMentions: PluginMention[] = [],
  diagnostics: { capture: 'summary' | 'detail' } = { capture: 'summary' },
): Promise<{ message: Message; run?: { id: string; status: string; agentId: string } }> {
  return request<{ message: Message; run?: { id: string; status: string; agentId: string } }>(`/api/conversations/${conversationId}/messages`, {
    method: 'POST',
    body: JSON.stringify({
      content,
      agent_id: agentId,
      reasoning_effort: reasoningEffort,
      tool_permission_mode: toolPermissionMode,
      plugin_mentions: pluginMentions,
      diagnostics,
      attachments: attachments.map(messageAttachmentRequest),
    }),
  });
}

export async function transcribeAudio(audio: Blob): Promise<string> {
  const form = new FormData();
  form.append('audio', audio, 'voice.wav');
  const payload = await request<{ text: string }>('/api/audio/transcriptions', {
    method: 'POST',
    body: form,
  });
  return payload.text;
}

export function streamingTranscriptionSocketURL() {
  const endpoint = new URL(`${API_BASE}/api/audio/transcriptions/stream`, window.location.href);
  endpoint.protocol = endpoint.protocol === 'https:' ? 'wss:' : 'ws:';
  return endpoint.toString();
}

export async function createPendingInput(conversationId: string, agentId: string, content: string, attachments: MessageAttachment[] = [], reasoningEffort = '', toolPermissionMode: ToolPermissionMode = 'full_access', pluginMentions: PluginMention[] = [], diagnostics: { capture: 'summary' | 'detail' } = { capture: 'summary' }): Promise<Message> {
  const payload = await request<{ message: Message }>(`/api/conversations/${conversationId}/pending-inputs`, {
    method: 'POST',
    body: JSON.stringify({
      content,
      agent_id: agentId,
      reasoning_effort: reasoningEffort,
      tool_permission_mode: toolPermissionMode,
      plugin_mentions: pluginMentions,
      diagnostics,
      attachments: attachments.map(messageAttachmentRequest),
    }),
  });
  return payload.message;
}

/**
 * rewriteTurn 重写一条已中断（cancelled）的本地用户消息轮次。
 * 后端按 POST /api/conversations/{conversationId}/turns/{turnId}/rewrite 约定接入。
 * 成功后旧 turn 被替换，新消息进入运行态。原附件与插件引用一并保留提交。
 */
export async function rewriteTurn(
  conversationId: string,
  turnId: string,
  content: string,
  pluginMentions: PluginMention[] = [],
  attachments: MessageAttachment[] = [],
): Promise<{ message: Message; run?: { id: string; status: string; agentId: string } }> {
  return request<{ message: Message; run?: { id: string; status: string; agentId: string } }>(
    `/api/conversations/${conversationId}/turns/${turnId}/rewrite`,
    {
      method: 'POST',
      body: JSON.stringify({
        content,
        plugin_mentions: pluginMentions,
        attachments: attachments.map(messageAttachmentRequest),
      }),
    },
  );
}

function messageAttachmentRequest(attachment: MessageAttachment) {
  if (attachment.type === 'local_file') {
    return {
      type: attachment.type,
      path: attachment.path,
      name: attachment.name,
      sizeBytes: attachment.sizeBytes,
    };
  }
  return {
    type: attachment.type,
    mimeType: attachment.mimeType,
    dataUrl: attachment.dataUrl,
    name: attachment.name,
    sizeBytes: attachment.sizeBytes,
  };
}

export async function readDesktopClipboardFiles(): Promise<{ supported: boolean; files: LocalFileAttachment[] }> {
  const payload = await request<{ supported: boolean; files: LocalFileAttachment[] }>('/api/desktop/clipboard-files', {
    method: 'POST',
    headers: { 'X-MyCompany-Desktop': 'clipboard-files' },
    body: JSON.stringify({}),
  });
  return {
    supported: Boolean(payload.supported),
    files: Array.isArray(payload.files) ? payload.files : [],
  };
}

export async function listPluginMentions(): Promise<PluginMentionCatalog> {
  const payload = await request<PluginMentionCatalog>('/api/plugins/mentions');
  return { plugins: Array.isArray(payload.plugins) ? payload.plugins : [] };
}

export async function createRun(
  conversationId: string,
  agentId: string,
  messageId: string,
  reasoningEffort = '',
  toolPermissionMode: ToolPermissionMode = 'full_access',
): Promise<{ id: string; status: string; agentId: string }> {
  const payload = await request<{ run: { id: string; status: string; agentId: string } }>(`/api/conversations/${conversationId}/runs`, {
    method: 'POST',
    body: JSON.stringify({
      message_id: messageId,
      agent_id: agentId,
      reasoning_effort: reasoningEffort,
      tool_permission_mode: toolPermissionMode,
    }),
  });
  return payload.run;
}

export async function createSelfReviewRun(
  conversationId: string,
  agentId: string,
  reasoningEffort = '',
  prompt = '',
  diagnostics: { capture: 'summary' | 'detail' } = { capture: 'summary' },
): Promise<{ id: string; status: string; agentId: string }> {
  const payload = await request<{ run: { id: string; status: string; agentId: string } }>(`/api/conversations/${conversationId}/self-review`, {
    method: 'POST',
    body: JSON.stringify({
      agent_id: agentId,
      reasoning_effort: reasoningEffort,
      prompt: prompt,
      diagnostics,
    }),
  });
  return payload.run;
}

export async function createContextCompressionRun(
  conversationId: string,
  agentId: string,
  reasoningEffort = '',
  diagnostics: { capture: 'summary' | 'detail' } = { capture: 'summary' },
): Promise<{ id: string; status: string; agentId: string }> {
  const payload = await request<{ run: { id: string; status: string; agentId: string } }>(`/api/conversations/${conversationId}/compress`, {
    method: 'POST',
    body: JSON.stringify({
      agent_id: agentId,
      reasoning_effort: reasoningEffort,
      diagnostics,
    }),
  });
  return payload.run;
}

export async function cancelRun(runId: string): Promise<{ id: string; status: string }> {
  const payload = await request<{ run: { id: string; status: string } }>(`/api/runs/${runId}/cancel`, {
    method: 'POST',
  });
  return payload.run;
}

export async function listPermissions(state: 'pending' | 'handled' = 'pending'): Promise<PermissionRecord[]> {
  const payload = await request<{ permissions: PermissionRecord[] }>(`/api/permissions?state=${state}`);
  return payload.permissions;
}

export async function loadPermissionSummary(): Promise<PermissionSummary> {
  return request<PermissionSummary>('/api/permissions/summary');
}

export async function approvePermission(permissionId: string, scope: 'once' | 'run' = 'once'): Promise<void> {
  await request(`/api/permissions/${permissionId}/approve`, {
    method: 'POST',
    body: JSON.stringify({ scope }),
  });
}

export async function rejectPermission(permissionId: string, reason = '用户拒绝'): Promise<void> {
  await request(`/api/permissions/${permissionId}/reject`, {
    method: 'POST',
    body: JSON.stringify({ reason }),
  });
}

export function openRunEvents(runId: string, after = 0): EventSource {
  return new EventSource(`${API_BASE}/api/runs/${runId}/events?after=${after}`);
}

export function openConversationEvents(conversationId: string, after = 0): EventSource {
  return new EventSource(`${API_BASE}/api/conversations/${conversationId}/events?after=${after}`);
}

export async function loadModelSettings(): Promise<ModelSettings> {
  const payload = await request<{ settings: ModelSettings }>('/api/settings/model');
  return payload.settings;
}

export async function loadTranscriptionSettings(): Promise<TranscriptionSettings> {
  const payload = await request<{ settings: TranscriptionSettings }>('/api/settings/transcription');
  return payload.settings;
}

export async function loadTextToSpeechSettings(): Promise<TextToSpeechSettings> {
  const payload = await request<{ settings: TextToSpeechSettings }>('/api/settings/speech');
  return payload.settings;
}

export async function listAudioDevices(): Promise<{ inputs: Array<{ id: string; name: string }>; outputs: Array<{ id: string; name: string }> }> {
  const payload = await request<{ devices: { inputs: Array<{ id: string; name: string }>; outputs: Array<{ id: string; name: string }> } }>('/api/audio/devices');
  return payload.devices;
}

export async function loadAudioRoutingSettings(): Promise<{ listenInputDeviceId: string; speakOutputDeviceId: string }> {
  const payload = await request<{ settings: { listenInputDeviceId: string; speakOutputDeviceId: string } }>('/api/settings/audio-routing');
  return payload.settings;
}

export async function saveAudioRoutingSettings(settings: { listenInputDeviceId: string; speakOutputDeviceId: string }): Promise<{ listenInputDeviceId: string; speakOutputDeviceId: string }> {
  const payload = await request<{ settings: { listenInputDeviceId: string; speakOutputDeviceId: string } }>('/api/settings/audio-routing', {
    method: 'PUT',
    body: JSON.stringify({
      listen_input_device_id: settings.listenInputDeviceId,
      speak_output_device_id: settings.speakOutputDeviceId,
    }),
  });
  return payload.settings;
}

export async function saveTranscriptionSettings(settings: TranscriptionSettings): Promise<TranscriptionSettings> {
  const payload = await request<{ settings: TranscriptionSettings }>('/api/settings/transcription', {
    method: 'PUT',
    body: JSON.stringify({
      api_key: settings.apiKey,
      workspace_id: settings.workspaceId,
      model: settings.model,
      endpoint: settings.endpoint,
    }),
  });
  return payload.settings;
}

export async function saveTextToSpeechSettings(settings: TextToSpeechSettings): Promise<TextToSpeechSettings> {
  const payload = await request<{ settings: TextToSpeechSettings }>('/api/settings/speech', {
    method: 'PUT',
    body: JSON.stringify({
      api_key: settings.apiKey,
      workspace_id: settings.workspaceId,
      model: settings.model,
      voice: settings.voice,
      language: settings.language,
      instructions: settings.instructions,
      endpoint: settings.endpoint,
      enabled: settings.enabled,
      playback_mode: settings.playbackMode,
      voice_input_mode: settings.voiceInputMode,
      voice_send_mode: settings.voiceSendMode,
    }),
  });
  return payload.settings;
}

export async function fetchModelOptions(providerName: string, baseUrl: string, apiKey: string): Promise<ModelOption[]> {
  const payload = await request<{ models: ModelOption[] }>('/api/settings/models/fetch', {
    method: 'POST',
    body: JSON.stringify({ provider_name: providerName, base_url: baseUrl, api_key: apiKey }),
  });
  return payload.models;
}

export async function listAllModelOptions(): Promise<ModelOption[]> {
  const payload = await request<{ models: ModelOption[] }>('/api/settings/models');
  return payload.models;
}

export async function loadOpenAICodexStatus(): Promise<OpenAICodexStatus> {
  const payload = await request<{ status: OpenAICodexStatus }>('/api/settings/openai-codex/status');
  return payload.status;
}

export async function startOpenAICodexLogin(method: OpenAICodexLogin['method']): Promise<OpenAICodexLogin> {
  const payload = await request<{ login: OpenAICodexLogin }>('/api/settings/openai-codex/login', {
    method: 'POST',
    body: JSON.stringify({ method }),
  });
  return payload.login;
}

export async function pollOpenAICodexLogin(loginId: string): Promise<OpenAICodexLogin> {
  const payload = await request<{ login: OpenAICodexLogin }>(`/api/settings/openai-codex/login/${encodeURIComponent(loginId)}`);
  return payload.login;
}

export async function logoutOpenAICodex(): Promise<OpenAICodexStatus> {
  const payload = await request<{ status: OpenAICodexStatus }>('/api/settings/openai-codex/logout', { method: 'POST' });
  return payload.status;
}

export async function loadOpenAICodexModels(): Promise<{ models: OpenAICodexModel[]; warning?: string }> {
  return request<{ models: OpenAICodexModel[]; warning?: string }>('/api/settings/openai-codex/models');
}

export async function saveModelSettings(
  providerName: string,
  previousProviderName: string,
  baseUrl: string,
  apiKey: string,
  model: string,
  defaultModel: string,
  defaultReasoningEffort: string,
  models: string[],
  providers: ProviderSettings[],
  temperature?: number,
  maxOutputTokens?: number,
): Promise<ModelSettings> {
  const payload = await request<{ settings: ModelSettings }>('/api/settings/model', {
    method: 'PUT',
    body: JSON.stringify({
      provider_name: providerName,
      previous_provider_name: previousProviderName,
      base_url: baseUrl,
      api_key: apiKey,
      model,
      default_model: defaultModel,
      default_reasoning_effort: defaultReasoningEffort,
      models,
      providers,
      temperature,
      max_output_tokens: maxOutputTokens,
    }),
  });
  return payload.settings;
}

export async function deleteModelProvider(providerName: string): Promise<ModelSettings> {
  const payload = await request<{ settings: ModelSettings }>(`/api/settings/model/providers/${encodeURIComponent(providerName)}`, {
    method: 'DELETE',
  });
  return payload.settings;
}

export async function loadProxySettings(): Promise<ProxySettings> {
  const payload = await request<{ settings: ProxySettings }>('/api/settings/proxy');
  return payload.settings;
}

export async function saveProxySettings(http: string, https: string, noProxy: string[]): Promise<ProxySettings> {
  const payload = await request<{ settings: ProxySettings }>('/api/settings/proxy', {
    method: 'PUT',
    body: JSON.stringify({ http, https, no_proxy: noProxy }),
  });
  return payload.settings;
}

export async function loadWebSearchSettings(): Promise<WebSearchSettings> {
  const payload = await request<{ settings: WebSearchSettings }>('/api/settings/web-search');
  return payload.settings;
}

export async function saveWebSearchSettings(settings: WebSearchSettings): Promise<WebSearchSettings> {
  const payload = await request<{ settings: WebSearchSettings }>('/api/settings/web-search', {
    method: 'PUT',
    body: JSON.stringify(settings),
  });
  return payload.settings;
}

export async function revealWebSearchApiKey(provider: WebSearchSettings['provider']): Promise<string> {
  const payload = await request<{ apiKey: string }>('/api/settings/web-search/reveal', {
    method: 'POST',
    body: JSON.stringify({ provider }),
  });
  return payload.apiKey || '';
}

export async function testWebSearchSettings(settings: WebSearchSettings): Promise<void> {
  const providerSettings = settings.providers[settings.provider];
  await request<{ ok: boolean }>('/api/settings/web-search/test', {
    method: 'POST',
    body: JSON.stringify({
      provider: settings.provider,
      apiKey: providerSettings.apiKey || '',
      searchDepth: providerSettings.searchDepth || '',
    }),
  });
}

export async function loadMcpSettings(): Promise<McpSettings> {
  const payload = await request<{ settings: McpSettings }>('/api/settings/mcp');
  return payload.settings;
}

export async function saveMcpSettings(servers: McpServerSettings[]): Promise<McpSettings> {
  const payload = await request<{ settings: McpSettings }>('/api/settings/mcp', {
    method: 'PUT',
    body: JSON.stringify({ servers }),
  });
  return payload.settings;
}

export async function loadPlugins(): Promise<PluginCenterPayload> {
  return request<PluginCenterPayload>('/api/plugins');
}

export async function uninstallPlugin(pluginId: string): Promise<void> {
  await request<{ removed: boolean }>(`/api/plugins/${encodeURIComponent(pluginId)}/install`, { method: 'DELETE' });
}

export async function installOfficialPlugin(pluginId: string): Promise<PluginInstallation> {
  const payload = await request<{ installation: PluginInstallation }>(`/api/plugins/${encodeURIComponent(pluginId)}/install`, { method: 'POST' });
  return payload.installation;
}

export async function importPlugin(file: File): Promise<PluginInstallation> {
  const form = new FormData();
  form.append('file', file);
  const payload = await request<{ installation: PluginInstallation }>('/api/plugins/import', { method: 'POST', body: form });
  return payload.installation;
}
