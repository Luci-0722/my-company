import type { ConversationAgent } from '../types/events';

export const AGENT_APPEARANCES = [
  'style-01',
  'style-02',
  'style-03',
  'style-04',
  'style-05',
  'style-06',
  'style-07',
  'style-08',
] as const;

export const EXECUTIVE_ASSISTANT_APPEARANCE = 'assistant-01';

export function agentOfficeAppearance(agent: ConversationAgent, index: number) {
  if (agent.role === 'executive_assistant' || agent.type === 'executive_assistant') return EXECUTIVE_ASSISTANT_APPEARANCE;
  if (agent.appearance && (AGENT_APPEARANCES as readonly string[]).includes(agent.appearance)) return agent.appearance;
  const seed = `${agent.id}:${agent.name}:${index}`;
  let hash = 0;
  for (let position = 0; position < seed.length; position += 1) {
    hash = (hash * 31 + seed.charCodeAt(position)) >>> 0;
  }
  return AGENT_APPEARANCES[(hash + index) % AGENT_APPEARANCES.length];
}
