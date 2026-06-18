export type PixelOfficeDetailActionLabel = '回到座位' | '休息一下' | '发送消息';

export type PixelOfficeDockEntry = {
  id: 'team-chat' | 'team-management' | 'company-communication' | 'company-management';
  title: string;
  description: string;
  iconSrc: string;
};

export type PixelOfficeNavigatorItem = {
  id: string;
  kind: 'company' | 'team';
};

export type PixelOfficeNavigatorProjectGroup = {
  workspacePath?: string;
  projectName: string;
  conversations: Array<{ id: string }>;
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
    { id: 'team-chat', title: '团队聊天', description: '公司通讯 / 群聊', iconSrc: '/assets/ui-icons/pixel-office-actions/company-communication.png' },
    { id: 'team-management', title: '团队管理', description: '状态 / 文件 / 终端', iconSrc: '/assets/ui-icons/pixel-office-actions/project-management.png' },
  ];
}

export function pixelOfficeNavigatorItems({
  companyOfficeConversation,
  projectGroups,
}: {
  companyOfficeConversation: { id: string } | null;
  projectGroups: PixelOfficeNavigatorProjectGroup[];
}): PixelOfficeNavigatorItem[] {
  const items: PixelOfficeNavigatorItem[] = [];
  if (companyOfficeConversation) {
    items.push({ id: companyOfficeConversation.id, kind: 'company' });
  }
  projectGroups.forEach((group) => {
    group.conversations.forEach((conversation) => {
      items.push({ id: conversation.id, kind: 'team' });
    });
  });
  return items;
}

export function nextPixelOfficeNavigatorSelection(
  items: PixelOfficeNavigatorItem[],
  currentId: string | null,
  direction: 'up' | 'down',
) {
  if (items.length === 0) return null;
  const currentIndex = items.findIndex((item) => item.id === currentId);
  if (currentIndex < 0) return items[0].id;
  const offset = direction === 'down' ? 1 : -1;
  return items[(currentIndex + offset + items.length) % items.length].id;
}

export type PixelOfficeNavigatorKeyAction =
  | { type: 'move'; direction: 'up' | 'down' }
  | { type: 'select'; conversationId: string }
  | { type: 'close' };

export function pixelOfficeNavigatorKeyAction({
  isOpen,
  key,
  selectedId,
}: {
  isOpen: boolean;
  key: string;
  selectedId: string | null;
  defaultPrevented: boolean;
}): PixelOfficeNavigatorKeyAction | null {
  if (!isOpen) return null;
  if (key === 'ArrowDown') return { type: 'move', direction: 'down' };
  if (key === 'ArrowUp') return { type: 'move', direction: 'up' };
  if (key === 'Escape') return { type: 'close' };
  if (key === 'Enter' && selectedId) return { type: 'select', conversationId: selectedId };
  return null;
}
