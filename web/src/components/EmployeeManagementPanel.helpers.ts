import type { Employee } from '../types/events';
import { AGENT_APPEARANCES, ASSISTANT_APPEARANCES, CHAIRMAN_APPEARANCES, agentOfficeAppearance } from '../utils/officeAppearance';
import { officeCharacterStandingPath } from '../utils/officeSpritePaths';

export function employeeRoleLabel(role: string) {
  switch (role) {
    case 'chairman':
      return '董事长';
    case 'executive_assistant':
      return '董事长助理';
    case 'team_leader':
      return '团队负责人';
    case 'employee':
      return '普通员工';
    default:
      return role || '-';
  }
}

export function employeeStatusLabel(status: string) {
  return status === 'active' ? '在职' : status || '-';
}

export function employeeBasicInfoItems(employee: Employee) {
  return [
    { label: '工号', value: employee.id },
    { label: '岗位', value: employee.title || employee.agentType || '-' },
    { label: 'Role', value: employeeRoleLabel(employee.role) },
    { label: '团队', value: employee.teamName || '-', subValue: employee.teamId || '-' },
    { label: '状态', value: employeeStatusLabel(employee.status) },
  ];
}

export function employeeDirectoryAvatarSrc(employee: Employee, index: number) {
  const appearance = agentOfficeAppearance({
    id: employee.participantId || employee.id,
    type: employee.agentType || employee.role || 'employee',
    name: employee.name || employee.id,
    title: employee.title,
    role: employee.role,
    description: employee.description,
    joinedAt: employee.createdAt,
    appearance: employee.appearance,
  }, index);
  return officeCharacterStandingPath(appearance);
}

type AppearanceOptionEmployee = Pick<Employee, 'role' | 'agentType'> & {
  appearance?: string;
};

export function employeeAppearanceUpdateButtonLabel() {
  return '整容';
}

export function employeeAppearanceSuccessTitle() {
  return '整容成功啦！';
}

export function employeeAppearanceSuccessConfirmLabel() {
  return '知道了';
}

export function employeeWithAppearance(employee: Employee, appearance: string): Employee {
  return {
    ...employee,
    appearance,
  };
}

export function employeeAppearanceOptions(employee: AppearanceOptionEmployee) {
  const current = employee.appearance?.trim() || '';
  const values = employee.role === 'executive_assistant' || employee.agentType === 'executive_assistant'
    ? ASSISTANT_APPEARANCES
    : employee.role === 'chairman' || employee.agentType === 'chairman'
      ? CHAIRMAN_APPEARANCES
      : AGENT_APPEARANCES;
  return values.map((value, index) => ({
    value,
    label: `形象 ${index + 1}`,
    selected: value === current,
    previewSrc: officeCharacterStandingPath(value),
  }));
}
