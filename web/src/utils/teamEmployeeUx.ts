import type { AgentConfig, Conversation, ConversationAgent } from '../types/events';

export function teamAgentTemplateVisible(agent: Pick<AgentConfig, 'id' | 'builtInKey' | 'enabled' | 'userVisible'>) {
  const builtInKey = agent.builtInKey?.trim() || agent.id.trim();
  const id = agent.id.trim();
  return agent.enabled && agent.userVisible !== false && id !== '001' && id !== '005' && builtInKey !== '001' && builtInKey !== '005';
}

export function isEmptyTeamConversation(conversation: Conversation | null | undefined) {
  return Boolean(conversation && conversation.kind !== 'company' && (conversation.participants || []).length === 0);
}

export function teamComposerSuggestions(agents: ConversationAgent[], selectedAgentId: string) {
  if (agents.length === 0) return [];
  const selected = agents.find((agent) => agent.id === selectedAgentId) || null;
  const leader = agents.find((agent) => agent.isLeader || agent.role === 'team_leader') || null;
  const suggestions: string[] = [];
  if (selected?.isLeader || selected?.role === 'team_leader') {
    suggestions.push('帮我招聘一个新员工');
  }
  const messageTarget = agents.find((agent) => agent.id !== selected?.id && agent.role !== 'executive_assistant') || (selected ? leader : agents[0]);
  if (messageTarget && messageTarget.id !== selected?.id) {
    suggestions.push(`给${messageTarget.name || messageTarget.title || '团队成员'}发个消息，问候一下`);
  }
  if (agents.length > 1) {
    suggestions.push('让大家在群聊里同步一下当前进度');
  }
  return suggestions.slice(0, 3);
}

export function employeeCreationFailureMessage(caught: unknown, fallback = '暂时无法添加员工，请稍后再试。') {
  const raw = caught instanceof Error ? caught.message : String(caught || '');
  const message = raw.replace(/^Error:\s*/i, '').trim();
  const containsInternalDetail = message.includes('<!doctype')
    || message.includes('<html')
    || message.toLowerCase().includes('page not found')
    || message.startsWith('Request failed:')
    || message.includes('/Users/')
    || /^[A-Za-z]:\\/.test(message)
    || message.includes('\npanic:')
    || message.includes('\ngoroutine ');
  if (!message || message === 'Failed to fetch' || containsInternalDetail) {
    return fallback;
  }
  return message;
}
