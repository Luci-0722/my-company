// @ts-nocheck
import { readFileSync } from 'node:fs';
import { chairmanTodoBoardSummary, chairmanTodoVisibleItems, pixelOfficeNavigatorKeyAction, nextPixelOfficeNavigatorSelection, pixelOfficeActiveDialogueAgentId, pixelOfficeAgentMenuActionLabel, pixelOfficeAgentMenuActions, pixelOfficeAgentMenuPointerAction, pixelOfficeAgentMenuPosition, pixelOfficeDockEntries, pixelOfficeNavigatorItems, pixelOfficeShouldShowNearbyDialogueHint, reminderCalendarCron, reminderIntervalSeconds, reminderRepeatCount, reminderTaskActionLabels, reminderTaskBoardSummary, reminderTaskScheduleLabel, shouldOpenPixelOfficeAgentMenu, shouldShowChairmanTodoBoard } from './PixelOfficeScene.helpers';
import type { ChairmanTodo, ReminderTask } from '../types/events';

const pixelOfficeSceneSource = readFileSync(new URL('./PixelOfficeScene.tsx', import.meta.url), 'utf8');
const appSource = readFileSync(new URL('../App.tsx', import.meta.url), 'utf8');
const pixelOfficeCss = readFileSync(new URL('../styles/pixel-office.css', import.meta.url), 'utf8');

if (!appSource.includes("interactionDisabled={page !== 'chat'}")) {
  throw new Error('公司管理等覆盖层打开时必须显式暂停后台办公室交互');
}

if (!pixelOfficeSceneSource.includes('gameRef.current.input.enabled = !interactionDisabled;')) {
  throw new Error('办公室覆盖层打开时必须暂停 Phaser 全局鼠标输入，避免点击穿透到作战地图');
}

if (!pixelOfficeSceneSource.includes('if (interactionDisabled) return;')) {
  throw new Error('办公室覆盖层打开时必须暂停后台办公室全局快捷键');
}

if (!pixelOfficeSceneSource.includes('pixel-office-quick-actions') || !pixelOfficeSceneSource.includes('pixel-office-approval-action')) {
  throw new Error('审批中心入口应放在办公室右上角快捷操作区');
}

if (!pixelOfficeCss.includes('.pixel-office-quick-actions .pixel-office-approval-action .notice-badge {\n  position: static;')) {
  throw new Error('审批中心待审批数量应显示在入口文字右侧，不能悬在按钮左边');
}

const normalActions = pixelOfficeAgentMenuActions({
  isUser: false,
  canReturnToDesk: false,
});

if (normalActions.map(pixelOfficeAgentMenuActionLabel).join(',') !== '快速发送,打开聊天,休息一下') {
  throw new Error('人物旁菜单应固定提供快速发送、打开聊天和休息动作');
}

const awayFromDeskActions = pixelOfficeAgentMenuActions({
  isUser: false,
  canReturnToDesk: true,
});

if (awayFromDeskActions.map(pixelOfficeAgentMenuActionLabel).join(',') !== '快速发送,打开聊天,休息一下,回到座位') {
  throw new Error('员工离开工位时人物旁菜单应增加回到座位动作');
}

if (pixelOfficeAgentMenuActions({ isUser: true, canReturnToDesk: true }).length !== 0) {
  throw new Error('用户自己不应展示人物旁员工菜单');
}

if (pixelOfficeActiveDialogueAgentId('agent-clicked', 'agent-nearby') !== 'agent-clicked') {
  throw new Error('主动打开的快速发送对象不应被附近员工覆盖');
}

if (pixelOfficeShouldShowNearbyDialogueHint({
  nearbyDialogueAgentId: 'agent-nearby',
  actionMenuAgentId: 'agent-clicked',
  dialogueInputAgentId: null,
  chatOpen: false,
})) {
  throw new Error('人物旁菜单打开时不应同时显示其他附近员工提示');
}

if (!shouldOpenPixelOfficeAgentMenu(false, false)) {
  throw new Error('单击普通员工时应打开人物旁菜单');
}

if (shouldOpenPixelOfficeAgentMenu(true, false)) {
  throw new Error('拖动员工后不应误开人物旁菜单');
}

if (shouldOpenPixelOfficeAgentMenu(false, true)) {
  throw new Error('点击用户自己时不应打开员工操作菜单');
}

if (pixelOfficeAgentMenuPointerAction(false, false, true) !== 'ignore') {
  throw new Error('操作人物菜单时应完全忽略场景中的人物事件');
}

const rightMenuPosition = pixelOfficeAgentMenuPosition({
  anchorX: 120,
  anchorY: 180,
  stageWidth: 800,
  stageHeight: 500,
  menuWidth: 150,
  menuHeight: 180,
});
if (rightMenuPosition.side !== 'right' || rightMenuPosition.left !== 138 || rightMenuPosition.top !== 90) {
  throw new Error('空间充足时人物旁菜单应显示在员工右侧并垂直居中');
}

const edgeMenuPosition = pixelOfficeAgentMenuPosition({
  anchorX: 770,
  anchorY: 20,
  stageWidth: 800,
  stageHeight: 500,
  menuWidth: 150,
  menuHeight: 180,
});
if (edgeMenuPosition.side !== 'left' || edgeMenuPosition.left !== 602 || edgeMenuPosition.top !== 12) {
  throw new Error('靠近画面边缘时人物旁菜单应翻转到左侧并限制在画面内');
}

const teamDockEntries = pixelOfficeDockEntries('team');

if (!teamDockEntries.some((entry) => entry.id === 'company-communication' && entry.title === '公司通讯' && entry.description === '公司内 / 公司外')) {
  throw new Error('团队办公室底部入口应展示统一的公司内外通讯');
}

if (teamDockEntries.map((entry) => entry.title).join(',') !== '公司通讯,团队看板,公司管理') {
  throw new Error('团队办公室底部应在公司通讯旁展示独立团队看板入口');
}

if (teamDockEntries.find((entry) => entry.id === 'delivery-board')?.iconSrc !== '/assets/ui-icons/pixel-office-actions/team-task-board.png') {
  throw new Error('团队看板入口应使用独立的像素看板图案');
}

const companyDockEntries = pixelOfficeDockEntries('company');
if (companyDockEntries.map((entry) => entry.title).join(',') !== '公司通讯,公司作战地图,公司管理') {
  throw new Error('董事长办公室底部应在公司通讯旁展示公司作战地图入口');
}

if (companyDockEntries.find((entry) => entry.id === 'delivery-board')?.iconSrc !== '/assets/ui-icons/pixel-office-actions/company-war-map.png') {
  throw new Error('公司作战地图入口应使用独立的像素地图图案');
}

if (!normalActions.includes('open-chat')) {
  throw new Error('人物旁菜单必须保留完整聊天入口');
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

if (reminderIntervalSeconds(5, 'minutes') !== 300 || reminderIntervalSeconds(2, 'days') !== 172800 || reminderIntervalSeconds(0, 'hours') !== 0) {
  throw new Error('提醒间隔应正确换算成秒，并拒绝非正整数');
}

if (reminderCalendarCron('daily', '09:05') !== '0 5 9 * * *' || reminderCalendarCron('weekly', '18:30', '1') !== '0 30 18 * * 1') {
  throw new Error('常用日历规则应生成含秒的六段 Cron');
}

if (reminderCalendarCron('daily', '25:00') !== '' || reminderCalendarCron('weekly', '09:00', '7') !== '') {
  throw new Error('常用日历规则应拒绝无效时间和星期');
}

if (reminderRepeatCount('once', 9) !== 1 || reminderRepeatCount('forever', 9) !== 0 || reminderRepeatCount('count', 3) !== 3 || reminderRepeatCount('count', 0) !== -1) {
  throw new Error('提醒重复方式应分别映射为单次、无限和固定次数');
}
