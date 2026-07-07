import type { AgentConfig, AgentSettings, ChannelConnection, ProviderSettings, TeamConfig, TeamSettings } from '../../types/events';

export const DEFAULT_MAX_OUTPUT_TOKENS = 16384;

export const CHANNEL_STATUS_LABEL: Record<ChannelConnection['status'], string> = {
  disconnected: '未连接',
  pending: '待确认',
  connected: '已连接',
  error: '异常',
};

export const AGENT_REASONING_OPTIONS = [
  { value: '', label: '默认' },
  { value: 'low', label: '低' },
  { value: 'medium', label: '中' },
  { value: 'high', label: '高' },
];

export function slugifyTeamId(value: string) {
  return value.trim().toLowerCase().replace(/[^a-z0-9_-]+/g, '-').replace(/^-+|-+$/g, '') || 'team';
}

export function normalizeAgentSettings(settings: AgentSettings): AgentSettings {
  return { ...settings, items: settings.items || [] };
}

export function withDefaultAgentPromptSource(settings: AgentSettings): AgentSettings {
  return {
    ...settings,
    items: settings.items.map((agent) => ({
      ...agent,
      promptSources: [{ path: 'AGENTS.md', enabled: true }],
    })),
  };
}

export function resetBuiltInAgentToDefault(agent: AgentConfig, defaults: AgentConfig[]): AgentConfig | null {
  if (!agent.builtIn) {
    return null;
  }
  const defaultKey = agent.builtInKey || agent.id;
  const defaultAgent = defaults.find((item) => item.id === defaultKey || item.builtInKey === defaultKey);
  if (!defaultAgent) {
    return null;
  }
  return {
    ...defaultAgent,
    enabled: agent.enabled,
  };
}

export function resetBuiltInTeamToDefault(team: TeamConfig, defaults: TeamConfig[]): TeamConfig | null {
  if (!team.builtIn) {
    return null;
  }
  const defaultKey = team.builtInKey || team.id;
  const defaultTeam = defaults.find((item) => item.id === defaultKey || item.builtInKey === defaultKey);
  if (!defaultTeam) {
    return null;
  }
  return {
    ...defaultTeam,
    enabled: team.enabled,
  };
}

export function normalizeTeamSettings(settings: TeamSettings): TeamSettings {
  return {
    ...settings,
    items: (settings.items || []).map((team) => ({
      ...team,
      agentTypes: normalizeTeamAgentTypes(team),
    })),
  };
}

export function normalizeTeamAgentTypes(team: TeamConfig) {
  return (team.agentTypes || []).map((member) => ({
    ...member,
    initialCount: Math.max(1, Math.floor(member.initialCount || 1)),
    autoJoin: member.type === team.leaderAgentType ? true : member.autoJoin,
  }));
}

export function teamUserVisible(team: TeamConfig) {
  return team.userVisible !== false;
}

export function splitModelName(value: string) {
  const cleaned = value.trim();
  const separatorIndex = cleaned.indexOf('/');
  if (separatorIndex < 0) {
    return { providerName: '', modelName: cleaned };
  }
  return {
    providerName: cleaned.slice(0, separatorIndex),
    modelName: cleaned.slice(separatorIndex + 1),
  };
}

export function qualifyModelName(providerName: string, modelName: string) {
  const cleanedProviderName = providerName.trim();
  const cleanedModelName = modelName.trim();
  if (!cleanedProviderName || !cleanedModelName) {
    return '';
  }
  return cleanedModelName === cleanedProviderName || cleanedModelName.startsWith(`${cleanedProviderName}/`)
    ? cleanedModelName
    : `${cleanedProviderName}/${cleanedModelName}`;
}

export function unqualifyModelName(providerName: string, modelName: string) {
  const cleanedProviderName = providerName.trim();
  const cleanedModelName = modelName.trim();
  if (!cleanedProviderName || !cleanedModelName) {
    return cleanedModelName;
  }
  if (cleanedModelName === cleanedProviderName) {
    return '';
  }
  return cleanedModelName.startsWith(`${cleanedProviderName}/`)
    ? cleanedModelName.slice(cleanedProviderName.length + 1)
    : cleanedModelName;
}

export function defaultModelForProvider(provider?: ProviderSettings) {
  if (!provider) {
    return '';
  }
  return qualifyModelName(provider.name, provider.models?.[0] || '');
}
