import { appendUniqueMessageItem, completeAssistantResponse, messageToItem } from './timelineMessageHelpers';
import type { TimelineItem } from './types/events';

const turnLinkedMessage = messageToItem({
  id: 'msg-turn-linked',
  conversationId: 'conv-turn-linked',
  agentId: 'agent-turn-linked',
  role: 'user',
  content: '排队输入',
  attachments: [],
  turnId: 'turn-linked',
  createdAt: '2026-08-18T01:42:09Z',
});
if (turnLinkedMessage.turnId !== 'turn-linked') {
  throw new Error('持久化消息投影到时间线时必须保留 turnId');
}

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

const completedWithIntermediateContent = completeAssistantResponse([
  { id: 'assistant-run-process', kind: 'message', role: 'assistant', content: '先读取项目说明。', runId: 'run-process' },
  { id: 'read', kind: 'tool', toolCallId: 'read', name: 'read', status: 'completed', arguments: { path: 'README.md' }, runId: 'run-process' },
  { id: 'assistant-run-process-2', kind: 'message', role: 'assistant', content: '检查完成。', runId: 'run-process' },
  { id: 'msg-process-final', kind: 'message', role: 'assistant', content: '检查完成。', runId: 'run-process' },
], 'run-process', 'msg-process-final');
if (completedWithIntermediateContent.length !== 3) {
  throw new Error('最终回复到达后不得删除工具调用前的中间 Content');
}
if (completedWithIntermediateContent[0]?.kind !== 'message' || completedWithIntermediateContent[0].content !== '先读取项目说明。') {
  throw new Error('中间 Content 必须按原顺序保留');
}
const completedFinal = completedWithIntermediateContent[2];
if (completedFinal?.kind !== 'message' || completedFinal.id !== 'msg-process-final' || !completedFinal.responseCompleted) {
  throw new Error('只有最后一轮 Content 应标记为最终回复');
}

const reconciledThinking = appendUniqueMessageItem([
  {
    id: 'assistant-run-thinking',
    kind: 'message',
    role: 'assistant',
    content: '先检查当前状态。',
    thinkingContent: '先检查当前状态。',
    showingThinking: true,
    runId: 'run-thinking',
  },
], {
  id: 'msg-thinking-final',
  conversationId: 'conv-thinking',
  agentId: 'agent-thinking',
  role: 'assistant',
  content: '检查完成。',
  reasoningContent: '先检查当前状态。',
  attachments: [],
  runId: 'run-thinking',
  createdAt: '2026-08-05T03:41:10.126Z',
});
if (reconciledThinking.length !== 1 || reconciledThinking[0]?.id !== 'msg-thinking-final') {
  throw new Error('持久化回复必须替换同一段流式思考占位');
}
if (reconciledThinking[0]?.kind !== 'message' || reconciledThinking[0].thinkingContent !== '先检查当前状态。' || reconciledThinking[0].showingThinking) {
  throw new Error('归并后必须保留一份思考内容并恢复为最终回复');
}

const reconciledInterleavedCommentary = appendUniqueMessageItem([
  { id: 'assistant-run-interleaved', kind: 'message', role: 'assistant', content: '先检查实现。', runId: 'run-interleaved' },
  { id: 'tool-interleaved', kind: 'tool', toolCallId: 'tool-interleaved', name: 'read', status: 'completed', arguments: { path: 'README.md' }, runId: 'run-interleaved' },
], {
  id: 'msg-interleaved',
  conversationId: 'conv-interleaved',
  agentId: 'agent-interleaved',
  role: 'assistant',
  content: '先检查实现。',
  attachments: [],
  runId: 'run-interleaved',
  createdAt: '2026-08-24T03:00:00Z',
});
if (reconciledInterleavedCommentary.length !== 2
  || reconciledInterleavedCommentary[0]?.id !== 'msg-interleaved'
  || reconciledInterleavedCommentary[1]?.id !== 'tool-interleaved') {
  throw new Error('持久化过程文字晚于工具事件到达时，必须原位替换流式占位，不能追加重复消息');
}
