import { FormEvent, useEffect, useRef, useState } from 'react';
import { connectWeixin, deleteModelProvider, disconnectWeixin, fetchModelOptions, listChannels, listSkills, listToolOptions, loadAgentSettings, loadChannelSettings, loadMcpSettings, loadModelSettings, loadProxySettings, loadTeamSettings, pickWorkspaceDirectory, pollWeixinLogin, saveAgentSettings, saveChannelSettings, saveMcpSettings, saveModelSettings, saveProxySettings, saveTeamSettings } from '../api/client';
import type { AgentConfig, AgentSettings, ChannelConnection, McpServerSettings, ModelOption, ModelSettings, ProviderSettings, ProxySettings, SkillOption, TeamConfig, TeamSettings, ToolOption, UserIdentityConfig } from '../types/events';

const DEFAULT_MAX_OUTPUT_TOKENS = 16384;
const DEFAULT_USER_IDENTITY: UserIdentityConfig = { name: '', role: '', description: '', appearance: 'style-01' };

export type SettingsTab = 'appearance' | 'model' | 'agents' | 'teams' | 'channels' | 'mcp' | 'proxy';
type AgentToolboxTab = 'tools' | 'skills' | 'mcpServers';
type DeleteConfirmation = { kind: 'agent' | 'team'; id: string; name: string };

const CHANNEL_STATUS_LABEL: Record<ChannelConnection['status'], string> = {
  disconnected: '未连接',
  pending: '待确认',
  connected: '已连接',
  error: '异常',
};

const AGENT_REASONING_OPTIONS = [
  { value: '', label: '默认' },
  { value: 'low', label: '低' },
  { value: 'medium', label: '中' },
  { value: 'high', label: '高' },
];

const OFFICE_APPEARANCE_OPTIONS = [
  { value: 'style-01', label: '形象 1', src: '/assets/office-sprites/character-style-01-walking.png' },
  { value: 'style-02', label: '形象 2', src: '/assets/office-sprites/character-style-02-walking.png' },
  { value: 'style-03', label: '形象 3', src: '/assets/office-sprites/character-style-03-walking.png' },
  { value: 'style-04', label: '形象 4', src: '/assets/office-sprites/character-style-04-walking.png' },
  { value: 'style-05', label: '形象 5', src: '/assets/office-sprites/character-style-05-walking.png' },
  { value: 'style-06', label: '形象 6', src: '/assets/office-sprites/character-style-06-walking.png' },
  { value: 'style-07', label: '形象 7', src: '/assets/office-sprites/character-style-07-walking.png' },
  { value: 'style-08', label: '形象 8', src: '/assets/office-sprites/character-style-08-walking.png' },
] as const;

function normalizeOfficeAppearance(value: string | undefined, index = 0) {
  const candidate = value?.trim() || '';
  if (OFFICE_APPEARANCE_OPTIONS.some((option) => option.value === candidate)) {
    return candidate;
  }
  return OFFICE_APPEARANCE_OPTIONS[index % OFFICE_APPEARANCE_OPTIONS.length].value;
}

function slugifyAgentId(value: string) {
  return value.trim().toLowerCase().replace(/[^a-z0-9_-]+/g, '-').replace(/^-+|-+$/g, '') || 'agent';
}

function slugifyTeamId(value: string) {
  return value.trim().toLowerCase().replace(/[^a-z0-9_-]+/g, '-').replace(/^-+|-+$/g, '') || 'team';
}

function normalizeAgentSettings(settings: AgentSettings): AgentSettings {
  return {
    ...settings,
    items: (settings.items || []).map((agent, index) => ({
      ...agent,
      appearance: normalizeOfficeAppearance(agent.appearance, index),
    })),
  };
}

function withDefaultAgentPromptSource(settings: AgentSettings): AgentSettings {
  return {
    ...settings,
    items: settings.items.map((agent) => ({
      ...agent,
      promptSources: [{ path: 'AGENTS.md', enabled: true }],
    })),
  };
}

function normalizeTeamSettings(settings: TeamSettings): TeamSettings {
  return {
    ...settings,
    items: (settings.items || []).map((team) => ({
      ...team,
      userIdentity: { ...DEFAULT_USER_IDENTITY, ...(team.userIdentity || {}) },
      agentTypes: normalizeTeamAgentTypes(team),
    })),
  };
}

function normalizeTeamAgentTypes(team: TeamConfig) {
  return (team.agentTypes || []).map((member) => ({
    ...member,
    unique: isBuiltInMainTeamMember(team, member.type) ? true : member.unique,
  }));
}

function isBuiltInMainTeamMember(team: TeamConfig, agentType: string) {
  return agentType === 'main' && (team.builtInKey === 'dev' || team.id === 'dev');
}

function formString(formData: FormData, key: string, fallback: string) {
  const value = formData.get(key);
  return typeof value === 'string' ? value : fallback;
}

function mergeActiveTeamIdentityFromForm(settings: TeamSettings, activeTeamID: string, form: HTMLFormElement): TeamSettings {
  const formData = new FormData(form);
  return {
    ...settings,
    items: settings.items.map((team) => {
      if (team.id !== activeTeamID) {
        return team;
      }
      const currentIdentity = { ...DEFAULT_USER_IDENTITY, ...team.userIdentity };
      return {
        ...team,
        userIdentity: {
          ...currentIdentity,
          name: formString(formData, 'teamUserIdentityName', currentIdentity.name),
          role: formString(formData, 'teamUserIdentityRole', currentIdentity.role),
          description: formString(formData, 'teamUserIdentityDescription', currentIdentity.description),
        },
      };
    }),
  };
}

function splitModelName(value: string) {
  const [providerName = '', modelName = ''] = value.split('/', 2);
  return { providerName, modelName };
}

function qualifyModelName(providerName: string, modelName: string) {
  const cleanedProviderName = providerName.trim();
  const cleanedModelName = modelName.trim();
  if (!cleanedProviderName || !cleanedModelName) {
    return '';
  }
  return cleanedModelName.includes('/') ? cleanedModelName : `${cleanedProviderName}/${cleanedModelName}`;
}

function defaultModelForProvider(provider?: ProviderSettings) {
  if (!provider) {
    return '';
  }
  return qualifyModelName(provider.name, provider.models?.[0] || '');
}

type Props = {
  chatFontSize: number;
  onChatFontSizeChange: (size: number) => void;
  onClose: () => void;
  initialTab: SettingsTab;
  onSaved: (settings: ModelSettings) => void;
  onAgentsSaved: (settings: AgentSettings) => void;
  onTeamsSaved: (settings: TeamSettings) => void;
};

export function SettingsPanel({ chatFontSize, onChatFontSizeChange, onClose, initialTab, onSaved, onAgentsSaved, onTeamsSaved }: Props) {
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
  const [temperature, setTemperature] = useState(0.7);
  const [maxOutputTokens, setMaxOutputTokens] = useState(DEFAULT_MAX_OUTPUT_TOKENS);
  const [models, setModels] = useState<ModelOption[]>([]);
  const [modelMenuOpen, setModelMenuOpen] = useState(false);
  const [apiKeyConfigured, setApiKeyConfigured] = useState(false);
  const [showApiKey, setShowApiKey] = useState(false);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [deletingProvider, setDeletingProvider] = useState('');
  const [proxyHttp, setProxyHttp] = useState('');
  const [proxyHttps, setProxyHttps] = useState('');
  const [proxyNoProxy, setProxyNoProxy] = useState('');
  const [proxySaving, setProxySaving] = useState(false);
  const [mcpServers, setMcpServers] = useState<McpServerSettings[]>([]);
  const [mcpServerName, setMcpServerName] = useState('');
  const [mcpSaving, setMcpSaving] = useState(false);
  const [agentSettings, setAgentSettings] = useState<AgentSettings>({ items: [] });
  const [activeAgentId, setActiveAgentId] = useState('main');
  const [agentSaving, setAgentSaving] = useState(false);
  const [agentConfigDialog, setAgentConfigDialog] = useState<'basic' | 'appearance' | 'model' | null>(null);
  const [agentToolboxDialog, setAgentToolboxDialog] = useState<AgentToolboxTab | null>(null);
  const [agentPromptOpen, setAgentPromptOpen] = useState(false);
  const [teamSettings, setTeamSettings] = useState<TeamSettings>({ defaultTeamId: 'dev', items: [] });
  const [activeTeamId, setActiveTeamId] = useState('dev');
  const [teamSaving, setTeamSaving] = useState(false);
  const [teamConfigDialog, setTeamConfigDialog] = useState<'identity' | 'details' | 'members' | null>(null);
  const [toolOptions, setToolOptions] = useState<ToolOption[]>([]);
  const [skillOptions, setSkillOptions] = useState<SkillOption[]>([]);
  const [channels, setChannels] = useState<ChannelConnection[]>([]);
  const [channelLoading, setChannelLoading] = useState(false);
  const [channelBusy, setChannelBusy] = useState(false);
  const [channelDefaultWorkspacePath, setChannelDefaultWorkspacePath] = useState('');
  const [channelSaving, setChannelSaving] = useState(false);
  const [channelConfigDialog, setChannelConfigDialog] = useState<'weixin' | null>(null);
  const [deleteConfirmation, setDeleteConfirmation] = useState<DeleteConfirmation | null>(null);
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');
  const savedAgentRef = useRef('');
  const savedTeamRef = useRef('');
  const agentDirty = savedAgentRef.current !== '' && savedAgentRef.current !== JSON.stringify(agentSettings);
  const teamDirty = savedTeamRef.current !== '' && savedTeamRef.current !== JSON.stringify(teamSettings);
  const modelPickerRef = useRef<HTMLDivElement | null>(null);

  function selectProvider(provider: ProviderSettings, selectedModel = '') {
    setProviderName(provider.name);
    setSelectedProviderName(provider.name);
    setBaseUrl(provider.baseUrl);
    setApiKey(provider.apiKey || '');
    setShowApiKey(true);
    setApiKeyConfigured(provider.apiKeyConfigured);
    setModel(provider.enabled ? selectedModel : '');
    setProviderModels(provider.models || []);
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
    return {
      name: providerName.trim(),
      baseUrl,
      apiKey,
      models: providerModelsForSave(),
      apiKeyConfigured: apiKeyConfigured || Boolean(apiKey.trim()),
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
      return explicitModel.includes('/') ? splitModelName(explicitModel).modelName : explicitModel;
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
    const parsed = splitModelName(currentModel);
    const modelName = parsed.providerName
      ? (parsed.providerName === currentProviderName ? parsed.modelName : '')
      : currentModel;
    if (!modelName || providerModels.includes(modelName)) {
      return providerModels;
    }
    return [...providerModels, modelName];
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

  useEffect(() => {
    if (!open) {
      return;
    }
    setError('');
    setMessage('');
    setProxyHttp('');
    setProxyHttps('');
    setProxyNoProxy('');
    loadModelSettings()
      .then((settings) => {
        const nextProviders = settings.providers.length > 0
          ? settings.providers
          : [{ name: settings.providerName || 'custom', baseUrl: settings.baseUrl, apiKey: settings.apiKey || '', models: settings.model ? [settings.model] : [], apiKeyConfigured: settings.apiKeyConfigured, enabled: true }];
        setProviders(nextProviders);
        setPersistedProviderNames(nextProviders.map((provider) => provider.name));
        setTemperature(settings.temperature);
        setMaxOutputTokens(settings.maxOutputTokens);
        setDefaultProviderName(splitModelName(settings.defaultModel).providerName || settings.providerName || nextProviders[0]?.name || '');
        setDefaultModel(settings.defaultModel);
        setDefaultReasoningEffort(settings.defaultReasoningEffort || '');
        const active = nextProviders.find((item) => item.enabled) ?? nextProviders[0];
        selectProvider(active, settings.model);
      })
      .catch((caught) => setError(String(caught)));
    loadProxySettings()
      .then((proxy) => {
        setProxyHttp(proxy.http);
        setProxyHttps(proxy.https);
        setProxyNoProxy(proxy.noProxy.join(', '));
      })
      .catch(() => {});
    loadMcpSettings()
      .then((settings) => {
        setMcpServers(settings.servers);
        setMcpServerName(settings.servers[0]?.name ?? '');
      })
      .catch(() => {});
    loadAgentSettings()
      .then((settings) => {
        const normalized = normalizeAgentSettings(settings);
        setAgentSettings(normalized);
        savedAgentRef.current = JSON.stringify(normalized);
        setActiveAgentId(normalized.items[0]?.id || 'main');
      })
      .catch((caught) => setError(String(caught)));
    loadTeamSettings()
      .then((settings) => {
        const normalized = normalizeTeamSettings(settings);
        setTeamSettings(normalized);
        savedTeamRef.current = JSON.stringify(normalized);
        setActiveTeamId(normalized.defaultTeamId || normalized.items[0]?.id || 'dev');
      })
      .catch((caught) => setError(String(caught)));
    listToolOptions().then(setToolOptions).catch(() => {});
    listSkills().then(setSkillOptions).catch(() => {});
    refreshChannels();
    loadChannelSettings()
      .then((settings) => setChannelDefaultWorkspacePath(settings.defaultWorkspacePath || ''))
      .catch(() => {});
  }, [open]);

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

  async function fetchModels() {
    setLoading(true);
    setError('');
    setMessage('');
    try {
      const next = await fetchModelOptions(providerName, baseUrl, apiKey);
      setModels(next);
      setModelMenuOpen(next.length > 0);
      if (next.length > 0 && !next.some((item) => item.id === model)) {
        setModel(next[0].id);
      }
      setMessage(`已拉取 ${next.length} 个模型`);
    } catch (caught) {
      setError(String(caught));
    } finally {
      setLoading(false);
    }
  }

  async function submit(event: FormEvent) {
    event.preventDefault();
    setSaving(true);
    setError('');
    setMessage('');
    try {
      const formData = new FormData(event.currentTarget as HTMLFormElement);
      const submittedDefaultProviderName = String(formData.get('default_provider') || defaultProviderName).trim();
      const submittedDefaultModel = String(formData.get('default_model') || defaultModel).trim();
      const savedProviderName = providerName.trim();
      const nextProviderDrafts = mergedProviderDrafts(submittedDefaultProviderName);
      const nextDefaultModel = normalizedDefaultModel(nextProviderDrafts, submittedDefaultProviderName, submittedDefaultModel);
      const nextModel = modelForSave(nextProviderDrafts, nextDefaultModel);
      const nextProviderModels = nextProviderDrafts.find((provider) => provider.name === savedProviderName)?.models || providerModels;
      const settings = await saveModelSettings(providerName, selectedProviderName, baseUrl, apiKey, nextModel, nextDefaultModel, defaultReasoningEffort, nextProviderModels, nextProviderDrafts, temperature, maxOutputTokens);
      const nextProviders = settings.providers.length > 0
        ? settings.providers
        : [{ name: settings.providerName || 'custom', baseUrl: settings.baseUrl, apiKey: settings.apiKey || '', models: settings.model ? [settings.model] : [], apiKeyConfigured: settings.apiKeyConfigured, enabled: true }];
      const savedProvider = nextProviders.find((provider) => provider.name === savedProviderName) ?? nextProviders.find((provider) => provider.enabled) ?? nextProviders[0];
      setProviders(nextProviders);
      setPersistedProviderNames(nextProviders.map((provider) => provider.name));
      setProviderName(savedProvider.name);
      setBaseUrl(savedProvider.baseUrl);
      setModel(savedProvider.enabled ? settings.model : '');
      setProviderModels(savedProvider.models || []);
      setTemperature(settings.temperature);
      setMaxOutputTokens(settings.maxOutputTokens);
      setDefaultProviderName(splitModelName(settings.defaultModel).providerName || settings.providerName || nextProviders[0]?.name || '');
      setDefaultModel(settings.defaultModel);
      setDefaultReasoningEffort(settings.defaultReasoningEffort || '');
      setApiKey('');
      setShowApiKey(false);
      setApiKeyConfigured(savedProvider.apiKeyConfigured);
      setSelectedProviderName(savedProvider.name);
      onSaved(settings);
      setMessage(settings.defaultModel ? `已保存默认模型：${settings.defaultModel}` : `已保存 Provider：${savedProvider.name}`);
    } catch (caught) {
      setError(String(caught));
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
        : [{ name: settings.providerName || 'custom', baseUrl: settings.baseUrl, apiKey: settings.apiKey || '', models: settings.model ? [settings.model] : [], apiKeyConfigured: settings.apiKeyConfigured, enabled: true }];
      setProviders(nextProviders);
      setPersistedProviderNames(nextProviders.map((provider) => provider.name));
      setTemperature(settings.temperature);
      setMaxOutputTokens(settings.maxOutputTokens);
      setDefaultProviderName(splitModelName(settings.defaultModel).providerName || settings.providerName || nextProviders[0]?.name || '');
      setDefaultModel(settings.defaultModel);
      setDefaultReasoningEffort(settings.defaultReasoningEffort || '');
      const active = nextProviders.find((item) => item.enabled) ?? nextProviders[0];
      selectProvider(active, settings.model);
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
    const next = { name, baseUrl: '', apiKey: '', models: [], apiKeyConfigured: false, enabled: false };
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
    setProviderModels(nextModels);
    updateSelectedProviderDraft({ models: nextModels });
    if (providerName === defaultProviderName && !defaultModel) {
      setDefaultModel(`${providerName}/${nextModel}`);
    }
    setModel('');
  }

  function removeProviderModel(name: string) {
    const nextModels = providerModels.filter((item) => item !== name);
    setProviderModels(nextModels);
    updateSelectedProviderDraft({ models: nextModels });
    if (defaultModel === `${providerName}/${name}`) {
      setDefaultModel(nextModels[0] ? `${providerName}/${nextModels[0]}` : '');
    }
  }

  async function submitProxy(event: FormEvent) {
    event.preventDefault();
    setProxySaving(true);
    setError('');
    setMessage('');
    try {
      const noProxy = proxyNoProxy.split(',').map((item) => item.trim()).filter(Boolean);
      const settings = await saveProxySettings(proxyHttp, proxyHttps, noProxy);
      setProxyHttp(settings.http);
      setProxyHttps(settings.https);
      setProxyNoProxy(settings.noProxy.join(', '));
      setMessage('代理设置已保存');
    } catch (caught) {
      setError(String(caught));
    } finally {
      setProxySaving(false);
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

  async function submitMcp(event: FormEvent) {
    event.preventDefault();
    setMcpSaving(true);
    setError('');
    setMessage('');
    try {
      const settings = await saveMcpSettings(mcpServers);
      setMcpServers(settings.servers);
      setMcpServerName(settings.servers[0]?.name ?? '');
      setMessage('MCP 服务器设置已保存');
    } catch (caught) {
      setError(String(caught));
    } finally {
      setMcpSaving(false);
    }
  }

  function activeAgent() {
    return agentSettings.items.find((agent) => agent.id === activeAgentId) ?? agentSettings.items[0];
  }

  function updateUserIdentity(patch: Partial<UserIdentityConfig>) {
    const active = activeTeam();
    if (!active) {
      return;
    }
    const previousID = active.id;
    setTeamSettings((current) => ({
      ...current,
      items: current.items.map((team) => (
        team.id === previousID
          ? { ...team, userIdentity: { ...DEFAULT_USER_IDENTITY, ...team.userIdentity, ...patch } }
          : team
      )),
    }));
  }

  function updateActiveAgent(patch: Partial<AgentConfig>) {
    const active = activeAgent();
    if (!active || active.builtIn) {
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

  function nextAgentId(base: string) {
    const root = slugifyAgentId(base);
    const used = new Set(agentSettings.items.map((agent) => agent.id));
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

  function createAgent() {
    const id = nextAgentId('agent');
    const next: AgentConfig = {
      id,
      name: 'New Agent',
      description: '',
      builtIn: false,
      enabled: true,
      systemPrompt: '',
      promptSources: [{ path: 'AGENTS.md', enabled: true }],
      toolbox: {
        tools: ['list_agent_types', 'list_agent_invited', 'send_message_to_agent', 'read_agent_message'],
        skills: [],
        mcpServers: [],
      },
      modelName: '',
      reasoningEffort: '',
      appearance: normalizeOfficeAppearance(undefined, agentSettings.items.length),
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
      if (!agent || agent.builtIn) {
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

  function updateActiveAgentToolbox(key: keyof AgentConfig['toolbox'], value: string, enabled: boolean) {
    const active = activeAgent();
    if (!active) {
      return;
    }
    const all = key === 'tools' ? toolOptions.map((item) => item.name) : key === 'skills' ? skillOptions.map((item) => item.name) : mcpServers.map((item) => item.name);
    const current = (active.toolbox[key] || []).includes('*') ? all : active.toolbox[key] || [];
    const next = enabled ? [...new Set([...current, value])] : current.filter((item) => item !== value);
    updateActiveAgent({ toolbox: { ...active.toolbox, [key]: next } });
  }

  async function submitAgents(event: FormEvent) {
    event.preventDefault();
    setAgentSaving(true);
    setError('');
    setMessage('');
    try {
      const settings = normalizeAgentSettings(await saveAgentSettings(withDefaultAgentPromptSource(agentSettings)));
      setAgentSettings(settings);
      savedAgentRef.current = JSON.stringify(settings);
      const nextActive = settings.items.some((agent) => agent.id === activeAgentId) ? activeAgentId : settings.items[0]?.id || 'main';
      setActiveAgentId(nextActive);
      onAgentsSaved(settings);
      setMessage('员工模版设置已保存');
    } catch (caught) {
      setError(String(caught));
    } finally {
      setAgentSaving(false);
    }
  }

  function activeTeam() {
    return teamSettings.items.find((team) => team.id === activeTeamId) ?? teamSettings.items[0];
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
    if (!active || active.builtIn) {
      return;
    }
    const previousID = active.id;
    setTeamSettings((current) => ({
      ...current,
      defaultTeamId: patch.id !== undefined && current.defaultTeamId === previousID ? patch.id : current.defaultTeamId,
      items: current.items.map((team) => team.id === previousID ? { ...team, ...patch } : team),
    }));
    if (patch.id !== undefined) {
      setActiveTeamId(patch.id);
    }
  }

  function createTeam() {
    const firstAgent = agentSettings.items.find((agent) => agent.enabled)?.id || agentSettings.items[0]?.id || 'main';
    const id = nextTeamId('team');
    const next: TeamConfig = {
      id,
      name: 'New Team',
      description: '',
      collaborationProtocol: '',
      builtIn: false,
      enabled: true,
      userIdentity: { ...DEFAULT_USER_IDENTITY },
      defaultAgentType: firstAgent,
      agentTypes: [{ type: firstAgent }],
    };
    setTeamSettings((current) => ({ ...current, items: [...current.items, next] }));
    setActiveTeamId(id);
    setTeamConfigDialog(null);
  }

  function removeTeam(id: string) {
    setTeamSettings((current) => {
      const team = current.items.find((item) => item.id === id);
      if (!team || team.builtIn) {
        return current;
      }
      const next = current.items.filter((item) => item.id !== id);
      if (next.length === 0) {
        return current;
      }
      if (activeTeamId === id) {
        setActiveTeamId(next[0].id);
      }
      const defaultTeamId = current.defaultTeamId === id ? next[0].id : current.defaultTeamId;
      return { ...current, defaultTeamId, items: next };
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
      defaultTeamId: active.id,
      items: current.items.map((team) => team.id === active.id ? { ...team, enabled: true } : team),
    }));
  }

  function addAgentToActiveTeam(agentType: string) {
    const active = activeTeam();
    if (!active || active.builtIn || active.agentTypes.some((agent) => agent.type === agentType)) {
      return;
    }
    updateActiveTeam({ agentTypes: [...active.agentTypes, { type: agentType }] });
  }

  function removeAgentFromActiveTeam(agentType: string) {
    const active = activeTeam();
    if (!active || active.builtIn || active.agentTypes.length <= 1) {
      return;
    }
    const nextAgents = active.agentTypes.filter((agent) => agent.type !== agentType);
    const nextDefault = active.defaultAgentType === agentType ? nextAgents[0]?.type || '' : active.defaultAgentType;
    updateActiveTeam({ agentTypes: nextAgents, defaultAgentType: nextDefault });
  }

  async function submitTeams(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setTeamSaving(true);
    setError('');
    setMessage('');
    try {
      const active = activeTeam();
      const payload = active ? mergeActiveTeamIdentityFromForm(teamSettings, active.id, event.currentTarget) : teamSettings;
      const settings = normalizeTeamSettings(await saveTeamSettings(payload));
      setTeamSettings(settings);
      savedTeamRef.current = JSON.stringify(settings);
      setActiveTeamId(settings.items.some((team) => team.id === activeTeamId) ? activeTeamId : settings.defaultTeamId || settings.items[0]?.id || 'dev');
      onTeamsSaved(settings);
      setMessage('团队模版设置已保存');
    } catch (caught) {
      setError(String(caught));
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

  async function submitChannel(event: FormEvent) {
    event.preventDefault();
    setChannelSaving(true);
    setError('');
    setMessage('');
    try {
      const settings = await saveChannelSettings({ defaultWorkspacePath: channelDefaultWorkspacePath });
      setChannelDefaultWorkspacePath(settings.defaultWorkspacePath || '');
      setMessage('渠道设置已保存');
    } catch (caught) {
      setError(String(caught));
    } finally {
      setChannelSaving(false);
    }
  }

  function submitSettingsForm(event: FormEvent<HTMLFormElement>) {
    if (tab === 'channels') {
      submitChannel(event);
      return;
    }
    if (tab === 'proxy') {
      submitProxy(event);
      return;
    }
    if (tab === 'mcp') {
      submitMcp(event);
      return;
    }
    if (tab === 'agents') {
      submitAgents(event);
      return;
    }
    if (tab === 'teams') {
      submitTeams(event);
      return;
    }
    if (tab === 'model') {
      submit(event);
      return;
    }
    event.preventDefault();
  }

  const activeMcp = activeMcpServer();
  const activeAgentConfig = activeAgent();
  const activeTeamConfig = activeTeam();
  const enabledAgents = agentSettings.items.filter((agent) => agent.enabled);
  const availableTeamAgents = enabledAgents.filter((agent) => !activeTeamConfig?.agentTypes.some((member) => member.type === agent.id));
  const weixin = channels.find((channel) => channel.id === 'weixin');
  const activeTeamIdentity = { ...DEFAULT_USER_IDENTITY, ...(activeTeamConfig?.userIdentity || {}) };
  const activeTeamAppearance = OFFICE_APPEARANCE_OPTIONS.find((option) => option.value === activeTeamIdentity.appearance) ?? OFFICE_APPEARANCE_OPTIONS[0];
  const activeTeamEntranceAgent = activeTeamConfig ? agentSettings.items.find((agent) => agent.id === activeTeamConfig.defaultAgentType) : undefined;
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
      options.add(name.includes('/') ? name : `${provider.name}/${name}`);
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
        options.add(name.includes('/') ? name : `${provider.name}/${name}`);
      }
    }
    if (activeAgentConfig?.modelName) {
      options.add(activeAgentConfig.modelName);
    }
    return [...options];
  })();
  const toolboxRows: Array<{ key: AgentToolboxTab; label: string; total: number; selected: number }> = activeAgentConfig ? [
    { key: 'tools', label: 'Tools', total: toolOptions.length, selected: enabledCapabilityCount(activeAgentConfig.toolbox.tools, toolOptions.length) },
    { key: 'skills', label: 'Skills', total: skillOptions.length, selected: enabledCapabilityCount(activeAgentConfig.toolbox.skills, skillOptions.length) },
    { key: 'mcpServers', label: 'MCP', total: mcpServers.length, selected: enabledCapabilityCount(activeAgentConfig.toolbox.mcpServers, mcpServers.length) },
  ] : [];
  const activeAgentReasoningLabel = AGENT_REASONING_OPTIONS.find((option) => option.value === activeAgentConfig?.reasoningEffort)?.label || '默认';
  const activeAgentModelSummary = activeAgentConfig?.modelName || '使用全局默认模型';
  const activeAgentPromptSummary = activeAgentConfig?.systemPrompt?.trim() || '未配置工作指导';
  const activeAgentAppearance = OFFICE_APPEARANCE_OPTIONS.find((option) => option.value === activeAgentConfig?.appearance) ?? OFFICE_APPEARANCE_OPTIONS[0];

  useEffect(() => {
    setTab(initialTab);
  }, [initialTab]);

  function capabilityEnabled(values: string[] | undefined, name: string) {
    const enabled = values || [];
    return enabled.includes('*') || enabled.includes(name);
  }

  function enabledCapabilityCount(values: string[] | undefined, total: number) {
    if ((values || []).includes('*')) {
      return total;
    }
    return values?.length || 0;
  }

  function headerSaveControl() {
    switch (tab) {
      case 'model':
        return (
          <button className="primary-button" type="submit" disabled={saving || !providerName.trim() || !baseUrl.trim()}>
            {saving ? '保存中...' : '保存模型配置'}
          </button>
        );
      case 'agents':
        return (
          <button className={'primary-button' + (agentDirty ? ' dirty' : '')} type="submit" disabled={agentSaving}>
            {agentSaving ? '保存中...' : '保存员工模版'}
          </button>
        );
      case 'teams':
        return (
          <button className={'primary-button' + (teamDirty ? ' dirty' : '')} type="submit" disabled={teamSaving}>
            {teamSaving ? '保存中...' : '保存团队模版'}
          </button>
        );
      case 'channels':
        return (
          <button className="primary-button" type="submit" disabled={channelSaving}>
            {channelSaving ? '保存中...' : '保存渠道设置'}
          </button>
        );
      case 'proxy':
        return (
          <button className="primary-button" type="submit" disabled={proxySaving}>
            {proxySaving ? '保存中...' : '保存代理设置'}
          </button>
        );
      case 'mcp':
        return (
          <button className="primary-button" type="submit" disabled={mcpSaving}>
            {mcpSaving ? '保存中...' : '保存 MCP 设置'}
          </button>
        );
      default:
        return null;
    }
  }

  return (
    <div className="settings-page">
      <form className="settings-panel" onSubmit={submitSettingsForm}>
        <div className="settings-header">
          <div className="settings-header-left">
            <button className="back-to-app-button" type="button" onClick={onClose}>
              <svg viewBox="0 0 20 20" width="16" height="16" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round"><path d="M13 4l-6 6 6 6" /></svg>
              回到应用
            </button>
            <h2>设置</h2>
          </div>
          {headerSaveControl()}
        </div>

        <div className="settings-body">
          <nav className="settings-nav">
            <button
              className={`settings-nav-item${tab === 'appearance' ? ' active' : ''}`}
              type="button"
              onClick={() => { setTab('appearance'); setError(''); setMessage(''); }}
            >
              <svg className="nav-icon" viewBox="0 0 24 24" width="18" height="18"><circle cx="12" cy="12" r="5" strokeLinecap="round" strokeLinejoin="round" strokeWidth="1.8" fill="none" stroke="currentColor"/><path d="M12 1v2M12 21v2M4.22 4.22l1.42 1.42M18.36 18.36l1.42 1.42M1 12h2M21 12h2M4.22 19.78l1.42-1.42M18.36 5.64l1.42-1.42" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round"/></svg>
              <span>外观</span>
            </button>
            <button
              className={`settings-nav-item${tab === 'model' ? ' active' : ''}`}
              type="button"
              onClick={() => { setTab('model'); setError(''); setMessage(''); }}
            >
              <svg className="nav-icon" viewBox="0 0 24 24" width="18" height="18"><path d="M12 2L2 7l10 5 10-5-10-5zM2 17l10 5 10-5M2 12l10 5 10-5" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"/></svg>
              <span>模型配置</span>
            </button>
            <button
              className={`settings-nav-item${tab === 'agents' ? ' active' : ''}`}
              type="button"
              onClick={() => { setTab('agents'); setError(''); setMessage(''); }}
            >
              <svg className="nav-icon" viewBox="0 0 24 24" width="18" height="18"><path d="M8 7a4 4 0 1 0 8 0 4 4 0 0 0-8 0ZM4 21a8 8 0 0 1 16 0" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round"/></svg>
              <span>员工模版</span>
            </button>
            <button
              className={`settings-nav-item${tab === 'teams' ? ' active' : ''}`}
              type="button"
              onClick={() => { setTab('teams'); setError(''); setMessage(''); }}
            >
              <svg className="nav-icon" viewBox="0 0 24 24" width="18" height="18"><path d="M8 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8ZM16 13a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7ZM3 21a5 5 0 0 1 10 0M13 21a4 4 0 0 1 8 0" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"/></svg>
              <span>团队模版</span>
            </button>
            <button
              className={`settings-nav-item${tab === 'proxy' ? ' active' : ''}`}
              type="button"
              onClick={() => { setTab('proxy'); setError(''); setMessage(''); }}
            >
              <svg className="nav-icon" viewBox="0 0 24 24" width="18" height="18"><path d="M12 2C6.48 2 2 6.48 2 12s4.48 10 10 10 10-4.48 10-10S17.52 2 12 2zm-1 17.93c-3.95-.49-7-3.85-7-7.93 0-.62.08-1.21.21-1.79L9 15v1c0 1.1.9 2 2 2v1.93zm6.9-2.54c-.26-.81-1-1.39-1.9-1.39h-1v-3c0-.55-.45-1-1-1H8v-2h2c.55 0 1-.45 1-1V7h2c1.1 0 2-.9 2-2v-.41c2.93 1.19 5 4.06 5 7.41 0 2.08-.8 3.97-2.1 5.39z" fill="currentColor"/></svg>
              <span>代理</span>
            </button>
            <button
              className={`settings-nav-item${tab === 'channels' ? ' active' : ''}`}
              type="button"
              onClick={() => { setTab('channels'); setError(''); setMessage(''); setChannelConfigDialog(null); refreshChannels(); }}
            >
              <svg className="nav-icon" viewBox="0 0 24 24" width="18" height="18"><path d="M4 10.2c0-3 2.9-5.4 6.5-5.4s6.5 2.4 6.5 5.4-2.9 5.4-6.5 5.4c-.6 0-1.2-.1-1.8-.2L5.6 17l.8-2.8A5 5 0 0 1 4 10.2Z" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"/><path d="M15.4 13.2c2.1.3 3.6 1.8 3.6 3.5 0 1-.5 1.9-1.2 2.5l.5 1.8-2-1.1c-.5.1-1 .2-1.5.2-2.1 0-3.9-1.1-4.3-2.7" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"/></svg>
              <span>渠道</span>
            </button>
            <button
              className={`settings-nav-item${tab === 'mcp' ? ' active' : ''}`}
              type="button"
              onClick={() => { setTab('mcp'); setError(''); setMessage(''); }}
            >
              <svg className="nav-icon" viewBox="0 0 24 24" width="18" height="18"><path d="M10 13a5 5 0 0 0 7.07 0l2.12-2.12a5 5 0 0 0-7.07-7.07L11 4.93" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"/><path d="M14 11a5 5 0 0 0-7.07 0L4.81 13.12a5 5 0 0 0 7.07 7.07L13 19.07" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"/></svg>
              <span>MCP</span>
            </button>
          </nav>

          <div className="settings-content">
            {tab === 'appearance' && (
              <div className="settings-section">
                <h3 className="settings-section-title">外观</h3>
                <p className="settings-section-desc">调整会话阅读设置。</p>
                <div className="appearance-settings">
                  <div className="appearance-row">
                    <div>
                      <span className="appearance-label">会话字体大小</span>
                      <p className="appearance-hint">调整消息正文、Markdown 和思考内容的显示尺寸。</p>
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
                    <p><strong>预览</strong> Markdown 输出、代码块和列表会按这个字号显示。</p>
                    <code>const model = "codex";</code>
                  </div>
                </div>
              </div>
            )}

            {tab === 'model' && (
              <div className="settings-section">
                <h3 className="settings-section-title">模型配置</h3>
                <p className="settings-section-desc">配置全局默认模型，并管理模型 Provider。</p>

                <section className="model-default-section" aria-label="全局默认模型">
                  <div>
                    <h4>全局默认</h4>
                    <p>员工模版未单独配置模型或思考时使用这里的设置。</p>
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
                        required
                      />
                    </label>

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

                    <div className="settings-row model-picker-row">
                      <button className="secondary-button" type="button" onClick={fetchModels} disabled={loading || !baseUrl.trim() || !providerName.trim()}>
                        {loading ? '拉取中...' : '拉取模型列表'}
                      </button>
                      <label className="field model-field">
                        <span>启用模型</span>
                        <div className="model-combobox" ref={modelPickerRef}>
                          <input
                            name="model"
                            value={model}
                            onChange={(event) => setModel(event.target.value)}
                            onFocus={() => setModelMenuOpen(models.length > 0)}
                            placeholder={models.length > 0 ? '选择或输入模型名称' : '输入模型名称'}
                            autoComplete="off"
                            aria-haspopup="listbox"
                            aria-expanded={modelMenuOpen}
                          />
                          <button
                            className="model-combobox-toggle"
                            type="button"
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
                      </label>
                      <button className="secondary-button" type="button" onClick={addProviderModel} disabled={!model.trim() || providerModels.includes(model.trim())}>
                        添加模型
                      </button>
                    </div>

                    {providerModels.length > 0 && (
                      <div className="provider-model-list" aria-label="已添加模型">
                        {providerModels.map((item) => (
                          <button className="provider-model-chip" type="button" key={item} onClick={() => removeProviderModel(item)} title="移除模型">
                            <span>{item}</span>
                            <svg viewBox="0 0 16 16" aria-hidden="true">
                              <path d="M4.5 4.5l7 7M11.5 4.5l-7 7" />
                            </svg>
                          </button>
                        ))}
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
                <h3 className="settings-section-title">员工模版</h3>
                <p className="settings-section-desc">管理可招聘类型的工作指导、模型和工具箱。</p>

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
                          disabled={agent.builtIn || agentSettings.items.length <= 1}
                          aria-label={`删除员工模版 ${agent.name}`}
                          title="删除员工模版"
                        >
                          <svg viewBox="0 0 16 16" aria-hidden="true">
                            <path d="M4.5 4.5l7 7M11.5 4.5l-7 7" />
                          </svg>
                        </button>
                      </div>
                    ))}
                    <button className="add-provider-button agent-create-button" type="button" onClick={createAgent}>
                      + 新建类型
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
                          <button className="secondary-button" type="button" onClick={() => setAgentConfigDialog('basic')} disabled={activeAgentConfig.builtIn}>
                            配置
                          </button>
                        </article>

                        <article className="config-summary-card">
                          <div className="config-summary-main">
                            <span className="config-summary-title">模型设置</span>
                            <em>{activeAgentModelSummary}</em>
                            <p>思考：{activeAgentReasoningLabel}</p>
                          </div>
                          <button className="secondary-button" type="button" onClick={() => setAgentConfigDialog('model')} disabled={activeAgentConfig.builtIn}>
                            配置
                          </button>
                        </article>

                        <article className="config-summary-card">
                          <div className="config-summary-main">
                            <span className="config-summary-title">员工形象</span>
                            <em>{activeAgentAppearance.label}</em>
                            <p>{activeAgentConfig.appearance}</p>
                          </div>
                          <div className="config-summary-side">
                            <span className="office-appearance-preview" aria-hidden="true">
                              <img alt="" src={activeAgentAppearance.src} />
                            </span>
                            <button className="secondary-button" type="button" onClick={() => setAgentConfigDialog('appearance')} disabled={activeAgentConfig.builtIn}>
                              配置
                            </button>
                          </div>
                        </article>

                        <article className="config-summary-card">
                          <div className="config-summary-main">
                            <span className="config-summary-title">工作指导</span>
                            <em>{activeAgentConfig.systemPrompt ? '已配置' : '未配置'}</em>
                            <p>{activeAgentPromptSummary}</p>
                          </div>
                          <button className="secondary-button" type="button" onClick={() => setAgentPromptOpen(true)} disabled={activeAgentConfig.builtIn}>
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
                            <button className="secondary-button" type="button" onClick={() => setAgentToolboxDialog(row.key)} disabled={activeAgentConfig.builtIn}>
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
                <p className="settings-section-desc">选择新建会话默认使用的团队模版，并用员工模版组合自定义团队。</p>

                <div className="provider-settings-layout">
                  <div className="provider-list">
                    {teamSettings.items.map((team) => (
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
                          <em>{team.id === teamSettings.defaultTeamId ? '默认' : team.builtIn ? '内置' : team.enabled ? '启用' : '停用'}</em>
                        </button>
                        <button
                          className="provider-delete-button"
                          type="button"
                          onClick={() => setDeleteConfirmation({ kind: 'team', id: team.id, name: team.name })}
                          disabled={team.builtIn || teamSettings.items.length <= 1}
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
                          <input value={activeTeamConfig.name} onChange={(event) => updateActiveTeam({ name: event.target.value })} disabled={activeTeamConfig.builtIn} />
                        </label>
                        <label className="field mcp-enabled-field">
                          <span>启用</span>
                          <input type="checkbox" checked={activeTeamConfig.enabled} onChange={(event) => updateActiveTeam({ enabled: event.target.checked })} disabled={activeTeamConfig.builtIn || activeTeamConfig.id === teamSettings.defaultTeamId} />
                        </label>
                      </div>

                      <div className="agent-default-row">
                        <div>
                          <strong>{activeTeamConfig.id === teamSettings.defaultTeamId ? '当前默认团队' : '可设为默认团队'}</strong>
                          <span>新建会话未指定团队时会使用默认团队。</span>
                        </div>
                        <button className="secondary-button" type="button" onClick={setActiveTeamAsDefault} disabled={activeTeamConfig.id === teamSettings.defaultTeamId}>
                          设为默认
                        </button>
                      </div>

                      <div className="config-card-list">
                        <article className="config-summary-card">
                          <div className="config-summary-main">
                            <span className="config-summary-title">我的身份</span>
                            <em>{activeTeamIdentity.name || activeTeamIdentity.role ? `${activeTeamIdentity.name || '未填写称呼'} · ${activeTeamIdentity.role || '未填写身份'}` : '未配置称呼和身份'}</em>
                            <p>{activeTeamIdentity.description || `当前形象：${activeTeamAppearance.label}`}</p>
                          </div>
                          <button className="secondary-button" type="button" onClick={() => setTeamConfigDialog('identity')}>
                            配置
                          </button>
                        </article>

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
                            <span className="config-summary-title">员工配置</span>
                            <em>入口：{activeTeamEntranceAgent?.name || activeTeamConfig.defaultAgentType || '未设置'}</em>
                            <p>{activeTeamMemberNames.length > 0 ? activeTeamMemberNames.join('、') : '未添加员工模版'}</p>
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
                <h3 className="settings-section-title">渠道配置</h3>
                <p className="settings-section-desc">管理外部聊天入口。微信消息会进入本地会话，并由 Agent 回复到原渠道。</p>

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
                <h3 className="settings-section-title">网络代理</h3>
                <p className="settings-section-desc">配置 HTTP/HTTPS 代理，影响模型 API 调用、网页搜索和抓取工具。</p>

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

                {error && <div className="settings-error">{error}</div>}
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
          </div>
        </div>
        {deleteConfirmation && (
          <div className="prompt-editor-backdrop">
            <section className="config-editor-dialog delete-confirm-dialog" aria-label="确认删除">
              <div className="prompt-editor-header">
                <div>
                  <h3>确认删除</h3>
                  <span>{deleteConfirmation.kind === 'agent' ? '员工模版' : '团队模版'}</span>
                </div>
                <button className="ghost-button" type="button" onClick={() => setDeleteConfirmation(null)}>
                  关闭
                </button>
              </div>

              <div className="config-editor-body delete-confirm-body">
                <strong>确定删除{deleteConfirmation.kind === 'agent' ? '员工模版' : '团队模版'}“{deleteConfirmation.name}”吗？</strong>
                <p>删除后需要点击保存设置才会写入配置。</p>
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
        {activeAgentConfig && agentConfigDialog && (
          <div className="prompt-editor-backdrop">
            <section className="config-editor-dialog agent-config-dialog" aria-label="配置员工模版">
              <div className="prompt-editor-header">
                <div>
                  <h3>{agentConfigDialog === 'basic' ? '基础信息' : agentConfigDialog === 'appearance' ? '员工形象' : '模型设置'}</h3>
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
                        <span>类型</span>
                        <input value={activeAgentConfig.name} onChange={(event) => updateActiveAgent({ name: event.target.value })} disabled={activeAgentConfig.builtIn} />
                      </label>
                      <label className="field mcp-enabled-field">
                        <span>启用</span>
                        <input type="checkbox" checked={activeAgentConfig.enabled} onChange={(event) => updateActiveAgent({ enabled: event.target.checked })} disabled={activeAgentConfig.builtIn} />
                      </label>
                    </div>

                    <label className="field">
                      <span>工作描述</span>
                      <input value={activeAgentConfig.description} onChange={(event) => updateActiveAgent({ description: event.target.value })} disabled={activeAgentConfig.builtIn} />
                    </label>
                  </>
                )}

                {agentConfigDialog === 'model' && (
                  <div className="settings-row agent-model-row">
                    <label className="field">
                      <span>模型</span>
                      <select value={activeAgentConfig.modelName} onChange={(event) => updateActiveAgent({ modelName: event.target.value })} disabled={activeAgentConfig.builtIn}>
                        <option value="">使用全局默认模型</option>
                        {agentModelOptions.map((option) => (
                          <option key={option} value={option}>{option}</option>
                        ))}
                      </select>
                    </label>
                    <label className="field">
                      <span>思考</span>
                      <select value={activeAgentConfig.reasoningEffort} onChange={(event) => updateActiveAgent({ reasoningEffort: event.target.value })} disabled={activeAgentConfig.builtIn}>
                        {AGENT_REASONING_OPTIONS.map((option) => (
                          <option key={option.value || 'default'} value={option.value}>{option.label}</option>
                        ))}
                      </select>
                    </label>
                  </div>
                )}

                {agentConfigDialog === 'appearance' && (
                  <div className="field">
                    <span>员工形象</span>
                    <div className="office-appearance-grid">
                      {OFFICE_APPEARANCE_OPTIONS.map((option) => {
                        const selected = activeAgentConfig.appearance === option.value;
                        return (
                          <button
                            aria-pressed={selected}
                            className={`office-appearance-option${selected ? ' active' : ''}`}
                            key={option.value}
                            onClick={() => updateActiveAgent({ appearance: option.value })}
                            type="button"
                            disabled={activeAgentConfig.builtIn}
                          >
                            <span className="office-appearance-preview">
                              <img alt="" src={option.src} />
                            </span>
                            <strong>{option.label}</strong>
                          </button>
                        );
                      })}
                    </div>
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
                  <button className="primary-button" type="button" onClick={handleConnectWeixin} disabled={channelBusy}>
                    {weixin?.status === 'connected' ? '重新连接' : '连接'}
                  </button>
                  <button className="secondary-button" type="button" onClick={handleDisconnectWeixin} disabled={channelBusy || weixin?.status === 'disconnected'}>
                    断开
                  </button>
                  <button className="secondary-button" type="button" onClick={refreshChannels} disabled={channelBusy || channelLoading}>
                    刷新状态
                  </button>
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
                <button className="primary-button" type="submit" disabled={channelSaving}>
                  {channelSaving ? '保存中...' : '保存配置'}
                </button>
              </div>
            </section>
          </div>
        )}
        {activeTeamConfig && teamConfigDialog && (
          <div className="prompt-editor-backdrop">
            <section className="config-editor-dialog" aria-label="配置团队模版">
              <div className="prompt-editor-header">
                <div>
                  <h3>{teamConfigDialog === 'identity' ? '我的身份' : teamConfigDialog === 'details' ? '团队说明' : '员工配置'}</h3>
                  <span>{activeTeamConfig.name}</span>
                </div>
                <button className="ghost-button" type="button" onClick={() => setTeamConfigDialog(null)}>
                  关闭
                </button>
              </div>

              <div className="config-editor-body">
                {teamConfigDialog === 'identity' && (
                  <>
                    <div className="settings-row">
                      <label className="field">
                        <span>称呼</span>
                        <input name="teamUserIdentityName" value={activeTeamIdentity.name} onChange={(event) => updateUserIdentity({ name: event.target.value })} placeholder="例如：我、陆总" />
                      </label>
                      <label className="field">
                        <span>身份</span>
                        <input name="teamUserIdentityRole" value={activeTeamIdentity.role} onChange={(event) => updateUserIdentity({ role: event.target.value })} placeholder="例如：董事长、产品负责人" />
                      </label>
                    </div>
                    <div className="field">
                      <span>我的形象</span>
                      <div className="office-appearance-grid">
                        {OFFICE_APPEARANCE_OPTIONS.map((option) => {
                          const selected = activeTeamIdentity.appearance === option.value;
                          return (
                            <button
                              aria-pressed={selected}
                              className={`office-appearance-option${selected ? ' active' : ''}`}
                              key={option.value}
                              onClick={() => updateUserIdentity({ appearance: option.value })}
                              type="button"
                            >
                              <span className="office-appearance-preview">
                                <img alt="" src={option.src} />
                              </span>
                              <strong>{option.label}</strong>
                            </button>
                          );
                        })}
                      </div>
                    </div>
                    <label className="field">
                      <span>身份说明</span>
                      <textarea name="teamUserIdentityDescription" value={activeTeamIdentity.description} onChange={(event) => updateUserIdentity({ description: event.target.value })} placeholder="例如：在这个团队里我是最终决策者，成员需要优先给出可执行方案。" />
                    </label>
                  </>
                )}

                {teamConfigDialog === 'details' && (
                  <>
                    <label className="field">
                      <span>描述</span>
                      <input value={activeTeamConfig.description} onChange={(event) => updateActiveTeam({ description: event.target.value })} disabled={activeTeamConfig.builtIn} />
                    </label>

                    <label className="field">
                      <span>协作协议</span>
                      <textarea
                        className="team-protocol-textarea"
                        value={activeTeamConfig.collaborationProtocol || ''}
                        onChange={(event) => updateActiveTeam({ collaborationProtocol: event.target.value })}
                        disabled={activeTeamConfig.builtIn}
                        placeholder="描述团队成员如何分工、何时招聘其他员工、如何同步结果。"
                      />
                    </label>
                  </>
                )}

                {teamConfigDialog === 'members' && (
                  <>
                    <label className="field">
                      <span>入口员工模版</span>
                      <select value={activeTeamConfig.defaultAgentType} onChange={(event) => updateActiveTeam({ defaultAgentType: event.target.value })} disabled={activeTeamConfig.builtIn}>
                        {activeTeamConfig.agentTypes.map((member) => {
                          const agent = agentSettings.items.find((item) => item.id === member.type);
                          return <option key={member.type} value={member.type}>{agent?.name || member.type}</option>;
                        })}
                      </select>
                    </label>

                    <div className="agent-toolbox-panel team-member-panel">
                      {activeTeamConfig.agentTypes.map((member) => {
                        const agent = agentSettings.items.find((item) => item.id === member.type);
                        return (
                          <div className="agent-toolbox-row agent-toolbox-row-member" key={member.type}>
                            <div>
                              <span>{agent?.name || member.type}</span>
                              <em>{member.type === activeTeamConfig.defaultAgentType ? '入口' : member.type}</em>
                            </div>
                            <label className="field mcp-enabled-field">
                              <span>唯一</span>
                              <input type="checkbox" checked={isBuiltInMainTeamMember(activeTeamConfig, member.type) || !!member.unique} onChange={(event) => updateActiveTeam({ agentTypes: activeTeamConfig.agentTypes.map((m) => m.type === member.type ? { ...m, unique: event.target.checked } : m) })} disabled={activeTeamConfig.builtIn} />
                            </label>
                            <button className="secondary-button" type="button" onClick={() => removeAgentFromActiveTeam(member.type)} disabled={activeTeamConfig.builtIn || activeTeamConfig.agentTypes.length <= 1}>
                              移除
                            </button>
                          </div>
                        );
                      })}
                    </div>

                    {!activeTeamConfig.builtIn && availableTeamAgents.length > 0 && (
                      <label className="field">
                        <span>添加员工模版</span>
                        <select value="" onChange={(event) => { if (event.target.value) addAgentToActiveTeam(event.target.value); }}>
                          <option value="">选择员工模版</option>
                          {availableTeamAgents.map((agent) => (
                            <option key={agent.id} value={agent.id}>{agent.name}</option>
                          ))}
                        </select>
                      </label>
                    )}
                  </>
                )}
              </div>

              <div className="prompt-editor-actions">
                <button className="primary-button" type="button" onClick={() => setTeamConfigDialog(null)}>
                  完成
                </button>
              </div>
            </section>
          </div>
        )}
        {activeAgentConfig && agentPromptOpen && (
          <div className="prompt-editor-backdrop">
            <section className="prompt-editor-dialog" aria-label="配置工作指导">
              <div className="prompt-editor-header">
                <div>
                  <h3>工作指导</h3>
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
              <div className="agent-check-list agent-check-list-wide toolbox-dialog-list">
                {agentToolboxDialog === 'tools' && toolOptions.map((tool) => (
                  <label key={tool.name}><input type="checkbox" checked={capabilityEnabled(activeAgentConfig.toolbox.tools, tool.name)} onChange={(event) => updateActiveAgentToolbox('tools', tool.name, event.target.checked)} />{tool.name}</label>
                ))}
                {agentToolboxDialog === 'skills' && skillOptions.map((skill) => (
                  <label key={skill.name}><input type="checkbox" checked={capabilityEnabled(activeAgentConfig.toolbox.skills, skill.name)} onChange={(event) => updateActiveAgentToolbox('skills', skill.name, event.target.checked)} />{skill.name}</label>
                ))}
                {agentToolboxDialog === 'mcpServers' && mcpServers.map((server) => (
                  <label key={server.name}><input type="checkbox" checked={capabilityEnabled(activeAgentConfig.toolbox.mcpServers, server.name)} onChange={(event) => updateActiveAgentToolbox('mcpServers', server.name, event.target.checked)} />{server.name}</label>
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
      </form>
    </div>
  );
}
