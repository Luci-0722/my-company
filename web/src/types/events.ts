export type ImageAttachment = {
  id?: string;
  type: 'image';
  mimeType: string;
  dataUrl: string;
  name?: string;
};

export type ToolPermissionMode = 'default' | 'full_access';

export type PendingPermission = {
  request: {
    id: string;
    runId: string;
    toolCall: {
      id: string;
      name: string;
      arguments?: Record<string, unknown>;
    };
    toolSpec: {
      name: string;
      description: string;
      permissionMode: string;
    };
    workspacePath: string;
    createdAt: string;
  };
};

export type Conversation = {
  id: string;
  title: string;
  threadId: string;
  agentType: string;
  workspacePath: string;
  modelName: string;
  reasoningEffort: string;
  createdAt: string;
  updatedAt: string;
};

export type AgentOption = {
  id: string;
  label: string;
  description: string;
};

export type WorkspaceOption = {
  path: string;
  label: string;
};

export type ChannelConnection = {
  id: string;
  label: string;
  status: 'disconnected' | 'pending' | 'connected' | 'error';
  detail: string;
  qrUrl: string;
  qrPayload: string;
  updatedAt: string;
};

export type SkillOption = {
  name: string;
  label: string;
  description: string;
  source: 'project' | 'user' | 'builtin';
  sourceLabel: string;
  userInvocable: boolean;
  disableModelInvocation: boolean;
};

export type Message = {
  id: string;
  conversationId: string;
  role: 'user' | 'assistant';
  content: string;
  attachments: ImageAttachment[];
  createdAt: string;
  runId?: string | null;
};

export type ProviderSettings = {
  name: string;
  baseUrl: string;
  apiKey: string;
  models: string[];
  apiKeyConfigured: boolean;
  enabled: boolean;
};

export type ModelSettings = {
  providerName: string;
  baseUrl: string;
  model: string;
  defaultModel: string;
  apiKey: string;
  apiKeyConfigured: boolean;
  providers: ProviderSettings[];
  temperature: number;
  maxOutputTokens: number;
};

export type ProxySettings = {
  http: string;
  https: string;
  noProxy: string[];
};

export type McpEnvItem = {
  name: string;
  value: string;
};

export type McpServerSettings = {
  name: string;
  type: 'stdio' | 'http' | 'sse';
  command: string;
  url: string;
  args: string[];
  env: McpEnvItem[];
  passEnv: string[];
  bearerTokenEnv: string;
  headers: McpEnvItem[];
  envHeaders: McpEnvItem[];
  cwd: string;
  enabled: boolean;
};

export type McpSettings = {
  servers: McpServerSettings[];
};

export type ModelOption = {
  id: string;
  display_name: string;
  providerName?: string;
  modelId?: string;
};

export type AgentEvent =
  | { type: 'run.started'; runId: string }
  | { type: 'assistant.thinking'; runId: string; text: string }
  | { type: 'assistant.delta'; runId: string; text: string }
  | { type: 'assistant.completed'; runId: string; messageId: string }
  | { type: 'tool.started'; runId: string; toolCallId: string; name: string; arguments: Record<string, unknown> }
  | { type: 'tool.completed'; runId: string; toolCallId: string; name: string; resultSummary: string; isError?: boolean }
  | { type: 'tool.cancelled'; runId: string; toolCallId: string; name: string; resultSummary: string }
  | { type: 'file.changed'; runId: string; toolCallId: string; path: string; changeType: string; summary: string; diff?: string }
  | { type: 'subagent.started'; runId: string; payload: SubagentPayload }
  | { type: 'subagent.thinking'; runId: string; payload: SubagentPayload }
  | { type: 'subagent.delta'; runId: string; payload: SubagentPayload }
  | { type: 'subagent.tool_started'; runId: string; payload: SubagentPayload }
  | { type: 'subagent.tool_completed'; runId: string; payload: SubagentPayload }
  | { type: 'subagent.tool_cancelled'; runId: string; payload: SubagentPayload }
  | { type: 'subagent.completed'; runId: string; payload: SubagentPayload }
  | { type: 'subagent.cancelled'; runId: string; payload: SubagentPayload }
  | { type: 'runtime.auto_compact_start'; runId: string; payload: Record<string, unknown> }
  | { type: 'runtime.auto_compact_done'; runId: string; payload: Record<string, unknown> }
  | { type: 'runtime.auto_compact_failed'; runId: string; payload: Record<string, unknown> }
  | { type: 'runtime.token_usage'; runId: string; payload: TokenUsagePayload }
  | { type: 'run.retrying'; runId: string; message: string; attempt: number; maxRetries: number; delay: number }
  | { type: 'run.completed'; runId: string }
  | { type: 'run.cancelled'; runId: string }
  | { type: 'run.failed'; runId: string; error: string };

export type SubagentPayload = {
  parent_tool_call_id?: string;
  subagent_id?: string;
  subagent_type?: string;
  thread_id?: string;
  task?: string;
  name?: string;
  args?: Record<string, unknown>;
  output?: string;
  summary?: string;
  text?: string;
  tool_call_id?: string;
};

export type RunSnapshot = {
  id: string;
  conversationId: string;
  userMessageId: string;
  status: string;
  events: AgentEvent[];
};

export type SubagentView = {
  id: string;
  label: string;
};

export type TimelineItem =
  | { id: string; kind: 'message'; role: 'user' | 'assistant'; content: string; attachments?: ImageAttachment[]; subagentId?: string; thinkingContent?: string; showingThinking?: boolean }
  | { id: string; kind: 'tool'; toolCallId: string; name: string; status: 'running' | 'completed' | 'failed' | 'cancelled'; arguments: Record<string, unknown>; resultSummary?: string; subagentId?: string }
  | { id: string; kind: 'file'; path: string; summary: string; diff?: string; subagentId?: string }
  | { id: string; kind: 'status'; text: string; tone?: 'error' | 'muted'; subagentId?: string };

export type TokenUsagePayload = {
  input_tokens: number;
  output_tokens: number;
  cache_read_input_tokens: number;
  context_window: number;
  tokens_left: number;
  tokens_left_percent: number;
};
