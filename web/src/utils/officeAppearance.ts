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
export const AGENT_MALE_APPEARANCES = ['style-01', 'style-04', 'style-05', 'style-06', 'style-08'] as const;
export const AGENT_FEMALE_APPEARANCES = ['style-02', 'style-03', 'style-07'] as const;
export const CHAIRMAN_MALE_APPEARANCES = ['chairman-01', 'chairman-03'] as const;
export const CHAIRMAN_FEMALE_APPEARANCES = ['chairman-02'] as const;

export const EXECUTIVE_ASSISTANT_APPEARANCE = ASSISTANT_APPEARANCES[0];
export const DEFAULT_CHAIRMAN_APPEARANCE = CHAIRMAN_APPEARANCES[0];

function includesAppearance<const T extends readonly string[]>(items: T, value: string) {
  return (items as readonly string[]).includes(value);
}

export function genderFromAppearance(appearance: string | undefined) {
  const value = appearance?.trim() || '';
  if (includesAppearance(AGENT_MALE_APPEARANCES, value) || includesAppearance(CHAIRMAN_MALE_APPEARANCES, value)) return 'male';
  if (includesAppearance(AGENT_FEMALE_APPEARANCES, value) || includesAppearance(ASSISTANT_APPEARANCES, value) || includesAppearance(CHAIRMAN_FEMALE_APPEARANCES, value)) return 'female';
  return '';
}

export function employeeAppearanceValuesForGender(role: string, agentType: string, gender: string | undefined) {
  const normalizedGender = gender === 'male' || gender === 'female' ? gender : '';
  if (role === 'executive_assistant' || agentType === 'executive_assistant') {
    return normalizedGender === 'female' ? ASSISTANT_APPEARANCES : [];
  }
  if (role === 'chairman' || agentType === 'chairman') {
    if (normalizedGender === 'female') return CHAIRMAN_FEMALE_APPEARANCES;
    if (normalizedGender === 'male') return CHAIRMAN_MALE_APPEARANCES;
    return [];
  }
  if (normalizedGender === 'female') return AGENT_FEMALE_APPEARANCES;
  if (normalizedGender === 'male') return AGENT_MALE_APPEARANCES;
  return AGENT_APPEARANCES;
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
