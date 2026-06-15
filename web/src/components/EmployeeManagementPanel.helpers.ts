import type { Employee } from '../types/events';
import { agentOfficeAppearance, employeeAppearanceValuesForGender, genderFromAppearance } from '../utils/officeAppearance';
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

export function employeeGenderLabel(gender: string | undefined) {
  if (gender === 'male') return '男';
  if (gender === 'female') return '女';
  return '-';
}

export function employeeCurrentGender(employee: Pick<Employee, 'gender' | 'appearance'>) {
  return employee.gender || genderFromAppearance(employee.appearance);
}

export function employeeBasicInfoItems(employee: Employee) {
  return [
    { label: '姓名', value: employee.name || employee.id, action: 'rename' },
    { label: '工号', value: employee.id },
    { label: '性别', value: employeeGenderLabel(employeeCurrentGender(employee)), action: 'change_gender' },
    { label: '岗位', value: employee.title || employee.agentType || '-' },
    { label: 'Role', value: employeeRoleLabel(employee.role) },
    { label: '团队', value: employee.teamName || '-', subValue: employee.teamId || '-' },
    { label: '状态', value: employeeStatusLabel(employee.status) },
  ];
}

export function employeeDirectoryAvatarSrc(employee: Employee, index: number) {
  if (employee.customAppearanceImage?.trim()) return employee.customAppearanceImage;
  const appearance = agentOfficeAppearance({
    id: employee.participantId || employee.id,
    type: employee.agentType || employee.role || 'employee',
    name: employee.name || employee.id,
    title: employee.title,
    role: employee.role,
    description: employee.description,
    joinedAt: employee.createdAt,
    appearance: employee.appearance,
    customAppearanceImage: employee.customAppearanceImage,
    gender: employee.gender,
  }, index);
  return officeCharacterStandingPath(appearance);
}

type AppearanceOptionEmployee = Pick<Employee, 'role' | 'agentType'> & {
  appearance?: string;
  gender?: string;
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

export function employeeGenderChangeButtonLabel(gender: string | undefined) {
  return gender === 'female' ? '变性为男' : '变性为女';
}

export function employeeCanChangeGender(employee: AppearanceOptionEmployee) {
  const currentGender = employee.gender || genderFromAppearance(employee.appearance) || 'male';
  const nextGender = currentGender === 'female' ? 'male' : 'female';
  return employeeAppearanceValuesForGender(employee.role, employee.agentType, nextGender).length > 0;
}

export function employeeWithAppearance(employee: Employee, appearance: string): Employee {
  return {
    ...employee,
    appearance,
    customAppearanceImage: '',
  };
}

export function employeeWithGender(employee: Employee, gender: string, appearance: string): Employee {
  return {
    ...employee,
    gender,
    appearance,
    customAppearanceImage: '',
  };
}

export function employeeAppearanceOptions(employee: AppearanceOptionEmployee) {
  const current = employee.appearance?.trim() || '';
  const gender = employee.gender || genderFromAppearance(current);
  const values = employeeAppearanceValuesForGender(employee.role, employee.agentType, gender);
  return values.map((value, index) => ({
    value,
    label: `形象 ${index + 1}`,
    selected: value === current,
    previewSrc: officeCharacterStandingPath(value),
  }));
}
