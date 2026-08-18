import { orderTimelineItemsByTurn } from './timelineTurnOrdering';
import type { TimelineItem } from './types/events';

// 复刻排队看板输入在主 run 运行期间到达、稍后才执行的真实顺序。
const interleaved: TimelineItem[] = [
  { id: 'main-input', kind: 'message', role: 'system', content: '执行主任务', turnId: 'turn-main' },
  { id: 'main-start', kind: 'run-boundary', phase: 'started', createdAt: '2026-08-18T01:41:38Z', turnId: 'turn-main', runId: 'run-main' },
  { id: 'main-tool-1', kind: 'tool', toolCallId: 'tool-1', name: 'read', status: 'completed', arguments: {}, runId: 'run-main' },
  { id: 'board-a-input', kind: 'message', role: 'system', content: '子任务已指派给陆遥', turnId: 'turn-board-a' },
  { id: 'main-tool-2', kind: 'tool', toolCallId: 'tool-2', name: 'read_messages', status: 'completed', arguments: {}, runId: 'run-main' },
  { id: 'board-b-input', kind: 'message', role: 'system', content: '子任务进入验收节点', turnId: 'turn-board-b' },
  { id: 'main-final', kind: 'message', role: 'assistant', content: '主任务完成', responseCompleted: true, runId: 'run-main' },
  { id: 'main-finish', kind: 'run-boundary', phase: 'completed', createdAt: '2026-08-18T01:44:46Z', runId: 'run-main' },
  { id: 'board-a-start', kind: 'run-boundary', phase: 'started', createdAt: '2026-08-18T01:44:46Z', turnId: 'turn-board-a', runId: 'run-board-a' },
  { id: 'board-a-final', kind: 'message', role: 'assistant', content: '之前已经处理', responseCompleted: true, runId: 'run-board-a' },
  { id: 'board-a-finish', kind: 'run-boundary', phase: 'completed', createdAt: '2026-08-18T01:44:53Z', runId: 'run-board-a' },
  { id: 'board-b-start', kind: 'run-boundary', phase: 'started', createdAt: '2026-08-18T01:44:53Z', turnId: 'turn-board-b', runId: 'run-board-b' },
  { id: 'board-b-tool', kind: 'tool', toolCallId: 'tool-3', name: 'read_messages', status: 'completed', arguments: {}, runId: 'run-board-b' },
  { id: 'board-b-final', kind: 'message', role: 'assistant', content: '没有新的未读消息', responseCompleted: true, runId: 'run-board-b' },
  { id: 'board-b-finish', kind: 'run-boundary', phase: 'completed', createdAt: '2026-08-18T01:44:58Z', runId: 'run-board-b' },
];

const orderedIds = orderTimelineItemsByTurn(interleaved).map((item) => item.id);
const expectedIds = [
  'main-input', 'main-start', 'main-tool-1', 'main-tool-2', 'main-final', 'main-finish',
  'board-a-input', 'board-a-start', 'board-a-final', 'board-a-finish',
  'board-b-input', 'board-b-start', 'board-b-tool', 'board-b-final', 'board-b-finish',
];
if (orderedIds.join(',') !== expectedIds.join(',')) {
  throw new Error(`排队 turn 没有按输入、过程、回复原子归组：${orderedIds.join(',')}`);
}

const unlinkedStatus: TimelineItem = { id: 'global-status', kind: 'status', text: '全局状态' };
const withUnlinked = orderTimelineItemsByTurn([interleaved[0], unlinkedStatus, interleaved[1]]);
if (withUnlinked.map((item) => item.id).join(',') !== 'main-input,main-start,global-status') {
  throw new Error('不属于任何 turn 的时间线条目必须保留自己的原始锚点');
}
