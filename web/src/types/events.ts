export type ImageAttachment = {
  id?: string;
  type: 'image';
  mimeType: string;
  dataUrl: string;
  name?: string;
  sizeBytes?: number;
};

export type LocalFileAttachment = {
  id?: string;
  type: 'local_file';
  path: string;
  name: string;
  sizeBytes: number;
};

export type MessageAttachment = ImageAttachment | LocalFileAttachment;

export type ToolPermissionMode = 'default' | 'full_access';

export type PermissionRecordStatus = 'pending' | 'approved' | 'rejected' | 'cancelled';
export type PermissionGrantScope = 'once' | 'run';

export type PermissionResource = {
  kind: 'tool' | 'filesystem' | 'network';
  tool?: string;
  path?: string;
  access?: 'read' | 'write';
  recursive?: boolean;
  domain?: string;
};

export type PermissionRecord = {
  request: {
    id: string;
    runId: string;
    conversationId?: string;
    agentId?: string;
    toolCall: {
      id: string;
      name: string;
      arguments?: Record<string, unknown>;
    };
    toolSpec: {
      name: string;
      description: string;
      parameters?: Record<string, unknown>;
      permissionMode: string;
    };
    resources?: PermissionResource[];
    justification?: string;
    workspacePath: string;
    createdAt: string;
  };
  status: PermissionRecordStatus;
  reason?: string;
  grantedScope?: PermissionGrantScope;
  resolvedAt?: string;
  context: {
    conversationId?: string;
    conversationTitle?: string;
    agentId?: string;
    agentName?: string;
    employeeId?: string;
    employeeTitle?: string;
    teamName?: string;
    projectName?: string;
  };
};

export type PermissionSummary = {
  pendingCount: number;
};

export type ChairmanTodoStatus = 'pending' | 'in_progress' | 'blocked' | 'completed' | 'archived';

export type ChairmanTodoPriority = 'low' | 'normal' | 'high' | 'urgent';

export type ChairmanTodoSource = 'user' | 'tool';

export type ChairmanTodo = {
  id: string;
  title: string;
  detail?: string;
  status: ChairmanTodoStatus;
  priority: ChairmanTodoPriority;
  assigneeEmployeeId?: string;
  relatedConversationId?: string;
  relatedEmployeeId?: string;
  tags?: string[];
  source: ChairmanTodoSource;
  sourceAgentId?: string;
  sourceEmployeeId?: string;
  dueAt?: string;
  completedAt?: string;
  archivedAt?: string;
  createdAt: string;
  updatedAt: string;
};

export type TeamTaskStatus = 'unclaimed' | 'in_progress' | 'review' | 'blocked' | 'completed' | 'cancelled' | 'archived';
export type TeamTaskPriority = 'low' | 'normal' | 'high' | 'urgent';
export type TeamTaskOrigin = 'chairman' | 'team';
export type TeamTaskDispatchStatus = 'pending' | 'started' | 'failed';

export type TeamTask = {
  id: string;
  teamId: string;
  conversationId: string;
  parentTaskId?: string;
  dependencyTaskIds?: string[];
  title: string;
  detail?: string;
  acceptanceCriteria: string;
  status: TeamTaskStatus;
  priority: TeamTaskPriority;
  assigneeEmployeeId?: string;
  collaboratorEmployeeIds?: string[];
  dueAt?: string;
  resultSummary?: string;
  verificationEvidence?: string[];
  blocker?: string;
  needsChairmanDecision?: boolean;
  origin: TeamTaskOrigin;
  dispatchStatus: TeamTaskDispatchStatus;
  dispatchMessage?: string;
  lastDispatchedAt?: string;
  reviewerNotifiedAt?: string;
  flowReadyNotifiedAt?: string;
  submittedAt?: string;
  completedAt?: string;
  cancelledAt?: string;
  cancelReason?: string;
  archivedAt?: string;
  progress?: TeamTaskProgress;
  revision: number;
  createdAt: string;
  updatedAt: string;
};

export type TeamTaskProgress = {
  completed: number;
  total: number;
  percent: number;
};

export type TeamTaskPlanTodoStatus = 'pending' | 'in_progress' | 'completed' | 'cancelled';

export type TeamTaskPlanTodo = {
  id: string;
  content: string;
  status: TeamTaskPlanTodoStatus;
  note?: string;
  order: number;
  createdAt: string;
  updatedAt: string;
};

export type TeamTaskAgentPlan = {
  taskId: string;
  employeeId: string;
  revision: number;
  todos: TeamTaskPlanTodo[];
  createdAt: string;
  updatedAt: string;
};

export type TeamTaskDetail = TeamTask & {
  plans: TeamTaskAgentPlan[];
};

export type ReminderScheduleType = 'interval' | 'cron';

export type ReminderTaskStatus = 'active' | 'paused' | 'cancelled' | 'completed' | 'archived';

export type ReminderTask = {
  id: string;
  conversationId: string;
  targetAgentId: string;
  targetEmployeeId?: string;
  message: string;
  scheduleType: ReminderScheduleType;
  nextRemindAt: string;
  intervalSeconds?: number;
  cronExpression?: string;
  timeZone?: string;
  repeatCount?: number;
  status: ReminderTaskStatus;
  lastTriggeredAt?: string;
  triggerCount: number;
  createdAt: string;
  updatedAt: string;
};

export type Conversation = {
  id: string;
  groupId?: string;
  teamId?: string;
  kind?: 'team' | 'company';
  title: string;
  nameSource?: 'manual' | 'auto_pending' | 'auto_generated';
  threadId: string;
  team: ConversationTeam;
  participants: ConversationAgent[];
  workspacePath: string;
  workspaceRoots?: string[];
  sidebarOrder?: number;
  archivedAt?: string;
  reasoningEffort: string;
  createdAt: string;
  updatedAt: string;
};

export type ConversationTeam = {
  teamTemplateId: string;
  name: string;
  description?: string;
  collaborationProtocol?: string;
  leaderAgentType: string;
  agentTypes: TeamAgentConfig[];
};

export type ConversationAgent = {
  id: string;
  employeeId?: string;
  type: string;
  name: string;
  title?: string;
  role?: string;
  description?: string;
  joinedAt: string;
  appearance?: string;
  customAppearanceImage?: string;
  gender?: string;
  isLeader?: boolean;
};

export type Employee = {
  id: string;
  sourceTemplateId?: string;
  runtimeConfig?: EmployeeRuntimeConfig;
  participantId: string;
  conversationId: string;
  workspacePath: string;
  teamId: string;
  teamName: string;
  name: string;
  title: string;
  role: string;
  status: string;
  appearance?: string;
  customAppearanceImage?: string;
  gender?: string;
  personality?: string;
  modelName?: string;
  reasoningEffort?: string;
  toolboxOverride?: AgentToolboxConfig | null;
  effectiveToolbox?: AgentToolboxConfig;
  lockedToolNames?: string[];
  description?: string;
  createdAt: string;
  updatedAt: string;
};

export type WorkspaceOption = {
  path: string;
  label: string;
};

export type ProjectGitStatus = {
  available: boolean;
  branch?: string;
  branches?: string[];
  remote?: string;
  upstream?: string;
  ahead?: number;
  behind?: number;
  head?: string;
  dirtyFiles?: number;
  uncommittedChanges?: ProjectGitChange[];
  commits?: ProjectGitCommit[];
};

export type ProjectGitActionPayload = {
  git: ProjectGitStatus;
};

export type ProjectGitReviewSource = 'uncommitted' | 'commit';

export type ProjectGitChange = {
  id: string;
  source: ProjectGitReviewSource;
  path: string;
  summary: string;
  changeType?: string;
  diff?: string;
  commitHash?: string;
  commitTitle?: string;
};

export type ProjectGitCommit = {
  hash: string;
  shortHash: string;
  title: string;
  authoredAt: string;
  changes: ProjectGitChange[];
  changesLoaded?: boolean;
};

export type ProjectStatus = {
  workspace: {
    path: string;
    name: string;
  };
  git: ProjectGitStatus;
};

export type ProjectFileEntry = {
  name: string;
  path: string;
  type: 'directory' | 'file';
  size: number;
  modifiedAt: string;
};

export type ProjectFilesPayload = {
  path: string;
  type: 'directory' | 'file';
  entries?: ProjectFileEntry[];
  size?: number;
  modifiedAt?: string;
  preview?: string;
  truncated?: boolean;
  binary?: boolean;
};

export type WorkspaceFileReference = {
  conversationId: string;
  path: string;
  line: number;
  requestId: number;
};

export type ProjectFileReferencePayload = {
  path: string;
  requestedLine: number;
  totalLines: number;
  startLine: number;
  endLine: number;
  lines: Array<{ number: number; text: string }>;
  truncated: boolean;
};

export type ProjectTerminalRunPayload = {
  workspacePath: string;
  cwd: string;
  absoluteCwd: string;
  command: string;
  output: string;
  exitCode: number;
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

export type SkillMarketItem = {
  slug: string;
  displayName: string;
  summary: string;
  owner?: string;
  version?: string;
  downloads?: number;
  installs?: number;
  stars?: number;
  score?: number;
  security: {
    status: string;
    hasWarnings: boolean;
  };
};

export type Message = {
  id: string;
  conversationId: string;
  agentId: string;
  role: 'user' | 'assistant' | 'system' | 'tool';
  content: string;
  toolCalls?: unknown[];
  toolResult?: {
    toolCallId: string;
    name: string;
    content: string;
    isError?: boolean;
  };
  attachments: MessageAttachment[];
  createdAt: string;
  runId?: string | null;
  turnId?: string | null;
  contextOnly?: boolean;
  notice?: ConversationNotice | null;
  pluginMentions?: PluginMention[];
  senderKind?: 'local_chairman' | 'external_chairman' | 'employee';
  senderUserId?: string;
  senderCompanyId?: string;
  senderCompanyName?: string;
  senderDisplayName?: string;
  senderAppearance?: string;
  replyToMessageId?: string;
  replyAudience?: {
    userId: string;
    companyId: string;
    companyName: string;
    displayName: string;
    chairmanAppearance?: string;
  };
};

export type PluginMention = {
  kind: 'plugin' | 'plugin_skill';
  pluginId: string;
  pluginName: string;
  skillName?: string;
};

export type PluginMentionSkill = {
  name: string;
  label: string;
  description: string;
};

export type PluginMentionPlugin = {
  id: string;
  name: string;
  description: string;
  source: string;
  skills: PluginMentionSkill[];
};

export type PluginMentionCatalog = {
  plugins: PluginMentionPlugin[];
};

export type MessageNoticeScope = 'conversation' | 'company' | 'management';
export type MessageNoticeStatus = 'unread' | 'read';
export type MessageNoticeTargetType = 'conversation' | 'agent' | 'group' | 'company_communication' | 'team_management';

export type MessageNoticeTargetCount = {
  scope: MessageNoticeScope;
  conversationId?: string;
  targetType: MessageNoticeTargetType;
  targetId: string;
  count: number;
};

export type MessageNoticeSummary = {
  totalUnread: number;
  byConversation: Record<string, number>;
  byTarget: MessageNoticeTargetCount[];
  companyCommunicationUnread: number;
  teamManagementUnread: number;
  conversationTargetUnread: Record<string, number>;
  conversationAgentTargetUnread: Record<string, Record<string, number>>;
};

export type ModelType = 'text' | 'multimodal';

export type ProviderSettings = {
  name: string;
  authType?: 'api_key' | 'chatgpt_oauth';
  baseUrl: string;
  apiKey: string;
  models: string[];
  modelTypes?: Record<string, ModelType>;
  apiKeyConfigured: boolean;
  enabled: boolean;
};

export type OpenAICodexRateLimitWindow = {
  usedPercent: number;
  windowMinutes?: number;
  resetAt?: string;
};

export type OpenAICodexStatus = {
  available: boolean;
  authenticated: boolean;
  accountIdHint?: string;
  rateLimits: {
    primary?: OpenAICodexRateLimitWindow;
    secondary?: OpenAICodexRateLimitWindow;
    updatedAt?: string;
  };
  error?: string;
};

export type OpenAICodexLogin = {
  id: string;
  method: 'browser' | 'device_code';
  state: 'pending' | 'completed' | 'failed';
  authorizationUrl?: string;
  verificationUrl?: string;
  userCode?: string;
  error?: string;
  createdAt: string;
  completedAt?: string;
};

export type OpenAICodexModel = {
  id: string;
  displayName: string;
  description?: string;
};

export type TranscriptionSettings = {
  apiKey: string;
  apiKeyConfigured: boolean;
  workspaceId: string;
  model: string;
  endpoint: string;
};

export type TextToSpeechSettings = {
  apiKey: string;
  apiKeyConfigured: boolean;
  workspaceId: string;
  model: string;
  voice: string;
  language: string;
  instructions: string;
  endpoint: string;
  enabled: boolean;
  playbackMode: TextToSpeechPlaybackMode;
  voiceInputMode: TextToSpeechVoiceInputMode;
  voiceSendMode: TextToSpeechVoiceSendMode;
};

export type TextToSpeechPlaybackMode = 'queue' | 'interrupt';
export type TextToSpeechVoiceInputMode = 'manual' | 'always_on';
export type TextToSpeechVoiceSendMode = 'queue' | 'interrupt';

export type MessageSubmitOptions = {
  source?: 'text' | 'voice';
  pluginMentions?: PluginMention[];
  diagnostics?: { capture: 'summary' | 'detail' };
};

export type AudioDevice = {
  id: string;
  name: string;
};

export type AudioDevices = {
  inputs: AudioDevice[];
  outputs: AudioDevice[];
};

export type AudioRoutingSettings = {
  listenInputDeviceId: string;
  speakOutputDeviceId: string;
};

export type ModelSettings = {
  providerName: string;
  baseUrl: string;
  model: string;
  defaultModel: string;
  defaultReasoningEffort: string;
  apiKey: string;
  apiKeyConfigured: boolean;
  providers: ProviderSettings[];
  temperature: number;
  maxOutputTokens: number;
};

export type AssistantPersonality = {
  summary: string;
  traits: string[];
  speakingStyle: string;
  workStyle: string;
  quirks: string[];
  boundaries: string[];
};

export type OwnerProfile = {
  name: string;
  title: string;
  description: string;
  appearance: string;
  locked: boolean;
};

export type AssistantProfile = {
  agentId: string;
  name: string;
  title: string;
  age: number;
  appearance: string;
  personality: AssistantPersonality;
  modelName: string;
  reasoningEffort: string;
  enabled: boolean;
  generated: boolean;
  raw?: Record<string, unknown>;
};

export type CompanySettings = {
  name: string;
  decorationTheme?: string;
  chairmanOfficeStyle?: string;
  projectOfficeStyle?: string;
  desktopPetAutoStart: boolean;
  longMemory: {
    enabled: boolean;
    extractModelName: string;
    consolidationModelName: string;
  };
  owner: OwnerProfile;
  assistant: AssistantProfile;
};

export type ProxySettings = {
  http: string;
  https: string;
  noProxy: string[];
};

export type WebSearchSettings = {
  provider: WebSearchProvider;
  maxResults: number;
  providers: Record<WebSearchProvider, WebSearchProviderSettings>;
};

export type WebSearchProvider = 'tavily' | 'brave';

export type WebSearchProviderSettings = {
  apiKey?: string;
  apiKeyConfigured: boolean;
  searchDepth?: 'basic' | 'advanced';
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
  permissionMode: 'ask' | 'none';
};

export type McpSettings = {
  servers: McpServerSettings[];
};

export type PluginInstallation = {
  id: string;
  name: string;
  version: string;
  description: string;
  author?: string;
  source: string;
  enabled: boolean;
  installedAt: string;
  publisherKeyId: string;
  signatureVerified: boolean;
  digest: string;
  platforms: string[];
  permissions: string[];
  approvalMode: 'plugin-grant';
  skills: string[];
  mcpServers: string[];
  mcpToolNames: string[];
};

export type PluginSettings = {
  installations: PluginInstallation[];
};

export type OfficialPlugin = {
  id: string;
  name: string;
  version: string;
  description: string;
  author?: string;
  publisherKeyId: string;
  signatureVerified: boolean;
  digest: string;
  platforms: string[];
  permissions: string[];
  approvalMode: 'plugin-grant';
  supported: boolean;
};

export type PluginCenterPayload = {
  settings: PluginSettings;
  official: OfficialPlugin[];
};

export type PromptSource = {
  path: string;
  enabled: boolean;
};

export type AgentToolboxConfig = {
  toolGroups?: string[];
  tools: string[];
  disabledTools?: string[];
  skills: string[];
  disabledMcpServers?: string[];
};

export type EmployeeRuntimeConfig = {
  systemPrompt: string;
  promptSources?: PromptSource[];
  toolbox: AgentToolboxConfig;
  modelName?: string;
  reasoningEffort?: string;
};

export type AgentConfig = {
  id: string;
  name: string;
  description: string;
  builtIn: boolean;
  builtInKey?: string;
  enabled: boolean;
  userVisible?: boolean;
  systemPrompt: string;
  promptSources: PromptSource[];
  toolbox: AgentToolboxConfig;
  modelName: string;
  reasoningEffort: string;
  appearance?: string;
};

export type AgentSettings = {
  items: AgentConfig[];
};

export type TeamAgentConfig = {
  type: string;
  maxCount?: number;
  initialCount?: number;
  autoJoin?: boolean;
};

export type TeamConfig = {
  id: string;
  name: string;
  description: string;
  collaborationProtocol: string;
  builtIn: boolean;
  builtInKey?: string;
  enabled: boolean;
  userVisible?: boolean;
  leaderAgentType: string;
  agentTypes: TeamAgentConfig[];
};

export type TeamSettings = {
  defaultTeamTemplateId: string;
  items: TeamConfig[];
};

export type ToolOption = {
  name: string;
  displayName?: string;
  description: string;
  permissionMode: string;
  groupId?: string;
  groupName?: string;
  groupDescription?: string;
  systemManaged?: boolean;
  requiredRoles?: string[];
  allowedRoles?: string[];
  available?: boolean;
  unavailableReason?: string;
};

export type ModelOption = {
  id: string;
  display_name: string;
  providerName?: string;
  modelId?: string;
  supportsReasoningEffort?: boolean;
};

type AgentEventBase = { createdAt?: string };

export type AgentEvent = AgentEventBase & (
  | { type: 'run.started'; runId: string; turnId?: string; conversationId?: string; agentId?: string }
  | { type: 'assistant.thinking'; runId: string; conversationId?: string; text: string; agentId?: string }
  | { type: 'assistant.delta'; runId: string; conversationId?: string; text: string; agentId?: string }
  | { type: 'assistant.completed'; runId: string; conversationId?: string; messageId: string; agentId?: string }
  | { type: 'tool.started'; runId: string; conversationId?: string; toolCallId: string; name: string; displayName?: string; groupId?: string; arguments: Record<string, unknown>; agentId?: string }
  | { type: 'tool.permission_required'; runId: string; conversationId?: string; permissionId: string; toolCallId: string; name: string; displayName?: string; groupId?: string; arguments: Record<string, unknown>; agentId?: string }
  | { type: 'tool.permission_approved'; runId: string; conversationId?: string; permissionId: string; toolCallId: string; name: string; displayName?: string; groupId?: string; reason?: string; agentId?: string }
  | { type: 'tool.permission_rejected'; runId: string; conversationId?: string; permissionId: string; toolCallId: string; name: string; displayName?: string; groupId?: string; reason?: string; agentId?: string }
  | { type: 'tool.completed'; runId: string; conversationId?: string; toolCallId: string; name: string; displayName?: string; groupId?: string; resultSummary: string; isError?: boolean; agentId?: string }
  | { type: 'tool.image'; runId: string; conversationId?: string; toolCallId: string; name: string; imageUrl: string; agentId?: string }
  | { type: 'tool.cancelled'; runId: string; conversationId?: string; toolCallId: string; name: string; displayName?: string; groupId?: string; resultSummary: string; agentId?: string }
  | { type: 'file.changed'; runId: string; conversationId?: string; toolCallId: string; path: string; changeType: string; summary: string; diff?: string; agentId?: string }
  | { type: 'agent.message_delivered'; runId: string; conversationId?: string; messageId: string; toolCallId?: string; direction: 'inbound' | 'outbound'; fromAgentId: string; fromAgentName: string; toAgentId?: string; toAgentName?: string; toAgentIds?: string[]; toAgentNames?: string[]; scope?: 'group' | 'company'; groupMessageId?: string; messageIds?: Record<string, string>; content: string; noticeContent?: string; noticeContents?: Record<string, string>; metadata?: Record<string, unknown> }
  | { type: 'message.added'; runId: string; conversationId?: string; message: Message; turn?: { id?: string; agentId?: string; source?: ConversationTurnSource } }
  | { type: 'conversation.updated'; runId: string; conversationId?: string; conversation: Conversation }
  | { type: 'runtime.auto_compact_start'; runId: string; conversationId?: string; payload: Record<string, unknown> }
  | { type: 'runtime.auto_compact_done'; runId: string; conversationId?: string; payload: Record<string, unknown> }
  | { type: 'runtime.auto_compact_failed'; runId: string; conversationId?: string; payload: Record<string, unknown> }
  | { type: 'runtime.token_usage'; runId: string; conversationId?: string; payload: TokenUsagePayload }
  | { type: 'runtime.context_injected'; runId: string; conversationId?: string; payload: RuntimeContextInjectedPayload }
  | { type: 'run.retrying'; runId: string; conversationId?: string; message: string; attempt: number; maxRetries: number; delay: number }
  | { type: 'speech.audio.start'; runId: string; conversationId?: string; messageId: string; agentId?: string; sampleRate: number; channels: number; playbackMode: TextToSpeechPlaybackMode }
  | { type: 'speech.audio.chunk'; runId: string; conversationId?: string; messageId: string; agentId?: string; audio: string; index: number }
  | { type: 'speech.audio.done'; runId: string; conversationId?: string; messageId: string; agentId?: string; chunks: number }
  | { type: 'speech.audio.error'; runId: string; conversationId?: string; messageId: string; agentId?: string; error: string }
  | { type: 'self_review.started'; runId: string; conversationId?: string; message?: string }
  | { type: 'self_review.delta'; runId: string; conversationId?: string; text: string }
  | { type: 'self_review.completed'; runId: string; conversationId?: string; text: string; path?: string }
  | { type: 'context_compression.started'; runId: string; conversationId?: string; payload: { agentId?: string; keepRecentModelCalls?: number } }
  | { type: 'context_compression.completed'; runId: string; conversationId?: string; payload: ContextCompressionPayload }
  | { type: 'run.completed'; runId: string; conversationId?: string }
  | { type: 'run.cancelled'; runId: string; conversationId?: string }
  | { type: 'run.failed'; runId: string; conversationId?: string; error: string }
);

export type RunSnapshot = {
  id: string;
  conversationId: string;
  agentId: string;
  turnId: string;
  status: string;
  createdAt: string;
  events: AgentEvent[];
};

export type ConversationTurnSource = {
  kind: 'human' | 'agent' | 'external' | 'schedule' | 'board' | 'system_action';
  channel?: string;
  channelName?: string;
  sourceMessageId?: string;
  parentTurnId?: string;
  senderAgentId?: string;
  senderName?: string;
  senderAppearance?: string;
};

export type ConversationNotice = {
  channel: string;
  sourceMessageId?: string;
  senderAgentId?: string;
  senderName?: string;
  title: string;
  summary?: string;
  status?: string;
  attachments?: TimelineSocialAttachment[];
};

export type ConversationItem = {
  id: string;
  sequence: number;
  kind: 'message' | 'notice' | 'event';
  turnId: string;
  runId?: string | null;
  agentId?: string;
  createdAt: string;
  message?: Message;
  notice?: ConversationNotice;
  event?: AgentEvent;
};

export type ConversationTurnSnapshot = {
  id: string;
  conversationId: string;
  agentId: string;
  triggerMessageId?: string;
  source: ConversationTurnSource;
  status: string;
  createdAt: string;
  startedAt?: string;
  finishedAt?: string;
  error?: string;
  runs: RunSnapshot[];
  items: ConversationItem[];
};

export type ConversationPageInfo = {
  oldestCursor: string;
  newestCursor: string;
  hasMoreBefore: boolean;
  turnLimit: number;
};

export type LoadConversationPayload = {
  conversation: Conversation;
  turns: ConversationTurnSnapshot[];
  eventCursor: number;
  pageInfo?: ConversationPageInfo;
};

export type TimelineRunStatus = 'running' | 'completed' | 'failed' | 'cancelled';

export type TimelineInboxBatch = {
  id: string;
  index: number;
  size: number;
};

export type TimelineSocialAttachment = {
  id: string;
  kind: 'image' | 'file';
  name: string;
  media_type: string;
  size_bytes: number;
  sha256: string;
  status: 'remote' | 'downloading' | 'available' | 'failed';
  content_url: string;
  expires_at: string;
  created_at: string;
  updated_at: string;
};

export type TimelineItem =
  | { id: string; kind: 'message'; role: 'user' | 'assistant' | 'system'; content: string; attachments?: MessageAttachment[]; socialAttachments?: TimelineSocialAttachment[]; agentId?: string; turnId?: string; runId?: string; runStatus?: TimelineRunStatus; responseCompleted?: boolean; thinkingContent?: string; showingThinking?: boolean; createdAt?: string; senderKind?: 'local_chairman' | 'external_chairman' | 'employee'; senderCompanyName?: string; senderDisplayName?: string; replyAudience?: { companyName: string; displayName: string }; externalInput?: boolean; sourceLabel?: string; sourceDetail?: string; sourceMessageId?: string }
  | { id: string; kind: 'group-message'; content: string; attachments?: MessageAttachment[]; senderName: string; senderAgentId?: string; senderAppearance?: string; direction: 'incoming' | 'outgoing'; createdAt?: string; agentId: string; turnId?: string; runId?: string; runStatus?: TimelineRunStatus }
  | { id: string; kind: 'self-review'; content: string; status: 'running' | 'completed' | 'failed' | 'interrupted'; path?: string; agentId?: string; turnId?: string; runId?: string; runStatus?: TimelineRunStatus }
  | { id: string; kind: 'context-compression'; summary: string; status: 'running' | 'completed' | 'failed' | 'interrupted'; changed?: boolean; preTokens?: number; postTokens?: number; summarizedMessageCount?: number; keepRecentModelCalls?: number; agentId?: string; turnId?: string; runId?: string; runStatus?: TimelineRunStatus }
  | { id: string; kind: 'tool'; runId?: string; turnId?: string; runStatus?: TimelineRunStatus; toolCallId: string; name: string; displayName?: string; groupId?: string; status: 'running' | 'completed' | 'failed' | 'cancelled'; arguments: Record<string, unknown>; resultSummary?: string; previewImageUrl?: string; agentId?: string }
  | { id: string; kind: 'permission'; permissionId: string; toolCallId: string; toolName: string; toolDisplayName?: string; status: 'waiting' | 'approved' | 'rejected'; reason?: string; agentId?: string; turnId?: string; runId?: string; runStatus?: TimelineRunStatus }
  | { id: string; kind: 'file'; toolCallId?: string; path: string; summary: string; changeType?: string; diff?: string; agentId?: string; turnId?: string; runId?: string; runStatus?: TimelineRunStatus }
  | { id: string; kind: 'notice'; channel: string; sourceMessageId?: string; senderAgentId?: string; senderName?: string; title: string; summary?: string; status?: string; sequence: number; createdAt?: string; agentId?: string; turnId?: string; runId?: string; runStatus?: TimelineRunStatus }
  | { id: string; kind: 'process-message'; toolCallId?: string; direction: 'injected' | 'outbound'; source: string; title: string; summary: string; content?: string; channel?: string; senderName?: string; targetName?: string; status?: string; createdAt?: string; metadata?: Record<string, unknown>; attachments?: MessageAttachment[]; socialAttachments?: TimelineSocialAttachment[]; inboxBatch?: TimelineInboxBatch; agentId?: string; turnId?: string; runId: string; runStatus?: TimelineRunStatus }
  | { id: string; kind: 'run-boundary'; phase: 'started' | 'completed' | 'failed' | 'cancelled'; createdAt: string; agentId?: string; turnId?: string; runId: string; runStatus?: TimelineRunStatus }
  | { id: string; kind: 'status'; text: string; tone?: 'error' | 'muted' | 'delivery'; agentId?: string; turnId?: string; runId?: string; runStatus?: TimelineRunStatus };

export type RuntimeContextInjectedPayload = {
  messageId: string;
  batchId: string;
  batchIndex: number;
  batchSize: number;
  source: string;
  role: string;
  mode: string;
  title: string;
  summary: string;
  content: string;
  sourceMessageId: string;
  sourceCreatedAt?: string;
  channel?: string;
  channelName?: string;
  senderKind?: string;
  senderId?: string;
  senderName?: string;
  senderAppearance?: string;
  attachments?: TimelineSocialAttachment[];
  contentBlocks?: Array<{ type: string; text?: string; imageUrl?: string; filePath?: string; fileName?: string; fileSizeBytes?: number }>;
  metadata?: Record<string, unknown>;
};

export type TokenUsagePayload = {
  input_tokens: number;
  output_tokens: number;
  cache_read_input_tokens?: number;
  context_window: number;
  tokens_left: number;
  tokens_left_percent: number;
};

export type ContextCompressionPayload = {
  agentId?: string;
  changed: boolean;
  summary: string;
  strategy?: string;
  preTokens: number;
  postTokens: number;
  summarizedMessageCount: number;
  throughMessageId?: string;
  keepRecentModelCalls: number;
  context_window: number;
  tokens_left: number;
  tokens_left_percent: number;
};
