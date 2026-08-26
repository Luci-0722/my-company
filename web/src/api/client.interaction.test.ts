// @ts-nocheck
import { readFileSync } from 'node:fs';
import { chairmanTodoListFromPayload, reminderTaskListFromPayload } from './client';
import type { ChairmanTodo, ReminderTask } from '../types/events';

const clientSource = readFileSync(new URL('./client.ts', import.meta.url), 'utf8');
if (clientSource.includes('forgetMemory')
  || !clientSource.includes('`/api/conversations/${conversationId}`')) {
  throw new Error('会话删除 API 不应携带长期记忆删除参数');
}

if (!clientSource.includes("'/api/company/long-memory/extract', { method: 'POST' }")) {
  throw new Error('长期记忆客户端必须提供主动整理接口');
}

if (chairmanTodoListFromPayload({ todos: null }).length !== 0) {
  throw new Error('董事长待办接口返回 null 时，前端应按空列表处理');
}

const todos: ChairmanTodo[] = [{
  id: 'todo-1',
  title: '确认预算',
  detail: '',
  status: 'pending',
  priority: 'normal',
  assigneeEmployeeId: '',
  relatedConversationId: '',
  relatedEmployeeId: '',
  tags: [],
  source: 'user',
  sourceAgentId: '',
  sourceEmployeeId: '',
  createdAt: '2026-07-03T00:00:00Z',
  updatedAt: '2026-07-03T00:00:00Z',
}];

if (chairmanTodoListFromPayload({ todos }) !== todos) {
  throw new Error('董事长待办接口返回数组时，前端应保留原数组');
}

if (reminderTaskListFromPayload({ reminders: null }).length !== 0) {
  throw new Error('提醒任务接口返回 null 时，前端应按空列表处理');
}

const reminders: ReminderTask[] = [{
  id: 'remtask-1',
  conversationId: 'conv-1',
  targetAgentId: 'agent-1',
  targetEmployeeId: '0001',
  message: '检查进度',
  scheduleType: 'interval',
  nextRemindAt: '2026-07-06T10:00:00Z',
  intervalSeconds: 300,
  status: 'active',
  triggerCount: 0,
  createdAt: '2026-07-06T09:00:00Z',
  updatedAt: '2026-07-06T09:00:00Z',
}];

if (reminderTaskListFromPayload({ reminders }) !== reminders) {
  throw new Error('提醒任务接口返回数组时，前端应保留原数组');
}
