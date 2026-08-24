import type { Employee, ModelOption } from '../types/events';
import { agentOfficeAppearance, employeeAppearanceValuesForGender, genderFromAppearance } from '../utils/officeAppearance';
import { officeCharacterPortraitPath } from '../utils/officeSpritePaths';
import { employeePersonalitySummary } from '../utils/employeePersonality';

type NoticeClearButtonSummary = {
  totalUnread?: number;
} | null | undefined;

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

export type EmployeeCommunicationConversation = {
  id: string;
  participants: readonly { id: string; employeeId?: string }[];
};

export function employeeCommunicationDirectoryEmployees(
  employees: Employee[],
  conversations: readonly EmployeeCommunicationConversation[],
) {
  const members = new Set<string>();
  conversations.forEach((conversation) => {
    conversation.participants.forEach((participant) => {
      members.add(`${conversation.id}\u0000participant:${participant.id}`);
      if (participant.employeeId) {
        members.add(`${conversation.id}\u0000employee:${participant.employeeId}`);
      }
    });
  });
  return employees.filter((employee) => (
    members.has(`${employee.conversationId}\u0000participant:${employee.participantId}`) ||
    members.has(`${employee.conversationId}\u0000employee:${employee.id}`)
  ));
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
  const items = [
    { label: '姓名', value: employee.name || employee.id, action: 'rename' },
    { label: '工号', value: employee.id },
    { label: '性别', value: employeeGenderLabel(employeeCurrentGender(employee)), action: 'change_gender' },
    { label: '岗位', value: employee.title || employee.sourceTemplateId || '-' },
    { label: 'Role', value: employeeRoleLabel(employee.role) },
    { label: '团队', value: employee.teamName || '-', subValue: employee.teamId || '-' },
    { label: '状态', value: employeeStatusLabel(employee.status) },
  ];
  if (employee.role !== 'chairman') {
    items.splice(3, 0, {
      label: '性格',
      value: employeePersonalitySummary(employee.personality),
      action: 'configure_personality',
    });
  }
  return items;
}

export function employeePreferredSelectionId(employees: Employee[], conversationId: string, agentId: string) {
  if (conversationId || agentId) {
    const preferred = employees.find((employee) => (
      (!conversationId || employee.conversationId === conversationId) &&
      (!agentId || employee.participantId === agentId || employee.id === agentId)
    ));
    if (preferred) {
      return preferred.id;
    }
  }
  return employees.find((employee) => employee.role === 'executive_assistant')?.id || '';
}

export function employeeChatSelectionNeedsSync(
  activeTab: string,
  employee: Pick<Employee, 'conversationId' | 'participantId' | 'id'> | null,
  groupChatSelected: boolean,
  selectedConversationId: string,
  selectedAgentId: string,
) {
  if (activeTab !== 'chat' || groupChatSelected || !employee) {
    return false;
  }
  if (!selectedConversationId) {
    return true;
  }
  if (employee.conversationId !== selectedConversationId) {
    return true;
  }
  if (!selectedAgentId) {
    return false;
  }
  return selectedAgentId !== employee.participantId && selectedAgentId !== employee.id;
}

export function employeeModelOptionValue(option: ModelOption) {
  const providerName = option.providerName?.trim();
  const modelName = (option.modelId || option.id)?.trim();
  if (!modelName) return '';
  return providerName && modelName !== providerName && !modelName.startsWith(`${providerName}/`)
    ? `${providerName}/${modelName}`
    : modelName;
}

export function employeeModelSupportsReasoningEffort(options: ModelOption[], modelName: string) {
  const target = modelName.trim();
  if (!target) return false;
  return options.some((option) => employeeModelOptionValue(option) === target && option.supportsReasoningEffort);
}

export function employeeReasoningEffortLabel(value: string, defaultValue = ''): string {
  switch (value.trim()) {
    case 'low':
      return '低';
    case 'medium':
      return '中';
    case 'high':
      return '高';
    case 'xhigh':
      return '很高';
    default: {
      const inherited = defaultValue.trim();
      const inheritedLabel = inherited ? employeeReasoningEffortLabel(inherited) : '模型默认';
      return `继承默认（${inheritedLabel}）`;
    }
  }
}

export type EmployeeModelMenuLayout = {
  top?: number;
  bottom?: number;
  left: number;
  width: number;
  maxHeight: number;
};

export function employeeModelMenuLayout(
  trigger: { top: number; right: number; bottom: number; left: number; width: number },
  viewportWidth: number,
  viewportHeight: number,
  preferredHeight: number,
): EmployeeModelMenuLayout {
  const viewportPadding = 8;
  const triggerGap = 5;
  const availableBelow = Math.max(0, viewportHeight - trigger.bottom - triggerGap - viewportPadding);
  const availableAbove = Math.max(0, trigger.top - triggerGap - viewportPadding);
  const openAbove = availableBelow < preferredHeight && availableAbove > availableBelow;
  const availableHeight = openAbove ? availableAbove : availableBelow;
  const width = Math.min(trigger.width, Math.max(0, viewportWidth - viewportPadding * 2));
  const left = Math.min(
    Math.max(viewportPadding, trigger.left),
    Math.max(viewportPadding, viewportWidth - viewportPadding - width),
  );
  const maxHeight = Math.min(preferredHeight, availableHeight);

  return openAbove
    ? { bottom: viewportHeight - trigger.top + triggerGap, left, width, maxHeight }
    : { top: trigger.bottom + triggerGap, left, width, maxHeight };
}

export function employeeDirectoryAvatarSrc(employee: Employee, index: number) {
  if (employee.customAppearanceImage?.trim()) return employee.customAppearanceImage;
  const appearance = agentOfficeAppearance({
    id: employee.participantId || employee.id,
    type: employee.sourceTemplateId || employee.role || 'employee',
    name: employee.name || employee.id,
    title: employee.title,
    role: employee.role,
    description: employee.description,
    joinedAt: employee.createdAt,
    appearance: employee.appearance,
    customAppearanceImage: employee.customAppearanceImage,
    gender: employee.gender,
  }, index);
  return officeCharacterPortraitPath(appearance);
}

type AppearanceOptionEmployee = Pick<Employee, 'role' | 'sourceTemplateId'> & {
  appearance?: string;
  gender?: string;
};

export function employeeAppearanceUpdateButtonLabel() {
  return '整容';
}

export function employeeCapabilitySourceLabel() {
  return '员工独立';
}

export function employeeDefaultModelLabel(defaultModel = '') {
  const modelName = defaultModel.trim();
  return modelName ? `公司默认：${modelName}` : '使用公司默认模型';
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

export function employeeNoticeClearButtonState(summary: NoticeClearButtonSummary) {
  const totalUnread = Math.max(0, Math.floor(summary?.totalUnread || 0));
  return {
    visible: true,
    disabled: totalUnread <= 0,
    label: '清空提醒',
    title: totalUnread > 0 ? `清空全部 ${totalUnread} 条提醒` : '暂无未读提醒',
  };
}

export function employeeCanChangeGender(employee: AppearanceOptionEmployee) {
  const currentGender = employee.gender || genderFromAppearance(employee.appearance) || 'male';
  const nextGender = currentGender === 'female' ? 'male' : 'female';
  return employeeAppearanceValuesForGender(employee.role, employee.sourceTemplateId || '', nextGender).length > 0;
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
  const values = employeeAppearanceValuesForGender(employee.role, employee.sourceTemplateId || '', gender);
  return values.map((value, index) => ({
    value,
    label: `形象 ${index + 1}`,
    selected: value === current,
    previewSrc: officeCharacterPortraitPath(value),
  }));
}
