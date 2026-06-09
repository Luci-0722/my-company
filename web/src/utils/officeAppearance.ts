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

export const ASSISTANT_APPEARANCES = ['assistant-01', 'assistant-02', 'assistant-03', 'assistant-04'] as const;
export const CHAIRMAN_APPEARANCES = ['chairman-01', 'chairman-02', 'chairman-03'] as const;

export const EXECUTIVE_ASSISTANT_APPEARANCE = ASSISTANT_APPEARANCES[0];
export const DEFAULT_CHAIRMAN_APPEARANCE = CHAIRMAN_APPEARANCES[0];

function includesAppearance<const T extends readonly string[]>(items: T, value: string) {
  return (items as readonly string[]).includes(value);
}

export function agentOfficeAppearance(agent: ConversationAgent, index: number) {
  const appearance = agent.appearance?.trim() || '';
  if (agent.role === 'executive_assistant' || agent.type === 'executive_assistant') {
    return includesAppearance(ASSISTANT_APPEARANCES, appearance) ? appearance : EXECUTIVE_ASSISTANT_APPEARANCE;
  }
  if (agent.role === 'chairman' || agent.type === 'chairman' || includesAppearance(CHAIRMAN_APPEARANCES, appearance)) {
    return includesAppearance(CHAIRMAN_APPEARANCES, appearance) ? appearance : DEFAULT_CHAIRMAN_APPEARANCE;
  }
  if (includesAppearance(AGENT_APPEARANCES, appearance)) return appearance;
  const seed = `${agent.id}:${agent.name}:${index}`;
  let hash = 0;
  for (let position = 0; position < seed.length; position += 1) {
    hash = (hash * 31 + seed.charCodeAt(position)) >>> 0;
  }
  return AGENT_APPEARANCES[(hash + index) % AGENT_APPEARANCES.length];
}
