import type { ChairmanTodo, ChairmanTodoPriority, ChairmanTodoStatus, ReminderTask } from '../types/events';

export type PixelOfficeAgentMenuAction = 'quick-message' | 'open-chat' | 'take-break' | 'return-to-desk';

export type PixelOfficeAgentMenuPosition = {
  left: number;
  top: number;
  side: 'left' | 'right';
};

export type PixelOfficeDockEntry = {
  id: 'approval-center' | 'team-management' | 'company-communication' | 'company-management';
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

export type ChairmanTodoFilters = {
  status: ChairmanTodoStatus | 'all';
  priority: ChairmanTodoPriority | 'all';
  assigneeEmployeeId: string;
};

export function shouldShowChairmanTodoBoard(officeKind: 'team' | 'company') {
  return officeKind === 'company';
}

export function chairmanTodoVisibleItems(todos: ChairmanTodo[], filters: ChairmanTodoFilters) {
  return todos.filter((todo) => {
    if (todo.status === 'archived') return false;
    if (filters.status !== 'all' && todo.status !== filters.status) return false;
    if (filters.priority !== 'all' && todo.priority !== filters.priority) return false;
    if (filters.assigneeEmployeeId.trim() && todo.assigneeEmployeeId !== filters.assigneeEmployeeId.trim()) return false;
    return true;
  });
}

export function chairmanTodoBoardSummary(todos: ChairmanTodo[], fallback: string) {
  const firstActive = todos.find((todo) => todo.status !== 'completed' && todo.status !== 'archived') || todos.find((todo) => todo.status !== 'archived');
  return firstActive?.title?.trim() || fallback;
}

export type ReminderTaskAction = 'pause' | 'resume' | 'cancel' | 'archive';
export type ReminderIntervalUnit = 'seconds' | 'minutes' | 'hours' | 'days';
export type ReminderRepeatMode = 'once' | 'count' | 'forever';

const REMINDER_INTERVAL_UNIT_SECONDS: Record<ReminderIntervalUnit, number> = {
  seconds: 1,
  minutes: 60,
  hours: 3600,
  days: 86400,
};

export function reminderIntervalSeconds(value: number, unit: ReminderIntervalUnit) {
  if (!Number.isInteger(value) || value <= 0) return 0;
  return value * REMINDER_INTERVAL_UNIT_SECONDS[unit];
}

export function reminderCalendarCron(mode: 'daily' | 'weekly', time: string, weekday = '1') {
  const match = /^([01]\d|2[0-3]):([0-5]\d)$/.exec(time.trim());
  if (!match) return '';
  const [, hour, minute] = match;
  if (mode === 'daily') return `0 ${Number(minute)} ${Number(hour)} * * *`;
  if (!/^[0-6]$/.test(weekday)) return '';
  return `0 ${Number(minute)} ${Number(hour)} * * ${weekday}`;
}

export function reminderRepeatCount(mode: ReminderRepeatMode, count: number) {
  if (mode === 'once') return 1;
  if (mode === 'forever') return 0;
  return Number.isInteger(count) && count > 0 ? count : -1;
}

export function reminderRepeatLabel(mode: ReminderRepeatMode, count: number) {
  if (mode === 'once') return '仅提醒 1 次';
  if (mode === 'forever') return '一直重复';
  return `共 ${count} 次`;
}

export function reminderTaskActionLabels(task: ReminderTask): ReminderTaskAction[] {
  if (task.status === 'active') return ['pause', 'cancel'];
  if (task.status === 'paused') return ['resume', 'cancel'];
  if (task.status === 'completed' || task.status === 'cancelled') return ['archive'];
  return [];
}

export function reminderTaskStatusLabel(status: ReminderTask['status']) {
  switch (status) {
    case 'active': return '运行中';
    case 'paused': return '已暂停';
    case 'cancelled': return '已取消';
    case 'completed': return '已完成';
    case 'archived': return '已关闭';
    default: return status;
  }
}

export function reminderTaskScheduleLabel(task: ReminderTask) {
  let scheduleLabel: string;
  if (task.scheduleType === 'interval') {
    const interval = reminderTaskIntervalLabel(task.intervalSeconds || 0);
    scheduleLabel = task.repeatCount === 1 ? `${interval}后` : `间隔 ${interval}`;
  } else {
    const expression = task.cronExpression?.trim() || '未设置';
    const timeZone = !task.timeZone || task.timeZone === 'Local' ? '系统本地时区' : task.timeZone;
    scheduleLabel = `Cron · ${expression} · ${timeZone}`;
  }
  if (task.repeatCount === 1) return `${scheduleLabel} · 共 1 次`;
  if (task.repeatCount && task.repeatCount > 1) return `${scheduleLabel} · 已触发 ${task.triggerCount}/${task.repeatCount} 次`;
  return task.triggerCount > 0
    ? `${scheduleLabel} · 已触发 ${task.triggerCount} 次 · 无限重复`
    : `${scheduleLabel} · 无限重复`;
}

export function reminderTaskIntervalLabel(seconds: number) {
  if (!Number.isFinite(seconds) || seconds <= 0) return '未设置';
  if (seconds % 3600 === 0) return `${seconds / 3600} 小时`;
  if (seconds % 60 === 0) return `${seconds / 60} 分钟`;
  return `${seconds} 秒`;
}

export function reminderTaskBoardSummary(tasks: ReminderTask[], fallback: string) {
  const nextActive = tasks.find((task) => task.status === 'active') || tasks.find((task) => task.status === 'paused') || tasks.find((task) => task.status !== 'archived');
  return nextActive?.message?.trim() || fallback;
}

export function pixelOfficeAgentMenuActions({
  isUser,
  canReturnToDesk,
}: {
  isUser: boolean;
  canReturnToDesk: boolean;
}): PixelOfficeAgentMenuAction[] {
  if (isUser) return [];
  const actions: PixelOfficeAgentMenuAction[] = ['quick-message', 'open-chat', 'take-break'];
  if (canReturnToDesk) actions.push('return-to-desk');
  return actions;
}

export function pixelOfficeAgentMenuActionLabel(action: PixelOfficeAgentMenuAction) {
  switch (action) {
    case 'quick-message': return '快速发送';
    case 'open-chat': return '打开聊天';
    case 'take-break': return '休息一下';
    case 'return-to-desk': return '回到座位';
  }
}

export function pixelOfficeActiveDialogueAgentId(dialogueInputAgentId: string | null, nearbyDialogueAgentId: string | null) {
  return dialogueInputAgentId || nearbyDialogueAgentId;
}

export function pixelOfficeShouldShowNearbyDialogueHint({
  nearbyDialogueAgentId,
  actionMenuAgentId,
  dialogueInputAgentId,
  chatOpen,
}: {
  nearbyDialogueAgentId: string | null;
  actionMenuAgentId: string | null;
  dialogueInputAgentId: string | null;
  chatOpen: boolean;
}) {
  return Boolean(nearbyDialogueAgentId && !actionMenuAgentId && !dialogueInputAgentId && !chatOpen);
}

export function shouldOpenPixelOfficeAgentMenu(moved: boolean, isUser: boolean) {
  return !moved && !isUser;
}

export function pixelOfficeAgentMenuPointerAction(
  moved: boolean,
  isUser: boolean,
  pointerSuppressed = false,
): 'open' | 'close' | 'ignore' {
  if (pointerSuppressed) return 'ignore';
  return shouldOpenPixelOfficeAgentMenu(moved, isUser) ? 'open' : 'close';
}

export function pixelOfficeAgentMenuPosition({
  anchorX,
  anchorWidth = 0,
  anchorY,
  stageWidth,
  stageHeight,
  menuWidth,
  menuHeight,
  gap = 18,
  margin = 12,
}: {
  anchorX: number;
  anchorWidth?: number;
  anchorY: number;
  stageWidth: number;
  stageHeight: number;
  menuWidth: number;
  menuHeight: number;
  gap?: number;
  margin?: number;
}): PixelOfficeAgentMenuPosition {
  const anchorLeft = anchorX - anchorWidth / 2;
  const anchorRight = anchorX + anchorWidth / 2;
  const fitsRight = anchorRight + gap + menuWidth <= stageWidth - margin;
  const side = fitsRight ? 'right' : 'left';
  const idealLeft = side === 'right' ? anchorRight + gap : anchorLeft - gap - menuWidth;
  const maxLeft = Math.max(margin, stageWidth - margin - menuWidth);
  const maxTop = Math.max(margin, stageHeight - margin - menuHeight);
  return {
    left: Math.min(Math.max(idealLeft, margin), maxLeft),
    top: Math.min(Math.max(anchorY - menuHeight / 2, margin), maxTop),
    side,
  };
}

export function pixelOfficeDockEntries(officeKind: 'team' | 'company'): PixelOfficeDockEntry[] {
  if (officeKind === 'company') {
    return [
      { id: 'approval-center', title: '审批中心', description: '权限申请 / 处理记录', iconSrc: '/assets/ui-icons/pixel-office-actions/project-management.png' },
      { id: 'company-communication', title: '公司通讯', description: '公司内 / 公司外', iconSrc: '/assets/ui-icons/pixel-office-actions/company-communication.png' },
      { id: 'company-management', title: '公司管理', description: '模型 / 岗位 / 模版', iconSrc: '/assets/ui-icons/pixel-office-actions/company-management.png' },
    ];
  }
  return [
    { id: 'approval-center', title: '审批中心', description: '权限申请 / 处理记录', iconSrc: '/assets/ui-icons/pixel-office-actions/project-management.png' },
    { id: 'company-communication', title: '公司通讯', description: '公司内 / 公司外', iconSrc: '/assets/ui-icons/pixel-office-actions/company-communication.png' },
    { id: 'company-management', title: '公司管理', description: '模型 / 岗位 / 模版', iconSrc: '/assets/ui-icons/pixel-office-actions/company-management.png' },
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
