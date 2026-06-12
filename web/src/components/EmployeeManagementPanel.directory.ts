import type { Employee } from '../types/events';

export function employeeDirectoryProjectPath(employee: Employee) {
  return employee.workspacePath?.trim() || '未选择项目';
}

export function employeeDirectoryProjectName(employee: Employee) {
  const projectPath = employeeDirectoryProjectPath(employee);
  const cleaned = projectPath.replace(/[\\/]+$/, '');
  if (!cleaned || cleaned === '未选择项目') return projectPath;
  const parts = cleaned.split(/[\\/]+/);
  return parts.at(-1) || cleaned;
}

export function employeeDirectoryProjectKey(employee: Employee) {
  return employeeDirectoryProjectPath(employee);
}

export function employeeDirectoryTeamName(employee: Employee) {
  return employee.teamName?.trim() || employee.teamId?.trim() || '未分组团队';
}

export function employeeDirectoryTeamKey(employee: Employee) {
  const workspacePath = employeeDirectoryProjectKey(employee);
  const teamName = employeeDirectoryTeamName(employee);
  const teamId = employee.teamId?.trim() || employee.conversationId?.trim() || '未编号团队';
  return `${workspacePath}:${teamName}:${teamId}`;
}
