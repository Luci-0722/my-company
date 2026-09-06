import type { WorkspaceOption, SkillOption } from '../../types/events';

export type SettingsTab = 'companyInfo' | 'longMemory' | 'appearance' | 'model' | 'speech' | 'agents' | 'teams' | 'channels' | 'mcp' | 'plugins' | 'proxy' | 'skillMarket' | 'observability';
export type AgentToolboxTab = 'tools' | 'skills' | 'mcpServers';
export type DeleteConfirmation = { kind: 'agent' | 'team'; id: string; name: string };
export type InstalledProjectSkillGroup = { workspace: WorkspaceOption; skills: SkillOption[] };
export type InstalledSkillFilter = 'company' | 'builtin' | `project:${string}`;
export type InstalledSkillFilterOption = {
  value: InstalledSkillFilter;
  label: string;
  detail: string;
  skills: SkillOption[];
  source: 'user' | 'project' | 'builtin';
  workspacePath?: string;
};
