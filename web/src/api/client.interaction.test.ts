import { chairmanTodoListFromPayload } from './client';
import type { ChairmanTodo } from '../types/events';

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
