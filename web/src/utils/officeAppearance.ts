import type { ConversationAgent } from '../types/events';
import appearanceGenderManifest from './officeAppearance.generated.json';

type AppearanceGender = 'male' | 'female';
type AppearanceGenderManifest = {
  source: string;
  roles: Record<string, Partial<Record<AppearanceGender, string[]>>>;
};

const genderManifest = appearanceGenderManifest as AppearanceGenderManifest;

export const APPEARANCE_GENDER_MANIFEST_SOURCE = genderManifest.source;

function sortedUnique(values: string[]) {
  return Array.from(new Set(values.map((value) => value.trim()).filter(Boolean))).sort((left, right) => left.localeCompare(right));
}

function roleAppearances(role: string) {
  const genderGroups = genderManifest.roles[role] || {};
  return sortedUnique(Object.values(genderGroups).flatMap((values) => values || []));
}

export const AGENT_APPEARANCES = roleAppearances('employee');
export const ASSISTANT_APPEARANCES = roleAppearances('executive_assistant');
export const CHAIRMAN_APPEARANCES = roleAppearances('chairman');

export const EXECUTIVE_ASSISTANT_APPEARANCE = ASSISTANT_APPEARANCES[0];
export const DEFAULT_CHAIRMAN_APPEARANCE = CHAIRMAN_APPEARANCES[0];

function includesAppearance(items: readonly string[], value: string) {
  return items.includes(value);
}

function roleGenderAppearances(role: string, gender: string | undefined) {
  if (gender !== 'male' && gender !== 'female') return [];
  return genderManifest.roles[role]?.[gender] || [];
}

export function genderFromAppearance(appearance: string | undefined) {
  const value = appearance?.trim() || '';
  for (const gender of ['male', 'female'] as const) {
    if (Object.keys(genderManifest.roles).some((role) => includesAppearance(roleGenderAppearances(role, gender), value))) {
      return gender;
    }
  }
  return '';
}

export function employeeAppearanceValuesForGender(role: string, agentType: string, gender: string | undefined) {
  const normalizedGender = gender === 'male' || gender === 'female' ? gender : '';
  if (role === 'executive_assistant' || agentType === 'executive_assistant') {
    return normalizedGender ? roleGenderAppearances('executive_assistant', normalizedGender) : ASSISTANT_APPEARANCES;
  }
  if (role === 'chairman' || agentType === 'chairman') {
    return normalizedGender ? roleGenderAppearances('chairman', normalizedGender) : CHAIRMAN_APPEARANCES;
  }
  if (normalizedGender) return roleGenderAppearances('employee', normalizedGender);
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
