import { chairmanTodoBoardSummary, chairmanTodoVisibleItems, pixelOfficeNavigatorKeyAction, nextPixelOfficeNavigatorSelection, pixelOfficeDetailActionLabels, pixelOfficeDockEntries, pixelOfficeNavigatorItems, reminderTaskActionLabels, reminderTaskBoardSummary, reminderTaskScheduleLabel, shouldShowChairmanTodoBoard } from './PixelOfficeScene.helpers';
import type { ChairmanTodo, ReminderTask } from '../types/events';

const normalActions = pixelOfficeDetailActionLabels({
  isUser: false,
  usesSeatedWorkstation: false,
});
const normalActionText: readonly string[] = normalActions;

if (normalActionText.includes('查看状态')) {
  throw new Error('员工详情菜单不应展示无效果的“查看状态”按钮');
}

if (normalActions.join(',') !== '休息一下,发送消息') {
  throw new Error('普通员工详情菜单应只保留可执行动作');
}

const seatedActions = pixelOfficeDetailActionLabels({
  isUser: false,
  usesSeatedWorkstation: true,
});

if (seatedActions.join(',') !== '回到座位,休息一下,发送消息') {
  throw new Error('坐席员工详情菜单应保留回到座位、休息和发送消息动作');
}

if (pixelOfficeDetailActionLabels({ isUser: true, usesSeatedWorkstation: true }).length !== 0) {
  throw new Error('用户自己的详情菜单不应展示员工操作按钮');
}

const teamDockEntries = pixelOfficeDockEntries('team');

if (!teamDockEntries.some((entry) => entry.id === 'team-chat' && entry.title === '团队聊天')) {
  throw new Error('团队办公室底部入口应展示团队聊天，并打开公司成员详情里的聊天界面');
}

if (teamDockEntries.map((entry) => entry.title).join(',') !== '团队聊天,团队管理') {
  throw new Error('团队办公室底部入口应保留团队聊天和团队管理');
}

if (!normalActions.includes('发送消息')) {
  throw new Error('靠近员工后的发送消息入口必须保留，Alt+Enter 聊天浮层不能被删除');
}

const navigatorItems = pixelOfficeNavigatorItems({
  companyOfficeConversation: { id: 'company' },
  projectGroups: [
    {
      workspacePath: '/work/a',
      projectName: '项目 A',
      conversations: [
        { id: 'team-a' },
        { id: 'team-b' },
      ],
    },
  ],
});

if (navigatorItems.map((item) => item.id).join(',') !== 'company,team-a,team-b') {
  throw new Error('门口导航应按董事长办公室和团队办公室顺序生成可选项');
}

if (nextPixelOfficeNavigatorSelection(navigatorItems, 'company', 'down') !== 'team-a') {
  throw new Error('门口导航按下向下键应选中下一个办公室');
}

if (nextPixelOfficeNavigatorSelection(navigatorItems, 'company', 'up') !== 'team-b') {
  throw new Error('门口导航按下向上键应循环选中最后一个办公室');
}

if (nextPixelOfficeNavigatorSelection(navigatorItems, 'missing', 'down') !== 'company') {
  throw new Error('门口导航当前选中项缺失时应从第一个办公室开始');
}

if (pixelOfficeNavigatorKeyAction({
  isOpen: true,
  key: 'Enter',
  selectedId: 'team-a',
  defaultPrevented: true,
})?.type !== 'select') {
  throw new Error('门口导航打开时即使 Enter 已被 Phaser 标记为 defaultPrevented，也应进入选中办公室');
}

if (pixelOfficeNavigatorKeyAction({
  isOpen: false,
  key: 'Enter',
  selectedId: 'team-a',
  defaultPrevented: true,
}) !== null) {
  throw new Error('门口导航关闭时不应接管已被其他模块处理的 Enter');
}

if (!shouldShowChairmanTodoBoard('company')) {
  throw new Error('董事长待办板应显示在董事长办公室');
}

if (shouldShowChairmanTodoBoard('team')) {
  throw new Error('团队办公室不应继续显示董事长待办板，避免和项目任务板混淆');
}

const chairmanTodos: ChairmanTodo[] = [
  {
    id: 'todo-a',
    title: '确认预算',
    detail: '确认 Q3 预算',
    status: 'pending',
    priority: 'urgent',
    assigneeEmployeeId: '005',
    relatedConversationId: 'conv-a',
    relatedEmployeeId: '003',
    tags: ['预算'],
    source: 'user',
    createdAt: '',
    updatedAt: '',
  },
  {
    id: 'todo-b',
    title: '复盘发布',
    detail: '',
    status: 'completed',
    priority: 'normal',
    assigneeEmployeeId: '001',
    tags: [],
    source: 'tool',
    createdAt: '',
    updatedAt: '',
  },
];

const filteredTodos = chairmanTodoVisibleItems(chairmanTodos, {
  status: 'pending',
  priority: 'urgent',
  assigneeEmployeeId: '005',
});

if (filteredTodos.length !== 1 || filteredTodos[0].id !== 'todo-a') {
  throw new Error('董事长待办面板应支持按状态、优先级和负责人筛选');
}

if (chairmanTodoBoardSummary(chairmanTodos, '最近用户消息') !== '确认预算') {
  throw new Error('董事长待办板摘要应优先展示真实待办，而不是最近用户消息');
}

if (chairmanTodoBoardSummary([], '最近用户消息') !== '最近用户消息') {
  throw new Error('没有真实待办时才允许回落到当前任务文案');
}

const reminderTasks: ReminderTask[] = [
  {
    id: 'remtask-a',
    conversationId: 'conv-a',
    targetAgentId: 'agent-a',
    targetEmployeeId: '005',
    message: '检查发布进度',
    scheduleType: 'interval',
    nextRemindAt: '2026-07-06T10:00:00Z',
    intervalSeconds: 300,
    repeatCount: 5,
    status: 'active',
    triggerCount: 2,
    createdAt: '',
    updatedAt: '',
  },
  {
    id: 'remtask-b',
    conversationId: 'conv-b',
    targetAgentId: 'agent-b',
    message: '每天确认',
    scheduleType: 'cron',
    nextRemindAt: '2026-07-06T11:00:00Z',
    cronExpression: '0 0 9 * * *',
    timeZone: 'Asia/Shanghai',
    repeatCount: 1,
    status: 'paused',
    triggerCount: 0,
    createdAt: '',
    updatedAt: '',
  },
];

if (reminderTaskActionLabels(reminderTasks[0]).join(',') !== 'pause,cancel') {
  throw new Error('运行中的提醒任务应提供暂停和取消操作');
}

if (reminderTaskActionLabels(reminderTasks[1]).join(',') !== 'resume,cancel') {
  throw new Error('暂停的提醒任务应提供恢复和取消操作');
}

if (reminderTaskActionLabels({ ...reminderTasks[0], status: 'completed' }).join(',') !== 'archive') {
  throw new Error('已完成提醒任务应展示关闭操作');
}

if (reminderTaskActionLabels({ ...reminderTasks[0], status: 'cancelled' }).join(',') !== 'archive') {
  throw new Error('已取消提醒任务应展示关闭操作');
}

if (reminderTaskScheduleLabel(reminderTasks[0]) !== '间隔 5 分钟 · 已触发 2/5 次') {
  throw new Error('有限次数的间隔提醒应显示间隔和触发进度');
}

if (reminderTaskScheduleLabel(reminderTasks[1]) !== 'Cron · 0 0 9 * * * · Asia/Shanghai · 共 1 次') {
  throw new Error('Cron 单次提醒应显示表达式、时区和总次数');
}

if (reminderTaskScheduleLabel({ ...reminderTasks[0], intervalSeconds: 10, repeatCount: 1, triggerCount: 0 }) !== '10 秒后 · 共 1 次') {
  throw new Error('repeat_count 为 1 的 interval 应显示为延迟单次提醒');
}

if (reminderTaskScheduleLabel({ ...reminderTasks[1], timeZone: 'Local', repeatCount: undefined, triggerCount: 0 }) !== 'Cron · 0 0 9 * * * · 系统本地时区 · 无限重复') {
  throw new Error('Cron 应正确展示系统本地时区和无限重复');
}

if (reminderTaskBoardSummary(reminderTasks, '暂无提醒') !== '检查发布进度') {
  throw new Error('提醒任务摘要应优先展示运行中的提醒内容');
}

if (reminderTaskBoardSummary([{ ...reminderTasks[0], status: 'completed' }], '暂无提醒') !== '检查发布进度') {
  throw new Error('只有已结束提醒时，摘要也应展示真实提醒内容');
}
