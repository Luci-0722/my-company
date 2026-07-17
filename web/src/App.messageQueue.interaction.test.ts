import { appendUniqueMessageItem, createComposerQueuedMessage, enqueueComposerMessage, itemsForAgent, markQueuedMessageSending, queuedMessagesReadyForFlush, removeQueuedMessage, queuedMessagesForTarget, type ComposerQueuedMessage } from './App';
import type { Message, TimelineItem } from './types/events';

const queued: Record<string, ComposerQueuedMessage[]> = {};

const queuedMessage = createComposerQueuedMessage({
  conversationId: 'conv-1',
  agentId: 'agent-1',
  text: '补充检查 release 文案',
  attachments: [],
});
const afterEnqueue = enqueueComposerMessage(queued, queuedMessage);

const targetQueue = queuedMessagesForTarget(afterEnqueue, 'conv-1', 'agent-1');
if (targetQueue.length !== 1 || targetQueue[0]?.status !== 'queued') {
  throw new Error('运行中发送应先进入当前会话和员工的发送队列');
}
if (targetQueue[0]?.id !== queuedMessage.id || targetQueue[0]?.createdAt !== queuedMessage.createdAt) {
  throw new Error('队列项必须在进入 React 状态更新前固定 ID 和创建时间');
}

const strictModeReplay = enqueueComposerMessage(queued, queuedMessage);
const replayedMessage = queuedMessagesForTarget(strictModeReplay, 'conv-1', 'agent-1')[0];
if (replayedMessage?.id !== queuedMessage.id || replayedMessage?.createdAt !== queuedMessage.createdAt) {
  throw new Error('重复计算入队状态时不能重新生成队列项身份');
}

const firstTerminalFlush = queuedMessagesReadyForFlush(afterEnqueue, 'conv-1', 'agent-1', new Set());
if (firstTerminalFlush.length !== 1 || firstTerminalFlush[0]?.id !== queuedMessage.id) {
  throw new Error('运行结束后应选中唯一待发送队列项');
}

const duplicateTerminalFlush = queuedMessagesReadyForFlush(afterEnqueue, 'conv-1', 'agent-1', new Set([queuedMessage.id]));
if (duplicateTerminalFlush.length !== 0) {
  throw new Error('队列项发送期间重复收到终止事件时不能再次发送');
}

const sending = markQueuedMessageSending(afterEnqueue, targetQueue[0].id);
if (queuedMessagesForTarget(sending, 'conv-1', 'agent-1')[0]?.status !== 'sending') {
  throw new Error('点击立即发送后队列项应进入发送中状态');
}

const deliveredMessage: Message = {
  id: 'msg-inbox-1',
  conversationId: 'conv-1',
  agentId: 'agent-1',
  role: 'user',
  content: '补充检查 release 文案',
  attachments: [],
  createdAt: '2026-06-18T12:00:00Z',
};

const withoutQueuedItem = removeQueuedMessage(sending, targetQueue[0].id);
if (queuedMessagesForTarget(withoutQueuedItem, 'conv-1', 'agent-1').length !== 0) {
  throw new Error('立即发送成功后应移除对应队列项');
}
if (queuedMessagesReadyForFlush(withoutQueuedItem, 'conv-1', 'agent-1', new Set()).length !== 0) {
  throw new Error('后续运行结束事件不能再次发送已经成功移除的队列项');
}

const timeline: TimelineItem[] = appendUniqueMessageItem([], deliveredMessage);
const afterConfirmation = appendUniqueMessageItem(timeline, deliveredMessage);
if (afterConfirmation.length !== 1) {
  throw new Error('message.added 确认事件不应重复追加立即发送的乐观气泡');
}

const afterDirectSendResponse = appendUniqueMessageItem(afterConfirmation, deliveredMessage);
if (afterDirectSendResponse.length !== 1) {
  throw new Error('直接发送响应和实时确认使用同一条消息时不应重复显示');
}

const mixedTimeline: TimelineItem[] = [
  { id: 'msg-user', kind: 'message', role: 'user', content: '请检查', agentId: 'agent-1' },
  { id: 'tool-agent-2', kind: 'tool', runId: 'run-2', toolCallId: 'call-2', name: 'bash', status: 'completed', arguments: { command: 'pwd' }, resultSummary: '其他员工的结果', agentId: 'agent-2' },
  { id: 'tool-unscoped', kind: 'tool', runId: 'run-old', toolCallId: 'call-old', name: 'bash', status: 'completed', arguments: { command: 'cat secret' }, resultSummary: '缺少员工归属的旧结果' },
];

const agentTimeline = itemsForAgent(mixedTimeline, 'agent-1', false);
if (agentTimeline.some((item) => item.id === 'tool-agent-2' || item.id === 'tool-unscoped')) {
  throw new Error('多员工聊天视图不能显示其他员工或缺少归属的工具卡片');
}

const singleAgentTimeline = itemsForAgent(mixedTimeline, 'agent-1', true);
if (!singleAgentTimeline.some((item) => item.id === 'tool-unscoped')) {
  throw new Error('单员工会话仍应保留旧的无归属工具卡片');
}
