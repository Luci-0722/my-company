import type { ToolOption } from '../types/events';

export type SystemToolRole = 'employee' | 'team_leader' | 'executive_assistant';

export function toolRequiredForRole(tool: ToolOption | undefined, role: string) {
  return Boolean(tool?.systemManaged && (tool.requiredRoles || []).includes(role));
}

export function toolAllowedForRole(tool: ToolOption | undefined, role: string) {
  if (!tool?.systemManaged) return true;
  return (tool.allowedRoles || []).includes(role);
}

export function toolConfigurableForRole(tool: ToolOption | undefined, role: string) {
  return toolAllowedForRole(tool, role) && !toolRequiredForRole(tool, role);
}

export function systemToolStatusLabel(tool: ToolOption | undefined, role: string) {
  if (!tool?.systemManaged) return '';
  if (!toolAllowedForRole(tool, role)) return '当前身份不可用';
  if (role === 'team_leader') return '负责人能力';
  if (role === 'executive_assistant') return '秘书能力';
  return '普通员工能力';
}
