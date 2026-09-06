import { FocusEvent, FormEvent, MouseEvent as ReactMouseEvent, useEffect, useRef, useState } from 'react';
import { connectWeixin, deleteModelProvider, deleteSkill, disconnectWeixin, fetchModelOptions, importSkillZip, listAudioDevices, listChannels, listConversations, listEmployees, listSkillMarket, listSkills, listToolOptions, listWorkspaceOptions, loadAgentSettings, loadAudioRoutingSettings, loadChannelSettings, loadCloudNodeBinding, loadCompanySettings, loadDefaultAgentSettings, loadDefaultTeamSettings, loadMcpSettings, loadModelSettings, loadOpenAICodexModels, loadOpenAICodexStatus, loadProxySettings, loadTeamSettings, loadTextToSpeechSettings, loadTranscriptionSettings, loadWebSearchSettings, logoutOpenAICodex, openDesktopPet, pickWorkspaceDirectory, pollCloudNodeBinding, pollOpenAICodexLogin, pollWeixinLogin, purchaseSkill, revealWebSearchApiKey, saveAgentSettings, saveAudioRoutingSettings, saveChannelSettings, saveCompanySettings, saveMcpSettings, saveModelSettings, saveProxySettings, saveTeamSettings, saveTextToSpeechSettings, saveTranscriptionSettings, saveWebSearchSettings, startCloudNodeBinding, startCloudNodeDeviceReconnect, startOpenAICodexLogin, testWebSearchSettings, updateCompanyName, updateCompanyOfficeWorkspace, updateCompanyOwnerAppearance, type CloudNodeBindingStatus } from '../api/client';
import type { AgentConfig, AgentSettings, AudioDevices, AudioRoutingSettings, ChannelConnection, CompanySettings, Conversation, McpServerSettings, ModelOption, ModelSettings, ModelType, OpenAICodexLogin, OpenAICodexModel, OpenAICodexStatus, ProviderSettings, ProxySettings, SkillMarketItem, SkillOption, TeamConfig, TeamSettings, TextToSpeechSettings, ToolOption, TranscriptionSettings, WebSearchProvider, WebSearchSettings, WorkspaceOption } from '../types/events';
import { settingsHaveUnsavedChanges } from '../utils/keyboardShortcuts';
import { systemToolStatusLabel, toolAllowedForRole, toolAvailable, toolConfigurableForRole, toolRequiredForRole } from '../utils/systemToolPolicy';
import { OFFICE_BACKGROUND_STYLE_OPTIONS, normalizeOfficeBackgroundStyle, type OfficeBackgroundStyle } from '../utils/officeBackgroundStyles';
import { CHAIRMAN_APPEARANCES } from '../utils/officeAppearance';
import { teamAgentTemplateVisible } from '../utils/teamEmployeeUx';
import { SettingsNav } from './settings/SettingsNav';
import { PluginCenter } from './settings/PluginCenter';
import { LongMemoryPanel } from './settings/LongMemoryPanel';
import { ObservabilityPanel } from './observability/ObservabilityPanel';
import { chairmanAppearanceLabel, chairmanAppearanceSrc, companyInfoView, companyNameCanSave, normalizeCompanyName } from './settings/companyInfo';
import { desktopPetAutoStartLabel, desktopPetLaunchButtonLabel, desktopPetPreviewImage } from './settings/desktopPet';
import { shouldLoadAudioDevices, SPEECH_SETTINGS_TABS, type SpeechSettingsTab } from './settings/speechSettings';
import { SETTINGS_AUTOSAVE_DELAY_MS, settingsAutosaveDelay, settingsAutosaveState, settingsAutosaveStateLabel } from './settings/settingsAutosave';
import { mergeWebSearchSaveResponse } from './settings/webSearchSettings';
import { modelSettingsSnapshot, modelTypesForModels, normalizeModelType } from './settings/modelSettings';
import { AGENT_REASONING_OPTIONS, CHANNEL_STATUS_LABEL, DEFAULT_MAX_OUTPUT_TOKENS, defaultModelForProvider, normalizeAgentSettings, normalizeTeamAgentTypes, normalizeTeamSettings, qualifyModelName, resetBuiltInAgentToDefault, resetBuiltInTeamToDefault, slugifyTeamId, splitModelName, teamUserVisible, unqualifyModelName, withDefaultAgentPromptSource } from './settings/settingsHelpers';
import type { AgentToolboxTab, DeleteConfirmation, InstalledProjectSkillGroup, InstalledSkillFilter, InstalledSkillFilterOption, SettingsTab } from './settings/types';

export type { SettingsTab } from './settings/types';

function editableTeams(settings: TeamSettings) {
  return settings.items.filter(teamUserVisible);
}

function firstEditableTeamId(settings: TeamSettings) {
  const teams = editableTeams(settings);
  return teams.find((team) => team.id === settings.defaultTeamTemplateId)?.id || teams[0]?.id || '';
}

const DEFAULT_TRANSCRIPTION_MODEL = 'paraformer-realtime-v2';
const DEFAULT_TRANSCRIPTION_ENDPOINT = 'wss://{WorkspaceId}.cn-beijing.maas.aliyuncs.com/api-ws/v1/inference';
const DEFAULT_TTS_MODEL = 'qwen3-tts-flash';
const DEFAULT_TTS_VOICE = 'Cherry';
const DEFAULT_TTS_LANGUAGE = 'Chinese';
const DEFAULT_TTS_INSTRUCTIONS = '用冷静、干练、略带秘书感的语气朗读。';
const DEFAULT_TTS_PLAYBACK_MODE: TextToSpeechSettings['playbackMode'] = 'queue';
const DEFAULT_TTS_VOICE_INPUT_MODE: TextToSpeechSettings['voiceInputMode'] = 'manual';
const DEFAULT_TTS_VOICE_SEND_MODE: TextToSpeechSettings['voiceSendMode'] = 'queue';
const OPENAI_CODEX_PROVIDER = 'openai-codex';
const OPENAI_CODEX_BASE_URL = 'https://chatgpt.com/backend-api';
export const COMPANY_DECORATION_THEMES = [
  { id: 'classic', name: '纸面红', detail: '干净纸面、深色文字，只用红色做少量强调。', swatches: ['#fbfaf6', '#b94a3f', '#262b33'] },
  { id: 'forest', name: '竹影绿', detail: '低饱和绿灰和暖白底，适合长时间看设置。', swatches: ['#f7f8f2', '#4f7a5b', '#27382d'] },
  { id: 'seaside', name: '雾海蓝', detail: '浅灰蓝基底和克制蓝绿强调，不抢内容。', swatches: ['#f6f8f8', '#3f7f8c', '#273846'] },
  { id: 'sunset', name: '暖木棕', detail: '温和木色和深棕文字，比橙色主题更稳。', swatches: ['#faf7f1', '#a8683f', '#3d3128'] },
  { id: 'nocturne', name: '暮色灰紫', detail: '灰紫只作为气质色，主体仍保持清爽可读。', swatches: ['#f8f7fa', '#75658d', '#2f2b38'] },
] as const;

const CHAIRMAN_APPEARANCE_OPTIONS = CHAIRMAN_APPEARANCES;

export type CompanyDecorationTheme = typeof COMPANY_DECORATION_THEMES[number]['id'];
type DecorationDialogTarget = 'theme' | 'chairman' | 'project';

export function normalizeCompanyDecorationTheme(value: string | null | undefined): CompanyDecorationTheme {
  return COMPANY_DECORATION_THEMES.some((theme) => theme.id === value) ? value as CompanyDecorationTheme : 'classic';
}

function transcriptionDraftFromSettings(settings?: Partial<TranscriptionSettings>): TranscriptionSettings {
  return {
    apiKey: settings?.apiKey || '',
    apiKeyConfigured: Boolean(settings?.apiKeyConfigured || settings?.apiKey),
    workspaceId: settings?.workspaceId || '',
    model: settings?.model || DEFAULT_TRANSCRIPTION_MODEL,
    endpoint: settings?.endpoint || '',
  };
}

function textToSpeechDraftFromSettings(settings?: Partial<TextToSpeechSettings>): TextToSpeechSettings {
  return {
    apiKey: settings?.apiKey || '',
    apiKeyConfigured: Boolean(settings?.apiKeyConfigured || settings?.apiKey),
    workspaceId: settings?.workspaceId || '',
    model: settings?.model || DEFAULT_TTS_MODEL,
    voice: settings?.voice || DEFAULT_TTS_VOICE,
    language: settings?.language || DEFAULT_TTS_LANGUAGE,
    instructions: settings?.instructions || DEFAULT_TTS_INSTRUCTIONS,
    endpoint: settings?.endpoint || '',
    enabled: settings?.enabled ?? true,
    playbackMode: normalizeTextToSpeechPlaybackMode(settings?.playbackMode),
    voiceInputMode: normalizeTextToSpeechVoiceInputMode(settings?.voiceInputMode),
    voiceSendMode: normalizeTextToSpeechVoiceSendMode(settings?.voiceSendMode),
  };
}

function audioRoutingDraftFromSettings(settings?: Partial<AudioRoutingSettings>): AudioRoutingSettings {
  return {
    listenInputDeviceId: settings?.listenInputDeviceId || '',
    speakOutputDeviceId: settings?.speakOutputDeviceId || '',
  };
}

function webSearchDraftFromSettings(settings?: Partial<WebSearchSettings>): WebSearchSettings {
  const tavily = settings?.providers?.tavily;
  const brave = settings?.providers?.brave;
  return {
    provider: settings?.provider === 'brave' ? 'brave' : 'tavily',
    maxResults: settings?.maxResults || 5,
    providers: {
      tavily: {
        apiKey: tavily?.apiKey || '',
        apiKeyConfigured: Boolean(tavily?.apiKeyConfigured || tavily?.apiKey),
        searchDepth: tavily?.searchDepth === 'advanced' ? 'advanced' : 'basic',
      },
      brave: {
        apiKey: brave?.apiKey || '',
        apiKeyConfigured: Boolean(brave?.apiKeyConfigured || brave?.apiKey),
      },
    },
  };
}

const WEB_SEARCH_PROVIDER_META: Record<WebSearchProvider, {
  label: string;
  description: string;
  keyPlaceholder: string;
  keyLink: string;
}> = {
  tavily: {
    label: 'Tavily',
    description: 'Tavily Search API',
    keyPlaceholder: '输入 Tavily API Key',
    keyLink: 'https://app.tavily.com/home',
  },
  brave: {
    label: 'Brave',
    description: 'Brave Search API',
    keyPlaceholder: '输入 Brave API Key',
    keyLink: 'https://api-dashboard.search.brave.com/app/keys',
  },
};

function normalizeTextToSpeechPlaybackMode(value: string | undefined): TextToSpeechSettings['playbackMode'] {
  return value === 'interrupt' ? 'interrupt' : DEFAULT_TTS_PLAYBACK_MODE;
}

function normalizeTextToSpeechVoiceInputMode(value: string | undefined): TextToSpeechSettings['voiceInputMode'] {
  return value === 'always_on' ? 'always_on' : DEFAULT_TTS_VOICE_INPUT_MODE;
}

function normalizeTextToSpeechVoiceSendMode(value: string | undefined): TextToSpeechSettings['voiceSendMode'] {
  return value === 'interrupt' ? 'interrupt' : DEFAULT_TTS_VOICE_SEND_MODE;
}

type Props = {
  chatFontSize: number;
  onChatFontSizeChange: (size: number) => void;
  onClose: () => void;
  initialTab: SettingsTab;
  onSaved: (settings: ModelSettings) => void;
  onCompanySaved: (settings: CompanySettings) => void;
  onAgentsSaved: (settings: AgentSettings) => void;
  onTeamsSaved: (settings: TeamSettings) => void;
  onTextToSpeechSaved?: (settings: TextToSpeechSettings) => void;
  workspacePath: string;
};

export function SettingsPanel({ chatFontSize, onChatFontSizeChange, onClose, initialTab, onSaved, onCompanySaved, onAgentsSaved, onTeamsSaved, onTextToSpeechSaved, workspacePath }: Props) {
  const [tab, setTab] = useState<SettingsTab>(initialTab);
  const [providers, setProviders] = useState<ProviderSettings[]>([]);
  const [persistedProviderNames, setPersistedProviderNames] = useState<string[]>([]);
  const [providerName, setProviderName] = useState('custom');
  const [selectedProviderName, setSelectedProviderName] = useState('custom');
  const [baseUrl, setBaseUrl] = useState('');
  const [apiKey, setApiKey] = useState('');
  const [model, setModel] = useState('');
  const [defaultProviderName, setDefaultProviderName] = useState('');
  const [defaultModel, setDefaultModel] = useState('');
  const [defaultReasoningEffort, setDefaultReasoningEffort] = useState('');
  const [providerModels, setProviderModels] = useState<string[]>([]);
  const [providerModelTypes, setProviderModelTypes] = useState<Record<string, ModelType>>({});
  const [temperature, setTemperature] = useState(0.7);
  const [maxOutputTokens, setMaxOutputTokens] = useState(DEFAULT_MAX_OUTPUT_TOKENS);
  const [transcription, setTranscription] = useState<TranscriptionSettings>(transcriptionDraftFromSettings());
  const [showTranscriptionApiKey, setShowTranscriptionApiKey] = useState(false);
  const [textToSpeech, setTextToSpeech] = useState<TextToSpeechSettings>(textToSpeechDraftFromSettings());
  const [showTextToSpeechApiKey, setShowTextToSpeechApiKey] = useState(false);
  const [speechSettingsTab, setSpeechSettingsTab] = useState<SpeechSettingsTab>('models');
  const [audioRouting, setAudioRouting] = useState<AudioRoutingSettings>(audioRoutingDraftFromSettings());
  const [audioDevices, setAudioDevices] = useState<AudioDevices>({ inputs: [], outputs: [] });
  const [audioDevicesLoading, setAudioDevicesLoading] = useState(false);
  const [audioDevicesError, setAudioDevicesError] = useState('');
  const [models, setModels] = useState<ModelOption[]>([]);
  const [modelMenuOpen, setModelMenuOpen] = useState(false);
  const [apiKeyConfigured, setApiKeyConfigured] = useState(false);
  const [showApiKey, setShowApiKey] = useState(false);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [deletingProvider, setDeletingProvider] = useState('');
  const [openAICodexStatus, setOpenAICodexStatus] = useState<OpenAICodexStatus>({ available: false, authenticated: false, rateLimits: {} });
  const [openAICodexLogin, setOpenAICodexLogin] = useState<OpenAICodexLogin | null>(null);
  const [openAICodexBusy, setOpenAICodexBusy] = useState(false);
  const [openAICodexError, setOpenAICodexError] = useState('');
  const [proxyHttp, setProxyHttp] = useState('');
  const [proxyHttps, setProxyHttps] = useState('');
  const [proxyNoProxy, setProxyNoProxy] = useState('');
  const [proxySaving, setProxySaving] = useState(false);
  const [webSearch, setWebSearch] = useState<WebSearchSettings>(webSearchDraftFromSettings());
  const [showWebSearchApiKey, setShowWebSearchApiKey] = useState(false);
  const [webSearchKeyRevealing, setWebSearchKeyRevealing] = useState(false);
  const [webSearchTesting, setWebSearchTesting] = useState(false);
  const [mcpServers, setMcpServers] = useState<McpServerSettings[]>([]);
  const [mcpServerName, setMcpServerName] = useState('');
  const [mcpSaving, setMcpSaving] = useState(false);
  const [agentSettings, setAgentSettings] = useState<AgentSettings>({ items: [] });
  const [activeAgentId, setActiveAgentId] = useState('');
  const [agentSaving, setAgentSaving] = useState(false);
  const [agentRestoring, setAgentRestoring] = useState(false);
  const [agentConfigDialog, setAgentConfigDialog] = useState<'basic' | 'model' | null>(null);
  const [agentToolboxDialog, setAgentToolboxDialog] = useState<AgentToolboxTab | null>(null);
  const [agentPromptOpen, setAgentPromptOpen] = useState(false);
  const [teamSettings, setTeamSettings] = useState<TeamSettings>({ defaultTeamTemplateId: '', items: [] });
  const [activeTeamId, setActiveTeamId] = useState('');
  const [teamSaving, setTeamSaving] = useState(false);
  const [teamRestoring, setTeamRestoring] = useState(false);
  const [teamConfigDialog, setTeamConfigDialog] = useState<'details' | 'members' | null>(null);
  const [teamAddMemberDialogOpen, setTeamAddMemberDialogOpen] = useState(false);
  const [teamAddMemberType, setTeamAddMemberType] = useState('');
  const [companySettings, setCompanySettings] = useState<CompanySettings | null>(null);
  const [companyDecorationTheme, setCompanyDecorationTheme] = useState<CompanyDecorationTheme>('classic');
  const [chairmanOfficeStyle, setChairmanOfficeStyle] = useState<OfficeBackgroundStyle>('style-01');
  const [projectOfficeStyle, setProjectOfficeStyle] = useState<OfficeBackgroundStyle>('style-01');
  const [companyEmployeeCount, setCompanyEmployeeCount] = useState<number | null>(null);
  const [companyNameDraft, setCompanyNameDraft] = useState('');
  const [companyNameSaving, setCompanyNameSaving] = useState(false);
  const [companyNameDialogOpen, setCompanyNameDialogOpen] = useState(false);
  const [companyOfficeWorkspaceDraft, setCompanyOfficeWorkspaceDraft] = useState('');
  const [companyOfficeWorkspaceSaving, setCompanyOfficeWorkspaceSaving] = useState(false);
  const [companyOwnerAppearanceSaving, setCompanyOwnerAppearanceSaving] = useState(false);
  const [companyOwnerAppearanceDialogOpen, setCompanyOwnerAppearanceDialogOpen] = useState(false);
  const [decorationDialogOpen, setDecorationDialogOpen] = useState<DecorationDialogTarget | null>(null);
  const [companySaving, setCompanySaving] = useState(false);
  const [toolOptions, setToolOptions] = useState<ToolOption[]>([]);
  const [skillOptions, setSkillOptions] = useState<SkillOption[]>([]);
  const [skillMarketItems, setSkillMarketItems] = useState<SkillMarketItem[]>([]);
  const [skillMarketQuery, setSkillMarketQuery] = useState('');
  const [skillMarketLoading, setSkillMarketLoading] = useState(false);
  const [skillMarketSubTab, setSkillMarketSubTab] = useState<'purchase' | 'installed'>('purchase');
  const [skillPurchaseTarget, setSkillPurchaseTarget] = useState<SkillMarketItem | null>(null);
  const [skillPurchaseBusy, setSkillPurchaseBusy] = useState<'project' | 'company' | null>(null);
  const [skillImportDialogOpen, setSkillImportDialogOpen] = useState(false);
  const [skillImportScope, setSkillImportScope] = useState<'project' | 'company'>('company');
  const [skillImportBusy, setSkillImportBusy] = useState(false);
  const [skillProjectOptions, setSkillProjectOptions] = useState<WorkspaceOption[]>([]);
  const [skillProjectPath, setSkillProjectPath] = useState(workspacePath);
  const [installedCompanySkills, setInstalledCompanySkills] = useState<SkillOption[]>([]);
  const [installedSystemSkills, setInstalledSystemSkills] = useState<SkillOption[]>([]);
  const [installedProjectSkillGroups, setInstalledProjectSkillGroups] = useState<InstalledProjectSkillGroup[]>([]);
  const [installedSkillsLoading, setInstalledSkillsLoading] = useState(false);
  const [installedSkillFilter, setInstalledSkillFilter] = useState<InstalledSkillFilter>('company');
  const [deletingSkillName, setDeletingSkillName] = useState('');
  const [channels, setChannels] = useState<ChannelConnection[]>([]);
  const [channelLoading, setChannelLoading] = useState(false);
  const [channelBusy, setChannelBusy] = useState(false);
  const [cloudNodeBinding, setCloudNodeBinding] = useState<CloudNodeBindingStatus | null>(null);
  const [cloudNodeBusy, setCloudNodeBusy] = useState(false);
  const [channelDefaultWorkspacePath, setChannelDefaultWorkspacePath] = useState('');
  const [channelDefaultConversationId, setChannelDefaultConversationId] = useState('');
  const [channelDefaultAgentId, setChannelDefaultAgentId] = useState('');
  const [channelConversations, setChannelConversations] = useState<Conversation[]>([]);
  const [channelSaving, setChannelSaving] = useState(false);
  const [companyOfficeWorkspacePicking, setCompanyOfficeWorkspacePicking] = useState(false);
  const [channelConfigDialog, setChannelConfigDialog] = useState<'weixin' | null>(null);
  const [desktopPetOpening, setDesktopPetOpening] = useState(false);
  const [deleteConfirmation, setDeleteConfirmation] = useState<DeleteConfirmation | null>(null);
  const [autosaveRevision, setAutosaveRevision] = useState(0);
  const [autosaveDelay, setAutosaveDelay] = useState(SETTINGS_AUTOSAVE_DELAY_MS);
  const [autosaveFailure, setAutosaveFailure] = useState('');
  const [autosavePaused, setAutosavePaused] = useState(false);
  const [closeAfterAutosave, setCloseAfterAutosave] = useState(false);
  const [settingsInitialized, setSettingsInitialized] = useState(false);
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');
  const savedModelRef = useRef('');
  const savedTranscriptionRef = useRef('');
  const savedTextToSpeechRef = useRef('');
  const savedAudioRoutingRef = useRef('');
  const audioDevicesLoadedRef = useRef(false);
  const savedProxyRef = useRef('');
  const savedWebSearchRef = useRef('');
  const savedMcpRef = useRef('');
  const savedAgentRef = useRef('');
  const savedTeamRef = useRef('');
  const savedCompanyRef = useRef('');
  const savedChannelRef = useRef('');
  const savedCompanyOfficeWorkspaceRef = useRef<string | null>(null);
  const skillImportFileRef = useRef<HTMLInputElement>(null);
  const companyOfficeConversation = channelConversations.find((conversation) => conversation.kind === 'company') || null;
  const editingOpenAICodex = providerName === OPENAI_CODEX_PROVIDER;
  const currentSnapshots = {
    model: currentModelSnapshot(),
    transcription: currentTranscriptionSnapshot(),
    textToSpeech: currentTextToSpeechSnapshot(),
    audioRouting: currentAudioRoutingSnapshot(),
    proxy: currentProxySnapshot(),
    webSearch: currentWebSearchSnapshot(),
    mcp: currentMcpSnapshot(),
    agents: JSON.stringify(agentSettings),
    teams: JSON.stringify(teamSettings),
    company: companySettings ? companySnapshot({
      ...companySettings,
      decorationTheme: companyDecorationTheme,
      chairmanOfficeStyle,
      projectOfficeStyle,
    }) : '',
    companyName: normalizeCompanyName(companyNameDraft),
    companyOfficeWorkspace: companyOfficeWorkspaceDraft.trim(),
    channel: currentChannelSnapshot(),
  };
  const latestSnapshotsRef = useRef(currentSnapshots);
  latestSnapshotsRef.current = currentSnapshots;
  const modelDirty = savedModelRef.current !== '' && savedModelRef.current !== currentSnapshots.model;
  const transcriptionDirty = savedTranscriptionRef.current !== '' && savedTranscriptionRef.current !== currentSnapshots.transcription;
  const textToSpeechDirty = savedTextToSpeechRef.current !== '' && savedTextToSpeechRef.current !== currentSnapshots.textToSpeech;
  const audioRoutingDirty = savedAudioRoutingRef.current !== '' && savedAudioRoutingRef.current !== currentSnapshots.audioRouting;
  const proxyDirty = savedProxyRef.current !== '' && savedProxyRef.current !== currentSnapshots.proxy;
  const webSearchDirty = savedWebSearchRef.current !== '' && savedWebSearchRef.current !== currentSnapshots.webSearch;
  const mcpDirty = savedMcpRef.current !== '' && savedMcpRef.current !== currentSnapshots.mcp;
  const agentDirty = savedAgentRef.current !== '' && savedAgentRef.current !== currentSnapshots.agents;
  const teamDirty = savedTeamRef.current !== '' && savedTeamRef.current !== currentSnapshots.teams;
  const companyDirty = savedCompanyRef.current !== '' && savedCompanyRef.current !== currentSnapshots.company;
  const companyNameDirty = Boolean(
    companySettings
    && currentSnapshots.companyName !== normalizeCompanyName(companySettings.name),
  );
  const companyOfficeWorkspaceDirty = savedCompanyOfficeWorkspaceRef.current !== null
    && currentSnapshots.companyOfficeWorkspace !== savedCompanyOfficeWorkspaceRef.current;
  const channelDirty = savedChannelRef.current !== '' && savedChannelRef.current !== currentSnapshots.channel;
  const settingsDirty = settingsHaveUnsavedChanges(settingsInitialized, [
    modelDirty,
    transcriptionDirty,
    textToSpeechDirty,
    audioRoutingDirty,
    proxyDirty,
    webSearchDirty,
    mcpDirty,
    agentDirty,
    teamDirty,
    companyDirty,
    companyNameDirty,
    companyOfficeWorkspaceDirty,
    channelDirty,
  ]);
  const modelPickerRef = useRef<HTMLDivElement | null>(null);
  const savingSettings = saving || proxySaving || mcpSaving || agentSaving || teamSaving || companySaving || companyNameSaving || companyOfficeWorkspaceSaving || companyOwnerAppearanceSaving || channelSaving;
  const companyInfo = companyInfoView(companySettings, companyEmployeeCount, companyOfficeWorkspaceDraft || companyOfficeConversation?.workspacePath || '');
  const activeDecorationTheme = COMPANY_DECORATION_THEMES.find((theme) => theme.id === companyDecorationTheme) || COMPANY_DECORATION_THEMES[0];
  const activeChairmanOfficeStyle = OFFICE_BACKGROUND_STYLE_OPTIONS.find((style) => style.id === chairmanOfficeStyle) || OFFICE_BACKGROUND_STYLE_OPTIONS[0];
  const activeProjectOfficeStyle = OFFICE_BACKGROUND_STYLE_OPTIONS.find((style) => style.id === projectOfficeStyle) || OFFICE_BACKGROUND_STYLE_OPTIONS[0];
  const activeWebSearchProvider = webSearch.providers[webSearch.provider];
  const activeWebSearchProviderMeta = WEB_SEARCH_PROVIDER_META[webSearch.provider];

  function modelSnapshot(value: {
    providers: ProviderSettings[];
    defaultModel: string;
    defaultReasoningEffort: string;
    temperature: number;
    maxOutputTokens: number;
  }) {
    return modelSettingsSnapshot(value);
  }

  function currentModelSnapshot() {
    const nextProviders = mergedProviderDrafts();
    return modelSnapshot({
      providers: nextProviders,
      defaultModel: normalizedDefaultModel(nextProviders),
      defaultReasoningEffort,
      temperature,
      maxOutputTokens,
    });
  }

  function transcriptionSnapshot(value: TranscriptionSettings) {
    return JSON.stringify({
      apiKey: value.apiKey,
      apiKeyConfigured: value.apiKeyConfigured || Boolean(value.apiKey.trim()),
      workspaceId: value.workspaceId.trim(),
      model: (value.model || DEFAULT_TRANSCRIPTION_MODEL).trim(),
      endpoint: value.endpoint.trim(),
    });
  }

  function currentTranscriptionSnapshot() {
    return transcriptionSnapshot(transcription);
  }

  function textToSpeechSnapshot(value: TextToSpeechSettings) {
    return JSON.stringify({
      apiKey: value.apiKey,
      apiKeyConfigured: value.apiKeyConfigured || Boolean(value.apiKey.trim()),
      workspaceId: value.workspaceId.trim(),
      model: (value.model || DEFAULT_TTS_MODEL).trim(),
      voice: (value.voice || DEFAULT_TTS_VOICE).trim(),
      language: (value.language || DEFAULT_TTS_LANGUAGE).trim(),
      instructions: (value.instructions || DEFAULT_TTS_INSTRUCTIONS).trim(),
      endpoint: value.endpoint.trim(),
      enabled: value.enabled,
      playbackMode: normalizeTextToSpeechPlaybackMode(value.playbackMode),
      voiceInputMode: normalizeTextToSpeechVoiceInputMode(value.voiceInputMode),
      voiceSendMode: normalizeTextToSpeechVoiceSendMode(value.voiceSendMode),
    });
  }

  function currentTextToSpeechSnapshot() {
    return textToSpeechSnapshot(textToSpeech);
  }

  function audioRoutingSnapshot(value: AudioRoutingSettings) {
    return JSON.stringify({
      listenInputDeviceId: value.listenInputDeviceId.trim(),
      speakOutputDeviceId: value.speakOutputDeviceId.trim(),
    });
  }

  function currentAudioRoutingSnapshot() {
    return audioRoutingSnapshot(audioRouting);
  }

  function currentProxySnapshot() {
    return JSON.stringify({ http: proxyHttp, https: proxyHttps, noProxy: proxyNoProxy });
  }

  function webSearchSnapshot(value: WebSearchSettings) {
    return JSON.stringify({
      provider: value.provider,
      maxResults: value.maxResults,
      providers: {
        tavily: {
          apiKey: (value.providers.tavily.apiKey || '').trim(),
          apiKeyConfigured: value.providers.tavily.apiKeyConfigured,
          searchDepth: value.providers.tavily.searchDepth,
        },
        brave: {
          apiKey: (value.providers.brave.apiKey || '').trim(),
          apiKeyConfigured: value.providers.brave.apiKeyConfigured,
        },
      },
    });
  }

  function currentWebSearchSnapshot() {
    return webSearchSnapshot(webSearch);
  }

  function updateActiveWebSearchProvider(patch: Partial<WebSearchSettings['providers'][WebSearchProvider]>) {
    setWebSearch((current) => ({
      ...current,
      providers: {
        ...current.providers,
        [current.provider]: {
          ...current.providers[current.provider],
          ...patch,
        },
      },
    }));
  }

  function currentMcpSnapshot() {
    return JSON.stringify(mcpServers);
  }

  function currentChannelSnapshot() {
    return JSON.stringify({
      defaultWorkspacePath: channelDefaultWorkspacePath,
      defaultConversationId: channelDefaultConversationId,
      defaultAgentId: channelDefaultAgentId,
    });
  }

  function companySnapshot(settings: CompanySettings) {
    return JSON.stringify({
      ...settings,
      decorationTheme: normalizeCompanyDecorationTheme(settings.decorationTheme),
      chairmanOfficeStyle: normalizeOfficeBackgroundStyle(settings.chairmanOfficeStyle),
      projectOfficeStyle: normalizeOfficeBackgroundStyle(settings.projectOfficeStyle),
    });
  }

  function userFacingError(caught: unknown, fallback: string) {
    const raw = caught instanceof Error ? caught.message : String(caught || '');
    const message = raw.replace(/^Error:\s*/i, '').trim();
    if (!message || message.includes('<!doctype') || message.includes('<html')) {
      return fallback;
    }
    if (message === 'Failed to fetch') {
      return '无法连接到本地服务，请确认应用后端正在运行。';
    }
    return message;
  }

  function selectProvider(provider: ProviderSettings, selectedModel = '') {
    setProviderName(provider.name);
    setSelectedProviderName(provider.name);
    setBaseUrl(provider.baseUrl);
    setApiKey(provider.apiKey || '');
    setShowApiKey(false);
    setApiKeyConfigured(provider.apiKeyConfigured);
    setModel(provider.enabled ? selectedModel : '');
    setProviderModels(provider.models || []);
    setProviderModelTypes(modelTypesForModels(provider.models || [], provider.modelTypes));
    setModels((provider.models || []).map((item) => ({ id: item, display_name: item })));
  }

  function activeMcpServer() {
    return mcpServers.find((server) => server.name === mcpServerName) ?? mcpServers[0];
  }

  function updateSelectedProviderDraft(patch: Partial<ProviderSettings>) {
    setProviders((current) =>
      current.map((provider) =>
        provider.name === selectedProviderName ? { ...provider, ...patch } : provider,
      ),
    );
  }

  function currentProviderDraft(nextDefaultProviderName = defaultProviderName): ProviderSettings {
    const persistedProvider = providers.find((provider) => provider.name === selectedProviderName);
    return {
      name: providerName.trim(),
      authType: editingOpenAICodex ? 'chatgpt_oauth' : (persistedProvider?.authType || '') as ProviderSettings['authType'],
      baseUrl: editingOpenAICodex ? OPENAI_CODEX_BASE_URL : baseUrl,
      apiKey: editingOpenAICodex ? '' : apiKey || persistedProvider?.apiKey || '',
      models: providerModelsForSave(),
      modelTypes: modelTypesForModels(providerModelsForSave(), providerModelTypes),
      apiKeyConfigured: editingOpenAICodex ? false : apiKeyConfigured || Boolean(apiKey.trim()),
      enabled: nextDefaultProviderName === providerName.trim(),
    };
  }

  function mergedProviderDrafts(nextDefaultProviderName = defaultProviderName) {
    const draft = currentProviderDraft(nextDefaultProviderName);
    const next = providers.map((provider) =>
      provider.name === selectedProviderName || provider.name === draft.name
        ? { ...provider, ...draft }
        : { ...provider, enabled: provider.name === nextDefaultProviderName },
    );
    if (!next.some((provider) => provider.name === draft.name)) {
      next.push(draft);
    }
    return next;
  }

  function normalizedDefaultModel(nextProviders: ProviderSettings[], nextDefaultProviderName = defaultProviderName, nextDefaultModel = defaultModel) {
    const provider = nextProviders.find((item) => item.name === nextDefaultProviderName);
    if (!provider) {
      return '';
    }
    if (nextDefaultModel.trim() && !nextDefaultModel.includes('/')) {
      return qualifyModelName(provider.name, nextDefaultModel);
    }
    const { providerName: modelProviderName, modelName } = splitModelName(nextDefaultModel);
    if (modelProviderName === provider.name && modelName) {
      return nextDefaultModel.trim();
    }
    return defaultModelForProvider(provider);
  }

  function modelForSave(nextProviders: ProviderSettings[], nextDefaultModel: string) {
    const explicitModel = model.trim();
    if (explicitModel) {
      return unqualifyModelName(providerName.trim(), explicitModel);
    }
    const provider = nextProviders.find((item) => item.name === providerName.trim());
    const { providerName: defaultModelProviderName, modelName: defaultModelName } = splitModelName(nextDefaultModel);
    if (defaultModelProviderName === providerName.trim() && defaultModelName) {
      return defaultModelName;
    }
    return provider?.models?.[0] || '';
  }

  function providerModelsForSave() {
    const currentModel = model.trim();
    if (!currentModel) {
      return providerModels;
    }
    const currentProviderName = providerName.trim();
    const modelName = unqualifyModelName(currentProviderName, currentModel);
    if (!modelName || providerModels.includes(modelName)) {
      return providerModels;
    }
    return [...providerModels, modelName];
  }

  function transcriptionForSave(): TranscriptionSettings {
    const modelName = transcription.model.trim() || DEFAULT_TRANSCRIPTION_MODEL;
    return {
      apiKey: transcription.apiKey.trim(),
      apiKeyConfigured: transcription.apiKeyConfigured || Boolean(transcription.apiKey.trim()),
      workspaceId: transcription.workspaceId.trim(),
      model: modelName,
      endpoint: transcription.endpoint.trim(),
    };
  }

  function textToSpeechForSave(): TextToSpeechSettings {
    return {
      apiKey: textToSpeech.apiKey.trim(),
      apiKeyConfigured: textToSpeech.apiKeyConfigured || Boolean(textToSpeech.apiKey.trim()),
      workspaceId: textToSpeech.workspaceId.trim(),
      model: textToSpeech.model.trim() || DEFAULT_TTS_MODEL,
      voice: textToSpeech.voice.trim() || DEFAULT_TTS_VOICE,
      language: textToSpeech.language.trim() || DEFAULT_TTS_LANGUAGE,
      instructions: textToSpeech.instructions.trim() || DEFAULT_TTS_INSTRUCTIONS,
      endpoint: textToSpeech.endpoint.trim(),
      enabled: textToSpeech.enabled,
      playbackMode: normalizeTextToSpeechPlaybackMode(textToSpeech.playbackMode),
      voiceInputMode: normalizeTextToSpeechVoiceInputMode(textToSpeech.voiceInputMode),
      voiceSendMode: normalizeTextToSpeechVoiceSendMode(textToSpeech.voiceSendMode),
    };
  }

  function audioRoutingForSave(): AudioRoutingSettings {
    return {
      listenInputDeviceId: audioRouting.listenInputDeviceId.trim(),
      speakOutputDeviceId: audioRouting.speakOutputDeviceId.trim(),
    };
  }

  function removeLocalProvider(name: string) {
    const nextProviders = providers.filter((provider) => provider.name !== name);
    setProviders(nextProviders);
    const active = nextProviders.find((provider) => provider.name === selectedProviderName) ?? nextProviders.find((provider) => provider.enabled) ?? nextProviders[0];
    if (active) {
      selectProvider(active, active.enabled ? model : '');
    }
  }

  function updateActiveMcpServer(patch: Partial<McpServerSettings>) {
    const active = activeMcpServer();
    if (!active) {
      return;
    }
    setMcpServers((current) =>
      current.map((server) =>
        server.name === active.name ? { ...server, ...patch } : server,
      ),
    );
    if (patch.name !== undefined) {
      setMcpServerName(patch.name);
    }
  }

  function updateChannel(channel: ChannelConnection) {
    setChannels((current) => {
      if (current.some((item) => item.id === channel.id)) {
        return current.map((item) => item.id === channel.id ? channel : item);
      }
      return [...current, channel];
    });
  }

  async function refreshChannels() {
    setChannelLoading(true);
    try {
      setChannels(await listChannels());
    } catch (caught) {
      setError(String(caught));
    } finally {
      setChannelLoading(false);
    }
  }

  async function refreshCloudNodeBinding() {
    try {
      const status = await loadCloudNodeBinding();
      setCloudNodeBinding(status);
    } catch (caught) {
      setError(userFacingError(caught, '云端节点状态暂时无法读取。'));
    }
  }

  async function handleStartCloudNodeBinding() {
    const companyName = companySettings?.name.trim();
    if (!companyName) {
      setError('请先设置公司名称。');
      return;
    }
    setCloudNodeBusy(true);
    setError('');
    setMessage('');
    try {
      const status = await startCloudNodeBinding(companyName);
      setCloudNodeBinding(status);
      setMessage('二维码已生成，请使用手机 App 扫描。');
    } catch (caught) {
      setError(userFacingError(caught, '云端节点连接暂时无法发起。'));
    } finally {
      setCloudNodeBusy(false);
    }
  }

  async function handleStartCloudNodeDeviceReconnect() {
    setCloudNodeBusy(true);
    setError('');
    setMessage('');
    try {
      const status = await startCloudNodeDeviceReconnect();
      setCloudNodeBinding(status);
      setMessage('重新连接二维码已生成，请使用原来的手机 App 扫描。');
    } catch (caught) {
      setError(userFacingError(caught, '暂时无法生成重新连接二维码。'));
    } finally {
      setCloudNodeBusy(false);
    }
  }

  async function handlePollCloudNodeBinding() {
    setCloudNodeBusy(true);
    try {
      const status = await pollCloudNodeBinding();
      setCloudNodeBinding(status);
      if (status.status === 'connected') {
        setMessage(`已连接云端公司：${status.company?.name || '我的公司'}`);
        setError('');
      }
    } catch (caught) {
      setError(userFacingError(caught, '暂时无法检查绑定状态。'));
      await refreshCloudNodeBinding();
    } finally {
      setCloudNodeBusy(false);
    }
  }

  async function refreshChannelTargets() {
    try {
      const conversations = await listConversations();
      setChannelConversations(conversations);
      const companyOffice = conversations.find((conversation) => conversation.kind === 'company');
      const officeWorkspacePath = (companyOffice?.workspacePath || '').trim();
      setCompanyOfficeWorkspaceDraft(officeWorkspacePath);
      savedCompanyOfficeWorkspaceRef.current = officeWorkspacePath;
    } catch {
      // 远程办公默认接收人选项加载失败时，不影响其它设置项使用。
    }
  }

  async function chooseCompanyOfficeWorkspace() {
    setCompanyOfficeWorkspacePicking(true);
    setError('');
    try {
      const path = await pickWorkspaceDirectory(companyOfficeWorkspaceDraft || companyOfficeConversation?.workspacePath || workspacePath || undefined);
      if (path) {
        setCompanyOfficeWorkspaceDraft(path);
      }
    } catch {
      setError('系统目录选择器暂时无法打开。你可以直接输入办公室路径后保存，或稍后再试。');
    } finally {
      setCompanyOfficeWorkspacePicking(false);
    }
  }

  async function persistCompanyOfficeWorkspace() {
    const submittedSnapshot = currentSnapshots.companyOfficeWorkspace;
    if (!companyOfficeConversation) {
      throw new Error('请先生成董事长办公室。');
    }
    if (!submittedSnapshot) {
      throw new Error('办公室路径不能为空。');
    }
    setCompanyOfficeWorkspaceSaving(true);
    setError('');
    setMessage('');
    try {
      const conversation = await updateCompanyOfficeWorkspace(companyOfficeConversation.id, submittedSnapshot);
      setChannelConversations((current) => current.map((item) => (item.id === conversation.id ? conversation : item)));
      const savedWorkspacePath = (conversation.workspacePath || '').trim();
      savedCompanyOfficeWorkspaceRef.current = savedWorkspacePath;
      if (latestSnapshotsRef.current.companyOfficeWorkspace === submittedSnapshot) {
        setCompanyOfficeWorkspaceDraft(savedWorkspacePath);
      }
    } catch (caught) {
      throw new Error(userFacingError(caught, '办公室路径暂时保存失败，请稍后再试。'));
    } finally {
      setCompanyOfficeWorkspaceSaving(false);
    }
  }

  function openCompanyNameDialog() {
    if (!companySettings) {
      setError('公司设置还没有加载完成。');
      return;
    }
    if (!companyNameDirty) {
      setCompanyNameDraft(companySettings.name || '');
    }
    setError('');
    setMessage('');
    setCompanyNameDialogOpen(true);
  }

  function closeCompanyNameDialog() {
    if (companyNameSaving) {
      return;
    }
    setCompanyNameDialogOpen(false);
    markSettingsChanged(0);
  }

  async function persistCompanyName() {
    const submittedSnapshot = currentSnapshots.companyName;
    if (!companySettings) {
      throw new Error('公司设置还没有加载完成。');
    }
    const name = submittedSnapshot;
    if (!name) {
      throw new Error('公司名称不能为空。');
    }
    if (!companyNameCanSave(companySettings.name, name)) {
      return;
    }
    setCompanyNameSaving(true);
    setError('');
    setMessage('');
    try {
      const settings = await updateCompanyName(name);
      const theme = normalizeCompanyDecorationTheme(settings.decorationTheme);
      const chairmanStyle = normalizeOfficeBackgroundStyle(settings.chairmanOfficeStyle);
      const projectStyle = normalizeOfficeBackgroundStyle(settings.projectOfficeStyle);
      const normalized = {
        ...settings,
        decorationTheme: theme,
        chairmanOfficeStyle: chairmanStyle,
        projectOfficeStyle: projectStyle,
      };
      savedCompanyRef.current = companySnapshot(normalized);
      onCompanySaved(normalized);
      if (latestSnapshotsRef.current.companyName === submittedSnapshot) {
        setCompanySettings(normalized);
        setCompanyDecorationTheme(theme);
        setChairmanOfficeStyle(chairmanStyle);
        setProjectOfficeStyle(projectStyle);
        setCompanyNameDraft(normalized.name);
      }
    } catch (caught) {
      throw new Error(userFacingError(caught, '公司名称暂时保存失败，请稍后再试。'));
    } finally {
      setCompanyNameSaving(false);
    }
  }

  async function saveCompanyOwnerAppearance(appearance: string) {
    if (!companySettings) {
      setError('公司设置还没有加载完成。');
      return;
    }
    if (appearance === companySettings.owner?.appearance) {
      setCompanyOwnerAppearanceDialogOpen(false);
      return;
    }
    setCompanyOwnerAppearanceSaving(true);
    setError('');
    setMessage('');
    try {
      const settings = await updateCompanyOwnerAppearance(appearance);
      const theme = normalizeCompanyDecorationTheme(settings.decorationTheme);
      const normalized = { ...settings, decorationTheme: theme };
      setCompanySettings(normalized);
      setCompanyDecorationTheme(theme);
      savedCompanyRef.current = companySnapshot(normalized);
      onCompanySaved(normalized);
      setMessage('董事长形象已保存');
      setCompanyOwnerAppearanceDialogOpen(false);
    } catch (caught) {
      setError(`保存董事长形象失败：${userFacingError(caught, '董事长形象暂时保存失败，请稍后再试。')}`);
    } finally {
      setCompanyOwnerAppearanceSaving(false);
    }
  }

  function updateChannelDefaultTarget(value: string) {
    if (!value) {
      setChannelDefaultConversationId('');
      setChannelDefaultAgentId('');
      return;
    }
    const [conversationId = '', agentId = ''] = value.split('::');
    setChannelDefaultConversationId(conversationId);
    setChannelDefaultAgentId(agentId);
  }

  async function refreshSkillMarket(query = skillMarketQuery) {
    setSkillMarketLoading(true);
    setError('');
    try {
      setSkillMarketItems(await listSkillMarket(query));
    } catch (caught) {
      setError(String(caught));
    } finally {
      setSkillMarketLoading(false);
    }
  }

  async function refreshInstalledSkills(projects = skillProjectOptions) {
    setInstalledSkillsLoading(true);
    try {
      const globalSkills = await listSkills();
      setInstalledCompanySkills(globalSkills.filter((skill) => skill.source === 'user'));
      setInstalledSystemSkills(globalSkills.filter((skill) => skill.source === 'builtin'));

      const groups = await Promise.all(projects.map(async (workspace) => {
        try {
          const skills = await listSkills(workspace.path);
          return {
            workspace,
            skills: skills.filter((skill) => skill.source === 'project'),
          };
        } catch {
          return { workspace, skills: [] };
        }
      }));
      setInstalledProjectSkillGroups(groups.filter((group) => group.skills.length > 0));
    } finally {
      setInstalledSkillsLoading(false);
    }
  }

  async function buySkill(scope: 'project' | 'company') {
    if (!skillPurchaseTarget) {
      return;
    }
    const targetWorkspacePath = scope === 'project' ? skillProjectPath : '';
    setSkillPurchaseBusy(scope);
    setError('');
    setMessage('');
    try {
      const result = await purchaseSkill(skillPurchaseTarget.slug, scope, targetWorkspacePath);
      setSkillOptions(result.skills);
      setMessage(scope === 'company' ? `已采购到公司：${skillPurchaseTarget.displayName}` : `已采购到项目：${skillPurchaseTarget.displayName}`);
      setSkillPurchaseTarget(null);
      refreshInstalledSkills().catch(() => {});
    } catch (caught) {
      setError(String(caught));
    } finally {
      setSkillPurchaseBusy(null);
    }
  }

  async function importSkill() {
    const file = skillImportFileRef.current?.files?.[0];
    if (!file || file.size === 0) {
      setError('请选择要导入的技能 zip 包');
      return;
    }
    const targetWorkspacePath = skillImportScope === 'project' ? skillProjectPath : '';
    if (skillImportScope === 'project' && !targetWorkspacePath) {
      setError('请先选择要导入的项目目录');
      return;
    }
    setSkillImportBusy(true);
    setError('');
    setMessage('');
    try {
      const result = await importSkillZip(file, skillImportScope, targetWorkspacePath);
      setSkillOptions(result.skills);
      setMessage(skillImportScope === 'company' ? `已导入到公司：${result.name}` : `已导入到项目：${result.name}`);
      setSkillImportDialogOpen(false);
      setSkillMarketSubTab('installed');
      await refreshInstalledSkills();
    } catch (caught) {
      setError(String(caught));
    } finally {
      setSkillImportBusy(false);
    }
  }

  async function chooseSkillProjectDirectory() {
    const path = await pickWorkspaceDirectory(skillProjectPath || workspacePath || undefined);
    if (path) {
      setSkillProjectPath(path);
    }
  }

  async function removeInstalledSkill(skill: SkillOption) {
    if (activeInstalledSkillGroup.source === 'builtin') {
      return;
    }
    const confirmed = window.confirm(`确定删除技能“${skill.label || skill.name}”吗？`);
    if (!confirmed) {
      return;
    }
    setDeletingSkillName(skill.name);
    setError('');
    setMessage('');
    try {
      const result = await deleteSkill(skill.name, activeInstalledSkillGroup.source, activeInstalledSkillGroup.workspacePath);
      setSkillOptions(result.skills);
      setMessage(`已删除技能：${skill.label || skill.name}`);
      await refreshInstalledSkills();
    } catch (caught) {
      setError(String(caught));
    } finally {
      setDeletingSkillName('');
    }
  }

  async function refreshAudioDeviceOptions(showSuccess = false) {
    setAudioDevicesLoading(true);
    setAudioDevicesError('');
    try {
      const devices = await listAudioDevices();
      setAudioDevices(devices);
      if (showSuccess) {
        setMessage('音频设备列表已刷新');
      }
    } catch (caught) {
      setAudioDevicesError(userFacingError(caught, '音频设备暂时无法读取，请稍后重试。'));
    } finally {
      setAudioDevicesLoading(false);
    }
  }

  useEffect(() => {
    if (!open) {
      return;
    }
    let cancelled = false;
    setSettingsInitialized(false);
    setError('');
    setMessage('');
    setProxyHttp('');
    setProxyHttps('');
    setProxyNoProxy('');
    const modelSettingsLoad = loadModelSettings()
      .then((settings) => {
        const nextProviders = settings.providers.length > 0
          ? settings.providers
          : [{ name: settings.providerName || 'custom', baseUrl: settings.baseUrl, apiKey: settings.apiKey || '', models: settings.model ? [settings.model] : [], modelTypes: {}, apiKeyConfigured: settings.apiKeyConfigured, enabled: true }];
        const nextDefaultProviderName = splitModelName(settings.defaultModel).providerName || settings.providerName || nextProviders[0]?.name || '';
        const nextDefaultReasoningEffort = settings.defaultReasoningEffort || '';
        setProviders(nextProviders);
        setPersistedProviderNames(nextProviders.map((provider) => provider.name));
        setTemperature(settings.temperature);
        setMaxOutputTokens(settings.maxOutputTokens);
        setDefaultProviderName(nextDefaultProviderName);
        setDefaultModel(settings.defaultModel);
        setDefaultReasoningEffort(nextDefaultReasoningEffort);
        const active = nextProviders.find((item) => item.enabled) ?? nextProviders[0];
        savedModelRef.current = modelSnapshot({
          providers: nextProviders,
          defaultModel: settings.defaultModel,
          defaultReasoningEffort: nextDefaultReasoningEffort,
          temperature: settings.temperature,
          maxOutputTokens: settings.maxOutputTokens,
        });
        selectProvider(active, settings.model);
      })
      .catch((caught) => setError(String(caught)));
    const openAICodexStatusLoad = loadOpenAICodexStatus()
      .then(setOpenAICodexStatus)
      .catch(() => setOpenAICodexStatus({ available: false, authenticated: false, rateLimits: {} }));
    const transcriptionSettingsLoad = loadTranscriptionSettings()
      .then((settings) => {
        const nextTranscription = transcriptionDraftFromSettings(settings);
        setTranscription(nextTranscription);
        setShowTranscriptionApiKey(false);
        savedTranscriptionRef.current = transcriptionSnapshot(nextTranscription);
      })
      .catch((caught) => setError(`加载语音转文字配置失败：${userFacingError(caught, '语音转文字配置暂时无法加载。')}`));
    const textToSpeechSettingsLoad = loadTextToSpeechSettings()
      .then((settings) => {
        const nextTextToSpeech = textToSpeechDraftFromSettings(settings);
        setTextToSpeech(nextTextToSpeech);
        setShowTextToSpeechApiKey(false);
        savedTextToSpeechRef.current = textToSpeechSnapshot(nextTextToSpeech);
      })
      .catch((caught) => setError(`加载语音合成配置失败：${userFacingError(caught, '语音合成配置暂时无法加载。')}`));
    const audioRoutingSettingsLoad = loadAudioRoutingSettings()
      .then((settings) => {
        const nextAudioRouting = audioRoutingDraftFromSettings(settings);
        setAudioRouting(nextAudioRouting);
        savedAudioRoutingRef.current = audioRoutingSnapshot(nextAudioRouting);
      })
      .catch((caught) => setError(`加载音频路由配置失败：${userFacingError(caught, '音频路由配置暂时无法加载。')}`));
    const proxySettingsLoad = loadProxySettings()
      .then((proxy) => {
        setProxyHttp(proxy.http);
        setProxyHttps(proxy.https);
        setProxyNoProxy(proxy.noProxy.join(', '));
        savedProxyRef.current = JSON.stringify({ http: proxy.http, https: proxy.https, noProxy: proxy.noProxy.join(', ') });
      })
      .catch(() => {});
    const webSearchSettingsLoad = loadWebSearchSettings()
      .then((settings) => {
        const nextWebSearch = webSearchDraftFromSettings(settings);
        setWebSearch(nextWebSearch);
        setShowWebSearchApiKey(false);
        savedWebSearchRef.current = webSearchSnapshot(nextWebSearch);
      })
      .catch((caught) => setError(`加载联网搜索配置失败：${userFacingError(caught, '联网搜索配置暂时无法加载。')}`));
    const mcpSettingsLoad = loadMcpSettings()
      .then((settings) => {
        setMcpServers(settings.servers);
        setMcpServerName(settings.servers[0]?.name ?? '');
        savedMcpRef.current = JSON.stringify(settings.servers);
      })
      .catch(() => {});
    const agentSettingsLoad = loadAgentSettings()
      .then((settings) => {
        const normalized = normalizeAgentSettings(settings);
        setAgentSettings(normalized);
        savedAgentRef.current = JSON.stringify(normalized);
        setActiveAgentId(normalized.items[0]?.id || '');
      })
      .catch((caught) => setError(String(caught)));
    const teamSettingsLoad = loadTeamSettings()
      .then((settings) => {
        const normalized = normalizeTeamSettings(settings);
        setTeamSettings(normalized);
        savedTeamRef.current = JSON.stringify(normalized);
        setActiveTeamId(firstEditableTeamId(normalized));
      })
      .catch((caught) => setError(String(caught)));
    const companySettingsLoad = loadCompanySettings()
      .then((settings) => {
        const theme = normalizeCompanyDecorationTheme(settings.decorationTheme);
        const chairmanStyle = normalizeOfficeBackgroundStyle(settings.chairmanOfficeStyle);
        const projectStyle = normalizeOfficeBackgroundStyle(settings.projectOfficeStyle);
        const normalized = {
          ...settings,
          decorationTheme: theme,
          chairmanOfficeStyle: chairmanStyle,
          projectOfficeStyle: projectStyle,
        };
        setCompanySettings(normalized);
        setCompanyNameDraft(normalized.name || '');
        setCompanyDecorationTheme(theme);
        setChairmanOfficeStyle(chairmanStyle);
        setProjectOfficeStyle(projectStyle);
        savedCompanyRef.current = companySnapshot(normalized);
      })
      .catch((caught) => setError(`加载公司设置失败：${userFacingError(caught, '公司设置暂时无法加载。')}`));
    setCompanyEmployeeCount(null);
    listEmployees()
      .then((employees) => setCompanyEmployeeCount(employees.length))
      .catch(() => setCompanyEmployeeCount(null));
    listToolOptions().then(setToolOptions).catch(() => {});
    listSkills().then(setSkillOptions).catch(() => {});
    listWorkspaceOptions()
      .then((options) => {
        setSkillProjectOptions(options);
        setSkillProjectPath((current) => current || workspacePath || options[0]?.path || '');
        refreshInstalledSkills(options).catch(() => {});
      })
      .catch(() => {});
    refreshSkillMarket('');
    refreshChannels();
    refreshCloudNodeBinding();
    refreshChannelTargets();
    const channelSettingsLoad = loadChannelSettings()
      .then((settings) => {
        setChannelDefaultWorkspacePath(settings.defaultWorkspacePath || '');
        setChannelDefaultConversationId(settings.defaultConversationId || '');
        setChannelDefaultAgentId(settings.defaultAgentId || '');
        savedChannelRef.current = JSON.stringify({
          defaultWorkspacePath: settings.defaultWorkspacePath || '',
          defaultConversationId: settings.defaultConversationId || '',
          defaultAgentId: settings.defaultAgentId || '',
        });
      })
      .catch(() => {});
    void Promise.allSettled([
      modelSettingsLoad,
      openAICodexStatusLoad,
      transcriptionSettingsLoad,
      textToSpeechSettingsLoad,
      audioRoutingSettingsLoad,
      proxySettingsLoad,
      webSearchSettingsLoad,
      mcpSettingsLoad,
      agentSettingsLoad,
      teamSettingsLoad,
      companySettingsLoad,
      channelSettingsLoad,
    ]).then(() => {
      if (!cancelled) {
        setSettingsInitialized(true);
      }
    });
    return () => {
      cancelled = true;
    };
  }, [open]);

  useEffect(() => {
    if (!shouldLoadAudioDevices(tab, speechSettingsTab, audioDevicesLoadedRef.current)) {
      return;
    }
    audioDevicesLoadedRef.current = true;
    void refreshAudioDeviceOptions();
  }, [tab, speechSettingsTab]);

  useEffect(() => {
    function closeModelMenu(event: MouseEvent) {
      if (!modelPickerRef.current?.contains(event.target as Node)) {
        setModelMenuOpen(false);
      }
    }
    document.addEventListener('mousedown', closeModelMenu);
    return () => document.removeEventListener('mousedown', closeModelMenu);
  }, []);

  useEffect(() => {
    if (!skillProjectPath && workspacePath) {
      setSkillProjectPath(workspacePath);
    }
  }, [skillProjectPath, workspacePath]);

  useEffect(() => {
    const weixin = channels.find((channel) => channel.id === 'weixin');
    if (!open || weixin?.status !== 'pending' || !weixin.qrPayload) {
      return;
    }
    let stopped = false;
    const timer = window.setInterval(() => {
      pollWeixinLogin()
        .then((channel) => {
          if (!stopped) {
            updateChannel(channel);
            setError('');
          }
        })
        .catch((caught) => {
          if (!stopped) {
            setError(String(caught));
          }
        });
    }, 2500);
    return () => {
      stopped = true;
      window.clearInterval(timer);
    };
  }, [channels]);

  useEffect(() => {
    if (!open || cloudNodeBinding?.status !== 'pending') {
      return;
    }
    let stopped = false;
    let polling = false;
    const timer = window.setInterval(() => {
      if (polling) return;
      polling = true;
      pollCloudNodeBinding()
        .then((status) => {
          if (!stopped) {
            setCloudNodeBinding(status);
            if (status.status === 'connected') {
              setMessage(`已连接云端公司：${status.company?.name || '我的公司'}`);
              setError('');
            }
          }
        })
        .catch((caught) => {
          if (!stopped) {
            setError(userFacingError(caught, '暂时无法检查绑定状态。'));
            loadCloudNodeBinding().then(setCloudNodeBinding).catch(() => {});
          }
        })
        .finally(() => {
          polling = false;
        });
    }, Math.max(1000, (cloudNodeBinding.pollInterval || 3) * 1000));
    return () => {
      stopped = true;
      window.clearInterval(timer);
    };
  }, [cloudNodeBinding?.pollInterval, cloudNodeBinding?.status, open]);

  useEffect(() => {
    if (!openAICodexLogin || openAICodexLogin.state !== 'pending') {
      return;
    }
    let stopped = false;
    let polling = false;
    const timer = window.setInterval(() => {
      if (polling) return;
      polling = true;
      pollOpenAICodexLogin(openAICodexLogin.id)
        .then(async (login) => {
          if (stopped) return;
          if (login.state === 'completed') {
            const status = await loadOpenAICodexStatus();
            if (stopped) return;
            setOpenAICodexStatus(status);
            await refreshOpenAICodexModels(true);
            if (stopped) return;
            setOpenAICodexLogin(login);
            markSettingsChanged(0);
            setMessage('ChatGPT 登录完成，模型配置会自动保存。');
          } else if (login.state === 'failed') {
            setOpenAICodexLogin(login);
            setOpenAICodexError(login.error || 'ChatGPT 登录没有完成，请重试。');
          } else {
            setOpenAICodexLogin(login);
          }
        })
        .catch((caught) => {
          if (!stopped) {
            setOpenAICodexError(userFacingError(caught, '暂时无法检查 ChatGPT 登录状态。'));
          }
        })
        .finally(() => {
          polling = false;
        });
    }, 1000);
    return () => {
      stopped = true;
      window.clearInterval(timer);
    };
  }, [openAICodexLogin?.id, openAICodexLogin?.state]);

  function applyOpenAICodexModels(items: OpenAICodexModel[]) {
    const modelIDs = items.map((item) => item.id).filter(Boolean);
    const options = items.map((item) => ({ id: item.id, display_name: item.displayName || item.id }));
    setProviderModels(modelIDs);
    setProviderModelTypes((current) => modelTypesForModels(modelIDs, current));
    setModels(options);
    setProviders((current) => current.map((provider) => provider.name === OPENAI_CODEX_PROVIDER
      ? { ...provider, authType: 'chatgpt_oauth', baseUrl: OPENAI_CODEX_BASE_URL, apiKey: '', apiKeyConfigured: false, models: modelIDs, modelTypes: modelTypesForModels(modelIDs, provider.modelTypes) }
      : provider));
    if (!modelIDs.includes(model)) {
      setModel(modelIDs[0] || '');
    }
    if (defaultProviderName === OPENAI_CODEX_PROVIDER && !modelIDs.includes(splitModelName(defaultModel).modelName)) {
      setDefaultModel(modelIDs[0] ? `${OPENAI_CODEX_PROVIDER}/${modelIDs[0]}` : '');
    }
  }

  async function refreshOpenAICodexModels(silent = false) {
    setLoading(true);
    try {
      const result = await loadOpenAICodexModels();
      applyOpenAICodexModels(result.models);
      if (!silent) {
        setMessage(result.warning || `已获取 ${result.models.length} 个 Codex 模型`);
      }
    } catch (caught) {
      setOpenAICodexError(userFacingError(caught, 'Codex 模型列表暂时无法读取。'));
    } finally {
      setLoading(false);
    }
  }

  function addOpenAICodexProvider() {
    const existing = providers.find((provider) => provider.name === OPENAI_CODEX_PROVIDER);
    if (existing) {
      const selectedModel = selectedProviderName === OPENAI_CODEX_PROVIDER && existing.enabled ? model : existing.models[0] || '';
      selectProvider(existing, selectedModel);
      return;
    }
    const next: ProviderSettings = {
      name: OPENAI_CODEX_PROVIDER,
      authType: 'chatgpt_oauth',
      baseUrl: OPENAI_CODEX_BASE_URL,
      apiKey: '',
      models: [],
      modelTypes: {},
      apiKeyConfigured: false,
      enabled: providers.length === 0,
    };
    setProviders((current) => [...current, next]);
    if (providers.length === 0) {
      setDefaultProviderName(OPENAI_CODEX_PROVIDER);
    }
    selectProvider(next);
    setMessage('已添加实验性 ChatGPT / Codex Provider');
    setError('');
  }

  async function beginOpenAICodexLogin(method: OpenAICodexLogin['method']) {
    const loginWindow = method === 'browser' ? window.open('about:blank', '_blank') : null;
    if (loginWindow) {
      loginWindow.opener = null;
    }
    setOpenAICodexBusy(true);
    setOpenAICodexError('');
    try {
      const login = await startOpenAICodexLogin(method);
      setOpenAICodexLogin(login);
      const target = login.authorizationUrl || login.verificationUrl;
      if (target) {
        if (loginWindow && !loginWindow.closed) {
          loginWindow.location.replace(target);
        } else {
          window.open(target, '_blank', 'noopener,noreferrer');
        }
      }
    } catch (caught) {
      loginWindow?.close();
      setOpenAICodexError(userFacingError(caught, 'ChatGPT 登录暂时无法启动。'));
    } finally {
      setOpenAICodexBusy(false);
    }
  }

  async function disconnectOpenAICodex() {
    setOpenAICodexBusy(true);
    setOpenAICodexError('');
    try {
      const status = await logoutOpenAICodex();
      setOpenAICodexStatus(status);
      setOpenAICodexLogin(null);
      setMessage('已退出 nocode 的 ChatGPT 登录');
    } catch (caught) {
      setOpenAICodexError(userFacingError(caught, '退出 ChatGPT 登录失败。'));
    } finally {
      setOpenAICodexBusy(false);
    }
  }

  async function fetchModels() {
	if (editingOpenAICodex) {
		await refreshOpenAICodexModels();
		return;
	}
    setLoading(true);
    setError('');
    setMessage('');
    try {
      const next = await fetchModelOptions(providerName, baseUrl, apiKey);
      setModels(next);
      setModelMenuOpen(next.length > 0);
      if (!model.trim() && next.length > 0) {
        setModel(next[0].id);
      }
      setMessage(`已拉取 ${next.length} 个模型`);
    } catch (caught) {
      setError(String(caught));
    } finally {
      setLoading(false);
    }
  }

  async function persistModelSettings() {
    const submittedSnapshot = currentSnapshots.model;
    setSaving(true);
    setMessage('');
    try {
      const submittedDefaultProviderName = defaultProviderName.trim();
      const submittedDefaultModel = defaultModel.trim();
      const savedProviderName = providerName.trim();
      const nextProviderDrafts = mergedProviderDrafts(submittedDefaultProviderName);
      const nextDefaultModel = normalizedDefaultModel(nextProviderDrafts, submittedDefaultProviderName, submittedDefaultModel);
      const nextModel = modelForSave(nextProviderDrafts, nextDefaultModel);
      const nextProviderModels = nextProviderDrafts.find((provider) => provider.name === savedProviderName)?.models || providerModels;
      const settings = await saveModelSettings(providerName, selectedProviderName, baseUrl, apiKey, nextModel, nextDefaultModel, defaultReasoningEffort, nextProviderModels, nextProviderDrafts, temperature, maxOutputTokens);
      const nextProviders = settings.providers.length > 0
        ? settings.providers
        : [{ name: settings.providerName || 'custom', baseUrl: settings.baseUrl, apiKey: settings.apiKey || '', models: settings.model ? [settings.model] : [], modelTypes: {}, apiKeyConfigured: settings.apiKeyConfigured, enabled: true }];
      const savedProvider = nextProviders.find((provider) => provider.name === savedProviderName) ?? nextProviders.find((provider) => provider.enabled) ?? nextProviders[0];
      setPersistedProviderNames(nextProviders.map((provider) => provider.name));
      savedModelRef.current = modelSnapshot({
        providers: nextProviders,
        defaultModel: settings.defaultModel,
        defaultReasoningEffort: settings.defaultReasoningEffort || '',
        temperature: settings.temperature,
        maxOutputTokens: settings.maxOutputTokens,
      });
      if (latestSnapshotsRef.current.model === submittedSnapshot) {
        setProviders(nextProviders);
        setProviderName(savedProvider.name);
        setBaseUrl(savedProvider.baseUrl);
        setModel(savedProvider.enabled ? settings.model : '');
        setProviderModels(savedProvider.models || []);
        setProviderModelTypes(modelTypesForModels(savedProvider.models || [], savedProvider.modelTypes));
        setTemperature(settings.temperature);
        setMaxOutputTokens(settings.maxOutputTokens);
        setDefaultProviderName(splitModelName(settings.defaultModel).providerName || settings.providerName || nextProviders[0]?.name || '');
        setDefaultModel(settings.defaultModel);
        setDefaultReasoningEffort(settings.defaultReasoningEffort || '');
        setApiKey('');
        setShowApiKey(false);
        setApiKeyConfigured(savedProvider.apiKeyConfigured);
        setSelectedProviderName(savedProvider.name);
      }
      onSaved(settings);
    } catch (caught) {
      throw new Error(userFacingError(caught, '模型配置暂时保存失败，请稍后再试。'));
    } finally {
      setSaving(false);
    }
  }

  async function removeProvider(name: string) {
    if (providers.length <= 1 || deletingProvider) {
      return;
    }
    setDeletingProvider(name);
    setError('');
    setMessage('');
    if (!persistedProviderNames.includes(name)) {
      removeLocalProvider(name);
      setMessage(`已删除 Provider：${name}`);
      setDeletingProvider('');
      return;
    }
    try {
      const settings = await deleteModelProvider(name);
      const nextProviders = settings.providers.length > 0
        ? settings.providers
        : [{ name: settings.providerName || 'custom', baseUrl: settings.baseUrl, apiKey: settings.apiKey || '', models: settings.model ? [settings.model] : [], modelTypes: {}, apiKeyConfigured: settings.apiKeyConfigured, enabled: true }];
      setProviders(nextProviders);
      setPersistedProviderNames(nextProviders.map((provider) => provider.name));
      setTemperature(settings.temperature);
      setMaxOutputTokens(settings.maxOutputTokens);
      setDefaultProviderName(splitModelName(settings.defaultModel).providerName || settings.providerName || nextProviders[0]?.name || '');
      setDefaultModel(settings.defaultModel);
      setDefaultReasoningEffort(settings.defaultReasoningEffort || '');
      const active = nextProviders.find((item) => item.enabled) ?? nextProviders[0];
      selectProvider(active, settings.model);
      savedModelRef.current = modelSnapshot({
        providers: nextProviders,
        defaultModel: settings.defaultModel,
        defaultReasoningEffort: settings.defaultReasoningEffort || '',
        temperature: settings.temperature,
        maxOutputTokens: settings.maxOutputTokens,
      });
      onSaved(settings);
      setMessage(`已删除 Provider：${name}`);
    } catch (caught) {
      if (String(caught).includes('not found')) {
        removeLocalProvider(name);
        setPersistedProviderNames((current) => current.filter((item) => item !== name));
        setMessage(`已删除 Provider：${name}`);
        return;
      }
      setError(String(caught));
    } finally {
      setDeletingProvider('');
    }
  }

  function addProvider() {
    let index = providers.length + 1;
    let name = `provider${index}`;
    while (providers.some((item) => item.name === name)) {
      index += 1;
      name = `provider${index}`;
    }
	const next: ProviderSettings = { name, authType: 'api_key', baseUrl: '', apiKey: '', models: [], modelTypes: {}, apiKeyConfigured: false, enabled: false };
    setProviders((current) => [...current, next]);
    selectProvider(next);
    setMessage('');
    setError('');
  }

  function updateProviderName(value: string) {
    const nextName = value.trim();
    if (selectedProviderName === defaultProviderName) {
      setDefaultProviderName(nextName);
      const modelName = splitModelName(defaultModel).modelName;
      setDefaultModel(nextName && modelName ? `${nextName}/${modelName}` : '');
    }
    setProviderName(value);
  }

  function addProviderModel() {
    const nextModel = model.trim();
    if (!nextModel || providerModels.includes(nextModel)) {
      return;
    }
    const nextModels = [...providerModels, nextModel];
    const nextModelTypes = { ...providerModelTypes, [nextModel]: 'text' as ModelType };
    setProviderModels(nextModels);
    setProviderModelTypes(nextModelTypes);
    updateSelectedProviderDraft({ models: nextModels, modelTypes: nextModelTypes });
    if (providerName === defaultProviderName && !defaultModel) {
      setDefaultModel(`${providerName}/${nextModel}`);
    }
    setModel('');
  }

  function removeProviderModel(name: string) {
    const nextModels = providerModels.filter((item) => item !== name);
    const nextModelTypes = modelTypesForModels(nextModels, providerModelTypes);
    setProviderModels(nextModels);
    setProviderModelTypes(nextModelTypes);
    updateSelectedProviderDraft({ models: nextModels, modelTypes: nextModelTypes });
    if (defaultModel === `${providerName}/${name}`) {
      setDefaultModel(nextModels[0] ? `${providerName}/${nextModels[0]}` : '');
    }
  }

  function updateProviderModelMultimodal(name: string, enabled: boolean) {
    const nextModelTypes = { ...providerModelTypes, [name]: enabled ? 'multimodal' as ModelType : 'text' as ModelType };
    setProviderModelTypes(nextModelTypes);
    updateSelectedProviderDraft({ modelTypes: nextModelTypes });
  }

  async function persistProxySettings() {
    const submittedProxySnapshot = currentSnapshots.proxy;
    const submittedWebSearchSnapshot = currentSnapshots.webSearch;
    const submittedWebSearch = webSearch;
    setProxySaving(true);
    setMessage('');
    try {
      const noProxy = proxyNoProxy.split(',').map((item) => item.trim()).filter(Boolean);
      const [proxySettings, webSearchSettings] = await Promise.all([
        saveProxySettings(proxyHttp, proxyHttps, noProxy),
        saveWebSearchSettings(submittedWebSearch),
      ]);
      savedProxyRef.current = JSON.stringify({ http: proxySettings.http, https: proxySettings.https, noProxy: proxySettings.noProxy.join(', ') });
      const nextWebSearch = mergeWebSearchSaveResponse(
        webSearchDraftFromSettings(webSearchSettings),
        submittedWebSearch,
      );
      savedWebSearchRef.current = webSearchSnapshot(nextWebSearch);
      if (latestSnapshotsRef.current.proxy === submittedProxySnapshot) {
        setProxyHttp(proxySettings.http);
        setProxyHttps(proxySettings.https);
        setProxyNoProxy(proxySettings.noProxy.join(', '));
      }
      setWebSearch((current) => (
        webSearchSnapshot(current) === submittedWebSearchSnapshot
          ? nextWebSearch
          : current
      ));
    } catch (caught) {
      throw new Error(userFacingError(caught, '网络设置暂时保存失败，请稍后再试。'));
    } finally {
      setProxySaving(false);
    }
  }

  async function testWebSearchConnection() {
    setWebSearchTesting(true);
    setError('');
    setMessage('');
    try {
      await testWebSearchSettings(webSearch);
      setMessage('联网搜索连接正常');
    } catch (caught) {
      setError(userFacingError(caught, '联网搜索连接测试失败，请检查服务配置。'));
    } finally {
      setWebSearchTesting(false);
    }
  }

  async function toggleWebSearchApiKey() {
    if (showWebSearchApiKey) {
      setShowWebSearchApiKey(false);
      return;
    }
    if (activeWebSearchProvider.apiKey || !activeWebSearchProvider.apiKeyConfigured) {
      setShowWebSearchApiKey(true);
      return;
    }
    setWebSearchKeyRevealing(true);
    setError('');
    try {
      const apiKey = await revealWebSearchApiKey(webSearch.provider);
      setWebSearch((current) => {
        const next = {
          ...current,
          providers: {
            ...current.providers,
            [current.provider]: {
              ...current.providers[current.provider],
              apiKey,
            },
          },
        };
        savedWebSearchRef.current = webSearchSnapshot(next);
        return next;
      });
      setShowWebSearchApiKey(true);
    } catch (caught) {
      setError(userFacingError(caught, '联网搜索 API Key 暂时无法读取。'));
    } finally {
      setWebSearchKeyRevealing(false);
    }
  }

  function addMcpServer() {
    let index = mcpServers.length + 1;
    let name = `mcp${index}`;
    while (mcpServers.some((server) => server.name === name)) {
      index += 1;
      name = `mcp${index}`;
    }
    const next: McpServerSettings = {
      name,
      type: 'stdio',
      command: '',
      url: '',
      args: [],
      env: [],
      passEnv: [],
      bearerTokenEnv: '',
      headers: [],
      envHeaders: [],
      cwd: '',
      enabled: true,
      permissionMode: 'ask',
    };
    setMcpServers((current) => [...current, next]);
    setMcpServerName(name);
    setMessage('');
    setError('');
  }

  function removeMcpServer(name: string) {
    setMcpServers((current) => {
      const next = current.filter((server) => server.name !== name);
      setMcpServerName(next[0]?.name ?? '');
      return next;
    });
  }

  async function persistMcpSettings() {
    const submittedSnapshot = currentSnapshots.mcp;
    const submittedServers = mcpServers;
    setMcpSaving(true);
    setMessage('');
    try {
      const settings = await saveMcpSettings(submittedServers);
      savedMcpRef.current = JSON.stringify(settings.servers);
      if (latestSnapshotsRef.current.mcp === submittedSnapshot) {
        setMcpServers(settings.servers);
        setMcpServerName(settings.servers[0]?.name ?? '');
      }
    } catch (caught) {
      throw new Error(userFacingError(caught, 'MCP 设置暂时保存失败，请稍后再试。'));
    } finally {
      setMcpSaving(false);
    }
  }

  function activeAgent() {
    return agentSettings.items.find((agent) => agent.id === activeAgentId) ?? agentSettings.items[0];
  }

  function updateActiveAgent(patch: Partial<AgentConfig>) {
    const active = activeAgent();
    if (!active) {
      return;
    }
    const previousID = active.id;
    setAgentSettings((current) => ({
      ...current,
      items: current.items.map((agent) => agent.id === previousID ? { ...agent, ...patch } : agent),
    }));
    if (patch.id !== undefined) {
      setActiveAgentId(patch.id);
    }
  }

  function nextAgentId() {
    const used = new Set(agentSettings.items.map((agent) => agent.id));
    for (let index = 1; ; index += 1) {
      const candidate = String(index).padStart(3, '0');
      if (!used.has(candidate)) {
        return candidate;
      }
    }
  }

  function createAgent() {
    const id = nextAgentId();
    const next: AgentConfig = {
      id,
      name: '新岗位',
      description: '',
      builtIn: false,
      enabled: true,
      systemPrompt: '',
      promptSources: [{ path: 'AGENTS.md', enabled: true }],
      toolbox: {
        toolGroups: [],
        tools: ['*'],
        disabledTools: [],
        skills: ['*'],
        disabledMcpServers: [],
      },
      modelName: '',
      reasoningEffort: '',
    };
    setAgentSettings((current) => ({ ...current, items: [...current.items, next] }));
    setActiveAgentId(id);
    setAgentConfigDialog(null);
    setAgentPromptOpen(false);
    setAgentToolboxDialog(null);
  }

  function removeAgent(id: string) {
    setAgentSettings((current) => {
      const agent = current.items.find((item) => item.id === id);
      if (!agent) {
        return current;
      }
      const next = current.items.filter((item) => item.id !== id);
      if (next.length === 0) {
        return current;
      }
      if (activeAgentId === id) {
        setActiveAgentId(next[0].id);
      }
      return { ...current, items: next };
    });
  }

  function updateActiveAgentToolbox(key: 'skills' | 'mcpServers', value: string, enabled: boolean) {
    const active = activeAgent();
    if (!active) {
      return;
    }
    if (key === 'mcpServers') {
      const disabled = new Set(active.toolbox.disabledMcpServers || []);
      if (enabled) disabled.delete(value); else disabled.add(value);
      updateActiveAgent({ toolbox: { ...active.toolbox, disabledMcpServers: [...disabled] } });
      return;
    }
    const all = capabilityNames(key);
    const configured = active.toolbox.skills || [];
    const current = configured.includes('*') ? all : configured;
    const next = enabled ? [...new Set([...current, value])] : current.filter((item) => item !== value);
    updateActiveAgent({ toolbox: { ...active.toolbox, skills: next } });
  }

  function updateActiveAgentTool(name: string, enabled: boolean) {
    const active = activeAgent();
    if (!active) {
      return;
    }
    const option = toolOptions.find((tool) => tool.name === name);
    if (!toolConfigurableForRole(option, 'employee')) return;
    const toolbox = active.toolbox;
    const disabled = new Set(toolbox.disabledTools || []);
    const tools = new Set(toolbox.tools || []);
    if (enabled) {
      disabled.delete(name);
      if (!toolSelected(toolbox, toolOptions.find((tool) => tool.name === name))) {
        tools.add(name);
      }
    } else {
      tools.delete(name);
      disabled.add(name);
    }
    updateActiveAgent({ toolbox: { ...toolbox, tools: [...tools], disabledTools: [...disabled] } });
  }

  function updateActiveAgentToolGroup(groupId: string, enabled: boolean) {
    const active = activeAgent();
    if (!active) {
      return;
    }
    const toolbox = active.toolbox;
    const groups = new Set(toolbox.toolGroups || []);
    const disabled = new Set(toolbox.disabledTools || []);
    const groupTools = toolOptions.filter((tool) => tool.groupId === groupId && toolConfigurableForRole(tool, 'employee'));
    if (enabled) {
      groups.add(groupId);
      groupTools.forEach((tool) => disabled.delete(tool.name));
    } else {
      groups.delete(groupId);
      groupTools.forEach((tool) => disabled.add(tool.name));
    }
    updateActiveAgent({ toolbox: { ...toolbox, toolGroups: [...groups], disabledTools: [...disabled] } });
  }

  async function persistAgentSettings() {
    const submittedSnapshot = currentSnapshots.agents;
    const submittedSettings = withDefaultAgentPromptSource(agentSettings);
    setAgentSaving(true);
    setMessage('');
    try {
      const settings = normalizeAgentSettings(await saveAgentSettings(submittedSettings));
      savedAgentRef.current = JSON.stringify(settings);
      if (latestSnapshotsRef.current.agents === submittedSnapshot) {
        setAgentSettings(settings);
        const nextActive = settings.items.some((agent) => agent.id === activeAgentId) ? activeAgentId : settings.items[0]?.id || '';
        setActiveAgentId(nextActive);
      }
      onAgentsSaved(settings);
    } catch (caught) {
      throw new Error(userFacingError(caught, '岗位配置暂时保存失败，请稍后再试。'));
    } finally {
      setAgentSaving(false);
    }
  }

  async function restoreActiveBuiltInAgentDefault() {
    const active = activeAgent();
    if (!active?.builtIn) {
      return;
    }
    setAgentRestoring(true);
    setError('');
    setMessage('');
    try {
      const defaults = normalizeAgentSettings(await loadDefaultAgentSettings());
      const restored = resetBuiltInAgentToDefault(active, defaults.items);
      if (!restored) {
        setError('没有找到这个内置岗位的默认配置。');
        return;
      }
      setAgentSettings((current) => ({
        ...current,
        items: current.items.map((agent) => agent.id === active.id ? restored : agent),
      }));
      setAgentConfigDialog(null);
      setAgentPromptOpen(false);
      setAgentToolboxDialog(null);
      setMessage('已恢复到内置默认配置，正在自动保存。');
    } catch (caught) {
      setError(String(caught));
    } finally {
      setAgentRestoring(false);
    }
  }

  function activeTeam() {
    const teams = editableTeams(teamSettings);
    return teams.find((team) => team.id === activeTeamId) ?? teams[0];
  }

  function nextTeamId(base: string) {
    const root = slugifyTeamId(base);
    const used = new Set(teamSettings.items.map((team) => team.id));
    if (!used.has(root)) {
      return root;
    }
    for (let index = 2; ; index += 1) {
      const candidate = `${root}-${index}`;
      if (!used.has(candidate)) {
        return candidate;
      }
    }
  }

  function updateActiveTeam(patch: Partial<TeamConfig>) {
    const active = activeTeam();
    if (!active) {
      return;
    }
    const previousID = active.id;
    setTeamSettings((current) => ({
      ...current,
      defaultTeamTemplateId: patch.id !== undefined && current.defaultTeamTemplateId === previousID ? patch.id : current.defaultTeamTemplateId,
      items: current.items.map((team) => team.id === previousID ? { ...team, ...patch } : team),
    }));
    if (patch.id !== undefined) {
      setActiveTeamId(patch.id);
    }
  }

  function createTeam() {
    const firstAgent = agentSettings.items.find((agent) => agent.enabled)?.id || agentSettings.items[0]?.id || '';
    if (!firstAgent) {
      setError('请先创建并启用岗位');
      return;
    }
    const id = nextTeamId('team');
    const next: TeamConfig = {
      id,
      name: 'New Team',
      description: '',
      collaborationProtocol: '',
      builtIn: false,
      enabled: true,
      leaderAgentType: firstAgent,
      agentTypes: [{ type: firstAgent, initialCount: 1, autoJoin: true }],
    };
    setTeamSettings((current) => ({ ...current, items: [...current.items, next] }));
    setActiveTeamId(id);
    setTeamConfigDialog(null);
  }

  function removeTeam(id: string) {
    setTeamSettings((current) => {
      const team = current.items.find((item) => item.id === id);
      if (!team) {
        return current;
      }
      const next = current.items.filter((item) => item.id !== id);
      if (next.length === 0) {
        return current;
      }
      if (activeTeamId === id) {
        setActiveTeamId(firstEditableTeamId({ ...current, items: next }));
      }
      const defaultTeamTemplateId = current.defaultTeamTemplateId === id ? firstEditableTeamId({ ...current, items: next }) || next[0].id : current.defaultTeamTemplateId;
      return { ...current, defaultTeamTemplateId, items: next };
    });
  }

  function confirmDeleteSelection() {
    if (!deleteConfirmation) {
      return;
    }
    if (deleteConfirmation.kind === 'agent') {
      setAgentConfigDialog(null);
      setAgentPromptOpen(false);
      setAgentToolboxDialog(null);
      removeAgent(deleteConfirmation.id);
    } else {
      setTeamConfigDialog(null);
      removeTeam(deleteConfirmation.id);
    }
    setDeleteConfirmation(null);
  }

  function setActiveTeamAsDefault() {
    const active = activeTeam();
    if (!active) {
      return;
    }
    setTeamSettings((current) => ({
      ...current,
      defaultTeamTemplateId: active.id,
      items: current.items.map((team) => team.id === active.id ? { ...team, enabled: true } : team),
    }));
  }

  async function restoreActiveBuiltInTeamDefault() {
    const active = activeTeam();
    if (!active?.builtIn) {
      return;
    }
    setTeamRestoring(true);
    setError('');
    setMessage('');
    try {
      const defaults = normalizeTeamSettings(await loadDefaultTeamSettings());
      const restored = resetBuiltInTeamToDefault(active, defaults.items);
      if (!restored) {
        setError('没有找到这个内置团队模版的默认配置。');
        return;
      }
      setTeamSettings((current) => ({
        ...current,
        items: current.items.map((team) => team.id === active.id ? restored : team),
      }));
      setTeamConfigDialog(null);
      setMessage('已恢复到内置默认团队模版，正在自动保存。');
    } catch (caught) {
      setError(String(caught));
    } finally {
      setTeamRestoring(false);
    }
  }

  function addAgentToActiveTeam(agentType: string) {
    const active = activeTeam();
    if (!active || active.agentTypes.some((agent) => agent.type === agentType)) {
      return;
    }
    updateActiveTeam({ agentTypes: [...active.agentTypes, { type: agentType, initialCount: 1, autoJoin: false }] });
  }

  function setActiveTeamLeader(agentType: string) {
    const active = activeTeam();
    if (!active || active.leaderAgentType === agentType) {
      return;
    }
    updateActiveTeam({
      leaderAgentType: agentType,
      agentTypes: active.agentTypes.map((member) =>
        member.type === agentType ? { ...member, initialCount: Math.max(1, member.initialCount || 1), autoJoin: true } : member,
      ),
    });
  }

  function removeAgentFromActiveTeam(agentType: string) {
    const active = activeTeam();
    if (!active || active.agentTypes.length <= 1) {
      return;
    }
    const nextAgents = active.agentTypes.filter((agent) => agent.type !== agentType);
    const nextDefault = active.leaderAgentType === agentType ? nextAgents[0]?.type || '' : active.leaderAgentType;
    updateActiveTeam({ agentTypes: nextAgents, leaderAgentType: nextDefault });
  }

  async function persistTeamSettings() {
    const submittedSnapshot = currentSnapshots.teams;
    const submittedSettings = teamSettings;
    setTeamSaving(true);
    setMessage('');
    try {
      const settings = normalizeTeamSettings(await saveTeamSettings(submittedSettings));
      savedTeamRef.current = JSON.stringify(settings);
      if (latestSnapshotsRef.current.teams === submittedSnapshot) {
        setTeamSettings(settings);
        const editable = editableTeams(settings);
        setActiveTeamId(editable.some((team) => team.id === activeTeamId) ? activeTeamId : firstEditableTeamId(settings));
      }
      onTeamsSaved(settings);
    } catch (caught) {
      throw new Error(userFacingError(caught, '团队模版暂时保存失败，请稍后再试。'));
    } finally {
      setTeamSaving(false);
    }
  }

  async function handleConnectWeixin() {
    setChannelBusy(true);
    setError('');
    setMessage('');
    try {
      const channel = await connectWeixin();
      updateChannel(channel);
      setMessage(channel.status === 'pending' ? '请使用微信扫码确认登录' : '微信机器人已连接');
    } catch (caught) {
      setError(String(caught));
    } finally {
      setChannelBusy(false);
    }
  }

  async function handleDisconnectWeixin() {
    setChannelBusy(true);
    setError('');
    setMessage('');
    try {
      const channel = await disconnectWeixin();
      updateChannel(channel);
      setMessage('微信机器人已断开');
    } catch (caught) {
      setError(String(caught));
    } finally {
      setChannelBusy(false);
    }
  }

  async function handleOpenDesktopPet() {
    setDesktopPetOpening(true);
    setError('');
    setMessage('');
    try {
      const result = await openDesktopPet();
      setMessage(result.message || '秘书桌宠已打开');
    } catch (caught) {
      setError(String(caught));
    } finally {
      setDesktopPetOpening(false);
    }
  }

  function handleLongMemoryModelsSaved(models: { extractModelName: string; consolidationModelName: string }) {
    if (!companySettings) return;
    const next = {
      ...companySettings,
      longMemory: { ...companySettings.longMemory, ...models },
    };
    savedCompanyRef.current = companySnapshot(next);
    setCompanySettings(next);
    onCompanySaved(next);
  }

  async function persistCompanyAppearance() {
    const submittedSnapshot = currentSnapshots.company;
    if (!companySettings) {
      throw new Error('公司设置还没有加载完成。');
    }
    setCompanySaving(true);
    setError('');
    setMessage('');
    try {
      const latest = await loadCompanySettings();
      const settings = await saveCompanySettings({
        ...latest,
        decorationTheme: normalizeCompanyDecorationTheme(companyDecorationTheme),
        chairmanOfficeStyle: normalizeOfficeBackgroundStyle(chairmanOfficeStyle),
        projectOfficeStyle: normalizeOfficeBackgroundStyle(projectOfficeStyle),
        desktopPetAutoStart: Boolean(companySettings.desktopPetAutoStart),
        longMemory: {
          ...latest.longMemory,
          enabled: Boolean(companySettings.longMemory?.enabled),
        },
      });
      const theme = normalizeCompanyDecorationTheme(settings.decorationTheme);
      const chairmanStyle = normalizeOfficeBackgroundStyle(settings.chairmanOfficeStyle);
      const projectStyle = normalizeOfficeBackgroundStyle(settings.projectOfficeStyle);
      const normalized = {
        ...settings,
        decorationTheme: theme,
        chairmanOfficeStyle: chairmanStyle,
        projectOfficeStyle: projectStyle,
      };
      savedCompanyRef.current = companySnapshot(normalized);
      if (latestSnapshotsRef.current.company === submittedSnapshot) {
        setCompanySettings(normalized);
        setCompanyDecorationTheme(theme);
        setChairmanOfficeStyle(chairmanStyle);
        setProjectOfficeStyle(projectStyle);
      }
      onCompanySaved(normalized);
      void listToolOptions().then(setToolOptions).catch(() => {});
    } catch (caught) {
      throw new Error(userFacingError(caught, '公司设置暂时保存失败，请稍后再试。'));
    } finally {
      setCompanySaving(false);
    }
  }

  async function persistChannelSettings() {
    const submittedSnapshot = currentSnapshots.channel;
    setChannelSaving(true);
    setMessage('');
    try {
      const settings = await saveChannelSettings({
        defaultWorkspacePath: channelDefaultWorkspacePath,
        defaultConversationId: channelDefaultConversationId,
        defaultAgentId: channelDefaultAgentId,
      });
      savedChannelRef.current = JSON.stringify({
        defaultWorkspacePath: settings.defaultWorkspacePath || '',
        defaultConversationId: settings.defaultConversationId || '',
        defaultAgentId: settings.defaultAgentId || '',
      });
      if (latestSnapshotsRef.current.channel === submittedSnapshot) {
        setChannelDefaultWorkspacePath(settings.defaultWorkspacePath || '');
        setChannelDefaultConversationId(settings.defaultConversationId || '');
        setChannelDefaultAgentId(settings.defaultAgentId || '');
      }
    } catch (caught) {
      throw new Error(userFacingError(caught, '远程办公设置暂时保存失败，请稍后再试。'));
    } finally {
      setChannelSaving(false);
    }
  }

  async function persistSpeechSettings() {
    const submittedTranscriptionSnapshot = currentSnapshots.transcription;
    const submittedTextToSpeechSnapshot = currentSnapshots.textToSpeech;
    const submittedAudioRoutingSnapshot = currentSnapshots.audioRouting;
    setSaving(true);
    setMessage('');
    try {
      const [savedTranscriptionResponse, savedTextToSpeechResponse, savedAudioRoutingResponse] = await Promise.all([
        saveTranscriptionSettings(transcriptionForSave()),
        saveTextToSpeechSettings(textToSpeechForSave()),
        saveAudioRoutingSettings(audioRoutingForSave()),
      ]);
      const savedTranscription = transcriptionDraftFromSettings(savedTranscriptionResponse);
      const savedTextToSpeech = textToSpeechDraftFromSettings(savedTextToSpeechResponse);
      const savedAudioRouting = audioRoutingDraftFromSettings(savedAudioRoutingResponse);
      savedTranscriptionRef.current = transcriptionSnapshot(savedTranscription);
      savedTextToSpeechRef.current = textToSpeechSnapshot(savedTextToSpeech);
      savedAudioRoutingRef.current = audioRoutingSnapshot(savedAudioRouting);
      if (latestSnapshotsRef.current.transcription === submittedTranscriptionSnapshot) {
        setTranscription(savedTranscription);
        setShowTranscriptionApiKey(false);
      }
      if (latestSnapshotsRef.current.textToSpeech === submittedTextToSpeechSnapshot) {
        setTextToSpeech(savedTextToSpeech);
        setShowTextToSpeechApiKey(false);
      }
      if (latestSnapshotsRef.current.audioRouting === submittedAudioRoutingSnapshot) {
        setAudioRouting(savedAudioRouting);
      }
      onTextToSpeechSaved?.(savedTextToSpeech);
    } catch (caught) {
      throw new Error(userFacingError(caught, '语音设置暂时保存失败，请稍后再试。'));
    } finally {
      setSaving(false);
    }
  }

  function markSettingsChanged(delay = SETTINGS_AUTOSAVE_DELAY_MS) {
    setAutosaveFailure('');
    setAutosavePaused(false);
    setAutosaveDelay(delay);
    setAutosaveRevision((current) => current + 1);
  }

  function handleSettingsChangeCapture(event: FormEvent<HTMLFormElement>) {
    if ((event.target as HTMLElement).closest('[data-autosave-scope="ignore"]')) return;
    const target = event.target as unknown as HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement;
    const delay = settingsAutosaveDelay(target.type || '', target.tagName, target.dataset.autosaveMode || '');
    if (delay === null) {
      setAutosaveFailure('');
      setAutosavePaused(true);
      return;
    }
    markSettingsChanged(delay);
  }

  function handleSettingsBlurCapture(event: FocusEvent<HTMLFormElement>) {
    if ((event.target as HTMLElement).closest('[data-autosave-scope="ignore"]')) return;
    const target = event.target as unknown as HTMLInputElement | HTMLTextAreaElement;
    if (target.matches('input, textarea')) {
      markSettingsChanged(0);
    }
  }

  function handleSettingsClickCapture(event: ReactMouseEvent<HTMLFormElement>) {
    if ((event.target as HTMLElement).closest('[data-autosave-scope="ignore"]')) return;
    const button = (event.target as HTMLElement).closest('button');
    if (!button || button.dataset.autosaveIgnore === 'true') return;
    markSettingsChanged(0);
  }

  async function persistDirtySettings() {
    const jobs: Array<() => Promise<void>> = [];
    if (modelDirty) jobs.push(persistModelSettings);
    if (transcriptionDirty || textToSpeechDirty || audioRoutingDirty) jobs.push(persistSpeechSettings);
    if (proxyDirty || webSearchDirty) jobs.push(persistProxySettings);
    if (mcpDirty) jobs.push(persistMcpSettings);
    if (agentDirty) jobs.push(persistAgentSettings);
    if (teamDirty) jobs.push(persistTeamSettings);
    if (companyOfficeWorkspaceDirty) jobs.push(persistCompanyOfficeWorkspace);
    if (channelDirty) jobs.push(persistChannelSettings);
    if (companyDirty || companyNameDirty) {
      jobs.push(async () => {
        if (companyDirty) await persistCompanyAppearance();
        if (companyNameDirty) await persistCompanyName();
      });
    }
    let failedReason = '';
    for (const job of jobs) {
      try {
        await job();
      } catch (caught) {
        if (!failedReason) {
          failedReason = caught instanceof Error ? caught.message : String(caught || '');
        }
      }
    }
    if (failedReason) {
      setAutosavePaused(true);
      setAutosaveFailure(userFacingError(failedReason, '设置暂时无法自动保存，请稍后重试。'));
    }
  }

  function requestCloseSettingsPanel() {
    if (!settingsDirty && !savingSettings) {
      onClose();
      return;
    }
    setCloseAfterAutosave(true);
    if (!autosaveFailure) {
      markSettingsChanged(0);
    }
  }

  function retryAutosave() {
    setAutosaveFailure('');
    markSettingsChanged(0);
  }

  function discardAutosaveAndClose() {
    setCloseAfterAutosave(false);
    onClose();
  }

  function closeTopSettingsLayer() {
    if (modelMenuOpen) {
      setModelMenuOpen(false);
      return true;
    }
    if (skillPurchaseTarget && skillPurchaseBusy === null) {
      setSkillPurchaseTarget(null);
      return true;
    }
    if (skillImportDialogOpen && !skillImportBusy) {
      setSkillImportDialogOpen(false);
      return true;
    }
    if (deleteConfirmation) {
      setDeleteConfirmation(null);
      return true;
    }
    if (autosaveFailure) {
      setAutosaveFailure('');
      setAutosavePaused(true);
      setCloseAfterAutosave(false);
      return true;
    }
    if (companyNameDialogOpen) {
      closeCompanyNameDialog();
      return true;
    }
    if (agentConfigDialog) {
      setAgentConfigDialog(null);
      return true;
    }
    if (channelConfigDialog) {
      setChannelConfigDialog(null);
      return true;
    }
    if (teamConfigDialog) {
      setTeamConfigDialog(null);
      setTeamAddMemberDialogOpen(false);
      setTeamAddMemberType('');
      return true;
    }
    if (agentPromptOpen) {
      setAgentPromptOpen(false);
      return true;
    }
    if (agentToolboxDialog) {
      setAgentToolboxDialog(null);
      return true;
    }
    return false;
  }

  useEffect(() => {
    if (!settingsInitialized || !settingsDirty || savingSettings || autosaveFailure || autosavePaused) {
      return;
    }
    const timer = window.setTimeout(() => {
      void persistDirtySettings();
    }, autosaveDelay);
    return () => window.clearTimeout(timer);
  }, [autosaveDelay, autosaveFailure, autosavePaused, autosaveRevision, savingSettings, settingsDirty, settingsInitialized]);

  useEffect(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.key !== 'Escape') return;
      event.preventDefault();
      if (closeTopSettingsLayer()) return;
      requestCloseSettingsPanel();
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  });

  useEffect(() => {
    if (!closeAfterAutosave || savingSettings || settingsDirty || autosaveFailure) {
      return;
    }
    onClose();
  }, [autosaveFailure, closeAfterAutosave, onClose, savingSettings, settingsDirty]);

  const activeMcp = activeMcpServer();
  const activeAgentConfig = activeAgent();
  const editableTeamItems = editableTeams(teamSettings);
  const activeTeamConfig = activeTeam();
  const enabledAgents = agentSettings.items.filter((agent) => agent.enabled);
  const availableTeamAgents = enabledAgents.filter((agent) => teamAgentTemplateVisible(agent) && !activeTeamConfig?.agentTypes.some((member) => member.type === agent.id));
  const selectedListenAudioDevice = audioDevices.inputs.find((device) => device.id === audioRouting.listenInputDeviceId);
  const selectedSpeakAudioDevice = audioDevices.outputs.find((device) => device.id === audioRouting.speakOutputDeviceId);
  const audioRoutingFeedbackWarning = Boolean(
    selectedListenAudioDevice
    && selectedSpeakAudioDevice
    && selectedListenAudioDevice.name.trim().toLocaleLowerCase() === selectedSpeakAudioDevice.name.trim().toLocaleLowerCase(),
  );
  const textToSpeechUsesIndependentConfig = Boolean(
    textToSpeech.apiKeyConfigured
    || textToSpeech.apiKey.trim()
    || textToSpeech.workspaceId.trim()
    || textToSpeech.endpoint.trim(),
  );
  const textToSpeechConfigSource = textToSpeechUsesIndependentConfig
    ? '使用独立语音合成配置'
    : transcription.apiKeyConfigured && transcription.workspaceId.trim()
      ? '自动复用语音转文字配置'
      : '请先完成语音转文字配置';
  const weixin = channels.find((channel) => channel.id === 'weixin');
  const cloudNodeStatusLabel = cloudNodeBusy
    ? '处理中'
    : cloudNodeBinding?.status === 'connected'
      ? cloudNodeBinding.online ? '公网在线' : '正在重连'
      : cloudNodeBinding?.status === 'pending'
        ? '等待确认'
        : cloudNodeBinding?.status === 'expired'
          ? '已过期'
          : '未连接';
  const cloudNodeStatusClass = cloudNodeBinding?.status === 'connected'
    ? cloudNodeBinding.online ? 'connected' : 'pending'
    : cloudNodeBinding?.status === 'pending'
      ? 'pending'
      : 'disconnected';
  const channelDefaultTargetValue = channelDefaultConversationId && channelDefaultAgentId ? `${channelDefaultConversationId}::${channelDefaultAgentId}` : '';
  const channelTargetOptions = channelConversations.flatMap((conversation) =>
    (conversation.participants || []).map((participant) => ({
      value: `${conversation.id}::${participant.id}`,
      label: `${conversation.kind === 'company' ? '董事长办公室' : conversation.team?.name || conversation.title || '项目'} / ${participant.name || participant.id}`,
    })),
  );
  const activeTeamEntranceAgent = activeTeamConfig ? agentSettings.items.find((agent) => agent.id === activeTeamConfig.leaderAgentType) : undefined;
  const activeTeamMemberNames = activeTeamConfig?.agentTypes.map((member) => agentSettings.items.find((agent) => agent.id === member.type)?.name || member.type) || [];
  const defaultProvider = providers.find((provider) => provider.name === defaultProviderName) ?? providers.find((provider) => provider.enabled) ?? providers[0];
  const defaultProviderModelOptions = (() => {
    const provider = defaultProvider;
    if (!provider) {
      return [];
    }
    const options = new Set<string>();
    for (const item of provider.models || []) {
      const name = item.trim();
      if (!name) {
        continue;
      }
      options.add(qualifyModelName(provider.name, name));
    }
    if (splitModelName(defaultModel).providerName === provider.name) {
      options.add(defaultModel.trim());
    }
    return [...options];
  })();
  const agentModelOptions = (() => {
    const options = new Set<string>();
    for (const provider of providers) {
      for (const item of provider.models || []) {
        const name = item.trim();
        if (!name) {
          continue;
        }
        options.add(qualifyModelName(provider.name, name));
      }
    }
    if (activeAgentConfig?.modelName) {
      options.add(activeAgentConfig.modelName);
    }
    return [...options];
  })();
  const availablePositionTools = toolOptions.filter((tool) => toolAllowedForRole(tool, 'employee'));
  const toolboxRows: Array<{ key: AgentToolboxTab; label: string; total: number; selected: number }> = activeAgentConfig ? [
    { key: 'tools', label: 'Tools', total: availablePositionTools.length, selected: availablePositionTools.filter((tool) => toolSelected(activeAgentConfig.toolbox, tool)).length },
    { key: 'skills', label: 'Skills', total: skillOptions.length, selected: enabledCapabilityCount(activeAgentConfig.toolbox.skills, skillOptions.length) },
    { key: 'mcpServers', label: 'MCP', total: mcpServers.length, selected: mcpServers.filter((server) => !(activeAgentConfig.toolbox.disabledMcpServers || []).includes(server.name)).length },
  ] : [];
  const activeAgentReasoningLabel = AGENT_REASONING_OPTIONS.find((option) => option.value === activeAgentConfig?.reasoningEffort)?.label || '默认';
  const activeAgentModelSummary = activeAgentConfig?.modelName || '使用全局默认模型';
  const activeAgentPromptSummary = activeAgentConfig?.systemPrompt?.trim() || '未配置岗位要求';
  const installedSkillFilterOptions: InstalledSkillFilterOption[] = [
    { value: 'company', label: '公司级', detail: '~/.nocode/skills', skills: installedCompanySkills, source: 'user' },
    ...installedProjectSkillGroups.map((group) => ({
      value: `project:${group.workspace.path}` as InstalledSkillFilter,
      label: `项目：${group.workspace.label || group.workspace.path}`,
      detail: `${group.workspace.path}/.nocode/skills`,
      skills: group.skills,
      source: 'project' as const,
      workspacePath: group.workspace.path,
    })),
    { value: 'builtin', label: '系统内置', detail: '随应用提供', skills: installedSystemSkills, source: 'builtin' },
  ];
  const activeInstalledSkillGroup = installedSkillFilterOptions.find((option) => option.value === installedSkillFilter) ?? installedSkillFilterOptions[0];
  useEffect(() => {
    setTab(initialTab);
  }, [initialTab]);

  function capabilityEnabled(values: string[] | undefined, name: string) {
    const enabled = values || [];
    return enabled.includes('*') || enabled.includes(name);
  }

  function capabilityNames(key: 'skills' | 'mcpServers') {
    if (key === 'skills') return skillOptions.map((item) => item.name);
    return mcpServers.map((item) => item.name);
  }

  function toolSelected(toolbox: AgentConfig['toolbox'], tool?: ToolOption) {
    if (!tool) {
      return false;
    }
    if (!toolAvailable(tool)) return false;
    if (toolRequiredForRole(tool, 'employee')) return true;
    if (!toolAllowedForRole(tool, 'employee')) return false;
    const disabled = toolbox.disabledTools || [];
    if (disabled.includes(tool.name)) {
      return false;
    }
    const tools = toolbox.tools || [];
    if (tools.includes('*') || tools.includes(tool.name)) {
      return true;
    }
    const groups = toolbox.toolGroups || [];
    return Boolean(tool.groupId && groups.includes(tool.groupId));
  }

  function groupedToolOptions() {
    const groups: Array<{ id: string; name: string; description: string; tools: ToolOption[] }> = [];
    const index = new Map<string, number>();
    toolOptions.forEach((tool) => {
      const id = tool.groupId || 'other';
      if (!index.has(id)) {
        index.set(id, groups.length);
        groups.push({ id, name: tool.groupName || '其他工具', description: tool.groupDescription || '', tools: [] });
      }
      groups[index.get(id)!].tools.push(tool);
    });
    return groups;
  }

  function renderPositionToolGroups(systemManaged: boolean) {
    if (!activeAgentConfig) return null;
    const groups = groupedToolOptions()
      .map((group) => ({
        ...group,
        tools: group.tools
          .filter((tool) => Boolean(tool.systemManaged) === systemManaged)
          .sort((left, right) => Number(toolRequiredForRole(right, 'employee')) - Number(toolRequiredForRole(left, 'employee'))),
      }))
      .filter((group) => group.tools.length > 0)
      .sort((left, right) => Number(right.tools.some((tool) => toolRequiredForRole(tool, 'employee'))) - Number(left.tools.some((tool) => toolRequiredForRole(tool, 'employee'))));
    const title = systemManaged ? '系统能力' : '工作工具';
    const description = systemManaged
      ? '系统根据员工身份自动分配。岗位模板不能关闭，也不能把其他身份的能力授予普通员工。'
      : '这些工具会随岗位模板分配给普通员工，入职后仍可单独调整。';
    return (
      <section className={`toolbox-capability-section${systemManaged ? ' system' : ''}`} aria-label={title}>
        <header className="toolbox-capability-section-header">
          <strong>{title}</strong>
          <span>{description}</span>
        </header>
        {groups.map((group) => {
          const editableTools = group.tools.filter((tool) => toolConfigurableForRole(tool, 'employee'));
          const groupChecked = editableTools.length > 0 && editableTools.every((tool) => toolSelected(activeAgentConfig.toolbox, tool));
          const systemToolsForEmployee = group.tools.filter((tool) => toolAvailable(tool) && toolAllowedForRole(tool, 'employee'));
          const systemGroupChecked = systemToolsForEmployee.length > 0 && systemToolsForEmployee.every((tool) => toolSelected(activeAgentConfig.toolbox, tool));
          return (
            <section className="toolbox-tool-group" key={`${systemManaged ? 'system' : 'work'}-${group.id}`}>
              <label className="toolbox-tool-group-header">
                <input type="checkbox" checked={systemManaged ? systemGroupChecked : groupChecked} onChange={(event) => updateActiveAgentToolGroup(group.id, event.target.checked)} disabled={systemManaged || editableTools.length === 0} />
                <span>
                  <strong>{group.name}</strong>
                  <em>{group.description}</em>
                </span>
              </label>
              <div className="toolbox-tool-list">
                {group.tools.map((tool) => {
                  const selected = toolSelected(activeAgentConfig.toolbox, tool);
                  const configurable = toolConfigurableForRole(tool, 'employee');
                  return (
                    <label className={`toolbox-tool-item${!configurable ? ' locked' : ''}`} key={tool.name}>
                      <input type="checkbox" checked={selected} onChange={(event) => updateActiveAgentTool(tool.name, event.target.checked)} disabled={!configurable} />
                      <span>
                        <strong>{tool.displayName || tool.name}</strong>
                        <em>{tool.description || tool.name}</em>
                        <code>{tool.name}</code>
                      </span>
                      {tool.systemManaged && <b>{systemToolStatusLabel(tool, 'employee')}</b>}
                    </label>
                  );
                })}
              </div>
            </section>
          );
        })}
      </section>
    );
  }

  function enabledCapabilityCount(values: string[] | undefined, total: number) {
    if ((values || []).includes('*')) {
      return total;
    }
    return values?.length || 0;
  }

  const autosaveVisualState = settingsAutosaveState(settingsDirty, savingSettings, autosaveFailure);

  return (
    <div className="settings-page" data-decoration-theme={companyDecorationTheme}>
      <form
        className="settings-panel"
        onSubmit={(event) => event.preventDefault()}
        onChangeCapture={handleSettingsChangeCapture}
        onBlurCapture={handleSettingsBlurCapture}
        onClickCapture={handleSettingsClickCapture}
      >
        <div className="settings-header">
          <div className="settings-header-left">
            <h2>公司管理</h2>
          </div>
          <div className="settings-header-right">
            {tab === 'agents' && activeAgentConfig?.builtIn && (
              <button className="secondary-button" type="button" onClick={restoreActiveBuiltInAgentDefault} disabled={agentRestoring || agentSaving}>
                {agentRestoring ? '恢复中...' : '恢复到默认'}
              </button>
            )}
            {tab === 'teams' && activeTeamConfig?.builtIn && (
              <button className="secondary-button" type="button" onClick={restoreActiveBuiltInTeamDefault} disabled={teamRestoring || teamSaving}>
                {teamRestoring ? '恢复中...' : '恢复到默认'}
              </button>
            )}
            <span className={`settings-autosave-status ${autosaveVisualState}`} role="status" aria-live="polite">
              {settingsAutosaveStateLabel(autosaveVisualState)}
            </span>
            <button className="back-to-app-button" type="button" onClick={requestCloseSettingsPanel}>
              <svg viewBox="0 0 20 20" width="16" height="16" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><path d="M13 4l-6 6 6 6" /></svg>
              回到办公室
            </button>
          </div>
        </div>

        <div className="settings-body">
          <SettingsNav
            tab={tab}
            onTabChange={(nextTab) => { setTab(nextTab); setError(''); setMessage(''); }}
            onOpenChannels={() => { setTab('channels'); setError(''); setMessage(''); setChannelConfigDialog(null); refreshChannels(); }}
            onOpenSkillMarket={() => { setTab('skillMarket'); setError(''); setMessage(''); if (skillMarketItems.length === 0) refreshSkillMarket(''); }}
          />

          <div className="settings-content">
            {tab === 'observability' && <ObservabilityPanel />}
            {tab === 'plugins' && <PluginCenter />}
            {tab === 'longMemory' && (
              <LongMemoryPanel
                enabled={Boolean(companySettings?.longMemory?.enabled)}
                extractModelName={companySettings?.longMemory?.extractModelName || ''}
                consolidationModelName={companySettings?.longMemory?.consolidationModelName || ''}
                saving={companySaving}
                disabled={!companySettings || companySaving}
                onEnabledChange={(enabled) => {
                  setCompanySettings((current) => current ? {
                    ...current,
                    longMemory: { ...current.longMemory, enabled },
                  } : current);
                  markSettingsChanged();
                }}
                onModelsSaved={handleLongMemoryModelsSaved}
              />
            )}
            {tab === 'companyInfo' && (
              <div className="settings-section">
                <h3 className="settings-section-title">公司信息</h3>
                <p className="settings-section-desc">查看公司基础资料、董事长档案和当前秘书办公室路径。</p>
                <section className="company-info-section" aria-label="公司信息">
                  <aside className="company-owner-portrait-panel" aria-label="董事长形象">
                    <div className="company-owner-portrait">
                      <img src={companyInfo.ownerAppearanceSrc} alt={`${companyInfo.ownerTitle}形象`} />
                    </div>
                    <button
                      className="secondary-button company-owner-appearance-button"
                      type="button"
                      onClick={() => setCompanyOwnerAppearanceDialogOpen(true)}
                      disabled={companyOwnerAppearanceSaving}
                    >
                      整容
                    </button>
                  </aside>
                  <div className="company-info-details">
                    <div className="company-info-heading">
                      <div>
                        <strong>{companyInfo.ownerName}</strong>
                        <span className="appearance-label">基础资料</span>
                        <p className="appearance-hint">{companyInfo.ownerTitle} / {companyInfo.companyName}</p>
                      </div>
                    </div>
                    <dl className="company-info-grid">
                      <div>
                        <dt>公司名</dt>
                        <dd className="company-info-value-row">
                          <span>{companyInfo.companyName}</span>
                          <button
                            className="secondary-button company-info-edit-button"
                            type="button"
                            onClick={openCompanyNameDialog}
                            disabled={!companySettings || companyNameSaving}
                          >
                            编辑
                          </button>
                        </dd>
                      </div>
                      <div>
                        <dt>公司人数</dt>
                        <dd>{companyInfo.employeeCountText}</dd>
                      </div>
                      <div>
                        <dt>董事长名</dt>
                        <dd>{companyInfo.ownerName}</dd>
                      </div>
                      <div>
                        <dt>董事长称呼</dt>
                        <dd>{companyInfo.ownerTitle}</dd>
                      </div>
                    </dl>
                    <div className="company-office-workspace-row">
                      <label>
                        <span>办公室路径</span>
                        <input
                          value={companyOfficeWorkspaceDraft}
                          onChange={(event) => setCompanyOfficeWorkspaceDraft(event.target.value)}
                          placeholder={companyInfo.officeWorkspacePath}
                          autoComplete="off"
                          disabled={!companyOfficeConversation || companyOfficeWorkspaceSaving}
                        />
                      </label>
                      <button
                        className="secondary-button"
                        type="button"
                        onClick={chooseCompanyOfficeWorkspace}
                        disabled={!companyOfficeConversation || companyOfficeWorkspaceSaving || companyOfficeWorkspacePicking}
                      >
                        {companyOfficeWorkspacePicking ? '选择中...' : '选择'}
                      </button>
                    </div>
                  </div>
                </section>
                {message && <div className="settings-message">{message}</div>}
              </div>
            )}

            {tab === 'appearance' && (
              <div className="settings-section">
                <h3 className="settings-section-title">公司形象</h3>
                <div className="appearance-settings-stack">
                  <section className="appearance-settings company-decoration-section" aria-label="公司装修">
                    <div>
                      <span className="appearance-label">办公室装修</span>
                    </div>
                    <div className="decoration-summary-list">
                      <div className="decoration-summary-row">
                        <div>
                          <span>公司管理配色</span>
                          <strong>{activeDecorationTheme.name}</strong>
                        </div>
                        <span className="company-decoration-swatches" aria-hidden="true">
                          {activeDecorationTheme.swatches.map((color) => <i key={color} style={{ background: color }} />)}
                        </span>
                        <button className="secondary-button decoration-summary-action" type="button" onClick={() => setDecorationDialogOpen('theme')}>
                          更改
                        </button>
                      </div>
                      <div className="decoration-summary-row">
                        <div>
                          <span>董事长办公室</span>
                          <strong>{activeChairmanOfficeStyle.name}</strong>
                        </div>
                        <img src={activeChairmanOfficeStyle.previews.chairman} alt="" aria-hidden="true" />
                        <button className="secondary-button decoration-summary-action" type="button" onClick={() => setDecorationDialogOpen('chairman')}>
                          更改
                        </button>
                      </div>
                      <div className="decoration-summary-row">
                        <div>
                          <span>项目办公室</span>
                          <strong>{activeProjectOfficeStyle.name}</strong>
                        </div>
                        <img src={activeProjectOfficeStyle.previews.project} alt="" aria-hidden="true" />
                        <button className="secondary-button decoration-summary-action" type="button" onClick={() => setDecorationDialogOpen('project')}>
                          更改
                        </button>
                      </div>
                    </div>
                  </section>
                  <section className="appearance-settings appearance-setting-card" aria-label="会话字体大小">
                    <div className="appearance-row">
                      <div>
                        <span className="appearance-label">会话字体大小</span>
                      </div>
                      <div className="font-size-control">
                        <input
                          aria-label="会话字体大小"
                          type="range"
                          min="13"
                          max="20"
                          step="1"
                          value={chatFontSize}
                          onChange={(event) => onChatFontSizeChange(Number(event.target.value))}
                        />
                        <output>{chatFontSize}px</output>
                      </div>
                    </div>
                    <div className="font-preview" style={{ fontSize: chatFontSize }}>
                      <p><strong>预览</strong> Markdown、代码块和列表。</p>
                      <code>const model = "codex";</code>
                    </div>
                  </section>
                  <section className="appearance-settings appearance-row desktop-pet-launch-row" aria-label="秘书桌宠">
                    <div className="desktop-pet-preview-summary">
                      <span className="desktop-pet-preview-frame" aria-hidden="true">
                        <img src={desktopPetPreviewImage} alt="" />
                      </span>
                      <span className="desktop-pet-preview-copy">
                        <span className="appearance-label">秘书桌宠</span>
                        <span className="appearance-hint">启动 My Company 后自动打开桌宠</span>
                      </span>
                    </div>
                    <div className="desktop-pet-launch-controls">
                      <label className="settings-checkbox-line desktop-pet-auto-start">
                        <input
                          type="checkbox"
                          checked={Boolean(companySettings?.desktopPetAutoStart)}
                          onChange={(event) => setCompanySettings((current) => current ? { ...current, desktopPetAutoStart: event.target.checked } : current)}
                          disabled={!companySettings}
                        />
                        {desktopPetAutoStartLabel}
                      </label>
                      <button className="secondary-button desktop-pet-launch-button" type="button" onClick={handleOpenDesktopPet} disabled={desktopPetOpening}>
                        {desktopPetLaunchButtonLabel(desktopPetOpening)}
                      </button>
                    </div>
                  </section>
                </div>
              </div>
            )}

            {tab === 'speech' && (
              <div className="settings-section speech-settings-section">
                <h3 className="settings-section-title">语音设置</h3>
                <p className="settings-section-desc">把模型、设备和办公室交互分开配置。</p>

                <nav className="speech-settings-tabs" role="tablist" aria-label="语音设置分类">
                  {SPEECH_SETTINGS_TABS.map((item) => (
                    <button
                      id={`speech-settings-tab-${item.id}`}
                      key={item.id}
                      type="button"
                      role="tab"
                      aria-selected={speechSettingsTab === item.id}
                      aria-controls={`speech-settings-panel-${item.id}`}
                      className={speechSettingsTab === item.id ? 'active' : ''}
                      onClick={() => setSpeechSettingsTab(item.id)}
                    >
                      {item.label}
                    </button>
                  ))}
                </nav>

                {speechSettingsTab === 'models' && (
                  <div
                    id="speech-settings-panel-models"
                    className="speech-settings-pane speech-models-pane"
                    role="tabpanel"
                    aria-labelledby="speech-settings-tab-models"
                  >
                    <div className="speech-model-group">
                      <section className="model-default-section" aria-label="语音转文字模型">
                        <div>
                          <h4>语音转文字</h4>
                          <p>使用阿里实时 ASR 把录音转成文字，再发送给当前秘书或员工。</p>
                        </div>
                        <div className="model-default-controls transcription-default-controls">
                          <label className="field">
                            <span>Workspace ID</span>
                            <input
                              name="transcription_workspace_id"
                              value={transcription.workspaceId}
                              onChange={(event) => setTranscription((current) => ({ ...current, workspaceId: event.target.value }))}
                              placeholder="阿里百炼 Workspace ID"
                              autoComplete="off"
                            />
                          </label>
                          <label className="field">
                            <span>模型</span>
                            <input
                              name="transcription_model"
                              value={transcription.model}
                              onChange={(event) => setTranscription((current) => ({ ...current, model: event.target.value }))}
                              placeholder={DEFAULT_TRANSCRIPTION_MODEL}
                              autoComplete="off"
                            />
                          </label>
                        </div>
                      </section>

                      <details className="tts-collapsible-settings">
                        <summary>连接设置</summary>
                        <p>API Key 和连接地址通常只需首次配置。</p>
                        <div className="tts-advanced-grid">
                          <label className="field">
                            <span>API Key</span>
                            <div className="secret-input-wrap">
                              <input
                                name="transcription_api_key"
                                value={transcription.apiKey}
                                onChange={(event) => setTranscription((current) => ({ ...current, apiKey: event.target.value }))}
                                placeholder={transcription.apiKeyConfigured ? '已配置，留空则沿用' : '输入阿里 DashScope API Key'}
                                autoComplete="current-password"
                                type={showTranscriptionApiKey ? 'text' : 'password'}
                              />
                              <button
                                className="secret-toggle-button"
                                type="button"
                                onClick={() => setShowTranscriptionApiKey((current) => !current)}
                                aria-label={showTranscriptionApiKey ? '隐藏语音转文字 API Key' : '显示语音转文字 API Key'}
                                title={showTranscriptionApiKey ? '隐藏语音转文字 API Key' : '显示语音转文字 API Key'}
                              >
                                {showTranscriptionApiKey ? (
                                  <svg viewBox="0 0 24 24" aria-hidden="true">
                                    <path d="M3 3l18 18" />
                                    <path d="M10.6 10.6a2 2 0 0 0 2.8 2.8" />
                                    <path d="M9.5 5.3A9.8 9.8 0 0 1 12 5c5 0 8.5 4.4 9.5 7a11.7 11.7 0 0 1-2.2 3.4" />
                                    <path d="M6.4 6.8A12.4 12.4 0 0 0 2.5 12c1 2.6 4.5 7 9.5 7 1.5 0 2.8-.4 4-1" />
                                  </svg>
                                ) : (
                                  <svg viewBox="0 0 24 24" aria-hidden="true">
                                    <path d="M2.5 12S6 5 12 5s9.5 7 9.5 7-3.5 7-9.5 7-9.5-7-9.5-7Z" />
                                    <circle cx="12" cy="12" r="3" />
                                  </svg>
                                )}
                              </button>
                            </div>
                          </label>
                          <label className="field tts-endpoint-field">
                            <span>WebSocket 地址</span>
                            <input
                              name="transcription_endpoint"
                              value={transcription.endpoint}
                              onChange={(event) => setTranscription((current) => ({ ...current, endpoint: event.target.value }))}
                              placeholder={DEFAULT_TRANSCRIPTION_ENDPOINT}
                              autoComplete="url"
                            />
                          </label>
                        </div>
                      </details>
                    </div>

                    <div className="speech-model-group">
                      <section className="model-default-section" aria-label="语音合成">
                        <div>
                          <h4>语音合成</h4>
                          <p>默认使用阿里 Qwen TTS，并自动复用语音转文字的凭证。</p>
                        </div>
                        <div className="tts-summary-controls">
                          <label className="field">
                            <span>音色</span>
                            <input
                              name="tts_voice"
                              value={textToSpeech.voice}
                              onChange={(event) => setTextToSpeech((current) => ({ ...current, voice: event.target.value }))}
                              placeholder={DEFAULT_TTS_VOICE}
                              autoComplete="off"
                            />
                          </label>
                          <div className="tts-config-source">
                            <span>配置来源</span>
                            <strong>{textToSpeechConfigSource}</strong>
                          </div>
                        </div>
                      </section>

                      <details className="tts-collapsible-settings">
                        <summary>合成高级设置</summary>
                        <p>需要独立配置业务空间或模型时再填写；留空会继续复用语音转文字配置。</p>
                        <div className="tts-advanced-grid">
                          <label className="field">
                            <span>Workspace ID</span>
                            <input
                              name="tts_workspace_id"
                              value={textToSpeech.workspaceId}
                              onChange={(event) => setTextToSpeech((current) => ({ ...current, workspaceId: event.target.value }))}
                              placeholder="留空则复用语音转文字 Workspace ID"
                              autoComplete="off"
                            />
                          </label>
                          <label className="field">
                            <span>API Key</span>
                            <div className="secret-input-wrap">
                              <input
                                name="tts_api_key"
                                value={textToSpeech.apiKey}
                                onChange={(event) => setTextToSpeech((current) => ({ ...current, apiKey: event.target.value }))}
                                placeholder={textToSpeech.apiKeyConfigured ? '已配置，留空则沿用' : '留空则复用语音转文字 API Key'}
                                autoComplete="current-password"
                                type={showTextToSpeechApiKey ? 'text' : 'password'}
                              />
                              <button
                                className="secret-toggle-button"
                                type="button"
                                onClick={() => setShowTextToSpeechApiKey((current) => !current)}
                                aria-label={showTextToSpeechApiKey ? '隐藏语音合成 API Key' : '显示语音合成 API Key'}
                                title={showTextToSpeechApiKey ? '隐藏语音合成 API Key' : '显示语音合成 API Key'}
                              >
                                {showTextToSpeechApiKey ? (
                                  <svg viewBox="0 0 24 24" aria-hidden="true">
                                    <path d="M3 3l18 18" />
                                    <path d="M10.6 10.6a2 2 0 0 0 2.8 2.8" />
                                    <path d="M9.5 5.3A9.8 9.8 0 0 1 12 5c5 0 8.5 4.4 9.5 7a11.7 11.7 0 0 1-2.2 3.4" />
                                    <path d="M6.4 6.8A12.4 12.4 0 0 0 2.5 12c1 2.6 4.5 7 9.5 7 1.5 0 2.8-.4 4-1" />
                                  </svg>
                                ) : (
                                  <svg viewBox="0 0 24 24" aria-hidden="true">
                                    <path d="M2.5 12S6 5 12 5s9.5 7 9.5 7-3.5 7-9.5 7-9.5-7-9.5-7Z" />
                                    <circle cx="12" cy="12" r="3" />
                                  </svg>
                                )}
                              </button>
                            </div>
                          </label>
                          <label className="field">
                            <span>模型</span>
                            <input
                              name="tts_model"
                              value={textToSpeech.model}
                              onChange={(event) => setTextToSpeech((current) => ({ ...current, model: event.target.value }))}
                              placeholder={DEFAULT_TTS_MODEL}
                              autoComplete="off"
                            />
                          </label>
                          <label className="field">
                            <span>语言</span>
                            <input
                              name="tts_language"
                              value={textToSpeech.language}
                              onChange={(event) => setTextToSpeech((current) => ({ ...current, language: event.target.value }))}
                              placeholder={DEFAULT_TTS_LANGUAGE}
                              autoComplete="off"
                            />
                          </label>
                          <label className="field tts-endpoint-field">
                            <span>WebSocket 地址（可选）</span>
                            <input
                              name="tts_endpoint"
                              value={textToSpeech.endpoint}
                              onChange={(event) => setTextToSpeech((current) => ({ ...current, endpoint: event.target.value }))}
                              placeholder="留空后根据 Workspace ID 自动生成"
                              autoComplete="url"
                            />
                          </label>
                        </div>
                      </details>
                    </div>
                  </div>
                )}

                {speechSettingsTab === 'devices' && (
                  <div
                    id="speech-settings-panel-devices"
                    className="speech-settings-pane"
                    role="tabpanel"
                    aria-labelledby="speech-settings-tab-devices"
                  >
                    <section className="model-default-section audio-routing-section" aria-label="听说设备">
                      <div>
                        <h4>听说设备</h4>
                        <p>“听”从指定输入设备录音，“说”把合成语音送到指定输出设备。连接会议时建议使用两个相互独立的虚拟声卡。</p>
                      </div>
                      <div className="model-default-controls transcription-default-controls">
                        <label className="field">
                          <span>听：录音输入设备</span>
                          <select
                            name="listen_input_device"
                            value={audioRouting.listenInputDeviceId}
                            onChange={(event) => setAudioRouting((current) => ({ ...current, listenInputDeviceId: event.target.value }))}
                          >
                            <option value="">系统默认输入</option>
                            {audioRouting.listenInputDeviceId && !selectedListenAudioDevice && (
                              <option value={audioRouting.listenInputDeviceId}>已配置设备当前不可用</option>
                            )}
                            {audioDevices.inputs.map((device) => (
                              <option value={device.id} key={device.id}>{device.name}</option>
                            ))}
                          </select>
                        </label>
                        <label className="field">
                          <span>说：语音输出设备</span>
                          <select
                            name="speak_output_device"
                            value={audioRouting.speakOutputDeviceId}
                            onChange={(event) => setAudioRouting((current) => ({ ...current, speakOutputDeviceId: event.target.value }))}
                          >
                            <option value="">系统默认输出</option>
                            {audioRouting.speakOutputDeviceId && !selectedSpeakAudioDevice && (
                              <option value={audioRouting.speakOutputDeviceId}>已配置设备当前不可用</option>
                            )}
                            {audioDevices.outputs.map((device) => (
                              <option value={device.id} key={device.id}>{device.name}</option>
                            ))}
                          </select>
                        </label>
                        <div className="audio-routing-actions">
                          <button
                            className="secondary-button"
                            type="button"
                            onClick={() => void refreshAudioDeviceOptions(true)}
                            disabled={audioDevicesLoading}
                          >
                            {audioDevicesLoading ? '正在刷新...' : '刷新设备'}
                          </button>
                        </div>
                        {audioDevicesError && (
                          <p className="field-hint audio-routing-warning" role="status">
                            {audioDevicesError}
                          </p>
                        )}
                        {audioRoutingFeedbackWarning && (
                          <p className="field-hint audio-routing-warning">当前听和说选择了同名设备，虚拟声卡可能形成回声。建议分别选择“虚拟听设备”和“虚拟说设备”。</p>
                        )}
                      </div>
                    </section>
                  </div>
                )}

                {speechSettingsTab === 'interaction' && (
                  <div
                    id="speech-settings-panel-interaction"
                    className="speech-settings-pane"
                    role="tabpanel"
                    aria-labelledby="speech-settings-tab-interaction"
                  >
                    <section className="speech-interaction-panel" aria-label="办公室语音交互">
                      <div className="speech-interaction-heading">
                        <h4>办公室语音交互</h4>
                        <p>控制自动播报、办公室收音和语音消息提交，不影响员工调用“说”工具。</p>
                      </div>
                      <div className="tts-office-settings">
                        <div className="field">
                          <span>播放方式</span>
                          <div className="model-config-tabs tts-playback-tabs" role="tablist" aria-label="秘书语音播放方式">
                            <button
                              type="button"
                              className={textToSpeech.playbackMode === 'queue' ? 'active' : ''}
                              onClick={() => setTextToSpeech((current) => ({ ...current, playbackMode: 'queue' }))}
                            >
                              排队播报
                            </button>
                            <button
                              type="button"
                              className={textToSpeech.playbackMode === 'interrupt' ? 'active' : ''}
                              onClick={() => setTextToSpeech((current) => ({ ...current, playbackMode: 'interrupt' }))}
                            >
                              打断当前
                            </button>
                          </div>
                        </div>

                        <div className="field">
                          <span>收音模式</span>
                          <div className="model-config-tabs tts-playback-tabs" role="tablist" aria-label="办公室语音收音模式">
                            <button
                              type="button"
                              className={textToSpeech.voiceInputMode === 'manual' ? 'active' : ''}
                              onClick={() => setTextToSpeech((current) => ({ ...current, voiceInputMode: 'manual' }))}
                            >
                              按空格
                            </button>
                            <button
                              type="button"
                              className={textToSpeech.voiceInputMode === 'always_on' ? 'active' : ''}
                              onClick={() => setTextToSpeech((current) => ({ ...current, voiceInputMode: 'always_on' }))}
                            >
                              常开
                            </button>
                          </div>
                          <p className="field-hint">常开只影响办公室自动收音，按空格录音仍然保留。</p>
                        </div>

                        <div className="field tts-voice-send-field">
                          <span>语音发送方式</span>
                          <div className="model-config-tabs tts-playback-tabs" role="tablist" aria-label="语音消息发送方式">
                            <button
                              type="button"
                              className={textToSpeech.voiceSendMode === 'queue' ? 'active' : ''}
                              onClick={() => setTextToSpeech((current) => ({ ...current, voiceSendMode: 'queue' }))}
                            >
                              排队发送
                            </button>
                            <button
                              type="button"
                              className={textToSpeech.voiceSendMode === 'interrupt' ? 'active' : ''}
                              onClick={() => setTextToSpeech((current) => ({ ...current, voiceSendMode: 'interrupt' }))}
                            >
                              打断当前
                            </button>
                          </div>
                          <p className="field-hint">只影响录音转写后的语音消息；文字消息仍然等待当前员工完成。</p>
                        </div>

                        <label className="settings-checkbox-line">
                          <input
                            type="checkbox"
                            checked={textToSpeech.enabled}
                            onChange={(event) => setTextToSpeech((current) => ({ ...current, enabled: event.target.checked }))}
                          />
                          <span>秘书回复后自动播放语音</span>
                        </label>
                      </div>
                    </section>
                  </div>
                )}

                {error && <div className="settings-error">{error}</div>}
                {message && <div className="settings-message">{message}</div>}
              </div>
            )}

            {tab === 'model' && (
              <div className="settings-section">
                <h3 className="settings-section-title">模型配置</h3>
                <p className="settings-section-desc">配置对话模型、Provider、密钥和推理参数。</p>

                    <section className="model-default-section" aria-label="全局默认模型">
                      <div>
                        <h4>全局默认</h4>
                        <p>岗位未单独配置模型或思考时使用这里的设置。</p>
                      </div>
                      <div className="model-default-controls">
                        <label className="field">
                          <span>默认 Provider</span>
                          <select
                            name="default_provider"
                            value={defaultProvider?.name ?? ''}
                            onChange={(event) => {
                              const provider = providers.find((item) => item.name === event.target.value);
                              setDefaultProviderName(event.target.value);
                              setDefaultModel(defaultModelForProvider(provider));
                            }}
                          >
                            {providers.map((provider) => (
                              <option key={provider.name} value={provider.name}>{provider.name}</option>
                            ))}
                          </select>
                        </label>
                        <label className="field">
                          <span>默认模型</span>
                          <select name="default_model" value={defaultModel} onChange={(event) => setDefaultModel(event.target.value)} disabled={defaultProviderModelOptions.length === 0}>
                            {defaultProviderModelOptions.length === 0 && <option value="">请先添加模型</option>}
                            {defaultProviderModelOptions.map((option) => (
                              <option key={option} value={option}>{splitModelName(option).modelName || option}</option>
                            ))}
                          </select>
                        </label>
                        <label className="field">
                          <span>默认思考</span>
                          <select value={defaultReasoningEffort} onChange={(event) => setDefaultReasoningEffort(event.target.value)}>
                            {AGENT_REASONING_OPTIONS.map((option) => (
                              <option key={option.value || 'default'} value={option.value}>{option.label}</option>
                            ))}
                          </select>
                        </label>
                      </div>
                    </section>

                    <h4 className="settings-subsection-title">Provider 管理</h4>

                    <div className="provider-settings-layout">
                      <div className="provider-list">
                        {providers.map((provider) => {
                          const isEditingProvider = provider.name === selectedProviderName;
                          return (
                            <div className={isEditingProvider ? 'provider-item active' : 'provider-item'} key={provider.name}>
                              <button
                                className="provider-select-button"
                                type="button"
                                onClick={() => {
                                  if (!isEditingProvider) {
                                    selectProvider(provider, provider.enabled ? model : '');
                                  }
                                }}
                              >
                                <span>{provider.name}</span>
                                {provider.name === defaultProvider?.name && <em>默认</em>}
                              </button>
                              <button
                                className="provider-delete-button"
                                type="button"
                                onClick={() => removeProvider(provider.name)}
                                disabled={providers.length <= 1 || deletingProvider !== ''}
                                aria-label={`删除 Provider ${provider.name}`}
                                title="删除 Provider"
                              >
                                <svg viewBox="0 0 16 16" aria-hidden="true">
                                  <path d="M4.5 4.5l7 7M11.5 4.5l-7 7" />
                                </svg>
                              </button>
                            </div>
                          );
                        })}
                        <button className="add-provider-button" type="button" onClick={addProvider}>
                          + 新增 Provider
                        </button>
                        {!providers.some((provider) => provider.name === OPENAI_CODEX_PROVIDER) && (
                          <button className="add-provider-button codex-provider-add-button" type="button" onClick={addOpenAICodexProvider}>
                            + ChatGPT / Codex
                          </button>
                        )}
                      </div>

                      <div className="provider-editor">
                        <label className="field">
                          <span>Provider 名称</span>
                          <input
                            name="provider_name"
                            value={providerName}
                            onChange={(event) => updateProviderName(event.target.value)}
                            placeholder="custom"
                            autoComplete="off"
                            readOnly={editingOpenAICodex}
                            required
                          />
                        </label>

                        <label className="field">
                          <span>Base URL</span>
                          <input
                            name="base_url"
                            value={baseUrl}
                            onChange={(event) => setBaseUrl(event.target.value)}
                            placeholder="https://api.openai.com/v1"
                            autoComplete="url"
                            readOnly={editingOpenAICodex}
                            required
                          />
                        </label>

                        {editingOpenAICodex ? (
                          <section className="openai-codex-auth" aria-label="ChatGPT 订阅登录">
                            <div className="openai-codex-auth-header">
                              <div>
                                <strong>ChatGPT 订阅登录</strong>
                                <span>实验功能 · 使用 Pi 的 OAuth 与 Codex Responses 协议</span>
                              </div>
                              <b className={openAICodexStatus.authenticated ? 'connected' : ''}>
                                {openAICodexStatus.authenticated ? '已登录' : '未登录'}
                              </b>
                            </div>
                            {openAICodexStatus.authenticated ? (
                              <div className="openai-codex-account">
                                <p>账号 {openAICodexStatus.accountIdHint || '已连接'}。凭证只保存在系统钥匙串中。</p>
                                {openAICodexStatus.rateLimits.primary && (
                                  <p>
                                    主额度已使用 {Math.round(openAICodexStatus.rateLimits.primary.usedPercent)}%
                                    {openAICodexStatus.rateLimits.primary.resetAt ? `，预计 ${new Date(openAICodexStatus.rateLimits.primary.resetAt).toLocaleString()} 重置` : ''}
                                  </p>
                                )}
                                <div className="openai-codex-actions">
                                  <button className="secondary-button" type="button" data-autosave-ignore="true" onClick={() => refreshOpenAICodexModels()} disabled={loading || openAICodexBusy}>
                                    {loading ? '读取中...' : '刷新模型'}
                                  </button>
                                  <button className="secondary-button danger" type="button" data-autosave-ignore="true" onClick={disconnectOpenAICodex} disabled={openAICodexBusy}>
                                    退出登录
                                  </button>
                                </div>
                              </div>
                            ) : (
                              <div className="openai-codex-account">
                                <p>登录后使用当前账号的 ChatGPT/Codex 订阅额度，不需要填写 API Key。</p>
                                <div className="openai-codex-actions">
                                  <button className="primary-button" type="button" data-autosave-ignore="true" onClick={() => beginOpenAICodexLogin('browser')} disabled={!openAICodexStatus.available || openAICodexBusy}>
                                    {openAICodexBusy ? '启动中...' : '浏览器登录'}
                                  </button>
                                  <button className="secondary-button" type="button" data-autosave-ignore="true" onClick={() => beginOpenAICodexLogin('device_code')} disabled={!openAICodexStatus.available || openAICodexBusy}>
                                    使用设备码
                                  </button>
                                </div>
                              </div>
                            )}
                            {openAICodexLogin?.state === 'pending' && (
                              <div className="openai-codex-login-pending">
                                <span>等待 ChatGPT 完成授权…</span>
                                {openAICodexLogin.userCode && <code>{openAICodexLogin.userCode}</code>}
                                {(openAICodexLogin.authorizationUrl || openAICodexLogin.verificationUrl) && (
                                  <a href={openAICodexLogin.authorizationUrl || openAICodexLogin.verificationUrl} target="_blank" rel="noreferrer">重新打开登录页面</a>
                                )}
                              </div>
                            )}
                          </section>
                        ) : (
                          <label className="field">
                            <span>API Key</span>
                            <div className="secret-input-wrap">
                              <input
                                name="api_key"
                                value={apiKey}
                                onChange={(event) => setApiKey(event.target.value)}
                                placeholder="输入 API Key"
                                autoComplete="current-password"
                                type={showApiKey ? 'text' : 'password'}
                              />
                              <button
                                className="secret-toggle-button"
                                type="button"
                                onClick={() => setShowApiKey((current) => !current)}
                                aria-label={showApiKey ? '隐藏 API Key' : '显示 API Key'}
                                title={showApiKey ? '隐藏 API Key' : '显示 API Key'}
                              >
                                {showApiKey ? (
                                  <svg viewBox="0 0 24 24" aria-hidden="true">
                                    <path d="M3 3l18 18" />
                                    <path d="M10.6 10.6a2 2 0 0 0 2.8 2.8" />
                                    <path d="M9.5 5.3A9.8 9.8 0 0 1 12 5c5 0 8.5 4.4 9.5 7a11.7 11.7 0 0 1-2.2 3.4" />
                                    <path d="M6.4 6.8A12.4 12.4 0 0 0 2.5 12c1 2.6 4.5 7 9.5 7 1.5 0 2.8-.4 4-1" />
                                  </svg>
                                ) : (
                                  <svg viewBox="0 0 24 24" aria-hidden="true">
                                    <path d="M2.5 12S6 5 12 5s9.5 7 9.5 7-3.5 7-9.5 7-9.5-7-9.5-7Z" />
                                    <circle cx="12" cy="12" r="3" />
                                  </svg>
                                )}
                              </button>
                            </div>
                          </label>
                        )}

                        <div className={editingOpenAICodex ? 'settings-row model-picker-row codex' : 'settings-row model-picker-row'}>
                          <button className="secondary-button" type="button" onClick={fetchModels} disabled={loading || (!editingOpenAICodex && (!baseUrl.trim() || !providerName.trim())) || (editingOpenAICodex && !openAICodexStatus.authenticated)}>
                            {loading ? '拉取中...' : '拉取模型列表'}
                          </button>
                          <div className="field model-field">
                            <span>启用模型</span>
                            <div className="model-combobox" ref={modelPickerRef}>
                              <input
                                name="model"
                                value={model}
                                onChange={(event) => { if (!editingOpenAICodex) setModel(event.target.value); }}
                                onFocus={() => setModelMenuOpen(models.length > 0)}
                                placeholder={models.length > 0 ? (editingOpenAICodex ? '选择账号可用模型' : '选择或输入模型名称') : (editingOpenAICodex ? '登录后拉取模型' : '输入模型名称')}
                                autoComplete="off"
                                aria-haspopup="listbox"
                                aria-expanded={modelMenuOpen}
                                readOnly={editingOpenAICodex}
                              />
                              <button
                                className="model-combobox-toggle"
                                type="button"
                                onMouseDown={(event) => event.preventDefault()}
                                onClick={() => setModelMenuOpen((current) => models.length > 0 && !current)}
                                disabled={models.length === 0}
                                aria-label="展开模型列表"
                              >
                                <svg viewBox="0 0 16 16" aria-hidden="true">
                                  <path d="M4 6l4 4 4-4" />
                                </svg>
                              </button>
                              {modelMenuOpen && models.length > 0 && (
                                <div className="model-option-menu" role="listbox">
                                  {models.map((item) => (
                                    <button
                                      className={item.id === model ? 'model-option-item active' : 'model-option-item'}
                                      type="button"
                                      key={item.id}
                                      onClick={() => {
                                        setModel(item.id);
                                        setModelMenuOpen(false);
                                      }}
                                      role="option"
                                      aria-selected={item.id === model}
                                    >
                                      <strong>{item.id}</strong>
                                      {item.display_name && item.display_name !== item.id && <span>{item.display_name}</span>}
                                    </button>
                                  ))}
                                </div>
                              )}
                            </div>
                          </div>
                          {!editingOpenAICodex && (
                            <button className="secondary-button" type="button" onClick={addProviderModel} disabled={!model.trim() || providerModels.includes(model.trim())}>
                              添加模型
                            </button>
                          )}
                        </div>

                        {providerModels.length > 0 && (
                          <div className="provider-model-list" aria-label="已添加模型">
                            {providerModels.map((item) => (
                              <div className="provider-model-row" key={item}>
                                <span className="provider-model-name">{item}</span>
                                <label className="model-multimodal-toggle provider-model-multimodal">
                                  <input
                                    type="checkbox"
                                    role="switch"
                                    checked={normalizeModelType(providerModelTypes[item]) === 'multimodal'}
                                    onChange={(event) => updateProviderModelMultimodal(item, event.target.checked)}
                                    aria-label={`${item} 是否为多模态模型`}
                                  />
                                  <span className="model-multimodal-track" aria-hidden="true"><span /></span>
                                  <span>多模态</span>
                                </label>
                                {!editingOpenAICodex && (
                                  <button className="provider-model-remove" type="button" onClick={() => removeProviderModel(item)} title="移除模型" aria-label={`移除模型 ${item}`}>
                                    <svg viewBox="0 0 16 16" aria-hidden="true">
                                      <path d="M4.5 4.5l7 7M11.5 4.5l-7 7" />
                                    </svg>
                                  </button>
                                )}
                              </div>
                            ))}
                            <p className="provider-model-type-help">开启后会把图片原样提交给模型；关闭时仅发送文本。</p>
                          </div>
                        )}

                        <div className="settings-row">
                          <label className="field">
                            <span>热度</span>
                            <input
                              name="temperature"
                              type="number"
                              min="0"
                              max="2"
                              step="0.1"
                              value={temperature}
                              onChange={(event) => setTemperature(Number(event.target.value))}
                            />
                          </label>
                          <label className="field">
                            <span>Max Output Tokens</span>
                            <input
                              name="max_output_tokens"
                              type="number"
                              min="1"
                              step="1"
                              value={maxOutputTokens}
                              onChange={(event) => setMaxOutputTokens(Number(event.target.value))}
                            />
                          </label>
                        </div>
                      </div>
                    </div>

                {error && <div className="settings-error">{error}</div>}
                {message && <div className="settings-message">{message}</div>}

              </div>
            )}

            {tab === 'agents' && (
              <div className="settings-section">
                <h3 className="settings-section-title">岗位配置</h3>
                <p className="settings-section-desc">管理可招聘岗位的要求、模型和工具箱。</p>

                <div className="provider-settings-layout">
                  <div className="provider-list">
                    {agentSettings.items.map((agent) => (
                      <div
                        className={agent.id === activeAgentConfig?.id ? 'provider-item active' : 'provider-item'}
                        key={agent.id}
                      >
                        <button
                          className="provider-select-button"
                          type="button"
                          onClick={() => {
                            setActiveAgentId(agent.id);
                            setAgentConfigDialog(null);
                            setAgentPromptOpen(false);
                            setAgentToolboxDialog(null);
                          }}
                        >
                          <span>{agent.name}</span>
                          <em>{agent.builtIn ? '内置' : agent.enabled ? '启用' : '停用'}</em>
                        </button>
                        <button
                          className="provider-delete-button"
                          type="button"
                          onClick={() => setDeleteConfirmation({ kind: 'agent', id: agent.id, name: agent.name })}
                          disabled={agentSettings.items.length <= 1}
                          aria-label={`删除岗位 ${agent.name}`}
                          title="删除岗位"
                        >
                          <svg viewBox="0 0 16 16" aria-hidden="true">
                            <path d="M4.5 4.5l7 7M11.5 4.5l-7 7" />
                          </svg>
                        </button>
                      </div>
                    ))}
                    <button className="add-provider-button agent-create-button" type="button" onClick={createAgent}>
                      + 新建岗位
                    </button>
                  </div>

                  {activeAgentConfig && (
                    <div className="provider-editor agent-editor">
                      <div className="config-card-list">
                        <article className="config-summary-card">
                          <div className="config-summary-main">
                            <span className="config-summary-title">基础信息</span>
                            <em>{activeAgentConfig.name} · {activeAgentConfig.enabled ? '启用' : '停用'}</em>
                            <p>{activeAgentConfig.description || '未填写工作描述'}</p>
                          </div>
                          <button className="secondary-button" type="button" onClick={() => setAgentConfigDialog('basic')}>
                            配置
                          </button>
                        </article>

                        <article className="config-summary-card">
                          <div className="config-summary-main">
                            <span className="config-summary-title">模型设置</span>
                            <em>{activeAgentModelSummary}</em>
                            <p>思考：{activeAgentReasoningLabel}</p>
                          </div>
                          <button className="secondary-button" type="button" onClick={() => setAgentConfigDialog('model')}>
                            配置
                          </button>
                        </article>

                        <article className="config-summary-card">
                          <div className="config-summary-main">
                            <span className="config-summary-title">岗位要求</span>
                            <em>{activeAgentConfig.systemPrompt ? '已配置' : '未配置'}</em>
                            <p>{activeAgentPromptSummary}</p>
                          </div>
                          <button className="secondary-button" type="button" onClick={() => setAgentPromptOpen(true)}>
                            配置
                          </button>
                        </article>

                        {toolboxRows.map((row) => (
                          <article className="config-summary-card" key={row.key}>
                            <div className="config-summary-main">
                              <span className="config-summary-title">{row.label}</span>
                              <em>{row.total > 0 ? `${row.selected}/${row.total} 已启用` : '暂无可配置项'}</em>
                              <p>可用项：{row.total}</p>
                            </div>
                            <button className="secondary-button" type="button" onClick={() => setAgentToolboxDialog(row.key)}>
                              配置
                            </button>
                          </article>
                        ))}
                      </div>

                    </div>
                  )}
                </div>

                {error && <div className="settings-error">{error}</div>}
                {message && <div className="settings-message">{message}</div>}
              </div>
            )}

            {tab === 'teams' && (
              <div className="settings-section">
                <h3 className="settings-section-title">团队模版</h3>
                <p className="settings-section-desc">选择新建会话默认使用的团队模版，并用岗位组合自定义团队。</p>

                <div className="provider-settings-layout">
                  <div className="provider-list">
                    {editableTeamItems.map((team) => (
                      <div
                        className={team.id === activeTeamConfig?.id ? 'provider-item active' : 'provider-item'}
                        key={team.id}
                      >
                        <button
                          className="provider-select-button"
                          type="button"
                          onClick={() => {
                            setActiveTeamId(team.id);
                            setTeamConfigDialog(null);
                          }}
                        >
                          <span>{team.name}</span>
                          <em>{team.id === teamSettings.defaultTeamTemplateId ? '默认' : team.builtIn ? '内置' : team.enabled ? '启用' : '停用'}</em>
                        </button>
                        <button
                          className="provider-delete-button"
                          type="button"
                          onClick={() => setDeleteConfirmation({ kind: 'team', id: team.id, name: team.name })}
                          disabled={editableTeamItems.length <= 1}
                          aria-label={`删除团队模版 ${team.name}`}
                          title="删除团队模版"
                        >
                          <svg viewBox="0 0 16 16" aria-hidden="true">
                            <path d="M4.5 4.5l7 7M11.5 4.5l-7 7" />
                          </svg>
                        </button>
                      </div>
                    ))}
                    <button className="add-provider-button agent-create-button" type="button" onClick={createTeam}>
                      + 新建团队模版
                    </button>
                  </div>

                  {activeTeamConfig && (
                    <div className="provider-editor agent-editor team-editor">
                      <div className="settings-row">
                        <label className="field">
                          <span>名称</span>
                          <input value={activeTeamConfig.name} onChange={(event) => updateActiveTeam({ name: event.target.value })} />
                        </label>
                        <label className="field mcp-enabled-field">
                          <span>启用</span>
                          <input type="checkbox" checked={activeTeamConfig.enabled} onChange={(event) => updateActiveTeam({ enabled: event.target.checked })} disabled={activeTeamConfig.id === teamSettings.defaultTeamTemplateId} />
                        </label>
                      </div>

                      <div className="agent-default-row">
                        <div>
                          <strong>{activeTeamConfig.id === teamSettings.defaultTeamTemplateId ? '当前默认团队' : '可设为默认团队'}</strong>
                          <span>新建会话未指定团队时会使用默认团队。</span>
                        </div>
                        <button className="secondary-button" type="button" onClick={setActiveTeamAsDefault} disabled={activeTeamConfig.id === teamSettings.defaultTeamTemplateId}>
                          设为默认
                        </button>
                      </div>

                      <div className="config-card-list">
                        <article className="config-summary-card">
                          <div className="config-summary-main">
                            <span className="config-summary-title">团队说明</span>
                            <em>{activeTeamConfig.description || '未填写描述'}</em>
                            <p>{activeTeamConfig.collaborationProtocol || '未配置协作协议'}</p>
                          </div>
                          <button className="secondary-button" type="button" onClick={() => setTeamConfigDialog('details')}>
                            配置
                          </button>
                        </article>

                        <article className="config-summary-card">
                          <div className="config-summary-main">
                            <span className="config-summary-title">团队岗位</span>
                            <em>团队负责人：{activeTeamEntranceAgent?.name || activeTeamConfig.leaderAgentType || '未设置'}</em>
                            <p>{activeTeamMemberNames.length > 0 ? activeTeamMemberNames.join('、') : '未添加岗位'}</p>
                          </div>
                          <button className="secondary-button" type="button" onClick={() => setTeamConfigDialog('members')}>
                            配置
                          </button>
                        </article>
                      </div>

                    </div>
                  )}
                </div>

                {error && <div className="settings-error">{error}</div>}
                {message && <div className="settings-message">{message}</div>}
              </div>
            )}

            {tab === 'channels' && (
              <div className="settings-section">
                <h3 className="settings-section-title">远程办公</h3>
                <p className="settings-section-desc">连接云端公司或管理外部聊天入口。Agent 和公司数据仍保存在这台电脑上。</p>

                <article className="settings-channel-card config-summary-card cloud-node-card">
                  <div className="settings-channel-main">
                    <svg className="channel-card-icon" viewBox="0 0 24 24" aria-hidden="true">
                      <path d="M7.2 18.5h10.1a4.2 4.2 0 0 0 .5-8.4A6.2 6.2 0 0 0 6 8.8a4.9 4.9 0 0 0 1.2 9.7Z" />
                      <path d="M9 14.2h6M12 11.2v6" />
                    </svg>
                    <div className="config-summary-main">
                      <div className="channel-card-title">
                        <span className="config-summary-title">云端公司连接</span>
                        <span className={`channel-status ${cloudNodeStatusClass}`}>{cloudNodeStatusLabel}</span>
                      </div>
                      <p>{cloudNodeBinding?.message || '连接云端后，手机扫码即可访问这台 Mac 上的公司。'}</p>
                      {cloudNodeBinding?.status === 'pending' && cloudNodeBinding.qrUrl && (
                        <div className="cloud-node-qr-block">
                          <img src={cloudNodeBinding.qrUrl} alt="手机 App 绑定二维码" />
                          <span>使用手机 App 扫描二维码；二维码仅短期有效。</span>
                        </div>
                      )}
                      {cloudNodeBinding?.status === 'connected' && (
                        <div className="cloud-node-connected-detail">
                          <strong>{cloudNodeBinding.company?.name || '已绑定公司'}</strong>
                          <span>{cloudNodeBinding.node?.displayName || '本机节点'} · {cloudNodeBinding.node?.platform || '本机'} · {cloudNodeBinding.online ? '公网通道正常' : '公网通道重连中'}</span>
                        </div>
                      )}
                    </div>
                  </div>
                  <div className="cloud-node-side">
                    {cloudNodeBinding?.status === 'pending' ? (
                      <button className="secondary-button" type="button" onClick={handlePollCloudNodeBinding} disabled={cloudNodeBusy}>
                        {cloudNodeBusy ? '检查中' : '立即检查'}
                      </button>
                    ) : cloudNodeBinding?.status === 'connected' ? (
                      <button className="secondary-button" type="button" onClick={handleStartCloudNodeDeviceReconnect} disabled={cloudNodeBusy}>
                        {cloudNodeBusy ? '生成中' : '重新连接手机'}
                      </button>
                    ) : (
                      <button className="primary-button" type="button" onClick={handleStartCloudNodeBinding} disabled={cloudNodeBusy || !companySettings?.name.trim()}>
                        {cloudNodeBusy ? '连接中' : '连接云端'}
                      </button>
                    )}
                  </div>
                </article>

                <article className="settings-channel-card config-summary-card channel-summary-card">
                  <div className="settings-channel-main">
                    <svg className="channel-card-icon" viewBox="0 0 24 24" aria-hidden="true">
                      <path d="M4.5 10.2c0-3.1 3-5.6 6.7-5.6s6.7 2.5 6.7 5.6-3 5.6-6.7 5.6c-.7 0-1.3-.1-1.9-.2L6 17.4l.8-3A5.2 5.2 0 0 1 4.5 10.2Z" />
                      <path d="M15.8 12.8c2.2.4 3.7 1.9 3.7 3.7 0 1-.5 2-1.3 2.7l.5 2-2.2-1.2c-.5.1-1 .2-1.6.2-2.5 0-4.5-1.4-5-3.3" />
                      <circle cx="9.2" cy="9.8" r=".5" />
                      <circle cx="13.2" cy="9.8" r=".5" />
                    </svg>
                    <div className="config-summary-main">
                      <div className="channel-card-title">
                        <span className="config-summary-title">{weixin?.label ?? '微信机器人'}</span>
                        <span className={`channel-status ${weixin?.status ?? 'disconnected'}`}>{CHANNEL_STATUS_LABEL[weixin?.status ?? 'disconnected']}</span>
                      </div>
                      <p>{channelLoading ? '正在读取连接状态' : weixin?.detail || '尚未连接微信机器人。'}</p>
                    </div>
                  </div>
                  <button className="secondary-button" type="button" onClick={() => setChannelConfigDialog('weixin')}>
                    配置
                  </button>
                </article>

                {error && <div className="settings-error">{error}</div>}
                {message && <div className="settings-message">{message}</div>}
              </div>
            )}

            {tab === 'proxy' && (
              <div className="settings-section">
                <h3 className="settings-section-title">公司网络</h3>
                <p className="settings-section-desc">统一配置联网出口和员工使用的网页搜索服务。</p>

                <div className="network-settings-stack">
                  <section className="network-settings-block" aria-labelledby="network-proxy-title">
                    <div className="network-settings-heading">
                      <h4 id="network-proxy-title">网络代理</h4>
                      <p>影响模型 API、联网搜索和网页抓取。</p>
                    </div>

                    <div className="network-settings-grid">
                      <label className="field">
                        <span>HTTP 代理</span>
                        <input
                          name="proxy_http"
                          value={proxyHttp}
                          onChange={(event) => setProxyHttp(event.target.value)}
                          placeholder="http://127.0.0.1:7890"
                          autoComplete="url"
                        />
                      </label>

                      <label className="field">
                        <span>HTTPS 代理</span>
                        <input
                          name="proxy_https"
                          value={proxyHttps}
                          onChange={(event) => setProxyHttps(event.target.value)}
                          placeholder="http://127.0.0.1:7890"
                          autoComplete="url"
                        />
                      </label>
                    </div>

                    <label className="field">
                      <span>No Proxy</span>
                      <input
                        name="proxy_no_proxy"
                        value={proxyNoProxy}
                        onChange={(event) => setProxyNoProxy(event.target.value)}
                        placeholder="localhost, 127.0.0.1, .internal.com"
                        autoComplete="off"
                      />
                      <p className="field-hint">逗号分隔的不走代理的主机列表</p>
                    </label>
                  </section>

                  <section className="network-settings-block" aria-labelledby="web-search-title">
                    <div className="network-settings-heading">
                      <h4 id="web-search-title">联网搜索</h4>
                      <p>员工调用 web_search 时使用 {activeWebSearchProviderMeta.description}。每个搜索服务单独保存 API Key。</p>
                    </div>

                    <div className="network-settings-grid">
                      <label className="field">
                        <span>搜索服务</span>
                        <select
                          name="web_search_provider"
                          value={webSearch.provider}
                          onChange={(event) => {
                            const provider: WebSearchProvider = event.target.value === 'brave' ? 'brave' : 'tavily';
                            setWebSearch((current) => ({ ...current, provider }));
                            setShowWebSearchApiKey(false);
                          }}
                        >
                          <option value="tavily">Tavily</option>
                          <option value="brave">Brave</option>
                        </select>
                      </label>

                      <label className="field">
                        <span>API Key</span>
                        <div className="secret-input-wrap">
                          <input
                            name="web_search_api_key"
                            value={activeWebSearchProvider.apiKey || ''}
                            onChange={(event) => updateActiveWebSearchProvider({ apiKey: event.target.value })}
                            onBlur={() => markSettingsChanged(0)}
                            placeholder={activeWebSearchProvider.apiKeyConfigured ? '已配置，点击眼睛查看' : activeWebSearchProviderMeta.keyPlaceholder}
                            autoComplete="current-password"
                            type={showWebSearchApiKey ? 'text' : 'password'}
                            data-autosave-mode="blur"
                          />
                          <button
                            className="secret-toggle-button"
                            type="button"
                            data-autosave-ignore="true"
                            onMouseDown={(event) => event.preventDefault()}
                            onClick={toggleWebSearchApiKey}
                            disabled={webSearchKeyRevealing}
                            aria-label={webSearchKeyRevealing ? '正在读取联网搜索 API Key' : showWebSearchApiKey ? '隐藏联网搜索 API Key' : '显示联网搜索 API Key'}
                            title={webSearchKeyRevealing ? '正在读取' : showWebSearchApiKey ? '隐藏联网搜索 API Key' : '显示联网搜索 API Key'}
                          >
                            {showWebSearchApiKey ? (
                              <svg viewBox="0 0 24 24" aria-hidden="true">
                                <path d="M3 3l18 18" />
                                <path d="M10.6 10.6a2 2 0 0 0 2.8 2.8" />
                                <path d="M9.5 5.3A9.8 9.8 0 0 1 12 5c5 0 8.5 4.4 9.5 7a11.7 11.7 0 0 1-2.2 3.4" />
                                <path d="M6.4 6.8A12.4 12.4 0 0 0 2.5 12c1 2.6 4.5 7 9.5 7 1.5 0 2.8-.4 4-1" />
                              </svg>
                            ) : (
                              <svg viewBox="0 0 24 24" aria-hidden="true">
                                <path d="M2.5 12S6 5 12 5s9.5 7 9.5 7-3.5 7-9.5 7-9.5-7-9.5-7Z" />
                                <circle cx="12" cy="12" r="3" />
                              </svg>
                            )}
                          </button>
                        </div>
                        <p className="field-hint">输入完成并离开字段后自动保存；点击眼睛可查看已保存的密钥。</p>
                      </label>

                      <label className="field">
                        <span>默认结果数</span>
                        <select
                          name="web_search_max_results"
                          value={webSearch.maxResults}
                          onChange={(event) => setWebSearch((current) => ({ ...current, maxResults: Number(event.target.value) }))}
                        >
                          <option value={3}>3 条</option>
                          <option value={5}>5 条</option>
                          <option value={10}>10 条</option>
                        </select>
                      </label>

                      <label className="field">
                        <span>搜索模式</span>
                        {webSearch.provider === 'tavily' ? (
                          <select
                            name="web_search_depth"
                            value={activeWebSearchProvider.searchDepth || 'basic'}
                            onChange={(event) => updateActiveWebSearchProvider({ searchDepth: event.target.value === 'advanced' ? 'advanced' : 'basic' })}
                          >
                            <option value="basic">基础（每次 1 credit）</option>
                            <option value="advanced">深入（每次 2 credits）</option>
                          </select>
                        ) : (
                          <select name="web_search_mode" value="standard" disabled>
                            <option value="standard">标准搜索</option>
                          </select>
                        )}
                      </label>
                    </div>

                    <div className="web-search-actions">
                      <p>状态：{activeWebSearchProvider.apiKeyConfigured || activeWebSearchProvider.apiKey?.trim() ? '已配置' : '未配置'}</p>
                      <a href={activeWebSearchProviderMeta.keyLink} target="_blank" rel="noreferrer">申请 {activeWebSearchProviderMeta.label} API Key</a>
                      <button
                        className="secondary-button"
                        type="button"
                        onClick={testWebSearchConnection}
                        disabled={webSearchTesting || (!activeWebSearchProvider.apiKeyConfigured && !activeWebSearchProvider.apiKey?.trim())}
                      >
                        {webSearchTesting ? '测试中...' : '测试连接'}
                      </button>
                    </div>
                  </section>
                </div>

                {message && <div className="settings-message">{message}</div>}

              </div>
            )}

            {tab === 'mcp' && (
              <div className="settings-section">
                <h3 className="settings-section-title">MCP 服务器</h3>
                <p className="settings-section-desc">配置 STDIO 或流式 HTTP MCP 服务器。</p>

                <div className="provider-settings-layout">
                  <div className="provider-list">
                    {mcpServers.map((server) => (
                      <button
                        className={server.name === activeMcp?.name ? 'provider-item active' : 'provider-item'}
                        key={server.name}
                        type="button"
                        onClick={() => setMcpServerName(server.name)}
                      >
                        <span>{server.name}</span>
                        <em>{server.enabled ? server.type.toUpperCase() : '停用'}</em>
                      </button>
                    ))}
                    <button className="add-provider-button" type="button" onClick={addMcpServer}>
                      + 新增 MCP
                    </button>
                  </div>

                  {activeMcp ? (
                    <div className="provider-editor">
                      <div className="settings-row mcp-header-row">
                        <label className="field">
                          <span>名称</span>
                          <input
                            name="mcp_name"
                            value={activeMcp.name}
                            onChange={(event) => updateActiveMcpServer({ name: event.target.value.trim() })}
                            placeholder="sqlite"
                            autoComplete="off"
                            required
                          />
                        </label>
                        <label className="field mcp-enabled-field">
                          <span>启用</span>
                          <input
                            type="checkbox"
                            checked={activeMcp.enabled}
                            onChange={(event) => updateActiveMcpServer({ enabled: event.target.checked })}
                          />
                        </label>
                      </div>

                      <div className="mcp-segmented" role="tablist" aria-label="MCP 类型">
                        <button className={activeMcp.type === 'stdio' ? 'active' : ''} type="button" onClick={() => updateActiveMcpServer({ type: 'stdio' })}>
                          STDIO
                        </button>
                        <button className={activeMcp.type === 'http' ? 'active' : ''} type="button" onClick={() => updateActiveMcpServer({ type: 'http' })}>
                          流式 HTTP
                        </button>
                      </div>

                      {activeMcp.type === 'stdio' ? (
                        <>
                          <label className="field">
                            <span>启动命令</span>
                            <input
                              name="mcp_command"
                              value={activeMcp.command}
                              onChange={(event) => updateActiveMcpServer({ command: event.target.value })}
                              placeholder="openai-dev-mcp"
                              autoComplete="off"
                              required
                            />
                          </label>

                          <div className="mcp-repeat-section">
                            <span className="mcp-repeat-title">参数</span>
                            {activeMcp.args.map((arg, index) => (
                              <div className="mcp-list-row" key={`arg-${index}`}>
                                <input value={arg} onChange={(event) => updateActiveMcpServer({ args: activeMcp.args.map((item, itemIndex) => itemIndex === index ? event.target.value : item) })} />
                                <button type="button" onClick={() => updateActiveMcpServer({ args: activeMcp.args.filter((_, itemIndex) => itemIndex !== index) })}>删除</button>
                              </div>
                            ))}
                            <button className="secondary-button mcp-add-row" type="button" onClick={() => updateActiveMcpServer({ args: [...activeMcp.args, ''] })}>
                              + 添加参数
                            </button>
                          </div>

                          <div className="mcp-repeat-section">
                            <span className="mcp-repeat-title">环境变量</span>
                            {activeMcp.env.map((item, index) => (
                              <div className="mcp-env-row" key={`env-${index}`}>
                                <input placeholder="键" value={item.name} onChange={(event) => updateActiveMcpServer({ env: activeMcp.env.map((envItem, itemIndex) => itemIndex === index ? { ...envItem, name: event.target.value } : envItem) })} />
                                <input placeholder="值" value={item.value} onChange={(event) => updateActiveMcpServer({ env: activeMcp.env.map((envItem, itemIndex) => itemIndex === index ? { ...envItem, value: event.target.value } : envItem) })} />
                                <button type="button" onClick={() => updateActiveMcpServer({ env: activeMcp.env.filter((_, itemIndex) => itemIndex !== index) })}>删除</button>
                              </div>
                            ))}
                            <button className="secondary-button mcp-add-row" type="button" onClick={() => updateActiveMcpServer({ env: [...activeMcp.env, { name: '', value: '' }] })}>
                              + 添加环境变量
                            </button>
                          </div>

                          <div className="mcp-repeat-section">
                            <span className="mcp-repeat-title">环境变量传递</span>
                            {activeMcp.passEnv.map((name, index) => (
                              <div className="mcp-list-row" key={`pass-${index}`}>
                                <input value={name} onChange={(event) => updateActiveMcpServer({ passEnv: activeMcp.passEnv.map((item, itemIndex) => itemIndex === index ? event.target.value : item) })} placeholder="GITHUB_TOKEN" />
                                <button type="button" onClick={() => updateActiveMcpServer({ passEnv: activeMcp.passEnv.filter((_, itemIndex) => itemIndex !== index) })}>删除</button>
                              </div>
                            ))}
                            <button className="secondary-button mcp-add-row" type="button" onClick={() => updateActiveMcpServer({ passEnv: [...activeMcp.passEnv, ''] })}>
                              + 添加变量
                            </button>
                          </div>

                          <label className="field">
                            <span>工作目录</span>
                            <input
                              name="mcp_cwd"
                              value={activeMcp.cwd}
                              onChange={(event) => updateActiveMcpServer({ cwd: event.target.value })}
                              placeholder="~/code"
                              autoComplete="off"
                            />
                          </label>
                        </>
                      ) : (
                        <>
                          <label className="field">
                            <span>URL</span>
                            <input
                              name="mcp_url"
                              value={activeMcp.url}
                              onChange={(event) => updateActiveMcpServer({ url: event.target.value })}
                              placeholder="https://mcp.example.com/mcp"
                              autoComplete="url"
                              required
                            />
                          </label>

                          <label className="field">
                            <span>Bearer 令牌环境变量</span>
                            <input
                              name="mcp_bearer_token_env"
                              value={activeMcp.bearerTokenEnv}
                              onChange={(event) => updateActiveMcpServer({ bearerTokenEnv: event.target.value })}
                              placeholder="MCP_BEARER_TOKEN"
                              autoComplete="off"
                            />
                          </label>

                          <div className="mcp-repeat-section">
                            <span className="mcp-repeat-title">标头</span>
                            {activeMcp.headers.map((item, index) => (
                              <div className="mcp-env-row" key={`header-${index}`}>
                                <input placeholder="键" value={item.name} onChange={(event) => updateActiveMcpServer({ headers: activeMcp.headers.map((header, itemIndex) => itemIndex === index ? { ...header, name: event.target.value } : header) })} />
                                <input placeholder="值" value={item.value} onChange={(event) => updateActiveMcpServer({ headers: activeMcp.headers.map((header, itemIndex) => itemIndex === index ? { ...header, value: event.target.value } : header) })} />
                                <button type="button" onClick={() => updateActiveMcpServer({ headers: activeMcp.headers.filter((_, itemIndex) => itemIndex !== index) })}>删除</button>
                              </div>
                            ))}
                            <button className="secondary-button mcp-add-row" type="button" onClick={() => updateActiveMcpServer({ headers: [...activeMcp.headers, { name: '', value: '' }] })}>
                              + 添加标头
                            </button>
                          </div>

                          <div className="mcp-repeat-section">
                            <span className="mcp-repeat-title">来自环境变量的标头</span>
                            {activeMcp.envHeaders.map((item, index) => (
                              <div className="mcp-env-row" key={`env-header-${index}`}>
                                <input placeholder="键" value={item.name} onChange={(event) => updateActiveMcpServer({ envHeaders: activeMcp.envHeaders.map((header, itemIndex) => itemIndex === index ? { ...header, name: event.target.value } : header) })} />
                                <input placeholder="值" value={item.value} onChange={(event) => updateActiveMcpServer({ envHeaders: activeMcp.envHeaders.map((header, itemIndex) => itemIndex === index ? { ...header, value: event.target.value } : header) })} />
                                <button type="button" onClick={() => updateActiveMcpServer({ envHeaders: activeMcp.envHeaders.filter((_, itemIndex) => itemIndex !== index) })}>删除</button>
                              </div>
                            ))}
                            <button className="secondary-button mcp-add-row" type="button" onClick={() => updateActiveMcpServer({ envHeaders: [...activeMcp.envHeaders, { name: '', value: '' }] })}>
                              + 添加变量
                            </button>
                          </div>
                        </>
                      )}

                      <div className="settings-actions split-actions">
                        <button className="secondary-button" type="button" onClick={() => removeMcpServer(activeMcp.name)}>
                          删除服务器
                        </button>
                      </div>
                    </div>
                  ) : (
                    <div className="mcp-empty">
                      <button className="secondary-button" type="button" onClick={addMcpServer}>
                        新增 MCP 服务器
                      </button>
                    </div>
                  )}
                </div>

                {error && <div className="settings-error">{error}</div>}
                {message && <div className="settings-message">{message}</div>}
              </div>
            )}

            {tab === 'skillMarket' && (
              <div className="settings-section">
                <div className="skill-market-header">
                  <div>
                    <h3 className="settings-section-title">技能市场</h3>
                    <p className="settings-section-desc">从 ClawHub 采购 Agent Skill。公司级技能会进入用户目录，项目级技能会进入当前项目目录。</p>
                  </div>
                </div>

                <div className="skill-market-tabs" role="tablist" aria-label="技能市场分区">
                  <button className={skillMarketSubTab === 'purchase' ? 'active' : ''} type="button" role="tab" aria-selected={skillMarketSubTab === 'purchase'} onClick={() => setSkillMarketSubTab('purchase')}>
                    采购
                  </button>
                  <button className={skillMarketSubTab === 'installed' ? 'active' : ''} type="button" role="tab" aria-selected={skillMarketSubTab === 'installed'} onClick={() => setSkillMarketSubTab('installed')}>
                    已有
                  </button>
                </div>

                {skillMarketSubTab === 'purchase' && (
                  <>
                    <div className="skill-market-toolbar">
                      <label className="field skill-market-search">
                        <span>搜索技能</span>
                        <input
                          value={skillMarketQuery}
                          onChange={(event) => setSkillMarketQuery(event.target.value)}
                          onKeyDown={(event) => {
                            if (event.key === 'Enter') {
                              event.preventDefault();
                              refreshSkillMarket(skillMarketQuery);
                            }
                          }}
                          placeholder="frontend、github、docs..."
                          autoComplete="off"
                        />
                      </label>
                      <button className="secondary-button" type="button" disabled={skillMarketLoading} onClick={() => refreshSkillMarket(skillMarketQuery)}>
                        {skillMarketLoading ? '搜索中...' : '搜索'}
                      </button>
                      <button className="secondary-button" type="button" disabled={skillMarketLoading} onClick={() => { setSkillMarketQuery(''); refreshSkillMarket(''); }}>
                        热门
                      </button>
                    </div>

                    <div className="skill-market-scope-note">
                      <span>项目目录：采购时选择已有项目</span>
                      <span>公司目录：~/.nocode/skills</span>
                    </div>

                    <div className="skill-market-list" role="tabpanel" aria-label="采购技能">
                      {skillMarketItems.map((skill) => (
                        <article className="skill-market-row" key={skill.slug}>
                          <div className="skill-market-row-main">
                            <h4>{skill.displayName || skill.slug}</h4>
                            <span>{skill.slug}{skill.owner ? ` · @${skill.owner}` : ''}</span>
                          </div>
                          <p>{skill.summary || '这个技能暂无简介。'}</p>
                          <div className="skill-market-stats">
                            <span>{skill.version ? `v${skill.version}` : skill.score ? skill.score.toFixed(2) : 'skill'}</span>
                            <span>{skill.downloads ? `${skill.downloads.toLocaleString()} 下载` : 'ClawHub'}</span>
                            <span>{skill.installs ? `${skill.installs.toLocaleString()} 安装` : '可采购'}</span>
                            <span>{skill.stars ? `${skill.stars.toLocaleString()} 收藏` : skill.security.status}</span>
                          </div>
                          <button className="primary-button skill-market-buy" type="button" onClick={() => setSkillPurchaseTarget(skill)}>
                            采购
                          </button>
                        </article>
                      ))}
                    </div>

                    {!skillMarketLoading && skillMarketItems.length === 0 && (
                      <div className="mcp-empty">没有找到匹配的 ClawHub 技能</div>
                    )}
                  </>
                )}

                {skillMarketSubTab === 'installed' && (
                  <section className="installed-skills-panel" aria-label="已有技能" role="tabpanel">
                    <div className="installed-skills-header">
                      <div>
                        <h4>已有技能</h4>
                        <p>{activeInstalledSkillGroup.detail}</p>
                      </div>
                      <div className="installed-skills-controls">
                        <select
                          value={activeInstalledSkillGroup.value}
                          onChange={(event) => setInstalledSkillFilter(event.target.value as InstalledSkillFilter)}
                          aria-label="筛选已有技能"
                        >
                          {installedSkillFilterOptions.map((option) => (
                            <option key={option.value} value={option.value}>{option.label}</option>
                          ))}
                        </select>
                        <button className="secondary-button" type="button" disabled={installedSkillsLoading} onClick={() => refreshInstalledSkills()}>
                          {installedSkillsLoading ? '刷新中...' : '刷新'}
                        </button>
                        <button className="secondary-button" type="button" onClick={() => setSkillImportDialogOpen(true)}>
                          导入技能
                        </button>
                      </div>
                    </div>

                    <div className="installed-skills-list" aria-live="polite">
                      {activeInstalledSkillGroup.skills.length > 0 ? (
                        activeInstalledSkillGroup.skills.map((skill) => (
                          <article className="installed-skill-row" key={`${activeInstalledSkillGroup.value}-${skill.name}`}>
                            <div className="installed-skill-main">
                              <strong>{skill.label || skill.name}</strong>
                              <span>{skill.name}</span>
                            </div>
                            <p>{skill.description || '暂无技能说明'}</p>
                            <em>{skill.sourceLabel}</em>
                            {activeInstalledSkillGroup.source !== 'builtin' && (
                              <button
                                className="secondary-button installed-skill-delete"
                                type="button"
                                disabled={deletingSkillName === skill.name}
                                onClick={() => removeInstalledSkill(skill)}
                              >
                                {deletingSkillName === skill.name ? '删除中...' : '删除'}
                              </button>
                            )}
                          </article>
                        ))
                      ) : (
                        <div className="installed-skill-empty-row">
                          <div>
                            <strong>暂无技能</strong>
                            <span>{activeInstalledSkillGroup.detail}</span>
                          </div>
                        </div>
                      )}
                    </div>
                  </section>
                )}

                {error && <div className="settings-error">{error}</div>}
                {message && <div className="settings-message">{message}</div>}
              </div>
            )}
          </div>
        </div>
        {decorationDialogOpen && (
          <div className="prompt-editor-backdrop">
            <section
              className="config-editor-dialog decoration-style-dialog"
              aria-label={
                decorationDialogOpen === 'theme'
                  ? '选择公司管理配色'
                  : decorationDialogOpen === 'chairman'
                    ? '选择董事长办公室装修'
                    : '选择项目办公室装修'
              }
            >
              <div className="prompt-editor-header">
                <div>
                  <h3>
                    {decorationDialogOpen === 'theme'
                      ? '选择公司管理配色'
                      : decorationDialogOpen === 'chairman'
                        ? '选择董事长办公室装修'
                        : '选择项目办公室装修'}
                  </h3>
                </div>
                <button className="ghost-button" type="button" onClick={() => setDecorationDialogOpen(null)}>
                  关闭
                </button>
              </div>

              <div className="config-editor-body decoration-style-dialog-body">
                {decorationDialogOpen === 'theme' && (
                  <section className="decoration-dialog-section" aria-label="公司管理配色">
                    <div>
                      <span className="appearance-label">公司管理配色</span>
                    </div>
                    <div className="company-decoration-grid">
                      {COMPANY_DECORATION_THEMES.map((theme) => {
                        const active = companyDecorationTheme === theme.id;
                        return (
                          <button
                            key={theme.id}
                            className={active ? 'company-decoration-option active' : 'company-decoration-option'}
                            type="button"
                            onClick={() => setCompanyDecorationTheme(theme.id)}
                            aria-pressed={active}
                          >
                            <span className="company-decoration-swatches" aria-hidden="true">
                              {theme.swatches.map((color) => <i key={color} style={{ background: color }} />)}
                            </span>
                            <strong>{theme.name}</strong>
                            <em>{theme.detail}</em>
                          </button>
                        );
                      })}
                    </div>
                  </section>
                )}

                {decorationDialogOpen === 'chairman' && (
                  <section className="decoration-dialog-section" aria-label="董事长办公室装修">
                    <div>
                      <span className="appearance-label">董事长办公室装修</span>
                    </div>
                    <div className="office-background-style-grid">
                      {OFFICE_BACKGROUND_STYLE_OPTIONS.map((style) => {
                        const active = chairmanOfficeStyle === style.id;
                        return (
                          <button
                            key={style.id}
                            className={active ? 'office-background-style-option active' : 'office-background-style-option'}
                            type="button"
                            onClick={() => setChairmanOfficeStyle(style.id)}
                            aria-pressed={active}
                          >
                            <span className="office-background-preview" aria-hidden="true">
                              <img src={style.previews.chairman} alt="" />
                            </span>
                            <strong>{style.name}</strong>
                            <em>{style.detail}</em>
                          </button>
                        );
                      })}
                    </div>
                  </section>
                )}

                {decorationDialogOpen === 'project' && (
                  <section className="decoration-dialog-section" aria-label="项目办公室装修">
                    <div>
                      <span className="appearance-label">项目办公室装修</span>
                    </div>
                    <div className="office-background-style-grid">
                      {OFFICE_BACKGROUND_STYLE_OPTIONS.map((style) => {
                        const active = projectOfficeStyle === style.id;
                        return (
                          <button
                            key={style.id}
                            className={active ? 'office-background-style-option active' : 'office-background-style-option'}
                            type="button"
                            onClick={() => setProjectOfficeStyle(style.id)}
                            aria-pressed={active}
                          >
                            <span className="office-background-preview" aria-hidden="true">
                              <img src={style.previews.project} alt="" />
                            </span>
                            <strong>{style.name}</strong>
                            <em>{style.detail}</em>
                          </button>
                        );
                      })}
                    </div>
                  </section>
                )}
              </div>
            </section>
          </div>
        )}
        {companyNameDialogOpen && (
          <div className="prompt-editor-backdrop">
            <section
              className="config-editor-dialog company-name-dialog"
              role="dialog"
              aria-modal="true"
              aria-labelledby="company-name-dialog-title"
            >
              <div className="prompt-editor-header">
                <div>
                  <h3 id="company-name-dialog-title">编辑公司名称</h3>
                  <span>{companyInfo.companyName}</span>
                </div>
                <button className="ghost-button" type="button" disabled={companyNameSaving} onClick={closeCompanyNameDialog}>
                  关闭
                </button>
              </div>

              <div className="config-editor-body company-name-dialog-body">
                <label className="field">
                  <span>公司名称</span>
                  <input
                    autoFocus
                    value={companyNameDraft}
                    onChange={(event) => setCompanyNameDraft(event.target.value)}
                    onKeyDown={(event) => {
                      if (event.key === 'Enter' && !companyNameSaving) {
                        event.preventDefault();
                        closeCompanyNameDialog();
                      }
                    }}
                    placeholder="请输入公司名称"
                    autoComplete="organization"
                    disabled={companyNameSaving}
                  />
                </label>
              </div>

              <div className="prompt-editor-actions">
                <span className={`settings-autosave-status ${autosaveVisualState}`} role="status" aria-live="polite">
                  {settingsAutosaveStateLabel(autosaveVisualState)}
                </span>
                <button className="primary-button" type="button" disabled={companyNameSaving} onClick={closeCompanyNameDialog}>
                  完成
                </button>
              </div>
            </section>
          </div>
        )}
        {companyOwnerAppearanceDialogOpen && (
          <div className="prompt-editor-backdrop">
            <section className="config-editor-dialog company-owner-appearance-dialog" aria-label="选择董事长形象">
              <div className="prompt-editor-header">
                <div>
                  <h3>选择董事长形象</h3>
                  <span>{companyInfo.ownerName}</span>
                </div>
                <button className="ghost-button" type="button" disabled={companyOwnerAppearanceSaving} onClick={() => setCompanyOwnerAppearanceDialogOpen(false)}>
                  关闭
                </button>
              </div>

              <div className="config-editor-body company-owner-appearance-dialog-body">
                <div className="company-owner-appearance-actions" role="radiogroup" aria-label="可选董事长形象">
                  {CHAIRMAN_APPEARANCE_OPTIONS.map((appearance) => {
                    const selected = companyInfo.ownerAppearance === appearance;
                    return (
                      <button
                        key={appearance}
                        className={selected ? 'company-owner-appearance-option active' : 'company-owner-appearance-option'}
                        type="button"
                        aria-checked={selected}
                        role="radio"
                        onClick={() => saveCompanyOwnerAppearance(appearance)}
                        disabled={companyOwnerAppearanceSaving}
                      >
                        <span className="company-owner-appearance-preview">
                          <img src={chairmanAppearanceSrc(appearance)} alt="" aria-hidden="true" />
                        </span>
                        <strong>{chairmanAppearanceLabel(appearance)}</strong>
                      </button>
                    );
                  })}
                </div>
              </div>
            </section>
          </div>
        )}
        {skillPurchaseTarget && (
          <div className="prompt-editor-backdrop">
            <section className="config-editor-dialog skill-purchase-dialog" aria-label="采购技能">
              <div className="prompt-editor-header">
                <div>
                  <h3>采购技能</h3>
                  <span>{skillPurchaseTarget.slug}</span>
                </div>
                <button className="ghost-button" type="button" disabled={skillPurchaseBusy !== null} onClick={() => setSkillPurchaseTarget(null)}>
                  关闭
                </button>
              </div>

              <div className="config-editor-body skill-purchase-body">
                <strong>{skillPurchaseTarget.displayName || skillPurchaseTarget.slug}</strong>
                <p>{skillPurchaseTarget.summary || '这个技能暂无简介。'}</p>
                <div className="skill-purchase-targets">
                  <section className="skill-purchase-target">
                    <div className="skill-purchase-target-header">
                      <strong>采购到项目</strong>
                      <button className="primary-button" type="button" disabled={skillPurchaseBusy !== null || !skillProjectPath} onClick={() => buySkill('project')}>
                        {skillPurchaseBusy === 'project' ? '采购中...' : '采购到项目'}
                      </button>
                    </div>
                    <div className="skill-purchase-project-picker">
                      <select
                        value={skillProjectPath}
                        onChange={(event) => setSkillProjectPath(event.target.value)}
                        disabled={skillPurchaseBusy !== null}
                        aria-label="选择已有项目"
                      >
                        <option value="">选择已有项目</option>
                        {skillProjectOptions.map((option) => (
                          <option key={option.path} value={option.path}>{option.label || option.path}</option>
                        ))}
                      </select>
                      <button className="secondary-button" type="button" disabled={skillPurchaseBusy !== null} onClick={chooseSkillProjectDirectory}>
                        选择目录
                      </button>
                    </div>
                    <span className="skill-purchase-path-preview">{skillProjectPath ? `${skillProjectPath}/.nocode/skills` : '请选择要安装项目级技能的项目目录'}</span>
                  </section>

                  <section className="skill-purchase-target">
                    <div className="skill-purchase-target-header">
                      <strong>采购到公司</strong>
                      <button className="primary-button" type="button" disabled={skillPurchaseBusy !== null} onClick={() => buySkill('company')}>
                        {skillPurchaseBusy === 'company' ? '采购中...' : '采购到公司'}
                      </button>
                    </div>
                    <span className="skill-purchase-path-preview">~/.nocode/skills</span>
                  </section>
                </div>
              </div>
            </section>
          </div>
        )}
        {skillImportDialogOpen && (
          <div className="prompt-editor-backdrop">
            <section className="config-editor-dialog skill-purchase-dialog" aria-label="导入技能">
              <div className="prompt-editor-header">
                <div>
                  <h3>导入技能</h3>
                  <span>zip 包</span>
                </div>
                <button className="ghost-button" type="button" disabled={skillImportBusy} onClick={() => setSkillImportDialogOpen(false)}>
                  关闭
                </button>
              </div>

              <div className="config-editor-body skill-purchase-body">
                <label className="field">
                  <span>技能 zip 包</span>
                  <input ref={skillImportFileRef} name="skill_file" type="file" accept=".zip,application/zip" disabled={skillImportBusy} />
                </label>
                <div className="skill-purchase-targets">
                  <section className={`skill-purchase-target${skillImportScope === 'project' ? ' selected' : ''}`}>
                    <div className="skill-purchase-target-header">
                      <label>
                        <input
                          type="radio"
                          name="skill_import_scope"
                          checked={skillImportScope === 'project'}
                          disabled={skillImportBusy}
                          onChange={() => setSkillImportScope('project')}
                        />
                        导入到项目
                      </label>
                    </div>
                    <div className="skill-purchase-project-picker">
                      <select
                        value={skillProjectPath}
                        onChange={(event) => setSkillProjectPath(event.target.value)}
                        disabled={skillImportBusy || skillImportScope !== 'project'}
                        aria-label="选择已有项目"
                      >
                        <option value="">选择已有项目</option>
                        {skillProjectOptions.map((option) => (
                          <option key={option.path} value={option.path}>{option.label || option.path}</option>
                        ))}
                      </select>
                      <button className="secondary-button" type="button" disabled={skillImportBusy || skillImportScope !== 'project'} onClick={chooseSkillProjectDirectory}>
                        选择目录
                      </button>
                    </div>
                    <span className="skill-purchase-path-preview">{skillProjectPath ? `${skillProjectPath}/.nocode/skills` : '请选择要导入项目级技能的项目目录'}</span>
                  </section>

                  <section className={`skill-purchase-target${skillImportScope === 'company' ? ' selected' : ''}`}>
                    <div className="skill-purchase-target-header">
                      <label>
                        <input
                          type="radio"
                          name="skill_import_scope"
                          checked={skillImportScope === 'company'}
                          disabled={skillImportBusy}
                          onChange={() => setSkillImportScope('company')}
                        />
                        导入到公司
                      </label>
                    </div>
                    <span className="skill-purchase-path-preview">~/.nocode/skills</span>
                  </section>
                </div>
                <div className="settings-actions split-actions">
                  <button className="secondary-button" type="button" disabled={skillImportBusy} onClick={() => setSkillImportDialogOpen(false)}>
                    取消
                  </button>
                  <button className="primary-button" type="button" disabled={skillImportBusy} onClick={importSkill}>
                    {skillImportBusy ? '导入中...' : '导入技能'}
                  </button>
                </div>
              </div>
            </section>
          </div>
        )}
        {deleteConfirmation && (
          <div className="prompt-editor-backdrop">
            <section className="config-editor-dialog delete-confirm-dialog" aria-label="确认删除">
              <div className="prompt-editor-header">
                <div>
                  <h3>确认删除</h3>
                  <span>{deleteConfirmation.kind === 'agent' ? '岗位' : '团队模版'}</span>
                </div>
                <button className="ghost-button" type="button" onClick={() => setDeleteConfirmation(null)}>
                  关闭
                </button>
              </div>

              <div className="config-editor-body delete-confirm-body">
                <strong>确定删除{deleteConfirmation.kind === 'agent' ? '岗位' : '团队模版'}“{deleteConfirmation.name}”吗？</strong>
                <p>确认删除后会立即自动保存。</p>
              </div>

              <div className="prompt-editor-actions">
                <button className="secondary-button" type="button" onClick={() => setDeleteConfirmation(null)}>
                  取消
                </button>
                <button className="danger-button" type="button" onClick={confirmDeleteSelection}>
                  删除
                </button>
              </div>
            </section>
          </div>
        )}
        {autosaveFailure && (
          <div className="prompt-editor-backdrop">
            <section className="config-editor-dialog settings-confirm-dialog" role="dialog" aria-modal="true" aria-label="自动保存失败">
              <div className="prompt-editor-header">
                <div>
                  <h3>自动保存失败</h3>
                  <span>公司管理</span>
                </div>
                <button className="ghost-button" type="button" data-autosave-ignore="true" onClick={() => { setAutosaveFailure(''); setAutosavePaused(true); setCloseAfterAutosave(false); }}>
                  关闭
                </button>
              </div>

              <div className="config-editor-body settings-confirm-body">
                <strong>{autosaveFailure}</strong>
                <p>修改仍保留在当前页面，可以重试保存或放弃未保存的修改后返回办公室。</p>
              </div>

              <div className="prompt-editor-actions settings-confirm-actions">
                <button className="primary-button settings-autosave-retry-button" type="button" data-autosave-ignore="true" onClick={retryAutosave} disabled={savingSettings}>
                  {savingSettings ? '重试中...' : '重试保存'}
                </button>
                <button className="danger-button" type="button" data-autosave-ignore="true" onClick={discardAutosaveAndClose} disabled={savingSettings}>
                  放弃修改并返回
                </button>
                <button className="secondary-button" type="button" data-autosave-ignore="true" onClick={() => { setAutosaveFailure(''); setAutosavePaused(true); setCloseAfterAutosave(false); }} disabled={savingSettings}>
                  继续编辑
                </button>
              </div>
            </section>
          </div>
        )}
        {error && (
          <div className="prompt-editor-backdrop">
            <section className="config-editor-dialog settings-notice-dialog" aria-label="设置错误">
              <div className="prompt-editor-header">
                <div>
                  <h3>操作失败</h3>
                  <span>公司管理</span>
                </div>
                <button className="ghost-button" type="button" onClick={() => setError('')}>
                  关闭
                </button>
              </div>

              <div className="config-editor-body settings-confirm-body">
                <strong>{error}</strong>
              </div>

              <div className="prompt-editor-actions">
                <button className="primary-button" type="button" onClick={() => setError('')}>
                  知道了
                </button>
              </div>
            </section>
          </div>
        )}
        {activeAgentConfig && agentConfigDialog && (
          <div className="prompt-editor-backdrop">
            <section className="config-editor-dialog agent-config-dialog" aria-label="配置岗位">
              <div className="prompt-editor-header">
                <div>
                  <h3>{agentConfigDialog === 'basic' ? '基础信息' : '模型设置'}</h3>
                  <span>{activeAgentConfig.name} · {activeAgentConfig.id}</span>
                </div>
                <button className="ghost-button" type="button" onClick={() => setAgentConfigDialog(null)}>
                  关闭
                </button>
              </div>

              <div className="config-editor-body">
                {agentConfigDialog === 'basic' && (
                  <>
                    <div className="settings-row">
                      <label className="field">
                        <span>岗位名称</span>
                        <input value={activeAgentConfig.name} onChange={(event) => updateActiveAgent({ name: event.target.value })} />
                      </label>
                      <label className="field mcp-enabled-field">
                        <span>启用</span>
                        <input type="checkbox" checked={activeAgentConfig.enabled} onChange={(event) => updateActiveAgent({ enabled: event.target.checked })} />
                      </label>
                    </div>

                    <label className="field">
                      <span>工作描述</span>
                      <input value={activeAgentConfig.description} onChange={(event) => updateActiveAgent({ description: event.target.value })} />
                    </label>
                  </>
                )}

                {agentConfigDialog === 'model' && (
                  <div className="settings-row agent-model-row">
                    <label className="field">
                      <span>模型</span>
                      <select value={activeAgentConfig.modelName} onChange={(event) => updateActiveAgent({ modelName: event.target.value })}>
                        <option value="">使用全局默认模型</option>
                        {agentModelOptions.map((option) => (
                          <option key={option} value={option}>{option}</option>
                        ))}
                      </select>
                    </label>
                    <label className="field">
                      <span>思考</span>
                      <select value={activeAgentConfig.reasoningEffort} onChange={(event) => updateActiveAgent({ reasoningEffort: event.target.value })}>
                        {AGENT_REASONING_OPTIONS.map((option) => (
                          <option key={option.value || 'default'} value={option.value}>{option.label}</option>
                        ))}
                      </select>
                    </label>
                  </div>
                )}

              </div>

              <div className="prompt-editor-actions">
                <button className="primary-button" type="button" onClick={() => setAgentConfigDialog(null)}>
                  完成
                </button>
              </div>
            </section>
          </div>
        )}
        {channelConfigDialog === 'weixin' && (
          <div className="prompt-editor-backdrop">
            <section className="config-editor-dialog channel-config-dialog" aria-label="配置微信机器人">
              <div className="prompt-editor-header">
                <div>
                  <h3>{weixin?.label ?? '微信机器人'}</h3>
                  <span>{CHANNEL_STATUS_LABEL[weixin?.status ?? 'disconnected']}</span>
                </div>
                <button className="ghost-button" type="button" onClick={() => setChannelConfigDialog(null)}>
                  关闭
                </button>
              </div>

              <div className="config-editor-body">
                <div className="channel-card-title">
                  <span className={`channel-status ${weixin?.status ?? 'disconnected'}`}>{CHANNEL_STATUS_LABEL[weixin?.status ?? 'disconnected']}</span>
                  <p>{channelLoading ? '正在读取连接状态' : weixin?.detail || '尚未连接微信机器人。'}</p>
                </div>

                {weixin?.qrUrl && (
                  <div className="channel-qr">
                    <img src={weixin.qrUrl} alt="微信机器人登录二维码" />
                    <span>{weixin.qrPayload}</span>
                  </div>
                )}

                <div className="channel-actions">
                  <button className="primary-button" type="button" onClick={handleConnectWeixin} disabled={channelBusy || weixin?.status === 'connected'}>
                    {weixin?.status === 'connected' ? '已连接' : '连接'}
                  </button>
                  <button className="secondary-button" type="button" onClick={handleDisconnectWeixin} disabled={channelBusy || weixin?.status === 'disconnected'}>
                    断开
                  </button>
                  <button className="secondary-button" type="button" onClick={refreshChannels} disabled={channelBusy || channelLoading}>
                    刷新状态
                  </button>
                </div>

                <div className="field">
                  <span>微信默认接收人</span>
                  <select value={channelDefaultTargetValue} onChange={(event) => updateChannelDefaultTarget(event.target.value)}>
                    <option value="">董事长助理（默认）</option>
                    {channelTargetOptions.map((option) => (
                      <option key={option.value} value={option.value}>{option.label}</option>
                    ))}
                  </select>
                  <p className="field-hint">新的微信聊天没有绑定会话时，先发送给这里的员工；也可以在微信里使用 /switch 切换到其它会话。</p>
                </div>

                <div className="field">
                  <span>默认工作路径</span>
                  <div className="channel-workspace-input">
                    <input
                      name="channel_default_workspace"
                      value={channelDefaultWorkspacePath}
                      onChange={(event) => setChannelDefaultWorkspacePath(event.target.value)}
                      placeholder="/Users/xxx/projects"
                      autoComplete="off"
                    />
                    <button
                      className="secondary-button"
                      type="button"
                      onClick={async () => {
                        const path = await pickWorkspaceDirectory(channelDefaultWorkspacePath || undefined);
                        if (path) setChannelDefaultWorkspacePath(path);
                      }}
                    >
                      选择
                    </button>
                  </div>
                  <p className="field-hint">在微信中通过 /new 创建会话时的默认工作区目录。默认使用用户 Home 目录。</p>
                </div>
              </div>

              <div className="prompt-editor-actions">
                <span className={`settings-autosave-status ${autosaveVisualState}`} role="status" aria-live="polite">
                  {settingsAutosaveStateLabel(autosaveVisualState)}
                </span>
                <button className="primary-button" type="button" onClick={() => setChannelConfigDialog(null)} disabled={channelSaving}>
                  完成
                </button>
              </div>
            </section>
          </div>
        )}
        {activeTeamConfig && teamConfigDialog && (
          <div className="prompt-editor-backdrop">
            <section className={teamConfigDialog === 'details' ? 'config-editor-dialog team-details-dialog' : 'config-editor-dialog'} aria-label="配置团队模版">
              <div className="prompt-editor-header">
                <div>
                  <h3>{teamConfigDialog === 'details' ? '团队说明' : '团队岗位'}</h3>
                  <span>{activeTeamConfig.name}</span>
                </div>
                <button className="ghost-button" type="button" onClick={() => {
                  setTeamConfigDialog(null);
                  setTeamAddMemberDialogOpen(false);
                  setTeamAddMemberType('');
                }}>
                  关闭
                </button>
              </div>

              <div className={teamConfigDialog === 'details' ? 'config-editor-body team-details-dialog-body' : 'config-editor-body'}>
                {teamConfigDialog === 'details' && (
                  <>
                    <label className="field">
                      <span>描述</span>
                      <input value={activeTeamConfig.description} onChange={(event) => updateActiveTeam({ description: event.target.value })} />
                    </label>

                    <label className="field">
                      <span>协作协议</span>
                      <textarea
                        className="team-protocol-textarea"
                        value={activeTeamConfig.collaborationProtocol || ''}
                        onChange={(event) => updateActiveTeam({ collaborationProtocol: event.target.value })}
                       
                        placeholder="描述团队成员如何分工、何时招聘其他员工、如何同步结果。"
                      />
                    </label>
                  </>
                )}

                {teamConfigDialog === 'members' && (
                  <>
                    <div className="agent-toolbox-panel team-member-panel">
                      {activeTeamConfig.agentTypes.map((member) => {
                        const agent = agentSettings.items.find((item) => item.id === member.type);
                        return (
                          <div className="agent-toolbox-row agent-toolbox-row-member" key={member.type}>
                            <div>
                              <span>{agent?.name || member.type}</span>
                              <em>{member.type === activeTeamConfig.leaderAgentType ? '团队负责人' : member.type}</em>
                            </div>
                            <button className="secondary-button team-leader-button" type="button" onClick={() => setActiveTeamLeader(member.type)} disabled={member.type === activeTeamConfig.leaderAgentType}>
                              设置为负责人
                            </button>
                            <label className="field position-limit-field">
                              <span>数量上限</span>
                              <input type="number" min="0" step="1" value={member.maxCount || 0} onChange={(event) => {
                                const maxCount = Math.max(0, Number.parseInt(event.target.value, 10) || 0);
                                updateActiveTeam({ agentTypes: activeTeamConfig.agentTypes.map((m) => m.type === member.type ? { ...m, maxCount } : m) });
                              }} />
                            </label>
                            <label className="field position-limit-field">
                              <span>初始数量</span>
                              <input type="number" min="1" step="1" value={member.initialCount || 1} onChange={(event) => {
                                const initialCount = Math.max(1, Number.parseInt(event.target.value, 10) || 1);
                                updateActiveTeam({ agentTypes: activeTeamConfig.agentTypes.map((m) => m.type === member.type ? { ...m, initialCount } : m) });
                              }} />
                            </label>
                            <button className="secondary-button" type="button" onClick={() => removeAgentFromActiveTeam(member.type)} disabled={activeTeamConfig.agentTypes.length <= 1}>
                              移除
                            </button>
                          </div>
                        );
                      })}
                    </div>

                    {availableTeamAgents.length > 0 && (
                      <div className="team-add-member-actions">
                        <button className="secondary-button" type="button" onClick={() => {
                          setTeamAddMemberType(availableTeamAgents[0]?.id || '');
                          setTeamAddMemberDialogOpen(true);
                        }}>
                          添加岗位
                        </button>
                      </div>
                    )}
                  </>
                )}
              </div>

              <div className="prompt-editor-actions">
                <button className="primary-button" type="button" onClick={() => {
                  setTeamConfigDialog(null);
                  setTeamAddMemberDialogOpen(false);
                  setTeamAddMemberType('');
                }}>
                  完成
                </button>
              </div>

              {teamConfigDialog === 'members' && teamAddMemberDialogOpen && (
                <div className="team-add-member-dialog-backdrop">
                  <section className="config-editor-dialog team-add-member-dialog" aria-label="添加团队岗位">
                    <div className="prompt-editor-header">
                      <div>
                        <h3>添加岗位</h3>
                        <span>{activeTeamConfig.name}</span>
                      </div>
                      <button className="ghost-button" type="button" onClick={() => {
                        setTeamAddMemberDialogOpen(false);
                        setTeamAddMemberType('');
                      }}>
                        关闭
                      </button>
                    </div>
                    <div className="config-editor-body team-add-member-dialog-body">
                      <label className="field">
                        <span>岗位</span>
                        <select value={teamAddMemberType} onChange={(event) => setTeamAddMemberType(event.target.value)}>
                          {availableTeamAgents.map((agent) => (
                            <option key={agent.id} value={agent.id}>{agent.name}</option>
                          ))}
                        </select>
                      </label>
                    </div>
                    <div className="prompt-editor-actions">
                      <button className="secondary-button" type="button" onClick={() => {
                        setTeamAddMemberDialogOpen(false);
                        setTeamAddMemberType('');
                      }}>
                        取消
                      </button>
                      <button className="primary-button" type="button" onClick={() => {
                        if (!teamAddMemberType) {
                          return;
                        }
                        addAgentToActiveTeam(teamAddMemberType);
                        setTeamAddMemberDialogOpen(false);
                        setTeamAddMemberType('');
                      }}>
                        添加
                      </button>
                    </div>
                  </section>
                </div>
              )}
            </section>
          </div>
        )}
        {activeAgentConfig && agentPromptOpen && (
          <div className="prompt-editor-backdrop">
            <section className="prompt-editor-dialog" aria-label="配置岗位要求">
              <div className="prompt-editor-header">
                <div>
                  <h3>岗位要求</h3>
                  <span>{activeAgentConfig.name} · {activeAgentConfig.id}</span>
                </div>
                <button className="ghost-button" type="button" onClick={() => setAgentPromptOpen(false)}>
                  关闭
                </button>
              </div>
              <textarea className="agent-prompt-editor-textarea" value={activeAgentConfig.systemPrompt} onChange={(event) => updateActiveAgent({ systemPrompt: event.target.value })} />
              <div className="prompt-editor-actions">
                <button className="primary-button" type="button" onClick={() => setAgentPromptOpen(false)}>
                  完成
                </button>
              </div>
            </section>
          </div>
        )}
        {activeAgentConfig && agentToolboxDialog && (
          <div className="prompt-editor-backdrop">
            <section className="toolbox-editor-dialog" aria-label="配置工具箱">
              <div className="prompt-editor-header">
                <div>
                  <h3>配置 {agentToolboxDialog === 'mcpServers' ? 'MCP' : agentToolboxDialog === 'tools' ? 'Tools' : 'Skills'}</h3>
                  <span>{activeAgentConfig.name}</span>
                </div>
                <button className="ghost-button" type="button" onClick={() => setAgentToolboxDialog(null)}>
                  关闭
                </button>
              </div>
              <div className={agentToolboxDialog === 'tools' ? 'toolbox-dialog-list toolbox-tool-groups' : 'agent-check-list agent-check-list-wide toolbox-dialog-list'}>
                {agentToolboxDialog === 'tools' && renderPositionToolGroups(true)}
                {agentToolboxDialog === 'tools' && renderPositionToolGroups(false)}
                {agentToolboxDialog === 'skills' && skillOptions.map((skill) => (
                  <label key={skill.name}><input type="checkbox" checked={capabilityEnabled(activeAgentConfig.toolbox.skills, skill.name)} onChange={(event) => updateActiveAgentToolbox('skills', skill.name, event.target.checked)} />{skill.name}</label>
                ))}
                {agentToolboxDialog === 'mcpServers' && mcpServers.map((server) => (
                  <label key={server.name}><input type="checkbox" checked={!(activeAgentConfig.toolbox.disabledMcpServers || []).includes(server.name)} onChange={(event) => updateActiveAgentToolbox('mcpServers', server.name, event.target.checked)} />{server.name}</label>
                ))}
                {agentToolboxDialog === 'mcpServers' && mcpServers.length === 0 && (
                  <span className="agent-check-empty">暂无已配置 MCP 服务器</span>
                )}
              </div>
              <div className="prompt-editor-actions">
                <button className="primary-button" type="button" onClick={() => setAgentToolboxDialog(null)}>
                  完成
                </button>
              </div>
            </section>
          </div>
        )}
        {openAICodexError && (
          <div className="prompt-editor-backdrop openai-codex-error-backdrop">
            <section className="config-editor-dialog openai-codex-error-dialog" role="dialog" aria-modal="true" aria-labelledby="openai-codex-error-title">
              <div className="prompt-editor-header">
                <div>
                  <h3 id="openai-codex-error-title">Codex 暂时无法使用</h3>
                </div>
                <button className="ghost-button" type="button" onClick={() => setOpenAICodexError('')}>关闭</button>
              </div>
              <div className="config-editor-body">
                <p>{openAICodexError}</p>
              </div>
              <div className="prompt-editor-actions">
                <button className="primary-button" type="button" onClick={() => setOpenAICodexError('')}>知道了</button>
              </div>
            </section>
          </div>
        )}
      </form>
    </div>
  );
}
