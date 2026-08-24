import type { PluginMention, PluginMentionCatalog, PluginMentionPlugin, PluginMentionSkill } from '../types/events';

export type PluginMentionBinding = {
  mention: PluginMention;
  token: string;
  start: number;
  end: number;
};

export type PluginMentionCandidate =
  | { kind: 'plugin'; plugin: PluginMentionPlugin; label: string; description: string; searchText: string }
  | { kind: 'plugin_skill'; plugin: PluginMentionPlugin; skill: PluginMentionSkill; label: string; description: string; searchText: string };

export type PluginMentionTrigger = { start: number; end: number; query: string };

export function pluginMentionTrigger(text: string, cursor: number): PluginMentionTrigger | null {
  const beforeCursor = text.slice(0, Math.max(0, cursor));
  for (let index = beforeCursor.lastIndexOf('@'); index >= 0; index = beforeCursor.lastIndexOf('@', index - 1)) {
    const preceding = index > 0 ? beforeCursor[index - 1] : '';
    if (preceding && /[\p{L}\p{N}_@]/u.test(preceding)) continue;
    const query = beforeCursor.slice(index + 1);
    if (query.includes('\n') || query.includes('\r')) return null;
    return { start: index, end: cursor, query };
  }
  return null;
}

export function pluginMentionCandidates(catalog: PluginMentionCatalog, query: string): PluginMentionCandidate[] {
  const normalized = query.trim().toLocaleLowerCase('zh-CN');
  const matches = (value: string) => {
    if (!normalized) return true;
    const target = value.toLocaleLowerCase('zh-CN');
    if (target.includes(normalized)) return true;
    let queryIndex = 0;
    for (const character of target) {
      if (character === normalized[queryIndex]) queryIndex += 1;
      if (queryIndex === normalized.length) return true;
    }
    return false;
  };
  const plugins: PluginMentionCandidate[] = [];
  const skills: PluginMentionCandidate[] = [];
  for (const plugin of catalog.plugins || []) {
    const pluginSearch = [plugin.name, plugin.description, plugin.id].join(' ');
    if (matches(pluginSearch)) {
      plugins.push({ kind: 'plugin', plugin, label: plugin.name, description: plugin.description, searchText: pluginSearch });
    }
    for (const skill of plugin.skills || []) {
      const skillSearch = [plugin.name, plugin.description, skill.name, skill.label, skill.description].join(' ');
      if (matches(skillSearch)) {
        skills.push({ kind: 'plugin_skill', plugin, skill, label: `${plugin.name} / ${skill.label}`, description: skill.description, searchText: skillSearch });
      }
    }
  }
  return [...plugins, ...skills];
}

export function candidateMention(candidate: PluginMentionCandidate): PluginMention {
  if (candidate.kind === 'plugin') {
    return { kind: 'plugin', pluginId: candidate.plugin.id, pluginName: candidate.plugin.name };
  }
  return {
    kind: 'plugin_skill', pluginId: candidate.plugin.id, pluginName: candidate.plugin.name,
    skillName: candidate.skill.name,
  };
}

export function candidateToken(candidate: PluginMentionCandidate) {
  return candidate.kind === 'plugin'
    ? `@${candidate.plugin.name}`
    : `@${candidate.plugin.name}/${candidate.skill.label}`;
}

export function reconcilePluginMentionBindings(previousText: string, nextText: string, bindings: PluginMentionBinding[]): PluginMentionBinding[] {
  if (previousText === nextText || bindings.length === 0) return bindings;
  let prefix = 0;
  const maxPrefix = Math.min(previousText.length, nextText.length);
  while (prefix < maxPrefix && previousText[prefix] === nextText[prefix]) prefix += 1;
  let suffix = 0;
  while (
    suffix < previousText.length - prefix
    && suffix < nextText.length - prefix
    && previousText[previousText.length - 1 - suffix] === nextText[nextText.length - 1 - suffix]
  ) suffix += 1;
  const oldChangedEnd = previousText.length - suffix;
  const shift = nextText.length - previousText.length;
  return bindings.flatMap((binding) => {
    if (binding.end <= prefix) return [binding];
    if (binding.start >= oldChangedEnd) {
      return [{ ...binding, start: binding.start + shift, end: binding.end + shift }];
    }
    return [];
  }).filter((binding) => nextText.slice(binding.start, binding.end) === binding.token);
}

export function activePluginMentions(text: string, bindings: PluginMentionBinding[]): PluginMention[] {
  const seen = new Set<string>();
  const result: PluginMention[] = [];
  for (const binding of bindings) {
    if (text.slice(binding.start, binding.end) !== binding.token) continue;
    const key = `${binding.mention.kind}\u0000${binding.mention.pluginId}\u0000${binding.mention.skillName || ''}`;
    if (seen.has(key)) continue;
    seen.add(key);
    result.push(binding.mention);
  }
  return result;
}
