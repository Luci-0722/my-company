import type { Employee } from '../types/events';

export const EMPLOYEE_DIRECTORY_DEFAULT_WIDTH = 260;
export const EMPLOYEE_DIRECTORY_MIN_WIDTH = 200;
export const EMPLOYEE_DIRECTORY_MAX_WIDTH = 420;
export const EMPLOYEE_DIRECTORY_COLLAPSE_THRESHOLD = 176;
export const EMPLOYEE_DIRECTORY_COLLAPSED_WIDTH = 44;

export function employeeDirectoryShouldCollapse(width: number) {
  return width <= EMPLOYEE_DIRECTORY_COLLAPSE_THRESHOLD;
}

export function employeeDirectoryPanelWidth(width: number, viewportWidth: number) {
  const availableMaximum = Math.max(
    EMPLOYEE_DIRECTORY_MIN_WIDTH,
    Math.min(EMPLOYEE_DIRECTORY_MAX_WIDTH, viewportWidth - 380),
  );
  return Math.min(availableMaximum, Math.max(EMPLOYEE_DIRECTORY_MIN_WIDTH, width));
}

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
