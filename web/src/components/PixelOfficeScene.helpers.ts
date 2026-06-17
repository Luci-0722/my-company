export type PixelOfficeDetailActionLabel = '回到座位' | '休息一下' | '发送消息';

export type PixelOfficeDockEntry = {
  id: 'team-chat' | 'team-management' | 'company-communication' | 'company-management';
  title: string;
  description: string;
  iconSrc: string;
};

export function pixelOfficeDetailActionLabels({
  isUser,
  usesSeatedWorkstation,
}: {
  isUser: boolean;
  usesSeatedWorkstation: boolean;
}): PixelOfficeDetailActionLabel[] {
  if (isUser) return [];
  return usesSeatedWorkstation ? ['回到座位', '休息一下', '发送消息'] : ['休息一下', '发送消息'];
}

export function pixelOfficeDockEntries(officeKind: 'team' | 'company'): PixelOfficeDockEntry[] {
  if (officeKind === 'company') {
    return [
      { id: 'company-communication', title: '公司通讯', description: '助理 / 项目组 / 员工', iconSrc: '/assets/ui-icons/pixel-office-actions/company-communication.png' },
      { id: 'company-management', title: '公司管理', description: '模型 / 岗位 / 模版', iconSrc: '/assets/ui-icons/pixel-office-actions/company-management.png' },
    ];
  }
  return [
    { id: 'team-chat', title: '团队聊天', description: '公司通讯 / 群聊', iconSrc: '/assets/ui-icons/pixel-office-actions/chat.png' },
    { id: 'team-management', title: '团队管理', description: '状态 / 文件 / 终端', iconSrc: '/assets/ui-icons/pixel-office-actions/project-management.png' },
  ];
}
