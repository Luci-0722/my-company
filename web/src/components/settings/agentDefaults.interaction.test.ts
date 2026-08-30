import { resetBuiltInAgentToDefault, resetBuiltInTeamToDefault } from './settingsHelpers';
import type { AgentConfig, TeamConfig } from '../../types/events';

const customizedAgent: AgentConfig = {
  id: '001',
  name: '自定义负责人',
  description: '已经被用户改过',
  builtIn: true,
  builtInKey: '001',
  enabled: false,
  systemPrompt: '自定义岗位要求',
  promptSources: [{ path: 'CUSTOM.md', enabled: false }],
  toolbox: {
    tools: ['read'],
    skills: [],
    disabledMcpServers: [],
  },
  modelName: 'openai/custom-model',
  reasoningEffort: 'high',
};

const defaultAgent: AgentConfig = {
  id: '001',
  name: '负责人',
  description: '内置负责人',
  builtIn: true,
  builtInKey: '001',
  enabled: true,
  systemPrompt: '内置岗位要求',
  promptSources: [{ path: 'AGENTS.md', enabled: true }],
  toolbox: {
    tools: ['read', 'recall'],
    skills: ['frontend-design'],
    disabledMcpServers: [],
  },
  modelName: '',
  reasoningEffort: '',
};

const restored = resetBuiltInAgentToDefault(customizedAgent, [defaultAgent]);

if (!restored) {
  throw new Error('内置岗位应能找到默认配置');
}

if (restored.name !== '负责人' || restored.description !== '内置负责人' || restored.systemPrompt !== '内置岗位要求') {
  throw new Error('恢复内置岗位默认值时应使用内置初始化配置覆盖基础信息和岗位要求');
}

if (restored.enabled !== false) {
  throw new Error('恢复内置岗位默认值时应保留当前启停状态，避免误启用用户已停用的岗位');
}

if (restored.toolbox.tools.join(',') !== 'read,recall' || restored.toolbox.skills.join(',') !== 'frontend-design') {
  throw new Error('恢复内置岗位默认值时应恢复工具箱默认能力');
}

if (restored.modelName !== '' || restored.reasoningEffort !== '') {
  throw new Error('恢复内置岗位默认值时应恢复模型设置默认值');
}

if (resetBuiltInAgentToDefault({ ...customizedAgent, builtIn: false }, [defaultAgent]) !== null) {
  throw new Error('非内置岗位不应显示或执行恢复默认');
}

const customizedTeam: TeamConfig = {
  id: 'dev',
  name: '自定义团队',
  description: '已经改过的团队',
  collaborationProtocol: '自定义协作协议',
  builtIn: true,
  builtInKey: 'dev',
  enabled: false,
  leaderAgentType: '004',
  agentTypes: [{ type: '004', initialCount: 1, autoJoin: true }],
};

const defaultTeam: TeamConfig = {
  id: 'dev',
  name: '内置团队',
  description: '默认内置协作团队。',
  collaborationProtocol: '按默认流程协作。',
  builtIn: true,
  builtInKey: 'dev',
  enabled: true,
  userVisible: true,
  leaderAgentType: '001',
  agentTypes: [
    { type: '001', initialCount: 1, autoJoin: true },
    { type: '002', initialCount: 1, autoJoin: false },
  ],
};

const restoredTeam = resetBuiltInTeamToDefault(customizedTeam, [defaultTeam]);

if (!restoredTeam) {
  throw new Error('内置团队应能找到默认配置');
}

if (restoredTeam.name !== '内置团队' || restoredTeam.description !== '默认内置协作团队。' || restoredTeam.collaborationProtocol !== '按默认流程协作。') {
  throw new Error('恢复内置团队默认值时应使用内置初始化配置覆盖说明和协作协议');
}

if (restoredTeam.enabled !== false) {
  throw new Error('恢复内置团队默认值时应保留当前启停状态，避免误启用用户已停用的团队');
}

if (restoredTeam.leaderAgentType !== '001' || restoredTeam.agentTypes.map((member) => member.type).join(',') !== '001,002') {
  throw new Error('恢复内置团队默认值时应恢复负责人和团队岗位配置');
}

if (resetBuiltInTeamToDefault({ ...customizedTeam, builtIn: false }, [defaultTeam]) !== null) {
  throw new Error('非内置团队不应显示或执行恢复默认');
}
