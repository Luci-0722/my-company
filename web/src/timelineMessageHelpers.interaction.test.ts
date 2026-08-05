import { completeAssistantResponse } from './timelineMessageHelpers';
import type { TimelineItem } from './types/events';

const duplicatedReply: TimelineItem[] = [
  { id: 'assistant-run-finished', kind: 'message', role: 'assistant', content: '测试完成', runId: 'run-finished', createdAt: '2026-08-05T02:38:28.123Z' },
  { id: 'msg-persisted', kind: 'message', role: 'assistant', content: '测试完成', runId: 'run-finished', createdAt: '2026-08-05T02:38:28.149Z' },
];

const completedItems = completeAssistantResponse(duplicatedReply, 'run-finished', 'msg-persisted');
if (completedItems.length !== 1 || completedItems[0]?.id !== 'msg-persisted') {
  throw new Error('assistant.completed 必须把流式气泡和持久化回复收敛成一条');
}
if (completedItems[0]?.kind !== 'message' || !completedItems[0].responseCompleted) {
  throw new Error('收敛后的最终回复必须标记为完成');
}

const transientOnly = completeAssistantResponse([
  { id: 'assistant-run-transient', kind: 'message', role: 'assistant', content: '只有流式回复', runId: 'run-transient' },
], 'run-transient', 'msg-later');
if (transientOnly.length !== 1 || transientOnly[0]?.id !== 'msg-later') {
  throw new Error('持久化消息尚未补发时，也必须用最终 messageId 收敛流式气泡');
}
